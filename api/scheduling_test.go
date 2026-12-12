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

func TestSchedulingPolicyVersions(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("requires a fresh disposable PostgreSQL database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	admin, err := pgxpool.NewWithConfig(ctx, config.Copy())
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA scheduling_policy_check"); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if _, err := admin.Exec(cleanup, "DROP SCHEMA scheduling_policy_check CASCADE"); err != nil {
			t.Error(err)
		}
	}()
	config.ConnConfig.RuntimeParams["search_path"] = "scheduling_policy_check"
	db, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	exec := func(query string) {
		t.Helper()
		if _, err := db.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	exec(baseSchema)
	exec(`
		INSERT INTO patients (alias) VALUES ('Demo Patient 9937');
		INSERT INTO appointments (patient_id, service, starts_at)
			VALUES (1, 'general', '2031-02-02T08:00+05:30');
		INSERT INTO booking_requests (request_key, appointment_id, patient_id, service, starts_at)
			SELECT 'old-request', id, patient_id, service, starts_at FROM appointments;
	`)
	exec(schema)
	zone, err := time.LoadLocation(syntheticFacilityZone)
	if err != nil {
		t.Fatal(err)
	}
	handler := (app{db: db, zone: zone}).routes()
	call := func(method, path, body, key string, status int) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Idempotency-Key", key)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != status {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, response.Code, status, response.Body)
		}
		return response
	}
	oldBody := `{"patientId":1,"service":"general","localTime":"2031-02-02T08:00"}`
	call("PATCH", "/api/appointments/1", `{"status":"cancelled"}`, "", 200)
	exec(`
		INSERT INTO facility_scheduling_policies
			(version, facility_id, effective_from, opens_minute, closes_minute, slot_minutes)
		SELECT 2, id, '2031-02-02', 555, 645, 45 FROM staff_facility
	`)
	exec(schema)
	if _, err := db.Exec(ctx, "UPDATE facility_scheduling_policies SET opens_minute = 525 WHERE version = 2"); err == nil {
		t.Fatal("policy history can be edited")
	}

	slots := func(date string) []slot {
		t.Helper()
		var data []slot
		response := call("GET", "/api/availability?service=general&date="+date, "", "", 200)
		if err := json.Unmarshal(response.Body.Bytes(), &data); err != nil {
			t.Fatal(err)
		}
		return data
	}
	past := time.Now().In(zone).AddDate(0, 0, -1).Format(time.DateOnly)
	pastSlots := slots(past)
	if len(pastSlots) == 0 || pastSlots[0].Available || pastSlots[0].Reason != "Time has passed" {
		t.Fatalf("past time offered for booking: %+v", pastSlots)
	}
	call("POST", "/api/appointments", fmt.Sprintf(`{"patientId":1,"service":"general","localTime":%q}`, past+"T08:00"), "past-booking", 409)
	oldSlots := slots("2031-02-01")
	if len(oldSlots) != 20 || oldSlots[0].LocalTime != "08:00" || oldSlots[19].LocalTime != "17:30" || oldSlots[0].PolicyVersion != 1 {
		t.Fatalf("original schedule: %+v", oldSlots)
	}
	newSlots := slots("2031-02-02")
	if len(newSlots) != 2 || newSlots[0].LocalTime != "09:15" || newSlots[1].LocalTime != "10:00" || newSlots[0].PolicyVersion != 2 {
		t.Fatalf("new schedule: %+v", newSlots)
	}
	meta := call("GET", "/api/scheduling-policy?date=2031-02-02", "", "", 200)
	var policy schedulingPolicy
	if err := json.Unmarshal(meta.Body.Bytes(), &policy); err != nil || policy.Version != 2 ||
		policy.OpensMinute != 555 || policy.ClosesMinute != 645 || policy.SlotMinutes != 45 || policy.TimeZone != syntheticFacilityZone {
		t.Fatalf("schedule response: %s, %v", meta.Body, err)
	}
	replay := call("POST", "/api/appointments", oldBody, "old-request", 200)
	if strings.TrimSpace(replay.Body.String()) != `{"id":1}` {
		t.Fatalf("original booking missing: %s", replay.Body)
	}
	call("POST", "/api/appointments", oldBody, "new-request", 400)

	book := func(local string, version, status int) {
		t.Helper()
		body := fmt.Sprintf(`{"patientId":1,"service":"general","localTime":%q,"policyVersion":%d}`, local, version)
		call("POST", "/api/appointments", body, "new-request", status)
	}
	book("2031-02-02T09:15", 1, 409)
	book("2031-02-02T9:15", 2, 400)
	book("2031-02-02T10:45", 2, 400)
	book("2031-02-02T09:30", 2, 400)
	book("2031-02-02T09:15", 2, 201)
	book("2031-02-02T09:15", 2, 200)
	book("2031-02-02T09:15", 1, 409)
	if slots("2031-02-02")[0].Available {
		t.Fatal("booked slot still available")
	}
	var correct bool
	err = db.QueryRow(ctx, `
		SELECT count(*) = 2 AND bool_and(id = scheduling_policy_version) AND
			bool_and(id = 1 OR starts_at = '2031-02-02T03:45:00Z'::timestamptz)
		FROM appointments`).Scan(&correct)
	if err != nil || !correct {
		t.Fatalf("booking provenance not preserved: %v, %v", correct, err)
	}
	t.Run("hold lifecycle", func(t *testing.T) { checkHolds(t, ctx, db, zone) })
	t.Run("authorized publication", func(t *testing.T) {
		checkSchedulingPublication(t, ctx, db, zone)
	})
}
