package main

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

type noticeAttempt struct {
	ID         int64     `json:"id"`
	Outcome    string    `json:"outcome"`
	RecordedAt time.Time `json:"recordedAt"`
}

func (a app) recordNoticeAttempt(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 32)
	key := r.Header.Get("Idempotency-Key")
	instance := r.Header.Get("Demo-Instance")
	if err != nil || id < 1 || instance == "" || !requestKey.MatchString(key) {
		problem(w, 400, "Select an appointment from the current queue and provide a request key.")
		return
	}
	var input struct{ Outcome string }
	if !decode(w, r, &input) {
		return
	}
	switch input.Outcome {
	case "contacted", "retry", "assisted_contact":
	default:
		problem(w, 400, "Select a notice outcome.")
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
	// Serialize contact attempts on this appointment so the newest attempt
	// reliably describes the next action even when two staff write together.
	var appointmentID int
	err = tx.QueryRow(ctx, "SELECT id FROM appointments WHERE id=$1 FOR UPDATE", id).Scan(&appointmentID)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Appointment not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	staff := requestStaffPrincipal(r)
	var receipt noticeAttempt
	err = tx.QueryRow(ctx, `
		INSERT INTO appointment_notice_attempts
		  (appointment_id, request_key, instance_id, staff_id, outcome)
		VALUES ($1, $2, $3::text::uuid, $4::text::uuid, $5)
		ON CONFLICT (instance_id, staff_id, request_key) DO NOTHING
		RETURNING id, outcome, recorded_at`, id, key, instance, staff.StaffID, input.Outcome).
		Scan(&receipt.ID, &receipt.Outcome, &receipt.RecordedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		var savedID int64
		err = tx.QueryRow(ctx, `
			SELECT id, outcome, recorded_at, appointment_id
			FROM appointment_notice_attempts
			WHERE instance_id=$1::text::uuid AND staff_id=$2::text::uuid AND request_key=$3`,
			instance, staff.StaffID, key).Scan(&receipt.ID, &receipt.Outcome, &receipt.RecordedAt, &savedID)
		if err != nil {
			databaseError(w, err)
			return
		}
		if savedID != id || receipt.Outcome != input.Outcome {
			problem(w, 409, "This notice key was already used for different details.")
			return
		}
		respond(w, 200, receipt)
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 201, receipt)
}

func (a app) pendingNotices(w http.ResponseWriter, r *http.Request) {
	day, err := parseFacilityDate(r.URL.Query().Get("date"), a.zone)
	if err != nil {
		problem(w, 400, "Choose a facility date.")
		return
	}
	rows, err := a.db.Query(r.Context(), `
		SELECT a.id, d.id::text, p.alias, a.service, a.starts_at, a.status,
			last_attempt.outcome, last_attempt.recorded_at
		FROM appointments a
		JOIN patients p ON p.id = a.patient_id
		CROSS JOIN demo_instance d
		JOIN LATERAL (
			SELECT outcome, recorded_at
			FROM appointment_notice_attempts
			WHERE appointment_id = a.id AND instance_id = d.id
			ORDER BY id DESC LIMIT 1
		) last_attempt ON last_attempt.outcome <> 'contacted'
		WHERE a.starts_at >= $1 AND a.starts_at < $2
		ORDER BY last_attempt.recorded_at, a.id`, day, day.AddDate(0, 0, 1))
	if err != nil {
		databaseError(w, err)
		return
	}
	type followUp struct {
		Appointment appointment `json:"appointment"`
		Outcome     string      `json:"outcome"`
		RecordedAt  time.Time   `json:"recordedAt"`
	}
	defer rows.Close()
	pending := []followUp{}
	for rows.Next() {
		var f followUp
		a := &f.Appointment
		if err := rows.Scan(&a.ID, &a.Instance, &a.Alias, &a.Service, &a.StartsAt, &a.Status,
			&f.Outcome, &f.RecordedAt); err != nil {
			databaseError(w, err)
			return
		}
		pending = append(pending, f)
	}
	if err := rows.Err(); err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, pending)
}
