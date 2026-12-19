package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAdmissionAndBedAssignmentRules(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("requires a fresh disposable PostgreSQL database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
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
	const issuer = "https://bed-fixture.invalid"
	const names = `('Demo Patient 9721','Demo Patient 9722','Demo Patient 9723')`
	cleanup := func() {
		exec("ALTER TABLE bed_events DISABLE TRIGGER bed_events_are_immutable")
		defer exec("ALTER TABLE bed_events ENABLE TRIGGER bed_events_are_immutable")
		exec("DELETE FROM bed_events")
		exec("DELETE FROM cleaning_tasks")
		exec("DELETE FROM admissions")
		exec("DELETE FROM beds")
		exec("DELETE FROM wards")
		exec("DELETE FROM patients WHERE alias IN " + names)
		exec("DELETE FROM staff_reception_audit WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer = $1)", issuer)
		exec("DELETE FROM staff_grants WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer = $1)", issuer)
		exec("DELETE FROM staff_accounts WHERE issuer = $1", issuer)
	}
	exec(schema)
	cleanup()
	defer cleanup()
	exec("INSERT INTO staff_accounts (issuer, subject) VALUES ($1, 'manager'), ($1, 'ward'), ($1, 'front')", issuer)
	exec(`INSERT INTO staff_grants (staff_id, facility_id, role)
		SELECT a.id, f.id, CASE a.subject WHEN 'manager' THEN 'facility_admin' WHEN 'ward' THEN 'nurse' ELSE 'receptionist' END
		FROM staff_accounts a CROSS JOIN staff_facility f WHERE a.issuer = $1`, issuer)
	exec("INSERT INTO patients(alias, full_name) VALUES ('Demo Patient 9721','Asha Rao'), ('Demo Patient 9722','Ben Das'), ('Demo Patient 9723','Chitra Sen')")
	var pid [3]int
	for i := range pid {
		if err := db.QueryRow(ctx, fmt.Sprintf("SELECT id FROM patients WHERE alias='Demo Patient %d'", 9721+i)).Scan(&pid[i]); err != nil {
			t.Fatal(err)
		}
	}
	zone, _ := time.LoadLocation("Asia/Kolkata")
	a := app{db: db, zone: zone, staffAccess: true}
	handler := a.routes()
	token := func(subject string) string {
		tok, err := a.createStaffSession(ctx, issuer, subject)
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	manager, ward, front := token("manager"), token("ward"), token("front")
	call := func(method, path, body, tok, key string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
		r.Header.Set("Content-Type", "application/json")
		if key != "" {
			r.Header.Set("Idempotency-Key", key)
		}
		r.AddCookie(staffSessionCookie(tok))
		if method != "GET" {
			r.Header.Set("X-CSRF-Token", csrfToken(tok))
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	want := func(w *httptest.ResponseRecorder, code int) string {
		t.Helper()
		if w.Code != code {
			t.Fatalf("got %d want %d: %s", w.Code, code, w.Body)
		}
		return w.Body.String()
	}
	id := func(body string) int {
		var v struct{ ID int }
		if err := json.Unmarshal([]byte(body), &v); err != nil {
			t.Fatal(err)
		}
		return v.ID
	}
	bedStatus := func(bed int) string {
		var s string
		if err := db.QueryRow(ctx, "SELECT status FROM beds WHERE id=$1", bed).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}

	// Roles: reception cannot touch beds; only the bed manager reserves; only the ward accepts.
	want(call("GET", "/api/beds", "", front, ""), 403)
	wardID := id(want(call("POST", "/api/wards", `{"name":"Ward A"}`, manager, ""), 201))
	want(call("POST", "/api/wards", `{"name":"Ward A"}`, manager, ""), 409)
	mkBed := func(label, caps string, staffed bool) int {
		return id(want(call("POST", "/api/beds", fmt.Sprintf(`{"wardId":%d,"label":%q,"capabilities":%s,"staffed":%v}`, wardID, label, caps, staffed), manager, ""), 201))
	}
	plain := mkBed("A1", `[]`, true)
	oxygen := mkBed("A2", `["oxygen","monitored"]`, true)
	unstaffed := mkBed("A3", `["oxygen"]`, false)
	adm := func(patient int, key, caps string) int {
		return id(want(call("POST", "/api/admissions", fmt.Sprintf(`{"patientId":%d,"requiredCapabilities":%s}`, patient, caps), manager, key), 201))
	}
	first := adm(pid[0], "adm-1", `["oxygen"]`)
	// A retried request returns the same admission; a second open admission for a patient is refused.
	if again := id(want(call("POST", "/api/admissions", fmt.Sprintf(`{"patientId":%d,"requiredCapabilities":["oxygen"]}`, pid[0]), manager, "adm-1"), 200)); again != first {
		t.Fatal("retry created another admission")
	}
	want(call("POST", "/api/admissions", fmt.Sprintf(`{"patientId":%d}`, pid[0]), manager, "adm-dup"), 409)
	reserve := func(admission, bed int, code int) {
		t.Helper()
		want(call("POST", fmt.Sprintf("/api/admissions/%d/reserve", admission), fmt.Sprintf(`{"bedId":%d}`, bed), manager, ""), code)
	}
	act := func(admission int, action, tok string, code int) {
		t.Helper()
		want(call("POST", fmt.Sprintf("/api/admissions/%d/%s", admission, action), "", tok, ""), code)
	}
	// Ineligible beds are refused: missing capability, unstaffed, restricted.
	reserve(first, plain, 409)
	reserve(first, unstaffed, 409)
	want(call("PATCH", fmt.Sprintf("/api/beds/%d", oxygen), `{"blockedReason":"broken rail"}`, manager, ""), 204)
	reserve(first, oxygen, 409)
	want(call("PATCH", fmt.Sprintf("/api/beds/%d", oxygen), `{"blockedReason":""}`, manager, ""), 204)
	// The ward cannot reserve, and cannot accept before a bed is held.
	want(call("POST", fmt.Sprintf("/api/admissions/%d/reserve", first), fmt.Sprintf(`{"bedId":%d}`, oxygen), ward, ""), 403)
	act(first, "accept", ward, 409)
	reserve(first, oxygen, 204)
	if bedStatus(oxygen) != "reserved" {
		t.Fatal("bed is not reserved")
	}
	// A reserved bed cannot be edited or reserved for someone else.
	want(call("PATCH", fmt.Sprintf("/api/beds/%d", oxygen), `{"staffed":false}`, manager, ""), 409)
	second := adm(pid[1], "adm-2", `[]`)
	reserve(second, oxygen, 409)
	// Reservation is not placement: the patient cannot be placed before the ward accepts.
	act(first, "place", ward, 409)
	act(first, "accept", manager, 403)
	act(first, "accept", ward, 204)
	act(first, "accept", ward, 409)

	// Concurrent reservations of one ready bed: exactly one wins.
	third := adm(pid[2], "adm-3", `[]`)
	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i, adm := range []int{second, third} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = call("POST", fmt.Sprintf("/api/admissions/%d/reserve", adm), fmt.Sprintf(`{"bedId":%d}`, plain), manager, "").Code
		}()
	}
	wg.Wait()
	if !(codes[0] == 204 && codes[1] == 409) && !(codes[0] == 409 && codes[1] == 204) {
		t.Fatalf("concurrent reservations: %v", codes)
	}
	// The database alone also refuses a second holder, even bypassing the handler.
	if _, err := db.Exec(ctx, "UPDATE admissions SET status='bed_reserved', bed_id=$1 WHERE id IN ($2,$3) AND bed_id IS NULL", plain, second, third); err == nil {
		t.Fatal("database allowed two holders of one bed")
	}
	loser, loserPatient := second, pid[1]
	if codes[0] == 204 {
		loser, loserPatient = third, pid[2]
	}
	want(call("POST", fmt.Sprintf("/api/admissions/%d/cancel", loser), "", manager, ""), 204)

	// A placement that conflicts with approved capabilities is blocked, even if the bed changed behind the API.
	exec("UPDATE beds SET capabilities='{}' WHERE id=$1", oxygen)
	act(first, "place", ward, 409)
	exec("UPDATE beds SET capabilities='{oxygen,monitored}' WHERE id=$1", oxygen)
	act(first, "place", ward, 204)
	if bedStatus(oxygen) != "occupied" {
		t.Fatal("bed not occupied after placement")
	}
	// An occupied bed cannot be reserved as ready, and a placed admission cannot be cancelled.
	reserve(adm(loserPatient, "adm-4", `[]`), oxygen, 409)
	want(call("POST", fmt.Sprintf("/api/admissions/%d/cancel", first), "", manager, ""), 409)

	// Physical discharge opens a cleaning task; the bed is not ready until it is done.
	act(first, "discharge", ward, 204)
	if bedStatus(oxygen) != "cleaning" {
		t.Fatalf("bed is %s after discharge, want cleaning", bedStatus(oxygen))
	}
	var task int
	if err := db.QueryRow(ctx, "SELECT id FROM cleaning_tasks WHERE bed_id=$1 AND status='open'", oxygen).Scan(&task); err != nil {
		t.Fatal("no cleaning task: ", err)
	}
	cleaningCandidate := adm(pid[0], "adm-5", `[]`)
	reserve(cleaningCandidate, oxygen, 409)
	if _, err := db.Exec(ctx, "UPDATE beds SET status='ready' WHERE id=$1", oxygen); err == nil {
		t.Fatal("database let a bed become ready with an open cleaning task")
	}
	want(call("POST", fmt.Sprintf("/api/cleaning/%d/complete", task), "", manager, ""), 403)
	want(call("POST", fmt.Sprintf("/api/cleaning/%d/complete", task), "", ward, ""), 204)
	if bedStatus(oxygen) != "ready" {
		t.Fatal("bed not ready after cleaning")
	}
	reserve(cleaningCandidate, oxygen, 204)

	// History exists and cannot be edited.
	var n int
	if err := db.QueryRow(ctx, "SELECT count(*) FROM bed_events WHERE admission_id=$1", first).Scan(&n); err != nil || n < 5 {
		t.Fatalf("history rows: %d %v", n, err)
	}
	if _, err := db.Exec(ctx, "UPDATE bed_events SET kind='cancelled'"); err == nil {
		t.Fatal("bed history was editable")
	}
	var overview struct {
		Wards []struct{ Beds []struct{ Status string } }
	}
	if err := json.Unmarshal([]byte(want(call("GET", "/api/beds", "", ward, ""), 200)), &overview); err != nil || len(overview.Wards) != 1 || len(overview.Wards[0].Beds) != 3 {
		t.Fatalf("overview: %v %+v", err, overview)
	}
}
