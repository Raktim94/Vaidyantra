package main

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestBookingTime(t *testing.T) {
	zone, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		input string
		want  string
	}{
		{"2028-02-29T08:00", "2028-02-29T02:30:00Z"},
		{"2028-02-29T17:30", "2028-02-29T12:00:00Z"},
		{"2027-02-29T08:00", ""},
		{"2028-02-29T07:30", ""},
		{"2028-02-29T08:15", ""},
		{"2028-02-29T18:00", ""},
		{"2028-02-29T08:00Z", ""},
	} {
		t.Run(tc.input, func(t *testing.T) {
			value, err := bookingTime(tc.input, zone)
			if tc.want == "" {
				if err == nil {
					t.Fatal("accepted invalid time")
				}
				return
			}
			if err != nil || value.UTC().Format(time.RFC3339) != tc.want {
				t.Fatalf("got %v, %v; want %s", value, err, tc.want)
			}
		})
	}
}

func TestPreviousStatus(t *testing.T) {
	for target, want := range map[string]string{
		"checked_in": "scheduled",
		"cancelled":  "scheduled",
		"handed_off": "checked_in",
		"scheduled":  "",
		"discharged": "",
	} {
		if got := previousStatus(target); got != want {
			t.Errorf("previousStatus(%q) = %q; want %q", target, got, want)
		}
	}
}

func TestRegisterRejectsNonDemoRequests(t *testing.T) {
	mux := (app{}).routes()
	for _, tc := range []struct {
		body, mediaType string
		want            int
	}{
		{`{"code":"12345"}`, "application/json", 400},
		{`{"code":"1234","name":"Sample"}`, "application/json", 400},
		{`{"code":"1234"}{}`, "application/json", 400},
		{`{"code":"1234"}`, "text/plain", 415},
		{`{"code":"` + strings.Repeat("1", 5000) + `"}`, "application/json", 400},
	} {
		request := httptest.NewRequest("POST", "/api/patients", strings.NewReader(tc.body))
		request.Header.Set("Content-Type", tc.mediaType)
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		if response.Code != tc.want {
			t.Errorf("got %d; want %d", response.Code, tc.want)
		}
	}
}
