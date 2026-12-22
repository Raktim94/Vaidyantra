package main

import (
	"net/http"

	"github.com/jackc/pgx/v5"
)

// beginWorkflow locks the database identity and facility before the staff
// session. This is the same order used by booking and policy publication.
// The caller must roll back the returned transaction on every exit.
func (a app) beginWorkflow(w http.ResponseWriter, r *http.Request, instance string, required permission) (pgx.Tx, bool) {
	if a.staffAccess && !requestStaffPrincipal(r).hasAuditIdentity() {
		http.Error(w, "Staff authentication required", http.StatusUnauthorized)
		return nil, false
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		databaseError(w, err)
		return nil, false
	}
	if !checkDemoInstance(w, r, tx, instance) {
		_ = tx.Rollback(r.Context())
		return nil, false
	}
	if !a.staffAccess {
		return tx, true
	}
	var facilityID string
	if err = tx.QueryRow(r.Context(), `SELECT id::text FROM staff_facility WHERE id=$1::text::uuid FOR UPDATE`, requestStaffPrincipal(r).FacilityID).Scan(&facilityID); err != nil {
		_ = tx.Rollback(r.Context())
		databaseError(w, err)
		return nil, false
	}
	if !a.authorizeStaffWrite(w, r, tx, required) {
		_ = tx.Rollback(r.Context())
		return nil, false
	}
	return tx, true
}

// commitWorkflow records the authenticated actor in the same transaction as
// the mutation. Replayed requests must return without calling this function.
func (a app) commitWorkflow(w http.ResponseWriter, r *http.Request, tx pgx.Tx, action string, recordID int64) bool {
	// Staff-mode mutations require attribution; anonymous synthetic mode remains supported.
	if a.staffAccess && !requestStaffPrincipal(r).hasAuditIdentity() {
		http.Error(w, "Staff authentication required", http.StatusUnauthorized)
		return false
	}
	requestID, err := auditReceptionWrite(r, tx, action, recordID)
	if err == nil {
		err = tx.Commit(r.Context())
	}
	if err != nil {
		databaseError(w, err)
		return false
	}
	setAuditRequestID(w, requestID)
	return true
}
