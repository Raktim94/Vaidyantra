package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestPendingNoticesErrorIsNotCached(t *testing.T) {
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/api/notices?date=invalid", nil)
	(app{zone: time.UTC}).pendingNotices(w, r)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusBadRequest)
	}
	if got := w.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
}
