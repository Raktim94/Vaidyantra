package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRegisterRejectsNonDemoRequests(t *testing.T) {
	mux := (app{}).routes()
	for _, tc := range []struct {
		body, mediaType string
		want            int
	}{
		{`{"code":"12345"}`, "application/json", 400},
		{`{"code":"12345"}`, "application/json; charset=utf-8", 400},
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
