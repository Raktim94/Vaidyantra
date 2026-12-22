package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"net/http/httptest"
	"os"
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
	if err = db.QueryRow(ctx, `INSERT INTO patients(alias,is_temporary) VALUES ('Demo Patient 9923',true) RETURNING id`).Scan(&patient); err != nil {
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
	// Linking exposes the original document without moving it to another chart.
	var target, unrelated int64
	if err = db.QueryRow(ctx, `INSERT INTO patients(alias) VALUES ('Demo Patient 9924') RETURNING id`).Scan(&target); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(ctx, `INSERT INTO patients(alias) VALUES ('Demo Patient 9925') RETURNING id`).Scan(&unrelated); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO patient_reconciliations(temporary_patient_id,target_patient_id,reason,staff_id,instance_id,request_key,identity_reviewed_at) SELECT $1,$2,'Reviewed synthetic identity',a.id,d.id,'attachment-link',now() FROM staff_accounts a CROSS JOIN demo_instance d WHERE a.issuer=$3 AND a.subject='reception' AND d.singleton`, patient, target, issuer)
	call("POST", patientPath, "%PDF-1.7 after linking", "application/pdf", reception, 409)
	var sourceCount int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM patient_attachments WHERE patient_id=$1`, patient).Scan(&sourceCount); err != nil || sourceCount != 1 {
		t.Fatalf("upload changed linked source: count=%d err=%v", sourceCount, err)
	}
	type listedAttachment struct {
		ID           int64  `json:"id"`
		PatientID    int64  `json:"patientId"`
		PatientAlias string `json:"patientAlias"`
	}
	list := func(id int64) []listedAttachment {
		var items []listedAttachment
		if err := json.Unmarshal([]byte(call("GET", fmt.Sprintf("/api/patients/%d/attachments", id), "", "", reception, 200)), &items); err != nil {
			t.Fatal(err)
		}
		return items
	}
	linked := list(target)
	if len(linked) != 1 || linked[0].ID != uploaded.ID || linked[0].PatientID != patient || linked[0].PatientAlias != "Demo Patient 9923" {
		t.Fatalf("linked attachment missing provenance: %+v", linked)
	}
	if items := list(unrelated); len(items) != 0 {
		t.Fatalf("unrelated chart exposed attachments: %+v", items)
	}
	if items := list(patient); len(items) != 1 || items[0].ID != uploaded.ID {
		t.Fatalf("source attachment missing: %+v", items)
	}
	// A linked temporary chart must also show the permanent chart's attachment
	// and another linked temporary chart's attachment, with original provenance.
	var sibling int64
	if err = db.QueryRow(ctx, `INSERT INTO patients(alias,is_temporary) VALUES ('Demo Patient 9926',true) RETURNING id`).Scan(&sibling); err != nil {
		t.Fatal(err)
	}
	call("POST", fmt.Sprintf("/api/patients/%d/attachments", target), "%PDF-1.7 target", "application/pdf", reception, 201)
	call("POST", fmt.Sprintf("/api/patients/%d/attachments", sibling), "%PDF-1.7 sibling", "application/pdf", reception, 201)
	exec(`INSERT INTO patient_reconciliations(temporary_patient_id,target_patient_id,reason,staff_id,instance_id,request_key,identity_reviewed_at) SELECT $1,$2,'Reviewed synthetic identity',a.id,d.id,'attachment-link-sibling',now() FROM staff_accounts a CROSS JOIN demo_instance d WHERE a.issuer=$3 AND a.subject='reception' AND d.singleton`, sibling, target, issuer)
	for _, chart := range []int64{patient, target, sibling} {
		items := list(chart)
		origins := make(map[int64]bool)
		for _, item := range items {
			origins[item.PatientID] = true
		}
		if len(items) != 3 || !origins[patient] || !origins[target] || !origins[sibling] {
			t.Fatalf("chart %d did not show all linked attachment origins: %+v", chart, items)
		}
	}
	if items := list(unrelated); len(items) != 0 {
		t.Fatalf("unrelated chart exposed linked attachments: %+v", items)
	}
	call("GET", fmt.Sprintf("/api/patients/%d/attachments", target), "", "", doctor, 403)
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
