package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func checkSharedTasks(t *testing.T, ctx context.Context, db *pgxpool.Pool, staff app, reception, admin, instance string) {
	t.Helper()
	const issuer = "https://schedule-fixture.invalid"
	for _, subject := range []string{"task-receiver", "task-escalator"} {
		if _, err := db.Exec(ctx, `INSERT INTO staff_accounts(issuer,subject) VALUES($1,$2)`, issuer, subject); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(ctx, `INSERT INTO staff_grants(staff_id,facility_id,role) SELECT a.id,f.id,'receptionist' FROM staff_accounts a CROSS JOIN staff_facility f WHERE a.issuer=$1 AND a.subject=$2`, issuer, subject); err != nil {
			t.Fatal(err)
		}
	}
	id := func(subject string) string {
		var s string
		if err := db.QueryRow(ctx, `SELECT id::text FROM staff_accounts WHERE issuer=$1 AND subject=$2`, issuer, subject).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	session := func(subject string) string {
		tok, err := staff.createStaffSession(ctx, issuer, subject)
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	owner, receiver, escalator := id("reception"), id("task-receiver"), id("task-escalator")
	receiverTok, escalatorTok := session("task-receiver"), session("task-escalator")

	handler := staff.routes()
	call := func(method, path, body, token, key string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Demo-Instance", instance)
		r.Header.Set("Idempotency-Key", key)
		r.AddCookie(staffSessionCookie(token))
		r.Header.Set("X-CSRF-Token", csrfToken(token))
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s got %d want %d: %s", method, path, w.Code, want, w.Body)
		}
		return w.Body.String()
	}
	parse := func(body string) workTask {
		t.Helper()
		var task workTask
		if err := json.Unmarshal([]byte(body), &task); err != nil {
			t.Fatal(err)
		}
		return task
	}
	intents := func(path, token string) []notificationIntent {
		t.Helper()
		var out []notificationIntent
		if err := json.Unmarshal([]byte(call("GET", path, "", token, "", 200)), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	taskList := func(path, token string) []workTask {
		t.Helper()
		var out []workTask
		if err := json.Unmarshal([]byte(call("GET", path, "", token, "", 200)), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	future, past := time.Now().Add(48*time.Hour).UTC().Format(time.RFC3339), time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	newTask := func(key, escalation, due string) workTask {
		t.Helper()
		esc := "null"
		if escalation != "" {
			esc = fmt.Sprintf("%q", escalation)
		}
		return parse(call("POST", "/api/tasks", fmt.Sprintf(`{"kind":"callback","title":"Call back about a moved visit","dueAt":%q,"escalationStaffId":%s}`, due, esc), reception, key, 201))
	}
	// Publication requires a scheduling grant, is idempotent, and changes only
	// future implicit deadlines. Explicit deadlines and replay remain stable.
	policyPath := "/api/task-due-policies"
	call("POST", policyPath, `{"kind":"callback","minutes":7}`, reception, "policy-denied", 403)
	call("POST", policyPath, `{"kind":"callback","minutes":0}`, admin, "policy-invalid", 400)
	call("POST", policyPath, `{"kind":"callback","minutes":7}`, admin, "policy-seven", 201)
	call("POST", policyPath, `{"kind":"callback","minutes":7}`, admin, "policy-seven", 200)
	call("POST", policyPath, `{"kind":"callback","minutes":8}`, admin, "policy-seven", 409)
	implicitBody := `{"kind":"callback","title":"Policy deadline"}`
	beforePolicyTask := time.Now()
	policyTask := parse(call("POST", "/api/tasks", implicitBody, reception, "policy-task", 201))
	if policyTask.DueAt.Before(beforePolicyTask.Add(6*time.Minute)) || policyTask.DueAt.After(time.Now().Add(8*time.Minute)) {
		t.Fatalf("unexpected policy deadline: %v", policyTask.DueAt)
	}
	call("POST", policyPath, `{"kind":"callback","minutes":240}`, admin, "policy-restore", 201)
	replayed := parse(call("POST", "/api/tasks", implicitBody, reception, "policy-task", 200))
	if replayed.ID != policyTask.ID || !replayed.DueAt.Equal(policyTask.DueAt) {
		t.Fatal("policy change altered replayed task")
	}

	closePath := fmt.Sprintf("/api/tasks/%d/actions", policyTask.ID)
	closeBody := fmt.Sprintf(`{"action":"cancel","expectedVersion":%d,"note":"Fixture complete"}`, policyTask.Version)
	closed := call("POST", closePath, closeBody, reception, "policy-task-close", 201)
	if replay := call("POST", closePath, closeBody, reception, "policy-task-close", 200); replay != closed {
		t.Fatal("task cancellation replay changed")
	}

	act := func(task workTask, token, key, action, extra string, want int) string {
		t.Helper()
		return call("POST", fmt.Sprintf("/api/tasks/%d/actions", task.ID), fmt.Sprintf(`{"action":%q,"expectedVersion":%d%s}`, action, task.Version, extra), token, key, want)
	}
	attempt := func(n notificationIntent, outcome, key string, want int) notificationIntent {
		t.Helper()
		var out notificationIntent
		body := call("POST", fmt.Sprintf("/api/task-notifications/%d/attempts", n.ID), fmt.Sprintf(`{"outcome":%q,"reviewCycle":%d}`, outcome, n.ReviewCycle), reception, key, want)
		if want < 300 {
			if err := json.Unmarshal([]byte(body), &out); err != nil {
				t.Fatal(err)
			}
		}
		return out
	}

	// Creation.
	call("POST", "/api/tasks", fmt.Sprintf(`{"kind":"callback","title":"x","dueAt":%q}`, future), admin, "t-admin", 403)
	call("POST", "/api/tasks", fmt.Sprintf(`{"kind":"chat","title":"x","dueAt":%q}`, future), reception, "t-kind", 400)
	call("POST", "/api/tasks", `{"kind":"callback","title":"x","dueAt":"soon"}`, reception, "t-due", 400)
	call("POST", "/api/tasks", fmt.Sprintf(`{"kind":"callback","title":"  ","dueAt":%q}`, future), reception, "t-title", 400)
	call("POST", "/api/tasks", fmt.Sprintf(`{"kind":"callback","title":"x","dueAt":%q,"appointmentId":999999}`, future), reception, "t-appt", 404)
	call("POST", "/api/tasks", fmt.Sprintf(`{"kind":"callback","title":"x","dueAt":%q,"escalationStaffId":"nope"}`, future), reception, "t-esc-bad", 400)
	call("POST", "/api/tasks", fmt.Sprintf(`{"kind":"callback","title":"x","dueAt":%q,"escalationStaffId":%q}`, future, owner), reception, "t-esc-self", 409)
	first := call("POST", "/api/tasks", fmt.Sprintf(`{"kind":"callback","title":"Call back about a moved visit","dueAt":%q,"escalationStaffId":%q}`, future, escalator), reception, "t-1", 201)
	if replay := call("POST", "/api/tasks", fmt.Sprintf(`{"kind":"callback","title":"Call back about a moved visit","dueAt":%q,"escalationStaffId":%q}`, future, escalator), reception, "t-1", 200); replay != first {
		t.Fatal("task replay changed")
	}
	call("POST", "/api/tasks", fmt.Sprintf(`{"kind":"callback","title":"Another","dueAt":%q}`, future), reception, "t-1", 409)
	task := parse(first)
	// Evidence is immutable and retry-safe, and does not change ownership or status.
	evidencePath := fmt.Sprintf("/api/tasks/%d/evidence", task.ID)
	upload := func(token, key, title, content string, want int) string {
		t.Helper()
		r := httptest.NewRequest("POST", evidencePath, strings.NewReader(content)).WithContext(ctx)
		r.Header.Set("Content-Type", "application/pdf")
		r.Header.Set("X-Attachment-Title", title)
		r.Header.Set("Demo-Instance", instance)
		r.Header.Set("Idempotency-Key", key)
		r.Header.Set("X-CSRF-Token", csrfToken(token))
		r.AddCookie(staffSessionCookie(token))
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("evidence upload got %d want %d: %s", w.Code, want, w.Body)
		}
		return w.Body.String()
	}
	upload(receiverTok, "evidence-forbidden", "Proof", "%PDF-synthetic", 403)
	upload(reception, "evidence-invalid", "Proof", "not a PDF", 400)
	firstEvidence := upload(reception, "evidence-one", "Proof", "%PDF-synthetic", 201)
	if replay := upload(reception, "evidence-one", "Proof", "%PDF-synthetic", 200); replay != firstEvidence {
		t.Fatal("evidence replay changed")
	}
	upload(reception, "evidence-one", "Changed", "%PDF-synthetic", 409)
	upload(reception, "evidence-oversize", "Proof", "%PDF-"+strings.Repeat("x", maxTaskEvidenceSize), 413)
	concurrentStatuses := make(chan int, 2)
	for i := 0; i < 2; i++ {
		go func() {
			r := httptest.NewRequest("POST", evidencePath, strings.NewReader("%PDF-concurrent")).WithContext(ctx)
			r.Header.Set("Content-Type", "application/pdf")
			r.Header.Set("X-Attachment-Title", "Concurrent")
			r.Header.Set("Demo-Instance", instance)
			r.Header.Set("Idempotency-Key", "evidence-concurrent")
			r.Header.Set("X-CSRF-Token", csrfToken(reception))
			r.AddCookie(staffSessionCookie(reception))
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			concurrentStatuses <- w.Code
		}()
	}
	firstStatus, secondStatus := <-concurrentStatuses, <-concurrentStatuses
	if !((firstStatus == 201 && secondStatus == 200) || (firstStatus == 200 && secondStatus == 201)) {
		t.Fatalf("concurrent evidence replay: %d and %d", firstStatus, secondStatus)
	}
	var evidenceCount int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM task_evidence_attachments WHERE task_id=$1 AND request_key='evidence-concurrent'`, task.ID).Scan(&evidenceCount); err != nil || evidenceCount != 1 {
		t.Fatalf("concurrent evidence count=%d err=%v", evidenceCount, err)
	}
	var evidence struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal([]byte(firstEvidence), &evidence); err != nil {
		t.Fatal(err)
	}
	if body := call("GET", fmt.Sprintf("%s/%d", evidencePath, evidence.ID), "", reception, "", 200); body != "%PDF-synthetic" {
		t.Fatalf("incorrect evidence content: %q", body)
	}
	call("GET", fmt.Sprintf("%s/%d", evidencePath, evidence.ID+1000000), "", reception, "", 404)
	if _, err := db.Exec(ctx, `UPDATE task_evidence_attachments SET title='changed' WHERE id=$1`, evidence.ID); err == nil {
		t.Fatal("evidence was mutable")
	}
	if found := taskList("/api/tasks?title=MOVED", reception); len(found) != 1 || found[0].ID != task.ID {
		t.Fatalf("case-insensitive task title search: %+v", found)
	}
	if found := taskList("/api/tasks?title=%25", reception); len(found) != 0 {
		t.Fatalf("title search must treat percent literally: %+v", found)
	}
	call("GET", "/api/tasks?taskId=invalid", "", reception, "", 400)
	if found := taskList(fmt.Sprintf("/api/tasks?status=completed&taskId=%d", task.ID), reception); len(found) != 1 || found[0].ID != task.ID {
		t.Fatalf("task lookup must ignore the status filter: %+v", found)
	}
	if found := taskList(fmt.Sprintf("/api/tasks?mine=1&taskId=%d", task.ID), receiverTok); len(found) != 0 {
		t.Fatalf("task lookup must respect the mine filter: %+v", found)
	}
	if task.OwnerStaffID != owner || task.OriginStaffID != owner || task.Version != 1 || task.Status != "open" || task.Overdue {
		t.Fatalf("new task %+v", task)
	}
	if mine := taskList("/api/tasks?mine=1", receiverTok); len(mine) != 0 {
		t.Fatalf("unrelated staff sees another's work as theirs: %+v", mine)
	}
	if mine := taskList("/api/tasks?mine=1", reception); len(mine) != 1 || mine[0].ID != task.ID {
		t.Fatalf("owner list %+v", mine)
	}

	// Offering the task: ownership stays put until the receiver accepts.
	act(task, receiverTok, "t-h-nonowner", "handoff", fmt.Sprintf(`,"targetStaffId":%q`, escalator), 403)
	stale := task
	stale.Version = 9
	act(stale, reception, "t-h-stale", "handoff", fmt.Sprintf(`,"targetStaffId":%q`, receiver), 409)
	act(task, reception, "t-h-self", "handoff", fmt.Sprintf(`,"targetStaffId":%q`, owner), 409)
	act(task, reception, "t-h-none", "handoff", ``, 400)
	act(task, reception, "t-h-bad", "handoff", `,"targetStaffId":"not-a-uuid"`, 400)
	var adminStaff string
	if err := db.QueryRow(ctx, `SELECT a.id::text FROM staff_accounts a JOIN staff_grants g ON g.staff_id=a.id WHERE g.role<>'receptionist' LIMIT 1`).Scan(&adminStaff); err == nil {
		act(task, reception, "t-h-role", "handoff", fmt.Sprintf(`,"targetStaffId":%q`, adminStaff), 409)
	}
	offered := act(task, reception, "t-h-1", "handoff", fmt.Sprintf(`,"targetStaffId":%q`, receiver), 201)
	if replay := act(task, reception, "t-h-1", "handoff", fmt.Sprintf(`,"targetStaffId":%q`, receiver), 200); replay != offered {
		t.Fatal("handoff replay changed")
	}
	act(task, reception, "t-h-1", "handoff", fmt.Sprintf(`,"targetStaffId":%q`, escalator), 409)
	changedVersion := task
	changedVersion.Version++
	act(changedVersion, reception, "t-h-1", "handoff", fmt.Sprintf(`,"targetStaffId":%q`, receiver), 409)
	task = parse(offered)
	if task.OwnerStaffID != owner || task.PendingOwnerID == nil || *task.PendingOwnerID != receiver || task.Version != 2 {
		t.Fatalf("offer %+v", task)
	}
	act(task, reception, "t-h-2", "handoff", fmt.Sprintf(`,"targetStaffId":%q`, escalator), 409)
	queued := intents(fmt.Sprintf("/api/tasks/%d/notifications", task.ID), reception)
	if len(queued) != 1 || queued[0].State != "queued" || queued[0].RecipientID != receiver || queued[0].Purpose != "handoff_offered" {
		t.Fatalf("intent %+v", queued)
	}
	if mine := intents("/api/task-notifications", receiverTok); len(mine) != 0 {
		t.Fatalf("undelivered intent appeared in recipient inbox: %+v", mine)
	}

	// Delivery trouble never closes or moves the work.
	n := queued[0]
	call("POST", fmt.Sprintf("/api/task-notifications/%d/acknowledge", n.ID), "", receiverTok, "", 409)
	call("POST", fmt.Sprintf("/api/task-notifications/%d/attempts", n.ID), fmt.Sprintf(`{"outcome":"delivered","reviewCycle":%d}`, n.ReviewCycle), receiverTok, "n-unauthorized", 403)
	if current := intents(fmt.Sprintf("/api/tasks/%d/notifications", task.ID), reception); len(current) != 1 || current[0].State != "queued" {
		t.Fatalf("unauthorized report changed notification: %+v", current)
	}
	for i := 1; i <= 2; i++ {
		if n = attempt(n, "failed", fmt.Sprintf("n-fail-%d", i), 201); n.State != "queued" || n.Attempts != i {
			t.Fatalf("after failure %d: %+v", i, n)
		}
	}
	if replay := attempt(n, "failed", "n-fail-2", 200); replay.Attempts != 2 {
		t.Fatalf("attempt replay counted twice: %+v", replay)
	}
	call("POST", fmt.Sprintf("/api/task-notifications/%d/attempts", n.ID), fmt.Sprintf(`{"outcome":"sent","reviewCycle":%d}`, n.ReviewCycle), reception, "n-fail-2", 409)
	if n = attempt(n, "failed", "n-fail-3", 201); n.State != "review" || n.Attempts != 3 {
		t.Fatalf("not in review: %+v", n)
	}
	attempt(n, "delivered", "n-in-review", 409)
	if review := intents("/api/task-notification-review", reception); len(review) != 1 || review[0].ID != n.ID {
		t.Fatalf("owner review queue %+v", review)
	}
	if review := intents("/api/task-notification-review", receiverTok); len(review) != 0 {
		t.Fatalf("receiver should not own the review: %+v", review)
	}
	if mine := taskList("/api/tasks?mine=1", reception); len(mine) != 1 || mine[0].Status != "open" || mine[0].OwnerStaffID != owner {
		t.Fatalf("task moved while delivery failed: %+v", mine)
	}
	path := fmt.Sprintf("/api/task-notifications/%d/requeue", n.ID)
	body := fmt.Sprintf(`{"reviewCycle":%d}`, n.ReviewCycle)
	call("POST", path, body, receiverTok, "rq-other", 403)
	call("POST", fmt.Sprintf("/api/task-notifications/%d/acknowledge", n.ID), "", receiverTok, "", 409)
	var requeued notificationIntent
	firstRequeue := call("POST", path, body, reception, "rq-1", 200)
	if err := json.Unmarshal([]byte(firstRequeue), &requeued); err != nil || requeued.State != "queued" || requeued.Attempts != 0 || requeued.ReviewCycle != n.ReviewCycle+1 {
		t.Fatalf("requeue %+v %v", requeued, err)
	}
	call("POST", path, body, reception, "rq-1", 200)
	call("POST", path, body, reception, "rq-new", 409)
	call("POST", path, fmt.Sprintf(`{"reviewCycle":%d}`, requeued.ReviewCycle), reception, "rq-1", 409)
	for i := 1; i <= 3; i++ {
		requeued = attempt(requeued, "failed", fmt.Sprintf("n-second-%d", i), 201)
	}
	if requeued.State != "review" {
		t.Fatal("second review missing")
	}
	call("POST", path, body, reception, "rq-1", 200)
	call("POST", path, body, reception, "rq-stale", 409)
	if current := intents("/api/task-notification-review", reception); len(current) != 1 || current[0].ReviewCycle != requeued.ReviewCycle {
		t.Fatal("stale retry changed later review")
	}
	if err := json.Unmarshal([]byte(call("POST", path, fmt.Sprintf(`{"reviewCycle":%d}`, requeued.ReviewCycle), reception, "rq-2", 200)), &requeued); err != nil {
		t.Fatal(err)
	}
	// A delayed report from the first cycle cannot affect the fresh queue.
	attempt(n, "failed", "n-stale-cycle", 409)
	if current := intents(fmt.Sprintf("/api/tasks/%d/notifications", task.ID), reception); current[0].Attempts != 0 || current[0].ReviewCycle != requeued.ReviewCycle {
		t.Fatal("stale attempt changed the current cycle")
	}
	// Repeated and out-of-order reports are recorded but never move state backwards.
	n = attempt(requeued, "sent", "n-sent-1", 201)
	n = attempt(n, "sent", "n-sent-2", 201)
	n = attempt(n, "delivered", "n-del-1", 201)
	if n = attempt(n, "failed", "n-late-fail", 201); n.State != "delivered" || n.Attempts != 0 {
		t.Fatalf("late failure changed a delivered notification: %+v", n)
	}
	if n = attempt(n, "sent", "n-late-sent", 201); n.State != "delivered" {
		t.Fatalf("late sent report moved state back: %+v", n)
	}
	call("POST", fmt.Sprintf("/api/task-notifications/%d/acknowledge", n.ID), "", reception, "", 403)

	// Only the accountable owner can escalate a pending offer.
	act(task, receiverTok, "t-esc-nonowner", "escalate", ``, 403)
	// The receiver goes away. The owner stays accountable and the escalation contact is told.
	if now := parse(act(task, reception, "t-esc-1", "escalate", ``, 201)); now.OwnerStaffID != owner || now.EscalatedAt == nil || now.Version != 3 || now.PendingOwnerID == nil {
		t.Fatalf("escalation %+v", now)
	} else {
		task = now
	}
	act(task, reception, "t-esc-2", "escalate", ``, 409)
	if all := intents(fmt.Sprintf("/api/tasks/%d/notifications", task.ID), reception); len(all) != 2 || all[1].Purpose != "escalated" || all[1].RecipientID != escalator || all[1].State != "queued" {
		t.Fatalf("escalation intent %+v", all)
	}
	if _, err := db.Exec(ctx, `UPDATE staff_accounts SET enabled=false WHERE id=$1::text::uuid`, receiver); err != nil {
		t.Fatal(err)
	}
	act(task, receiverTok, "t-acc-gone", "accept", ``, 401)
	act(task, reception, "t-esc-cant", "accept", ``, 403)
	// The escalation contact acknowledges, which is not the same as taking the work.
	var ack notificationIntent
	escalationIntent := intents(fmt.Sprintf("/api/tasks/%d/notifications", task.ID), reception)[1]
	attempt(escalationIntent, "delivered", "n-esc-delivered", 201)
	escIntent := intents("/api/task-notifications", escalatorTok)
	if len(escIntent) != 1 {
		t.Fatalf("escalator inbox %+v", escIntent)
	}
	if err := json.Unmarshal([]byte(call("POST", fmt.Sprintf("/api/task-notifications/%d/acknowledge", escIntent[0].ID), "", escalatorTok, "", 200)), &ack); err != nil || ack.State != "acknowledged" {
		t.Fatalf("ack %+v %v", ack, err)
	}
	call("POST", fmt.Sprintf("/api/task-notifications/%d/acknowledge", escIntent[0].ID), "", escalatorTok, "", 200)
	if open := taskList("/api/tasks", reception); len(open) != 1 || open[0].OwnerStaffID != owner || open[0].Status != "open" {
		t.Fatalf("acknowledgement changed the task: %+v", open)
	}
	// The owner withdraws the unanswered offer, then offers it to the escalation contact, who accepts.
	act(task, receiverTok, "t-w-gone", "withdraw", ``, 401)
	act(task, escalatorTok, "t-w-other", "withdraw", ``, 403)
	task = parse(act(task, reception, "t-w-1", "withdraw", ``, 201))
	withdrawn := intents(fmt.Sprintf("/api/tasks/%d/notifications", task.ID), reception)[0]
	if withdrawn.State != "cancelled" {
		t.Fatalf("withdrawn offer still active: %+v", withdrawn)
	}
	attempt(withdrawn, "failed", "n-withdrawn", 409)
	if task.PendingOwnerID != nil || task.OwnerStaffID != owner || task.Version != 4 {
		t.Fatalf("withdraw %+v", task)
	}
	act(task, reception, "t-h-gone", "handoff", fmt.Sprintf(`,"targetStaffId":%q`, receiver), 409) // disabled receiver
	task = parse(act(task, reception, "t-h-esc", "handoff", fmt.Sprintf(`,"targetStaffId":%q`, escalator), 201))
	act(task, reception, "t-acc-wrong", "accept", ``, 403)
	task = parse(act(task, escalatorTok, "t-acc-1", "accept", ``, 201))
	if task.OwnerStaffID != escalator || task.PendingOwnerID != nil || task.Version != 6 || task.OriginStaffID != owner {
		t.Fatalf("accept %+v", task)
	}
	for _, in := range intents(fmt.Sprintf("/api/tasks/%d/notifications", task.ID), reception) {
		if in.Purpose == "handoff_offered" && in.RecipientID == escalator && in.State != "actioned" {
			t.Fatalf("accepted offer still open: %+v", in)
		}
	}
	act(task, reception, "t-c-former", "complete", `,"note":"done"`, 403)
	act(task, escalatorTok, "t-c-blank", "complete", ``, 400)
	done := parse(act(task, escalatorTok, "t-c-1", "complete", `,"note":"Patient reached and rebooked."`, 201))
	upload(escalatorTok, "evidence-closed", "Proof", "%PDF-synthetic", 409)
	upload(reception, "evidence-one", "Proof", "%PDF-synthetic", 200)
	if done.Status != "completed" || done.Evidence == nil || *done.Evidence != "Patient reached and rebooked." {
		t.Fatalf("completed %+v", done)
	}
	for _, in := range intents(fmt.Sprintf("/api/tasks/%d/notifications", task.ID), reception) {
		if in.State != "actioned" && in.State != "cancelled" {
			t.Fatalf("closed task has active notification: %+v", in)
		}
	}
	act(done, escalatorTok, "t-c-again", "cancel", `,"note":"x"`, 409)

	// Declining leaves the owner accountable; escalation needs a reason and a contact.
	b := newTask("t-b", escalator, future)
	b = parse(act(b, reception, "t-b-h", "handoff", fmt.Sprintf(`,"targetStaffId":%q`, escalator), 201))
	bIntent := intents(fmt.Sprintf("/api/tasks/%d/notifications", b.ID), reception)[0]
	for i := 1; i <= 3; i++ {
		bIntent = attempt(bIntent, "failed", fmt.Sprintf("n-decline-%d", i), 201)
	}
	if bIntent.State != "review" {
		t.Fatal("expected notification review")
	}
	b = parse(act(b, escalatorTok, "t-b-d", "decline", ``, 201))
	if after := intents(fmt.Sprintf("/api/tasks/%d/notifications", b.ID), reception); after[0].State != "actioned" {
		t.Fatal("answered offer remained in review")
	}
	if b.OwnerStaffID != owner || b.PendingOwnerID != nil {
		t.Fatalf("decline %+v", b)
	}
	act(b, reception, "t-b-e", "escalate", ``, 409) // not overdue, nothing pending
	late := newTask("t-late", escalator, past)
	if found := taskList("/api/tasks?overdue=1", reception); len(found) != 1 || found[0].ID != late.ID {
		t.Fatalf("overdue filter: %+v", found)
	}
	if !late.Overdue {
		t.Fatal("past due task not marked overdue")
	}
	late = parse(act(late, reception, "t-late-e", "escalate", ``, 201))
	noContact := newTask("t-nocontact", "", past)
	act(noContact, reception, "t-nc-e", "escalate", ``, 409)
	act(b, escalatorTok, "t-b-cancel-other", "cancel", `,"note":"x"`, 403)
	act(b, reception, "t-b-cancel-blank", "cancel", ``, 400)
	if c := parse(act(b, reception, "t-b-cancel", "cancel", `,"note":"No longer needed."`, 201)); c.Status != "cancelled" {
		t.Fatalf("cancel %+v", c)
	}

	// Recovery keeps the owner and history, retires the old intent and permits a new escalation.
	if _, err := db.Exec(ctx, `UPDATE staff_accounts SET enabled=true WHERE id=$1::text::uuid`, receiver); err != nil {
		t.Fatal(err)
	}
	receiverTok = session("task-receiver")
	recovery := newTask("t-recovery", escalator, past)
	beforeEscalate := recovery
	recovery = parse(act(recovery, reception, "t-recovery-esc", "escalate", ``, 201))
	act(beforeEscalate, reception, "t-recovery-esc", "escalate", ``, 200)
	extra := fmt.Sprintf(`,"targetStaffId":%q`, receiver)
	act(recovery, receiverTok, "t-recovery-denied", "change_escalation", extra, 403)
	old := recovery
	recovery = parse(act(recovery, reception, "t-recovery-change", "change_escalation", extra, 201))
	// Creation retries compare the original request, not the mutable contact.
	replayBody := fmt.Sprintf(`{"kind":"callback","title":"Call back about a moved visit","dueAt":%q,"escalationStaffId":%q}`, past, escalator)
	replay := parse(call("POST", "/api/tasks", replayBody, reception, "t-recovery", 200))
	if replay.ID != recovery.ID || replay.EscalationStaffID == nil || *replay.EscalationStaffID != receiver {
		t.Fatalf("creation replay returned wrong current task: %+v", replay)
	}
	changedBody := fmt.Sprintf(`{"kind":"callback","title":"Call back about a moved visit","dueAt":%q,"escalationStaffId":%q}`, past, receiver)
	call("POST", "/api/tasks", changedBody, reception, "t-recovery", 409)
	act(old, reception, "t-recovery-change", "change_escalation", extra, 200)
	act(old, reception, "t-recovery-stale", "change_escalation", extra, 409)
	if recovery.OwnerStaffID != owner || recovery.EscalatedAt != nil || recovery.EscalationStaffID == nil || *recovery.EscalationStaffID != receiver {
		t.Fatalf("recovery %+v", recovery)
	}
	if got := intents(fmt.Sprintf("/api/tasks/%d/notifications", recovery.ID), reception); len(got) != 1 || got[0].State != "cancelled" {
		t.Fatalf("old intent %+v", got)
	}
	recovery = parse(act(recovery, reception, "t-recovery-new-esc", "escalate", ``, 201))
	if got := intents(fmt.Sprintf("/api/tasks/%d/notifications", recovery.ID), reception); len(got) != 2 || got[1].RecipientID != receiver || got[1].State != "queued" {
		t.Fatalf("replacement intent %+v", got)
	}

	// Unavailable recipients exhaust bounded in-app delivery retries without
	// changing ownership. Requeue starts a new cycle and delivers only once.
	delivery := intents(fmt.Sprintf("/api/tasks/%d/notifications", recovery.ID), reception)[1]
	if _, err := db.Exec(ctx, `UPDATE staff_accounts SET enabled=false WHERE id=$1::uuid`, receiver); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 3; i++ {
		if _, err := db.Exec(ctx, `UPDATE task_notifications SET updated_at=clock_timestamp()-interval '1 minute' WHERE id=$1`, delivery.ID); err != nil {
			t.Fatal(err)
		}
		for j := 0; j < 50; j++ {
			processed, err := staff.deliverTaskInbox(ctx)
			if err != nil || !processed {
				t.Fatalf("delivery worker: processed=%v err=%v", processed, err)
			}
			delivery = intents(fmt.Sprintf("/api/tasks/%d/notifications", recovery.ID), reception)[1]
			if delivery.Attempts == i {
				break
			}
		}
		if delivery.Attempts != i {
			t.Fatalf("attempt %d: %+v", i, delivery)
		}
	}
	if delivery.State != "review" || taskList(fmt.Sprintf("/api/tasks?taskId=%d", recovery.ID), reception)[0].OwnerStaffID != owner {
		t.Fatalf("failed delivery changed ownership or missed review: %+v", delivery)
	}
	if _, err := db.Exec(ctx, `UPDATE staff_accounts SET enabled=true WHERE id=$1::uuid`, receiver); err != nil {
		t.Fatal(err)
	}
	call("POST", fmt.Sprintf("/api/task-notifications/%d/requeue", delivery.ID), fmt.Sprintf(`{"reviewCycle":%d}`, delivery.ReviewCycle), reception, "worker-requeue", 200)
	if _, err := db.Exec(ctx, `UPDATE task_notifications SET updated_at=clock_timestamp()-interval '1 minute' WHERE id=$1`, delivery.ID); err != nil {
		t.Fatal(err)
	}
	for j := 0; j < 50; j++ {
		processed, err := staff.deliverTaskInbox(ctx)
		if err != nil || !processed {
			t.Fatalf("requeued delivery: processed=%v err=%v", processed, err)
		}
		delivery = intents(fmt.Sprintf("/api/tasks/%d/notifications", recovery.ID), reception)[1]
		if delivery.State == "delivered" {
			break
		}
	}
	var delivered int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM task_inbox_delivery_attempts WHERE intent_id=$1 AND outcome='delivered'`, delivery.ID).Scan(&delivered); err != nil || delivery.State != "delivered" || delivered != 1 {
		t.Fatalf("in-app delivery: %+v, count=%d, err=%v", delivery, delivered, err)
	}

	// Multiple delivery workers must not duplicate an inbox delivery or alter
	// accountability, even when they pick up the same pending offer.
	concurrent := newTask("t-worker-race", escalator, future)
	concurrent = parse(act(concurrent, reception, "t-worker-race-offer", "handoff", fmt.Sprintf(`,"targetStaffId":%q`, receiver), 201))
	raceIntent := intents(fmt.Sprintf("/api/tasks/%d/notifications", concurrent.ID), reception)[0]
	if _, err := db.Exec(ctx, `UPDATE task_notifications SET updated_at=clock_timestamp()-interval '1 minute' WHERE id=$1`, raceIntent.ID); err != nil {
		t.Fatal(err)
	}
	var deliveryWorkers sync.WaitGroup
	for i := 0; i < 8; i++ {
		deliveryWorkers.Add(1)
		go func() {
			defer deliveryWorkers.Done()
			for j := 0; j < 50; j++ {
				processed, err := staff.deliverTaskInbox(ctx)
				if err != nil {
					t.Errorf("concurrent delivery: %v", err)
					return
				}
				if !processed {
					return
				}
			}
		}()
	}
	deliveryWorkers.Wait()
	raceCurrent := taskList(fmt.Sprintf("/api/tasks?taskId=%d", concurrent.ID), reception)[0]
	raceIntent = intents(fmt.Sprintf("/api/tasks/%d/notifications", concurrent.ID), reception)[0]
	var raceDeliveries int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM task_inbox_delivery_attempts WHERE intent_id=$1 AND outcome='delivered'`, raceIntent.ID).Scan(&raceDeliveries); err != nil || raceDeliveries != 1 || raceIntent.State != "delivered" || raceCurrent.Status != "open" || raceCurrent.OwnerStaffID != owner || raceCurrent.PendingOwnerID == nil || *raceCurrent.PendingOwnerID != receiver {
		t.Fatalf("concurrent delivery changed work or duplicated delivery: task=%+v intent=%+v count=%d err=%v", raceCurrent, raceIntent, raceDeliveries, err)
	}

	// Default deadlines are calculated once; an identical retry must not extend them.
	defaultBody := `{"kind":"handoff","title":"Default deadline"}`
	before := time.Now()
	defaultTask := parse(call("POST", "/api/tasks", defaultBody, reception, "t-default-due", 201))
	if defaultTask.DueAt.Before(before.Add(59*time.Minute)) || defaultTask.DueAt.After(time.Now().Add(61*time.Minute)) {
		t.Fatalf("unexpected default deadline: %v", defaultTask.DueAt)
	}
	if replay := parse(call("POST", "/api/tasks", defaultBody, reception, "t-default-due", 200)); !replay.DueAt.Equal(defaultTask.DueAt) {
		t.Fatal("retry changed default deadline")
	}
	call("POST", "/api/tasks", fmt.Sprintf(`{"kind":"handoff","title":"Default deadline","dueAt":%q}`, defaultTask.DueAt.Format(time.RFC3339Nano)), reception, "t-default-due", 409)

	// Concurrent retries of one creation key produce one task and a successful
	// replay for every caller, including when the deadline is defaulted.
	const createRaceBody = `{"kind":"callback","title":"Concurrent creation"}`
	var createWorkers sync.WaitGroup
	type createResult struct {
		status int
		body   string
	}
	results := make(chan createResult, 8)
	for i := 0; i < cap(results); i++ {
		createWorkers.Add(1)
		go func() {
			defer createWorkers.Done()
			r := httptest.NewRequest("POST", "/api/tasks", strings.NewReader(createRaceBody)).WithContext(ctx)
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Demo-Instance", instance)
			r.Header.Set("Idempotency-Key", "t-concurrent-create")
			r.Header.Set("X-CSRF-Token", csrfToken(reception))
			r.AddCookie(staffSessionCookie(reception))
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			results <- createResult{w.Code, w.Body.String()}
		}()
	}
	createWorkers.Wait()
	close(results)
	var createdID int64
	createdCount := 0
	for result := range results {
		if result.status != 200 && result.status != 201 {
			t.Fatalf("concurrent create returned %d: %s", result.status, result.body)
		}
		if result.status == 201 {
			createdCount++
		}
		got := parse(result.body)
		if createdID == 0 {
			createdID = got.ID
		}
		if got.ID != createdID {
			t.Fatalf("concurrent create produced different tasks: %d and %d", createdID, got.ID)
		}
	}
	if createdCount != 1 {
		t.Fatalf("concurrent create produced %d creations", createdCount)
	}
	call("POST", "/api/tasks", `{"kind":"callback","title":"Different details"}`, reception, "t-concurrent-create", 409)

	// Concurrent timers serialize on the task and create one event and one intent.
	timed := newTask("t-timer", escalator, past)
	var workers sync.WaitGroup
	for i := 0; i < 8; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for j := 0; j < 50; j++ {
				processed, err := staff.escalateDueTask(ctx)
				if err != nil {
					t.Errorf("timer: %v", err)
					return
				}
				if !processed {
					return
				}
			}
		}()
	}
	workers.Wait()
	current := taskList(fmt.Sprintf("/api/tasks?taskId=%d", timed.ID), reception)[0]
	timedIntents := intents(fmt.Sprintf("/api/tasks/%d/notifications", timed.ID), reception)
	if current.Status != "open" || current.OwnerStaffID != owner || current.EscalatedAt == nil || len(timedIntents) != 1 || timedIntents[0].RecipientID != escalator {
		t.Fatalf("timer changed accountability or duplicated notification: task=%+v intents=%+v", current, timedIntents)
	}
	var timerEvents int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM work_task_events WHERE task_id=$1 AND action='automatically_escalated' AND actor_staff_id IS NULL`, timed.ID).Scan(&timerEvents); err != nil || timerEvents != 1 {
		t.Fatalf("timer events=%d err=%v", timerEvents, err)
	}

	// A contact can become unavailable after selection. Manual escalation still
	// records the request and retains the owner and contact for review.
	unavailable := newTask("t-unavailable-escalator", escalator, past)
	if _, err := db.Exec(ctx, `UPDATE staff_accounts SET enabled=false WHERE id=$1::uuid`, escalator); err != nil {
		t.Fatal(err)
	}
	beforeEscalation := unavailable
	unavailable = parse(act(unavailable, reception, "t-unavailable-escalate", "escalate", ``, 201))
	act(beforeEscalation, reception, "t-unavailable-escalate", "escalate", ``, 200)
	unavailableIntents := intents(fmt.Sprintf("/api/tasks/%d/notifications", unavailable.ID), reception)
	if unavailable.Status != "open" || unavailable.OwnerStaffID != owner || unavailable.EscalationStaffID == nil || *unavailable.EscalationStaffID != escalator || unavailable.EscalatedAt == nil || len(unavailableIntents) != 1 || unavailableIntents[0].RecipientID != escalator {
		t.Fatalf("unavailable escalation lost accountability or duplicated intent: task=%+v intents=%+v", unavailable, unavailableIntents)
	}
	if _, err := db.Exec(ctx, `UPDATE staff_accounts SET enabled=true WHERE id=$1::uuid`, escalator); err != nil {
		t.Fatal(err)
	}
	escalatorTok = session("task-escalator")

	t.Run("UnavailableReceiverPreservesAccountabilityAndDeduplicatesNotifications", func(t *testing.T) {
		call := func(method, path, body, token, key string, want int) string {
			t.Helper()
			r := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Demo-Instance", instance)
			r.Header.Set("Idempotency-Key", key)
			r.AddCookie(staffSessionCookie(token))
			r.Header.Set("X-CSRF-Token", csrfToken(token))
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if w.Code != want {
				t.Fatalf("%s %s got %d want %d: %s", method, path, w.Code, want, w.Body)
			}
			return w.Body.String()
		}
		parse := func(body string) workTask {
			t.Helper()
			var task workTask
			if err := json.Unmarshal([]byte(body), &task); err != nil {
				t.Fatal(err)
			}
			return task
		}
		intents := func(path, token string) []notificationIntent {
			t.Helper()
			var result []notificationIntent
			if err := json.Unmarshal([]byte(call("GET", path, "", token, "", 200)), &result); err != nil {
				t.Fatal(err)
			}
			return result
		}
		taskList := func(path, token string) []workTask {
			t.Helper()
			var result []workTask
			if err := json.Unmarshal([]byte(call("GET", path, "", token, "", 200)), &result); err != nil {
				t.Fatal(err)
			}
			return result
		}
		newTask := func(key, escalation, due string) workTask {
			t.Helper()
			body := fmt.Sprintf(`{"kind":"callback","title":"Call back about a moved visit","dueAt":%q,"escalationStaffId":%q}`, due, escalation)
			return parse(call("POST", "/api/tasks", body, reception, key, 201))
		}
		act := func(task workTask, token, key, action, extra string, want int) string {
			t.Helper()
			return call("POST", fmt.Sprintf("/api/tasks/%d/actions", task.ID), fmt.Sprintf(`{"action":%q,"expectedVersion":%d%s}`, action, task.Version, extra), token, key, want)
		}
		attempt := func(n notificationIntent, outcome, key string, want int) notificationIntent {
			t.Helper()
			body := call("POST", fmt.Sprintf("/api/task-notifications/%d/attempts", n.ID), fmt.Sprintf(`{"outcome":%q,"reviewCycle":%d}`, outcome, n.ReviewCycle), reception, key, want)
			var result notificationIntent
			if err := json.Unmarshal([]byte(body), &result); err != nil {
				t.Fatal(err)
			}
			return result
		}
		item := newTask("criterion-unavailable", escalator, future)
		beforeOffer := item
		offerBody := act(beforeOffer, reception, "criterion-offer", "handoff", fmt.Sprintf(`,"targetStaffId":%q`, receiver), 201)
		item = parse(offerBody)
		if replay := act(beforeOffer, reception, "criterion-offer", "handoff", fmt.Sprintf(`,"targetStaffId":%q`, receiver), 200); replay != offerBody {
			t.Fatal("duplicate offer changed its result")
		}
		if _, err := db.Exec(ctx, `UPDATE staff_accounts SET enabled=false WHERE id=$1::uuid`, receiver); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if _, err := db.Exec(ctx, `UPDATE staff_accounts SET enabled=true WHERE id=$1::uuid`, receiver); err != nil {
				t.Error(err)
			}
		})
		list := intents(fmt.Sprintf("/api/tasks/%d/notifications", item.ID), reception)
		if len(list) != 1 {
			t.Fatalf("expected one notification, got %+v", list)
		}
		notice := list[0]
		for i := 1; i <= 3; i++ {
			key := fmt.Sprintf("criterion-failure-%d", i)
			notice = attempt(notice, "failed", key, 201)
			if replay := attempt(notice, "failed", key, 200); replay.Attempts != i {
				t.Fatalf("duplicate failure counted twice: %+v", replay)
			}
		}
		current := taskList(fmt.Sprintf("/api/tasks?taskId=%d", item.ID), reception)
		list = intents(fmt.Sprintf("/api/tasks/%d/notifications", item.ID), reception)
		if len(current) != 1 || current[0].Status != "open" || current[0].OwnerStaffID != owner || current[0].PendingOwnerID == nil || *current[0].PendingOwnerID != receiver || current[0].EscalationStaffID == nil || *current[0].EscalationStaffID != escalator || current[0].Version != item.Version {
			t.Fatalf("accountability changed after delivery failures: %+v", current)
		}
		if len(list) != 1 || list[0].State != "review" || list[0].Attempts != 3 {
			t.Fatalf("failure did not produce exactly one review item: %+v", list)
		}
		for _, token := range []string{reception, escalatorTok} {
			matches := 0
			for _, entry := range intents("/api/task-notification-review", token) {
				if entry.ID == notice.ID {
					matches++
				}
			}
			if matches != 1 {
				t.Fatalf("owner or escalation contact cannot see the review exactly once: %d", matches)
			}
		}
		var events, reports int
		if err := db.QueryRow(ctx, `SELECT count(*) FROM work_task_events WHERE task_id=$1`, item.ID).Scan(&events); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow(ctx, `SELECT count(*) FROM task_notification_attempts WHERE intent_id=$1`, notice.ID).Scan(&reports); err != nil {
			t.Fatal(err)
		}
		if events != item.Version || reports != 3 {
			t.Fatalf("duplicate reports created business effects: events=%d version=%d reports=%d", events, item.Version, reports)
		}

		// Exercise the actual inbox worker on a separate offered task while the
		// receiver is disabled, rather than simulating its delivery reports.
		workerTask := newTask("criterion-worker", escalator, future)
		// Offer creation checks eligibility, so temporarily restore the receiver.
		if _, err := db.Exec(ctx, `UPDATE staff_accounts SET enabled=true WHERE id=$1::uuid`, receiver); err != nil {
			t.Fatal(err)
		}
		workerTask = parse(act(workerTask, reception, "criterion-worker-offer", "handoff", fmt.Sprintf(`,"targetStaffId":%q`, receiver), 201))
		if _, err := db.Exec(ctx, `UPDATE staff_accounts SET enabled=false WHERE id=$1::uuid`, receiver); err != nil {
			t.Fatal(err)
		}
		workerNotices := intents(fmt.Sprintf("/api/tasks/%d/notifications", workerTask.ID), reception)
		if len(workerNotices) != 1 {
			t.Fatalf("expected one worker notification: %+v", workerNotices)
		}
		workerNotice := workerNotices[0]
		for i := 1; i <= 3; i++ {
			if _, err := db.Exec(ctx, `UPDATE task_notifications SET updated_at=clock_timestamp()-interval '1 minute' WHERE id=$1`, workerNotice.ID); err != nil {
				t.Fatal(err)
			}
			for j := 0; j < 100 && workerNotice.Attempts < i; j++ {
				processed, err := staff.deliverTaskInbox(ctx)
				if err != nil || !processed {
					t.Fatalf("worker attempt %d: processed=%v err=%v", i, processed, err)
				}
				workerNotice = intents(fmt.Sprintf("/api/tasks/%d/notifications", workerTask.ID), reception)[0]
			}
			if workerNotice.Attempts != i {
				t.Fatalf("worker did not record attempt %d: %+v", i, workerNotice)
			}
		}
		workerCurrent := taskList(fmt.Sprintf("/api/tasks?taskId=%d", workerTask.ID), reception)
		var workerAttempts int
		if err := db.QueryRow(ctx, `SELECT count(*) FROM task_inbox_delivery_attempts WHERE intent_id=$1 AND outcome='unavailable'`, workerNotice.ID).Scan(&workerAttempts); err != nil {
			t.Fatal(err)
		}
		if len(workerCurrent) != 1 || workerCurrent[0].Status != "open" || workerCurrent[0].OwnerStaffID != owner || workerCurrent[0].PendingOwnerID == nil || *workerCurrent[0].PendingOwnerID != receiver || workerCurrent[0].EscalationStaffID == nil || *workerCurrent[0].EscalationStaffID != escalator || workerCurrent[0].Version != workerTask.Version || workerNotice.State != "review" || workerAttempts != 3 {
			t.Fatalf("worker changed accountability or failed to preserve review: task=%+v notice=%+v attempts=%d", workerCurrent, workerNotice, workerAttempts)
		}
	})

	// The history is complete and append-only.
	var events []struct {
		Version int
		Action  string
	}
	if err := json.Unmarshal([]byte(call("GET", fmt.Sprintf("/api/tasks/%d/events", task.ID), "", reception, "", 200)), &events); err != nil {
		t.Fatal(err)
	}
	var seq []string
	for _, e := range events {
		seq = append(seq, fmt.Sprintf("%d:%s", e.Version, e.Action))
	}
	if got := strings.Join(seq, " "); got != "1:created 2:handoff_offered 3:escalated 4:handoff_withdrawn 5:handoff_offered 6:handoff_accepted 7:completed" {
		t.Fatalf("history %s", got)
	}
	for _, stmt := range []string{
		`UPDATE work_tasks SET origin_staff_id=owner_staff_id,title='x' WHERE id=%d`,
		`UPDATE work_tasks SET status='open',closed_at=NULL,version=version+1 WHERE id=%d`,
		`DELETE FROM work_tasks WHERE id=%d`,
		`UPDATE work_task_events SET note='x' WHERE task_id=%d`,
		`DELETE FROM work_task_events WHERE task_id=%d`,
		`UPDATE task_notifications SET state='queued' WHERE task_id=%d AND state='actioned'`,
		`DELETE FROM task_notifications WHERE task_id=%d`,
		`UPDATE task_notification_attempts SET outcome='sent' WHERE intent_id IN (SELECT id FROM task_notifications WHERE task_id=%d)`,
	} {
		if _, err := db.Exec(ctx, fmt.Sprintf(stmt, task.ID)); err == nil {
			t.Fatalf("record changed: %s", stmt)
		}
	}
	var audited int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM staff_reception_audit WHERE action LIKE 'task.%' OR action='notification.record'`).Scan(&audited); err != nil || audited < 20 {
		t.Fatalf("task audit rows %d %v", audited, err)
	}
}
