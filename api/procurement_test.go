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

func TestProcurement(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Fatal("DATABASE_URL must point to a disposable test database")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if _, err = db.Exec(ctx, schema); err != nil {
		t.Fatal(err)
	}
	issuer := fmt.Sprintf("https://procurement-%d.invalid", time.Now().UnixNano())
	t.Cleanup(func() {
		tx, err := db.Begin(ctx)
		if err != nil {
			t.Errorf("begin procurement cleanup: %v", err)
			return
		}
		defer tx.Rollback(ctx)
		queries := []string{
			`ALTER TABLE purchase_request_events DISABLE TRIGGER immutable_purchase_request_events`,
			`DELETE FROM purchase_request_events WHERE request_id IN (SELECT id FROM purchase_requests WHERE requester_staff_id IN (SELECT id FROM staff_accounts WHERE issuer=$1))`,
			`ALTER TABLE purchase_request_events ENABLE TRIGGER immutable_purchase_request_events`,
			`DELETE FROM purchase_request_lines WHERE request_id IN (SELECT id FROM purchase_requests WHERE requester_staff_id IN (SELECT id FROM staff_accounts WHERE issuer=$1))`,
			`DELETE FROM purchase_requests WHERE requester_staff_id IN (SELECT id FROM staff_accounts WHERE issuer=$1)`,
			`ALTER TABLE inventory_items DISABLE TRIGGER immutable_inventory_items`,
			`DELETE FROM inventory_items WHERE actor_staff_id IN (SELECT id FROM staff_accounts WHERE issuer=$1)`,
			`ALTER TABLE inventory_items ENABLE TRIGGER immutable_inventory_items`,
			`DELETE FROM staff_reception_audit WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer=$1)`,
			`DELETE FROM staff_sessions WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer=$1)`,
			`DELETE FROM staff_grants WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer=$1)`,
			`DELETE FROM staff_accounts WHERE issuer=$1`,
		}
		for _, query := range queries {
			var args []any
			if strings.Contains(query, "$1") {
				args = append(args, issuer)
			}
			if _, err := tx.Exec(ctx, query, args...); err != nil {
				t.Errorf("procurement cleanup: %v", err)
				return
			}
		}
		if err := tx.Commit(ctx); err != nil {
			t.Errorf("commit procurement cleanup: %v", err)
		}
	})
	_, err = db.Exec(ctx, `INSERT INTO staff_accounts(issuer,subject) VALUES($1,'requester'),($1,'approver'),($1,'viewer'),($1,'outsider')`, issuer)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(ctx, `INSERT INTO staff_grants(staff_id,facility_id,role) SELECT a.id,f.id,CASE a.subject WHEN 'viewer' THEN 'stores_viewer' WHEN 'outsider' THEN 'receptionist' ELSE 'stores_manager' END FROM staff_accounts a CROSS JOIN staff_facility f WHERE a.issuer=$1 AND f.singleton`, issuer)
	if err != nil {
		t.Fatal(err)
	}
	a := app{db: db, staffAccess: true}
	tokens := map[string]string{}
	for _, name := range []string{"requester", "approver", "viewer", "outsider"} {
		tokens[name], err = a.createStaffSession(ctx, issuer, name)
		if err != nil {
			t.Fatal(err)
		}
	}
	var instance string
	if err = db.QueryRow(ctx, `SELECT id::text FROM demo_instance WHERE singleton`).Scan(&instance); err != nil {
		t.Fatal(err)
	}
	var item int64
	err = db.QueryRow(ctx, `INSERT INTO inventory_items(name,form,strength,base_unit,actor_staff_id,instance_id,request_key,facility_id) SELECT 'Synthetic purchase item','tablet','10mg','tablet',a.id,d.id,'item',f.id FROM staff_accounts a CROSS JOIN demo_instance d CROSS JOIN staff_facility f WHERE a.issuer=$1 AND a.subject='requester' AND d.singleton AND f.singleton RETURNING inventory_items.id`, issuer).Scan(&item)
	if err != nil {
		t.Fatal(err)
	}
	call := func(method, path, body, who, key string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Demo-Instance", instance)
		r.Header.Set("Idempotency-Key", key)
		r.Header.Set("X-CSRF-Token", csrfToken(tokens[who]))
		r.AddCookie(staffSessionCookie(tokens[who]))
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s got %d want %d: %s", method, path, w.Code, want, w.Body)
		}
		return w
	}
	body := fmt.Sprintf(`{"supplierName":"Synthetic supplier","lines":[{"itemId":%d,"quantity":5}]}`, item)
	first := call("POST", "/api/procurement/requests", body, "requester", "request-1", 201)
	var p purchaseRequest
	if err = json.Unmarshal(first.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/procurement/requests/%d/", p.ID)
	t.Run("idempotent replay", func(t *testing.T) {
		r := call("POST", "/api/procurement/requests", body, "requester", "request-1", 200)
		if r.Body.String() != first.Body.String() {
			t.Fatal("replay differs")
		}
		call("POST", "/api/procurement/requests", strings.Replace(body, `"quantity":5`, `"quantity":6`, 1), "requester", "request-1", 409)
	})
	t.Run("role scoped", func(t *testing.T) {
		call("GET", "/api/procurement/requests", "", "viewer", "", 200)
		call("GET", "/api/procurement/requests", "", "outsider", "", 403)
		call("POST", path+"approve", `{"expectedRevision":1}`, "viewer", "", 403)
	})
	t.Run("self approval", func(t *testing.T) { call("POST", path+"approve", `{"expectedRevision":1}`, "requester", "", 409) })
	t.Run("stale revision", func(t *testing.T) { call("POST", path+"approve", `{"expectedRevision":2}`, "approver", "", 409) })
	t.Run("invalid transition", func(t *testing.T) { call("POST", path+"order", `{"expectedRevision":1}`, "approver", "", 409) })
	t.Run("rejection reason", func(t *testing.T) { call("POST", path+"reject", `{"expectedRevision":1}`, "approver", "", 400) })
	t.Run("approve and order", func(t *testing.T) {
		call("POST", path+"approve", `{"expectedRevision":1}`, "approver", "", 200)
		call("POST", path+"order", `{"expectedRevision":2}`, "approver", "", 200)
	})
	t.Run("reject with reason", func(t *testing.T) {
		response := call("POST", "/api/procurement/requests", body, "requester", "request-2", 201)
		var rejected purchaseRequest
		if err := json.Unmarshal(response.Body.Bytes(), &rejected); err != nil {
			t.Fatal(err)
		}
		if body := call("POST", fmt.Sprintf("/api/procurement/requests/%d/reject", rejected.ID), `{"expectedRevision":1,"note":"Not needed"}`, "approver", "", 200).Body.String(); !strings.Contains(body, `"rejectionNote":"Not needed"`) {
			t.Fatalf("the requester cannot see why: %s", body)
		}
		var count int
		if err := db.QueryRow(ctx, `SELECT count(*) FROM purchase_request_events WHERE request_id=$1 AND action='rejected' AND note='Not needed'`, rejected.ID).Scan(&count); err != nil || count != 1 {
			t.Fatalf("rejection event: count=%d err=%v", count, err)
		}
	})
	t.Run("audit", func(t *testing.T) {
		var count int
		if err := db.QueryRow(ctx, `SELECT count(*) FROM staff_reception_audit WHERE record_id=$1 AND action IN ('procurement.request.create','procurement.request.approve','procurement.request.order')`, p.ID).Scan(&count); err != nil || count != 3 {
			t.Fatalf("audit count=%d err=%v", count, err)
		}
		if _, err := db.Exec(ctx, schema); err != nil {
			t.Fatalf("schema reapplication: %v", err)
		}
	})

	t.Run("immutable events", func(t *testing.T) {
		if _, err := db.Exec(ctx, `UPDATE purchase_request_events SET note='changed' WHERE request_id=$1`, p.ID); err == nil {
			t.Fatal("event update succeeded")
		}
		if _, err := db.Exec(ctx, `DELETE FROM purchase_request_events WHERE request_id=$1`, p.ID); err == nil {
			t.Fatal("event deletion succeeded")
		}
	})
}
