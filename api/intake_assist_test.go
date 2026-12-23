package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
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
	if err != nil || out.Source != "ai" || out.Service != "general" || out.Urgency != "expedited" || len(out.Questions) != 3 {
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

func TestSigV4MatchesIndependentImplementation(t *testing.T) {
	// Cross-checked against an independent Python implementation of SigV4. This is
	// NOT yet validated against AWS itself: confirm with one live Bedrock call.
	req, _ := http.NewRequest("GET", "https://example.amazonaws.com/", nil)
	now := time.Date(2015, 8, 30, 12, 36, 0, 0, time.UTC)
	signV4(req, nil, awsCredentials{Key: "AKIDEXAMPLE", Secret: "wJalrXUtnFEXAMPLEKEY"}, "us-east-1", "service", now, "/")
	want := "AWS4-HMAC-SHA256 Credential=AKIDEXAMPLE/20150830/us-east-1/service/aws4_request, SignedHeaders=host;x-amz-date, Signature=0509ea18de1fd5465933f2e496738cba4fffb0c50659afc1d9c90a131d76a41f"
	if got := req.Header.Get("Authorization"); got != want {
		t.Fatalf("signature mismatch\n got %s\nwant %s", got, want)
	}
}

func TestBedrockConverseWithBearerToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer bk-test" || !strings.HasSuffix(r.URL.EscapedPath(), "/converse") {
			w.WriteHeader(403)
			return
		}
		_, _ = w.Write([]byte(`{"output":{"message":{"content":[{"text":"{\"service\":\"general\",\"urgency\":\"routine\",\"redFlags\":[],\"summary\":\"Cough\",\"questions\":[]}"}]}}}`))
	}))
	defer server.Close()
	old := bedrockHost
	bedrockHost = func(string) string { return server.URL }
	defer func() { bedrockHost = old }()
	t.Setenv("FRONT_DESK_BEDROCK_MODEL", "test.model-v1:0")
	t.Setenv("AWS_BEARER_TOKEN_BEDROCK", "bk-test")
	out, err := callModel(t.Context(), "cough", "en")
	if err != nil || out.Source != "ai" || out.Model != "test.model-v1:0" || out.Urgency != "routine" {
		t.Fatalf("unexpected %+v err %v", out, err)
	}
}

func TestModelBudgetFallsBackToRules(t *testing.T) {
	t.Setenv("FRONT_DESK_AI_PER_MINUTE", "1")
	b := &modelBudget{}
	now := time.Now()
	if !b.allow(now) || b.allow(now) || !b.allow(now.Add(61*time.Second)) {
		t.Fatal("budget did not cap and reset")
	}
}

// Everyday wording that reception types must not be rated routine.
func TestPlainWordingRaisesEmergency(t *testing.T) {
	for _, text := range []string{
		"baby is not breathing", "patient stopped breathing", "difficulty in breathing", "choking on food",
		"wants to kill himself", "says she wants to end her life", "thinking of ending my life",
		"bleeding heavily from the head", "heart attack", "chest is paining", "pain in chest", "lost consciousness",
		"snake bite on the leg", "throat swelling after bee sting", "hit by a car, head injury",
		"took many sleeping pills", "pregnant, water broke",
		"isn't breathing", "breathing is difficult", "she is not responding", "having fits", "his lips are blue",
		"chest hurts badly", "crushing chest ache", "coughing up blood", "cut wrist", "sudden loss of vision",
		"drank kerosene", "electric shock", "not responding at all", "he is not responding, please help", "drowned in pond", "fell from roof", "severe allergic reaction, face swollen",
	} {
		if got := ruleSuggestion(text, "en"); got.Urgency != "emergency" {
			t.Errorf("%q: urgency %s, want emergency", text, got.Urgency)
		}
	}
	for _, text := range []string{"cough for two days", "bad breath", "review of blood report",
		"fever not responding to paracetamol", "not responding to the cough medicine", "new brace fits well"} {
		if got := ruleSuggestion(text, "en"); got.Urgency != "routine" {
			t.Errorf("%q: urgency %s, want routine", text, got.Urgency)
		}
	}
}
