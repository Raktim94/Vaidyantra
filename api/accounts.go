package main

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Real installations: the first person to open the app finishes setup with a
// one-time token that only the person running the server can read, becomes the
// facility administrator, and then adds colleagues with their own passwords.
// There are no built-in accounts and no sample data.

const localIssuer = "local"

var passwordIterations = 600_000

var usernamePattern = regexp.MustCompile(`^[a-z0-9._-]{3,40}$`)

// Roles an administrator may hand out.
var assignableRoles = map[string]string{
	"facility_admin":   "Administrator",
	"receptionist":     "Receptionist",
	"reception_viewer": "Reception viewer",
	"identity_steward": "Identity steward",
	"scheduling_admin": "Scheduling administrator",
	"doctor":           "Doctor",
	"nurse":            "Nurse",
	"lab_technician":   "Laboratory technician",
	"pharmacist":       "Pharmacist",
	"stores_manager":   "Stores manager",
	"stores_viewer":    "Stores viewer",
	"bed_manager":      "Bed manager",
	"housekeeping":     "Housekeeping",
}

func hashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	sum, err := pbkdf2.Key(sha256.New, password, salt, passwordIterations, 32)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("pbkdf2-sha256$%d$%s$%s", passwordIterations, base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(sum)), nil
}

func verifyPassword(stored, password string) bool {
	parts := strings.Split(stored, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" {
		return false
	}
	iterations, err := strconv.Atoi(parts[1])
	if err != nil || iterations < 1 || iterations > 5_000_000 {
		return false
	}
	salt, err1 := base64.RawStdEncoding.DecodeString(parts[2])
	want, err2 := base64.RawStdEncoding.DecodeString(parts[3])
	if err1 != nil || err2 != nil || len(want) != 32 {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, password, salt, iterations, 32)
	return err == nil && subtle.ConstantTimeCompare(got, want) == 1
}

// Verifying an unknown username costs the same as a known one.
var dummyPasswordHash, _ = hashPassword("not-a-real-password")

func validPassword(password string) string {
	switch {
	case len([]rune(password)) < 10:
		return "Use a password of at least 10 characters."
	case len(password) > 128:
		return "Use a password of at most 128 bytes."
	case strings.EqualFold(password, strings.Repeat(password[:1], len(password))):
		return "Use a password that is not one repeated character."
	}
	return ""
}

// ---- setup token -----------------------------------------------------------

type setupGate struct {
	mu       sync.Mutex
	token    string
	failures []time.Time
}

func newSetupToken() (string, error) {
	var b [18]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}

// loadSetupToken returns FRONT_DESK_SETUP_TOKEN when set, otherwise a fresh
// token. The token is logged and, when FRONT_DESK_DATA_DIR is writable, written
// to <dir>/setup-token (0600) so it survives a missed log line.
func loadSetupToken() (string, error) {
	token := strings.TrimSpace(os.Getenv("FRONT_DESK_SETUP_TOKEN"))
	if token == "" {
		var err error
		if token, err = newSetupToken(); err != nil {
			return "", err
		}
	} else if len(token) < 16 {
		return "", errors.New("FRONT_DESK_SETUP_TOKEN must be at least 16 characters")
	}
	if dir := os.Getenv("FRONT_DESK_DATA_DIR"); dir != "" {
		if err := os.WriteFile(filepath.Join(dir, "setup-token"), []byte(token+"\n"), 0o600); err != nil {
			log.Printf("Could not write the setup token file in %s: %v", dir, err)
		}
	}
	return token, nil
}

func clearSetupTokenFile() {
	if dir := os.Getenv("FRONT_DESK_DATA_DIR"); dir != "" {
		_ = os.Remove(filepath.Join(dir, "setup-token"))
	}
}

// At most 10 wrong tokens per 15 minutes, for the whole server.
func (g *setupGate) allow() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	cutoff := time.Now().Add(-15 * time.Minute)
	kept := g.failures[:0]
	for _, at := range g.failures {
		if at.After(cutoff) {
			kept = append(kept, at)
		}
	}
	g.failures = kept
	return len(g.failures) < 10
}

func (g *setupGate) fail() {
	g.mu.Lock()
	g.failures = append(g.failures, time.Now())
	g.mu.Unlock()
}

func (g *setupGate) matches(candidate string) bool {
	return g.token != "" && subtle.ConstantTimeCompare([]byte(candidate), []byte(g.token)) == 1
}

func (a app) setupDone(ctx context.Context) (bool, string, error) {
	var done bool
	var name *string
	err := a.db.QueryRow(ctx, `SELECT setup_completed_at IS NOT NULL, name FROM staff_facility WHERE singleton`).Scan(&done, &name)
	if name == nil {
		return done, "", err
	}
	return done, *name, err
}

// Public: tells the browser whether to show the setup screen or the sign-in screen.
func (a app) setupStatus(w http.ResponseWriter, r *http.Request) {
	done, name, err := a.setupDone(r.Context())
	if err != nil {
		databaseError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	respond(w, 200, map[string]any{"setupRequired": !done, "facilityName": name, "demo": !a.real, "demoSignIn": a.demoSignIn})
}

// Lets the wizard reject a wrong token before the operator types everything else.
// Wrong guesses count toward the same lockout as the final submission.
func (a app) verifySetupToken(w http.ResponseWriter, r *http.Request) {
	var input struct{ Token string }
	if !decode(w, r, &input) {
		return
	}
	if done, _, err := a.setupDone(r.Context()); err != nil {
		databaseError(w, err)
		return
	} else if done {
		problem(w, 409, "Setup is already complete. Sign in instead.")
		return
	}
	if !a.setup.allow() {
		problem(w, 429, "Too many incorrect setup tokens. Wait 15 minutes, then try again.")
		return
	}
	if !a.setup.matches(strings.TrimSpace(input.Token)) {
		a.setup.fail()
		problem(w, 403, "That setup token is not correct. Copy it from the server log or the setup-token file.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a app) completeSetup(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Token        string
		FacilityName string
		Profile      facilityProfile
		Departments  []departmentInput
		Name         string
		Username     string
		Password     string
	}
	if !decode(w, r, &input) {
		return
	}
	if !a.setup.allow() {
		problem(w, 429, "Too many incorrect setup tokens. Wait 15 minutes, then try again.")
		return
	}
	// The wizard sends the whole profile; a plain facilityName still works.
	profile := input.Profile
	if profile.Name == "" {
		profile.Name = input.FacilityName
	}
	if msg := profile.clean(); msg != "" {
		problem(w, 400, msg)
		return
	}
	if len(input.Departments) > maxDepartments {
		problem(w, 400, "Too many departments for one facility.")
		return
	}
	facility, name, username := profile.Name, strings.TrimSpace(input.Name), strings.ToLower(strings.TrimSpace(input.Username))
	switch {
	case name == "" || len([]rune(name)) > 80:
		problem(w, 400, "Enter your name (up to 80 characters).")
		return
	case !usernamePattern.MatchString(username):
		problem(w, 400, "Choose a username of 3–40 letters, digits, dots, dashes or underscores.")
		return
	}
	if msg := validPassword(input.Password); msg != "" {
		problem(w, 400, msg)
		return
	}
	hash, err := hashPassword(input.Password)
	if err != nil {
		databaseError(w, err)
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	if _, err = tx.Exec(r.Context(), `SELECT pg_advisory_xact_lock(hashtext('vaidyantra-setup'))`); err != nil {
		databaseError(w, err)
		return
	}
	var done bool
	if err = tx.QueryRow(r.Context(), `SELECT setup_completed_at IS NOT NULL FROM staff_facility WHERE singleton FOR UPDATE`).Scan(&done); err != nil {
		databaseError(w, err)
		return
	}
	if done {
		problem(w, 409, "Setup is already complete. Sign in instead.")
		return
	}
	if !a.setup.matches(strings.TrimSpace(input.Token)) {
		a.setup.fail()
		problem(w, 403, "That setup token is not correct. Copy it from the server log or the setup-token file.")
		return
	}
	var staffID string
	if err = tx.QueryRow(r.Context(), `INSERT INTO staff_accounts(issuer,subject,display_name,username,password_hash) VALUES($1,$2,$3,$2,$4) RETURNING id::text`,
		localIssuer, username, name, hash).Scan(&staffID); err != nil {
		databaseError(w, err)
		return
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO staff_grants(staff_id,facility_id,role) SELECT $1::text::uuid,id,'facility_admin' FROM staff_facility WHERE singleton`, staffID); err != nil {
		databaseError(w, err)
		return
	}
	var facilityID string
	if err = tx.QueryRow(r.Context(), `UPDATE staff_facility SET name=$1, facility_type=$2, address=$3, phone=$4, email=$5, registration_id=$6, setup_completed_at=clock_timestamp() WHERE singleton RETURNING id::text`,
		facility, nullable(profile.Type), nullable(profile.Address), nullable(profile.Phone), nullable(profile.Email), nullable(profile.RegistrationID)).Scan(&facilityID); err != nil {
		databaseError(w, err)
		return
	}
	if msg, derr := insertDepartments(r.Context(), tx, facilityID, input.Departments); derr != nil || msg != "" {
		if derr != nil {
			databaseError(w, derr)
		} else {
			problem(w, 400, msg)
		}
		return
	}
	if err = facilityAudit(r.Context(), tx, staffID, "facility.setup_completed", "departments: "+strconv.Itoa(len(input.Departments))); err != nil {
		databaseError(w, err)
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		databaseError(w, err)
		return
	}
	a.setup.mu.Lock()
	a.setup.token = ""
	a.setup.mu.Unlock()
	clearSetupTokenFile()
	log.Printf("Setup complete: facility %q, administrator %q.", facility, username)
	a.issueSession(w, r, username)
}

func (a app) issueSession(w http.ResponseWriter, r *http.Request, username string) {
	token, err := a.createStaffSession(r.Context(), localIssuer, username)
	if err != nil {
		databaseError(w, err)
		return
	}
	http.SetCookie(w, staffSessionCookieFor(r, token))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

// ---- sign-in ---------------------------------------------------------------

func (a app) passwordLogin(w http.ResponseWriter, r *http.Request) {
	var input struct{ Username, Password string }
	if !decode(w, r, &input) {
		return
	}
	username := strings.ToLower(strings.TrimSpace(input.Username))
	const generic = "Incorrect username or password."
	var id, hash string
	var enabled bool
	var lockedUntil *time.Time
	err := a.db.QueryRow(r.Context(), `SELECT id::text, COALESCE(password_hash,''), enabled, locked_until FROM staff_accounts WHERE issuer=$1 AND username=$2`, localIssuer, username).Scan(&id, &hash, &enabled, &lockedUntil)
	if errors.Is(err, pgx.ErrNoRows) {
		verifyPassword(dummyPasswordHash, input.Password)
		problem(w, 401, generic)
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if lockedUntil != nil && lockedUntil.After(time.Now()) {
		problem(w, 429, "Too many incorrect attempts. Try again in 15 minutes or ask an administrator to reset your password.")
		return
	}
	if hash == "" || !verifyPassword(hash, input.Password) || !enabled {
		if hash != "" && enabled {
			if _, err := a.db.Exec(r.Context(), `UPDATE staff_accounts SET failed_logins=failed_logins+1, locked_until=CASE WHEN failed_logins+1>=10 THEN clock_timestamp()+interval '15 minutes' ELSE locked_until END WHERE id=$1::text::uuid`, id); err != nil {
				databaseError(w, err)
				return
			}
		}
		problem(w, 401, generic)
		return
	}
	if _, err := a.db.Exec(r.Context(), `UPDATE staff_accounts SET failed_logins=0, locked_until=NULL WHERE id=$1::text::uuid`, id); err != nil {
		databaseError(w, err)
		return
	}
	a.issueSession(w, r, username)
}

func (a app) changeOwnPassword(w http.ResponseWriter, r *http.Request) {
	var input struct{ Current, New string }
	if !decode(w, r, &input) {
		return
	}
	if msg := validPassword(input.New); msg != "" {
		problem(w, 400, msg)
		return
	}
	principal := requestStaffPrincipal(r)
	var hash string
	if err := a.db.QueryRow(r.Context(), `SELECT COALESCE(password_hash,'') FROM staff_accounts WHERE id=$1::text::uuid AND issuer=$2`, principal.StaffID, localIssuer).Scan(&hash); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			problem(w, 400, "This account does not use a password.")
			return
		}
		databaseError(w, err)
		return
	}
	if hash == "" || !verifyPassword(hash, input.Current) {
		problem(w, 403, "Your current password is not correct.")
		return
	}
	if input.Current == input.New {
		problem(w, 400, "Choose a password you have not used just now.")
		return
	}
	next, err := hashPassword(input.New)
	if err != nil {
		databaseError(w, err)
		return
	}
	// Recheck the session and password under a transaction lock. A reset,
	// revocation or concurrent password change must not be overwritten.
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	current, _, err := readStaffSession(r, tx, true)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && current.StaffID != principal.StaffID) {
		problem(w, 401, "Your session has ended. Please sign in again.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	var username string
	err = tx.QueryRow(r.Context(), `UPDATE staff_accounts SET password_hash=$2, must_change_password=false, session_generation=gen_random_uuid() WHERE id=$1::text::uuid AND issuer=$3 AND password_hash=$4 RETURNING username`, principal.StaffID, next, localIssuer, hash).Scan(&username)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 409, "Your password changed. Please sign in again.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		databaseError(w, err)
		return
	}
	a.issueSession(w, r, username)
}

// ---- staff management ------------------------------------------------------

type accountEntry struct {
	StaffID            string     `json:"staffId"`
	DisplayName        string     `json:"displayName"`
	Username           *string    `json:"username"`
	Role               string     `json:"role"`
	Enabled            bool       `json:"enabled"`
	MustChangePassword bool       `json:"mustChangePassword"`
	LockedUntil        *time.Time `json:"lockedUntil"`
	DepartmentID       *int64     `json:"departmentId"`
	Department         *string    `json:"department"`
}

func (a app) listAccounts(w http.ResponseWriter, r *http.Request) {
	var offset int64
	if raw := r.URL.Query().Get("offset"); raw != "" {
		value, err := strconv.ParseInt(raw, 10, 32)
		if err != nil || value < 0 || value > 1000000 {
			problem(w, 400, "Select a valid team page.")
			return
		}
		offset = value
	}
	query := strings.TrimSpace(r.URL.Query().Get("search"))
	if len(query) > 80 {
		problem(w, 400, "Search text must be at most 80 bytes.")
		return
	}
	role := r.URL.Query().Get("role")
	if role != "" {
		if _, ok := assignableRoles[role]; !ok {
			problem(w, 400, "Select a valid role.")
			return
		}
	}
	department := r.URL.Query().Get("department")
	var departmentID int64
	if department != "" && department != "none" {
		value, err := strconv.ParseInt(department, 10, 64)
		if err != nil || value < 1 {
			problem(w, 400, "Select a valid department.")
			return
		}
		departmentID = value
	}
	scope := r.URL.Query().Get("assignmentScope")
	if scope != "" && scope != "primary" && scope != "any" {
		problem(w, 400, "Select a valid assignment scope.")
		return
	}
	principal := requestStaffPrincipal(r)
	rows, err := a.db.Query(r.Context(), `SELECT s.id::text, COALESCE(s.display_name,''), s.username, g.role, s.enabled, s.must_change_password, s.locked_until, g.department_id, d.name
 FROM staff_accounts s JOIN staff_grants g ON g.staff_id=s.id LEFT JOIN facility_departments d ON d.id=g.department_id WHERE g.facility_id=$1::text::uuid AND g.is_primary AND s.issuer=$2 AND ($3='' OR strpos(lower(COALESCE(s.display_name,'')),lower($3))>0 OR strpos(lower(COALESCE(s.username,'')),lower($3))>0) AND EXISTS (SELECT 1 FROM staff_grants matched WHERE matched.staff_id=s.id AND matched.facility_id=g.facility_id AND matched.active AND ($8 <> 'any' AND matched.is_primary OR $8 = 'any') AND ($5='' OR matched.role=$5) AND ($6='' OR ($6='none' AND matched.department_id IS NULL) OR matched.department_id=$7)) ORDER BY lower(COALESCE(s.display_name,'')), s.id LIMIT 50 OFFSET $4`, principal.FacilityID, localIssuer, query, offset, role, department, departmentID, scope)
	if err != nil {
		databaseError(w, err)
		return
	}
	entries, err := pgx.CollectRows(rows, pgx.RowToStructByPos[accountEntry])
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, append([]accountEntry{}, entries...))
}

func (a app) createAccount(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Name, Username, Role, Password string
		DepartmentID                   *int64
	}
	if !decode(w, r, &input) {
		return
	}
	name, username := strings.TrimSpace(input.Name), strings.ToLower(strings.TrimSpace(input.Username))
	if _, ok := assignableRoles[input.Role]; !ok {
		problem(w, 400, "Choose a role.")
		return
	}
	switch {
	case name == "" || len([]rune(name)) > 80:
		problem(w, 400, "Enter the person's name (up to 80 characters).")
		return
	case !usernamePattern.MatchString(username):
		problem(w, 400, "Choose a username of 3–40 letters, digits, dots, dashes or underscores.")
		return
	}
	if msg := validPassword(input.Password); msg != "" {
		problem(w, 400, msg)
		return
	}
	hash, err := hashPassword(input.Password)
	if err != nil {
		databaseError(w, err)
		return
	}
	principal := requestStaffPrincipal(r)
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	if !a.authorizeStaffWrite(w, r, tx, staffManage) {
		return
	}
	var id string
	err = tx.QueryRow(r.Context(), `INSERT INTO staff_accounts(issuer,subject,display_name,username,password_hash,must_change_password) VALUES($1,$2,$3,$2,$4,true) ON CONFLICT DO NOTHING RETURNING id::text`, localIssuer, username, name, hash).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 409, "That username is already taken.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if !a.departmentUsable(w, r, tx, principal.FacilityID, input.DepartmentID) {
		return
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO staff_grants(staff_id,facility_id,role,department_id) VALUES($1::text::uuid,$2::text::uuid,$3,$4)`, id, principal.FacilityID, input.Role, input.DepartmentID); err != nil {
		databaseError(w, err)
		return
	}
	if err = auditAccount(r, tx, principal.StaffID, id, "account.created", input.Role+departmentNote(input.DepartmentID)); err != nil {
		databaseError(w, err)
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 201, map[string]string{"staffId": id})
}

func auditAccount(r *http.Request, tx pgx.Tx, actor, target, action, detail string) error {
	_, err := tx.Exec(r.Context(), `INSERT INTO staff_admin_audit(actor_staff_id,target_staff_id,action,detail) VALUES($1::text::uuid,$2::text::uuid,$3,NULLIF($4,''))`, actor, target, action, detail)
	return err
}

func (a app) updateAccount(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Role         *string
		Enabled      *bool
		Password     *string
		DepartmentID *int64 // 0 removes the department assignment
	}
	if !decode(w, r, &input) {
		return
	}
	target := r.PathValue("id")
	principal := requestStaffPrincipal(r)
	if input.Role == nil && input.Enabled == nil && input.Password == nil && input.DepartmentID == nil {
		problem(w, 400, "Nothing to change.")
		return
	}
	if input.Role != nil {
		if _, ok := assignableRoles[*input.Role]; !ok {
			problem(w, 400, "Choose a role.")
			return
		}
	}
	var hash string
	if input.Password != nil {
		if msg := validPassword(*input.Password); msg != "" {
			problem(w, 400, msg)
			return
		}
		var err error
		if hash, err = hashPassword(*input.Password); err != nil {
			databaseError(w, err)
			return
		}
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		databaseError(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	if !a.authorizeStaffWrite(w, r, tx, staffManage) {
		return
	}
	if _, err = tx.Exec(r.Context(), `SELECT pg_advisory_xact_lock(hashtext('vaidyantra-admins'))`); err != nil {
		databaseError(w, err)
		return
	}
	var role string
	var enabled bool
	err = tx.QueryRow(r.Context(), `SELECT g.role, s.enabled FROM staff_accounts s JOIN staff_grants g ON g.staff_id=s.id
 WHERE s.id=$1::text::uuid AND g.facility_id=$2::text::uuid AND s.issuer=$3 AND g.is_primary FOR UPDATE OF s, g`, target, principal.FacilityID, localIssuer).Scan(&role, &enabled)
	if errors.Is(err, pgx.ErrNoRows) || (err != nil && strings.Contains(err.Error(), "invalid input syntax for type uuid")) {
		problem(w, 404, "That account was not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	losesAdmin := role == "facility_admin" && enabled && ((input.Role != nil && *input.Role != "facility_admin") || (input.Enabled != nil && !*input.Enabled))
	if losesAdmin {
		var others int
		if err = tx.QueryRow(r.Context(), `SELECT count(*) FROM staff_accounts s JOIN staff_grants g ON g.staff_id=s.id WHERE g.facility_id=$1::text::uuid AND g.role='facility_admin' AND s.enabled AND s.id<>$2::text::uuid`, principal.FacilityID, target).Scan(&others); err != nil {
			databaseError(w, err)
			return
		}
		if others == 0 {
			problem(w, 409, "Keep at least one enabled administrator. Make someone else an administrator first.")
			return
		}
	}
	if input.Role != nil && *input.Role != role {
		if _, err = tx.Exec(r.Context(), `UPDATE staff_grants SET role=$3 WHERE staff_id=$1::text::uuid AND facility_id=$2::text::uuid AND is_primary`, target, principal.FacilityID, *input.Role); err != nil {
			var conflict *pgconn.PgError
			if errors.As(err, &conflict) && conflict.Code == "23505" {
				problem(w, 409, "That active assignment already exists.")
				return
			}
			databaseError(w, err)
			return
		}
		// A new role needs a fresh sign-in.
		if _, err = tx.Exec(r.Context(), `UPDATE staff_accounts SET session_generation=gen_random_uuid() WHERE id=$1::text::uuid`, target); err != nil {
			databaseError(w, err)
			return
		}
		if err = auditAccount(r, tx, principal.StaffID, target, "account.role_changed", role+" -> "+*input.Role); err != nil {
			databaseError(w, err)
			return
		}
	}
	if input.DepartmentID != nil {
		department := input.DepartmentID
		if *department == 0 {
			department = nil
		}
		if !a.departmentUsable(w, r, tx, principal.FacilityID, department) {
			return
		}
		if _, err = tx.Exec(r.Context(), `UPDATE staff_grants SET department_id=$3 WHERE staff_id=$1::text::uuid AND facility_id=$2::text::uuid AND is_primary`, target, principal.FacilityID, department); err != nil {
			var conflict *pgconn.PgError
			if errors.As(err, &conflict) && conflict.Code == "23505" {
				problem(w, 409, "That active assignment already exists.")
				return
			}
			databaseError(w, err)
			return
		}
		if err = facilityAudit(r.Context(), tx, principal.StaffID, "account.department_changed", target); err != nil {
			databaseError(w, err)
			return
		}
	}
	if input.Enabled != nil && *input.Enabled != enabled {
		if _, err = tx.Exec(r.Context(), `UPDATE staff_accounts SET enabled=$2, failed_logins=0, locked_until=NULL WHERE id=$1::text::uuid`, target, *input.Enabled); err != nil {
			databaseError(w, err)
			return
		}
		action := "account.enabled"
		if !*input.Enabled {
			action = "account.disabled"
		}
		if err = auditAccount(r, tx, principal.StaffID, target, action, ""); err != nil {
			databaseError(w, err)
			return
		}
	}
	if input.Password != nil {
		if _, err = tx.Exec(r.Context(), `UPDATE staff_accounts SET password_hash=$2, must_change_password=true, failed_logins=0, locked_until=NULL, session_generation=gen_random_uuid() WHERE id=$1::text::uuid`, target, hash); err != nil {
			databaseError(w, err)
			return
		}
		if err = auditAccount(r, tx, principal.StaffID, target, "account.password_reset", ""); err != nil {
			databaseError(w, err)
			return
		}
	}
	if err = tx.Commit(r.Context()); err != nil {
		databaseError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// departmentUsable rejects a department that is missing, inactive or belongs to another facility.
func (a app) departmentUsable(w http.ResponseWriter, r *http.Request, tx pgx.Tx, facilityID string, id *int64) bool {
	if id == nil {
		return true
	}
	var active bool
	err := tx.QueryRow(r.Context(), `SELECT active FROM facility_departments WHERE id=$1 AND facility_id=$2::text::uuid`, *id, facilityID).Scan(&active)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 400, "Choose a department from this facility's list.")
		return false
	}
	if err != nil {
		databaseError(w, err)
		return false
	}
	if !active {
		problem(w, 400, "That department is switched off. Reactivate it first.")
		return false
	}
	return true
}

func departmentNote(id *int64) string {
	if id == nil {
		return ""
	}
	return ", department " + strconv.FormatInt(*id, 10)
}
