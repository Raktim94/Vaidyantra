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

type serviceRequest struct {
	ID           int64     `json:"id"`
	Kind         string    `json:"kind"`
	Subject      string    `json:"subject"`
	Priority     string    `json:"priority"`
	Note         string    `json:"note"`
	Contaminated bool      `json:"contaminated"`
	State        string    `json:"state"`
	OwnerStaffID string    `json:"ownerStaffId"`
	CreatedBy    string    `json:"createdBy"`
	Revision     int       `json:"revision"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

const serviceColumns = `id,kind,subject,priority,note,contaminated,state,owner_staff_id::text,created_by::text,revision,created_at,updated_at`

func scanService(row pgx.Row) (s serviceRequest, err error) {
	err = row.Scan(&s.ID, &s.Kind, &s.Subject, &s.Priority, &s.Note, &s.Contaminated, &s.State, &s.OwnerStaffID, &s.CreatedBy, &s.Revision, &s.CreatedAt, &s.UpdatedAt)
	return
}

// Nurses stand in for ward and transport staff; housekeeping stands in for laundry.
func serviceKindAllowed(role, kind string) bool {
	return (role == "doctor" && kind == "diet") || (role == "nurse" && (kind == "diet" || kind == "linen" || kind == "transport")) || (role == "housekeeping" && kind == "linen")
}
func serviceNext(kind, from, to string) bool {
	switch kind {
	case "diet":
		return (from == "ordered" && to == "prepared") || (from == "prepared" && to == "delivered")
	case "linen":
		return (from == "soiled_collected" && to == "at_laundry") || (from == "at_laundry" && to == "clean_returned")
	case "transport":
		return (from == "requested" && (to == "accepted" || to == "cancelled")) || (from == "accepted" && (to == "picked_up" || to == "cancelled")) || (from == "picked_up" && to == "delivered")
	}
	return false
}
func (a app) listServiceRequests(w http.ResponseWriter, r *http.Request) {
	role := requestStaffPrincipal(r).Role
	kinds := []string{}
	for _, kind := range []string{"diet", "linen", "transport"} {
		if serviceKindAllowed(role, kind) {
			kinds = append(kinds, kind)
		}
	}
	rows, err := a.db.Query(r.Context(), `SELECT `+serviceColumns+` FROM service_requests s WHERE EXISTS (SELECT 1 FROM demo_instance d WHERE d.id=s.instance_id) AND s.kind=ANY($1) AND s.state NOT IN ('delivered','cancelled','clean_returned') ORDER BY s.id DESC`, kinds)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer rows.Close()
	out := []serviceRequest{}
	for rows.Next() {
		s, e := scanService(rows)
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
func (a app) createServiceRequest(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Kind, Subject, Priority, Note string
		Contaminated                  bool
	}
	if !decode(w, r, &in) {
		return
	}
	in.Subject = strings.TrimSpace(in.Subject)
	in.Note = strings.TrimSpace(in.Note)
	instance, key := r.Header.Get("Demo-Instance"), r.Header.Get("Idempotency-Key")
	if instance == "" || !requestKey.MatchString(key) || (in.Kind != "diet" && in.Kind != "linen" && in.Kind != "transport") || (in.Priority != "routine" && in.Priority != "urgent") || utf8.RuneCountInString(in.Subject) < 1 || utf8.RuneCountInString(in.Subject) > 100 || utf8.RuneCountInString(in.Note) > 200 || (in.Contaminated && in.Kind != "linen") {
		problem(w, 400, "Provide a valid request, subject, priority and request key.")
		return
	}
	role := requestStaffPrincipal(r).Role
	if !serviceKindAllowed(role, in.Kind) {
		problem(w, 403, "This role cannot create this request.")
		return
	}
	tx, ok := a.beginWorkflow(w, r, instance, serviceWork)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context())
	actor := requestStaffPrincipal(r).StaffID
	saved, err := scanService(tx.QueryRow(r.Context(), `SELECT `+serviceColumns+` FROM service_requests WHERE instance_id=$1::uuid AND created_by=$2::uuid AND request_key=$3`, instance, actor, key))
	if err == nil {
		if saved.Kind != in.Kind || saved.Subject != in.Subject || saved.Priority != in.Priority || saved.Note != in.Note || saved.Contaminated != in.Contaminated {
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
	state := map[string]string{"diet": "ordered", "linen": "soiled_collected", "transport": "requested"}[in.Kind]
	saved, err = scanService(tx.QueryRow(r.Context(), `INSERT INTO service_requests(instance_id,kind,subject,priority,note,contaminated,state,owner_staff_id,created_by,request_key) VALUES($1::uuid,$2,$3,$4,$5,$6,$7,$8::uuid,$8::uuid,$9) RETURNING `+serviceColumns, instance, in.Kind, in.Subject, in.Priority, in.Note, in.Contaminated, state, actor, key))
	if err == nil {
		_, err = tx.Exec(r.Context(), `INSERT INTO service_request_events(request_id,revision,state,actor_staff_id) VALUES($1,1,$2,$3::uuid)`, saved.ID, state, actor)
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if !a.commitWorkflow(w, r, tx, "service_request.create", saved.ID) {
		return
	}
	respond(w, 201, saved)
}
func (a app) changeServiceRequest(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var in struct {
		State            string `json:"state"`
		ExpectedRevision int    `json:"expectedRevision"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err != nil || id < 1 || in.ExpectedRevision < 1 {
		problem(w, 400, "Select a request and revision.")
		return
	}
	tx, ok := a.beginWorkflow(w, r, r.Header.Get("Demo-Instance"), serviceWork)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context())
	cur, err := scanService(tx.QueryRow(r.Context(), `SELECT `+serviceColumns+` FROM service_requests WHERE id=$1 AND instance_id=$2::uuid FOR UPDATE`, id, r.Header.Get("Demo-Instance")))
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Request not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	role := requestStaffPrincipal(r).Role
	if !serviceKindAllowed(role, cur.Kind) || (cur.Kind == "diet" && ((in.State == "delivered" && role != "nurse") || (in.State == "prepared" && role != "nurse" && role != "doctor"))) {
		problem(w, 403, "This role cannot perform this action.")
		return
	}
	if cur.Revision != in.ExpectedRevision || !serviceNext(cur.Kind, cur.State, in.State) {
		problem(w, 409, "This request changed or the transition is invalid.")
		return
	}
	if cur.Kind == "linen" && cur.Contaminated && in.State == "clean_returned" {
		var passed bool
		err = tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM service_request_events WHERE request_id=$1 AND state='at_laundry')`, id).Scan(&passed)
		if err != nil {
			databaseError(w, err)
			return
		}
		if !passed {
			problem(w, 409, "Contaminated linen must pass through laundry.")
			return
		}
	}
	actor := requestStaffPrincipal(r).StaffID
	updated, err := scanService(tx.QueryRow(r.Context(), `UPDATE service_requests SET state=$2,revision=revision+1,owner_staff_id=$3::uuid,updated_at=clock_timestamp() WHERE id=$1 RETURNING `+serviceColumns, id, in.State, actor))
	if err == nil {
		_, err = tx.Exec(r.Context(), `INSERT INTO service_request_events(request_id,revision,state,actor_staff_id) VALUES($1,$2,$3,$4::uuid)`, id, updated.Revision, updated.State, actor)
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if !a.commitWorkflow(w, r, tx, "service_request.change", id) {
		return
	}
	respond(w, 200, updated)
}
