package main

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

type slot struct {
	Remaining       int    `json:"remaining"`
	DurationMinutes int    `json:"durationMinutes"`
	LocalTime       string `json:"localTime"`
	PolicyVersion   int    `json:"policyVersion"`
	Available       bool   `json:"available"`
	Reason          string `json:"reason,omitempty"`
}

func (a app) demoInstance(w http.ResponseWriter, r *http.Request) {
	var id string
	if err := a.db.QueryRow(r.Context(), "SELECT id::text FROM demo_instance WHERE singleton").Scan(&id); err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, map[string]any{"id": id, "canWrite": !a.staffAccess || requestStaffPrincipal(r).allows(receptionWrite), "staffMode": a.staffAccess, "demo": !a.real})
}

// Bind references to the database that supplied them, including while a write commits.
func checkDemoInstance(w http.ResponseWriter, r *http.Request, tx pgx.Tx, instance string) bool {
	staffInstance := requestStaffPrincipal(r).instanceID
	if instance == "" && staffInstance == "" {
		return true
	}
	var current string
	if err := tx.QueryRow(r.Context(), "SELECT id::text FROM demo_instance WHERE singleton FOR SHARE").Scan(&current); err != nil {
		databaseError(w, err)
		return false
	}
	if staffInstance != "" && staffInstance != current {
		problem(w, 401, "A current staff session is required.")
		return false
	}
	if instance != "" && instance != current {
		problem(w, 409, "This request belongs to a different demo database. No action was applied here. Refresh the patient register and queue before continuing.")
		return false
	}
	return true
}

// Availability is advisory; the database remains the final capacity authority.
func (a app) availability(w http.ResponseWriter, r *http.Request) {
	date := r.URL.Query().Get("date")
	day, err := parseFacilityDate(date, a.zone)
	service := r.URL.Query().Get("service")
	if err != nil || !validService(service) {
		problem(w, 400, "Select a valid date and service.")
		return
	}
	patientID := 0
	if value := r.URL.Query().Get("patientId"); value != "" {
		patientID, err = strconv.Atoi(value)
		if err != nil || patientID < 1 {
			problem(w, 400, "Select a valid patient.")
			return
		}
		var exists bool
		if err = a.db.QueryRow(r.Context(), "SELECT EXISTS(SELECT 1 FROM patients WHERE id = $1)", patientID).Scan(&exists); err != nil {
			databaseError(w, err)
			return
		}
		if !exists {
			problem(w, 404, "Patient not found.")
			return
		}
	}
	policy, err := loadSchedulingPolicy(r.Context(), a.db, date, a.zone)
	if err != nil {
		databaseError(w, err)
		return
	}
	duration := policy.Capacity.forService(service).Slots * policy.SlotMinutes
	rows, err := a.db.Query(r.Context(), `
 SELECT m, c.remaining, c.reason
 FROM generate_series($1::int,$2::int,$3::int) AS minutes(m)
 CROSS JOIN LATERAL booking_capacity($4, $5, $6::timestamptz + make_interval(mins => m), $7, statement_timestamp()) c
 ORDER BY m`, policy.OpensMinute, policy.ClosesMinute-duration, policy.SlotMinutes, policy.Version, service, day, patientID)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer rows.Close()
	data := make([]slot, 0, (policy.ClosesMinute-policy.OpensMinute)/policy.SlotMinutes)
	now := time.Now()
	for rows.Next() {
		var minute int
		item := slot{PolicyVersion: policy.Version, DurationMinutes: duration}
		if err := rows.Scan(&minute, &item.Remaining, &item.Reason); err != nil {
			databaseError(w, err)
			return
		}
		item.LocalTime = clockTime(minute)
		if !day.Add(time.Duration(minute) * time.Minute).After(now) {
			item.Remaining, item.Reason = 0, "Time has passed"
		}
		item.Available = item.Remaining > 0
		data = append(data, item)
	}
	if err := rows.Err(); err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, data)
}

type appointmentEvent struct {
	ID         int64     `json:"id"`
	Status     string    `json:"status"`
	RecordedAt time.Time `json:"recordedAt"`
}

func (a app) history(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 32)
	if err != nil || id < 1 {
		problem(w, 400, "Invalid appointment ID.")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	if !checkDemoInstance(w, r, tx, r.URL.Query().Get("instance")) {
		return
	}
	if !doctorVisitAccess(w, r, tx, int64(id)) {
		return
	}
	var exists int
	err = tx.QueryRow(r.Context(), "SELECT id FROM appointments WHERE id = $1", id).Scan(&exists)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Appointment not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	rows, err := tx.Query(r.Context(), `SELECT id, status, recorded_at FROM appointment_events WHERE appointment_id = $1 ORDER BY id`, id)
	if err != nil {
		databaseError(w, err)
		return
	}
	data, err := pgx.CollectRows(rows, pgx.RowToStructByPos[appointmentEvent])
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, append([]appointmentEvent{}, data...))
}
