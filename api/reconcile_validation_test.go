package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReconciliationPreviewRejectsInvalidCharts(t *testing.T) {
	for _, tc := range []struct{ source, target string }{
		{"0", "2"}, {"1", "0"}, {"1", "1"},
		{"invalid", "2"}, {"1", "invalid"}, {"-1", "2"},
		{"1", "-1"}, {"", "2"}, {"1", ""},
		{"2147483648", "2"}, {"1", "2147483648"},
	} {
		t.Run(tc.source+"_"+tc.target, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/?target="+tc.target, nil)
			r.SetPathValue("id", tc.source)
			w := httptest.NewRecorder()
			(app{}).reconciliationPreview(w, r)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("got status %d, want 400", w.Code)
			}
		})
	}
}

func TestReconciliationRejectsOutOfRangeTarget(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"targetPatientId":2147483648,"identityReviewed":true,"reason":"reviewed"}`))
	r.SetPathValue("id", "1")
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Idempotency-Key", "reconcile-test")
	r.Header.Set("Demo-Instance", "instance")
	w := httptest.NewRecorder()
	(app{}).reconcilePatient(w, r)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("got status %d, want 400", w.Code)
	}
}
