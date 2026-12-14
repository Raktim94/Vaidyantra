package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPharmacyCatalogueAccess(t *testing.T) {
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
	const issuer = "https://pharmacy-catalogue.invalid"
	defer func() {
		exec(`ALTER TABLE inventory_item_approvals DISABLE TRIGGER immutable_inventory_item_approvals`)
		exec(`DELETE FROM inventory_item_approvals WHERE item_id IN (SELECT id FROM inventory_items WHERE name LIKE 'Pharmacy Test %')`)
		exec(`ALTER TABLE inventory_item_approvals ENABLE TRIGGER immutable_inventory_item_approvals`)
		exec(`ALTER TABLE inventory_items DISABLE TRIGGER immutable_inventory_items`)
		exec(`DELETE FROM inventory_items WHERE name LIKE 'Pharmacy Test %'`)
		exec(`ALTER TABLE inventory_items ENABLE TRIGGER immutable_inventory_items`)
		exec(`DELETE FROM staff_grants WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer=$1)`, issuer)
		exec(`DELETE FROM staff_accounts WHERE issuer=$1`, issuer)
	}()
	exec(`INSERT INTO staff_accounts(issuer,subject) VALUES ($1,'pharmacist'),($1,'reception')`, issuer)
	exec(`INSERT INTO staff_grants(staff_id,facility_id,role) SELECT a.id,f.id,CASE a.subject WHEN 'pharmacist' THEN 'pharmacist' ELSE 'receptionist' END FROM staff_accounts a CROSS JOIN staff_facility f WHERE a.issuer=$1`, issuer)
	exec(`INSERT INTO inventory_items(name,form,strength,base_unit,actor_staff_id,instance_id,request_key) SELECT 'Pharmacy Test Approved','tablet','10 mg','tablet',a.id,i.id,'pharmacy-approved' FROM staff_accounts a CROSS JOIN demo_instance i WHERE a.issuer=$1 AND a.subject='pharmacist'`, issuer)
	exec(`INSERT INTO inventory_items(name,form,strength,base_unit,actor_staff_id,instance_id,request_key) SELECT 'Pharmacy Test Pending','tablet','5 mg','tablet',a.id,i.id,'pharmacy-pending' FROM staff_accounts a CROSS JOIN demo_instance i WHERE a.issuer=$1 AND a.subject='pharmacist'`, issuer)
	exec(`INSERT INTO inventory_item_approvals(item_id,actor_staff_id,instance_id,request_key) SELECT i.id,i.actor_staff_id,i.instance_id,'pharmacy-approval' FROM inventory_items i WHERE i.name='Pharmacy Test Approved'`)
	a := app{db: db, zone: time.UTC, staffAccess: true}
	handler := demoBoundary(a.routes())
	issue := func(subject string) string {
		t.Helper()
		token, err := a.createStaffSession(ctx, issuer, subject)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	pharmacist, reception := issue("pharmacist"), issue("reception")
	call := func(path, token string, want int) string {
		t.Helper()
		r := httptest.NewRequest("GET", "http://localhost:8080"+path, nil).WithContext(ctx)
		if token != "" {
			r.AddCookie(staffSessionCookie(token))
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s got %d want %d: %s", path, w.Code, want, w.Body.String())
		}
		return w.Body.String()
	}
	call("/api/pharmacy/catalogue", "", http.StatusUnauthorized)
	call("/api/pharmacy/catalogue", reception, http.StatusForbidden)
	body := call("/api/pharmacy/catalogue?query=Pharmacy%20Test", pharmacist, http.StatusOK)
	if !strings.Contains(body, "Pharmacy Test Approved") || strings.Contains(body, "Pharmacy Test Pending") {
		t.Fatalf("catalogue: %s", body)
	}
	for _, query := range []string{"TABLET", "10%20MG"} {
		body = call("/api/pharmacy/catalogue?query="+query, pharmacist, http.StatusOK)
		if !strings.Contains(body, "Pharmacy Test Approved") || strings.Contains(body, "Pharmacy Test Pending") {
			t.Fatalf("catalogue query %q: %s", query, body)
		}
	}
	body = call("/api/pharmacy/catalogue?query=%25", pharmacist, http.StatusOK)
	if strings.Contains(body, "Pharmacy Test Approved") {
		t.Fatalf("percent should be literal: %s", body)
	}
	call("/api/inventory/items", pharmacist, http.StatusForbidden)
	anonymous := demoBoundary((app{db: db, zone: time.UTC}).routes())
	request := httptest.NewRequest("GET", "http://localhost:8080/api/pharmacy/catalogue", nil)
	response := httptest.NewRecorder()
	anonymous.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("anonymous pharmacy status %d", response.Code)
	}
	exec(schema)
}
