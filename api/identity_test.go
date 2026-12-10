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
