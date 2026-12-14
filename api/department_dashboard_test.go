package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Department figures are server-aggregated and for facility administrators only.
// A booking may name a department, but only an active one.
func TestDepartmentDashboard(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("requires a fresh disposable PostgreSQL database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	const issuer = "https://department-dashboard-fixture.invalid"
	exec(schema)
	defer func() {
		ids := `SELECT id FROM appointments WHERE patient_id IN (SELECT id FROM patients WHERE alias ~ '^Demo Patient 71[0-9]{2}$')`
		exec("DELETE FROM staff_reception_audit WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer = $1)", issuer)
		exec("DELETE FROM booking_requests WHERE appointment_id IN (" + ids + ")")
		exec("DELETE FROM appointment_events WHERE appointment_id IN (" + ids + ")")
		exec("DELETE FROM appointments WHERE id IN (" + ids + ")")
		exec("DELETE FROM patients WHERE alias ~ '^Demo Patient 71[0-9]{2}$'")
		exec("DELETE FROM facility_departments WHERE name LIKE 'DeptDash %'")
		exec("DELETE FROM staff_grants WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer = $1)", issuer)
		exec("DELETE FROM staff_accounts WHERE issuer = $1", issuer)
	}()
	exec(`INSERT INTO staff_accounts (issuer, subject) VALUES ($1, 'dd-admin'), ($1, 'dd-doctor'), ($1, 'dd-reception')`, issuer)
	exec(`INSERT INTO staff_grants (staff_id, facility_id, role)
		SELECT a.id, f.id, CASE a.subject WHEN 'dd-admin' THEN 'facility_admin' WHEN 'dd-doctor' THEN 'doctor' ELSE 'receptionist' END
		FROM staff_accounts a CROSS JOIN staff_facility f WHERE a.issuer = $1`, issuer)
	var opd, lab, off int64
	dept := func(name, kind string, active bool) (id int64) {
		if err := db.QueryRow(ctx, `INSERT INTO facility_departments (facility_id, name, kind, active) SELECT id, $1, $2, $3 FROM staff_facility RETURNING id`, name, kind, active).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	opd, lab, off = dept("DeptDash OPD", "outpatient", true), dept("DeptDash Lab", "laboratory", true), dept("DeptDash Closed", "other", false)

	const day = "2031-04-07"
	visit := func(n int, clock string, status string, department any) int {
		var patient, id int
		if err := db.QueryRow(ctx, `INSERT INTO patients (alias) VALUES ($1) RETURNING id`, "Demo Patient "+strconv.Itoa(7100+n)).Scan(&patient); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow(ctx, `INSERT INTO appointments (patient_id, service, starts_at, status, scheduling_policy_version, department_id)
			VALUES ($1, 'general', $2::timestamptz, $3, 1, $4) RETURNING id`, patient, day+" "+clock+":00+00", status, department).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	// Opening hours are 08:00-18:00 in the policy's zone; the visits sit well inside the day.
	a1 := visit(1, "05:00", "handed_off", opd)
	a2 := visit(2, "05:30", "checked_in", opd)
	visit(3, "06:00", "scheduled", opd)
	visit(4, "06:30", "no_show", lab)
	visit(5, "07:00", "scheduled", nil)
	visit(6, "07:30", "cancelled", opd)
	exec(`INSERT INTO appointment_events (appointment_id, status, recorded_at) VALUES ($1,'checked_in',$2::timestamptz),($1,'handed_off',$2::timestamptz + interval '12 minutes')`, a1, day+" 05:00:00+00")

	// Repeated check-ins count once, by the first event date rather than the booking date.
	exec(`INSERT INTO appointment_events (appointment_id, status, recorded_at) VALUES ($1, 'checked_in', $2::timestamptz + interval '1 hour')`, a1, day+" 05:00:00+00")
	exec(`INSERT INTO appointment_events (appointment_id, status, recorded_at) VALUES ($1, 'checked_in', $2::timestamptz - interval '1 hour')`, a2, day+" 00:00:00+00")
	start, _ := time.Parse(time.DateOnly, day)
	history, err := arrivalHistory(ctx, db, start, start.AddDate(0, 0, 1), time.UTC)
	if err != nil || len(history) != 1 || history[0].Date != day || history[0].Service != "general" || history[0].Count != 1 {
		t.Fatalf("arrival events: %+v, %v", history, err)
	}
	priorHistory, err := arrivalHistory(ctx, db, start.AddDate(0, 0, -1), start, time.UTC)
	if err != nil || len(priorHistory) != 1 || priorHistory[0].Count != 1 {
		t.Fatalf("event date rather than booking date: %+v, %v", priorHistory, err)
	}
	zone, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	localStart := time.Date(2031, 4, 7, 0, 0, 0, 0, zone)
	localHistory, err := arrivalHistory(ctx, db, localStart, localStart.AddDate(0, 0, 1), zone)
	if err != nil || len(localHistory) != 1 || localHistory[0].Date != day || localHistory[0].Count != 2 {
		t.Fatalf("facility-local event dates: %+v, %v", localHistory, err)
	}
	emptyHistory, err := arrivalHistory(ctx, db, start.AddDate(0, 0, 1), start.AddDate(0, 0, 2), time.UTC)
	if err != nil || len(emptyHistory) != 0 {
		t.Fatalf("empty event dates: %+v, %v", emptyHistory, err)
	}

	var instance string
	if err = db.QueryRow(ctx, `SELECT id::text FROM demo_instance WHERE singleton`).Scan(&instance); err != nil {
		t.Fatal(err)
	}
	a := app{db: db, zone: time.UTC, staffAccess: true}
	handler := demoBoundary(a.routes())
	issue := func(subject string) string {
		token, err := a.createStaffSession(ctx, issuer, subject)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	admin, doctor, reception := issue("dd-admin"), issue("dd-doctor"), issue("dd-reception")
	call := func(method, path, body, token, key string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, "http://localhost:8080"+path, strings.NewReader(body)).WithContext(ctx)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Demo-Instance", instance)
		if key != "" {
			r.Header.Set("Idempotency-Key", key)
		}
		if token != "" {
			r.AddCookie(staffSessionCookie(token))
			r.Header.Set("X-CSRF-Token", csrfToken(token))
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, w.Code, want, w.Body.String())
		}
		return w.Body.String()
	}
	type report struct {
		Departments []departmentDay `json:"departments"`
		Totals      departmentDay   `json:"totals"`
	}
	fetch := func(query string, token string, want int) (r report) {
		body := call("GET", "/api/operations/departments?date="+day+query, "", token, "", want)
		if want == http.StatusOK {
			if err := json.Unmarshal([]byte(body), &r); err != nil {
				t.Fatal(err)
			}
		}
		return r
	}
	find := func(r report, name string) departmentDay {
		for _, d := range r.Departments {
			if d.Name == name {
				return d
			}
		}
		t.Fatalf("no %q row in %+v", name, r.Departments)
		return departmentDay{}
	}

	// Only the facility administrator may read it.
	call("GET", "/api/operations/recorded-arrivals", "", "", "", http.StatusUnauthorized)
	call("GET", "/api/operations/recorded-arrivals", "", reception, "", http.StatusForbidden)
	call("GET", "/api/operations/recorded-arrivals", "", admin, "", http.StatusOK)
	fetch("", "", http.StatusUnauthorized)
	fetch("", reception, http.StatusForbidden)
	fetch("", doctor, http.StatusForbidden)

	all := fetch("", admin, http.StatusOK)
	o := find(all, "DeptDash OPD")
	if o.Booked != 3 || o.CheckedIn != 2 || o.Waiting != 1 || o.HandedOff != 1 || o.NoShow != 0 || o.WaitSamples != 1 || o.AvgWaitMins == nil || *o.AvgWaitMins != 12 {
		t.Fatalf("OPD row wrong (cancelled visit must not count as booked): %+v", o)
	}
	l := find(all, "DeptDash Lab")
	if l.Booked != 1 || l.NoShow != 1 || l.CheckedIn != 0 || l.AvgWaitMins != nil {
		t.Fatalf("Lab row wrong: %+v", l)
	}
	if n := find(all, "No department"); n.Booked != 1 {
		t.Fatalf("unassigned row wrong: %+v", n)
	}
	for _, d := range all.Departments {
		if d.Name == "DeptDash Closed" {
			t.Fatal("an inactive department with no visits must not be listed")
		}
	}
	if all.Totals.Booked < 5 || all.Totals.HandedOff < 1 {
		t.Fatalf("totals wrong: %+v", all.Totals)
	}

	// Filters narrow the rows server-side; bad input is refused.
	one := fetch("&department="+strconv.FormatInt(lab, 10), admin, http.StatusOK)
	if len(one.Departments) != 1 || one.Departments[0].Name != "DeptDash Lab" || one.Totals.Booked != 1 {
		t.Fatalf("department filter wrong: %+v", one)
	}
	if none := fetch("&department=none", admin, http.StatusOK); len(none.Departments) != 1 || none.Departments[0].Name != "No department" {
		t.Fatalf("none filter wrong: %+v", none)
	}
	fetch("&department=abc", admin, http.StatusBadRequest)
	call("GET", "/api/operations/departments?date=2031-13-40", "", admin, "", http.StatusBadRequest)

	// Appointment filters are evaluated by the server, including unassigned visits.
	path := "/api/appointments?date=" + day
	if body := call("GET", path+"&department="+strconv.FormatInt(opd, 10), "", reception, "", http.StatusOK); !strings.Contains(body, "Demo Patient 7101") || strings.Contains(body, "Demo Patient 7104") || strings.Contains(body, "Demo Patient 7105") {
		t.Fatalf("department appointments: %s", body)
	}
	if body := call("GET", path+"&department=none", "", reception, "", http.StatusOK); !strings.Contains(body, "Demo Patient 7105") || strings.Contains(body, "Demo Patient 7101") {
		t.Fatalf("unassigned appointments: %s", body)
	}
	call("GET", path+"&department=invalid", "", reception, "", http.StatusBadRequest)
	call("GET", path+"&department=1", "", "", "", http.StatusUnauthorized)

	// Booking: the department is validated inside the transaction and stored.
	var patient int
	if err = db.QueryRow(ctx, `INSERT INTO patients (alias) VALUES ('Demo Patient 7190') RETURNING id`).Scan(&patient); err != nil {
		t.Fatal(err)
	}
	book := func(department any, key string, want int) {
		body, _ := json.Marshal(map[string]any{"patientId": patient, "service": "general", "localTime": "2031-04-08T10:00", "departmentId": department})
		call("POST", "/api/appointments", string(body), reception, key, want)
	}
	book(off, "dd-inactive", http.StatusBadRequest)
	book(999999999, "dd-unknown", http.StatusBadRequest)
	book(lab, "dd-ok", http.StatusCreated)
	var stored int64
	if err = db.QueryRow(ctx, `SELECT department_id FROM appointments WHERE patient_id = $1 AND status = 'scheduled'`, patient).Scan(&stored); err != nil || stored != lab {
		t.Fatalf("department not stored on the booking: %d, %v", stored, err)
	}
}
