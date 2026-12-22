package main

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSessionCookieRejectsAmbiguousAndMalformedCredentials(t *testing.T) {
	token := base64.RawURLEncoding.EncodeToString([]byte(strings.Repeat("x", 32)))
	for _, tc := range []struct {
		name    string
		cookies []*http.Cookie
		want    string
	}{
		{"secure", []*http.Cookie{{Name: staffCookie, Value: token}}, token},
		{"plain", []*http.Cookie{{Name: staffCookiePlain, Value: token}}, token},
		{"both cookie names", []*http.Cookie{{Name: staffCookie, Value: token}, {Name: staffCookiePlain, Value: token}}, ""},
		{"duplicate cookie", []*http.Cookie{{Name: staffCookie, Value: token}, {Name: staffCookie, Value: token}}, ""},
		{"short token", []*http.Cookie{{Name: staffCookie, Value: "eA"}}, ""},
		{"padded token", []*http.Cookie{{Name: staffCookie, Value: token + "="}}, ""},
		{"invalid alphabet", []*http.Cookie{{Name: staffCookie, Value: strings.Repeat("!", 43)}}, ""},
		{"oversized token", []*http.Cookie{{Name: staffCookie, Value: base64.RawURLEncoding.EncodeToString([]byte(strings.Repeat("x", 33)))}}, ""},
		{"empty alongside valid", []*http.Cookie{{Name: staffCookie, Value: token}, {Name: staffCookiePlain, Value: ""}}, ""},
		{"missing", nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			for _, cookie := range tc.cookies {
				r.AddCookie(cookie)
			}
			if got := requestSessionToken(r); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestExpireStaffCookiesClearsBothTransportVariants(t *testing.T) {
	w := httptest.NewRecorder()
	expireStaffCookies(w)
	cookies := w.Result().Cookies()
	if len(cookies) != 2 {
		t.Fatalf("got %d cookies, want 2", len(cookies))
	}
	for i, name := range []string{staffCookie, staffCookiePlain} {
		c := cookies[i]
		if c.Name != name || c.Value != "" || c.MaxAge >= 0 || c.Path != "/" || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
			t.Errorf("cookie %s was not expired safely: %+v", name, c)
		}
		if c.Secure != (name == staffCookie) {
			t.Errorf("cookie %s has unexpected Secure flag", name)
		}
	}
}
