package main

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type cancellationReceipt struct {
	ID             int64     `json:"id"`
	AppointmentID  int64     `json:"appointmentId"`
	OriginalStatus string    `json:"originalStatus"`
	Reason         string    `json:"reason"`
	RequesterID    string    `json:"requesterId"`
	CreatedAt      time.Time `json:"createdAt"`
}

// Opening a review preserves the appointment and gives its requester ownership.
func (a app) openCancellationReview(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 32)
	key, instance := r.Header.Get("Idempotency-Key"), r.Header.Get("Demo-Instance")
	if err != nil || id < 1 || instance == "" || !requestKey.MatchString(key) {
		problem(w, 400, "Select a current appointment and provide a request key.")
		return
	}
	var input struct{ Reason string }
	if !decode(w, r, &input) {
		return
	}
	input.Reason = strings.TrimSpace(input.Reason)
	if len(input.Reason) < 1 || len(input.Reason) > 500 {
		problem(w, 400, "Provide a review reason of 1–500 bytes.")
		return
	}
	ctx := r.Context()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback(ctx)
	if !checkDemoInstance(w, r, tx, instance) {
		return
	}
	// Serialize policy selection with publication before taking the staff lock.
	var singleton bool
	if err = tx.QueryRow(ctx, "SELECT singleton FROM staff_facility WHERE singleton FOR UPDATE").Scan(&singleton); err != nil {
		databaseError(w, err)
		return
	}
	if !a.authorizeStaffWrite(w, r, tx, receptionWrite) {
		return
	}
	var status string
	err = tx.QueryRow(ctx, "SELECT status FROM appointments WHERE id=$1 FOR UPDATE", id).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Appointment not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	actor := requestStaffPrincipal(r).StaffID
	var saved cancellationReceipt
	err = tx.QueryRow(ctx, `SELECT id,appointment_id,original_status,reason,requester_id::text,created_at
 FROM cancellation_reviews WHERE instance_id=$1::text::uuid AND requester_id=$2::text::uuid AND request_key=$3`, instance, actor, key).
		Scan(&saved.ID, &saved.AppointmentID, &saved.OriginalStatus, &saved.Reason, &saved.RequesterID, &saved.CreatedAt)
	if err == nil {
		if saved.AppointmentID != id || saved.Reason != input.Reason {
			problem(w, 409, "This review key was already used for different details.")
			return
		}
		respond(w, 200, saved)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	if status != "checked_in" && status != "late" && status != "handed_off" {
		problem(w, 409, "Review requires a checked-in or handed-off appointment.")
		return
	}
	err = tx.QueryRow(ctx, `INSERT INTO cancellation_reviews(appointment_id,original_status,reason,requester_id,owner_id,instance_id,request_key,policy_version)
 VALUES($1,$2,$3,$4::text::uuid,$4::text::uuid,$5::text::uuid,$6,(SELECT version FROM cancellation_review_policies ORDER BY version DESC LIMIT 1))
 ON CONFLICT DO NOTHING RETURNING id,appointment_id,original_status,reason,requester_id::text,created_at`, id, status, input.Reason, actor, instance, key).
		Scan(&saved.ID, &saved.AppointmentID, &saved.OriginalStatus, &saved.Reason, &saved.RequesterID, &saved.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 409, "An unresolved review or request key already exists. Refresh the worklist.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	// The task and review commit together; it becomes actionable at its deadline.
	_, err = tx.Exec(ctx, `INSERT INTO cancellation_escalation_work(review_id,contact_id,due_at)
 SELECT c.id,p.escalation_staff_id,c.created_at + p.due_minutes * interval '1 minute'
 FROM cancellation_reviews c JOIN cancellation_review_policies p ON p.version=c.policy_version
 WHERE c.id=$1 AND p.escalation_staff_id IS NOT NULL`, saved.ID)
	if err != nil {
		databaseError(w, err)
		return
	}
	// Persist intent with the work, without initiating any external delivery.
	_, err = tx.Exec(ctx, `INSERT INTO notification_intents(escalation_work_id,recipient_id,due_at,status)
 SELECT id,contact_id,due_at,'queued' FROM cancellation_escalation_work WHERE review_id=$1`, saved.ID)
	if err != nil {
		databaseError(w, err)
		return
	}
	tag, err := tx.Exec(ctx, `INSERT INTO cancellation_review_events(review_id,action,actor_id,detail,request_key,instance_id)
 VALUES($1,'opened',$2::text::uuid,$3,$4,$5::text::uuid) ON CONFLICT(instance_id,actor_id,request_key) DO NOTHING`, saved.ID, actor, input.Reason, key, instance)
	if err != nil {
		databaseError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		problem(w, 409, "This review key was already used. Retry the original request.")
		return
	}
	if err = tx.Commit(ctx); err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 201, saved)
}

type cancellationAction struct {
	ID         int64     `json:"id"`
	ReviewID   int64     `json:"reviewId"`
	Action     string    `json:"action"`
	ReceiverID *string   `json:"receiverId"`
	Detail     string    `json:"detail"`
	RecordedAt time.Time `json:"recordedAt"`
}

func (a app) changeCancellationReview(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	key, instance := r.Header.Get("Idempotency-Key"), r.Header.Get("Demo-Instance")
	if err != nil || id < 1 || instance == "" || !requestKey.MatchString(key) {
		problem(w, 400, "Select a current review and provide a request key.")
		return
	}
	var input struct {
		Action           string
		ReceiverID       *string
		Detail           string
		ExpectedRevision *int64
	}
	if !decode(w, r, &input) {
		return
	}
	input.Detail = strings.TrimSpace(input.Detail)
	if len(input.Detail) < 1 || len(input.Detail) > 500 {
		problem(w, 400, "Provide a reason or evidence of 1–500 bytes.")
		return
	}
	switch input.Action {
	case "offered", "declined", "unavailable", "accepted", "resolved", "escalation_noted", "escalation_acknowledged":
	default:
		problem(w, 400, "Select a review action.")
		return
	}
	if (input.Action == "offered") != (input.ReceiverID != nil) {
		problem(w, 400, "Provide a receiver only when offering the review.")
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
	var owner, status string
	var receiver *string
	var revision int64
	err = tx.QueryRow(ctx, `SELECT owner_id::text,receiver_id::text,status,revision FROM cancellation_reviews WHERE id=$1 AND instance_id=$2::text::uuid FOR UPDATE`, id, instance).Scan(&owner, &receiver, &status, &revision)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Review not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	actor := requestStaffPrincipal(r).StaffID
	var saved cancellationAction
	var savedRevision *int64
	err = tx.QueryRow(ctx, `SELECT id,review_id,action,receiver_id::text,detail,recorded_at,expected_revision FROM cancellation_review_events WHERE instance_id=$1::text::uuid AND actor_id=$2::text::uuid AND request_key=$3`, instance, actor, key).Scan(&saved.ID, &saved.ReviewID, &saved.Action, &saved.ReceiverID, &saved.Detail, &saved.RecordedAt, &savedRevision)
	if err == nil {
		sameReceiver := (saved.ReceiverID == nil && input.ReceiverID == nil) || (saved.ReceiverID != nil && input.ReceiverID != nil && *saved.ReceiverID == *input.ReceiverID)
		sameRevision := (savedRevision == nil && input.ExpectedRevision == nil) || (savedRevision != nil && input.ExpectedRevision != nil && *savedRevision == *input.ExpectedRevision)
		if saved.ReviewID != id || saved.Action != input.Action || saved.Detail != input.Detail || !sameReceiver || !sameRevision {
			problem(w, 409, "This review key was already used for different details.")
			return
		}
		respond(w, 200, saved)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	if input.ExpectedRevision == nil || *input.ExpectedRevision < 1 {
		problem(w, 400, "Provide the displayed review revision. Refresh the worklist.")
		return
	}
	if *input.ExpectedRevision != revision {
		problem(w, 409, "This review changed. Refresh the worklist before taking action.")
		return
	}
	if status == "resolved" {
		problem(w, 409, "This review is already resolved.")
		return
	}
	switch input.Action {
	case "offered":
		if owner != actor || *input.ReceiverID == actor {
			problem(w, 403, "Only the current owner can offer this review to another staff member.")
			return
		}
		if receiver != nil {
			problem(w, 409, "Resolve the pending offer before offering this review again.")
			return
		}
		var eligible bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM staff_accounts a JOIN staff_grants g ON g.staff_id=a.id JOIN staff_facility f ON f.id=g.facility_id WHERE a.id::text=$1 AND a.enabled AND g.active AND g.role='receptionist' AND f.singleton)`, *input.ReceiverID).Scan(&eligible)
		if err != nil {
			databaseError(w, err)
			return
		}
		if !eligible {
			problem(w, 400, "Choose an enabled reception staff member.")
			return
		}
		_, err = tx.Exec(ctx, `UPDATE cancellation_reviews SET receiver_id=$2::text::uuid WHERE id=$1`, id, *input.ReceiverID)
	case "accepted", "declined":
		if receiver == nil || *receiver != actor {
			problem(w, 403, "Only the offered receiver can respond.")
			return
		}
		if input.Action == "accepted" {
			_, err = tx.Exec(ctx, `UPDATE cancellation_reviews SET owner_id=$2::text::uuid,receiver_id=NULL,status='accepted' WHERE id=$1`, id, actor)
		} else {
			_, err = tx.Exec(ctx, `UPDATE cancellation_reviews SET receiver_id=NULL WHERE id=$1`, id)
		}
	case "unavailable":
		if owner != actor || receiver == nil {
			problem(w, 403, "Only the owner can record an unavailable receiver.")
			return
		}
		_, err = tx.Exec(ctx, `UPDATE cancellation_reviews SET receiver_id=NULL WHERE id=$1`, id)
	case "resolved":
		if owner != actor || receiver != nil {
			problem(w, 403, "Only the owner can resolve a review without a pending offer.")
			return
		}
		_, err = tx.Exec(ctx, `UPDATE cancellation_reviews SET status='resolved' WHERE id=$1`, id)
	case "escalation_acknowledged":
		var contact string
		var due, acknowledged bool
		err = tx.QueryRow(ctx, `SELECT ew.contact_id::text,clock_timestamp() >= ew.due_at,
 EXISTS(SELECT FROM cancellation_review_events e WHERE e.review_id=ew.review_id AND e.action='escalation_acknowledged')
 FROM cancellation_escalation_work ew WHERE ew.review_id=$1`, id).Scan(&contact, &due, &acknowledged)
		if errors.Is(err, pgx.ErrNoRows) {
			problem(w, 409, "This review has no escalation work.")
			return
		}
		if err != nil {
			databaseError(w, err)
			return
		}
		if contact != actor {
			problem(w, 403, "Only the configured contact can acknowledge escalation work.")
			return
		}
		if !due || acknowledged {
			problem(w, 409, "Escalation work is not due or has already been acknowledged.")
			return
		}
		err = nil // Acknowledgment does not change ownership or the pending offer.
	case "escalation_noted":
		if owner != actor {
			problem(w, 403, "Only the current owner can record an escalation note.")
			return
		}
		err = nil // No ownership or offer change; only the event and revision are written.
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if input.Action == "resolved" || input.Action == "escalation_acknowledged" {
		if _, err = tx.Exec(ctx, `UPDATE notification_intents SET status='cancelled' WHERE escalation_work_id=(SELECT id FROM cancellation_escalation_work WHERE review_id=$1) AND status='queued'`, id); err != nil {
			databaseError(w, err)
			return
		}
	}
	if _, err = tx.Exec(ctx, `UPDATE cancellation_reviews SET revision=revision+1 WHERE id=$1`, id); err != nil {
		databaseError(w, err)
		return
	}
	var affectedReceiver *string
	if input.Action == "accepted" || input.Action == "declined" || input.Action == "unavailable" {
		affectedReceiver = receiver
	} else if input.Action == "offered" {
		affectedReceiver = input.ReceiverID
	}
	err = tx.QueryRow(ctx, `INSERT INTO cancellation_review_events(review_id,action,actor_id,receiver_id,detail,request_key,instance_id,expected_revision,affected_receiver_id)
 VALUES($1,$2,$3::text::uuid,$4::text::uuid,$5,$6,$7::text::uuid,$8,$9::text::uuid) ON CONFLICT(instance_id,actor_id,request_key) DO NOTHING
 RETURNING id,review_id,action,receiver_id::text,detail,recorded_at`, id, input.Action, actor, input.ReceiverID, input.Detail, key, instance, input.ExpectedRevision, affectedReceiver).Scan(&saved.ID, &saved.ReviewID, &saved.Action, &saved.ReceiverID, &saved.Detail, &saved.RecordedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 409, "This review key was already used. Retry the original request.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 201, saved)
}

type cancellationWorkItem struct {
	ID                       int64      `json:"id"`
	AppointmentID            int        `json:"appointmentId"`
	Instance                 string     `json:"instance"`
	Alias                    string     `json:"alias"`
	OriginalStatus           string     `json:"originalStatus"`
	Reason                   string     `json:"reason"`
	RequesterID              string     `json:"requesterId"`
	OwnerID                  string     `json:"ownerId"`
	ReceiverID               *string    `json:"receiverId"`
	Status                   string     `json:"status"`
	Revision                 int64      `json:"revision"`
	CreatedAt                time.Time  `json:"createdAt"`
	LastEscalation           *string    `json:"lastEscalation"`
	PolicyVersion            *int       `json:"policyVersion"`
	DueAt                    *time.Time `json:"dueAt"`
	Overdue                  *bool      `json:"overdue"`
	EscalationStaffID        *string    `json:"escalationStaffId"`
	EscalationEligible       *bool      `json:"escalationEligible"`
	EscalationWorkID         *int64     `json:"escalationWorkId"`
	EscalationWorkState      *string    `json:"escalationWorkState"`
	NotificationIntentStatus *string    `json:"notificationIntentStatus"`
}

func (a app) cancellationWorklist(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.Query(r.Context(), `SELECT c.id,c.appointment_id,c.instance_id::text,p.alias,c.original_status,c.reason,
 c.requester_id::text,c.owner_id::text,c.receiver_id::text,c.status,c.revision,c.created_at,
 (SELECT e.detail FROM cancellation_review_events e WHERE e.review_id=c.id AND e.action='escalation_noted' ORDER BY e.id DESC LIMIT 1),
 c.policy_version, c.created_at + pcy.due_minutes * interval '1 minute',
 CASE WHEN pcy.version IS NULL THEN NULL ELSE clock_timestamp() >= c.created_at + pcy.due_minutes * interval '1 minute' END,
 pcy.escalation_staff_id::text, CASE WHEN pcy.escalation_staff_id IS NULL THEN NULL ELSE EXISTS(SELECT FROM staff_accounts ea JOIN staff_grants eg ON eg.staff_id=ea.id JOIN staff_facility ef ON ef.id=eg.facility_id WHERE ea.id=pcy.escalation_staff_id AND ea.enabled AND eg.active AND eg.role='receptionist' AND ef.singleton) END,
 ew.id, CASE WHEN ew.id IS NULL THEN NULL WHEN EXISTS(SELECT FROM cancellation_review_events ae WHERE ae.review_id=c.id AND ae.action='escalation_acknowledged') THEN 'acknowledged' WHEN clock_timestamp() >= ew.due_at THEN 'actionable' ELSE 'scheduled' END, ni.status
 FROM cancellation_reviews c LEFT JOIN cancellation_escalation_work ew ON ew.review_id=c.id LEFT JOIN notification_intents ni ON ni.escalation_work_id=ew.id LEFT JOIN cancellation_review_policies pcy ON pcy.version=c.policy_version JOIN appointments a ON a.id=c.appointment_id JOIN patients p ON p.id=a.patient_id
 JOIN demo_instance d ON d.id=c.instance_id WHERE c.status<>'resolved' ORDER BY c.created_at,c.id`)
	if err != nil {
		databaseError(w, err)
		return
	}
	result, err := pgx.CollectRows(rows, pgx.RowToStructByPos[cancellationWorkItem])
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, append([]cancellationWorkItem{}, result...))
}

// cancellationSummary exposes aggregate scheduling figures without patient-level worklist data.
func (a app) cancellationSummary(w http.ResponseWriter, r *http.Request) {
	var open, overdue int
	err := a.db.QueryRow(r.Context(), `SELECT count(*) FILTER (WHERE c.status <> 'resolved'),
 count(*) FILTER (WHERE c.status <> 'resolved' AND p.version IS NOT NULL AND clock_timestamp() >= c.created_at + p.due_minutes * interval '1 minute')
 FROM cancellation_reviews c JOIN demo_instance d ON d.id=c.instance_id
 LEFT JOIN cancellation_review_policies p ON p.version=c.policy_version`).Scan(&open, &overdue)
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, map[string]int{"open": open, "overdue": overdue})
}

func (a app) cancellationHistory(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		problem(w, 400, "Select a review.")
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT e.id,e.review_id,e.action,e.receiver_id::text,e.detail,e.recorded_at,e.actor_id::text,e.affected_receiver_id::text
 FROM cancellation_review_events e JOIN cancellation_reviews c ON c.id=e.review_id JOIN demo_instance d ON d.id=c.instance_id
 WHERE e.review_id=$1 ORDER BY e.id`, id)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer rows.Close()
	type event struct {
		cancellationAction
		ActorID            string  `json:"actorId"`
		AffectedReceiverID *string `json:"affectedReceiverId"`
	}
	data := []event{}
	for rows.Next() {
		var x event
		if err := rows.Scan(&x.ID, &x.ReviewID, &x.Action, &x.ReceiverID, &x.Detail, &x.RecordedAt, &x.ActorID, &x.AffectedReceiverID); err != nil {
			databaseError(w, err)
			return
		}
		data = append(data, x)
	}
	if err = rows.Err(); err != nil {
		databaseError(w, err)
		return
	}
	if len(data) == 0 {
		problem(w, 404, "Review not found.")
		return
	}
	respond(w, 200, data)
}
