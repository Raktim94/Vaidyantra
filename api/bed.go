package main

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Admission and bed assignment (issue #41). The bed manager records an admission and reserves
// a bed; the receiving ward must explicitly accept the handoff; physical placement is a third,
// separate step; physical discharge opens a cleaning task, and only finishing that task makes the
// bed ready again. Every transition runs under the facility lock and the bed row lock, and the
// database refuses a second holder for a bed, so a concurrent reservation cannot slip through.
// Receiving actions and cleaning completion check the selected ward assignment.
var bedCapabilities = []string{"oxygen", "monitored", "isolation", "bariatric"}

var bedLabel = regexp.MustCompile(`^[\p{L}\p{N} ._/-]{1,40}$`)

func cleanCapabilities(in []string) ([]string, bool) {
	out := []string{}
	for _, c := range in {
		if !slices.Contains(bedCapabilities, c) {
			return nil, false
		}
		if !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	slices.Sort(out)
	return out, true
}

func isUnique(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505"
}

func staffUUID(r *http.Request) string { return requestStaffPrincipal(r).StaffID }

type bedView struct {
	Version       int64    `json:"version"`
	ID            int      `json:"id"`
	Label         string   `json:"label"`
	Capabilities  []string `json:"capabilities"`
	Staffed       bool     `json:"staffed"`
	BlockedReason string   `json:"blockedReason,omitempty"`
	Status        string   `json:"status"`
	AdmissionID   *int     `json:"admissionId,omitempty"`
}
type wardView struct {
	Version      int64     `json:"version"`
	DepartmentID *int64    `json:"departmentId,omitempty"`
	ID           int       `json:"id"`
	Name         string    `json:"name"`
	Beds         []bedView `json:"beds"`
}
type transferView struct {
	ID       int    `json:"id"`
	BedID    int    `json:"bedId"`
	BedLabel string `json:"bedLabel"`
	WardName string `json:"wardName"`
	Status   string `json:"status"`
}
type admissionView struct {
	HandoffAcknowledged  bool          `json:"handoffAcknowledged"`
	ReviewDepartmentID   *int64        `json:"reviewDepartmentId,omitempty"`
	RequirementsVerified bool          `json:"requirementsVerified"`
	RequirementsRevision int64         `json:"requirementsRevision"`
	ReservationVersion   int64         `json:"reservationVersion"`
	Transfer             *transferView `json:"transfer,omitempty"`
	ID                   int           `json:"id"`
	PatientID            int           `json:"patientId"`
	PatientName          string        `json:"patientName"`
	PatientAlias         string        `json:"patientAlias"`
	Status               string        `json:"status"`
	Required             []string      `json:"requiredCapabilities"`
	Note                 string        `json:"note,omitempty"`
	BedID                *int          `json:"bedId,omitempty"`
	BedLabel             string        `json:"bedLabel,omitempty"`
	WardName             string        `json:"wardName,omitempty"`
	CreatedAt            time.Time     `json:"createdAt"`
	AcceptedAt           *time.Time    `json:"acceptedAt,omitempty"`
	PlacedAt             *time.Time    `json:"placedAt,omitempty"`
	DischargedAt         *time.Time    `json:"dischargedAt,omitempty"`
}
type cleaningView struct {
	ID       int       `json:"id"`
	BedID    int       `json:"bedId"`
	BedLabel string    `json:"bedLabel"`
	WardName string    `json:"wardName"`
	Created  time.Time `json:"createdAt"`
}

// requireInpatientBedReader prevents nursing assignments outside inpatient departments
// from reading the bed workspace. The selected assignment is locked for the read.
func (a app) requireInpatientBedReader(w http.ResponseWriter, r *http.Request, tx pgx.Tx) bool {
	p := requestStaffPrincipal(r)
	if p.Role != "nurse" {
		return true
	}
	var found int
	err := tx.QueryRow(r.Context(), `SELECT 1 FROM staff_grants g JOIN facility_departments d ON d.id=g.department_id WHERE g.id=$1::uuid AND g.staff_id=$2::uuid AND g.facility_id=$3::uuid AND g.role='nurse' AND g.active AND d.facility_id=g.facility_id AND d.kind='inpatient' AND d.active FOR SHARE OF g,d`, p.AssignmentID, p.StaffID, p.FacilityID).Scan(&found)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 403, "An active inpatient nursing assignment is required to view beds.")
		return false
	}
	if err != nil {
		databaseError(w, err)
		return false
	}
	return true
}

func (a app) bedOverview(w http.ResponseWriter, r *http.Request) {
	tx, err := a.db.BeginTx(r.Context(), pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	if !a.authorizeStaffWrite(w, r, tx, bedRead) || !a.requireInpatientBedReader(w, r, tx) {
		return
	}
	ctx := r.Context()
	wards := []wardView{}
	index := map[int]int{}
	rows, err := tx.Query(ctx, `SELECT w.id, w.name, w.department_id,w.version FROM wards w WHERE NOT $1::boolean OR w.department_id=(SELECT department_id FROM staff_grants WHERE id=$2::uuid AND active) ORDER BY w.name`, requestStaffPrincipal(r).Role == "nurse", requestStaffPrincipal(r).AssignmentID)
	if err != nil {
		databaseError(w, err)
		return
	}
	for rows.Next() {
		var v wardView
		if err := rows.Scan(&v.ID, &v.Name, &v.DepartmentID, &v.Version); err != nil {
			rows.Close()
			databaseError(w, err)
			return
		}
		v.Beds = []bedView{}
		index[v.ID] = len(wards)
		wards = append(wards, v)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		databaseError(w, err)
		return
	}
	rows.Close()
	rows, err = tx.Query(ctx, `SELECT b.ward_id, b.id, b.label, b.capabilities, b.staffed, coalesce(b.blocked_reason,''), b.status,b.version,
 (SELECT ad.id FROM admissions ad WHERE ad.bed_id=b.id AND ad.status IN ('bed_reserved','accepted','placed'))
 FROM beds b JOIN wards w ON w.id=b.ward_id WHERE NOT $1::boolean OR w.department_id=(SELECT department_id FROM staff_grants WHERE id=$2::uuid AND active) ORDER BY b.label`, requestStaffPrincipal(r).Role == "nurse", requestStaffPrincipal(r).AssignmentID)
	if err != nil {
		databaseError(w, err)
		return
	}
	for rows.Next() {
		var ward int
		var b bedView
		if err := rows.Scan(&ward, &b.ID, &b.Label, &b.Capabilities, &b.Staffed, &b.BlockedReason, &b.Status, &b.Version, &b.AdmissionID); err != nil {
			rows.Close()
			databaseError(w, err)
			return
		}
		wards[index[ward]].Beds = append(wards[index[ward]].Beds, b)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		databaseError(w, err)
		return
	}
	rows.Close()
	admissions := []admissionView{}
	rows, err = tx.Query(ctx, `SELECT ad.id, ad.patient_id, coalesce(p.full_name, p.alias), p.alias, ad.status, ad.required_capabilities, coalesce(ad.note,''),
 ad.bed_id, coalesce(b.label,''), coalesce(wd.name,''), ad.review_department_id, ad.reservation_version, ad.requirements_verified_at IS NOT NULL, ad.requirements_revision, ad.created_at, ad.accepted_at, ad.placed_at, ad.discharged_at, EXISTS(SELECT 1 FROM bed_handoff_acknowledgements h WHERE h.admission_id=ad.id AND h.placed_at=ad.placed_at AND h.bed_id=ad.bed_id)
 FROM admissions ad JOIN patients p ON p.id=ad.patient_id LEFT JOIN beds b ON b.id=ad.bed_id LEFT JOIN wards wd ON wd.id=b.ward_id
 WHERE (ad.status IN ('awaiting_bed','bed_reserved','accepted','placed') OR ad.discharged_at > clock_timestamp() - interval '1 day')
 AND (NOT $1::boolean OR (ad.bed_id IS NULL AND ad.review_department_id=(SELECT department_id FROM staff_grants WHERE id=$2::uuid AND active)) OR wd.department_id=(SELECT department_id FROM staff_grants WHERE id=$2::uuid AND active)
 OR EXISTS (SELECT 1 FROM bed_transfers t JOIN beds tb ON tb.id=t.destination_bed_id JOIN wards tw ON tw.id=tb.ward_id WHERE t.admission_id=ad.id AND t.status IN ('reserved','accepted') AND tw.department_id=(SELECT department_id FROM staff_grants WHERE id=$2::uuid AND active)))
 ORDER BY ad.id DESC LIMIT 200`, requestStaffPrincipal(r).Role == "nurse", requestStaffPrincipal(r).AssignmentID)
	if err != nil {
		databaseError(w, err)
		return
	}
	for rows.Next() {
		var v admissionView
		if err := rows.Scan(&v.ID, &v.PatientID, &v.PatientName, &v.PatientAlias, &v.Status, &v.Required, &v.Note, &v.BedID, &v.BedLabel, &v.WardName, &v.ReviewDepartmentID, &v.ReservationVersion, &v.RequirementsVerified, &v.RequirementsRevision, &v.CreatedAt, &v.AcceptedAt, &v.PlacedAt, &v.DischargedAt, &v.HandoffAcknowledged); err != nil {
			rows.Close()
			databaseError(w, err)
			return
		}
		admissions = append(admissions, v)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		databaseError(w, err)
		return
	}
	rows.Close()
	transferByAdmission := map[int]*transferView{}
	visibleAdmissionIDs := make([]int, 0, len(admissions))
	for _, admission := range admissions {
		visibleAdmissionIDs = append(visibleAdmissionIDs, admission.ID)
	}
	rows, err = tx.Query(ctx, `SELECT t.admission_id,t.id,b.id,b.label,w.name,t.status FROM bed_transfers t JOIN beds b ON b.id=t.destination_bed_id JOIN wards w ON w.id=b.ward_id WHERE t.status IN ('reserved','accepted') AND t.admission_id = ANY($1::int[])`, visibleAdmissionIDs)
	if err != nil {
		databaseError(w, err)
		return
	}
	for rows.Next() {
		var admissionID int
		v := new(transferView)
		if err := rows.Scan(&admissionID, &v.ID, &v.BedID, &v.BedLabel, &v.WardName, &v.Status); err != nil {
			rows.Close()
			databaseError(w, err)
			return
		}
		transferByAdmission[admissionID] = v
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		databaseError(w, err)
		return
	}
	rows.Close()
	for i := range admissions {
		admissions[i].Transfer = transferByAdmission[admissions[i].ID]
	}
	cleaning := []cleaningView{}
	rows, err = tx.Query(ctx, `SELECT c.id, c.bed_id, b.label, wd.name, c.created_at FROM cleaning_tasks c
 JOIN beds b ON b.id=c.bed_id JOIN wards wd ON wd.id=b.ward_id WHERE c.status='open' AND (NOT $1::boolean OR wd.department_id=(SELECT department_id FROM staff_grants WHERE id=$2::uuid AND active)) ORDER BY c.id`, requestStaffPrincipal(r).Role == "nurse", requestStaffPrincipal(r).AssignmentID)
	if err != nil {
		databaseError(w, err)
		return
	}
	for rows.Next() {
		var v cleaningView
		if err := rows.Scan(&v.ID, &v.BedID, &v.BedLabel, &v.WardName, &v.Created); err != nil {
			rows.Close()
			databaseError(w, err)
			return
		}
		cleaning = append(cleaning, v)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		databaseError(w, err)
		return
	}
	rows.Close()
	departments := []map[string]any{}
	rows, err = tx.Query(ctx, "SELECT id,name FROM facility_departments WHERE facility_id=$1::uuid AND kind='inpatient' AND active ORDER BY name", requestStaffPrincipal(r).FacilityID)
	if err != nil {
		databaseError(w, err)
		return
	}
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			rows.Close()
			databaseError(w, err)
			return
		}
		departments = append(departments, map[string]any{"id": id, "name": name})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		databaseError(w, err)
		return
	}
	rows.Close()
	if err = tx.Commit(ctx); err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, map[string]any{"wards": wards, "admissions": admissions, "cleaning": cleaning, "capabilities": bedCapabilities, "departments": departments})
}

func (a app) createWard(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Name         string
		DepartmentID *int64 `json:"departmentId"`
	}
	if !decode(w, r, &input) {
		return
	}
	name := strings.TrimSpace(input.Name)
	if !bedLabel.MatchString(name) {
		problem(w, 400, "Give the ward a short name.")
		return
	}
	tx, ok := a.beginWorkflow(w, r, r.Header.Get("Demo-Instance"), bedManage)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context())
	if input.DepartmentID != nil && !validInpatientDepartment(w, r, tx, *input.DepartmentID) {
		return
	}
	// The UNIQUE constraint is case-sensitive; "General" and "general" are one ward to staff.
	var taken bool
	if err := tx.QueryRow(r.Context(), "SELECT EXISTS(SELECT 1 FROM wards WHERE lower(name)=lower($1))", name).Scan(&taken); err != nil {
		databaseError(w, err)
		return
	}
	if taken {
		problem(w, 409, "A ward with this name already exists.")
		return
	}
	var id int
	if err := tx.QueryRow(r.Context(), "INSERT INTO wards(name,department_id) VALUES ($1,$2) RETURNING id", name, input.DepartmentID).Scan(&id); err != nil {
		if isUnique(err) {
			problem(w, 409, "A ward with this name already exists.")
			return
		}
		databaseError(w, err)
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 201, map[string]any{"id": id, "name": name})
}

func (a app) createBed(w http.ResponseWriter, r *http.Request) {
	var input struct {
		WardID       int      `json:"wardId"`
		Label        string   `json:"label"`
		Capabilities []string `json:"capabilities"`
		Staffed      bool     `json:"staffed"`
	}
	if !decode(w, r, &input) {
		return
	}
	caps, ok := cleanCapabilities(input.Capabilities)
	label := strings.TrimSpace(input.Label)
	if !ok || input.WardID < 1 || !bedLabel.MatchString(label) {
		problem(w, 400, "Choose a ward, a short bed label, and capabilities from the list.")
		return
	}
	tx, ok := a.beginWorkflow(w, r, r.Header.Get("Demo-Instance"), bedManage)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context())
	var taken bool
	if err := tx.QueryRow(r.Context(), "SELECT EXISTS(SELECT 1 FROM beds WHERE ward_id=$1 AND lower(label)=lower($2))", input.WardID, label).Scan(&taken); err != nil {
		databaseError(w, err)
		return
	}
	if taken {
		problem(w, 409, "This ward already has a bed with that label.")
		return
	}
	var id int
	err := tx.QueryRow(r.Context(), "INSERT INTO beds(ward_id, label, capabilities, staffed) VALUES ($1,$2,$3,$4) RETURNING id", input.WardID, label, caps, input.Staffed).Scan(&id)
	if err != nil {
		var pg *pgconn.PgError
		switch {
		case isUnique(err):
			problem(w, 409, "This ward already has a bed with that label.")
		case errors.As(err, &pg) && pg.Code == "23503":
			problem(w, 404, "Ward not found.")
		default:
			databaseError(w, err)
		}
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 201, map[string]any{"id": id})
}

// updateBed changes staffing, restriction or capabilities. A held or occupied bed is not edited:
// a reservation was approved against what the bed was, and a patient in it must be moved first.
func (a app) updateBed(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	var input struct {
		Version       *int64    `json:"version"`
		Staffed       *bool     `json:"staffed"`
		BlockedReason *string   `json:"blockedReason"`
		Capabilities  *[]string `json:"capabilities"`
	}
	if err != nil || id < 1 || !decode(w, r, &input) {
		if err != nil || id < 1 {
			problem(w, 400, "Select a bed.")
		}
		return
	}
	if input.Version == nil {
		problem(w, 400, "Select the displayed bed state.")
		return
	}
	tx, ok := a.beginWorkflow(w, r, r.Header.Get("Demo-Instance"), bedManage)
	if !ok {
		return
	}
	ctx := r.Context()
	defer tx.Rollback(ctx)
	var status string
	var currentVersion int64
	if err := tx.QueryRow(ctx, "SELECT status,version FROM beds WHERE id=$1 FOR UPDATE", id).Scan(&status, &currentVersion); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			problem(w, 404, "Bed not found.")
			return
		}
		databaseError(w, err)
		return
	}
	if currentVersion != *input.Version {
		problem(w, 409, "The bed changed; refresh before acting.")
		return
	}
	if status == "reserved" || status == "occupied" {
		problem(w, 409, "This bed is reserved or occupied. Release or move the patient before changing the bed.")
		return
	}
	if input.Staffed != nil {
		if _, err := tx.Exec(ctx, "UPDATE beds SET staffed=$2 WHERE id=$1", id, *input.Staffed); err != nil {
			databaseError(w, err)
			return
		}
	}
	if input.BlockedReason != nil {
		reason := strings.TrimSpace(*input.BlockedReason)
		if len(reason) > 200 {
			problem(w, 400, "Keep the reason under 200 characters.")
			return
		}
		if _, err := tx.Exec(ctx, "UPDATE beds SET blocked_reason=NULLIF($2,'') WHERE id=$1", id, reason); err != nil {
			databaseError(w, err)
			return
		}
	}
	if input.Capabilities != nil {
		caps, ok := cleanCapabilities(*input.Capabilities)
		if !ok {
			problem(w, 400, "Choose capabilities from the list.")
			return
		}
		if _, err := tx.Exec(ctx, "UPDATE beds SET capabilities=$2 WHERE id=$1", id, caps); err != nil {
			databaseError(w, err)
			return
		}
	}
	if _, err := tx.Exec(ctx, "INSERT INTO bed_events(bed_id, kind, staff_id) VALUES ($1,'bed_changed',NULLIF($2,'')::uuid)", id, staffUUID(r)); err != nil {
		databaseError(w, err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		databaseError(w, err)
		return
	}
	w.WriteHeader(204)
}

func (a app) requestAdmission(w http.ResponseWriter, r *http.Request) {
	key := r.Header.Get("Idempotency-Key")
	var input struct {
		PatientID            int      `json:"patientId"`
		RequiredCapabilities []string `json:"requiredCapabilities"`
		Note                 string   `json:"note"`
	}
	if !requestKey.MatchString(key) || !decode(w, r, &input) {
		if !requestKey.MatchString(key) {
			problem(w, 400, "Provide a request key.")
		}
		return
	}
	caps, ok := cleanCapabilities(input.RequiredCapabilities)
	note := strings.TrimSpace(input.Note)
	if !ok || input.PatientID < 1 || len(note) > 300 {
		problem(w, 400, "Choose a patient and the capabilities the bed must have.")
		return
	}
	tx, ok := a.beginWorkflow(w, r, r.Header.Get("Demo-Instance"), bedManage)
	if !ok {
		return
	}
	ctx := r.Context()
	defer tx.Rollback(ctx)
	var saved, savedPatient int
	var savedCaps []string
	var savedNote string
	if err := tx.QueryRow(ctx, "SELECT id, patient_id, requested_capabilities, coalesce(note,'') FROM admissions WHERE request_key=$1", key).Scan(&saved, &savedPatient, &savedCaps, &savedNote); err == nil {
		if savedPatient != input.PatientID || !slices.Equal(savedCaps, caps) || savedNote != note {
			problem(w, 409, "This request key was already used for different admission details.")
			return
		}
		respond(w, 200, map[string]any{"id": saved})
		return
	} else if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	var id int
	err := tx.QueryRow(ctx, `INSERT INTO admissions(patient_id, required_capabilities, requested_capabilities, note, request_key, created_by)
 VALUES ($1,$2,$2,NULLIF($3,''),$4,NULLIF($5,'')::uuid) RETURNING id`, input.PatientID, caps, note, key, staffUUID(r)).Scan(&id)
	if err != nil {
		if isUnique(err) {
			problem(w, 409, "This patient already has an open admission.")
			return
		}
		databaseError(w, err)
		return
	}
	if _, err := tx.Exec(ctx, "INSERT INTO bed_events(admission_id, kind, staff_id) VALUES ($1,'admission_requested',NULLIF($2,'')::uuid)", id, staffUUID(r)); err != nil {
		databaseError(w, err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 201, map[string]any{"id": id})
}

type admissionRow struct {
	RequirementsVerified bool
	RequirementsRevision int64
	ReservationVersion   int64
	ID                   int
	Status               string
	BedID                *int
	Required             []string
}

// lockAdmission takes the admission row and, when it holds a bed, that bed row.
func lockAdmission(w http.ResponseWriter, r *http.Request, tx pgx.Tx) (admissionRow, bool) {
	var row admissionRow
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id < 1 {
		problem(w, 400, "Select an admission.")
		return row, false
	}
	err = tx.QueryRow(r.Context(), "SELECT id, status, bed_id, required_capabilities,reservation_version,requirements_verified_at IS NOT NULL,requirements_revision FROM admissions WHERE id=$1 FOR UPDATE", id).
		Scan(&row.ID, &row.Status, &row.BedID, &row.Required, &row.ReservationVersion, &row.RequirementsVerified, &row.RequirementsRevision)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Admission not found.")
		return row, false
	}
	if err != nil {
		databaseError(w, err)
		return row, false
	}
	return row, true
}

// authorizeAdmissionReview is called after the admission and selected grant are locked.
func authorizeAdmissionReview(w http.ResponseWriter, r *http.Request, tx pgx.Tx, admissionID int) bool {
	var allowed bool
	err := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM admissions a JOIN staff_grants g ON g.department_id=a.review_department_id WHERE a.id=$1 AND g.id=$2::uuid AND g.staff_id=$3::uuid AND g.active)`, admissionID, requestStaffPrincipal(r).AssignmentID, requestStaffPrincipal(r).StaffID).Scan(&allowed)
	if err != nil {
		databaseError(w, err)
		return false
	}
	if !allowed {
		problem(w, 403, "Your selected nursing assignment is not the admission's review department.")
		return false
	}
	return true
}

// assignAdmissionReviewDepartment routes an unplaced admission to one inpatient team.
func (a app) assignAdmissionReviewDepartment(w http.ResponseWriter, r *http.Request) {
	var input struct {
		DepartmentID       int64  `json:"departmentId"`
		ReservationVersion *int64 `json:"reservationVersion"`
	}
	if !decode(w, r, &input) {
		return
	}
	if input.DepartmentID < 1 || input.ReservationVersion == nil {
		problem(w, 400, "Select an inpatient department and the displayed admission version.")
		return
	}
	tx, ok := a.beginWorkflow(w, r, r.Header.Get("Demo-Instance"), bedManage)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context())
	ad, ok := lockAdmission(w, r, tx)
	if !ok {
		return
	}
	if ad.Status != "awaiting_bed" || ad.ReservationVersion != *input.ReservationVersion {
		problem(w, 409, "The admission changed or already has a bed; refresh before assigning review.")
		return
	}
	if !validInpatientDepartment(w, r, tx, input.DepartmentID) {
		return
	}
	var previous *int64
	if err := tx.QueryRow(r.Context(), "SELECT review_department_id FROM admissions WHERE id=$1", ad.ID).Scan(&previous); err != nil {
		databaseError(w, err)
		return
	}
	if previous != nil && *previous == input.DepartmentID {
		w.WriteHeader(204)
		return
	}
	_, err := tx.Exec(r.Context(), `UPDATE admissions SET review_department_id=$2, requirements_verified_by=NULL, requirements_verified_assignment=NULL, requirements_verified_at=NULL, verified_capabilities=NULL, requirements_revision=requirements_revision+1, reservation_version=reservation_version+1 WHERE id=$1`, ad.ID, input.DepartmentID)
	if err == nil {
		_, err = tx.Exec(r.Context(), `INSERT INTO bed_events(admission_id,kind,note,staff_id) VALUES($1,'bed_changed',$2,NULLIF($3,'')::uuid)`, ad.ID, fmt.Sprintf("Review department changed to %d", input.DepartmentID), staffUUID(r))
	}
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

// verifyBedRequirements records the displayed requirements as reviewed by an active inpatient nurse.
func (a app) verifyBedRequirements(w http.ResponseWriter, r *http.Request) {
	var input struct {
		RequiredCapabilities *[]string `json:"requiredCapabilities"`
		RequirementsRevision *int64    `json:"requirementsRevision"`
		ReservationVersion   *int64    `json:"reservationVersion"`
	}
	if !decode(w, r, &input) {
		return
	}
	if input.RequiredCapabilities == nil || input.RequirementsRevision == nil || input.ReservationVersion == nil {
		problem(w, 400, "Review the displayed bed requirements.")
		return
	}
	caps, valid := cleanCapabilities(*input.RequiredCapabilities)
	if !valid {
		problem(w, 400, "Review the displayed bed requirements.")
		return
	}
	tx, ok := a.beginWorkflow(w, r, r.Header.Get("Demo-Instance"), bedWard)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context())
	p := requestStaffPrincipal(r)
	var assignment int
	err := tx.QueryRow(r.Context(), `SELECT 1 FROM staff_grants g JOIN facility_departments d ON d.id=g.department_id WHERE g.id=$1::uuid AND g.staff_id=$2::uuid AND g.facility_id=$3::uuid AND g.role='nurse' AND g.active AND d.facility_id=g.facility_id AND d.kind='inpatient' AND d.active FOR SHARE OF g,d`, p.AssignmentID, p.StaffID, p.FacilityID).Scan(&assignment)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 403, "An active inpatient nursing assignment is required to verify requirements.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	ad, ok := lockAdmission(w, r, tx)
	if !ok {
		return
	}
	if ad.BedID != nil {
		if !authorizeBedWard(w, r, tx, *ad.BedID) {
			return
		}
	} else if !authorizeAdmissionReview(w, r, tx, ad.ID) {
		return
	}
	if ad.Status == "cancelled" || ad.Status == "discharged" || ad.RequirementsVerified || ad.RequirementsRevision != *input.RequirementsRevision || ad.ReservationVersion != *input.ReservationVersion || !slices.Equal(caps, ad.Required) {
		problem(w, 409, "The admission or requirements changed; refresh before reviewing.")
		return
	}
	_, err = tx.Exec(r.Context(), `UPDATE admissions SET requirements_verified_by=$2::uuid,requirements_verified_assignment=$3::uuid,requirements_verified_at=clock_timestamp(),verified_capabilities=required_capabilities,requirements_revision=requirements_revision+1 WHERE id=$1`, ad.ID, p.StaffID, p.AssignmentID)
	if err == nil {
		_, err = tx.Exec(r.Context(), `INSERT INTO bed_requirement_reviews(admission_id,revision,capabilities,reason,staff_id,assignment_id) VALUES($1,$2,$3,'Initial review',$4::uuid,$5::uuid)`, ad.ID, ad.RequirementsRevision+1, ad.Required, p.StaffID, p.AssignmentID)
	}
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

// reviseBedRequirements preserves the physical location, but releases plans that were
// made and accepted against different needs. A fresh reservation requires a new handoff.
func (a app) reviseBedRequirements(w http.ResponseWriter, r *http.Request) {
	var input struct {
		RequiredCapabilities *[]string `json:"requiredCapabilities"`
		RequirementsRevision *int64    `json:"requirementsRevision"`
		ReservationVersion   *int64    `json:"reservationVersion"`
		Reason               string    `json:"reason"`
	}
	if !decode(w, r, &input) {
		return
	}
	reason := strings.TrimSpace(input.Reason)
	if input.RequiredCapabilities == nil || input.RequirementsRevision == nil || input.ReservationVersion == nil || len(reason) == 0 || len(reason) > 300 {
		problem(w, 400, "Select the displayed admission, its updated requirements and a short reason.")
		return
	}
	caps, valid := cleanCapabilities(*input.RequiredCapabilities)
	if !valid {
		problem(w, 400, "Choose capabilities from the list.")
		return
	}
	tx, ok := a.beginWorkflow(w, r, r.Header.Get("Demo-Instance"), bedWard)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context())
	ctx := r.Context()
	p := requestStaffPrincipal(r)
	var assignment int
	err := tx.QueryRow(ctx, `SELECT 1 FROM staff_grants g JOIN facility_departments d ON d.id=g.department_id WHERE g.id=$1::uuid AND g.staff_id=$2::uuid AND g.facility_id=$3::uuid AND g.role='nurse' AND g.active AND d.facility_id=g.facility_id AND d.kind='inpatient' AND d.active FOR SHARE OF g,d`, p.AssignmentID, p.StaffID, p.FacilityID).Scan(&assignment)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 403, "An active inpatient nursing assignment is required to review requirements.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	ad, ok := lockAdmission(w, r, tx)
	if !ok {
		return
	}
	if ad.BedID != nil {
		if !authorizeBedWard(w, r, tx, *ad.BedID) {
			return
		}
	} else if !authorizeAdmissionReview(w, r, tx, ad.ID) {
		return
	}
	if ad.Status == "cancelled" || ad.Status == "discharged" || ad.RequirementsRevision != *input.RequirementsRevision || ad.ReservationVersion != *input.ReservationVersion {
		problem(w, 409, "The admission or requirements changed; refresh before reviewing.")
		return
	}
	if slices.Equal(caps, ad.Required) {
		problem(w, 409, "The requirements have not changed.")
		return
	}
	var transferID, destination int
	err = tx.QueryRow(ctx, `SELECT id,destination_bed_id FROM bed_transfers WHERE admission_id=$1 AND status IN ('reserved','accepted') FOR UPDATE`, ad.ID).Scan(&transferID, &destination)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	if err == nil {
		if _, err = tx.Exec(ctx, `UPDATE bed_transfers SET status='cancelled' WHERE id=$1`, transferID); err == nil {
			var released int
			err = tx.QueryRow(ctx, `UPDATE beds SET status='ready' WHERE id=$1 AND status='reserved' RETURNING id`, destination).Scan(&released)
		}
		if err == nil {
			err = bedEvent(r, tx, ad.ID, &destination, "bed_released")
		}
		if err != nil {
			databaseError(w, err)
			return
		}
	}
	_, err = tx.Exec(ctx, `UPDATE admissions SET required_capabilities=$2,verified_capabilities=$2,requirements_verified_by=$3::uuid,requirements_verified_assignment=$4::uuid,requirements_verified_at=clock_timestamp(),requirements_revision=requirements_revision+1,reservation_version=reservation_version+1,bed_id=CASE WHEN status IN ('bed_reserved','accepted') THEN NULL ELSE bed_id END,accepted_by=CASE WHEN status IN ('bed_reserved','accepted') THEN NULL ELSE accepted_by END,accepted_at=CASE WHEN status IN ('bed_reserved','accepted') THEN NULL ELSE accepted_at END,status=CASE WHEN status IN ('bed_reserved','accepted') THEN 'awaiting_bed' ELSE status END WHERE id=$1`, ad.ID, caps, p.StaffID, p.AssignmentID)
	if err == nil && ad.BedID != nil && (ad.Status == "bed_reserved" || ad.Status == "accepted") {
		var released int
		err = tx.QueryRow(ctx, `UPDATE beds SET status='ready' WHERE id=$1 AND status='reserved' RETURNING id`, *ad.BedID).Scan(&released)
		if err == nil {
			err = bedEvent(r, tx, ad.ID, ad.BedID, "bed_released")
		}
	}
	if err == nil {
		_, err = tx.Exec(ctx, `INSERT INTO bed_requirement_reviews(admission_id,revision,capabilities,reason,staff_id,assignment_id) VALUES($1,$2,$3,$4,$5::uuid,$6::uuid)`, ad.ID, ad.RequirementsRevision+1, caps, reason, p.StaffID, p.AssignmentID)
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		databaseError(w, err)
		return
	}
	w.WriteHeader(204)
}

func bedEvent(r *http.Request, tx pgx.Tx, admission int, bed *int, kind string) error {
	_, err := tx.Exec(r.Context(), "INSERT INTO bed_events(admission_id, bed_id, kind, staff_id) VALUES ($1,$2,$3,NULLIF($4,'')::uuid)", admission, bed, kind, staffUUID(r))
	return err
}

// eligible explains why a bed cannot take this admission, or returns "".
func eligible(status string, staffed bool, blocked string, have, need []string) string {
	switch {
	case status == "occupied":
		return "This bed is occupied."
	case status == "cleaning":
		return "This bed is waiting to be cleaned and cannot be reserved as ready."
	case status == "reserved":
		return "This bed is already reserved for another patient."
	case blocked != "":
		return "This bed is restricted: " + blocked
	case !staffed:
		return "This bed is not staffed."
	}
	for _, c := range need {
		if !slices.Contains(have, c) {
			return "This bed lacks a required capability (" + c + ")."
		}
	}
	return ""
}

func (a app) reserveBed(w http.ResponseWriter, r *http.Request) {
	var input struct {
		BedID              int    `json:"bedId"`
		ReservationVersion *int64 `json:"reservationVersion"`
	}
	if !decode(w, r, &input) || input.BedID < 1 {
		if input.BedID < 1 {
			problem(w, 400, "Choose a bed.")
		}
		return
	}
	if input.ReservationVersion == nil {
		problem(w, 400, "Select the displayed reservation.")
		return
	}
	tx, ok := a.beginWorkflow(w, r, r.Header.Get("Demo-Instance"), bedManage)
	if !ok {
		return
	}
	ctx := r.Context()
	defer tx.Rollback(ctx)
	ad, ok := lockAdmission(w, r, tx)
	if !ok {
		return
	}
	if ad.ReservationVersion != *input.ReservationVersion {
		problem(w, 409, "The reservation changed; refresh before acting.")
		return
	}
	if !ad.RequirementsVerified {
		problem(w, 409, "Bed requirements must be verified by an inpatient nurse before reservation.")
		return
	}
	if ad.Status != "awaiting_bed" && ad.Status != "bed_reserved" && ad.Status != "accepted" {
		problem(w, 409, "A bed can be chosen only before the patient is placed.")
		return
	}
	if ad.BedID != nil && *ad.BedID == input.BedID {
		problem(w, 409, "This admission already holds that bed.")
		return
	}
	var status, blocked string
	var staffed bool
	var caps []string
	err := tx.QueryRow(ctx, "SELECT status, staffed, coalesce(blocked_reason,''), capabilities FROM beds WHERE id=$1 FOR UPDATE", input.BedID).Scan(&status, &staffed, &blocked, &caps)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Bed not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if why := eligible(status, staffed, blocked, caps, ad.Required); why != "" {
		problem(w, 409, why)
		return
	}
	if ad.BedID != nil {
		old := *ad.BedID
		if _, err := tx.Exec(ctx, "UPDATE beds SET status='ready' WHERE id=$1 AND status='reserved'", old); err != nil {
			databaseError(w, err)
			return
		}
		if err := bedEvent(r, tx, ad.ID, &old, "bed_released"); err != nil {
			databaseError(w, err)
			return
		}
	}
	// A new bed means a new handoff: the receiving ward accepts again.
	if _, err := tx.Exec(ctx, "UPDATE admissions SET status='bed_reserved', bed_id=$2, accepted_by=NULL, accepted_at=NULL, reservation_version=reservation_version+1 WHERE id=$1", ad.ID, input.BedID); err != nil {
		if isUnique(err) {
			problem(w, 409, "This bed is already reserved for another patient.")
			return
		}
		databaseError(w, err)
		return
	}
	if _, err := tx.Exec(ctx, "UPDATE beds SET status='reserved' WHERE id=$1", input.BedID); err != nil {
		databaseError(w, err)
		return
	}
	if err := bedEvent(r, tx, ad.ID, &input.BedID, "bed_reserved"); err != nil {
		databaseError(w, err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		databaseError(w, err)
		return
	}
	w.WriteHeader(204)
}

func (a app) cancelAdmission(w http.ResponseWriter, r *http.Request) {
	var input struct {
		ReservationVersion *int64 `json:"reservationVersion"`
	}
	if !decode(w, r, &input) {
		return
	}
	if input.ReservationVersion == nil {
		problem(w, 400, "Select the displayed reservation.")
		return
	}
	tx, ok := a.beginWorkflow(w, r, r.Header.Get("Demo-Instance"), bedManage)
	if !ok {
		return
	}
	ctx := r.Context()
	defer tx.Rollback(ctx)
	ad, ok := lockAdmission(w, r, tx)
	if !ok {
		return
	}
	if ad.ReservationVersion != *input.ReservationVersion {
		problem(w, 409, "The reservation changed; refresh before acting.")
		return
	}
	if ad.Status != "awaiting_bed" && ad.Status != "bed_reserved" && ad.Status != "accepted" {
		problem(w, 409, "Only an admission that has not placed the patient can be cancelled. Discharge a placed patient instead.")
		return
	}
	if ad.BedID != nil {
		if _, err := tx.Exec(ctx, "UPDATE beds SET status='ready' WHERE id=$1 AND status='reserved'", *ad.BedID); err != nil {
			databaseError(w, err)
			return
		}
	}
	if _, err := tx.Exec(ctx, "UPDATE admissions SET status='cancelled', bed_id=NULL, accepted_by=NULL, accepted_at=NULL WHERE id=$1", ad.ID); err != nil {
		databaseError(w, err)
		return
	}
	if err := bedEvent(r, tx, ad.ID, ad.BedID, "cancelled"); err != nil {
		databaseError(w, err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		databaseError(w, err)
		return
	}
	w.WriteHeader(204)
}

func (a app) acceptAdmission(w http.ResponseWriter, r *http.Request) {
	var input struct {
		ReservationVersion *int64 `json:"reservationVersion"`
	}
	if !decode(w, r, &input) {
		return
	}
	if input.ReservationVersion == nil {
		problem(w, 400, "Select the displayed reservation.")
		return
	}
	tx, ok := a.beginWorkflow(w, r, r.Header.Get("Demo-Instance"), bedWard)
	if !ok {
		return
	}
	ctx := r.Context()
	defer tx.Rollback(ctx)
	ad, ok := lockAdmission(w, r, tx)
	if !ok {
		return
	}
	if ad.BedID != nil && !authorizeBedWard(w, r, tx, *ad.BedID) {
		return
	}
	if !ad.RequirementsVerified {
		problem(w, 409, "Bed requirements must be verified by an inpatient nurse before acceptance.")
		return
	}
	if ad.ReservationVersion != *input.ReservationVersion {
		problem(w, 409, "The reservation changed; refresh before acting.")
		return
	}
	if ad.Status != "bed_reserved" {
		problem(w, 409, "The receiving ward can accept only an admission with a reserved bed that it has not accepted yet.")
		return
	}
	if ad.BedID == nil {
		problem(w, 409, "The receiving ward can accept only an admission with a reserved bed that it has not accepted yet.")
		return
	}
	if _, err := tx.Exec(ctx, "UPDATE admissions SET status='accepted', accepted_by=NULLIF($2,'')::uuid, accepted_at=clock_timestamp() WHERE id=$1", ad.ID, staffUUID(r)); err != nil {
		databaseError(w, err)
		return
	}
	if err := bedEvent(r, tx, ad.ID, ad.BedID, "accepted"); err != nil {
		databaseError(w, err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		databaseError(w, err)
		return
	}
	w.WriteHeader(204)
}

// placePatient records physical arrival in the bed. It rechecks the bed against the admission's
// approved capabilities, so a bed that changed after reservation cannot take the patient.
func (a app) placePatient(w http.ResponseWriter, r *http.Request) {
	var input struct {
		ReservationVersion *int64 `json:"reservationVersion"`
	}
	if !decode(w, r, &input) {
		return
	}
	if input.ReservationVersion == nil {
		problem(w, 400, "Select the displayed reservation.")
		return
	}
	tx, ok := a.beginWorkflow(w, r, r.Header.Get("Demo-Instance"), bedWard)
	if !ok {
		return
	}
	ctx := r.Context()
	defer tx.Rollback(ctx)
	ad, ok := lockAdmission(w, r, tx)
	if !ok {
		return
	}
	if ad.BedID != nil && !authorizeBedWard(w, r, tx, *ad.BedID) {
		return
	}
	if !ad.RequirementsVerified {
		problem(w, 409, "Bed requirements must be verified by an inpatient nurse before placement.")
		return
	}
	if ad.ReservationVersion != *input.ReservationVersion {
		problem(w, 409, "The reservation changed; refresh before acting.")
		return
	}
	if ad.Status != "accepted" || ad.BedID == nil {
		problem(w, 409, "The patient can be placed only after the receiving ward accepts the handoff.")
		return
	}
	var status, blocked string
	var staffed bool
	var caps []string
	if err := tx.QueryRow(ctx, "SELECT status, staffed, coalesce(blocked_reason,''), capabilities FROM beds WHERE id=$1 FOR UPDATE", *ad.BedID).Scan(&status, &staffed, &blocked, &caps); err != nil {
		databaseError(w, err)
		return
	}
	// The bed is reserved for this admission, so only restriction, staffing and capability can conflict.
	if why := eligible("ready", staffed, blocked, caps, ad.Required); why != "" || status != "reserved" {
		problem(w, 409, "Placement conflicts with the approved requirements. Choose another bed or escalate to the bed manager.")
		return
	}
	if _, err := tx.Exec(ctx, "UPDATE admissions SET status='placed', placed_by=NULLIF($2,'')::uuid, placed_at=clock_timestamp() WHERE id=$1", ad.ID, staffUUID(r)); err != nil {
		databaseError(w, err)
		return
	}
	if _, err := tx.Exec(ctx, "UPDATE beds SET status='occupied' WHERE id=$1", *ad.BedID); err != nil {
		databaseError(w, err)
		return
	}
	if err := bedEvent(r, tx, ad.ID, ad.BedID, "placed"); err != nil {
		databaseError(w, err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		databaseError(w, err)
		return
	}
	w.WriteHeader(204)
}

// acknowledgeBedHandoff records responsibility for this physical arrival; it does not transfer a clinical record.
func (a app) acknowledgeBedHandoff(w http.ResponseWriter, r *http.Request) {
	var input struct {
		BedID    int        `json:"bedId"`
		PlacedAt *time.Time `json:"placedAt"`
	}
	if !decode(w, r, &input) {
		return
	}
	if input.BedID < 1 || input.PlacedAt == nil {
		problem(w, 400, "Select the displayed patient arrival.")
		return
	}
	tx, ok := a.beginWorkflow(w, r, r.Header.Get("Demo-Instance"), bedWard)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context())
	ad, ok := lockAdmission(w, r, tx)
	if !ok {
		return
	}
	if ad.BedID != nil && !authorizeBedWard(w, r, tx, *ad.BedID) {
		return
	}
	if ad.Status != "placed" || ad.BedID == nil || *ad.BedID != input.BedID {
		problem(w, 409, "The patient location changed; refresh before acknowledging the handoff.")
		return
	}
	var placed time.Time
	if err := tx.QueryRow(r.Context(), "SELECT placed_at FROM admissions WHERE id=$1", ad.ID).Scan(&placed); err != nil {
		databaseError(w, err)
		return
	}
	if !placed.Equal(*input.PlacedAt) {
		problem(w, 409, "The patient arrival changed; refresh before acknowledging the handoff.")
		return
	}
	p := requestStaffPrincipal(r)
	_, err := tx.Exec(r.Context(), `INSERT INTO bed_handoff_acknowledgements(admission_id,bed_id,placed_at,staff_id,assignment_id) VALUES($1,$2,$3,$4::uuid,$5::uuid)`, ad.ID, *ad.BedID, placed, p.StaffID, p.AssignmentID)
	if isUnique(err) {
		problem(w, 409, "This arrival already has a handoff acknowledgement.")
		return
	}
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

// dischargePatient records that the patient has physically left. The bed becomes "cleaning" with an
// open task; it is never ready until that task is completed.
func (a app) dischargePatient(w http.ResponseWriter, r *http.Request) {
	var input struct {
		ReservationVersion *int64 `json:"reservationVersion"`
	}
	if !decode(w, r, &input) {
		return
	}
	if input.ReservationVersion == nil {
		problem(w, 400, "Select the displayed patient location.")
		return
	}
	tx, ok := a.beginWorkflow(w, r, r.Header.Get("Demo-Instance"), bedWard)
	if !ok {
		return
	}
	ctx := r.Context()
	defer tx.Rollback(ctx)
	ad, ok := lockAdmission(w, r, tx)
	if !ok {
		return
	}
	if ad.BedID != nil && !authorizeBedWard(w, r, tx, *ad.BedID) {
		return
	}
	if ad.ReservationVersion != *input.ReservationVersion {
		problem(w, 409, "The patient location changed; refresh before acting.")
		return
	}
	if ad.Status != "placed" || ad.BedID == nil {
		problem(w, 409, "Only a placed patient can be discharged.")
		return
	}
	var activeTransfer bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM bed_transfers WHERE admission_id=$1 AND status IN ('reserved','accepted'))", ad.ID).Scan(&activeTransfer); err != nil {
		databaseError(w, err)
		return
	}
	if activeTransfer {
		problem(w, 409, "Cancel the pending transfer before discharge.")
		return
	}
	if _, err := tx.Exec(ctx, "SELECT 1 FROM beds WHERE id=$1 FOR UPDATE", *ad.BedID); err != nil {
		databaseError(w, err)
		return
	}
	if _, err := tx.Exec(ctx, "UPDATE admissions SET status='discharged', discharged_at=clock_timestamp() WHERE id=$1", ad.ID); err != nil {
		databaseError(w, err)
		return
	}
	if _, err := tx.Exec(ctx, "UPDATE beds SET status='cleaning' WHERE id=$1", *ad.BedID); err != nil {
		databaseError(w, err)
		return
	}
	if _, err := tx.Exec(ctx, "INSERT INTO cleaning_tasks(bed_id, admission_id) VALUES ($1,$2)", *ad.BedID, ad.ID); err != nil {
		databaseError(w, err)
		return
	}
	if err := bedEvent(r, tx, ad.ID, ad.BedID, "discharged"); err != nil {
		databaseError(w, err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		databaseError(w, err)
		return
	}
	w.WriteHeader(204)
}

// cleaningWorklist exposes bed labels and tasks only; it does not disclose admissions.
func (a app) cleaningWorklist(w http.ResponseWriter, r *http.Request) {
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	if !a.authorizeStaffWrite(w, r, tx, bedClean) {
		return
	}
	p := requestStaffPrincipal(r)
	rows, err := tx.Query(r.Context(), `SELECT c.id,c.bed_id,b.label,w.name,c.created_at
 FROM cleaning_tasks c JOIN beds b ON b.id=c.bed_id JOIN wards w ON w.id=b.ward_id
 JOIN facility_departments d ON d.id=w.department_id
 JOIN staff_grants g ON g.department_id=d.id
 WHERE c.status='open' AND g.id=$1::uuid AND g.staff_id=$2::uuid AND g.facility_id=$3::uuid
 AND g.role IN ('housekeeping','nurse') AND g.active AND d.facility_id=g.facility_id AND d.kind='inpatient' AND d.active ORDER BY c.id`, p.AssignmentID, p.StaffID, p.FacilityID)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer rows.Close()
	items := []cleaningView{}
	for rows.Next() {
		var item cleaningView
		if err = rows.Scan(&item.ID, &item.BedID, &item.BedLabel, &item.WardName, &item.Created); err != nil {
			databaseError(w, err)
			return
		}
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		databaseError(w, err)
		return
	}
	rows.Close()
	if err := tx.Commit(r.Context()); err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, items)
}

func (a app) completeCleaning(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id < 1 {
		problem(w, 400, "Select a cleaning task.")
		return
	}
	tx, ok := a.beginWorkflow(w, r, r.Header.Get("Demo-Instance"), bedClean)
	if !ok {
		return
	}
	ctx := r.Context()
	defer tx.Rollback(ctx)
	var bed, admission int
	var status string
	err = tx.QueryRow(ctx, "SELECT bed_id, admission_id, status FROM cleaning_tasks WHERE id=$1 FOR UPDATE", id).Scan(&bed, &admission, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Cleaning task not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if !authorizeCleaningWard(w, r, tx, bed) {
		return
	}
	if status != "open" {
		problem(w, 409, "This cleaning task is already finished.")
		return
	}
	if _, err := tx.Exec(ctx, "SELECT 1 FROM beds WHERE id=$1 FOR UPDATE", bed); err != nil {
		databaseError(w, err)
		return
	}
	if _, err := tx.Exec(ctx, "UPDATE cleaning_tasks SET status='done', done_by=NULLIF($2,'')::uuid, done_at=clock_timestamp() WHERE id=$1", id, staffUUID(r)); err != nil {
		databaseError(w, err)
		return
	}
	if _, err := tx.Exec(ctx, "UPDATE beds SET status='ready' WHERE id=$1 AND status='cleaning'", bed); err != nil {
		databaseError(w, err)
		return
	}
	if err := bedEvent(r, tx, admission, &bed, "cleaning_done"); err != nil {
		databaseError(w, err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		databaseError(w, err)
		return
	}
	w.WriteHeader(204)
}

func authorizeCleaningWard(w http.ResponseWriter, r *http.Request, tx pgx.Tx, bedID int) bool {
	p := requestStaffPrincipal(r)
	var locked int
	err := tx.QueryRow(r.Context(), `SELECT 1 FROM beds b JOIN wards w ON w.id=b.ward_id JOIN facility_departments d ON d.id=w.department_id JOIN staff_grants g ON g.department_id=d.id WHERE b.id=$1 AND g.id=$2::uuid AND g.staff_id=$3::uuid AND g.facility_id=$4::uuid AND g.role IN ('nurse','housekeeping') AND g.active AND d.facility_id=$4::uuid AND d.kind='inpatient' AND d.active FOR SHARE OF w,d`, bedID, p.AssignmentID, p.StaffID, p.FacilityID).Scan(&locked)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Cleaning task not found.")
		return false
	}
	if err != nil {
		databaseError(w, err)
		return false
	}
	return true
}

func (a app) admissionHistory(w http.ResponseWriter, r *http.Request) {
	tx, err := a.db.BeginTx(r.Context(), pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	if !a.authorizeStaffWrite(w, r, tx, bedRead) || !a.requireInpatientBedReader(w, r, tx) {
		return
	}
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id < 1 {
		problem(w, 400, "Select an admission.")
		return
	}
	rows, err := tx.Query(r.Context(), `SELECT e.kind, coalesce(b.label,''), e.at FROM bed_events e LEFT JOIN beds b ON b.id=e.bed_id JOIN admissions ad ON ad.id=e.admission_id LEFT JOIN beds current_bed ON current_bed.id=ad.bed_id LEFT JOIN wards current_ward ON current_ward.id=current_bed.ward_id
 WHERE e.admission_id=$1 AND (NOT $2::boolean OR (ad.bed_id IS NULL AND ad.review_department_id=(SELECT department_id FROM staff_grants WHERE id=$3::uuid AND active)) OR current_ward.department_id=(SELECT department_id FROM staff_grants WHERE id=$3::uuid AND active)
 OR EXISTS (SELECT 1 FROM bed_transfers t JOIN beds tb ON tb.id=t.destination_bed_id JOIN wards tw ON tw.id=tb.ward_id WHERE t.admission_id=ad.id AND t.status IN ('reserved','accepted') AND tw.department_id=(SELECT department_id FROM staff_grants WHERE id=$3::uuid AND active))) ORDER BY e.id`, id, requestStaffPrincipal(r).Role == "nurse", requestStaffPrincipal(r).AssignmentID)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer rows.Close()
	type event struct {
		Kind string    `json:"kind"`
		Bed  string    `json:"bedLabel,omitempty"`
		At   time.Time `json:"at"`
	}
	out := []event{}
	for rows.Next() {
		var e event
		if err := rows.Scan(&e.Kind, &e.Bed, &e.At); err != nil {
			databaseError(w, err)
			return
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		databaseError(w, err)
		return
	}
	rows.Close()
	if err = tx.Commit(r.Context()); err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, out)
}

// reserveTransfer holds a destination without changing the patient's physical location.
func (a app) reserveTransfer(w http.ResponseWriter, r *http.Request) {
	var input struct {
		BedID              int    `json:"bedId"`
		ReservationVersion *int64 `json:"reservationVersion"`
	}
	if !decode(w, r, &input) {
		return
	}
	if input.ReservationVersion == nil {
		problem(w, 400, "Select the displayed patient location.")
		return
	}
	if input.BedID < 1 {
		problem(w, 400, "Choose a bed.")
		return
	}
	tx, ok := a.beginWorkflow(w, r, r.Header.Get("Demo-Instance"), bedManage)
	if !ok {
		return
	}
	ctx := r.Context()
	defer tx.Rollback(ctx)
	ad, ok := lockAdmission(w, r, tx)
	if !ok {
		return
	}
	if !ad.RequirementsVerified {
		problem(w, 409, "Bed requirements must be verified by an inpatient nurse before reservation.")
		return
	}
	if ad.ReservationVersion != *input.ReservationVersion {
		problem(w, 409, "The patient location changed; refresh before acting.")
		return
	}
	if ad.Status != "placed" || ad.BedID == nil || *ad.BedID == input.BedID {
		problem(w, 409, "Only a placed patient can transfer to a different bed.")
		return
	}
	var status, blocked string
	var staffed bool
	var caps []string
	err := tx.QueryRow(ctx, "SELECT status,staffed,coalesce(blocked_reason,''),capabilities FROM beds WHERE id=$1 FOR UPDATE", input.BedID).Scan(&status, &staffed, &blocked, &caps)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Bed not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if why := eligible(status, staffed, blocked, caps, ad.Required); why != "" {
		problem(w, 409, why)
		return
	}
	_, err = tx.Exec(ctx, "INSERT INTO bed_transfers(admission_id,destination_bed_id) VALUES($1,$2)", ad.ID, input.BedID)
	if isUnique(err) {
		problem(w, 409, "An active transfer already exists.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if _, err = tx.Exec(ctx, "UPDATE beds SET status='reserved' WHERE id=$1", input.BedID); err != nil {
		databaseError(w, err)
		return
	}
	if err = bedEvent(r, tx, ad.ID, &input.BedID, "bed_reserved"); err != nil {
		databaseError(w, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		databaseError(w, err)
		return
	}
	w.WriteHeader(204)
}

func (a app) transferAction(w http.ResponseWriter, r *http.Request) {
	action := r.PathValue("action")
	permission := bedWard
	if action == "cancel" {
		permission = bedManage
	}
	if action != "accept" && action != "place" && action != "cancel" {
		http.NotFound(w, r)
		return
	}
	a.requireStaff(permission, func(w http.ResponseWriter, r *http.Request) { a.applyTransfer(w, r, action, permission) })(w, r)
}
func (a app) applyTransfer(w http.ResponseWriter, r *http.Request, action string, permission permission) {
	tx, ok := a.beginWorkflow(w, r, r.Header.Get("Demo-Instance"), permission)
	if !ok {
		return
	}
	ctx := r.Context()
	defer tx.Rollback(ctx)
	ad, ok := lockAdmission(w, r, tx)
	if !ok {
		return
	}
	if ad.Status != "placed" || ad.BedID == nil {
		problem(w, 409, "The patient is not currently placed.")
		return
	}
	var id, dest int
	var state string
	requestedID, parseErr := strconv.Atoi(r.PathValue("transferId"))
	if parseErr != nil || requestedID < 1 {
		problem(w, 400, "Select a transfer.")
		return
	}
	err := tx.QueryRow(ctx, "SELECT id,destination_bed_id,status FROM bed_transfers WHERE admission_id=$1 AND id=$2 AND status IN ('reserved','accepted') FOR UPDATE", ad.ID, requestedID).Scan(&id, &dest, &state)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 409, "No active transfer.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	var status, blocked string
	var staffed bool
	var caps []string
	if err = tx.QueryRow(ctx, "SELECT status,staffed,coalesce(blocked_reason,''),capabilities FROM beds WHERE id=$1 FOR UPDATE", dest).Scan(&status, &staffed, &blocked, &caps); err != nil {
		databaseError(w, err)
		return
	}
	if action != "cancel" && !authorizeBedWard(w, r, tx, dest) {
		return
	}
	switch action {
	case "accept":
		if !ad.RequirementsVerified {
			problem(w, 409, "Bed requirements must be verified by an inpatient nurse before acceptance.")
			return
		}
		if state != "reserved" {
			problem(w, 409, "Transfer already accepted.")
			return
		}
		_, err = tx.Exec(ctx, "UPDATE bed_transfers SET status='accepted',accepted_by=NULLIF($2,'')::uuid,accepted_at=clock_timestamp() WHERE id=$1", id, staffUUID(r))
		if err == nil {
			err = bedEvent(r, tx, ad.ID, &dest, "accepted")
		}
	case "cancel":
		if status != "reserved" {
			problem(w, 409, "Destination is no longer reserved.")
			return
		}
		_, err = tx.Exec(ctx, "UPDATE bed_transfers SET status='cancelled' WHERE id=$1", id)
		if err == nil {
			_, err = tx.Exec(ctx, "UPDATE beds SET status='ready' WHERE id=$1 AND status='reserved'", dest)
		}
		if err == nil {
			err = bedEvent(r, tx, ad.ID, &dest, "bed_released")
		}
	case "place":
		if !ad.RequirementsVerified {
			problem(w, 409, "Bed requirements must be verified by an inpatient nurse before placement.")
			return
		}
		if state != "accepted" || status != "reserved" || eligible("ready", staffed, blocked, caps, ad.Required) != "" {
			problem(w, 409, "Transfer is not accepted or destination is no longer eligible.")
			return
		}
		old := *ad.BedID
		var oldStatus string
		if err = tx.QueryRow(ctx, "SELECT status FROM beds WHERE id=$1 FOR UPDATE", old).Scan(&oldStatus); err != nil {
			databaseError(w, err)
			return
		}
		if oldStatus != "occupied" {
			problem(w, 409, "The patient's current bed is not occupied.")
			return
		}
		_, err = tx.Exec(ctx, "UPDATE bed_transfers SET status='completed' WHERE id=$1", id)
		if err == nil {
			_, err = tx.Exec(ctx, "UPDATE admissions SET bed_id=$2,placed_by=NULLIF($3,'')::uuid,placed_at=clock_timestamp(),reservation_version=reservation_version+1 WHERE id=$1", ad.ID, dest, staffUUID(r))
		}
		if err == nil {
			_, err = tx.Exec(ctx, "UPDATE beds SET status='occupied' WHERE id=$1", dest)
		}
		if err == nil {
			_, err = tx.Exec(ctx, "UPDATE beds SET status='cleaning' WHERE id=$1 AND status='occupied'", old)
		}
		if err == nil {
			_, err = tx.Exec(ctx, "INSERT INTO cleaning_tasks(bed_id,admission_id) VALUES($1,$2)", old, ad.ID)
		}
		if err == nil {
			err = bedEvent(r, tx, ad.ID, &dest, "placed")
		}
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		databaseError(w, err)
		return
	}
	w.WriteHeader(204)
}

func validInpatientDepartment(w http.ResponseWriter, r *http.Request, tx pgx.Tx, id int64) bool {
	var locked int
	err := tx.QueryRow(r.Context(), `SELECT 1 FROM facility_departments WHERE id=$1 AND facility_id=$2::uuid AND kind='inpatient' AND active FOR SHARE`, id, requestStaffPrincipal(r).FacilityID).Scan(&locked)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 400, "Select an active inpatient department.")
		return false
	}
	if err != nil {
		databaseError(w, err)
		return false
	}
	return true
}
func (a app) updateWardDepartment(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id < 1 {
		problem(w, 400, "Select a ward.")
		return
	}
	var input struct {
		DepartmentID int64  `json:"departmentId"`
		Version      *int64 `json:"version"`
	}
	if !decode(w, r, &input) {
		return
	}
	if input.Version == nil {
		problem(w, 400, "Select the displayed ward state.")
		return
	}
	tx, ok := a.beginWorkflow(w, r, r.Header.Get("Demo-Instance"), bedManage)
	if !ok {
		return
	}
	ctx := r.Context()
	defer tx.Rollback(ctx)
	if !validInpatientDepartment(w, r, tx, input.DepartmentID) {
		return
	}
	var previous *int64
	var currentVersion int64
	if err := tx.QueryRow(ctx, "SELECT department_id,version FROM wards WHERE id=$1 FOR UPDATE", id).Scan(&previous, &currentVersion); errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Ward not found.")
		return
	} else if err != nil {
		databaseError(w, err)
		return
	}
	if currentVersion != *input.Version {
		problem(w, 409, "The ward changed; refresh before acting.")
		return
	}
	if previous != nil && *previous == input.DepartmentID {
		w.WriteHeader(204)
		return
	}
	var blocked bool
	if previous != nil {
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM beds WHERE ward_id=$1 AND status <> 'ready')`, id).Scan(&blocked)
	} else {
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM admissions a JOIN beds b ON b.id=a.bed_id WHERE b.ward_id=$1 AND a.status='accepted') OR EXISTS(SELECT 1 FROM bed_transfers t JOIN beds b ON b.id=t.destination_bed_id WHERE b.ward_id=$1 AND t.status='accepted')`, id).Scan(&blocked)
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if blocked {
		problem(w, 409, "This ward has active bed work or an accepted handoff; resolve it before changing its department.")
		return
	}
	result, err := tx.Exec(ctx, "UPDATE wards SET department_id=$2 WHERE id=$1", id, input.DepartmentID)
	if err != nil {
		databaseError(w, err)
		return
	}
	if result.RowsAffected() != 1 {
		problem(w, 404, "Ward not found.")
		return
	}
	if _, err = tx.Exec(ctx, "INSERT INTO bed_events(kind,note,staff_id) VALUES('bed_changed',$1,NULLIF($2,'')::uuid)", fmt.Sprintf("ward %d mapped to department %d", id, input.DepartmentID), staffUUID(r)); err != nil {
		databaseError(w, err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		databaseError(w, err)
		return
	}
	w.WriteHeader(204)
}
func authorizeBedWard(w http.ResponseWriter, r *http.Request, tx pgx.Tx, bedID int) bool {
	p := requestStaffPrincipal(r)
	var locked int
	err := tx.QueryRow(r.Context(), `SELECT 1 FROM beds b JOIN wards w ON w.id=b.ward_id JOIN facility_departments d ON d.id=w.department_id JOIN staff_grants g ON g.department_id=d.id WHERE b.id=$1 AND g.id=$2::uuid AND g.staff_id=$3::uuid AND g.facility_id=$4::uuid AND g.role='nurse' AND g.active AND d.facility_id=$4::uuid AND d.kind='inpatient' AND d.active FOR SHARE OF w,d`, bedID, p.AssignmentID, p.StaffID, p.FacilityID).Scan(&locked)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 403, "Your selected nursing assignment is not authorized for this ward, or the ward has not been mapped to an active inpatient department.")
		return false
	}
	if err != nil {
		databaseError(w, err)
		return false
	}
	return true
}
