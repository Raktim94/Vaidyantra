package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

type failingEvidenceReader struct{}

func (failingEvidenceReader) Read([]byte) (int, error) { return 0, errors.New("read failed") }

func TestTaskEvidenceReadFailure(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/api/tasks/1/evidence", failingEvidenceReader{})
	r.SetPathValue("id", "1")
	r.Header.Set("Idempotency-Key", "evidence-read-failure")
	r.Header.Set("Demo-Instance", "synthetic")
	r.Header.Set("X-Attachment-Title", "Proof")
	w := httptest.NewRecorder()
	(app{}).addTaskEvidence(w, r)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("read failure returned %d, want %d", w.Code, http.StatusBadRequest)
	}
}
