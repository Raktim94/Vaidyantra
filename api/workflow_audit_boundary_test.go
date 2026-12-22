package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Missing authentication is rejected before a transaction is opened. The
// zero-value app has no database, so a database access would fail this test.
func TestBeginWorkflowRejectsMissingStaffPrincipal(t *testing.T) {
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/api/test", nil)
	tx, ok := (app{staffAccess: true}).beginWorkflow(w, r, "", receptionWrite)
	if ok || tx != nil {
		t.Fatal("unauthenticated workflow was started")
	}
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("got status %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestWorkflowRejectsIncompleteAuditIdentity(t *testing.T) {
	complete := staffPrincipal{StaffID: "staff", FacilityID: "facility", instanceID: "instance", AssignmentID: "grant"}
	cases := map[string]staffPrincipal{
		"staff":          {FacilityID: "facility", instanceID: "instance", AssignmentID: "grant"},
		"facility":       {StaffID: "staff", instanceID: "instance", AssignmentID: "grant"},
		"instance":       {StaffID: "staff", FacilityID: "facility", AssignmentID: "grant"},
		"grant":          {StaffID: "staff", FacilityID: "facility", instanceID: "instance"},
		"blank staff":    {StaffID: " \t", FacilityID: "facility", instanceID: "instance", AssignmentID: "grant"},
		"blank facility": {StaffID: "staff", FacilityID: " ", instanceID: "instance", AssignmentID: "grant"},
		"blank instance": {StaffID: "staff", FacilityID: "facility", instanceID: " ", AssignmentID: "grant"},
		"blank grant":    {StaffID: "staff", FacilityID: "facility", instanceID: "instance", AssignmentID: " "},
	}
	if !complete.hasAuditIdentity() {
		t.Fatal("complete identity rejected")
	}
	for name, principal := range cases {
		t.Run(name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/api/test", nil)
			r = r.WithContext(context.WithValue(r.Context(), staffPrincipalKey{}, principal))
			w := httptest.NewRecorder()
			if (app{staffAccess: true}).commitWorkflow(w, r, nil, "test.write", 1) || w.Code != http.StatusUnauthorized {
				t.Fatalf("incomplete identity accepted: status %d", w.Code)
			}
		})
	}
}

// Direct transaction users must enforce the same attribution boundary as the
// workflow helper, before reading a session or applying a write.
func TestAuthorizeStaffWriteRejectsIncompleteAuditIdentity(t *testing.T) {
	cases := []staffPrincipal{
		{},
		{FacilityID: "facility", instanceID: "instance", AssignmentID: "grant"},
		{StaffID: "staff", instanceID: "instance", AssignmentID: "grant"},
		{StaffID: "staff", FacilityID: "facility", AssignmentID: "grant"},
		{StaffID: "staff", FacilityID: "facility", instanceID: "instance"},
	}
	for _, principal := range cases {
		r := httptest.NewRequest(http.MethodPost, "/api/test", nil)
		r = r.WithContext(context.WithValue(r.Context(), staffPrincipalKey{}, principal))
		w := httptest.NewRecorder()
		if (app{staffAccess: true}).authorizeStaffWrite(w, r, nil, receptionWrite) || w.Code != http.StatusUnauthorized {
			t.Fatalf("incomplete identity accepted: %+v, status %d", principal, w.Code)
		}
	}
}

// A missing staff context must fail before either auditing or committing. A nil
// transaction makes an accidental database operation fail the test immediately.
func TestCommitWorkflowRejectsMissingStaffPrincipal(t *testing.T) {
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/api/test", nil)
	if (app{staffAccess: true}).commitWorkflow(w, r, nil, "test.write", 1) {
		t.Fatal("unattributed workflow write was committed")
	}
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("got status %d, want %d", w.Code, http.StatusUnauthorized)
	}
	if w.Header().Get("X-Request-ID") != "" {
		t.Fatal("rejected write returned an audit request ID")
	}
}
