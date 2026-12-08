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

// Run after the publication race, on later dates in the same disposable schema.
func checkCapacity(t *testing.T, ctx context.Context, db *pgxpool.Pool, zone *time.Location, first time.Time, publish func(string) *httptest.ResponseRecorder) {
	t.Helper()
	if _, err := db.Exec(ctx, "INSERT INTO patients(alias) VALUES ('Demo Patient 9939'), ('Demo Patient 9940')"); err != nil {
		t.Fatal(err)
	}
	handler := (app{db: db, zone: zone}).routes()
	call := func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
		r.Header.Set("Content-Type", "application/json")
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
	for index, shared := range []string{"provider", "location", "resource", "service"} {
		day := first.AddDate(0, 0, index).Format(time.DateOnly)
		general := allocation{Places: 2, Slots: 2, Provider: "a", ProviderLimit: 3, Location: "east", LocationLimit: 3, Resource: "cart", ResourceLimit: 3}
		follow := allocation{Places: 2, Slots: 1, Provider: "b", ProviderLimit: 3, Location: "west", LocationLimit: 3, Resource: "desk", ResourceLimit: 3}
		switch shared {
		case "provider":
			follow.Provider = general.Provider
			general.ProviderLimit, follow.ProviderLimit = 2, 2
		case "location":
			follow.Location = general.Location
			general.LocationLimit, follow.LocationLimit = 2, 2
		case "resource":
			follow.Resource = general.Resource
			general.ResourceLimit, follow.ResourceLimit = 2, 2
		}
		draft := func() string {
			capacity := serviceCapacity{General: general, FollowUp: follow}
			data, err := json.Marshal(publicationDraft{EffectiveFrom: day, OpensMinute: 0, ClosesMinute: 120, SlotMinutes: 30, Reason: "Synthetic capacity", Capacity: &capacity})
			if err != nil {
				t.Fatal(err)
			}
			return string(data)
		}
		if index == 0 {
			follow.ProviderLimit = 1
			expect(publish(draft()), 400)
			follow.ProviderLimit = 2
		}
		expect(publish(draft()), 201)
		expect(publish(draft()), 200)
		general.Places = 3
		expect(publish(draft()), 409)
		slots := func(service string) []slot {
			body := expect(call("GET", "/api/availability?service="+service+"&date="+day, ""), 200)
			var items []slot
			if err := json.Unmarshal([]byte(body), &items); err != nil {
				t.Fatal(err)
			}
			return items
		}
		times := slots("general")
		if len(times) != 3 || times[0].LocalTime != "00:00" || times[0].Remaining != 2 || times[0].DurationMinutes != 60 {
			t.Fatalf("capacity for %s: %+v", shared, times)
		}
		book := func(patient int, service, clock string) *httptest.ResponseRecorder {
			body := fmt.Sprintf(`{"patientId":%d,"service":%q,"localTime":%q}`, patient, service, day+"T"+clock)
			return call("POST", "/api/appointments", body)
		}
		expect(book(1, "general", "01:30"), 400)
		var initial struct{ ID int }
		if err := json.Unmarshal([]byte(expect(book(1, "general", "00:00"), 201)), &initial); err != nil {
			t.Fatal(err)
		}
		var utc time.Time
		if err := db.QueryRow(ctx, "SELECT starts_at FROM appointments WHERE id=$1", initial.ID).Scan(&utc); err != nil || utc.UTC().Format(time.DateOnly) != first.AddDate(0, 0, index-1).Format(time.DateOnly) {
			t.Fatalf("facility midnight %v, %v", utc, err)
		}
		expect(book(1, "follow-up", "00:30"), 409)
		service := "follow-up"
		if shared == "service" {
			service = "general"
		}
		if slots(service)[1].Remaining != 1 {
			t.Fatalf("expected one remaining %s place", shared)
		}
		results := make(chan *httptest.ResponseRecorder, 2)
		for _, patient := range []int{2, 3} {
			go func() { results <- book(patient, service, "00:30") }()
		}
		a, b := <-results, <-results
		if a.Code == 409 {
			a, b = b, a
		}
		expect(a, 201)
		expect(b, 409)
		if slots(service)[1].Available {
			t.Fatalf("oversold %s", shared)
		}
		expect(book(4, "follow-up", "01:00"), 201)
		expect(call("PATCH", fmt.Sprintf("/api/appointments/%d", initial.ID), `{"status":"cancelled"}`), 200)
		if slots(service)[1].Remaining != 1 {
			t.Fatalf("cancellation did not release %s", shared)
		}
		expect(book(1, service, "00:30"), 201)
	}
}
