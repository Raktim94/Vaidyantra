package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"time"
	_ "time/tzdata"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed schema.sql
var schema string
var demoCode = regexp.MustCompile(`^[0-9]{4}$`)

type patient struct {
	ID    int    `json:"id"`
	Alias string `json:"alias"`
}

type appointment struct {
	ID       int       `json:"id"`
	Alias    string    `json:"alias"`
	Service  string    `json:"service"`
	StartsAt time.Time `json:"startsAt"`
	Status   string    `json:"status"`
}

type app struct {
	db   *pgxpool.Pool
	zone *time.Location
}

func main() {
	if os.Getenv("FRONT_DESK_DEMO") != "1" || os.Getenv("DATABASE_URL") == "" {
		log.Fatal("Set FRONT_DESK_DEMO=1 and DATABASE_URL for the synthetic demo database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(ctx, schema); err != nil {
		log.Fatal(err)
	}
	zone, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		log.Fatal(err)
	}
	a := app{db: db, zone: zone}
	mux := a.routes()
	if root := os.Getenv("FRONT_DESK_WEB_DIR"); root != "" {
		mux.Handle("/", http.FileServer(http.Dir(root)))
	}
	srv := &http.Server{Addr: "127.0.0.1:8080", Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second}
	log.Print("Front desk demo listening on http://127.0.0.1:8080")
	log.Fatal(srv.ListenAndServe())
}

func (a app) routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/patients", a.patients)
	mux.HandleFunc("POST /api/patients", a.register)
	mux.HandleFunc("GET /api/appointments", a.queue)
	mux.HandleFunc("POST /api/appointments", a.book)
	mux.HandleFunc("PATCH /api/appointments/{id}", a.transition)
	return mux
}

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
	if r.Header.Get("Content-Type") != "application/json" {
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
		case "23505":
			problem(w, 409, "That patient code or appointment slot is already in use.")
			return
		case "23503":
			problem(w, 404, "Patient not found.")
			return
		}
	}
	log.Printf("Database operation failed: %T", err)
	problem(w, 500, "Could not save or load records.")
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

func (a app) queue(w http.ResponseWriter, r *http.Request) {
	day, err := time.ParseInLocation(time.DateOnly, r.URL.Query().Get("date"), a.zone)
	if err != nil {
		problem(w, 400, "Select a valid appointment date.")
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT a.id, p.alias, a.service, a.starts_at, a.status
		FROM appointments a JOIN patients p ON p.id = a.patient_id
		WHERE a.starts_at >= $1 AND a.starts_at < $2 ORDER BY a.starts_at, a.id`, day, day.AddDate(0, 0, 1))
	if err != nil {
		databaseError(w, err)
		return
	}
	data, err := pgx.CollectRows(rows, pgx.RowToStructByPos[appointment])
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, append([]appointment{}, data...))
}

func bookingTime(value string, zone *time.Location) (time.Time, error) {
	start, err := time.ParseInLocation("2006-01-02T15:04", value, zone)
	if err != nil || start.Hour() < 8 || start.Hour() >= 18 || start.Minute()%30 != 0 {
		return time.Time{}, fmt.Errorf("select a 30-minute slot between 08:00 and 18:00")
	}
	return start, nil
}

func (a app) book(w http.ResponseWriter, r *http.Request) {
	var input struct {
		PatientID int
		Service   string
		LocalTime string
	}
	if !decode(w, r, &input) {
		return
	}
	if input.PatientID < 1 || (input.Service != "general" && input.Service != "follow-up") {
		problem(w, 400, "Select a patient and a service.")
		return
	}
	start, err := bookingTime(input.LocalTime, a.zone)
	if err != nil {
		problem(w, 400, err.Error())
		return
	}
	var id int
	err = a.db.QueryRow(r.Context(), `
		WITH booking AS (
			INSERT INTO appointments (patient_id, service, starts_at) VALUES ($1, $2, $3)
			RETURNING id, status
		)
		INSERT INTO appointment_events (appointment_id, status)
		SELECT id, status FROM booking RETURNING appointment_id`, input.PatientID, input.Service, start).Scan(&id)
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 201, map[string]int{"id": id})
}

func previousStatus(target string) string {
	switch target {
	case "checked_in", "cancelled":
		return "scheduled"
	case "handed_off":
		return "checked_in"
	default:
		return ""
	}
}

func (a app) transition(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 32)
	if err != nil || id < 1 {
		problem(w, 400, "Invalid appointment ID.")
		return
	}
	var input struct{ Status string }
	if !decode(w, r, &input) {
		return
	}
	previous := previousStatus(input.Status)
	if previous == "" {
		problem(w, 400, "Unknown appointment action.")
		return
	}
	tag, err := a.db.Exec(r.Context(), `
		WITH transition AS (
			UPDATE appointments SET status = $2 WHERE id = $1 AND status = $3
			RETURNING id, status
		)
		INSERT INTO appointment_events (appointment_id, status)
		SELECT id, status FROM transition`, id, input.Status, previous)
	if err != nil {
		databaseError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		problem(w, 409, "Appointment unavailable for this action. Refresh the queue.")
		return
	}
	respond(w, 200, map[string]string{"status": input.Status})
}
