package main

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"

	"github.com/jackc/pgx/v5/pgconn"
)

func respond(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func problem(w http.ResponseWriter, status int, message string) {
	respond(w, status, map[string]string{"error": message})
}

func decode(w http.ResponseWriter, r *http.Request, into any) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		problem(w, 415, "Send an application/json request.")
		return false
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(into); err != nil || decoder.Decode(new(any)) != io.EOF {
		problem(w, 400, "Invalid request.")
		return false
	}
	return true
}

func databaseError(w http.ResponseWriter, err error) {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "VH001":
			problem(w, 409, "This hold expired or is unavailable. Refresh and select a time.")
			return
		case "VH002":
			problem(w, 409, "This temporary chart was reconciled into another patient. Use the current chart.")
			return
		case "23505":
			if pg.ConstraintName == "patients_alias_key" {
				problem(w, 409, "That chart code already exists. Search for it instead.")
				return
			}
			problem(w, 409, "That patient code or appointment slot is already in use.")
			return
		case "23503":
			problem(w, 404, "Patient not found.")
			return
		}
		log.Printf("Database operation failed (SQLSTATE %s)", pg.Code)
	} else {
		log.Printf("Database operation failed: %T", err)
	}
	problem(w, 500, "Could not save or load records.")
}
