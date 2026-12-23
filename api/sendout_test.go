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

func TestSendoutWorkflow(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Fatal("requires disposable PostgreSQL")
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
	const issuer = "https://sendout-fixture.invalid"
	defer func() {
		exec(`ALTER TABLE lab_sendout_events DISABLE TRIGGER immutable_lab_sendout_events`)
		defer exec(`ALTER TABLE lab_sendout_events ENABLE TRIGGER immutable_lab_sendout_events`)
		exec(`DELETE FROM lab_sendout_events WHERE sendout_id IN (SELECT id FROM lab_sendouts WHERE created_by IN (SELECT id FROM staff_accounts WHERE issuer=$1))`, issuer)
		exec(`DELETE FROM lab_sendouts WHERE created_by IN (SELECT id FROM staff_accounts WHERE issuer=$1)`, issuer)
		exec(`DELETE FROM critical_result_acks WHERE recorded_by IN (SELECT id FROM staff_accounts WHERE issuer=$1)`, issuer)
		exec(`DELETE FROM lab_orders WHERE appointment_id IN (SELECT id FROM appointments WHERE patient_id IN (SELECT id FROM patients WHERE alias='Demo Patient 9862'))`)
		exec(`DELETE FROM staff_reception_audit WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer=$1)`, issuer)
		exec(`DELETE FROM staff_grants WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer=$1)`, issuer)
		exec(`DELETE FROM staff_accounts WHERE issuer=$1`, issuer)
		exec(`DELETE FROM appointments WHERE patient_id IN (SELECT id FROM patients WHERE alias='Demo Patient 9862')`)
		exec(`DELETE FROM patients WHERE alias IN ('Demo Patient 9862')`)
	}()
	exec(`INSERT INTO staff_accounts (issuer,subject) VALUES ($1,'lab-doctor'),($1,'lab-technician'),($1,'lab-reception'),($1,'lab-admin')`, issuer)
	exec(`INSERT INTO staff_grants (staff_id,facility_id,role) SELECT a.id,f.id,CASE a.subject WHEN 'lab-doctor' THEN 'doctor' WHEN 'lab-technician' THEN 'lab_technician' WHEN 'lab-admin' THEN 'facility_admin' ELSE 'receptionist' END FROM staff_accounts a CROSS JOIN staff_facility f WHERE a.issuer=$1`, issuer)
	exec(`INSERT INTO patients (alias,is_temporary) VALUES ('Demo Patient 9862',true)`)
	var visit int
	if err := db.QueryRow(ctx, `INSERT INTO appointments (patient_id,service,starts_at,status,scheduling_policy_version) SELECT id,'general',timestamptz '2031-03-03 10:00:00+05:30','handed_off',1 FROM patients WHERE alias='Demo Patient 9862' RETURNING id`).Scan(&visit); err != nil {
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
		r.Header.Set("Idempotency-Key", "sendout-key")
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
	read := func(body string, dst any) {
		t.Helper()
		if err := json.Unmarshal([]byte(body), dst); err != nil {
			t.Fatal(err)
		}
	}
	var order struct{ ID int64 }
	read(call("POST", fmt.Sprintf("/api/appointments/%d/lab-orders", visit), `{"testCode":"cbc"}`, doctor, 201), &order)
	orderPath := fmt.Sprintf("/api/lab/orders/%d/actions", order.ID)
	call("POST", orderPath, `{"action":"collect","patientAlias":"Demo Patient 9862"}`, tech, 200)
	const path = "/api/lab/sendouts"
	body := fmt.Sprintf(`{"labOrderId":%d,"externalLabName":"Synthetic Lab","trackingRef":"TEST","expectedBy":"2001-01-01"}`, order.ID)
	for _, token := range []string{reception, admin} {
		call("GET", path, "", token, 403)
		call("POST", path, body, token, 403)
	}
	call("POST", path, body, doctor, 403)
	var item, replay sendout
	read(call("POST", path, body, tech, 201), &item)
	read(call("POST", path, body, tech, 200), &replay)
	if item.ID == 0 || item.ID != replay.ID || item.Revision != 1 || item.State != "pending_dispatch" {
		t.Fatalf("create/replay: %+v %+v", item, replay)
	}
	call("POST", path, strings.Replace(body, "TEST", "OTHER", 1), tech, 409)
	var list struct {
		Sendouts     []sendout
		CriticalAcks []criticalAck
	}
	read(call("GET", path, "", doctor, 200), &list)
	if len(list.Sendouts) != 1 || list.Sendouts[0].ID != item.ID || !list.Sendouts[0].Overdue {
		t.Fatalf("overdue: %+v", list)
	}
	base := fmt.Sprintf("%s/%d", path, item.ID)
	const first = `{"expectedRevision":1}`
	call("POST", base+"/receive", first, tech, 409)
	call("POST", base+"/dispatch", first, doctor, 403)
	call("POST", base+"/dispatch", first, tech, 200)
	call("POST", base+"/receive", first, tech, 409)
	read(call("POST", base+"/receive", `{"expectedRevision":2}`, tech, 200), &item)
	if item.State != "result_received" || item.Revision != 3 || item.Overdue || item.DispatchedBy == nil || item.DispatchedAt == nil {
		t.Fatalf("received: %+v", item)
	}
	var count int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM lab_sendout_events WHERE sendout_id=$1`, item.ID).Scan(&count); err != nil || count != 3 {
		t.Fatalf("events: %d %v", count, err)
	}
	for _, q := range []string{`UPDATE lab_sendout_events SET state='dispatched' WHERE sendout_id=$1`, `DELETE FROM lab_sendout_events WHERE sendout_id=$1`} {
		if _, err := db.Exec(ctx, q, item.ID); err == nil {
			t.Fatalf("event mutation succeeded: %s", q)
		}
	}
	call("POST", orderPath, `{"action":"result","result":"Synthetic finding","critical":true}`, tech, 200)
	exec(`UPDATE critical_result_acks SET created_at=now()-interval '31 minutes' WHERE lab_order_id=$1`, order.ID)
	read(call("GET", path, "", tech, 200), &list)
	if len(list.CriticalAcks) != 1 || !list.CriticalAcks[0].Overdue || list.CriticalAcks[0].LabOrderID != order.ID {
		t.Fatalf("critical: %+v", list)
	}
	ackPath := fmt.Sprintf("/api/lab/critical-acks/%d/acknowledge", list.CriticalAcks[0].ID)
	call("POST", ackPath, "{}", tech, 403)
	var ack criticalAck
	read(call("POST", ackPath, "{}", doctor, 200), &ack)
	if ack.Overdue || ack.AcknowledgedAt == nil || ack.AcknowledgedBy == nil || *ack.AcknowledgedBy == ack.RecordedBy {
		t.Fatalf("acknowledgement: %+v", ack)
	}
	call("POST", ackPath, "{}", doctor, 409)
	exec(schema)
}
