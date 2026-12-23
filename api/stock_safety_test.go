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

func stockFixture(t *testing.T) (context.Context, *pgxpool.Pool, func(string, ...any)) {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Fatal("DATABASE_URL must point to a disposable PostgreSQL database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	admin, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	namespace := fmt.Sprintf("stock_safety_test_%d", time.Now().UnixNano())
	if _, err = admin.Exec(ctx, `CREATE SCHEMA `+namespace); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), `DROP SCHEMA `+namespace+` CASCADE`); err != nil {
			t.Errorf("cleanup schema: %v", err)
		}
	})
	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = namespace
	db, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(schema)
	const issuer = "https://stock-safety-fixture.invalid"
	exec(`INSERT INTO staff_accounts(issuer,subject) VALUES($1,'stores')`, issuer)
	exec(`INSERT INTO staff_grants(staff_id,facility_id,role) SELECT a.id,f.id,'stores_manager' FROM staff_accounts a CROSS JOIN staff_facility f WHERE a.issuer=$1`, issuer)
	exec(`INSERT INTO inventory_items(name,form,strength,base_unit,actor_staff_id,instance_id,request_key) SELECT 'Synthetic gauze','pad','standard','pad',a.id,d.id,'item' FROM staff_accounts a CROSS JOIN demo_instance d WHERE a.issuer=$1`, issuer)
	exec(`INSERT INTO inventory_receipts(item_id,supplier,delivery_ref,lot,expiry,quantity,condition,actor_staff_id,instance_id,request_key)
 SELECT i.id,'Synthetic supplier',v.lot,v.lot,(clock_timestamp() AT TIME ZONE 'Asia/Kolkata')::date+v.days,10,'intact',i.actor_staff_id,i.instance_id,v.lot FROM inventory_items i CROSS JOIN (VALUES ('inside',5),('boundary',10),('outside',11),('expired',-1)) v(lot,days) WHERE i.name='Synthetic gauze'`)
	exec(`INSERT INTO inventory_item_approvals(item_id,actor_staff_id,instance_id,request_key) SELECT id,actor_staff_id,instance_id,'approval' FROM inventory_items`)
	exec(`INSERT INTO inventory_inspections(receipt_id,accepted,quarantined,rejected,note,actor_staff_id,instance_id,request_key) SELECT id,8,0,2,'fixture',actor_staff_id,instance_id,'inspection-'||lot FROM inventory_receipts WHERE lot='inside'`)
	exec(`INSERT INTO inventory_dispatches(receipt_id,destination,quantity,actor_staff_id,instance_id,request_key) SELECT id,'Synthetic ward',5,actor_staff_id,instance_id,'dispatch' FROM inventory_receipts WHERE lot='inside'`)
	exec(`INSERT INTO inventory_transfer_receipts(dispatch_id,quantity,actor_staff_id,instance_id,request_key) SELECT id,3,actor_staff_id,instance_id,'transfer' FROM inventory_dispatches`)
	return ctx, db, exec
}

func TestStockSafetyExpiryBalances(t *testing.T) {
	ctx, db, exec := stockFixture(t)
	const issuer = "https://stock-safety-fixture.invalid"
	a := app{db: db, zone: time.UTC, staffAccess: true}
	token, err := a.createStaffSession(ctx, issuer, "stores")
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("GET", "http://localhost:8080/api/inventory/expiring?days=10", nil).WithContext(ctx)
	req.AddCookie(staffSessionCookie(token))
	w := httptest.NewRecorder()
	demoBoundary(a.routes()).ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	var batches []expiringInventory
	if err := json.Unmarshal(w.Body.Bytes(), &batches); err != nil {
		t.Fatal(err)
	}
	if len(batches) != 2 || batches[0].Lot != "inside" || batches[0].Quantity != 6 || batches[1].Lot != "boundary" || batches[1].Quantity != 10 {
		t.Fatalf("unexpected batches: %+v", batches)
	}

	stockReq := httptest.NewRequest("GET", "http://localhost:8080/api/inventory/stock", nil).WithContext(ctx)
	stockReq.AddCookie(staffSessionCookie(token))
	stockResponse := httptest.NewRecorder()
	demoBoundary(a.routes()).ServeHTTP(stockResponse, stockReq)
	if stockResponse.Code != 200 {
		t.Fatalf("stock status %d: %s", stockResponse.Code, stockResponse.Body.String())
	}
	var stock struct {
		Lines []inventoryStockLine `json:"lines"`
	}
	if err := json.Unmarshal(stockResponse.Body.Bytes(), &stock); err != nil {
		t.Fatal(err)
	}
	var total int64
	for _, line := range stock.Lines {
		if line.ReceiptID == batches[0].ReceiptID {
			total += line.Quantity
		}
	}
	if total != batches[0].Quantity {
		t.Fatalf("expiry quantity %d differs from central and ward balance %d", batches[0].Quantity, total)
	}
	var instance string
	if err := db.QueryRow(ctx, `SELECT id::text FROM demo_instance`).Scan(&instance); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO staff_accounts(issuer,subject) VALUES($1,'other')`, issuer)
	exec(`INSERT INTO staff_grants(staff_id,facility_id,role) SELECT a.id,f.id,'stores_manager' FROM staff_accounts a CROSS JOIN staff_facility f WHERE a.issuer=$1 AND a.subject='other'`, issuer)
	other, err := a.createStaffSession(ctx, issuer, "other")
	if err != nil {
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
	receipt := batches[0].ReceiptID
	quarantine := fmt.Sprintf(`{"receiptId":%d,"kind":"recall","note":"fixture"}`, receipt)
	path := "/api/inventory/quarantine-events"
	result := post(path, quarantine, token, "recall", 201)
	if post(path, quarantine, token, "recall", 200) != result {
		t.Fatal("replay differs")
	}
	post(path, fmt.Sprintf(`{"receiptId":%d,"kind":"cold_chain_exception","note":"other"}`, receipt), token, "recall", 409)
	dispatch := fmt.Sprintf(`{"receiptId":%d,"destination":"Ward","quantity":1}`, receipt)
	post("/api/inventory/dispatches", dispatch, token, "blocked", 409)
	req = httptest.NewRequest("GET", "http://localhost:8080/api/inventory/expiring?days=10", nil).WithContext(ctx)
	req.AddCookie(staffSessionCookie(token))
	w = httptest.NewRecorder()
	a.routes().ServeHTTP(w, req)
	if err := json.Unmarshal(w.Body.Bytes(), &batches); err != nil || !batches[0].Quarantined {
		t.Fatalf("quarantine not visible: %s %v", w.Body, err)
	}
	// The dispatch list reads stock, so the hold has to be visible there too.
	req = httptest.NewRequest("GET", "http://localhost:8080/api/inventory/stock", nil).WithContext(ctx)
	req.AddCookie(staffSessionCookie(token))
	w = httptest.NewRecorder()
	a.routes().ServeHTTP(w, req)
	if err := json.Unmarshal(w.Body.Bytes(), &stock); err != nil {
		t.Fatal(err)
	}
	for _, line := range stock.Lines {
		if line.ReceiptID == receipt && !line.Quarantined {
			t.Fatalf("held lot not marked in stock: %+v", line)
		}
	}
	release := fmt.Sprintf(`{"receiptId":%d,"kind":"released","note":"reviewed"}`, receipt)
	post(path, release, token, "same-actor", 409)
	post(path, release, other, "release", 201)
	post("/api/inventory/dispatches", dispatch, token, "after-release", 201)
	post(path, fmt.Sprintf(`{"receiptId":%d,"kind":"cold_chain_exception","note":"temperature"}`, receipt), other, "cold-chain", 201)
	post("/api/inventory/dispatches", dispatch, token, "cold-blocked", 409)
	exec(schema) // Restarting must preserve the widened audit constraint.
	post(path, release, token, "cold-release", 201)
	if _, err := db.Exec(ctx, `UPDATE batch_quarantine_events SET note='changed'`); err == nil {
		t.Fatal("quarantine events must be immutable")
	}
	var audit int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM staff_reception_audit WHERE action IN ('inventory.quarantine.recall','inventory.quarantine.released')`).Scan(&audit); err != nil || audit != 3 {
		t.Fatalf("audit %d: %v", audit, err)
	}

}
