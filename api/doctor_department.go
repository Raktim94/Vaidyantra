package main

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
)

// Doctors may access visits in their assigned department. An unassigned doctor
// may access unassigned visits, but not visits assigned to another department.
func doctorVisitAccess(w http.ResponseWriter, r *http.Request, db rowQuerier, id int64) bool {
	principal := requestStaffPrincipal(r)
	if principal.Role != "doctor" {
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

// Doctors' worklists are filtered by their live department grant in SQL.
func doctorScope(r *http.Request) string {
	principal := requestStaffPrincipal(r)
	if principal.Role == "doctor" {
		return principal.AssignmentID
	}
	return ""
}
