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

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestIncidentWorkflow(t *testing.T) {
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
	const issuer = "https://incident-fixture.invalid"
	defer func() {
		exec(`ALTER TABLE incident_events DISABLE TRIGGER immutable_incident_events`)
		exec(`DELETE FROM incident_events WHERE incident_id IN (SELECT id FROM incidents WHERE created_by IN (SELECT id FROM staff_accounts WHERE issuer=$1))`, issuer)
		exec(`ALTER TABLE incident_events ENABLE TRIGGER immutable_incident_events`)
		exec(`DELETE FROM incidents WHERE created_by IN (SELECT id FROM staff_accounts WHERE issuer=$1)`, issuer)
		exec(`DELETE FROM staff_reception_audit WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer=$1)`, issuer)
		exec(`DELETE FROM staff_grants WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer=$1)`, issuer)
		exec(`DELETE FROM staff_accounts WHERE issuer=$1`, issuer)
	}()
	exec(`INSERT INTO staff_accounts(issuer,subject) VALUES ($1,'admin'),($1,'admin2'),($1,'nurse'),($1,'doctor'),($1,'receptionist')`, issuer)
	exec(`INSERT INTO staff_grants(staff_id,facility_id,role) SELECT a.id,f.id,CASE WHEN a.subject LIKE 'admin%' THEN 'facility_admin' ELSE a.subject END FROM staff_accounts a CROSS JOIN staff_facility f WHERE a.issuer=$1`, issuer)
	var instance, adminID, nurseID string
	err = db.QueryRow(ctx, `SELECT id::text FROM demo_instance WHERE singleton`).Scan(&instance)
	if err != nil {
		t.Fatal(err)
	}
	err = db.QueryRow(ctx, `SELECT id::text FROM staff_accounts WHERE issuer=$1 AND subject='admin'`, issuer).Scan(&adminID)
	if err != nil {
		t.Fatal(err)
	}
	err = db.QueryRow(ctx, `SELECT id::text FROM staff_accounts WHERE issuer=$1 AND subject='nurse'`, issuer).Scan(&nurseID)
	if err != nil {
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
	admin, admin2, nurse, doctor := issue("admin"), issue("admin2"), issue("nurse"), issue("doctor")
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
	body := `{"kind":"incident","summary":"Synthetic report","severity":"high"}`
	var item, replay incident
	if err = json.Unmarshal([]byte(call("POST", "/api/incidents", body, nurse, "incident-key", 201)), &item); err != nil {
		t.Fatal(err)
	}
	t.Run("idempotent create", func(t *testing.T) {
		if err = json.Unmarshal([]byte(call("POST", "/api/incidents", body, nurse, "incident-key", 200)), &replay); err != nil || replay.ID != item.ID {
			t.Fatalf("replay: %+v %v", replay, err)
		}
	})
	t.Run("visibility", func(t *testing.T) {
		var rows []incident
		if err = json.Unmarshal([]byte(call("GET", "/api/incidents", "", doctor, "", 200)), &rows); err != nil || len(rows) != 0 {
			t.Fatalf("other reporter saw report: %+v %v", rows, err)
		}
		if err = json.Unmarshal([]byte(call("GET", "/api/incidents", "", nurse, "", 200)), &rows); err != nil || len(rows) != 1 {
			t.Fatalf("reporter: %+v %v", rows, err)
		}
	})
	path := fmt.Sprintf("/api/incidents/%d/actions", item.ID)
	t.Run("stale revision", func(t *testing.T) {
		call("POST", path, `{"state":"under_review","expectedRevision":2}`, admin, "", 409)
	})
	call("POST", path, `{"state":"under_review","expectedRevision":1}`, admin, "", 200)
	call("POST", path, fmt.Sprintf(`{"state":"action_assigned","expectedRevision":2,"assignedTo":%q,"dueDate":"2020-01-01"}`, adminID), admin2, "", 400)
	call("POST", path, fmt.Sprintf(`{"state":"action_assigned","expectedRevision":2,"assignedTo":%q,"dueDate":"2031-01-01"}`, adminID), admin2, "", 200)
	call("POST", path, `{"state":"action_done","expectedRevision":3,"doneNote":"Synthetic correction"}`, admin, "", 200)
	t.Run("high severity requires verification", func(t *testing.T) { call("POST", path, `{"state":"closed","expectedRevision":4}`, admin2, "", 409) })
	t.Run("verifier differs from assignee and done by", func(t *testing.T) {
		call("POST", path, `{"state":"verified","expectedRevision":4}`, admin, "", 409)
		call("POST", path, `{"state":"verified","expectedRevision":4}`, admin2, "", 200)
	})
	call("POST", path, `{"state":"closed","expectedRevision":5}`, admin2, "", 200)
	t.Run("events immutable", func(t *testing.T) {
		for _, q := range []string{`UPDATE incident_events SET state='x' WHERE incident_id=$1`, `DELETE FROM incident_events WHERE incident_id=$1`} {
			if _, e := db.Exec(ctx, q, item.ID); e == nil {
				t.Fatalf("event mutation succeeded: %s", q)
			}
		}
	})
	t.Run("waste and sharps routing", func(t *testing.T) {
		reception := issue("receptionist")
		call("POST", "/api/incidents", `{"kind":"waste","summary":"Synthetic waste","severity":"low","location":"Room A"}`, nurse, "incident-waste", 201)
		call("POST", "/api/incidents", `{"kind":"sharps","summary":"Synthetic container","severity":"low","exposure":false}`, nurse, "incident-sharps", 201)
		report := `{"kind":"sharps","summary":"Synthetic exposure","severity":"low","exposure":true,"containerRef":"BOX-1","location":"Room B"}`
		var exposed incident
		if e := json.Unmarshal([]byte(call("POST", "/api/incidents", report, nurse, "incident-exposure", 201)), &exposed); e != nil {
			t.Fatal(e)
		}
		if exposed.Severity != "high" || exposed.Exposure == nil || !*exposed.Exposure || exposed.ContainerRef != "BOX-1" || exposed.Location != "Room B" {
			t.Fatalf("exposure: %+v", exposed)
		}
		for token, count := range map[string]int{doctor: 1, reception: 0, nurse: 4, admin: 4} {
			var rows []incident
			if e := json.Unmarshal([]byte(call("GET", "/api/incidents", "", token, "", 200)), &rows); e != nil || len(rows) != count || (count > 0 && rows[0].ID != exposed.ID) {
				t.Fatalf("expected %d reports with exposure first if visible, got %+v (%v)", count, rows, e)
			}
		}
		path := fmt.Sprintf("/api/incidents/%d/actions", exposed.ID)
		call("POST", path, `{"state":"under_review","expectedRevision":1}`, admin, "", 200)
		call("POST", path, fmt.Sprintf(`{"state":"action_assigned","expectedRevision":2,"assignedTo":%q,"dueDate":"2031-01-01"}`, nurseID), admin, "", 200)
		call("POST", path, `{"state":"action_done","expectedRevision":3,"doneNote":"Synthetic action"}`, nurse, "", 200)
		call("POST", path, `{"state":"closed","expectedRevision":4}`, admin, "", 409)
	})
	t.Run("unknown kind violates database check", func(t *testing.T) {
		_, e := db.Exec(ctx, `UPDATE incidents SET kind='unknown' WHERE id=$1`, item.ID)
		if pg, ok := e.(*pgconn.PgError); !ok || pg.Code != "23514" || pg.ConstraintName != "incidents_kind_check" {
			t.Fatalf("expected kind constraint violation, got %v", e)
		}
	})
	if _, err = db.Exec(ctx, schema); err != nil {
		t.Fatalf("schema reapplication: %v", err)
	}
}
