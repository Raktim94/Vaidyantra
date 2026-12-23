package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAttachmentFileTypes(t *testing.T) {
	for _, tc := range []struct {
		typ, body string
		want      bool
	}{{"application/pdf", "%PDF-1.7", true}, {"image/png", "\x89PNG\r\n\x1a\n", true}, {"image/jpeg", "\xff\xd8\xff", true}, {"image/png", "%PDF-1.7", false}, {"text/plain", "%PDF-1.7", false}} {
		if got := attachmentType([]byte(tc.body), tc.typ); got != tc.want {
			t.Errorf("%s: got %v", tc.typ, got)
		}
	}
}
func TestAttachmentAccess(t *testing.T) {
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
	t.Setenv("FRONT_DESK_ATTACHMENT_DIR", t.TempDir())
	issuer := fmt.Sprintf("https://attachment-test-%d.invalid", time.Now().UnixNano())
	exec(`INSERT INTO staff_accounts(issuer,subject) VALUES($1,'reception'),($1,'doctor')`, issuer)
	exec(`INSERT INTO staff_grants(staff_id,facility_id,role) SELECT a.id,f.id,CASE a.subject WHEN 'doctor' THEN 'doctor' ELSE 'receptionist' END FROM staff_accounts a CROSS JOIN staff_facility f WHERE a.issuer=$1`, issuer)
	var patient int64
	if err = db.QueryRow(ctx, `INSERT INTO patients(alias) VALUES ('Demo Patient 9923') RETURNING id`).Scan(&patient); err != nil {
		t.Fatal(err)
	}
	a := app{db: db, zone: time.UTC, staffAccess: true}
	handler := a.routes()
	reception, err := a.createStaffSession(ctx, issuer, "reception")
	if err != nil {
		t.Fatal(err)
	}
	doctor, err := a.createStaffSession(ctx, issuer, "doctor")
	if err != nil {
		t.Fatal(err)
	}
	call := func(method, path, body, typ, token string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
		r.AddCookie(staffSessionCookie(token))
		r.Header.Set("X-CSRF-Token", csrfToken(token))
		r.Header.Set("Content-Type", typ)
		r.Header.Set("X-Attachment-Title", "Synthetic document")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, w.Code, want, w.Body.String())
		}
		return w.Body.String()
	}
	patientPath := fmt.Sprintf("/api/patients/%d/attachments", patient)
	call("POST", patientPath, "%PDF-1.7", "image/png", reception, 415)
	call("POST", patientPath, strings.Repeat("x", maxAttachmentSize+1), "application/pdf", reception, 413)
	call("GET", patientPath, "", "", doctor, 403)
	var uploaded struct {
		ID int64 `json:"id"`
	}
	if err = json.Unmarshal([]byte(call("POST", patientPath, "%PDF-1.7 synthetic", "application/pdf", reception, 201)), &uploaded); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/attachments/%d", uploaded.ID)
	type grant struct {
		ID    int64  `json:"id"`
		Token string `json:"token"`
	}
	issue := func() grant {
		var g grant
		if err = json.Unmarshal([]byte(call("POST", path+"/grants", "{}", "application/json", reception, 201)), &g); err != nil {
			t.Fatal(err)
		}
		return g
	}
	g := issue()
	call("GET", path+"/download?grant="+g.Token, "", "", reception, 200)
	call("POST", fmt.Sprintf("/api/attachment-grants/%d/revoke", g.ID), "", "", reception, 204)
	call("GET", path+"/download?grant="+g.Token, "", "", reception, 403)
	g = issue()
	exec(`UPDATE attachment_grants SET expires_at=clock_timestamp()-interval '1 second' WHERE id=$1`, g.ID)
	call("GET", path+"/download?grant="+g.Token, "", "", reception, 403)
	exec(`UPDATE staff_grants SET role='doctor' WHERE staff_id=(SELECT id FROM staff_accounts WHERE issuer=$1 AND subject='reception')`, issuer)
	call("GET", path+"/download", "", "", reception, 403)
	var allowed, denied int
	if err = db.QueryRow(ctx, `SELECT count(*) FILTER(WHERE allowed),count(*) FILTER(WHERE NOT allowed) FROM attachment_access_log WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer=$1)`, issuer).Scan(&allowed, &denied); err != nil || allowed < 1 || denied < 1 {
		t.Fatalf("missing audit rows: %d %d %v", allowed, denied, err)
	}
	if _, err = db.Exec(ctx, `UPDATE attachment_access_log SET allowed=true WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer=$1)`, issuer); err == nil {
		t.Fatal("audit log was mutable")
	}
}

// Compose, CasaOS and the installer set only the data folder; uploads must still have a home.
func TestAttachmentDirFallsBackToDataDir(t *testing.T) {
	t.Setenv("FRONT_DESK_ATTACHMENT_DIR", "")
	t.Setenv("FRONT_DESK_DATA_DIR", "/data")
	if got := attachmentDir(); got != filepath.Join("/data", "attachments") {
		t.Fatalf("fallback folder: %q", got)
	}
	t.Setenv("FRONT_DESK_ATTACHMENT_DIR", "/elsewhere")
	if got := attachmentDir(); got != "/elsewhere" {
		t.Fatalf("explicit folder: %q", got)
	}
}
