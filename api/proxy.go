package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	proxyTokenLifetime = 10 * time.Minute
	proxyMaxGrantTerm  = 366 * 24 * time.Hour
	proxyAdultAge      = 18
)

type proxyGrant struct {
	ID                    int64     `json:"id"`
	PatientID             int64     `json:"patientId"`
	Caregiver             string    `json:"caregiver"`
	Relationship          string    `json:"relationship"`
	Scopes                []string  `json:"scopes"`
	VerificationMethod    string    `json:"verificationMethod"`
	VerificationReference string    `json:"verificationReference"`
	GrantedAt             time.Time `json:"grantedAt"`
	ExpiresAt             time.Time `json:"expiresAt"`
	Version               int       `json:"version"`
	Status                string    `json:"status"`
	ActorID               string    `json:"actorId"`
}

const proxyGrantColumns = `g.id,g.patient_id,g.caregiver_ref,g.relationship,g.scopes,g.verification_method,g.verification_reference,g.granted_at,g.expires_at,g.version,
 CASE WHEN g.revoked_at IS NOT NULL THEN 'revoked' WHEN g.suspended THEN 'suspended' WHEN g.expires_at<=clock_timestamp() THEN 'expired' ELSE 'active' END,g.staff_id::text`

func scanProxyGrant(row pgx.Row) (g proxyGrant, err error) {
	err = row.Scan(&g.ID, &g.PatientID, &g.Caregiver, &g.Relationship, &g.Scopes, &g.VerificationMethod, &g.VerificationReference, &g.GrantedAt, &g.ExpiresAt, &g.Version, &g.Status, &g.ActorID)
	return
}

var caregiverRef = regexp.MustCompile(`^Demo Caregiver [0-9]{4}$`)

// A real installation names the caregiver instead of using a placeholder code.
func validCaregiverName(name string) bool {
	n := len([]rune(strings.TrimSpace(name)))
	return name == strings.TrimSpace(name) && n >= 2 && n <= 80 && !strings.ContainsFunc(name, unicode.IsControl)
}

var proxyRelationships = []string{"parent", "guardian", "spouse", "adult_child", "other_authorised"}
var proxyVerifications = []string{"identity_document", "court_order", "signed_consent", "facility_record"}
var proxyScopes = []string{"appointments", "appointment_events"}

func minorProxy(relationship string) bool {
	return relationship == "parent" || relationship == "guardian"
}

// Staff verify a caregiver against evidence and record the terms. The grant is
// never derived from a phone number, and parent or guardian authority cannot
// outlive the patient's 18th birthday.
func (a app) createProxyGrant(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 32)
	key, instance := r.Header.Get("Idempotency-Key"), r.Header.Get("Demo-Instance")
	var input struct {
		Caregiver, Relationship, VerificationMethod, VerificationReference, ExpiresAt string
		Scopes                                                                        []string
	}
	if !decode(w, r, &input) {
		return
	}
	if err != nil || id < 1 || instance == "" || !requestKey.MatchString(key) {
		problem(w, 400, "Select the current patient and provide a request key.")
		return
	}
	input.VerificationReference = strings.TrimSpace(input.VerificationReference)
	expires, perr := time.Parse(time.RFC3339, input.ExpiresAt)
	scopes := slices.Clone(input.Scopes)
	slices.Sort(scopes)
	scopes = slices.Compact(scopes)
	switch {
	case !caregiverRef.MatchString(input.Caregiver) && !(a.real && validCaregiverName(input.Caregiver)):
		problem(w, 400, "Select a verified caregiver.")
	case !slices.Contains(proxyRelationships, input.Relationship):
		problem(w, 400, "Select the caregiver's relationship.")
	case !slices.Contains(proxyVerifications, input.VerificationMethod) || len(input.VerificationReference) < 1 || len(input.VerificationReference) > 200:
		problem(w, 400, "Record how the caregiver's authority was verified, with a reference of 1–200 bytes.")
	case len(scopes) < 1 || len(scopes) > len(proxyScopes) || slices.ContainsFunc(scopes, func(s string) bool { return !slices.Contains(proxyScopes, s) }):
		problem(w, 400, "Select what the caregiver may see.")
	case perr != nil || !expires.After(time.Now()) || expires.After(time.Now().Add(proxyMaxGrantTerm)):
		problem(w, 400, "Set an expiry in the future and within one year.")
	default:
		a.storeProxyGrant(w, r, id, key, instance, input.Caregiver, input.Relationship, input.VerificationMethod, input.VerificationReference, scopes, expires.UTC())
	}
}

func (a app) storeProxyGrant(w http.ResponseWriter, r *http.Request, id int64, key, instance, caregiver, relationship, method, reference string, scopes []string, expires time.Time) {
	ctx := r.Context()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback(ctx)
	if !checkDemoInstance(w, r, tx, instance) || !a.authorizeStaffWrite(w, r, tx, receptionWrite) {
		return
	}
	var birth *time.Time
	var temporary bool
	err = tx.QueryRow(ctx, `SELECT birth_date::timestamptz,is_temporary FROM patients WHERE id=$1 FOR SHARE`, id).Scan(&birth, &temporary)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Patient not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	actor := requestStaffPrincipal(r).StaffID
	saved, err := scanProxyGrant(tx.QueryRow(ctx, `SELECT `+proxyGrantColumns+` FROM proxy_grants g WHERE g.instance_id=$1::text::uuid AND g.staff_id=$2::text::uuid AND g.request_key=$3`, instance, actor, key))
	if err == nil {
		if saved.PatientID != id || saved.Caregiver != caregiver || saved.Relationship != relationship || saved.VerificationMethod != method ||
			saved.VerificationReference != reference || !slices.Equal(saved.Scopes, scopes) || !saved.ExpiresAt.Equal(expires) {
			problem(w, 409, "This grant key was already used for different details.")
			return
		}
		respond(w, 200, saved)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	if temporary {
		problem(w, 409, "Reconcile this temporary chart before granting caregiver access.")
		return
	}
	if minorProxy(relationship) {
		if birth == nil {
			problem(w, 409, "Record the patient's birth date before granting parent or guardian access.")
			return
		}
		// Calendar date in the facility zone; the grant must end before the patient turns 18.
		y, m, d := birth.Date()
		adult := time.Date(y+proxyAdultAge, m, d, 0, 0, 0, 0, a.zone)
		if !time.Now().Before(adult) {
			problem(w, 400, "This patient is 18 or older, so parent or guardian access does not apply.")
			return
		}
		if expires.After(adult) {
			problem(w, 400, "Parent or guardian access must end before the patient's 18th birthday ("+adult.Format(time.DateOnly)+").")
			return
		}
	}
	grant, err := scanProxyGrant(tx.QueryRow(ctx, `WITH g AS (INSERT INTO proxy_grants(patient_id,caregiver_ref,relationship,scopes,verification_method,verification_reference,expires_at,staff_id,instance_id,request_key)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8::text::uuid,$9::text::uuid,$10) RETURNING *) SELECT `+proxyGrantColumns+` FROM g`,
		id, caregiver, relationship, scopes, method, reference, expires, actor, instance, key))
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		problem(w, 409, "This caregiver already has a grant for the patient. Revoke it before granting again.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if _, err = tx.Exec(ctx, `INSERT INTO proxy_grant_events(grant_id,version,action,reason,staff_id,instance_id,request_key) VALUES($1,1,'granted',$2,$3::text::uuid,$4::text::uuid,$5)`,
		grant.ID, "Verified by "+method+": "+reference, actor, instance, key); err != nil {
		databaseError(w, err)
		return
	}
	requestID, err := auditReceptionWrite(r, tx, "proxy.grant", id)
	if err != nil {
		databaseError(w, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		databaseError(w, err)
		return
	}
	setAuditRequestID(w, requestID)
	respond(w, 201, grant)
}

func (a app) proxyGrants(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 32)
	if err != nil || id < 1 {
		problem(w, 400, "Select a patient.")
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT `+proxyGrantColumns+` FROM proxy_grants g JOIN demo_instance d ON d.id=g.instance_id WHERE g.patient_id=$1 ORDER BY g.id`, id)
	if err != nil {
		databaseError(w, err)
		return
	}
	data, err := pgx.CollectRows(rows, pgx.RowToStructByPos[proxyGrant])
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, append([]proxyGrant{}, data...))
}

// Suspension records a disputed or doubtful authority; revocation is final.
// Either one bumps the version, which kills every outstanding access token.
func (a app) changeProxyGrant(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	key, instance := r.Header.Get("Idempotency-Key"), r.Header.Get("Demo-Instance")
	var input struct{ Action, Reason string }
	if !decode(w, r, &input) {
		return
	}
	input.Reason = strings.TrimSpace(input.Reason)
	if err != nil || id < 1 || instance == "" || !requestKey.MatchString(key) {
		problem(w, 400, "Select the current grant and provide a request key.")
		return
	}
	event := map[string]string{"suspend": "suspended", "reinstate": "reinstated", "revoke": "revoked"}[input.Action]
	if event == "" || len(input.Reason) < 1 || len(input.Reason) > 500 {
		problem(w, 400, "Choose suspend, reinstate or revoke and give a reason of 1–500 bytes.")
		return
	}
	ctx := r.Context()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback(ctx)
	if !checkDemoInstance(w, r, tx, instance) || !a.authorizeStaffWrite(w, r, tx, receptionWrite) {
		return
	}
	var patientID int64
	var suspended, revoked bool
	err = tx.QueryRow(ctx, `SELECT patient_id,suspended,revoked_at IS NOT NULL FROM proxy_grants WHERE id=$1 FOR UPDATE`, id).Scan(&patientID, &suspended, &revoked)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Grant not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	view := func() (proxyGrant, error) {
		return scanProxyGrant(tx.QueryRow(ctx, `SELECT `+proxyGrantColumns+` FROM proxy_grants g WHERE g.id=$1`, id))
	}
	actor := requestStaffPrincipal(r).StaffID
	var priorGrant int64
	var priorAction, priorReason string
	err = tx.QueryRow(ctx, `SELECT grant_id,action,reason FROM proxy_grant_events WHERE instance_id=$1::text::uuid AND staff_id=$2::text::uuid AND request_key=$3`, instance, actor, key).Scan(&priorGrant, &priorAction, &priorReason)
	if err == nil {
		if priorGrant != id || priorAction != event || priorReason != input.Reason {
			problem(w, 409, "This change key was already used for different details.")
			return
		}
		g, verr := view()
		if verr != nil {
			databaseError(w, verr)
			return
		}
		respond(w, 200, g)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	if event == "reinstated" && !a.authorizeStaffWrite(w, r, tx, identityResolve) {
		return
	}
	if revoked || (event == "suspended" && suspended) || (event == "reinstated" && !suspended) {
		problem(w, 409, "That change does not apply to the grant's current state.")
		return
	}
	var version int
	err = tx.QueryRow(ctx, `UPDATE proxy_grants SET version=version+1,
 suspended=CASE WHEN $2='suspended' THEN true WHEN $2='reinstated' THEN false ELSE suspended END,
 revoked_at=CASE WHEN $2='revoked' THEN clock_timestamp() ELSE revoked_at END WHERE id=$1 RETURNING version`, id, event).Scan(&version)
	if err == nil {
		_, err = tx.Exec(ctx, `INSERT INTO proxy_grant_events(grant_id,version,action,reason,staff_id,instance_id,request_key) VALUES($1,$2,$3,$4,$5::text::uuid,$6::text::uuid,$7)`,
			id, version, event, input.Reason, actor, instance, key)
	}
	if err == nil {
		_, err = tx.Exec(ctx, `DELETE FROM proxy_access_tokens WHERE grant_id=$1`, id)
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	g, err := view()
	if err != nil {
		databaseError(w, err)
		return
	}
	requestID, err := auditReceptionWrite(r, tx, "proxy.change", patientID)
	if err != nil {
		databaseError(w, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		databaseError(w, err)
		return
	}
	setAuditRequestID(w, requestID)
	respond(w, 201, g)
}

func (a app) proxyGrantEvents(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		problem(w, 400, "Select a grant.")
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT e.id,e.grant_id,e.version,e.action,e.reason,e.staff_id::text,e.recorded_at FROM proxy_grant_events e JOIN demo_instance d ON d.id=e.instance_id WHERE e.grant_id=$1 ORDER BY e.id`, id)
	if err != nil {
		databaseError(w, err)
		return
	}
	type event struct {
		ID         int64     `json:"id"`
		GrantID    int64     `json:"grantId"`
		Version    int       `json:"version"`
		Action     string    `json:"action"`
		Reason     string    `json:"reason"`
		ActorID    string    `json:"actorId"`
		RecordedAt time.Time `json:"recordedAt"`
	}
	data, err := pgx.CollectRows(rows, pgx.RowToStructByPos[event])
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, append([]event{}, data...))
}

// proxyLive is the single definition of a usable grant. Issuing and redeeming
// both apply it, so a change takes effect on the next request.
const proxyLive = `g.revoked_at IS NULL AND NOT g.suspended AND g.expires_at>clock_timestamp()
 AND (g.relationship NOT IN ('parent','guardian') OR (p.birth_date IS NOT NULL AND (p.birth_date + interval '18 years')::date > (clock_timestamp() AT TIME ZONE $%d::text)::date))`

func (a app) issueProxyToken(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	instance := r.Header.Get("Demo-Instance")
	var input struct{ Scope string }
	if !decode(w, r, &input) {
		return
	}
	if err != nil || id < 1 || !slices.Contains(proxyScopes, input.Scope) {
		problem(w, 400, "Select a grant and a scope.")
		return
	}
	ctx := r.Context()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback(ctx)
	if !checkDemoInstance(w, r, tx, instance) || !a.authorizeStaffWrite(w, r, tx, receptionWrite) {
		return
	}
	var patientID int64
	var version int
	var scopes []string
	var live bool
	var expires time.Time
	err = tx.QueryRow(ctx, `SELECT g.patient_id,g.version,g.scopes,g.expires_at,(`+strings.Replace(proxyLive, "%d", "1", 1)+`)
 FROM proxy_grants g JOIN patients p ON p.id=g.patient_id WHERE g.id=$2 FOR SHARE OF g`, syntheticFacilityZone, id).Scan(&patientID, &version, &scopes, &expires, &live)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Grant not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if !live {
		problem(w, 409, "This grant is not active.")
		return
	}
	if !slices.Contains(scopes, input.Scope) {
		problem(w, 403, "That scope was not granted.")
		return
	}
	raw := make([]byte, 32)
	if _, err = rand.Read(raw); err != nil {
		problem(w, 500, "Could not issue access.")
		return
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	digest := sha256.Sum256([]byte(token))
	expiry := time.Now().Add(proxyTokenLifetime)
	if expires.Before(expiry) {
		expiry = expires
	}
	actor := requestStaffPrincipal(r).StaffID
	if _, err = tx.Exec(ctx, `INSERT INTO proxy_access_tokens(token_hash,grant_id,grant_version,scope,staff_id,instance_id,expires_at)
 SELECT $1,$2,$3,$4,$5::text::uuid,id,$6 FROM demo_instance WHERE singleton`, digest[:], id, version, input.Scope, actor, expiry); err != nil {
		databaseError(w, err)
		return
	}
	requestID, err := auditReceptionWrite(r, tx, "proxy.issue_access", patientID)
	if err != nil {
		databaseError(w, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		databaseError(w, err)
		return
	}
	setAuditRequestID(w, requestID)
	respond(w, 201, map[string]any{"token": token, "scope": input.Scope, "grantVersion": version, "expiresAt": expiry.UTC()})
}

// The patient comes only from the grant behind the token, never from the request.
// Every failure is the same answer so the response does not reveal why.
func (a app) proxyPatient(w http.ResponseWriter, r *http.Request, scope string) (int64, bool) {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if ok {
		digest := sha256.Sum256([]byte(token))
		var patientID int64
		err := a.db.QueryRow(r.Context(), `SELECT g.patient_id FROM proxy_access_tokens t
 JOIN proxy_grants g ON g.id=t.grant_id JOIN patients p ON p.id=g.patient_id JOIN demo_instance d ON d.id=t.instance_id
 WHERE t.token_hash=$1 AND t.scope=$2 AND t.expires_at>clock_timestamp() AND t.grant_version=g.version AND $2=ANY(g.scopes) AND `+
			strings.Replace(proxyLive, "%d", "3", 1), digest[:], scope, syntheticFacilityZone).Scan(&patientID)
		if err == nil {
			return patientID, true
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			databaseError(w, err)
			return 0, false
		}
	}
	w.Header().Set("WWW-Authenticate", "Bearer")
	problem(w, 401, "Access is not available.")
	return 0, false
}

func (a app) proxyAppointments(w http.ResponseWriter, r *http.Request) {
	patientID, ok := a.proxyPatient(w, r, "appointments")
	if !ok {
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT id,service,starts_at,status FROM appointments WHERE patient_id=$1 AND NOT sensitive ORDER BY starts_at,id`, patientID)
	if err != nil {
		databaseError(w, err)
		return
	}
	type row struct {
		ID       int       `json:"id"`
		Service  string    `json:"service"`
		StartsAt time.Time `json:"startsAt"`
		Status   string    `json:"status"`
	}
	data, err := pgx.CollectRows(rows, pgx.RowToStructByPos[row])
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, append([]row{}, data...))
}

func (a app) proxyAppointmentEvents(w http.ResponseWriter, r *http.Request) {
	patientID, ok := a.proxyPatient(w, r, "appointment_events")
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 32)
	if err != nil || id < 1 {
		problem(w, 404, "Appointment not found.")
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT e.status,e.recorded_at FROM appointment_events e JOIN appointments a ON a.id=e.appointment_id
 WHERE a.id=$1 AND a.patient_id=$2 AND NOT a.sensitive ORDER BY e.id`, id, patientID)
	if err != nil {
		databaseError(w, err)
		return
	}
	type row struct {
		Status     string    `json:"status"`
		RecordedAt time.Time `json:"recordedAt"`
	}
	data, err := pgx.CollectRows(rows, pgx.RowToStructByPos[row])
	if err != nil {
		databaseError(w, err)
		return
	}
	if len(data) == 0 {
		problem(w, 404, "Appointment not found.")
		return
	}
	respond(w, 200, data)
}

// Marking an encounter sensitive removes it from every caregiver view. It is a
// flag that any receptionist can set; only an identity steward can clear it.
func (a app) setAppointmentSensitivity(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 32)
	instance := r.Header.Get("Demo-Instance")
	var input struct{ Sensitive *bool }
	if !decode(w, r, &input) {
		return
	}
	if err != nil || id < 1 || input.Sensitive == nil {
		problem(w, 400, "Select an appointment and say whether it is sensitive.")
		return
	}
	ctx := r.Context()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback(ctx)
	if !checkDemoInstance(w, r, tx, instance) || !a.authorizeStaffWrite(w, r, tx, receptionWrite) {
		return
	}
	if !*input.Sensitive && !a.authorizeStaffWrite(w, r, tx, identityResolve) {
		return
	}
	tag, err := tx.Exec(ctx, `UPDATE appointments SET sensitive=$2 WHERE id=$1`, id, *input.Sensitive)
	if err != nil {
		databaseError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		problem(w, 404, "Appointment not found.")
		return
	}
	requestID, err := auditReceptionWrite(r, tx, "appointment.sensitivity", id)
	if err != nil {
		databaseError(w, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		databaseError(w, err)
		return
	}
	setAuditRequestID(w, requestID)
	respond(w, 200, map[string]any{"id": id, "sensitive": *input.Sensitive})
}
