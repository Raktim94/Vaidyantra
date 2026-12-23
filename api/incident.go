package main

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

type incident struct {
	ID           int64     `json:"id"`
	Kind         string    `json:"kind"`
	Summary      string    `json:"summary"`
	Severity     string    `json:"severity"`
	State        string    `json:"state"`
	OwnerStaffID string    `json:"ownerStaffId"`
	CreatedBy    string    `json:"createdBy"`
	AssignedTo   string    `json:"assignedTo"`
	DueDate      string    `json:"dueDate"`
	DoneNote     string    `json:"doneNote"`
	DoneBy       string    `json:"doneBy"`
	Revision     int       `json:"revision"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

const incidentColumns = `id,kind,summary,severity,state,owner_staff_id::text,created_by::text,COALESCE(assigned_to::text,''),COALESCE(due_date::text,''),done_note,COALESCE(done_by::text,''),revision,created_at,updated_at`

func scanIncident(row pgx.Row) (s incident, err error) {
	err = row.Scan(&s.ID, &s.Kind, &s.Summary, &s.Severity, &s.State, &s.OwnerStaffID, &s.CreatedBy, &s.AssignedTo, &s.DueDate, &s.DoneNote, &s.DoneBy, &s.Revision, &s.CreatedAt, &s.UpdatedAt)
	return
}
func (a app) listIncidents(w http.ResponseWriter, r *http.Request) {
	p := requestStaffPrincipal(r)
	rows, err := a.db.Query(r.Context(), `SELECT `+incidentColumns+` FROM incidents i WHERE EXISTS (SELECT 1 FROM demo_instance d WHERE d.id=i.instance_id) AND ($1 OR i.created_by=$2::uuid OR i.assigned_to=$2::uuid) ORDER BY i.id DESC`, p.Role == "facility_admin", p.StaffID)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer rows.Close()
	out := []incident{}
	for rows.Next() {
		s, e := scanIncident(rows)
		if e != nil {
			databaseError(w, e)
			return
		}
		out = append(out, s)
	}
	if rows.Err() != nil {
		databaseError(w, rows.Err())
		return
	}
	respond(w, 200, out)
}
func (a app) createIncident(w http.ResponseWriter, r *http.Request) {
	var in struct{ Kind, Summary, Severity string }
	if !decode(w, r, &in) {
		return
	}
	in.Summary = strings.TrimSpace(in.Summary)
	instance, key := r.Header.Get("Demo-Instance"), r.Header.Get("Idempotency-Key")
	if instance == "" || !requestKey.MatchString(key) || (in.Kind != "incident" && in.Kind != "complaint") || (in.Severity != "low" && in.Severity != "medium" && in.Severity != "high") || utf8.RuneCountInString(in.Summary) < 1 || utf8.RuneCountInString(in.Summary) > 200 {
		problem(w, 400, "Provide a valid report, severity and request key.")
		return
	}
	tx, ok := a.beginWorkflow(w, r, instance, incidentWork)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context())
	actor := requestStaffPrincipal(r).StaffID
	saved, err := scanIncident(tx.QueryRow(r.Context(), `SELECT `+incidentColumns+` FROM incidents WHERE instance_id=$1::uuid AND created_by=$2::uuid AND request_key=$3`, instance, actor, key))
	if err == nil {
		if saved.Kind != in.Kind || saved.Summary != in.Summary || saved.Severity != in.Severity {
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
	saved, err = scanIncident(tx.QueryRow(r.Context(), `INSERT INTO incidents(instance_id,kind,summary,severity,state,owner_staff_id,created_by,request_key) VALUES($1::uuid,$2,$3,$4,'reported',$5::uuid,$5::uuid,$6) RETURNING `+incidentColumns, instance, in.Kind, in.Summary, in.Severity, actor, key))
	if err == nil {
		_, err = tx.Exec(r.Context(), `INSERT INTO incident_events(incident_id,revision,state,actor_staff_id) VALUES($1,1,'reported',$2::uuid)`, saved.ID, actor)
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if !a.commitWorkflow(w, r, tx, "incident.create", saved.ID) {
		return
	}
	respond(w, 201, saved)
}
func (a app) changeIncident(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var in struct {
		State            string `json:"state"`
		ExpectedRevision int    `json:"expectedRevision"`
		AssignedTo       string `json:"assignedTo"`
		DueDate          string `json:"dueDate"`
		DoneNote         string `json:"doneNote"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err != nil || id < 1 || in.ExpectedRevision < 1 {
		problem(w, 400, "Select a report and revision.")
		return
	}
	tx, ok := a.beginWorkflow(w, r, r.Header.Get("Demo-Instance"), incidentWork)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context())
	cur, err := scanIncident(tx.QueryRow(r.Context(), `SELECT `+incidentColumns+` FROM incidents WHERE id=$1 AND instance_id=$2::uuid FOR UPDATE`, id, r.Header.Get("Demo-Instance")))
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Report not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	p := requestStaffPrincipal(r)
	if (in.State == "action_done" && p.StaffID != cur.AssignedTo) || (in.State != "action_done" && p.Role != "facility_admin") {
		problem(w, 403, "This role cannot perform this action.")
		return
	}
	valid := (cur.State == "reported" && in.State == "under_review") || (cur.State == "under_review" && in.State == "action_assigned") || (cur.State == "action_assigned" && in.State == "action_done") || (cur.State == "action_done" && (in.State == "verified" || (in.State == "closed" && cur.Severity != "high"))) || (cur.State == "verified" && in.State == "closed")
	if cur.Revision != in.ExpectedRevision || !valid {
		problem(w, 409, "This report changed or the transition is invalid.")
		return
	}
	if in.State == "verified" && (p.StaffID == cur.DoneBy || p.StaffID == cur.AssignedTo) {
		problem(w, 409, "Verification requires a different staff member.")
		return
	}
	if in.State == "action_assigned" {
		if _, e := time.Parse("2006-01-02", in.DueDate); e != nil || in.AssignedTo == "" {
			problem(w, 400, "Choose an assignee and due date.")
			return
		}
		var exists bool
		err = tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM staff_accounts a JOIN staff_grants g ON g.staff_id=a.id WHERE a.id::text=$1 AND a.enabled AND g.active AND g.facility_id=$2::uuid)`, in.AssignedTo, p.FacilityID).Scan(&exists)
		if err != nil {
			databaseError(w, err)
			return
		}
		if !exists {
			problem(w, 400, "Choose an active staff member in this facility.")
			return
		}
		cur.AssignedTo = in.AssignedTo
		cur.DueDate = in.DueDate
	}
	if in.State == "action_done" {
		cur.DoneNote = strings.TrimSpace(in.DoneNote)
		if utf8.RuneCountInString(cur.DoneNote) < 1 || utf8.RuneCountInString(cur.DoneNote) > 200 {
			problem(w, 400, "Provide a completion note of up to 200 characters.")
			return
		}
		cur.DoneBy = p.StaffID
	}
	updated, err := scanIncident(tx.QueryRow(r.Context(), `UPDATE incidents SET state=$2,revision=revision+1,owner_staff_id=$3::uuid,assigned_to=NULLIF($4,'')::uuid,due_date=NULLIF($5,'')::date,done_note=$6,done_by=NULLIF($7,'')::uuid,updated_at=clock_timestamp() WHERE id=$1 RETURNING `+incidentColumns, id, in.State, p.StaffID, cur.AssignedTo, cur.DueDate, cur.DoneNote, cur.DoneBy))
	if err == nil {
		_, err = tx.Exec(r.Context(), `INSERT INTO incident_events(incident_id,revision,state,actor_staff_id,assigned_to,due_date,done_note) VALUES($1,$2,$3,$4::uuid,NULLIF($5,'')::uuid,NULLIF($6,'')::date,$7)`, id, updated.Revision, updated.State, p.StaffID, updated.AssignedTo, updated.DueDate, updated.DoneNote)
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if !a.commitWorkflow(w, r, tx, "incident.change", id) {
		return
	}
	respond(w, 200, updated)
}
