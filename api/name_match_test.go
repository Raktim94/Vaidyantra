package main

import "testing"

func TestNameMatchRequiresReview(t *testing.T) {
	tests := []struct {
		a, b            string
		sameBirth, want bool
	}{
		{"Asha Rao", "ASHA  RAO", false, true},
		{"Asha Rao", "Asha Roy", true, true},
		{"Meera Das", "Mira Das", false, true},
		{"Asha Rao", "Ahsa Rao", false, true},
		{"Ahsa Rao", "Asha Rao", false, true},
		{"Asha Rao", "Asha Rxy", false, false},
		{"Mira Das", "Meera Das", false, true},
		{"Asha Rao", "Asha Ri", false, false},
		{"José Sen", "Jose Sen", false, true},
		{"Asha Rao", "Ravi Rao", false, false},
		{"", "Asha Rao", true, false},
		{"Al", "Bo", false, false},
	}
	for _, tt := range tests {
		if got := nameMatch(tt.a, tt.b, tt.sameBirth); got != tt.want {
			t.Errorf("nameMatch(%q, %q, %v) = %v", tt.a, tt.b, tt.sameBirth, got)
		}
	}
}

// Similarity is a review signal and is not transitive evidence of identity.
func TestReviewSimilarityDoesNotEstablishIdentity(t *testing.T) {
	if !nameMatch("Asha Rao", "Ahsa Rao", false) {
		t.Fatal("a transposition should prompt review")
	}
	if !nameMatch("Ahsa Rao", "Ahsa Rbo", false) {
		t.Fatal("a second spelling variant should prompt review")
	}
	if nameMatch("Asha Rao", "Ahsa Rbo", false) {
		t.Fatal("review matches must not be treated as a transitive identity link")
	}
}

func TestNameKeyPreservesNonLatinMarks(t *testing.T) {
	if nameKey("José") != nameKey("Jose") {
		t.Fatal("Latin accents should be ignored for review")
	}
	if nameKey("की") == nameKey("क") {
		t.Fatal("non-Latin vowel marks must not be discarded")
	}
	if nameKey("কি") == nameKey("ক") {
		t.Fatal("non-Latin combining vowel marks must not be discarded")
	}
	if nameKey("É क़") != nameKey("E क़") {
		t.Fatal("script handling must reset between words")
	}
}

func TestCrossScriptNamesAreReviewCandidates(t *testing.T) {
	pairs := [][2]string{{"মীরা দাস", "Mira Das"}, {"আশা রায়", "Asha Ray"}}
	for _, pair := range pairs {
		if !nameMatch(pair[0], pair[1], false) || !nameMatch(pair[1], pair[0], false) {
			t.Errorf("expected review candidate in either direction: %q, %q", pair[0], pair[1])
		}
	}
	// A small spelling difference in the Roman form is also a review signal.
	if !nameMatch(pairs[0][0], "Meera Das", false) || !nameMatch("Meera Das", pairs[0][0], false) {
		t.Fatal("expected cross-script spelling variants to prompt review in both directions")
	}
	if nameMatch("মীরা দাস", "Ravi Das", false) {
		t.Fatal("different names must not match solely by surname")
	}
	if bengaliRomanKey("মীরা 123") != "" {
		t.Fatal("unsupported characters must not be silently discarded")
	}
}

func TestBengaliNuktaReviewKeys(t *testing.T) {
	for _, tc := range []struct{ name, want string }{
		{"রায়", "ray"},
		{"রায়", "ray"},
		{"বড়", "bar"},
	} {
		if got := bengaliRomanKey(tc.name); got != tc.want {
			t.Errorf("bengaliRomanKey(%q) = %q, want %q", tc.name, got, tc.want)
		}
	}
}
