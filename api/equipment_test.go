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

func TestEquipment(t *testing.T) {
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
	const issuer = "https://equipment-fixture.invalid"
	defer func() {
		tx, err := db.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		for _, table := range []string{"equipment_events", "utility_outage_events"} {
			for _, q := range []string{
				"ALTER TABLE " + table + " DISABLE TRIGGER immutable_" + table,
				"DELETE FROM " + table + " WHERE actor_staff_id IN (SELECT id FROM staff_accounts WHERE issuer=$1)",
				"ALTER TABLE " + table + " ENABLE TRIGGER immutable_" + table,
			} {
				var args []any
				if strings.HasPrefix(q, "DELETE") {
					args = append(args, issuer)
				}
				if _, err := tx.Exec(ctx, q, args...); err != nil {
					t.Fatal(err)
				}
			}
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		exec(`DELETE FROM equipment WHERE created_by IN (SELECT id FROM staff_accounts WHERE issuer=$1)`, issuer)
		exec(`DELETE FROM utility_outages WHERE reported_by IN (SELECT id FROM staff_accounts WHERE issuer=$1)`, issuer)
		exec(`DELETE FROM staff_reception_audit WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer=$1)`, issuer)
		exec(`DELETE FROM staff_grants WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer=$1)`, issuer)
		exec(`DELETE FROM staff_accounts WHERE issuer=$1`, issuer)
	}()
	exec(`INSERT INTO staff_accounts(issuer,subject) VALUES ($1,'nurse'),($1,'facility_admin'),($1,'doctor'),($1,'lab_technician'),($1,'housekeeping'),($1,'reception')`, issuer)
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
	admin, nurse, reception := issue("facility_admin"), issue("nurse"), issue("reception")
	call := func(t *testing.T, method, path, body, token, key string, want int) string {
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
	const assets = "/api/equipment"
	const outages = "/api/utility-outages"
	const asset = `{"assetTag":"EQ-53","name":"Demo pump","location":"Ward Q"}`
	const report = `{"utility":"water","location":"Ward Q","impact":"Synthetic interruption"}`
	create := func(t *testing.T, path, body, token, key string, want int) int64 {
		t.Helper()
		var result struct{ ID int64 }
		if err := json.Unmarshal([]byte(call(t, "POST", path, body, token, key, want)), &result); err != nil || result.ID < 1 {
			t.Fatalf("invalid create response: %v", err)
		}
		return result.ID
	}
	id := create(t, assets, asset, admin, "equipment-key", 201)
	call(t, "POST", assets, strings.Replace(asset, "EQ-53", "eq-53", 1), admin, "equipment-case", 409)
	outage := create(t, outages, report, admin, "outage-key", 201)
	action := func(t *testing.T, token, name string, rev, want int) {
		t.Helper()
		call(t, "POST", fmt.Sprintf("%s/%d/actions", assets, id), fmt.Sprintf(`{"action":%q,"expectedRevision":%d}`, name, rev), token, "", want)
	}
	resolve := fmt.Sprintf("%s/%d/resolve", outages, outage)
	t.Run("idempotent creates", func(t *testing.T) {
		if create(t, assets, asset, admin, "equipment-key", 200) != id || create(t, outages, report, admin, "outage-key", 200) != outage {
			t.Fatal("replay returned different id")
		}
		call(t, "POST", assets, strings.Replace(asset, "pump", "monitor", 1), admin, "equipment-key", 409)
		var count int
		if err := db.QueryRow(ctx, `SELECT count(*) FROM staff_reception_audit WHERE staff_id IN
			(SELECT id FROM staff_accounts WHERE issuer=$1) AND grant_id IS NOT NULL AND action IN ('equipment.create','outage.report')`, issuer).Scan(&count); err != nil || count != 2 {
			t.Fatalf("attributed creates: %d, %v", count, err)
		}
	})
	t.Run("duplicate open outage", func(t *testing.T) {
		call(t, "POST", outages, strings.Replace(report, "Ward Q", " ward q ", 1), nurse, "other-key", 409)
	})
	t.Run("role scope", func(t *testing.T) {
		board := call(t, "GET", assets, "", reception, "", 200)
		if !strings.Contains(board, "EQ-53") || !strings.Contains(board, "Synthetic interruption") {
			t.Fatal(board)
		}
		call(t, "POST", assets, asset, nurse, "denied-key", 403)
		call(t, "POST", outages, report, reception, "denied-key", 403)
		action(t, reception, "check_passed", 1, 403)
		action(t, nurse, "taken_out_of_service", 1, 403)
		call(t, "POST", resolve, `{"expectedRevision":1,"note":"Fixed"}`, nurse, "", 403)
		for _, role := range []string{"doctor", "housekeeping", "lab_technician", "nurse"} {
			create(t, outages, strings.Replace(report, "Ward Q", role, 1), issue(role), "report-key", 201)
		}
	})
	t.Run("stale revision", func(t *testing.T) {
		action(t, nurse, "check_passed", 2, 409)
		call(t, "POST", resolve, `{"expectedRevision":2,"note":"Fixed"}`, admin, "", 409)
	})
	t.Run("resolution requires note but permits reporter", func(t *testing.T) {
		call(t, "POST", resolve, `{"expectedRevision":1,"note":" "}`, admin, "", 409)
		call(t, "POST", resolve, `{"expectedRevision":1,"note":"Fixed"}`, admin, "", 200)
		create(t, outages, report, nurse, "reopen-key", 201)
	})
	t.Run("independent return check", func(t *testing.T) {
		action(t, nurse, "check_passed", 1, 200)
		action(t, admin, "taken_out_of_service", 2, 200)
		action(t, nurse, "check_passed", 3, 409)
		action(t, admin, "returned_to_service", 3, 200)
		action(t, admin, "check_passed", 4, 409)
		action(t, nurse, "check_failed", 4, 200)
		action(t, admin, "check_passed", 5, 409)
		var state string
		if err := db.QueryRow(ctx, "SELECT state FROM equipment WHERE id=$1", id).Scan(&state); err != nil || state != "needs_check" {
			t.Fatalf("after failure: %s %v", state, err)
		}
		action(t, nurse, "check_passed", 5, 200)
		if err := db.QueryRow(ctx, "SELECT state FROM equipment WHERE id=$1", id).Scan(&state); err != nil || state != "ready" {
			t.Fatalf("after pass: %s %v", state, err)
		}
	})
	t.Run("immutable events", func(t *testing.T) {
		other := create(t, assets, strings.Replace(asset, "EQ-53", "EQ-54", 1), admin, "equipment-other", 201)
		call(t, "POST", fmt.Sprintf("%s/%d/actions", assets, other), `{"action":"check_failed","expectedRevision":1}`, nurse, "", 200)
		for table, record := range map[string]int64{"equipment": other, "utility_outage": outage} {
			column := strings.TrimPrefix(table, "utility_") + "_id"
			for _, q := range []string{"UPDATE " + table + "_events SET note='edited'", "DELETE FROM " + table + "_events"} {
				if _, err := db.Exec(ctx, q+" WHERE "+column+"=$1", record); err == nil {
					t.Fatalf("mutable events: %s", table)
				}
			}
		}
	})
}
