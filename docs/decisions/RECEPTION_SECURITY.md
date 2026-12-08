# Focused reception security review — 8 December 2026

Cloudflare's security-audit skill was applied in guidance mode to the source-visible browser/HTTP boundary and booking retry integrity. This is a focused review, not the skill's full six-phase codebase audit. The independent source reviewer did not execute application code. No prior compatible full-audit coverage ledger was found or used. No cloud control plane, deployed hospital endpoint or real patient records were accessed.

## Boundaries reviewed

- The process binds to loopback and requires explicit synthetic-demo startup configuration (`api/main.go`). `demoBoundary` rejects foreign Host values, cross-site browser fetches and mismatched Origin headers before serving API or static content (`api/security.go`). Ordinary local clients may omit browser headers; these controls do not authenticate them. Same-machine clients are trusted for this demo.
- Request JSON is limited to 4096 bytes and rejects unknown fields and trailing JSON. Media-type parameters such as `application/json; charset=utf-8` are supported (`api/http.go`). Input parameters reach parameterized PostgreSQL statements, not concatenated SQL.
- Unique active service/time and patient/time indexes remain authoritative for booking contention (`api/schema.sql`). Availability is advisory and exposes only blocked-slot reasons, not another patient's identity (`api/reception.go`).
- A keyed booking transaction serializes retries with a PostgreSQL transaction advisory lock, compares the complete saved patient/service/time intent, and commits appointment, initial event and retry record together (`api/appointments.go`). Cancellation retains the original key so delayed replay cannot rebook. Keys are global to this single-facility synthetic demo; authenticated actor/facility scoping is required before extending them to a pilot.
- Status updates use expected prior status and append an event in the same SQL statement. History is read-only, chronological and synthetic. It is not an individually attributable staff audit trail. Actor identities, authorization, retention and protected audit access remain future account work.
- React renders synthetic aliases and API messages as text. No HTML injection or third-party script dependency was added. Browser responses carry no-store for JSON, no-referrer, nosniff, frame restrictions and a CSP. Next.js static hydration currently needs inline scripts; this CSP is defense in depth, not an XSS-proof guarantee.

## Review results and remaining validation

The source review found a recovery-state interaction that could misrepresent a cancelled request as a new confirmation. Queue writes are now disabled while an original booking result is unresolved, and recovery copy directs staff to the queue for current status. A separate service could still change status; replay confirms the original request, not continued attendance or reservation validity.

No additional source-confirmed security boundary violation was identified in this narrow final-code review. This statement does not cover dependency advisories, deployed infrastructure, authentication, production data handling, staff authorization, backup/restore or the broader PRD. Do not expose the demo through a reverse proxy or treat its loopback controls as production security.

The development check uses an isolated LOQ sandbox with no external network, an explicit environment, read-only installed dependencies/toolchains, a 2 GiB writable tmpfs, a fresh synthetic database, 4 GiB memory limit, 256 tasks, 2 CPU quota, file-size limit and 300-second wall limit. The test outcome belongs in VERIFICATION.md; source review alone does not prove runtime behavior.

## Persistent synthetic recovery follow-up

Focused source review identified the database replacement risk in #76: a locally retained integer patient ID could refer to a different synthetic patient in a replacement database. Each browser intent now carries the originating demo-instance UUID, and Go compares it with the current database inside the booking transaction before touching the request key or appointment. The marker is public, not an access credential; legacy clients omitting it remain trusted local demo clients.

Saved intents contain synthetic IDs, service/time and retry metadata, with no patient name or staff secret. Same-origin scripts and local browser users can access this storage. Storage denial or corruption blocks new browser writes; separate per-intent entries avoid cross-tab snapshot overwrites. Entries are removed after known results, retained after ambiguous results, and are never replayed automatically. Patient data storage/retention, staff isolation, facility scoping and authentication remain pilot prerequisites. This follow-up uses focused guidance and independent source review, not a full audit or dependency scan.

## Queue identity follow-up — issue #78

Source review found that a cached appointment ID could refer to another synthetic patient after demo database replacement. Queue rows now include their source database marker in the same SQL snapshot; browser status/history requests carry that marker and Go checks it transactionally. A shared singleton row lock retains the marker through status/event commit. History state remounts across a changed marker even if the ID is reused. Independent source review found no further concrete issue in this scope; actual rotation/rebinding and stale browser rows passed LOQ regressions.

Unbound legacy API calls retain their existing limitation and this marker is not authorization. Patient lookup/registration references still need their own provenance binding (#80); this queue fix does not claim to solve that separate response-order case. Production identity, facility isolation and the broader review gaps above remain open.

## Patient response provenance

Issue #80 exposed a remaining mixed-snapshot path: lookup or registration returned an unbound integer ID that booking paired with a separately refreshed marker. Patient responses now carry their own marker from the same SQL statement, incompatible options and selection are excluded, and the persistent intent uses the patient's marker. Independent scoped source review found no further concrete issue; real marker rotation/ID reuse and deterministic delayed browser lookup passed LOQ regressions. This preserves the existing unbound-client compatibility limitation and does not implement staff/facility authorization.
