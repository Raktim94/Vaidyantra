package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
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

// Payment is not part of the policy decision, even when supplied alongside a
// valid priority. Reject it before any database operation can take place.
func TestOutpatientAdmissionRejectsPaymentPriority(t *testing.T) {
	for _, priority := range []string{"routine", "expedited"} {
		t.Run(priority, func(t *testing.T) {
			body := `{"policyVersion":1,"entryKind":"walk_in","priority":"` + priority + `","reason":"Synthetic decision","payment":999}`
			r := httptest.NewRequest(http.MethodPost, "/api/appointments/1/outpatient-queue", strings.NewReader(body))
			r.SetPathValue("id", "1")
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Idempotency-Key", "payment-test")
			r.Header.Set("Demo-Instance", "synthetic")
			w := httptest.NewRecorder()
			(app{}).admitOutpatient(w, r)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("payment with %s priority: got status %d, want 400", priority, w.Code)
			}
		})
	}
}
