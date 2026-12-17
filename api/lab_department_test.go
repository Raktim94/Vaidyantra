package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestLabDepartmentRouting(t *testing.T) {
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
	const issuer = "https://lab-department.invalid"
	defer func() {
		exec(`ALTER TABLE lab_recollection_takeovers DISABLE TRIGGER immutable_lab_recollection_takeovers`)
		exec(`DELETE FROM lab_recollection_takeovers WHERE rejection_id IN (SELECT id FROM lab_sample_rejections WHERE order_id IN (SELECT id FROM lab_orders WHERE appointment_id IN (SELECT id FROM appointments WHERE patient_id IN (SELECT id FROM patients WHERE alias='Demo Patient 9974'))))`)
		exec(`ALTER TABLE lab_recollection_takeovers ENABLE TRIGGER immutable_lab_recollection_takeovers`)
		exec(`ALTER TABLE lab_recollection_resolutions DISABLE TRIGGER immutable_lab_recollection_resolutions`)
		exec(`ALTER TABLE lab_sample_rejections DISABLE TRIGGER immutable_lab_sample_rejections`)
		exec(`DELETE FROM lab_recollection_resolutions WHERE rejection_id IN (SELECT id FROM lab_sample_rejections WHERE order_id IN (SELECT id FROM lab_orders WHERE appointment_id IN (SELECT id FROM appointments WHERE patient_id IN (SELECT id FROM patients WHERE alias='Demo Patient 9974'))))`)
		exec(`DELETE FROM lab_sample_rejections WHERE order_id IN (SELECT id FROM lab_orders WHERE appointment_id IN (SELECT id FROM appointments WHERE patient_id IN (SELECT id FROM patients WHERE alias='Demo Patient 9974')))`)
		exec(`ALTER TABLE lab_recollection_resolutions ENABLE TRIGGER immutable_lab_recollection_resolutions`)
		exec(`ALTER TABLE lab_sample_rejections ENABLE TRIGGER immutable_lab_sample_rejections`)
		exec(`DELETE FROM lab_orders WHERE appointment_id IN (SELECT id FROM appointments WHERE patient_id IN (SELECT id FROM patients WHERE alias='Demo Patient 9974'))`)
		exec(`DELETE FROM staff_reception_audit WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer=$1)`, issuer)
		exec(`DELETE FROM staff_grants WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer=$1)`, issuer)
		exec(`DELETE FROM staff_accounts WHERE issuer=$1`, issuer)
		exec(`DELETE FROM appointments WHERE patient_id IN (SELECT id FROM patients WHERE alias='Demo Patient 9974')`)
		exec(`DELETE FROM patients WHERE alias='Demo Patient 9974'`)
		exec(`DELETE FROM facility_departments WHERE name LIKE 'Lab Scope Fixture %'`)
	}()
	dept := func(name, kind string, active bool) int64 {
		t.Helper()
		var id int64
		if err := db.QueryRow(ctx, `INSERT INTO facility_departments(facility_id,name,kind,active) SELECT id,$1,$2,$3 FROM staff_facility WHERE singleton RETURNING id`, name, kind, active).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	one, two, inactive, other := dept("Lab Scope Fixture One", "laboratory", true), dept("Lab Scope Fixture Two", "laboratory", true), dept("Lab Scope Fixture Closed", "laboratory", false), dept("Lab Scope Fixture OPD", "outpatient", true)
	exec(`INSERT INTO staff_accounts(issuer,subject) VALUES($1,'doctor'),($1,'lab-one'),($1,'lab-two'),($1,'lab-peer'),($1,'unassigned')`, issuer)
	exec(`INSERT INTO staff_grants(staff_id,facility_id,role,department_id) SELECT a.id,f.id,CASE WHEN a.subject='doctor' THEN 'doctor' ELSE 'lab_technician' END,CASE a.subject WHEN 'lab-one' THEN $2::bigint WHEN 'lab-peer' THEN $2::bigint WHEN 'lab-two' THEN $3::bigint ELSE NULL END FROM staff_accounts a CROSS JOIN staff_facility f WHERE a.issuer=$1`, issuer, one, two)
	exec(`INSERT INTO patients(alias) VALUES ('Demo Patient 9974')`)
	var visit int64
	if err := db.QueryRow(ctx, `INSERT INTO appointments(patient_id,service,starts_at,status,scheduling_policy_version) SELECT id,'general',timestamptz '2031-03-05 10:00:00+05:30','handed_off',1 FROM patients WHERE alias='Demo Patient 9974' RETURNING id`).Scan(&visit); err != nil {
		t.Fatal(err)
	}
	var instance string
	if err := db.QueryRow(ctx, `SELECT id::text FROM demo_instance WHERE singleton`).Scan(&instance); err != nil {
		t.Fatal(err)
	}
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
	doctor, lab1, lab2, peer, unassigned := issue("doctor"), issue("lab-one"), issue("lab-two"), issue("lab-peer"), issue("unassigned")
	call := func(method, path, body, token string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, "http://localhost:8080"+path, strings.NewReader(body)).WithContext(ctx)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Demo-Instance", instance)
		r.Header.Set("Idempotency-Key", r.URL.Query().Get("key"))
		if token != "" {
			r.AddCookie(staffSessionCookie(token))
			r.Header.Set("X-CSRF-Token", csrfToken(token))
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s got %d want %d: %s", method, path, w.Code, want, w.Body.String())
		}
		return w.Body.String()
	}
	path := "/api/appointments/" + strconv.FormatInt(visit, 10) + "/lab-orders"
	call("GET", "/api/lab/departments", "", "", http.StatusUnauthorized)
	if body := call("GET", "/api/lab/departments", "", doctor, http.StatusOK); !strings.Contains(body, "Lab Scope Fixture One") || !strings.Contains(body, "Lab Scope Fixture Two") || strings.Contains(body, "Lab Scope Fixture Closed") || strings.Contains(body, "Lab Scope Fixture OPD") {
		t.Fatalf("laboratory departments: %s", body)
	}
	for _, id := range []int64{inactive, other, 999999999} {
		call("POST", path, `{"testCode":"cbc","departmentId":`+strconv.FormatInt(id, 10)+`}`, doctor, http.StatusBadRequest)
	}
	var order struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal([]byte(call("POST", path, `{"testCode":"cbc","departmentId":`+strconv.FormatInt(one, 10)+`}`, doctor, http.StatusCreated)), &order); err != nil || order.ID == 0 {
		t.Fatalf("order %+v %v", order, err)
	}
	list := func(token string) string { return call("GET", "/api/lab/orders", "", token, http.StatusOK) }
	marker := `"id":` + strconv.FormatInt(order.ID, 10) + `,`
	if !strings.Contains(list(lab1), marker) || strings.Contains(list(lab2), marker) || strings.Contains(list(unassigned), marker) {
		t.Fatal("lab order visible outside destination department")
	}
	if body := call("GET", "/api/lab/orders?patient=9974", "", lab2, http.StatusOK); strings.Contains(body, marker) {
		t.Fatalf("patient filter bypassed laboratory department scope: %s", body)
	}
	var extra, primary string
	if err := db.QueryRow(ctx, `SELECT g.id::text FROM staff_grants g JOIN staff_accounts a ON a.id=g.staff_id WHERE a.issuer=$1 AND a.subject='lab-one' AND g.is_primary`, issuer).Scan(&primary); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `INSERT INTO staff_grants(staff_id,facility_id,role,department_id,is_primary) SELECT a.id,f.id,'lab_technician',$2,false FROM staff_accounts a CROSS JOIN staff_facility f WHERE a.issuer=$1 AND a.subject='lab-one' RETURNING id::text`, issuer, two).Scan(&extra); err != nil {
		t.Fatal(err)
	}
	call("POST", "/api/staff/assignments/select", `{"id":"`+extra+`"}`, lab1, http.StatusNoContent)
	if strings.Contains(list(lab1), marker) {
		t.Fatal("laboratory worklist combined departments across assignments")
	}
	action := "/api/lab/orders/" + strconv.FormatInt(order.ID, 10) + "/actions"
	call("POST", action, `{"action":"collect","patientAlias":"Demo Patient 9974"}`, lab1, http.StatusForbidden)
	call("POST", "/api/staff/assignments/select", `{"id":"`+primary+`"}`, lab1, http.StatusNoContent)
	call("POST", action, `{"action":"collect","patientAlias":"Demo Patient 9974"}`, lab2, http.StatusForbidden)
	call("POST", action, `{"action":"collect","patientAlias":"Demo Patient 9974"}`, unassigned, http.StatusForbidden)
	follow := "/api/lab/orders/" + strconv.FormatInt(order.ID, 10) + "/recollection"
	reject := `{"action":"reject","reason":"wrong_label","note":"Label unclear"}`
	call("POST", follow+"?key=reject-one", reject, lab2, http.StatusForbidden)
	first := call("POST", follow+"?key=reject-one", reject, lab1, http.StatusCreated)
	var receipt struct {
		RejectionID int64 `json:"rejectionId"`
	}
	if err := json.Unmarshal([]byte(first), &receipt); err != nil || receipt.RejectionID == 0 {
		t.Fatalf("rejection: %s %v", first, err)
	}
	if replay := call("POST", follow+"?key=reject-one", reject, lab1, http.StatusOK); replay != first {
		t.Fatal("rejection replay changed")
	}
	call("POST", follow+"?key=reject-one", `{"action":"reject","reason":"other","note":"Different"}`, lab1, http.StatusConflict)
	if body := list(lab1); !strings.Contains(body, `"rejectionReason":"wrong_label"`) {
		t.Fatalf("missing open review: %s", body)
	}
	if body := call("GET", "/api/lab/orders?status=recollection", "", lab1, http.StatusOK); !strings.Contains(body, marker) {
		t.Fatalf("missing review filter: %s", body)
	}
	if body := call("GET", "/api/lab/orders?status=recollection", "", lab2, http.StatusOK); strings.Contains(body, marker) {
		t.Fatalf("review filter bypassed department: %s", body)
	}
	call("POST", action, `{"action":"collect","patientAlias":"Demo Patient 9974"}`, lab1, http.StatusConflict)
	resolution := `{"action":"resolve","rejectionId":` + strconv.FormatInt(receipt.RejectionID, 10) + `,"note":"Reviewed"}`
	call("POST", follow+"?key=resolve-one", resolution, lab2, http.StatusForbidden)
	call("POST", follow+"?key=resolve-peer", resolution, peer, http.StatusConflict)
	takeover := `{"action":"takeover","rejectionId":` + strconv.FormatInt(receipt.RejectionID, 10) + `,"note":"Owner disabled"}`
	call("POST", follow+"?key=takeover-one", takeover, peer, http.StatusConflict)
	exec(`UPDATE staff_accounts SET enabled=false WHERE issuer=$1 AND subject='lab-one'`, issuer)
	claimed := call("POST", follow+"?key=takeover-one", takeover, peer, http.StatusCreated)
	if replay := call("POST", follow+"?key=takeover-one", takeover, peer, http.StatusOK); replay != claimed {
		t.Fatal("takeover replay changed")
	}
	done := call("POST", follow+"?key=resolve-one", resolution, peer, http.StatusCreated)
	if replay := call("POST", follow+"?key=resolve-one", resolution, peer, http.StatusOK); replay != done {
		t.Fatal("resolution replay changed")
	}
	if body := call("GET", "/api/lab/orders?status=recollection", "", peer, http.StatusOK); strings.Contains(body, marker) {
		t.Fatalf("resolved review remains open: %s", body)
	}
	if _, err := db.Exec(ctx, `UPDATE lab_sample_rejections SET note='changed' WHERE id=$1`, receipt.RejectionID); err == nil {
		t.Fatal("rejection history changed")
	}
	call("POST", action, `{"action":"collect","patientAlias":"Demo Patient 9974"}`, peer, http.StatusOK)
	second := call("POST", follow+"?key=reject-collected", `{"action":"reject","reason":"wrong_container","note":"Container problem"}`, peer, http.StatusCreated)
	var secondReceipt struct {
		RejectionID int64 `json:"rejectionId"`
	}
	if err := json.Unmarshal([]byte(second), &secondReceipt); err != nil || secondReceipt.RejectionID == 0 {
		t.Fatalf("collected rejection: %s %v", second, err)
	}
	var previousStatus string
	var collectedSnapshot bool
	if err := db.QueryRow(ctx, `SELECT previous_status,previous_collected_by IS NOT NULL AND previous_collected_at IS NOT NULL FROM lab_sample_rejections WHERE id=$1`, secondReceipt.RejectionID).Scan(&previousStatus, &collectedSnapshot); err != nil || previousStatus != "collected" || !collectedSnapshot {
		t.Fatalf("collection snapshot: %s %v %v", previousStatus, collectedSnapshot, err)
	}
	call("POST", action, `{"action":"result","result":"Synthetic result"}`, peer, http.StatusConflict)
	call("POST", action, `{"action":"collect","patientAlias":"Demo Patient 9974"}`, peer, http.StatusConflict)
	call("POST", follow+"?key=resolve-collected", `{"action":"resolve","rejectionId":`+strconv.FormatInt(secondReceipt.RejectionID, 10)+`,"note":"Reviewed container"}`, peer, http.StatusCreated)
	call("POST", action, `{"action":"collect","patientAlias":"Demo Patient 9974"}`, peer, http.StatusOK)
	exec(`UPDATE staff_accounts SET enabled=true WHERE issuer=$1 AND subject='lab-one'`, issuer)
	lab1 = issue("lab-one")
	exec(`UPDATE staff_grants SET active=false WHERE id=$1::text::uuid`, extra)
	exec(`UPDATE staff_grants SET department_id=$2 WHERE is_primary AND staff_id=(SELECT id FROM staff_accounts WHERE issuer=$1 AND subject='lab-one')`, issuer, two)
	call("POST", action, `{"action":"result","result":"Synthetic result"}`, lab1, http.StatusForbidden)
	exec(schema)
}
