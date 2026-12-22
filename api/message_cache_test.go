package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMessageDraftResponsesAreNotCachedOnValidationErrors(t *testing.T) {
	tests := []struct {
		name    string
		method  string
		body    string
		handler func(app, http.ResponseWriter, *http.Request)
	}{
		{"list", http.MethodGet, "", app.messageDrafts},
		{"create", http.MethodPost, "{}", app.createMessageDraft},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(tt.method, "/api/appointments/invalid/messages", strings.NewReader(tt.body))
			r.SetPathValue("id", "invalid")
			tt.handler(app{}, w, r)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", w.Code)
			}
			if got := w.Header().Get("Cache-Control"); got != "no-store" {
				t.Fatalf("Cache-Control = %q, want no-store", got)
			}
		})
	}
}
