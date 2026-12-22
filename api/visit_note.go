package main

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Outpatient visit note: one signed note per handed-off visit, written by a doctor.
// The note is immutable once saved (see visit_note_schema.sql). Reception cannot read it.
const maxVisitNoteBytes = 4000

type visitNote struct {
	ID            int64     `json:"id"`
	AppointmentID int64     `json:"appointmentId"`
	Body          string    `json:"body"`
	SignedAt      time.Time `json:"signedAt"`
}

func parseVisitID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil && id > 0
}

// Clinical notes are never available in anonymous reception demo mode.
func (a app) requireClinicalStaff(required permission, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.staffAccess {
			problem(w, http.StatusForbidden, "Staff access is required for clinical notes.")
			return
		}
		a.requireStaff(required, next)(w, r)
	}
}

// GET returns the signed note, or 404 while the visit has none.
func (a app) getVisitNote(w http.ResponseWriter, r *http.Request) {
	id, ok := parseVisitID(r)
	if !ok {
		problem(w, 400, "Select a valid visit.")
		return
	}
	if !doctorVisitAccess(w, r, a.db, id) {
		return
	}
	var note visitNote
	err := a.db.QueryRow(r.Context(), `SELECT n.id, n.appointment_id, n.body, n.signed_at FROM visit_notes n JOIN appointments a ON a.id=n.appointment_id JOIN staff_grants g ON g.id=$2::text::uuid AND g.active AND g.facility_id=$3::text::uuid WHERE n.appointment_id=$1 AND a.department_id IS NOT DISTINCT FROM g.department_id`, id, requestStaffPrincipal(r).AssignmentID, requestStaffPrincipal(r).FacilityID).
		Scan(&note.ID, &note.AppointmentID, &note.Body, &note.SignedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "No signed note for this visit yet.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, note)
}

// Prior notes include all charts linked to the same permanent chart, without
// changing ownership of the original records or widening department access.
func (a app) getVisitHistory(w http.ResponseWriter, r *http.Request) {
	id, ok := parseVisitID(r)
	if !ok {
		problem(w, 400, "Select a valid visit.")
		return
	}
	if !doctorVisitAccess(w, r, a.db, id) {
		return
	}
	offset := 0
	if raw := r.URL.Query().Get("offset"); raw != "" {
		var err error
		offset, err = strconv.Atoi(raw)
		if err != nil || offset < 0 || offset > 100000 {
			problem(w, 400, "Select a valid notes page.")
			return
		}
	}
	principal := requestStaffPrincipal(r)
	rows, err := a.db.Query(r.Context(), `SELECT n.id,n.appointment_id,n.body,n.signed_at,prior.starts_at,p.alias
 FROM appointments current_visit
 LEFT JOIN patient_reconciliations current_link ON current_link.temporary_patient_id=current_visit.patient_id
   AND current_link.instance_id=(SELECT id FROM demo_instance WHERE singleton)
 JOIN appointments prior ON (prior.patient_id=COALESCE(current_link.target_patient_id,current_visit.patient_id) OR EXISTS (
   SELECT 1 FROM patient_reconciliations x JOIN demo_instance d ON d.id=x.instance_id
   WHERE x.target_patient_id=COALESCE(current_link.target_patient_id,current_visit.patient_id) AND x.temporary_patient_id=prior.patient_id))
 JOIN patients p ON p.id=prior.patient_id
 JOIN visit_notes n ON n.appointment_id=prior.id
 WHERE current_visit.id=$1 AND (prior.starts_at,prior.id)<(current_visit.starts_at,current_visit.id)
 AND EXISTS (SELECT 1 FROM staff_grants g WHERE g.id=$2::text::uuid AND g.active AND g.facility_id=$3::text::uuid
   AND g.department_id IS NOT DISTINCT FROM current_visit.department_id
   AND g.department_id IS NOT DISTINCT FROM prior.department_id)
 ORDER BY prior.starts_at DESC,prior.id DESC LIMIT 50 OFFSET $4`, id, principal.AssignmentID, principal.FacilityID, offset)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer rows.Close()
	type historyNote struct {
		visitNote
		StartsAt    time.Time `json:"startsAt"`
		SourceChart string    `json:"sourceChart"`
	}
	notes := []historyNote{}
	for rows.Next() {
		var note historyNote
		if err := rows.Scan(&note.ID, &note.AppointmentID, &note.Body, &note.SignedAt, &note.StartsAt, &note.SourceChart); err != nil {
			databaseError(w, err)
			return
		}
		notes = append(notes, note)
	}
	if rows.Err() != nil {
		databaseError(w, rows.Err())
		return
	}
	respond(w, 200, notes)
}

// Prior completed results are restricted to the same patient and outpatient department.
func (a app) getPriorLabResults(w http.ResponseWriter, r *http.Request) {
	id, ok := parseVisitID(r)
	if !ok {
		problem(w, 400, "Select a valid visit.")
		return
	}
	if !doctorVisitAccess(w, r, a.db, id) {
		return
	}
	offset := 0
	if raw := r.URL.Query().Get("offset"); raw != "" {
		var err error
		offset, err = strconv.Atoi(raw)
		if err != nil || offset < 0 || offset > 100000 {
			problem(w, 400, "Select a valid results page.")
			return
		}
	}
	principal := requestStaffPrincipal(r)
	rows, err := a.db.Query(r.Context(), `SELECT o.id,prior.id,prior.starts_at,o.test_code,o.result,o.resulted_at,p.alias
 FROM appointments current_visit
 LEFT JOIN patient_reconciliations current_link ON current_link.temporary_patient_id=current_visit.patient_id
   AND current_link.instance_id=(SELECT id FROM demo_instance WHERE singleton)
 JOIN appointments prior ON (prior.patient_id=COALESCE(current_link.target_patient_id,current_visit.patient_id) OR EXISTS (
   SELECT 1 FROM patient_reconciliations x JOIN demo_instance d ON d.id=x.instance_id
   WHERE x.target_patient_id=COALESCE(current_link.target_patient_id,current_visit.patient_id) AND x.temporary_patient_id=prior.patient_id))
 JOIN patients p ON p.id=prior.patient_id
 JOIN lab_orders o ON o.appointment_id=prior.id
 WHERE current_visit.id=$1 AND (prior.starts_at,prior.id)<(current_visit.starts_at,current_visit.id)
 AND o.status='resulted'
 AND EXISTS (SELECT 1 FROM staff_grants g WHERE g.id=$2::text::uuid AND g.active AND g.facility_id=$3::text::uuid
   AND g.department_id IS NOT DISTINCT FROM current_visit.department_id
   AND g.department_id IS NOT DISTINCT FROM prior.department_id)
 ORDER BY prior.starts_at DESC,prior.id DESC,o.id DESC LIMIT 50 OFFSET $4`, id, principal.AssignmentID, principal.FacilityID, offset)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer rows.Close()
	type priorResult struct {
		ID            int64     `json:"id"`
		AppointmentID int64     `json:"appointmentId"`
		StartsAt      time.Time `json:"startsAt"`
		TestCode      string    `json:"testCode"`
		TestName      string    `json:"testName"`
		Result        string    `json:"result"`
		ResultedAt    time.Time `json:"resultedAt"`
		SourceChart   string    `json:"sourceChart"`
	}
	results := []priorResult{}
	for rows.Next() {
		var result priorResult
		if err := rows.Scan(&result.ID, &result.AppointmentID, &result.StartsAt, &result.TestCode, &result.Result, &result.ResultedAt, &result.SourceChart); err != nil {
			databaseError(w, err)
			return
		}
		result.TestName = result.TestCode
		for _, test := range labTests {
			if test.Code == result.TestCode {
				result.TestName = test.Name
				break
			}
		}
		results = append(results, result)
	}
	if rows.Err() != nil {
		databaseError(w, rows.Err())
		return
	}
	respond(w, 200, results)
}

// POST signs the note. Only a visit reception has handed off can be signed, and
// only once. A replay with the same key and text returns the saved note.
func (a app) signVisitNote(w http.ResponseWriter, r *http.Request) {
	id, ok := parseVisitID(r)
	key, instance := r.Header.Get("Idempotency-Key"), r.Header.Get("Demo-Instance")
	var input struct {
		Body      string `json:"body"`
		Complaint string `json:"complaint"`
		Findings  string `json:"findings"`
		Diagnosis string `json:"diagnosis"`
		Plan      string `json:"plan"`
	}
	if !decode(w, r, &input) {
		return
	}
	body := strings.TrimSpace(input.Body)
	fields := []string{strings.TrimSpace(input.Complaint), strings.TrimSpace(input.Findings), strings.TrimSpace(input.Diagnosis), strings.TrimSpace(input.Plan)}
	if fields[0] != "" || fields[1] != "" || fields[2] != "" || fields[3] != "" {
		if body != "" || fields[0] == "" || fields[1] == "" || fields[2] == "" || fields[3] == "" {
			problem(w, 400, "Complete complaint, findings, diagnosis and plan.")
			return
		}
		body = "Complaint: " + fields[0] + "\n\nFindings: " + fields[1] + "\n\nDiagnosis: " + fields[2] + "\n\nPlan: " + fields[3]
	}
	switch {
	case !ok:
		problem(w, 400, "Select a valid visit.")
		return
	case instance == "" || !requestKey.MatchString(key):
		problem(w, 400, "Select the current database and provide a request key.")
		return
	case body == "" || len(body) > maxVisitNoteBytes:
		problem(w, 400, "Write a note of 1 to 4000 bytes.")
		return
	}
	ctx := r.Context()
	tx, ok := a.beginWorkflow(w, r, instance, clinicalWrite)
	if !ok {
		return
	}
	defer tx.Rollback(ctx)
	actor := requestStaffPrincipal(r).StaffID
	if !doctorVisitAccess(w, r, tx, id) {
		return
	}

	var saved visitNote
	err := tx.QueryRow(ctx, `SELECT id, appointment_id, body, signed_at FROM visit_notes WHERE instance_id=$1::text::uuid AND author_staff_id=$2::text::uuid AND request_key=$3`, instance, actor, key).
		Scan(&saved.ID, &saved.AppointmentID, &saved.Body, &saved.SignedAt)
	if err == nil {
		if saved.AppointmentID != id || saved.Body != body {
			problem(w, 409, "This note key was already used for different details.")
			return
		}
		respond(w, 200, saved)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}

	// The row lock stops reception from changing the visit's status while the note is signed.
	var status string
	err = tx.QueryRow(ctx, `SELECT status FROM appointments WHERE id=$1 FOR SHARE`, id).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Visit not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if status != "handed_off" {
		problem(w, 409, "Only a visit that reception has handed off can have a signed note.")
		return
	}

	err = tx.QueryRow(ctx, `INSERT INTO visit_notes(appointment_id, body, author_staff_id, instance_id, request_key)
 VALUES($1,$2,$3::text::uuid,$4::text::uuid,$5) RETURNING id, appointment_id, body, signed_at`, id, body, actor, instance, key).
		Scan(&saved.ID, &saved.AppointmentID, &saved.Body, &saved.SignedAt)
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		problem(w, 409, "A signed note already exists for this visit.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if !commitWorkflow(w, r, tx, "visit_note.signed", id) {
		return
	}
	respond(w, 201, saved)
}
