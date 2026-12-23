package main

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

// Fallback intervals for the synthetic demo, not clinically validated timings.
var emergencyIntervals = [...]int{0, 5, 15, 30, 60, 120}

type emergencyCase struct {
	ID                 int64     `json:"id"`
	Subject            string    `json:"subject"`
	ArrivalNote        string    `json:"arrivalNote"`
	TriageLevel        int       `json:"triageLevel"`
	State              string    `json:"state"`
	Destination        string    `json:"destination"`
	NextReassessmentAt time.Time `json:"nextReassessmentAt"`
	Revision           int       `json:"revision"`
	CreatedBy          string    `json:"createdBy"`
	Overdue            bool      `json:"overdue"`
}

const emergencyColumns = `id,subject,arrival_note,triage_level,state,destination,next_reassessment_at,revision,created_by::text,(clock_timestamp()>next_reassessment_at AND state IN ('waiting','in_assessment','reassessment_due'))`

func scanEmergency(row pgx.Row) (c emergencyCase, err error) {
	err = row.Scan(&c.ID, &c.Subject, &c.ArrivalNote, &c.TriageLevel, &c.State, &c.Destination, &c.NextReassessmentAt, &c.Revision, &c.CreatedBy, &c.Overdue)
	return
}
func (a app) listEmergency(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.Query(r.Context(), `SELECT `+emergencyColumns+` FROM emergency_cases c WHERE EXISTS (SELECT 1 FROM demo_instance d WHERE d.id=c.instance_id) AND state IN ('waiting','in_assessment','reassessment_due','referral_pending') ORDER BY (clock_timestamp()>next_reassessment_at AND state IN ('waiting','in_assessment','reassessment_due')) DESC,triage_level,id`)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer rows.Close()
	out := []emergencyCase{}
	for rows.Next() {
		c, e := scanEmergency(rows)
		if e != nil {
			databaseError(w, e)
			return
		}
		out = append(out, c)
	}
	if rows.Err() != nil {
		databaseError(w, rows.Err())
		return
	}
	respond(w, 200, out)
}
func (a app) createEmergency(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Subject     string `json:"subject"`
		ArrivalNote string `json:"arrivalNote"`
		TriageLevel int    `json:"triageLevel"`
	}
	if !decode(w, r, &in) {
		return
	}
	in.Subject = strings.TrimSpace(in.Subject)
	in.ArrivalNote = strings.TrimSpace(in.ArrivalNote)
	instance, key := r.Header.Get("Demo-Instance"), r.Header.Get("Idempotency-Key")
	if instance == "" || !requestKey.MatchString(key) || utf8.RuneCountInString(in.Subject) < 1 || utf8.RuneCountInString(in.Subject) > 100 || utf8.RuneCountInString(in.ArrivalNote) > 200 || in.TriageLevel < 1 || in.TriageLevel > 5 {
		problem(w, 400, "Provide a valid synthetic reference, note, triage level and request key.")
		return
	}
	tx, ok := a.beginWorkflow(w, r, instance, emergencyWork)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context())
	actor := requestStaffPrincipal(r).StaffID
	saved, err := scanEmergency(tx.QueryRow(r.Context(), `SELECT `+emergencyColumns+` FROM emergency_cases WHERE instance_id=$1::uuid AND created_by=$2::uuid AND request_key=$3`, instance, actor, key))
	if err == nil {
		var originalLevel int
		if err = tx.QueryRow(r.Context(), `SELECT triage_level FROM emergency_events WHERE case_id=$1 AND revision=1`, saved.ID).Scan(&originalLevel); err != nil {
			databaseError(w, err)
			return
		}
		if saved.Subject != in.Subject || saved.ArrivalNote != in.ArrivalNote || originalLevel != in.TriageLevel {
			problem(w, 409, "This key was used for different details.")
			return
		}
		respond(w, 200, saved)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	saved, err = scanEmergency(tx.QueryRow(r.Context(), `INSERT INTO emergency_cases(instance_id,subject,arrival_note,triage_level,state,next_reassessment_at,created_by,request_key) VALUES($1::uuid,$2,$3,$4,'waiting',clock_timestamp()+COALESCE((SELECT minutes FROM emergency_triage_intervals WHERE level=$4),$5::int)*interval '1 minute',$6::uuid,$7) RETURNING `+emergencyColumns, instance, in.Subject, in.ArrivalNote, in.TriageLevel, emergencyIntervals[in.TriageLevel], actor, key))
	if err == nil {
		_, err = tx.Exec(r.Context(), `INSERT INTO emergency_events(case_id,revision,event,triage_level,actor_staff_id) VALUES($1,1,'arrival',$2,$3::uuid)`, saved.ID, in.TriageLevel, actor)
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if !a.commitWorkflow(w, r, tx, "emergency.create", saved.ID) {
		return
	}
	respond(w, 201, saved)
}
func (a app) changeEmergency(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var in struct {
		Action           string `json:"action"`
		ExpectedRevision int    `json:"expectedRevision"`
		TriageLevel      int    `json:"triageLevel"`
		Destination      string `json:"destination"`
	}
	if !decode(w, r, &in) {
		return
	}
	in.Destination = strings.TrimSpace(in.Destination)
	if err != nil || id < 1 || in.ExpectedRevision < 1 || utf8.RuneCountInString(in.Destination) > 100 {
		problem(w, 400, "Provide a valid case and revision.")
		return
	}
	tx, ok := a.beginWorkflow(w, r, r.Header.Get("Demo-Instance"), emergencyWork)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context())
	c, err := scanEmergency(tx.QueryRow(r.Context(), `SELECT `+emergencyColumns+` FROM emergency_cases WHERE id=$1 AND instance_id=$2::uuid FOR UPDATE`, id, r.Header.Get("Demo-Instance")))
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Case not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	role, actor := requestStaffPrincipal(r).Role, requestStaffPrincipal(r).StaffID
	if c.Revision != in.ExpectedRevision {
		problem(w, 409, "This case changed.")
		return
	}
	state := c.State
	level := c.TriageLevel
	destination := c.Destination
	reset := false
	valid := false
	switch in.Action {
	case "start":
		valid = c.State == "waiting" && (role == "nurse" || role == "doctor")
		state = "in_assessment"
	case "due":
		valid = c.State == "in_assessment" && (role == "nurse" || role == "doctor")
		state = "reassessment_due"
	case "reassess":
		if role != "nurse" && role != "doctor" {
			problem(w, 403, "This role cannot reassess.")
			return
		}
		if in.TriageLevel < 1 || in.TriageLevel > 5 {
			problem(w, 400, "Select a triage level.")
			return
		}
		if in.TriageLevel > c.TriageLevel && role != "doctor" {
			problem(w, 403, "Only a doctor can lower urgency.")
			return
		}
		valid = c.State == "in_assessment" || c.State == "reassessment_due"
		state = "in_assessment"
		level = in.TriageLevel
		reset = true
	case "refer", "admit", "discharge":
		if role != "doctor" {
			problem(w, 403, "Only a doctor can decide disposition.")
			return
		}
		valid = c.State == "in_assessment" || c.State == "reassessment_due"
		switch in.Action {
		case "refer":
			if in.Destination == "" {
				problem(w, 400, "Provide a destination.")
				return
			}
			state = "referral_pending"
			destination = in.Destination
		case "admit":
			state = "admitted_to_ward"
		case "discharge":
			state = "discharged"
		}
	case "accepted_by_receiver":
		if role != "nurse" && role != "doctor" {
			problem(w, 403, "This role cannot accept a referral.")
			return
		}
		valid = c.State == "referral_pending"
		if valid {
			var referringActor string
			err = tx.QueryRow(r.Context(), `SELECT actor_staff_id::text FROM emergency_events WHERE case_id=$1 AND event='refer' ORDER BY revision DESC LIMIT 1`, id).Scan(&referringActor)
			if err != nil {
				databaseError(w, err)
				return
			}
			if referringActor == actor {
				problem(w, 409, "A different actor must accept the referral.")
				return
			}
		}
		state = "referred_out"
	}
	if !valid {
		problem(w, 409, "This transition is invalid.")
		return
	}
	updated, err := scanEmergency(tx.QueryRow(r.Context(), `UPDATE emergency_cases SET state=$2,triage_level=$3,destination=$4,next_reassessment_at=CASE WHEN $5 THEN clock_timestamp()+COALESCE((SELECT minutes FROM emergency_triage_intervals WHERE level=$3),$6::int)*interval '1 minute' ELSE next_reassessment_at END,revision=revision+1 WHERE id=$1 RETURNING `+emergencyColumns, id, state, level, destination, reset, emergencyIntervals[level]))
	if err == nil {
		_, err = tx.Exec(r.Context(), `INSERT INTO emergency_events(case_id,revision,event,triage_level,actor_staff_id) VALUES($1,$2,$3,$4,$5::uuid)`, id, updated.Revision, in.Action, level, actor)
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if !a.commitWorkflow(w, r, tx, "emergency.change", id) {
		return
	}
	respond(w, 200, updated)
}

type intervalSettings struct {
	Minutes []int `json:"minutes"`
}

func readEmergencyIntervals(ctx context.Context, db rowQuerier) (intervalSettings, error) {
	var settings intervalSettings
	err := db.QueryRow(ctx, `SELECT array_agg(COALESCE(i.minutes, d.minutes) ORDER BY d.level)
		FROM unnest($1::int[]) WITH ORDINALITY AS d(minutes, level)
		LEFT JOIN emergency_triage_intervals i ON i.level=d.level`, emergencyIntervals[1:]).Scan(&settings.Minutes)
	return settings, err
}

func (a app) getEmergencyIntervals(w http.ResponseWriter, r *http.Request) {
	settings, err := readEmergencyIntervals(r.Context(), a.db)
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, settings)
}

func (a app) setEmergencyIntervals(w http.ResponseWriter, r *http.Request) {
	var in intervalSettings
	if !decode(w, r, &in) {
		return
	}
	if len(in.Minutes) != 5 {
		problem(w, 400, "Provide all five intervals.")
		return
	}
	for i, minutes := range in.Minutes {
		if minutes < 1 || minutes > 480 || (i > 0 && minutes < in.Minutes[i-1]) {
			problem(w, 400, "Use 1 to 480 minutes in nondecreasing order by level.")
			return
		}
	}
	ctx := r.Context()
	tx, ok := a.beginWorkflow(w, r, r.Header.Get("Demo-Instance"), staffManage)
	if !ok {
		return
	}
	defer tx.Rollback(ctx)
	old, err := readEmergencyIntervals(ctx, tx)
	if err != nil {
		databaseError(w, err)
		return
	}
	actor := requestStaffPrincipal(r).StaffID
	var eventID int64
	for i, minutes := range in.Minutes {
		if old.Minutes[i] == minutes {
			continue
		}
		err = tx.QueryRow(ctx, `WITH changed AS (
			INSERT INTO emergency_triage_intervals(level, minutes, updated_by) VALUES ($1,$2,$3::uuid)
			ON CONFLICT (level) DO UPDATE SET minutes=excluded.minutes, updated_by=excluded.updated_by, updated_at=excluded.updated_at
			RETURNING level, minutes, updated_by
		) INSERT INTO emergency_triage_interval_events(level, old_minutes, new_minutes, actor_staff_id)
		SELECT level,$4,minutes,updated_by FROM changed RETURNING id`, i+1, minutes, actor, old.Minutes[i]).Scan(&eventID)
		if err != nil {
			databaseError(w, err)
			return
		}
	}
	if eventID == 0 || a.commitWorkflow(w, r, tx, "emergency.intervals", eventID) {
		respond(w, 200, in)
	}
}
