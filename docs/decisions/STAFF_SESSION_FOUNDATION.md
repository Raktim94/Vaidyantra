# Staff sessions for synthetic reception

The loopback synthetic server can opt into staff API checks with
`FRONT_DESK_ACCESS_MODE=staff`. The existing anonymous synthetic workflow uses
the default `demo` mode. Both require `FRONT_DESK_DEMO=1` and remain loopback
only. Staff mode is an integration foundation. It has no production browser
sign-in or public session creation endpoint.

`FRONT_DESK_DEMO_STAFF_LOGIN=1` (staff mode only) seeds five fixture accounts
for the synthetic issuer `https://demo-staff.invalid` (two receptionists, viewer,
scheduling administrator, identity steward) and adds `GET /api/staff/demo-accounts`
and `POST /api/staff/demo-login`. The browser sends only a fixture subject; the
server owns the role and facility and issues the normal revocable session. This
verifies no identity and is a development convenience, not authentication. Without
the flag the routes do not exist.

A future verified OIDC callback can issue a session for a provisioned
issuer/subject pair with a grant at the installation's single synthetic
facility. PostgreSQL stores a hash of the opaque token along with its account,
facility, database instance and expiry. The session cookie uses Secure,
HttpOnly and SameSite=Strict. The browser can retrieve the current staff context
and a separate CSRF token with `GET /api/staff/session`. Writes and
`DELETE /api/staff/session` require that token in `X-CSRF-Token`.

Reception viewers can read. Receptionists can read, register and book patients,
and change appointment status. Each request checks the current grant, account
status, session expiry and database instance. Disabling an account invalidates all of its sessions. Re-enabling it requires
fresh issuance. Sessions created before the account generation was introduced
also require fresh issuance.
Grant removal deletes the associated sessions. Logout revokes the token. A
request whose authorization check has already passed can finish after a
concurrent revocation.

Staff-authenticated registrations, new bookings and status changes record the
staff account, installation scope, action and affected record in
`staff_reception_audit`. The write commits with its audit row, and the response
provides the server-generated request ID. The workflow action describes the
purpose of the write. The database retains the recorded identity and scope after
grant removal. Anonymous demo writes keep their existing behavior.

OIDC integration, staff UI, idle locking, protected audit access, human-entered
reasons, delegation and the broader permissions in #3 remain open. The synthetic facility identifies the
whole installation. Multi-facility record isolation and versioned policies
remain in #2.
