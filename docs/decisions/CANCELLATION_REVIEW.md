# Cancellation review after reception handoff

Status: design in progress, 9 December 2026. This proposal advances issues #8
and #5; it does not claim a clinical encounter or order has been cancelled.

Reception handoff is an administrative event. Once a visit has been checked in,
arrived late or handed off, an ordinary scheduled cancellation must not erase the
possibility of downstream work. An authenticated receptionist can instead open a
linked cancellation review with a reason, stable request key and current database
instance. The appointment remains in its existing state while the review is open.
Only one unresolved review may exist per appointment. The transaction stores the
requesting staff member as accountable owner, the original appointment state and
an immutable creation event. Replaying the same request returns its receipt;
reusing the key for different details conflicts.

A staff worklist shows open reviews, their original owner, requested receiver,
acceptance state and the history of attempts. A receiver must explicitly accept
before ownership transfers. A decline or unavailable receiver records an event
and leaves responsibility with the original owner. Acceptance and any subsequent
resolution must recheck current staff authorization in the same transaction.
A review can be resolved only with an explicit disposition and evidence text;
record the actor and retain the entire event trail. No action asserts that clinical
orders were stopped, and no notification is represented as delivered without a
separate delivery mechanism.

Concurrent requests, acceptance and resolution must serialize on the review or
appointment row. State changes and audit events commit together. Stale database
identities and revoked sessions must fail before a write. The exact retry receipt
must survive later state changes. A staff-only endpoint exposes the worklist;
public queue feeds must not expose review details. The broader shared task system,
receiver roles, escalation policy and clinical integrations remain open in #5.

Verification should cover authorization and revocation, concurrent creation,
retry after state changes, ownership retained on decline, acceptance before
transfer, resolution evidence, and absence of unintended appointment or clinical
state changes. Batch these checks with the implementation in one isolated LOQ run
before publishing.

## Review action revisions

The worklist includes a persisted `revision`. Each new action must provide the
displayed value as `expectedRevision`; stale actions receive a conflict and
require a refreshed worklist. A committed request is replayed before the current
revision is checked, and its original precondition is part of the idempotency
key's payload. Existing reviews migrate to revision 1. Pre-upgrade committed
actions have a null precondition and can still be replayed without the field;
new actions without it are rejected. Clients must refresh and send the revision
before creating new actions, while keeping old pending requests intact for replay.
