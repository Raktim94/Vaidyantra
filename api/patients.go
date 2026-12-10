package main

import (
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

var demoCode = regexp.MustCompile(`^[0-9]{4}$`)

type patient struct {
	ID       int    `json:"id"`
	Alias    string `json:"alias"`
	Instance string `json:"instance"`
}

func (a app) patients(w http.ResponseWriter, r *http.Request) {
	code := r.URL.Query().Get("code")
	if code != "" && !demoCode.MatchString(code) {
		problem(w, 400, "Enter a four digit patient code.")
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT p.id, p.alias, d.id::text FROM patients p CROSS JOIN demo_instance d
		WHERE $1 = '' OR alias = 'Demo Patient ' || $1 ORDER BY p.id DESC LIMIT 100`, code)
	if err != nil {
		databaseError(w, err)
		return
	}
	data, err := pgx.CollectRows(rows, pgx.RowToStructByPos[patient])
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, append([]patient{}, data...))
}

func (a app) register(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Code            string
		FullName        *string
		BirthDate       *string
		ConfirmDistinct bool
		Temporary       bool
	}
	if !decode(w, r, &input) {
		return
	}
	if !demoCode.MatchString(input.Code) {
		problem(w, 400, "Enter a four digit patient code.")
		return
	}
	var name, born *string
	if input.FullName != nil {
		n := normalizeName(*input.FullName)
		if n == "" || len(n) > 120 {
			problem(w, 400, "Enter a patient name of 1–120 bytes.")
			return
		}
		name = &n
	}
	if input.BirthDate != nil {
		d, err := time.ParseInLocation(time.DateOnly, *input.BirthDate, a.zone)
		today, _ := parseFacilityDate(time.Now().In(a.zone).Format(time.DateOnly), a.zone)
		if err != nil || d.Year() < 1900 || d.After(today) || d.Format(time.DateOnly) != *input.BirthDate {
			problem(w, 400, "Enter a birth date from 1900 up to today as YYYY-MM-DD.")
			return
		}
		born = input.BirthDate
	}
	p := patient{Alias: "Demo Patient " + input.Code}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	if !checkDemoInstance(w, r, tx, "") {
		return
	}
	if !a.authorizeStaffWrite(w, r, tx, receptionWrite) {
		return
	}
	if name != nil && !input.ConfirmDistinct {
		// Serialize identity registrations so two clerks cannot both pass the same review.
		if _, err = tx.Exec(r.Context(), `SELECT pg_advisory_xact_lock(hashtext('patient-identity'))`); err != nil {
			databaseError(w, err)
			return
		}
		// A near match asks for human review. It never merges or reuses a chart.
		rows, qerr := tx.Query(r.Context(), `SELECT id, alias FROM patients
 WHERE lower(regexp_replace(btrim(full_name),'\s+',' ','g')) = lower($1)
    OR ($2::date IS NOT NULL AND birth_date = $2::date AND full_name IS NOT NULL
        AND split_part(lower(btrim(full_name)),' ',1) = split_part(lower($1),' ',1))
 ORDER BY id LIMIT 10`, *name, born)
		if qerr != nil {
			databaseError(w, qerr)
			return
		}
		type candidate struct {
			ID    int    `json:"id"`
			Alias string `json:"alias"`
		}
		matches, qerr := pgx.CollectRows(rows, pgx.RowToStructByPos[candidate])
		if qerr != nil {
			databaseError(w, qerr)
			return
		}
		if len(matches) > 0 {
			respond(w, 409, struct {
				Error      string      `json:"error"`
				Candidates []candidate `json:"candidates"`
			}{"Possible existing patient. Review the listed records, then register again with confirmDistinct only if this is a different person.", matches})
			return
		}
	}
	err = tx.QueryRow(r.Context(), `WITH registered AS (
		INSERT INTO patients (alias, full_name, birth_date, is_temporary) VALUES ($1, $2, $3::date, $4) RETURNING id, alias
	) SELECT p.id, p.alias, d.id::text FROM registered p CROSS JOIN demo_instance d`, p.Alias, name, born, input.Temporary).Scan(&p.ID, &p.Alias, &p.Instance)
	if err != nil {
		databaseError(w, err)
		return
	}
	requestID, err := auditReceptionWrite(r, tx, "patient.register", int64(p.ID))
	if err != nil {
		databaseError(w, err)
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		databaseError(w, err)
		return
	}
	setAuditRequestID(w, requestID)
	respond(w, 201, p)
}

// normalizeName trims and collapses internal whitespace for comparison and storage.
func normalizeName(name string) string { return strings.Join(strings.Fields(name), " ") }
