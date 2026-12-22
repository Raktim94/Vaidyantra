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

func TestPasswordHashing(t *testing.T) {
	old := passwordIterations
	passwordIterations = 1000
	defer func() { passwordIterations = old }()
	hash, err := hashPassword("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if !verifyPassword(hash, "correct horse battery") || verifyPassword(hash, "correct horse batterY") || verifyPassword("garbage", "x") || verifyPassword("", "") {
		t.Fatal("password verification is wrong")
	}
	if validPassword("short") == "" || validPassword("aaaaaaaaaaaa") == "" || validPassword("a long enough password") != "" {
		t.Fatal("password policy is wrong")
	}
}

// First run -> setup token -> administrator -> colleague with a temporary password.
func TestFirstRunSetupAndStaffManagement(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("requires a fresh disposable PostgreSQL database")
	}
	old := passwordIterations
	passwordIterations = 1000
	defer func() { passwordIterations = old }()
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
	reset := func() {
		exec("DELETE FROM staff_assignment_audit")
		exec("DELETE FROM patient_registration_requests WHERE patient_id IN (SELECT id FROM patients WHERE full_name = 'Meera Das')")
		exec("DELETE FROM staff_reception_audit WHERE record_id IN (SELECT id FROM patients WHERE full_name = 'Meera Das')")
		exec("DELETE FROM patients WHERE full_name = 'Meera Das'")
		exec("DELETE FROM staff_admin_audit")
		exec("DELETE FROM facility_audit")
		exec("UPDATE staff_grants SET department_id=NULL")
		exec("DELETE FROM facility_departments")
		exec("UPDATE staff_facility SET facility_type=NULL, address=NULL, phone=NULL, email=NULL, registration_id=NULL")
		exec("DELETE FROM staff_sessions WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer='local')")
		exec("DELETE FROM staff_grants WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer='local')")
		exec("DELETE FROM staff_accounts WHERE issuer='local'")
		exec("UPDATE staff_facility SET name=NULL, setup_completed_at=NULL")
	}
	exec(schema)
	reset()
	defer reset()
	zone, _ := time.LoadLocation("Asia/Kolkata")
	a := app{db: db, zone: zone, staffAccess: true, real: true, setup: &setupGate{token: "setup-token-for-tests-1234"}}
	handler := openBoundary(a.routes())
	do := func(method, path, body string, cookie *http.Cookie, csrf string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Host = "clinic.lan:18080"
		if body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		if cookie != nil {
			r.AddCookie(cookie)
		}
		if csrf != "" {
			r.Header.Set("X-CSRF-Token", csrf)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	expect := func(w *httptest.ResponseRecorder, want int) {
		t.Helper()
		if w.Code != want {
			t.Fatalf("status %d, want %d: %s", w.Code, want, w.Body.String())
		}
	}
	cookieOf := func(w *httptest.ResponseRecorder) *http.Cookie {
		t.Helper()
		for _, c := range w.Result().Cookies() {
			if c.Value != "" {
				return c
			}
		}
		t.Fatal("no session cookie issued")
		return nil
	}
	csrfOf := func(c *http.Cookie) string { return csrfToken(c.Value) }

	// Before setup nothing is open and no one can sign in.
	status := do("GET", "/api/setup/status", "", nil, "")
	expect(status, 200)
	if !strings.Contains(status.Body.String(), `"setupRequired":true`) {
		t.Fatal(status.Body.String())
	}
	expect(do("POST", "/api/staff/login", `{"username":"owner","password":"whatever-12345"}`, nil, ""), 401)
	expect(do("GET", "/api/patients", "", nil, ""), 401)

	good := `{"token":"setup-token-for-tests-1234","profile":{"name":"Lakeside Clinic","type":"clinic","address":"12 Lake Road","phone":"+91 33 5550 0100","email":"hello@lakeside.example","registrationId":"REG-0042"},"departments":[{"name":"Outpatient","kind":"outpatient"},{"name":"Laboratory","kind":"laboratory"}],"name":"Asha Rao","username":"Asha","password":"a long enough password"}`
	expect(do("POST", "/api/setup/verify", `{"token":"wrong-token-wrong-token"}`, nil, ""), 403)
	expect(do("POST", "/api/setup/verify", `{"token":"setup-token-for-tests-1234"}`, nil, ""), 204)
	badProfile := strings.Replace(good, `"type":"clinic"`, `"type":"spaceship"`, 1)
	expect(do("POST", "/api/setup", badProfile, nil, ""), 400)
	expect(do("POST", "/api/setup", strings.Replace(good, `"email":"hello@lakeside.example"`, `"email":"not an email"`, 1), nil, ""), 400)
	expect(do("POST", "/api/setup", strings.Replace(good, `"name":"Laboratory"`, `"name":"outpatient"`, 1), nil, ""), 400) // duplicate name, any case
	var rejected int
	_ = db.QueryRow(ctx, "SELECT (SELECT count(*) FROM facility_departments)+(SELECT count(*) FROM staff_accounts WHERE issuer='local')").Scan(&rejected)
	if rejected != 0 {
		t.Fatalf("a rejected setup left %d rows behind", rejected)
	}
	expect(do("POST", "/api/setup", strings.Replace(good, "setup-token-for-tests-1234", "wrong-token-wrong-token", 1), nil, ""), 403)
	expect(do("POST", "/api/setup", strings.Replace(good, "a long enough password", "short", 1), nil, ""), 400)
	setup := do("POST", "/api/setup", good, nil, "")
	expect(setup, 204)
	admin := cookieOf(setup)
	if admin.Name != staffCookiePlain || admin.Secure {
		t.Fatalf("a plain-HTTP LAN host should get the non-Secure cookie, got %+v", admin)
	}
	// Setup closes for good, with or without the token.
	expect(do("POST", "/api/setup", good, nil, ""), 409)
	expect(do("POST", "/api/setup/verify", `{"token":"setup-token-for-tests-1234"}`, nil, ""), 409)
	if !strings.Contains(do("GET", "/api/setup/status", "", nil, "").Body.String(), `"setupRequired":false`) {
		t.Fatal("setup should be closed")
	}
	session := do("GET", "/api/staff/session", "", admin, "")
	expect(session, 200)
	var me struct {
		Role         string
		FacilityName string
		DisplayName  string
		CSRFToken    string
	}
	if err := json.Unmarshal(session.Body.Bytes(), &me); err != nil || me.Role != "facility_admin" || me.FacilityName != "Lakeside Clinic" || me.DisplayName != "Asha Rao" {
		t.Fatalf("session %s %v", session.Body.String(), err)
	}
	csrf := csrfOf(admin)

	// The profile and departments entered during setup were saved.
	facility := do("GET", "/api/facility", "", admin, "")
	expect(facility, 200)
	var fac struct {
		Profile     facilityProfile
		Departments []departmentEntry
	}
	if err := json.Unmarshal(facility.Body.Bytes(), &fac); err != nil || fac.Profile.Address != "12 Lake Road" || fac.Profile.Type != "clinic" || fac.Profile.RegistrationID != "REG-0042" || len(fac.Departments) != 2 {
		t.Fatalf("facility %s %v", facility.Body.String(), err)
	}
	opd := fac.Departments[1].ID // alphabetical: Laboratory, Outpatient
	if fac.Departments[1].Name != "Outpatient" {
		t.Fatalf("unexpected order %+v", fac.Departments)
	}
	expect(do("PUT", "/api/facility", `{"name":"Lakeside Hospital","type":"hospital"}`, admin, ""), 403) // CSRF
	expect(do("PUT", "/api/facility", `{"name":"","type":"hospital"}`, admin, csrf), 400)
	expect(do("PUT", "/api/facility", `{"name":"Lakeside Hospital","type":"hospital","phone":"call me"}`, admin, csrf), 400)
	expect(do("PUT", "/api/facility", `{"name":"Lakeside Hospital","type":"hospital","phone":"+91 33 5550 0100"}`, admin, csrf), 204)
	expect(do("POST", "/api/facility/departments", `{"name":" Pharmacy ","kind":"pharmacy"}`, admin, csrf), 201)
	expect(do("POST", "/api/facility/departments", `{"name":"pharmacy","kind":"pharmacy"}`, admin, csrf), 409)
	expect(do("POST", "/api/facility/departments", `{"name":"X","kind":"pharmacy"}`, admin, csrf), 400)
	expect(do("POST", "/api/facility/departments", `{"name":"Ward","kind":"nonsense"}`, admin, csrf), 400)
	expect(do("PATCH", "/api/facility/departments/99999999", `{"active":false}`, admin, csrf), 404)
	expect(do("PATCH", "/api/facility/departments/oops", `{"active":false}`, admin, csrf), 404)
	expect(do("PATCH", "/api/facility/departments/"+strconv.FormatInt(fac.Departments[0].ID, 10), `{"name":"Pathology Lab"}`, admin, csrf), 204)
	expect(do("PATCH", "/api/facility/departments/"+strconv.FormatInt(fac.Departments[0].ID, 10), `{"name":"outpatient"}`, admin, csrf), 409)
	expect(do("GET", "/api/setup/status", "", nil, ""), 200)

	// The administrator adds a receptionist with a temporary password.
	expect(do("POST", "/api/staff/accounts", `{"name":"Ravi","username":"ravi","role":"receptionist","password":"temporary pass 1"}`, admin, ""), 403)
	expect(do("POST", "/api/staff/accounts", `{"name":"Ravi","username":"ravi","role":"nonsense","password":"temporary pass 1"}`, admin, csrf), 400)
	expect(do("POST", "/api/staff/accounts", `{"name":"Ravi","username":"ravi","role":"receptionist","password":"temporary pass 1","departmentId":424242}`, admin, csrf), 400)
	created := do("POST", "/api/staff/accounts", `{"name":"Ravi Kumar","username":"Ravi","role":"receptionist","password":"temporary pass 1","departmentId":`+strconv.FormatInt(opd, 10)+`}`, admin, csrf)
	expect(created, 201)
	expect(do("POST", "/api/staff/accounts", `{"name":"Dup","username":"ravi","role":"doctor","password":"temporary pass 1"}`, admin, csrf), 409)
	var made struct{ StaffID string }
	_ = json.Unmarshal(created.Body.Bytes(), &made)
	additional := do("POST", "/api/staff/accounts/"+made.StaffID+"/assignments", `{"role":"doctor","departmentId":`+strconv.FormatInt(opd, 10)+`}`, admin, csrf)
	expect(additional, 201)
	var added struct{ ID string }
	if err := json.Unmarshal(additional.Body.Bytes(), &added); err != nil || added.ID == "" {
		t.Fatal("missing assignment id")
	}
	expect(do("POST", "/api/staff/accounts/"+made.StaffID+"/assignments", `{"role":"doctor","departmentId":`+strconv.FormatInt(opd, 10)+`}`, admin, csrf), 409)
	expect(do("POST", "/api/staff/accounts/"+made.StaffID+"/assignments", `{"role":"facility_admin"}`, admin, csrf), 400)

	listed := do("GET", "/api/staff/accounts", "", admin, "")
	if !strings.Contains(listed.Body.String(), `"department":"Outpatient"`) {
		t.Fatalf("department missing from the team list: %s", listed.Body.String())
	}
	// Search happens before pagination and remains restricted to team administrators.
	exec(`WITH added AS (INSERT INTO staff_accounts(issuer,subject,display_name,username)
		SELECT 'local', 'batch-' || n, 'Batch ' || lpad(n::text, 3, '0'), 'batch-' || n FROM generate_series(1,51) n RETURNING id)
		INSERT INTO staff_grants(staff_id,facility_id,role) SELECT added.id, f.id, 'receptionist' FROM added CROSS JOIN staff_facility f WHERE f.singleton`)
	var firstPage, secondPage []accountEntry
	first := do("GET", "/api/staff/accounts?search=batch&offset=0", "", admin, "")
	second := do("GET", "/api/staff/accounts?search=batch&offset=50", "", admin, "")
	expect(first, 200)
	expect(second, 200)
	if json.Unmarshal(first.Body.Bytes(), &firstPage) != nil || json.Unmarshal(second.Body.Bytes(), &secondPage) != nil || len(firstPage) != 50 || len(secondPage) != 1 || firstPage[49].StaffID == secondPage[0].StaffID {
		t.Fatal("team search pages must contain the 51 distinct matching accounts")
	}
	if !strings.Contains(do("GET", "/api/staff/accounts?search=RAVI", "", admin, "").Body.String(), `"username":"ravi"`) {
		t.Fatal("team search should match username without case sensitivity")
	}
	filtered := do("GET", "/api/staff/accounts?search=ravi&role=receptionist&department="+strconv.FormatInt(opd, 10), "", admin, "")
	expect(filtered, 200)
	if !strings.Contains(filtered.Body.String(), `"username":"ravi"`) {
		t.Fatal("primary role and department filter should include Ravi")
	}
	secondary := do("GET", "/api/staff/accounts?search=ravi&role=doctor", "", admin, "")
	expect(secondary, 200)
	if strings.Contains(secondary.Body.String(), `"username":"ravi"`) {
		t.Fatal("primary role filter must not include secondary assignments")
	}
	anyAssignment := do("GET", "/api/staff/accounts?search=ravi&role=doctor&department="+strconv.FormatInt(opd, 10)+"&assignmentScope=any", "", admin, "")
	expect(anyAssignment, 200)
	if !strings.Contains(anyAssignment.Body.String(), `"username":"ravi"`) {
		t.Fatal("active secondary assignment should match both filters")
	}
	allRaviAssignments := do("GET", "/api/staff/accounts?search=ravi&assignmentScope=any", "", admin, "")
	var matchingAccounts []accountEntry
	if allRaviAssignments.Code != 200 || json.Unmarshal(allRaviAssignments.Body.Bytes(), &matchingAccounts) != nil || len(matchingAccounts) != 1 {
		t.Fatal("multiple matching assignments must not duplicate an account")
	}
	// One assignment matches the role, another matches the department, but neither matches both.
	exec(`INSERT INTO staff_grants(staff_id,facility_id,role,department_id,is_primary) SELECT staff_id,facility_id,'nurse',NULL,false FROM staff_grants WHERE id='` + added.ID + `'`)
	wrongPair := do("GET", "/api/staff/accounts?search=ravi&role=receptionist&department=none&assignmentScope=any", "", admin, "")
	expect(wrongPair, 200)
	if strings.Contains(wrongPair.Body.String(), `"username":"ravi"`) {
		t.Fatal("role and department must match the same assignment")
	}
	withoutDepartment := do("GET", "/api/staff/accounts?search=batch&department=none&offset=50", "", admin, "")
	expect(withoutDepartment, 200)
	var unassigned []accountEntry
	if json.Unmarshal(withoutDepartment.Body.Bytes(), &unassigned) != nil || len(unassigned) != 1 {
		t.Fatal("department filter must apply before pagination")
	}
	expect(do("GET", "/api/staff/accounts?role=invalid", "", admin, ""), 400)
	expect(do("GET", "/api/staff/accounts?assignmentScope=invalid", "", admin, ""), 400)
	expect(do("GET", "/api/staff/accounts?department=-1", "", admin, ""), 400)
	expect(do("GET", "/api/staff/accounts?offset=-1", "", admin, ""), 400)
	login := do("POST", "/api/staff/login", `{"username":"RAVI","password":"temporary pass 1"}`, nil, "")
	expect(login, 204)
	ravi := cookieOf(login)
	// A temporary password blocks everything except changing it.
	expect(do("GET", "/api/patients", "", ravi, ""), 403)
	expect(do("GET", "/api/staff/accounts", "", ravi, ""), 403)
	expect(do("POST", "/api/staff/password", `{"current":"temporary pass 1","new":"my own new password"}`, ravi, ""), 403) // CSRF
	expect(do("POST", "/api/staff/password", `{"current":"wrong","new":"my own new password"}`, ravi, csrfOf(ravi)), 403)
	// Both requests start with the same session and password. Only one may
	// change it; the other must observe the revoked generation or stale hash.
	start := make(chan struct{})
	results := make(chan *httptest.ResponseRecorder, 2)
	for i := 0; i < 2; i++ {
		go func() {
			<-start
			results <- do("POST", "/api/staff/password", `{"current":"temporary pass 1","new":"my own new password"}`, ravi, csrfOf(ravi))
		}()
	}
	close(start)
	firstResult, secondResult := <-results, <-results
	changed, rejectedResult := firstResult, secondResult
	if secondResult.Code == http.StatusNoContent {
		changed, rejectedResult = secondResult, firstResult
	}
	if changed.Code != http.StatusNoContent || (rejectedResult.Code != http.StatusUnauthorized && rejectedResult.Code != http.StatusForbidden && rejectedResult.Code != http.StatusConflict) {
		t.Fatalf("concurrent password changes: got %d and %d; want one success and one rejection", firstResult.Code, secondResult.Code)
	}
	expect(changed, 204)
	expect(do("GET", "/api/patients", "", ravi, ""), 401) // the old session ended
	ravi = cookieOf(changed)
	expect(do("GET", "/api/patients", "", ravi, ""), 200)       // reachable now
	expect(do("GET", "/api/staff/accounts", "", ravi, ""), 403) // a receptionist cannot manage staff
	expect(do("POST", "/api/staff/assignments/select", `{"id":"`+added.ID+`"}`, ravi, csrfOf(ravi)), 204)
	expect(do("POST", "/api/patients", `{"code":"9985"}`, ravi, csrfOf(ravi)), 403) // doctor cannot write as receptionist
	expect(do("GET", "/api/staff/accounts", "", ravi, ""), 403)
	expect(do("DELETE", "/api/staff/accounts/"+made.StaffID+"/assignments/"+added.ID, "", admin, csrf), 204)
	retired := do("GET", "/api/staff/accounts?search=ravi&role=doctor&assignmentScope=any", "", admin, "")
	expect(retired, 200)
	if strings.Contains(retired.Body.String(), `"username":"ravi"`) {
		t.Fatal("retired assignments must not match")
	}
	expect(do("GET", "/api/staff/session", "", ravi, ""), 401) // retired assignment cannot keep its session
	var auditCount int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM staff_assignment_audit WHERE target_staff_id=$1::text::uuid`, made.StaffID).Scan(&auditCount); err != nil || auditCount != 2 {
		t.Fatal("assignment history must preserve add and retire")
	}
	// Sign in again with the primary receptionist assignment.
	ravi = cookieOf(do("POST", "/api/staff/login", `{"username":"ravi","password":"my own new password"}`, nil, ""))

	// A real installation numbers charts itself.
	reg := do("POST", "/api/patients", `{"fullName":"Meera Das"}`, ravi, csrfOf(ravi))
	expect(reg, 201)
	var chart struct{ Alias string }
	_ = json.Unmarshal(reg.Body.Bytes(), &chart)
	if !strings.HasPrefix(chart.Alias, "Patient ") {
		t.Fatalf("chart alias %q", chart.Alias)
	}

	// Keep one enabled administrator.
	var adminID string
	if err := db.QueryRow(ctx, "SELECT id::text FROM staff_accounts WHERE username='asha'").Scan(&adminID); err != nil {
		t.Fatal(err)
	}
	expect(do("PATCH", "/api/staff/accounts/"+adminID, `{"enabled":false}`, admin, csrf), 409)
	expect(do("PATCH", "/api/staff/accounts/"+adminID, `{"role":"receptionist"}`, admin, csrf), 409)
	expect(do("PATCH", "/api/staff/accounts/not-a-uuid", `{"enabled":false}`, admin, csrf), 404)

	// A switched-off department cannot receive staff; removing the assignment works.
	expect(do("PATCH", "/api/facility/departments/"+strconv.FormatInt(opd, 10), `{"active":false}`, admin, csrf), 204)
	expect(do("PATCH", "/api/staff/accounts/"+made.StaffID, `{"departmentId":`+strconv.FormatInt(opd, 10)+`}`, admin, csrf), 400)
	expect(do("PATCH", "/api/staff/accounts/"+made.StaffID, `{"departmentId":0}`, admin, csrf), 204)
	expect(do("GET", "/api/facility", "", ravi, ""), 403) // only administrators read the facility settings

	// Reset, role change and disable end the person's sessions.
	expect(do("PATCH", "/api/staff/accounts/"+made.StaffID, `{"password":"reset by admin 77"}`, admin, csrf), 204)
	expect(do("GET", "/api/staff/session", "", ravi, ""), 401)
	expect(do("POST", "/api/staff/login", `{"username":"ravi","password":"my own new password"}`, nil, ""), 401)
	expect(do("POST", "/api/staff/login", `{"username":"ravi","password":"reset by admin 77"}`, nil, ""), 204)
	expect(do("PATCH", "/api/staff/accounts/"+made.StaffID, `{"enabled":false}`, admin, csrf), 204)
	expect(do("POST", "/api/staff/login", `{"username":"ravi","password":"reset by admin 77"}`, nil, ""), 401)

	// Ten wrong passwords lock an account.
	for i := 0; i < 10; i++ {
		expect(do("POST", "/api/staff/login", `{"username":"asha","password":"nope nope nope"}`, nil, ""), 401)
	}
	expect(do("POST", "/api/staff/login", `{"username":"asha","password":"a long enough password"}`, nil, ""), 429)

	var audits int
	_ = db.QueryRow(ctx, "SELECT count(*) FROM staff_admin_audit").Scan(&audits)
	var configAudits int
	_ = db.QueryRow(ctx, "SELECT count(*) FROM facility_audit").Scan(&configAudits)
	if configAudits != 6 { // setup, profile, department created, one rename, deactivate, assignment removed
		t.Fatalf("expected 6 facility audit rows, got %d", configAudits)
	}
	if audits != 3 {
		t.Fatalf("expected 3 audit rows (created, password_reset, disabled), got %d", audits)
	}
}

func TestDashboardSummary(t *testing.T) {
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
	if _, err := db.Exec(ctx, schema); err != nil {
		t.Fatal(err)
	}
	zone, _ := time.LoadLocation("Asia/Kolkata")
	a := app{db: db, zone: zone}
	w := httptest.NewRecorder()
	a.dashboard(w, httptest.NewRequest("GET", "/api/dashboard", nil))
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	var got struct {
		Today    string
		Days     []struct{ Date string }
		Services []any
		Activity []any
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || len(got.Days) != 21 || got.Days[13].Date != got.Today || got.Services == nil || got.Activity == nil {
		t.Fatalf("unexpected summary %s (%v)", w.Body.String(), err)
	}
}
