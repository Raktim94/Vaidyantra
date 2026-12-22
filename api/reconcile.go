package main

import (
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type reconciliation struct {
	ID                 int64     `json:"id"`
	TemporaryPatientID int64     `json:"temporaryPatientId"`
	TargetPatientID    int64     `json:"targetPatientId"`
	Reason             string    `json:"reason"`
	ActorID            string    `json:"actorId"`
	RecordedAt         time.Time `json:"recordedAt"`
}

const reconciliationColumns = `id,temporary_patient_id,target_patient_id,reason,staff_id::text,recorded_at`

// Reconciliation reasons are bounded by UTF-8 bytes, matching the browser's
// request validation and the limit communicated to the steward.
func validReconciliationReason(reason string) bool {
	return len(reason) > 0 && len(reason) <= 500
}

// reconciliationPreview exposes identifiers and aggregate references only; it
// deliberately does not expose clinical content to identity stewards.
func (a app) reconciliationPreview(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 32)
	target, targetErr := strconv.ParseInt(r.URL.Query().Get("target"), 10, 32)
	if err != nil || targetErr != nil || id < 1 || target < 1 || id == target {
		problem(w, 400, "Choose two different patient IDs.")
		return
	}
	type chart struct {
		ID          int64   `json:"id"`
		Alias       string  `json:"alias"`
		Name        *string `json:"name"`
		BirthDate   *string `json:"birthDate"`
		Temporary   bool    `json:"temporary"`
		Visits      int64   `json:"visits"`
		LabOrders   int64   `json:"labOrders"`
		LabResults  int64   `json:"labResults"`
		SignedNotes int64   `json:"signedNotes"`
		Attachments int64   `json:"attachments"`
		Admissions  int64   `json:"admissions"`
		Waitlist    int64   `json:"waitlistEntries"`
		Wristbands  int64   `json:"wristbands"`
		Linked      bool    `json:"linked"`
	}
	rows, err := a.db.Query(r.Context(), `SELECT p.id,p.alias,p.full_name,p.birth_date::text,p.is_temporary,
 (SELECT count(*) FROM appointments a WHERE a.patient_id=p.id),
 (SELECT count(*) FROM lab_orders l JOIN appointments a ON a.id=l.appointment_id WHERE a.patient_id=p.id),
 (SELECT count(*) FROM lab_orders l JOIN appointments a ON a.id=l.appointment_id WHERE a.patient_id=p.id AND l.status='resulted'),
 (SELECT count(*) FROM visit_notes n JOIN appointments a ON a.id=n.appointment_id WHERE a.patient_id=p.id),
 (SELECT count(*) FROM patient_attachments x WHERE x.patient_id=p.id),
 (SELECT count(*) FROM admissions x WHERE x.patient_id=p.id),
 (SELECT count(*) FROM waitlist_entries x WHERE x.patient_id=p.id),
 (SELECT count(*) FROM wristbands x WHERE x.patient_id=p.id),
 EXISTS(SELECT 1 FROM patient_reconciliations x JOIN demo_instance d ON d.id=x.instance_id WHERE x.temporary_patient_id=p.id)
 FROM patients p WHERE p.id IN ($1,$2)`, id, target)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer rows.Close()
	charts := make(map[int64]chart, 2)
	for rows.Next() {
		var c chart
		if err := rows.Scan(&c.ID, &c.Alias, &c.Name, &c.BirthDate, &c.Temporary, &c.Visits, &c.LabOrders, &c.LabResults, &c.SignedNotes, &c.Attachments, &c.Admissions, &c.Waitlist, &c.Wristbands, &c.Linked); err != nil {
			databaseError(w, err)
			return
		}
		charts[c.ID] = c
	}
	if err := rows.Err(); err != nil {
		databaseError(w, err)
		return
	}
	if len(charts) != 2 {
		problem(w, 404, "Patient not found.")
		return
	}
	respond(w, 200, struct {
		Source chart `json:"source"`
		Target chart `json:"target"`
	}{charts[id], charts[target]})
}

// Reconciling a temporary chart records a reviewed link to the real patient. It
// does not move or rewrite appointments, so existing orders stay attached to the
// record they were made on and remain reachable through the link.
func (a app) reconcilePatient(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 32)
	key, instance := r.Header.Get("Idempotency-Key"), r.Header.Get("Demo-Instance")
	var input struct {
		TargetPatientID  int64
		Reason           string
		IdentityReviewed bool
	}
	if !decode(w, r, &input) {
		return
	}
	input.Reason = strings.TrimSpace(input.Reason)
	if err != nil || id < 1 || input.TargetPatientID < 1 || input.TargetPatientID > math.MaxInt32 || instance == "" || !requestKey.MatchString(key) {
		problem(w, 400, "Select the temporary patient, the real patient and a request key.")
		return
	}
	if input.TargetPatientID == id {
		problem(w, 400, "Choose a different patient to reconcile into.")
		return
	}
	if !input.IdentityReviewed {
		problem(w, 400, "Confirm that the patient identities were reviewed.")
		return
	}
	if !validReconciliationReason(input.Reason) {
		problem(w, 400, "Provide a reconciliation reason of 1–500 bytes.")
		return
	}
	ctx := r.Context()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback(ctx)
	if !checkDemoInstance(w, r, tx, instance) || !a.authorizeStaffWrite(w, r, tx, identityResolve) {
		return
	}
	actor := requestStaffPrincipal(r).StaffID
	// Different chart pairs do not share row locks. Serialize reuse of the same
	// actor's request key before locking charts so concurrent requests can
	// reliably replay or report a conflict instead of violating the unique key.
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('patient-reconciliation'), hashtext($1))`, instance+":"+actor+":"+key); err != nil {
		databaseError(w, err)
		return
	}
	// Lock both charts in id order so opposing reconciliations cannot deadlock or form a cycle.
	rows, err := tx.Query(ctx, `SELECT id,is_temporary FROM patients WHERE id IN ($1,$2) ORDER BY id FOR UPDATE`, id, input.TargetPatientID)
	if err != nil {
		databaseError(w, err)
		return
	}
	temporary := map[int64]bool{}
	for rows.Next() {
		var pid int64
		var temp bool
		if err = rows.Scan(&pid, &temp); err != nil {
			rows.Close()
			databaseError(w, err)
			return
		}
		temporary[pid] = temp
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		databaseError(w, err)
		return
	}
	if len(temporary) != 2 {
		problem(w, 404, "Patient not found.")
		return
	}
	var saved reconciliation
	err = tx.QueryRow(ctx, `SELECT `+reconciliationColumns+` FROM patient_reconciliations WHERE instance_id=$1::text::uuid AND staff_id=$2::text::uuid AND request_key=$3`, instance, actor, key).
		Scan(&saved.ID, &saved.TemporaryPatientID, &saved.TargetPatientID, &saved.Reason, &saved.ActorID, &saved.RecordedAt)
	if err == nil {
		if saved.TemporaryPatientID != id || saved.TargetPatientID != input.TargetPatientID || saved.Reason != input.Reason {
			problem(w, 409, "This reconciliation key was already used for different details.")
			return
		}
		respond(w, 200, saved)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	if !temporary[id] {
		problem(w, 409, "Only a temporary patient chart can be reconciled.")
		return
	}
	if temporary[input.TargetPatientID] {
		problem(w, 409, "Reconcile into a permanent patient chart, not another temporary one.")
		return
	}
	err = tx.QueryRow(ctx, `INSERT INTO patient_reconciliations(temporary_patient_id,target_patient_id,reason,staff_id,instance_id,request_key,identity_reviewed_at)
 VALUES($1,$2,$3,$4::text::uuid,$5::text::uuid,$6,clock_timestamp()) ON CONFLICT(temporary_patient_id) DO NOTHING RETURNING `+reconciliationColumns,
		id, input.TargetPatientID, input.Reason, actor, instance, key).
		Scan(&saved.ID, &saved.TemporaryPatientID, &saved.TargetPatientID, &saved.Reason, &saved.ActorID, &saved.RecordedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 409, "This temporary chart was already reconciled.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	requestID, err := auditReceptionWrite(r, tx, "patient.reconcile", id)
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

func (a app) patientReconciliation(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 32)
	if err != nil || id < 1 {
		problem(w, 400, "Select a patient.")
		return
	}
	var exists bool
	if err = a.db.QueryRow(r.Context(), `SELECT EXISTS(SELECT FROM patients WHERE id=$1)`, id).Scan(&exists); err != nil {
		databaseError(w, err)
		return
	}
	if !exists {
		problem(w, 404, "Patient not found.")
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT x.id,x.temporary_patient_id,x.target_patient_id,x.reason,x.staff_id::text,x.recorded_at FROM patient_reconciliations x JOIN demo_instance d ON d.id=x.instance_id
 WHERE x.temporary_patient_id=$1 OR x.target_patient_id=$1 ORDER BY x.id`, id)
	if err != nil {
		databaseError(w, err)
		return
	}
	links, err := pgx.CollectRows(rows, pgx.RowToStructByPos[reconciliation])
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, append([]reconciliation{}, links...))
}
