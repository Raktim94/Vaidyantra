package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestEmergencyWorkflow(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Fatal("DATABASE_URL must identify a disposable database")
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
		if _, e := db.Exec(ctx, q, args...); e != nil {
			t.Fatal(e)
		}
	}
	exec(schema)
	const issuer = "https://emergency-fixture.invalid"
	var seeded string
	if err = db.QueryRow(ctx, `SELECT array_agg(minutes ORDER BY level)::text FROM emergency_triage_intervals`).Scan(&seeded); err != nil || seeded != "{5,15,30,60,120}" {
		t.Fatalf("seeded intervals %s: %v", seeded, err)
	}
	defer func() {
		exec(`ALTER TABLE emergency_triage_interval_events DISABLE TRIGGER immutable_emergency_triage_interval_events`)
		exec(`DELETE FROM emergency_triage_interval_events WHERE actor_staff_id IN (SELECT id FROM staff_accounts WHERE issuer=$1)`, issuer)
		exec(`ALTER TABLE emergency_triage_interval_events ENABLE TRIGGER immutable_emergency_triage_interval_events`)
		exec(`UPDATE emergency_triage_intervals SET minutes=($2::int[])[level], updated_by=NULL WHERE updated_by IN (SELECT id FROM staff_accounts WHERE issuer=$1)`, issuer, emergencyIntervals[1:])
		exec(`ALTER TABLE emergency_events DISABLE TRIGGER immutable_emergency_events`)
		exec(`DELETE FROM emergency_events WHERE case_id IN (SELECT id FROM emergency_cases WHERE created_by IN (SELECT id FROM staff_accounts WHERE issuer=$1))`, issuer)
		exec(`ALTER TABLE emergency_events ENABLE TRIGGER immutable_emergency_events`)
		exec(`DELETE FROM emergency_cases WHERE created_by IN (SELECT id FROM staff_accounts WHERE issuer=$1)`, issuer)
		exec(`DELETE FROM staff_reception_audit WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer=$1)`, issuer)
		exec(`DELETE FROM staff_grants WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer=$1)`, issuer)
		exec(`DELETE FROM staff_accounts WHERE issuer=$1`, issuer)
	}()
	exec(`INSERT INTO staff_accounts(issuer,subject) VALUES ($1,'nurse'),($1,'doctor'),($1,'reception'),($1,'housekeeping'),($1,'facility_admin')`, issuer)
	exec(`INSERT INTO staff_grants(staff_id,facility_id,role) SELECT a.id,f.id,CASE a.subject WHEN 'reception' THEN 'receptionist' ELSE a.subject END FROM staff_accounts a CROSS JOIN staff_facility f WHERE a.issuer=$1`, issuer)
	var instance string
	if err = db.QueryRow(ctx, `SELECT id::text FROM demo_instance WHERE singleton`).Scan(&instance); err != nil {
		t.Fatal(err)
	}
	a := app{db: db, zone: time.UTC, staffAccess: true}
	handler := demoBoundary(a.routes())
	issue := func(subject string) string {
		t.Helper()
		s, e := a.createStaffSession(ctx, issuer, subject)
		if e != nil {
			t.Fatal(e)
		}
		return s
	}
	nurse, doctor, reception, housekeeping := issue("nurse"), issue("doctor"), issue("reception"), issue("housekeeping")
	call := func(method, path, body, token, key string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, "http://localhost:8080"+path, strings.NewReader(body)).WithContext(ctx)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Demo-Instance", instance)
		r.Header.Set("Idempotency-Key", key)
		r.Header.Set("X-CSRF-Token", csrfToken(token))
		r.AddCookie(staffSessionCookie(token))
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, w.Code, want, w.Body.String())
		}
		return w.Body.String()
	}
	call("GET", "/api/emergency", "", housekeeping, "", 403)
	admin := issue("facility_admin")
	const intervals = "/api/emergency/intervals"
	const changed = `{"minutes":[5,20,35,60,120]}`
	call("GET", intervals, "", housekeeping, "", 403)
	call("GET", "/api/emergency", "", admin, "", 403)
	call("PUT", intervals, changed, doctor, "", 403)
	for _, invalid := range []string{"[5,31,30,60,120]", "[5,15,30,60]", "[0,15,30,60,120]", "[5,15,30,60,481]"} {
		call("PUT", intervals, `{"minutes":`+invalid+`}`, admin, "", 400)
	}
	call("PUT", intervals, changed, admin, "", 200)
	if got := strings.TrimSpace(call("GET", intervals, "", nurse, "", 200)); got != changed {
		t.Fatalf("intervals: %s", got)
	}
	var events int
	if err = db.QueryRow(ctx, `SELECT count(*) FROM emergency_triage_interval_events e JOIN staff_accounts a ON a.id=e.actor_staff_id
		WHERE a.issuer=$1 AND a.subject='facility_admin' AND (level,old_minutes,new_minutes) IN ((2,15,20),(3,30,35))`, issuer).Scan(&events); err != nil || events != 2 {
		t.Fatalf("interval events: %d %v", events, err)
	}
	if _, err = db.Exec(ctx, `UPDATE emergency_triage_interval_events SET new_minutes=1 WHERE actor_staff_id IN (SELECT id FROM staff_accounts WHERE issuer=$1)`, issuer); err == nil {
		t.Fatal("interval event mutation succeeded")
	}
	body := `{"subject":"Synthetic A","arrivalNote":"arrival","triageLevel":2}`
	var item, replay emergencyCase
	if err = json.Unmarshal([]byte(call("POST", "/api/emergency", body, reception, "emergency-key", 201)), &item); err != nil {
		t.Fatal(err)
	}
	if delta := time.Until(item.NextReassessmentAt) - 20*time.Minute; delta.Abs() > 5*time.Second {
		t.Fatalf("unexpected registration deadline: %v", item.NextReassessmentAt)
	}
	call("PUT", intervals, `{"minutes":[5,15,35,60,120]}`, admin, "", 200)
	if err = json.Unmarshal([]byte(call("POST", "/api/emergency", body, reception, "emergency-key", 200)), &replay); err != nil || replay.ID != item.ID || !replay.NextReassessmentAt.Equal(item.NextReassessmentAt) {
		t.Fatalf("replay: %+v %v", replay, err)
	}
	path := fmt.Sprintf("/api/emergency/%d/actions", item.ID)
	call("POST", path, `{"action":"start","expectedRevision":2}`, nurse, "", 409)
	call("POST", path, `{"action":"discharge","expectedRevision":1}`, doctor, "", 409)
	call("POST", path, `{"action":"start","expectedRevision":1}`, nurse, "", 200)
	call("POST", path, `{"action":"reassess","triageLevel":3,"expectedRevision":2}`, nurse, "", 403)
	result := call("POST", path, `{"action":"reassess","triageLevel":3,"expectedRevision":2}`, doctor, "", 200)
	var reassessed emergencyCase
	if err = json.Unmarshal([]byte(result), &reassessed); err != nil || (time.Until(reassessed.NextReassessmentAt)-35*time.Minute).Abs() > 5*time.Second {
		t.Fatalf("unexpected reassessment: %s %v", result, err)
	}
	call("POST", path, `{"action":"refer","destination":"Synthetic hospital","expectedRevision":3}`, reception, "", 403)
	exec(`UPDATE emergency_cases SET next_reassessment_at=clock_timestamp()-interval '1 minute' WHERE id=$1`, item.ID)
	var cases []emergencyCase
	if err = json.Unmarshal([]byte(call("GET", "/api/emergency", "", nurse, "", 200)), &cases); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range cases {
		if c.ID == item.ID && c.Overdue {
			found = true
		}
	}
	if !found {
		t.Fatal("past deadline was not overdue")
	}
	call("POST", path, `{"action":"refer","destination":"Synthetic hospital","expectedRevision":3}`, doctor, "", 200)
	call("POST", path, `{"action":"accepted_by_receiver","expectedRevision":4}`, doctor, "", 409)
	call("POST", path, `{"action":"accepted_by_receiver","expectedRevision":4}`, nurse, "", 200)
	for _, q := range []string{`UPDATE emergency_events SET event='x' WHERE case_id=$1`, `DELETE FROM emergency_events WHERE case_id=$1`} {
		if _, err = db.Exec(ctx, q, item.ID); err == nil {
			t.Fatalf("event mutation succeeded: %s", q)
		}
	}
	call("POST", "/api/emergency", body, reception, "emergency-key", 200)
	if _, err = db.Exec(ctx, schema); err != nil {
		t.Fatalf("schema reapplication: %v", err)
	}
}
