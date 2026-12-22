package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const maxNotificationAttempts = 3

// Defaults apply only when a creator omits a due time. Explicit due times and
// already-created tasks retain their original deadline.
var taskDueDefaults = map[string]time.Duration{
	"callback": 4 * time.Hour, "handoff": time.Hour,
	"follow_up": 24 * time.Hour, "other": 24 * time.Hour,
}

type workTask struct {
	ID                int64      `json:"id"`
	Kind              string     `json:"kind"`
	Title             string     `json:"title"`
	AppointmentID     *int64     `json:"appointmentId"`
	OriginStaffID     string     `json:"originStaffId"`
	OwnerStaffID      string     `json:"ownerStaffId"`
	PendingOwnerID    *string    `json:"pendingOwnerId"`
	EscalationStaffID *string    `json:"escalationStaffId"`
	Status            string     `json:"status"`
	DueAt             time.Time  `json:"dueAt"`
	Overdue           bool       `json:"overdue"`
	EscalatedAt       *time.Time `json:"escalatedAt"`
	Evidence          *string    `json:"evidence"`
	Version           int        `json:"version"`
	CreatedAt         time.Time  `json:"createdAt"`
}

const taskColumns = `t.id,t.kind,t.title,t.appointment_id,t.origin_staff_id::text,t.owner_staff_id::text,t.pending_owner_id::text,t.escalation_staff_id::text,t.status,t.due_at,
 (t.status='open' AND t.due_at<=clock_timestamp()),t.escalated_at,t.evidence,t.version,t.created_at`

func scanTask(row pgx.Row) (t workTask, err error) {
	err = row.Scan(&t.ID, &t.Kind, &t.Title, &t.AppointmentID, &t.OriginStaffID, &t.OwnerStaffID, &t.PendingOwnerID, &t.EscalationStaffID, &t.Status, &t.DueAt, &t.Overdue, &t.EscalatedAt, &t.Evidence, &t.Version, &t.CreatedAt)
	return
}

// A receiver must be an enabled receptionist at this facility. This is checked
// when work is offered; whether they answer is tracked separately.
func eligibleReceiver(ctx context.Context, tx pgx.Tx, staffID string) (bool, error) {
	var ok bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM staff_accounts a JOIN staff_grants g ON g.staff_id=a.id JOIN staff_facility f ON f.id=g.facility_id
 WHERE a.id::text=$1 AND a.enabled AND g.active AND g.role='receptionist' AND f.singleton)`, staffID).Scan(&ok)
	return ok, err
}

func isUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, c := range s {
		switch {
		case i == 8 || i == 13 || i == 18 || i == 23:
			if c != '-' {
				return false
			}
		case !strings.ContainsRune("0123456789abcdef", c):
			return false
		}
	}
	return true
}

func (a app) createTask(w http.ResponseWriter, r *http.Request) {
	key, instance := r.Header.Get("Idempotency-Key"), r.Header.Get("Demo-Instance")
	var input struct {
		Kind, Title, DueAt string
		AppointmentID      *int64
		EscalationStaffID  *string
	}
	if !decode(w, r, &input) {
		return
	}
	input.Title = strings.TrimSpace(input.Title)
	var due time.Time
	var perr error
	if input.DueAt != "" {
		due, perr = time.Parse(time.RFC3339, input.DueAt)
	}
	switch {
	case instance == "" || !requestKey.MatchString(key):
		problem(w, 400, "Select the current database and provide a request key.")
		return
	case !slices.Contains([]string{"callback", "handoff", "follow_up", "other"}, input.Kind) || len(input.Title) < 1 || len(input.Title) > 200 || perr != nil:
		problem(w, 400, "Choose a task type, a title of 1–200 bytes and a due time.")
		return
	case input.AppointmentID != nil && *input.AppointmentID < 1, input.EscalationStaffID != nil && !isUUID(*input.EscalationStaffID):
		problem(w, 400, "Select a valid appointment or escalation contact.")
		return
	}
	ctx := r.Context()
	tx, ok := a.beginWorkflow(w, r, instance, receptionWrite)
	if !ok {
		return
	}
	defer tx.Rollback(ctx)
	actor := requestStaffPrincipal(r).StaffID
	saved, err := scanTask(tx.QueryRow(ctx, `SELECT `+taskColumns+` FROM work_tasks t WHERE t.instance_id=$1::text::uuid AND t.origin_staff_id=$2::text::uuid AND t.request_key=$3`, instance, actor, key))
	if err == nil {
		var originalEscalation *string
		var hasSnapshot bool
		if err = tx.QueryRow(ctx, `SELECT creation_request IS NOT NULL, creation_request->>'escalationStaffId' FROM work_task_events WHERE task_id=$1 AND version=1 AND action='created'`, saved.ID).Scan(&hasSnapshot, &originalEscalation); err != nil {
			databaseError(w, err)
			return
		}
		if !hasSnapshot {
			// Legacy events did not retain the initial contact; after an escalation
			// change, reject replay rather than accept a request we cannot verify.
			var changed bool
			if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM work_task_events WHERE task_id=$1 AND action='escalation_changed')`, saved.ID).Scan(&changed); err != nil {
				databaseError(w, err)
				return
			}
			if changed {
				problem(w, 409, "The original escalation contact for this older task cannot be verified.")
				return
			}
			originalEscalation = saved.EscalationStaffID
		}
		var originalDue *string
		if err = tx.QueryRow(ctx, `SELECT creation_request->>'dueAt' FROM work_task_events WHERE task_id=$1 AND version=1`, saved.ID).Scan(&originalDue); err != nil {
			databaseError(w, err)
			return
		}
		sameDue := (input.DueAt == "" && originalDue != nil && *originalDue == "") || (input.DueAt != "" && (originalDue == nil || *originalDue != "") && saved.DueAt.Equal(due))
		same := saved.Kind == input.Kind && saved.Title == input.Title && sameDue &&
			(saved.AppointmentID == nil) == (input.AppointmentID == nil) && (saved.AppointmentID == nil || *saved.AppointmentID == *input.AppointmentID) &&
			(originalEscalation == nil) == (input.EscalationStaffID == nil) && (originalEscalation == nil || *originalEscalation == *input.EscalationStaffID)
		if !same {
			problem(w, 409, "This task key was already used for different details.")
			return
		}
		respond(w, 200, saved)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	if input.EscalationStaffID != nil {
		ok, eerr := eligibleReceiver(ctx, tx, *input.EscalationStaffID)
		if eerr != nil {
			databaseError(w, eerr)
			return
		}
		if !ok || *input.EscalationStaffID == actor {
			problem(w, 409, "Choose a different, available receptionist as the escalation contact.")
			return
		}
	}
	if input.AppointmentID != nil {
		var exists bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM appointments WHERE id=$1)`, *input.AppointmentID).Scan(&exists); err != nil {
			databaseError(w, err)
			return
		}
		if !exists {
			problem(w, 404, "Appointment not found.")
			return
		}
	}
	if input.DueAt == "" {
		minutes := int(taskDueDefaults[input.Kind] / time.Minute)
		err = tx.QueryRow(ctx, `SELECT minutes FROM task_due_policies WHERE instance_id=$1::uuid AND kind=$2 ORDER BY id DESC LIMIT 1`, instance, input.Kind).Scan(&minutes)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			databaseError(w, err)
			return
		}
		// Escalation uses the database clock, so calculate policy deadlines on
		// that same clock even when the application host's clock differs.
		if err = tx.QueryRow(ctx, `SELECT clock_timestamp() + $1 * interval '1 minute'`, minutes).Scan(&due); err != nil {
			databaseError(w, err)
			return
		}
	}
	created, err := scanTask(tx.QueryRow(ctx, `WITH t AS (INSERT INTO work_tasks(kind,title,appointment_id,origin_staff_id,owner_staff_id,escalation_staff_id,due_at,instance_id,request_key)
 VALUES($1,$2,$3,$4::text::uuid,$4::text::uuid,$5::text::uuid,$6,$7::text::uuid,$8) RETURNING *) SELECT `+taskColumns+` FROM t`,
		input.Kind, input.Title, input.AppointmentID, actor, input.EscalationStaffID, due, instance, key))
	if err == nil {
		_, err = tx.Exec(ctx, `INSERT INTO work_task_events(task_id,version,action,actor_staff_id,instance_id,request_key,creation_request) VALUES($1,1,'created',$2::text::uuid,$3::text::uuid,$4,jsonb_build_object('escalationStaffId',$5::text,'dueAt',$6::text))`, created.ID, actor, instance, key, input.EscalationStaffID, input.DueAt)
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if !a.commitWorkflow(w, r, tx, "task.create", created.ID) {
		return
	}
	respond(w, 201, created)
}

type taskVisit struct {
	Alias    string    `json:"alias"`
	FullName *string   `json:"fullName,omitempty"`
	Service  string    `json:"service"`
	StartsAt time.Time `json:"startsAt"`
	Status   string    `json:"status"`
}

type listedTask struct {
	workTask
	Visit *taskVisit `json:"visit,omitempty"`
}

// Lists open work first. ?mine=1 limits to tasks the caller owns, has been
// offered, or is the escalation contact for.
func (a app) listTasks(w http.ResponseWriter, r *http.Request) {
	var taskID int64
	if raw := r.URL.Query().Get("taskId"); raw != "" {
		var err error
		taskID, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || taskID < 1 {
			problem(w, 400, "Select a valid task.")
			return
		}
	}
	status := r.URL.Query().Get("status")
	if status == "" {
		status = "open"
	}
	if !slices.Contains([]string{"open", "completed", "cancelled"}, status) {
		problem(w, 400, "Choose open, completed or cancelled.")
		return
	}
	search := strings.TrimSpace(r.URL.Query().Get("title"))
	if len(search) > 800 {
		problem(w, 400, "Search text is too long.")
		return
	}
	me := requestStaffPrincipal(r).StaffID
	rows, err := a.db.Query(r.Context(), `SELECT `+taskColumns+`, p.alias, p.full_name, a.service, a.starts_at, a.status FROM work_tasks t JOIN demo_instance d ON d.id=t.instance_id LEFT JOIN appointments a ON a.id=t.appointment_id LEFT JOIN patients p ON p.id=a.patient_id WHERE (($4::bigint=0 AND t.status=$1) OR t.id=$4)
 AND ($2::text<>'1' OR $3::text IN (t.owner_staff_id::text, COALESCE(t.pending_owner_id::text,''), COALESCE(t.escalation_staff_id::text,'')))
 AND ($5::text<>'1' OR (t.status='open' AND t.due_at<=clock_timestamp()))
 AND ($6::text='' OR position(lower($6) in lower(t.title))>0)
 ORDER BY t.due_at,t.id LIMIT 200`, status, r.URL.Query().Get("mine"), me, taskID, r.URL.Query().Get("overdue"), search)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer rows.Close()
	data := []listedTask{}
	for rows.Next() {
		var entry listedTask
		var alias, name, service, status *string
		var startsAt *time.Time
		t := &entry.workTask
		err = rows.Scan(&t.ID, &t.Kind, &t.Title, &t.AppointmentID, &t.OriginStaffID, &t.OwnerStaffID, &t.PendingOwnerID, &t.EscalationStaffID, &t.Status, &t.DueAt, &t.Overdue, &t.EscalatedAt, &t.Evidence, &t.Version, &t.CreatedAt, &alias, &name, &service, &startsAt, &status)
		if err != nil {
			databaseError(w, err)
			return
		}
		if alias != nil && service != nil && startsAt != nil && status != nil {
			entry.Visit = &taskVisit{Alias: *alias, FullName: name, Service: *service, StartsAt: *startsAt, Status: *status}
		}
		data = append(data, entry)
	}
	if err = rows.Err(); err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, data)
}

// One transition per request, applied against the version the caller saw.
// Ownership moves only when the receiver accepts; an unanswered offer leaves the
// original owner accountable and the escalation contact visible.
func (a app) changeTask(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	key, instance := r.Header.Get("Idempotency-Key"), r.Header.Get("Demo-Instance")
	var input struct {
		Action, Note, TargetStaffID string
		ExpectedVersion             int
	}
	if !decode(w, r, &input) {
		return
	}
	input.Note = strings.TrimSpace(input.Note)
	events := map[string]string{"handoff": "handoff_offered", "accept": "handoff_accepted", "decline": "handoff_declined", "withdraw": "handoff_withdrawn", "escalate": "escalated", "change_escalation": "escalation_changed", "complete": "completed", "cancel": "cancelled"}
	event := events[input.Action]
	needsNote := input.Action == "complete" || input.Action == "cancel"
	if err != nil || id < 1 || instance == "" || !requestKey.MatchString(key) || input.ExpectedVersion < 1 {
		problem(w, 400, "Select the current task and version and provide a request key.")
		return
	}
	if event == "" || len(input.Note) > 500 || (needsNote && len(input.Note) < 1) || (input.Action == "handoff" || input.Action == "change_escalation") != (input.TargetStaffID != "") || (input.TargetStaffID != "" && !isUUID(input.TargetStaffID)) {
		problem(w, 400, "Choose a valid action; completing or cancelling needs a note, and a handoff needs a receiver.")
		return
	}
	ctx := r.Context()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback(ctx)
	if !checkDemoInstance(w, r, tx, instance) || !a.authorizeStaffWrite(w, r, tx, receptionWrite) {
		return
	}
	actor := requestStaffPrincipal(r).StaffID
	// Serialize concurrent retries before checking the event.
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "task-action:"+instance+":"+actor+":"+key); err != nil {
		databaseError(w, err)
		return
	}
	var priorTask int64
	var priorVersion int
	var priorEvent, priorNote string
	var priorTarget *string
	err = tx.QueryRow(ctx, `SELECT task_id,version,action,note,target_staff_id::text FROM work_task_events WHERE instance_id=$1::text::uuid AND actor_staff_id=$2::text::uuid AND request_key=$3`, instance, actor, key).
		Scan(&priorTask, &priorVersion, &priorEvent, &priorNote, &priorTarget)
	if err == nil {
		if priorTask != id || priorVersion != input.ExpectedVersion+1 || priorEvent != event || priorNote != input.Note || (input.TargetStaffID != "" && (priorTarget == nil || *priorTarget != input.TargetStaffID)) {
			problem(w, 409, "This task key was already used for different details.")
			return
		}
		t, terr := scanTask(tx.QueryRow(ctx, `SELECT `+taskColumns+` FROM work_tasks t WHERE t.id=$1`, id))
		if terr != nil {
			databaseError(w, terr)
			return
		}
		respond(w, 200, t)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	cur, err := scanTask(tx.QueryRow(ctx, `SELECT `+taskColumns+` FROM work_tasks t WHERE t.id=$1 FOR UPDATE`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Task not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if cur.Status != "open" || cur.Version != input.ExpectedVersion {
		problem(w, 409, "This task changed or closed. Refresh it before acting.")
		return
	}
	isOwner, isPending := cur.OwnerStaffID == actor, cur.PendingOwnerID != nil && *cur.PendingOwnerID == actor
	owner, pending, escalated := cur.OwnerStaffID, cur.PendingOwnerID, cur.EscalatedAt
	escalation := cur.EscalationStaffID
	status, evidence := "open", (*string)(nil)
	var target *string
	var intentRecipient, intentPurpose string
	deny := func(msg string) { problem(w, 403, msg) }
	switch input.Action {
	case "handoff":
		if !isOwner {
			deny("Only the accountable owner can hand this task off.")
			return
		}
		if pending != nil {
			problem(w, 409, "An offer is already waiting. Withdraw it before offering the task to someone else.")
			return
		}
		ok, eerr := eligibleReceiver(ctx, tx, input.TargetStaffID)
		if eerr != nil {
			databaseError(w, eerr)
			return
		}
		if !ok || input.TargetStaffID == actor {
			problem(w, 409, "Choose a different, available receptionist.")
			return
		}
		pending, target, intentRecipient, intentPurpose = &input.TargetStaffID, &input.TargetStaffID, input.TargetStaffID, "handoff_offered"
	case "accept":
		if !isPending {
			deny("Only the person offered this task can accept it.")
			return
		}
		owner, pending, target = actor, nil, &actor
	case "decline":
		if !isPending {
			deny("Only the person offered this task can decline it.")
			return
		}
		pending, target = nil, &actor
	case "withdraw":
		if !isOwner || pending == nil {
			deny("Only the owner can withdraw a waiting offer.")
			return
		}
		pending, target = nil, cur.PendingOwnerID
	case "change_escalation":
		if !isOwner {
			deny("Only the accountable owner can change the escalation contact.")
			return
		}
		ok, eerr := eligibleReceiver(ctx, tx, input.TargetStaffID)
		if eerr != nil {
			databaseError(w, eerr)
			return
		}
		if !ok || input.TargetStaffID == actor || (escalation != nil && *escalation == input.TargetStaffID) {
			problem(w, 409, "Choose a different, available receptionist as the escalation contact.")
			return
		}
		escalation, target, escalated = &input.TargetStaffID, &input.TargetStaffID, nil
	case "escalate":
		if !isOwner {
			deny("Only the accountable owner can escalate this task.")
			return
		}
		if !cur.Overdue && pending == nil {
			problem(w, 409, "Escalate only an overdue task or one with an unanswered offer.")
			return
		}
		if cur.EscalationStaffID == nil || escalated != nil {
			problem(w, 409, "This task has no escalation contact left to notify.")
			return
		}
		// The intent must survive an unavailable contact; the delivery worker
		// retries and routes exhausted attempts to the owned review queue.
		now := time.Now()
		escalated, target, intentRecipient, intentPurpose = &now, cur.EscalationStaffID, *cur.EscalationStaffID, "escalated"
	case "complete":
		if !isOwner {
			deny("Only the accountable owner can complete this task.")
			return
		}
		status, evidence, pending = "completed", &input.Note, nil
	case "cancel":
		if !isOwner && actor != cur.OriginStaffID {
			deny("Only the owner or the person who created the task can cancel it.")
			return
		}
		status, pending = "cancelled", nil
	}
	var closed *time.Time
	if status != "open" {
		now := time.Now()
		closed = &now
	}
	updated, err := scanTask(tx.QueryRow(ctx, `WITH t AS (UPDATE work_tasks SET owner_staff_id=$2::text::uuid,pending_owner_id=$3::text::uuid,status=$4,evidence=$5,escalated_at=$6,closed_at=$7,escalation_staff_id=$8::text::uuid,version=version+1
 WHERE id=$1 RETURNING *) SELECT `+taskColumns+` FROM t`, id, owner, pending, status, evidence, escalated, closed, escalation))
	if err == nil {
		_, err = tx.Exec(ctx, `INSERT INTO work_task_events(task_id,version,action,actor_staff_id,target_staff_id,note,instance_id,request_key) VALUES($1,$2,$3,$4::text::uuid,$5::text::uuid,$6,$7::text::uuid,$8)`,
			id, updated.Version, event, actor, target, input.Note, instance, key)
	}
	if err == nil && intentRecipient != "" {
		_, err = tx.Exec(ctx, `INSERT INTO task_notifications(task_id,task_version,recipient_staff_id,purpose,instance_id) VALUES($1,$2,$3::text::uuid,$4,$5::text::uuid) ON CONFLICT DO NOTHING`,
			id, updated.Version, intentRecipient, intentPurpose, instance)
	}
	if err == nil && (input.Action == "accept" || input.Action == "decline") {
		// The receiver's answer is the business effect that completes their offer's notification.
		_, err = tx.Exec(ctx, `UPDATE task_notifications SET state='actioned',updated_at=clock_timestamp() WHERE task_id=$1 AND recipient_staff_id=$2::text::uuid AND purpose='handoff_offered' AND state NOT IN ('actioned','cancelled')`, id, actor)
	}
	if err == nil && input.Action == "withdraw" {
		_, err = tx.Exec(ctx, `UPDATE task_notifications SET state='cancelled',updated_at=clock_timestamp() WHERE task_id=$1 AND purpose='handoff_offered' AND recipient_staff_id=$2::text::uuid AND state NOT IN ('actioned','cancelled')`, id, target)
	}
	if err == nil && input.Action == "change_escalation" {
		// The old contact's outstanding intent no longer represents the current escalation.
		_, err = tx.Exec(ctx, `UPDATE task_notifications SET state='cancelled',updated_at=clock_timestamp() WHERE task_id=$1 AND purpose='escalated' AND state NOT IN ('actioned','cancelled')`, id)
	}
	if err == nil && status != "open" {
		_, err = tx.Exec(ctx, `UPDATE task_notifications SET state='cancelled',updated_at=clock_timestamp() WHERE task_id=$1 AND state NOT IN ('actioned','cancelled')`, id)
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	requestID, err := auditReceptionWrite(r, tx, "task.change", id)
	if err != nil {
		databaseError(w, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		databaseError(w, err)
		return
	}
	setAuditRequestID(w, requestID)
	respond(w, 201, updated)
}

func (a app) taskEvents(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		problem(w, 400, "Select a task.")
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT e.id,e.task_id,e.version,e.action,e.actor_staff_id::text,e.target_staff_id::text,e.note,e.recorded_at FROM work_task_events e JOIN demo_instance d ON d.id=e.instance_id WHERE e.task_id=$1 ORDER BY e.id`, id)
	if err != nil {
		databaseError(w, err)
		return
	}
	type event struct {
		ID         int64     `json:"id"`
		TaskID     int64     `json:"taskId"`
		Version    int       `json:"version"`
		Action     string    `json:"action"`
		ActorID    *string   `json:"actorId"`
		TargetID   *string   `json:"targetId"`
		Note       string    `json:"note"`
		RecordedAt time.Time `json:"recordedAt"`
	}
	data, err := pgx.CollectRows(rows, pgx.RowToStructByPos[event])
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, append([]event{}, data...))
}

type notificationIntent struct {
	ID          int64     `json:"id"`
	TaskID      int64     `json:"taskId"`
	TaskVersion int       `json:"taskVersion"`
	RecipientID string    `json:"recipientId"`
	Purpose     string    `json:"purpose"`
	State       string    `json:"state"`
	Attempts    int       `json:"attempts"`
	UpdatedAt   time.Time `json:"updatedAt"`
	ReviewCycle int       `json:"reviewCycle"`
}

const intentColumns = `n.id,n.task_id,n.task_version,n.recipient_staff_id::text,n.purpose,n.state,n.attempts,n.updated_at,n.review_cycle`

func (a app) queryIntents(w http.ResponseWriter, r *http.Request, where string, args ...any) {
	rows, err := a.db.Query(r.Context(), `SELECT `+intentColumns+` FROM task_notifications n JOIN demo_instance d ON d.id=n.instance_id JOIN work_tasks t ON t.id=n.task_id WHERE `+where+` ORDER BY n.id LIMIT 200`, args...)
	if err != nil {
		databaseError(w, err)
		return
	}
	data, err := pgx.CollectRows(rows, pgx.RowToStructByPos[notificationIntent])
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, append([]notificationIntent{}, data...))
}

func (a app) taskNotifications(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		problem(w, 400, "Select a task.")
		return
	}
	a.queryIntents(w, r, `n.task_id=$1`, id)
}

func (a app) myNotifications(w http.ResponseWriter, r *http.Request) {
	a.queryIntents(w, r, `n.recipient_staff_id::text=$1 AND n.state IN ('delivered','acknowledged')`, requestStaffPrincipal(r).StaffID)
}

// Notifications that exhausted their retries wait with the task's accountable
// owner and escalation contact, not in an unowned log.
func (a app) notificationReview(w http.ResponseWriter, r *http.Request) {
	a.queryIntents(w, r, `n.state='review' AND t.status='open' AND $1 IN (t.owner_staff_id::text, COALESCE(t.escalation_staff_id::text,''))`, requestStaffPrincipal(r).StaffID)
}

// Records what a delivery channel reported. It stands in for a delivery worker.
// Only failures count against the retry bound, and no outcome touches the task.
func (a app) recordNotificationAttempt(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	key, instance := r.Header.Get("Idempotency-Key"), r.Header.Get("Demo-Instance")
	var input struct {
		Outcome     string `json:"outcome"`
		ReviewCycle int    `json:"reviewCycle"`
	}
	if !decode(w, r, &input) {
		return
	}
	if err != nil || id < 1 || instance == "" || !requestKey.MatchString(key) || !slices.Contains([]string{"sent", "delivered", "failed"}, input.Outcome) {
		problem(w, 400, "Select a notification, an outcome and a request key.")
		return
	}
	ctx := r.Context()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback(ctx)
	if !checkDemoInstance(w, r, tx, instance) || !a.authorizeStaffWrite(w, r, tx, receptionWrite) {
		return
	}
	actor := requestStaffPrincipal(r).StaffID
	// Lock the task first, matching task actions and notification review.
	var owner string
	var escalation *string
	err = tx.QueryRow(ctx, `SELECT t.owner_staff_id::text,t.escalation_staff_id::text FROM work_tasks t JOIN task_notifications n ON n.task_id=t.id JOIN demo_instance d ON d.id=t.instance_id WHERE n.id=$1 FOR UPDATE OF t`, id).Scan(&owner, &escalation)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Notification not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if actor != owner && (escalation == nil || actor != *escalation) {
		problem(w, 403, "Only the task owner or escalation contact can record a delivery report.")
		return
	}
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "notification-attempt:"+instance+":"+actor+":"+key); err != nil {
		databaseError(w, err)
		return
	}
	var priorIntent int64
	var priorOutcome string
	var priorCycle *int
	var result []byte
	err = tx.QueryRow(ctx, `SELECT intent_id,outcome,review_cycle,result FROM task_notification_attempts WHERE instance_id=$1::text::uuid AND staff_id=$2::text::uuid AND request_key=$3`, instance, actor, key).Scan(&priorIntent, &priorOutcome, &priorCycle, &result)
	if err == nil {
		if priorIntent != id || priorOutcome != input.Outcome || (priorCycle != nil && *priorCycle != input.ReviewCycle) || (priorCycle == nil && input.ReviewCycle != 0) {
			problem(w, 409, "This attempt key was already used for different details.")
			return
		}
		if result != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(result)
			return
		}
		// Historic attempts did not save a snapshot; retain their old replay behavior.
		var n notificationIntent
		if err = tx.QueryRow(ctx, `SELECT `+intentColumns+` FROM task_notifications n WHERE n.id=$1`, id).Scan(&n.ID, &n.TaskID, &n.TaskVersion, &n.RecipientID, &n.Purpose, &n.State, &n.Attempts, &n.UpdatedAt, &n.ReviewCycle); err != nil {
			databaseError(w, err)
			return
		}
		respond(w, 200, n)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	if input.ReviewCycle < 1 {
		problem(w, 400, "Select the notification review cycle.")
		return
	}
	var n notificationIntent
	err = tx.QueryRow(ctx, `SELECT `+intentColumns+` FROM task_notifications n WHERE n.id=$1 FOR UPDATE`, id).Scan(&n.ID, &n.TaskID, &n.TaskVersion, &n.RecipientID, &n.Purpose, &n.State, &n.Attempts, &n.UpdatedAt, &n.ReviewCycle)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Notification not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if n.State == "cancelled" {
		problem(w, 409, "This notification is no longer active.")
		return
	}
	if n.ReviewCycle != input.ReviewCycle {
		problem(w, 409, "This notification review cycle has changed.")
		return
	}
	if n.State == "review" {
		problem(w, 409, "This notification is waiting for its owner to review it.")
		return
	}
	state, attempts := n.State, n.Attempts
	switch input.Outcome {
	case "sent":
		if state == "queued" {
			state = "sent"
		}
	case "delivered":
		if state == "queued" || state == "sent" {
			state = "delivered"
		}
	case "failed":
		if state == "queued" || state == "sent" {
			attempts++
			if attempts >= maxNotificationAttempts {
				state = "review"
			}
		}
	}
	err = tx.QueryRow(ctx, `UPDATE task_notifications SET state=$2,attempts=$3,updated_at=clock_timestamp() WHERE id=$1 RETURNING state,attempts,updated_at`, id, state, attempts).Scan(&n.State, &n.Attempts, &n.UpdatedAt)
	if err != nil {
		databaseError(w, err)
		return
	}
	result, err = json.Marshal(n)
	if err != nil {
		databaseError(w, err)
		return
	}
	if _, err = tx.Exec(ctx, `INSERT INTO task_notification_attempts(intent_id,outcome,staff_id,instance_id,request_key,review_cycle,result) VALUES($1,$2,$3::text::uuid,$4::text::uuid,$5,$6,$7::jsonb)`, id, input.Outcome, actor, instance, key, input.ReviewCycle, result); err != nil {
		databaseError(w, err)
		return
	}
	requestID, err := auditReceptionWrite(r, tx, "notification.record", n.TaskID)
	if err != nil {
		databaseError(w, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		databaseError(w, err)
		return
	}
	setAuditRequestID(w, requestID)
	respond(w, 201, n)
}

// Only the recipient can acknowledge, and acknowledging is not acting on the work.
func (a app) acknowledgeNotification(w http.ResponseWriter, r *http.Request) {
	a.touchIntent(w, r, "acknowledge")
}

// The task's owner or escalation contact puts a reviewed notification back in the queue for a fresh run of attempts.
func (a app) requeueNotification(w http.ResponseWriter, r *http.Request) {
	a.touchIntent(w, r, "requeue")
}

func (a app) touchIntent(w http.ResponseWriter, r *http.Request, action string) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	instance := r.Header.Get("Demo-Instance")
	key := r.Header.Get("Idempotency-Key")
	var input struct {
		ReviewCycle int `json:"reviewCycle"`
	}
	if action == "requeue" && !decode(w, r, &input) {
		return
	}
	if err != nil || id < 1 || (action == "requeue" && (!requestKey.MatchString(key) || input.ReviewCycle < 1)) {
		problem(w, 400, "Select a notification and provide a review cycle and request key.")
		return
	}
	ctx := r.Context()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback(ctx)
	if !checkDemoInstance(w, r, tx, instance) || !a.authorizeStaffWrite(w, r, tx, receptionWrite) {
		return
	}
	actor := requestStaffPrincipal(r).StaffID
	if action == "requeue" {
		if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "notification-requeue:"+instance+":"+actor+":"+key); err != nil {
			databaseError(w, err)
			return
		}
		var priorID int64
		var priorCycle int
		var result []byte
		err = tx.QueryRow(ctx, `SELECT intent_id,review_cycle,result FROM task_notification_requeues WHERE instance_id=$1::text::uuid AND staff_id=$2::text::uuid AND request_key=$3`, instance, actor, key).Scan(&priorID, &priorCycle, &result)
		if err == nil {
			if priorID != id || priorCycle != input.ReviewCycle {
				problem(w, 409, "This request key was already used for different details.")
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(result)
			return
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			databaseError(w, err)
			return
		}
	}
	// Serialize ownership changes before locking the notification, matching task actions.
	var taskID int64
	err = tx.QueryRow(ctx, `SELECT t.id FROM work_tasks t WHERE t.id=(SELECT task_id FROM task_notifications WHERE id=$1) FOR UPDATE`, id).Scan(&taskID)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Notification not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	var n notificationIntent
	var owner string
	var escalation *string
	err = tx.QueryRow(ctx, `SELECT `+intentColumns+`,t.owner_staff_id::text,t.escalation_staff_id::text FROM task_notifications n JOIN work_tasks t ON t.id=n.task_id WHERE n.id=$1 FOR UPDATE OF n`, id).
		Scan(&n.ID, &n.TaskID, &n.TaskVersion, &n.RecipientID, &n.Purpose, &n.State, &n.Attempts, &n.UpdatedAt, &n.ReviewCycle, &owner, &escalation)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Notification not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if n.State == "cancelled" {
		problem(w, 409, "This notification is no longer active.")
		return
	}
	switch action {
	case "acknowledge":
		if n.RecipientID != actor {
			problem(w, 403, "Only the recipient can acknowledge a notification.")
			return
		}
		if n.State == "acknowledged" || n.State == "actioned" {
			respond(w, 200, n)
			return
		}
		if n.State == "review" {
			problem(w, 409, "This notification is waiting for its owner to review it.")
			return
		}
		if n.State != "delivered" {
			problem(w, 409, "This notification has not been delivered yet.")
			return
		}
		n.State = "acknowledged"
	case "requeue":
		if actor != owner && (escalation == nil || actor != *escalation) {
			problem(w, 403, "Only the task owner or escalation contact can requeue a notification.")
			return
		}
		if n.State != "review" || n.ReviewCycle != input.ReviewCycle {
			problem(w, 409, "This notification review has changed. Reload it before requeuing.")
			return
		}
		n.State, n.Attempts = "queued", 0
		n.ReviewCycle++
	}
	if err = tx.QueryRow(ctx, `UPDATE task_notifications SET state=$2,attempts=$3,review_cycle=$4,updated_at=clock_timestamp() WHERE id=$1 RETURNING updated_at`, id, n.State, n.Attempts, n.ReviewCycle).Scan(&n.UpdatedAt); err != nil {
		databaseError(w, err)
		return
	}
	if action == "requeue" {
		result, marshalErr := json.Marshal(n)
		if marshalErr != nil {
			databaseError(w, marshalErr)
			return
		}
		if _, err = tx.Exec(ctx, `INSERT INTO task_notification_requeues(intent_id,staff_id,instance_id,request_key,review_cycle,result) VALUES($1,$2::text::uuid,$3::text::uuid,$4,$5,$6::jsonb)`, id, actor, instance, key, input.ReviewCycle, result); err != nil {
			databaseError(w, err)
			return
		}
	}
	requestID, err := auditReceptionWrite(r, tx, "notification.record", n.TaskID)
	if err != nil {
		databaseError(w, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		databaseError(w, err)
		return
	}
	setAuditRequestID(w, requestID)
	respond(w, 200, n)
}
