package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestCustomerAccountsDependentsAndBookingRequests(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("requires disposable PostgreSQL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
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
	var name, reg *string
	var done *time.Time
	var listed bool
	if err := db.QueryRow(ctx, `SELECT name, registration_id, setup_completed_at, public_listing FROM staff_facility WHERE singleton`).Scan(&name, &reg, &done, &listed); err != nil {
		t.Fatal(err)
	}
	defer func() {
		exec(`DELETE FROM online_booking_requests WHERE account_id IN (SELECT id FROM customer_accounts WHERE email LIKE '%@customer-test.example')`)
		exec(`DELETE FROM customer_accounts WHERE email LIKE '%@customer-test.example'`)
		exec(`DELETE FROM facility_departments WHERE name LIKE 'Customer Test %'`)
		exec(`UPDATE staff_facility SET name=$1, registration_id=$2, setup_completed_at=$3, public_listing=$4 WHERE singleton`, name, reg, done, listed)
	}()
	exec(`UPDATE staff_facility SET name='Customer Test Clinic', setup_completed_at=now(), public_listing=false WHERE singleton`)
	exec(`INSERT INTO facility_departments(facility_id,name,kind) SELECT id,'Customer Test OPD','outpatient' FROM staff_facility WHERE singleton`)
	exec(`INSERT INTO facility_departments(facility_id,name,kind) SELECT id,'Customer Test Billing','billing' FROM staff_facility WHERE singleton`)
	var opd, billing int64
	if err := db.QueryRow(ctx, `SELECT id FROM facility_departments WHERE name='Customer Test OPD'`).Scan(&opd); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `SELECT id FROM facility_departments WHERE name='Customer Test Billing'`).Scan(&billing); err != nil {
		t.Fatal(err)
	}
	a := app{db: db, zone: time.UTC, real: true}
	call := func(h http.HandlerFunc, method, path string, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		for _, c := range cookies {
			req.AddCookie(c)
		}
		parts := strings.Split(path, "/")
		req.SetPathValue("id", parts[len(parts)-1])
		if len(parts) > 2 && (parts[len(parts)-1] == "decision" || parts[len(parts)-1] == "cancel") {
			req.SetPathValue("id", parts[len(parts)-2])
		}
		rec := httptest.NewRecorder()
		h(rec, req)
		return rec
	}
	register := func(email string) *http.Cookie {
		t.Helper()
		rec := call(a.customerRegister, "POST", "/api/customer/register", `{"name":"Test Person","email":"`+email+`","phone":"","password":"correct horse battery"}`)
		if rec.Code != 201 {
			t.Fatalf("register %s: %d %s", email, rec.Code, rec.Body)
		}
		for _, c := range rec.Result().Cookies() {
			if c.Name == customerCookie {
				if !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
					t.Fatalf("session cookie must be HttpOnly and SameSite=Strict: %+v", c)
				}
				return &http.Cookie{Name: c.Name, Value: c.Value}
			}
		}
		t.Fatal("no session cookie issued")
		return nil
	}

	// Unlisted facility: nothing is reachable and nothing reveals the installation.
	if rec := call(a.customerRegister, "POST", "/api/customer/register", `{"name":"Test Person","email":"x@customer-test.example","password":"correct horse battery"}`); rec.Code != 404 {
		t.Fatalf("an unlisted facility must answer 404 to sign-up, got %d", rec.Code)
	}
	exec(`UPDATE staff_facility SET public_listing=true WHERE singleton`)

	alice := register("alice@customer-test.example")
	bob := register("bob@customer-test.example")
	if rec := call(a.customerRegister, "POST", "/api/customer/register", `{"name":"Dup","email":"ALICE@customer-test.example","password":"correct horse battery"}`); rec.Code != 409 {
		t.Fatalf("duplicate email (any case) must be refused, got %d", rec.Code)
	}
	if rec := call(a.customerRegister, "POST", "/api/customer/register", `{"name":"Weak","email":"w@customer-test.example","password":"short"}`); rec.Code != 400 {
		t.Fatalf("weak password must be refused, got %d", rec.Code)
	}
	me := a.requireCustomer(a.customerMe)
	if rec := call(me, "GET", "/api/customer/me", "", alice); rec.Code != 200 || !strings.Contains(rec.Body.String(), "alice@customer-test.example") {
		t.Fatalf("me: %d %s", rec.Code, rec.Body)
	}
	// The account view must read the authoritative row on each request, rather
	// than a snapshot captured when the session was issued.
	exec(`UPDATE customer_accounts SET display_name='Updated Synthetic Patient' WHERE email=$1`, "alice@customer-test.example")
	if rec := call(me, "GET", "/api/customer/me", "", alice); rec.Code != 200 || !strings.Contains(rec.Body.String(), "Updated Synthetic Patient") {
		t.Fatalf("account view did not reflect persisted change: %d %s", rec.Code, rec.Body)
	}
	if rec := call(me, "GET", "/api/customer/me", "", bob); rec.Code != 200 || strings.Contains(rec.Body.String(), "Updated Synthetic Patient") {
		t.Fatalf("another account must not see Alice's data: %d %s", rec.Code, rec.Body)
	}
	// Expire Bob's session in the database and verify it cannot read the view.
	exec(`UPDATE customer_sessions SET expires_at=clock_timestamp()-interval '1 second' WHERE account_id=(SELECT id FROM customer_accounts WHERE email=$1)`, "bob@customer-test.example")
	if rec := call(me, "GET", "/api/customer/me", "", bob); rec.Code != 401 {
		t.Fatalf("expired session must be 401, got %d", rec.Code)
	}
	// The remaining isolation checks require Bob's session to be valid.
	exec(`UPDATE customer_sessions SET expires_at=clock_timestamp()+interval '1 hour' WHERE account_id=(SELECT id FROM customer_accounts WHERE email=$1)`, "bob@customer-test.example")
	if rec := call(me, "GET", "/api/customer/me", ""); rec.Code != 401 {
		t.Fatalf("no cookie must be 401, got %d", rec.Code)
	}
	if rec := call(a.customerLogin, "POST", "/api/customer/login", `{"email":"alice@customer-test.example","password":"wrong password here"}`); rec.Code != 401 {
		t.Fatalf("wrong password must be 401, got %d", rec.Code)
	}

	// Dependents belong to one account.
	addDep := a.requireCustomer(a.customerAddDependent)
	rec := call(addDep, "POST", "/api/customer/dependents", `{"name":"Little One","birthDate":"2020-05-01","relationship":"child"}`, alice)
	if rec.Code != 201 {
		t.Fatalf("add dependent: %d %s", rec.Code, rec.Body)
	}
	var dep dependent
	_ = json.Unmarshal(rec.Body.Bytes(), &dep)
	if rec := call(addDep, "POST", "/api/customer/dependents", `{"name":"Future","birthDate":"2999-01-01","relationship":"child"}`, alice); rec.Code != 400 {
		t.Fatalf("future birth date must be refused, got %d", rec.Code)
	}
	if rec := call(addDep, "POST", "/api/customer/dependents", `{"name":"little one","birthDate":"2020-05-01","relationship":"child"}`, alice); rec.Code != 409 {
		t.Fatalf("the same family member twice must be refused, got %d", rec.Code)
	}
	if rec := call(a.requireCustomer(a.customerDependents), "GET", "/api/customer/dependents", "", bob); strings.Contains(rec.Body.String(), "Little One") {
		t.Fatalf("a customer must not see another account's dependents: %s", rec.Body)
	}

	// Booking requests.
	create := a.requireCustomer(a.customerCreateBookingRequest)
	tomorrow := time.Now().UTC().AddDate(0, 0, 1).Format("2006-01-02")
	good := func(extra string) string {
		return `{"departmentId":` + itoa(opd) + `,"date":"` + tomorrow + `","window":"morning","reason":"Cough for a week"` + extra + `}`
	}
	if rec := call(create, "POST", "/api/customer/booking-requests", `{"departmentId":`+itoa(billing)+`,"date":"`+tomorrow+`","window":"any","reason":"Cough for a week"}`, alice); rec.Code != 400 {
		t.Fatalf("a non-clinical department must be refused, got %d", rec.Code)
	}
	if rec := call(create, "POST", "/api/customer/booking-requests", `{"date":"2000-01-01","window":"any","reason":"Cough for a week"}`, alice); rec.Code != 400 {
		t.Fatalf("a past date must be refused, got %d", rec.Code)
	}
	if rec := call(create, "POST", "/api/customer/booking-requests", good(`,"dependentId":`+itoa(dep.ID)), bob); rec.Code != 404 {
		t.Fatalf("booking for another account's dependent must be 404, got %d", rec.Code)
	}
	rec = call(create, "POST", "/api/customer/booking-requests", good(`,"dependentId":`+itoa(dep.ID)), alice)
	if rec.Code != 201 {
		t.Fatalf("create request: %d %s", rec.Code, rec.Body)
	}
	var created struct{ ID int64 }
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	if rec := call(create, "POST", "/api/customer/booking-requests", good(`,"dependentId":`+itoa(dep.ID)), alice); rec.Code != 409 {
		t.Fatalf("the same waiting request twice must be refused, got %d", rec.Code)
	}
	for i := 0; i < customerMaxOpen; i++ {
		rec = call(create, "POST", "/api/customer/booking-requests", strings.Replace(good(""), "a week", fmt.Sprintf("%d days", i+2), 1), alice)
	}
	if rec.Code != 409 {
		t.Fatalf("more than %d waiting requests must be refused, got %d", customerMaxOpen, rec.Code)
	}
	if rec := call(a.requireCustomer(a.customerBookingRequests), "GET", "/api/customer/booking-requests", "", bob); strings.Contains(rec.Body.String(), "Cough") {
		t.Fatalf("a customer must not see another account's requests: %s", rec.Body)
	}
	if rec := call(a.requireCustomer(a.customerCancelBookingRequest), "POST", "/api/customer/booking-requests/"+itoa(created.ID)+"/cancel", "", bob); rec.Code != 409 {
		t.Fatalf("cancelling another account's request must fail, got %d", rec.Code)
	}

	// Reception sees the request and answers it once.
	list := call(a.listBookingRequests, "GET", "/api/booking-requests", "")
	if list.Code != 200 || !strings.Contains(list.Body.String(), "Little One") || !strings.Contains(list.Body.String(), "alice@customer-test.example") {
		t.Fatalf("reception list: %d %s", list.Code, list.Body)
	}
	var items []staffBookingRequest
	_ = json.Unmarshal(list.Body.Bytes(), &items)
	var mine staffBookingRequest
	for _, item := range items {
		if item.ID == created.ID {
			mine = item
		}
	}
	decide := func(id int64, body string) int {
		return call(a.decideBookingRequest, "POST", "/api/booking-requests/"+itoa(id)+"/decision", body).Code
	}
	if code := decide(mine.ID, `{"action":"confirm","note":"","version":1}`); code != 400 {
		t.Fatalf("a decision without a note must be refused, got %d", code)
	}
	if code := decide(mine.ID, `{"action":"confirm","note":"Tomorrow 10:30, bring the vaccination card","version":1}`); code != 204 {
		t.Fatalf("confirm: %d", code)
	}
	if code := decide(mine.ID, `{"action":"decline","note":"Changed my mind","version":1}`); code != 409 {
		t.Fatalf("a second decision must be refused, got %d", code)
	}
	if rec := call(a.requireCustomer(a.customerBookingRequests), "GET", "/api/customer/booking-requests", "", alice); !strings.Contains(rec.Body.String(), "bring the vaccination card") {
		t.Fatalf("the customer must see the clinic's reply: %s", rec.Body)
	}

	// Logging out ends the session.
	if rec := call(a.requireCustomer(a.customerLogout), "POST", "/api/customer/logout", "", alice); rec.Code != 204 {
		t.Fatalf("logout: %d", rec.Code)
	}
	if rec := call(me, "GET", "/api/customer/me", "", alice); rec.Code != 401 {
		t.Fatalf("a logged-out session must be 401, got %d", rec.Code)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
