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
