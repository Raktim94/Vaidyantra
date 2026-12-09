# Staff reception interface

Status: design in progress, 9 December 2026. The existing browser is an
anonymous synthetic demo. Staff endpoints already enforce authorization and
CSRF but the demo client does not obtain a staff session or include its CSRF
token. The user interface must not claim those operations work until it does.

The staff workspace should first load `/api/staff/session`, display the actual
server-derived role and avoid showing privileged controls until the corresponding
read succeeds. Every mutation must use that session's CSRF token, current queue
row's database instance and a stable idempotency key where required. A failed or
expired session must clear protected state and require fresh authentication;
client-supplied roles never confer access. A network failure after a mutation
must preserve the original request and key for explicit recovery.

Reception needs actionable delay and notice follow-up, late/no-show handling,
message drafts, queue policy application and linked cancellation review. The
scheduling administrator needs policy and message-template publication. A
public ticket display must use only the public feed and must not share patient
rows, staff session information or internal IDs. This interface cannot provide
sign-in until a verified identity provider is selected; session issuance remains
an integration boundary. The synthetic mode remains available independently.

Implement and verify with staff sessions created by the test fixture, including
role restrictions, CSRF, stale database replacement, retries and absence of
patient identity in public display. Do not infer a hospital's approved operational
policy or send patient communications from the interface.
