package main

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type registrationStewardReview struct {
	PatientID  int64     `json:"patientId"`
	Decision   string    `json:"decision"`
	Reason     string    `json:"reason"`
	ActorID    string    `json:"actorId"`
	RecordedAt time.Time `json:"recordedAt"`
}

// reviewRegistration records an attestation, never a chart merge. The patient
// lock serializes competing decisions, while the key lock serializes retries.
func (a app) reviewRegistration(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 32)
	key, instance := r.Header.Get("Idempotency-Key"), r.Header.Get("Demo-Instance")
	var input struct {
		Decision string
		Reason   string
	}
	if !decode(w, r, &input) {
		return
	}
	input.Reason = strings.TrimSpace(input.Reason)
	if err != nil || id < 1 || instance == "" || !requestKey.MatchString(key) || (input.Decision != "distinct" && input.Decision != "needs_investigation") || len(input.Reason) < 1 || len(input.Reason) > 500 {
		problem(w, 400, "Select a decision and provide a reason and request key.")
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
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('registration-steward-review'),hashtext($1))`, instance+":"+actor+":"+key); err != nil {
		databaseError(w, err)
		return
	}
	var saved registrationStewardReview
	err = tx.QueryRow(ctx, `SELECT patient_id,decision,reason,staff_id::text,recorded_at FROM patient_registration_steward_reviews WHERE instance_id=$1::text::uuid AND staff_id=$2::text::uuid AND request_key=$3`, instance, actor, key).Scan(&saved.PatientID, &saved.Decision, &saved.Reason, &saved.ActorID, &saved.RecordedAt)
	if err == nil {
		if saved.PatientID != id || saved.Decision != input.Decision || saved.Reason != input.Reason {
			problem(w, 409, "This review key was already used for different details.")
			return
		}
		respond(w, 200, saved)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	var exists bool
	err = tx.QueryRow(ctx, `SELECT true FROM patients WHERE id=$1 FOR UPDATE`, id).Scan(&exists)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Patient not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM patient_registration_requests WHERE patient_id=$1 AND instance_id=$2::text::uuid AND cardinality(reviewed_patient_ids)>0)`, id, instance).Scan(&exists)
	if err != nil {
		databaseError(w, err)
		return
	}
	if !exists {
		problem(w, 409, "No recorded registration candidates are available for review.")
		return
	}
	err = tx.QueryRow(ctx, `INSERT INTO patient_registration_steward_reviews(patient_id,decision,reason,staff_id,instance_id,request_key) VALUES($1,$2,$3,$4::text::uuid,$5::text::uuid,$6) ON CONFLICT(patient_id) DO NOTHING RETURNING patient_id,decision,reason,staff_id::text,recorded_at`, id, input.Decision, input.Reason, actor, instance, key).Scan(&saved.PatientID, &saved.Decision, &saved.Reason, &saved.ActorID, &saved.RecordedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 409, "A steward decision is already recorded for this registration.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	requestID, err := auditReceptionWrite(r, tx, "patient.registration_review", id)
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
