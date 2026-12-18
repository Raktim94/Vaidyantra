package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPublicFacilityIsOptInAndLeaksNothingElse(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("requires disposable PostgreSQL")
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
		if _, err := db.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(schema)
	var name, reg *string
	var done *time.Time
	var listed bool
	if err := db.QueryRow(ctx, `SELECT name, registration_id, setup_completed_at, public_listing FROM staff_facility WHERE singleton`).Scan(&name, &reg, &done, &listed); err != nil {
		t.Fatal(err)
	}
	defer func() {
		exec(`DELETE FROM facility_departments WHERE name LIKE 'Public Test %'`)
		exec(`UPDATE staff_facility SET name=$1, registration_id=$2, setup_completed_at=$3, public_listing=$4 WHERE singleton`, name, reg, done, listed)
	}()
	exec(`UPDATE staff_facility SET name='Public Test Clinic', registration_id='SECRET-REG-1', setup_completed_at=now(), public_listing=false WHERE singleton`)
	exec(`INSERT INTO facility_departments(facility_id,name,kind) SELECT id,'Public Test Lab','laboratory' FROM staff_facility WHERE singleton`)
	exec(`INSERT INTO facility_departments(facility_id,name,kind) SELECT id,'Public Test Billing','billing' FROM staff_facility WHERE singleton`)
	a := app{db: db, zone: time.UTC}
	get := func() *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		a.publicFacility(rec, httptest.NewRequest(http.MethodGet, "/api/public/facility", nil))
		return rec
	}
	if rec := get(); rec.Code != 404 {
		t.Fatalf("an unlisted facility must answer 404, got %d", rec.Code)
	}
	exec(`UPDATE staff_facility SET public_listing=true WHERE singleton`)
	rec := get()
	if rec.Code != 200 {
		t.Fatalf("listed facility must answer 200, got %d", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, "SECRET-REG-1") || strings.Contains(body, "Public Test Billing") {
		t.Fatalf("public response leaks private data: %s", body)
	}
	var out struct {
		Profile  struct{ Name string }
		Services []struct{ Name string }
	}
	if err := json.Unmarshal([]byte(body), &out); err != nil || out.Profile.Name != "Public Test Clinic" {
		t.Fatalf("unexpected body %s (%v)", body, err)
	}
	found := false
	for _, s := range out.Services {
		found = found || s.Name == "Public Test Lab"
	}
	if !found {
		t.Fatalf("expected the laboratory to be listed: %s", body)
	}
	exec(`UPDATE staff_facility SET setup_completed_at=NULL WHERE singleton`)
	if rec := get(); rec.Code != 404 {
		t.Fatalf("a facility that has not finished setup must answer 404, got %d", rec.Code)
	}
}
