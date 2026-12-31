package main

import (
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
)

// This is a loopback-only synthetic demo, not a staff authentication mechanism.
// publicHosts lists extra host names the synthetic demo may be served under,
// from FRONT_DESK_PUBLIC_HOSTS (comma separated). Empty keeps loopback-only.
// This widens only the host check: sign-in remains the unverified demo login,
// so a public deployment must hold synthetic data only.
var publicHosts = loadPublicHosts(os.Getenv("FRONT_DESK_PUBLIC_HOSTS"))

func loadPublicHosts(list string) map[string]*struct{} {
	hosts := map[string]*struct{}{}
	for _, name := range strings.Split(list, ",") {
		if name = strings.ToLower(strings.TrimSpace(name)); name != "" {
			hosts[name] = &struct{}{}
		}
	}
	return hosts
}

func allowedHost(host string) bool {
	host = strings.ToLower(host)
	return host == "localhost" || host == "127.0.0.1" || host == "::1" || publicHosts[host] != nil
}

// setHardeningHeaders sets the headers shared by both boundaries. HSTS is sent
// only when the request arrived over TLS (directly or through a proxy that says
// so), so a plain-HTTP facility install is not affected.
func setHardeningHeaders(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=(), interest-cohort=()")
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		h.Set("Strict-Transport-Security", "max-age=31536000")
	}
}

func demoBoundary(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		setHardeningHeaders(w, r)
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
		host := r.Host
		if value, _, err := net.SplitHostPort(host); err == nil {
			host = value
		}
		if !allowedHost(host) {
			problem(w, http.StatusForbidden, "Use the loopback demo address.")
			return
		}
		if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			problem(w, http.StatusForbidden, "Cross-site access is not allowed.")
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			parsed, err := url.Parse(origin)
			if err != nil || (parsed.Scheme != "http" && !(parsed.Scheme == "https" && publicHosts[strings.ToLower(host)] != nil)) || parsed.Host != r.Host || parsed.User != nil || parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
				problem(w, http.StatusForbidden, "Use the same origin as the demo.")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// openBoundary guards a real installation. It is reached by the facility's own
// network name or address, so it does not pin the host; it still refuses
// cross-site requests and any Origin that is not this server.
func openBoundary(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		setHardeningHeaders(w, r)
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
		if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			problem(w, http.StatusForbidden, "Cross-site access is not allowed.")
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			parsed, err := url.Parse(origin)
			if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host != r.Host || parsed.User != nil || parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
				problem(w, http.StatusForbidden, "Use the same origin as the application.")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
