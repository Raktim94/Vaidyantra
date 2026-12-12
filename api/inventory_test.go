package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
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
	if _, err := db.Exec(ctx, `INSERT INTO staff_accounts(issuer,subject) VALUES($1,'stores-viewer')`, issuer); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO staff_grants(staff_id,facility_id,role) SELECT a.id,f.id,'stores_viewer' FROM staff_accounts a CROSS JOIN staff_facility f WHERE a.issuer=$1 AND a.subject='stores-viewer'`, issuer); err != nil {
		t.Fatal(err)
	}
	viewer, err := staff.createStaffSession(ctx, issuer, "stores-viewer")
	if err != nil {
		t.Fatal(err)
	}
	body := `{"name":"Synthetic item","form":"tablet","strength":"10 mg","baseUnit":"tablet"}`
	call("POST", body, reception, "item-1", 403)
	call("POST", body, viewer, "viewer-item", 403)
	first := call("POST", body, token, "item-1", 201)
	if replay := call("POST", body, token, "item-1", 200); replay != first {
		t.Fatal("replay changed")
	}
	call("POST", strings.Replace(body, "10 mg", "20 mg", 1), token, "item-1", 409)
	call("GET", "", reception, "", 403)
	if got := call("GET", "", viewer, "", 200); !strings.Contains(got, "Synthetic item") {
		t.Fatalf("viewer cannot read catalogue: %s", got)
	}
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
	receiptCall(receipt, viewer, "viewer-receipt", 403)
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
	var rec inventoryReceipt
	if err := json.Unmarshal([]byte(r1), &rec); err != nil {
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
		staff.routes().ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s got %d want %d: %s", path, w.Code, want, w.Body)
		}
		return w.Body.String()
	}
	for _, path := range []string{"/api/inventory/approvals", "/api/inventory/inspections", "/api/inventory/dispatches", "/api/inventory/transfer-receipts", "/api/inventory/discrepancy-events"} {
		post(path, `{}`, viewer, "viewer-denied", 403)
	}
	approve := fmt.Sprintf(`{"itemId":%d}`, item.ID)
	post("/api/inventory/approvals", approve, reception, "approval", 403)
	inspect := fmt.Sprintf(`{"receiptId":%d,"accepted":12,"quarantined":0,"rejected":0,"note":"checked"}`, rec.ID)
	post("/api/inventory/inspections", inspect, token, "inspect", 409)
	approval := post("/api/inventory/approvals", approve, token, "approval", 201)
	if post("/api/inventory/approvals", approve, token, "approval", 200) != approval {
		t.Fatal("approval replay changed")
	}
	if body := post("/api/inventory/approvals", approve, token, "approval-again", 409); !strings.Contains(body, "already approved") {
		t.Fatalf("approval conflict: %s", body)
	}
	post("/api/inventory/inspections", inspect, token, "inspect", 409) // Damaged receipts cannot be accepted.
	inspect = fmt.Sprintf(`{"receiptId":%d,"accepted":0,"quarantined":10,"rejected":2,"note":"damaged"}`, rec.ID)
	post("/api/inventory/inspections", strings.Replace(inspect, `"rejected":2`, `"rejected":1`, 1), token, "inspect", 400)
	result := post("/api/inventory/inspections", inspect, token, "inspect", 201)
	if post("/api/inventory/inspections", inspect, token, "inspect", 200) != result {
		t.Fatal("inspection replay changed")
	}
	if body := post("/api/inventory/inspections", inspect, token, "inspect-again", 409); !strings.Contains(body, "already been inspected") {
		t.Fatalf("inspection conflict: %s", body)
	}
	intact := strings.Replace(strings.Replace(receipt, `"L-1"`, `"L-2"`, 1), `"damaged"`, `"intact"`, 1)
	var second inventoryReceipt
	if err := json.Unmarshal([]byte(receiptCall(intact, token, "receipt-intact", 201)), &second); err != nil {
		t.Fatal(err)
	}
	accepted := fmt.Sprintf(`{"receiptId":%d,"accepted":12,"quarantined":0,"rejected":0,"note":"inspected intact"}`, second.ID)
	post("/api/inventory/inspections", accepted, token, "inspect-intact", 201)
	expired := strings.Replace(strings.Replace(intact, `"L-2"`, `"L-3"`, 1), `"2030-01-01"`, `"2000-01-01"`, 1)
	var third inventoryReceipt
	if err := json.Unmarshal([]byte(receiptCall(expired, token, "receipt-expired", 201)), &third); err != nil {
		t.Fatal(err)
	}
	post("/api/inventory/inspections", fmt.Sprintf(`{"receiptId":%d,"accepted":12,"quarantined":0,"rejected":0,"note":"expired"}`, third.ID), token, "inspect-expired", 409)
	// Concurrent dispatches cannot both spend the same accepted units.
	dispatchBody := fmt.Sprintf(`{"receiptId":%d,"destination":"Ward A","quantity":8}`, second.ID)
	statuses := make(chan int, 2)
	for _, key := range []string{"dispatch-a", "dispatch-b"} {
		go func(key string) {
			req := httptest.NewRequest("POST", "/api/inventory/dispatches", strings.NewReader(dispatchBody)).WithContext(ctx)
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Demo-Instance", instance)
			req.Header.Set("Idempotency-Key", key)
			req.Header.Set("X-CSRF-Token", csrfToken(token))
			req.AddCookie(staffSessionCookie(token))
			w := httptest.NewRecorder()
			staff.routes().ServeHTTP(w, req)
			statuses <- w.Code
		}(key)
	}
	a, b := <-statuses, <-statuses
	if !((a == 201 && b == 409) || (a == 409 && b == 201)) {
		t.Fatalf("concurrent dispatch statuses %d %d", a, b)
	}
	var dispatchID int64
	if err := db.QueryRow(ctx, `SELECT id FROM inventory_dispatches WHERE receipt_id=$1`, second.ID).Scan(&dispatchID); err != nil {
		t.Fatal(err)
	}
	transitReq := httptest.NewRequest("GET", "/api/inventory/stock", nil).WithContext(ctx)
	transitReq.AddCookie(staffSessionCookie(token))
	transitResponse := httptest.NewRecorder()
	staff.routes().ServeHTTP(transitResponse, transitReq)
	if transitResponse.Code != 200 || !strings.Contains(transitResponse.Body.String(), `"location":"in transit","quantity":8`) || !strings.Contains(transitResponse.Body.String(), `"location":"central","quantity":4`) {
		t.Fatalf("unexpected in-transit stock: %d %s", transitResponse.Code, transitResponse.Body)
	}
	transfer := fmt.Sprintf(`{"dispatchId":%d,"quantity":5}`, dispatchID)
	post("/api/inventory/transfer-receipts", transfer, reception, "transfer", 403)
	received := post("/api/inventory/transfer-receipts", transfer, token, "transfer", 201)
	if post("/api/inventory/transfer-receipts", transfer, token, "transfer", 200) != received {
		t.Fatal("transfer replay changed")
	}
	if body := post("/api/inventory/transfer-receipts", transfer, token, "transfer-again", 409); !strings.Contains(body, "already been received") {
		t.Fatalf("transfer conflict: %s", body)
	}
	var missing int64
	if err := db.QueryRow(ctx, `SELECT missing_quantity FROM inventory_discrepancies`).Scan(&missing); err != nil || missing != 3 {
		t.Fatalf("missing quantity %d: %v", missing, err)
	}
	var discrepancyID int64
	if err := db.QueryRow(ctx, `SELECT id FROM inventory_discrepancies`).Scan(&discrepancyID); err != nil {
		t.Fatal(err)
	}
	claim := fmt.Sprintf(`{"discrepancyId":%d,"action":"claim","note":"investigating"}`, discrepancyID)
	resolve := fmt.Sprintf(`{"discrepancyId":%d,"action":"resolve","note":"documented loss"}`, discrepancyID)
	post("/api/inventory/discrepancy-events", claim, reception, "claim", 403)
	post("/api/inventory/discrepancy-events", resolve, token, "resolve", 409)
	claimed := post("/api/inventory/discrepancy-events", claim, token, "claim", 201)
	if post("/api/inventory/discrepancy-events", claim, token, "claim", 200) != claimed {
		t.Fatal("claim replay changed")
	}
	post("/api/inventory/discrepancy-events", claim, token, "claim-again", 409)
	_, err = db.Exec(ctx, `INSERT INTO staff_accounts(issuer,subject) VALUES($1,'other-stores')`, issuer)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(ctx, `INSERT INTO staff_grants(staff_id,facility_id,role) SELECT a.id,f.id,'stores_manager' FROM staff_accounts a CROSS JOIN staff_facility f WHERE a.issuer=$1 AND a.subject='other-stores'`, issuer)
	if err != nil {
		t.Fatal(err)
	}
	other, err := staff.createStaffSession(ctx, issuer, "other-stores")
	if err != nil {
		t.Fatal(err)
	}
	post("/api/inventory/discrepancy-events", resolve, other, "other-resolve", 409)
	reclaim := fmt.Sprintf(`{"discrepancyId":%d,"action":"reclaim","note":"taking over"}`, discrepancyID)
	post("/api/inventory/discrepancy-events", reclaim, other, "reclaim", 409)
	if _, err := db.Exec(ctx, `UPDATE staff_accounts SET enabled=false WHERE issuer=$1 AND subject='stores'`, issuer); err != nil {
		t.Fatal(err)
	}
	reclaimed := post("/api/inventory/discrepancy-events", reclaim, other, "reclaim", 201)
	if post("/api/inventory/discrepancy-events", reclaim, other, "reclaim", 200) != reclaimed {
		t.Fatal("reclaim replay changed")
	}
	resolved := post("/api/inventory/discrepancy-events", resolve, other, "resolve", 201)
	if post("/api/inventory/discrepancy-events", resolve, other, "resolve", 200) != resolved {
		t.Fatal("resolution replay changed")
	}
	if _, err := db.Exec(ctx, `UPDATE inventory_discrepancy_events SET note='changed'`); err == nil {
		t.Fatal("follow-up was mutable")
	}
	list := httptest.NewRequest("GET", "/api/inventory/discrepancies", nil).WithContext(ctx)
	list.AddCookie(staffSessionCookie(other))
	lw := httptest.NewRecorder()
	staff.routes().ServeHTTP(lw, list)
	if lw.Code != 200 || !strings.Contains(lw.Body.String(), `"resolutionNote":"documented loss"`) {
		t.Fatalf("follow-up list: %d %s", lw.Code, lw.Body)
	}
	req := httptest.NewRequest("GET", "/api/inventory/stock", nil).WithContext(ctx)
	req.AddCookie(staffSessionCookie(other))
	w := httptest.NewRecorder()
	staff.routes().ServeHTTP(w, req)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"location":"central","quantity":4`) || !strings.Contains(w.Body.String(), `"location":"ward: Ward A","quantity":5`) || strings.Contains(w.Body.String(), `"location":"in transit"`) {
		t.Fatalf("unexpected stock: %d %s", w.Code, w.Body)
	}
	// A report must be able to traverse more than one page without losing rows.
	_, err = db.Exec(ctx, `INSERT INTO inventory_receipts(item_id,supplier,delivery_ref,lot,expiry,quantity,condition,actor_staff_id,instance_id,request_key)
	 SELECT $1,'Pagination supplier','page-'||n,'lot-'||n,'2030-01-01',1,'intact',a.id,$2::text::uuid,'page-'||n
	 FROM generate_series(1,501) n JOIN staff_accounts a ON a.issuer=$3 AND a.subject='stores'`, item.ID, instance, issuer)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(ctx, `INSERT INTO inventory_inspections(receipt_id,accepted,quarantined,rejected,note,actor_staff_id,instance_id,request_key)
	 SELECT id,1,0,0,'pagination fixture',actor_staff_id,instance_id,'inspect-page-'||id FROM inventory_receipts WHERE supplier='Pagination supplier' AND instance_id=$1::text::uuid`, instance)
	if err != nil {
		t.Fatal(err)
	}
	getPage := func(path string) struct {
		Lines   []inventoryStockLine `json:"lines"`
		HasMore bool                 `json:"hasMore"`
	} {
		t.Helper()
		request := httptest.NewRequest("GET", path, nil).WithContext(ctx)
		request.AddCookie(staffSessionCookie(other))
		response := httptest.NewRecorder()
		staff.routes().ServeHTTP(response, request)
		if response.Code != 200 {
			t.Fatalf("stock page: %d %s", response.Code, response.Body)
		}
		var page struct {
			Lines   []inventoryStockLine `json:"lines"`
			HasMore bool                 `json:"hasMore"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &page); err != nil {
			t.Fatal(err)
		}
		return page
	}
	page1 := getPage("/api/inventory/stock")
	if len(page1.Lines) != 500 || !page1.HasMore {
		t.Fatalf("first stock page: %d, more=%v", len(page1.Lines), page1.HasMore)
	}
	last := page1.Lines[len(page1.Lines)-1]
	page2 := getPage(fmt.Sprintf("/api/inventory/stock?afterReceiptId=%d&afterLocation=%s", last.ReceiptID, url.QueryEscape(last.Location)))
	if len(page2.Lines) != 3 || page2.HasMore || page2.Lines[0].ReceiptID <= last.ReceiptID {
		t.Fatalf("second stock page: %+v", page2)
	}
	if _, err := db.Exec(ctx, `UPDATE inventory_inspections SET accepted=12`); err == nil {
		t.Fatal("inspection was mutable")
	}
	var count int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM staff_reception_audit WHERE action='inventory.item.create'`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("audit count %d: %v", count, err)
	}
	// Directly exercise the query boundary with a different facility scope;
	// normal session issuance still forbids a second facility.
	for name, handler := range map[string]func(http.ResponseWriter, *http.Request){
		"items": staff.listInventoryItems, "receipts": staff.listInventoryReceipts, "worklist": staff.listInventoryWorklist, "stock": staff.listInventoryStock, "transfers": staff.listInventoryTransfers, "discrepancies": staff.listInventoryDiscrepancies,
	} {
		req := httptest.NewRequest("GET", "/", nil).WithContext(context.WithValue(ctx, staffPrincipalKey{}, staffPrincipal{FacilityID: "00000000-0000-0000-0000-000000000001"}))
		rec := httptest.NewRecorder()
		handler(rec, req)
		expected := "[]"
		if name == "stock" {
			expected = `{"lines":[],"hasMore":false}`
		}
		if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != expected {
			t.Fatalf("%s leaked records across facility: %d %s", name, rec.Code, rec.Body)
		}
	}
	if _, err := db.Exec(ctx, schema); err != nil {
		t.Fatalf("schema reapplication after inventory audit: %v", err)
	}
	// Recreate the pre-ownership shape in a rolled-back transaction to verify
	// that upgrading populated immutable tables preserves IDs and history.
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `ALTER TABLE inventory_items DROP COLUMN facility_id CASCADE;
		ALTER TABLE inventory_receipts DROP COLUMN facility_id CASCADE;
		ALTER TABLE inventory_movements DROP COLUMN facility_id CASCADE;
		ALTER TABLE inventory_item_approvals DROP COLUMN facility_id CASCADE;
		ALTER TABLE inventory_inspections DROP COLUMN facility_id CASCADE;
		ALTER TABLE inventory_dispatches DROP COLUMN facility_id CASCADE;
		ALTER TABLE inventory_transfer_receipts DROP COLUMN facility_id CASCADE;
		ALTER TABLE inventory_discrepancies DROP COLUMN facility_id CASCADE;
		ALTER TABLE inventory_discrepancy_events DROP COLUMN facility_id CASCADE`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, schema); err != nil {
		t.Fatalf("inventory ownership upgrade: %v", err)
	}
	var owned bool
	if err := tx.QueryRow(ctx, `SELECT facility_id=(SELECT id FROM staff_facility WHERE singleton) FROM inventory_items WHERE id=$1`, item.ID).Scan(&owned); err != nil || !owned {
		t.Fatalf("upgraded ownership: %v, %v", owned, err)
	}
	// Temporarily lift only the singleton guard in this disposable transaction;
	// the composite foreign key must still reject a mismatched child.
	if _, err := tx.Exec(ctx, `ALTER TABLE staff_facility DROP CONSTRAINT staff_facility_singleton_check;
		INSERT INTO staff_facility(singleton) VALUES(false)`); err != nil {
		t.Fatal(err)
	}
	// The same actor and request key may be used in a different facility.
	if _, err := tx.Exec(ctx, `INSERT INTO inventory_items(name,form,strength,base_unit,actor_staff_id,instance_id,request_key,facility_id)
		SELECT i.name,i.form,i.strength,i.base_unit,i.actor_staff_id,i.instance_id,i.request_key,f.id
		FROM inventory_items i CROSS JOIN staff_facility f WHERE i.id=$1 AND NOT f.singleton`, item.ID); err != nil {
		t.Fatalf("facility-specific request key: %v", err)
	}
	if _, err := tx.Exec(ctx, `SAVEPOINT duplicate_key`); err != nil {
		t.Fatal(err)
	}
	_, err = tx.Exec(ctx, `INSERT INTO inventory_items(name,form,strength,base_unit,actor_staff_id,instance_id,request_key,facility_id)
		SELECT name,form,strength,base_unit,actor_staff_id,instance_id,request_key,facility_id FROM inventory_items WHERE id=$1`, item.ID)
	var duplicateErr *pgconn.PgError
	if !errors.As(err, &duplicateErr) || duplicateErr.ConstraintName != "inventory_items_facility_request_key" {
		t.Fatalf("same-facility duplicate: %v", err)
	}
	if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT duplicate_key`); err != nil {
		t.Fatal(err)
	}
	_, err = tx.Exec(ctx, `INSERT INTO inventory_receipts(item_id,supplier,delivery_ref,lot,expiry,quantity,condition,actor_staff_id,instance_id,request_key,facility_id)
		SELECT i.id,'supplier','cross-facility','lot','2030-01-01',1,'intact',i.actor_staff_id,i.instance_id,'cross-facility',f.id FROM inventory_items i CROSS JOIN staff_facility f WHERE i.id=$1 AND NOT f.singleton`, item.ID)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.ConstraintName != "inventory_receipts_facility_parent_fk" {
		t.Fatalf("cross-facility receipt: %v", err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `UPDATE inventory_items SET name='changed'`); err == nil {
		t.Fatal("catalogue record was mutable")
	}
}
