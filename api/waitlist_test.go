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

func TestWaitlistOffersExpireAndNeverOverbook(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("requires a fresh disposable PostgreSQL database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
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
	const issuer = "https://waitlist-fixture.invalid"
	const patients = `(SELECT id FROM patients WHERE alias IN ('Demo Patient 9701','Demo Patient 9702','Demo Patient 9703','Demo Patient 9704'))`
	cleanup := func() {
		// History is append-only; the fixture alone may remove its own rows.
		exec("ALTER TABLE waitlist_events DISABLE TRIGGER waitlist_events_are_immutable")
		defer exec("ALTER TABLE waitlist_events ENABLE TRIGGER waitlist_events_are_immutable")
		exec("DELETE FROM waitlist_events WHERE entry_id IN (SELECT id FROM waitlist_entries WHERE patient_id IN " + patients + ")")
		exec("DELETE FROM waitlist_offers WHERE entry_id IN (SELECT id FROM waitlist_entries WHERE patient_id IN " + patients + ")")
		exec("DELETE FROM waitlist_entries WHERE patient_id IN " + patients)
		exec("DELETE FROM staff_reception_audit WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer = $1)", issuer)
		exec("DELETE FROM appointment_events WHERE appointment_id IN (SELECT id FROM appointments WHERE patient_id IN " + patients + ")")
		exec("DELETE FROM appointments WHERE patient_id IN " + patients)
		exec("DELETE FROM patients WHERE alias IN ('Demo Patient 9701','Demo Patient 9702','Demo Patient 9703','Demo Patient 9704')")
		exec("DELETE FROM staff_grants WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer = $1)", issuer)
		exec("DELETE FROM staff_accounts WHERE issuer = $1", issuer)
	}
	exec(schema)
	cleanup()
	defer cleanup()
	exec("INSERT INTO staff_accounts (issuer, subject) VALUES ($1, 'reception'), ($1, 'viewer')", issuer)
	exec(`INSERT INTO staff_grants (staff_id, facility_id, role)
		SELECT a.id, f.id, CASE a.subject WHEN 'reception' THEN 'receptionist' ELSE 'reception_viewer' END
		FROM staff_accounts a CROSS JOIN staff_facility f WHERE a.issuer = $1`, issuer)
	for _, n := range []string{"9701", "9702", "9703", "9704"} {
		exec("INSERT INTO patients(alias) VALUES ('Demo Patient " + n + "')")
	}
	var ids [4]int
	for i := range ids {
		if err := db.QueryRow(ctx, fmt.Sprintf("SELECT id FROM patients WHERE alias='Demo Patient %d'", 9701+i)).Scan(&ids[i]); err != nil {
			t.Fatal(err)
		}
	}
	zone, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	a := app{db: db, zone: zone, staffAccess: true}
	handler := a.routes()
	issue := func(subject string) string {
		t.Helper()
		token, err := a.createStaffSession(ctx, issuer, subject)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	reception, viewer := issue("reception"), issue("viewer")
	call := func(method, path, body, token, key string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
		r.Header.Set("Content-Type", "application/json")
		if key != "" {
			r.Header.Set("Idempotency-Key", key)
		}
		if token != "" {
			r.AddCookie(staffSessionCookie(token))
			r.Header.Set("X-CSRF-Token", csrfToken(token))
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	expect := func(w *httptest.ResponseRecorder, want int) string {
		t.Helper()
		if w.Code != want {
			t.Fatalf("got %d want %d: %s", w.Code, want, w.Body)
		}
		return w.Body.String()
	}
	day := time.Now().In(zone).AddDate(0, 0, 30).Format(time.DateOnly)
	join := func(patient int, key string) *httptest.ResponseRecorder {
		return call("POST", "/api/waitlist", fmt.Sprintf(`{"patientId":%d,"service":"general","date":"%s"}`, patient, day), reception, key)
	}
	book := func(patient int, at string) *httptest.ResponseRecorder {
		return call("POST", "/api/appointments", fmt.Sprintf(`{"patientId":%d,"service":"general","localTime":"%sT%s"}`, patient, day, at), reception, "")
	}
	offer := func(at, key string) *httptest.ResponseRecorder {
		return call("POST", "/api/waitlist/offers", fmt.Sprintf(`{"service":"general","localTime":"%sT%s"}`, day, at), reception, key)
	}
	act := func(id int64, action string) *httptest.ResponseRecorder {
		return call("POST", fmt.Sprintf("/api/waitlist/offers/%d/actions", id), fmt.Sprintf(`{"action":%q}`, action), reception, "")
	}
	type entryView struct {
		ID       int64  `json:"id"`
		Status   string `json:"status"`
		Position int    `json:"position"`
		Offer    *struct {
			ID            int64 `json:"id"`
			AppointmentID *int  `json:"appointmentId"`
		} `json:"offer"`
	}
	waiting := func() []entryView {
		t.Helper()
		var list []entryView
		if err := json.Unmarshal([]byte(expect(call("GET", "/api/waitlist?date="+day, "", reception, ""), 200)), &list); err != nil {
			t.Fatal(err)
		}
		return list
	}
	offerID := func(w *httptest.ResponseRecorder) int64 {
		t.Helper()
		var out struct {
			EntryID int64 `json:"entryId"`
			Offer   struct {
				ID int64 `json:"id"`
			} `json:"offer"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || out.Offer.ID == 0 {
			t.Fatalf("offer response: %s", w.Body)
		}
		return out.Offer.ID
	}
	activeAt := func(at string) int {
		t.Helper()
		var n int
		if err := db.QueryRow(ctx, `SELECT count(*) FROM appointments WHERE service='general' AND status NOT IN ('cancelled','no_show')
 AND starts_at = ($1 || ' ' || $2 || ' Asia/Kolkata')::timestamptz`, day, at).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	// Access, validation and ordering.
	expect(call("POST", "/api/waitlist", `{}`, "", "x1"), 401)
	expect(call("POST", "/api/waitlist", `{"patientId":1,"service":"general","date":"`+day+`"}`, viewer, "x2"), 403)
	expect(call("GET", "/api/waitlist?date="+day, "", viewer, ""), 200)
	expect(join(ids[0], ""), 400)
	expect(call("POST", "/api/waitlist", `{"patientId":1,"service":"general","date":"2020-01-01"}`, reception, "past"), 400)
	first := expect(join(ids[0], "join-a"), 201)
	if expect(join(ids[0], "join-a"), 200) != first {
		t.Fatal("join replay changed the receipt")
	}
	expect(call("POST", "/api/waitlist", fmt.Sprintf(`{"patientId":%d,"service":"follow-up","date":"%s"}`, ids[0], day), reception, "join-a"), 409)
	expect(join(ids[0], "join-a-again"), 409)
	expect(join(ids[1], "join-b"), 201)
	expect(join(ids[2], "join-c"), 201)
	if list := waiting(); len(list) != 3 || list[0].Position != 1 || list[2].Position != 3 {
		t.Fatalf("order: %+v", list)
	}

	// A full time cannot be offered; releasing it makes it offerable.
	expect(book(ids[3], "10:00"), 201)
	expect(offer("10:00", "offer-full"), 409)
	var held int
	if err := db.QueryRow(ctx, `SELECT id FROM appointments WHERE patient_id=$1`, ids[3]).Scan(&held); err != nil {
		t.Fatal(err)
	}
	expect(call("PATCH", fmt.Sprintf("/api/appointments/%d", held), `{"status":"cancelled"}`, reception, ""), 200)
	released := func() string {
		t.Helper()
		return expect(call("GET", "/api/waitlist/released?date="+day+"&service=general", "", reception, ""), 200)
	}
	if got := released(); got != `["10:00"]`+"\n" {
		t.Fatalf("released times: %s", got)
	}
	expect(call("GET", "/api/waitlist/released?date="+day+"&service=bad", "", reception, ""), 400)
	expect(offer("07:00", "offer-early"), 400)
	made := offer("10:00", "offer-1")
	expect(made, 201)
	one := offerID(made)
	if expect(offer("10:00", "offer-1"), 200) == "" || offerID(offer("10:00", "offer-1")) != one {
		t.Fatal("offer replay created another invitation")
	}
	expect(offer("10:00", "offer-1-other"), 409) // slot already offered
	if got := released(); got != "[]\n" {
		t.Fatalf("an invited time is still advertised: %s", got)
	}
	if list := waiting(); list[0].Status != "offered" || list[0].Offer == nil || list[0].Offer.ID != one {
		t.Fatalf("first in line was not invited: %+v", list)
	}
	expect(act(one, "delivered"), 200)
	expect(act(one, "delivered"), 200)

	// The slot is taken by an ordinary booking before the invitation is answered.
	expect(book(ids[3], "10:00"), 201)
	expect(act(one, "accept"), 409)
	expect(act(one, "accept"), 409)
	if n := activeAt("10:00"); n != 1 {
		t.Fatalf("overbooked: %d", n)
	}
	var state string
	if err := db.QueryRow(ctx, `SELECT status FROM waitlist_offers WHERE id=$1`, one).Scan(&state); err != nil || state != "unavailable" {
		t.Fatalf("offer state %q %v", state, err)
	}
	if list := waiting(); list[0].Position != 1 || list[0].Status != "waiting" {
		t.Fatalf("lost place after unavailable slot: %+v", list)
	}

	// An expired invitation cannot take capacity, even when its slot is free.
	expired := offerID(offer("11:00", "offer-expired"))
	exec(`UPDATE waitlist_offers SET offered_at = offered_at - interval '1 hour', expires_at = clock_timestamp() - interval '1 second' WHERE id=$1`, expired)
	expect(act(expired, "accept"), 409)
	if n := activeAt("11:00"); n != 0 {
		t.Fatalf("expired invitation booked: %d", n)
	}
	if list := waiting(); list[0].Position != 1 || list[0].Status != "waiting" || list[0].Offer != nil {
		t.Fatalf("expired invitation kept its hold: %+v", list)
	}
	// A time that already expired for someone is offered to the next person, not repeated.
	next := offer("11:00", "offer-after-expiry")
	expect(next, 201)
	var invited int
	if err := db.QueryRow(ctx, `SELECT e.patient_id FROM waitlist_offers o JOIN waitlist_entries e ON e.id=o.entry_id WHERE o.id=$1`, offerID(next)).Scan(&invited); err != nil || invited != ids[1] {
		t.Fatalf("skipped person was not honoured: %d %v", invited, err)
	}
	expect(act(offerID(next), "decline"), 200)
	expect(act(offerID(next), "accept"), 409)

	// Two simultaneous acceptances of one invitation make exactly one booking.
	third := offerID(offer("11:30", "offer-twice"))
	results := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() { results <- act(third, "accept") }()
	}
	x, y := <-results, <-results
	if x.Code == 200 {
		x, y = y, x
	}
	saved := expect(x, 201)
	if expect(y, 200) == "" || !strings.Contains(y.Body.String(), "appointmentId") || x.Code != 201 {
		t.Fatal("second acceptance was not a replay")
	}
	if n := activeAt("11:30"); n != 1 {
		t.Fatalf("duplicate acceptance booked %d", n)
	}
	_ = saved

	// An ordinary booking and an acceptance racing for the last place produce one confirmation.
	race := offerID(offer("12:00", "offer-race"))
	var wg sync.WaitGroup
	codes := make(chan int, 2)
	wg.Add(2)
	go func() { defer wg.Done(); codes <- act(race, "accept").Code }()
	go func() { defer wg.Done(); codes <- book(ids[3], "12:00").Code }()
	wg.Wait()
	close(codes)
	created, refused := 0, 0
	for c := range codes {
		switch c {
		case 201:
			created++
		case 409:
			refused++
		default:
			t.Fatalf("unexpected status %d", c)
		}
	}
	if created != 1 || refused != 1 || activeAt("12:00") != 1 {
		t.Fatalf("race produced %d confirmations and %d refusals, %d bookings", created, refused, activeAt("12:00"))
	}

	// Removing a person withdraws a live invitation; history is append-only.
	var entry int64
	if err := db.QueryRow(ctx, `SELECT id FROM waitlist_entries WHERE patient_id=$1`, ids[2]).Scan(&entry); err != nil {
		t.Fatal(err)
	}
	expect(call("POST", fmt.Sprintf("/api/waitlist/%d/remove", entry), "", reception, ""), 200)
	expect(call("POST", fmt.Sprintf("/api/waitlist/%d/remove", entry), "", reception, ""), 200)
	expect(call("POST", "/api/waitlist/999999999/remove", "", reception, ""), 404)
	history := expect(call("GET", fmt.Sprintf("/api/waitlist/%d/events", entry), "", reception, ""), 200)
	if !strings.Contains(history, `"joined"`) || !strings.Contains(history, `"removed"`) {
		t.Fatalf("history: %s", history)
	}
	if _, err := db.Exec(ctx, "DELETE FROM waitlist_events WHERE entry_id=$1", entry); err == nil {
		t.Fatal("waitlist history was deleted")
	}
}
