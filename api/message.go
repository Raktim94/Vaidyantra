package main

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type messageTemplate struct {
	ID          int64     `json:"id"`
	Purpose     string    `json:"purpose"`
	Body        string    `json:"body"`
	PublishedAt time.Time `json:"publishedAt"`
}

// Only the fixed delay placeholder is substituted; unsupported braces are
// rejected rather than leaving misleading or unexpanded variables in drafts.
func validMessageTemplate(purpose, body string) bool {
	if len(body) < 1 || len(body) > 1000 {
		return false
	}
	if purpose != "preparation" && purpose != "delay" && purpose != "absence" {
		return false
	}
	if purpose == "delay" && strings.Count(body, "{{delay}}") != 1 {
		return false
	}
	if purpose != "delay" && strings.Contains(body, "{{delay}}") {
		return false
	}
	rest := strings.ReplaceAll(body, "{{delay}}", "")
	return !strings.ContainsAny(rest, "{}")
}
func (a app) publishMessageTemplate(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Purpose string
		Body    string
	}
	if !decode(w, r, &input) {
		return
	}
	input.Body = strings.TrimSpace(input.Body)
	key, instance := r.Header.Get("Idempotency-Key"), r.Header.Get("Demo-Instance")
	if input.Purpose == "delay" && input.Body != "" && !strings.Contains(input.Body, "{{delay}}") {
		problem(w, 400, "A delay template must include {{delay}} where the delay goes.")
		return
	}
	if instance == "" || !requestKey.MatchString(key) || !validMessageTemplate(input.Purpose, input.Body) {
		problem(w, 400, "Provide a valid template, current database and request key.")
		return
	}
	ctx := r.Context()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback(ctx)
	if !checkDemoInstance(w, r, tx, instance) || !a.authorizeStaffWrite(w, r, tx, schedulePublish) {
		return
	}
	actor := requestStaffPrincipal(r).StaffID
	var receipt messageTemplate
	err = tx.QueryRow(ctx, `INSERT INTO reception_message_templates(purpose,body,staff_id,instance_id,request_key)
 VALUES($1,$2,$3::text::uuid,$4::text::uuid,$5) ON CONFLICT(instance_id,staff_id,request_key) DO NOTHING
 RETURNING id,purpose,body,published_at`, input.Purpose, input.Body, actor, instance, key).Scan(&receipt.ID, &receipt.Purpose, &receipt.Body, &receipt.PublishedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, `SELECT id,purpose,body,published_at FROM reception_message_templates WHERE instance_id=$1::text::uuid AND staff_id=$2::text::uuid AND request_key=$3`, instance, actor, key).Scan(&receipt.ID, &receipt.Purpose, &receipt.Body, &receipt.PublishedAt)
		if err != nil {
			databaseError(w, err)
			return
		}
		if receipt.Purpose != input.Purpose || receipt.Body != input.Body {
			problem(w, 409, "This template key was used for different details.")
			return
		}
		respond(w, 200, receipt)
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
	respond(w, 201, receipt)
}
func (a app) messageTemplates(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.Query(r.Context(), `SELECT t.id,t.purpose,t.body,t.published_at FROM reception_message_templates t JOIN demo_instance d ON d.id=t.instance_id ORDER BY t.id DESC LIMIT 100`)
	if err != nil {
		databaseError(w, err)
		return
	}
	data, err := pgx.CollectRows(rows, pgx.RowToStructByPos[messageTemplate])
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, append([]messageTemplate{}, data...))
}

type messageDraft struct {
	ID            int64     `json:"id"`
	AppointmentID int64     `json:"appointmentId"`
	TemplateID    int64     `json:"templateId"`
	DelayID       *int64    `json:"delayId"`
	AbsenceID     *int64    `json:"absenceId"`
	Content       string    `json:"content"`
	CreatedAt     time.Time `json:"createdAt"`
}

func (a app) createMessageDraft(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 32)
	key, instance := r.Header.Get("Idempotency-Key"), r.Header.Get("Demo-Instance")
	if err != nil || id < 1 {
		problem(w, 400, "Select the current appointment, template and request key.")
		return
	}
	var input struct {
		TemplateID int64
		DelayID    *int64
		AbsenceID  *int64
	}
	if !decode(w, r, &input) {
		return
	}
	if instance == "" || !requestKey.MatchString(key) || input.TemplateID < 1 || (input.DelayID != nil && *input.DelayID < 1) || (input.AbsenceID != nil && *input.AbsenceID < 1) {
		problem(w, 400, "Select the current appointment, template and request key.")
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
	// Serialize the request-key scope before locking a visit. Two requests with
	// the same key may name different appointments, so their appointment locks
	// alone cannot serialize the receipt lookup.
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('message-draft:' || $1::text || ':' || $2::text || ':' || $3::text, 0))`, instance, actor, key); err != nil {
		databaseError(w, err)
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
	var saved messageDraft
	err = tx.QueryRow(ctx, `SELECT id,appointment_id,template_id,delay_id,absence_id,content,created_at FROM reception_message_drafts WHERE instance_id=$1::text::uuid AND staff_id=$2::text::uuid AND request_key=$3`, instance, actor, key).Scan(&saved.ID, &saved.AppointmentID, &saved.TemplateID, &saved.DelayID, &saved.AbsenceID, &saved.Content, &saved.CreatedAt)
	if err == nil {
		sameDelay := (saved.DelayID == nil && input.DelayID == nil) || (saved.DelayID != nil && input.DelayID != nil && *saved.DelayID == *input.DelayID)
		if saved.AppointmentID != id || saved.TemplateID != input.TemplateID || !sameDelay || !sameExpected(saved.AbsenceID, input.AbsenceID) {
			problem(w, 409, "This draft key was already used for different details.")
			return
		}
		respond(w, 200, saved)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	var purpose, content string
	err = tx.QueryRow(ctx, `SELECT purpose,body FROM reception_message_templates WHERE id=$1 AND instance_id=$2::text::uuid`, input.TemplateID, instance).Scan(&purpose, &content)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Template not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if purpose != "delay" && input.DelayID != nil {
		problem(w, 400, "Only delay messages use a delay estimate.")
		return
	}
	if purpose != "absence" && input.AbsenceID != nil {
		problem(w, 400, "Only absence messages use a declared absence.")
		return
	}
	if purpose == "absence" {
		if input.AbsenceID == nil {
			problem(w, 400, "Select the declared absence.")
			return
		}
		// Coordinate with resolution: once a return or withdrawal commits, no
		// subsequent draft may be created from the resolved declaration.
		var lockedID int64
		err = tx.QueryRow(ctx, `SELECT id FROM provider_absences WHERE id=$1 AND instance_id=$2::text::uuid FOR UPDATE`, *input.AbsenceID, instance).Scan(&lockedID)
		if errors.Is(err, pgx.ErrNoRows) {
			problem(w, 409, "This booking is not affected by that absence. Refresh the affected list.")
			return
		}
		if err != nil {
			databaseError(w, err)
			return
		}
		// The absence must cover this booking's original provider and facility date.
		var covered bool
		err = tx.QueryRow(ctx, `SELECT status IN ('scheduled','checked_in','late') AND EXISTS (
 SELECT 1 FROM provider_absences pa, facility_scheduling_policies s
 WHERE pa.id=$2 AND pa.instance_id=$3::text::uuid AND s.version=a.scheduling_policy_version
  AND s.capacity->a.service->>'provider'=pa.provider
  AND (a.starts_at AT TIME ZONE $4)::date=pa.absence_date
  AND NOT EXISTS (SELECT 1 FROM provider_absence_events pe WHERE pe.absence_id=pa.id))
 FROM appointments a WHERE a.id=$1`, id, *input.AbsenceID, instance, a.zone.String()).Scan(&covered)
		if err != nil {
			databaseError(w, err)
			return
		}
		if !covered {
			problem(w, 409, "This booking is not affected by that absence. Refresh the affected list.")
			return
		}
	}
	if purpose == "preparation" && status != "scheduled" {
		problem(w, 409, "The appointment is no longer scheduled. Refresh the visit list.")
		return
	}
	if purpose == "delay" {
		if status != "scheduled" && status != "checked_in" && status != "late" {
			problem(w, 409, "The appointment is no longer waiting. Refresh the visit list.")
			return
		}
		if input.DelayID == nil {
			problem(w, 400, "Select the current delay estimate.")
			return
		}
		var latest int64
		var minutes int
		var uncertain bool
		err = tx.QueryRow(ctx, `SELECT id,minutes,uncertain FROM appointment_delays WHERE appointment_id=$1 AND instance_id=$2::text::uuid ORDER BY id DESC LIMIT 1`, id, instance).Scan(&latest, &minutes, &uncertain)
		if errors.Is(err, pgx.ErrNoRows) {
			problem(w, 409, "Refresh the delay estimate.")
			return
		}
		if err != nil {
			databaseError(w, err)
			return
		}
		if latest != *input.DelayID || (!uncertain && minutes == 0) {
			problem(w, 409, "The delay changed or was cleared. Refresh the estimate.")
			return
		}
		estimate := "duration currently unknown"
		if !uncertain {
			estimate = fmt.Sprintf("approximately %d minutes", minutes)
		}
		content = strings.ReplaceAll(content, "{{delay}}", estimate)
	}
	err = tx.QueryRow(ctx, `INSERT INTO reception_message_drafts(appointment_id,template_id,delay_id,absence_id,content,staff_id,instance_id,request_key)
 VALUES($1,$2,$3,$4,$5,$6::text::uuid,$7::text::uuid,$8) ON CONFLICT(instance_id,staff_id,request_key) DO NOTHING
 RETURNING id,appointment_id,template_id,delay_id,absence_id,content,created_at`, id, input.TemplateID, input.DelayID, input.AbsenceID, content, actor, instance, key).Scan(&saved.ID, &saved.AppointmentID, &saved.TemplateID, &saved.DelayID, &saved.AbsenceID, &saved.Content, &saved.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 409, "This draft key was already used. Retry the original request.")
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
func (a app) messageDrafts(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 32)
	instance := r.Header.Get("Demo-Instance")
	if err != nil || id < 1 || instance == "" {
		problem(w, 400, "Select an appointment from the current database.")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	if !checkDemoInstance(w, r, tx, instance) {
		return
	}
	rows, err := tx.Query(r.Context(), `SELECT m.id,m.appointment_id,m.template_id,m.delay_id,m.absence_id,m.content,m.created_at FROM reception_message_drafts m JOIN demo_instance d ON d.id=m.instance_id WHERE m.appointment_id=$1 ORDER BY m.id DESC LIMIT 100`, id)
	if err != nil {
		databaseError(w, err)
		return
	}
	data, err := pgx.CollectRows(rows, pgx.RowToStructByPos[messageDraft])
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, append([]messageDraft{}, data...))
}
