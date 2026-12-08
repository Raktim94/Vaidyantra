package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestQueueRejectsReplacedDatabaseReferences(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("requires a fresh disposable PostgreSQL database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(ctx, schema); err != nil {
		t.Fatal(err)
	}
	zone, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	a := app{db: db, zone: zone}
	var original string
	if err = db.QueryRow(ctx, "SELECT id::text FROM demo_instance").Scan(&original); err != nil {
		t.Fatal(err)
	}
	var oldPatient, newPatient, id int
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if _, err := db.Exec(cleanup, "DELETE FROM appointment_events WHERE appointment_id = $1", id); err != nil {
			t.Error(err)
		}
		if _, err := db.Exec(cleanup, "DELETE FROM appointments WHERE id = $1", id); err != nil {
			t.Error(err)
		}
		if _, err := db.Exec(cleanup, "DELETE FROM patients WHERE id IN ($1, $2)", oldPatient, newPatient); err != nil {
			t.Error(err)
		}
		if _, err := db.Exec(cleanup, "UPDATE demo_instance SET id = $1::uuid", original); err != nil {
			t.Error(err)
		}
	}()
	for i, alias := range []string{"Demo Patient 9997", "Demo Patient 9998"} {
		var patient int
		if err = db.QueryRow(ctx, "INSERT INTO patients (alias) VALUES ($1) RETURNING id", alias).Scan(&patient); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			oldPatient = patient
		} else {
			newPatient = patient
		}
	}
	if err = db.QueryRow(ctx, "INSERT INTO appointments (patient_id, service, starts_at, scheduling_policy_version) VALUES ($1, 'general', '2030-03-01T08:00:00+05:30', 1) RETURNING id", oldPatient).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, "INSERT INTO appointment_events (appointment_id, status) VALUES ($1, 'scheduled')", id); err != nil {
		t.Fatal(err)
	}
	call := func(method, path, body, instance string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Demo-Instance", instance)
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, r)
		return w
	}
	queue := call("GET", "/api/appointments?date=2030-03-01", "", "")
	var saved []appointment
	if err = json.Unmarshal(queue.Body.Bytes(), &saved); err != nil || len(saved) != 1 || saved[0].Instance != original {
		t.Fatalf("queue did not bind original instance: %s, %v", queue.Body.String(), err)
	}
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "UPDATE demo_instance SET id = gen_random_uuid()"); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, "UPDATE appointments SET patient_id = $1 WHERE id = $2", newPatient, id); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	path := "/api/appointments/" + strconv.Itoa(id)
	for _, status := range []string{"checked_in", "cancelled", "handed_off"} {
		w := call("PATCH", path, `{"status":"`+status+`"}`, saved[0].Instance)
		if w.Code != 409 || !strings.Contains(w.Body.String(), "different demo database") {
			t.Fatalf("stale %s: %d %s", status, w.Code, w.Body.String())
		}
	}
	if w := call("GET", path+"/events?instance="+original, "", ""); w.Code != 409 {
		t.Fatalf("stale history: %d %s", w.Code, w.Body.String())
	}
	var status, current string
	var events int
	if err = db.QueryRow(ctx, "SELECT a.status, d.id::text, (SELECT count(*) FROM appointment_events WHERE appointment_id = a.id) FROM appointments a CROSS JOIN demo_instance d WHERE a.id = $1", id).Scan(&status, &current, &events); err != nil {
		t.Fatal(err)
	}
	if status != "scheduled" || events != 1 {
		t.Fatalf("stale actions changed replacement: status=%s events=%d", status, events)
	}
	if w := call("PATCH", path, `{"status":"checked_in"}`, current); w.Code != 200 {
		t.Fatalf("fresh action: %d %s", w.Code, w.Body.String())
	}
	if w := call("GET", path+"/events?instance="+current, "", ""); w.Code != 200 {
		t.Fatalf("fresh history: %d %s", w.Code, w.Body.String())
	}
}
