package main

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type scheduleVersion struct {
	Version       int        `json:"version"`
	EffectiveFrom *string    `json:"effectiveFrom"`
	OpensMinute   int        `json:"opensMinute"`
	ClosesMinute  int        `json:"closesMinute"`
	SlotMinutes   int        `json:"slotMinutes"`
	PublishedAt   *time.Time `json:"publishedAt,omitempty"`
	PublishedBy   *string    `json:"publishedBy,omitempty"`
	RequestID     *string    `json:"requestId,omitempty"`
	Reason        *string    `json:"reason,omitempty"`
}

func (a app) schedulingVersions(w http.ResponseWriter, r *http.Request) {
	before := 0
	if raw := r.URL.Query().Get("beforeVersion"); raw != "" {
		var err error
		before, err = strconv.Atoi(raw)
		if err != nil || before < 1 || before > 2147483647 {
			problem(w, 400, "Select a valid policy version.")
			return
		}
	}
	rows, err := a.db.Query(r.Context(), `
		SELECT p.version, NULLIF(p.effective_from, '-infinity')::text,
			p.opens_minute, p.closes_minute, p.slot_minutes,
			q.published_at, q.staff_id::text, q.request_id::text, q.reason
		FROM facility_scheduling_policies p
		LEFT JOIN scheduling_publications q ON q.version = p.version
		WHERE p.facility_id = $1::text::uuid AND ($2 = 0 OR p.version < $2)
		ORDER BY p.version DESC LIMIT 100`, requestStaffPrincipal(r).FacilityID, before)
	if err != nil {
		databaseError(w, err)
		return
	}
	data, err := pgx.CollectRows(rows, pgx.RowToStructByPos[scheduleVersion])
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, append([]scheduleVersion{}, data...))
}

type publicationDraft struct {
	EffectiveFrom string
	OpensMinute   int
	ClosesMinute  int
	SlotMinutes   int
	Reason        string
}

func (a app) publishSchedulingPolicy(w http.ResponseWriter, r *http.Request) {
	var draft publicationDraft
	if !decode(w, r, &draft) {
		return
	}
	start, err := parseFacilityDate(draft.EffectiveFrom, a.zone)
	draft.Reason = strings.TrimSpace(draft.Reason)
	if err != nil || draft.OpensMinute < 0 || draft.ClosesMinute > 1440 ||
		draft.ClosesMinute <= draft.OpensMinute || draft.SlotMinutes <= 0 ||
		(draft.ClosesMinute-draft.OpensMinute)%draft.SlotMinutes != 0 || draft.Reason == "" {
		problem(w, 400, "Provide a valid effective date, opening and closing times, whole slots, and a publication reason.")
		return
	}
	// PostgreSQL counts characters, so use the same length calculation here.
	if len([]rune(draft.Reason)) > 500 || strings.ContainsRune(draft.Reason, 0) {
		problem(w, 400, "Provide a publication reason of up to 500 characters.")
		return
	}
	ctx := r.Context()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback(ctx)
	if !checkDemoInstance(w, r, tx, r.Header.Get("Demo-Instance")) {
		return
	}
	facilityID := requestStaffPrincipal(r).FacilityID
	var found bool
	// An exclusive policy writer and shared booking locks serialize this change
	// with booking while allowing concurrent unrelated bookings.
	err = tx.QueryRow(ctx, `
		SELECT singleton FROM staff_facility WHERE id = $1::text::uuid AND singleton FOR NO KEY UPDATE`,
		facilityID).Scan(&found)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 403, "This staff session cannot publish for the facility.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	principal, _, err := readStaffSession(r, tx, true)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 401, "A current staff session is required.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if principal.FacilityID != facilityID || !principal.allows(schedulePublish) {
		problem(w, 403, "This staff role cannot publish scheduling policies.")
		return
	}

	reply := struct {
		Version   int    `json:"version"`
		RequestID string `json:"requestId"`
	}{}
	saved := publicationDraft{EffectiveFrom: draft.EffectiveFrom}
	var savedActor, savedInstance string
	err = tx.QueryRow(ctx, `
		SELECT p.version, q.request_id::text, p.opens_minute, p.closes_minute,
			p.slot_minutes, q.reason, q.staff_id::text, q.instance_id::text
		FROM facility_scheduling_policies p
		JOIN scheduling_publications q ON q.version = p.version
		WHERE p.facility_id = $1::text::uuid AND p.effective_from = $2::text::date`,
		facilityID, draft.EffectiveFrom).Scan(&reply.Version, &reply.RequestID, &saved.OpensMinute, &saved.ClosesMinute,
		&saved.SlotMinutes, &saved.Reason, &savedActor, &savedInstance)
	if err == nil {
		if saved != draft || savedActor != principal.StaffID || savedInstance != principal.instanceID {
			problem(w, 409, "A scheduling policy already applies from that date.")
			return
		}
		setAuditRequestID(w, reply.RequestID)
		respond(w, 200, reply)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}

	if draft.EffectiveFrom <= time.Now().In(a.zone).Format(time.DateOnly) {
		problem(w, 400, "The effective date must be after today at the facility.")
		return
	}
	var laterPolicy, reserved bool
	err = tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM facility_scheduling_policies
			WHERE facility_id = $1::text::uuid AND effective_from >= $2::text::date),
			EXISTS (SELECT 1 FROM appointments
				WHERE starts_at >= $3 AND status <> 'cancelled')`,
		facilityID, draft.EffectiveFrom, start).Scan(&laterPolicy, &reserved)
	if err != nil {
		databaseError(w, err)
		return
	}
	if laterPolicy || reserved {
		problem(w, 409, "Choose a date after the last published policy and all existing reservations.")
		return
	}
	err = tx.QueryRow(ctx, `
		WITH next_version AS (
			INSERT INTO facility_scheduling_policies
				(version, facility_id, effective_from, opens_minute, closes_minute, slot_minutes)
			SELECT MAX(version) + 1, $1::text::uuid, $2::text::date, $3, $4, $5
			FROM facility_scheduling_policies
			RETURNING version
		)
		INSERT INTO scheduling_publications (version, staff_id, instance_id, reason)
		SELECT version, $6::text::uuid, $7::text::uuid, $8 FROM next_version
		RETURNING version, request_id::text`, facilityID, draft.EffectiveFrom, draft.OpensMinute,
		draft.ClosesMinute, draft.SlotMinutes, principal.StaffID, principal.instanceID, draft.Reason).
		Scan(&reply.Version, &reply.RequestID)
	if err != nil {
		databaseError(w, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		databaseError(w, err)
		return
	}
	setAuditRequestID(w, reply.RequestID)
	respond(w, 201, reply)
}
