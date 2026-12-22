package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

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
	policyPath := "/api/cancellation-review-policy"
	if got := call("GET", policyPath, "", admin, "", 200); !strings.Contains(got, `"version":0`) {
		t.Fatalf("unexpected initial policy: %s", got)
	}
	policy := fmt.Sprintf(`{"dueMinutes":60,"reason":"Synthetic response target","escalationStaffId":%q}`, receiverID)
	call("POST", policyPath, `{"dueMinutes":60,"reason":"Invalid contact","escalationStaffId":"not-a-staff-id"}`, admin, "invalid-contact", 400)
	call("POST", policyPath, policy, reception, "review-policy", 403)
	firstPolicy := call("POST", policyPath, policy, admin, "review-policy", 201)
	if replay := call("POST", policyPath, policy, admin, "review-policy", 200); replay != firstPolicy {
		t.Fatal("policy replay changed")
	}
	call("POST", policyPath, `{"dueMinutes":60,"reason":"Synthetic response target"}`, admin, "review-policy", 409)
	call("POST", policyPath, `{"dueMinutes":0,"reason":"Invalid"}`, admin, "invalid-policy", 400)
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
	call("POST", policyPath, `{"dueMinutes":30,"reason":"New target"}`, admin, "review-policy-2", 201)
	var version int
	var due time.Time
	if err = db.QueryRow(ctx, `SELECT c.policy_version,c.created_at + p.due_minutes * interval '1 minute' FROM cancellation_reviews c JOIN cancellation_review_policies p ON p.version=c.policy_version WHERE c.id=$1`, receipt.ID).Scan(&version, &due); err != nil || version != 1 || !due.Equal(receipt.CreatedAt.Add(time.Hour)) {
		t.Fatalf("review policy snapshot: %d %v %v", version, due, err)
	}
	if list := call("GET", "/api/cancellation-reviews", "", reception, "", 200); !strings.Contains(list, `"policyVersion":1`) || !strings.Contains(list, `"overdue":false`) {
		t.Fatalf("missing due policy: %s", list)
	}
	var workCount int
	if err = db.QueryRow(ctx, `SELECT count(*) FROM cancellation_escalation_work WHERE review_id=$1 AND contact_id=$2::text::uuid AND due_at=$3`, receipt.ID, receiverID, receipt.CreatedAt.Add(time.Hour)).Scan(&workCount); err != nil || workCount != 1 {
		t.Fatalf("escalation work was not created exactly once with the policy deadline: %d %v", workCount, err)
	}
	var intentCount int
	if err = db.QueryRow(ctx, `SELECT count(*) FROM notification_intents ni JOIN cancellation_escalation_work ew ON ew.id=ni.escalation_work_id WHERE ew.review_id=$1 AND ni.recipient_id=$2::text::uuid AND ni.due_at=$3 AND ni.status='queued'`, receipt.ID, receiverID, receipt.CreatedAt.Add(time.Hour)).Scan(&intentCount); err != nil || intentCount != 1 {
		t.Fatalf("missing or duplicate notification intent: %d %v", intentCount, err)
	}
	if list := call("GET", "/api/cancellation-reviews", "", reception, "", 200); !strings.Contains(list, `"escalationWorkState":"scheduled"`) {
		t.Fatalf("missing scheduled work: %s", list)
	}
	if _, err = db.Exec(ctx, `UPDATE cancellation_escalation_work SET due_at=clock_timestamp() - interval '1 minute' WHERE review_id=$1`, receipt.ID); err != nil {
		t.Fatal(err)
	}
	if list := call("GET", "/api/cancellation-reviews", "", reception, "", 200); !strings.Contains(list, `"escalationWorkState":"actionable"`) {
		t.Fatalf("overdue work not actionable: %s", list)
	}
	if list := call("GET", "/api/cancellation-reviews", "", reception, "", 200); !strings.Contains(list, `"escalationStaffId":"`+receiverID+`"`) || !strings.Contains(list, `"escalationEligible":true`) {
		t.Fatalf("missing configured contact: %s", list)
	}
	if _, err = db.Exec(ctx, `UPDATE staff_accounts SET enabled=false WHERE id=$1::text::uuid`, receiverID); err != nil {
		t.Fatal(err)
	}
	if replay := call("POST", policyPath, policy, admin, "review-policy", 200); replay != firstPolicy {
		t.Fatal("policy replay changed after contact disabled")
	}
	if list := call("GET", "/api/cancellation-reviews", "", reception, "", 200); !strings.Contains(list, `"escalationEligible":false`) || !strings.Contains(list, `"ownerId":"`+receipt.RequesterID+`"`) {
		t.Fatalf("unavailable contact lost visibility or owner: %s", list)
	}
	if _, err = db.Exec(ctx, `UPDATE staff_accounts SET enabled=true WHERE id=$1::text::uuid`, receiverID); err != nil {
		t.Fatal(err)
	}
	receiver, err = staff.createStaffSession(ctx, "https://schedule-fixture.invalid", "receiver")
	if err != nil {
		t.Fatal(err)
	}
	action := fmt.Sprintf("/api/cancellation-reviews/%d/actions", receipt.ID)
	if _, err = db.Exec(ctx, `UPDATE cancellation_escalation_work SET due_at=clock_timestamp() + interval '1 hour' WHERE review_id=$1`, receipt.ID); err != nil {
		t.Fatal(err)
	}
	call("POST", action, `{"action":"escalation_acknowledged","detail":"Too early","expectedRevision":1}`, receiver, "early-ack", 409)
	if _, err = db.Exec(ctx, `UPDATE cancellation_escalation_work SET due_at=clock_timestamp() - interval '1 minute' WHERE review_id=$1`, receipt.ID); err != nil {
		t.Fatal(err)
	}
	// A committed pre-upgrade action can still be replayed without a revision.
	_, err = db.Exec(ctx, `INSERT INTO cancellation_review_events(review_id,action,actor_id,detail,request_key,instance_id) VALUES($1,'unavailable',$2::text::uuid,'Legacy result','legacy-action',$3::text::uuid)`, receipt.ID, receipt.RequesterID, instance)
	if err != nil {
		t.Fatal(err)
	}
	// Exercise the upgrade from the previous action constraint with existing events.
	_, err = db.Exec(ctx, `ALTER TABLE cancellation_review_events DROP CONSTRAINT cancellation_review_events_action_check;
 ALTER TABLE cancellation_review_events ADD CONSTRAINT cancellation_review_events_action_check CHECK (action IN ('opened','offered','declined','unavailable','accepted','resolved'))`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, cancellationSchema); err != nil {
		t.Fatalf("upgrade cancellation schema: %v", err)
	}
	legacy := `{"action":"unavailable","detail":"Legacy result"}`
	call("POST", action, legacy, reception, "legacy-action", 200)
	call("POST", action, legacy, reception, "new-without-revision", 400)
	call("POST", action, `{"action":"unavailable","detail":"Legacy result","expectedRevision":1}`, reception, "legacy-action", 409)
	offer := fmt.Sprintf(`{"action":"offered","receiverId":%q,"detail":"Please review","expectedRevision":1}`, receiverID)
	call("POST", action, offer, reception, "offer-1", 201)
	call("POST", action, offer, reception, "offer-replacement", 409)
	call("POST", action, `{"action":"resolved","detail":"Stale resolve","expectedRevision":1}`, reception, "stale-resolve", 409)
	if replay := call("POST", action, offer, reception, "offer-1", 200); !strings.Contains(replay, `"action":"offered"`) {
		t.Fatalf("pending offer replay changed: %s", replay)
	}
	call("POST", action, `{"action":"accepted","detail":"Accepted","expectedRevision":2}`, reception, "bad-accept", 403)
	call("POST", action, `{"action":"unavailable","detail":"Not available","expectedRevision":2}`, reception, "unavailable", 201)
	queue := call("GET", "/api/cancellation-reviews", "", reception, "", 200)
	if !strings.Contains(queue, `"ownerId":"`+receipt.RequesterID+`"`) || !strings.Contains(queue, `"receiverId":null`) {
		t.Fatalf("owner not retained: %s", queue)
	}
	call("POST", action, offer, reception, "stale-offer", 409)
	offer2 := fmt.Sprintf(`{"action":"offered","receiverId":%q,"detail":"Please review","expectedRevision":3}`, receiverID)
	call("POST", action, offer2, reception, "offer-2", 201)
	call("POST", action, `{"action":"unavailable","detail":"Old view","expectedRevision":2}`, reception, "stale-unavailable", 409)
	if replay := call("POST", action, offer, reception, "offer-1", 200); !strings.Contains(replay, `"action":"offered"`) {
		t.Fatal("old offer did not replay")
	}
	call("POST", action, offer2, reception, "offer-1", 409)
	note := `{"action":"escalation_noted","detail":"Contacted duty lead by phone","expectedRevision":4}`
	call("POST", action, note, receiver, "bad-note", 403)
	recorded := call("POST", action, note, reception, "note", 201)
	if replay := call("POST", action, note, reception, "note", 200); replay != recorded {
		t.Fatal("escalation note replay changed")
	}
	if list := call("GET", "/api/cancellation-reviews", "", reception, "", 200); !strings.Contains(list, `"lastEscalation":"Contacted duty lead by phone"`) || !strings.Contains(list, `"ownerId":"`+receipt.RequesterID+`"`) || !strings.Contains(list, `"receiverId":"`+receiverID+`"`) {
		t.Fatalf("escalation did not retain ownership and offer: %s", list)
	}
	ack := `{"action":"escalation_acknowledged","detail":"I will review the escalation","expectedRevision":5}`
	call("POST", action, ack, reception, "ack-wrong-actor", 403)
	acknowledged := call("POST", action, ack, receiver, "ack", 201)
	if replay := call("POST", action, ack, receiver, "ack", 200); replay != acknowledged {
		t.Fatal("acknowledgment replay changed")
	}
	call("POST", action, `{"action":"escalation_acknowledged","detail":"Again","expectedRevision":6}`, receiver, "ack-again", 409)
	if err = db.QueryRow(ctx, `SELECT count(*) FROM notification_intents ni JOIN cancellation_escalation_work ew ON ew.id=ni.escalation_work_id WHERE ew.review_id=$1 AND ni.status='cancelled'`, receipt.ID).Scan(&intentCount); err != nil || intentCount != 1 {
		t.Fatalf("acknowledgment did not cancel unsent intent: %d %v", intentCount, err)
	}
	if list := call("GET", "/api/cancellation-reviews", "", reception, "", 200); !strings.Contains(list, `"escalationWorkState":"acknowledged"`) || !strings.Contains(list, `"ownerId":"`+receipt.RequesterID+`"`) || !strings.Contains(list, `"receiverId":"`+receiverID+`"`) {
		t.Fatalf("acknowledgment changed ownership or offer: %s", list)
	}
	summary := func() map[string]int {
		t.Helper()
		var counts map[string]int
		body := call("GET", "/api/scheduling/cancellation-summary", "", admin, "", 200)
		if err := json.Unmarshal([]byte(body), &counts); err != nil {
			t.Fatalf("invalid cancellation summary %s: %v", body, err)
		}
		return counts
	}
	beforeAcceptance := summary()
	accepted := call("POST", action, `{"action":"accepted","detail":"Accepted","expectedRevision":6}`, receiver, "accept", 201)
	if after := summary(); after["open"] != beforeAcceptance["open"] || after["overdue"] != beforeAcceptance["overdue"] {
		t.Fatalf("accepting an unresolved review changed summary: before %v after %v", beforeAcceptance, after)
	}
	call("POST", action, `{"action":"resolved","detail":"Reviewed","expectedRevision":7}`, reception, "bad-resolve", 403)
	// Two decisions from the same view must not both commit.
	results := make(chan int, 2)
	for _, key := range []string{"resolve-a", "resolve-b"} {
		go func(key string) {
			r := httptest.NewRequest("POST", action, strings.NewReader(`{"action":"resolved","detail":"Downstream review complete","expectedRevision":7}`)).WithContext(ctx)
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Demo-Instance", instance)
			r.Header.Set("Idempotency-Key", key)
			r.Header.Set("X-CSRF-Token", csrfToken(receiver))
			r.AddCookie(staffSessionCookie(receiver))
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			results <- w.Code
		}(key)
	}
	firstCode, secondCode := <-results, <-results
	if !((firstCode == 201 && secondCode == 409) || (firstCode == 409 && secondCode == 201)) {
		t.Fatalf("concurrent actions returned %d and %d", firstCode, secondCode)
	}
	if after := summary(); after["open"] != beforeAcceptance["open"]-1 {
		t.Fatalf("resolving review did not reduce open summary: before %v after %v", beforeAcceptance, after)
	}
	if replay := call("POST", action, `{"action":"accepted","detail":"Accepted","expectedRevision":6}`, receiver, "accept", 200); replay != accepted {
		t.Fatal("action receipt changed after resolution")
	}
	if err = db.QueryRow(ctx, `SELECT count(*) FROM cancellation_escalation_work WHERE review_id=$1`, receipt.ID).Scan(&workCount); err != nil || workCount != 1 {
		t.Fatalf("resolved work history lost: %d %v", workCount, err)
	}
	if list := call("GET", "/api/cancellation-reviews", "", reception, "", 200); strings.Contains(list, fmt.Sprintf(`"id":%d`, receipt.ID)) {
		t.Fatalf("resolved review remains open: %s", list)
	}
	history := call("GET", fmt.Sprintf("/api/cancellation-reviews/%d/events", receipt.ID), "", reception, "", 200)
	if !strings.Contains(history, `"action":"unavailable"`) || !strings.Contains(history, `"action":"resolved"`) {
		t.Fatalf("missing history: %s", history)
	}
	var events []struct {
		Action             string  `json:"action"`
		Detail             string  `json:"detail"`
		AffectedReceiverID *string `json:"affectedReceiverId"`
	}
	if err := json.Unmarshal([]byte(history), &events); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, event := range events {
		if event.Detail == "Legacy result" && event.AffectedReceiverID != nil {
			t.Fatal("legacy receiver must remain unknown")
		}
		if event.Action == "offered" || event.Detail == "Not available" || event.Action == "accepted" {
			if event.AffectedReceiverID == nil || *event.AffectedReceiverID != receiverID {
				t.Fatalf("missing affected receiver: %+v", event)
			}
			seen[event.Action] = true
		}
	}
	if !seen["offered"] || !seen["unavailable"] || !seen["accepted"] {
		t.Fatalf("missing offer history: %s", history)
	}
	call("GET", "/api/cancellation-reviews", "", "", "", 401)
	var status string
	if err = db.QueryRow(ctx, `SELECT status FROM appointments WHERE id=$1`, appointmentID).Scan(&status); err != nil || status != "handed_off" {
		t.Fatalf("review changed appointment: %s %v", status, err)
	}
}
