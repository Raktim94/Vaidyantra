package main

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type queuePolicy struct {
	Version        int       `json:"version"`
	AllowExpedited bool      `json:"allowExpedited"`
	Reason         string    `json:"reason"`
	PublishedAt    time.Time `json:"publishedAt"`
}

func (a app) queuePolicy(w http.ResponseWriter, r *http.Request) {
	var p queuePolicy
	err := a.db.QueryRow(r.Context(), `SELECT version,allow_expedited,reason,published_at
 FROM outpatient_queue_policies ORDER BY version DESC LIMIT 1`).Scan(&p.Version, &p.AllowExpedited, &p.Reason, &p.PublishedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		respond(w, 200, map[string]any{"version": 0, "allowExpedited": false})
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, p)
}

func (a app) publishQueuePolicy(w http.ResponseWriter, r *http.Request) {
	var input struct {
		AllowExpedited bool
		Reason         string
	}
	if !decode(w, r, &input) {
		return
	}
	input.Reason = strings.TrimSpace(input.Reason)
	key, instance := r.Header.Get("Idempotency-Key"), r.Header.Get("Demo-Instance")
	if instance == "" || !requestKey.MatchString(key) || len(input.Reason) < 1 || len(input.Reason) > 200 {
		problem(w, 400, "Provide the current database, a request key and a policy reason of 1–200 bytes.")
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
	if err = tx.QueryRow(ctx, "SELECT singleton FROM staff_facility WHERE singleton FOR UPDATE").Scan(&singleton); err != nil {
		databaseError(w, err)
		return
	}
	if !a.authorizeStaffWrite(w, r, tx, schedulePublish) {
		return
	}
	staff := requestStaffPrincipal(r)
	var receipt queuePolicy
	err = tx.QueryRow(ctx, `SELECT version,allow_expedited,reason,published_at FROM outpatient_queue_policies
 WHERE instance_id=$1::text::uuid AND staff_id=$2::text::uuid AND request_key=$3`, instance, staff.StaffID, key).
		Scan(&receipt.Version, &receipt.AllowExpedited, &receipt.Reason, &receipt.PublishedAt)
	if err == nil {
		if receipt.AllowExpedited != input.AllowExpedited || receipt.Reason != input.Reason {
			problem(w, 409, "This policy key was already used for different details.")
			return
		}
		respond(w, 200, receipt)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	var occupied bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM outpatient_queue_entries q JOIN appointments a ON a.id=q.appointment_id
 WHERE a.status IN ('checked_in','late'))`).Scan(&occupied); err != nil {
		databaseError(w, err)
		return
	}
	if occupied {
		problem(w, 409, "Finish the active outpatient queue before changing its policy.")
		return
	}
	err = tx.QueryRow(ctx, `INSERT INTO outpatient_queue_policies(allow_expedited,reason,staff_id,instance_id,request_key)
 VALUES($1,$2,$3::text::uuid,$4::text::uuid,$5) RETURNING version,allow_expedited,reason,published_at`,
		input.AllowExpedited, input.Reason, staff.StaffID, instance, key).Scan(&receipt.Version, &receipt.AllowExpedited, &receipt.Reason, &receipt.PublishedAt)
	if err != nil {
		databaseError(w, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 201, receipt)
}

type queueIntent struct {
	PolicyVersion int    `json:"policyVersion"`
	EntryKind     string `json:"entryKind"`
	Priority      string `json:"priority"`
	Reason        string `json:"reason"`
	ExpectedID    *int64 `json:"expectedId,omitempty"`
}
type queueAction struct {
	ID int64 `json:"id"`
	queueIntent
	Ticket     string    `json:"ticket"`
	RecordedAt time.Time `json:"recordedAt"`
}

// Admit an existing capacity-backed visit or reprioritize it under the published
// outpatient policy. Initial admission checks in the visit in the same transaction.
func (a app) admitOutpatient(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 32)
	key, instance := r.Header.Get("Idempotency-Key"), r.Header.Get("Demo-Instance")
	if err != nil || id < 1 || instance == "" || !requestKey.MatchString(key) {
		problem(w, 400, "Select a current appointment and provide a request key.")
		return
	}
	var input queueIntent
	if !decode(w, r, &input) {
		return
	}
	input.Reason = strings.TrimSpace(input.Reason)
	if (input.ExpectedID != nil && *input.ExpectedID < 0) || input.PolicyVersion < 1 || (input.EntryKind != "scheduled" && input.EntryKind != "walk_in") ||
		(input.Priority != "routine" && input.Priority != "expedited") || len(input.Reason) < 1 || len(input.Reason) > 200 {
		problem(w, 400, "Choose a published policy, visit kind, priority and reason of 1–200 bytes.")
		return
	}
	ctx := r.Context()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback(ctx)
	// Same facility-before-staff lock order as bookings and policy publication.
	if !a.lockBooking(w, r, tx) {
		return
	}
	var status string
	var start time.Time
	err = tx.QueryRow(ctx, "SELECT status,starts_at FROM appointments WHERE id=$1 FOR UPDATE", id).Scan(&status, &start)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Appointment not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	staff := requestStaffPrincipal(r)
	var receipt queueAction
	var savedID int64
	var savedExpected *int64
	err = tx.QueryRow(ctx, `SELECT x.id,x.policy_version,x.entry_kind,x.priority,x.reason,q.ticket::text,x.recorded_at,x.appointment_id,x.expected_id
 FROM outpatient_queue_actions x JOIN outpatient_queue_entries q ON q.appointment_id=x.appointment_id
 WHERE x.instance_id=$1::text::uuid AND x.staff_id=$2::text::uuid AND x.request_key=$3`, instance, staff.StaffID, key).
		Scan(&receipt.ID, &receipt.PolicyVersion, &receipt.EntryKind, &receipt.Priority, &receipt.Reason, &receipt.Ticket, &receipt.RecordedAt, &savedID, &savedExpected)
	if err == nil {
		if savedID != id || receipt.PolicyVersion != input.PolicyVersion || receipt.EntryKind != input.EntryKind || receipt.Priority != input.Priority || receipt.Reason != input.Reason || !sameExpected(savedExpected, input.ExpectedID) {
			problem(w, 409, "This queue key was already used for different details.")
			return
		}
		receipt.ExpectedID = savedExpected
		respond(w, 200, receipt)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	if input.ExpectedID != nil {
		var latest int64
		err = tx.QueryRow(ctx, `SELECT COALESCE(max(id),0) FROM outpatient_queue_actions WHERE appointment_id=$1 AND instance_id=$2::text::uuid`, id, instance).Scan(&latest)
		if err != nil {
			databaseError(w, err)
			return
		}
		if latest != *input.ExpectedID {
			problem(w, 409, "The queue entry changed. Refresh the queue.")
			return
		}
	}
	var p queuePolicy
	err = tx.QueryRow(ctx, `SELECT version,allow_expedited FROM outpatient_queue_policies ORDER BY version DESC LIMIT 1`).Scan(&p.Version, &p.AllowExpedited)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 409, "An administrator must publish an outpatient queue policy first.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if p.Version != input.PolicyVersion || (input.Priority == "expedited" && !p.AllowExpedited) {
		problem(w, 409, "Refresh the outpatient policy and select an allowed priority.")
		return
	}
	if status != "scheduled" && status != "checked_in" && status != "late" {
		problem(w, 409, "Only an active visit can enter or change its outpatient queue position.")
		return
	}
	// Walk-ins are registered and booked through normal capacity enforcement first.
	// Do not mark a future date's reservation as today's walk-in.
	if start.In(a.zone).Format(time.DateOnly) != time.Now().In(a.zone).Format(time.DateOnly) {
		problem(w, 409, "Outpatient queue admission requires a visit on the current facility date.")
		return
	}
	// Kind is a fact recorded at initial admission, not a priority override.
	var kind string
	err = tx.QueryRow(ctx, `SELECT entry_kind FROM outpatient_queue_actions WHERE appointment_id=$1 ORDER BY id LIMIT 1`, id).Scan(&kind)
	if err == nil && kind != input.EntryKind {
		problem(w, 409, "The admitted visit kind cannot change.")
		return
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	if status == "scheduled" {
		if _, err = tx.Exec(ctx, `WITH changed AS (UPDATE appointments SET status='checked_in' WHERE id=$1 RETURNING id,status)
   INSERT INTO appointment_events(appointment_id,status) SELECT id,status FROM changed`, id); err != nil {
			databaseError(w, err)
			return
		}
		if _, err = auditReceptionWrite(r, tx, "appointment.checked_in", id); err != nil {
			databaseError(w, err)
			return
		}
	}
	if _, err = tx.Exec(ctx, `INSERT INTO outpatient_queue_entries(appointment_id) VALUES($1) ON CONFLICT DO NOTHING`, id); err != nil {
		databaseError(w, err)
		return
	}
	err = tx.QueryRow(ctx, `INSERT INTO outpatient_queue_actions(appointment_id,policy_version,entry_kind,priority,reason,staff_id,instance_id,request_key,expected_id)
 VALUES($1,$2,$3,$4,$5,$6::text::uuid,$7::text::uuid,$8,$9)
 ON CONFLICT(instance_id,staff_id,request_key) DO NOTHING RETURNING id,recorded_at`,
		id, input.PolicyVersion, input.EntryKind, input.Priority, input.Reason, staff.StaffID, instance, key, input.ExpectedID).Scan(&receipt.ID, &receipt.RecordedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 409, "This queue key was already used. Retry the original request.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if err = tx.QueryRow(ctx, "SELECT ticket::text FROM outpatient_queue_entries WHERE appointment_id=$1", id).Scan(&receipt.Ticket); err != nil {
		databaseError(w, err)
		return
	}
	receipt.queueIntent = input
	if err = tx.Commit(ctx); err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 201, receipt)
}

// The display intentionally returns no appointment/patient IDs, names, booking
// times, admission reasons or staff identity. Tickets are random and stable.
func (a app) publicOutpatientQueue(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	a.renderOutpatientQueue(w, r, false)
}
func (a app) outpatientQueue(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	a.renderOutpatientQueue(w, r, true)
}
func (a app) renderOutpatientQueue(w http.ResponseWriter, r *http.Request, private bool) {
	now := time.Now().In(a.zone)
	day, err := parseFacilityDate(now.Format(time.DateOnly), a.zone)
	if err != nil {
		databaseError(w, err)
		return
	}
	department, ok := parseDepartmentFilter(w, r)
	if !ok {
		return
	}
	if !private {
		// Keep patient and staff data out of the public query entirely, not
		// merely out of its JSON representation.
		rows, err := a.db.Query(r.Context(), `SELECT q.ticket::text,a.service,a.status FROM outpatient_queue_entries q
 JOIN appointments a ON a.id=q.appointment_id
 JOIN LATERAL (SELECT priority FROM outpatient_queue_actions WHERE appointment_id=a.id ORDER BY id DESC LIMIT 1) last ON true
 WHERE a.status IN ('checked_in','late') AND a.starts_at >= $1 AND a.starts_at < $2
 AND ($3::bigint = -1 OR ($3 = 0 AND a.department_id IS NULL) OR a.department_id = $3)
 AND ($4::text = '' OR EXISTS (SELECT 1 FROM staff_grants g WHERE g.id::text=$4 AND g.active AND g.department_id IS NOT DISTINCT FROM a.department_id))
 ORDER BY CASE last.priority WHEN 'expedited' THEN 0 ELSE 1 END,q.entered_at,a.id`, day, day.AddDate(0, 0, 1), department, doctorScope(r))
		if err != nil {
			databaseError(w, err)
			return
		}
		defer rows.Close()
		type publicTicket struct {
			Ticket  string `json:"ticket"`
			Service string `json:"service"`
			Status  string `json:"status"`
		}
		result := []publicTicket{}
		for rows.Next() {
			var item publicTicket
			if err := rows.Scan(&item.Ticket, &item.Service, &item.Status); err != nil {
				databaseError(w, err)
				return
			}
			result = append(result, item)
		}
		if err := rows.Err(); err != nil {
			databaseError(w, err)
			return
		}
		respond(w, 200, result)
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT q.ticket::text,a.service,a.status,a.id,d.id::text,p.alias,a.starts_at,CASE WHEN $3 THEN p.full_name END,last.id,last.policy_version,last.entry_kind,last.priority,last.reason,last.recorded_at FROM outpatient_queue_entries q
 JOIN appointments a ON a.id=q.appointment_id JOIN patients p ON p.id=a.patient_id CROSS JOIN demo_instance d
 JOIN LATERAL (SELECT id,policy_version,entry_kind,priority,reason,recorded_at FROM outpatient_queue_actions WHERE appointment_id=a.id ORDER BY id DESC LIMIT 1) last ON true
 WHERE a.status IN ('checked_in','late') AND a.starts_at >= $1 AND a.starts_at < $2
 AND ($4::bigint = -1 OR ($4 = 0 AND a.department_id IS NULL) OR a.department_id = $4)
 AND ($5::text = '' OR EXISTS (SELECT 1 FROM staff_grants g WHERE g.id::text=$5 AND g.active AND g.department_id IS NOT DISTINCT FROM a.department_id))
 ORDER BY CASE last.priority WHEN 'expedited' THEN 0 ELSE 1 END,q.entered_at,a.id`, day, day.AddDate(0, 0, 1), private, department, doctorScope(r))
	if err != nil {
		databaseError(w, err)
		return
	}
	defer rows.Close()
	type privateTicket struct {
		Appointment appointment `json:"appointment"`
		Action      queueAction `json:"action"`
	}
	privateRows := []privateTicket{}
	for rows.Next() {
		var item privateTicket
		ap, ac := &item.Appointment, &item.Action
		if err := rows.Scan(&ac.Ticket, &ap.Service, &ap.Status, &ap.ID, &ap.Instance, &ap.Alias, &ap.StartsAt, &ap.FullName,
			&ac.ID, &ac.PolicyVersion, &ac.EntryKind, &ac.Priority, &ac.Reason, &ac.RecordedAt); err != nil {
			databaseError(w, err)
			return
		}
		privateRows = append(privateRows, item)
	}
	if err := rows.Err(); err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, privateRows)
}
