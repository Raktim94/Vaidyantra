package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
)

const staffCookie = "__Host-vaidyantra-staff"
const sessionLifetime = 8 * time.Hour

type permission string

const (
	receptionRead   permission = "reception.read"
	receptionWrite  permission = "reception.write"
	scheduleRead    permission = "schedule.read"
	schedulePublish permission = "schedule.publish"
	staffSelf       permission = "staff.self"
	identityResolve permission = "identity.resolve"
	inventoryRead   permission = "inventory.read"
	inventoryWrite  permission = "inventory.write"
	clinicalRead    permission = "clinical.read"
	clinicalWrite   permission = "clinical.write"
)

type staffPrincipal struct {
	StaffID    string    `json:"staffId"`
	FacilityID string    `json:"facilityId"`
	Role       string    `json:"role"`
	ExpiresAt  time.Time `json:"expiresAt"`
	instanceID string
}

type staffPrincipalKey struct{}

func requestStaffPrincipal(r *http.Request) staffPrincipal {
	principal, _ := r.Context().Value(staffPrincipalKey{}).(staffPrincipal)
	return principal
}

func (p staffPrincipal) allows(required permission) bool {
	switch p.Role {
	case "receptionist":
		return required == receptionRead || required == receptionWrite || required == scheduleRead || required == staffSelf
	case "reception_viewer":
		return required == receptionRead || required == scheduleRead || required == staffSelf
	case "doctor":
		// A clinician sees today's reception progress and signs visit notes for handed-off visits.
		// Reception cannot read or write those notes.
		return required == receptionRead || required == scheduleRead || required == staffSelf || required == clinicalRead || required == clinicalWrite
	case "identity_steward":
		// Everything a receptionist can do, plus identity decisions a receptionist cannot make.
		return required == receptionRead || required == receptionWrite || required == scheduleRead || required == staffSelf || required == identityResolve
	case "stores_manager":
		return required == inventoryRead || required == inventoryWrite || required == staffSelf
	case "stores_viewer":
		return required == inventoryRead || required == staffSelf
	case "scheduling_admin":
		return required == scheduleRead || required == schedulePublish || required == staffSelf
	default:
		return false
	}
}

func sessionDigest(token string) [32]byte { return sha256.Sum256([]byte(token)) }
func csrfToken(token string) string {
	digest := sha256.Sum256([]byte("vaidyantra-csrf:" + token))
	return base64.RawURLEncoding.EncodeToString(digest[:])
}

// Internal issuance boundary: call only after verifying the selected IdP's identity
// and mapping its issuer/subject to a server-owned staff account. No HTTP route
// accepts a staff ID or role to create sessions.
func (a app) createStaffSession(ctx context.Context, issuer, subject string) (string, error) {
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(random[:])
	digest := sessionDigest(token)
	command, err := a.db.Exec(ctx, `INSERT INTO staff_sessions (token_hash, staff_id, facility_id, instance_id, account_generation, expires_at)
 SELECT $1, s.id, g.facility_id, i.id, s.session_generation, clock_timestamp() + $4::bigint * interval '1 second'
 FROM staff_accounts s JOIN staff_grants g ON g.staff_id = s.id
 JOIN staff_facility f ON f.id = g.facility_id CROSS JOIN demo_instance i
 WHERE s.issuer = $2 AND s.subject = $3 AND s.enabled AND i.singleton AND f.singleton`, digest[:], issuer, subject, int64(sessionLifetime.Seconds()))
	if err != nil {
		return "", err
	}
	if command.RowsAffected() != 1 {
		return "", pgx.ErrNoRows
	}
	return token, nil
}

func staffSessionCookie(token string) *http.Cookie {
	return &http.Cookie{Name: staffCookie, Value: token, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: int(sessionLifetime.Seconds())}
}

func requestSessionToken(r *http.Request) string {
	// Ambiguous duplicate cookies must not select an arbitrary credential.
	cookies := r.CookiesNamed(staffCookie)
	if len(cookies) != 1 {
		return ""
	}
	token := cookies[0].Value
	decoded, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(decoded) != 32 || base64.RawURLEncoding.EncodeToString(decoded) != token {
		return ""
	}
	return token
}

func (a app) staffSession(r *http.Request) (staffPrincipal, string, error) {
	return readStaffSession(r, a.db, false)
}

func readStaffSession(r *http.Request, db rowQuerier, lock bool) (staffPrincipal, string, error) {
	var principal staffPrincipal
	token := requestSessionToken(r)
	if token == "" {
		return principal, "", pgx.ErrNoRows
	}
	digest := sessionDigest(token)
	query := `SELECT s.staff_id::text, s.facility_id::text, g.role, s.expires_at, s.instance_id::text
 FROM staff_sessions s JOIN staff_accounts a ON a.id = s.staff_id
 JOIN staff_grants g ON g.staff_id = s.staff_id AND g.facility_id = s.facility_id
 JOIN staff_facility f ON f.id = s.facility_id CROSS JOIN demo_instance i
 WHERE s.token_hash = $1 AND s.revoked_at IS NULL AND s.expires_at > clock_timestamp()
 AND a.enabled AND s.account_generation = a.session_generation AND f.singleton AND i.singleton AND s.instance_id = i.id`
	if lock {
		query += " FOR SHARE OF a, g, s"
	}
	err := db.QueryRow(r.Context(), query, digest[:]).Scan(
		&principal.StaffID, &principal.FacilityID, &principal.Role, &principal.ExpiresAt, &principal.instanceID)
	return principal, token, err
}

// Keep the session and grant stable until the governed write commits.
func (a app) authorizeStaffWrite(w http.ResponseWriter, r *http.Request, tx pgx.Tx, required permission) bool {
	if !a.staffAccess {
		return true
	}
	expected := requestStaffPrincipal(r)
	current, _, err := readStaffSession(r, tx, true)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 401, "A current staff session is required.")
		return false
	}
	if err != nil {
		databaseError(w, err)
		return false
	}
	if current.StaffID != expected.StaffID || current.FacilityID != expected.FacilityID ||
		current.instanceID != expected.instanceID || !current.allows(required) {
		problem(w, 403, "This staff role cannot perform this action.")
		return false
	}
	return true
}

func (a app) requireStaff(required permission, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.staffAccess {
			next(w, r)
			return
		}
		principal, token, err := a.staffSession(r)
		if errors.Is(err, pgx.ErrNoRows) {
			problem(w, 401, "A current staff session is required.")
			return
		}
		if err != nil {
			databaseError(w, err)
			return
		}
		if !principal.allows(required) {
			problem(w, 403, "This staff role cannot perform this action.")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			expected := csrfToken(token)
			if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-CSRF-Token")), []byte(expected)) != 1 {
				problem(w, 403, "A valid session CSRF token is required.")
				return
			}
		}
		r = r.WithContext(context.WithValue(r.Context(), staffPrincipalKey{}, principal))
		next(w, r)
	}
}

func (a app) currentStaff(w http.ResponseWriter, r *http.Request) {
	if !a.staffAccess {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	principal, token, err := a.staffSession(r)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 401, "A current staff session is required.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, struct {
		staffPrincipal
		CSRFToken string `json:"csrfToken"`
		Instance  string `json:"instance"`
	}{principal, csrfToken(token), principal.instanceID})
}

func (a app) logoutStaff(w http.ResponseWriter, r *http.Request) {
	digest := sessionDigest(requestSessionToken(r))
	if _, err := a.db.Exec(r.Context(), "UPDATE staff_sessions SET revoked_at = clock_timestamp() WHERE token_hash = $1 AND revoked_at IS NULL", digest[:]); err != nil {
		databaseError(w, err)
		return
	}
	cookie := staffSessionCookie("")
	cookie.MaxAge = -1
	cookie.Expires = time.Unix(1, 0)
	http.SetCookie(w, cookie)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}
