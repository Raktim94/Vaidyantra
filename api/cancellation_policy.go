package main

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type cancellationPolicy struct {
	Version           int       `json:"version"`
	DueMinutes        int       `json:"dueMinutes"`
	Reason            string    `json:"reason"`
	EscalationStaffID *string   `json:"escalationStaffId"`
	PublishedAt       time.Time `json:"publishedAt"`
}

func (a app) cancellationPolicy(w http.ResponseWriter, r *http.Request) {
	var p cancellationPolicy
	err := a.db.QueryRow(r.Context(), `SELECT version,due_minutes,reason,published_at,escalation_staff_id::text FROM cancellation_review_policies ORDER BY version DESC LIMIT 1`).Scan(&p.Version, &p.DueMinutes, &p.Reason, &p.PublishedAt, &p.EscalationStaffID)
	if errors.Is(err, pgx.ErrNoRows) {
		respond(w, 200, map[string]any{"version": 0})
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, p)
}

func (a app) publishCancellationPolicy(w http.ResponseWriter, r *http.Request) {
	var input struct {
		DueMinutes        int
		Reason            string
		EscalationStaffID *string
	}
	if !decode(w, r, &input) {
		return
	}
	input.Reason = strings.TrimSpace(input.Reason)
	key, instance := r.Header.Get("Idempotency-Key"), r.Header.Get("Demo-Instance")
	if instance == "" || !requestKey.MatchString(key) || input.DueMinutes < 1 || input.DueMinutes > 10080 || len(input.Reason) < 1 || len(input.Reason) > 200 {
		problem(w, 400, "Provide a response target of 1–10080 minutes and a reason of 1–200 bytes.")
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
	var singleton bool
	if err = tx.QueryRow(ctx, `SELECT singleton FROM staff_facility WHERE singleton FOR UPDATE`).Scan(&singleton); err != nil {
		databaseError(w, err)
		return
	}
	if !a.authorizeStaffWrite(w, r, tx, schedulePublish) {
		return
	}
	actor := requestStaffPrincipal(r).StaffID
	var p cancellationPolicy
	err = tx.QueryRow(ctx, `SELECT version,due_minutes,reason,published_at,escalation_staff_id::text FROM cancellation_review_policies WHERE instance_id=$1::text::uuid AND staff_id=$2::text::uuid AND request_key=$3`, instance, actor, key).Scan(&p.Version, &p.DueMinutes, &p.Reason, &p.PublishedAt, &p.EscalationStaffID)
	if err == nil {
		sameContact := (p.EscalationStaffID == nil && input.EscalationStaffID == nil) || (p.EscalationStaffID != nil && input.EscalationStaffID != nil && *p.EscalationStaffID == *input.EscalationStaffID)
		if p.DueMinutes != input.DueMinutes || p.Reason != input.Reason || !sameContact {
			problem(w, 409, "This policy key was already used for different details.")
			return
		}
		respond(w, 200, p)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	if input.EscalationStaffID != nil {
		var eligible bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM staff_accounts a JOIN staff_grants g ON g.staff_id=a.id JOIN staff_facility f ON f.id=g.facility_id WHERE a.id::text=$1 AND a.enabled AND g.active AND g.role='receptionist' AND f.singleton)`, *input.EscalationStaffID).Scan(&eligible)
		if err != nil {
			databaseError(w, err)
			return
		}
		if !eligible {
			problem(w, 400, "Choose an enabled reception staff member for escalation.")
			return
		}
	}
	err = tx.QueryRow(ctx, `INSERT INTO cancellation_review_policies(due_minutes,reason,staff_id,instance_id,request_key,escalation_staff_id) VALUES($1,$2,$3::text::uuid,$4::text::uuid,$5,$6::text::uuid) RETURNING version,due_minutes,reason,published_at,escalation_staff_id::text`, input.DueMinutes, input.Reason, actor, instance, key, input.EscalationStaffID).Scan(&p.Version, &p.DueMinutes, &p.Reason, &p.PublishedAt, &p.EscalationStaffID)
	if err != nil {
		databaseError(w, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 201, p)
}
