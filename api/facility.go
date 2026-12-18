package main

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
)

// The facility profile and its departments. One installation serves one facility;
// this is configuration, not a multi-hospital model.

var facilityTypes = map[string]bool{"clinic": true, "hospital": true, "nursing_home": true, "diagnostic_centre": true, "other": true}
var departmentKinds = map[string]bool{"reception": true, "outpatient": true, "laboratory": true, "pharmacy": true, "billing": true, "stores": true, "inpatient": true, "radiology": true, "other": true}
var emailPattern = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
var phonePattern = regexp.MustCompile(`^[0-9+()\-. /]{5,40}$`)

const maxDepartments = 40

type facilityProfile struct {
	Name           string `json:"name"`
	Type           string `json:"type"`
	Address        string `json:"address"`
	Phone          string `json:"phone"`
	Email          string `json:"email"`
	RegistrationID string `json:"registrationId"`
	PublicListing  bool   `json:"publicListing"`
}

type departmentInput struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
}

type departmentEntry struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Active  bool   `json:"active"`
	Members int    `json:"members"`
}

// clean trims and checks the optional profile fields; it returns a message for the operator on failure.
func (p *facilityProfile) clean() string {
	p.Name, p.Type, p.Address = strings.TrimSpace(p.Name), strings.TrimSpace(p.Type), strings.TrimSpace(p.Address)
	p.Phone, p.Email, p.RegistrationID = strings.TrimSpace(p.Phone), strings.TrimSpace(p.Email), strings.TrimSpace(p.RegistrationID)
	switch {
	case p.Name == "" || len([]rune(p.Name)) > 120:
		return "Enter the facility name (up to 120 characters)."
	case p.Type != "" && !facilityTypes[p.Type]:
		return "Choose a facility type from the list."
	case len([]rune(p.Address)) > 300:
		return "The address can be up to 300 characters."
	case p.Phone != "" && !phonePattern.MatchString(p.Phone):
		return "Enter a phone number using digits, spaces, + ( ) - only."
	case p.Email != "" && (len(p.Email) > 120 || !emailPattern.MatchString(p.Email)):
		return "Enter a valid contact email address."
	case len([]rune(p.RegistrationID)) > 60:
		return "The registration number can be up to 60 characters."
	}
	return ""
}

func (d *departmentInput) clean() string {
	d.Name, d.Kind = strings.Join(strings.Fields(d.Name), " "), strings.TrimSpace(d.Kind)
	switch {
	case len([]rune(d.Name)) < 2 || len([]rune(d.Name)) > 60:
		return "Department names are 2–60 characters."
	case strings.IndexFunc(d.Name, func(r rune) bool { return r < 32 || r == 127 }) >= 0:
		return "Department names cannot contain control characters."
	case !departmentKinds[d.Kind]:
		return "Choose what kind of department this is."
	}
	return ""
}

func nullable(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func facilityAudit(ctx context.Context, tx pgx.Tx, actor, action, detail string) error {
	_, err := tx.Exec(ctx, `INSERT INTO facility_audit(actor_staff_id,action,detail) VALUES($1::text::uuid,$2,NULLIF($3,''))`, actor, action, detail)
	return err
}

// insertDepartments adds departments inside the caller's transaction; names must be distinct (ignoring case).
func insertDepartments(ctx context.Context, tx pgx.Tx, facilityID string, items []departmentInput) (string, error) {
	seen := map[string]bool{}
	for i := range items {
		if msg := items[i].clean(); msg != "" {
			return msg, nil
		}
		key := strings.ToLower(items[i].Name)
		if seen[key] {
			return "Two departments are called “" + items[i].Name + "”. Names must be different.", nil
		}
		seen[key] = true
	}
	for _, item := range items {
		if _, err := tx.Exec(ctx, `INSERT INTO facility_departments(facility_id,name,kind) VALUES($1::text::uuid,$2,$3)`, facilityID, item.Name, item.Kind); err != nil {
			return "", err
		}
	}
	return "", nil
}

func (a app) getFacility(w http.ResponseWriter, r *http.Request) {
	principal := requestStaffPrincipal(r)
	var profile facilityProfile
	err := a.db.QueryRow(r.Context(), `SELECT COALESCE(name,''), COALESCE(facility_type,''), COALESCE(address,''), COALESCE(phone,''), COALESCE(email,''), COALESCE(registration_id,''), public_listing FROM staff_facility WHERE id=$1::text::uuid`, principal.FacilityID).
		Scan(&profile.Name, &profile.Type, &profile.Address, &profile.Phone, &profile.Email, &profile.RegistrationID, &profile.PublicListing)
	if err != nil {
		databaseError(w, err)
		return
	}
	departments, err := a.listDepartments(r.Context(), principal.FacilityID)
	if err != nil {
		databaseError(w, err)
		return
	}
	// The operating time zone is fixed for this release: scheduling, queue dates and stock expiry all use it.
	respond(w, 200, map[string]any{"profile": profile, "departments": departments, "operatingTimeZone": a.zone.String()})
}

func (a app) listDepartments(ctx context.Context, facilityID string) ([]departmentEntry, error) {
	rows, err := a.db.Query(ctx, `SELECT d.id, d.name, d.kind, d.active, (SELECT count(DISTINCT g.staff_id) FROM staff_grants g WHERE g.active AND g.department_id=d.id)::int
 FROM facility_departments d WHERE d.facility_id=$1::text::uuid ORDER BY d.active DESC, lower(d.name), d.id`, facilityID)
	if err != nil {
		return nil, err
	}
	entries, err := pgx.CollectRows(rows, pgx.RowToStructByPos[departmentEntry])
	return append([]departmentEntry{}, entries...), err
}

func (a app) updateFacility(w http.ResponseWriter, r *http.Request) {
	var profile facilityProfile
	if !decode(w, r, &profile) {
		return
	}
	if msg := profile.clean(); msg != "" {
		problem(w, 400, msg)
		return
	}
	principal := requestStaffPrincipal(r)
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	if !a.authorizeStaffWrite(w, r, tx, staffManage) {
		return
	}
	if _, err = tx.Exec(r.Context(), `UPDATE staff_facility SET name=$2, facility_type=$3, address=$4, phone=$5, email=$6, registration_id=$7, public_listing=$8 WHERE id=$1::text::uuid`,
		principal.FacilityID, profile.Name, nullable(profile.Type), nullable(profile.Address), nullable(profile.Phone), nullable(profile.Email), nullable(profile.RegistrationID), profile.PublicListing); err != nil {
		databaseError(w, err)
		return
	}
	if err = facilityAudit(r.Context(), tx, principal.StaffID, "facility.profile_updated", "public listing: "+map[bool]string{true: "on", false: "off"}[profile.PublicListing]); err != nil {
		databaseError(w, err)
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		databaseError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a app) createDepartment(w http.ResponseWriter, r *http.Request) {
	var input departmentInput
	if !decode(w, r, &input) {
		return
	}
	if msg := input.clean(); msg != "" {
		problem(w, 400, msg)
		return
	}
	principal := requestStaffPrincipal(r)
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	if !a.authorizeStaffWrite(w, r, tx, staffManage) {
		return
	}
	var count int
	if err = tx.QueryRow(r.Context(), `SELECT count(*) FROM facility_departments WHERE facility_id=$1::text::uuid`, principal.FacilityID).Scan(&count); err != nil {
		databaseError(w, err)
		return
	}
	if count >= maxDepartments {
		problem(w, 409, "This facility already has the maximum number of departments.")
		return
	}
	var id int64
	err = tx.QueryRow(r.Context(), `INSERT INTO facility_departments(facility_id,name,kind) VALUES($1::text::uuid,$2,$3) ON CONFLICT DO NOTHING RETURNING id`, principal.FacilityID, input.Name, input.Kind).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 409, "A department with that name already exists.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if err = facilityAudit(r.Context(), tx, principal.StaffID, "department.created", input.Name+" ("+input.Kind+")"); err != nil {
		databaseError(w, err)
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 201, map[string]int64{"id": id})
}

func (a app) updateDepartment(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Name   *string
		Active *bool
	}
	if !decode(w, r, &input) {
		return
	}
	if input.Name == nil && input.Active == nil {
		problem(w, 400, "Nothing to change.")
		return
	}
	principal := requestStaffPrincipal(r)
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	if !a.authorizeStaffWrite(w, r, tx, staffManage) {
		return
	}
	var name, kind string
	var active bool
	err = tx.QueryRow(r.Context(), `SELECT name, kind, active FROM facility_departments WHERE id::text=$1 AND facility_id=$2::text::uuid FOR UPDATE`, r.PathValue("id"), principal.FacilityID).Scan(&name, &kind, &active)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "That department was not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	next := departmentInput{Name: name, Kind: kind}
	if input.Name != nil {
		next.Name = *input.Name
		if msg := next.clean(); msg != "" {
			problem(w, 400, msg)
			return
		}
	}
	nextActive := active
	if input.Active != nil {
		nextActive = *input.Active
	}
	tag, err := tx.Exec(r.Context(), `UPDATE facility_departments SET name=$3, active=$4 WHERE id::text=$1 AND facility_id=$2::text::uuid`, r.PathValue("id"), principal.FacilityID, next.Name, nextActive)
	if err != nil {
		if strings.Contains(err.Error(), "facility_departments_name_key") {
			problem(w, 409, "A department with that name already exists.")
			return
		}
		databaseError(w, err)
		return
	}
	_ = tag
	if err = facilityAudit(r.Context(), tx, principal.StaffID, "department.updated", name+" -> "+next.Name+activeNote(active, nextActive)); err != nil {
		databaseError(w, err)
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		databaseError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func activeNote(before, after bool) string {
	switch {
	case before && !after:
		return " (deactivated)"
	case !before && after:
		return " (reactivated)"
	}
	return ""
}

// publicFacility is the only unauthenticated facility endpoint. It answers only after an
// administrator has switched the public listing on, and it never includes staff, patients,
// registration numbers, billing or stores. Everything else is a plain 404 so a closed
// installation does not reveal that it exists.
func (a app) publicFacility(w http.ResponseWriter, r *http.Request) {
	var profile struct {
		Name    string `json:"name"`
		Type    string `json:"type"`
		Address string `json:"address"`
		Phone   string `json:"phone"`
		Email   string `json:"email"`
	}
	var id string
	err := a.db.QueryRow(r.Context(), `SELECT id::text, name, COALESCE(facility_type,''), COALESCE(address,''), COALESCE(phone,''), COALESCE(email,'')
 FROM staff_facility WHERE singleton AND setup_completed_at IS NOT NULL AND public_listing AND name IS NOT NULL`).Scan(&id, &profile.Name, &profile.Type, &profile.Address, &profile.Phone, &profile.Email)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT id, name, kind FROM facility_departments WHERE facility_id=$1::uuid AND active AND kind NOT IN ('billing','stores','reception') ORDER BY lower(name)`, id)
	if err != nil {
		databaseError(w, err)
		return
	}
	type service struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
		Kind string `json:"kind"`
	}
	services, err := pgx.CollectRows(rows, pgx.RowToStructByPos[service])
	if err != nil {
		databaseError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=60")
	respond(w, 200, map[string]any{"profile": profile, "services": append([]service{}, services...), "timeZone": a.zone.String()})
}
