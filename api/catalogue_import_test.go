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

// Catalogue import: a dry run writes nothing, a real import keeps only valid rows,
// replays are idempotent, and the batch history cannot be edited.
func TestCatalogueImportRules(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("requires a fresh disposable PostgreSQL database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	const issuer = "https://catalogue-import-fixture.invalid"
	if _, err := db.Exec(ctx, schema); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO staff_accounts (issuer, subject) VALUES ($1, 'import-stores'), ($1, 'import-reception')`, issuer); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO staff_grants (staff_id, facility_id, role)
		SELECT a.id, f.id, CASE a.subject WHEN 'import-stores' THEN 'stores_manager' ELSE 'reception_viewer' END
		FROM staff_accounts a CROSS JOIN staff_facility f WHERE a.issuer = $1`, issuer); err != nil {
		t.Fatal(err)
	}
	var instance string
	if err := db.QueryRow(ctx, `SELECT id::text FROM demo_instance WHERE singleton`).Scan(&instance); err != nil {
		t.Fatal(err)
	}
	a := app{db: db, zone: time.UTC, staffAccess: true}
	handler := demoBoundary(a.routes())
	token := func(subject string) string {
		tok, err := a.createStaffSession(ctx, issuer, subject)
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	stores, reception := token("import-stores"), token("import-reception")
	call := func(method, path, body, tok, key string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, "http://localhost:8080"+path, strings.NewReader(body)).WithContext(ctx)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Demo-Instance", instance)
		r.Header.Set("Idempotency-Key", key)
		r.AddCookie(staffSessionCookie(tok))
		r.Header.Set("X-CSRF-Token", csrfToken(tok))
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, w.Code, want, w.Body.String())
		}
		return w.Body.String()
	}
	body := func(profile, file string, dry bool) string {
		b, err := json.Marshal(map[string]any{"profile": profile, "csv": file, "dryRun": dry})
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	const file = "name,form,strength,base_unit\n" +
		"Fixture Import Saline 9961,solution,0.9%,ml\n" +
		"Fixture Import Gauze 9961,pad,10x10,bolt\n" +
		"fixture import saline 9961,solution,0.9%,ml\n"
	countItems := func() int {
		var n int
		if err := db.QueryRow(ctx, `SELECT count(*) FROM inventory_items WHERE name LIKE 'Fixture Import %'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	call("POST", "/api/inventory/catalogue-imports", body(catalogueImportProfile, file, false), reception, "import-denied", http.StatusForbidden)
	call("POST", "/api/inventory/catalogue-imports", body("tally-xml-v9", file, false), stores, "import-profile", http.StatusBadRequest)
	call("POST", "/api/inventory/catalogue-imports", body(catalogueImportProfile, "name,form\nx,y\n", false), stores, "import-header", http.StatusBadRequest)
	// A header with nothing under it used to return results:null, which crashed the page.
	call("POST", "/api/inventory/catalogue-imports", body(catalogueImportProfile, "name,form,strength,base_unit\n", true), stores, "import-empty", http.StatusBadRequest)

	var dry catalogueReport
	if err := json.Unmarshal([]byte(call("POST", "/api/inventory/catalogue-imports", body(catalogueImportProfile, file, true), stores, "import-dry-1", http.StatusOK)), &dry); err != nil {
		t.Fatal(err)
	}
	if !dry.DryRun || dry.BatchID != 0 || dry.Accepted != 1 || dry.Rejected != 2 || countItems() != 0 {
		t.Fatalf("dry run must report without writing: %+v items=%d", dry, countItems())
	}

	var imported catalogueReport
	if err := json.Unmarshal([]byte(call("POST", "/api/inventory/catalogue-imports", body(catalogueImportProfile, file, false), stores, "import-real-1", http.StatusCreated)), &imported); err != nil {
		t.Fatal(err)
	}
	if imported.BatchID == 0 || imported.Accepted != 1 || imported.Rejected != 2 || countItems() != 1 {
		t.Fatalf("import keeps only valid rows: %+v items=%d", imported, countItems())
	}
	if !strings.Contains(imported.Results[1].Reason, "Unknown unit") || !strings.Contains(imported.Results[2].Reason, "Duplicate of line 2") {
		t.Fatalf("rejection reasons: %+v", imported.Results)
	}

	// A replay with the same key and file returns the same batch and writes nothing new.
	var replay catalogueReport
	if err := json.Unmarshal([]byte(call("POST", "/api/inventory/catalogue-imports", body(catalogueImportProfile, file, false), stores, "import-real-1", http.StatusOK)), &replay); err != nil {
		t.Fatal(err)
	}
	if replay.BatchID != imported.BatchID || countItems() != 1 {
		t.Fatalf("replay: %+v items=%d", replay, countItems())
	}
	call("POST", "/api/inventory/catalogue-imports", body(catalogueImportProfile, file+"Fixture Import Other 9961,tablet,5 mg,tablet\n", false), stores, "import-real-1", http.StatusConflict)

	// Re-importing an item already in the catalogue is rejected, not duplicated.
	var again catalogueReport
	if err := json.Unmarshal([]byte(call("POST", "/api/inventory/catalogue-imports", body(catalogueImportProfile, file, false), stores, "import-real-2", http.StatusCreated)), &again); err != nil {
		t.Fatal(err)
	}
	if again.Accepted != 0 || countItems() != 1 || !strings.Contains(again.Results[0].Reason, "already in the catalogue") {
		t.Fatalf("second import: %+v items=%d", again, countItems())
	}

	if !strings.Contains(call("GET", "/api/inventory/catalogue-imports", "", stores, "", http.StatusOK), "\"batchId\"") {
		t.Fatal("batch history is empty")
	}
	if _, err := db.Exec(ctx, `UPDATE catalogue_import_rows SET reason='edited' WHERE batch_id=$1`, imported.BatchID); err == nil {
		t.Fatal("import history was edited")
	}
}
