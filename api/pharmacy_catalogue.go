package main

import (
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Pharmacy is not exposed by the anonymous reception demo.
func (a app) requirePharmacyStaff(required permission, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.staffAccess {
			problem(w, http.StatusForbidden, "Staff access is required for pharmacy work.")
			return
		}
		a.requireStaff(required, next)(w, r)
	}
}

// Catalogue approval is an operational stores decision. It is not stock
// availability, a medication list, or clinical validation.
func (a app) pharmacyCatalogue(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("query"))
	if len(query) > 120 {
		problem(w, 400, "Search is limited to 120 characters.")
		return
	}
	principal := requestStaffPrincipal(r)
	rows, err := a.db.Query(r.Context(), `SELECT i.id,i.name,i.form,i.strength,i.base_unit,i.created_at FROM inventory_items i JOIN inventory_item_approvals p ON p.item_id=i.id AND p.facility_id=i.facility_id AND p.instance_id=i.instance_id JOIN demo_instance d ON d.id=i.instance_id WHERE i.facility_id=$1::text::uuid AND ($2='' OR strpos(lower(i.name),lower($2))>0 OR strpos(lower(i.form),lower($2))>0 OR strpos(lower(i.strength),lower($2))>0) ORDER BY lower(i.name),i.id LIMIT 100`, principal.FacilityID, query)
	if err != nil {
		databaseError(w, err)
		return
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[inventoryItem])
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, append([]inventoryItem{}, items...))
}
