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

func checkPatientAmendments(t *testing.T, ctx context.Context, db *pgxpool.Pool, staff app, reception, admin, instance string) {
	t.Helper()
	handler := staff.routes()
	call := func(method, path, body, token, key, inst string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Demo-Instance", inst)
		r.Header.Set("Idempotency-Key", key)
		if token != "" {
			r.AddCookie(staffSessionCookie(token))
			r.Header.Set("X-CSRF-Token", csrfToken(token))
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s got %d want %d: %s", method, path, w.Code, want, w.Body)
		}
		return w.Body.String()
	}
	var id int
	if err := db.QueryRow(ctx, `SELECT id FROM patients ORDER BY id LIMIT 1`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/patients/%d/birth-date", id)
	history := fmt.Sprintf("/api/patients/%d/amendments", id)
	first := `{"birthDate":"1990-02-03","reason":"Entered from the registration form."}`

	call("POST", path, first, admin, "birth-admin", instance, 403)
	call("POST", path, first, reception, "birth-other-db", "00000000-0000-0000-0000-000000000000", 409)
	for _, bad := range []string{
		`{"birthDate":"1990-02-30","reason":"x"}`,
		`{"birthDate":"1899-12-31","reason":"x"}`,
		`{"birthDate":"2999-01-01","reason":"x"}`,
		`{"birthDate":"1990-02-03","reason":"  "}`,
	} {
		call("POST", path, bad, reception, "birth-bad", instance, 400)
	}
	call("POST", "/api/patients/999999/birth-date", first, reception, "birth-missing", instance, 404)

	created := call("POST", path, first, reception, "birth-1", instance, 201)
	if replay := call("POST", path, first, reception, "birth-1", instance, 200); replay != created {
		t.Fatal("amendment replay changed")
	}
	call("POST", path, `{"birthDate":"1990-02-04","reason":"Entered from the registration form."}`, reception, "birth-1", instance, 409)
	// A stale form still showing "no birth date" cannot overwrite the recorded value.
	call("POST", path, `{"birthDate":"1991-01-01","reason":"Stale screen."}`, reception, "birth-stale", instance, 409)
	call("POST", path, `{"birthDate":"1990-02-03","reason":"Same.","expectedPrior":"1990-02-03"}`, reception, "birth-same", instance, 400)

	fix := `{"birthDate":"1990-03-02","reason":"Day and month were transposed on the form.","expectedPrior":"1990-02-03"}`
	call("POST", path, fix, reception, "birth-2", instance, 201)
	call("POST", path, fix, reception, "birth-3", instance, 409) // prior value no longer matches

	var view struct {
		BirthDate  *string
		Amendments []patientAmendment
	}
	if err := json.Unmarshal([]byte(call("GET", history, "", reception, "unused", instance, 200)), &view); err != nil {
		t.Fatal(err)
	}
	if view.BirthDate == nil || *view.BirthDate != "1990-03-02" || len(view.Amendments) != 2 {
		t.Fatalf("wrong history: %+v", view)
	}
	if view.Amendments[0].PriorValue != nil || view.Amendments[1].PriorValue == nil || *view.Amendments[1].PriorValue != "1990-02-03" {
		t.Fatalf("prior values were not preserved: %+v", view.Amendments)
	}
	var actor string
	if err := db.QueryRow(ctx, `SELECT id::text FROM staff_accounts WHERE issuer='https://schedule-fixture.invalid' AND subject='reception'`).Scan(&actor); err != nil {
		t.Fatal(err)
	}
	if view.Amendments[1].ActorID != actor || view.Amendments[1].Reason == "" {
		t.Fatalf("actor or reason missing: %+v", view.Amendments[1])
	}
	if _, err := db.Exec(ctx, `UPDATE patient_amendments SET reason='edited'`); err == nil {
		t.Fatal("amendment history must be immutable")
	}
}

func checkNearMatchRegistration(t *testing.T, ctx context.Context, db *pgxpool.Pool, staff app, reception, instance string) {
	t.Helper()
	handler := staff.routes()
	post := func(body string, want int) string {
		t.Helper()
		r := httptest.NewRequest("POST", "/api/patients", strings.NewReader(body)).WithContext(ctx)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Demo-Instance", instance)
		r.AddCookie(staffSessionCookie(reception))
		r.Header.Set("X-CSRF-Token", csrfToken(reception))
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("POST /api/patients %s got %d want %d: %s", body, w.Code, want, w.Body)
		}
		return w.Body.String()
	}
	count := func() (n int) {
		if err := db.QueryRow(ctx, `SELECT count(*) FROM patients`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return
	}
	post(`{"code":"7701","fullName":"  Asha   Rao ","birthDate":"2015-06-01"}`, 201)
	before := count()
	// Same name in different case/spacing is flagged and nothing is created.
	review := post(`{"code":"7702","fullName":"asha rao"}`, 409)
	if !strings.Contains(review, "Demo Patient 7701") || count() != before {
		t.Fatalf("near match not reviewed or chart created: %s", review)
	}
	// Same first name and birth date (a possible twin or typo) is flagged too.
	post(`{"code":"7702","fullName":"Asha Rau","birthDate":"2015-06-01"}`, 409)
	// A reviewer can confirm a distinct person: two charts, never merged.
	post(`{"code":"7702","fullName":"asha rao","confirmDistinct":true}`, 201)
	// Unrelated people and legacy code-only registration are unaffected.
	post(`{"code":"7703","fullName":"Imran Qureshi","birthDate":"2015-06-01"}`, 201)
	post(`{"code":"7704"}`, 201)
	post(`{"code":"7705","fullName":"   "}`, 400)
	post(`{"code":"7705","fullName":"Zed","birthDate":"2999-01-01"}`, 400)
	if count() != before+3 {
		t.Fatalf("unexpected patient count %d", count())
	}
}

func checkSharedPhoneContacts(t *testing.T, ctx context.Context, db *pgxpool.Pool, staff app, reception, admin, instance string) {
	t.Helper()
	handler := staff.routes()
	call := func(method, path, body, token, key string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Demo-Instance", instance)
		r.Header.Set("Idempotency-Key", key)
		r.AddCookie(staffSessionCookie(token))
		r.Header.Set("X-CSRF-Token", csrfToken(token))
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s got %d want %d: %s", method, path, w.Code, want, w.Body)
		}
		return w.Body.String()
	}
	var parent, child int
	if err := db.QueryRow(ctx, `SELECT id FROM patients WHERE alias='Demo Patient 7701'`).Scan(&parent); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `SELECT id FROM patients WHERE alias='Demo Patient 7703'`).Scan(&child); err != nil {
		t.Fatal(err)
	}
	add := func(id int, phone, rel, key string, want int) string {
		return call("POST", fmt.Sprintf("/api/patients/%d/contacts", id), fmt.Sprintf(`{"phone":%q,"relationship":%q}`, phone, rel), reception, key, want)
	}
	add(parent, "+91 98765-43210", "admin-denied", "c-bad-rel", 400)
	add(parent, "12345", "self", "c-short", 400)
	add(parent, "98765abc10", "self", "c-letters", 400)
	call("POST", fmt.Sprintf("/api/patients/%d/contacts", parent), `{"phone":"+919876543210","relationship":"self"}`, admin, "c-admin", 403)
	call("POST", "/api/patients/999999/contacts", `{"phone":"+919876543210","relationship":"self"}`, reception, "c-missing", 404)

	first := add(parent, "+91 98765-43210", "self", "c-1", 201)
	if replay := add(parent, "+919876543210", "self", "c-1", 200); replay != first {
		t.Fatal("contact replay changed")
	}
	add(parent, "+919876543210", "parent", "c-1", 409)
	add(parent, "(+91) 98765 43210", "self", "c-dup", 409)
	// A relative may share the same number without gaining access to the other chart.
	add(child, "+919876543210", "parent", "c-2", 201)

	var lookup struct {
		Shared     bool
		Candidates []struct {
			ID    int
			Alias string
		}
	}
	raw := call("GET", "/api/contacts/lookup?phone=%2B91-98765-43210", "", reception, "unused", 200)
	if err := json.Unmarshal([]byte(raw), &lookup); err != nil {
		t.Fatal(err)
	}
	if !lookup.Shared || len(lookup.Candidates) != 2 {
		t.Fatalf("shared number must list every patient: %s", raw)
	}
	for _, banned := range []string{"appointment", "birth", "reason", "status"} {
		if strings.Contains(strings.ToLower(raw), banned) {
			t.Fatalf("lookup exposed chart data (%s): %s", banned, raw)
		}
	}
	call("GET", "/api/contacts/lookup?phone=abc", "", reception, "unused", 400)
	if none := call("GET", "/api/contacts/lookup?phone=%2B15550001111", "", reception, "unused", 200); !strings.Contains(none, `"candidates":[]`) {
		t.Fatalf("unknown number should list nobody: %s", none)
	}
	if list := call("GET", fmt.Sprintf("/api/patients/%d/contacts", child), "", reception, "unused", 200); strings.Count(list, `"phone"`) != 1 {
		t.Fatalf("contacts leaked across charts: %s", list)
	}
	if _, err := db.Exec(ctx, `DELETE FROM patient_contacts`); err == nil {
		t.Fatal("contact history must be immutable")
	}
}
