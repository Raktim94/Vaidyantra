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

func TestReconciliationReasonByteLimit(t *testing.T) {
	for _, tc := range []struct {
		name, reason string
		valid        bool
	}{
		{"empty", "", false},
		{"one byte", "x", true},
		{"500 ASCII bytes", strings.Repeat("x", 500), true},
		{"501 ASCII bytes", strings.Repeat("x", 501), false},
		{"500 UTF-8 bytes", strings.Repeat("é", 250), true},
		{"502 UTF-8 bytes", strings.Repeat("é", 251), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := validReconciliationReason(tc.reason); got != tc.valid {
				t.Fatalf("validReconciliationReason: got %v, want %v", got, tc.valid)
			}
		})
	}
}

// Invalid or unreviewed requests must be rejected before any database work.
func TestReconciliationRequiresReviewAndValidInput(t *testing.T) {
	for _, tc := range []struct {
		name, source, body, key, instance string
	}{
		{"same chart", "1", `{"targetPatientId":1,"identityReviewed":true,"reason":"reviewed"}`, "key-1", "instance"},
		{"missing review", "1", `{"targetPatientId":2,"reason":"reviewed"}`, "key-1", "instance"},
		{"empty reason", "1", `{"targetPatientId":2,"identityReviewed":true,"reason":"  "}`, "key-1", "instance"},
		{"invalid source", "0", `{"targetPatientId":2,"identityReviewed":true,"reason":"reviewed"}`, "key-1", "instance"},
		{"invalid target", "1", `{"targetPatientId":0,"identityReviewed":true,"reason":"reviewed"}`, "key-1", "instance"},
		{"missing instance", "1", `{"targetPatientId":2,"identityReviewed":true,"reason":"reviewed"}`, "key-1", ""},
		{"missing key", "1", `{"targetPatientId":2,"identityReviewed":true,"reason":"reviewed"}`, "", "instance"},
		{"malformed json", "1", `{"targetPatientId":`, "key-1", "instance"},
		{"wrong target type", "1", `{"targetPatientId":"2","identityReviewed":true,"reason":"reviewed"}`, "key-1", "instance"},
		{"explicitly unreviewed", "1", `{"targetPatientId":2,"identityReviewed":false,"reason":"reviewed"}`, "key-1", "instance"},
		{"overlong reason", "1", `{"targetPatientId":2,"identityReviewed":true,"reason":"` + strings.Repeat("x", 501) + `"}`, "key-1", "instance"},
		{"invalid request key", "1", `{"targetPatientId":2,"identityReviewed":true,"reason":"reviewed"}`, "invalid key with spaces", "instance"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
			r.SetPathValue("id", tc.source)
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Idempotency-Key", tc.key)
			r.Header.Set("Demo-Instance", tc.instance)
			w := httptest.NewRecorder()
			(app{}).reconcilePatient(w, r)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("got status %d, want 400: %s", w.Code, w.Body.String())
			}
		})
	}
}
