package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestWristbandsNeverReplaceTwoIdentifierChecks(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("requires a fresh disposable PostgreSQL database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	const issuer = "https://wristband-fixture.invalid"
	const patients = `(SELECT id FROM patients WHERE alias IN ('Demo Patient 9711','Demo Patient 9712','Demo Patient 9713'))`
	cleanup := func() {
		exec("ALTER TABLE wristband_scans DISABLE TRIGGER wristband_scans_are_immutable")
		defer exec("ALTER TABLE wristband_scans ENABLE TRIGGER wristband_scans_are_immutable")
		exec("DELETE FROM wristband_scans WHERE appointment_id IN (SELECT id FROM appointments WHERE patient_id IN "+patients+") OR wristband_id IN (SELECT id FROM wristbands WHERE patient_id IN "+patients+") OR staff_id IN (SELECT id FROM staff_accounts WHERE issuer = $1)", issuer)
		exec("DELETE FROM wristbands WHERE patient_id IN " + patients)
		exec("DELETE FROM staff_reception_audit WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer = $1)", issuer)
		exec("DELETE FROM appointment_events WHERE appointment_id IN (SELECT id FROM appointments WHERE patient_id IN " + patients + ")")
		exec("DELETE FROM appointments WHERE patient_id IN " + patients)
		exec("DELETE FROM patients WHERE alias IN ('Demo Patient 9711','Demo Patient 9712','Demo Patient 9713')")
		exec("DELETE FROM staff_grants WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer = $1)", issuer)
		exec("DELETE FROM staff_accounts WHERE issuer = $1", issuer)
	}
	exec(schema)
	cleanup()
	defer cleanup()
	exec("INSERT INTO staff_accounts (issuer, subject) VALUES ($1, 'reception'), ($1, 'viewer'), ($1, 'nurse')", issuer)
	exec(`INSERT INTO staff_grants (staff_id, facility_id, role)
		SELECT a.id, f.id, CASE a.subject WHEN 'reception' THEN 'receptionist' WHEN 'nurse' THEN 'nurse' ELSE 'reception_viewer' END
		FROM staff_accounts a CROSS JOIN staff_facility f WHERE a.issuer = $1`, issuer)
	// Two patients share a name; the third is a temporary chart with no recorded birth date.
	exec("INSERT INTO patients(alias, full_name, birth_date) VALUES ('Demo Patient 9711','Asha Rao','1990-01-01'), ('Demo Patient 9712','Asha Rao','1985-05-05')")
	exec("INSERT INTO patients(alias, full_name, is_temporary) VALUES ('Demo Patient 9713', NULL, true)")
	var ids [3]int
	for i := range ids {
		if err := db.QueryRow(ctx, fmt.Sprintf("SELECT id FROM patients WHERE alias='Demo Patient %d'", 9711+i)).Scan(&ids[i]); err != nil {
			t.Fatal(err)
		}
	}
	zone, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	a := app{db: db, zone: zone, staffAccess: true}
	handler := a.routes()
	issue := func(subject string) string {
		t.Helper()
		token, err := a.createStaffSession(ctx, issuer, subject)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	reception, viewer, nurse := issue("reception"), issue("viewer"), issue("nurse")
	call := func(method, path, body, token, key string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
		r.Header.Set("Content-Type", "application/json")
		if key != "" {
			r.Header.Set("Idempotency-Key", key)
		}
		if token != "" {
			r.AddCookie(staffSessionCookie(token))
			r.Header.Set("X-CSRF-Token", csrfToken(token))
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	expect := func(w *httptest.ResponseRecorder, want int) string {
		t.Helper()
		if w.Code != want {
			t.Fatalf("got %d want %d: %s", w.Code, want, w.Body)
		}
		return w.Body.String()
	}
	day := time.Now().In(zone).AddDate(0, 0, 10).Format(time.DateOnly)
	var visits [3]int64
	for i, at := range []string{"10:00", "10:30", "11:00"} {
		expect(call("POST", "/api/appointments", fmt.Sprintf(`{"patientId":%d,"service":"general","localTime":"%sT%s"}`, ids[i], day, at), reception, ""), 201)
		if err := db.QueryRow(ctx, "SELECT id FROM appointments WHERE patient_id=$1", ids[i]).Scan(&visits[i]); err != nil {
			t.Fatal(err)
		}
	}
	band := func(visit int64, key, body string, token string, want int) wristbandLabel {
		t.Helper()
		var label wristbandLabel
		out := expect(call("POST", fmt.Sprintf("/api/appointments/%d/wristbands", visit), body, token, key), want)
		_ = json.Unmarshal([]byte(out), &label)
		return label
	}
	verify := func(body string, want int, outcome string) {
		t.Helper()
		out := expect(call("POST", "/api/wristbands/verify", body, nurse, ""), want)
		if !strings.Contains(out, `"outcome":"`+outcome+`"`) {
			t.Fatalf("want outcome %s: %s", outcome, out)
		}
	}
	scan := func(code, purpose, ids string) string {
		return fmt.Sprintf(`{"code":%q,"method":"scan","purpose":%q,"identifiers":%s}`, code, purpose, ids)
	}
	const asha1 = `{"fullName":"asha  rao","birthDate":"1990-01-01"}`

	// Access: only reception issues; a viewer and a signed-out caller cannot.
	band(visits[0], "b1", "", "", 401)
	band(visits[0], "b1", "", viewer, 403)
	expect(call("GET", fmt.Sprintf("/api/appointments/%d/wristbands", visits[0]), "", viewer, ""), 200)
	band(visits[0], "", "", reception, 400)
	band(visits[0], "b1", `{"reason":"because"}`, reception, 400)

	// Issue, replay, reprint.
	first := band(visits[0], "b1", "", reception, 201)
	if len(first.Code) != 32 || first.ChartCode != "9711" || first.Status != "issued" || first.FullName == nil || *first.FullName != "Asha Rao" {
		t.Fatalf("label: %+v", first)
	}
	if again := band(visits[0], "b1", "", reception, 200); again.Code != first.Code {
		t.Fatal("a retry printed another band")
	}
	band(visits[1], "b1", "", reception, 409) // key already used for another visit
	band(visits[0], "b2", "", reception, 409) // a reprint needs a reason
	second := band(visits[0], "b2", `{"reason":"lost"}`, reception, 201)
	if second.Code == first.Code || second.ReplacesID == nil || *second.ReplacesID != first.ID {
		t.Fatalf("reprint did not make a new instance: %+v", second)
	}
	var live int
	if err := db.QueryRow(ctx, "SELECT count(*) FROM wristbands WHERE appointment_id=$1 AND status<>'invalid'", visits[0]).Scan(&live); err != nil || live != 1 {
		t.Fatalf("usable bands: %d %v", live, err)
	}

	// The old band is flagged invalid; the new one verifies and is marked applied.
	verify(scan(first.Code, "care", asha1), 409, "invalid_band")
	verify(scan(second.Code, "apply", asha1), 200, "verified")
	verify(scan(second.Code, "apply", asha1), 200, "verified") // duplicate scans are harmless
	var state string
	if err := db.QueryRow(ctx, "SELECT status FROM wristbands WHERE id=$1", second.ID).Scan(&state); err != nil || state != "applied" {
		t.Fatalf("band state %q %v", state, err)
	}

	// A valid band on the wrong patient never skips the two-identifier check.
	verify(scan(second.Code, "care", `{"fullName":"Asha Rao","birthDate":"1985-05-05"}`), 409, "identifier_mismatch") // same name, other patient
	verify(scan(second.Code, "care", `{"fullName":"Asha Rao","chartCode":"9712"}`), 409, "identifier_mismatch")
	verify(scan(second.Code, "care", `{"fullName":"Asha Rao","birthDate":"1990-01-01","chartCode":"9712"}`), 409, "identifier_mismatch") // one conflict fails the check
	verify(scan(second.Code, "care", `{"fullName":"Asha Rao"}`), 400, "insufficient_identifiers")                                        // the barcode alone is never enough
	verify(scan(second.Code, "care", `{}`), 400, "insufficient_identifiers")
	verify(scan(second.Code, "care", `{"fullName":"asha rao","chartCode":"9711"}`), 200, "verified")
	verify(scan(strings.Repeat("a", 32), "care", asha1), 404, "unknown_band")
	expect(call("POST", "/api/wristbands/verify", scan("short", "care", asha1), nurse, ""), 400)
	expect(call("POST", "/api/wristbands/verify", scan(second.Code, "care", asha1), "", ""), 401)
	expect(call("POST", "/api/wristbands/verify", scan(second.Code, "care", asha1), viewer, ""), 403) // a read-only role does not record care checks

	// Unavailable scanner: a recorded manual check still needs a reason and two identifiers.
	manual := func(reason, purpose, identifiers string) string {
		return fmt.Sprintf(`{"method":"manual","purpose":%q,"appointmentId":%d,"reason":%q,"identifiers":%s}`, purpose, visits[0], reason, identifiers)
	}
	verify(manual("scanner offline", "care", asha1), 200, "verified")
	expect(call("POST", "/api/wristbands/verify", manual("", "care", asha1), nurse, ""), 400)
	expect(call("POST", "/api/wristbands/verify", manual("scanner offline", "apply", asha1), nurse, ""), 400)
	verify(manual("scanner offline", "care", `{"fullName":"Asha Rao","birthDate":"1985-05-05"}`), 409, "identifier_mismatch")

	// A temporary chart has too little recorded to pass two identifiers until it is completed.
	temp := band(visits[2], "b3", "", reception, 201)
	verify(scan(temp.Code, "care", `{"chartCode":"9713"}`), 400, "insufficient_identifiers")
	verify(scan(temp.Code, "care", `{"chartCode":"9713","fullName":"Unknown"}`), 409, "identifier_mismatch")
	exec("UPDATE patients SET full_name='Unknown Adult' WHERE id=$1", ids[2])
	verify(scan(temp.Code, "care", `{"chartCode":"9713","fullName":"Unknown Adult"}`), 200, "verified")

	// A band ends with its visit and a cancelled visit cannot get one.
	expect(call("PATCH", fmt.Sprintf("/api/appointments/%d", visits[0]), `{"status":"cancelled"}`, reception, ""), 200)
	verify(scan(second.Code, "care", asha1), 409, "invalid_band")
	band(visits[0], "b4", `{"reason":"lost"}`, reception, 409)
	var reason string
	if err := db.QueryRow(ctx, "SELECT invalid_reason FROM wristbands WHERE id=$1", second.ID).Scan(&reason); err != nil || reason != "visit_ended" {
		t.Fatalf("invalid reason %q %v", reason, err)
	}
	list := expect(call("GET", fmt.Sprintf("/api/appointments/%d/wristbands", visits[0]), "", reception, ""), 200)
	if !strings.Contains(list, `"lost"`) || !strings.Contains(list, `"visit_ended"`) {
		t.Fatalf("band history: %s", list)
	}

	// Every attempt, including failures, stays on record and cannot be edited.
	var attempts, failures int
	if err := db.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE outcome <> 'verified') FROM wristband_scans
 WHERE appointment_id IN (SELECT id FROM appointments WHERE patient_id IN `+patients+`) OR wristband_id IS NULL`).Scan(&attempts, &failures); err != nil || failures < 8 || attempts < 14 {
		t.Fatalf("scan history: %d attempts, %d failures, %v", attempts, failures, err)
	}
	if _, err := db.Exec(ctx, "UPDATE wristband_scans SET outcome='verified'"); err == nil {
		t.Fatal("scan history was edited")
	}
}
