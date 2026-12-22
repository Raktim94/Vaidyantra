package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func checkReschedule(t *testing.T, ctx context.Context, db *pgxpool.Pool, staff app, reception, admin string) {
	t.Helper()
	handler := staff.routes()
	var instance string
	if err := db.QueryRow(ctx, "SELECT id::text FROM demo_instance").Scan(&instance); err != nil {
		t.Fatal(err)
	}
	call := func(path, body, token, marker string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", path, strings.NewReader(body)).WithContext(ctx)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Demo-Instance", marker)
		r.Header.Set("X-CSRF-Token", csrfToken(token))
		r.AddCookie(staffSessionCookie(token))
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	expect := func(w *httptest.ResponseRecorder, status int) {
		t.Helper()
		if w.Code != status {
			t.Fatalf("want %d, got %d %s", status, w.Code, w.Body)
		}
	}
	readID := func(w *httptest.ResponseRecorder) int {
		t.Helper()
		var result struct{ ID int }
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.ID < 1 {
			t.Fatalf("invalid receipt %s", w.Body)
		}
		return result.ID
	}
	book := func(patient int, clock string) *httptest.ResponseRecorder {
		return call("/api/appointments", fmt.Sprintf(`{"patientId":%d,"service":"general","localTime":"2031-02-01T%s","policyVersion":1}`, patient, clock), reception, instance)
	}
	original := book(1, "08:00")
	expect(original, 201)
	id := readID(original)
	expect(book(2, "09:00"), 201)
	path := fmt.Sprintf("/api/appointments/%d/reschedule", id)
	target := func(clock string) string {
		return fmt.Sprintf(`{"localTime":"2031-02-01T%s","policyVersion":1}`, clock)
	}
	move := func(clock string) *httptest.ResponseRecorder { return call(path, target(clock), reception, instance) }
	expect(call(path, target("10:00"), admin, instance), 403)
	expect(call(path, target("10:00"), reception, ""), 400)
	expect(call(path, target("10:00"), reception, "stale"), 409)
	expect(move("08:00"), 409)
	expect(move("09:00"), 409)
	expect(book(3, "08:00"), 409)
	results := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() { results <- move("10:00") }()
	}
	a, b := <-results, <-results
	if a.Code == 200 {
		a, b = b, a
	}
	expect(a, 201)
	expect(b, 200)
	replacement := readID(a)
	if replacement == id || readID(b) != replacement || b.Header().Get("X-Request-ID") != "" {
		t.Fatal("duplicate move")
	}
	expect(move("11:00"), 409)
	expect(book(3, "08:00"), 201)
	expect(book(3, "10:00"), 409)
	var valid bool
	err := db.QueryRow(ctx, `
 SELECT old.status='cancelled' AND new.status='scheduled'
 AND old.patient_id=new.patient_id AND old.service=new.service
 AND log.record_id=new.id AND log.action='appointment.book'
 AND log.request_id::text=$3
 AND (SELECT count(*) FROM appointment_events WHERE appointment_id=old.id)=2
 AND (SELECT count(*) FROM appointment_events WHERE appointment_id=new.id)=1
 AND (SELECT count(*) FROM staff_reception_audit
      WHERE action='appointment.cancelled' AND record_id=old.id AND staff_id=log.staff_id)=1
 FROM appointment_moves m JOIN appointments old ON old.id=m.original_id
 JOIN appointments new ON new.id=m.replacement_id
 JOIN staff_reception_audit log ON log.request_id=m.request_id
 WHERE old.id=$1 AND new.id=$2`, id, replacement, a.Header().Get("X-Request-ID")).Scan(&valid)
	if err != nil || !valid {
		t.Fatalf("move history and audit %v: %v", valid, err)
	}
	const affected = "/api/appointments/affected?date=2031-02-01&provider="
	list := func(provider, token string, want int) []appointment {
		t.Helper()
		r := httptest.NewRequest("GET", affected+provider, nil).WithContext(ctx)
		if token != "" {
			r.AddCookie(staffSessionCookie(token))
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		expect(w, want)
		if want != 200 {
			return nil
		}
		var rows []appointment
		if err := json.Unmarshal(w.Body.Bytes(), &rows); err != nil {
			t.Fatal(err)
		}
		return rows
	}
	list("general", "", 401)
	list("general", admin, 403)
	list("", reception, 400)
	if rows := list("follow-up", reception, 200); len(rows) != 0 {
		t.Fatalf("unrelated provider received %v", rows)
	}
	rows := list("general", reception, 200)
	if len(rows) != 3 || rows[2].ID != replacement {
		t.Fatalf("worklist missing active bookings or includes cancelled bookings: %v", rows)
	}

	var delayID, noticeID int64
	err = db.QueryRow(ctx, `INSERT INTO appointment_delays(appointment_id,request_key,instance_id,staff_id,minutes,uncertain)
 SELECT $1,'affected-delay', $2::text::uuid, id,10,false FROM staff_accounts WHERE issuer='https://schedule-fixture.invalid' AND subject='reception' RETURNING id`, replacement, instance).Scan(&delayID)
	if err != nil {
		t.Fatal(err)
	}
	err = db.QueryRow(ctx, `INSERT INTO appointment_notice_attempts(appointment_id,request_key,instance_id,staff_id,outcome)
 SELECT $1,'affected-notice', $2::text::uuid, id,'contacted' FROM staff_accounts WHERE issuer='https://schedule-fixture.invalid' AND subject='reception' RETURNING id`, replacement, instance).Scan(&noticeID)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", affected+"general", nil).WithContext(ctx)
	r.AddCookie(staffSessionCookie(reception))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	expect(w, 200)
	var snapshots []struct {
		ID             int
		LatestDelayID  int64
		LatestNoticeID int64
	}
	if err = json.Unmarshal(w.Body.Bytes(), &snapshots); err != nil {
		t.Fatal(err)
	}
	if len(snapshots) != 3 || snapshots[2].ID != replacement || snapshots[2].LatestDelayID != delayID || snapshots[2].LatestNoticeID != noticeID {
		t.Fatalf("affected history missing: %s", w.Body)
	}

	checkNoticeAttempts(t, ctx, staff, reception, admin, instance, id)
	checkReceptionExceptions(t, ctx, db, staff, reception, admin, instance)
	checkOutpatientQueue(t, ctx, db, staff, reception, admin, instance)
	checkCancellationReview(t, ctx, db, staff, reception, admin, instance)
	checkMessageDrafts(t, ctx, db, staff, reception, admin, instance)
	checkProviderAbsence(t, ctx, db, staff, reception, admin, instance)
	checkPatientAmendments(t, ctx, db, staff, reception, admin, instance)
	checkTwinRegistration(t, ctx, db, staff, reception, instance)
	checkNearMatchRegistration(t, ctx, db, staff, reception, instance)
	checkBirthDateRegistrationRace(t, ctx, db, staff, reception, instance)
	checkSharedPhoneContacts(t, ctx, db, staff, reception, admin, instance)
	checkTemporaryReconciliation(t, ctx, db, staff, reception, admin, instance)
	checkProxyAccess(t, ctx, db, staff, reception, admin, instance)
	checkSharedTasks(t, ctx, db, staff, reception, admin, instance)
	checkInventory(t, ctx, db, staff, reception, instance)

}
