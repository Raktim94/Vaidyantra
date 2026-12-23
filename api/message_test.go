package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func checkMessageDrafts(t *testing.T, ctx context.Context, db *pgxpool.Pool, staff app, reception, admin, instance string) {
	t.Helper()
	handler := staff.routes()
	call := func(method, path, body, token, key string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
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
			t.Fatalf("%s %s got %d want %d: %s", method, path, w.Code, want, w.Body)
		}
		return w.Body.String()
	}
	const template = `{"purpose":"delay","body":"Your visit is delayed: {{delay}}."}`
	call("POST", "/api/message-templates", template, reception, "template", 403)
	call("POST", "/api/message-templates", `{"purpose":"delay","body":"{{unknown}}"}`, admin, "bad-template", 400)
	first := call("POST", "/api/message-templates", template, admin, "template", 201)
	if replay := call("POST", "/api/message-templates", template, admin, "template", 200); replay != first {
		t.Fatal("template replay changed")
	}
	var tmpl messageTemplate
	if err := json.Unmarshal([]byte(first), &tmpl); err != nil {
		t.Fatal(err)
	}
	var id int
	if err := db.QueryRow(ctx, `SELECT id FROM appointments WHERE status='scheduled' ORDER BY id LIMIT 1`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/appointments/%d", id)
	estimate := call("POST", path+"/delays", `{"minutes":25}`, reception, "draft-delay", 201)
	var delay delayReceipt
	if err := json.Unmarshal([]byte(estimate), &delay); err != nil {
		t.Fatal(err)
	}
	draft := fmt.Sprintf(`{"templateId":%d,"delayId":%d}`, tmpl.ID, delay.ID)
	created := call("POST", path+"/message-drafts", draft, reception, "draft", 201)
	if !strings.Contains(created, "approximately 25 minutes") {
		t.Fatalf("wrong estimate: %s", created)
	}
	newEstimate := call("POST", path+"/delays", `{"uncertain":true}`, reception, "draft-delay-new", 201)
	var currentDelay delayReceipt
	if err := json.Unmarshal([]byte(newEstimate), &currentDelay); err != nil {
		t.Fatal(err)
	}
	call("POST", path+"/message-drafts", draft, reception, "draft-stale", 409)
	if replay := call("POST", path+"/message-drafts", draft, reception, "draft", 200); replay != created {
		t.Fatal("draft changed on retry")
	}
	preparation := call("POST", "/api/message-templates", `{"purpose":"preparation","body":"Please bring documents."}`, admin, "preparation-template", 201)
	var prepTemplate messageTemplate
	if err := json.Unmarshal([]byte(preparation), &prepTemplate); err != nil {
		t.Fatal(err)
	}
	prepBody := fmt.Sprintf(`{"templateId":%d}`, prepTemplate.ID)
	// Concurrent retries must return one durable receipt, not two drafts.
	type draftResult struct {
		status int
		body   string
	}
	results := make([]draftResult, 2)
	start := make(chan struct{})
	var group sync.WaitGroup
	for i := range results {
		group.Add(1)
		go func(i int) {
			defer group.Done()
			r := httptest.NewRequest("POST", path+"/message-drafts", strings.NewReader(prepBody)).WithContext(ctx)
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("Demo-Instance", instance)
			r.Header.Set("Idempotency-Key", "preparation-concurrent")
			r.AddCookie(staffSessionCookie(reception))
			r.Header.Set("X-CSRF-Token", csrfToken(reception))
			w := httptest.NewRecorder()
			<-start
			handler.ServeHTTP(w, r)
			results[i] = draftResult{w.Code, w.Body.String()}
		}(i)
	}
	close(start)
	group.Wait()
	if !((results[0].status == 201 && results[1].status == 200) || (results[0].status == 200 && results[1].status == 201)) || results[0].body != results[1].body {
		t.Fatalf("concurrent draft retries: %+v", results)
	}
	call("POST", path+"/message-drafts", prepBody, "", "draft-anonymous", 401)
	call("POST", path+"/message-drafts", fmt.Sprintf(`{"templateId":%d}`, tmpl.ID), reception, "preparation-concurrent", 409)
	prepDraft := call("POST", path+"/message-drafts", prepBody, reception, "preparation-draft", 201)
	if _, err := db.Exec(ctx, `UPDATE appointments SET status='cancelled' WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	// A stale delay must not produce a new message after the visit ends, while
	// an already committed draft remains recoverable with its original key.
	call("POST", path+"/message-drafts", fmt.Sprintf(`{"templateId":%d,"delayId":%d}`, tmpl.ID, currentDelay.ID), reception, "cancelled-delay-draft", 409)
	if replay := call("POST", path+"/message-drafts", draft, reception, "draft", 200); replay != created {
		t.Fatal("committed delay draft changed after cancellation")
	}
	call("POST", path+"/message-drafts", prepBody, reception, "preparation-stale", 409)
	if replay := call("POST", path+"/message-drafts", prepBody, reception, "preparation-draft", 200); replay != prepDraft {
		t.Fatal("preparation draft changed on retry")
	}
	if _, err := db.Exec(ctx, `UPDATE appointments SET status='scheduled' WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	call("GET", path+"/message-drafts", "", "", "", 401)
	for _, tc := range []struct {
		instance string
		status   int
	}{{"", 400}, {"00000000-0000-0000-0000-000000000000", 409}} {
		r := httptest.NewRequest("GET", path+"/message-drafts", nil).WithContext(ctx)
		r.AddCookie(staffSessionCookie(reception))
		r.Header.Set("Demo-Instance", tc.instance)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != tc.status || strings.Contains(w.Body.String(), "approximately 25 minutes") {
			t.Fatalf("draft read with instance %q returned %d: %s", tc.instance, w.Code, w.Body)
		}
	}
	if rows := call("GET", path+"/message-drafts", "", reception, "", 200); !strings.Contains(rows, "approximately 25 minutes") {
		t.Fatalf("missing draft: %s", rows)
	}
}

func checkProviderAbsence(t *testing.T, ctx context.Context, db *pgxpool.Pool, staff app, reception, admin, instance string) {
	t.Helper()
	handler := staff.routes()
	call := func(method, path, body, token, key string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Demo-Instance", instance)
		r.Header.Set("Idempotency-Key", key)
		if token != "" {
			r.AddCookie(staffSessionCookie(token))
			r.Header.Set("X-CSRF-Token", csrfToken(token))
		}
		w := httptest.NewRecorder()
		before := time.Now().In(staff.zone).Format(time.DateOnly)
		handler.ServeHTTP(w, r)
		after := time.Now().In(staff.zone).Format(time.DateOnly)
		if w.Code != want {
			t.Fatalf("%s %s got %d want %d: %s", method, path, w.Code, want, w.Body)
		}
		if method == "GET" && strings.HasPrefix(path, "/api/provider-absences?") && want == 200 {
			if date := w.Header().Get("X-Facility-Date"); date != before && date != after {
				t.Fatalf("facility date header = %q, want %q or %q", date, before, after)
			}
		}
		return w.Body.String()
	}
	// Two simultaneous retries must return the same receipt, including when
	// neither request could see the other's uncommitted write initially.
	concurrent := func(path, body, key string) string {
		t.Helper()
		type result struct {
			code int
			body string
		}
		results := make([]result, 2)
		start := make(chan struct{})
		var group sync.WaitGroup
		for i := range results {
			group.Add(1)
			go func(i int) {
				defer group.Done()
				r := httptest.NewRequest("POST", path, strings.NewReader(body)).WithContext(ctx)
				r.Header.Set("Content-Type", "application/json")
				r.Header.Set("Demo-Instance", instance)
				r.Header.Set("Idempotency-Key", key)
				r.AddCookie(staffSessionCookie(admin))
				r.Header.Set("X-CSRF-Token", csrfToken(admin))
				w := httptest.NewRecorder()
				<-start
				handler.ServeHTTP(w, r)
				results[i] = result{w.Code, w.Body.String()}
			}(i)
		}
		close(start)
		group.Wait()
		if !((results[0].code == 201 && results[1].code == 200) || (results[0].code == 200 && results[1].code == 201)) || results[0].body != results[1].body {
			t.Fatalf("concurrent retries: %+v", results)
		}
		return results[0].body
	}
	var concurrentAbsence providerAbsence
	if err := json.Unmarshal([]byte(concurrent("/api/provider-absences", `{"provider":"general","date":"2031-02-03","reason":"sick"}`, "absence-concurrent")), &concurrentAbsence); err != nil {
		t.Fatal(err)
	}
	concurrent(fmt.Sprintf("/api/provider-absences/%d/resolution", concurrentAbsence.ID), `{"kind":"withdrawn","note":"duplicate declaration"}`, "absence-resolution-concurrent")
	const general = `{"provider":"general","date":"2031-02-01","reason":"sick"}`
	call("POST", "/api/provider-absences", general, reception, "absence", 403)
	call("POST", "/api/provider-absences", `{"provider":"general","date":"2031-02-01","reason":"holiday"}`, admin, "bad-reason", 400)
	call("POST", "/api/provider-absences", `{"provider":"general","date":"2031-02-30","reason":"sick"}`, admin, "bad-date", 400)
	first := call("POST", "/api/provider-absences", general, admin, "absence", 201)
	if replay := call("POST", "/api/provider-absences", general, admin, "absence", 200); replay != first {
		t.Fatal("absence replay changed")
	}
	call("POST", "/api/provider-absences", `{"provider":"general","date":"2031-02-01","reason":"leave"}`, admin, "absence", 409)
	call("POST", "/api/provider-absences", general, admin, "absence-again", 409)
	var absence providerAbsence
	if err := json.Unmarshal([]byte(first), &absence); err != nil {
		t.Fatal(err)
	}
	call("GET", "/api/provider-absences?date=2031-02-01", "", "", "", 401)
	if rows := call("GET", "/api/provider-absences?date=2031-02-01", "", reception, "", 200); !strings.Contains(rows, `"provider":"general"`) {
		t.Fatalf("missing absence: %s", rows)
	}
	if rows := call("GET", "/api/provider-absences?date=2031-02-02", "", reception, "", 200); rows != "[]\n" && rows != "[]" {
		t.Fatalf("absence leaked to another date: %s", rows)
	}

	var affected []struct {
		ID        int
		AbsenceID *int64
	}
	body := call("GET", "/api/appointments/affected?date=2031-02-01&provider=general", "", reception, "", 200)
	if err := json.Unmarshal([]byte(body), &affected); err != nil || len(affected) == 0 {
		t.Fatalf("no affected bookings: %v %s", err, body)
	}
	for _, row := range affected {
		if row.AbsenceID == nil || *row.AbsenceID != absence.ID {
			t.Fatalf("affected row lacks absence: %s", body)
		}
	}
	if other := call("GET", "/api/appointments/affected?date=2031-02-01&provider=follow-up", "", reception, "", 200); strings.Contains(other, `"absenceId":`+fmt.Sprint(absence.ID)) {
		t.Fatalf("absence attached to another provider: %s", other)
	}

	call("POST", "/api/message-templates", `{"purpose":"absence","body":"Your clinician is away: {{delay}}"}`, admin, "absence-bad-template", 400)
	tmplBody := call("POST", "/api/message-templates", `{"purpose":"absence","body":"Your clinician cannot see you that day. Reception will help you rebook."}`, admin, "absence-template", 201)
	var tmpl messageTemplate
	if err := json.Unmarshal([]byte(tmplBody), &tmpl); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/appointments/%d/message-drafts", affected[0].ID)
	with := fmt.Sprintf(`{"templateId":%d,"absenceId":%d}`, tmpl.ID, absence.ID)
	call("POST", path, fmt.Sprintf(`{"templateId":%d}`, tmpl.ID), reception, "absence-draft-missing", 400)
	call("POST", path, fmt.Sprintf(`{"templateId":%d,"absenceId":%d,"delayId":1}`, tmpl.ID, absence.ID), reception, "absence-draft-delay", 400)
	created := call("POST", path, with, reception, "absence-draft", 201)
	if !strings.Contains(created, fmt.Sprintf(`"absenceId":%d`, absence.ID)) {
		t.Fatalf("draft lacks absence: %s", created)
	}
	if replay := call("POST", path, with, reception, "absence-draft", 200); replay != created {
		t.Fatal("absence draft changed on retry")
	}
	call("GET", path, "", "", "", 401)
	var savedDrafts []messageDraft
	if err := json.Unmarshal([]byte(call("GET", path, "", reception, "", 200)), &savedDrafts); err != nil {
		t.Fatalf("decode saved absence drafts: %v", err)
	}
	found := false
	for _, draft := range savedDrafts {
		if draft.AppointmentID == int64(affected[0].ID) && draft.AbsenceID != nil && *draft.AbsenceID == absence.ID && draft.Content == "Your clinician cannot see you that day. Reception will help you rebook." {
			found = true
		}
	}
	if !found {
		t.Fatal("saved absence draft unavailable for review")
	}
	call("POST", path, fmt.Sprintf(`{"templateId":%d,"absenceId":%d}`, tmpl.ID, absence.ID+1000), reception, "absence-draft", 409)

	// An absence for a different provider does not cover this booking.
	var other providerAbsence
	otherBody := call("POST", "/api/provider-absences", `{"provider":"follow-up","date":"2031-02-01","reason":"training"}`, admin, "absence-other", 201)
	if err := json.Unmarshal([]byte(otherBody), &other); err != nil {
		t.Fatal(err)
	}
	call("POST", path, fmt.Sprintf(`{"templateId":%d,"absenceId":%d}`, tmpl.ID, other.ID), reception, "absence-draft-wrong-provider", 409)
	if _, err := db.Exec(ctx, `UPDATE provider_absences SET reason='other' WHERE id=$1`, absence.ID); err == nil {
		t.Fatal("declared absences must be immutable")
	}

	// Withdrawing or ending an absence is one immutable event; the declaration stays.
	res := func(id int64) string { return fmt.Sprintf("/api/provider-absences/%d/resolution", id) }
	call("POST", res(absence.ID), `{"kind":"withdrawn","note":"wrong clinician"}`, reception, "res-denied", 403)
	call("POST", res(absence.ID), `{"kind":"cancelled","note":"x"}`, admin, "res-kind", 400)
	call("POST", res(absence.ID), `{"kind":"withdrawn","note":"  "}`, admin, "res-note", 400)
	call("POST", res(absence.ID+1000), `{"kind":"withdrawn","note":"x"}`, admin, "res-missing", 404)
	call("POST", res(absence.ID), `{"kind":"returned","note":"back early"}`, admin, "res-early", 409)
	done := call("POST", res(absence.ID), `{"kind":"withdrawn","note":"wrong clinician"}`, admin, "res-1", 201)
	if !strings.Contains(done, `"status":"withdrawn"`) || !strings.Contains(done, `"note":"wrong clinician"`) {
		t.Fatalf("withdrawal not shown: %s", done)
	}
	if replay := call("POST", res(absence.ID), `{"kind":"withdrawn","note":"wrong clinician"}`, admin, "res-1", 200); replay != done {
		t.Fatal("withdrawal replay changed")
	}
	call("POST", res(absence.ID), `{"kind":"withdrawn","note":"other note"}`, admin, "res-1", 409)
	call("POST", res(absence.ID), `{"kind":"withdrawn","note":"again"}`, admin, "res-2", 409)
	if rows := call("GET", "/api/appointments/affected?date=2031-02-01&provider=general", "", reception, "", 200); strings.Contains(rows, `"absenceId":`+fmt.Sprint(absence.ID)) {
		t.Fatalf("withdrawn absence still marks visits: %s", rows)
	}
	call("POST", path, with, reception, "absence-draft-after-withdrawal", 409)
	if replay := call("POST", path, with, reception, "absence-draft", 200); replay != created {
		t.Fatal("an existing draft must survive withdrawal")
	}
	// A corrected declaration can now be made; the first stays on record as withdrawn.
	call("POST", "/api/provider-absences", `{"provider":"general","date":"2031-02-01","reason":"leave"}`, admin, "absence-redeclared", 201)
	listed := call("GET", "/api/provider-absences?date=2031-02-01", "", reception, "", 200)
	if !strings.Contains(listed, `"status":"withdrawn"`) || !strings.Contains(listed, `"status":"active"`) {
		t.Fatalf("list should show both declarations: %s", listed)
	}
	call("POST", "/api/provider-absences", `{"provider":"general","date":"2031-02-01","reason":"sick"}`, admin, "absence-twice", 409)
	if _, err := db.Exec(ctx, `UPDATE provider_absence_events SET note='edited' WHERE absence_id=$1`, absence.ID); err == nil {
		t.Fatal("absence events must be immutable")
	}
	if _, err := db.Exec(ctx, `DELETE FROM provider_absence_events WHERE absence_id=$1`, absence.ID); err == nil {
		t.Fatal("absence events must not be deletable")
	}
	// A started absence can end early with the clinician's return.
	var past providerAbsence
	if err := json.Unmarshal([]byte(call("POST", "/api/provider-absences", `{"provider":"general","date":"2020-01-06","reason":"sick"}`, admin, "absence-past", 201)), &past); err != nil {
		t.Fatal(err)
	}
	if back := call("POST", res(past.ID), `{"kind":"returned","note":"back at noon"}`, admin, "res-return", 201); !strings.Contains(back, `"status":"returned"`) {
		t.Fatalf("return not shown: %s", back)
	}
	// A clinician who comes back the same day can be recorded as returned.
	zone, zoneErr := time.LoadLocation("Asia/Kolkata")
	if zoneErr != nil {
		t.Fatal(zoneErr)
	}
	var now providerAbsence
	todayBody := `{"provider":"general","date":"` + time.Now().In(zone).Format(time.DateOnly) + `","reason":"sick"}`
	if err := json.Unmarshal([]byte(call("POST", "/api/provider-absences", todayBody, admin, "absence-today", 201)), &now); err != nil {
		t.Fatal(err)
	}
	call("POST", res(now.ID), `{"kind":"returned","note":"back"}`, admin, "res-return-today", 201)
}
