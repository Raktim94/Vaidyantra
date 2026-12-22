package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func checkReceptionExceptions(t *testing.T, ctx context.Context, db *pgxpool.Pool, staff app, reception, admin, instance string) {
	t.Helper()
	handler := staff.routes()
	call := func(method, path, body, token, marker, key string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Demo-Instance", marker)
		r.Header.Set("Idempotency-Key", key)
		if token != "" {
			r.AddCookie(staffSessionCookie(token))
			r.Header.Set("X-CSRF-Token", csrfToken(token))
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, w.Code, want, w.Body)
		}
		return w.Body.String()
	}
	var id int
	if err := db.QueryRow(ctx, `INSERT INTO appointments(patient_id,service,starts_at,scheduling_policy_version)
 VALUES(1,'general','2020-02-01 08:00 Asia/Kolkata',1) RETURNING id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/appointments/%d", id)
	delay := path + "/delays"
	queue := "/api/appointments/delays?date=2020-02-01"
	const estimate = `{"minutes":30,"uncertain":false}`
	call("POST", delay, estimate, "", instance, "delay-1", 401)
	call("POST", delay, estimate, admin, instance, "delay-1", 403)
	call("POST", delay, estimate, reception, "stale", "delay-1", 409)
	call("POST", delay, `{"minutes":30,"uncertain":true}`, reception, instance, "delay-1", 400)
	first := call("POST", delay, estimate, reception, instance, "delay-1", 201)
	if replay := call("POST", delay, estimate, reception, instance, "delay-1", 200); replay != first {
		t.Fatal("changed delay receipt")
	}
	call("POST", delay, `{"minutes":40}`, reception, instance, "delay-1", 409)
	if rows := call("GET", queue, "", reception, instance, "", 200); !strings.Contains(rows, `"minutes":30`) {
		t.Fatalf("missing delay: %s", rows)
	}
	var prior delayReceipt
	if err := json.Unmarshal([]byte(first), &prior); err != nil {
		t.Fatal(err)
	}
	later := call("POST", delay, `{"uncertain":true}`, reception, instance, "delay-2", 201)
	var current delayReceipt
	if err := json.Unmarshal([]byte(later), &current); err != nil {
		t.Fatal(err)
	}
	call("POST", delay, fmt.Sprintf(`{"minutes":0,"expectedId":%d}`, prior.ID), reception, instance, "stale-clear", 409)
	guarded := fmt.Sprintf(`{"minutes":0,"expectedId":%d}`, current.ID)
	saved := call("POST", delay, guarded, reception, instance, "guarded-clear", 201)
	call("POST", delay, `{"uncertain":true}`, reception, instance, "delay-4", 201)
	if replay := call("POST", delay, guarded, reception, instance, "guarded-clear", 200); replay != saved {
		t.Fatal("guarded delay replay changed")
	}
	call("POST", delay, fmt.Sprintf(`{"minutes":0,"expectedId":%d}`, prior.ID), reception, instance, "guarded-clear", 409)
	call("PATCH", path, `{"status":"late"}`, reception, instance, "", 200)
	call("PATCH", path, `{"status":"no_show"}`, reception, instance, "", 409)
	var remaining int
	if err := db.QueryRow(ctx, `SELECT remaining FROM booking_capacity(1,'general','2020-02-01 08:00 Asia/Kolkata',2,clock_timestamp())`).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("late visit released capacity: %d %v", remaining, err)
	}
	call("PATCH", path, `{"status":"handed_off"}`, reception, instance, "", 200)
	call("POST", delay, estimate, reception, instance, "delay-3", 409)
	if rows := call("GET", queue, "", reception, instance, "", 200); !strings.Contains(rows, `"handed_off"`) || !strings.Contains(rows, `"uncertain":true`) {
		t.Fatalf("terminal visit hid pending delay: %s", rows)
	}
	call("POST", delay, `{"minutes":0}`, reception, instance, "delay-clear", 201)
	if replay := call("POST", delay, estimate, reception, instance, "delay-1", 200); replay != first {
		t.Fatal("old retry changed receipt after clear")
	}
	if rows := call("GET", queue, "", reception, instance, "", 200); strings.TrimSpace(rows) != "[]" {
		t.Fatalf("delay not cleared: %s", rows)
	}
	// A future visit cannot be marked as late or no-show. A past no-show is final
	// and releases patient and shared capacity without deleting the original event.
	var future, missed int
	for _, v := range []struct {
		when   string
		target *int
	}{{"2099-02-01 00:00 Asia/Kolkata", &future}, {"2020-02-01 09:00 Asia/Kolkata", &missed}} {
		// Resolve the actual policy because the fixture published later versions.
		if err := db.QueryRow(ctx, `INSERT INTO appointments(patient_id,service,starts_at,scheduling_policy_version)
 SELECT 2,'general',$1::timestamptz,version FROM facility_scheduling_policies
 WHERE effective_from <= ($1::timestamptz AT TIME ZONE 'Asia/Kolkata')::date ORDER BY effective_from DESC LIMIT 1 RETURNING id`, v.when).Scan(v.target); err != nil {
			t.Fatal(err)
		}
	}
	// A key belongs to the actor across appointments. Concurrent reuse must
	// commit exactly one intent and reject the other, even on different rows.
	type delayResult struct {
		code int
		body string
	}
	race := func(paths []string, key string) []delayResult {
		start := make(chan struct{})
		results := make(chan delayResult, len(paths))
		for _, target := range paths {
			go func(target string) {
				<-start
				r := httptest.NewRequest("POST", target, strings.NewReader(estimate)).WithContext(ctx)
				r.Header.Set("Content-Type", "application/json")
				r.Header.Set("Demo-Instance", instance)
				r.Header.Set("Idempotency-Key", key)
				r.Header.Set("X-CSRF-Token", csrfToken(reception))
				r.AddCookie(staffSessionCookie(reception))
				w := httptest.NewRecorder()
				handler.ServeHTTP(w, r)
				results <- delayResult{w.Code, w.Body.String()}
			}(target)
		}
		close(start)
		out := make([]delayResult, 0, len(paths))
		for range paths {
			out = append(out, <-results)
		}
		return out
	}
	futureDelay := fmt.Sprintf("/api/appointments/%d/delays", future)
	missedDelay := fmt.Sprintf("/api/appointments/%d/delays", missed)
	results := race([]string{futureDelay, missedDelay}, "delay-cross-visit-race")
	if !((results[0].code == 201 && results[1].code == 409) || (results[0].code == 409 && results[1].code == 201)) {
		t.Fatalf("cross-visit key race: %+v", results)
	}
	var count int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM appointment_delays WHERE instance_id=$1::text::uuid AND request_key=$2`, instance, "delay-cross-visit-race").Scan(&count); err != nil || count != 1 {
		t.Fatalf("cross-visit race created %d records: %v", count, err)
	}
	results = race([]string{futureDelay, futureDelay}, "delay-identical-race")
	if !((results[0].code == 201 && results[1].code == 200) || (results[0].code == 200 && results[1].code == 201)) || results[0].body != results[1].body {
		t.Fatalf("identical delay retry: %+v", results)
	}
	futurePath := fmt.Sprintf("/api/appointments/%d", future)
	call("PATCH", futurePath, `{"status":"no_show"}`, reception, instance, "", 409)
	call("PATCH", futurePath, `{"status":"late"}`, reception, instance, "", 409)
	missedPath := fmt.Sprintf("/api/appointments/%d", missed)
	call("PATCH", missedPath, `{"status":"no_show"}`, admin, instance, "", 403)
	call("PATCH", missedPath, `{"status":"no_show"}`, reception, instance, "", 200)
	call("PATCH", missedPath, `{"status":"checked_in"}`, reception, instance, "", 409)
	if err := db.QueryRow(ctx, `SELECT remaining FROM booking_capacity(1,'general','2020-02-01 09:00 Asia/Kolkata',2,clock_timestamp())`).Scan(&remaining); err != nil || remaining != 1 {
		t.Fatalf("no-show held capacity: %d %v", remaining, err)
	}
	var events, audits int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM appointment_events WHERE appointment_id=$1 AND status='no_show'`, missed).Scan(&events); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `SELECT count(*) FROM staff_reception_audit WHERE record_id=$1 AND action='appointment.no_show'`, missed).Scan(&audits); err != nil || events != 1 || audits != 1 {
		t.Fatalf("attendance attribution missing: %d %d %v", events, audits, err)
	}
	// Reapplying schema checks upgrade constraints and index predicates preserve data.
	if _, err := db.Exec(ctx, schema); err != nil {
		t.Fatalf("schema reapply: %v", err)
	}
}
