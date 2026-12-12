package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDemoBrowserBoundary(t *testing.T) {
	for _, tc := range []struct {
		name, host, origin, site string
		want                     int
	}{
		{"same origin", "127.0.0.1:8080", "http://127.0.0.1:8080", "same-origin", 204},
		{"local client", "localhost:8080", "", "", 204},
		{"IPv6", "[::1]:8080", "http://[::1]:8080", "same-origin", 204},
		{"rebound host", "attacker.example:8080", "", "same-origin", 403},
		{"foreign origin", "127.0.0.1:8080", "https://attacker.example", "", 403},
		{"opaque origin", "localhost:8080", "null", "", 403},
		{"foreign port", "localhost:8080", "http://localhost:9090", "", 403},
		{"cross site", "localhost:8080", "", "cross-site", 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			handler := demoBoundary(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true; w.WriteHeader(204) }))
			req := httptest.NewRequest("POST", "http://"+tc.host+"/api/patients", nil)
			req.Header.Set("Origin", tc.origin)
			req.Header.Set("Sec-Fetch-Site", tc.site)
			result := httptest.NewRecorder()
			handler.ServeHTTP(result, req)
			if result.Code != tc.want || called != (tc.want == 204) {
				t.Fatalf("status=%d reached handler=%v", result.Code, called)
			}
			if result.Header().Get("X-Content-Type-Options") != "nosniff" {
				t.Fatal("missing browser content protection")
			}
		})
	}
}

func TestPublicHostsAreOptInAndHTTPSOriginMatches(t *testing.T) {
	old := publicHosts
	defer func() { publicHosts = old }()
	call := func(host, origin string) int {
		req := httptest.NewRequest("POST", "/", nil)
		req.Host = host
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		rec := httptest.NewRecorder()
		demoBoundary(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })).ServeHTTP(rec, req)
		return rec.Code
	}
	publicHosts = loadPublicHosts("")
	if call("demo.example.com", "") != 403 {
		t.Fatal("public host must be rejected unless configured")
	}
	publicHosts = loadPublicHosts("Demo.Example.com")
	if call("demo.example.com", "https://demo.example.com") != 204 || call("demo.example.com", "https://evil.example.com") != 403 || call("other.example.com", "") != 403 {
		t.Fatal("configured public host must work and others must not")
	}
	if call("127.0.0.1:8080", "https://127.0.0.1:8080") != 403 {
		t.Fatal("https origin is allowed only for configured public hosts")
	}
}
