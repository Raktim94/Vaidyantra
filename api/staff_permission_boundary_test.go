package main

import "testing"

// The receptionist role must not gain clinical or administrative authority
// merely because it can make reception bookings.
func TestReceptionistWriteAndPasswordChangeBoundary(t *testing.T) {
	p := staffPrincipal{Role: "receptionist"}
	for _, tc := range []struct {
		permission permission
		want       bool
	}{
		{receptionWrite, true}, {clinicalRead, false}, {clinicalWrite, false},
		{labOrder, false}, {labResult, false}, {staffManage, false},
		{permission("finance.write"), false},
	} {
		if got := p.mayUsePermission(tc.permission); got != tc.want {
			t.Errorf("permission %q: got %v, want %v", tc.permission, got, tc.want)
		}
	}
	p.MustChangePassword = true
	if p.mayUsePermission(receptionWrite) {
		t.Error("password change required: reception write allowed")
	}
	if !p.mayUsePermission(staffSelf) {
		t.Error("password change required: self service denied")
	}
}
