package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// A missing staff context must fail before either auditing or committing. A nil
// transaction makes an accidental database operation fail the test immediately.
func TestCommitWorkflowRejectsMissingStaffPrincipal(t *testing.T) {
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/api/test", nil)
	if commitWorkflow(w, r, nil, "test.write", 1) {
		t.Fatal("unattributed workflow write was committed")
	}
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("got status %d, want %d", w.Code, http.StatusUnauthorized)
	}
	if w.Header().Get("X-Request-ID") != "" {
		t.Fatal("rejected write returned an audit request ID")
	}
}
