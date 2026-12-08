# Staff sessions for synthetic reception

The loopback synthetic server can opt into staff API checks with
`FRONT_DESK_ACCESS_MODE=staff`. The existing anonymous synthetic workflow uses
the default `demo` mode. Both require `FRONT_DESK_DEMO=1` and remain loopback
only. Staff mode is an integration foundation. It has no browser sign-in or
public session creation endpoint.

A future verified OIDC callback can issue a session for a provisioned
issuer/subject pair with a grant at the installation's single synthetic
facility. PostgreSQL stores a hash of the opaque token along with its account,
facility, database instance and expiry. The session cookie uses Secure,
HttpOnly and SameSite=Strict. The browser can retrieve the current staff context
and a separate CSRF token with `GET /api/staff/session`. Writes and
`DELETE /api/staff/session` require that token in `X-CSRF-Token`.

Reception viewers can read. Receptionists can read, register and book patients,
and change appointment status. Each request checks the current grant, account
status, session expiry and database instance. Disabling an account suspends its
unexpired sessions. Re-enabling it restores sessions that otherwise remain valid.
Grant removal deletes the associated sessions. Logout revokes the token. A
request whose authorization check has already passed can finish after a
concurrent revocation.

OIDC integration, staff UI, idle locking, actor attribution on writes and the
broader permissions in #3 remain open. The synthetic facility identifies the
whole installation. Multi-facility record isolation and versioned policies
remain in #2.
