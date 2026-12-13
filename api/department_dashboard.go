package main

import (
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

// parseDepartmentFilter returns -1 for all, 0 for unassigned, or a department ID.
func parseDepartmentFilter(w http.ResponseWriter, r *http.Request) (int64, bool) {
	value := r.URL.Query().Get("department")
	if value == "" {
		return -1, true
	}
	if value == "none" {
		return 0, true
	}
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id < 1 {
		problem(w, 400, "Choose a department from the list.")
		return 0, false
	}
	return id, true
}

// checkBookingDepartment rejects a department that does not exist or is switched off.
// It runs inside the booking transaction, so a department deactivated a moment ago cannot be used.
func checkBookingDepartment(w http.ResponseWriter, r *http.Request, tx pgx.Tx, id *int64) bool {
	if id == nil {
		return true
	}
	var active bool
	err := tx.QueryRow(r.Context(), `SELECT active FROM facility_departments WHERE id=$1`, *id).Scan(&active)
	if err == pgx.ErrNoRows || (err == nil && !active) {
		problem(w, 400, "Choose an active department.")
		return false
	}
	if err != nil {
		databaseError(w, err)
		return false
	}
	return true
}

type departmentDay struct {
	ID          *int64   `json:"id"` // null: visits booked without a department
	Name        string   `json:"name"`
	Kind        string   `json:"kind,omitempty"`
	Booked      int      `json:"booked"`    // not cancelled
	CheckedIn   int      `json:"checkedIn"` // arrived: waiting plus handed off
	Waiting     int      `json:"waiting"`   // checked in, not yet handed off
	HandedOff   int      `json:"handedOff"`
	NoShow      int      `json:"noShow"`
	AvgWaitMins *float64 `json:"avgWaitMinutes"` // check-in to handoff, handed-off visits only
	WaitSamples int      `json:"waitSamples"`
}

// One day of department counts for managers. Read-only and aggregated in the database;
// ?date=YYYY-MM-DD (facility date, default today) and ?department=<id>|none narrow it.
func (a app) departmentDashboard(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	day := r.URL.Query().Get("date")
	if day == "" {
		day = time.Now().In(a.zone).Format(time.DateOnly)
	}
	start, err := parseFacilityDate(day, a.zone)
	if err != nil {
		problem(w, 400, "Choose a valid date.")
		return
	}
	end := start.AddDate(0, 0, 1)
	filter := r.URL.Query().Get("department")
	var filterID *int64
	if filter != "" && filter != "none" {
		n, err := strconv.ParseInt(filter, 10, 64)
		if err != nil || n < 1 {
			problem(w, 400, "Choose a department from the list.")
			return
		}
		filterID = &n
	}

	rows, err := a.db.Query(ctx, `
WITH day AS (SELECT id, department_id, status FROM appointments WHERE starts_at >= $1 AND starts_at < $2),
waits AS (
 SELECT c.appointment_id, EXTRACT(epoch FROM (h.t - c.t)) / 60 AS mins
 FROM (SELECT appointment_id, min(recorded_at) t FROM appointment_events WHERE status = 'checked_in' GROUP BY 1) c
 JOIN (SELECT appointment_id, min(recorded_at) t FROM appointment_events WHERE status = 'handed_off' GROUP BY 1) h USING (appointment_id)
 WHERE h.t > c.t)
SELECT d.department_id,
 (count(*) FILTER (WHERE d.status <> 'cancelled'))::int,
 (count(*) FILTER (WHERE d.status IN ('checked_in', 'handed_off')))::int,
 (count(*) FILTER (WHERE d.status = 'checked_in'))::int,
 (count(*) FILTER (WHERE d.status = 'handed_off'))::int,
 (count(*) FILTER (WHERE d.status = 'no_show'))::int,
 avg(w.mins) FILTER (WHERE d.status = 'handed_off'),
 (count(w.mins) FILTER (WHERE d.status = 'handed_off'))::int
FROM day d LEFT JOIN waits w ON w.appointment_id = d.id GROUP BY d.department_id`, start, end)
	if err != nil {
		databaseError(w, err)
		return
	}
	byID := map[int64]departmentDay{}
	var none departmentDay
	for rows.Next() {
		var id *int64
		var row departmentDay
		if err := rows.Scan(&id, &row.Booked, &row.CheckedIn, &row.Waiting, &row.HandedOff, &row.NoShow, &row.AvgWaitMins, &row.WaitSamples); err != nil {
			rows.Close()
			databaseError(w, err)
			return
		}
		if id == nil {
			none = row
		} else {
			byID[*id] = row
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		databaseError(w, err)
		return
	}

	// Active departments always appear, with zeros when nothing is booked.
	deps, err := a.db.Query(ctx, `SELECT id, name, kind FROM facility_departments WHERE active ORDER BY lower(name)`)
	if err != nil {
		databaseError(w, err)
		return
	}
	out := struct {
		Date        string          `json:"date"`
		Departments []departmentDay `json:"departments"`
		Totals      departmentDay   `json:"totals"`
	}{Date: day, Departments: []departmentDay{}}
	for deps.Next() {
		var id int64
		var name, kind string
		if err := deps.Scan(&id, &name, &kind); err != nil {
			deps.Close()
			databaseError(w, err)
			return
		}
		row := byID[id]
		row.ID, row.Name, row.Kind = &id, name, kind
		delete(byID, id)
		if filter == "" || (filterID != nil && *filterID == id) {
			out.Departments = append(out.Departments, row)
		}
	}
	deps.Close()
	// Visits tied to a department that was later switched off still count: show them rather than drop them.
	for id, row := range byID {
		row.ID = new(int64)
		*row.ID = id
		row.Name = "Inactive department"
		if filter == "" || (filterID != nil && *filterID == id) {
			out.Departments = append(out.Departments, row)
		}
	}
	if none.Booked > 0 && (filter == "" || filter == "none") {
		none.Name = "No department"
		out.Departments = append(out.Departments, none)
	}
	var weighted float64
	for _, row := range out.Departments {
		out.Totals.Booked += row.Booked
		out.Totals.CheckedIn += row.CheckedIn
		out.Totals.Waiting += row.Waiting
		out.Totals.HandedOff += row.HandedOff
		out.Totals.NoShow += row.NoShow
		if row.AvgWaitMins != nil {
			weighted += *row.AvgWaitMins * float64(row.WaitSamples)
			out.Totals.WaitSamples += row.WaitSamples
		}
	}
	if out.Totals.WaitSamples > 0 {
		avg := weighted / float64(out.Totals.WaitSamples)
		out.Totals.AvgWaitMins = &avg
	}
	out.Totals.Name = "All shown"
	respond(w, 200, out)
}

// The active departments a booking may name. Names only, so reception can read it.
func (a app) activeDepartments(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.Query(r.Context(), `SELECT id, name, kind FROM facility_departments WHERE active ORDER BY lower(name)`)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer rows.Close()
	out := []departmentDay{}
	for rows.Next() {
		var d departmentDay
		var id int64
		if err := rows.Scan(&id, &d.Name, &d.Kind); err != nil {
			databaseError(w, err)
			return
		}
		d.ID = &id
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, out)
}
