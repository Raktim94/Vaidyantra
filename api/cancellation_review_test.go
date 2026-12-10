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

func checkCancellationReview(t *testing.T, ctx context.Context, db *pgxpool.Pool, staff app, reception, admin, instance string) {
	t.Helper()
	_, err := db.Exec(ctx, `INSERT INTO staff_accounts(issuer,subject) VALUES('https://schedule-fixture.invalid','receiver');
 INSERT INTO staff_grants(staff_id,facility_id,role) SELECT a.id,f.id,'receptionist' FROM staff_accounts a CROSS JOIN staff_facility f WHERE a.issuer='https://schedule-fixture.invalid' AND a.subject='receiver'`)
	if err != nil {
		t.Fatal(err)
	}
	receiver, err := staff.createStaffSession(ctx, "https://schedule-fixture.invalid", "receiver")
	if err != nil {
		t.Fatal(err)
	}
	var receiverID string
	if err = db.QueryRow(ctx, `SELECT id::text FROM staff_accounts WHERE issuer='https://schedule-fixture.invalid' AND subject='receiver'`).Scan(&receiverID); err != nil {
		t.Fatal(err)
	}
	handler := staff.routes()
	call := func(method, path, body, token, key string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Demo-Instance", instance)
		r.Header.Set("Idempotency-Key", key)
		if token != "" {
			r.AddCookie(staffSessionCookie(token))
			r.Header.Set("X-CSRF-Token", csrfToken(token))
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s got %d want %d: %s", method, path, w.Code, want, w.Body)
		}
		return w.Body.String()
	}
	var appointmentID int
	if err = db.QueryRow(ctx, `SELECT id FROM appointments WHERE status='handed_off' ORDER BY id LIMIT 1`).Scan(&appointmentID); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/appointments/%d/cancellation-reviews", appointmentID)
	const body = `{"reason":"Review downstream work"}`
	call("POST", path, body, admin, "review-open", 403)
	first := call("POST", path, body, reception, "review-open", 201)
	if replay := call("POST", path, body, reception, "review-open", 200); replay != first {
		t.Fatal("opening receipt changed")
	}
	call("POST", path, body, reception, "review-other", 409)
	var receipt cancellationReceipt
	if err = json.Unmarshal([]byte(first), &receipt); err != nil {
		t.Fatal(err)
	}
	action := fmt.Sprintf("/api/cancellation-reviews/%d/actions", receipt.ID)
	offer := fmt.Sprintf(`{"action":"offered","receiverId":%q,"detail":"Please review"}`, receiverID)
	call("POST", action, offer, reception, "offer-1", 201)
	call("POST", action, offer, reception, "offer-replacement", 409)
	if replay := call("POST", action, offer, reception, "offer-1", 200); !strings.Contains(replay, `"action":"offered"`) {
		t.Fatalf("pending offer replay changed: %s", replay)
	}
	call("POST", action, `{"action":"accepted","detail":"Accepted"}`, reception, "bad-accept", 403)
	call("POST", action, `{"action":"unavailable","detail":"Not available"}`, reception, "unavailable", 201)
	queue := call("GET", "/api/cancellation-reviews", "", reception, "", 200)
	if !strings.Contains(queue, `"ownerId":"`+receipt.RequesterID+`"`) || !strings.Contains(queue, `"receiverId":null`) {
		t.Fatalf("owner not retained: %s", queue)
	}
	call("POST", action, offer, reception, "offer-2", 201)
	accepted := call("POST", action, `{"action":"accepted","detail":"Accepted"}`, receiver, "accept", 201)
	call("POST", action, `{"action":"resolved","detail":"Reviewed"}`, reception, "bad-resolve", 403)
	call("POST", action, `{"action":"resolved","detail":"Downstream review complete"}`, receiver, "resolve", 201)
	if replay := call("POST", action, `{"action":"accepted","detail":"Accepted"}`, receiver, "accept", 200); replay != accepted {
		t.Fatal("action receipt changed after resolution")
	}
	if list := call("GET", "/api/cancellation-reviews", "", reception, "", 200); strings.Contains(list, fmt.Sprintf(`"id":%d`, receipt.ID)) {
		t.Fatalf("resolved review remains open: %s", list)
	}
	history := call("GET", fmt.Sprintf("/api/cancellation-reviews/%d/events", receipt.ID), "", reception, "", 200)
	if !strings.Contains(history, `"action":"unavailable"`) || !strings.Contains(history, `"action":"resolved"`) {
		t.Fatalf("missing history: %s", history)
	}
	call("GET", "/api/cancellation-reviews", "", "", "", 401)
	var status string
	if err = db.QueryRow(ctx, `SELECT status FROM appointments WHERE id=$1`, appointmentID).Scan(&status); err != nil || status != "handed_off" {
		t.Fatalf("review changed appointment: %s %v", status, err)
	}
}
