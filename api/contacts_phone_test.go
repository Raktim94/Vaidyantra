package main

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// "+91 98765 43210" and "9876543210" are the same phone; other countries keep their code.
func TestSamePhoneIgnoresIndianCountryCode(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, c := range []struct{ in, want string }{
		{"+919876543210", "9876543210"}, {"919876543210", "9876543210"}, {"9876543210", "9876543210"},
		{"9198765432", "9198765432"}, {"+447700900123", "447700900123"},
	} {
		var got string
		if err := db.QueryRow(ctx, `SELECT `+samePhoneSQL("$1::text"), c.in).Scan(&got); err != nil || got != c.want {
			t.Errorf("%s: got %q %v, want %q", c.in, got, err, c.want)
		}
	}
}
