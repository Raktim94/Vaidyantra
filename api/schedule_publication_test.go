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

func checkSchedulingPublication(t *testing.T, ctx context.Context, db *pgxpool.Pool, zone *time.Location) {
	_, err := db.Exec(ctx, `
		INSERT INTO staff_accounts (issuer, subject)
		VALUES ('https://schedule-fixture.invalid', 'admin'), ('https://schedule-fixture.invalid', 'reception');
		INSERT INTO staff_grants (staff_id, facility_id, role)
		SELECT a.id, f.id, CASE WHEN a.subject = 'admin' THEN 'scheduling_admin' ELSE 'receptionist' END
		FROM staff_accounts a CROSS JOIN staff_facility f
		WHERE a.issuer = 'https://schedule-fixture.invalid'
	`)
	if err != nil {
		t.Fatal(err)
	}
	staff := app{db: db, zone: zone, staffAccess: true}
	staffHandler := staff.routes()
	demoHandler := (app{db: db, zone: zone}).routes()
	token := func(subject string) string {
		t.Helper()
		value, err := staff.createStaffSession(ctx, "https://schedule-fixture.invalid", subject)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	admin := token("admin")
	reception := token("reception")
	request := func(method, path, body, session string, csrf, demo bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
		r.Header.Set("Content-Type", "application/json")
		if path == "/api/holds" {
			r.Header.Set("Idempotency-Key", "staff-hold")
		}
		r.Header.Set("X-Staff-Role", "scheduling_admin")
		if session != "" {
			r.AddCookie(staffSessionCookie(session))
		}
		if csrf {
			r.Header.Set("X-CSRF-Token", csrfToken(session))
		}
		w := httptest.NewRecorder()
		if demo {
			demoHandler.ServeHTTP(w, r)
		} else {
			staffHandler.ServeHTTP(w, r)
		}
		return w
	}
	requireStatus := func(w *httptest.ResponseRecorder, status int) {
		t.Helper()
		if w.Code != status {
			t.Fatalf("got %d, want %d: %s", w.Code, status, w.Body)
		}
	}
	const versions = "/api/scheduling-policy/versions"
	date := time.Now().In(zone).AddDate(0, 0, 4)
	fixtureDate, err := parseFacilityDate("2031-02-03", zone)
	if err != nil {
		t.Fatal(err)
	}
	if date.Before(fixtureDate) {
		date = fixtureDate
	}
	day := date.Format(time.DateOnly)
	draft := func(day string, opens int) string {
		return fmt.Sprintf(`{"effectiveFrom":%q,"opensMinute":%d,"closesMinute":720,"slotMinutes":60,"reason":"Synthetic service hours"}`, day, opens)
	}
	booking := func(day, clock string, version int) string {
		return fmt.Sprintf(`{"patientId":1,"service":"general","localTime":%q,"policyVersion":%d}`, day+"T"+clock, version)
	}
	publish := func(body string) *httptest.ResponseRecorder {
		return request("POST", versions, body, admin, true, false)
	}

	body := draft(day, 600)
	requireStatus(request("POST", versions, body, "", false, true), 404)
	requireStatus(request("POST", versions, body, "", false, false), 401)
	requireStatus(request("POST", versions, body, reception, true, false), 403)
	requireStatus(request("POST", versions, body, admin, false, false), 403)
	requireStatus(request("GET", versions, "", reception, false, false), 403)
	requireStatus(request("GET", "/api/patients", "", admin, false, false), 403)
	requireStatus(request("GET", "/api/scheduling-policy?date="+day, "", admin, false, false), 200)
	requireStatus(publish(draft(time.Now().In(zone).Format(time.DateOnly), 600)), 400)
	requireStatus(publish(draft(day, 601)), 400)

	const holds = "/api/holds"
	held := request("POST", holds, booking(day, "09:15", 2), reception, true, false)
	requireStatus(held, 201)
	if held.Header().Get("X-Request-ID") == "" {
		t.Fatal("missing hold audit identifier")
	}
	var receipt holdReceipt
	if err = json.Unmarshal(held.Body.Bytes(), &receipt); err != nil {
		t.Fatal(err)
	}
	confirm := fmt.Sprintf(`{"token":%q}`, receipt.Token)
	requireStatus(request("POST", "/api/holds/confirm", confirm, "", false, true), 404)
	requireStatus(publish(body), 409)
	if _, err = db.Exec(ctx, "UPDATE booking_holds SET expires_at=clock_timestamp() WHERE request_key='staff-hold'"); err != nil {
		t.Fatal(err)
	}
	requireStatus(request("POST", "/api/holds/confirm", confirm, reception, true, false), 409)

	reservation := request("POST", "/api/appointments", booking(day, "09:15", 2), "", false, true)
	requireStatus(reservation, 201)
	requireStatus(publish(body), 409)
	var booked struct{ ID int }
	if err = json.Unmarshal(reservation.Body.Bytes(), &booked); err != nil || booked.ID < 1 {
		t.Fatalf("reservation: %s, %v", reservation.Body, err)
	}
	requireStatus(request("PATCH", fmt.Sprintf("/api/appointments/%d", booked.ID), `{"status":"cancelled"}`, "", false, true), 200)
	created := publish(body)
	requireStatus(created, 201)
	replayed := publish(body)
	requireStatus(replayed, 200)
	if replayed.Body.String() != created.Body.String() || created.Header().Get("X-Request-ID") == "" ||
		created.Header().Get("X-Request-ID") != replayed.Header().Get("X-Request-ID") {
		t.Fatalf("publication replay changed identity: %s %s", created.Body, replayed.Body)
	}
	requireStatus(publish(draft(day, 660)), 409)

	history := request("GET", versions, "", admin, false, false)
	requireStatus(history, 200)
	var list []scheduleVersion
	if err = json.Unmarshal(history.Body.Bytes(), &list); err != nil || len(list) != 3 {
		t.Fatalf("policy history: %s, %v", history.Body, err)
	}
	var actor string
	if err = db.QueryRow(ctx, "SELECT id::text FROM staff_accounts WHERE subject = 'admin'").Scan(&actor); err != nil {
		t.Fatal(err)
	}
	first := list[0]
	if first.Version != 3 || first.EffectiveFrom == nil || *first.EffectiveFrom != day ||
		first.RequestID == nil || *first.RequestID != created.Header().Get("X-Request-ID") ||
		first.PublishedBy == nil || *first.PublishedBy != actor || first.PublishedAt == nil ||
		first.Reason == nil || *first.Reason != "Synthetic service hours" || list[2].EffectiveFrom != nil {
		t.Fatalf("missing policy provenance: %s", history.Body)
	}
	before := request("GET", versions+"?beforeVersion=3", "", admin, false, false)
	requireStatus(before, 200)
	if err = json.Unmarshal(before.Body.Bytes(), &list); err != nil || len(list) != 2 || list[0].Version != 2 {
		t.Fatalf("older policy history: %s, %v", before.Body, err)
	}

	raceDay := date.AddDate(0, 0, 1).Format(time.DateOnly)
	bookResult := make(chan *httptest.ResponseRecorder, 1)
	changeResult := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		bookResult <- request("POST", "/api/appointments", booking(raceDay, "10:00", 3), "", false, true)
	}()
	go func() {
		changeResult <- publish(draft(raceDay, 660))
	}()
	bookedStatus, publishStatus := (<-bookResult).Code, (<-changeResult).Code
	if (bookedStatus != 201 || publishStatus != 409) && (bookedStatus != 409 || publishStatus != 201) {
		t.Fatalf("concurrent booking = %d, publication = %d; expected one winner", bookedStatus, publishStatus)
	}
	checkCapacity(t, ctx, db, zone, date.AddDate(0, 0, 2), publish)
	checkReschedule(t, ctx, db, staff, reception, admin)
	requireStatus(request("DELETE", "/api/staff/session", "", admin, true, false), 204)
	requireStatus(publish(draft(date.AddDate(0, 0, 2).Format(time.DateOnly), 600)), 401)
}
