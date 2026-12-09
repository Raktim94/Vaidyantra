package main

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	syntheticFacilityZone = "Asia/Kolkata"
	localTimeLayout       = "2006-01-02T15:04"
)

type schedulingPolicy struct {
	Capacity     serviceCapacity `json:"capacity"`
	Version      int             `json:"version"`
	OpensMinute  int             `json:"opensMinute"`
	ClosesMinute int             `json:"closesMinute"`
	SlotMinutes  int             `json:"slotMinutes"`
	TimeZone     string          `json:"timeZone"`
}

type rowQuerier interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func loadSchedulingPolicy(ctx context.Context, db rowQuerier, date string, zone *time.Location) (schedulingPolicy, error) {
	policy := schedulingPolicy{TimeZone: zone.String()}
	err := db.QueryRow(ctx, `
		SELECT p.version, p.opens_minute, p.closes_minute, p.slot_minutes, p.capacity
		FROM facility_scheduling_policies p JOIN staff_facility f ON f.id = p.facility_id
		WHERE f.singleton AND p.effective_from <= $1::text::date
		ORDER BY p.effective_from DESC LIMIT 1`, date).
		Scan(&policy.Version, &policy.OpensMinute, &policy.ClosesMinute, &policy.SlotMinutes, &policy.Capacity)
	return policy, err
}

func parseFacilityDate(value string, zone *time.Location) (time.Time, error) {
	day, err := time.ParseInLocation(time.DateOnly, value, zone)
	if err != nil || day.Year() < 1 || day.Format(time.DateOnly) != value {
		return time.Time{}, fmt.Errorf("select a valid appointment date")
	}
	return day, nil
}

func (p schedulingPolicy) allows(start time.Time, service string) bool {
	minute := start.Hour()*60 + start.Minute()
	return minute >= p.OpensMinute && minute+p.Capacity.forService(service).Slots*p.SlotMinutes <= p.ClosesMinute &&
		(minute-p.OpensMinute)%p.SlotMinutes == 0
}

func clockTime(minute int) string {
	return fmt.Sprintf("%02d:%02d", minute/60, minute%60)
}

func (a app) scheduling(w http.ResponseWriter, r *http.Request) {
	today := time.Now().In(a.zone).Format(time.DateOnly)
	date := r.URL.Query().Get("date")
	if date == "" {
		date = today
	}
	if _, err := parseFacilityDate(date, a.zone); err != nil {
		problem(w, 400, "Select a valid appointment date.")
		return
	}
	policy, err := loadSchedulingPolicy(r.Context(), a.db, date, a.zone)
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, struct {
		schedulingPolicy
		Today string `json:"today"`
	}{policy, today})
}
