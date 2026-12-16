package main

import (
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

type appointment struct {
	ID           int        `json:"id"`
	Instance     string     `json:"instance"`
	Alias        string     `json:"alias"`
	Service      string     `json:"service"`
	StartsAt     time.Time  `json:"startsAt"`
	Status       string     `json:"status"`
	FullName     *string    `json:"fullName,omitempty"`
	WaitingSince *time.Time `json:"waitingSince,omitempty"`
}

var requestKey = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)

func validService(service string) bool {
	return service == "general" || service == "follow-up"
}

type bookingInput struct {
	PatientID     int
	Service       string
	LocalTime     string
	PolicyVersion int
	// Optional. Checked against the facility's active departments inside the booking transaction.
	DepartmentID *int64 `json:"departmentId,omitempty"`
}

func (a app) book(w http.ResponseWriter, r *http.Request) {
	a.reserve(w, r, false)
}

func (a app) hold(w http.ResponseWriter, r *http.Request) {
	a.reserve(w, r, true)
}

func (a app) reserve(w http.ResponseWriter, r *http.Request, hold bool) {
	var input bookingInput
	if !decode(w, r, &input) {
		return
	}
	if input.PatientID < 1 || !validService(input.Service) || input.PolicyVersion < 0 {
		problem(w, 400, "Select a patient and a service.")
		return
	}
	start, err := time.ParseInLocation(localTimeLayout, input.LocalTime, a.zone)
	if err != nil || start.Year() < 1 || start.Format(localTimeLayout) != input.LocalTime {
		problem(w, 400, "Select a valid appointment time.")
		return
	}
	key := r.Header.Get("Idempotency-Key")
	if (hold || key != "") && !requestKey.MatchString(key) {
		problem(w, 400, "Use an idempotency key with 1–128 letters, digits, underscores or hyphens.")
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
	if !checkBookingDepartment(w, r, tx, input.DepartmentID) {
		return
	}
	if key != "" {
		// Serialize retries of one intent, including requests arriving before commit.
		if _, err = tx.Exec(r.Context(), "SELECT pg_advisory_xact_lock(hashtextextended($1, 0))", key); err != nil {
			databaseError(w, err)
			return
		}
		replay := replayBooking
		if hold {
			replay = replayHold
		}
		if replay(w, r, tx, key, input, start) {
			return
		}
	}
	if !allowFutureVisit(w, start) {
		return
	}
	policy, err := loadSchedulingPolicy(r.Context(), tx, start.Format(time.DateOnly), a.zone)
	if err != nil {
		databaseError(w, err)
		return
	}
	if input.PolicyVersion != 0 && input.PolicyVersion != policy.Version {
		problem(w, 409, "The appointment schedule changed. Refresh and select an available time.")
		return
	}
	if !policy.allows(start, input.Service) {
		problem(w, 400, "Select a time on the appointment schedule.")
		return
	}
	input.PolicyVersion = policy.Version
	if hold {
		createHold(w, r, tx, key, input, start)
		return
	}
	saveBooking(w, r, tx, key, input, start, nil)
}

func allowFutureVisit(w http.ResponseWriter, start time.Time) bool {
	if !start.After(time.Now()) {
		problem(w, 409, "That appointment time has passed. Choose a future time.")
		return false
	}
	return true
}

func replayBooking(w http.ResponseWriter, r *http.Request, tx pgx.Tx, key string, input bookingInput, start time.Time) bool {
	var savedID, savedPatient, savedVersion int
	var savedService string
	var savedStart time.Time
	err := tx.QueryRow(r.Context(), `
			SELECT b.appointment_id, b.patient_id, b.service, b.starts_at, a.scheduling_policy_version
			FROM booking_requests b JOIN appointments a ON a.id = b.appointment_id
			WHERE b.request_key = $1`, key).Scan(&savedID, &savedPatient, &savedService, &savedStart, &savedVersion)
	if err == nil {
		if savedPatient != input.PatientID || savedService != input.Service || !savedStart.Equal(start) ||
			(input.PolicyVersion != 0 && input.PolicyVersion != savedVersion) {
			problem(w, 409, "This booking key was already used for different details.")
			return true
		}
		respond(w, 200, map[string]int{"id": savedID})
		return true
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return true
	}
	return false
}

func (a app) lockBooking(w http.ResponseWriter, r *http.Request, tx pgx.Tx) bool {
	if !checkDemoInstance(w, r, tx, r.Header.Get("Demo-Instance")) {
		return false
	}
	// Keep the selected policy stable until the booking commits.
	var found bool
	if err := tx.QueryRow(r.Context(), "SELECT singleton FROM staff_facility WHERE singleton FOR SHARE").Scan(&found); err != nil {
		databaseError(w, err)
		return false
	}
	if !a.authorizeStaffWrite(w, r, tx, receptionWrite) {
		return false
	}
	return true
}

func insertAppointment(r *http.Request, tx pgx.Tx, input bookingInput, start time.Time, holdID *int) (int, error) {
	var id int
	err := tx.QueryRow(r.Context(), `
  WITH booking AS (
   INSERT INTO appointments (patient_id, service, starts_at, scheduling_policy_version, hold_id, department_id) VALUES ($1, $2, $3, $4, $5, $6)
   RETURNING id, status
  )
  INSERT INTO appointment_events (appointment_id, status)
  SELECT id, status FROM booking RETURNING appointment_id`, input.PatientID, input.Service, start, input.PolicyVersion, holdID, input.DepartmentID).Scan(&id)
	return id, err
}

func saveBooking(w http.ResponseWriter, r *http.Request, tx pgx.Tx, key string, input bookingInput, start time.Time, holdID *int) {
	id, err := insertAppointment(r, tx, input, start, holdID)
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
	case "checked_in", "cancelled", "late", "no_show":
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
	if (input.Status == "late" || input.Status == "no_show") && !a.staffAccess {
		problem(w, 403, "Attendance exceptions require authenticated staff.")
		return
	}
	if (input.Status == "late" || input.Status == "no_show") && r.Header.Get("Demo-Instance") == "" {
		problem(w, 400, "Select an appointment from the current queue.")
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
	if !a.authorizeStaffWrite(w, r, tx, receptionWrite) {
		return
	}
	tag, err := tx.Exec(r.Context(), `
		WITH transition AS (
			UPDATE appointments SET status = $2 WHERE id = $1 AND (status = $3 OR ($2 = 'handed_off' AND status = 'late'))
                AND ($2 NOT IN ('late', 'no_show') OR starts_at < statement_timestamp())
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
	day, err := parseFacilityDate(r.URL.Query().Get("date"), a.zone)
	if err != nil {
		problem(w, 400, "Select a valid appointment date.")
		return
	}
	if requestStaffPrincipal(r).Role == "nurse" && day.Format(time.DateOnly) != time.Now().In(a.zone).Format(time.DateOnly) {
		problem(w, 403, "The nursing handoff view is limited to today.")
		return
	}
	department, ok := parseDepartmentFilter(w, r)
	if !ok {
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT a.id, d.id::text, p.alias, a.service, a.starts_at, a.status, p.full_name,
            CASE WHEN a.status IN ('checked_in', 'late') THEN
                (SELECT max(e.recorded_at) FROM appointment_events e
                 WHERE e.appointment_id = a.id AND e.status IN ('checked_in', 'late'))
            END
        FROM appointments a JOIN patients p ON p.id = a.patient_id CROSS JOIN demo_instance d
		WHERE a.starts_at >= $1 AND a.starts_at < $2
          AND ($3::bigint = -1 OR ($3 = 0 AND a.department_id IS NULL) OR a.department_id = $3)
          AND ($4::text = '' OR EXISTS (SELECT 1 FROM staff_grants g WHERE g.id::text=$4 AND g.active AND g.department_id IS NOT DISTINCT FROM a.department_id))
          AND (NOT $5::boolean OR a.status = 'handed_off')
          ORDER BY a.starts_at, a.id`, day, day.AddDate(0, 0, 1), department, doctorScope(r), requestStaffPrincipal(r).Role == "nurse")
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
