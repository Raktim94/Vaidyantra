package main

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

type delayEstimate struct {
	Minutes   int  `json:"minutes"`
	Uncertain bool `json:"uncertain"`
}
type delayReceipt struct {
	ID int64 `json:"id"`
	delayEstimate
	RecordedAt time.Time `json:"recordedAt"`
}

// Record reception's estimate, not a changed reservation or a delivery promise.
// The append-only receipt makes retries safe even after a later estimate clears it.
func (a app) recordDelay(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 32)
	key, instance := r.Header.Get("Idempotency-Key"), r.Header.Get("Demo-Instance")
	if err != nil || id < 1 || instance == "" || !requestKey.MatchString(key) {
		problem(w, 400, "Select a current appointment and provide a request key.")
		return
	}
	var input struct {
		delayEstimate
		ExpectedID *int64 `json:"expectedId"`
	}
	if !decode(w, r, &input) {
		return
	}
	if input.Minutes < 0 || input.Minutes > 480 || (input.Uncertain && input.Minutes != 0) {
		problem(w, 400, "Use an estimate of 0–480 minutes or an uncertain delay without minutes.")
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
	staff := requestStaffPrincipal(r)
	// Request keys are scoped to the staff member, including across visits.
	// Lock that scope before the appointment to serialize competing uses.
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('delay:' || $1::text || ':' || $2::text || ':' || $3::text, 0))`, instance, staff.StaffID, key); err != nil {
		databaseError(w, err)
		return
	}
	var status string
	err = tx.QueryRow(ctx, "SELECT status FROM appointments WHERE id=$1 FOR UPDATE", id).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Appointment not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	var receipt delayReceipt
	var savedID int64
	var savedExpected *int64
	err = tx.QueryRow(ctx, `SELECT id, minutes, uncertain, recorded_at, appointment_id, expected_id
  FROM appointment_delays WHERE instance_id=$1::text::uuid AND staff_id=$2::text::uuid AND request_key=$3`,
		instance, staff.StaffID, key).Scan(&receipt.ID, &receipt.Minutes, &receipt.Uncertain, &receipt.RecordedAt, &savedID, &savedExpected)
	if err == nil {
		if savedID != id || receipt.delayEstimate != input.delayEstimate || !sameExpected(savedExpected, input.ExpectedID) {
			problem(w, 409, "This delay key was already used for different details.")
			return
		}
		respond(w, 200, receipt)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	if input.ExpectedID != nil {
		var latest int64
		err = tx.QueryRow(ctx, `SELECT COALESCE(MAX(id),0) FROM appointment_delays WHERE appointment_id=$1 AND instance_id=$2::text::uuid`, id, instance).Scan(&latest)
		if err != nil {
			databaseError(w, err)
			return
		}
		if latest != *input.ExpectedID {
			problem(w, 409, "The delay changed. Refresh the follow-up list.")
			return
		}
	}
	// A terminal visit can clear a pending delay, but cannot receive a new one.
	if status != "scheduled" && status != "checked_in" && status != "late" && (input.Minutes > 0 || input.Uncertain) {
		problem(w, 409, "Only an active appointment can receive a new delay.")
		return
	}
	err = tx.QueryRow(ctx, `INSERT INTO appointment_delays(appointment_id, request_key, instance_id, staff_id, minutes, uncertain, expected_id)
 VALUES($1,$2,$3::text::uuid,$4::text::uuid,$5,$6,$7)
 ON CONFLICT (instance_id, staff_id, request_key) DO NOTHING
 RETURNING id,minutes,uncertain,recorded_at`, id, key, instance, staff.StaffID, input.Minutes, input.Uncertain, input.ExpectedID).
		Scan(&receipt.ID, &receipt.Minutes, &receipt.Uncertain, &receipt.RecordedAt)
	// A simultaneous use of the same key on another visit must not change either.
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 409, "This delay key was already used. Retry the original request.")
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

func (a app) pendingDelays(w http.ResponseWriter, r *http.Request) {
	day, err := parseFacilityDate(r.URL.Query().Get("date"), a.zone)
	if err != nil {
		problem(w, 400, "Choose a facility date.")
		return
	}
	rows, err := a.db.Query(r.Context(), `
 SELECT a.id,d.id::text,p.alias,a.service,a.starts_at,a.status,p.full_name,
  last.id,last.minutes,last.uncertain,last.recorded_at
 FROM appointments a JOIN patients p ON p.id=a.patient_id CROSS JOIN demo_instance d
 JOIN LATERAL (SELECT id,minutes,uncertain,recorded_at FROM appointment_delays
  WHERE appointment_id=a.id AND instance_id=d.id ORDER BY id DESC LIMIT 1) last
 ON (last.minutes>0 OR last.uncertain)
 WHERE a.starts_at >= $1 AND a.starts_at < $2 ORDER BY a.starts_at,a.id`, day, day.AddDate(0, 0, 1))
	if err != nil {
		databaseError(w, err)
		return
	}
	defer rows.Close()
	type delayed struct {
		Appointment appointment  `json:"appointment"`
		Estimate    delayReceipt `json:"estimate"`
	}
	pending := []delayed{}
	for rows.Next() {
		var item delayed
		a, e := &item.Appointment, &item.Estimate
		if err := rows.Scan(&a.ID, &a.Instance, &a.Alias, &a.Service, &a.StartsAt, &a.Status, &a.FullName, &e.ID, &e.Minutes, &e.Uncertain, &e.RecordedAt); err != nil {
			databaseError(w, err)
			return
		}
		pending = append(pending, item)
	}
	if err := rows.Err(); err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, pending)
}

func sameExpected(a, b *int64) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}
