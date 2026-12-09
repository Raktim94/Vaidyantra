package main

import (
	"net/http"

	"github.com/jackc/pgx/v5"
)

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
		SELECT a.id, d.id::text, p.alias, a.service, a.starts_at, a.status
		FROM appointments a
		JOIN facility_scheduling_policies s ON s.version = a.scheduling_policy_version
		JOIN patients p ON p.id = a.patient_id
		CROSS JOIN demo_instance d
		WHERE a.starts_at >= $1 AND a.starts_at < $2
			AND a.status IN ('scheduled', 'checked_in', 'late')
			AND s.capacity->a.service->>'provider' = $3
		ORDER BY a.starts_at, a.id`, day, day.AddDate(0, 0, 1), provider)
	if err != nil {
		databaseError(w, err)
		return
	}
	result, err := pgx.CollectRows(rows, pgx.RowToStructByPos[appointment])
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, append([]appointment{}, result...))
}
