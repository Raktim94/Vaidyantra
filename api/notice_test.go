package main

import (
	"context"
	"encoding/json"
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
	// Contact follow-up contains patient identity and must remain staff-only.
	request("GET", queue, "", "", "", 401)
	request("GET", "/api/appointments/notice-retries?date=invalid", "", reception, "", 400)
	request("POST", path, `{"outcome":"retry","expectedId":-1}`, reception, "negative-version", 400)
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
	var prior noticeAttempt
	if err := json.Unmarshal([]byte(saved), &prior); err != nil {
		t.Fatal(err)
	}
	newer := request("POST", path, `{"outcome":"retry"}`, reception, "second", 201)
	var current noticeAttempt
	if err := json.Unmarshal([]byte(newer), &current); err != nil {
		t.Fatal(err)
	}
	request("POST", path, fmt.Sprintf(`{"outcome":"contacted","expectedId":%d}`, prior.ID), reception, "stale-notice", 409)
	guarded := fmt.Sprintf(`{"outcome":"retry","expectedId":%d}`, current.ID)
	receipt := request("POST", path, guarded, reception, "guarded-notice", 201)
	var retried noticeAttempt
	if err := json.Unmarshal([]byte(receipt), &retried); err != nil || retried.ID == current.ID || retried.Outcome != "retry" {
		t.Fatalf("another failed attempt must create a new retry: %s (%v)", receipt, err)
	}
	if pending = request("GET", queue, "", reception, "", 200); !strings.Contains(pending, fmt.Sprintf(`"id":%d`, retried.ID)) {
		t.Fatalf("latest failed attempt is not actionable: %s", pending)
	}
	request("POST", path, `{"outcome":"retry"}`, reception, "later-notice", 201)
	if replay := request("POST", path, guarded, reception, "guarded-notice", 200); replay != receipt {
		t.Fatal("guarded notice replay changed")
	}
	request("POST", path, fmt.Sprintf(`{"outcome":"retry","expectedId":%d}`, prior.ID), reception, "guarded-notice", 409)
	if pending = request("GET", queue, "", reception, "", 200); !strings.Contains(pending, `"retry"`) {
		t.Fatalf("failed attempt missing: %s", pending)
	}
	request("POST", path, `{"outcome":"contacted"}`, reception, "third", 201)
	if pending = request("GET", queue, "", reception, "", 200); strings.TrimSpace(pending) != "[]" {
		t.Fatalf("contacted appointment still needs follow-up: %s", pending)
	}
	// Identical concurrent retries return the same committed receipt rather
	// than reporting a conflict or recording two contact attempts.
	type result struct {
		code int
		body string
	}
	start := make(chan struct{})
	results := make(chan result, 2)
	for i := 0; i < 2; i++ {
		go func() {
			<-start
			r := httptest.NewRequest("POST", path, strings.NewReader(`{"outcome":"retry"}`)).WithContext(ctx)
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Idempotency-Key", "concurrent-notice")
			r.Header.Set("Demo-Instance", instance)
			r.Header.Set("X-CSRF-Token", csrfToken(reception))
			r.AddCookie(staffSessionCookie(reception))
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			results <- result{w.Code, w.Body.String()}
		}()
	}
	close(start)
	a, b := <-results, <-results
	if !((a.code == 201 && b.code == 200) || (a.code == 200 && b.code == 201)) || a.body != b.body {
		t.Fatalf("concurrent notice retry: %+v, %+v", a, b)
	}
}
