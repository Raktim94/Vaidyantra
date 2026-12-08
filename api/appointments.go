package main

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

type appointment struct {
	ID       int       `json:"id"`
	Instance string    `json:"instance"`
	Alias    string    `json:"alias"`
	Service  string    `json:"service"`
	StartsAt time.Time `json:"startsAt"`
	Status   string    `json:"status"`
}

var requestKey = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)

const (
	clinicOpenHour  = 8
	clinicCloseHour = 18
	slotMinutes     = 30
)

func validService(service string) bool {
	return service == "general" || service == "follow-up"
}

func bookingTime(value string, zone *time.Location) (time.Time, error) {
	start, err := time.ParseInLocation("2006-01-02T15:04", value, zone)
	if err != nil || start.Hour() < clinicOpenHour || start.Hour() >= clinicCloseHour || start.Minute()%slotMinutes != 0 {
		return time.Time{}, fmt.Errorf("select a 30-minute slot between 08:00 and 18:00")
	}
	return start, nil
}

func (a app) book(w http.ResponseWriter, r *http.Request) {
	var input struct {
		PatientID int
		Service   string
		LocalTime string
	}
	if !decode(w, r, &input) {
		return
	}
	if input.PatientID < 1 || !validService(input.Service) {
		problem(w, 400, "Select a patient and a service.")
		return
	}
	start, err := bookingTime(input.LocalTime, a.zone)
	if err != nil {
		problem(w, 400, err.Error())
		return
	}
	key := r.Header.Get("Idempotency-Key")
	if key != "" && !requestKey.MatchString(key) {
		problem(w, 400, "Use an idempotency key with 1–128 letters, digits, underscores or hyphens.")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	if !checkDemoInstance(w, r, tx, r.Header.Get("Demo-Instance")) {
		return
	}
	if key != "" {
		// Serialize retries of one intent, including requests arriving before commit.
		if _, err = tx.Exec(r.Context(), "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", key); err != nil {
			databaseError(w, err)
			return
		}
		var savedID, savedPatient int
		var savedService string
		var savedStart time.Time
		err = tx.QueryRow(r.Context(), `SELECT appointment_id, patient_id, service, starts_at FROM booking_requests WHERE request_key = $1`, key).Scan(&savedID, &savedPatient, &savedService, &savedStart)
		if err == nil {
			if savedPatient != input.PatientID || savedService != input.Service || !savedStart.Equal(start) {
				problem(w, 409, "This booking key was already used for different details.")
				return
			}
			respond(w, 200, map[string]int{"id": savedID})
			return
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			databaseError(w, err)
			return
		}
	}
	var id int
	err = tx.QueryRow(r.Context(), `
  WITH booking AS (
   INSERT INTO appointments (patient_id, service, starts_at) VALUES ($1, $2, $3)
   RETURNING id, status
  )
  INSERT INTO appointment_events (appointment_id, status)
  SELECT id, status FROM booking RETURNING appointment_id`, input.PatientID, input.Service, start).Scan(&id)
	if err != nil {
		databaseError(w, err)
		return
	}
	if key != "" {
		_, err = tx.Exec(r.Context(), `INSERT INTO booking_requests (request_key, appointment_id, patient_id, service, starts_at) VALUES ($1, $2, $3, $4, $5)`, key, id, input.PatientID, input.Service, start)
		if err != nil {
			databaseError(w, err)
			return
		}
	}
	requestID, err := auditReceptionWrite(r, tx, "appointment.book", int64(id))
	if err != nil {
		databaseError(w, err)
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		databaseError(w, err)
		return
	}
	setAuditRequestID(w, requestID)
	respond(w, 201, map[string]int{"id": id})
}

func previousStatus(target string) string {
	switch target {
	case "checked_in", "cancelled":
		return "scheduled"
	case "handed_off":
		return "checked_in"
	default:
		return ""
	}
}

func (a app) transition(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 32)
	if err != nil || id < 1 {
		problem(w, 400, "Invalid appointment ID.")
		return
	}
	var input struct{ Status string }
	if !decode(w, r, &input) {
		return
	}
	previous := previousStatus(input.Status)
	if previous == "" {
		problem(w, 400, "Unknown appointment action.")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	if !checkDemoInstance(w, r, tx, r.Header.Get("Demo-Instance")) {
		return
	}
	tag, err := tx.Exec(r.Context(), `
		WITH transition AS (
			UPDATE appointments SET status = $2 WHERE id = $1 AND status = $3
			RETURNING id, status
		)
		INSERT INTO appointment_events (appointment_id, status)
		SELECT id, status FROM transition`, id, input.Status, previous)
	if err != nil {
		databaseError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		problem(w, 409, "Appointment unavailable for this action. Refresh the queue.")
		return
	}
	requestID, err := auditReceptionWrite(r, tx, "appointment."+input.Status, id)
	if err != nil {
		databaseError(w, err)
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		databaseError(w, err)
		return
	}
	setAuditRequestID(w, requestID)
	respond(w, 200, map[string]string{"status": input.Status})
}

func (a app) queue(w http.ResponseWriter, r *http.Request) {
	day, err := time.ParseInLocation(time.DateOnly, r.URL.Query().Get("date"), a.zone)
	if err != nil {
		problem(w, 400, "Select a valid appointment date.")
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT a.id, d.id::text, p.alias, a.service, a.starts_at, a.status
		FROM appointments a JOIN patients p ON p.id = a.patient_id CROSS JOIN demo_instance d
		WHERE a.starts_at >= $1 AND a.starts_at < $2 ORDER BY a.starts_at, a.id`, day, day.AddDate(0, 0, 1))
	if err != nil {
		databaseError(w, err)
		return
	}
	data, err := pgx.CollectRows(rows, pgx.RowToStructByPos[appointment])
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, append([]appointment{}, data...))
}
