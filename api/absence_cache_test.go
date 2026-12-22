package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestAbsenceWorklistErrorsAreNotCached(t *testing.T) {
	a := app{zone: time.UTC}
	for name, handler := range map[string]http.HandlerFunc{
		"absences":              a.providerAbsences,
		"affected appointments": a.affectedAppointments,
	} {
		t.Run(name, func(t *testing.T) {
			w := httptest.NewRecorder()
			handler(w, httptest.NewRequest(http.MethodGet, "/?date=invalid", nil))
			if w.Code != http.StatusBadRequest || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("status = %d, Cache-Control = %q", w.Code, w.Header().Get("Cache-Control"))
			}
		})
	}
}
