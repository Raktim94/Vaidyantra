package main

import (
	"net/http"

	"github.com/jackc/pgx/v5"
)

// Record the authenticated actor within the transaction that applies the write.
// The anonymous synthetic workflow has no staff actor to attribute.
func auditReceptionWrite(r *http.Request, tx pgx.Tx, action string, recordID int64) (string, error) {
	principal := requestStaffPrincipal(r)
	if principal.StaffID == "" {
		return "", nil
	}
	var requestID string
	err := tx.QueryRow(r.Context(), `
		INSERT INTO staff_reception_audit (staff_id, facility_id, instance_id, action, record_id, grant_id)
		VALUES ($1::text::uuid, $2::text::uuid, $3::text::uuid, $4, $5, NULLIF($6,'')::uuid) RETURNING request_id::text`,
		principal.StaffID, principal.FacilityID, principal.instanceID, action, recordID, principal.AssignmentID).Scan(&requestID)
	return requestID, err
}

func setAuditRequestID(w http.ResponseWriter, requestID string) {
	if requestID != "" {
		w.Header().Set("X-Request-ID", requestID)
	}
}
