# Facility scoping: implementation boundary

Status: in progress. The current application supports one synthetic installation, not multiple facilities. The database enforces a singleton `staff_facility`; the staff session is bound to that facility and the current database instance. Do not add a facility selector until the underlying records and authorization are isolated.

## Work required before switching facilities

1. Introduce facilities and server-owned per-facility grants without trusting a browser-supplied role or facility as authorization. A selected facility must be checked against the current authenticated account, and a switch must issue or bind a session with a validated facility scope. Revoke or reject stale sessions when grants change.
2. Add and backfill facility ownership for patients, appointments, holds, queue and follow-up records, tasks, inventory and other governed records. Define explicit rules for shared patient identity and transfers before allowing cross-facility use. Backfill existing synthetic records to the original facility in an atomic, upgrade-safe migration.
3. Scope reads, writes, unique constraints, foreign keys, idempotency keys, audit records and lock acquisition to the authenticated facility. Database constraints must prevent relationships between records from different facilities, including on child records. Preserve the existing facility-before-staff locking order where applicable.
4. Make policies and their immutable versions facility-specific, preserve the version captured by historical events, and use each facility's configured timezone for date calculations. Remove singleton assumptions only after every governed path has a scoped replacement.
5. Verify two facilities with distinct policies and overlapping example identifiers. Tests must cover cross-facility reads, writes, replay keys, sessions, concurrent booking, policy publication and upgrades, and show that one facility cannot see or alter the other's records. Exercise the role-appropriate dashboard and facility transitions with synthetic data.

This checklist is an engineering plan, not evidence of implementation or readiness. Issue #2 remains open.

## Inventory ownership foundation

Inventory catalogue, intake, ledger, inspection, dispatch and discrepancy records carry facility ownership, backfilled to the existing singleton. Composite foreign keys keep each child in its parent’s facility. The temporary database default still selects the singleton; it must be replaced with authenticated session scope, and all reads, writes, uniqueness and remaining records must be scoped before multi-facility operation.

Catalogue and receipt list, creation and replay, plus item approval and inspection workflows and their worklist, use the facility from the authenticated staff session. Stock, transfer and discrepancy operations also use the staff facility. Other inventory uniqueness rules, other workflow locks, policy/timezone handling and the rest of the application are not yet facility-specific, so this is only a partial boundary.

The shared workflow helper locks the facility identified by the authenticated session before rechecking that session. Booking and policy publication retain their singleton assumptions; all lock paths must be reviewed together before enabling multiple facilities.

Inventory request keys are unique per facility, instance and staff actor. Other identity and delivery uniqueness rules still require review before multiple facilities are enabled.
