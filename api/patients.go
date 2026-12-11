package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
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
	if !checkDemoInstance(w, r, tx, r.Header.Get("Demo-Instance")) {
		return
	}
	if !a.authorizeStaffWrite(w, r, tx, receptionWrite) {
		return
	}
	// Serialize registrations and replay checks so concurrent retries cannot both create a chart.
	if _, err = tx.Exec(r.Context(), `SELECT pg_advisory_xact_lock(hashtext('patient-identity'))`); err != nil {
		databaseError(w, err)
		return
	}
	principal, key := requestStaffPrincipal(r), r.Header.Get("Idempotency-Key")
	var digest string
	if key != "" && principal.StaffID != "" {
		if !requestKey.MatchString(key) {
			problem(w, 400, "Provide a valid registration request key.")
			return
		}
		payload, _ := json.Marshal(struct {
			Code                       string
			Name, BirthDate            *string
			ConfirmDistinct, Temporary bool
		}{input.Code, name, born, input.ConfirmDistinct, input.Temporary})
		sum := sha256.Sum256(payload)
		digest = hex.EncodeToString(sum[:])
		var savedHash string
		err = tx.QueryRow(r.Context(), `SELECT q.payload_hash,p.id,p.alias,q.instance_id::text FROM patient_registration_requests q JOIN patients p ON p.id=q.patient_id WHERE q.instance_id=$1::text::uuid AND q.staff_id=$2::text::uuid AND q.request_key=$3`, principal.instanceID, principal.StaffID, key).Scan(&savedHash, &p.ID, &p.Alias, &p.Instance)
		if err == nil {
			if savedHash != digest {
				problem(w, 409, "This registration key was already used for different details.")
				return
			}
			respond(w, 200, p)
			return
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			databaseError(w, err)
			return
		}
	}
	if name != nil {
		// A near match asks for human review. It never merges or reuses a chart.
		rows, qerr := tx.Query(r.Context(), `SELECT id, alias FROM patients
 WHERE lower(regexp_replace(btrim(full_name),'\s+',' ','g')) = lower($1)
    OR ($2::date IS NOT NULL AND birth_date = $2::date AND full_name IS NOT NULL
        AND split_part(lower(btrim(full_name)),' ',1) = split_part(lower($1),' ',1))
 ORDER BY id LIMIT 11`, *name, born)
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
		tooMany := len(matches) > 10
		if tooMany {
			matches = matches[:10]
		}
		if len(matches) > 0 && (!input.ConfirmDistinct || tooMany) {
			respond(w, 409, struct {
				Error       string      `json:"error"`
				Candidates  []candidate `json:"candidates"`
				MoreMatches bool        `json:"moreMatches"`
			}{"Possible existing patient. Review the listed records before registering separately.", matches, tooMany})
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
	if digest != "" {
		if _, err = tx.Exec(r.Context(), `INSERT INTO patient_registration_requests(instance_id,staff_id,request_key,payload_hash,patient_id) VALUES($1::text::uuid,$2::text::uuid,$3,$4,$5)`, principal.instanceID, principal.StaffID, key, digest, p.ID); err != nil {
			databaseError(w, err)
			return
		}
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
