package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Patient wristbands (issue #31). Reception issues one band per visit; a reprint gives a new
// instance and invalidates the old one. A scan identifies a band, never a person: every check
// also needs two identifiers read from the patient or chart in hand, and a conflicting
// identifier fails the check even when the barcode is valid. Hardware is not qualified here:
// the printed label is returned as data, and a manual fallback with a recorded reason exists
// for an unavailable scanner.
var chartCodeOf = regexp.MustCompile(`([0-9]{4})$`)

type wristbandLabel struct {
	ID          int64     `json:"id"`
	Code        string    `json:"code"`
	Status      string    `json:"status"`
	ReplacesID  *int64    `json:"replacesId,omitempty"`
	FullName    *string   `json:"fullName,omitempty"`
	ChartCode   string    `json:"chartCode"`
	BirthDate   *string   `json:"birthDate,omitempty"`
	Temporary   bool      `json:"temporary"`
	VisitStarts time.Time `json:"visitStartsAt"`
	IssuedAt    time.Time `json:"issuedAt"`
}

func newWristbandCode() (string, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw), nil
}

// loadWristbandLabel reads the printable identifiers for a band inside the caller's transaction.
func loadWristbandLabel(ctx context.Context, tx pgx.Tx, id int64) (wristbandLabel, error) {
	var l wristbandLabel
	var alias string
	err := tx.QueryRow(ctx, `SELECT w.id, w.code, w.status, w.replaces_id, p.full_name, p.alias, p.birth_date::text,
 p.is_temporary, a.starts_at, w.issued_at
 FROM wristbands w JOIN patients p ON p.id = w.patient_id JOIN appointments a ON a.id = w.appointment_id WHERE w.id = $1`, id).
		Scan(&l.ID, &l.Code, &l.Status, &l.ReplacesID, &l.FullName, &alias, &l.BirthDate, &l.Temporary, &l.VisitStarts, &l.IssuedAt)
	if m := chartCodeOf.FindString(alias); m != "" {
		l.ChartCode = m
	}
	return l, err
}

func (a app) issueWristband(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 32)
	key := r.Header.Get("Idempotency-Key")
	if err != nil || id < 1 || !requestKey.MatchString(key) {
		problem(w, 400, "Select a visit and provide a request key.")
		return
	}
	var input struct{ Reason string }
	if r.ContentLength != 0 && !decode(w, r, &input) {
		return
	}
	switch input.Reason {
	case "", "lost", "damaged", "print_failed", "wrong_patient":
	default:
		problem(w, 400, "Choose why a new band is needed: lost, damaged, print failed or wrong patient.")
		return
	}
	ctx := r.Context()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback(ctx)
	if !a.lockBooking(w, r, tx) {
		return
	}
	var patient int
	var status string
	err = tx.QueryRow(ctx, "SELECT patient_id, status FROM appointments WHERE id=$1 FOR UPDATE", id).Scan(&patient, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Visit not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	// A retry of the same request returns the same band and never prints a second one.
	var saved int64
	var savedVisit int64
	err = tx.QueryRow(ctx, "SELECT id, appointment_id FROM wristbands WHERE request_key=$1", key).Scan(&saved, &savedVisit)
	if err == nil {
		if savedVisit != id {
			problem(w, 409, "This request key was already used for another visit.")
			return
		}
		label, err := loadWristbandLabel(ctx, tx, saved)
		if err != nil {
			databaseError(w, err)
			return
		}
		respond(w, 200, label)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	if status == "cancelled" || status == "no_show" {
		problem(w, 409, "A cancelled or missed visit cannot have a wristband.")
		return
	}
	var live *int64
	err = tx.QueryRow(ctx, "SELECT id FROM wristbands WHERE appointment_id=$1 AND status <> 'invalid' FOR UPDATE", id).Scan(&live)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	if live != nil {
		if input.Reason == "" {
			problem(w, 409, "This visit already has a wristband. Say why a new one is needed: lost, damaged, print failed or wrong patient.")
			return
		}
		if _, err = tx.Exec(ctx, "UPDATE wristbands SET status='invalid', invalid_reason=$2, invalidated_at=clock_timestamp() WHERE id=$1", *live, input.Reason); err != nil {
			databaseError(w, err)
			return
		}
	}
	code, err := newWristbandCode()
	if err != nil {
		databaseError(w, err)
		return
	}
	var created int64
	err = tx.QueryRow(ctx, `INSERT INTO wristbands(code, appointment_id, patient_id, request_key, replaces_id, issued_by)
 VALUES ($1, $2, $3, $4, $5, NULLIF($6, '')::uuid) RETURNING id`, code, id, patient, key, live, requestStaffPrincipal(r).StaffID).Scan(&created)
	if err != nil {
		databaseError(w, err)
		return
	}
	label, err := loadWristbandLabel(ctx, tx, created)
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 201, label)
}

func (a app) visitWristbands(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 32)
	if err != nil || id < 1 {
		problem(w, 400, "Select a visit.")
		return
	}
	ctx := r.Context()
	rows, err := a.db.Query(ctx, `SELECT w.id, w.status, coalesce(w.invalid_reason, ''), w.issued_at, w.applied_at, w.replaces_id
 FROM wristbands w WHERE w.appointment_id = $1 ORDER BY w.id`, id)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer rows.Close()
	type band struct {
		ID            int64      `json:"id"`
		Status        string     `json:"status"`
		InvalidReason string     `json:"invalidReason,omitempty"`
		IssuedAt      time.Time  `json:"issuedAt"`
		AppliedAt     *time.Time `json:"appliedAt,omitempty"`
		ReplacesID    *int64     `json:"replacesId,omitempty"`
	}
	bands := []band{}
	for rows.Next() {
		var b band
		if err := rows.Scan(&b.ID, &b.Status, &b.InvalidReason, &b.IssuedAt, &b.AppliedAt, &b.ReplacesID); err != nil {
			databaseError(w, err)
			return
		}
		bands = append(bands, b)
	}
	if err := rows.Err(); err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, bands)
}

type identifiers struct {
	FullName  string `json:"fullName"`
	BirthDate string `json:"birthDate"`
	ChartCode string `json:"chartCode"`
}

// check compares what the caller read from the patient or chart with the record. Anything
// supplied must match, and at least two identifiers must be supplied.
func (i identifiers) check(fullName, birthDate *string, alias string) (supplied int, matches bool) {
	matches = true
	if name := normalizeName(i.FullName); name != "" {
		supplied++
		matches = matches && fullName != nil && strings.EqualFold(normalizeName(*fullName), name)
	}
	if i.BirthDate != "" {
		supplied++
		matches = matches && birthDate != nil && *birthDate == i.BirthDate
	}
	if i.ChartCode != "" {
		supplied++
		matches = matches && chartCodeOf.FindString(alias) == i.ChartCode
	}
	return supplied, matches
}

// verifyWristband records every attempt, including failed ones, and answers 200 only when the
// band is usable and two identifiers match its patient. It grants nothing else: it is not a sign-in.
func (a app) verifyWristband(w http.ResponseWriter, r *http.Request) {
	// A read-only role may watch the queue but does not record care checks.
	if a.staffAccess && requestStaffPrincipal(r).Role == "reception_viewer" {
		problem(w, 403, "This staff role cannot perform this action.")
		return
	}
	var input struct {
		Code          string      `json:"code"`
		Method        string      `json:"method"`
		Purpose       string      `json:"purpose"`
		AppointmentID int64       `json:"appointmentId"`
		Reason        string      `json:"reason"`
		Identifiers   identifiers `json:"identifiers"`
	}
	if !decode(w, r, &input) {
		return
	}
	input.Reason = strings.TrimSpace(input.Reason)
	scan := input.Method == "scan"
	manual := input.Method == "manual"
	if scan && input.Code != "" && !regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(input.Code) {
		problem(w, 400, "That is not a band code. Scan the band again.")
		return
	}
	if (!scan && !manual) || (input.Purpose != "apply" && input.Purpose != "care") ||
		(scan && !regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(input.Code)) ||
		(manual && (input.AppointmentID < 1 || input.Reason == "" || len(input.Reason) > 200 || input.Purpose != "care")) {
		problem(w, 400, "Scan a band, or choose a visit with a reason for a manual check, and say whether you are applying or checking.")
		return
	}
	ctx := r.Context()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback(ctx)
	var bandID *int64
	var visit int64
	var patient int
	var status string
	if scan {
		var b int64
		err = tx.QueryRow(ctx, "SELECT id, appointment_id, patient_id, status FROM wristbands WHERE code=$1 FOR UPDATE", input.Code).Scan(&b, &visit, &patient, &status)
		bandID = &b
	} else {
		visit = input.AppointmentID
		status = "issued"
		err = tx.QueryRow(ctx, "SELECT patient_id FROM appointments WHERE id=$1", visit).Scan(&patient)
	}
	staff := requestStaffPrincipal(r).StaffID
	record := func(outcome string, httpStatus int, message string) {
		var reason *string
		if manual {
			reason = &input.Reason
		}
		var vp *int64
		if visit > 0 {
			vp = &visit
		}
		if _, e := tx.Exec(ctx, `INSERT INTO wristband_scans(wristband_id, appointment_id, method, purpose, outcome, reason, staff_id)
 VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, '')::uuid)`, bandID, vp, input.Method, input.Purpose, outcome, reason, staff); e != nil {
			databaseError(w, e)
			return
		}
		if e := tx.Commit(ctx); e != nil {
			databaseError(w, e)
			return
		}
		out := map[string]any{"outcome": outcome, "verified": outcome == "verified"}
		if message != "" {
			out["message"] = message
		}
		respond(w, httpStatus, out)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		if scan {
			bandID, visit = nil, 0
			record("unknown_band", 404, "This band is not recognised. Do not proceed; identify the patient another way and issue a new band.")
			return
		}
		problem(w, 404, "Visit not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if status == "invalid" {
		record("invalid_band", 409, "This band was replaced or has ended. Remove it and use the current band.")
		return
	}
	var fullName, birth *string
	var alias string
	if err = tx.QueryRow(ctx, "SELECT full_name, birth_date::text, alias FROM patients WHERE id=$1", patient).Scan(&fullName, &birth, &alias); err != nil {
		databaseError(w, err)
		return
	}
	supplied, matches := input.Identifiers.check(fullName, birth, alias)
	if supplied < 2 {
		record("insufficient_identifiers", 400, "Check two identifiers (name, date of birth or chart code) against the patient, not just the barcode.")
		return
	}
	if !matches {
		record("identifier_mismatch", 409, "Do not proceed: the identifiers do not match this band's patient. Check the band and the chart.")
		return
	}
	if scan && input.Purpose == "apply" && status == "issued" {
		if _, err = tx.Exec(ctx, "UPDATE wristbands SET status='applied', applied_at=clock_timestamp() WHERE id=$1 AND status='issued'", *bandID); err != nil {
			databaseError(w, err)
			return
		}
	}
	record("verified", 200, "")
}
