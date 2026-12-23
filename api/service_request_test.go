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

func TestServiceRequestWorkflow(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Fatal("DATABASE_URL must identify a disposable database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, e := db.Exec(ctx, q, args...); e != nil {
			t.Fatal(e)
		}
	}
	exec(schema)
	const issuer = "https://service-request-fixture.invalid"
	defer func() {
		exec(`ALTER TABLE service_request_events DISABLE TRIGGER immutable_service_request_events`)
		exec(`DELETE FROM service_request_events WHERE request_id IN (SELECT id FROM service_requests WHERE created_by IN (SELECT id FROM staff_accounts WHERE issuer=$1))`, issuer)
		exec(`ALTER TABLE service_request_events ENABLE TRIGGER immutable_service_request_events`)
		exec(`ALTER TABLE service_request_audit DISABLE TRIGGER immutable_service_request_audit`)
		exec(`DELETE FROM service_request_audit WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer=$1)`, issuer)
		exec(`ALTER TABLE service_request_audit ENABLE TRIGGER immutable_service_request_audit`)
		exec(`DELETE FROM service_requests WHERE created_by IN (SELECT id FROM staff_accounts WHERE issuer=$1)`, issuer)
		exec(`DELETE FROM staff_reception_audit WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer=$1)`, issuer)
		exec(`DELETE FROM staff_grants WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer=$1)`, issuer)
		exec(`DELETE FROM staff_accounts WHERE issuer=$1`, issuer)
	}()
	exec(`INSERT INTO staff_accounts(issuer,subject) VALUES ($1,'nurse'),($1,'doctor'),($1,'reception')`, issuer)
	exec(`INSERT INTO staff_grants(staff_id,facility_id,role) SELECT a.id,f.id,CASE a.subject WHEN 'reception' THEN 'receptionist' ELSE a.subject END FROM staff_accounts a CROSS JOIN staff_facility f WHERE a.issuer=$1`, issuer)
	var instance string
	if err = db.QueryRow(ctx, `SELECT id::text FROM demo_instance WHERE singleton`).Scan(&instance); err != nil {
		t.Fatal(err)
	}
	a := app{db: db, zone: time.UTC, staffAccess: true}
	handler := demoBoundary(a.routes())
	issue := func(subject string) string {
		t.Helper()
		s, e := a.createStaffSession(ctx, issuer, subject)
		if e != nil {
			t.Fatal(e)
		}
		return s
	}
	nurse, doctor, reception := issue("nurse"), issue("doctor"), issue("reception")
	call := func(method, path, body, token, key string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, "http://localhost:8080"+path, strings.NewReader(body)).WithContext(ctx)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Demo-Instance", instance)
		r.Header.Set("Idempotency-Key", key)
		r.Header.Set("X-CSRF-Token", csrfToken(token))
		r.AddCookie(staffSessionCookie(token))
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, w.Code, want, w.Body.String())
		}
		return w.Body.String()
	}
	body := `{"kind":"linen","subject":"Ward A","priority":"routine","note":"synthetic","contaminated":true}`
	call("POST", "/api/service-requests", body, reception, "service-key", 403)
	call("POST", "/api/service-requests", body, doctor, "service-key", 403)
	var item serviceRequest
	if err = json.Unmarshal([]byte(call("POST", "/api/service-requests", body, nurse, "service-key", 201)), &item); err != nil {
		t.Fatal(err)
	}
	var replay serviceRequest
	if err = json.Unmarshal([]byte(call("POST", "/api/service-requests", body, nurse, "service-key", 200)), &replay); err != nil || replay.ID != item.ID {
		t.Fatalf("replay: %+v %v", replay, err)
	}
	path := fmt.Sprintf("/api/service-requests/%d/actions", item.ID)
	call("POST", path, `{"state":"clean_returned","expectedRevision":1}`, nurse, "", 409)
	call("POST", path, `{"state":"at_laundry","expectedRevision":2}`, nurse, "", 409)
	call("POST", path, `{"state":"at_laundry","expectedRevision":1}`, nurse, "", 200)
	call("POST", path, `{"state":"clean_returned","expectedRevision":2}`, nurse, "", 200)
	var audits int
	if err = db.QueryRow(ctx, `SELECT count(*) FROM service_request_audit WHERE record_id=$1 AND staff_id=(SELECT id FROM staff_accounts WHERE issuer=$2 AND subject='nurse') AND grant_id IS NOT NULL`, item.ID, issuer).Scan(&audits); err != nil || audits != 3 {
		t.Fatalf("missing attributed audit rows: count=%d error=%v", audits, err)
	}
	// The full startup schema must remain safe after service audit rows exist.
	if _, err = db.Exec(ctx, schema); err != nil {
		t.Fatalf("schema reapplication after service audit: %v", err)
	}
	for _, q := range []string{`UPDATE service_request_events SET state='x' WHERE request_id=$1`, `DELETE FROM service_request_events WHERE request_id=$1`} {
		if _, err = db.Exec(ctx, q, item.ID); err == nil {
			t.Fatalf("event mutation succeeded: %s", q)
		}
	}
}
