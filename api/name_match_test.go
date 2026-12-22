package main

import (
	"strings"
	"testing"
)

func TestValidPatientName(t *testing.T) {
	for _, tc := range []struct {
		name string
		want bool
	}{
		{"", false}, {"---", false}, {"\u0301", false},
		{"Asha Rao", true}, {"José", true}, {"123", true},
		{strings.Repeat("a", 120), true}, {strings.Repeat("a", 121), false},
	} {
		if got := validPatientName(tc.name); got != tc.want {
			t.Errorf("validPatientName(%q) = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestNameMatchRequiresReview(t *testing.T) {
	tests := []struct {
		a, b            string
		sameBirth, want bool
	}{
		{"Asha Rao", "ASHA  RAO", false, true},
		{"Asha Rao", "Asha Roy", true, true},
		{"Meera Das", "Mira Das", false, true},
		{"Mira Das", "Meera Das", false, true},
		{"Asha Rao", "Asha Ri", false, false},
		{"José Sen", "Jose Sen", false, true},
		{"Asha Rao", "Ravi Rao", false, false},
		{"", "Asha Rao", true, false},
		{"Al", "Bo", false, false},
		{"Amir", "A mir", false, true},
		{"Amir", "A mri", false, true},
		{"Amir", "A mrx", false, false},
	}
	for _, tt := range tests {
		if got := nameMatch(tt.a, tt.b, tt.sameBirth); got != tt.want {
			t.Errorf("nameMatch(%q, %q, %v) = %v", tt.a, tt.b, tt.sameBirth, got)
		}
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

func TestNameMatchRejectsNamesWithoutBaseCharacters(t *testing.T) {
	for _, name := range []string{"\u0301", "\u0301 \u0300", " -- "} {
		if nameMatch(name, name, true) {
			t.Errorf("marks or punctuation alone must not form a name: %q", name)
		}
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

func TestSameScriptPhoneticVariantsAreReviewCandidates(t *testing.T) {
	// Two distinct spellings can have the same limited review key even when
	// their native-script edit distance exceeds the matching threshold.
	for _, pair := range [][2]string{{"\u09b6\u09b6\u09c0", "\u09b7\u09b7\u09c0"}, {"\u09b7\u09b7\u09c0", "\u09b6\u09b6\u09c0"}} {
		if !nameMatch(pair[0], pair[1], false) {
			t.Errorf("expected %q and %q to prompt review", pair[0], pair[1])
		}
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

// A candidate is a review signal even when people share a name and birth date.
func TestIdentityReviewNameEdgeCases(t *testing.T) {
	cases := []struct {
		name, left, right string
		sameBirth, want   bool
	}{
		{"same name without birth date", "Asha Rao", "Asha Rao", false, true},
		{"twins with same birth date", "Asha Rao", "Asha Rao", true, true},
		{"missing left name", "", "Asha Rao", false, false},
		{"missing both names", "", "", true, false},
		{"whitespace name", "  ", "Asha Rao", true, false},
		{"spelling variant", "Meera Das", "Mira Das", false, true},
		{"unrelated family names", "Asha Rao", "Ravi Rao", true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, pair := range [][2]string{{tc.left, tc.right}, {tc.right, tc.left}} {
				if got := nameMatch(pair[0], pair[1], tc.sameBirth); got != tc.want {
					t.Errorf("nameMatch(%q, %q, %v) = %v, want %v", pair[0], pair[1], tc.sameBirth, got, tc.want)
				}
			}
		})
	}
}
