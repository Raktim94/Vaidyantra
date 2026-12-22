package main

import (
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

type taskDuePolicy struct {
	Kind    string `json:"kind"`
	Minutes int    `json:"minutes"`
}

// Policies are scoped to the current database instance. The facility lock in
// beginWorkflow serializes publication with creation and with other publishers.
func (a app) listTaskDuePolicies(w http.ResponseWriter, r *http.Request) {
	policies := make([]taskDuePolicy, 0, 4)
	for _, kind := range []string{"callback", "handoff", "follow_up", "other"} {
		minutes := int(taskDueDefaults[kind] / time.Minute)
		err := a.db.QueryRow(r.Context(), `SELECT p.minutes FROM task_due_policies p JOIN demo_instance d ON d.id=p.instance_id WHERE p.kind=$1 ORDER BY p.id DESC LIMIT 1`, kind).Scan(&minutes)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			databaseError(w, err)
			return
		}
		policies = append(policies, taskDuePolicy{Kind: kind, Minutes: minutes})
	}
	respond(w, http.StatusOK, policies)
}

func (a app) publishTaskDuePolicy(w http.ResponseWriter, r *http.Request) {
	var input taskDuePolicy
	if !decode(w, r, &input) {
		return
	}
	key, instance := r.Header.Get("Idempotency-Key"), r.Header.Get("Demo-Instance")
	if instance == "" || !requestKey.MatchString(key) || !slices.Contains([]string{"callback", "handoff", "follow_up", "other"}, input.Kind) || input.Minutes < 1 || input.Minutes > 10080 {
		problem(w, 400, "Choose a task type and a deadline from 1 to 10080 minutes, and provide a request key.")
		return
	}
	tx, ok := a.beginWorkflow(w, r, instance, schedulePublish)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context())
	actor := requestStaffPrincipal(r).StaffID
	var id int64
	var prior taskDuePolicy
	err := tx.QueryRow(r.Context(), `SELECT id,kind,minutes FROM task_due_policies WHERE instance_id=$1::uuid AND actor_staff_id=$2::uuid AND request_key=$3`, instance, actor, key).Scan(&id, &prior.Kind, &prior.Minutes)
	if err == nil {
		if prior != input {
			problem(w, 409, "This request key was already used for a different policy.")
			return
		}
		respond(w, 200, prior)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	err = tx.QueryRow(r.Context(), `INSERT INTO task_due_policies(instance_id,kind,minutes,actor_staff_id,request_key) VALUES($1::uuid,$2,$3,$4::uuid,$5) RETURNING id`, instance, input.Kind, input.Minutes, actor, key).Scan(&id)
	if err != nil {
		databaseError(w, err)
		return
	}
	if !a.commitWorkflow(w, r, tx, "task.change", id) {
		return
	}
	respond(w, 201, input)
}
