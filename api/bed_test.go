package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAdmissionAndBedAssignmentRules(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("requires a fresh disposable PostgreSQL database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	// Concurrent lock tests need connections for the blocker, action, two
	// permission changes, and an independent lock observer.
	if config.MaxConns < 8 {
		config.MaxConns = 8
	}
	db, err := pgxpool.NewWithConfig(ctx, config)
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
	const issuer = "https://bed-fixture.invalid"
	const names = `('Demo Patient 9721','Demo Patient 9722','Demo Patient 9723','Demo Patient 9724')`
	cleanup := func() {
		exec("ALTER TABLE bed_events DISABLE TRIGGER bed_events_are_immutable")
		defer exec("ALTER TABLE bed_events ENABLE TRIGGER bed_events_are_immutable")
		exec("ALTER TABLE bed_handoff_acknowledgements DISABLE TRIGGER bed_handoff_acknowledgements_immutable")
		defer exec("ALTER TABLE bed_handoff_acknowledgements ENABLE TRIGGER bed_handoff_acknowledgements_immutable")
		exec("DELETE FROM bed_handoff_acknowledgements")
		exec("ALTER TABLE bed_requirement_reviews DISABLE TRIGGER bed_requirement_reviews_immutable")
		defer exec("ALTER TABLE bed_requirement_reviews ENABLE TRIGGER bed_requirement_reviews_immutable")
		exec("DELETE FROM bed_events")
		exec("DELETE FROM bed_requirement_reviews")
		exec("DELETE FROM cleaning_tasks")
		exec("DELETE FROM bed_transfers")
		exec("DELETE FROM admissions")
		exec("DELETE FROM beds")
		exec("DELETE FROM wards")
		exec("DELETE FROM patients WHERE alias IN " + names)
		exec("DELETE FROM staff_reception_audit WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer = $1)", issuer)
		exec("DELETE FROM staff_grants WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer = $1)", issuer)
		exec("DELETE FROM staff_accounts WHERE issuer = $1", issuer)
		exec("DELETE FROM facility_departments WHERE name IN ('Bed test inpatient','Bed test other')")
	}
	exec(schema)
	cleanup()
	defer cleanup()
	exec("INSERT INTO staff_accounts (issuer, subject) VALUES ($1, 'manager'), ($1, 'ward'), ($1, 'front'), ($1, 'cleaner'), ($1, 'other-cleaner')", issuer)
	exec(`INSERT INTO staff_grants (staff_id, facility_id, role)
		SELECT a.id, f.id, CASE a.subject WHEN 'manager' THEN 'bed_manager' WHEN 'ward' THEN 'nurse' WHEN 'cleaner' THEN 'housekeeping' WHEN 'other-cleaner' THEN 'housekeeping' ELSE 'receptionist' END
		FROM staff_accounts a CROSS JOIN staff_facility f WHERE a.issuer = $1`, issuer)
	exec(`INSERT INTO facility_departments(facility_id,name,kind) SELECT id,'Bed test inpatient','inpatient' FROM staff_facility`)
	exec(`INSERT INTO facility_departments(facility_id,name,kind) SELECT id,'Bed test other','inpatient' FROM staff_facility`)
	var departmentID int64
	if err := db.QueryRow(ctx, "SELECT id FROM facility_departments WHERE name='Bed test inpatient'").Scan(&departmentID); err != nil {
		t.Fatal(err)
	}
	exec(`UPDATE staff_grants SET department_id=$1 WHERE staff_id=(SELECT id FROM staff_accounts WHERE issuer=$2 AND subject='ward')`, departmentID, issuer)
	exec(`UPDATE staff_grants SET department_id=$1 WHERE staff_id=(SELECT id FROM staff_accounts WHERE issuer=$2 AND subject='cleaner')`, departmentID, issuer)
	exec(`UPDATE staff_grants SET department_id=(SELECT id FROM facility_departments WHERE name='Bed test other') WHERE staff_id=(SELECT id FROM staff_accounts WHERE issuer=$1 AND subject='other-cleaner')`, issuer)
	exec("INSERT INTO patients(alias, full_name) VALUES ('Demo Patient 9721','Asha Rao'), ('Demo Patient 9722','Ben Das'), ('Demo Patient 9723','Chitra Sen'), ('Demo Patient 9724','Dina Sen')")
	var pid [4]int
	for i := range pid {
		if err := db.QueryRow(ctx, fmt.Sprintf("SELECT id FROM patients WHERE alias='Demo Patient %d'", 9721+i)).Scan(&pid[i]); err != nil {
			t.Fatal(err)
		}
	}
	zone, _ := time.LoadLocation("Asia/Kolkata")
	a := app{db: db, zone: zone, staffAccess: true}
	handler := a.routes()
	token := func(subject string) string {
		tok, err := a.createStaffSession(ctx, issuer, subject)
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	manager, ward, front := token("manager"), token("ward"), token("front")
	cleaner, otherCleaner := token("cleaner"), token("other-cleaner")
	call := func(method, path, body, tok, key string) *httptest.ResponseRecorder {
		if strings.HasSuffix(path, "/verify-requirements") && strings.Contains(body, `"requiredCapabilities"`) && !strings.Contains(body, `"requirementsRevision"`) {
			var revision, version int64
			id := strings.TrimSuffix(strings.TrimPrefix(path, "/api/admissions/"), "/verify-requirements")
			if err := db.QueryRow(ctx, "SELECT requirements_revision,reservation_version FROM admissions WHERE id=$1::int", id).Scan(&revision, &version); err != nil {
				t.Fatal(err)
			}
			body = fmt.Sprintf(`{"requirementsRevision":%d,"reservationVersion":%d,`, revision, version) + strings.TrimPrefix(body, "{")
		}
		if method == "PATCH" && !strings.Contains(body, `"version"`) {
			var version int64
			if strings.HasPrefix(path, "/api/beds/") {
				if err := db.QueryRow(ctx, "SELECT version FROM beds WHERE id=$1::int", strings.TrimPrefix(path, "/api/beds/")).Scan(&version); err != nil {
					t.Fatal(err)
				}
				body = fmt.Sprintf(`{"version":%d,`, version) + strings.TrimPrefix(body, "{")
			}
			if strings.HasPrefix(path, "/api/wards/") {
				if err := db.QueryRow(ctx, "SELECT version FROM wards WHERE id=$1::int", strings.TrimPrefix(path, "/api/wards/")).Scan(&version); err != nil {
					t.Fatal(err)
				}
				body = fmt.Sprintf(`{"version":%d,`, version) + strings.TrimPrefix(body, "{")
			}
		}
		r := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
		r.Header.Set("Content-Type", "application/json")
		if key != "" {
			r.Header.Set("Idempotency-Key", key)
		}
		r.AddCookie(staffSessionCookie(tok))
		if method != "GET" {
			r.Header.Set("X-CSRF-Token", csrfToken(tok))
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	want := func(w *httptest.ResponseRecorder, code int) string {
		t.Helper()
		if w.Code != code {
			t.Fatalf("got %d want %d: %s", w.Code, code, w.Body)
		}
		return w.Body.String()
	}
	id := func(body string) int {
		var v struct{ ID int }
		if err := json.Unmarshal([]byte(body), &v); err != nil {
			t.Fatal(err)
		}
		return v.ID
	}
	bedStatus := func(bed int) string {
		var s string
		if err := db.QueryRow(ctx, "SELECT status FROM beds WHERE id=$1", bed).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}

	// Roles: reception cannot touch beds; only the bed manager reserves; only the ward accepts.
	want(call("GET", "/api/beds", "", front, ""), 403)
	want(call("GET", "/api/patients?code=9721", "", manager, ""), 403)
	want(call("GET", "/api/bed-patients?code=9721", "", manager, ""), 200)
	want(call("GET", "/api/beds", "", cleaner, ""), 403)
	want(call("GET", "/api/bed-patients?code=9721", "", cleaner, ""), 403)
	wardID := id(want(call("POST", "/api/wards", `{"name":"Ward A"}`, manager, ""), 201))
	want(call("POST", "/api/wards", `{"name":"Ward A"}`, manager, ""), 409)
	want(call("POST", "/api/wards", `{"name":"ward a"}`, manager, ""), 409)
	mkBed := func(label, caps string, staffed bool) int {
		return id(want(call("POST", "/api/beds", fmt.Sprintf(`{"wardId":%d,"label":%q,"capabilities":%s,"staffed":%v}`, wardID, label, caps, staffed), manager, ""), 201))
	}
	plain := mkBed("A1", `[]`, true)
	want(call("POST", "/api/beds", fmt.Sprintf(`{"wardId":%d,"label":"a1","capabilities":[],"staffed":true}`, wardID), manager, ""), 409)
	oxygen := mkBed("A2", `["oxygen","monitored"]`, true)
	unstaffed := mkBed("A3", `["oxygen"]`, false)
	adm := func(patient int, key, caps string) int {
		admission := id(want(call("POST", "/api/admissions", fmt.Sprintf(`{"patientId":%d,"requiredCapabilities":%s}`, patient, caps), manager, key), 201))
		exec("UPDATE admissions SET review_department_id=$1 WHERE id=$2", departmentID, admission)
		if key != "adm-1" {
			want(call("POST", fmt.Sprintf("/api/admissions/%d/verify-requirements", admission), fmt.Sprintf(`{"requiredCapabilities":%s}`, caps), ward, ""), 204)
		}
		return admission
	}
	// Unassigned admissions are private until a manager routes review to a department.
	unassigned := id(want(call("POST", "/api/admissions", fmt.Sprintf(`{"patientId":%d,"requiredCapabilities":[]}`, pid[3]), manager, "adm-scope"), 201))
	path := fmt.Sprintf("/api/admissions/%d/verify-requirements", unassigned)
	if strings.Contains(want(call("GET", "/api/beds", "", ward, ""), 200), "Dina Sen") {
		t.Fatal("unassigned admission visible to nurse")
	}
	want(call("POST", path, `{"requiredCapabilities":[]}`, ward, ""), 403)
	assign := fmt.Sprintf("/api/admissions/%d/review-department", unassigned)
	want(call("POST", assign, fmt.Sprintf(`{"departmentId":%d,"reservationVersion":0}`, departmentID), ward, ""), 403)
	want(call("POST", assign, fmt.Sprintf(`{"departmentId":%d,"reservationVersion":0}`, departmentID), manager, ""), 204)
	want(call("POST", path, `{"requiredCapabilities":[]}`, ward, ""), 204)
	var other int64
	if err := db.QueryRow(ctx, "SELECT id FROM facility_departments WHERE name='Bed test other'").Scan(&other); err != nil {
		t.Fatal(err)
	}
	want(call("POST", assign, fmt.Sprintf(`{"departmentId":%d,"reservationVersion":0}`, other), manager, ""), 409)
	want(call("POST", assign, fmt.Sprintf(`{"departmentId":%d,"reservationVersion":1}`, other), manager, ""), 204)
	want(call("POST", assign, fmt.Sprintf(`{"departmentId":%d,"reservationVersion":2}`, departmentID), manager, ""), 204)
	want(call("POST", path, `{"requiredCapabilities":[],"requirementsRevision":1,"reservationVersion":1}`, ward, ""), 409)
	want(call("POST", assign, fmt.Sprintf(`{"departmentId":%d,"reservationVersion":3}`, other), manager, ""), 204)
	if strings.Contains(want(call("GET", "/api/beds", "", ward, ""), 200), "Dina Sen") {
		t.Fatal("former review department retained access")
	}
	want(call("POST", path, `{"requiredCapabilities":[]}`, ward, ""), 403)
	// A former review department must not learn whether a requirements version is current.
	var requirementsRevision, reservationVersion int64
	if err := db.QueryRow(ctx, "SELECT requirements_revision,reservation_version FROM admissions WHERE id=$1", unassigned).Scan(&requirementsRevision, &reservationVersion); err != nil {
		t.Fatal(err)
	}
	reviseOther := fmt.Sprintf("/api/admissions/%d/revise-requirements", unassigned)
	stale := want(call("POST", reviseOther, `{"requiredCapabilities":["oxygen"],"requirementsRevision":-1,"reservationVersion":-1,"reason":"Review"}`, ward, ""), 403)
	currentBody := fmt.Sprintf(`{"requiredCapabilities":["oxygen"],"requirementsRevision":%d,"reservationVersion":%d,"reason":"Review"}`, requirementsRevision, reservationVersion)
	currentRevisionResponse := want(call("POST", reviseOther, currentBody, ward, ""), 403)
	if stale != currentRevisionResponse {
		t.Fatalf("unauthorized revision responses differ: %q != %q", stale, currentRevisionResponse)
	}
	var verified bool
	if err := db.QueryRow(ctx, "SELECT requirements_verified_at IS NOT NULL FROM admissions WHERE id=$1", unassigned).Scan(&verified); err != nil || verified {
		t.Fatalf("reassignment retained review: %v %v", verified, err)
	}
	want(call("POST", fmt.Sprintf("/api/admissions/%d/cancel", unassigned), `{"reservationVersion":4}`, manager, ""), 204)
	first := adm(pid[0], "adm-1", `["oxygen"]`)
	// A retried request returns the same admission; a second open admission for a patient is refused.
	if again := id(want(call("POST", "/api/admissions", fmt.Sprintf(`{"patientId":%d,"requiredCapabilities":["oxygen"]}`, pid[0]), manager, "adm-1"), 200)); again != first {
		t.Fatal("retry created another admission")
	}
	want(call("POST", "/api/admissions", fmt.Sprintf(`{"patientId":%d,"requiredCapabilities":["isolation"]}`, pid[0]), manager, "adm-1"), 409)
	want(call("POST", "/api/admissions", fmt.Sprintf(`{"patientId":%d,"requiredCapabilities":["oxygen"],"note":"changed"}`, pid[0]), manager, "adm-1"), 409)
	want(call("POST", "/api/admissions", fmt.Sprintf(`{"patientId":%d}`, pid[0]), manager, "adm-dup"), 409)
	reserve := func(admission, bed int, code int) {
		t.Helper()
		var version int64
		if err := db.QueryRow(ctx, "SELECT reservation_version FROM admissions WHERE id=$1", admission).Scan(&version); err != nil {
			t.Fatal(err)
		}
		want(call("POST", fmt.Sprintf("/api/admissions/%d/reserve", admission), fmt.Sprintf(`{"bedId":%d,"reservationVersion":%d}`, bed, version), manager, ""), code)
	}
	act := func(admission int, action, tok string, code int) {
		t.Helper()
		body := ""
		if action == "accept" || action == "place" || action == "discharge" || action == "cancel" {
			var revision int64
			if err := db.QueryRow(ctx, "SELECT reservation_version FROM admissions WHERE id=$1", admission).Scan(&revision); err != nil {
				t.Fatal(err)
			}
			body = fmt.Sprintf(`{"reservationVersion":%d}`, revision)
		}
		want(call("POST", fmt.Sprintf("/api/admissions/%d/%s", admission, action), body, tok, ""), code)
	}
	// A manager cannot attest to clinical requirements; a nurse must review the exact set.
	reserve(first, oxygen, 409)
	verifyPath := fmt.Sprintf("/api/admissions/%d/verify-requirements", first)
	want(call("POST", verifyPath, `{"requiredCapabilities":["oxygen"]}`, manager, ""), 403)
	want(call("POST", verifyPath, `{}`, ward, ""), 400)
	want(call("POST", verifyPath, `{"requiredCapabilities":[]}`, ward, ""), 409)
	exec(`UPDATE staff_grants SET department_id=NULL WHERE staff_id=(SELECT id FROM staff_accounts WHERE issuer=$1 AND subject='ward')`, issuer)
	want(call("POST", verifyPath, `{"requiredCapabilities":["oxygen"]}`, ward, ""), 403)
	want(call("GET", "/api/beds", "", ward, ""), 403)
	want(call("GET", fmt.Sprintf("/api/admissions/%d/events", first), "", ward, ""), 403)
	exec(`UPDATE staff_grants SET department_id=$1 WHERE staff_id=(SELECT id FROM staff_accounts WHERE issuer=$2 AND subject='ward')`, departmentID, issuer)
	exec("UPDATE facility_departments SET active=false WHERE id=$1", departmentID)
	want(call("GET", "/api/beds", "", ward, ""), 403)
	want(call("GET", fmt.Sprintf("/api/admissions/%d/events", first), "", ward, ""), 403)
	want(call("POST", verifyPath, `{"requiredCapabilities":["oxygen"]}`, ward, ""), 403)
	exec("UPDATE facility_departments SET active=true WHERE id=$1", departmentID)
	want(call("GET", "/api/beds", "", ward, ""), 200)
	want(call("GET", fmt.Sprintf("/api/admissions/%d/events", first), "", ward, ""), 200)
	want(call("POST", verifyPath, `{"requiredCapabilities":["oxygen"]}`, ward, ""), 204)
	want(call("POST", verifyPath, `{"requiredCapabilities":["oxygen"]}`, ward, ""), 409)
	revisePath := fmt.Sprintf("/api/admissions/%d/revise-requirements", first)
	revise := func(caps string, revision, version int64, tok string, code int) {
		t.Helper()
		want(call("POST", revisePath, fmt.Sprintf(`{"requiredCapabilities":%s,"requirementsRevision":%d,"reservationVersion":%d,"reason":"Needs changed"}`, caps, revision, version), tok, ""), code)
	}
	revise(`["monitored"]`, 1, 0, manager, 403)
	revise(`["monitored"]`, 0, 0, ward, 409)
	revise(`["monitored"]`, 1, 0, ward, 204)
	// Retry still refers to the original request, not the clinician's updated needs.
	if again := id(want(call("POST", "/api/admissions", fmt.Sprintf(`{"patientId":%d,"requiredCapabilities":["oxygen"]}`, pid[0]), manager, "adm-1"), 200)); again != first {
		t.Fatal("original admission retry was not preserved after review")
	}
	revise(`["oxygen"]`, 2, 1, ward, 204)
	if _, err := db.Exec(ctx, `UPDATE admissions SET required_capabilities='{}' WHERE id=$1`, first); err == nil {
		t.Fatal("verified requirements changed without invalidating verification")
	}
	if _, err := db.Exec(ctx, `UPDATE bed_requirement_reviews SET reason='changed' WHERE admission_id=$1`, first); err == nil {
		t.Fatal("review history was mutable")
	}
	// Ineligible beds are refused: missing capability, unstaffed, restricted.
	reserve(first, plain, 409)
	reserve(first, unstaffed, 409)
	want(call("PATCH", fmt.Sprintf("/api/beds/%d", oxygen), `{"blockedReason":"broken rail"}`, manager, ""), 204)
	reserve(first, oxygen, 409)
	want(call("PATCH", fmt.Sprintf("/api/beds/%d", oxygen), `{"blockedReason":""}`, manager, ""), 204)
	want(call("PATCH", fmt.Sprintf("/api/beds/%d", oxygen), `{"version":0,"staffed":false}`, manager, ""), 409)
	// The ward cannot reserve, and cannot accept before a bed is held.
	want(call("POST", fmt.Sprintf("/api/admissions/%d/reserve", first), fmt.Sprintf(`{"bedId":%d}`, oxygen), ward, ""), 403)
	act(first, "accept", ward, 409)
	reserve(first, oxygen, 204)
	if bedStatus(oxygen) != "reserved" {
		t.Fatal("bed is not reserved")
	}
	// A reserved bed cannot be edited or reserved for someone else.
	want(call("PATCH", fmt.Sprintf("/api/beds/%d", oxygen), `{"staffed":false}`, manager, ""), 409)
	second := adm(pid[1], "adm-2", `[]`)
	reserve(second, oxygen, 409)
	// A stale handoff cannot act on a newer reservation, including a return to the same bed.
	var oldRevision int64
	if err := db.QueryRow(ctx, "SELECT reservation_version FROM admissions WHERE id=$1", first).Scan(&oldRevision); err != nil {
		t.Fatal(err)
	}
	want(call("PATCH", fmt.Sprintf("/api/beds/%d", unstaffed), `{"staffed":true}`, manager, ""), 204)
	reserve(first, unstaffed, 204)
	reserve(first, oxygen, 204)
	want(call("PATCH", fmt.Sprintf("/api/beds/%d", unstaffed), `{"staffed":false}`, manager, ""), 204)
	want(call("POST", fmt.Sprintf("/api/admissions/%d/accept", first), fmt.Sprintf(`{"reservationVersion":%d}`, oldRevision), ward, ""), 403)
	want(call("POST", fmt.Sprintf("/api/admissions/%d/reserve", first), fmt.Sprintf(`{"bedId":%d,"reservationVersion":%d}`, unstaffed, oldRevision), manager, ""), 409)
	want(call("POST", fmt.Sprintf("/api/admissions/%d/cancel", first), fmt.Sprintf(`{"reservationVersion":%d}`, oldRevision), manager, ""), 409)
	// The ward must be mapped before it can act on this reservation.
	act(first, "place", ward, 403)
	act(first, "accept", manager, 403)
	// Existing unmapped wards reject even an otherwise authorized nurse.
	act(first, "accept", ward, 403)
	want(call("PATCH", fmt.Sprintf("/api/wards/%d", wardID), fmt.Sprintf(`{"departmentId":%d}`, departmentID), ward, ""), 403)
	want(call("PATCH", fmt.Sprintf("/api/wards/%d", wardID), fmt.Sprintf(`{"departmentId":%d}`, departmentID), manager, ""), 204)
	// A mapped receiving ward sees a stale reservation conflict.
	want(call("POST", fmt.Sprintf("/api/admissions/%d/accept", first), fmt.Sprintf(`{"reservationVersion":%d}`, oldRevision), ward, ""), 409)
	// The receiving nurse still cannot place before acceptance.
	act(first, "place", ward, 409)
	want(call("PATCH", fmt.Sprintf("/api/wards/%d", wardID), fmt.Sprintf(`{"version":0,"departmentId":%d}`, departmentID), manager, ""), 409)
	exec(`UPDATE staff_grants SET department_id=NULL WHERE staff_id=(SELECT id FROM staff_accounts WHERE issuer=$1 AND subject='ward')`, issuer)
	act(first, "accept", ward, 403)
	exec(`UPDATE staff_grants SET department_id=$1 WHERE staff_id=(SELECT id FROM staff_accounts WHERE issuer=$2 AND subject='ward')`, departmentID, issuer)
	exec("UPDATE facility_departments SET active=false WHERE id=$1", departmentID)
	act(first, "accept", ward, 403)
	exec("UPDATE facility_departments SET active=true WHERE id=$1", departmentID)
	act(first, "accept", ward, 204)
	act(first, "accept", ward, 409)
	// A changed requirement invalidates a previously accepted admission handoff.
	var acceptedVersion int64
	if err := db.QueryRow(ctx, "SELECT reservation_version FROM admissions WHERE id=$1", first).Scan(&acceptedVersion); err != nil {
		t.Fatal(err)
	}
	var wrongDepartment int64
	if err := db.QueryRow(ctx, "SELECT id FROM facility_departments WHERE name='Bed test other'").Scan(&wrongDepartment); err != nil {
		t.Fatal(err)
	}
	exec(`UPDATE staff_grants SET department_id=$1 WHERE staff_id=(SELECT id FROM staff_accounts WHERE issuer=$2 AND subject='ward')`, wrongDepartment, issuer)
	var scoped struct {
		Wards []struct {
			ID int `json:"id"`
		} `json:"wards"`
		Admissions []struct {
			ID int `json:"id"`
		} `json:"admissions"`
	}
	if err := json.Unmarshal([]byte(want(call("GET", "/api/beds", "", ward, ""), 200)), &scoped); err != nil {
		t.Fatal(err)
	}
	for _, wardView := range scoped.Wards {
		if wardView.ID == wardID {
			t.Fatal("another department saw ward capacity")
		}
	}
	for _, admission := range scoped.Admissions {
		if admission.ID == first {
			t.Fatal("another department saw the assigned admission")
		}
	}
	if events := want(call("GET", fmt.Sprintf("/api/admissions/%d/events", first), "", ward, ""), 200); events != "[]\n" {
		t.Fatalf("another department saw admission events: %s", events)
	}
	// Another ward cannot distinguish stale from current reservation versions.
	for _, action := range []string{"accept", "place"} {
		path := fmt.Sprintf("/api/admissions/%d/%s", first, action)
		currentBody := fmt.Sprintf(`{"reservationVersion":%d}`, acceptedVersion)
		staleBody := fmt.Sprintf(`{"reservationVersion":%d}`, acceptedVersion-1)
		currentResponse := want(call("POST", path, currentBody, ward, ""), 403)
		if got := want(call("POST", path, staleBody, ward, ""), 403); got != currentResponse {
			t.Fatalf("unauthorized %s responses differ: %q != %q", action, got, currentResponse)
		}
	}
	revise(`["monitored"]`, 3, acceptedVersion, ward, 403)
	exec(`UPDATE staff_grants SET department_id=$1 WHERE staff_id=(SELECT id FROM staff_accounts WHERE issuer=$2 AND subject='ward')`, departmentID, issuer)
	revise(`["monitored"]`, 3, acceptedVersion, ward, 204)
	if bedStatus(oxygen) != "ready" {
		t.Fatal("changing requirements did not release the old accepted bed")
	}
	want(call("POST", fmt.Sprintf("/api/admissions/%d/place", first), fmt.Sprintf(`{"reservationVersion":%d}`, acceptedVersion), ward, ""), 409)
	revise(`["oxygen"]`, 4, acceptedVersion+1, ward, 204)
	reserve(first, oxygen, 204)
	act(first, "accept", ward, 204)

	// Concurrent reservations of one ready bed: exactly one wins.
	third := adm(pid[2], "adm-3", `[]`)
	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i, adm := range []int{second, third} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = call("POST", fmt.Sprintf("/api/admissions/%d/reserve", adm), fmt.Sprintf(`{"bedId":%d,"reservationVersion":0}`, plain), manager, "").Code
		}()
	}
	wg.Wait()
	if !(codes[0] == 204 && codes[1] == 409) && !(codes[0] == 409 && codes[1] == 204) {
		t.Fatalf("concurrent reservations: %v", codes)
	}
	// The database alone also refuses a second holder, even bypassing the handler.
	if _, err := db.Exec(ctx, "UPDATE admissions SET status='bed_reserved', bed_id=$1 WHERE id IN ($2,$3) AND bed_id IS NULL", plain, second, third); err == nil {
		t.Fatal("database allowed two holders of one bed")
	}
	loser, loserPatient := second, pid[1]
	if codes[0] == 204 {
		loser, loserPatient = third, pid[2]
	}
	act(loser, "cancel", manager, 204)

	// A placement that conflicts with approved capabilities is blocked, even if the bed changed behind the API.
	exec("UPDATE beds SET capabilities='{}' WHERE id=$1", oxygen)
	act(first, "place", ward, 409)
	exec("UPDATE beds SET capabilities='{oxygen,monitored}' WHERE id=$1", oxygen)
	act(first, "place", ward, 204)
	var initialArrival time.Time
	if err := db.QueryRow(ctx, "SELECT placed_at FROM admissions WHERE id=$1", first).Scan(&initialArrival); err != nil {
		t.Fatal(err)
	}
	handoffPath := fmt.Sprintf("/api/admissions/%d/acknowledge-handoff", first)
	initialHandoff := fmt.Sprintf(`{"bedId":%d,"placedAt":%q}`, oxygen, initialArrival.Format(time.RFC3339Nano))
	want(call("POST", handoffPath, initialHandoff, manager, ""), 403)
	want(call("POST", handoffPath, `{}`, ward, ""), 400)
	staleHandoff := fmt.Sprintf(`{"bedId":%d,"placedAt":%q}`, oxygen, initialArrival.Add(-time.Second).Format(time.RFC3339Nano))
	want(call("POST", handoffPath, staleHandoff, ward, ""), 409)
	want(call("POST", handoffPath, fmt.Sprintf(`{"bedId":%d,"placedAt":%q}`, plain, initialArrival.Format(time.RFC3339Nano)), ward, ""), 409)
	// A nurse with a valid session in another inpatient department cannot acknowledge this ward.
	exec(`UPDATE staff_grants SET department_id=$1 WHERE staff_id=(SELECT id FROM staff_accounts WHERE issuer=$2 AND subject='ward')`, wrongDepartment, issuer)
	unauthorizedHandoff := want(call("POST", handoffPath, initialHandoff, ward, ""), 403)
	wrongBedHandoff := fmt.Sprintf(`{"bedId":%d,"placedAt":%q}`, plain, initialArrival.Format(time.RFC3339Nano))
	if got := want(call("POST", handoffPath, wrongBedHandoff, ward, ""), 403); got != unauthorizedHandoff {
		t.Fatalf("unauthorized handoff responses differ: %q != %q", got, unauthorizedHandoff)
	}
	var dischargeVersion int64
	if err := db.QueryRow(ctx, "SELECT reservation_version FROM admissions WHERE id=$1", first).Scan(&dischargeVersion); err != nil {
		t.Fatal(err)
	}
	dischargePath := fmt.Sprintf("/api/admissions/%d/discharge", first)
	currentDischarge := fmt.Sprintf(`{"reservationVersion":%d}`, dischargeVersion)
	staleDischarge := fmt.Sprintf(`{"reservationVersion":%d}`, dischargeVersion-1)
	unauthorizedDischarge := want(call("POST", dischargePath, currentDischarge, ward, ""), 403)
	if got := want(call("POST", dischargePath, staleDischarge, ward, ""), 403); got != unauthorizedDischarge {
		t.Fatalf("unauthorized discharge responses differ: %q != %q", got, unauthorizedDischarge)
	}
	exec(`UPDATE staff_grants SET department_id=$1 WHERE staff_id=(SELECT id FROM staff_accounts WHERE issuer=$2 AND subject='ward')`, departmentID, issuer)
	want(call("POST", handoffPath, initialHandoff, ward, ""), 204)
	want(call("POST", handoffPath, initialHandoff, ward, ""), 409)
	if _, err := db.Exec(ctx, "UPDATE bed_handoff_acknowledgements SET bed_id=$1 WHERE admission_id=$2", oxygen, first); err == nil {
		t.Fatal("handoff acknowledgement was mutable")
	}
	if bedStatus(oxygen) != "occupied" {
		t.Fatal("bed not occupied after placement")
	}
	// An occupied bed cannot be reserved as ready, and a placed admission cannot be cancelled.
	candidate := adm(loserPatient, "adm-4", `[]`)
	reserve(candidate, oxygen, 409)
	act(first, "cancel", manager, 409)

	// Concurrent admission and transfer reservations serialize on the destination.
	destination := mkBed("A4", `["oxygen"]`, true)
	var locationVersion int64
	if err := db.QueryRow(ctx, "SELECT reservation_version FROM admissions WHERE id=$1", first).Scan(&locationVersion); err != nil {
		t.Fatal(err)
	}
	transferBody := fmt.Sprintf(`{"bedId":%d,"reservationVersion":%d}`, destination, locationVersion)
	transferPath := fmt.Sprintf("/api/admissions/%d/transfers", first)
	var transferID int
	actionPath := ""
	var race sync.WaitGroup
	results := make([]int, 2)
	race.Add(2)
	go func() {
		defer race.Done()
		results[0] = call("POST", transferPath, transferBody, manager, "").Code
	}()
	go func() {
		defer race.Done()
		results[1] = call("POST", fmt.Sprintf("/api/admissions/%d/reserve", candidate), fmt.Sprintf(`{"bedId":%d,"reservationVersion":0}`, destination), manager, "").Code
	}()
	race.Wait()
	if !((results[0] == 204 && results[1] == 409) || (results[0] == 409 && results[1] == 204)) {
		t.Fatalf("transfer race: %v", results)
	}
	if results[1] == 204 {
		act(candidate, "cancel", manager, 204)
		want(call("POST", transferPath, transferBody, manager, ""), 204)
	}
	if err := db.QueryRow(ctx, "SELECT id FROM bed_transfers WHERE admission_id=$1 AND status='reserved'", first).Scan(&transferID); err != nil {
		t.Fatal(err)
	}
	actionPath = fmt.Sprintf("/api/admissions/%d/transfers/%d/", first, transferID)
	assertTransferLocation := func(expectedState string) {
		t.Helper()
		var consistent bool
		err := db.QueryRow(ctx, `SELECT EXISTS (
			SELECT 1 FROM admissions a
			JOIN bed_transfers tr ON tr.admission_id=a.id
			JOIN beds source ON source.id=a.bed_id
			JOIN beds dest ON dest.id=tr.destination_bed_id
			WHERE a.id=$1 AND a.status='placed' AND a.bed_id=$2
			  AND source.status='occupied' AND tr.id=$3 AND tr.status=$4
			  AND dest.id=$5 AND dest.status='reserved'
			  AND (SELECT count(*) FROM bed_claims c WHERE c.admission_id=a.id)=2
			  AND EXISTS (SELECT 1 FROM bed_claims c WHERE c.admission_id=a.id AND c.bed_id=source.id AND c.transfer_id IS NULL)
			  AND EXISTS (SELECT 1 FROM bed_claims c WHERE c.admission_id=a.id AND c.bed_id=dest.id AND c.transfer_id=tr.id)
		)`, first, oxygen, transferID, expectedState, destination).Scan(&consistent)
		if err != nil || !consistent {
			t.Fatalf("transfer %s did not preserve location, bed states and claims: consistent=%v error=%v", expectedState, consistent, err)
		}
	}
	// Hold an uncommitted revocation while acceptance passes its initial session
	// lookup. The transactional authorization must wait and then reject it.
	func() {
		tx, err := db.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		if _, err := tx.Exec(ctx, `UPDATE staff_grants SET active=false,is_primary=false WHERE staff_id=(SELECT id FROM staff_accounts WHERE issuer=$1 AND subject='ward')`, issuer); err != nil {
			t.Fatal(err)
		}
		result := make(chan int, 1)
		go func() { result <- call("POST", actionPath+"accept", "", ward, "").Code }()
		deadline := time.Now().Add(5 * time.Second)
		waiting := false
		for time.Now().Before(deadline) {
			if err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock' AND query LIKE '%FOR SHARE OF a, g, s%')`).Scan(&waiting); err != nil {
				t.Fatal(err)
			}
			if waiting {
				break
			}
			select {
			case code := <-result:
				t.Fatalf("acceptance finished before revocation committed: %d", code)
			case <-time.After(10 * time.Millisecond):
			}
		}
		if !waiting {
			t.Fatal("acceptance did not reach the locked authorization check")
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		select {
		case code := <-result:
			if code != 401 {
				t.Fatalf("concurrent revocation: got %d, want 401", code)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("acceptance did not finish after revocation committed")
		}
		var status string
		if err := db.QueryRow(ctx, "SELECT status FROM bed_transfers WHERE id=$1", transferID).Scan(&status); err != nil || status != "reserved" {
			t.Fatalf("concurrent revocation changed transfer: status=%q error=%v", status, err)
		}
		assertTransferLocation("reserved")
		exec(`UPDATE staff_grants SET active=true,is_primary=true WHERE staff_id=(SELECT id FROM staff_accounts WHERE issuer=$1 AND subject='ward')`, issuer)
	}()
	// Switch the selected session assignment after the initial lookup, but before
	// transactional authorization. The action must reject its stale principal.
	func() {
		var otherGrant, primaryGrant string
		err := db.QueryRow(ctx, `INSERT INTO staff_grants(staff_id,facility_id,role,department_id,is_primary)
			SELECT staff_id,facility_id,role,$1,false FROM staff_grants
			WHERE staff_id=(SELECT id FROM staff_accounts WHERE issuer=$2 AND subject='ward') AND is_primary
			RETURNING id::text`, wrongDepartment, issuer).Scan(&otherGrant)
		if err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow(ctx, `SELECT id::text FROM staff_grants
			WHERE staff_id=(SELECT id FROM staff_accounts WHERE issuer=$1 AND subject='ward') AND is_primary`, issuer).Scan(&primaryGrant); err != nil {
			t.Fatal(err)
		}
		tx, err := db.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		digest := sessionDigest(ward)
		if _, err := tx.Exec(ctx, `UPDATE staff_sessions SET grant_id=$2::uuid WHERE token_hash=$1`, digest[:], otherGrant); err != nil {
			t.Fatal(err)
		}
		result := make(chan int, 1)
		go func() { result <- call("POST", actionPath+"accept", "", ward, "").Code }()
		deadline := time.Now().Add(5 * time.Second)
		waiting := false
		for time.Now().Before(deadline) {
			if err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock' AND query LIKE '%FOR SHARE OF a, g, s%')`).Scan(&waiting); err != nil {
				t.Fatal(err)
			}
			if waiting {
				break
			}
			select {
			case code := <-result:
				t.Fatalf("acceptance finished before assignment selection committed: %d", code)
			case <-time.After(10 * time.Millisecond):
			}
		}
		if !waiting {
			t.Fatal("acceptance did not reach the locked assignment check")
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		select {
		case code := <-result:
			if code != 401 && code != 403 {
				t.Fatalf("concurrent assignment selection: got %d, want 401 or 403", code)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("acceptance did not finish after assignment selection committed")
		}
		assertTransferLocation("reserved")
		exec(`UPDATE staff_sessions SET grant_id=$2::uuid WHERE token_hash=$1`, digest[:], primaryGrant)
		exec("DELETE FROM staff_grants WHERE id=$1::uuid", otherGrant)
	}()
	// Reverse assignment ordering: acceptance has locked the selected session
	// before another transaction changes its grant.
	func() {
		var otherGrant, primaryGrant string
		if err := db.QueryRow(ctx, `INSERT INTO staff_grants(staff_id,facility_id,role,department_id,is_primary)
			SELECT staff_id,facility_id,role,$1,false FROM staff_grants
			WHERE staff_id=(SELECT id FROM staff_accounts WHERE issuer=$2 AND subject='ward') AND is_primary RETURNING id::text`, wrongDepartment, issuer).Scan(&otherGrant); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow(ctx, `SELECT id::text FROM staff_grants WHERE staff_id=(SELECT id FROM staff_accounts WHERE issuer=$1 AND subject='ward') AND is_primary`, issuer).Scan(&primaryGrant); err != nil {
			t.Fatal(err)
		}
		blocker, err := db.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer blocker.Rollback(ctx)
		if _, err := blocker.Exec(ctx, "LOCK TABLE bed_events IN SHARE MODE"); err != nil {
			t.Fatal(err)
		}
		accepted := make(chan int, 1)
		go func() { accepted <- call("POST", actionPath+"accept", "", ward, "").Code }()
		waitForLock := func(fragment string) {
			t.Helper()
			deadline := time.Now().Add(5 * time.Second)
			for time.Now().Before(deadline) {
				var waiting bool
				if err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock' AND position($1 in query)>0)`, fragment).Scan(&waiting); err != nil {
					t.Fatal(err)
				}
				if waiting {
					return
				}
				select {
				case code := <-accepted:
					t.Fatalf("acceptance finished before event lock release: %d", code)
				case <-time.After(10 * time.Millisecond):
				}
			}
			t.Fatalf("timed out waiting for %s", fragment)
		}
		waitForLock("INSERT INTO bed_events(admission_id, bed_id, kind, staff_id)")
		digest := sessionDigest(ward)
		switched := make(chan error, 1)
		go func() {
			_, err := db.Exec(ctx, `UPDATE staff_sessions SET grant_id=$2::uuid WHERE token_hash=$1 /* reverse-order assignment selection */`, digest[:], otherGrant)
			switched <- err
		}()
		waitForLock("/* reverse-order assignment selection */")
		if err := blocker.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		select {
		case code := <-accepted:
			if code != 204 {
				t.Fatalf("acceptance before assignment selection: got %d, want 204", code)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("acceptance did not finish after event lock release")
		}
		select {
		case err := <-switched:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("assignment selection did not finish after acceptance")
		}
		assertTransferLocation("accepted")
		want(call("POST", actionPath+"place", "", ward, ""), 403)
		assertTransferLocation("accepted")
		exec(`UPDATE staff_sessions SET grant_id=$2::uuid WHERE token_hash=$1`, digest[:], primaryGrant)
		exec("DELETE FROM staff_grants WHERE id=$1::uuid", otherGrant)
		want(call("POST", actionPath+"cancel", "", manager, ""), 204)
		want(call("POST", transferPath, transferBody, manager, ""), 204)
		if err := db.QueryRow(ctx, "SELECT id FROM bed_transfers WHERE admission_id=$1 AND status='reserved'", first).Scan(&transferID); err != nil {
			t.Fatal(err)
		}
		actionPath = fmt.Sprintf("/api/admissions/%d/transfers/%d/", first, transferID)
		assertTransferLocation("reserved")
	}()
	// Ward mapping and department activity are checked under row locks. Change
	// each while acceptance is waiting, then verify no transfer state moved.
	for _, change := range []struct {
		name    string
		update  string
		restore string
		id      int64
	}{
		{"ward mapping", "UPDATE wards SET department_id=$2 WHERE id=$1", "UPDATE wards SET department_id=$2 WHERE id=$1", int64(wardID)},
		{"department activity", "UPDATE facility_departments SET active=false WHERE id=$1", "UPDATE facility_departments SET active=true WHERE id=$1", departmentID},
	} {
		t.Run(change.name, func(t *testing.T) {
			tx, err := db.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(ctx)
			if change.name == "ward mapping" {
				_, err = tx.Exec(ctx, change.update, change.id, wrongDepartment)
			} else {
				_, err = tx.Exec(ctx, change.update, change.id)
			}
			if err != nil {
				t.Fatal(err)
			}
			result := make(chan int, 1)
			go func() { result <- call("POST", actionPath+"accept", "", ward, "").Code }()
			deadline := time.Now().Add(5 * time.Second)
			waiting := false
			for time.Now().Before(deadline) {
				if err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock' AND position($1 in query)>0)`, "FOR SHARE OF w,d").Scan(&waiting); err != nil {
					t.Fatal(err)
				}
				if waiting {
					break
				}
				select {
				case code := <-result:
					t.Fatalf("acceptance finished before %s committed: %d", change.name, code)
				case <-time.After(10 * time.Millisecond):
				}
			}
			if !waiting {
				t.Fatalf("acceptance did not wait for %s", change.name)
			}
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			select {
			case code := <-result:
				if code != 403 {
					t.Fatalf("concurrent %s: got %d, want 403", change.name, code)
				}
			case <-time.After(5 * time.Second):
				t.Fatalf("acceptance did not finish after %s committed", change.name)
			}
			assertTransferLocation("reserved")
			if change.name == "ward mapping" {
				exec(change.restore, change.id, departmentID)
			} else {
				exec(change.restore, change.id)
			}
		})
	}
	// Disable the account after the initial lookup but before transactional authorization.
	// The acceptance must wait for the account update and leave the transfer reserved.
	func() {
		tx, err := db.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		if _, err := tx.Exec(ctx, `UPDATE staff_accounts SET enabled=false WHERE issuer=$1 AND subject='ward'`, issuer); err != nil {
			t.Fatal(err)
		}
		result := make(chan int, 1)
		go func() { result <- call("POST", actionPath+"accept", "", ward, "").Code }()
		deadline := time.Now().Add(5 * time.Second)
		waiting := false
		for time.Now().Before(deadline) {
			if err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock' AND query LIKE '%FOR SHARE OF a, g, s%')`).Scan(&waiting); err != nil {
				t.Fatal(err)
			}
			if waiting {
				break
			}
			select {
			case code := <-result:
				t.Fatalf("acceptance finished before account disablement committed: %d", code)
			case <-time.After(10 * time.Millisecond):
			}
		}
		if !waiting {
			t.Fatal("acceptance did not reach the locked authorization check")
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		select {
		case code := <-result:
			if code != 401 {
				t.Fatalf("concurrent account disablement: got %d, want 401", code)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("acceptance did not finish after account disablement committed")
		}
		var status string
		if err := db.QueryRow(ctx, "SELECT status FROM bed_transfers WHERE id=$1", transferID).Scan(&status); err != nil || status != "reserved" {
			t.Fatalf("concurrent account disablement changed transfer: status=%q error=%v", status, err)
		}
		assertTransferLocation("reserved")
		exec(`UPDATE staff_accounts SET enabled=true WHERE issuer=$1 AND subject='ward'`, issuer)
		// Disabling rotates the session generation; re-enabling does not revive it.
		ward = token("ward")
	}()
	// A session revoked after the initial lookup must also be rechecked under lock.
	func() {
		tx, err := db.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		digest := sessionDigest(ward)
		if _, err := tx.Exec(ctx, `UPDATE staff_sessions SET revoked_at=clock_timestamp() WHERE token_hash=$1`, digest[:]); err != nil {
			t.Fatal(err)
		}
		result := make(chan int, 1)
		go func() { result <- call("POST", actionPath+"accept", "", ward, "").Code }()
		deadline := time.Now().Add(5 * time.Second)
		waiting := false
		for time.Now().Before(deadline) {
			if err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock' AND query LIKE '%FOR SHARE OF a, g, s%')`).Scan(&waiting); err != nil {
				t.Fatal(err)
			}
			if waiting {
				break
			}
			select {
			case code := <-result:
				t.Fatalf("acceptance finished before session revocation committed: %d", code)
			case <-time.After(10 * time.Millisecond):
			}
		}
		if !waiting {
			t.Fatal("acceptance did not reach the locked session authorization check")
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		select {
		case code := <-result:
			if code != 401 {
				t.Fatalf("concurrent session revocation: got %d, want 401", code)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("acceptance did not finish after session revocation committed")
		}
		var state string
		if err := db.QueryRow(ctx, "SELECT status FROM bed_transfers WHERE id=$1", transferID).Scan(&state); err != nil || state != "reserved" {
			t.Fatalf("session revocation changed transfer: status=%q error=%v", state, err)
		}
		// Issue a fresh session; do not un-revoke a real session.
		ward = token("ward")
	}()
	// Revoking the receiving nurse's assignment must prevent accepting a pending transfer.
	exec(`UPDATE staff_grants SET active=false,is_primary=false WHERE staff_id=(SELECT id FROM staff_accounts WHERE issuer=$1 AND subject='ward')`, issuer)
	want(call("POST", actionPath+"accept", "", ward, ""), 401)
	var pendingStatus string
	if err := db.QueryRow(ctx, "SELECT status FROM bed_transfers WHERE id=$1", transferID).Scan(&pendingStatus); err != nil || pendingStatus != "reserved" {
		t.Fatalf("revoked nurse changed pending transfer: status=%q error=%v", pendingStatus, err)
	}
	exec(`UPDATE staff_grants SET active=true,is_primary=true WHERE staff_id=(SELECT id FROM staff_accounts WHERE issuer=$1 AND subject='ward')`, issuer)
	// Rebuild claims as an upgrade would, without losing the current location; reapplying is safe.
	func() {
		upgradeTx, err := db.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer upgradeTx.Rollback(ctx)
		if _, err = upgradeTx.Exec(ctx, "DELETE FROM bed_claims"); err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 2; i++ {
			if _, err = upgradeTx.Exec(ctx, schema); err != nil {
				t.Fatalf("upgrade pass %d: %v", i, err)
			}
		}
		var location int
		if err = upgradeTx.QueryRow(ctx, "SELECT bed_id FROM admissions WHERE id=$1", first).Scan(&location); err != nil || location != oxygen {
			t.Fatalf("upgrade changed location: %d %v", location, err)
		}
		var claims int
		if err = upgradeTx.QueryRow(ctx, "SELECT count(*) FROM bed_claims WHERE admission_id=$1", first).Scan(&claims); err != nil || claims != 2 {
			t.Fatalf("upgrade failed to backfill both claims: %d %v", claims, err)
		}
		// Legacy records cannot be presented as reviewed merely because the schema upgraded.
		if _, err = upgradeTx.Exec(ctx, "ALTER TABLE bed_requirement_reviews DISABLE TRIGGER bed_requirement_reviews_immutable"); err != nil {
			t.Fatal(err)
		}
		if _, err = upgradeTx.Exec(ctx, "DELETE FROM bed_requirement_reviews WHERE admission_id=$1", first); err != nil {
			t.Fatal(err)
		}
		if _, err = upgradeTx.Exec(ctx, "ALTER TABLE bed_requirement_reviews ENABLE TRIGGER bed_requirement_reviews_immutable"); err != nil {
			t.Fatal(err)
		}
		if _, err = upgradeTx.Exec(ctx, "UPDATE admissions SET requirements_verified_at=NULL,requirements_verified_by=NULL,requirements_verified_assignment=NULL,verified_capabilities=NULL WHERE id=$1", first); err != nil {
			t.Fatal(err)
		}
		if _, err = upgradeTx.Exec(ctx, schema); err != nil {
			t.Fatalf("unverified upgrade failed: %v", err)
		}
		var verified bool
		if err = upgradeTx.QueryRow(ctx, "SELECT requirements_verified_at IS NOT NULL FROM admissions WHERE id=$1", first).Scan(&verified); err != nil || verified {
			t.Fatalf("upgrade invented a review: %v %v", verified, err)
		}
	}()
	// Simulate legacy cross-table conflict without claim enforcement. Startup must fail closed.
	func() {
		upgradeTx, err := db.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer upgradeTx.Rollback(ctx)
		if _, err = upgradeTx.Exec(ctx, "ALTER TABLE admissions DISABLE TRIGGER admission_bed_claim"); err != nil {
			t.Fatal(err)
		}
		if _, err = upgradeTx.Exec(ctx, "UPDATE admissions SET status='bed_reserved',bed_id=$1 WHERE id=$2", destination, candidate); err != nil {
			t.Fatal(err)
		}
		if _, err = upgradeTx.Exec(ctx, schema); err == nil || !strings.Contains(err.Error(), "Bed claim migration found conflicting") {
			t.Fatalf("upgrade did not fail closed: %v", err)
		}
	}()
	// The shared database claim rejects cross-table conflicts even outside API handlers.
	_, claimErr := db.Exec(ctx, "UPDATE admissions SET status='bed_reserved',bed_id=$1 WHERE id=$2", destination, candidate)
	var claimPG *pgconn.PgError
	if !errors.As(claimErr, &claimPG) || claimPG.Code != "23505" || claimPG.ConstraintName != "bed_claims_pkey" {
		t.Fatalf("admission claimed transfer destination: %v", claimErr)
	}
	_, claimErr = db.Exec(ctx, "INSERT INTO bed_transfers(admission_id,destination_bed_id) VALUES($1,$2)", candidate, oxygen)
	claimPG = nil
	if !errors.As(claimErr, &claimPG) || claimPG.Code != "23505" || claimPG.ConstraintName != "bed_claims_pkey" {
		t.Fatalf("transfer claimed occupied admission bed: %v", claimErr)
	}
	var current int
	if err := db.QueryRow(ctx, "SELECT bed_id FROM admissions WHERE id=$1", first).Scan(&current); err != nil || current != oxygen {
		t.Fatalf("physical location changed before transfer: %d %v", current, err)
	}
	var overviewTransfer struct {
		Admissions []struct {
			ID           int
			PatientAlias string
			Transfer     *struct {
				BedID  int
				Status string
			}
		}
	}
	if err := json.Unmarshal([]byte(want(call("GET", "/api/beds", "", ward, ""), 200)), &overviewTransfer); err != nil {
		t.Fatal(err)
	}
	foundTransfer := false
	for _, entry := range overviewTransfer.Admissions {
		if entry.ID == first && entry.PatientAlias == "Demo Patient 9721" && entry.Transfer != nil && entry.Transfer.BedID == destination && entry.Transfer.Status == "reserved" {
			foundTransfer = true
		}
	}
	if !foundTransfer {
		t.Fatal("reserved transfer missing from overview")
	}
	// An incoming transfer must remain visible to the destination department.
	var receivingWard int
	if err := db.QueryRow(ctx, "INSERT INTO wards(name,department_id) VALUES ('Bed test receiving ward',$1) RETURNING id", wrongDepartment).Scan(&receivingWard); err != nil {
		t.Fatal(err)
	}
	exec("UPDATE beds SET ward_id=$1 WHERE id=$2", receivingWard, destination)
	exec(`UPDATE staff_grants SET department_id=$1 WHERE staff_id=(SELECT id FROM staff_accounts WHERE issuer=$2 AND subject='ward')`, wrongDepartment, issuer)
	var incoming struct {
		Admissions []struct {
			ID       int `json:"id"`
			Transfer *struct {
				BedID  int    `json:"bedId"`
				Status string `json:"status"`
			} `json:"transfer"`
		} `json:"admissions"`
	}
	if err := json.Unmarshal([]byte(want(call("GET", "/api/beds", "", ward, ""), 200)), &incoming); err != nil {
		t.Fatal(err)
	}
	visible := false
	for _, admission := range incoming.Admissions {
		if admission.ID == first {
			if admission.Transfer == nil || admission.Transfer.BedID != destination || admission.Transfer.Status != "reserved" {
				t.Fatalf("receiving department saw incorrect transfer: %+v", admission.Transfer)
			}
			visible = true
		}
	}
	if !visible {
		t.Fatal("receiving department cannot see incoming transfer")
	}
	exec(`UPDATE staff_grants SET department_id=$1 WHERE staff_id=(SELECT id FROM staff_accounts WHERE issuer=$2 AND subject='ward')`, departmentID, issuer)
	exec("UPDATE beds SET ward_id=$1 WHERE id=$2", wardID, destination)
	exec("DELETE FROM wards WHERE id=$1", receivingWard)
	want(call("POST", actionPath+"cancel", "", ward, ""), 403)
	want(call("POST", actionPath+"cancel", "", manager, ""), 204)
	if bedStatus(destination) != "ready" || bedStatus(oxygen) != "occupied" {
		t.Fatal("cancellation changed occupancy or failed to release destination")
	}
	want(call("POST", transferPath, transferBody, manager, ""), 204)
	stalePath := actionPath
	if err := db.QueryRow(ctx, "SELECT id FROM bed_transfers WHERE admission_id=$1 AND status='reserved'", first).Scan(&transferID); err != nil {
		t.Fatal(err)
	}
	actionPath = fmt.Sprintf("/api/admissions/%d/transfers/%d/", first, transferID)
	for _, action := range []string{"accept", "place"} {
		want(call("POST", stalePath+action, "", ward, ""), 409)
	}
	want(call("POST", stalePath+"cancel", "", manager, ""), 409)
	want(call("POST", actionPath+"place", "", ward, ""), 409)
	act(first, "discharge", ward, 409)
	want(call("POST", actionPath+"accept", "", manager, ""), 403)
	// Reverse ordering: block the event insert after authorization has locked the
	// session, grant, ward and department, then observe each conflicting update.
	func() {
		blocker, err := db.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer blocker.Rollback(ctx)
		if _, err := blocker.Exec(ctx, "LOCK TABLE bed_events IN SHARE MODE"); err != nil {
			t.Fatal(err)
		}
		accepted := make(chan int, 1)
		go func() { accepted <- call("POST", actionPath+"accept", "", ward, "").Code }()
		waitForLock := func(queryFragment string) {
			t.Helper()
			deadline := time.Now().Add(5 * time.Second)
			for time.Now().Before(deadline) {
				var waiting bool
				if err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock' AND position($1 in query)>0)`, queryFragment).Scan(&waiting); err != nil {
					t.Fatal(err)
				}
				if waiting {
					return
				}
				select {
				case code := <-accepted:
					t.Fatalf("acceptance finished before the event lock was released: %d", code)
				case <-time.After(10 * time.Millisecond):
				}
			}
			t.Fatalf("timed out waiting for lock: %s", queryFragment)
		}
		waitForLock("INSERT INTO bed_events(admission_id, bed_id, kind, staff_id)")
		revoked := make(chan error, 1)
		go func() {
			_, err := db.Exec(ctx, `UPDATE staff_grants SET active=false,is_primary=false WHERE staff_id=(SELECT id FROM staff_accounts WHERE issuer=$1 AND subject='ward') /* reverse-order revocation */`, issuer)
			revoked <- err
		}()
		waitForLock("/* reverse-order revocation */")
		disabled := make(chan error, 1)
		go func() {
			_, err := db.Exec(ctx, `UPDATE staff_accounts SET enabled=false WHERE issuer=$1 AND subject='ward' /* reverse-order disablement */`, issuer)
			disabled <- err
		}()
		waitForLock("/* reverse-order disablement */")
		remapped := make(chan error, 1)
		go func() {
			_, err := db.Exec(ctx, `UPDATE wards SET department_id=$2 WHERE id=$1 /* reverse-order ward mapping */`, wardID, wrongDepartment)
			remapped <- err
		}()
		waitForLock("/* reverse-order ward mapping */")
		deactivated := make(chan error, 1)
		go func() {
			_, err := db.Exec(ctx, `UPDATE facility_departments SET active=false WHERE id=$1 /* reverse-order department deactivation */`, departmentID)
			deactivated <- err
		}()
		waitForLock("/* reverse-order department deactivation */")
		if err := blocker.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		select {
		case code := <-accepted:
			if code != 204 {
				t.Fatalf("acceptance holding authorization locks: got %d, want 204", code)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("acceptance did not finish after the event lock was released")
		}
		select {
		case err := <-revoked:
			if err != nil {
				t.Fatalf("revocation after acceptance: %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("revocation did not finish after acceptance committed")
		}
		select {
		case err := <-disabled:
			if err != nil {
				t.Fatalf("account disablement after acceptance: %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("account disablement did not finish after acceptance committed")
		}
		for name, ch := range map[string]<-chan error{"ward mapping": remapped, "department deactivation": deactivated} {
			select {
			case err := <-ch:
				if err != nil {
					t.Fatalf("%s after acceptance: %v", name, err)
				}
			case <-time.After(5 * time.Second):
				t.Fatalf("%s did not finish after acceptance committed", name)
			}
		}
		exec("UPDATE facility_departments SET active=true WHERE id=$1", departmentID)
		exec("UPDATE wards SET department_id=$2 WHERE id=$1", wardID, departmentID)
		var state string
		if err := db.QueryRow(ctx, "SELECT status FROM bed_transfers WHERE id=$1", transferID).Scan(&state); err != nil || state != "accepted" {
			t.Fatalf("accepted transfer was not retained: status=%q error=%v", state, err)
		}
		assertTransferLocation("accepted")
		exec(`UPDATE staff_grants SET active=true,is_primary=true WHERE staff_id=(SELECT id FROM staff_accounts WHERE issuer=$1 AND subject='ward')`, issuer)
		// The assignment is active again, but disablement also rotated the session.
		want(call("POST", actionPath+"place", "", ward, ""), 401)
		assertTransferLocation("accepted")
		exec(`UPDATE staff_accounts SET enabled=true WHERE issuer=$1 AND subject='ward'`, issuer)
		ward = token("ward")
	}()
	// A new clinical review cancels an accepted transfer without moving the patient.
	revise(`["oxygen","monitored"]`, 5, locationVersion, ward, 204)
	if bedStatus(oxygen) != "occupied" || bedStatus(destination) != "ready" {
		t.Fatal("changing needs did not preserve location and release the destination")
	}
	want(call("POST", actionPath+"place", "", ward, ""), 409)
	want(call("POST", transferPath, transferBody, manager, ""), 409)
	revise(`["oxygen"]`, 6, locationVersion+1, ward, 204)
	if err := db.QueryRow(ctx, "SELECT reservation_version FROM admissions WHERE id=$1", first).Scan(&locationVersion); err != nil {
		t.Fatal(err)
	}
	transferBody = fmt.Sprintf(`{"bedId":%d,"reservationVersion":%d}`, destination, locationVersion)
	want(call("POST", transferPath, transferBody, manager, ""), 204)
	if err := db.QueryRow(ctx, "SELECT id FROM bed_transfers WHERE admission_id=$1 AND status='reserved'", first).Scan(&transferID); err != nil {
		t.Fatal(err)
	}
	actionPath = fmt.Sprintf("/api/admissions/%d/transfers/%d/", first, transferID)
	want(call("POST", actionPath+"accept", "", ward, ""), 204)
	var otherDept int64
	if err := db.QueryRow(ctx, "SELECT id FROM facility_departments WHERE name='Bed test other'").Scan(&otherDept); err != nil {
		t.Fatal(err)
	}
	want(call("PATCH", fmt.Sprintf("/api/wards/%d", wardID), fmt.Sprintf(`{"departmentId":%d}`, otherDept), manager, ""), 409)
	want(call("POST", actionPath+"place", "", ward, ""), 204)
	want(call("POST", handoffPath, initialHandoff, ward, ""), 409)
	var nextArrival time.Time
	if err := db.QueryRow(ctx, "SELECT placed_at FROM admissions WHERE id=$1", first).Scan(&nextArrival); err != nil {
		t.Fatal(err)
	}
	newHandoff := fmt.Sprintf(`{"bedId":%d,"placedAt":%q}`, destination, nextArrival.Format(time.RFC3339Nano))
	want(call("POST", handoffPath, newHandoff, ward, ""), 204)
	want(call("POST", fmt.Sprintf("/api/admissions/%d/discharge", first), fmt.Sprintf(`{"reservationVersion":%d}`, locationVersion), ward, ""), 409)
	want(call("POST", transferPath, transferBody, manager, ""), 409)
	if bedStatus(oxygen) != "cleaning" || bedStatus(destination) != "occupied" {
		t.Fatal("transfer did not preserve cleaning and destination occupancy")
	}
	var sourceTask int
	if err := db.QueryRow(ctx, "SELECT id FROM cleaning_tasks WHERE bed_id=$1 AND status='open'", oxygen).Scan(&sourceTask); err != nil {
		t.Fatal(err)
	}
	cleaningList := want(call("GET", "/api/cleaning", "", cleaner, ""), 200)
	if !strings.Contains(cleaningList, `"bedLabel":"A2"`) || strings.Contains(cleaningList, "Asha Rao") || strings.Contains(cleaningList, "admission") {
		t.Fatalf("cleaning worklist contains unexpected details: %s", cleaningList)
	}
	if otherList := want(call("GET", "/api/cleaning", "", otherCleaner, ""), 200); otherList != "[]\n" {
		t.Fatalf("another department saw cleaning work: %s", otherList)
	}
	// A session revoked after middleware authentication must not receive a worklist.
	func() {
		tx, err := db.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		digest := sessionDigest(cleaner)
		if _, err := tx.Exec(ctx, `UPDATE staff_sessions SET revoked_at=clock_timestamp() WHERE token_hash=$1`, digest[:]); err != nil {
			t.Fatal(err)
		}
		result := make(chan *httptest.ResponseRecorder, 1)
		go func() { result <- call("GET", "/api/cleaning", "", cleaner, "") }()
		deadline := time.Now().Add(5 * time.Second)
		waiting := false
		for time.Now().Before(deadline) {
			if err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock' AND query LIKE '%FOR SHARE OF a, g, s%')`).Scan(&waiting); err != nil {
				t.Fatal(err)
			}
			if waiting {
				break
			}
			select {
			case response := <-result:
				t.Fatalf("worklist returned before revocation committed: %d", response.Code)
			case <-time.After(10 * time.Millisecond):
			}
		}
		if !waiting {
			t.Fatal("worklist did not reach the locked authorization check")
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		select {
		case response := <-result:
			if response.Code != 401 || strings.Contains(response.Body.String(), "A2") {
				t.Fatalf("revoked session received worklist: status=%d body=%s", response.Code, response.Body)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("worklist did not finish after session revocation committed")
		}
		cleaner = token("cleaner")
	}()
	// A read that has begun using the old assignment must keep the session
	// selection stable until the worklist query has finished.
	func() {
		var alternate, primary string
		if err := db.QueryRow(ctx, `INSERT INTO staff_grants(staff_id,facility_id,role,department_id,is_primary)
			SELECT staff_id,facility_id,role,$1,false FROM staff_grants
			WHERE staff_id=(SELECT id FROM staff_accounts WHERE issuer=$2 AND subject='cleaner') AND is_primary RETURNING id::text`, wrongDepartment, issuer).Scan(&alternate); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow(ctx, `SELECT id::text FROM staff_grants WHERE staff_id=(SELECT id FROM staff_accounts WHERE issuer=$1 AND subject='cleaner') AND is_primary`, issuer).Scan(&primary); err != nil {
			t.Fatal(err)
		}
		blocker, err := db.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer blocker.Rollback(ctx)
		if _, err := blocker.Exec(ctx, "LOCK TABLE cleaning_tasks IN ACCESS EXCLUSIVE MODE"); err != nil {
			t.Fatal(err)
		}
		result := make(chan *httptest.ResponseRecorder, 1)
		go func() { result <- call("GET", "/api/cleaning", "", cleaner, "") }()
		waitForLock := func(fragment string) {
			t.Helper()
			deadline := time.Now().Add(5 * time.Second)
			for time.Now().Before(deadline) {
				var waiting bool
				if err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock' AND position($1 in query)>0)`, fragment).Scan(&waiting); err != nil {
					t.Fatal(err)
				}
				if waiting {
					return
				}
				select {
				case response := <-result:
					t.Fatalf("worklist returned before table lock release: %d", response.Code)
				case <-time.After(10 * time.Millisecond):
				}
			}
			t.Fatalf("timed out waiting for %s", fragment)
		}
		waitForLock("FROM cleaning_tasks c JOIN beds b ON b.id=c.bed_id")
		digest := sessionDigest(cleaner)
		switched := make(chan error, 1)
		go func() {
			_, err := db.Exec(ctx, `UPDATE staff_sessions SET grant_id=$2::uuid WHERE token_hash=$1 /* cleaning assignment switch */`, digest[:], alternate)
			switched <- err
		}()
		deadline := time.Now().Add(5 * time.Second)
		waiting := false
		for time.Now().Before(deadline) {
			if err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock' AND position($1 in query)>0)`, "/* cleaning assignment switch */").Scan(&waiting); err != nil {
				t.Fatal(err)
			}
			if waiting {
				break
			}
			select {
			case err := <-switched:
				if err != nil {
					t.Fatalf("assignment switch failed: %v", err)
				}
				if err := blocker.Commit(ctx); err != nil {
					t.Fatal(err)
				}
				select {
				case response := <-result:
					t.Fatalf("assignment switch committed first; stale worklist status=%d old ward disclosed=%v", response.Code, strings.Contains(response.Body.String(), "A2"))
				case <-time.After(5 * time.Second):
					t.Fatal("worklist did not finish after assignment switch and lock release")
				}
			case <-time.After(10 * time.Millisecond):
			}
		}
		if !waiting {
			t.Fatal("assignment switch did not wait for worklist read")
		}
		if err := blocker.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		select {
		case response := <-result:
			if response.Code != 200 || !strings.Contains(response.Body.String(), "A2") {
				t.Fatalf("authorized old-ward worklist returned %d: %s", response.Code, response.Body)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("worklist did not finish after table lock release")
		}
		select {
		case err := <-switched:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("assignment switch did not finish after read")
		}
		if response := want(call("GET", "/api/cleaning", "", cleaner, ""), 200); response != "[]\n" {
			t.Fatalf("new assignment saw old ward worklist: %s", response)
		}
		exec(`UPDATE staff_sessions SET grant_id=$2::uuid WHERE token_hash=$1`, digest[:], primary)
		exec("DELETE FROM staff_grants WHERE id=$1::uuid", alternate)
	}()
	var missingTask int
	if err := db.QueryRow(ctx, "SELECT coalesce(max(id),0)+1 FROM cleaning_tasks").Scan(&missingTask); err != nil {
		t.Fatal(err)
	}
	missing := want(call("POST", fmt.Sprintf("/api/cleaning/%d/complete", missingTask), "", otherCleaner, ""), 404)
	otherWard := func() string {
		return want(call("POST", fmt.Sprintf("/api/cleaning/%d/complete", sourceTask), "", otherCleaner, ""), 404)
	}
	if got := otherWard(); got != missing {
		t.Fatalf("other ward response differs from missing task: %q != %q", got, missing)
	}
	want(call("POST", fmt.Sprintf("/api/cleaning/%d/complete", sourceTask), "", manager, ""), 403)
	want(call("POST", fmt.Sprintf("/api/cleaning/%d/complete", sourceTask), "", cleaner, ""), 204)
	// Task existence and completion status remain concealed from another ward.
	if got := otherWard(); got != missing {
		t.Fatalf("completed task response differs from missing task: %q != %q", got, missing)
	}
	want(call("POST", fmt.Sprintf("/api/cleaning/%d/complete", sourceTask), "", cleaner, ""), 409)
	oxygen = destination

	// Physical discharge opens a cleaning task; the bed is not ready until it is done.
	act(first, "discharge", ward, 204)
	if bedStatus(oxygen) != "cleaning" {
		t.Fatalf("bed is %s after discharge, want cleaning", bedStatus(oxygen))
	}
	var task int
	if err := db.QueryRow(ctx, "SELECT id FROM cleaning_tasks WHERE bed_id=$1 AND status='open'", oxygen).Scan(&task); err != nil {
		t.Fatal("no cleaning task: ", err)
	}
	cleaningCandidate := adm(pid[0], "adm-5", `[]`)
	reserve(cleaningCandidate, oxygen, 409)
	if _, err := db.Exec(ctx, "UPDATE beds SET status='ready' WHERE id=$1", oxygen); err == nil {
		t.Fatal("database let a bed become ready with an open cleaning task")
	}
	want(call("POST", fmt.Sprintf("/api/cleaning/%d/complete", task), "", manager, ""), 403)
	want(call("POST", fmt.Sprintf("/api/cleaning/%d/complete", task), "", ward, ""), 204)
	if bedStatus(oxygen) != "ready" {
		t.Fatal("bed not ready after cleaning")
	}
	reserve(cleaningCandidate, oxygen, 204)

	// History exists and cannot be edited.
	var n int
	if err := db.QueryRow(ctx, "SELECT count(*) FROM bed_events WHERE admission_id=$1", first).Scan(&n); err != nil || n < 5 {
		t.Fatalf("history rows: %d %v", n, err)
	}
	if _, err := db.Exec(ctx, "UPDATE bed_events SET kind='cancelled'"); err == nil {
		t.Fatal("bed history was editable")
	}
	var overview struct {
		Wards []struct{ Beds []struct{ Status string } }
	}
	if err := json.Unmarshal([]byte(want(call("GET", "/api/beds", "", ward, ""), 200)), &overview); err != nil || len(overview.Wards) != 1 || len(overview.Wards[0].Beds) != 4 {
		t.Fatalf("overview: %v %+v", err, overview)
	}
}
