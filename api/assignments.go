package main

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type staffAssignment struct {
	ID           string  `json:"id"`
	Role         string  `json:"role"`
	DepartmentID *int64  `json:"departmentId"`
	Department   *string `json:"department"`
	Primary      bool    `json:"primary"`
}

func (a app) assignments(w http.ResponseWriter, r *http.Request, staffID string) {
	p := requestStaffPrincipal(r)
	rows, err := a.db.Query(r.Context(), `SELECT g.id::text,g.role,g.department_id,d.name,g.is_primary FROM staff_grants g LEFT JOIN facility_departments d ON d.id=g.department_id WHERE g.staff_id=$1::text::uuid AND g.facility_id=$2::text::uuid AND g.active ORDER BY g.is_primary DESC,g.role,g.id`, staffID, p.FacilityID)
	if err != nil {
		databaseError(w, err)
		return
	}
	entries, err := pgx.CollectRows(rows, pgx.RowToStructByPos[staffAssignment])
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, append([]staffAssignment{}, entries...))
}
func (a app) myAssignments(w http.ResponseWriter, r *http.Request) {
	a.assignments(w, r, requestStaffPrincipal(r).StaffID)
}
func (a app) accountAssignments(w http.ResponseWriter, r *http.Request) {
	a.assignments(w, r, r.PathValue("id"))
}

func (a app) addAssignment(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Role         string
		DepartmentID *int64
	}
	if !decode(w, r, &input) {
		return
	}
	if _, ok := assignableRoles[input.Role]; !ok || input.Role == "facility_admin" {
		problem(w, 400, "Choose a non-administrator role for an additional assignment.")
		return
	}
	p := requestStaffPrincipal(r)
	target := r.PathValue("id")
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	if !a.authorizeStaffWrite(w, r, tx, staffManage) {
		return
	}
	var exists bool
	err = tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT FROM staff_accounts s JOIN staff_grants g ON g.staff_id=s.id WHERE s.id::text=$1 AND s.issuer=$2 AND g.facility_id=$3::text::uuid AND g.is_primary)`, target, localIssuer, p.FacilityID).Scan(&exists)
	if err != nil {
		databaseError(w, err)
		return
	}
	if !exists {
		problem(w, 404, "That account was not found.")
		return
	}
	// Serialize all assignment changes for the target, including concurrent additions.
	if _, err = tx.Exec(r.Context(), `SELECT id FROM staff_accounts WHERE id::text=$1 FOR UPDATE`, target); err != nil {
		databaseError(w, err)
		return
	}
	if !a.departmentUsable(w, r, tx, p.FacilityID, input.DepartmentID) {
		return
	}
	var count int
	if err = tx.QueryRow(r.Context(), `SELECT count(*) FROM staff_grants WHERE staff_id::text=$1 AND facility_id=$2::text::uuid AND active`, target, p.FacilityID).Scan(&count); err != nil {
		databaseError(w, err)
		return
	}
	if count >= 20 {
		problem(w, 400, "An account can have at most 20 active assignments.")
		return
	}
	var id string
	err = tx.QueryRow(r.Context(), `INSERT INTO staff_grants(staff_id,facility_id,role,department_id,is_primary) VALUES($1::text::uuid,$2::text::uuid,$3,$4,false) RETURNING id::text`, target, p.FacilityID, input.Role, input.DepartmentID).Scan(&id)
	var pgerr *pgconn.PgError
	if errors.As(err, &pgerr) && pgerr.Code == "23505" {
		problem(w, 409, "That active assignment already exists.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	_, err = tx.Exec(r.Context(), `INSERT INTO staff_assignment_audit(actor_staff_id,target_staff_id,grant_id,role,department_id,action) VALUES($1::text::uuid,$2::text::uuid,$3::text::uuid,$4,$5,'assignment.added')`, p.StaffID, target, id, input.Role, input.DepartmentID)
	if err != nil {
		databaseError(w, err)
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 201, map[string]string{"id": id})
}

func (a app) retireAssignment(w http.ResponseWriter, r *http.Request) {
	p := requestStaffPrincipal(r)
	target := r.PathValue("id")
	assignment := r.PathValue("assignmentId")
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	if !a.authorizeStaffWrite(w, r, tx, staffManage) {
		return
	}
	if _, err = tx.Exec(r.Context(), `SELECT id FROM staff_accounts WHERE id::text=$1 FOR UPDATE`, target); err != nil {
		databaseError(w, err)
		return
	}
	var role string
	var dept *int64
	err = tx.QueryRow(r.Context(), `UPDATE staff_grants SET active=false WHERE id::text=$1 AND staff_id::text=$2 AND facility_id=$3::text::uuid AND active AND NOT is_primary RETURNING role,department_id`, assignment, target, p.FacilityID).Scan(&role, &dept)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "That additional assignment was not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	_, err = tx.Exec(r.Context(), `INSERT INTO staff_assignment_audit(actor_staff_id,target_staff_id,grant_id,role,department_id,action) VALUES($1::text::uuid,$2::text::uuid,$3::text::uuid,$4,$5,'assignment.retired')`, p.StaffID, target, assignment, role, dept)
	if err != nil {
		databaseError(w, err)
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		databaseError(w, err)
		return
	}
	w.WriteHeader(204)
}

func (a app) selectAssignment(w http.ResponseWriter, r *http.Request) {
	var input struct{ ID string }
	if !decode(w, r, &input) {
		return
	}
	p := requestStaffPrincipal(r)
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	if !a.authorizeStaffWrite(w, r, tx, staffSelf) {
		return
	}
	var id string
	err = tx.QueryRow(r.Context(), `SELECT id::text FROM staff_grants WHERE id::text=$1 AND staff_id=$2::text::uuid AND facility_id=$3::text::uuid AND active FOR SHARE`, input.ID, p.StaffID, p.FacilityID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "That assignment is not available to you.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	digest := sessionDigest(requestSessionToken(r))
	if _, err = tx.Exec(r.Context(), `UPDATE staff_sessions SET grant_id=$2::text::uuid WHERE token_hash=$1`, digest[:], id); err != nil {
		databaseError(w, err)
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		databaseError(w, err)
		return
	}
	w.WriteHeader(204)
}
