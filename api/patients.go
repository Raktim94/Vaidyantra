package main

import (
	"net/http"
	"regexp"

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
	var input struct{ Code string }
	if !decode(w, r, &input) {
		return
	}
	if !demoCode.MatchString(input.Code) {
		problem(w, 400, "Enter a four digit patient code.")
		return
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
	err = tx.QueryRow(r.Context(), `WITH registered AS (
		INSERT INTO patients (alias) VALUES ($1) RETURNING id, alias
	) SELECT p.id, p.alias, d.id::text FROM registered p CROSS JOIN demo_instance d`, p.Alias).Scan(&p.ID, &p.Alias, &p.Instance)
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
