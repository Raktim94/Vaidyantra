package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
)

// Patient accounts exist only while the facility's public listing is on, and only in a real
// installation. A customer sees their own account, dependents and booking requests and nothing
// else. Requests are advisory: reception confirms or declines them, and an appointment is only
// made through the normal booking path, which keeps enforcing capacity.

const (
	customerCookie       = "vy_customer"
	customerSessionTerm  = 14 * 24 * time.Hour
	customerMaxOpen      = 5
	customerMaxDependent = 10
	customerHorizonDays  = 90
)

var customerDependentKinds = map[string]bool{"child": true, "spouse": true, "parent": true, "other": true}
var customerWindows = map[string]bool{"morning": true, "afternoon": true, "any": true}

// registrationLimiter bounds sign-ups for the whole installation; one tunnel hides client addresses.
type registrationLimiter struct {
	mu    sync.Mutex
	times []time.Time
}

func (l *registrationLimiter) allow() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	cutoff := time.Now().Add(-time.Hour)
	kept := l.times[:0]
	for _, at := range l.times {
		if at.After(cutoff) {
			kept = append(kept, at)
		}
	}
	l.times = kept
	if len(l.times) >= 30 {
		return false
	}
	l.times = append(l.times, time.Now())
	return true
}

var customerSignups registrationLimiter

func validPersonName(name string) bool {
	n := len([]rune(name))
	return name == strings.TrimSpace(name) && n >= 2 && n <= 80 && !strings.ContainsFunc(name, unicode.IsControl)
}

func validPhone(phone string) bool {
	if len(phone) < 6 || len(phone) > 24 {
		return false
	}
	digits := 0
	for _, c := range phone {
		switch {
		case c >= '0' && c <= '9':
			digits++
		case c == '+' || c == ' ' || c == '-' || c == '(' || c == ')':
		default:
			return false
		}
	}
	return digits >= 6
}

func validFreeText(text string, min, max int) bool {
	n := len([]rune(text))
	return text == strings.TrimSpace(text) && n >= min && n <= max && !strings.ContainsFunc(text, func(r rune) bool { return unicode.IsControl(r) && r != '\n' })
}

// listedFacility answers 404 unless the facility finished setup and published its profile.
func (a app) listedFacility(w http.ResponseWriter, r *http.Request) (string, bool) {
	var id string
	err := a.db.QueryRow(r.Context(), `SELECT id::text FROM staff_facility WHERE singleton AND setup_completed_at IS NOT NULL AND public_listing AND name IS NOT NULL`).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Not found.")
		return "", false
	}
	if err != nil {
		databaseError(w, err)
		return "", false
	}
	return id, true
}

type customerPrincipal struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
	Phone string `json:"phone"`
}

func customerCookieFor(r *http.Request, token string, maxAge int) *http.Cookie {
	return &http.Cookie{Name: customerCookie, Value: token, Path: "/", HttpOnly: true, Secure: r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https"), SameSite: http.SameSiteStrictMode, MaxAge: maxAge}
}

func (a app) startCustomerSession(w http.ResponseWriter, r *http.Request, accountID string) error {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return err
	}
	digest := sha256.Sum256(raw)
	if _, err := a.db.Exec(r.Context(), `INSERT INTO customer_sessions(token_hash,account_id,expires_at) VALUES($1,$2::text::uuid,clock_timestamp()+$3::interval)`, digest[:], accountID, customerSessionTerm.String()); err != nil {
		return err
	}
	http.SetCookie(w, customerCookieFor(r, base64.RawURLEncoding.EncodeToString(raw), int(customerSessionTerm.Seconds())))
	return nil
}

func customerTokenHash(r *http.Request) []byte {
	cookies := r.CookiesNamed(customerCookie)
	if len(cookies) != 1 {
		return nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(cookies[0].Value)
	if err != nil || len(raw) != 32 {
		return nil
	}
	digest := sha256.Sum256(raw)
	return digest[:]
}

func (a app) requireCustomer(next func(http.ResponseWriter, *http.Request, customerPrincipal, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		facility, ok := a.listedFacility(w, r)
		if !ok {
			return
		}
		hash := customerTokenHash(r)
		if hash == nil {
			problem(w, 401, "Sign in to continue.")
			return
		}
		var p customerPrincipal
		err := a.db.QueryRow(r.Context(), `SELECT c.id::text, c.display_name, c.email, COALESCE(c.phone,'') FROM customer_sessions s JOIN customer_accounts c ON c.id=s.account_id WHERE s.token_hash=$1 AND s.expires_at>clock_timestamp()`, hash).Scan(&p.ID, &p.Name, &p.Email, &p.Phone)
		if errors.Is(err, pgx.ErrNoRows) {
			problem(w, 401, "Sign in to continue.")
			return
		}
		if err != nil {
			databaseError(w, err)
			return
		}
		next(w, r, p, facility)
	}
}

func (a app) customerRegister(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.listedFacility(w, r); !ok {
		return
	}
	var in struct{ Name, Email, Phone, Password string }
	if !decode(w, r, &in) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if addr, err := mail.ParseAddress(email); err != nil || addr.Address != email || len(email) < 5 || len(email) > 254 {
		problem(w, 400, "Enter a valid email address.")
		return
	}
	// Phone keyboards often leave a space after a name.
	in.Name = strings.TrimSpace(in.Name)
	if !validPersonName(in.Name) {
		problem(w, 400, "Enter your name (2 to 80 characters).")
		return
	}
	if in.Phone != "" && !validPhone(in.Phone) {
		problem(w, 400, "Enter a valid phone number or leave it blank.")
		return
	}
	if msg := validPassword(in.Password); msg != "" {
		problem(w, 400, msg)
		return
	}
	if !customerSignups.allow() {
		problem(w, 429, "Too many sign-ups right now. Try again later.")
		return
	}
	hash, err := hashPassword(in.Password)
	if err != nil {
		databaseError(w, err)
		return
	}
	var id string
	err = a.db.QueryRow(r.Context(), `INSERT INTO customer_accounts(email,display_name,phone,password_hash) VALUES($1,$2,NULLIF($3,''),$4) ON CONFLICT DO NOTHING RETURNING id::text`, email, in.Name, in.Phone, hash).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 409, "An account with that email already exists. Sign in instead.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if err = a.startCustomerSession(w, r, id); err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 201, customerPrincipal{ID: id, Name: in.Name, Email: email, Phone: in.Phone})
}

func (a app) customerLogin(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.listedFacility(w, r); !ok {
		return
	}
	var in struct{ Email, Password string }
	if !decode(w, r, &in) {
		return
	}
	const generic = "Incorrect email or password."
	email := strings.ToLower(strings.TrimSpace(in.Email))
	var id, hash string
	var locked *time.Time
	err := a.db.QueryRow(r.Context(), `SELECT id::text, password_hash, locked_until FROM customer_accounts WHERE email=$1`, email).Scan(&id, &hash, &locked)
	if errors.Is(err, pgx.ErrNoRows) {
		verifyPassword(dummyPasswordHash, in.Password)
		problem(w, 401, generic)
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if locked != nil && locked.After(time.Now()) {
		problem(w, 429, "Too many incorrect attempts. Try again in 15 minutes.")
		return
	}
	if !verifyPassword(hash, in.Password) {
		if _, err := a.db.Exec(r.Context(), `UPDATE customer_accounts SET failed_logins=failed_logins+1, locked_until=CASE WHEN failed_logins+1>=10 THEN clock_timestamp()+interval '15 minutes' ELSE locked_until END WHERE id=$1::text::uuid`, id); err != nil {
			databaseError(w, err)
			return
		}
		problem(w, 401, generic)
		return
	}
	if _, err := a.db.Exec(r.Context(), `UPDATE customer_accounts SET failed_logins=0, locked_until=NULL WHERE id=$1::text::uuid`, id); err != nil {
		databaseError(w, err)
		return
	}
	if err = a.startCustomerSession(w, r, id); err != nil {
		databaseError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a app) customerLogout(w http.ResponseWriter, r *http.Request, p customerPrincipal, _ string) {
	if hash := customerTokenHash(r); hash != nil {
		_, _ = a.db.Exec(r.Context(), `DELETE FROM customer_sessions WHERE token_hash=$1`, hash)
	}
	http.SetCookie(w, customerCookieFor(r, "", -1))
	w.WriteHeader(http.StatusNoContent)
}

func (a app) customerMe(w http.ResponseWriter, r *http.Request, p customerPrincipal, _ string) {
	respond(w, 200, p)
}

type dependent struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	BirthDate    string `json:"birthDate"`
	Relationship string `json:"relationship"`
}

func (a app) customerDependents(w http.ResponseWriter, r *http.Request, p customerPrincipal, _ string) {
	rows, err := a.db.Query(r.Context(), `SELECT id, full_name, to_char(birth_date,'YYYY-MM-DD'), relationship FROM customer_dependents WHERE account_id=$1::text::uuid AND retired_at IS NULL ORDER BY id`, p.ID)
	if err != nil {
		databaseError(w, err)
		return
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[dependent])
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, append([]dependent{}, list...))
}

func (a app) customerAddDependent(w http.ResponseWriter, r *http.Request, p customerPrincipal, _ string) {
	var in struct{ Name, BirthDate, Relationship string }
	if !decode(w, r, &in) {
		return
	}
	born, err := time.Parse("2006-01-02", in.BirthDate)
	if err != nil || born.After(time.Now().In(a.zone)) || born.Before(time.Now().AddDate(-120, 0, 0)) {
		problem(w, 400, "Enter a valid date of birth.")
		return
	}
	// Phone keyboards often leave a space after a name.
	in.Name = strings.TrimSpace(in.Name)
	if !validPersonName(in.Name) || !customerDependentKinds[in.Relationship] {
		problem(w, 400, "Enter the person's name and relationship.")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	if _, err = tx.Exec(r.Context(), `SELECT 1 FROM customer_accounts WHERE id=$1::text::uuid FOR UPDATE`, p.ID); err != nil {
		databaseError(w, err)
		return
	}
	var count int
	if err = tx.QueryRow(r.Context(), `SELECT count(*) FROM customer_dependents WHERE account_id=$1::text::uuid AND retired_at IS NULL`, p.ID).Scan(&count); err != nil {
		databaseError(w, err)
		return
	}
	if count >= customerMaxDependent {
		problem(w, 409, "You can keep up to 10 dependents. Remove one first.")
		return
	}
	var listed bool
	if err = tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM customer_dependents WHERE account_id=$1::text::uuid AND retired_at IS NULL AND lower(full_name)=lower($2) AND birth_date=$3)`, p.ID, in.Name, born).Scan(&listed); err != nil {
		databaseError(w, err)
		return
	}
	if listed {
		problem(w, 409, "This family member is already on your list.")
		return
	}
	var d dependent
	err = tx.QueryRow(r.Context(), `INSERT INTO customer_dependents(account_id,full_name,birth_date,relationship) VALUES($1::text::uuid,$2,$3,$4) RETURNING id, full_name, to_char(birth_date,'YYYY-MM-DD'), relationship`, p.ID, in.Name, born, in.Relationship).Scan(&d.ID, &d.Name, &d.BirthDate, &d.Relationship)
	if err == nil {
		err = tx.Commit(r.Context())
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 201, d)
}

func (a app) customerRemoveDependent(w http.ResponseWriter, r *http.Request, p customerPrincipal, _ string) {
	tag, err := a.db.Exec(r.Context(), `UPDATE customer_dependents SET retired_at=clock_timestamp() WHERE id=$1::text::bigint AND account_id=$2::text::uuid AND retired_at IS NULL`, r.PathValue("id"), p.ID)
	if err != nil {
		problem(w, 404, "Dependent not found.")
		return
	}
	if tag.RowsAffected() == 0 {
		problem(w, 404, "Dependent not found.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type bookingRequest struct {
	ID            int64   `json:"id"`
	For           string  `json:"for"`
	Department    string  `json:"department"`
	PreferredDate string  `json:"preferredDate"`
	Window        string  `json:"window"`
	Reason        string  `json:"reason"`
	Status        string  `json:"status"`
	ResponseNote  *string `json:"responseNote"`
	Version       int     `json:"version"`
	CreatedAt     string  `json:"createdAt"`
}

const bookingSelect = `SELECT b.id, COALESCE(d.full_name, c.display_name), COALESCE(dep.name,'Any department'), to_char(b.preferred_date,'YYYY-MM-DD'), b.preferred_window, b.reason, b.status, b.response_note, b.version, to_char(b.created_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS"Z"')
 FROM online_booking_requests b JOIN customer_accounts c ON c.id=b.account_id LEFT JOIN customer_dependents d ON d.id=b.dependent_id LEFT JOIN facility_departments dep ON dep.id=b.department_id`

func (a app) customerBookingRequests(w http.ResponseWriter, r *http.Request, p customerPrincipal, _ string) {
	rows, err := a.db.Query(r.Context(), bookingSelect+` WHERE b.account_id=$1::text::uuid ORDER BY b.created_at DESC LIMIT 50`, p.ID)
	if err != nil {
		databaseError(w, err)
		return
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[bookingRequest])
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, append([]bookingRequest{}, list...))
}

func (a app) customerCreateBookingRequest(w http.ResponseWriter, r *http.Request, p customerPrincipal, facility string) {
	var in struct {
		DependentID  *int64 `json:"dependentId"`
		DepartmentID *int64 `json:"departmentId"`
		Date         string `json:"date"`
		Window       string `json:"window"`
		Reason       string `json:"reason"`
		Phone        string `json:"phone"`
	}
	if !decode(w, r, &in) {
		return
	}
	date, err := time.ParseInLocation("2006-01-02", in.Date, a.zone)
	var today time.Time
	y, m, d := time.Now().In(a.zone).Date()
	today = time.Date(y, m, d, 0, 0, 0, 0, a.zone)
	if err != nil || date.Before(today) || date.After(today.AddDate(0, 0, customerHorizonDays)) {
		problem(w, 400, "Choose a date within the next 90 days.")
		return
	}
	if !customerWindows[in.Window] || !validFreeText(in.Reason, 3, 300) {
		problem(w, 400, "Say briefly why you want to be seen (3 to 300 characters) and choose a time of day.")
		return
	}
	if in.Phone != "" && !validPhone(in.Phone) {
		problem(w, 400, "Enter a valid phone number or leave it blank.")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	if _, err = tx.Exec(r.Context(), `SELECT 1 FROM customer_accounts WHERE id=$1::text::uuid FOR UPDATE`, p.ID); err != nil {
		databaseError(w, err)
		return
	}
	if in.DependentID != nil {
		var owned bool
		if err = tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM customer_dependents WHERE id=$1 AND account_id=$2::text::uuid AND retired_at IS NULL)`, *in.DependentID, p.ID).Scan(&owned); err != nil {
			databaseError(w, err)
			return
		}
		if !owned {
			problem(w, 404, "Dependent not found.")
			return
		}
	}
	if in.DepartmentID != nil {
		var ok bool
		if err = tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM facility_departments WHERE id=$1 AND facility_id=$2::text::uuid AND active AND kind NOT IN ('billing','stores','reception'))`, *in.DepartmentID, facility).Scan(&ok); err != nil {
			databaseError(w, err)
			return
		}
		if !ok {
			problem(w, 400, "Choose one of the listed departments.")
			return
		}
	}
	var open int
	if err = tx.QueryRow(r.Context(), `SELECT count(*) FROM online_booking_requests WHERE account_id=$1::text::uuid AND status='requested'`, p.ID).Scan(&open); err != nil {
		databaseError(w, err)
		return
	}
	if open >= customerMaxOpen {
		problem(w, 409, "You have 5 requests waiting for a reply. Cancel one or wait for the clinic to answer.")
		return
	}
	var twice bool
	if err = tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM online_booking_requests WHERE account_id=$1::text::uuid AND status='requested'
 AND dependent_id IS NOT DISTINCT FROM $2 AND department_id IS NOT DISTINCT FROM $3 AND preferred_date=$4 AND preferred_window=$5 AND lower(reason)=lower($6))`,
		p.ID, in.DependentID, in.DepartmentID, date.Format("2006-01-02"), in.Window, in.Reason).Scan(&twice); err != nil {
		databaseError(w, err)
		return
	}
	if twice {
		problem(w, 409, "You already sent this request. The clinic will reply to it.")
		return
	}
	phone := in.Phone
	if phone == "" {
		phone = p.Phone
	}
	var id int64
	err = tx.QueryRow(r.Context(), `INSERT INTO online_booking_requests(account_id,dependent_id,department_id,preferred_date,preferred_window,reason,contact_phone) VALUES($1::text::uuid,$2,$3,$4,$5,$6,NULLIF($7,'')) RETURNING id`, p.ID, in.DependentID, in.DepartmentID, date.Format("2006-01-02"), in.Window, in.Reason, phone).Scan(&id)
	if err == nil {
		err = tx.Commit(r.Context())
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 201, map[string]int64{"id": id})
}

func (a app) customerCancelBookingRequest(w http.ResponseWriter, r *http.Request, p customerPrincipal, _ string) {
	tag, err := a.db.Exec(r.Context(), `UPDATE online_booking_requests SET status='cancelled', version=version+1, decided_at=clock_timestamp() WHERE id=$1::text::bigint AND account_id=$2::text::uuid AND status='requested'`, r.PathValue("id"), p.ID)
	if err != nil || tag.RowsAffected() == 0 {
		problem(w, 409, "Only a request that is still waiting can be cancelled.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- staff side ------------------------------------------------------------

type staffBookingRequest struct {
	bookingRequest
	Requester string  `json:"requester"`
	Email     string  `json:"email"`
	Phone     *string `json:"phone"`
	BirthDate *string `json:"birthDate"`
}

func (a app) listBookingRequests(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	if status == "" {
		status = "requested"
	}
	if status != "requested" && status != "all" {
		problem(w, 400, "Use status=requested or status=all.")
		return
	}
	q := strings.Replace(bookingSelect, " FROM online_booking_requests b", ", c.display_name, c.email, b.contact_phone, to_char(d.birth_date,'YYYY-MM-DD') FROM online_booking_requests b", 1)
	rows, err := a.db.Query(r.Context(), q+` WHERE ($1='all' OR b.status='requested') ORDER BY b.created_at DESC LIMIT 200`, status)
	if err != nil {
		databaseError(w, err)
		return
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[staffBookingRequest])
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, append([]staffBookingRequest{}, list...))
}

func (a app) decideBookingRequest(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Action  string `json:"action"`
		Note    string `json:"note"`
		Version int    `json:"version"`
	}
	if !decode(w, r, &in) {
		return
	}
	next := map[string]string{"confirm": "confirmed", "decline": "declined"}[in.Action]
	if next == "" || !validFreeText(in.Note, 3, 300) || in.Version < 1 {
		problem(w, 400, "Say what the patient should do next (3 to 300 characters): the confirmed time, or the reason for declining.")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	if !a.authorizeStaffWrite(w, r, tx, receptionWrite) {
		return
	}
	principal := requestStaffPrincipal(r)
	var actor any
	if principal.StaffID != "" {
		actor = principal.StaffID
	}
	tag, err := tx.Exec(r.Context(), `UPDATE online_booking_requests SET status=$1, response_note=$2, decided_by=$3::text::uuid, decided_at=clock_timestamp(), version=version+1 WHERE id=$4::text::bigint AND status='requested' AND version=$5`, next, in.Note, actor, r.PathValue("id"), in.Version)
	if err != nil {
		databaseError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		problem(w, 409, "This request was already answered or changed. Refresh the list.")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		databaseError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
