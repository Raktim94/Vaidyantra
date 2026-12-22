package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestDoctorDepartmentAccess(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("requires disposable PostgreSQL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(schema)
	const issuer = "https://doctor-department.invalid"
	defer func() {
		exec(`ALTER TABLE patient_reconciliations DISABLE TRIGGER immutable_patient_reconciliations`)
		exec(`DELETE FROM patient_reconciliations WHERE temporary_patient_id IN (SELECT id FROM patients WHERE alias='Demo Patient 9974')`)
		exec(`ALTER TABLE patient_reconciliations ENABLE TRIGGER immutable_patient_reconciliations`)
		exec(`ALTER TABLE visit_notes DISABLE TRIGGER immutable_visit_notes`)
		exec(`DELETE FROM visit_notes WHERE appointment_id IN (SELECT id FROM appointments WHERE patient_id IN (SELECT id FROM patients WHERE alias IN ('Demo Patient 9973','Demo Patient 9974')))`)
		exec(`ALTER TABLE visit_notes ENABLE TRIGGER immutable_visit_notes`)
		exec(`DELETE FROM lab_orders WHERE appointment_id IN (SELECT id FROM appointments WHERE patient_id IN (SELECT id FROM patients WHERE alias IN ('Demo Patient 9973','Demo Patient 9974')))`)
		exec(`DELETE FROM staff_reception_audit WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer=$1)`, issuer)
		exec(`DELETE FROM staff_grants WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer=$1)`, issuer)
		exec(`DELETE FROM staff_accounts WHERE issuer=$1`, issuer)
		exec(`DELETE FROM appointments WHERE patient_id IN (SELECT id FROM patients WHERE alias IN ('Demo Patient 9973','Demo Patient 9974'))`)
		exec(`DELETE FROM patients WHERE alias IN ('Demo Patient 9973','Demo Patient 9974')`)
		exec(`DELETE FROM facility_departments WHERE name LIKE 'Doctor Scope Fixture %'`)
	}()
	var first, second int64
	if err := db.QueryRow(ctx, `INSERT INTO facility_departments(facility_id,name,kind) SELECT id,'Doctor Scope Fixture One','outpatient' FROM staff_facility WHERE singleton RETURNING id`).Scan(&first); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `INSERT INTO facility_departments(facility_id,name,kind) SELECT id,'Doctor Scope Fixture Two','outpatient' FROM staff_facility WHERE singleton RETURNING id`).Scan(&second); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO staff_accounts(issuer,subject) VALUES ($1,'one'),($1,'two'),($1,'unassigned'),($1,'nurse')`, issuer)
	exec(`INSERT INTO staff_grants(staff_id,facility_id,role,department_id) SELECT a.id,f.id,CASE WHEN a.subject='nurse' THEN 'nurse' ELSE 'doctor' END,CASE a.subject WHEN 'one' THEN $2::bigint WHEN 'nurse' THEN $2::bigint WHEN 'two' THEN $3::bigint ELSE NULL END FROM staff_accounts a CROSS JOIN staff_facility f WHERE a.issuer=$1`, issuer, first, second)
	exec(`INSERT INTO patients(alias) VALUES ('Demo Patient 9973')`)
	var v1, v2, v3, v4 int64
	makeVisit := func(clock string, department any) int64 {
		t.Helper()
		var id int64
		err := db.QueryRow(ctx, `INSERT INTO appointments(patient_id,service,starts_at,status,scheduling_policy_version,department_id) SELECT id,'general',$1::timestamptz,'handed_off',1,$2 FROM patients WHERE alias='Demo Patient 9973' RETURNING id`, "2031-03-04 "+clock+":00+05:30", department).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	v1 = makeVisit("10:00", first)
	v2 = makeVisit("11:00", second)
	v3 = makeVisit("12:00", nil)
	v4 = makeVisit("13:00", first)
	var nurseToday, nurseOther, nurseScheduled int64
	today := time.Now().UTC().Format(time.DateOnly)
	for _, item := range []struct {
		department   int64
		status, hour string
		dest         *int64
	}{{first, "handed_off", "10:00", &nurseToday}, {second, "handed_off", "11:00", &nurseOther}, {first, "scheduled", "12:00", &nurseScheduled}} {
		if err := db.QueryRow(ctx, `INSERT INTO appointments(patient_id,service,starts_at,status,scheduling_policy_version,department_id) SELECT id,'general',$1::timestamptz,$2,1,$3 FROM patients WHERE alias='Demo Patient 9973' RETURNING id`, today+" "+item.hour+":00+00", item.status, item.department).Scan(item.dest); err != nil {
			t.Fatal(err)
		}
	}
	var instance string
	if err := db.QueryRow(ctx, `SELECT id::text FROM demo_instance WHERE singleton`).Scan(&instance); err != nil {
		t.Fatal(err)
	}
	a := app{db: db, zone: time.UTC, staffAccess: true}
	handler := demoBoundary(a.routes())
	issue := func(subject string) string {
		t.Helper()
		token, err := a.createStaffSession(ctx, issuer, subject)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	one, two, unassigned, nurse := issue("one"), issue("two"), issue("unassigned"), issue("nurse")
	call := func(method, path, body, token, key string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, "http://localhost:8080"+path, strings.NewReader(body)).WithContext(ctx)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Demo-Instance", instance)
		r.Header.Set("Idempotency-Key", key)
		if token != "" {
			r.AddCookie(staffSessionCookie(token))
			r.Header.Set("X-CSRF-Token", csrfToken(token))
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s got %d want %d: %s", method, path, w.Code, want, w.Body.String())
		}
		return w.Body.String()
	}
	note := func(id int64) string { return "/api/appointments/" + strconv.FormatInt(id, 10) + "/visit-note" }
	call("GET", "/api/patients", "", one, "", http.StatusForbidden)
	call("POST", "/api/patients/search", `{"query":"Demo"}`, one, "", http.StatusForbidden)
	call("GET", "/api/dashboard", "", one, "", http.StatusForbidden)
	call("GET", "/api/tasks", "", one, "", http.StatusForbidden)
	call("GET", "/api/patients", "", nurse, "", http.StatusForbidden)
	call("GET", "/api/dashboard", "", nurse, "", http.StatusForbidden)
	clock := call("GET", "/api/facility-clock", "", nurse, "", http.StatusOK)
	if !strings.Contains(clock, `"today":`) || !strings.Contains(clock, `"timeZone":`) || strings.Contains(clock, `"capacity":`) {
		t.Fatalf("facility clock exposed unexpected data: %s", clock)
	}
	call("GET", "/api/scheduling-policy", "", nurse, "", http.StatusForbidden)
	call("GET", "/api/queue-policy", "", nurse, "", http.StatusForbidden)
	call("GET", "/api/outpatient-queue", "", nurse, "", http.StatusForbidden)
	call("GET", note(v1), "", nurse, "", http.StatusForbidden)
	call("POST", note(v1), `{"body":"Not allowed"}`, nurse, "", http.StatusForbidden)
	call("POST", "/api/appointments/"+strconv.FormatInt(v1, 10)+"/lab-orders", `{"testCode":"cbc"}`, nurse, "", http.StatusForbidden)
	order := func(id int64) string { return "/api/appointments/" + strconv.FormatInt(id, 10) + "/lab-orders" }
	call("POST", note(v1), `{"body":"Synthetic note"}`, one, "scope-note", http.StatusCreated)
	var attributed bool
	if err := db.QueryRow(ctx, `SELECT audit.grant_id=g.id FROM staff_reception_audit audit JOIN staff_grants g ON g.staff_id=audit.staff_id WHERE audit.action='visit_note.signed' AND audit.record_id=$1 AND g.is_primary`, v1).Scan(&attributed); err != nil || !attributed {
		t.Fatalf("note audit did not capture the selected grant: %v", err)
	}
	history := func(id int64) string { return "/api/appointments/" + strconv.FormatInt(id, 10) + "/visit-history" }
	call("POST", note(v2), `{"body":"Other department note"}`, two, "other-scope-note", http.StatusCreated)
	call("GET", history(v4), "", two, "", http.StatusForbidden)
	body := call("GET", history(v4), "", one, "", http.StatusOK)
	if !strings.Contains(body, "Synthetic note") || strings.Contains(body, "Other department note") {
		t.Fatalf("history department scope: %s", body)
	}
	if body := call("GET", history(v4)+"?offset=1", "", one, "", http.StatusOK); body != "[]\n" {
		t.Fatalf("notes second page: %s", body)
	}
	call("GET", history(v4)+"?offset=-1", "", one, "", http.StatusBadRequest)
	call("GET", history(v4)+"?offset=1", "", two, "", http.StatusForbidden)
	call("GET", note(v1), "", two, "", http.StatusForbidden)
	call("POST", note(v1), `{"body":"Synthetic note"}`, two, "scope-note-2", http.StatusForbidden)
	call("POST", order(v1), `{"testCode":"cbc"}`, two, "", http.StatusForbidden)
	call("POST", order(v1), `{"testCode":"cbc"}`, one, "", http.StatusCreated)
	// Completed results from earlier visits stay within the patient's outpatient department.
	exec(`INSERT INTO lab_orders(appointment_id,test_code,status,result,ordered_by,collected_by,collected_at,resulted_by,resulted_at)
 SELECT $1,'cbc','resulted','Earlier synthetic result',id,id,now(),id,now() FROM staff_accounts WHERE issuer=$2 AND subject='one'`, v1, issuer)
	exec(`INSERT INTO lab_orders(appointment_id,test_code,status,result,ordered_by,collected_by,collected_at,resulted_by,resulted_at)
 SELECT $1,'cbc','resulted','Other department result',id,id,now(),id,now() FROM staff_accounts WHERE issuer=$2 AND subject='two'`, v2, issuer)
	priorResults := "/api/appointments/" + strconv.FormatInt(v4, 10) + "/prior-lab-results"
	call("GET", priorResults, "", "", "", http.StatusUnauthorized)
	call("GET", priorResults, "", two, "", http.StatusForbidden)
	results := call("GET", priorResults, "", one, "", http.StatusOK)
	var resultRows []struct {
		Result string `json:"result"`
	}
	if err := json.Unmarshal([]byte(results), &resultRows); err != nil || len(resultRows) != 1 || resultRows[0].Result != "Earlier synthetic result" {
		t.Fatalf("prior results scope: %s", results)
	}
	if body := call("GET", priorResults+"?offset=1", "", one, "", http.StatusOK); body != "[]\n" {
		t.Fatalf("prior results second page: %s", body)
	}
	call("GET", priorResults+"?offset=-1", "", one, "", http.StatusBadRequest)
	call("GET", priorResults+"?offset=1", "", two, "", http.StatusForbidden)
	// Linked history is visible only after review, retains its source chart, and
	// remains subject to the same department and role restrictions.
	exec(`INSERT INTO patients(alias,is_temporary) VALUES ('Demo Patient 9974',true)`)
	var linkedVisit, laterLinkedVisit int64
	if err := db.QueryRow(ctx, `INSERT INTO appointments(patient_id,service,starts_at,status,scheduling_policy_version,department_id)
 SELECT id,'general',timestamptz '2031-03-04 09:00:00+05:30','handed_off',1,$1 FROM patients WHERE alias='Demo Patient 9974' RETURNING id`, first).Scan(&linkedVisit); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `INSERT INTO appointments(patient_id,service,starts_at,status,scheduling_policy_version,department_id)
 SELECT id,'general',timestamptz '2031-03-04 14:00:00+05:30','handed_off',1,$1 FROM patients WHERE alias='Demo Patient 9974' RETURNING id`, first).Scan(&laterLinkedVisit); err != nil {
		t.Fatal(err)
	}
	call("POST", note(linkedVisit), `{"body":"Linked synthetic note"}`, one, "linked-note", http.StatusCreated)
	exec(`INSERT INTO lab_orders(appointment_id,test_code,status,result,ordered_by,collected_by,collected_at,resulted_by,resulted_at)
 SELECT $1,'cbc','resulted','Linked synthetic result',id,id,now(),id,now() FROM staff_accounts WHERE issuer=$2 AND subject='one'`, linkedVisit, issuer)
	if body := call("GET", history(v4), "", one, "", http.StatusOK); strings.Contains(body, "Linked synthetic note") {
		t.Fatalf("unlinked chart exposed: %s", body)
	}
	if body := call("GET", priorResults, "", one, "", http.StatusOK); strings.Contains(body, "Linked synthetic result") {
		t.Fatalf("unlinked result exposed: %s", body)
	}
	linkedResults := "/api/appointments/" + strconv.FormatInt(laterLinkedVisit, 10) + "/prior-lab-results"
	if body := call("GET", history(laterLinkedVisit), "", one, "", http.StatusOK); strings.Contains(body, "Synthetic note\"") {
		t.Fatalf("unlinked permanent chart exposed: %s", body)
	}
	if body := call("GET", linkedResults, "", one, "", http.StatusOK); strings.Contains(body, "Earlier synthetic result") {
		t.Fatalf("unlinked permanent result exposed: %s", body)
	}
	exec(`INSERT INTO patient_reconciliations(temporary_patient_id,target_patient_id,reason,staff_id,instance_id,request_key)
 SELECT temp.id,target.id,'Reviewed fixture',s.id,d.id,'linked-history' FROM patients temp,patients target,staff_accounts s,demo_instance d
 WHERE temp.alias='Demo Patient 9974' AND target.alias='Demo Patient 9973' AND s.issuer=$1 AND s.subject='one'`, issuer)
	for _, check := range []struct{ path, content string }{{history(v4), "Linked synthetic note"}, {priorResults, "Linked synthetic result"}} {
		body := call("GET", check.path, "", one, "", http.StatusOK)
		if !strings.Contains(body, check.content) || !strings.Contains(body, `"sourceChart":"Demo Patient 9974"`) {
			t.Fatalf("linked history missing source: %s", body)
		}
		call("GET", check.path, "", two, "", http.StatusForbidden)
		call("GET", check.path, "", nurse, "", http.StatusForbidden)
	}
	for _, check := range []struct{ path, content string }{{history(laterLinkedVisit), "Synthetic note"}, {linkedResults, "Earlier synthetic result"}} {
		body := call("GET", check.path, "", one, "", http.StatusOK)
		if !strings.Contains(body, check.content) || !strings.Contains(body, `"sourceChart":"Demo Patient 9973"`) || strings.Contains(body, "Other department") {
			t.Fatalf("permanent chart history missing or outside department: %s", body)
		}
		call("GET", check.path, "", two, "", http.StatusForbidden)
		call("GET", check.path, "", nurse, "", http.StatusForbidden)
	}
	if body := call("GET", "/api/lab/orders", "", two, "", http.StatusOK); strings.Contains(body, `"appointmentId":`+strconv.FormatInt(v1, 10)) {
		t.Fatalf("other department lab order exposed: %s", body)
	}
	for _, check := range []struct {
		token       string
		want, avoid int64
	}{{one, v1, v2}, {two, v2, v1}, {unassigned, v3, v1}} {
		body := call("GET", "/api/appointments?date=2031-03-04", "", check.token, "", http.StatusOK)
		if !strings.Contains(body, `"id":`+strconv.FormatInt(check.want, 10)+",") || strings.Contains(body, `"id":`+strconv.FormatInt(check.avoid, 10)+",") {
			t.Fatalf("department appointment scope: %s", body)
		}
	}
	call("GET", "/api/appointments?date=2031-03-04", "", nurse, "", http.StatusForbidden)
	if body := call("GET", "/api/appointments?date="+today, "", nurse, "", http.StatusOK); !strings.Contains(body, `"id":`+strconv.FormatInt(nurseToday, 10)+",") || strings.Contains(body, `"id":`+strconv.FormatInt(nurseOther, 10)+",") || strings.Contains(body, `"id":`+strconv.FormatInt(nurseScheduled, 10)+",") {
		t.Fatalf("nurse handoff scope: %s", body)
	}
	call("GET", "/api/appointments/"+strconv.FormatInt(v1, 10)+"/events?instance="+instance, "", nurse, "", http.StatusForbidden)
	call("GET", "/api/appointments/"+strconv.FormatInt(v2, 10)+"/events?instance="+instance, "", nurse, "", http.StatusForbidden)
	// One person can hold different assignments without combining role and department.
	var receptionistSecond, doctorSecond, otherGrant string
	if err := db.QueryRow(ctx, `INSERT INTO staff_grants(staff_id,facility_id,role,department_id,is_primary) SELECT a.id,f.id,'receptionist',$2,false FROM staff_accounts a CROSS JOIN staff_facility f WHERE a.issuer=$1 AND a.subject='one' RETURNING id::text`, issuer, second).Scan(&receptionistSecond); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `INSERT INTO staff_grants(staff_id,facility_id,role,department_id,is_primary) SELECT a.id,f.id,'doctor',$2,false FROM staff_accounts a CROSS JOIN staff_facility f WHERE a.issuer=$1 AND a.subject='one' RETURNING id::text`, issuer, second).Scan(&doctorSecond); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `SELECT g.id::text FROM staff_grants g JOIN staff_accounts a ON a.id=g.staff_id WHERE a.issuer=$1 AND a.subject='two'`, issuer).Scan(&otherGrant); err != nil {
		t.Fatal(err)
	}
	var people []staffEntry
	if err := json.Unmarshal([]byte(call("GET", "/api/staff/directory", "", one, "", http.StatusOK)), &people); err != nil {
		t.Fatal(err)
	}
	var personID string
	if err := db.QueryRow(ctx, `SELECT id::text FROM staff_accounts WHERE issuer=$1 AND subject='one'`, issuer).Scan(&personID); err != nil {
		t.Fatal(err)
	}
	eligibleCount := 0
	for _, person := range people {
		if person.StaffID == personID && person.CanReceiveTasks {
			eligibleCount++
		}
	}
	if eligibleCount != 1 {
		t.Fatal("a secondary receptionist must appear once as eligible in the directory")
	}
	call("POST", "/api/staff/assignments/select", `{"id":"`+otherGrant+`"}`, one, "", http.StatusNotFound)
	call("GET", note(v2), "", one, "", http.StatusForbidden) // receptionist's other department does not widen doctor access
	call("POST", "/api/staff/assignments/select", `{"id":"`+receptionistSecond+`"}`, one, "", http.StatusNoContent)
	call("GET", note(v2), "", one, "", http.StatusForbidden) // selected receptionist has no clinical permission
	call("POST", "/api/staff/assignments/select", `{"id":"`+doctorSecond+`"}`, one, "", http.StatusNoContent)
	call("GET", note(v2), "", one, "", http.StatusOK)
	call("GET", note(v1), "", one, "", http.StatusForbidden)
	staleRequest := httptest.NewRequest("POST", "http://localhost/", nil).WithContext(ctx)
	staleRequest.AddCookie(staffSessionCookie(one))
	oldPrincipal, _, err := a.staffSession(staleRequest)
	if err != nil {
		t.Fatal(err)
	}
	var primary string
	if err = db.QueryRow(ctx, `SELECT g.id::text FROM staff_grants g JOIN staff_accounts a ON a.id=g.staff_id WHERE a.issuer=$1 AND a.subject='one' AND g.is_primary`, issuer).Scan(&primary); err != nil {
		t.Fatal(err)
	}
	call("POST", "/api/staff/assignments/select", `{"id":"`+primary+`"}`, one, "", http.StatusNoContent)
	staleTx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	staleRequest = staleRequest.WithContext(context.WithValue(ctx, staffPrincipalKey{}, oldPrincipal))
	if a.authorizeStaffWrite(httptest.NewRecorder(), staleRequest, staleTx, clinicalWrite) {
		t.Fatal("a write started under the previous assignment was authorized")
	}
	_ = staleTx.Rollback(ctx)
	call("POST", "/api/staff/assignments/select", `{"id":"`+doctorSecond+`"}`, one, "", http.StatusNoContent)
	// A governed write holds its selected grant stable until it finishes.
	writeTx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", "http://localhost/", nil).WithContext(ctx)
	r.AddCookie(staffSessionCookie(one))
	if _, _, err = readStaffSession(r, writeTx, true); err != nil {
		t.Fatal(err)
	}
	retireTx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = retireTx.Exec(ctx, `SET LOCAL lock_timeout='150ms'`); err != nil {
		t.Fatal(err)
	}
	if _, err = retireTx.Exec(ctx, `UPDATE staff_grants SET active=false WHERE id=$1::text::uuid`, doctorSecond); err == nil {
		t.Fatal("retirement must wait for a governed write")
	}
	_ = retireTx.Rollback(ctx)
	if err = writeTx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	exec(`UPDATE staff_grants SET active=false WHERE id=$1::text::uuid`, doctorSecond)
	call("GET", "/api/staff/session", "", one, "", http.StatusUnauthorized)
	one = issue("one") // new session starts with the primary assignment
	// A grant change takes effect for an already issued session.
	exec(`UPDATE staff_grants SET department_id=$2 WHERE is_primary AND staff_id=(SELECT id FROM staff_accounts WHERE issuer=$1 AND subject='one')`, issuer, second)
	call("GET", note(v1), "", one, "", http.StatusForbidden)
	anonymous := demoBoundary((app{db: db, zone: time.UTC}).routes())
	request := httptest.NewRequest("GET", "http://localhost:8080"+note(v1), nil)
	response := httptest.NewRecorder()
	anonymous.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("anonymous note status %d", response.Code)
	}
}
