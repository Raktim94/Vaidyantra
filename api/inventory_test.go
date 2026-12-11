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
	var item inventoryItem
	if err := json.Unmarshal([]byte(first), &item); err != nil {
		t.Fatal(err)
	}
	receipt := fmt.Sprintf(`{"itemId":%d,"supplier":"Synthetic supplier","deliveryRef":"D-1","lot":"L-1","expiry":"2030-01-01","quantity":12,"condition":"damaged"}`, item.ID)
	receiptCall := func(body, tok, key string, want int) string {
		t.Helper()
		req := httptest.NewRequest("POST", "/api/inventory/receipts", strings.NewReader(body)).WithContext(ctx)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Demo-Instance", instance)
		req.Header.Set("Idempotency-Key", key)
		req.Header.Set("X-CSRF-Token", csrfToken(tok))
		req.AddCookie(staffSessionCookie(tok))
		rec := httptest.NewRecorder()
		staff.routes().ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("receipt got %d want %d: %s", rec.Code, want, rec.Body)
		}
		return rec.Body.String()
	}
	receiptCall(receipt, reception, "receipt-1", 403)
	r1 := receiptCall(receipt, token, "receipt-1", 201)
	if receiptCall(receipt, token, "receipt-1", 200) != r1 {
		t.Fatal("receipt replay changed")
	}
	receiptCall(strings.Replace(receipt, `"quantity":12`, `"quantity":13`, 1), token, "receipt-1", 409)
	receiptCall(receipt, token, "receipt-2", 409)
	var movements, quantity int
	if err := db.QueryRow(ctx, `SELECT count(*),coalesce(sum(quantity),0) FROM inventory_movements WHERE bucket='inspection'`).Scan(&movements, &quantity); err != nil || movements != 1 || quantity != 12 {
		t.Fatalf("inspection ledger %d %d: %v", movements, quantity, err)
	}
	if _, err := db.Exec(ctx, `UPDATE inventory_movements SET quantity=13`); err == nil {
		t.Fatal("movement was mutable")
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
