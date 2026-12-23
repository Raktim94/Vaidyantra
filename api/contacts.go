package main

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

var phoneNumber = regexp.MustCompile(`^\+?[0-9]{7,15}$`)

// samePhoneSQL drops "+" and an Indian country code, so both spellings of one number match.
func samePhoneSQL(value string) string {
	return `regexp_replace(` + value + `, '^[+]?(91(?=[0-9]{10}$))?', '')`
}

func normalizePhone(v string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(" -().", r) {
			return -1
		}
		return r
	}, strings.TrimSpace(v))
}

type patientContact struct {
	ID           int64     `json:"id"`
	PatientID    int64     `json:"patientId"`
	Phone        string    `json:"phone"`
	Relationship string    `json:"relationship"`
	RecordedAt   time.Time `json:"recordedAt"`
	// Status is current, removed or replaced. A retired number stays on record.
	Status     string     `json:"status"`
	Reason     *string    `json:"reason"`
	ResolvedAt *time.Time `json:"resolvedAt"`
}

// contactSelect reads a contact with the single event that retired it, if any.
const contactSelect = `SELECT c.id,c.patient_id,c.value,c.relationship,c.recorded_at,COALESCE(e.kind,'current'),e.reason,e.recorded_at
 FROM patient_contacts c LEFT JOIN patient_contact_events e ON e.contact_id=c.id `
const contactColumns = `id,patient_id,value,relationship,recorded_at`

// A contact reaches a person; it never identifies or authorizes access to a
// chart. Several patients may legitimately share one number.
func (a app) addPatientContact(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 32)
	key, instance := r.Header.Get("Idempotency-Key"), r.Header.Get("Demo-Instance")
	var input struct{ Phone, Relationship string }
	if !decode(w, r, &input) {
		return
	}
	phone := normalizePhone(input.Phone)
	if err != nil || id < 1 || instance == "" || !requestKey.MatchString(key) {
		problem(w, 400, "Select the current patient and provide a request key.")
		return
	}
	if !phoneNumber.MatchString(phone) {
		problem(w, 400, "Enter a phone number of 7–15 digits, optionally starting with +.")
		return
	}
	switch input.Relationship {
	case "self", "parent", "guardian", "spouse", "child", "other":
	default:
		problem(w, 400, "Select who the number belongs to.")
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
	var exists bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM patients WHERE id=$1)`, id).Scan(&exists); err != nil {
		databaseError(w, err)
		return
	}
	if !exists {
		problem(w, 404, "Patient not found.")
		return
	}
	actor := requestStaffPrincipal(r).StaffID
	var saved patientContact
	err = tx.QueryRow(ctx, contactSelect+`WHERE c.instance_id=$1::text::uuid AND c.staff_id=$2::text::uuid AND c.request_key=$3`, instance, actor, key).
		Scan(&saved.ID, &saved.PatientID, &saved.Phone, &saved.Relationship, &saved.RecordedAt, &saved.Status, &saved.Reason, &saved.ResolvedAt)
	if err == nil {
		if saved.PatientID != id || saved.Phone != phone || saved.Relationship != input.Relationship {
			problem(w, 409, "This contact key was already used for different details.")
			return
		}
		respond(w, 200, saved)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	saved, err = insertContact(ctx, tx, id, phone, input.Relationship, actor, instance, key)
	if errors.Is(err, errContactExists) {
		problem(w, 409, "This patient already has that number.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	requestID, err := auditReceptionWrite(r, tx, "patient.add_contact", id)
	if err != nil {
		databaseError(w, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		databaseError(w, err)
		return
	}
	setAuditRequestID(w, requestID)
	respond(w, 201, saved)
}

func (a app) patientContacts(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 32)
	if err != nil || id < 1 {
		problem(w, 400, "Select a patient.")
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT c.id,c.patient_id,c.value,c.relationship,c.recorded_at,COALESCE(e.kind,'current'),e.reason,e.recorded_at FROM patient_contacts c LEFT JOIN patient_contact_events e ON e.contact_id=c.id JOIN demo_instance d ON d.id=c.instance_id WHERE c.patient_id=$1 ORDER BY c.id`, id)
	if err != nil {
		databaseError(w, err)
		return
	}
	data, err := pgx.CollectRows(rows, pgx.RowToStructByPos[patientContact])
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, append([]patientContact{}, data...))
}

// Lookup returns every patient sharing the number, as id and alias only. It
// never selects one chart on the caller's behalf, and exposes no clinical or
// appointment data; staff must confirm the person with another identifier.
func (a app) lookupByPhone(w http.ResponseWriter, r *http.Request) {
	phone := normalizePhone(r.URL.Query().Get("phone"))
	if !phoneNumber.MatchString(phone) {
		problem(w, 400, "Enter a phone number of 7–15 digits, optionally starting with +.")
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT p.id,p.alias FROM patient_contacts c JOIN patients p ON p.id=c.patient_id JOIN demo_instance d ON d.id=c.instance_id
 WHERE c.kind='phone' AND c.value=$1 AND NOT EXISTS (SELECT 1 FROM patient_contact_events e WHERE e.contact_id=c.id) ORDER BY p.id LIMIT 20`, phone)
	if err != nil {
		databaseError(w, err)
		return
	}
	type candidate struct {
		ID    int    `json:"id"`
		Alias string `json:"alias"`
	}
	matches, err := pgx.CollectRows(rows, pgx.RowToStructByPos[candidate])
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, struct {
		Shared     bool        `json:"shared"`
		Candidates []candidate `json:"candidates"`
	}{len(matches) > 1, append([]candidate{}, matches...)})
}

var errContactExists = errors.New("contact exists")

// insertContact records a current number. A patient has at most one current row
// per number, but a retired number can be recorded again.
func insertContact(ctx context.Context, tx pgx.Tx, patientID int64, phone, relationship, actor, instance, key string) (patientContact, error) {
	saved := patientContact{Status: "current"}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('contact:' || $1::bigint::text || ':phone:' || $2::text))`, patientID, phone); err != nil {
		return saved, err
	}
	var current bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM patient_contacts c WHERE c.patient_id=$1 AND c.kind='phone' AND `+samePhoneSQL("c.value")+`=`+samePhoneSQL("$2::text")+`
 AND NOT EXISTS (SELECT 1 FROM patient_contact_events e WHERE e.contact_id=c.id))`, patientID, phone).Scan(&current); err != nil {
		return saved, err
	}
	if current {
		return saved, errContactExists
	}
	err := tx.QueryRow(ctx, `INSERT INTO patient_contacts(patient_id,kind,value,relationship,staff_id,instance_id,request_key)
 VALUES($1,'phone',$2,$3,$4::text::uuid,$5::text::uuid,$6) RETURNING `+contactColumns,
		patientID, phone, relationship, actor, instance, key).Scan(&saved.ID, &saved.PatientID, &saved.Phone, &saved.Relationship, &saved.RecordedAt)
	return saved, err
}

type contactRetirement struct {
	Retired     patientContact  `json:"retired"`
	Replacement *patientContact `json:"replacement"`
}

// Remove a number that is wrong or no longer reaches the person, or replace it
// with a new one in the same step. Nothing is edited or deleted: one immutable
// event ends the old number's effect, so lookup stops returning the chart for it.
func (a app) retireContact(w http.ResponseWriter, r *http.Request) {
	patientID, perr := strconv.ParseInt(r.PathValue("id"), 10, 32)
	contactID, cerr := strconv.ParseInt(r.PathValue("contactId"), 10, 64)
	key, instance := r.Header.Get("Idempotency-Key"), r.Header.Get("Demo-Instance")
	var input struct{ Reason, ReplacementPhone, ReplacementRelationship string }
	if !decode(w, r, &input) {
		return
	}
	input.Reason = strings.TrimSpace(input.Reason)
	replacement := normalizePhone(input.ReplacementPhone)
	if perr != nil || cerr != nil || patientID < 1 || contactID < 1 || instance == "" || !requestKey.MatchString(key) || input.Reason == "" || len(input.Reason) > 500 {
		problem(w, 400, "Provide the current patient, a reason of 1–500 bytes and a request key.")
		return
	}
	if replacement != "" {
		if !phoneNumber.MatchString(replacement) {
			problem(w, 400, "Enter a phone number of 7–15 digits, optionally starting with +.")
			return
		}
		switch input.ReplacementRelationship {
		case "self", "parent", "guardian", "spouse", "child", "other":
		default:
			problem(w, 400, "Select who the new number belongs to.")
			return
		}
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
	actor := requestStaffPrincipal(r).StaffID
	load := func(id int64) (patientContact, error) {
		var c patientContact
		err := tx.QueryRow(ctx, contactSelect+`WHERE c.id=$1`, id).Scan(&c.ID, &c.PatientID, &c.Phone, &c.Relationship, &c.RecordedAt, &c.Status, &c.Reason, &c.ResolvedAt)
		return c, err
	}
	// A retry with the same key returns the original result.
	var eventContact int64
	var eventKind, eventReason string
	var replacementID *int64
	err = tx.QueryRow(ctx, `SELECT contact_id,kind,reason,replacement_contact_id FROM patient_contact_events WHERE instance_id=$1::text::uuid AND staff_id=$2::text::uuid AND request_key=$3`, instance, actor, key).
		Scan(&eventContact, &eventKind, &eventReason, &replacementID)
	if err == nil {
		old, lerr := load(eventContact)
		var fresh *patientContact
		if lerr == nil && replacementID != nil {
			var c patientContact
			if c, lerr = load(*replacementID); lerr == nil {
				fresh = &c
			}
		}
		if lerr != nil {
			databaseError(w, lerr)
			return
		}
		sameReplacement := (fresh == nil && replacement == "") || (fresh != nil && fresh.Phone == replacement && fresh.Relationship == input.ReplacementRelationship)
		if eventContact != contactID || old.PatientID != patientID || eventReason != input.Reason || !sameReplacement {
			problem(w, 409, "This request key was already used for different details.")
			return
		}
		respond(w, 200, contactRetirement{old, fresh})
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	var owner int64
	var retired bool
	// Lock the number so two staff cannot retire it at once.
	err = tx.QueryRow(ctx, `SELECT c.patient_id, EXISTS (SELECT 1 FROM patient_contact_events e WHERE e.contact_id=c.id)
 FROM patient_contacts c WHERE c.id=$1 FOR UPDATE`, contactID).Scan(&owner, &retired)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && owner != patientID) {
		problem(w, 404, "Phone number not found for this patient.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if retired {
		problem(w, 409, "This number was already removed or replaced. Refresh the record.")
		return
	}
	var fresh *patientContact
	kind := "removed"
	if replacement != "" {
		kind = "replaced"
		saved, ierr := insertContact(ctx, tx, patientID, replacement, input.ReplacementRelationship, actor, instance, key)
		if errors.Is(ierr, errContactExists) {
			problem(w, 409, "This patient already has that number.")
			return
		}
		if ierr != nil {
			databaseError(w, ierr)
			return
		}
		fresh = &saved
	}
	var freshID *int64
	if fresh != nil {
		freshID = &fresh.ID
	}
	if _, err = tx.Exec(ctx, `INSERT INTO patient_contact_events(contact_id,kind,replacement_contact_id,reason,staff_id,instance_id,request_key)
 VALUES($1,$2,$3,$4,$5::text::uuid,$6::text::uuid,$7)`, contactID, kind, freshID, input.Reason, actor, instance, key); err != nil {
		databaseError(w, err)
		return
	}
	old, err := load(contactID)
	if err != nil {
		databaseError(w, err)
		return
	}
	requestID, err := auditReceptionWrite(r, tx, "patient.retire_contact", patientID)
	if err != nil {
		databaseError(w, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		databaseError(w, err)
		return
	}
	setAuditRequestID(w, requestID)
	respond(w, 201, contactRetirement{old, fresh})
}
