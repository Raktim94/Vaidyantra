package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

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
	call("POST", path+"/delays", `{"uncertain":true}`, reception, "draft-delay-new", 201)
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
	prepDraft := call("POST", path+"/message-drafts", prepBody, reception, "preparation-draft", 201)
	if _, err := db.Exec(ctx, `UPDATE appointments SET status='cancelled' WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	call("POST", path+"/message-drafts", prepBody, reception, "preparation-stale", 409)
	if replay := call("POST", path+"/message-drafts", prepBody, reception, "preparation-draft", 200); replay != prepDraft {
		t.Fatal("preparation draft changed on retry")
	}
	if _, err := db.Exec(ctx, `UPDATE appointments SET status='scheduled' WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	call("GET", path+"/message-drafts", "", "", "", 401)
	if rows := call("GET", path+"/message-drafts", "", reception, "", 200); !strings.Contains(rows, "approximately 25 minutes") {
		t.Fatalf("missing draft: %s", rows)
	}
}
