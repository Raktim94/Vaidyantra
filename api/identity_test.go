package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func checkPatientAmendments(t *testing.T, ctx context.Context, db *pgxpool.Pool, staff app, reception, admin, instance string) {
	t.Helper()
	handler := staff.routes()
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
	var id int
	if err := db.QueryRow(ctx, `SELECT id FROM patients ORDER BY id LIMIT 1`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/patients/%d/birth-date", id)
	history := fmt.Sprintf("/api/patients/%d/amendments", id)
	first := `{"birthDate":"1990-02-03","reason":"Entered from the registration form."}`

	call("POST", path, first, admin, "birth-admin", instance, 403)
	call("POST", path, first, reception, "birth-other-db", "00000000-0000-0000-0000-000000000000", 409)
	for _, bad := range []string{
		`{"birthDate":"1990-02-30","reason":"x"}`,
		`{"birthDate":"1899-12-31","reason":"x"}`,
		`{"birthDate":"2999-01-01","reason":"x"}`,
		`{"birthDate":"1990-02-03","reason":"  "}`,
	} {
		call("POST", path, bad, reception, "birth-bad", instance, 400)
	}
	call("POST", "/api/patients/999999/birth-date", first, reception, "birth-missing", instance, 404)

	created := call("POST", path, first, reception, "birth-1", instance, 201)
	if replay := call("POST", path, first, reception, "birth-1", instance, 200); replay != created {
		t.Fatal("amendment replay changed")
	}
	call("POST", path, `{"birthDate":"1990-02-04","reason":"Entered from the registration form."}`, reception, "birth-1", instance, 409)
	call("POST", path, `{"birthDate":"1990-02-03","reason":"Entered from the registration form.","expectedPrior":"1980-01-01"}`, reception, "birth-1", instance, 409)
	// A stale form still showing "no birth date" cannot overwrite the recorded value.
	call("POST", path, `{"birthDate":"1991-01-01","reason":"Stale screen."}`, reception, "birth-stale", instance, 409)
	call("POST", path, `{"birthDate":"1990-02-03","reason":"Same.","expectedPrior":"1990-02-03"}`, reception, "birth-same", instance, 400)

	fix := `{"birthDate":"1990-03-02","reason":"Day and month were transposed on the form.","expectedPrior":"1990-02-03"}`
	call("POST", path, fix, reception, "birth-2", instance, 201)
	call("POST", path, fix, reception, "birth-3", instance, 409) // prior value no longer matches

	var view struct {
		BirthDate  *string
		Amendments []patientAmendment
	}
	if err := json.Unmarshal([]byte(call("GET", history, "", reception, "unused", instance, 200)), &view); err != nil {
		t.Fatal(err)
	}
	if view.BirthDate == nil || *view.BirthDate != "1990-03-02" || len(view.Amendments) != 2 {
		t.Fatalf("wrong history: %+v", view)
	}
	if view.Amendments[0].PriorValue != nil || view.Amendments[1].PriorValue == nil || *view.Amendments[1].PriorValue != "1990-02-03" {
		t.Fatalf("prior values were not preserved: %+v", view.Amendments)
	}
	var actor string
	if err := db.QueryRow(ctx, `SELECT id::text FROM staff_accounts WHERE issuer='https://schedule-fixture.invalid' AND subject='reception'`).Scan(&actor); err != nil {
		t.Fatal(err)
	}
	if view.Amendments[1].ActorID != actor || view.Amendments[1].Reason == "" {
		t.Fatalf("actor or reason missing: %+v", view.Amendments[1])
	}
	if _, err := db.Exec(ctx, `UPDATE patient_amendments SET reason='edited'`); err == nil {
		t.Fatal("amendment history must be immutable")
	}
}

func checkNearMatchRegistration(t *testing.T, ctx context.Context, db *pgxpool.Pool, staff app, reception, instance string) {
	t.Helper()
	handler := staff.routes()
	request := 0
	post := func(body string, want int) string {
		t.Helper()
		r := httptest.NewRequest("POST", "/api/patients", strings.NewReader(body)).WithContext(ctx)
		request++
		r.Header.Set("Idempotency-Key", fmt.Sprintf("near-match-%d", request))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Demo-Instance", instance)
		r.AddCookie(staffSessionCookie(reception))
		r.Header.Set("X-CSRF-Token", csrfToken(reception))
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("POST /api/patients %s got %d want %d: %s", body, w.Code, want, w.Body)
		}
		return w.Body.String()
	}
	// A name with no letters cannot be compared meaningfully and must not
	// bypass review by normalizing to an empty name key.
	post(`{"code":"7798","fullName":"---"}`, 400)
	post(`{"code":"7798","fullName":"1234"}`, 400)
	// The server, not only the registration form, enforces the temporary-chart
	// choice when the patient's name is unknown.
	post(`{"code":"7798"}`, 400)
	post(`{"code":"7798","fullName":null}`, 400)
	// Simulate a code-only registration committed before the staff policy was
	// tightened. A retry must return the original chart, never create another.
	legacyPayload, err := json.Marshal(struct {
		Code                       string
		Name, BirthDate            *string
		ConfirmDistinct, Temporary bool
	}{Code: "7797"})
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(legacyPayload)
	var legacyID int
	if err := db.QueryRow(ctx, `INSERT INTO patients(alias) VALUES('Demo Patient 7797') RETURNING id`).Scan(&legacyID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO patient_registration_requests(instance_id,staff_id,request_key,payload_hash,patient_id)
 SELECT $1::uuid,id,'legacy-unnamed',$2,$3 FROM staff_accounts WHERE issuer='https://schedule-fixture.invalid' AND subject='reception'`, instance, hex.EncodeToString(hash[:]), legacyID); err != nil {
		t.Fatal(err)
	}
	legacyRequest := httptest.NewRequest("POST", "/api/patients", strings.NewReader(`{"code":"7797"}`)).WithContext(ctx)
	legacyRequest.Header.Set("Content-Type", "application/json")
	legacyRequest.Header.Set("Demo-Instance", instance)
	legacyRequest.Header.Set("Idempotency-Key", "legacy-unnamed")
	legacyRequest.AddCookie(staffSessionCookie(reception))
	legacyRequest.Header.Set("X-CSRF-Token", csrfToken(reception))
	legacyResponse := httptest.NewRecorder()
	handler.ServeHTTP(legacyResponse, legacyRequest)
	var legacy patient
	if legacyResponse.Code != 200 || json.Unmarshal(legacyResponse.Body.Bytes(), &legacy) != nil || legacy.ID != legacyID {
		t.Fatalf("committed registration was not replayed: %d %s", legacyResponse.Code, legacyResponse.Body)
	}
	count := func() (n int) {
		if err := db.QueryRow(ctx, `SELECT count(*) FROM patients`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return
	}
	post(`{"code":"7701","fullName":"  Asha   Rao ","birthDate":"2015-06-01"}`, 201)
	before := count()
	// Same name in different case/spacing is flagged and nothing is created.
	review := post(`{"code":"7702","fullName":"asha rao"}`, 409)
	if !strings.Contains(review, "Demo Patient 7701") || count() != before {
		t.Fatalf("near match not reviewed or chart created: %s", review)
	}
	// Same first name and birth date (a possible twin or typo) is flagged too.
	post(`{"code":"7702","fullName":"Asha Rau","birthDate":"2015-06-01"}`, 409)
	// Even identical names and birth dates do not establish that twins are the
	// same person. Nor does an absent birth date permit an automatic merge.
	for _, body := range []string{
		`{"code":"7702","fullName":"Asha Rao","birthDate":"2015-06-01"}`,
		`{"code":"7702","fullName":"Asha Rao"}`,
	} {
		result := post(body, 409)
		if !strings.Contains(result, "Demo Patient 7701") || count() != before {
			t.Fatalf("matching identity must require review without creating a chart: %s", result)
		}
	}
	// Alternative Roman spellings are review candidates, not identity proof.
	post(`{"code":"7894","fullName":"Meera Das"}`, 201)
	beforeVariant := count()
	variant := post(`{"code":"7895","fullName":"Mira Das"}`, 409)
	if !strings.Contains(variant, "Demo Patient 7894") || count() != beforeVariant {
		t.Fatalf("spelling variant did not require review: %s", variant)
	}
	// A cross-script spelling is also a review candidate, not authorization to
	// combine the charts. The JSON escapes keep the fixture independent of the
	// source file encoding.
	crossScript := post(`{"code":"7895","fullName":"\u09ae\u09c0\u09b0\u09be \u09a6\u09be\u09b8"}`, 409)
	if !strings.Contains(crossScript, "Demo Patient 7894") || count() != beforeVariant {
		t.Fatalf("cross-script match did not require review: %s", crossScript)
	}
	before = beforeVariant
	// Adjacent transposition also requires review, even without a birth date.
	transposed := post(`{"code":"7702","fullName":"Ahsa Rao"}`, 409)
	if !strings.Contains(transposed, "Demo Patient 7701") || count() != before {
		t.Fatalf("transposed name did not prompt review without creating a chart: %s", transposed)
	}
	// A reviewer can confirm the exact reviewed set: two charts, never merged.
	var firstReview struct {
		Candidates []struct {
			ID int `json:"id"`
		} `json:"candidates"`
		ReviewToken string `json:"reviewToken"`
	}
	if err := json.Unmarshal([]byte(review), &firstReview); err != nil {
		t.Fatal(err)
	}
	separate := fmt.Sprintf(`{"code":"7702","fullName":"asha rao","confirmDistinct":true,"distinctReason":"Confirmed a different birth date","reviewToken":%q,"reviewAfter":%d}`, firstReview.ReviewToken, firstReview.Candidates[len(firstReview.Candidates)-1].ID)
	post(strings.Replace(separate, "Confirmed a different birth date", "", 1), 400)
	// The limit is in UTF-8 bytes, not Unicode characters. Rejecting an
	// overlong attestation must not create a chart or consume the review.
	post(strings.Replace(separate, "Confirmed a different birth date", strings.Repeat("é", 251), 1), 400)
	if count() != before {
		t.Fatal("invalid review reason created a patient")
	}
	post(separate, 201)
	var reason string
	if err := db.QueryRow(ctx, `SELECT q.distinct_reason FROM patient_registration_requests q JOIN patients p ON p.id=q.patient_id WHERE p.alias='Demo Patient 7702'`).Scan(&reason); err != nil || reason != "Confirmed a different birth date" {
		t.Fatalf("missing separate registration reason: %q, %v", reason, err)
	}
	var createdID int
	if err := db.QueryRow(ctx, `SELECT id FROM patients WHERE alias='Demo Patient 7702'`).Scan(&createdID); err != nil {
		t.Fatal(err)
	}
	read := httptest.NewRequest("GET", fmt.Sprintf("/api/patients/%d/amendments", createdID), nil).WithContext(ctx)
	read.AddCookie(staffSessionCookie(reception))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, read)
	var history struct {
		RegistrationReview *registrationReview `json:"registrationReview"`
	}
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &history) != nil || history.RegistrationReview == nil {
		t.Fatalf("registration review not available: %d %s", response.Code, response.Body)
	}
	if len(history.RegistrationReview.CandidateIDs) != 1 || int(history.RegistrationReview.CandidateIDs[0]) != firstReview.Candidates[0].ID || history.RegistrationReview.Reason != reason || history.RegistrationReview.ActorID == "" || history.RegistrationReview.RecordedAt.IsZero() {
		t.Fatalf("incorrect registration review: %+v", history.RegistrationReview)
	}
	if _, err := db.Exec(ctx, `UPDATE patient_registration_requests SET reviewed_patient_ids=ARRAY[]::integer[] WHERE patient_id=$1`, createdID); err == nil {
		t.Fatal("registration review must be immutable")
	}
	steward := stewardSession(t, ctx, db, staff)
	reviewPath := fmt.Sprintf("/api/patients/%d/registration-review", createdID)
	reviewCall := func(token, key, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", reviewPath, strings.NewReader(body)).WithContext(ctx)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Demo-Instance", instance)
		r.Header.Set("Idempotency-Key", key)
		r.AddCookie(staffSessionCookie(token))
		r.Header.Set("X-CSRF-Token", csrfToken(token))
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	decision := `{"decision":"distinct","reason":"Compared the two charts"}`
	if w := reviewCall(reception, "review-denied", decision); w.Code != 403 {
		t.Fatalf("reception review: %d %s", w.Code, w.Body)
	}
	if w := reviewCall(steward, "review-invalid", `{"decision":"merge","reason":"x"}`); w.Code != 400 {
		t.Fatalf("invalid decision: %d %s", w.Code, w.Body)
	}
	first := reviewCall(steward, "review-one", decision)
	if first.Code != 201 {
		t.Fatalf("steward review: %d %s", first.Code, first.Body)
	}
	if w := reviewCall(steward, "review-one", decision); w.Code != 200 || w.Body.String() != first.Body.String() {
		t.Fatalf("review replay: %d %s", w.Code, w.Body)
	}
	if w := reviewCall(steward, "review-one", `{"decision":"needs_investigation","reason":"Compared the two charts"}`); w.Code != 409 {
		t.Fatalf("changed replay: %d %s", w.Code, w.Body)
	}
	if w := reviewCall(steward, "review-another", decision); w.Code != 409 {
		t.Fatalf("second decision: %d %s", w.Code, w.Body)
	}
	if _, err := db.Exec(ctx, `UPDATE patient_registration_steward_reviews SET reason='edited' WHERE patient_id=$1`, createdID); err == nil {
		t.Fatal("steward decision must be immutable")
	}
	// Pages are complete before confirmation; a changed match set restarts review.
	func() {
		defer func() {
			if _, err := db.Exec(ctx, `DELETE FROM patients WHERE full_name = 'Common Test Name' AND alias <> 'Demo Patient 7815'`); err != nil {
				t.Errorf("remove synthetic match fixtures: %v", err)
			}
		}()
		for i := 0; i < 11; i++ {
			if _, err := db.Exec(ctx, `INSERT INTO patients(alias, full_name) VALUES ($1, 'Common Test Name')`, fmt.Sprintf("Demo Patient %04d", 7800+i)); err != nil {
				t.Fatal(err)
			}
		}
		fixtureCount := count()
		type page struct {
			Candidates []struct {
				ID int `json:"id"`
			} `json:"candidates"`
			ReviewToken string `json:"reviewToken"`
			More        bool   `json:"moreMatches"`
			Restarted   bool   `json:"restarted"`
		}
		parse := func(body string) (p page) {
			t.Helper()
			if err := json.Unmarshal([]byte(body), &p); err != nil {
				t.Fatal(err)
			}
			return
		}
		first := parse(post(`{"code":"7815","fullName":"Common Test Name"}`, 409))
		if !first.More || len(first.Candidates) != 10 || count() != fixtureCount {
			t.Fatal("first page incomplete or chart created")
		}
		cursor := first.Candidates[len(first.Candidates)-1].ID
		premature := fmt.Sprintf(`{"code":"7815","fullName":"Common Test Name","confirmDistinct":true,"distinctReason":"Confirmed a different birth date","reviewToken":%q,"reviewAfter":%d}`, first.ReviewToken, cursor)
		second := parse(post(premature, 409))
		if second.More || len(second.Candidates) != 1 {
			t.Fatal("last page not returned")
		}
		last := second.Candidates[0].ID
		skipped := parse(post(fmt.Sprintf(`{"code":"7815","fullName":"Common Test Name","confirmDistinct":true,"distinctReason":"Confirmed a different birth date","reviewToken":%q,"reviewAfter":%d}`, first.ReviewToken, last), 409))
		if !skipped.Restarted {
			t.Fatal("first-page token accepted for a later cursor")
		}
		if _, err := db.Exec(ctx, `INSERT INTO patients(alias, full_name) VALUES ('Demo Patient 7811', 'Common Test Name')`); err != nil {
			t.Fatal(err)
		}
		stale := fmt.Sprintf(`{"code":"7815","fullName":"Common Test Name","confirmDistinct":true,"distinctReason":"Confirmed a different birth date","reviewToken":%q,"reviewAfter":%d}`, second.ReviewToken, last)
		restarted := parse(post(stale, 409))
		if !restarted.Restarted || !restarted.More || len(restarted.Candidates) != 10 {
			t.Fatal("changed set did not restart")
		}
		cursor = restarted.Candidates[len(restarted.Candidates)-1].ID
		second = parse(post(fmt.Sprintf(`{"code":"7815","fullName":"Common Test Name","reviewToken":%q,"reviewAfter":%d}`, restarted.ReviewToken, cursor), 409))
		if second.More || len(second.Candidates) != 2 {
			t.Fatal("last page incomplete")
		}
		last = second.Candidates[len(second.Candidates)-1].ID
		post(fmt.Sprintf(`{"code":"7815","fullName":"Common Test Name","confirmDistinct":true,"distinctReason":"Confirmed a different birth date","reviewToken":%q,"reviewAfter":%d}`, second.ReviewToken, last), 201)
		var reviewed int
		if err := db.QueryRow(ctx, `SELECT cardinality(q.reviewed_patient_ids) FROM patient_registration_requests q JOIN patients p ON p.id=q.patient_id WHERE p.alias='Demo Patient 7815'`).Scan(&reviewed); err != nil || reviewed != 12 {
			t.Fatalf("review must retain all pages: count %d, error %v", reviewed, err)
		}
	}()

	// Unrelated people and explicitly temporary unnamed charts are accepted.
	post(`{"code":"7703","fullName":"Imran Qureshi","birthDate":"2015-06-01"}`, 201)
	post(`{"code":"7704","temporary":true}`, 201)
	post(`{"code":"7705","fullName":"   "}`, 400)
	post(`{"code":"7705","fullName":"Zed","birthDate":"2999-01-01"}`, 400)
	// Retrying a committed registration returns its original patient and rejects key reuse.
	keyed := func(body string, want int) string {
		t.Helper()
		r := httptest.NewRequest("POST", "/api/patients", strings.NewReader(body)).WithContext(ctx)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Idempotency-Key", "registration-retry")
		r.AddCookie(staffSessionCookie(reception))
		r.Header.Set("X-CSRF-Token", csrfToken(reception))
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("keyed registration got %d want %d: %s", w.Code, want, w.Body)
		}
		return w.Body.String()
	}
	stale := httptest.NewRequest("POST", "/api/patients", strings.NewReader(`{"code":"7708"}`)).WithContext(ctx)
	stale.Header.Set("Content-Type", "application/json")
	stale.Header.Set("Demo-Instance", "00000000-0000-0000-0000-000000000000")
	stale.AddCookie(staffSessionCookie(reception))
	stale.Header.Set("X-CSRF-Token", csrfToken(reception))
	staleResponse := httptest.NewRecorder()
	handler.ServeHTTP(staleResponse, stale)
	if staleResponse.Code != 409 {
		t.Fatalf("stale registration instance got %d", staleResponse.Code)
	}
	created := keyed(`{"code":"7706","fullName":"Retry Test"}`, 201)
	if replay := keyed(`{"code":"7706","fullName":"Retry Test"}`, 200); replay != created {
		t.Fatal("registration replay changed")
	}
	keyed(`{"code":"7707","fullName":"Retry Test"}`, 409)
	if count() != before+5 {
		t.Fatalf("unexpected patient count %d", count())
	}
}

func checkSharedPhoneContacts(t *testing.T, ctx context.Context, db *pgxpool.Pool, staff app, reception, admin, instance string) {
	t.Helper()
	handler := staff.routes()
	call := func(method, path, body, token, key string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Demo-Instance", instance)
		r.Header.Set("Idempotency-Key", key)
		r.AddCookie(staffSessionCookie(token))
		r.Header.Set("X-CSRF-Token", csrfToken(token))
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s got %d want %d: %s", method, path, w.Code, want, w.Body)
		}
		return w.Body.String()
	}
	var parent, child int
	if err := db.QueryRow(ctx, `SELECT id FROM patients WHERE alias='Demo Patient 7701'`).Scan(&parent); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `SELECT id FROM patients WHERE alias='Demo Patient 7703'`).Scan(&child); err != nil {
		t.Fatal(err)
	}
	add := func(id int, phone, rel, key string, want int) string {
		return call("POST", fmt.Sprintf("/api/patients/%d/contacts", id), fmt.Sprintf(`{"phone":%q,"relationship":%q}`, phone, rel), reception, key, want)
	}
	add(parent, "+91 98765-43210", "admin-denied", "c-bad-rel", 400)
	add(parent, "12345", "self", "c-short", 400)
	add(parent, "98765abc10", "self", "c-letters", 400)
	call("POST", fmt.Sprintf("/api/patients/%d/contacts", parent), `{"phone":"+919876543210","relationship":"self"}`, admin, "c-admin", 403)
	call("POST", "/api/patients/999999/contacts", `{"phone":"+919876543210","relationship":"self"}`, reception, "c-missing", 404)

	first := add(parent, "+91 98765-43210", "self", "c-1", 201)
	if replay := add(parent, "+919876543210", "self", "c-1", 200); replay != first {
		t.Fatal("contact replay changed")
	}
	add(parent, "+919876543210", "parent", "c-1", 409)
	add(parent, "(+91) 98765 43210", "self", "c-dup", 409)
	// A relative may share the same number without gaining access to the other chart.
	add(child, "+919876543210", "parent", "c-2", 201)

	var lookup struct {
		Shared     bool
		Candidates []struct {
			ID    int
			Alias string
		}
	}
	raw := call("GET", "/api/contacts/lookup?phone=%2B91-98765-43210", "", reception, "unused", 200)
	if err := json.Unmarshal([]byte(raw), &lookup); err != nil {
		t.Fatal(err)
	}
	if !lookup.Shared || len(lookup.Candidates) != 2 {
		t.Fatalf("shared number must list every patient: %s", raw)
	}
	// Knowing a family phone number is not a staff session and cannot be used
	// to look up candidates or open either relative's chart.
	for _, path := range []string{
		"/api/contacts/lookup?phone=%2B919876543210",
		fmt.Sprintf("/api/patients/%d/amendments", parent),
		fmt.Sprintf("/api/patients/%d/amendments", child),
	} {
		r := httptest.NewRequest("GET", path, nil).WithContext(ctx)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != 401 {
			t.Fatalf("unauthenticated shared-phone access to %s: got %d: %s", path, w.Code, w.Body)
		}
	}
	search := call("POST", "/api/patients/search", `{"query":"+919876543210"}`, reception, "unused", 200)
	var results []struct {
		ID       int     `json:"id"`
		FullName *string `json:"fullName"`
	}
	if err := json.Unmarshal([]byte(search), &results); err != nil || len(results) != 2 {
		t.Fatalf("shared phone search must return both candidates: %s (%v)", search, err)
	}
	for _, candidate := range results {
		if candidate.FullName != nil || (candidate.ID != parent && candidate.ID != child) {
			t.Fatalf("phone search exposed a name or unexpected chart: %s", search)
		}
	}
	// Search results hide names for shared numbers, but an authorized staff
	// member opening a specific chart must see that chart's identity.
	var opened struct {
		FullName *string `json:"fullName"`
	}
	chart := call("GET", fmt.Sprintf("/api/patients/%d/amendments", parent), "", reception, "unused", 200)
	if err := json.Unmarshal([]byte(chart), &opened); err != nil || opened.FullName == nil || *opened.FullName != "Asha Rao" {
		t.Fatalf("opened chart must contain its recorded name: %s (%v)", chart, err)
	}
	for _, banned := range []string{"appointment", "birth", "reason", "status"} {
		if strings.Contains(strings.ToLower(raw), banned) {
			t.Fatalf("lookup exposed chart data (%s): %s", banned, raw)
		}
	}
	call("GET", "/api/contacts/lookup?phone=abc", "", reception, "unused", 400)
	if none := call("GET", "/api/contacts/lookup?phone=%2B15550001111", "", reception, "unused", 200); !strings.Contains(none, `"candidates":[]`) {
		t.Fatalf("unknown number should list nobody: %s", none)
	}
	if list := call("GET", fmt.Sprintf("/api/patients/%d/contacts", child), "", reception, "unused", 200); strings.Count(list, `"phone"`) != 1 {
		t.Fatalf("contacts leaked across charts: %s", list)
	}
	if _, err := db.Exec(ctx, `DELETE FROM patient_contacts`); err == nil {
		t.Fatal("contact history must be immutable")
	}

	// Remove or replace a number: one immutable event, nothing deleted.
	var firstContact patientContact
	if err := json.Unmarshal([]byte(first), &firstContact); err != nil {
		t.Fatal(err)
	}
	retire := func(contact int64, patient int, body, key string, want int) string {
		return call("POST", fmt.Sprintf("/api/patients/%d/contacts/%d/retire", patient, contact), body, reception, key, want)
	}
	retire(firstContact.ID, parent, `{"reason":""}`, "r-empty", 400)
	retire(firstContact.ID, parent, `{"reason":"x","replacementPhone":"12","replacementRelationship":"self"}`, "r-short", 400)
	retire(firstContact.ID, parent, `{"reason":"x","replacementPhone":"+919800000099","replacementRelationship":"pet"}`, "r-rel", 400)
	retire(firstContact.ID, child, `{"reason":"wrong chart"}`, "r-wrong-patient", 404)
	retire(firstContact.ID+9999, parent, `{"reason":"gone"}`, "r-missing", 404)
	call("POST", fmt.Sprintf("/api/patients/%d/contacts/%d/retire", parent, firstContact.ID), `{"reason":"x"}`, admin, "r-admin", 403)
	// A replacement equal to a number already current is refused and changes nothing.
	add(parent, "+919800000077", "spouse", "c-3", 201)
	retire(firstContact.ID, parent, `{"reason":"changed number","replacementPhone":"+91 98000-00077","replacementRelationship":"self"}`, "r-dup", 409)
	done := retire(firstContact.ID, parent, `{"reason":"changed number","replacementPhone":"+91 98000-00088","replacementRelationship":"self"}`, "r-1", 201)
	if !strings.Contains(done, `"status":"replaced"`) || !strings.Contains(done, `"phone":"+919800000088"`) || !strings.Contains(done, `"reason":"changed number"`) {
		t.Fatalf("replacement not shown: %s", done)
	}
	if replay := retire(firstContact.ID, parent, `{"reason":"changed number","replacementPhone":"+919800000088","replacementRelationship":"self"}`, "r-1", 200); replay != done {
		t.Fatal("retirement replay changed")
	}
	retire(firstContact.ID, parent, `{"reason":"other reason"}`, "r-1", 409)
	retire(firstContact.ID, parent, `{"reason":"again"}`, "r-2", 409)
	// The retired number no longer finds the chart; the shared relative's chart remains.
	after := call("GET", "/api/contacts/lookup?phone=%2B919876543210", "", reception, "unused", 200)
	if strings.Contains(after, fmt.Sprintf(`"id":%d,`, parent)) || !strings.Contains(after, fmt.Sprintf(`"id":%d,`, child)) || strings.Contains(after, `"shared":true`) {
		t.Fatalf("retired number still identifies the chart: %s", after)
	}
	if found := call("GET", "/api/contacts/lookup?phone=%2B919800000088", "", reception, "unused", 200); !strings.Contains(found, fmt.Sprintf(`"id":%d,`, parent)) {
		t.Fatalf("replacement not found: %s", found)
	}
	// The record keeps every number with its status.
	history := call("GET", fmt.Sprintf("/api/patients/%d/contacts", parent), "", reception, "unused", 200)
	if strings.Count(history, `"status":"current"`) != 2 || strings.Count(history, `"status":"replaced"`) != 1 {
		t.Fatalf("history should keep the replaced number: %s", history)
	}
	// Removal without a replacement, then the same number can be recorded again.
	var spouse patientContact
	retire(firstContact.ID, parent, `{"reason":"x"}`, "r-3", 409)
	list := call("GET", fmt.Sprintf("/api/patients/%d/contacts", parent), "", reception, "unused", 200)
	var all []patientContact
	if err := json.Unmarshal([]byte(list), &all); err != nil {
		t.Fatal(err)
	}
	for _, c := range all {
		if c.Phone == "+919800000077" {
			spouse = c
		}
	}
	if rm := retire(spouse.ID, parent, `{"reason":"number belongs to someone else"}`, "r-4", 201); !strings.Contains(rm, `"status":"removed"`) || !strings.Contains(rm, `"replacement":null`) {
		t.Fatalf("removal not shown: %s", rm)
	}
	add(parent, "+919800000077", "spouse", "c-4", 201)
	if _, err := db.Exec(ctx, `UPDATE patient_contact_events SET reason='edited' WHERE contact_id=$1`, firstContact.ID); err == nil {
		t.Fatal("contact events must be immutable")
	}
}

func checkTemporaryReconciliation(t *testing.T, ctx context.Context, db *pgxpool.Pool, staff app, reception, admin, instance string) {
	t.Helper()
	handler := staff.routes()
	steward := stewardSession(t, ctx, db, staff)
	call := func(method, path, body, token, key string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Demo-Instance", instance)
		r.Header.Set("Idempotency-Key", key)
		r.AddCookie(staffSessionCookie(token))
		r.Header.Set("X-CSRF-Token", csrfToken(token))
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s got %d want %d: %s", method, path, w.Code, want, w.Body)
		}
		return w.Body.String()
	}
	register := func(code string, temporary bool) (id int) {
		t.Helper()
		body := fmt.Sprintf(`{"code":%q,"temporary":%t}`, code, temporary)
		if !temporary {
			// Permanent registrations require a name; use distinct synthetic
			// names so this fixture does not enter the near-match workflow.
			name := "Identity Target Alpha"
			if code == "7716" {
				name = "Unrelated Person Zulu"
			}
			body = fmt.Sprintf(`{"code":%q,"fullName":%q}`, code, name)
		}
		var p patient
		if err := json.Unmarshal([]byte(call("POST", "/api/patients", body, reception, "", 201)), &p); err != nil {
			t.Fatal(err)
		}
		return p.ID
	}
	temp, other, real := register("7711", true), register("7713", true), register("7712", false)
	// Both insertion triggers must wait for reconciliation's patient-row lock.
	// Otherwise a booking could check for a link before it commits and then
	// create a new reference on the superseded chart.
	lockTx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer lockTx.Rollback(ctx)
	if _, err := lockTx.Exec(ctx, `SELECT id FROM patients WHERE id=$1 FOR UPDATE`, other); err != nil {
		t.Fatal(err)
	}
	for _, insert := range []string{
		`INSERT INTO appointments(patient_id,service,starts_at,scheduling_policy_version) SELECT $1,'general',now()+interval '42 days',max(version) FROM facility_scheduling_policies`,
		`INSERT INTO booking_holds(patient_id,service,starts_at,scheduling_policy_version,expires_at,request_key) SELECT $1,'general',now()+interval '42 days',max(version),now()+interval '5 minutes','identity-lock-test' FROM facility_scheduling_policies`,
	} {
		attempt, err := db.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = attempt.Exec(ctx, `SET LOCAL lock_timeout = '100ms'`); err != nil {
			attempt.Rollback(ctx)
			t.Fatal(err)
		}
		_, err = attempt.Exec(ctx, insert, other)
		attempt.Rollback(ctx)
		var lockErr *pgconn.PgError
		if !errors.As(err, &lockErr) || lockErr.Code != "55P03" {
			t.Fatalf("booking did not wait for reconciliation lock: %v", err)
		}
	}
	if err := lockTx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	var visit int
	fixture, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Fixture only: place a visit on the temporary chart without schedule triggers.
	if _, err = fixture.Exec(ctx, `SET LOCAL session_replication_role = replica`); err != nil {
		t.Fatal(err)
	}
	if err = fixture.QueryRow(ctx, `INSERT INTO appointments(patient_id,service,starts_at,scheduling_policy_version)
 SELECT $1,'general',date_trunc('day',now())+interval '40 days 10 hours',max(version) FROM facility_scheduling_policies RETURNING id`, temp).Scan(&visit); err != nil {
		t.Fatal(err)
	}
	if err = fixture.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	var waitlistID int64
	if err := db.QueryRow(ctx, `INSERT INTO waitlist_entries(patient_id,service,day,request_key) VALUES($1,'general',current_date+40,'identity-preview-waitlist') RETURNING id`, temp).Scan(&waitlistID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec(ctx, `DELETE FROM waitlist_entries WHERE id=$1`, waitlistID) })
	path := fmt.Sprintf("/api/patients/%d/reconcile", temp)
	body := fmt.Sprintf(`{"targetPatientId":%d,"identityReviewed":true,"reason":"Identified from photo ID at the desk."}`, real)
	previewPath := fmt.Sprintf("/api/patients/%d/reconciliation-preview?target=%d", temp, real)
	call("GET", previewPath, "", reception, "", 403)
	call("GET", previewPath, "", admin, "", 403)
	call("GET", fmt.Sprintf("/api/patients/%d/reconciliation-preview?target=%d", temp, temp), "", steward, "", 400)
	call("GET", fmt.Sprintf("/api/patients/%d/reconciliation-preview?target=999999", temp), "", steward, "", 404)
	var preview struct {
		Source struct {
			ID          int  `json:"id"`
			Temporary   bool `json:"temporary"`
			Visits      int  `json:"visits"`
			LabOrders   int  `json:"labOrders"`
			LabResults  int  `json:"labResults"`
			SignedNotes int  `json:"signedNotes"`
			Attachments int  `json:"attachments"`
			Admissions  int  `json:"admissions"`
			Waitlist    int  `json:"waitlistEntries"`
			Wristbands  int  `json:"wristbands"`
		} `json:"source"`
		Target struct {
			ID            int  `json:"id"`
			Temporary     bool `json:"temporary"`
			LinkedSources int  `json:"linkedSources"`
		} `json:"target"`
	}
	if err := json.Unmarshal([]byte(call("GET", previewPath, "", steward, "", 200)), &preview); err != nil {
		t.Fatal(err)
	}
	if preview.Source.ID != temp || !preview.Source.Temporary || preview.Source.Visits != 1 || preview.Source.LabOrders != 0 || preview.Source.LabResults != 0 || preview.Source.SignedNotes != 0 || preview.Source.Attachments != 0 || preview.Source.Admissions != 0 || preview.Source.Waitlist != 1 || preview.Source.Wristbands != 0 || preview.Target.ID != real || preview.Target.Temporary {
		t.Fatalf("unexpected reconciliation preview: %+v", preview)
	}

	call("POST", path, fmt.Sprintf(`{"targetPatientId":%d,"reason":"identified"}`, real), steward, "rec-no-review", 400)
	call("POST", path, body, reception, "rec-receptionist", 403)
	call("POST", path, body, admin, "rec-admin", 403)
	call("POST", path, fmt.Sprintf(`{"targetPatientId":%d,"identityReviewed":true,"reason":"x"}`, temp), steward, "rec-self", 400)
	call("POST", path, fmt.Sprintf(`{"targetPatientId":%d,"identityReviewed":true,"reason":"  "}`, real), steward, "rec-blank", 400)
	call("POST", path, `{"targetPatientId":999999,"identityReviewed":true,"reason":"x"}`, steward, "rec-missing", 404)
	call("POST", path, fmt.Sprintf(`{"targetPatientId":%d,"identityReviewed":true,"reason":"x"}`, other), steward, "rec-temp-target", 409)
	call("POST", fmt.Sprintf("/api/patients/%d/reconcile", real), fmt.Sprintf(`{"targetPatientId":%d,"identityReviewed":true,"reason":"x"}`, temp), steward, "rec-real-source", 409)

	first := call("POST", path, body, steward, "rec-1", 201)
	var subsequentPreview struct {
		Target struct {
			LinkedSources int `json:"linkedSources"`
		} `json:"target"`
	}
	if err := json.Unmarshal([]byte(call("GET", fmt.Sprintf("/api/patients/%d/reconciliation-preview?target=%d", other, real), "", steward, "", 200)), &subsequentPreview); err != nil {
		t.Fatal(err)
	}
	if subsequentPreview.Target.LinkedSources != 1 {
		t.Fatalf("preview omitted existing linked chart: %+v", subsequentPreview)
	}
	var reviewRecorded bool
	if err := db.QueryRow(ctx, `SELECT identity_reviewed_at IS NOT NULL FROM patient_reconciliations WHERE temporary_patient_id=$1`, temp).Scan(&reviewRecorded); err != nil || !reviewRecorded {
		t.Fatalf("identity review attestation missing: %v", err)
	}
	if replay := call("POST", path, body, steward, "rec-1", 200); replay != first {
		t.Fatal("reconciliation replay changed")
	}
	call("POST", path, strings.Replace(body, "photo ID", "passport", 1), steward, "rec-1", 409)
	call("POST", path, body, steward, "rec-2", 409) // already reconciled

	// The same key used concurrently for different chart pairs must result in
	// one recorded link and one conflict, never a uniqueness-error response.
	raceA, raceB := register("7714", true), register("7715", true)
	raceTarget := register("7716", false)
	start := make(chan struct{})
	results := make(chan int, 2)
	for _, source := range []int{raceA, raceB} {
		go func(source int) {
			<-start
			request := httptest.NewRequest("POST", fmt.Sprintf("/api/patients/%d/reconcile", source), strings.NewReader(fmt.Sprintf(`{"targetPatientId":%d,"identityReviewed":true,"reason":"reviewed"}`, raceTarget))).WithContext(ctx)
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Demo-Instance", instance)
			request.Header.Set("Idempotency-Key", "rec-race")
			request.Header.Set("X-CSRF-Token", csrfToken(steward))
			request.AddCookie(staffSessionCookie(steward))
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			results <- response.Code
		}(source)
	}
	close(start)
	firstStatus, secondStatus := <-results, <-results
	if !((firstStatus == 201 && secondStatus == 409) || (firstStatus == 409 && secondStatus == 201)) {
		t.Fatalf("concurrent reuse returned %d and %d; want 201 and 409", firstStatus, secondStatus)
	}
	var raceLinks int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM patient_reconciliations WHERE temporary_patient_id IN ($1,$2)`, raceA, raceB).Scan(&raceLinks); err != nil || raceLinks != 1 {
		t.Fatalf("concurrent reuse recorded %d links: %v", raceLinks, err)
	}

	// Nothing is rewritten: the earlier visit stays on the temporary chart.
	var owner int
	if err := db.QueryRow(ctx, `SELECT patient_id FROM appointments WHERE id=$1`, visit).Scan(&owner); err != nil || owner != temp {
		t.Fatalf("visit was moved or lost: %d %v", owner, err)
	}
	// Both charts expose the link; new bookings on the superseded chart are refused.
	for _, id := range []int{temp, real} {
		if got := call("GET", fmt.Sprintf("/api/patients/%d/reconciliation", id), "", reception, "unused", 200); strings.Count(got, `"temporaryPatientId"`) != 1 {
			t.Fatalf("link missing for %d: %s", id, got)
		}
	}
	_, err = db.Exec(ctx, `INSERT INTO appointments(patient_id,service,starts_at,scheduling_policy_version)
 SELECT $1,'general',date_trunc('day',now())+interval '41 days 10 hours',max(version) FROM facility_scheduling_policies`, temp)
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.Code != "VH002" {
		t.Fatalf("superseded chart accepted a booking: %v", err)
	}
	if _, err := db.Exec(ctx, `DELETE FROM patient_reconciliations`); err == nil {
		t.Fatal("reconciliation history must be immutable")
	}
}

// A birth-date correction that wins the identity lock must be visible to a
// registration waiting behind it, so a new near match cannot slip through.
func checkBirthDateRegistrationRace(t *testing.T, ctx context.Context, db *pgxpool.Pool, staff app, reception, instance string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var id int
	if err := db.QueryRow(ctx, `INSERT INTO patients(alias,full_name,birth_date) VALUES ('Demo Patient 7890','Racecase Alpha','1980-01-01') RETURNING id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	lock, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Rollback(context.Background())
	if _, err = lock.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('patient-identity'))`); err != nil {
		t.Fatal(err)
	}
	handler := staff.routes()
	call := func(path, body, key string, out chan<- int) {
		r := httptest.NewRequest("POST", path, strings.NewReader(body)).WithContext(ctx)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Demo-Instance", instance)
		r.Header.Set("Idempotency-Key", key)
		r.AddCookie(staffSessionCookie(reception))
		r.Header.Set("X-CSRF-Token", csrfToken(reception))
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		out <- w.Code
	}
	waiters := func(n int) {
		t.Helper()
		for {
			var count int
			if err := db.QueryRow(ctx, `SELECT count(*) FROM pg_locks WHERE locktype='advisory' AND NOT granted`).Scan(&count); err != nil {
				t.Fatal(err)
			}
			if count >= n {
				return
			}
			select {
			case <-ctx.Done():
				t.Fatal("identity lock waiters did not appear")
			case <-time.After(10 * time.Millisecond):
			}
		}
	}
	amendment, registration := make(chan int, 1), make(chan int, 1)
	go call(fmt.Sprintf("/api/patients/%d/birth-date", id), `{"birthDate":"1991-02-03","reason":"Correct date","expectedPrior":"1980-01-01"}`, "race-amend", amendment)
	waiters(1)
	go call("/api/patients", `{"code":"7891","fullName":"Racecase Beta","birthDate":"1991-02-03"}`, "race-register", registration)
	waiters(2)
	if err := lock.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if got := <-amendment; got != 201 {
		t.Fatalf("amendment status %d", got)
	}
	if got := <-registration; got != 409 {
		t.Fatalf("registration missed amended near match: status %d", got)
	}
}
