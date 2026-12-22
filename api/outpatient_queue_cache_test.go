package main

import (
	"net/http/httptest"
	"testing"
	"time"
)

// Even rejected requests must not leave a cacheable queue response behind.
func TestOutpatientQueueResponsesAreNotCached(t *testing.T) {
	a := app{zone: time.UTC}
	for name, handler := range map[string]func(*httptest.ResponseRecorder){
		"public": func(w *httptest.ResponseRecorder) {
			a.publicOutpatientQueue(w, httptest.NewRequest("GET", "/api/public-queue?department=invalid", nil))
		},
		"staff": func(w *httptest.ResponseRecorder) {
			a.outpatientQueue(w, httptest.NewRequest("GET", "/api/outpatient-queue?department=invalid", nil))
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := httptest.NewRecorder()
			handler(w)
			if w.Code != 400 || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("status = %d, Cache-Control = %q", w.Code, w.Header().Get("Cache-Control"))
			}
			if name == "public" && w.Header().Get("X-Robots-Tag") != "noindex, nofollow" {
				t.Fatalf("public queue X-Robots-Tag = %q", w.Header().Get("X-Robots-Tag"))
			}
		})
	}
}
