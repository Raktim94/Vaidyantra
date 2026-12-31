package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHardeningHeaders(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	for name, wrap := range map[string]func(http.Handler) http.Handler{"open": openBoundary, "demo": demoBoundary} {
		req := httptest.NewRequest("GET", "http://localhost/", nil)
		rec := httptest.NewRecorder()
		wrap(ok).ServeHTTP(rec, req)
		h := rec.Header()
		for _, k := range []string{"Permissions-Policy", "Cross-Origin-Opener-Policy", "Cross-Origin-Resource-Policy", "X-Frame-Options", "Content-Security-Policy"} {
			if h.Get(k) == "" {
				t.Errorf("%s: missing %s", name, k)
			}
		}
		if h.Get("Strict-Transport-Security") != "" {
			t.Errorf("%s: HSTS sent over plain HTTP", name)
		}
		req = httptest.NewRequest("GET", "http://localhost/", nil)
		req.Header.Set("X-Forwarded-Proto", "https")
		rec = httptest.NewRecorder()
		wrap(ok).ServeHTTP(rec, req)
		if rec.Header().Get("Strict-Transport-Security") == "" {
			t.Errorf("%s: HSTS missing behind https proxy", name)
		}
	}
}
