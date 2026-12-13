package main

import (
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type holdReceipt struct {
	Token         string    `json:"token"`
	ExpiresAt     time.Time `json:"expiresAt"`
	PolicyVersion int       `json:"policyVersion"`
}

// Replaying the original receipt never renews the lease, even after expiry.
func replayHold(w http.ResponseWriter, r *http.Request, tx pgx.Tx, key string, input bookingInput, start time.Time) bool {
	var receipt holdReceipt
	var matches bool
	err := tx.QueryRow(r.Context(), `
 SELECT token::text,expires_at,scheduling_policy_version,
    patient_id=$2 AND service=$3 AND starts_at=$4 AND coalesce(staff_id::text,'')=$5
 FROM booking_holds WHERE request_key=$1`, key, input.PatientID, input.Service, start, requestStaffPrincipal(r).StaffID).
		Scan(&receipt.Token, &receipt.ExpiresAt, &receipt.PolicyVersion, &matches)
	if errors.Is(err, pgx.ErrNoRows) {
		return false
	}
	if err != nil {
		databaseError(w, err)
		return true
	}
	if !matches || (input.PolicyVersion != 0 && input.PolicyVersion != receipt.PolicyVersion) {
		problem(w, 409, "This hold key was already used for different details.")
		return true
	}
	respond(w, 200, receipt)
	return true
}

func createHold(w http.ResponseWriter, r *http.Request, tx pgx.Tx, key string, input bookingInput, start time.Time) {
	var receipt holdReceipt
	var id int
	err := tx.QueryRow(r.Context(), `
 INSERT INTO booking_holds(request_key,patient_id,service,starts_at,scheduling_policy_version,staff_id,department_id)
 VALUES ($1,$2,$3,$4,$5,NULLIF($6::text,'')::uuid,$7)
 RETURNING id,token::text,expires_at,scheduling_policy_version`,
		key, input.PatientID, input.Service, start, input.PolicyVersion, requestStaffPrincipal(r).StaffID, input.DepartmentID).
		Scan(&id, &receipt.Token, &receipt.ExpiresAt, &receipt.PolicyVersion)
	if err != nil {
		databaseError(w, err)
		return
	}
	requestID, err := auditReceptionWrite(r, tx, "appointment.hold", int64(id))
	if err != nil {
		databaseError(w, err)
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		databaseError(w, err)
		return
	}
	setAuditRequestID(w, requestID)
	respond(w, 201, receipt)
}

func (a app) confirmHold(w http.ResponseWriter, r *http.Request) {
	var body struct{ Token string }
	if !decode(w, r, &body) {
		return
	}
	var token pgtype.UUID
	if token.Scan(body.Token) != nil {
		problem(w, 400, "Provide a valid hold token.")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	if !a.lockBooking(w, r, tx) {
		return
	}

	// Serialize duplicate confirmations. The insert trigger checks expiry after
	// acquiring the slot lock and links the appointment in this transaction.
	var input bookingInput
	var start time.Time
	var id int
	var booked *int
	err = tx.QueryRow(r.Context(), `
 SELECT id,patient_id,service,starts_at,scheduling_policy_version,appointment_id,department_id
 FROM booking_holds WHERE token=$1 AND coalesce(staff_id::text,'')=$2 FOR UPDATE`,
		token, requestStaffPrincipal(r).StaffID).Scan(&id, &input.PatientID, &input.Service, &start, &input.PolicyVersion, &booked, &input.DepartmentID)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Hold not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if booked != nil {
		respond(w, 200, map[string]int{"id": *booked})
		return
	}
	if allowFutureVisit(w, start) {
		saveBooking(w, r, tx, "", input, start, &id)
	}
}
