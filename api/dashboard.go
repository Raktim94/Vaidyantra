package main

import (
	"net/http"
	"time"
)

type dashboardDay struct {
	Date      string `json:"date"`
	Booked    int    `json:"booked"`
	HandedOff int    `json:"handedOff"`
	Cancelled int    `json:"cancelled"`
	NoShow    int    `json:"noShow"`
}

type dashboardActivity struct {
	At       time.Time `json:"at"`
	Status   string    `json:"status"`
	Alias    string    `json:"alias"`
	FullName *string   `json:"fullName,omitempty"`
	Service  string    `json:"service"`
}

type dashboardCount struct {
	Key   string `json:"key"`
	Count int    `json:"count"`
}

// A read-only summary for the Overview: 14 days back and 7 ahead, service mix,
// recent activity, the typical desk-to-doctor wait, and (for administrators) the team.
func (a app) dashboard(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	today := time.Now().In(a.zone)
	startDay, _ := parseFacilityDate(today.AddDate(0, 0, -13).Format(time.DateOnly), a.zone)
	endDay, _ := parseFacilityDate(today.AddDate(0, 0, 8).Format(time.DateOnly), a.zone)
	out := struct {
		Today        string              `json:"today"`
		Days         []dashboardDay      `json:"days"`
		Services     []dashboardCount    `json:"services"`
		Activity     []dashboardActivity `json:"activity"`
		Patients     int                 `json:"patients"`
		Upcoming     int                 `json:"upcoming"`
		AvgWaitMins  *float64            `json:"avgWaitMinutes"`
		TeamByRole   []dashboardCount    `json:"teamByRole,omitempty"`
		Departments  *int                `json:"departments,omitempty"` // active departments; administrators only, 0 means none set up
		WaitSamples  int                 `json:"waitSamples"`
		HandedOff14d int                 `json:"handedOff14d"`
	}{Today: today.Format(time.DateOnly), Days: []dashboardDay{}, Services: []dashboardCount{}, Activity: []dashboardActivity{}}

	index := map[string]int{}
	for d := startDay; d.Before(endDay); d = d.AddDate(0, 0, 1) {
		index[d.Format(time.DateOnly)] = len(out.Days)
		out.Days = append(out.Days, dashboardDay{Date: d.Format(time.DateOnly)})
	}
	rows, err := a.db.Query(ctx, `SELECT to_char(starts_at AT TIME ZONE $3, 'YYYY-MM-DD'), status, count(*)::int FROM appointments WHERE starts_at >= $1 AND starts_at < $2 GROUP BY 1, 2`, startDay, endDay, a.zone.String())
	if err != nil {
		databaseError(w, err)
		return
	}
	for rows.Next() {
		var day, status string
		var n int
		if err := rows.Scan(&day, &status, &n); err != nil {
			rows.Close()
			databaseError(w, err)
			return
		}
		i, ok := index[day]
		if !ok {
			continue
		}
		switch status {
		case "cancelled":
			out.Days[i].Cancelled += n
		case "no_show":
			out.Days[i].NoShow += n
		case "handed_off":
			out.Days[i].HandedOff += n
			out.Days[i].Booked += n
		default:
			out.Days[i].Booked += n
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		databaseError(w, err)
		return
	}
	for _, d := range out.Days {
		if d.Date > out.Today {
			out.Upcoming += d.Booked
		}
		if d.Date <= out.Today {
			out.HandedOff14d += d.HandedOff
		}
	}

	if rows, err = a.db.Query(ctx, `SELECT service, count(*)::int FROM appointments WHERE starts_at >= $1 AND starts_at < $2 AND status NOT IN ('cancelled','no_show') GROUP BY 1 ORDER BY 2 DESC`, today.AddDate(0, 0, -30), endDay); err != nil {
		databaseError(w, err)
		return
	}
	for rows.Next() {
		var c dashboardCount
		if err := rows.Scan(&c.Key, &c.Count); err != nil {
			rows.Close()
			databaseError(w, err)
			return
		}
		out.Services = append(out.Services, c)
	}
	rows.Close()

	if rows, err = a.db.Query(ctx, `SELECT e.recorded_at, e.status, p.alias, p.full_name, a.service FROM appointment_events e JOIN appointments a ON a.id = e.appointment_id JOIN patients p ON p.id = a.patient_id ORDER BY e.id DESC LIMIT 12`); err != nil {
		databaseError(w, err)
		return
	}
	for rows.Next() {
		var item dashboardActivity
		if err := rows.Scan(&item.At, &item.Status, &item.Alias, &item.FullName, &item.Service); err != nil {
			rows.Close()
			databaseError(w, err)
			return
		}
		out.Activity = append(out.Activity, item)
	}
	rows.Close()

	if err := a.db.QueryRow(ctx, `SELECT count(*)::int FROM patients`).Scan(&out.Patients); err != nil {
		databaseError(w, err)
		return
	}
	if err := a.db.QueryRow(ctx, `SELECT avg(EXTRACT(epoch FROM (h.t - c.t)) / 60), count(*)::int
 FROM (SELECT appointment_id, min(recorded_at) t FROM appointment_events WHERE status = 'checked_in' GROUP BY 1) c
 JOIN (SELECT appointment_id, min(recorded_at) t FROM appointment_events WHERE status = 'handed_off' GROUP BY 1) h USING (appointment_id)
 WHERE h.t >= clock_timestamp() - interval '14 days' AND h.t > c.t`).Scan(&out.AvgWaitMins, &out.WaitSamples); err != nil {
		databaseError(w, err)
		return
	}
	if a.staffAccess && requestStaffPrincipal(r).allows(staffManage) {
		if rows, err = a.db.Query(ctx, `SELECT g.role, count(DISTINCT s.id)::int FROM staff_accounts s JOIN staff_grants g ON g.staff_id = s.id WHERE s.enabled AND g.active AND s.issuer = $1 GROUP BY 1 ORDER BY 2 DESC, 1`, localIssuer); err != nil {
			databaseError(w, err)
			return
		}
		for rows.Next() {
			var c dashboardCount
			if err := rows.Scan(&c.Key, &c.Count); err != nil {
				rows.Close()
				databaseError(w, err)
				return
			}
			out.TeamByRole = append(out.TeamByRole, c)
		}
		rows.Close()
		var departments int
		if err := a.db.QueryRow(ctx, `SELECT count(*)::int FROM facility_departments WHERE active AND facility_id=$1::text::uuid`, requestStaffPrincipal(r).FacilityID).Scan(&departments); err != nil {
			databaseError(w, err)
			return
		}
		out.Departments = &departments
	}
	respond(w, 200, out)
}
