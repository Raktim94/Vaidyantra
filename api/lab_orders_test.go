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

func TestLabOrderPermissionsAndTransitions(t *testing.T) {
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
	const issuer = "https://lab-fixture.invalid"
	defer func() {
		exec(`ALTER TABLE patient_reconciliations DISABLE TRIGGER immutable_patient_reconciliations`)
		exec(`DELETE FROM patient_reconciliations WHERE temporary_patient_id IN (SELECT id FROM patients WHERE alias='Demo Patient 9972')`)
		exec(`ALTER TABLE patient_reconciliations ENABLE TRIGGER immutable_patient_reconciliations`)
		exec(`DELETE FROM lab_orders WHERE appointment_id IN (SELECT id FROM appointments WHERE patient_id IN (SELECT id FROM patients WHERE alias='Demo Patient 9972'))`)
		exec(`DELETE FROM staff_reception_audit WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer=$1)`, issuer)
		exec(`DELETE FROM staff_grants WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer=$1)`, issuer)
		exec(`DELETE FROM staff_accounts WHERE issuer=$1`, issuer)
		exec(`DELETE FROM appointments WHERE patient_id IN (SELECT id FROM patients WHERE alias='Demo Patient 9972')`)
		exec(`DELETE FROM patients WHERE alias IN ('Demo Patient 9972','Demo Patient 9971')`)
	}()
	exec(`INSERT INTO staff_accounts (issuer,subject) VALUES ($1,'lab-doctor'),($1,'lab-technician'),($1,'lab-reception'),($1,'lab-admin')`, issuer)
	exec(`INSERT INTO staff_grants (staff_id,facility_id,role) SELECT a.id,f.id,CASE a.subject WHEN 'lab-doctor' THEN 'doctor' WHEN 'lab-technician' THEN 'lab_technician' WHEN 'lab-admin' THEN 'facility_admin' ELSE 'receptionist' END FROM staff_accounts a CROSS JOIN staff_facility f WHERE a.issuer=$1`, issuer)
	exec(`INSERT INTO patients (alias,is_temporary) VALUES ('Demo Patient 9972',true),('Demo Patient 9971',false)`)
	var visit int
	if err := db.QueryRow(ctx, `INSERT INTO appointments (patient_id,service,starts_at,status,scheduling_policy_version) SELECT id,'general',timestamptz '2031-03-03 10:00:00+05:30','handed_off',1 FROM patients WHERE alias='Demo Patient 9972' RETURNING id`).Scan(&visit); err != nil {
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
	doctor, tech, reception, admin := issue("lab-doctor"), issue("lab-technician"), issue("lab-reception"), issue("lab-admin")
	call := func(method, path, body, token string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, "http://localhost:8080"+path, strings.NewReader(body)).WithContext(ctx)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Demo-Instance", instance)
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
	path := "/api/appointments/" + strconv.Itoa(visit) + "/lab-orders"
	call("GET", "/api/lab/orders", "", "", http.StatusUnauthorized)
	anonymous := demoBoundary((app{db: db, zone: time.UTC}).routes())
	anonymousRequest := httptest.NewRequest("GET", "http://localhost:8080/api/lab/orders", nil)
	anonymousResponse := httptest.NewRecorder()
	anonymous.ServeHTTP(anonymousResponse, anonymousRequest)
	if anonymousResponse.Code != http.StatusForbidden {
		t.Fatalf("anonymous demo lab status %d", anonymousResponse.Code)
	}
	call("GET", "/api/lab/orders", "", reception, http.StatusForbidden)
	call("GET", "/api/lab/orders", "", admin, http.StatusForbidden)
	priorResults := "/api/appointments/" + strconv.Itoa(visit) + "/prior-lab-results"
	call("GET", priorResults, "", reception, http.StatusForbidden)
	call("GET", priorResults, "", admin, http.StatusForbidden)
	call("GET", priorResults, "", tech, http.StatusForbidden)
	call("POST", path, `{"testCode":"cbc"}`, tech, http.StatusForbidden)
	var order struct {
		ID     int64  `json:"id"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal([]byte(call("POST", path, `{"testCode":"cbc"}`, doctor, http.StatusCreated)), &order); err != nil || order.ID == 0 || order.Status != "ordered" {
		t.Fatalf("order: %+v %v", order, err)
	}
	action := "/api/lab/orders/" + strconv.FormatInt(order.ID, 10) + "/actions"
	call("POST", action, `{"action":"result","result":"normal"}`, tech, http.StatusConflict)
	call("POST", action, `{"action":"collect","patientAlias":"Demo Patient 9972"}`, doctor, http.StatusForbidden)
	call("POST", action, `{"action":"collect"}`, tech, http.StatusBadRequest)
	call("POST", action, `{"action":"collect","patientAlias":"Demo Patient 9999"}`, tech, http.StatusConflict)
	var afterMismatch []labOrderRecord
	if err := json.Unmarshal([]byte(call("GET", "/api/lab/orders", "", tech, http.StatusOK)), &afterMismatch); err != nil {
		t.Fatal(err)
	}
	foundUnchanged := false
	for _, row := range afterMismatch {
		if row.ID == order.ID && row.Status == "ordered" && row.CollectedAt == nil {
			foundUnchanged = true
		}
	}
	if !foundUnchanged {
		t.Fatal("mismatch changed or hid the target order")
	}
	var mismatchAudits int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM staff_reception_audit WHERE action='lab.collect' AND record_id=$1`, order.ID).Scan(&mismatchAudits); err != nil || mismatchAudits != 0 {
		t.Fatalf("mismatched collection recorded an event: %d %v", mismatchAudits, err)
	}
	call("POST", action, `{"action":"collect","patientAlias":"Demo Patient 9972"}`, tech, http.StatusOK)
	call("POST", action, `{"action":"result","result":"Synthetic result"}`, tech, http.StatusOK)
	call("POST", action, `{"action":"result","result":"changed"}`, tech, http.StatusConflict)
	var orderedBy, collectedBy, resultedBy string
	var orderedAt, collectedAt, resultedAt time.Time
	if err := db.QueryRow(ctx, `SELECT ordered_by::text,collected_by::text,resulted_by::text,ordered_at,collected_at,resulted_at FROM lab_orders WHERE id=$1`, order.ID).Scan(&orderedBy, &collectedBy, &resultedBy, &orderedAt, &collectedAt, &resultedAt); err != nil || orderedBy == "" || collectedBy == "" || resultedBy == "" || orderedAt.IsZero() || collectedAt.IsZero() || resultedAt.IsZero() {
		t.Fatalf("missing attribution: %v", err)
	}
	// More than one page with identical timestamps exercises the stable ID tie-breaker.
	exec(`INSERT INTO lab_orders (appointment_id,test_code,ordered_by,ordered_at) SELECT $1,'cbc',id,timestamptz '2030-01-01 00:00:00+00' FROM staff_accounts CROSS JOIN generate_series(1,201) WHERE issuer=$2 AND subject='lab-doctor'`, visit, issuer)
	var first, second []labOrderRecord
	if err := json.Unmarshal([]byte(call("GET", "/api/lab/orders?offset=0", "", tech, http.StatusOK)), &first); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(call("GET", "/api/lab/orders?offset=200", "", tech, http.StatusOK)), &second); err != nil {
		t.Fatal(err)
	}
	if len(first) != 200 || len(second) != 2 || first[199].ID == second[0].ID {
		t.Fatalf("unexpected pages: %d and %d", len(first), len(second))
	}
	call("GET", "/api/lab/orders?offset=-1", "", tech, http.StatusBadRequest)
	var resulted []labOrderRecord
	if err := json.Unmarshal([]byte(call("GET", "/api/lab/orders?status=resulted", "", tech, http.StatusOK)), &resulted); err != nil {
		t.Fatal(err)
	}
	if len(resulted) != 1 || resulted[0].ID != order.ID || resulted[0].LinkedPatient != nil {
		t.Fatalf("resulted filter: %+v", resulted)
	}
	var matching, missing []labOrderRecord
	if err := json.Unmarshal([]byte(call("GET", "/api/lab/orders?patient=9972&status=resulted", "", tech, http.StatusOK)), &matching); err != nil || len(matching) != 1 || matching[0].ID != order.ID {
		t.Fatalf("patient filter: %+v %v", matching, err)
	}
	if err := json.Unmarshal([]byte(call("GET", "/api/lab/orders?patient=does-not-match", "", tech, http.StatusOK)), &missing); err != nil || len(missing) != 0 {
		t.Fatalf("patient filter mismatch: %+v %v", missing, err)
	}
	call("GET", "/api/lab/orders?patient="+strings.Repeat("x", 101), "", tech, http.StatusBadRequest)
	call("GET", "/api/lab/orders?status=invalid", "", tech, http.StatusBadRequest)
	// Searching by the permanent chart must find linked orders without changing
	// their original specimen identity or granting reception access.
	exec(`INSERT INTO patient_reconciliations(temporary_patient_id,target_patient_id,reason,staff_id,instance_id,request_key)
	 SELECT source.id,target.id,'Reviewed synthetic identity',staff.id,d.id,'lab-link'
	 FROM patients source,patients target,staff_accounts staff,demo_instance d
	 WHERE source.alias='Demo Patient 9972' AND target.alias='Demo Patient 9971' AND staff.issuer=$1 AND staff.subject='lab-doctor'`, issuer)
	var linked []labOrderRecord
	if err := json.Unmarshal([]byte(call("GET", "/api/lab/orders?patient=9971&status=resulted", "", tech, http.StatusOK)), &linked); err != nil || len(linked) != 1 || linked[0].ID != order.ID || linked[0].Patient != "Demo Patient 9972" || linked[0].LinkedPatient == nil || *linked[0].LinkedPatient != "Demo Patient 9971" {
		t.Fatalf("linked order search: %+v %v", linked, err)
	}
	if linked[0].Result == nil || *linked[0].Result != "Synthetic result" || linked[0].AppointmentID != int64(visit) {
		t.Fatalf("linked order lost its result or original encounter: %+v", linked[0])
	}
	// Linking two charts must not make their orders appear in an unrelated
	// patient's search, even when the order contains a resulted report.
	var unrelated []labOrderRecord
	if err := json.Unmarshal([]byte(call("GET", "/api/lab/orders?patient=unrelated-synthetic-chart&status=resulted", "", tech, http.StatusOK)), &unrelated); err != nil || len(unrelated) != 0 {
		t.Fatalf("unrelated chart search exposed linked orders: %+v %v", unrelated, err)
	}
	var original []labOrderRecord
	if err := json.Unmarshal([]byte(call("GET", "/api/lab/orders?patient=9972", "", tech, http.StatusOK)), &original); err != nil {
		t.Fatal(err)
	}
	if len(original) != 200 {
		t.Fatalf("original chart search returned %d orders, want first page of 200", len(original))
	}
	for _, row := range original {
		if row.Patient != "Demo Patient 9972" || row.LinkedPatient == nil || *row.LinkedPatient != "Demo Patient 9971" {
			t.Fatalf("original chart search should show the link: %+v", row)
		}
	}
	call("GET", "/api/lab/orders?patient=9971", "", reception, http.StatusForbidden)
	exec(schema) // Existing roles and audit actions survive schema reapplication.
}
