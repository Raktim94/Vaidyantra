package main

import (
	"errors"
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
// Not here: transfers between beds after placement, inpatient-only staffing rules, and any
// housekeeping role (the ward marks cleaning done).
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
	ID            int      `json:"id"`
	Label         string   `json:"label"`
	Capabilities  []string `json:"capabilities"`
	Staffed       bool     `json:"staffed"`
	BlockedReason string   `json:"blockedReason,omitempty"`
	Status        string   `json:"status"`
	AdmissionID   *int     `json:"admissionId,omitempty"`
}
type wardView struct {
	ID   int       `json:"id"`
	Name string    `json:"name"`
	Beds []bedView `json:"beds"`
}
type admissionView struct {
	ID           int        `json:"id"`
	PatientID    int        `json:"patientId"`
	PatientName  string     `json:"patientName"`
	Status       string     `json:"status"`
	Required     []string   `json:"requiredCapabilities"`
	Note         string     `json:"note,omitempty"`
	BedID        *int       `json:"bedId,omitempty"`
	BedLabel     string     `json:"bedLabel,omitempty"`
	WardName     string     `json:"wardName,omitempty"`
	CreatedAt    time.Time  `json:"createdAt"`
	AcceptedAt   *time.Time `json:"acceptedAt,omitempty"`
	PlacedAt     *time.Time `json:"placedAt,omitempty"`
	DischargedAt *time.Time `json:"dischargedAt,omitempty"`
}
type cleaningView struct {
	ID       int       `json:"id"`
	BedID    int       `json:"bedId"`
	BedLabel string    `json:"bedLabel"`
	WardName string    `json:"wardName"`
	Created  time.Time `json:"createdAt"`
}

func (a app) bedOverview(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	wards := []wardView{}
	index := map[int]int{}
	rows, err := a.db.Query(ctx, `SELECT w.id, w.name FROM wards w ORDER BY w.name`)
	if err != nil {
		databaseError(w, err)
		return
	}
	for rows.Next() {
		var v wardView
		if err := rows.Scan(&v.ID, &v.Name); err != nil {
			rows.Close()
			databaseError(w, err)
			return
		}
		v.Beds = []bedView{}
		index[v.ID] = len(wards)
		wards = append(wards, v)
	}
	rows.Close()
	rows, err = a.db.Query(ctx, `SELECT b.ward_id, b.id, b.label, b.capabilities, b.staffed, coalesce(b.blocked_reason,''), b.status,
 (SELECT ad.id FROM admissions ad WHERE ad.bed_id=b.id AND ad.status IN ('bed_reserved','accepted','placed'))
 FROM beds b ORDER BY b.label`)
	if err != nil {
		databaseError(w, err)
		return
	}
	for rows.Next() {
		var ward int
		var b bedView
		if err := rows.Scan(&ward, &b.ID, &b.Label, &b.Capabilities, &b.Staffed, &b.BlockedReason, &b.Status, &b.AdmissionID); err != nil {
			rows.Close()
			databaseError(w, err)
			return
		}
		wards[index[ward]].Beds = append(wards[index[ward]].Beds, b)
	}
	rows.Close()
	admissions := []admissionView{}
	rows, err = a.db.Query(ctx, `SELECT ad.id, ad.patient_id, coalesce(p.full_name, p.alias), ad.status, ad.required_capabilities, coalesce(ad.note,''),
 ad.bed_id, coalesce(b.label,''), coalesce(wd.name,''), ad.created_at, ad.accepted_at, ad.placed_at, ad.discharged_at
 FROM admissions ad JOIN patients p ON p.id=ad.patient_id LEFT JOIN beds b ON b.id=ad.bed_id LEFT JOIN wards wd ON wd.id=b.ward_id
 WHERE ad.status IN ('awaiting_bed','bed_reserved','accepted','placed') OR ad.discharged_at > clock_timestamp() - interval '1 day'
 ORDER BY ad.id DESC LIMIT 200`)
	if err != nil {
		databaseError(w, err)
		return
	}
	for rows.Next() {
		var v admissionView
		if err := rows.Scan(&v.ID, &v.PatientID, &v.PatientName, &v.Status, &v.Required, &v.Note, &v.BedID, &v.BedLabel, &v.WardName, &v.CreatedAt, &v.AcceptedAt, &v.PlacedAt, &v.DischargedAt); err != nil {
			rows.Close()
			databaseError(w, err)
			return
		}
		admissions = append(admissions, v)
	}
	rows.Close()
	cleaning := []cleaningView{}
	rows, err = a.db.Query(ctx, `SELECT c.id, c.bed_id, b.label, wd.name, c.created_at FROM cleaning_tasks c
 JOIN beds b ON b.id=c.bed_id JOIN wards wd ON wd.id=b.ward_id WHERE c.status='open' ORDER BY c.id`)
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
	rows.Close()
	respond(w, 200, map[string]any{"wards": wards, "admissions": admissions, "cleaning": cleaning, "capabilities": bedCapabilities})
}

func (a app) createWard(w http.ResponseWriter, r *http.Request) {
	var input struct{ Name string }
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
	var id int
	if err := tx.QueryRow(r.Context(), "INSERT INTO wards(name) VALUES ($1) RETURNING id", name).Scan(&id); err != nil {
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
	tx, ok := a.beginWorkflow(w, r, r.Header.Get("Demo-Instance"), bedManage)
	if !ok {
		return
	}
	ctx := r.Context()
	defer tx.Rollback(ctx)
	var status string
	if err := tx.QueryRow(ctx, "SELECT status FROM beds WHERE id=$1 FOR UPDATE", id).Scan(&status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			problem(w, 404, "Bed not found.")
			return
		}
		databaseError(w, err)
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
	if err := tx.QueryRow(ctx, "SELECT id, patient_id FROM admissions WHERE request_key=$1", key).Scan(&saved, &savedPatient); err == nil {
		if savedPatient != input.PatientID {
			problem(w, 409, "This request key was already used for another patient.")
			return
		}
		respond(w, 200, map[string]any{"id": saved})
		return
	} else if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	var id int
	err := tx.QueryRow(ctx, `INSERT INTO admissions(patient_id, required_capabilities, note, request_key, created_by)
 VALUES ($1,$2,NULLIF($3,''),$4,NULLIF($5,'')::uuid) RETURNING id`, input.PatientID, caps, note, key, staffUUID(r)).Scan(&id)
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
	ID       int
	Status   string
	BedID    *int
	Required []string
}

// lockAdmission takes the admission row and, when it holds a bed, that bed row.
func lockAdmission(w http.ResponseWriter, r *http.Request, tx pgx.Tx) (admissionRow, bool) {
	var row admissionRow
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id < 1 {
		problem(w, 400, "Select an admission.")
		return row, false
	}
	err = tx.QueryRow(r.Context(), "SELECT id, status, bed_id, required_capabilities FROM admissions WHERE id=$1 FOR UPDATE", id).
		Scan(&row.ID, &row.Status, &row.BedID, &row.Required)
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
		BedID int `json:"bedId"`
	}
	if !decode(w, r, &input) || input.BedID < 1 {
		if input.BedID < 1 {
			problem(w, 400, "Choose a bed.")
		}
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
	if _, err := tx.Exec(ctx, "UPDATE admissions SET status='bed_reserved', bed_id=$2, accepted_by=NULL, accepted_at=NULL WHERE id=$1", ad.ID, input.BedID); err != nil {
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
	if ad.Status != "bed_reserved" {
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

// dischargePatient records that the patient has physically left. The bed becomes "cleaning" with an
// open task; it is never ready until that task is completed.
func (a app) dischargePatient(w http.ResponseWriter, r *http.Request) {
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
	if ad.Status != "placed" || ad.BedID == nil {
		problem(w, 409, "Only a placed patient can be discharged.")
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

func (a app) completeCleaning(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id < 1 {
		problem(w, 400, "Select a cleaning task.")
		return
	}
	tx, ok := a.beginWorkflow(w, r, r.Header.Get("Demo-Instance"), bedWard)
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

func (a app) admissionHistory(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id < 1 {
		problem(w, 400, "Select an admission.")
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT e.kind, coalesce(b.label,''), e.at FROM bed_events e LEFT JOIN beds b ON b.id=e.bed_id WHERE e.admission_id=$1 ORDER BY e.id`, id)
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
	respond(w, 200, out)
}
