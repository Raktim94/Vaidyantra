package main

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
)

// Synthetic sign-in for the loopback demo only. It is enabled by an explicit
// environment flag, issues sessions solely for the fixed fixture accounts below,
// and never accepts a staff ID, role or facility from the browser. It does not
// verify anyone's identity, so it must be replaced by OIDC before any real use.
const demoStaffIssuer = "https://demo-staff.invalid"

type demoStaffAccount struct {
	Subject string `json:"subject"`
	Label   string `json:"label"`
	Role    string `json:"role"`
}

var demoStaffAccounts = []demoStaffAccount{
	{"demo-facility-admin", "Demo hospital administrator", "facility_admin"},
	{"demo-receptionist", "Demo receptionist", "receptionist"},
	{"demo-receptionist-2", "Second demo receptionist", "receptionist"},
	{"demo-viewer", "Demo reception viewer", "reception_viewer"},
	{"demo-doctor", "Demo doctor", "doctor"},
	{"demo-nurse", "Demo nurse", "nurse"},
	{"demo-lab", "Demo laboratory technician", "lab_technician"},
	{"demo-pharmacist", "Demo pharmacist", "pharmacist"},
	{"demo-admin", "Demo scheduling administrator", "scheduling_admin"},
	{"demo-steward", "Demo identity steward", "identity_steward"},
	{"demo-stores", "Demo stores manager", "stores_manager"},
	{"demo-stores-viewer", "Demo stores viewer", "stores_viewer"},
	{"demo-bed-manager", "Demo bed manager", "bed_manager"},
	{"demo-ward-nurse", "Demo ward nurse", "nurse"},
	{"demo-housekeeping", "Demo housekeeping", "housekeeping"},
}

func seedDemoStaff(ctx context.Context, a app) error {
	for _, account := range demoStaffAccounts {
		if _, err := a.db.Exec(ctx, `INSERT INTO staff_accounts(issuer,subject,display_name) VALUES($1,$2,$3) ON CONFLICT (issuer,subject) DO UPDATE SET display_name=EXCLUDED.display_name`, demoStaffIssuer, account.Subject, account.Label); err != nil {
			return err
		}
		if _, err := a.db.Exec(ctx, `INSERT INTO staff_grants(staff_id,facility_id,role)
 SELECT s.id,f.id,$3 FROM staff_accounts s CROSS JOIN staff_facility f WHERE s.issuer=$1 AND s.subject=$2
 ON CONFLICT (staff_id,facility_id) WHERE is_primary DO UPDATE SET role=EXCLUDED.role`, demoStaffIssuer, account.Subject, account.Role); err != nil {
			return err
		}
	}
	return nil
}

func (a app) demoAccounts(w http.ResponseWriter, r *http.Request) {
	respond(w, 200, demoStaffAccounts)
}

func (a app) demoLogin(w http.ResponseWriter, r *http.Request) {
	var input struct{ Subject string }
	if !decode(w, r, &input) {
		return
	}
	known := false
	for _, account := range demoStaffAccounts {
		known = known || account.Subject == input.Subject
	}
	if !known {
		problem(w, 400, "Choose a demo account.")
		return
	}
	token, err := a.createStaffSession(r.Context(), demoStaffIssuer, input.Subject)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 403, "That demo account cannot sign in.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	http.SetCookie(w, staffSessionCookie(token))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}
