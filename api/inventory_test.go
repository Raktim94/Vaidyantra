package main

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func checkInventory(t *testing.T, ctx context.Context, db *pgxpool.Pool, staff app, reception, instance string) {
	t.Helper()
	const issuer = "https://schedule-fixture.invalid"
	_, err := db.Exec(ctx, `INSERT INTO staff_accounts(issuer,subject) VALUES($1,'stores')`, issuer)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(ctx, `INSERT INTO staff_grants(staff_id,facility_id,role) SELECT a.id,f.id,'stores_manager' FROM staff_accounts a CROSS JOIN staff_facility f WHERE a.issuer=$1 AND a.subject='stores'`, issuer)
	if err != nil {
		t.Fatal(err)
	}
	token, err := staff.createStaffSession(ctx, issuer, "stores")
	if err != nil {
		t.Fatal(err)
	}
	call := func(method, body, tok, key string, want int) string {
		t.Helper()
		req := httptest.NewRequest(method, "/api/inventory/items", strings.NewReader(body)).WithContext(ctx)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Demo-Instance", instance)
		req.Header.Set("Idempotency-Key", key)
		req.Header.Set("X-CSRF-Token", csrfToken(tok))
		req.AddCookie(staffSessionCookie(tok))
		rec := httptest.NewRecorder()
		staff.routes().ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s got %d want %d: %s", method, rec.Code, want, rec.Body)
		}
		return rec.Body.String()
	}
	body := `{"name":"Synthetic item","form":"tablet","strength":"10 mg","baseUnit":"tablet"}`
	call("POST", body, reception, "item-1", 403)
	first := call("POST", body, token, "item-1", 201)
	if replay := call("POST", body, token, "item-1", 200); replay != first {
		t.Fatal("replay changed")
	}
	call("POST", strings.Replace(body, "10 mg", "20 mg", 1), token, "item-1", 409)
	call("GET", "", reception, "", 403)
	if got := call("GET", "", token, "", 200); !strings.Contains(got, "Synthetic item") {
		t.Fatalf("missing item: %s", got)
	}
	var count int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM staff_reception_audit WHERE action='inventory.item.create'`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("audit count %d: %v", count, err)
	}
	if _, err := db.Exec(ctx, schema); err != nil {
		t.Fatalf("schema reapplication after inventory audit: %v", err)
	}
	if _, err := db.Exec(ctx, `UPDATE inventory_items SET name='changed'`); err == nil {
		t.Fatal("catalogue record was mutable")
	}
}
