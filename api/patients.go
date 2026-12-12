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
	ID       int     `json:"id"`
	Alias    string  `json:"alias"`
	Instance string  `json:"instance"`
	FullName *string `json:"fullName,omitempty"`
}

func (a app) patients(w http.ResponseWriter, r *http.Request) {
	code := r.URL.Query().Get("code")
	if code != "" && !demoCode.MatchString(code) {
		problem(w, 400, "Enter a four digit patient code.")
		return
	}
	a.listPatients(w, r, code, "", "")
}

func (a app) searchPatients(w http.ResponseWriter, r *http.Request) {
	var input struct{ Query string }
	if !decode(w, r, &input) {
		return
	}
	query := normalizeName(input.Query)
	switch {
	case demoCode.MatchString(query):
		a.listPatients(w, r, query, "", "")
	case phoneNumber.MatchString(normalizePhone(query)):
		if !a.staffAccess {
			problem(w, 403, "Sign in to search by phone.")
			return
		}
		a.listPatients(w, r, "", "", normalizePhone(query))
	case len([]rune(query)) >= 2 && len(query) <= 120:
		a.listPatients(w, r, "", query, "")
	default:
		problem(w, 400, "Enter at least two letters, a four-digit chart code, or a full phone number.")
	}
}

func (a app) listPatients(w http.ResponseWriter, r *http.Request, code, name, phone string) {
	rows, err := a.db.Query(r.Context(), `SELECT p.id, p.alias, d.id::text, p.full_name
 FROM patients p CROSS JOIN demo_instance d
 WHERE ($1 = '' OR p.alias = 'Demo Patient ' || $1)
   AND ($2 = '' OR strpos(lower(p.full_name), lower($2)) > 0)
   AND ($3 = '' OR EXISTS (
       SELECT 1 FROM patient_contacts c
       WHERE c.patient_id = p.id AND c.instance_id = d.id AND c.kind = 'phone'
         AND c.value IN ($3, '+' || ltrim($3, '+'), ltrim($3, '+'))
         AND NOT EXISTS (SELECT 1 FROM patient_contact_events e WHERE e.contact_id = c.id)
   ))
 ORDER BY p.id DESC LIMIT 100`, code, name, phone)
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
		ReviewToken     string
		ReviewAfter     int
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
		var payload []byte
		if input.ReviewToken == "" && input.ReviewAfter == 0 {
			// Preserve hashes of requests committed before paged review existed.
			payload, _ = json.Marshal(struct {
				Code                       string
				Name, BirthDate            *string
				ConfirmDistinct, Temporary bool
			}{input.Code, name, born, input.ConfirmDistinct, input.Temporary})
		} else {
			payload, _ = json.Marshal(struct {
				Code                       string
				Name, BirthDate            *string
				ConfirmDistinct, Temporary bool
				ReviewToken                string
				ReviewAfter                int
			}{input.Code, name, born, input.ConfirmDistinct, input.Temporary, input.ReviewToken, input.ReviewAfter})
		}
		sum := sha256.Sum256(payload)
		digest = hex.EncodeToString(sum[:])
		var savedHash string
		err = tx.QueryRow(r.Context(), `SELECT q.payload_hash,p.id,p.alias,q.instance_id::text,p.full_name FROM patient_registration_requests q JOIN patients p ON p.id=q.patient_id WHERE q.instance_id=$1::text::uuid AND q.staff_id=$2::text::uuid AND q.request_key=$3`, principal.instanceID, principal.StaffID, key).Scan(&savedHash, &p.ID, &p.Alias, &p.Instance, &p.FullName)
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
		// Hash the complete ordered set while keeping only one page in memory.
		// A changed set restarts review and cannot be confirmed from a stale page.
		rows, qerr := tx.Query(r.Context(), `SELECT id, alias, full_name, to_char(birth_date,'YYYY-MM-DD') FROM patients
 WHERE lower(regexp_replace(btrim(full_name),'\s+',' ','g')) = lower($1)
    OR ($2::date IS NOT NULL AND birth_date = $2::date AND full_name IS NOT NULL
        AND split_part(lower(btrim(full_name)),' ',1) = split_part(lower($1),' ',1))
 ORDER BY id`, *name, born)
		if qerr != nil {
			databaseError(w, qerr)
			return
		}
		type candidate struct {
			ID        int     `json:"id"`
			Alias     string  `json:"alias"`
			FullName  *string `json:"fullName"`
			BirthDate *string `json:"birthDate"`
		}
		first, page := []candidate{}, []candidate{}
		hash := sha256.New()
		query, _ := json.Marshal(struct{ Name, Birth *string }{name, born})
		hash.Write(query)
		hash.Write([]byte{'\n'})
		last, count := 0, 0
		var firstPrefix, pagePrefix, cursorPrefix []byte
		for rows.Next() {
			var item candidate
			var full, birth *string
			if qerr = rows.Scan(&item.ID, &item.Alias, &full, &birth); qerr != nil {
				break
			}
			item.FullName, item.BirthDate = full, birth
			data, _ := json.Marshal(struct {
				ID          int
				Alias       string
				Full, Birth *string
			}{item.ID, item.Alias, full, birth})
			hash.Write(data)
			hash.Write([]byte{'\n'})
			if len(first) < 11 {
				first = append(first, item)
				if len(first) <= 10 {
					firstPrefix = hash.Sum(nil)
				}
			}
			if item.ID == input.ReviewAfter {
				cursorPrefix = hash.Sum(nil)
			}
			if item.ID > input.ReviewAfter && len(page) < 11 {
				page = append(page, item)
				if len(page) <= 10 {
					pagePrefix = hash.Sum(nil)
				}
			}
			last = item.ID
			count++
		}
		if qerr == nil {
			qerr = rows.Err()
		}
		rows.Close()
		if qerr != nil {
			databaseError(w, qerr)
			return
		}
		// Bind the cursor to both the whole set and the prefix returned so far.
		// A token from the first page cannot confirm a later cursor.
		tokenFor := func(prefix []byte) string {
			if prefix == nil {
				return ""
			}
			sum := sha256.Sum256(append(hash.Sum(nil), prefix...))
			return hex.EncodeToString(sum[:])
		}
		validCursor := input.ReviewAfter > 0 && cursorPrefix != nil && input.ReviewToken == tokenFor(cursorPrefix)
		if count > 0 && !(input.ConfirmDistinct && validCursor && input.ReviewAfter == last) {
			restarted := input.ReviewAfter < 0 || (input.ReviewAfter > 0 && !validCursor)
			if input.ReviewAfter == 0 || restarted {
				page = first
				pagePrefix = firstPrefix
			}
			more := len(page) > 10
			if more {
				page = page[:10]
			}
			respond(w, 409, struct {
				Error       string      `json:"error"`
				Candidates  []candidate `json:"candidates"`
				MoreMatches bool        `json:"moreMatches"`
				ReviewToken string      `json:"reviewToken"`
				Restarted   bool        `json:"restarted"`
			}{"Possible existing patient. Review the listed records before registering separately.", page, more, tokenFor(pagePrefix), restarted})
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
	p.FullName = name
	respond(w, 201, p)
}

// normalizeName trims and collapses internal whitespace for comparison and storage.
func normalizeName(name string) string { return strings.Join(strings.Fields(name), " ") }
