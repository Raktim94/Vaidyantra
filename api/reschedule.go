package main

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

// A move is a linked cancellation and booking. The original ID identifies
// the intent, so a lost response cannot create a second replacement.
func (a app) reschedule(w http.ResponseWriter, r *http.Request) {
	original, err := strconv.ParseInt(r.PathValue("id"), 10, 32)
	if err != nil || original < 1 || r.Header.Get("Demo-Instance") == "" {
		problem(w, 400, "Select an appointment from the current queue.")
		return
	}
	var target struct {
		LocalTime     string
		PolicyVersion int
	}
	if !decode(w, r, &target) {
		return
	}
	start, err := time.ParseInLocation(localTimeLayout, target.LocalTime, a.zone)
	if err != nil || start.Year() < 1 || start.Format(localTimeLayout) != target.LocalTime || target.PolicyVersion < 1 {
		problem(w, 400, "Choose a replacement time and its schedule version.")
		return
	}
	ctx := r.Context()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback(ctx)
	if !a.lockBooking(w, r, tx) {
		return
	}
	var input bookingInput
	var status string
	var previous time.Time
	err = tx.QueryRow(ctx, `SELECT patient_id,service,starts_at,status,department_id FROM appointments WHERE id=$1 FOR UPDATE`, original).
		Scan(&input.PatientID, &input.Service, &previous, &status, &input.DepartmentID)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Appointment not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if status == "cancelled" {
		var id int
		err = tx.QueryRow(ctx, `
 SELECT a.id FROM appointment_moves m JOIN appointments a ON a.id=m.replacement_id
 JOIN staff_reception_audit log ON log.request_id=m.request_id
 WHERE m.original_id=$1 AND a.starts_at=$2 AND a.scheduling_policy_version=$3
 AND log.staff_id=$4::text::uuid AND log.instance_id=$5::text::uuid`,
			original, start, target.PolicyVersion, requestStaffPrincipal(r).StaffID, requestStaffPrincipal(r).instanceID).Scan(&id)
		if err == nil {
			respond(w, 200, map[string]int{"id": id})
			return
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			databaseError(w, err)
			return
		}
	}
	if status != "scheduled" || start.Equal(previous) {
		problem(w, 409, "Choose a different time for a scheduled appointment. Refresh the queue.")
		return
	}
	if !allowFutureVisit(w, start) {
		return
	}
	policy, err := loadSchedulingPolicy(ctx, tx, start.Format(time.DateOnly), a.zone)
	if err != nil {
		databaseError(w, err)
		return
	}
	if policy.Version != target.PolicyVersion || !policy.allows(start, input.Service) {
		problem(w, 409, "Refresh the schedule and choose an available time.")
		return
	}
	input.PolicyVersion = policy.Version
	// Release the old intervals first to permit a partially overlapping move.
	// Any conflict or audit failure rolls back the entire transaction.
	_, err = tx.Exec(ctx, `WITH cancelled AS (
 UPDATE appointments SET status='cancelled' WHERE id=$1 RETURNING id,status)
 INSERT INTO appointment_events(appointment_id,status) SELECT id,status FROM cancelled`, original)
	if err != nil {
		databaseError(w, err)
		return
	}
	id, err := insertAppointment(r, tx, input, start, nil)
	if err != nil {
		databaseError(w, err)
		return
	}
	if _, err = auditReceptionWrite(r, tx, "appointment.cancelled", original); err != nil {
		databaseError(w, err)
		return
	}
	requestID, err := auditReceptionWrite(r, tx, "appointment.book", int64(id))
	if err != nil {
		databaseError(w, err)
		return
	}
	_, err = tx.Exec(ctx, `INSERT INTO appointment_moves(original_id,replacement_id,request_id)
 VALUES ($1,$2,$3::text::uuid)`, original, id, requestID)
	if err != nil {
		databaseError(w, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		databaseError(w, err)
		return
	}
	setAuditRequestID(w, requestID)
	respond(w, 201, map[string]int{"id": id})
}
