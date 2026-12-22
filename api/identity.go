package main

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type patientAmendment struct {
	ID         int64     `json:"id"`
	PatientID  int64     `json:"patientId"`
	Field      string    `json:"field"`
	PriorValue *string   `json:"priorValue"`
	NewValue   string    `json:"newValue"`
	Reason     string    `json:"reason"`
	ActorID    string    `json:"actorId"`
	RecordedAt time.Time `json:"recordedAt"`
}

type registrationReview struct {
	CandidateIDs []int32   `json:"candidateIds"`
	Reason       string    `json:"reason"`
	ActorID      string    `json:"actorId"`
	RecordedAt   time.Time `json:"recordedAt"`
}

const amendmentColumns = `id,patient_id,field,prior_value,new_value,reason,staff_id::text,recorded_at`
const qualifiedAmendmentColumns = `a.id,a.patient_id,a.field,a.prior_value,a.new_value,a.reason,a.staff_id::text,a.recorded_at`

// A corrected birth date never overwrites history: the prior value, reason and
// authenticated actor are written in the same transaction as the new value.
func (a app) amendBirthDate(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 32)
	key, instance := r.Header.Get("Idempotency-Key"), r.Header.Get("Demo-Instance")
	var input struct {
		BirthDate     string
		Reason        string
		ExpectedPrior *string
	}
	if !decode(w, r, &input) {
		return
	}
	input.Reason = strings.TrimSpace(input.Reason)
	if err != nil || id < 1 || instance == "" || !requestKey.MatchString(key) {
		problem(w, 400, "Select the current patient and provide a request key.")
		return
	}
	born, err := time.ParseInLocation(time.DateOnly, input.BirthDate, a.zone)
	today, _ := parseFacilityDate(time.Now().In(a.zone).Format(time.DateOnly), a.zone)
	if err != nil || born.Year() < 1900 || born.After(today) || born.Format(time.DateOnly) != input.BirthDate {
		problem(w, 400, "Enter a birth date from 1900 up to today as YYYY-MM-DD.")
		return
	}
	if len(input.Reason) < 1 || len(input.Reason) > 500 {
		problem(w, 400, "Provide a correction reason of 1–500 bytes.")
		return
	}
	if input.ExpectedPrior != nil {
		if _, perr := time.Parse(time.DateOnly, *input.ExpectedPrior); perr != nil {
			problem(w, 400, "The displayed birth date must be YYYY-MM-DD or omitted when none is recorded.")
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
	// Registration reviews name and birth date under this lock. Acquire it after
	// staff authorization and before the patient row, matching registration order.
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('patient-identity'))`); err != nil {
		databaseError(w, err)
		return
	}
	var current *string
	err = tx.QueryRow(ctx, `SELECT to_char(birth_date,'YYYY-MM-DD') FROM patients WHERE id=$1 FOR UPDATE`, id).Scan(&current)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Patient not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	actor := requestStaffPrincipal(r).StaffID
	var saved patientAmendment
	err = tx.QueryRow(ctx, `SELECT `+amendmentColumns+` FROM patient_amendments WHERE instance_id=$1::text::uuid AND staff_id=$2::text::uuid AND request_key=$3`, instance, actor, key).
		Scan(&saved.ID, &saved.PatientID, &saved.Field, &saved.PriorValue, &saved.NewValue, &saved.Reason, &saved.ActorID, &saved.RecordedAt)
	if err == nil {
		if saved.PatientID != id || saved.NewValue != input.BirthDate || saved.Reason != input.Reason ||
			(saved.PriorValue == nil) != (input.ExpectedPrior == nil) ||
			(saved.PriorValue != nil && input.ExpectedPrior != nil && *saved.PriorValue != *input.ExpectedPrior) {
			problem(w, 409, "This correction key was already used for different details.")
			return
		}
		respond(w, 200, saved)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	if (current == nil) != (input.ExpectedPrior == nil) || (current != nil && *current != *input.ExpectedPrior) {
		problem(w, 409, "This birth date changed. Refresh the patient before correcting it.")
		return
	}
	if current != nil && *current == input.BirthDate {
		problem(w, 400, "The birth date is already recorded as entered.")
		return
	}
	if _, err = tx.Exec(ctx, `UPDATE patients SET birth_date=$2::date WHERE id=$1`, id, input.BirthDate); err != nil {
		databaseError(w, err)
		return
	}
	err = tx.QueryRow(ctx, `INSERT INTO patient_amendments(patient_id,field,prior_value,new_value,reason,staff_id,instance_id,request_key)
 VALUES($1,'birth_date',$2,$3,$4,$5::text::uuid,$6::text::uuid,$7) RETURNING `+amendmentColumns, id, current, input.BirthDate, input.Reason, actor, instance, key).
		Scan(&saved.ID, &saved.PatientID, &saved.Field, &saved.PriorValue, &saved.NewValue, &saved.Reason, &saved.ActorID, &saved.RecordedAt)
	if err != nil {
		databaseError(w, err)
		return
	}
	requestID, err := auditReceptionWrite(r, tx, "patient.amend_birth_date", id)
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

func (a app) patientAmendments(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 32)
	if err != nil || id < 1 {
		problem(w, 400, "Select a patient.")
		return
	}
	ctx := r.Context()
	var birth, fullName *string
	err = a.db.QueryRow(ctx, `SELECT to_char(birth_date,'YYYY-MM-DD'), full_name FROM patients WHERE id=$1`, id).Scan(&birth, &fullName)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Patient not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	rows, err := a.db.Query(ctx, `SELECT `+qualifiedAmendmentColumns+` FROM patient_amendments a JOIN demo_instance d ON d.id=a.instance_id WHERE a.patient_id=$1 ORDER BY a.id`, id)
	if err != nil {
		databaseError(w, err)
		return
	}
	history, err := pgx.CollectRows(rows, pgx.RowToStructByPos[patientAmendment])
	if err != nil {
		databaseError(w, err)
		return
	}
	var review registrationReview
	var savedReview *registrationReview
	err = a.db.QueryRow(ctx, `SELECT q.reviewed_patient_ids,q.distinct_reason,q.staff_id::text,q.reviewed_at
 FROM patient_registration_requests q JOIN demo_instance d ON d.id=q.instance_id
 WHERE q.patient_id=$1 AND q.reviewed_patient_ids IS NOT NULL AND q.reviewed_at IS NOT NULL`, id).
		Scan(&review.CandidateIDs, &review.Reason, &review.ActorID, &review.RecordedAt)
	if err == nil {
		savedReview = &review
	} else if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	var stewardReview registrationStewardReview
	var savedStewardReview *registrationStewardReview
	err = a.db.QueryRow(ctx, `SELECT patient_id,decision,reason,staff_id::text,recorded_at FROM patient_registration_steward_reviews WHERE patient_id=$1 AND instance_id=(SELECT id FROM demo_instance LIMIT 1)`, id).
		Scan(&stewardReview.PatientID, &stewardReview.Decision, &stewardReview.Reason, &stewardReview.ActorID, &stewardReview.RecordedAt)
	if err == nil {
		savedStewardReview = &stewardReview
	} else if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	respond(w, 200, struct {
		StewardReview      *registrationStewardReview `json:"stewardReview"`
		PatientID          int64                      `json:"patientId"`
		FullName           *string                    `json:"fullName"`
		BirthDate          *string                    `json:"birthDate"`
		Amendments         []patientAmendment         `json:"amendments"`
		RegistrationReview *registrationReview        `json:"registrationReview"`
	}{savedStewardReview, id, fullName, birth, append([]patientAmendment{}, history...), savedReview})
}
