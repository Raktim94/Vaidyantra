package main

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// stewardSession returns a session for an identity steward fixture account.
func stewardSession(t *testing.T, ctx context.Context, db *pgxpool.Pool, staff app) string {
	t.Helper()
	const issuer = "https://schedule-fixture.invalid"
	if _, err := db.Exec(ctx, `INSERT INTO staff_accounts(issuer,subject) VALUES($1,'steward') ON CONFLICT DO NOTHING`, issuer); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO staff_grants(staff_id,facility_id,role) SELECT a.id,f.id,'identity_steward' FROM staff_accounts a CROSS JOIN staff_facility f WHERE a.issuer=$1 AND a.subject='steward' ON CONFLICT DO NOTHING`, issuer); err != nil {
		t.Fatal(err)
	}
	token, err := staff.createStaffSession(ctx, issuer, "steward")
	if err != nil {
		t.Fatal(err)
	}
	return token
}
