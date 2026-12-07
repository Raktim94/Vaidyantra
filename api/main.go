package main

import (
	"context"
	_ "embed"
	"log"
	"net/http"
	"os"
	"time"
	_ "time/tzdata"

	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed schema.sql
var schema string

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
	srv := &http.Server{Addr: "127.0.0.1:8080", Handler: demoBoundary(mux), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second}
	log.Print("Front desk demo listening on http://127.0.0.1:8080")
	log.Fatal(srv.ListenAndServe())
}

func (a app) routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/demo-instance", a.demoInstance)
	mux.HandleFunc("GET /api/patients", a.patients)
	mux.HandleFunc("POST /api/patients", a.register)
	mux.HandleFunc("GET /api/appointments", a.queue)
	mux.HandleFunc("GET /api/availability", a.availability)
	mux.HandleFunc("GET /api/appointments/{id}/events", a.history)
	mux.HandleFunc("POST /api/appointments", a.book)
	mux.HandleFunc("PATCH /api/appointments/{id}", a.transition)
	return mux
}
