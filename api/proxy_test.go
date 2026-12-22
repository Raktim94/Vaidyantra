package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func checkProxyAccess(t *testing.T, ctx context.Context, db *pgxpool.Pool, staff app, reception, admin, instance string) {
	t.Helper()
	handler := staff.routes()
	steward := stewardSession(t, ctx, db, staff)
	call := func(method, path, body, token, key, inst string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Demo-Instance", inst)
		r.Header.Set("Idempotency-Key", key)
		if token != "" {
			r.AddCookie(staffSessionCookie(token))
			r.Header.Set("X-CSRF-Token", csrfToken(token))
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s got %d want %d: %s", method, path, w.Code, want, w.Body)
		}
		return w.Body.String()
	}
	staffCall := func(method, path, body, key string, want int) string {
		t.Helper()
		return call(method, path, body, reception, key, instance, want)
	}
	// A caregiver presents only a bearer token; no staff cookie, no patient in the request.
	bearer := func(path, token string, want int) string {
		t.Helper()
		r := httptest.NewRequest("GET", path, nil).WithContext(ctx)
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("GET %s got %d want %d: %s", path, w.Code, want, w.Body)
		}
		return w.Body.String()
	}
	register := func(body string) int {
		t.Helper()
		var p patient
		if err := json.Unmarshal([]byte(staffCall("POST", "/api/patients", body, "", 201)), &p); err != nil {
			t.Fatal(err)
		}
		return p.ID
	}
	minor := register(`{"code":"7721","fullName":"Proxy Minor One","birthDate":"2015-06-01"}`)
	sibling := register(`{"code":"7723","fullName":"Proxy Sibling Two","birthDate":"2016-07-02"}`)
	adult := register(`{"code":"7722","fullName":"Proxy Adult Three","birthDate":"1980-01-01"}`)
	undated := register(`{"code":"7725","fullName":"Proxy Undated Person"}`)
	turning := register(fmt.Sprintf(`{"code":"7726","fullName":"Proxy Turning Eighteen","birthDate":%q}`, time.Now().AddDate(-18, 0, 30).Format(time.DateOnly)))
	temporary := register(`{"code":"7727","temporary":true}`)

	// Fixture only: visits and their history without schedule triggers.
	visit := func(patient int, day int, sensitive bool) int {
		t.Helper()
		var id int
		tx, err := db.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		if _, err = tx.Exec(ctx, `SET LOCAL session_replication_role = replica`); err != nil {
			t.Fatal(err)
		}
		if err = tx.QueryRow(ctx, `INSERT INTO appointments(patient_id,service,starts_at,scheduling_policy_version,sensitive)
 SELECT $1,'general',date_trunc('day',now())+make_interval(days=>$2)+interval '10 hours',max(version),$3 FROM facility_scheduling_policies RETURNING id`, patient, day, sensitive).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if _, err = tx.Exec(ctx, `INSERT INTO appointment_events(appointment_id,status) VALUES($1,'scheduled')`, id); err != nil {
			t.Fatal(err)
		}
		if err = tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		return id
	}
	open1, open2, hidden, siblingVisit := visit(minor, 61, false), visit(minor, 62, false), visit(minor, 63, true), visit(sibling, 64, false)

	// Both children share one phone number; the number must not widen any grant.
	for i, id := range []int{minor, sibling} {
		staffCall("POST", fmt.Sprintf("/api/patients/%d/contacts", id), `{"phone":"+919800011122","relationship":"parent"}`, fmt.Sprintf("proxy-phone-%d", i), 201)
	}
	staffCall("GET", "/api/contacts/lookup?phone=%2B919800011122", "", "k", 200)

	expiry := func(d time.Duration) string { return time.Now().Add(d).UTC().Format(time.RFC3339) }
	grantBody := func(caregiver, relationship string, scopes string, exp string) string {
		return fmt.Sprintf(`{"caregiver":%q,"relationship":%q,"scopes":%s,"verificationMethod":"identity_document","verificationReference":"Synthetic ID check 0001","expiresAt":%q}`, caregiver, relationship, scopes, exp)
	}
	both := `["appointments","appointment_events"]`
	path := func(id int) string { return fmt.Sprintf("/api/patients/%d/proxy-grants", id) }
	good := grantBody("Demo Caregiver 0001", "parent", both, expiry(30*24*time.Hour))

	call("POST", path(minor), good, admin, "pg-admin", instance, 403)
	call("POST", path(minor), good, reception, "pg-other-db", "00000000-0000-0000-0000-000000000000", 409)
	for i, bad := range []string{
		grantBody("Someone", "parent", both, expiry(time.Hour)),
		grantBody("Demo Caregiver 0001", "neighbour", both, expiry(time.Hour)),
		grantBody("Demo Caregiver 0001", "parent", `[]`, expiry(time.Hour)),
		grantBody("Demo Caregiver 0001", "parent", `["records"]`, expiry(time.Hour)),
		grantBody("Demo Caregiver 0001", "parent", both, expiry(-time.Hour)),
		grantBody("Demo Caregiver 0001", "parent", both, expiry(400*24*time.Hour)),
		grantBody("Demo Caregiver 0001", "parent", both, "tomorrow"),
		strings.Replace(good, "identity_document", "phone_call", 1),
	} {
		staffCall("POST", path(minor), bad, fmt.Sprintf("pg-bad-%d", i), 400)
	}
	staffCall("POST", path(999999), good, "pg-missing", 404)
	staffCall("POST", path(temporary), good, "pg-temp", 409)
	staffCall("POST", path(undated), good, "pg-undated", 409)
	staffCall("POST", path(adult), good, "pg-adult-parent", 400)
	// Parent authority ends before the 18th birthday, not after it.
	staffCall("POST", path(turning), grantBody("Demo Caregiver 0003", "parent", both, expiry(60*24*time.Hour)), "pg-turning-long", 400)
	staffCall("POST", path(turning), grantBody("Demo Caregiver 0003", "parent", both, expiry(10*24*time.Hour)), "pg-turning-short", 201)
	// An adult relative is not bound by the minor rule.
	staffCall("POST", path(adult), grantBody("Demo Caregiver 0004", "spouse", `["appointments"]`, expiry(24*time.Hour)), "pg-adult-spouse", 201)

	created := staffCall("POST", path(minor), good, "pg-1", 201)
	var grant proxyGrant
	if err := json.Unmarshal([]byte(created), &grant); err != nil || grant.Status != "active" || grant.Version != 1 || grant.PatientID != int64(minor) {
		t.Fatalf("grant %s %v", created, err)
	}
	if replay := staffCall("POST", path(minor), good, "pg-1", 200); replay != created {
		t.Fatal("grant replay changed")
	}
	staffCall("POST", path(minor), strings.Replace(good, "0001", "0002", 1), "pg-1", 409)
	staffCall("POST", path(minor), good, "pg-dup", 409)
	sib := staffCall("POST", path(sibling), grantBody("Demo Caregiver 0002", "guardian", `["appointments"]`, expiry(24*time.Hour)), "pg-sib", 201)
	var sibGrant proxyGrant
	if err := json.Unmarshal([]byte(sib), &sibGrant); err != nil {
		t.Fatal(err)
	}

	issue := func(g proxyGrant, scope string, want int) string {
		t.Helper()
		body := staffCall("POST", fmt.Sprintf("/api/proxy-grants/%d/access-tokens", g.ID), fmt.Sprintf(`{"scope":%q}`, scope), "", want)
		if want != 201 {
			return ""
		}
		var out struct{ Token string }
		if err := json.Unmarshal([]byte(body), &out); err != nil || len(out.Token) < 40 {
			t.Fatalf("token %s %v", body, err)
		}
		return out.Token
	}
	call("POST", fmt.Sprintf("/api/proxy-grants/%d/access-tokens", grant.ID), `{"scope":"appointments"}`, admin, "", instance, 403)
	issue(grant, "records", 400)
	issue(sibGrant, "appointment_events", 403)
	token := issue(grant, "appointments", 201)
	siblingToken := issue(sibGrant, "appointments", 201)

	list := "/api/proxy-access/appointments"
	bearer(list, "", 401)
	bearer(list, "not-a-token", 401)
	seen := bearer(list, token, 200)
	if !strings.Contains(seen, fmt.Sprintf(`"id":%d,`, open1)) || !strings.Contains(seen, fmt.Sprintf(`"id":%d,`, open2)) ||
		strings.Contains(seen, fmt.Sprintf(`"id":%d,`, hidden)) || strings.Contains(seen, fmt.Sprintf(`"id":%d,`, siblingVisit)) {
		t.Fatalf("caregiver view wrong: %s", seen)
	}
	if other := bearer(list, siblingToken, 200); !strings.Contains(other, fmt.Sprintf(`"id":%d,`, siblingVisit)) || strings.Contains(other, fmt.Sprintf(`"id":%d,`, open1)) {
		t.Fatalf("sibling view wrong: %s", other)
	}
	// A token is scoped: the appointments token cannot read appointment history.
	eventsPath := func(id int) string { return fmt.Sprintf("/api/proxy-access/appointments/%d/events", id) }
	bearer(eventsPath(open1), token, 401)
	eventsToken := issue(grant, "appointment_events", 201)
	if body := bearer(eventsPath(open1), eventsToken, 200); !strings.Contains(body, `"status":"scheduled"`) {
		t.Fatalf("history %s", body)
	}
	bearer(eventsPath(hidden), eventsToken, 404)
	bearer(eventsPath(siblingVisit), eventsToken, 404)
	bearer(list, eventsToken, 401)

	// Marking a visit sensitive hides it from the next request; unmarking restores it.
	call("POST", fmt.Sprintf("/api/appointments/%d/sensitivity", open2), `{"sensitive":true}`, admin, "", instance, 403)
	staffCall("POST", fmt.Sprintf("/api/appointments/%d/sensitivity", open2), `{}`, "", 400)
	staffCall("POST", "/api/appointments/999999/sensitivity", `{"sensitive":true}`, "", 404)
	staffCall("POST", fmt.Sprintf("/api/appointments/%d/sensitivity", open2), `{"sensitive":true}`, "", 200)
	if seen = bearer(list, token, 200); strings.Contains(seen, fmt.Sprintf(`"id":%d,`, open2)) {
		t.Fatalf("sensitive visit still visible: %s", seen)
	}
	staffCall("POST", fmt.Sprintf("/api/appointments/%d/sensitivity", open2), `{"sensitive":false}`, "", 403) // only a steward can clear it
	call("POST", fmt.Sprintf("/api/appointments/%d/sensitivity", open2), `{"sensitive":false}`, steward, "", instance, 200)
	bearer(list, token, 200)

	// Disputed guardianship: suspension blocks at once and a reinstated grant needs a new token.
	act := func(g proxyGrant, body, key string, want int) string {
		t.Helper()
		return staffCall("POST", fmt.Sprintf("/api/proxy-grants/%d/actions", g.ID), body, key, want)
	}
	act(grant, `{"action":"suspend","reason":"x"}`, "", 400)
	act(grant, `{"action":"delete","reason":"x"}`, "pa-bad", 400)
	act(grant, `{"action":"suspend","reason":"  "}`, "pa-blank", 400)
	call("POST", fmt.Sprintf("/api/proxy-grants/%d/actions", grant.ID), `{"action":"suspend","reason":"x"}`, admin, "pa-admin", instance, 403)
	staffCall("POST", "/api/proxy-grants/999999/actions", `{"action":"suspend","reason":"x"}`, "pa-missing", 404)
	suspended := act(grant, `{"action":"suspend","reason":"Other guardian disputes custody."}`, "pa-1", 201)
	if replay := act(grant, `{"action":"suspend","reason":"Other guardian disputes custody."}`, "pa-1", 200); replay != suspended {
		t.Fatal("suspend replay changed")
	}
	act(grant, `{"action":"suspend","reason":"changed"}`, "pa-1", 409)
	act(grant, `{"action":"suspend","reason":"again"}`, "pa-2", 409)
	bearer(list, token, 401)
	issue(grant, "appointments", 409)
	act(grant, `{"action":"reinstate","reason":"Court confirmed custody."}`, "pa-3", 403) // a dispute is resolved by a steward
	staffCall("GET", fmt.Sprintf("/api/proxy-grants/%d/events", grant.ID), "", "", 200)
	call("POST", fmt.Sprintf("/api/proxy-grants/%d/actions", grant.ID), `{"action":"reinstate","reason":"Court confirmed custody."}`, steward, "pa-3", instance, 201)
	bearer(list, token, 401) // the version changed, so the earlier token stays dead
	token = issue(grant, "appointments", 201)
	bearer(list, token, 200)

	// Phone sharing never lends access: the sibling's token still sees only the sibling.
	if other := bearer(list, siblingToken, 200); strings.Contains(other, fmt.Sprintf(`"id":%d,`, open1)) {
		t.Fatalf("shared phone widened access: %s", other)
	}

	// Revocation is final and immediate.
	act(grant, `{"action":"revoke","reason":"Authority withdrawn."}`, "pa-4", 201)
	bearer(list, token, 401)
	issue(grant, "appointments", 409)
	act(grant, `{"action":"revoke","reason":"again"}`, "pa-5", 409)
	call("POST", fmt.Sprintf("/api/proxy-grants/%d/actions", grant.ID), `{"action":"reinstate","reason":"again"}`, steward, "pa-6", instance, 409)
	var live int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM proxy_access_tokens WHERE grant_id=$1`, grant.ID).Scan(&live); err != nil || live != 0 {
		t.Fatalf("tokens survived revocation: %d %v", live, err)
	}
	var events []struct {
		Version int
		Action  string
	}
	if err := json.Unmarshal([]byte(staffCall("GET", fmt.Sprintf("/api/proxy-grants/%d/events", grant.ID), "", "", 200)), &events); err != nil || len(events) != 4 ||
		events[0].Action != "granted" || events[1].Action != "suspended" || events[2].Action != "reinstated" || events[3].Action != "revoked" || events[3].Version != 4 {
		t.Fatalf("history %v %v", events, err)
	}
	// A revoked grant leaves room for a fresh, separately recorded grant.
	staffCall("POST", path(minor), good, "pg-2", 201)
	var grants []proxyGrant
	if err := json.Unmarshal([]byte(staffCall("GET", path(minor), "", "", 200)), &grants); err != nil || len(grants) != 2 || grants[0].Status != "revoked" || grants[1].Status != "active" {
		t.Fatalf("grants %v %v", grants, err)
	}

	// Expiry is enforced on every request. Fixture only: age the grant without its guard trigger.
	expired := issue(sibGrant, "appointments", 201)
	bearer(list, expired, 200)
	age := func(query string, args ...any) {
		t.Helper()
		tx, err := db.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		if _, err = tx.Exec(ctx, `SET LOCAL session_replication_role = replica`); err != nil {
			t.Fatal(err)
		}
		if _, err = tx.Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
		if err = tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
	age(`UPDATE proxy_grants SET granted_at=now()-interval '2 days',expires_at=now()-interval '1 day' WHERE id=$1`, sibGrant.ID)
	bearer(list, expired, 401)
	issue(sibGrant, "appointments", 409)

	// Age transition: correcting the birth date to an adult ends parent access at once.
	var turningGrants []proxyGrant
	if err := json.Unmarshal([]byte(staffCall("GET", path(turning), "", "", 200)), &turningGrants); err != nil || len(turningGrants) != 1 {
		t.Fatalf("turning grants %v %v", turningGrants, err)
	}
	turningGrant := turningGrants[0]
	turningToken := issue(turningGrant, "appointments", 201)
	bearer(list, turningToken, 200)
	var prior string
	if err := db.QueryRow(ctx, `SELECT birth_date::text FROM patients WHERE id=$1`, turning).Scan(&prior); err != nil {
		t.Fatal(err)
	}
	staffCall("POST", fmt.Sprintf("/api/patients/%d/birth-date", turning), fmt.Sprintf(`{"birthDate":"1990-01-01","reason":"Corrected from the passport.","expectedPrior":%q}`, prior), "pg-birth", 201)
	bearer(list, turningToken, 401)
	issue(turningGrant, "appointments", 409)

	// The ledger is append-only and grant terms cannot be edited in place.
	for _, stmt := range []string{
		`UPDATE proxy_grants SET scopes=ARRAY['appointments'] WHERE id=%d`,
		`UPDATE proxy_grants SET expires_at=expires_at+interval '30 days' WHERE id=%d`,
		`UPDATE proxy_grants SET revoked_at=NULL,version=version+1 WHERE id=%d`,
		`DELETE FROM proxy_grants WHERE id=%d`,
		`UPDATE proxy_grant_events SET reason='x' WHERE grant_id=%d`,
		`DELETE FROM proxy_grant_events WHERE grant_id=%d`,
	} {
		if _, err := db.Exec(ctx, fmt.Sprintf(stmt, grant.ID)); err == nil {
			t.Fatalf("history changed: %s", stmt)
		}
	}
	var audited int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM staff_reception_audit WHERE action LIKE 'proxy.%'`).Scan(&audited); err != nil || audited < 10 {
		t.Fatalf("proxy audit rows %d %v", audited, err)
	}
}
