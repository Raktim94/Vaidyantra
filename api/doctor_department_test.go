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

func TestDoctorDepartmentAccess(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("requires disposable PostgreSQL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(schema)
	const issuer = "https://doctor-department.invalid"
	defer func() {
		exec(`ALTER TABLE visit_notes DISABLE TRIGGER immutable_visit_notes`)
		exec(`DELETE FROM visit_notes WHERE appointment_id IN (SELECT id FROM appointments WHERE patient_id IN (SELECT id FROM patients WHERE alias='Demo Patient 9973'))`)
		exec(`ALTER TABLE visit_notes ENABLE TRIGGER immutable_visit_notes`)
		exec(`DELETE FROM lab_orders WHERE appointment_id IN (SELECT id FROM appointments WHERE patient_id IN (SELECT id FROM patients WHERE alias='Demo Patient 9973'))`)
		exec(`DELETE FROM staff_reception_audit WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer=$1)`, issuer)
		exec(`DELETE FROM staff_grants WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer=$1)`, issuer)
		exec(`DELETE FROM staff_accounts WHERE issuer=$1`, issuer)
		exec(`DELETE FROM appointments WHERE patient_id IN (SELECT id FROM patients WHERE alias='Demo Patient 9973')`)
		exec(`DELETE FROM patients WHERE alias='Demo Patient 9973'`)
		exec(`DELETE FROM facility_departments WHERE name LIKE 'Doctor Scope Fixture %'`)
	}()
	var first, second int64
	if err := db.QueryRow(ctx, `INSERT INTO facility_departments(facility_id,name,kind) SELECT id,'Doctor Scope Fixture One','outpatient' FROM staff_facility WHERE singleton RETURNING id`).Scan(&first); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `INSERT INTO facility_departments(facility_id,name,kind) SELECT id,'Doctor Scope Fixture Two','outpatient' FROM staff_facility WHERE singleton RETURNING id`).Scan(&second); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO staff_accounts(issuer,subject) VALUES ($1,'one'),($1,'two'),($1,'unassigned')`, issuer)
	exec(`INSERT INTO staff_grants(staff_id,facility_id,role,department_id) SELECT a.id,f.id,'doctor',CASE a.subject WHEN 'one' THEN $2::bigint WHEN 'two' THEN $3::bigint ELSE NULL END FROM staff_accounts a CROSS JOIN staff_facility f WHERE a.issuer=$1`, issuer, first, second)
	exec(`INSERT INTO patients(alias) VALUES ('Demo Patient 9973')`)
	var v1, v2, v3, v4 int64
	makeVisit := func(clock string, department any) int64 {
		t.Helper()
		var id int64
		err := db.QueryRow(ctx, `INSERT INTO appointments(patient_id,service,starts_at,status,scheduling_policy_version,department_id) SELECT id,'general',$1::timestamptz,'handed_off',1,$2 FROM patients WHERE alias='Demo Patient 9973' RETURNING id`, "2031-03-04 "+clock+":00+05:30", department).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	v1 = makeVisit("10:00", first)
	v2 = makeVisit("11:00", second)
	v3 = makeVisit("12:00", nil)
	v4 = makeVisit("13:00", first)
	var instance string
	if err := db.QueryRow(ctx, `SELECT id::text FROM demo_instance WHERE singleton`).Scan(&instance); err != nil {
		t.Fatal(err)
	}
	a := app{db: db, zone: time.UTC, staffAccess: true}
	handler := demoBoundary(a.routes())
	issue := func(subject string) string {
		t.Helper()
		token, err := a.createStaffSession(ctx, issuer, subject)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	one, two, unassigned := issue("one"), issue("two"), issue("unassigned")
	call := func(method, path, body, token, key string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, "http://localhost:8080"+path, strings.NewReader(body)).WithContext(ctx)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Demo-Instance", instance)
		r.Header.Set("Idempotency-Key", key)
		if token != "" {
			r.AddCookie(staffSessionCookie(token))
			r.Header.Set("X-CSRF-Token", csrfToken(token))
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s got %d want %d: %s", method, path, w.Code, want, w.Body.String())
		}
		return w.Body.String()
	}
	note := func(id int64) string { return "/api/appointments/" + strconv.FormatInt(id, 10) + "/visit-note" }
	order := func(id int64) string { return "/api/appointments/" + strconv.FormatInt(id, 10) + "/lab-orders" }
	call("POST", note(v1), `{"body":"Synthetic note"}`, one, "scope-note", http.StatusCreated)
	history := func(id int64) string { return "/api/appointments/" + strconv.FormatInt(id, 10) + "/visit-history" }
	call("POST", note(v2), `{"body":"Other department note"}`, two, "other-scope-note", http.StatusCreated)
	call("GET", history(v4), "", two, "", http.StatusForbidden)
	body := call("GET", history(v4), "", one, "", http.StatusOK)
	if !strings.Contains(body, "Synthetic note") || strings.Contains(body, "Other department note") {
		t.Fatalf("history department scope: %s", body)
	}
	call("GET", note(v1), "", two, "", http.StatusForbidden)
	call("POST", note(v1), `{"body":"Synthetic note"}`, two, "scope-note-2", http.StatusForbidden)
	call("POST", order(v1), `{"testCode":"cbc"}`, two, "", http.StatusForbidden)
	call("POST", order(v1), `{"testCode":"cbc"}`, one, "", http.StatusCreated)
	// Completed results from earlier visits stay within the patient's outpatient department.
	exec(`INSERT INTO lab_orders(appointment_id,test_code,status,result,ordered_by,collected_by,collected_at,resulted_by,resulted_at)
 SELECT $1,'cbc','resulted','Earlier synthetic result',id,id,now(),id,now() FROM staff_accounts WHERE issuer=$2 AND subject='one'`, v1, issuer)
	exec(`INSERT INTO lab_orders(appointment_id,test_code,status,result,ordered_by,collected_by,collected_at,resulted_by,resulted_at)
 SELECT $1,'cbc','resulted','Other department result',id,id,now(),id,now() FROM staff_accounts WHERE issuer=$2 AND subject='two'`, v2, issuer)
	priorResults := "/api/appointments/" + strconv.FormatInt(v4, 10) + "/prior-lab-results"
	call("GET", priorResults, "", "", "", http.StatusUnauthorized)
	call("GET", priorResults, "", two, "", http.StatusForbidden)
	results := call("GET", priorResults, "", one, "", http.StatusOK)
	var resultRows []struct {
		Result string `json:"result"`
	}
	if err := json.Unmarshal([]byte(results), &resultRows); err != nil || len(resultRows) != 1 || resultRows[0].Result != "Earlier synthetic result" {
		t.Fatalf("prior results scope: %s", results)
	}
	if body := call("GET", "/api/lab/orders", "", two, "", http.StatusOK); strings.Contains(body, `"appointmentId":`+strconv.FormatInt(v1, 10)) {
		t.Fatalf("other department lab order exposed: %s", body)
	}
	for _, check := range []struct {
		token       string
		want, avoid int64
	}{{one, v1, v2}, {two, v2, v1}, {unassigned, v3, v1}} {
		body := call("GET", "/api/appointments?date=2031-03-04", "", check.token, "", http.StatusOK)
		if !strings.Contains(body, `"id":`+strconv.FormatInt(check.want, 10)+",") || strings.Contains(body, `"id":`+strconv.FormatInt(check.avoid, 10)+",") {
			t.Fatalf("department appointment scope: %s", body)
		}
	}
	// A grant change takes effect for an already issued session.
	exec(`UPDATE staff_grants SET department_id=$2 WHERE staff_id=(SELECT id FROM staff_accounts WHERE issuer=$1 AND subject='one')`, issuer, second)
	call("GET", note(v1), "", one, "", http.StatusForbidden)
	anonymous := demoBoundary((app{db: db, zone: time.UTC}).routes())
	request := httptest.NewRequest("GET", "http://localhost:8080"+note(v1), nil)
	response := httptest.NewRecorder()
	anonymous.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("anonymous note status %d", response.Code)
	}
}
