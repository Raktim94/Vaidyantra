package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestReceptionStaffSessions(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("requires a fresh disposable PostgreSQL database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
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
	const issuer = "https://staff-fixture.invalid"
	exec(schema)
	defer func() {
		exec("DELETE FROM staff_reception_audit WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer = $1)", issuer)
		exec("DELETE FROM staff_grants WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer = $1)", issuer)
		exec("DELETE FROM staff_accounts WHERE issuer = $1", issuer)
		exec("DELETE FROM booking_requests WHERE request_key = 'staff-fixture-9985'")
		exec("DELETE FROM appointment_events WHERE appointment_id IN (SELECT id FROM appointments WHERE patient_id IN (SELECT id FROM patients WHERE alias = 'Demo Patient 9985'))")
		exec("DELETE FROM appointments WHERE patient_id IN (SELECT id FROM patients WHERE alias = 'Demo Patient 9985')")
		exec("DELETE FROM patients WHERE alias = 'Demo Patient 9985'")
	}()
	exec("INSERT INTO staff_accounts (issuer, subject) VALUES ($1, 'demo-receptionist'), ($1, 'demo-viewer')", issuer)
	exec(`INSERT INTO staff_grants (staff_id, facility_id, role)
		SELECT a.id, f.id, CASE a.subject WHEN 'demo-receptionist' THEN 'receptionist' ELSE 'reception_viewer' END
		FROM staff_accounts a CROSS JOIN staff_facility f WHERE a.issuer = $1`, issuer)
	zone, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	a := app{db: db, zone: zone, staffAccess: true}
	handler := demoBoundary(a.routes())
	if _, err := a.createStaffSession(ctx, "https://other-fixture.invalid", "demo-receptionist"); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("unregistered issuer: %v", err)
	}
	issue := func(subject string) string {
		t.Helper()
		token, err := a.createStaffSession(ctx, issuer, subject)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	var bookingBody string
	call := func(method, path, token, csrf string, want int) *httptest.ResponseRecorder {
		t.Helper()
		body := `{"code":"9985"}`
		if method == "POST" && path == "/api/appointments" {
			body = bookingBody
		}
		if method == "PATCH" {
			body = `{"status":"checked_in"}`
		}
		r := httptest.NewRequest(method, "http://localhost:8080"+path, strings.NewReader(body)).WithContext(ctx)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-CSRF-Token", csrf)
		r.Header.Set("X-Staff-Role", "receptionist")
		r.Header.Set("X-Staff-ID", "00000000-0000-0000-0000-000000000000")
		r.Header.Set("X-Request-ID", "forged-request")
		if method == "POST" && path == "/api/appointments" {
			r.Header.Set("Idempotency-Key", "staff-fixture-9985")
		}
		if token != "" {
			r.AddCookie(staffSessionCookie(token))
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, w.Code, want, w.Body.String())
		}
		return w
	}
	for _, endpoint := range []struct{ method, path string }{
		{"GET", "/api/demo-instance"}, {"GET", "/api/patients"}, {"POST", "/api/patients"},
		{"GET", "/api/appointments"}, {"GET", "/api/availability"}, {"GET", "/api/scheduling-policy"}, {"GET", "/api/appointments/1/events"},
		{"POST", "/api/appointments"}, {"PATCH", "/api/appointments/1"}, {"GET", "/api/staff/session"},
		{"DELETE", "/api/staff/session"},
	} {
		call(endpoint.method, endpoint.path, "", "", 401)
	}
	session := func(token, role string) string {
		t.Helper()
		w := call("GET", "/api/staff/session", token, "", 200)
		var value struct {
			staffPrincipal
			CSRFToken string `json:"csrfToken"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &value); err != nil || value.Role != role ||
			value.StaffID == "" || value.FacilityID == "" || value.CSRFToken == "" || value.CSRFToken == token ||
			w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("session response did not contain the expected identity and separate CSRF token")
		}
		return value.CSRFToken
	}
	viewer := issue("demo-viewer")
	receptionist := issue("demo-receptionist")
	// Simulate a pre-migration session in a rolled-back transaction and verify backfill is repeatable.
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `ALTER TABLE staff_sessions ALTER COLUMN grant_id DROP NOT NULL`); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `UPDATE staff_sessions SET grant_id=NULL WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer=$1)`, issuer); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, assignmentSchema); err != nil {
		t.Fatalf("assignment migration: %v", err)
	}
	if _, err = tx.Exec(ctx, assignmentSchema); err != nil {
		t.Fatalf("assignment migration repeat: %v", err)
	}
	var missing int
	if err = tx.QueryRow(ctx, `SELECT count(*) FROM staff_sessions s JOIN staff_accounts a ON a.id=s.staff_id JOIN staff_grants g ON g.staff_id=s.staff_id AND g.facility_id=s.facility_id WHERE a.issuer=$1 AND s.grant_id IS DISTINCT FROM g.id`, issuer).Scan(&missing); err != nil || missing != 0 {
		t.Fatalf("pre-existing sessions were not bound to their grants: %d %v", missing, err)
	}
	if err = tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	viewerCSRF := session(viewer, "reception_viewer")
	receptionistCSRF := session(receptionist, "receptionist")
	// Clinical routes must enforce their own permission even when the caller has
	// a valid reception session and CSRF token. Check both reads and writes.
	call("GET", "/api/appointments/1/visit-note", receptionist, receptionistCSRF, 403)
	call("POST", "/api/appointments/1/visit-note", receptionist, receptionistCSRF, 403)
	call("GET", "/api/lab/orders", receptionist, receptionistCSRF, 403)
	call("GET", "/api/patients", viewer, "", 200)
	call("POST", "/api/patients", viewer, viewerCSRF, 403)
	call("POST", "/api/patients", receptionist, "", 403)
	call("POST", "/api/patients", receptionist, viewerCSRF, 403)
	registered := call("POST", "/api/patients", receptionist, receptionistCSRF, 201)
	var p patient
	if err := json.Unmarshal(registered.Body.Bytes(), &p); err != nil || p.ID == 0 {
		t.Fatal("expected a registered synthetic patient")
	}
	bookingBody = fmt.Sprintf(`{"patientId":%d,"service":"general","localTime":"2033-04-05T08:00"}`, p.ID)
	call("POST", "/api/appointments", viewer, viewerCSRF, 403)
	booked := call("POST", "/api/appointments", receptionist, receptionistCSRF, 201)
	var appointment struct{ ID int }
	if err := json.Unmarshal(booked.Body.Bytes(), &appointment); err != nil || appointment.ID == 0 {
		t.Fatal("expected a booked synthetic appointment")
	}
	replay := call("POST", "/api/appointments", receptionist, receptionistCSRF, 200)
	if replay.Body.String() != booked.Body.String() || replay.Header().Get("X-Request-ID") != "" {
		t.Fatal("booking replay should return the original appointment without a new write ID")
	}
	call("DELETE", "/api/staff/session", receptionist, "", 403)
	w := call("DELETE", "/api/staff/session", receptionist, receptionistCSRF, 204)
	cookies := w.Result().Cookies()
	if len(cookies) != 2 {
		t.Fatalf("logout returned %d cookies, want both session variants", len(cookies))
	}
	seen := map[string]bool{}
	for _, cookie := range cookies {
		if (cookie.Name != staffCookie && cookie.Name != staffCookiePlain) || seen[cookie.Name] ||
			cookie.MaxAge >= 0 || cookie.Value != "" || cookie.Secure != (cookie.Name == staffCookie) ||
			!cookie.HttpOnly || cookie.Path != "/" || cookie.SameSite != http.SameSiteStrictMode || cookie.Domain != "" {
			t.Fatalf("logout returned an invalid expired cookie: %+v", cookie)
		}
		seen[cookie.Name] = true
	}
	call("POST", "/api/appointments", receptionist, receptionistCSRF, 401)
	// Revocation must block new writes as well as replay of a committed booking.
	call("POST", "/api/patients", receptionist, receptionistCSRF, 401)
	call("PATCH", fmt.Sprintf("/api/appointments/%d", appointment.ID), receptionist, receptionistCSRF, 401)
	exec("UPDATE staff_grants SET role = 'receptionist' WHERE staff_id = (SELECT id FROM staff_accounts WHERE issuer = $1 AND subject = 'demo-viewer')", issuer)
	session(viewer, "receptionist")
	appointmentPath := fmt.Sprintf("/api/appointments/%d", appointment.ID)
	changed := call("PATCH", appointmentPath, viewer, viewerCSRF, 200)
	call("PATCH", appointmentPath, viewer, viewerCSRF, 409)
	for _, write := range []struct {
		response        *httptest.ResponseRecorder
		action, subject string
		id              int
	}{
		{registered, "patient.register", "demo-receptionist", p.ID},
		{booked, "appointment.book", "demo-receptionist", appointment.ID},
		{changed, "appointment.checked_in", "demo-viewer", appointment.ID},
	} {
		requestID := write.response.Header().Get("X-Request-ID")
		if requestID == "" || requestID == "forged-request" {
			t.Fatalf("%s: missing server-owned request ID", write.action)
		}
		var matched bool
		err := db.QueryRow(ctx, `SELECT EXISTS (
			SELECT 1 FROM staff_reception_audit log
			JOIN staff_accounts account ON account.id = log.staff_id
			JOIN staff_facility facility ON facility.id = log.facility_id
			JOIN demo_instance instance ON instance.id = log.instance_id
			WHERE log.request_id = $1::text::uuid AND log.action = $2 AND log.record_id = $3
			AND account.issuer = $4 AND account.subject = $5 AND log.source = 'staff_api'
			AND log.recorded_at <= clock_timestamp()
		)`, requestID, write.action, write.id, issuer, write.subject).Scan(&matched)
		if err != nil || !matched {
			t.Fatalf("%s: expected attributed audit record: %v", write.action, err)
		}
	}
	var auditCount int
	err = db.QueryRow(ctx, `SELECT count(*) FROM staff_reception_audit
		WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer = $1)`, issuer).Scan(&auditCount)
	if err != nil || auditCount != 3 {
		t.Fatalf("expected exactly three committed staff audit records, got %d: %v", auditCount, err)
	}
	history := call("GET", appointmentPath+"/events", viewer, "", 200)
	if strings.Contains(history.Body.String(), "staffId") ||
		strings.Contains(history.Body.String(), changed.Header().Get("X-Request-ID")) {
		t.Fatal("public event shape must not reveal staff audit data")
	}
	for _, scenario := range []struct {
		name, method, path, body string
		handler                  http.HandlerFunc
		revoke                   bool
	}{
		{"registration after logout", "POST", "/api/patients", `{"code":"9985"}`, a.register, true},
		{"booking replay after logout", "POST", "/api/appointments", bookingBody, a.book, true},
		{"transition after logout", "PATCH", appointmentPath, `{"status":"handed_off"}`, a.transition, true},
		{"transition after downgrade", "PATCH", appointmentPath, `{"status":"handed_off"}`, a.transition, false},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			token := issue("demo-viewer")
			csrf := csrfToken(token)
			r := httptest.NewRequest(scenario.method, scenario.path, strings.NewReader(scenario.body)).WithContext(ctx)
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("X-CSRF-Token", csrf)
			r.Header.Set("Idempotency-Key", "staff-fixture-9985")
			r.SetPathValue("id", fmt.Sprint(appointment.ID))
			r.AddCookie(staffSessionCookie(token))

			// Change authorization after the route guard, before the write transaction.
			want := http.StatusUnauthorized
			guardPassed := false
			checked := a.requireStaff(receptionWrite, func(w http.ResponseWriter, r *http.Request) {
				guardPassed = true
				if scenario.revoke {
					out := httptest.NewRecorder()
					a.logoutStaff(out, r)
					if out.Code != http.StatusNoContent {
						t.Fatalf("could not revoke test session: %d", out.Code)
					}
				} else {
					want = http.StatusForbidden
					setGrant := func(role string) {
						t.Helper()
						if _, err := db.Exec(ctx, `UPDATE staff_grants SET role = $2 WHERE staff_id =
							(SELECT id FROM staff_accounts WHERE issuer = $1 AND subject = 'demo-viewer')`, issuer, role); err != nil {
							t.Fatal(err)
						}
					}
					setGrant("reception_viewer")
					defer setGrant("receptionist")
				}
				scenario.handler(w, r)
			})
			w := httptest.NewRecorder()
			checked.ServeHTTP(w, r)
			if !guardPassed || w.Code != want {
				t.Fatalf("route guard passed = %t, got %d, want %d: %s", guardPassed, w.Code, want, w.Body.String())
			}
		})
	}

	t.Run("transition after account disabled", func(t *testing.T) {
		token := issue("demo-viewer")
		r := httptest.NewRequest("PATCH", appointmentPath, strings.NewReader(`{"status":"handed_off"}`)).WithContext(ctx)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-CSRF-Token", csrfToken(token))
		r.SetPathValue("id", fmt.Sprint(appointment.ID))
		r.AddCookie(staffSessionCookie(token))
		guardPassed := false
		checked := a.requireStaff(receptionWrite, func(w http.ResponseWriter, r *http.Request) {
			guardPassed = true
			if _, err := db.Exec(ctx, `UPDATE staff_accounts SET enabled=false WHERE issuer=$1 AND subject='demo-viewer'`, issuer); err != nil {
				t.Fatal(err)
			}
			defer func() {
				if _, err := db.Exec(ctx, `UPDATE staff_accounts SET enabled=true WHERE issuer=$1 AND subject='demo-viewer'`, issuer); err != nil {
					t.Error(err)
				}
			}()
			a.transition(w, r)
		})
		w := httptest.NewRecorder()
		checked.ServeHTTP(w, r)
		if !guardPassed || w.Code != http.StatusUnauthorized {
			t.Fatalf("route guard passed = %t, got %d, want 401: %s", guardPassed, w.Code, w.Body.String())
		}
	})

	expired := issue("demo-viewer")
	hash := sessionDigest(expired)
	exec("UPDATE staff_sessions SET created_at = now() - interval '2 hours', expires_at = now() - interval '1 hour' WHERE token_hash = $1", hash[:])
	call("GET", "/api/patients", expired, "", 401)
	secondViewerSession := issue("demo-viewer")
	exec("UPDATE staff_accounts SET enabled = false WHERE issuer = $1 AND subject = 'demo-viewer'", issuer)
	call("GET", "/api/patients", viewer, "", 401)
	if _, err := a.createStaffSession(ctx, issuer, "demo-viewer"); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("disabled account: %v", err)
	}
	exec("UPDATE staff_accounts SET enabled = true WHERE issuer = $1 AND subject = 'demo-viewer'", issuer)
	call("GET", "/api/patients", viewer, "", 401)
	call("GET", "/api/patients", secondViewerSession, "", 401)
	viewer = issue("demo-viewer")
	session(viewer, "receptionist")

	var instanceID string
	if err := db.QueryRow(ctx, "SELECT id::text FROM demo_instance WHERE singleton").Scan(&instanceID); err != nil {
		t.Fatal(err)
	}
	defer exec("UPDATE demo_instance SET id = $1::text::uuid WHERE singleton", instanceID)
	exec("UPDATE demo_instance SET id = gen_random_uuid() WHERE singleton")
	call("GET", "/api/patients", viewer, "", 401)
	replacement := issue("demo-viewer")
	session(replacement, "receptionist")

	exec("DELETE FROM staff_grants WHERE staff_id = (SELECT id FROM staff_accounts WHERE issuer = $1 AND subject = 'demo-viewer')", issuer)
	call("GET", "/api/patients", replacement, "", 401)
	exec(`INSERT INTO staff_grants (staff_id, facility_id, role)
		SELECT a.id, f.id, 'receptionist' FROM staff_accounts a CROSS JOIN staff_facility f
		WHERE a.issuer = $1 AND a.subject = 'demo-viewer'`, issuer)
	call("GET", "/api/patients", replacement, "", 401)
	session(issue("demo-viewer"), "receptionist")

}

func TestDemoStaffSignIn(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL is required")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(ctx, schema); err != nil {
		t.Fatal(err)
	}
	zone, _ := time.LoadLocation("Asia/Kolkata")
	off := app{db: db, zone: zone, staffAccess: true}
	if r := httptest.NewRecorder(); func() bool {
		off.routes().ServeHTTP(r, httptest.NewRequest("POST", "/api/staff/demo-login", strings.NewReader(`{"subject":"demo-admin"}`)))
		return r.Code != 404 && r.Code != 405
	}() {
		t.Fatalf("sign-in route exists without the flag: %d", r.Code)
	}
	on := app{db: db, zone: zone, staffAccess: true, demoSignIn: true}
	if err := seedDemoStaff(ctx, on); err != nil {
		t.Fatal(err)
	}
	handler := on.routes()
	post := func(body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/api/staff/demo-login", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		handler.ServeHTTP(w, r)
		return w
	}
	if w := post(`{"subject":"someone-else"}`); w.Code != 400 {
		t.Fatalf("unknown subject got %d", w.Code)
	}
	for _, account := range demoStaffAccounts {
		w := post(`{"subject":"` + account.Subject + `"}`)
		if w.Code != 204 || len(w.Result().Cookies()) != 1 {
			t.Fatalf("%s sign-in got %d", account.Subject, w.Code)
		}
		r := httptest.NewRequest("GET", "/api/staff/session", nil)
		r.AddCookie(w.Result().Cookies()[0])
		s := httptest.NewRecorder()
		handler.ServeHTTP(s, r)
		if s.Code != 200 || !strings.Contains(s.Body.String(), `"role":"`+account.Role+`"`) {
			t.Fatalf("%s session %d: %s", account.Subject, s.Code, s.Body)
		}
	}

	// The directory lists enabled colleagues by name for pickers, and only to signed-in staff.
	directory := func(cookie *http.Cookie) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/api/staff/directory", nil)
		if cookie != nil {
			r.AddCookie(cookie)
		}
		handler.ServeHTTP(w, r)
		return w
	}
	if w := directory(nil); w.Code != 401 {
		t.Fatalf("anonymous directory got %d", w.Code)
	}
	viewer := post(`{"subject":"demo-viewer"}`).Result().Cookies()[0]
	listed := directory(viewer)
	if listed.Code != 200 || !strings.Contains(listed.Body.String(), `"displayName":"Second demo receptionist","role":"receptionist"`) || strings.Contains(listed.Body.String(), "subject") {
		t.Fatalf("directory %d: %s", listed.Code, listed.Body)
	}
	if _, err := db.Exec(ctx, `UPDATE staff_accounts SET enabled=false WHERE subject='demo-receptionist-2'`); err != nil {
		t.Fatal(err)
	}
	if w := directory(viewer); strings.Contains(w.Body.String(), "Second demo receptionist") {
		t.Fatalf("disabled account still listed: %s", w.Body)
	}
	if _, err := db.Exec(ctx, `UPDATE staff_accounts SET enabled=true WHERE subject='demo-receptionist-2'`); err != nil {
		t.Fatal(err)
	}
}

func TestReceptionistPermissionBoundary(t *testing.T) {
	receptionist := staffPrincipal{Role: "receptionist"}
	for _, p := range []permission{receptionRead, receptionWrite, scheduleRead, staffSelf} {
		if !receptionist.allows(p) {
			t.Errorf("receptionist must be allowed %s", p)
		}
	}
	for _, p := range []permission{clinicalRead, clinicalWrite, labRead, labOrder, labResult, pharmacyRead, staffManage, permission("finance.read"), permission("finance.write")} {
		if receptionist.allows(p) {
			t.Errorf("receptionist must not be allowed %s", p)
		}
	}
}

// Cover all registered permissions, including non-clinical operational writes,
// so adding a role grant cannot silently broaden receptionist authority.
func TestReceptionistPermissionMatrix(t *testing.T) {
	permissions := []permission{receptionRead, receptionWrite, visitProgress, nursingHandoffs, facilityClockRead, scheduleRead, schedulePublish, staffSelf, identityResolve, inventoryRead, inventoryWrite, clinicalRead, clinicalWrite, labRead, labOrder, labResult, pharmacyRead, staffManage, bedRead, bedManage, bedWard, bedClean, operationsRead, permission("finance.read"), permission("finance.write")}
	allowed := map[permission]bool{receptionRead: true, receptionWrite: true, scheduleRead: true, staffSelf: true}
	principal := staffPrincipal{Role: "receptionist"}
	for _, p := range permissions {
		if got := principal.allows(p); got != allowed[p] {
			t.Errorf("permission %q: got %t, want %t", p, got, allowed[p])
		}
	}
}

func TestFacilityAdminPermissionsAreExplicit(t *testing.T) {
	admin := staffPrincipal{Role: "facility_admin"}
	for _, p := range []permission{receptionRead, receptionWrite, scheduleRead, schedulePublish, staffSelf, identityResolve, inventoryRead, inventoryWrite, staffManage, operationsRead} {
		if !admin.allows(p) {
			t.Fatalf("facility admin must be allowed %s", p)
		}
	}
	for _, p := range []permission{clinicalRead, clinicalWrite, labRead, labOrder, labResult, pharmacyRead, permission("future.permission")} {
		if admin.allows(p) {
			t.Fatalf("facility admin must not be allowed %s", p)
		}
	}
}

func TestDoctorCanOnlyReadProgressAndSignVisitNotes(t *testing.T) {
	doctor := staffPrincipal{Role: "doctor"}
	for _, p := range []permission{visitProgress, scheduleRead, staffSelf, clinicalRead, clinicalWrite} {
		if !doctor.allows(p) {
			t.Fatalf("doctor must be allowed %s", p)
		}
	}
	for _, p := range []permission{receptionRead, receptionWrite, schedulePublish, identityResolve, inventoryRead, inventoryWrite} {
		if doctor.allows(p) {
			t.Fatalf("doctor must not be allowed %s", p)
		}
	}
}

// Upgrade an actual legacy-shaped schema and roll it back as an interrupted migration.
func TestAssignmentUpgradeFromLegacySchema(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("requires disposable PostgreSQL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `CREATE SCHEMA assignment_upgrade_fixture;
 SET LOCAL search_path TO assignment_upgrade_fixture,public;
 CREATE TABLE staff_accounts(id uuid PRIMARY KEY);
 CREATE TABLE staff_facility(id uuid PRIMARY KEY);
 CREATE TABLE staff_reception_audit(id bigint);
 CREATE TABLE staff_grants(staff_id uuid NOT NULL REFERENCES staff_accounts(id), facility_id uuid NOT NULL REFERENCES staff_facility(id), role text NOT NULL, department_id bigint, PRIMARY KEY(staff_id,facility_id));
 CREATE TABLE staff_sessions(staff_id uuid NOT NULL,facility_id uuid NOT NULL, FOREIGN KEY(staff_id,facility_id) REFERENCES staff_grants(staff_id,facility_id) ON DELETE CASCADE);
 INSERT INTO staff_accounts VALUES ('00000000-0000-0000-0000-000000000001'),('00000000-0000-0000-0000-000000000002');
 INSERT INTO staff_facility VALUES ('00000000-0000-0000-0000-000000000003');
 INSERT INTO staff_grants VALUES ('00000000-0000-0000-0000-000000000001','00000000-0000-0000-0000-000000000003','doctor',1);
 INSERT INTO staff_sessions VALUES ('00000000-0000-0000-0000-000000000001','00000000-0000-0000-0000-000000000003');`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, assignmentSchema); err != nil {
		t.Fatalf("legacy upgrade: %v", err)
	}
	if _, err = tx.Exec(ctx, assignmentSchema); err != nil {
		t.Fatalf("repeat upgrade: %v", err)
	}
	var matches bool
	if err = tx.QueryRow(ctx, `SELECT s.grant_id=g.id FROM staff_sessions s JOIN staff_grants g USING(staff_id,facility_id)`).Scan(&matches); err != nil || !matches {
		t.Fatalf("legacy session not preserved: %v", err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO staff_grants(staff_id,facility_id,role,department_id,is_primary) VALUES ('00000000-0000-0000-0000-000000000001','00000000-0000-0000-0000-000000000003','doctor',2,false)`); err != nil {
		t.Fatalf("second assignment: %v", err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO staff_grants(staff_id,facility_id,role,department_id) VALUES ('00000000-0000-0000-0000-000000000002','00000000-0000-0000-0000-000000000003','doctor',1); SAVEPOINT foreign_assignment`); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `UPDATE staff_sessions SET grant_id=(SELECT id FROM staff_grants WHERE staff_id='00000000-0000-0000-0000-000000000002')`); err == nil {
		t.Fatal("session accepted another staff member's assignment")
	}
	if _, err = tx.Exec(ctx, `ROLLBACK TO SAVEPOINT foreign_assignment`); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO staff_facility VALUES ('00000000-0000-0000-0000-000000000004'); INSERT INTO staff_grants(staff_id,facility_id,role,department_id) VALUES ('00000000-0000-0000-0000-000000000001','00000000-0000-0000-0000-000000000004','doctor',1); SAVEPOINT foreign_facility`); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `UPDATE staff_sessions SET grant_id=(SELECT id FROM staff_grants WHERE facility_id='00000000-0000-0000-0000-000000000004')`); err == nil {
		t.Fatal("session accepted an assignment from another facility")
	}
	if _, err = tx.Exec(ctx, `ROLLBACK TO SAVEPOINT foreign_facility`); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `SAVEPOINT assignment_policy`); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `UPDATE staff_grants SET active=false WHERE is_primary`); err == nil {
		t.Fatal("database allowed a primary assignment to be retired")
	}
	if _, err = tx.Exec(ctx, `ROLLBACK TO SAVEPOINT assignment_policy`); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO staff_grants(staff_id,facility_id,role,is_primary) VALUES ('00000000-0000-0000-0000-000000000001','00000000-0000-0000-0000-000000000003','facility_admin',false)`); err == nil {
		t.Fatal("database allowed an additional administrator assignment")
	}
	if _, err = tx.Exec(ctx, `ROLLBACK TO SAVEPOINT assignment_policy`); err != nil {
		t.Fatal(err)
	}
	if err = tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	var exists bool
	if err = db.QueryRow(ctx, `SELECT to_regnamespace('assignment_upgrade_fixture') IS NOT NULL`).Scan(&exists); err != nil || exists {
		t.Fatalf("interrupted migration did not roll back: %v", err)
	}
}

// Unknown roles and permissions must never acquire authority as the role matrix grows.
func TestStaffAuthorizationDefaultsToDeny(t *testing.T) {
	roles := []string{"", "unknown", "receptionist", "reception_viewer", "doctor", "nurse", "facility_admin", "bed_manager", "housekeeping", "pharmacist", "lab_technician", "identity_steward", "stores_manager", "stores_viewer", "scheduling_admin"}
	for _, role := range roles {
		t.Run("role="+role, func(t *testing.T) {
			if (staffPrincipal{Role: role}).allows(permission("future.unregistered.permission")) {
				t.Fatal("unregistered permission was granted")
			}
		})
	}
	for _, role := range []string{"", "unknown", "Receptionist", "receptionist "} {
		if (staffPrincipal{Role: role}).allows(receptionWrite) {
			t.Errorf("unrecognized role %q received reception write permission", role)
		}
	}
}

func TestPasswordChangeRequirementBlocksGovernedWrites(t *testing.T) {
	p := staffPrincipal{Role: "receptionist", MustChangePassword: true}
	if p.mayUsePermission(receptionWrite) {
		t.Fatal("password change requirement must block reception writes")
	}
	if !p.mayUsePermission(staffSelf) {
		t.Fatal("staff must retain access to their own account")
	}
	p.MustChangePassword = false
	if !p.mayUsePermission(receptionWrite) {
		t.Fatal("receptionist should be able to write after changing password")
	}
}

// The password reset gate applies to every role and every operational permission,
// including reads; otherwise a newly reset account could bypass the change.
func TestPasswordChangeGateAcrossRoles(t *testing.T) {
	roles := []string{"facility_admin", "receptionist", "reception_viewer", "doctor", "nurse", "bed_manager", "housekeeping", "pharmacist", "lab_technician", "identity_steward", "stores_manager", "stores_viewer", "scheduling_admin"}
	permissions := []permission{receptionRead, receptionWrite, visitProgress, nursingHandoffs, facilityClockRead, scheduleRead, schedulePublish, identityResolve, inventoryRead, inventoryWrite, clinicalRead, clinicalWrite, labRead, labOrder, labResult, pharmacyRead, staffManage, bedRead, bedManage, bedWard, bedClean, operationsRead}
	for _, role := range roles {
		t.Run(role, func(t *testing.T) {
			p := staffPrincipal{Role: role, MustChangePassword: true}
			if !p.mayUsePermission(staffSelf) {
				t.Fatal("account access required to change password")
			}
			for _, permission := range permissions {
				if p.mayUsePermission(permission) {
					t.Errorf("password change gate allowed %s", permission)
				}
			}
		})
	}
}
