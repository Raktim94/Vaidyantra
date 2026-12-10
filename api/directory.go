package main

import (
	"net/http"

	"github.com/jackc/pgx/v5"
)

type staffEntry struct {
	StaffID     string `json:"staffId"`
	DisplayName string `json:"displayName"`
	Role        string `json:"role"`
}

// The enabled colleagues in the caller's facility, so a screen can pick a person
// by name instead of asking for an ID. It lists only an ID, a display name and a
// role; being listed grants nothing, and each workflow still checks who may
// receive work. An account without a name shows a short ID.
func (a app) staffDirectory(w http.ResponseWriter, r *http.Request) {
	principal := requestStaffPrincipal(r)
	rows, err := a.db.Query(r.Context(), `SELECT s.id::text, COALESCE(NULLIF(btrim(s.display_name),''), 'Staff ' || left(s.id::text, 8)), g.role
 FROM staff_accounts s JOIN staff_grants g ON g.staff_id=s.id
 WHERE g.facility_id=$1::text::uuid AND s.enabled ORDER BY 2, 1`, principal.FacilityID)
	if err != nil {
		databaseError(w, err)
		return
	}
	entries, err := pgx.CollectRows(rows, pgx.RowToStructByPos[staffEntry])
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, append([]staffEntry{}, entries...))
}
