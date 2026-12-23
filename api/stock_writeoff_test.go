package main

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestStockWriteoff(t *testing.T) {
	ctx, db, exec := stockFixture(t)
	const issuer = "https://stock-safety-fixture.invalid"
	exec(`INSERT INTO staff_accounts(issuer,subject) VALUES($1,'other'),($1,'viewer'),($1,'admin')`, issuer)
	exec(`INSERT INTO staff_grants(staff_id,facility_id,role)
 SELECT a.id,f.id,CASE a.subject WHEN 'viewer' THEN 'stores_viewer' WHEN 'admin' THEN 'facility_admin' ELSE 'stores_manager' END
 FROM staff_accounts a CROSS JOIN staff_facility f WHERE a.issuer=$1 AND a.subject<>'stores'`, issuer)
	a := app{db: db, zone: time.UTC, staffAccess: true}
	session := func(subject string) string {
		token, err := a.createStaffSession(ctx, issuer, subject)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	token, other, viewer, admin := session("stores"), session("other"), session("viewer"), session("admin")
	var instance string
	var receipt int64
	if err := db.QueryRow(ctx, `SELECT instance_id::text,id FROM inventory_receipts WHERE lot='inside'`).Scan(&instance, &receipt); err != nil {
		t.Fatal(err)
	}
	post := func(path, body, tok, key string, want int) string {
		t.Helper()
		req := httptest.NewRequest("POST", path, strings.NewReader(body)).WithContext(ctx)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Demo-Instance", instance)
		req.Header.Set("Idempotency-Key", key)
		req.Header.Set("X-CSRF-Token", csrfToken(tok))
		req.AddCookie(staffSessionCookie(tok))
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s got %d want %d: %s", path, w.Code, want, w.Body.String())
		}
		return w.Body.String()
	}

	const path = "/api/inventory/writeoffs"
	body := fmt.Sprintf(`{"receiptId":%d,"quantity":2,"reason":"recalled","note":"Synthetic recall"}`, receipt)
	post("/api/inventory/quarantine-events", fmt.Sprintf(`{"receiptId":%d,"kind":"recall","note":"fixture"}`, receipt), token, "recall", 201)
	post(path, body, viewer, "denied", 403)
	post(path, strings.Replace(body, "recalled", "unknown", 1), token, "bad", 400)
	post(path, fmt.Sprintf(`{"receiptId":%d,"quantity":4,"reason":"other"}`, receipt), token, "over", 409)
	request := func(tok, key string) string {
		result := post(path, body, tok, key, 201)
		var row struct{ ID int64 }
		if json.Unmarshal([]byte(result), &row) != nil || row.ID == 0 || post(path, body, tok, key, 200) != result {
			t.Fatal("request replay mismatch")
		}
		return fmt.Sprintf("%s/%d/approve", path, row.ID)
	}
	first, second := request(token, "first"), request(admin, "second")
	post(first, "{}", token, "self", 409)
	post(first, "{}", viewer, "viewer", 403)
	result := post(first, "{}", other, "approve", 201)
	if post(first, "{}", other, "approve", 200) != result {
		t.Fatal("approval replay mismatch")
	}
	post(first, "{}", admin, "again", 409)
	post(second, "{}", other, "stale", 409)
	exec(schema)
	var central, physical int64
	if err := db.QueryRow(ctx, `SELECT central,physical FROM inventory_batch_balances WHERE receipt_id=$1`, receipt).Scan(&central, &physical); err != nil || central != 1 || physical != 4 {
		t.Fatalf("central %d, physical %d: %v", central, physical, err)
	}
	req := httptest.NewRequest("GET", path, nil).WithContext(ctx)
	req.AddCookie(staffSessionCookie(other))
	w := httptest.NewRecorder()
	a.routes().ServeHTTP(w, req)
	var pending []struct{ CanApprove bool }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &pending) != nil || len(pending) != 1 || !pending[0].CanApprove {
		t.Fatalf("pending: %d %s", w.Code, w.Body)
	}
	for _, q := range []string{`UPDATE stock_writeoffs SET note='changed'`, `DELETE FROM stock_writeoffs`, `UPDATE stock_writeoff_requests SET reason='other'`} {
		if _, err := db.Exec(ctx, q); err == nil {
			t.Fatalf("allowed %s", q)
		}
	}
	post("/api/inventory/quarantine-events", fmt.Sprintf(`{"receiptId":%d,"kind":"released","note":"fixture"}`, receipt), other, "release", 201)
	post("/api/inventory/dispatches", fmt.Sprintf(`{"receiptId":%d,"destination":"Ward","quantity":2}`, receipt), token, "too-many", 409)
}
