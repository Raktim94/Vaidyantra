package main

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type arrivalDay struct {
	Date    string `json:"date"`
	Service string `json:"service"`
	Count   int    `json:"count"`
}

// Count the first recorded check-in for each appointment by event date, not booked date.
// Rows with no recorded arrivals are omitted: the installation cannot prove coverage.
func arrivalHistory(ctx context.Context, db *pgxpool.Pool, start, end time.Time, zone *time.Location) ([]arrivalDay, error) {
	rows, err := db.Query(ctx, `SELECT to_char(first_arrival.at AT TIME ZONE $3, 'YYYY-MM-DD'), a.service, count(*)::int
FROM (SELECT appointment_id, min(recorded_at) AS at FROM appointment_events WHERE status='checked_in' GROUP BY appointment_id) first_arrival
JOIN appointments a ON a.id=first_arrival.appointment_id
WHERE first_arrival.at >= $1 AND first_arrival.at < $2
GROUP BY 1, a.service ORDER BY 1 DESC, a.service`, start, end, zone.String())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []arrivalDay{}
	for rows.Next() {
		var day arrivalDay
		if err := rows.Scan(&day.Date, &day.Service, &day.Count); err != nil {
			return nil, err
		}
		result = append(result, day)
	}
	return result, rows.Err()
}

func (a app) recordedArrivals(w http.ResponseWriter, r *http.Request) {
	now := time.Now().In(a.zone)
	end := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, a.zone)
	start := end.AddDate(0, 0, -14)
	days, err := arrivalHistory(r.Context(), a.db, start, end, a.zone)
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, struct {
		Start        string       `json:"start"`
		EndExclusive string       `json:"endExclusive"`
		TimeZone     string       `json:"timeZone"`
		Days         []arrivalDay `json:"days"`
	}{start.Format(time.DateOnly), end.Format(time.DateOnly), a.zone.String(), days})
}
