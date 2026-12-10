package main

import (
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

var phoneNumber = regexp.MustCompile(`^\+?[0-9]{7,15}$`)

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
}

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
	err = tx.QueryRow(ctx, `SELECT `+contactColumns+` FROM patient_contacts WHERE instance_id=$1::text::uuid AND staff_id=$2::text::uuid AND request_key=$3`, instance, actor, key).
		Scan(&saved.ID, &saved.PatientID, &saved.Phone, &saved.Relationship, &saved.RecordedAt)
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
	err = tx.QueryRow(ctx, `INSERT INTO patient_contacts(patient_id,kind,value,relationship,staff_id,instance_id,request_key)
 VALUES($1,'phone',$2,$3,$4::text::uuid,$5::text::uuid,$6) ON CONFLICT(patient_id,kind,value) DO NOTHING RETURNING `+contactColumns,
		id, phone, input.Relationship, actor, instance, key).Scan(&saved.ID, &saved.PatientID, &saved.Phone, &saved.Relationship, &saved.RecordedAt)
	if errors.Is(err, pgx.ErrNoRows) {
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
	rows, err := a.db.Query(r.Context(), `SELECT c.id,c.patient_id,c.value,c.relationship,c.recorded_at FROM patient_contacts c JOIN demo_instance d ON d.id=c.instance_id WHERE c.patient_id=$1 ORDER BY c.id`, id)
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
 WHERE c.kind='phone' AND c.value=$1 ORDER BY p.id LIMIT 20`, phone)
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
