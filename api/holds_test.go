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

func checkHolds(t *testing.T, ctx context.Context, db *pgxpool.Pool, zone *time.Location) {
	handler := (app{db: db, zone: zone}).routes()
	call := func(method, path, body, key string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Idempotency-Key", key)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	expect := func(w *httptest.ResponseRecorder, status int) string {
		t.Helper()
		if w.Code != status {
			t.Fatalf("want %d, got %d %s", status, w.Code, w.Body)
		}
		return w.Body.String()
	}
	const holds = "/api/holds"
	const confirm = "/api/holds/confirm"
	const bookings = "/api/appointments"
	const details = `{"patientId":1,"service":"general","localTime":"2031-02-02T10:00","policyVersion":2}`
	other := strings.Replace(details, "general", "follow-up", 1)
	if _, err := db.Exec(ctx, "INSERT INTO patients(alias) VALUES ('Demo Patient 9938')"); err != nil {
		t.Fatal(err)
	}
	rival := strings.Replace(details, "Id\":1", "Id\":2", 1)
	expect(call("POST", holds, details, ""), 400)
	first := expect(call("POST", holds, details, "first"), 201)
	var receipt holdReceipt
	if err := json.Unmarshal([]byte(first), &receipt); err != nil || receipt.Token == "" || receipt.PolicyVersion != 2 || receipt.ExpiresAt.IsZero() {
		t.Fatal(first)
	}
	if expect(call("POST", holds, details, "first"), 200) != first {
		t.Fatal("retry renewed hold")
	}
	expect(call("POST", holds, other, "first"), 409)
	expect(call("POST", holds, rival, "second"), 409)
	expect(call("POST", bookings, other, ""), 409)
	expect(call("POST", bookings, rival, ""), 409)
	slots := func() []slot {
		var data []slot
		body := expect(call("GET", "/api/availability?date=2031-02-02&service=general", "", ""), 200)
		if err := json.Unmarshal([]byte(body), &data); err != nil || len(data) != 2 {
			t.Fatal(body)
		}
		return data
	}
	if slots()[1].Available {
		t.Fatal("held slot offered")
	}
	if _, err := db.Exec(ctx, "UPDATE booking_holds SET expires_at=clock_timestamp() WHERE request_key='first'"); err != nil {
		t.Fatal(err)
	}
	if !slots()[1].Available {
		t.Fatal("expired hold blocked capacity")
	}
	payload := func() string { return fmt.Sprintf(`{"token":%q}`, receipt.Token) }
	expect(call("POST", confirm, payload(), ""), 409)
	expect(call("POST", holds, details, "first"), 200)
	second := expect(call("POST", holds, rival, "second"), 201)
	if err := json.Unmarshal([]byte(second), &receipt); err != nil {
		t.Fatal(err)
	}
	results := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() { results <- call("POST", confirm, payload(), "") }()
	}
	a, b := <-results, <-results
	if a.Code == 200 {
		a, b = b, a
	}
	saved := expect(a, 201)
	if expect(b, 200) != saved {
		t.Fatal("different confirmations")
	}
	var booking struct{ ID int }
	if err := json.Unmarshal([]byte(saved), &booking); err != nil {
		t.Fatal(err)
	}
	var valid bool
	err := db.QueryRow(ctx, `
 SELECT a.patient_id=2 AND a.starts_at='2031-02-02T04:30:00Z'::timestamptz
 AND a.scheduling_policy_version=2 AND h.appointment_id=a.id
 AND (SELECT count(*) FROM appointment_events WHERE appointment_id=a.id)=1
 FROM appointments a JOIN booking_holds h ON h.id=a.hold_id WHERE a.id=$1`, booking.ID).Scan(&valid)
	if err != nil || !valid {
		t.Fatalf("confirmation provenance or event count: %v, %v", valid, err)
	}
	expect(call("PATCH", fmt.Sprintf("%s/%d", bookings, booking.ID), `{"status":"cancelled"}`, ""), 200)
	if expect(call("POST", confirm, payload(), ""), 200) != saved || !slots()[1].Available {
		t.Fatal("confirmation replay rebooked")
	}
	go func() { results <- call("POST", holds, details, "race") }()
	go func() { results <- call("POST", bookings, rival, "race-direct") }()
	a, b = <-results, <-results
	if a.Code == 409 {
		a, b = b, a
	}
	expect(a, 201)
	expect(b, 409)
}
