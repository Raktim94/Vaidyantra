package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const staffCookie = "__Host-vaidyantra-staff"
const sessionLifetime = 8 * time.Hour

type permission string

const (
	receptionRead       permission = "reception.read"
	visitProgress       permission = "visit.progress"
	nursingObsRead      permission = "nursing.observations.read"
	nursingObsWrite     permission = "nursing.observations.write"
	nursingHandoffs     permission = "nursing.handoffs"
	facilityClockRead   permission = "facility.clock.read"
	receptionWrite      permission = "reception.write"
	scheduleRead        permission = "schedule.read"
	schedulePublish     permission = "schedule.publish"
	staffSelf           permission = "staff.self"
	intervalRead        permission = "emergency.intervals.read"
	emergencyWork       permission = "emergency.work"
	sendoutRead         permission = "sendout.read"
	sendoutWrite        permission = "sendout.write"
	criticalAcknowledge permission = "lab.acknowledge"
	incidentWork        permission = "incident.work"
	equipmentRead       permission = "equipment.read"
	equipmentCheck      permission = "equipment.check"
	equipmentManage     permission = "equipment.manage"
	serviceWork         permission = "service.work"
	identityResolve     permission = "identity.resolve"
	inventoryRead       permission = "inventory.read"
	stockWriteoff       permission = "inventory.writeoff"
	inventoryWrite      permission = "inventory.write"
	clinicalRead        permission = "clinical.read"
	clinicalWrite       permission = "clinical.write"
	labRead             permission = "lab.read"
	labOrder            permission = "lab.order"
	labResult           permission = "lab.result"
	pharmacyRead        permission = "pharmacy.read"
	staffManage         permission = "staff.manage"
	bedRead             permission = "bed.read"
	bedManage           permission = "bed.manage"      // the bed manager: admit, reserve, restrict beds
	bedWard             permission = "bed.ward"        // the receiving ward: review, accept, place, discharge
	bedClean            permission = "bed.clean"       // complete cleaning in the selected ward department
	operationsRead      permission = "operations.read" // department figures for managers; held by facility_admin only
)

type staffPrincipal struct {
	StaffID    string    `json:"staffId"`
	FacilityID string    `json:"facilityId"`
	Role       string    `json:"role"`
	ExpiresAt  time.Time `json:"expiresAt"`
	// An administrator-issued password must be replaced before anything else.
	MustChangePassword bool `json:"mustChangePassword"`
	instanceID         string
	AssignmentID       string `json:"assignmentId"`
}

type staffPrincipalKey struct{}

// A staff write must carry the complete identity and grant returned by the
// session lookup, so its audit record can identify the authorization used.
func (p staffPrincipal) hasAuditIdentity() bool {
	return strings.TrimSpace(p.StaffID) != "" && strings.TrimSpace(p.FacilityID) != "" &&
		strings.TrimSpace(p.instanceID) != "" && strings.TrimSpace(p.AssignmentID) != ""
}

func requestStaffPrincipal(r *http.Request) staffPrincipal {
	principal, _ := r.Context().Value(staffPrincipalKey{}).(staffPrincipal)
	return principal
}

// Recheck password state after acquiring the session and account locks: an
// administrator may have required a password change after middleware ran.
func (p staffPrincipal) mayUsePermission(required permission) bool {
	return (required == staffSelf || !p.MustChangePassword) && p.allows(required)
}

func (p staffPrincipal) allows(required permission) bool {
	if required == nursingObsRead {
		return p.Role == "nurse" || p.Role == "doctor"
	}
	if required == nursingObsWrite {
		return p.Role == "nurse"
	}
	if required == intervalRead {
		return p.Role == "facility_admin" || p.allows(emergencyWork)
	}
	if required == emergencyWork {
		return p.Role == "doctor" || p.Role == "nurse" || p.Role == "receptionist"
	}
	if required == equipmentManage {
		return p.Role == "facility_admin"
	}
	if required == equipmentCheck {
		return p.allows(equipmentManage) || p.allows(serviceWork) || p.Role == "lab_technician"
	}
	if required == incidentWork || required == equipmentRead {
		return p.Role != "" && p.allows(staffSelf)
	}
	if required == serviceWork {
		return p.Role == "doctor" || p.Role == "nurse" || p.Role == "housekeeping"
	}
	switch p.Role {
	case "facility_admin":
		// Runs the facility: staff, policy, reception, stores. Clinical notes stay with doctors.
		return required == receptionRead || required == receptionWrite || required == scheduleRead || required == schedulePublish || required == staffSelf || required == identityResolve || required == inventoryRead || required == inventoryWrite || required == stockWriteoff || required == staffManage || required == operationsRead || required == bedRead || required == bedManage
	case "receptionist":
		return required == receptionRead || required == receptionWrite || required == scheduleRead || required == staffSelf
	case "reception_viewer":
		return required == receptionRead || required == scheduleRead || required == staffSelf
	case "doctor":
		// A clinician sees today's reception progress and signs visit notes for handed-off visits.
		// Reception cannot read or write those notes.
		return required == visitProgress || required == scheduleRead || required == staffSelf || required == clinicalRead || required == clinicalWrite || required == labRead || required == labOrder || required == sendoutRead || required == criticalAcknowledge
	case "nurse":
		return required == nursingHandoffs || required == facilityClockRead || required == staffSelf || required == bedRead || required == bedWard || required == bedClean
	case "bed_manager":
		return required == staffSelf || required == bedRead || required == bedManage
	case "housekeeping":
		return required == staffSelf || required == bedClean
	case "pharmacist":
		return required == staffSelf || required == pharmacyRead
	case "lab_technician":
		return required == staffSelf || required == labRead || required == labResult || required == sendoutRead || required == sendoutWrite
	case "identity_steward":
		// Everything a receptionist can do, plus identity decisions a receptionist cannot make.
		return required == receptionRead || required == receptionWrite || required == scheduleRead || required == staffSelf || required == identityResolve
	case "stores_manager":
		return required == inventoryRead || required == inventoryWrite || required == stockWriteoff || required == staffSelf
	case "stores_viewer":
		return required == inventoryRead || required == staffSelf
	case "scheduling_admin":
		return required == scheduleRead || required == schedulePublish || required == staffSelf
	default:
		return false
	}
}

func sessionDigest(token string) [32]byte { return sha256.Sum256([]byte(token)) }
func csrfToken(token string) string {
	digest := sha256.Sum256([]byte("vaidyantra-csrf:" + token))
	return base64.RawURLEncoding.EncodeToString(digest[:])
}

// Internal issuance boundary: call only after verifying the selected IdP's identity
// and mapping its issuer/subject to a server-owned staff account. No HTTP route
// accepts a staff ID or role to create sessions.
func (a app) createStaffSession(ctx context.Context, issuer, subject string) (string, error) {
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(random[:])
	digest := sessionDigest(token)
	command, err := a.db.Exec(ctx, `INSERT INTO staff_sessions (token_hash, staff_id, facility_id, grant_id, instance_id, account_generation, expires_at)
 SELECT $1, s.id, g.facility_id, g.id, i.id, s.session_generation, clock_timestamp() + $4::bigint * interval '1 second'
 FROM staff_accounts s JOIN staff_grants g ON g.staff_id = s.id
 JOIN staff_facility f ON f.id = g.facility_id CROSS JOIN demo_instance i
 WHERE s.issuer = $2 AND s.subject = $3 AND s.enabled AND g.is_primary AND g.active AND i.singleton AND f.singleton`, digest[:], issuer, subject, int64(sessionLifetime.Seconds()))
	if err != nil {
		return "", err
	}
	if command.RowsAffected() != 1 {
		return "", pgx.ErrNoRows
	}
	return token, nil
}

func staffSessionCookie(token string) *http.Cookie {
	return &http.Cookie{Name: staffCookie, Value: token, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: int(sessionLifetime.Seconds())}
}

// Browsers only keep a Secure cookie over HTTPS or on localhost. A clinic server
// reached over plain HTTP on the local network gets the same cookie without the
// Secure/__Host- prefix; put the app behind HTTPS (see docs) for anything wider.
const staffCookiePlain = "vaidyantra-staff"

func secureRequest(r *http.Request) bool {
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		return true
	}
	host := r.Host
	if value, _, err := net.SplitHostPort(host); err == nil {
		host = value
	}
	return host == "localhost" || host == "127.0.0.1" || host == "::1" || host == "[::1]"
}

func staffSessionCookieFor(r *http.Request, token string) *http.Cookie {
	if secureRequest(r) {
		return staffSessionCookie(token)
	}
	return &http.Cookie{Name: staffCookiePlain, Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: int(sessionLifetime.Seconds())}
}

func requestSessionToken(r *http.Request) string {
	// Ambiguous duplicate cookies must not select an arbitrary credential.
	cookies := append(r.CookiesNamed(staffCookie), r.CookiesNamed(staffCookiePlain)...)
	if len(cookies) != 1 {
		return ""
	}
	token := cookies[0].Value
	decoded, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(decoded) != 32 || base64.RawURLEncoding.EncodeToString(decoded) != token {
		return ""
	}
	return token
}

func (a app) staffSession(r *http.Request) (staffPrincipal, string, error) {
	return readStaffSession(r, a.db, false)
}

func readStaffSession(r *http.Request, db rowQuerier, lock bool) (staffPrincipal, string, error) {
	var principal staffPrincipal
	token := requestSessionToken(r)
	if token == "" {
		return principal, "", pgx.ErrNoRows
	}
	digest := sessionDigest(token)
	query := `SELECT s.staff_id::text, s.facility_id::text, g.role, s.expires_at, a.must_change_password, s.instance_id::text, g.id::text
 FROM staff_sessions s JOIN staff_accounts a ON a.id = s.staff_id
 JOIN staff_grants g ON g.id = s.grant_id AND g.staff_id = s.staff_id AND g.facility_id = s.facility_id
 JOIN staff_facility f ON f.id = s.facility_id CROSS JOIN demo_instance i
 WHERE s.token_hash = $1 AND s.revoked_at IS NULL AND s.expires_at > clock_timestamp()
 AND a.enabled AND g.active AND s.account_generation = a.session_generation AND f.singleton AND i.singleton AND s.instance_id = i.id`
	if lock {
		query += " FOR SHARE OF a, g, s"
	}
	err := db.QueryRow(r.Context(), query, digest[:]).Scan(
		&principal.StaffID, &principal.FacilityID, &principal.Role, &principal.ExpiresAt, &principal.MustChangePassword, &principal.instanceID, &principal.AssignmentID)
	return principal, token, err
}

// Keep the session and grant stable until the governed write commits.
func (a app) authorizeStaffWrite(w http.ResponseWriter, r *http.Request, tx pgx.Tx, required permission) bool {
	if !a.staffAccess {
		return true
	}
	expected := requestStaffPrincipal(r)
	if !expected.hasAuditIdentity() {
		problem(w, 401, "A current staff session is required.")
		return false
	}
	current, _, err := readStaffSession(r, tx, true)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 401, "A current staff session is required.")
		return false
	}
	if err != nil {
		databaseError(w, err)
		return false
	}
	if current.StaffID != expected.StaffID || current.FacilityID != expected.FacilityID ||
		current.instanceID != expected.instanceID || current.AssignmentID != expected.AssignmentID || current.Role != expected.Role || !current.mayUsePermission(required) {
		problem(w, 403, "This staff role cannot perform this action.")
		return false
	}
	return true
}

func (a app) requireStaff(required permission, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.staffAccess {
			next(w, r)
			return
		}
		principal, token, err := a.staffSession(r)
		if errors.Is(err, pgx.ErrNoRows) {
			problem(w, 401, "A current staff session is required.")
			return
		}
		if err != nil {
			databaseError(w, err)
			return
		}
		if !principal.allows(required) && !(required == visitProgress && principal.allows(receptionRead)) && !(required == nursingHandoffs && (principal.allows(visitProgress) || principal.allows(receptionRead))) && !(required == facilityClockRead && principal.allows(scheduleRead)) {
			problem(w, 403, "This staff role cannot perform this action.")
			return
		}
		if principal.MustChangePassword && required != staffSelf {
			problem(w, 403, "Change your temporary password before continuing.")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			expected := csrfToken(token)
			if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-CSRF-Token")), []byte(expected)) != 1 {
				problem(w, 403, "A valid session CSRF token is required.")
				return
			}
		}
		r = r.WithContext(context.WithValue(r.Context(), staffPrincipalKey{}, principal))
		next(w, r)
	}
}

func (a app) currentStaff(w http.ResponseWriter, r *http.Request) {
	if !a.staffAccess {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	principal, token, err := a.staffSession(r)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 401, "A current staff session is required.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	var facility, display *string
	_ = a.db.QueryRow(r.Context(), `SELECT f.name, s.display_name FROM staff_facility f, staff_accounts s WHERE f.singleton AND s.id=$1::text::uuid`, principal.StaffID).Scan(&facility, &display)
	// The demo has nurses with and without a ward; do not offer beds to one without.
	noBeds := false
	if a.demoSignIn && principal.Role == "nurse" {
		_ = a.db.QueryRow(r.Context(), `SELECT NOT EXISTS(SELECT 1 FROM staff_grants g JOIN facility_departments d ON d.id=g.department_id WHERE g.id=$1::text::uuid AND d.kind='inpatient')`, principal.AssignmentID).Scan(&noBeds)
	}
	respond(w, 200, struct {
		staffPrincipal
		CSRFToken    string  `json:"csrfToken"`
		Instance     string  `json:"instance"`
		FacilityName *string `json:"facilityName"`
		DisplayName  *string `json:"displayName"`
		NoBeds       bool    `json:"noBeds,omitempty"`
	}{principal, csrfToken(token), principal.instanceID, facility, display, noBeds})
}

func (a app) logoutStaff(w http.ResponseWriter, r *http.Request) {
	digest := sessionDigest(requestSessionToken(r))
	if _, err := a.db.Exec(r.Context(), "UPDATE staff_sessions SET revoked_at = clock_timestamp() WHERE token_hash = $1 AND revoked_at IS NULL", digest[:]); err != nil {
		databaseError(w, err)
		return
	}
	expireStaffCookies(w)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

// Clear both variants: a browser can retain a cookie from an earlier transport.
func expireStaffCookies(w http.ResponseWriter) {
	for _, cookie := range []*http.Cookie{
		staffSessionCookie(""),
		{Name: staffCookiePlain, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode},
	} {
		cookie.MaxAge = -1
		cookie.Expires = time.Unix(1, 0)
		http.SetCookie(w, cookie)
	}
}
