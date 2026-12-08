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

func TestPatientSnapshotsRetainDatabaseProvenance(t *testing.T) {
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
	call := func(method, path, body, instance string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Demo-Instance", instance)
		if path == "/api/appointments" {
			r.Header.Set("Idempotency-Key", "patient-provenance")
		}
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, r)
		return w
	}
	var original string
	if err = db.QueryRow(ctx, "SELECT id::text FROM demo_instance").Scan(&original); err != nil {
		t.Fatal(err)
	}
	created := call("POST", "/api/patients", `{"code":"9986"}`, "")
	var saved patient
	if err = json.Unmarshal(created.Body.Bytes(), &saved); err != nil || created.Code != 201 || saved.Instance != original || saved.ID == 0 {
		t.Fatalf("registration provenance: %d %s %v", created.Code, created.Body.String(), err)
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		for _, query := range []string{
			"DELETE FROM booking_requests WHERE patient_id = $1",
			"DELETE FROM appointment_events WHERE appointment_id IN (SELECT id FROM appointments WHERE patient_id = $1)",
			"DELETE FROM appointments WHERE patient_id = $1", "DELETE FROM patients WHERE id = $1",
		} {
			if _, err := db.Exec(cleanup, query, saved.ID); err != nil {
				t.Error(err)
			}
		}
		if _, err := db.Exec(cleanup, "UPDATE demo_instance SET id = $1::uuid", original); err != nil {
			t.Error(err)
		}
	}()
	lookup := func(code string) patient {
		t.Helper()
		w := call("GET", "/api/patients?code="+code, "", "")
		var data []patient
		if err := json.Unmarshal(w.Body.Bytes(), &data); err != nil || w.Code != 200 || len(data) != 1 {
			t.Fatalf("lookup: %d %s %v", w.Code, w.Body.String(), err)
		}
		return data[0]
	}
	old := lookup("9986")
	if old != saved {
		t.Fatalf("lookup disagrees with registration: %+v %+v", old, saved)
	}
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "UPDATE demo_instance SET id = gen_random_uuid()"); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, "UPDATE patients SET alias = 'Demo Patient 9987' WHERE id = $1", old.ID); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"patientId":%d,"service":"general","localTime":"2030-03-02T09:00"}`, old.ID)
	for _, stale := range []patient{saved, old} {
		w := call("POST", "/api/appointments", body, stale.Instance)
		if w.Code != 409 {
			t.Fatalf("stale snapshot: %d %s", w.Code, w.Body.String())
		}
	}
	var bookings, requests int
	if err = db.QueryRow(ctx, "SELECT (SELECT count(*) FROM appointments WHERE patient_id=$1), (SELECT count(*) FROM booking_requests WHERE request_key='patient-provenance')", old.ID).Scan(&bookings, &requests); err != nil {
		t.Fatal(err)
	}
	if bookings != 0 || requests != 0 {
		t.Fatalf("stale reference wrote bookings=%d requests=%d", bookings, requests)
	}
	fresh := lookup("9987")
	if fresh.ID != old.ID || fresh.Instance == old.Instance {
		t.Fatalf("replacement fixture: %+v %+v", old, fresh)
	}
	for _, status := range []int{201, 200} {
		if w := call("POST", "/api/appointments", body, fresh.Instance); w.Code != status {
			t.Fatalf("fresh booking/recovery: %d %s", w.Code, w.Body.String())
		}
	}
}
