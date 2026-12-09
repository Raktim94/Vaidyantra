package main

import (
	"context"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
)

func checkNoticeAttempts(t *testing.T, ctx context.Context, staff app, reception, admin, instance string, original int) {
	t.Helper()
	handler := staff.routes()
	request := func(method, path, body, token, key string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Idempotency-Key", key)
		r.Header.Set("Demo-Instance", instance)
		r.Header.Set("X-CSRF-Token", csrfToken(token))
		r.AddCookie(staffSessionCookie(token))
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, w.Code, want, w.Body)
		}
		return w.Body.String()
	}
	path := fmt.Sprintf("/api/appointments/%d/notice-attempts", original)
	const queue = "/api/appointments/notice-retries?date=2031-02-01"
	const assisted = `{"outcome":"assisted_contact"}`
	request("POST", path, assisted, admin, "first", 403)
	saved := request("POST", path, assisted, reception, "first", 201)
	if replay := request("POST", path, assisted, reception, "first", 200); replay != saved {
		t.Fatal("retry returned a different receipt")
	}
	request("POST", path, `{"outcome":"contacted"}`, reception, "first", 409)
	pending := request("GET", queue, "", reception, "", 200)
	if !strings.Contains(pending, `"assisted_contact"`) || !strings.Contains(pending, `"cancelled"`) {
		t.Fatalf("cancelled appointment still needs contact: %s", pending)
	}
	request("POST", path, `{"outcome":"retry"}`, reception, "second", 201)
	if pending = request("GET", queue, "", reception, "", 200); !strings.Contains(pending, `"retry"`) {
		t.Fatalf("failed attempt missing: %s", pending)
	}
	request("POST", path, `{"outcome":"contacted"}`, reception, "third", 201)
	if pending = request("GET", queue, "", reception, "", 200); strings.TrimSpace(pending) != "[]" {
		t.Fatalf("contacted appointment still needs follow-up: %s", pending)
	}
}
