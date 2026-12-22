package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func checkOutpatientQueue(t *testing.T, ctx context.Context, db *pgxpool.Pool, staff app, reception, admin, instance string) {
	t.Helper()
	handler := staff.routes()
	call := func(method, path, body, token, key string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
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
			t.Fatalf("%s %s: got %d want %d: %s", method, path, w.Code, want, w.Body)
		}
		return w.Body.String()
	}
	const policyPath = "/api/queue-policy"
	const policy = `{"allowExpedited":false,"reason":"Synthetic outpatient FIFO"}`
	call("POST", policyPath, policy, reception, "q-policy-1", 403)
	receipt := call("POST", policyPath, policy, admin, "q-policy-1", 201)
	if replay := call("POST", policyPath, policy, admin, "q-policy-1", 200); replay != receipt {
		t.Fatal("policy replay changed")
	}
	call("POST", policyPath, `{"allowExpedited":true,"reason":"Changed"}`, admin, "q-policy-1", 409)
	var p queuePolicy
	if err := json.Unmarshal([]byte(receipt), &p); err != nil {
		t.Fatal(err)
	}
	day := time.Now().In(staff.zone).Format(time.DateOnly)
	scheduling, err := loadSchedulingPolicy(ctx, db, day, staff.zone)
	if err != nil {
		t.Fatal(err)
	}
	var ids [2]int
	// Today's queue must remain testable after clinic hours. Seed appointments
	// as if they had been booked earlier, without bypassing capacity checks.
	seed := func(index, minute int) int {
		t.Helper()
		start, err := time.ParseInLocation(localTimeLayout, day+"T"+clockTime(minute), staff.zone)
		if err != nil {
			t.Fatal(err)
		}
		tx, err := db.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		id, err := insertAppointment(httptest.NewRequest("POST", "/api/appointments", nil).WithContext(ctx), tx, bookingInput{
			PatientID: index + 1, Service: "general", PolicyVersion: scheduling.Version,
		}, start, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		return id
	}
	for index := range ids {
		ids[index] = seed(index, scheduling.OpensMinute+index*scheduling.Capacity.forService("general").Slots*scheduling.SlotMinutes)
	}
	path := func(id int) string { return fmt.Sprintf("/api/appointments/%d/queue", id) }
	intent := func(kind, priority string, version int) string {
		return fmt.Sprintf(`{"policyVersion":%d,"entryKind":%q,"priority":%q,"reason":"Synthetic reception decision"}`, version, kind, priority)
	}
	call("POST", path(ids[0]), fmt.Sprintf(`{"policyVersion":%d,"entryKind":"scheduled","priority":"routine","reason":%q}`, p.Version, strings.Repeat("é", 101)), reception, "q-long-reason", 400)
	call("POST", path(ids[0]), intent("scheduled", "routine", p.Version), admin, "q-a", 403)
	call("POST", path(ids[0]), intent("scheduled", "expedited", p.Version), reception, "q-a", 409)
	first := call("POST", path(ids[0]), intent("scheduled", "routine", p.Version), reception, "q-a", 201)
	call("POST", path(ids[1]), intent("walk_in", "routine", p.Version), reception, "q-a", 409)
	var savedStatus string
	if err := db.QueryRow(ctx, "SELECT status FROM appointments WHERE id=$1", ids[1]).Scan(&savedStatus); err != nil || savedStatus != "scheduled" {
		t.Fatalf("conflicting key checked in visit: %s %v", savedStatus, err)
	}
	call("POST", path(ids[1]), intent("walk_in", "routine", p.Version), reception, "q-b", 201)
	call("POST", path(ids[1]), intent("walk_in", "expedited", p.Version), reception, "q-c", 409)
	// Neither a privileged non-reception role nor a payment field can override
	// the published policy for a walk-in, even during reprioritization.
	call("POST", path(ids[1]), intent("walk_in", "expedited", p.Version), admin, "q-admin-priority", 403)
	call("POST", path(ids[1]), fmt.Sprintf(`{"policyVersion":%d,"entryKind":"walk_in","priority":"expedited","reason":"Synthetic decision","payment":999}`, p.Version), reception, "q-walk-in-payment", 400)
	var initialActions int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM outpatient_queue_actions WHERE appointment_id=$1`, ids[1]).Scan(&initialActions); err != nil || initialActions != 1 {
		t.Fatalf("unauthorized or payment-based change altered walk-in history: %d %v", initialActions, err)
	}
	call("POST", policyPath, `{"allowExpedited":true,"reason":"Synthetic expedited queue"}`, admin, "q-policy-2", 409)
	if replay := call("POST", path(ids[0]), intent("scheduled", "routine", p.Version), reception, "q-a", 200); replay != first {
		t.Fatal("admission replay changed")
	}
	call("POST", path(ids[0]), intent("walk_in", "routine", p.Version), reception, "q-change-kind", 409)
	var tickets []map[string]any
	display := func() []map[string]any {
		t.Helper()
		r := httptest.NewRequest("GET", "/api/public-queue", nil).WithContext(ctx)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("public queue status/cache: %d %q", w.Code, w.Header().Get("Cache-Control"))
		}
		raw := w.Body.String()
		if err := json.Unmarshal([]byte(raw), &tickets); err != nil {
			t.Fatal(err)
		}
		for _, row := range tickets {
			if len(row) != 3 || row["ticket"] == nil || row["service"] == nil || row["status"] == nil {
				t.Fatalf("public identity leak: %s", raw)
			}
		}
		return tickets
	}
	var admitted queueAction
	if err := json.Unmarshal([]byte(first), &admitted); err != nil {
		t.Fatal(err)
	}
	rows := display()
	if len(rows) != 2 || rows[0]["ticket"] != admitted.Ticket {
		t.Fatalf("FIFO order incorrect: %v", rows)
	}
	call("GET", "/api/outpatient-queue", "", "", "", 401)
	if raw := call("GET", "/api/outpatient-queue", "", reception, "", 200); !strings.Contains(raw, `"entryKind":"walk_in"`) || !strings.Contains(raw, `"alias":"Demo Patient`) {
		t.Fatalf("staff queue missing context: %s", raw)
	}
	// A department filter narrows both the private and public worklists.
	var department int64
	if err := db.QueryRow(ctx, `INSERT INTO facility_departments(facility_id,name,kind) SELECT id,'Queue Filter Fixture','outpatient' FROM staff_facility WHERE singleton RETURNING id`).Scan(&department); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `UPDATE appointments SET department_id=$1 WHERE id=$2`, department, ids[0]); err != nil {
		t.Fatal(err)
	}
	var filtered []struct {
		Appointment struct {
			ID int `json:"id"`
		} `json:"appointment"`
	}
	body := call("GET", fmt.Sprintf("/api/outpatient-queue?department=%d", department), "", reception, "", 200)
	if err := json.Unmarshal([]byte(body), &filtered); err != nil || len(filtered) != 1 || filtered[0].Appointment.ID != ids[0] {
		t.Fatalf("filtered queue: %s %v", body, err)
	}
	body = call("GET", "/api/outpatient-queue?department=none", "", reception, "", 200)
	if err := json.Unmarshal([]byte(body), &filtered); err != nil || len(filtered) != 1 || filtered[0].Appointment.ID != ids[1] {
		t.Fatalf("unassigned queue: %s %v", body, err)
	}
	public := call("GET", fmt.Sprintf("/api/public-queue?department=%d", department), "", "", "", 200)
	var visible []map[string]any
	if err := json.Unmarshal([]byte(public), &visible); err != nil || len(visible) != 1 || visible[0]["ticket"] != admitted.Ticket {
		t.Fatalf("filtered public queue: %s %v", public, err)
	}
	if len(visible[0]) != 3 || visible[0]["service"] == nil || visible[0]["status"] == nil {
		t.Fatalf("filtered public queue exposed unexpected fields: %s", public)
	}
	call("GET", "/api/outpatient-queue?department=bad", "", reception, "", 400)
	call("GET", "/api/outpatient-queue?department=1", "", "", "", 401)
	if _, err := db.Exec(ctx, `UPDATE appointments SET department_id=NULL WHERE id=$1`, ids[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `DELETE FROM facility_departments WHERE id=$1`, department); err != nil {
		t.Fatal(err)
	}

	// Handoff retires entries from the public queue and permits a new policy.
	for _, id := range ids {
		call("PATCH", fmt.Sprintf("/api/appointments/%d", id), `{"status":"handed_off"}`, reception, "", 200)
	}
	if rows := display(); len(rows) != 0 {
		t.Fatalf("handed-off visits displayed: %v", rows)
	}
	if replay := call("POST", path(ids[0]), intent("scheduled", "routine", p.Version), reception, "q-a", 200); replay != first {
		t.Fatal("terminal replay changed")
	}
	call("POST", path(ids[0]), intent("scheduled", "routine", p.Version), reception, "q-terminal", 409)
	updated := call("POST", policyPath, `{"allowExpedited":true,"reason":"Synthetic expedited queue"}`, admin, "q-policy-2", 201)
	if err := json.Unmarshal([]byte(updated), &p); err != nil {
		t.Fatal(err)
	}
	// Create another pair under normal booking capacity. Their earlier queue history
	// is immutable; use distinct available times rather than rewriting the visits.
	for index := range ids {
		ids[index] = seed(index, scheduling.OpensMinute+(index+2)*scheduling.SlotMinutes)
	}
	call("POST", path(ids[0]), intent("scheduled", "routine", p.Version-1), reception, "q-stale", 409)
	call("POST", path(ids[0]), intent("scheduled", "routine", p.Version), reception, "q-d", 201)
	b := call("POST", path(ids[1]), intent("walk_in", "expedited", p.Version), reception, "q-e", 201)
	var expedited queueAction
	if err := json.Unmarshal([]byte(b), &expedited); err != nil {
		t.Fatal(err)
	}
	if rows := display(); len(rows) != 2 || rows[0]["ticket"] != expedited.Ticket {
		t.Fatalf("approved priority ignored: %v", rows)
	}
	call("POST", path(ids[0]), intent("scheduled", "expedited", p.Version), reception, "q-e", 409)
	guarded := fmt.Sprintf(`{"policyVersion":%d,"entryKind":"walk_in","priority":"routine","reason":"Synthetic reception decision","expectedId":%d}`, p.Version, expedited.ID)
	savedGuarded := call("POST", path(ids[1]), guarded, reception, "q-f", 201)
	call("POST", path(ids[1]), guarded, reception, "q-stale-entry", 409)
	if replay := call("POST", path(ids[1]), guarded, reception, "q-f", 200); replay != savedGuarded {
		t.Fatal("queue receipt changed on retry")
	}
	changed := fmt.Sprintf(`{"policyVersion":%d,"entryKind":"walk_in","priority":"routine","reason":"Synthetic reception decision","expectedId":0}`, p.Version)
	call("POST", path(ids[1]), changed, reception, "q-f", 409)
	if rows := display(); len(rows) != 2 || rows[1]["ticket"] != expedited.Ticket {
		t.Fatalf("FIFO admission time changed on reprioritization: %v", rows)
	}
	// Strict request parsing rejects attempts to add a payment-based priority.
	call("POST", path(ids[0]), fmt.Sprintf(`{"policyVersion":%d,"entryKind":"scheduled","priority":"expedited","reason":"Synthetic decision","payment":999}`, p.Version), reception, "q-payment", 400)
	var count int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM outpatient_queue_actions WHERE appointment_id=$1`, ids[1]).Scan(&count); err != nil || count != 2 {
		t.Fatalf("history changed: %d %v", count, err)
	}
	for _, id := range ids {
		call("PATCH", fmt.Sprintf("/api/appointments/%d", id), `{"status":"handed_off"}`, reception, "", 200)
	}
}
