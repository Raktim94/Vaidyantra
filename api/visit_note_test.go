package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// A signed visit note: only a doctor can sign, only for a handed-off visit, once,
// and the database refuses to change it afterwards. Reception cannot read it.
func TestVisitNoteSigningRules(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("requires a fresh disposable PostgreSQL database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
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
	const issuer = "https://visit-note-fixture.invalid"
	exec(schema)
	defer func() {
		// The fixture note is the only row the trigger would keep. This test owns a
		// disposable database, so the cleanup lifts the trigger for its own rows only.
		exec("ALTER TABLE visit_notes DISABLE TRIGGER immutable_visit_notes")
		exec("DELETE FROM visit_notes WHERE appointment_id IN (SELECT id FROM appointments WHERE patient_id IN (SELECT id FROM patients WHERE alias = 'Demo Patient 9971'))")
		exec("ALTER TABLE visit_notes ENABLE TRIGGER immutable_visit_notes")
		exec("DELETE FROM staff_reception_audit WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer = $1)", issuer)
		exec("DELETE FROM staff_grants WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer = $1)", issuer)
		exec("DELETE FROM staff_accounts WHERE issuer = $1", issuer)
		exec("DELETE FROM appointments WHERE patient_id IN (SELECT id FROM patients WHERE alias = 'Demo Patient 9971')")
		exec("DELETE FROM patients WHERE alias = 'Demo Patient 9971'")
	}()
	exec(`INSERT INTO staff_accounts (issuer, subject) VALUES ($1, 'note-doctor'), ($1, 'note-reception'), ($1, 'note-admin')`, issuer)
	exec(`INSERT INTO staff_grants (staff_id, facility_id, role)
		SELECT a.id, f.id, CASE a.subject WHEN 'note-doctor' THEN 'doctor' WHEN 'note-admin' THEN 'facility_admin' ELSE 'receptionist' END
		FROM staff_accounts a CROSS JOIN staff_facility f WHERE a.issuer = $1`, issuer)
	exec(`INSERT INTO patients (alias) VALUES ('Demo Patient 9971')`)
	var handedOff, scheduled int
	if err = db.QueryRow(ctx, `INSERT INTO appointments (patient_id, service, starts_at, status, scheduling_policy_version)
		SELECT id, 'general', timestamptz '2031-03-03 10:00:00+05:30', 'handed_off', 1 FROM patients WHERE alias='Demo Patient 9971' RETURNING id`).Scan(&handedOff); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(ctx, `INSERT INTO appointments (patient_id, service, starts_at, status, scheduling_policy_version)
		SELECT id, 'follow-up', timestamptz '2031-03-03 11:00:00+05:30', 'scheduled', 1 FROM patients WHERE alias='Demo Patient 9971' RETURNING id`).Scan(&scheduled); err != nil {
		t.Fatal(err)
	}
	var instance string
	if err = db.QueryRow(ctx, `SELECT id::text FROM demo_instance WHERE singleton`).Scan(&instance); err != nil {
		t.Fatal(err)
	}

	a := app{db: db, zone: time.UTC, staffAccess: true}
	handler := demoBoundary(a.routes())
	issue := func(subject string) string {
		t.Helper()
		token, err := a.createStaffSession(ctx, issuer, subject)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	doctor, reception, admin := issue("note-doctor"), issue("note-reception"), issue("note-admin")
	call := func(method, path, body, token, key string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, "http://localhost:8080"+path, strings.NewReader(body)).WithContext(ctx)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Demo-Instance", instance)
		r.Header.Set("Idempotency-Key", key)
		r.AddCookie(staffSessionCookie(token))
		r.Header.Set("X-CSRF-Token", csrfToken(token))
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, w.Code, want, w.Body.String())
		}
		return w.Body.String()
	}
	notePath := func(id int) string { return "/api/appointments/" + strconv.Itoa(id) + "/visit-note" }
	sign := `{"complaint":"Synthetic cough","findings":"Chest clear","diagnosis":"Synthetic diagnosis","plan":"Follow up"}`

	call("GET", notePath(handedOff), "", "", "", http.StatusUnauthorized)
	call("GET", notePath(handedOff), "", reception, "", http.StatusForbidden)
	call("GET", notePath(handedOff), "", admin, "", http.StatusForbidden)
	history := "/api/appointments/" + strconv.Itoa(scheduled) + "/visit-history"
	call("GET", history, "", "", "", http.StatusUnauthorized)
	call("GET", history, "", reception, "", http.StatusForbidden)
	call("GET", history, "", admin, "", http.StatusForbidden)
	call("POST", notePath(handedOff), sign, admin, "admin-note-1", http.StatusForbidden)
	call("POST", notePath(handedOff), `{"complaint":"Cough"}`, doctor, "incomplete-note", http.StatusBadRequest)
	call("POST", notePath(handedOff), sign, reception, "reception-note-1", http.StatusForbidden)
	call("POST", notePath(scheduled), sign, doctor, "doctor-note-early", http.StatusConflict)
	call("GET", notePath(handedOff), "", doctor, "", http.StatusNotFound)
	call("POST", notePath(handedOff), `{"body":"   "}`, doctor, "doctor-note-empty", http.StatusBadRequest)
	call("POST", notePath(handedOff), `{"body":"`+strings.Repeat("a", maxVisitNoteBytes+1)+`"}`, doctor, "doctor-note-long", http.StatusBadRequest)

	var signed visitNote
	if err = json.Unmarshal([]byte(call("POST", notePath(handedOff), sign, doctor, "doctor-note-1", http.StatusCreated)), &signed); err != nil {
		t.Fatal(err)
	}
	if signed.AppointmentID != int64(handedOff) || !strings.Contains(signed.Body, "Diagnosis: Synthetic diagnosis") || !strings.Contains(signed.Body, "Plan: Follow up") {
		t.Fatalf("unexpected signed note: %+v", signed)
	}
	if body := call("GET", history, "", doctor, "", http.StatusOK); !strings.Contains(body, "Synthetic cough") {
		t.Fatalf("missing prior note: %s", body)
	}
	// A retried identical request returns the same note and writes no second audit row.
	call("POST", notePath(handedOff), sign, doctor, "doctor-note-1", http.StatusOK)
	call("POST", notePath(handedOff), `{"body":"A different text"}`, doctor, "doctor-note-1", http.StatusConflict)
	call("POST", notePath(handedOff), `{"body":"A second note"}`, doctor, "doctor-note-2", http.StatusConflict)

	var read visitNote
	if err = json.Unmarshal([]byte(call("GET", notePath(handedOff), "", doctor, "", http.StatusOK)), &read); err != nil {
		t.Fatal(err)
	}
	if read.ID != signed.ID || read.Body != signed.Body {
		t.Fatalf("doctor reads %+v, signed %+v", read, signed)
	}
	var audits int
	if err = db.QueryRow(ctx, `SELECT count(*) FROM staff_reception_audit WHERE action='visit_note.signed' AND record_id=$1`, handedOff).Scan(&audits); err != nil || audits != 1 {
		t.Fatalf("audit rows: %d, err %v", audits, err)
	}
	if _, err = db.Exec(ctx, `UPDATE visit_notes SET body='changed' WHERE id=$1`, signed.ID); err == nil {
		t.Fatal("a signed visit note was updated")
	}
	if _, err = db.Exec(ctx, `DELETE FROM visit_notes WHERE id=$1`, signed.ID); err == nil {
		t.Fatal("a signed visit note was deleted")
	}
}
