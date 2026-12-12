package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRulesRaiseUrgencyForRedFlags(t *testing.T) {
	s := ruleSuggestion("sudden chest pain and short of breath", "en")
	if s.Urgency != "emergency" || len(s.RedFlags) != 2 {
		t.Fatalf("expected emergency with two flags, got %+v", s)
	}
	if got := ruleSuggestion("repeat dressing change review", "en"); got.Service != "follow-up" || got.Urgency != "routine" {
		t.Fatalf("expected routine follow-up, got %+v", got)
	}
	if got := ruleSuggestion("mild cough for two days", "en"); got.Urgency != "routine" || len(got.RedFlags) != 0 {
		t.Fatalf("expected routine, got %+v", got)
	}
}

func TestModelCannotLowerRuleUrgency(t *testing.T) {
	model := intakeSuggestion{Service: "follow-up", Urgency: "routine", Summary: "x"}
	merged := mergeSuggestion(model, ruleSuggestion("patient collapsed", "en"))
	if merged.Urgency != "emergency" || merged.Service != "general" || len(merged.RedFlags) == 0 {
		t.Fatalf("model lowered urgency: %+v", merged)
	}
}

func TestCallModelParsesAndValidates(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "test-key" {
			w.WriteHeader(401)
			return
		}
		_, _ = w.Write([]byte(`{"content":[{"text":"Sure: {\"service\":\"bogus\",\"urgency\":\"expedited\",\"redFlags\":[\"a\"],\"summary\":\"Cough\",\"questions\":[\"q1\",\"q2\",\"q3\",\"q4\"]}"}]}`))
	}))
	defer server.Close()
	old := aiEndpoint
	aiEndpoint = server.URL
	defer func() { aiEndpoint = old }()
	t.Setenv("ANTHROPIC_API_KEY", "test-key")
	out, err := callModel(t.Context(), "cough", "en")
	if err != nil || out.Source != "claude" || out.Service != "general" || out.Urgency != "expedited" || len(out.Questions) != 3 {
		t.Fatalf("unexpected result %+v err %v", out, err)
	}
	t.Setenv("ANTHROPIC_API_KEY", "")
	if _, err := callModel(t.Context(), "cough", "en"); err == nil {
		t.Fatal("expected fallback without key")
	}
}

func TestIntakeAssistEndpointFallsBackToRules(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "")
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/api/ai/intake-assist", strings.NewReader(`{"complaint":"severe chest pain"}`))
	req.Header.Set("Content-Type", "application/json")
	app{}.intakeAssist(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"urgency":"emergency"`) || !strings.Contains(rec.Body.String(), `"source":"rules"`) {
		t.Fatalf("unexpected response %d %s", rec.Code, rec.Body)
	}
	bad := httptest.NewRecorder()
	req = httptest.NewRequest("POST", "/api/ai/intake-assist", strings.NewReader(`{"complaint":"hi"}`))
	req.Header.Set("Content-Type", "application/json")
	app{}.intakeAssist(bad, req)
	if bad.Code != 400 {
		t.Fatalf("expected 400, got %d", bad.Code)
	}
}

func TestBengaliTextTriggersRedFlagsAndBengaliOutput(t *testing.T) {
	s := ruleSuggestion("হঠাৎ বুকে ব্যথা এবং শ্বাসকষ্ট", "bn")
	s.finish()
	if s.Urgency != "emergency" || len(s.RedFlags) != 2 || s.RedFlags[0] != "বুকে ব্যথা" || !strings.Contains(s.Notice, "জরুরি") {
		t.Fatalf("unexpected Bengali result %+v", s)
	}
	if got := ruleSuggestion("হালকা কাশি", "bn"); got.Urgency != "routine" {
		t.Fatalf("expected routine, got %+v", got)
	}
}
