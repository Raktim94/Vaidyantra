package main

import (
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
)

type providerAbsence struct {
	ID         int64     `json:"id"`
	Provider   string    `json:"provider"`
	Date       string    `json:"date"`
	Reason     string    `json:"reason"`
	DeclaredAt time.Time `json:"declaredAt"`
}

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
	var saved providerAbsence
	read := `SELECT id,provider,absence_date::text,reason,declared_at FROM provider_absences WHERE instance_id=$1::text::uuid AND `
	err = tx.QueryRow(ctx, read+`staff_id=$2::text::uuid AND request_key=$3`, instance, actor, key).
		Scan(&saved.ID, &saved.Provider, &saved.Date, &saved.Reason, &saved.DeclaredAt)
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
	err = tx.QueryRow(ctx, `INSERT INTO provider_absences(provider,absence_date,reason,staff_id,instance_id,request_key)
 VALUES($1,$2::date,$3,$4::text::uuid,$5::text::uuid,$6) ON CONFLICT DO NOTHING
 RETURNING id,provider,absence_date::text,reason,declared_at`, input.Provider, day.Format(time.DateOnly), input.Reason, actor, instance, key).
		Scan(&saved.ID, &saved.Provider, &saved.Date, &saved.Reason, &saved.DeclaredAt)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 409, "This provider already has a declared absence on that date.")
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

func (a app) providerAbsences(w http.ResponseWriter, r *http.Request) {
	day, err := parseFacilityDate(r.URL.Query().Get("date"), a.zone)
	if err != nil {
		problem(w, 400, "Choose a facility date.")
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT p.id,p.provider,p.absence_date::text,p.reason,p.declared_at
 FROM provider_absences p JOIN demo_instance d ON d.id=p.instance_id WHERE p.absence_date=$1::date ORDER BY p.id`, day.Format(time.DateOnly))
	if err != nil {
		databaseError(w, err)
		return
	}
	data, err := pgx.CollectRows(rows, pgx.RowToStructByPos[providerAbsence])
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, append([]providerAbsence{}, data...))
}

// Filter by the provider assigned to the original booking, even if its
// service has a different provider in a newer schedule.
func (a app) affectedAppointments(w http.ResponseWriter, r *http.Request) {
	day, err := parseFacilityDate(r.URL.Query().Get("date"), a.zone)
	provider := r.URL.Query().Get("provider")
	if err != nil || !requestKey.MatchString(provider) {
		problem(w, 400, "Choose a facility date and a provider.")
		return
	}
	rows, err := a.db.Query(r.Context(), `
		SELECT a.id, d.id::text, p.alias, a.service, a.starts_at, a.status,
        COALESCE((SELECT max(id) FROM appointment_delays WHERE appointment_id=a.id AND instance_id=d.id),0),
        COALESCE((SELECT max(id) FROM appointment_notice_attempts WHERE appointment_id=a.id AND instance_id=d.id),0),
        (SELECT pa.id FROM provider_absences pa WHERE pa.instance_id=d.id AND pa.provider=$3 AND pa.absence_date=$4::date)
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
		LatestDelayID  int64     `json:"latestDelayId"`
		LatestNoticeID int64     `json:"latestNoticeId"`
		AbsenceID      *int64    `json:"absenceId"`
	}
	result := []affectedRow{}
	for rows.Next() {
		var item affectedRow
		if err := rows.Scan(&item.ID, &item.Instance, &item.Alias, &item.Service, &item.StartsAt, &item.Status, &item.LatestDelayID, &item.LatestNoticeID, &item.AbsenceID); err != nil {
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
