package main

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Rejection and review are recorded while the order and the selected grant are locked.
func (a app) labRecollection(w http.ResponseWriter, r *http.Request) {
	id, ok := parseVisitID(r)
	if !ok {
		problem(w, 400, "Select a valid lab order.")
		return
	}
	var in struct {
		Action      string `json:"action"`
		Reason      string `json:"reason"`
		Note        string `json:"note"`
		RejectionID int64  `json:"rejectionId"`
	}
	if !decode(w, r, &in) {
		return
	}
	in.Note = strings.TrimSpace(in.Note)
	key, instance := r.Header.Get("Idempotency-Key"), r.Header.Get("Demo-Instance")
	validReason := in.Reason == "wrong_label" || in.Reason == "wrong_container" || in.Reason == "insufficient_volume" || in.Reason == "delayed_transport" || in.Reason == "other"
	if !requestKey.MatchString(key) || len(in.Note) < 1 || len(in.Note) > 500 || (in.Action == "reject" && (!validReason || in.RejectionID != 0)) || ((in.Action == "resolve" || in.Action == "takeover") && (in.Reason != "" || in.RejectionID < 1)) || (in.Action != "reject" && in.Action != "resolve" && in.Action != "takeover") {
		problem(w, 400, "Provide a valid follow-up action and note.")
		return
	}
	tx, ok := a.beginWorkflow(w, r, instance, labResult)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context())
	principal := requestStaffPrincipal(r)
	var status string
	var collectedBy *string
	var collectedAt *time.Time
	var allowed bool
	err := tx.QueryRow(r.Context(), `SELECT o.status,o.lab_department_id IS NOT DISTINCT FROM g.department_id,o.collected_by::text,o.collected_at FROM lab_orders o JOIN staff_grants g ON g.id=$2::text::uuid AND g.active AND g.facility_id=$3::text::uuid WHERE o.id=$1 FOR UPDATE OF o`, id, principal.AssignmentID, principal.FacilityID).Scan(&status, &allowed, &collectedBy, &collectedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Lab order not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if !allowed {
		problem(w, 403, "This order belongs to another laboratory department.")
		return
	}
	var savedOrder, savedID int64
	var savedReason, savedNote string
	if in.Action == "reject" {
		err = tx.QueryRow(r.Context(), `SELECT order_id,id,reason,note FROM lab_sample_rejections WHERE instance_id=$1::text::uuid AND owner_staff_id=$2::text::uuid AND request_key=$3`, instance, principal.StaffID, key).Scan(&savedOrder, &savedID, &savedReason, &savedNote)
	} else if in.Action == "resolve" {
		err = tx.QueryRow(r.Context(), `SELECT r.order_id,z.rejection_id,''::text,z.note FROM lab_recollection_resolutions z JOIN lab_sample_rejections r ON r.id=z.rejection_id WHERE z.instance_id=$1::text::uuid AND z.actor_staff_id=$2::text::uuid AND z.request_key=$3`, instance, principal.StaffID, key).Scan(&savedOrder, &savedID, &savedReason, &savedNote)
	} else {
		err = tx.QueryRow(r.Context(), `SELECT r.order_id,z.rejection_id,''::text,z.note FROM lab_recollection_takeovers z JOIN lab_sample_rejections r ON r.id=z.rejection_id WHERE z.instance_id=$1::text::uuid AND z.actor_staff_id=$2::text::uuid AND z.request_key=$3`, instance, principal.StaffID, key).Scan(&savedOrder, &savedID, &savedReason, &savedNote)
	}
	if err == nil {
		if savedOrder != id || savedNote != in.Note || savedReason != in.Reason || (in.Action != "reject" && savedID != in.RejectionID) {
			problem(w, 409, "This follow-up key was already used.")
			return
		}
		respond(w, 200, map[string]int64{"rejectionId": savedID})
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	var openID *int64
	var owner *string
	err = tx.QueryRow(r.Context(), `SELECT (SELECT r.id FROM lab_sample_rejections r WHERE r.order_id=$1 AND NOT EXISTS (SELECT 1 FROM lab_recollection_resolutions z WHERE z.rejection_id=r.id) ORDER BY r.id DESC LIMIT 1), (SELECT COALESCE((SELECT t.actor_staff_id FROM lab_recollection_takeovers t WHERE t.rejection_id=r.id ORDER BY t.id DESC LIMIT 1),r.owner_staff_id)::text FROM lab_sample_rejections r WHERE r.order_id=$1 AND NOT EXISTS (SELECT 1 FROM lab_recollection_resolutions z WHERE z.rejection_id=r.id) ORDER BY r.id DESC LIMIT 1)`, id).Scan(&openID, &owner)
	if err != nil {
		databaseError(w, err)
		return
	}
	if (in.Action == "reject" && status != "ordered" && status != "collected") || (in.Action != "reject" && status != "ordered") || (in.Action == "reject" && openID != nil) || (in.Action != "reject" && (openID == nil || *openID != in.RejectionID || owner == nil)) || (in.Action == "resolve" && *owner != principal.StaffID) {
		problem(w, 409, "This follow-up is unavailable or belongs to another staff member.")
		return
	}
	if in.Action == "takeover" {
		var enabled bool
		err = tx.QueryRow(r.Context(), `SELECT enabled FROM staff_accounts WHERE id=$1::text::uuid FOR SHARE`, *owner).Scan(&enabled)
		if err != nil {
			databaseError(w, err)
			return
		}
		if enabled {
			problem(w, 409, "The current owner is still active.")
			return
		}
	}
	if in.Action == "reject" {
		err = tx.QueryRow(r.Context(), `INSERT INTO lab_sample_rejections(order_id,instance_id,request_key,owner_staff_id,owner_grant_id,previous_status,previous_collected_by,previous_collected_at,reason,note) VALUES($1,$2::text::uuid,$3,$4::text::uuid,$5::text::uuid,$6,$7::text::uuid,$8,$9,$10) RETURNING id`, id, instance, key, principal.StaffID, principal.AssignmentID, status, collectedBy, collectedAt, in.Reason, in.Note).Scan(&savedID)
	} else if in.Action == "resolve" {
		savedID = in.RejectionID
		_, err = tx.Exec(r.Context(), `INSERT INTO lab_recollection_resolutions(rejection_id,actor_staff_id,actor_grant_id,instance_id,request_key,note) VALUES($1,$2::text::uuid,$3::text::uuid,$4::text::uuid,$5,$6)`, savedID, principal.StaffID, principal.AssignmentID, instance, key, in.Note)
	} else {
		savedID = in.RejectionID
		_, err = tx.Exec(r.Context(), `INSERT INTO lab_recollection_takeovers(rejection_id,actor_staff_id,actor_grant_id,previous_owner_staff_id,instance_id,request_key,note) VALUES($1,$2::text::uuid,$3::text::uuid,$4::text::uuid,$5::text::uuid,$6,$7)`, savedID, principal.StaffID, principal.AssignmentID, *owner, instance, key, in.Note)
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if in.Action == "reject" && status == "collected" {
		if _, err = tx.Exec(r.Context(), `UPDATE lab_orders SET status='ordered',collected_by=NULL,collected_at=NULL WHERE id=$1`, id); err != nil {
			databaseError(w, err)
			return
		}
	}
	if !a.commitWorkflow(w, r, tx, "lab."+in.Action, id) {
		return
	}
	respond(w, 201, map[string]int64{"rejectionId": savedID})
}
