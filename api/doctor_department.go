package main

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
)

// Doctors and nurses may access visits in their selected department. An unassigned
// staff member may access unassigned visits, but not another department's visits.
func doctorVisitAccess(w http.ResponseWriter, r *http.Request, db rowQuerier, id int64) bool {
	principal := requestStaffPrincipal(r)
	if principal.Role != "doctor" && principal.Role != "nurse" {
		return true
	}
	var allowed bool
	err := db.QueryRow(r.Context(), `SELECT a.department_id IS NOT DISTINCT FROM g.department_id FROM appointments a JOIN staff_grants g ON g.id=$2::text::uuid AND g.active AND g.facility_id=$3::text::uuid WHERE a.id=$1 FOR SHARE OF a`, id, principal.AssignmentID, principal.FacilityID).Scan(&allowed)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Visit not found.")
		return false
	}
	if err != nil {
		databaseError(w, err)
		return false
	}
	if !allowed {
		problem(w, 403, "This visit belongs to another department.")
		return false
	}
	return true
}

// Clinical progress worklists are filtered by the selected live department grant.
func doctorScope(r *http.Request) string {
	principal := requestStaffPrincipal(r)
	if principal.Role == "doctor" || principal.Role == "nurse" {
		return principal.AssignmentID
	}
	return ""
}
