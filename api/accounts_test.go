package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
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
		exec("DELETE FROM patient_registration_requests WHERE patient_id IN (SELECT id FROM patients WHERE full_name = 'Meera Das')")
		exec("DELETE FROM staff_reception_audit WHERE record_id IN (SELECT id FROM patients WHERE full_name = 'Meera Das')")
		exec("DELETE FROM patients WHERE full_name = 'Meera Das'")
		exec("DELETE FROM staff_admin_audit")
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

	good := `{"token":"setup-token-for-tests-1234","facilityName":"Lakeside Clinic","name":"Asha Rao","username":"Asha","password":"a long enough password"}`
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

	// The administrator adds a receptionist with a temporary password.
	expect(do("POST", "/api/staff/accounts", `{"name":"Ravi","username":"ravi","role":"receptionist","password":"temporary pass 1"}`, admin, ""), 403)
	expect(do("POST", "/api/staff/accounts", `{"name":"Ravi","username":"ravi","role":"nonsense","password":"temporary pass 1"}`, admin, csrf), 400)
	created := do("POST", "/api/staff/accounts", `{"name":"Ravi Kumar","username":"Ravi","role":"receptionist","password":"temporary pass 1"}`, admin, csrf)
	expect(created, 201)
	expect(do("POST", "/api/staff/accounts", `{"name":"Dup","username":"ravi","role":"doctor","password":"temporary pass 1"}`, admin, csrf), 409)
	var made struct{ StaffID string }
	_ = json.Unmarshal(created.Body.Bytes(), &made)

	login := do("POST", "/api/staff/login", `{"username":"RAVI","password":"temporary pass 1"}`, nil, "")
	expect(login, 204)
	ravi := cookieOf(login)
	// A temporary password blocks everything except changing it.
	expect(do("GET", "/api/patients", "", ravi, ""), 403)
	expect(do("GET", "/api/staff/accounts", "", ravi, ""), 403)
	expect(do("POST", "/api/staff/password", `{"current":"temporary pass 1","new":"my own new password"}`, ravi, ""), 403) // CSRF
	expect(do("POST", "/api/staff/password", `{"current":"wrong","new":"my own new password"}`, ravi, csrfOf(ravi)), 403)
	changed := do("POST", "/api/staff/password", `{"current":"temporary pass 1","new":"my own new password"}`, ravi, csrfOf(ravi))
	expect(changed, 204)
	expect(do("GET", "/api/patients", "", ravi, ""), 401) // the old session ended
	ravi = cookieOf(changed)
	expect(do("GET", "/api/patients", "", ravi, ""), 200)       // reachable now
	expect(do("GET", "/api/staff/accounts", "", ravi, ""), 403) // a receptionist cannot manage staff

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
