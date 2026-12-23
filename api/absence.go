package main

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type providerAbsence struct {
	ID         int64     `json:"id"`
	Provider   string    `json:"provider"`
	Date       string    `json:"date"`
	Reason     string    `json:"reason"`
	DeclaredAt time.Time `json:"declaredAt"`
	// Status is active, withdrawn or returned. The declaration itself never changes.
	Status     string     `json:"status"`
	Note       *string    `json:"note"`
	ResolvedAt *time.Time `json:"resolvedAt"`
}

// absenceColumns reads a declaration with its single resolution event, if any.
const absenceColumns = `p.id,p.provider,p.absence_date::text,p.reason,p.declared_at,COALESCE(e.kind,'active'),e.note,e.recorded_at`
const absenceFrom = ` provider_absences p LEFT JOIN provider_absence_events e ON e.absence_id=p.id `

// Declare that a provider cannot see patients on a facility date. This records
// the reason and actor for the affected-bookings worklist; it does not cancel,
// move or notify anyone, so reception still decides each booking's next step.
func (a app) declareAbsence(w http.ResponseWriter, r *http.Request) {
	key, instance := r.Header.Get("Idempotency-Key"), r.Header.Get("Demo-Instance")
	var input struct {
		Provider string
		Date     string
		Reason   string
	}
	if !decode(w, r, &input) {
		return
	}
	day, err := parseFacilityDate(input.Date, a.zone)
	switch input.Reason {
	case "sick", "leave", "training", "other":
	default:
		err = errors.New("reason")
	}
	if err != nil || instance == "" || !requestKey.MatchString(key) || !requestKey.MatchString(input.Provider) {
		problem(w, 400, "Provide a provider, facility date, reason, current database and request key.")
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
	// Serialize retries by actor and request key before looking for a receipt.
	// The provider/date lock alone cannot coordinate a reused key with a
	// different provider or date.
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('absence-declare:' || $1::text || ':' || $2::text || ':' || $3::text, 0))`, instance, actor, key); err != nil {
		databaseError(w, err)
		return
	}
	var saved providerAbsence
	err = tx.QueryRow(ctx, `SELECT `+absenceColumns+` FROM`+absenceFrom+`WHERE p.instance_id=$1::text::uuid AND p.staff_id=$2::text::uuid AND p.request_key=$3`, instance, actor, key).
		Scan(&saved.ID, &saved.Provider, &saved.Date, &saved.Reason, &saved.DeclaredAt, &saved.Status, &saved.Note, &saved.ResolvedAt)
	if err == nil {
		if saved.Provider != input.Provider || saved.Date != input.Date || saved.Reason != input.Reason {
			problem(w, 409, "This absence key was already used for different details.")
			return
		}
		respond(w, 200, saved)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('absence:' || $1::text || ':' || $2::text || ':' || $3::text))`, instance, input.Provider, day.Format(time.DateOnly)); err != nil {
		databaseError(w, err)
		return
	}
	var inEffect bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM provider_absences p WHERE p.instance_id=$1::text::uuid AND p.provider=$2 AND p.absence_date=$3::date
 AND NOT EXISTS (SELECT 1 FROM provider_absence_events e WHERE e.absence_id=p.id))`, instance, input.Provider, day.Format(time.DateOnly)).Scan(&inEffect); err != nil {
		databaseError(w, err)
		return
	}
	if inEffect {
		problem(w, 409, "This provider already has an absence in effect on that date. Withdraw it first if it was a mistake.")
		return
	}
	saved.Status = "active"
	err = tx.QueryRow(ctx, `INSERT INTO provider_absences(provider,absence_date,reason,staff_id,instance_id,request_key)
 VALUES($1,$2::date,$3,$4::text::uuid,$5::text::uuid,$6)
 RETURNING id,provider,absence_date::text,reason,declared_at`, input.Provider, day.Format(time.DateOnly), input.Reason, actor, instance, key).
		Scan(&saved.ID, &saved.Provider, &saved.Date, &saved.Reason, &saved.DeclaredAt)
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

func (a app) providerAbsences(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	day, err := parseFacilityDate(r.URL.Query().Get("date"), a.zone)
	if err != nil {
		problem(w, 400, "Choose a facility date.")
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT `+absenceColumns+`
 FROM`+absenceFrom+`JOIN demo_instance d ON d.id=p.instance_id WHERE p.absence_date=$1::date ORDER BY p.id`, day.Format(time.DateOnly))
	if err != nil {
		databaseError(w, err)
		return
	}
	data, err := pgx.CollectRows(rows, pgx.RowToStructByPos[providerAbsence])
	if err != nil {
		databaseError(w, err)
		return
	}
	w.Header().Set("X-Facility-Date", time.Now().In(a.zone).Format(time.DateOnly))
	respond(w, 200, append([]providerAbsence{}, data...))
}

// Filter by the provider assigned to the original booking, even if its
// service has a different provider in a newer schedule.
func (a app) affectedAppointments(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	day, err := parseFacilityDate(r.URL.Query().Get("date"), a.zone)
	provider := r.URL.Query().Get("provider")
	if err != nil || !requestKey.MatchString(provider) {
		problem(w, 400, "Choose a facility date and a provider.")
		return
	}
	rows, err := a.db.Query(r.Context(), `
		SELECT a.id, d.id::text, p.alias, a.service, a.starts_at, a.status, p.full_name,
        COALESCE((SELECT max(id) FROM appointment_delays WHERE appointment_id=a.id AND instance_id=d.id),0),
        COALESCE((SELECT max(id) FROM appointment_notice_attempts WHERE appointment_id=a.id AND instance_id=d.id),0),
        (SELECT pa.id FROM provider_absences pa WHERE pa.instance_id=d.id AND pa.provider=$3 AND pa.absence_date=$4::date
          AND NOT EXISTS (SELECT 1 FROM provider_absence_events pe WHERE pe.absence_id=pa.id))
		FROM appointments a
		JOIN facility_scheduling_policies s ON s.version = a.scheduling_policy_version
		JOIN patients p ON p.id = a.patient_id
		CROSS JOIN demo_instance d
		WHERE a.starts_at >= $1 AND a.starts_at < $2
			AND a.status IN ('scheduled', 'checked_in', 'late')
			AND s.capacity->a.service->>'provider' = $3
		ORDER BY a.starts_at, a.id`, day, day.AddDate(0, 0, 1), provider, day.Format(time.DateOnly))
	if err != nil {
		databaseError(w, err)
		return
	}
	defer rows.Close()
	type affectedRow struct {
		ID             int       `json:"id"`
		Instance       string    `json:"instance"`
		Alias          string    `json:"alias"`
		Service        string    `json:"service"`
		StartsAt       time.Time `json:"startsAt"`
		Status         string    `json:"status"`
		FullName       *string   `json:"fullName,omitempty"`
		LatestDelayID  int64     `json:"latestDelayId"`
		LatestNoticeID int64     `json:"latestNoticeId"`
		AbsenceID      *int64    `json:"absenceId"`
	}
	result := []affectedRow{}
	for rows.Next() {
		var item affectedRow
		if err := rows.Scan(&item.ID, &item.Instance, &item.Alias, &item.Service, &item.StartsAt, &item.Status, &item.FullName, &item.LatestDelayID, &item.LatestNoticeID, &item.AbsenceID); err != nil {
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
}

// Record that a declaration was a mistake (withdrawn) or that the clinician came
// back early (returned). The declaration is not edited: one immutable event
// ends its effect. Drafts already written stay on record; no booking is changed.
func (a app) resolveAbsence(w http.ResponseWriter, r *http.Request) {
	key, instance := r.Header.Get("Idempotency-Key"), r.Header.Get("Demo-Instance")
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var input struct {
		Kind string
		Note string
	}
	if !decode(w, r, &input) {
		return
	}
	input.Note = strings.TrimSpace(input.Note)
	if err != nil || id < 1 || (input.Kind != "withdrawn" && input.Kind != "returned") || input.Note == "" || len(input.Note) > 500 || instance == "" || !requestKey.MatchString(key) {
		problem(w, 400, "Provide withdrawn or returned, a note of 1–500 bytes, the current database and a request key.")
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
	// Recheck the receipt after any concurrent request using the same key has
	// finished, including when the requests name different absences.
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('absence-resolve:' || $1::text || ':' || $2::text || ':' || $3::text, 0))`, instance, actor, key); err != nil {
		databaseError(w, err)
		return
	}
	var absenceID int64
	var kind, note string
	err = tx.QueryRow(ctx, `SELECT absence_id,kind,note FROM provider_absence_events WHERE instance_id=$1::text::uuid AND staff_id=$2::text::uuid AND request_key=$3`, instance, actor, key).Scan(&absenceID, &kind, &note)
	if err == nil {
		if absenceID != id || kind != input.Kind || note != input.Note {
			problem(w, 409, "This request key was already used for different details.")
			return
		}
		replay, lerr := loadAbsence(ctx, tx, id)
		if lerr != nil {
			databaseError(w, lerr)
			return
		}
		respond(w, 200, replay)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	var date time.Time
	var resolved bool
	// Lock the declaration so two staff cannot resolve it at once.
	err = tx.QueryRow(ctx, `SELECT absence_date FROM provider_absences WHERE id=$1 AND instance_id=$2::text::uuid FOR UPDATE`, id, instance).Scan(&date)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Absence not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	// Read after acquiring the lock so a concurrent committed resolution is
	// visible even if the lock was contested when this transaction started.
	if err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM provider_absence_events WHERE absence_id=$1)`, id).Scan(&resolved); err != nil {
		databaseError(w, err)
		return
	}
	if resolved {
		problem(w, 409, "This absence was already withdrawn or ended. Refresh the list.")
		return
	}
	// Compare calendar days: the stored date is midnight UTC, not facility midnight.
	if input.Kind == "returned" && date.Format(time.DateOnly) > time.Now().In(a.zone).Format(time.DateOnly) {
		problem(w, 409, "The absence has not started. Withdraw it instead.")
		return
	}
	if _, err = tx.Exec(ctx, `INSERT INTO provider_absence_events(absence_id,kind,note,staff_id,instance_id,request_key)
 VALUES($1,$2,$3,$4::text::uuid,$5::text::uuid,$6)`, id, input.Kind, input.Note, actor, instance, key); err != nil {
		databaseError(w, err)
		return
	}
	saved, err := loadAbsence(ctx, tx, id)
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

func loadAbsence(ctx context.Context, tx pgx.Tx, id int64) (providerAbsence, error) {
	var saved providerAbsence
	err := tx.QueryRow(ctx, `SELECT `+absenceColumns+` FROM`+absenceFrom+`WHERE p.id=$1`, id).
		Scan(&saved.ID, &saved.Provider, &saved.Date, &saved.Reason, &saved.DeclaredAt, &saved.Status, &saved.Note, &saved.ResolvedAt)
	return saved, err
}
