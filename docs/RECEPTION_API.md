# Synthetic reception API

All routes are served from the loopback demo origin. JSON responses are not cached. Writes require `Content-Type: application/json` (charset parameters are supported), at most 4096 bytes, with no unknown fields or trailing objects. Error responses contain an `error` string. Requests from foreign browser origins or foreign Host values are refused by the demo boundary. This is not a production authentication API.

## Patients and queue

- `GET /api/patients?code=0042`: exact optional four digit code; without code, the latest 100 synthetic aliases.
- `POST /api/patients` with `{ "code": "0042" }`: creates `{ "id": 1, "alias": "Demo Patient 0042", "instance": "<UUID>" }` with status 201. Duplicate codes return 409. After an uncertain registration, find the code before retrying.
- `GET /api/appointments?date=2030-02-01`: chronological appointments within that date in Asia/Kolkata. Entries contain `id`, synthetic `alias`, `service`, RFC3339 `startsAt`, and `status`.
- `PATCH /api/appointments/1` with `{ "status": "checked_in" }`: scheduled → checked_in or cancelled; checked_in → handed_off. Invalid action is 400; an unavailable prior state returns 409. Refresh after an uncertain status change rather than assuming it failed. The event and update are atomic.

## Scheduling policy and availability

`GET /api/scheduling-policy?date=2030-02-01` returns the policy `version`, `opensMinute`, `closesMinute`, `slotMinutes`, `timeZone`, and the facility's `today` date. Omit `date` for today's policy. Opening and closing are minutes after local midnight. The most recent effective date on or before the requested date determines its policy. The synthetic installation uses Asia/Kolkata and seeds version 1 with a daily 08:00–18:00 schedule and 30-minute slots.

`GET /api/availability?date=2030-02-01&service=general&patientId=1`

Returns entries from the policy in effect on the selected date. Each includes `localTime`, `policyVersion`, `durationMinutes`, `remaining` and `available`. Remaining places reflect the most constrained interval of the entire visit and fall to zero for a patient conflict. A blocked entry also includes a reason of `Service fully booked`, `Patient already booked` `Temporarily held` or `Shared capacity unavailable`. `patientId` is optional; when provided it must identify an existing patient. Dates and service values are validated. Services are `general` and `follow-up`.

Availability is a snapshot, not a hold or reservation. Another caller can book before submission. PostgreSQL prevents conflicting active service/time and patient/time reservations, and a race returns 409. Cancelled appointments release capacity; handed-off appointments retain their historical slot.

## Retry-safe booking

`POST /api/appointments` with `{ "patientId": 1, "service": "general", "localTime": "2030-02-01T09:00", "policyVersion": 1 }` and `Idempotency-Key: <unique intent key>`.

Clients can send the slot's `policyVersion` to avoid booking under a changed schedule. If the version supplied for a new booking differs from the applicable policy, the API returns 409. Older clients can omit it and use the applicable policy. Each appointment retains its original policy version. A committed retry resolves before validating the current policy, including retries saved before versioning was introduced.

The key contains 1–128 ASCII letters, digits, underscores or hyphens. A new successful booking returns 201 and `{ "id": 1 }`. An identical keyed retry returns 200 with the original ID. Reusing a key with different patient/service/time details returns 409. Simultaneous retries commit one appointment, one initial event and one saved request. The transaction retains its key after cancellation: replay returns the original appointment ID and does not reserve capacity again. A successful replay confirms the original request; read the queue for current appointment status.

Keys remain optional for compatibility, but clients that need safe retries must supply one. Generate a new key for a genuinely new intent. Keep the same key and exact payload after network failure or an ambiguous server failure. Do not retry with a fresh key to discover the old result. Current UI recovery persists unresolved requests before transport and supports explicit recovery after page closure on the same browser/origin. Request keys are not credentials and the single-facility demo has no staff/tenant scope.

## Optional two-minute holds

The browser still books immediately. API clients can reserve one patient and service slot while they confirm details.

1. Send the booking JSON to `POST /api/holds` with a required, unique `Idempotency-Key`. Use a fresh random key for each hold. A 201 response contains a UUID `token`, RFC3339 `expiresAt` and `policyVersion`. Keep the token private. Retry with the same key and details for the original receipt (200), even after expiry or confirmation. This never extends the deadline. Changed details return 409. Hold keys and immediate booking keys have separate scopes.
2. Send `{ "token": "<UUID>" }` to `POST /api/holds/confirm`. The server uses the original patient, service, facility-local time and schedule. A new confirmation returns 201 with the appointment ID. Retry with the same token for 200 and the original ID, including after cancellation. An expired, unconfirmed hold returns 409. Refresh availability before requesting a new hold.
3. Send the original `Demo-Instance` on both calls and retries. Staff mode requires the same authorized receptionist and CSRF protection. A token outside the caller's scope returns 404. Creating a hold and confirming it each record their own staff audit entry.

PostgreSQL checks expiry after acquiring the slot lock. Live holds block conflicting patient and service requests and schedule changes affecting the held date. Expired holds release capacity without a cleanup job. A hold creates no queue entry or appointment event until confirmation. The demo retains receipts for retries. Retention policy remains open.

## History

`GET /api/appointments/1/events?instance=<queue row instance>` returns `id`, `status`, and RFC3339 `recordedAt`, ordered by event ID. An unknown appointment returns 404 and a malformed ID returns 400.

In staff mode, a successful new registration, booking, or status change returns an `X-Request-ID` header. PostgreSQL records that server-generated ID with the authenticated actor, facility, instance, action, record ID, source and time in the same transaction. Booking replays return the original appointment ID without a new audit row. Staff audit records are internal. The history response keeps its existing fields.

## Browser recovery and database identity

`GET /api/demo-instance` returns `{ "id": "<UUID>" }`, a singleton identity created once per synthetic database. Schema initialization preserves it on ordinary restarts. It is an instance marker, not an authentication credential.

Patient lookup and registration return `instance` in the same SQL snapshot as the patient record. Browser booking requests send the selected patient’s original `instance` value in `Demo-Instance`. Go checks it inside the booking transaction before using the retry key or creating records; a mismatch returns 409 without booking. API clients omitting the header retain the existing nonpersistent contract. Any client persisting intents must bind them to this identity and send the header on every retry.

The browser persists a separate localStorage entry per unresolved request before transport, containing the exact booking payload, key and database ID. Reloading or reopening on the same browser profile/origin displays an explicit retry; it never submits automatically. The retry can create the original booking if no earlier attempt reached the server. A confirmed response or definitive rejection clears only that intent. Network/5xx/unreadable responses retain it, including when other staff have cancelled the appointment. The queue describes its current status.

Distinct requests do not overwrite each other across tabs; storage events synchronize the recovery list. Recovery blocks registration, new bookings and queue writes until all saved requests are resolved. Denied or invalid storage is visible and fails closed; write failure never sends an unrecorded booking, and failure to remove a confirmed intent leaves a safe same-key retry. Clearing site data, using another origin/profile or private-session expiry loses browser recovery. This synthetic-only persistence must be reconsidered alongside staff/facility scope and a protected-device retention policy before pilot data.


## Queue reference identity

`GET /api/appointments?date=2030-02-10` returns queue rows with `id`, `instance`, `alias`, `service`, `startsAt` and `status`. The `instance` is selected with the row in the same database query. The browser uses that exact row identity for `PATCH /api/appointments/1` (`Demo-Instance` header) and history (`instance` query parameter), rather than a separately refreshed identity.

Status changes and history reject a supplied mismatched identity with 409 before reading the replacement record or applying a status/event. A shared row lock keeps the singleton stable through the transaction. History state remounts when a replacement row reuses an ID. Unbound API calls remain compatible, but cannot detect stale database references; clients retaining queue rows must propagate their original identity. This marker does not authorize access.

Patient snapshots with a different marker from the identified database are excluded from selection and booking, including delayed lookup/registration responses. Refresh the register to load compatible records. The saved intent retains this patient marker for every retry; the separate demo-instance response never rebinds a cached patient ID.

In staff mode, registration, booking, booking replay, and appointment status changes recheck the current staff session and grant in the transaction. Session revocation or a role change that takes effect before this check prevents the operation.

## Staff schedule publication

Staff mode exposes `GET /api/scheduling-policy/versions` and `POST /api/scheduling-policy/versions` to a facility's `scheduling_admin` role. This role can read scheduling policy and manage its own session. Reception and patient permissions remain assigned to the existing staff roles. Publication requires the staff session's CSRF token in `X-CSRF-Token`.

Send `effectiveFrom` (a facility-local date), `opensMinute`, `closesMinute`, `slotMinutes`, and `reason` (up to 500 characters). Choose a date after today, all previously published dates, and all non-cancelled reservations and live holds. The opening window must divide into complete slots. The server serializes publication with booking so a new schedule cannot affect an existing reservation.

A successful publication returns 201 with `version` and `requestId`. The same actor and instance can repeat the same payload for 200 with the original IDs. Conflicting changes return 409. The audit records the server-derived actor, instance, reason, and publication time. Versions and publication records are immutable.

Version history returns up to 100 entries in descending version order. Pass the final version as `beforeVersion` to read older entries. The original baseline has a null `effectiveFrom`. Rows published by staff include `publishedAt`, `publishedBy`, `requestId`, and `reason`.

## Assigning capacity to a schedule

A scheduling administrator can include a `capacity` object when publishing a future version. Omitting it inherits the preceding assignments. Each service has one fixed assignment per version. The policy response and version history expose those assignments.

```json
{
  "effectiveFrom": "2032-01-01",
  "opensMinute": 480,
  "closesMinute": 1080,
  "slotMinutes": 30,
  "reason": "Synthetic shared room demonstration",
  "capacity": {
    "general": {
      "places": 2, "slots": 2,
      "provider": "team-a", "providerLimit": 2,
      "location": "room-a", "locationLimit": 2,
      "resource": "station-a", "resourceLimit": 2
    },
    "follow-up": {
      "places": 1, "slots": 1,
      "provider": "team-b", "providerLimit": 1,
      "location": "room-a", "locationLimit": 2,
      "resource": "station-b", "resourceLimit": 1
    }
  }
}
```

In this example a general appointment occupies two consecutive 30-minute intervals. A concurrent follow-up uses one of the same room's two places. Visits can start on any grid boundary where they finish by closing. An appointment ending at 09:00 releases its resources for a 09:00 start.

Use positive integer limits and durations. Assignment IDs accept the same characters and length as request keys. Matching IDs within one category share capacity across services and require equal limits. Provider, location and resource IDs are independent categories. A patient can occupy only one place at any instant. The synthetic installation has no provider directory or individual provider picker.

## Staff rescheduling

A receptionist in staff mode can send `POST /api/appointments/{id}/reschedule` with the original queue row's `Demo-Instance`, the session CSRF token and JSON such as `{"localTime":"2031-02-01T10:00","policyVersion":1}`. Use the destination date's facility schedule. The server retains the original patient and service. Only a scheduled appointment can move.

A successful move returns 201 with the replacement `id` and its audit request ID in `X-Request-ID`. The original cancellation, replacement, history, staff attribution and link commit together. An unavailable destination returns 409 and leaves the original intact. After a lost response the same staff member can repeat the exact move against the original ID for 200 and the same replacement ID. Refresh the queue for current status. A different destination on the old ID conflicts. Subsequent moves use the replacement ID.

This endpoint does not notify patients. Reception must still arrange contact separately.

## Affected appointments for staff

In staff mode, reception roles with read access can request `GET /api/appointments/affected?date=2031-02-01&provider=general` to find scheduled, checked-in and late-arrival visits for a provider on a facility-local date. The provider is the identifier assigned in each visit's booked schedule version. Results use queue row fields and can be used to select appointments for staff rescheduling.

### Recording contact attempts

Staff can record an attempt with `POST /api/appointments/{id}/notice-attempts`, supplying the queue row's `Demo-Instance`, the staff session CSRF token and a fresh `Idempotency-Key`. Send `{"outcome":"contacted"}` for completed contact, `{"outcome":"retry"}` after a failed attempt or `{"outcome":"assisted_contact"}` when another route is needed. Exact keyed retries return the first receipt. These endpoints record reception's attempts and send no messages.

`GET /api/appointments/notice-retries?date=2031-02-01` lists appointments with an unresolved latest attempt, including cancelled appointments. A later successful contact removes the item from the list while retaining the prior attempts in PostgreSQL.


## Staff delays and attendance exceptions

Staff receptionists can record an operational estimate with `POST /api/appointments/{id}/delays`, using the queue row's `Demo-Instance`, session CSRF token and a fresh `Idempotency-Key`. Send `{"minutes":30,"uncertain":false}` for an estimate, `{"minutes":0,"uncertain":true}` when the delay is unknown, or `{"minutes":0,"uncertain":false}` to clear it. Estimates accept 0–480 minutes. These records do not change reserved times or capacity and do not send messages. Each record stores its authenticated staff actor, database instance and timestamp. Exact keyed retries return the original receipt even after later estimates; conflicting reuse returns 409.

`GET /api/appointments/delays?date=2031-02-01` returns staff-only queue rows with their latest unresolved estimate and timestamp. Cancelled, handed-off or no-show visits remain actionable until staff explicitly clear their delay. A terminal visit accepts a clear action but no new delay. Use the notice-attempt workflow to track contact separately, including assisted contact.

In staff mode `PATCH /api/appointments/{id}` additionally accepts `{"status":"late"}` and `{"status":"no_show"}`. Both require the original queue row's `Demo-Instance` and a scheduled visit whose start is strictly before server time. Late means the patient has arrived and keeps all capacity; it can proceed to administrative handoff. No-show releases patient and shared capacity, is terminal, and cannot replace a checked-in, late or handed-off visit. Reception makes this explicit decision; there is no automatic classification or invented grace period. History and staff audit record attendance changes atomically. These exceptions require staff mode. The demo browser displays their labels and can hand off late visits, but new staff operations currently use the authenticated API.

## Staff-approved outpatient queue

A `scheduling_admin` must publish `POST /api/queue-policy` before queue admission. Supply the current `Demo-Instance`, CSRF token, fresh `Idempotency-Key`, and JSON such as `{"allowExpedited":true,"reason":"Synthetic outpatient queue policy"}`. This explicitly enables a two-band operational queue: expedited, then routine, with FIFO by original admission time within each band. `false` allows routine FIFO only. No policy is assumed on installation. `GET /api/queue-policy` returns version 0 until one is published. Policy writes are immutable and attributed; exact retries return the original version. A new version is blocked while any admitted visit remains checked in or late, so active entries cannot silently change ordering rules.

Reception registers a walk-in and books an available capacity-backed appointment using the existing booking API, then sends `POST /api/appointments/{id}/queue` with its current database marker, CSRF token, fresh request key and JSON such as `{"policyVersion":1,"entryKind":"walk_in","priority":"routine","reason":"Synthetic walk-in arrival"}`. Use `"scheduled"` for a booked arrival. Admission requires an appointment on the current facility-local date, creates a random ticket, and checks in a scheduled visit in the same transaction. Late arrivals remain late. Terminal visits cannot enter. Admission preserves all service, provider, location and resource capacity; a full clinic must use its assisted scheduling process rather than bypass capacity.

To reprioritize an active admitted visit, send another keyed request with the same visit kind, the current policy version, `"priority":"expedited"` or `"routine"`, and a new reason. Expedited requires the published policy to permit it. The visit kind and original admission time remain stable. Every change retains its staff actor, policy version, reason and timestamp. Exact keyed retries return their saved receipt even after handoff and never recreate a queue entry. Unknown fields, including payment amounts, are rejected. This is outpatient operational ordering; it does not classify emergency urgency or authorize clinical decisions.

`GET /api/outpatient-queue` is staff-only and returns ordered visits, tickets, admission kind and the latest priority/reason. `GET /api/public-queue` intentionally requires no staff session in staff mode and returns only random tickets, service and reception status for today's active admitted visits, in queue order. It exposes no patient/appointment IDs, names, visit times, reasons or staff identities. Tickets leave both active views at administrative handoff. The public endpoint is a display data feed; a kiosk UI, identity-provider integration and clinical queue remain separate work.

## Staff birth-date correction

Staff mode only. `POST /api/patients/{id}/birth-date` takes `birthDate` (`YYYY-MM-DD`, 1900 up to today in the facility zone), a `reason` of 1–500 bytes, and `expectedPrior`, the birth date the staff member saw (omit it when none is recorded). It also needs `Idempotency-Key` and `Demo-Instance` headers and the `reception.write` permission.

- A changed or concurrently corrected value returns 409, so a stale screen cannot overwrite a newer correction.
- Each accepted correction appends a row holding the prior value, new value, reason and the actor from the server session. Rows cannot be updated or deleted.
- Replaying the same key with the same details returns the original receipt (200). Reusing it for different details returns 409.
- `GET /api/patients/{id}/amendments` returns the current birth date and the full correction history.

A receptionist can correct a birth date; every correction keeps its history. Steward-only decisions are listed under identity steward.

## Registration near-match review

`POST /api/patients` still accepts just `code`. It can also take `fullName` (1–120 bytes), `birthDate` and `confirmDistinct`. When a name is supplied, registration compares it with existing patients ignoring case and repeated spaces. A patient with the same first name and birth date also counts as a near match.

- A near match returns 409 with up to ten candidates (`id` and `alias` only) and creates nothing.
- Register again with `confirmDistinct: true` once a person has reviewed the candidates and decided this is a different patient. Twins and same-name patients end up as separate charts.
- Charts are never merged or reused automatically. Registrations are serialized so two simultaneous requests cannot both skip the review.
- The staff workspace shows the candidates beside the registration form, lets a person open each record to compare birth dates, and registers separately only after an explicit confirmation.
- Matching is exact after normalization, so spelling variants and transliterations are not caught yet.
- For an authenticated staff session, an optional `Idempotency-Key` binds a registration to that staff member and database instance. An identical committed retry returns the original patient (200); a changed request with that key returns 409. `Demo-Instance`, when supplied, must match the current database. The anonymous demo does not offer keyed registration recovery.
- The staff form saves one synthetic registration in session storage before sending it. After a lost response or refresh in the same tab, staff explicitly retry the original request; it may create the chart if the first attempt never reached the server. Other accounts or database instances cannot retry it. Failed storage blocks new registration; an unconfirmed or rejected request stays available until resolved or explicitly cleared after checking the register. Closing the tab, clearing browser storage, or changing browser profile can lose this recovery record. Do not treat this synthetic browser storage as qualified for real patient data.

## Shared phone contacts

Staff mode only. A contact reaches a person. It does not identify a patient or grant access to a chart.

- `POST /api/patients/{id}/contacts` takes `phone` (7–15 digits, optional leading `+`; spaces, dashes, dots and brackets are ignored) and `relationship` (`self`, `parent`, `guardian`, `spouse`, `child` or `other`). It needs `Idempotency-Key`, `Demo-Instance` and `reception.write`. Replays return the original receipt; reusing a key for different details, or adding a number the patient already has, returns 409.
- Several patients can share one number. Each keeps its own contact row, and `GET /api/patients/{id}/contacts` lists only that patient's numbers.
- `GET /api/contacts/lookup?phone=` returns every patient with the number as `id` and `alias` only, with `shared: true` when more than one matches. It never picks a chart for the caller and returns no appointment or clinical data, so staff confirm the person with another identifier.
- Contact rows cannot be edited or deleted. `POST /api/patients/{id}/contacts/{contactId}/retire` takes a `reason` (1–500 bytes) and, to replace the number, `replacementPhone` and `replacementRelationship`; it needs `Idempotency-Key`, `Demo-Instance` and `reception.write`. It appends one immutable event: the number becomes `removed` or `replaced`, a replacement is recorded in the same transaction (409 if the patient already has it as a current number), and a retry with the same key returns the original result. A number already retired, or one that belongs to another patient, is refused (409/404). Retired numbers no longer match `GET /api/contacts/lookup` and stop making a number look shared. `GET /api/patients/{id}/contacts` keeps them with `status` (`current`, `removed`, `replaced`), `reason` and `resolvedAt`. A retired number can be recorded again; a patient has only one current row per number.

## Temporary charts and reconciliation

Staff mode only. `POST /api/patients` accepts `temporary: true` to register a temporary chart, for example for an unidentified arrival.

`POST /api/patients/{id}/reconcile` takes `targetPatientId` and a `reason` of 1–500 bytes, plus `Idempotency-Key`, `Demo-Instance` and `identity.resolve` (identity steward). It links a temporary chart to a permanent one after a person has confirmed they are the same patient.

- The source must be a temporary chart and the target a permanent one. A chart can be reconciled once, and a temporary chart cannot be the target of another. Anything else returns 409.
- It records a link with the reason and session actor. Appointments, events and contacts are **not** moved or rewritten, so past orders stay on the record they were made on, and capacity and overlap rules are unaffected. Links cannot be edited or deleted.
- Once linked, new bookings and holds on the temporary chart are refused with 409. Use the permanent chart.
- `GET /api/patients/{id}/reconciliation` lists links where the chart is the source or the target.

Screens and lists do not yet follow the link to show a combined history, and reconciliation needs the identity steward role (see below).

## Caregiver (proxy) access

Staff mode only. Authority comes from evidence a staff member verified, never from a phone number: a number shared by several patients (see shared phone contacts) grants nothing. All mutating calls need `reception.write`, `Demo-Instance` and, where noted, `Idempotency-Key`. The acting staff member comes from the session.

- `POST /api/patients/{id}/proxy-grants` takes `caregiver` (`Demo Caregiver NNNN`), `relationship` (`parent`, `guardian`, `spouse`, `adult_child`, `other_authorised`), `scopes` (`appointments`, `appointment_events`), `verificationMethod` (`identity_document`, `court_order`, `signed_consent`, `facility_record`), a `verificationReference` of 1–200 bytes and an RFC 3339 `expiresAt` in the future and within one year. It returns the grant with `version` 1 and `status` `active`, and replays safely on the same key.
- A temporary chart cannot receive a grant (409). Parent and guardian grants need a recorded birth date (409) and must expire before the patient's 18th birthday in the facility time zone (400). The rule is checked again on every read, so correcting a birth date to an adult age ends parent or guardian access at once.
- One live grant exists per patient and caregiver (409 otherwise). Revoke it before granting again; the revoked grant stays in the record.
- `POST /api/proxy-grants/{id}/actions` takes `action` (`suspend`, `reinstate`, `revoke`) and a `reason` of 1–500 bytes plus `Idempotency-Key`. Suspension records a disputed or doubtful authority; revocation is final. Each change increments the grant `version`. A change that does not fit the current state returns 409.
- `GET /api/patients/{id}/proxy-grants` lists grants with a computed `status` (`active`, `suspended`, `expired`, `revoked`). `GET /api/proxy-grants/{id}/events` returns the append-only history with the version each step produced.
- `POST /api/proxy-grants/{id}/access-tokens` takes one `scope` from the grant and returns a bearer `token` once. It lasts ten minutes or until the grant expires, binds to the grant version and stores only a hash. It returns 409 for a grant that is not active and 403 for a scope the grant does not include.
- `GET /api/proxy-access/appointments` and `GET /api/proxy-access/appointments/{id}/events` take `Authorization: Bearer <token>` and no staff session. The patient comes only from the grant behind the token. A token works for its scope only. Every failure returns the same 401 so the response does not say why. Suspending, revoking, expiring or reinstating a grant stops every earlier token on its next use, and revocation deletes them.
- `POST /api/appointments/{id}/sensitivity` takes `{"sensitive": true|false}`. A sensitive appointment and its history are never returned through a caregiver token. Any receptionist can set the flag; clearing it needs an identity steward.

Not covered yet: caregiver sign-in and account recovery (tokens are issued by staff), a patient-facing view of who has access, an identity steward role for disputes, record or download access beyond appointments (no such records exist yet), and a log of caregiver reads.

## Shared tasks and notifications

Staff mode only; all calls need `reception.read` or `reception.write` and, for writes, `Demo-Instance` and `Idempotency-Key`. Staff identity comes from the session.

- `POST /api/tasks` takes `kind` (`callback`, `handoff`, `follow_up`, `other`), a `title` of 1–200 bytes, an RFC 3339 `dueAt`, and optionally an `appointmentId` and an `escalationStaffId`. The creator becomes the origin and the accountable owner. An escalation contact must be a different, enabled receptionist.
- `GET /api/tasks?status=open|completed|cancelled&mine=1` lists work by due time with a computed `overdue` flag. `mine=1` returns tasks the caller owns, has been offered, or is the escalation contact for.
- `POST /api/tasks/{id}/actions` applies one transition against the `expectedVersion` the caller saw (409 if the task changed or closed): `handoff` (owner, needs `targetStaffId`), `accept` and `decline` (the person offered the task), `withdraw` (owner), `escalate` (any receptionist, only for an overdue task or one with an unanswered offer, once), `complete` (owner, needs an evidence `note`) and `cancel` (owner or creator, needs a note).
- Ownership moves only when the receiver accepts. While an offer is unanswered, the original owner stays accountable and the escalation contact stays visible. Escalation notifies the contact and does not reassign.
- `GET /api/tasks/{id}/events` returns the append-only history, one event per version.
- Every handoff offer and escalation writes a notification intent in the same transaction as the task change, one per task version, recipient and purpose. `GET /api/tasks/{id}/notifications` and `GET /api/task-notifications` (the caller's inbox) show their state: `queued`, `sent`, `delivered`, `acknowledged`, `actioned` or `review`.
- `POST /api/task-notifications/{id}/attempts` takes `outcome` (`sent`, `delivered`, `failed`) and records what a delivery channel reported; it stands in for a delivery worker that does not exist yet. State only moves forward. Failures count only while the notification is undelivered, and the third failure moves it to `review`.
- `GET /api/task-notification-review` lists notifications in `review` for tasks the caller owns or escalates. `POST /api/task-notifications/{id}/requeue` (owner or escalation contact) starts a fresh run of attempts. `POST /api/task-notifications/{id}/acknowledge` is recipient-only.
- No delivery outcome, acknowledgement or duplicate report changes a task. Accepting or declining an offer marks its notification `actioned`.

Not covered yet: a real delivery channel and scheduler, automatic due-time and escalation timers, due policies by task type, evidence attachments, and screens. Notification text and recipient preferences are not modelled.

## Staff directory

`GET /api/staff/directory` (any staff role) lists the enabled accounts with a grant in the caller's facility as `staffId`, `displayName` and `role`, sorted by name. An account with no display name appears as `Staff` plus the start of its ID. It exposes no sign-in subject. The staff workspace uses it so handoff receivers, escalation contacts and review receivers are chosen by name. Appearing in the list grants nothing: the task and review endpoints still check that a receiver is an enabled receptionist, and a disabled account drops out of the list. Display names come from provisioning; the demo accounts use their sign-in labels, and a real identity provider's name claim is not mapped yet.

## Identity steward role

`identity_steward` is a staff grant role that can do everything a receptionist can, plus decisions that change who a record or a caregiver's authority belongs to. It carries the `identity.resolve` permission, checked again inside each write transaction like other staff permissions.

- Reconciling a temporary chart (`POST /api/patients/{id}/reconcile`) requires a steward. A receptionist receives 403.
- Clearing an appointment's sensitive flag requires a steward. Setting it does not.
- Reinstating a suspended caregiver grant requires a steward, so a disputed authority is resolved by someone other than the desk. Suspending and revoking stay with receptionists so access can be cut off quickly.
- Birth-date corrections and near-match review stay with receptionists; every correction is kept in history.

A steward is not an eligible receiver for task handoffs or cancellation reviews, which stay with receptionists.

## Clinician absences

A `scheduling_admin` declares an absence with `POST /api/provider-absences`, the current `Demo-Instance`, CSRF token, fresh `Idempotency-Key` and JSON such as `{"provider":"general","date":"2031-02-01","reason":"sick"}`. Reasons are `sick`, `leave`, `training` and `other`. A declaration is immutable and attributed; exact retries return the original record (200), and a second declaration for the same provider and date returns 409. It does not cancel, move or notify anyone. Reception roles and administrators read `GET /api/provider-absences?date=2031-02-01`; each row carries `status` (`active`, `withdrawn` or `returned`), and for a resolved one the `note` and `resolvedAt`.

A `scheduling_admin` ends an absence's effect with `POST /api/provider-absences/{id}/resolution` and `{"kind":"withdrawn"|"returned","note":"..."}` (note 1–500 bytes; same headers and idempotency rules). `withdrawn` corrects a declaration made in error. `returned` records that the clinician came back early and is accepted only once the absence date has started. The declaration is never edited: one immutable event is appended, a second resolution returns 409, and retries with the same key return the original result. A resolved absence no longer marks visits as affected and no longer supports new drafts (409); drafts already written, bookings and notices are untouched. Once resolved, the provider and date can be declared again; two declarations cannot be in effect at once.

`GET /api/appointments/affected` adds `absenceId` to each row when that provider has a declared absence on the date. Publish a message template with purpose `absence` (no placeholders), then send `POST /api/appointments/{id}/message-drafts` with `{"templateId":1,"absenceId":1}`. The draft is refused (409) unless the absence covers the booking's original provider and facility date. Drafts are not sent. The staff workspace can draft one notice for every affected visit in a click. Each draft uses a key fixed by absence, template and visit, so running it again reports the visits as already drafted instead of writing duplicates.
