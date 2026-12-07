package main

import (
	"net/http"
	"regexp"

	"github.com/jackc/pgx/v5"
)

var demoCode = regexp.MustCompile(`^[0-9]{4}$`)

type patient struct {
	ID    int    `json:"id"`
	Alias string `json:"alias"`
}

func (a app) patients(w http.ResponseWriter, r *http.Request) {
	code := r.URL.Query().Get("code")
	if code != "" && !demoCode.MatchString(code) {
		problem(w, 400, "Enter a four digit patient code.")
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT id, alias FROM patients
		WHERE $1 = '' OR alias = 'Demo Patient ' || $1 ORDER BY id DESC LIMIT 100`, code)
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
	err := a.db.QueryRow(r.Context(), "INSERT INTO patients (alias) VALUES ($1) RETURNING id", p.Alias).Scan(&p.ID)
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 201, p)
}
