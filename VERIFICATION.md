# Front desk verification

## 8 December 2026

- The participant requested hospital software, a GitHub CI workflow, current stable frontend tools, and all builds and tests on the LOQ.
- Codex implemented synthetic registration and lookup, appointment booking, queue actions, PostgreSQL constraints, and transactional appointment events.
- On the Linux LOQ, `bash scripts/check.sh` passed Go vet, unit tests with the race detector, the Next.js static build and TypeScript check, and two end-to-end tests. The browser followed registration through handoff and verified the queue after reload. Concurrent API requests verified one booking wins and cancellation releases the slot.
- The first browser run exposed an ambiguous label on the patient selector. An explicit label fixed the issue and the full suite passed on rerun.
- The LOQ run used Go 1.26.8, Node.js 26.14.0, Next.js 16.5.1, TypeScript 7.0.2, Playwright 1.65.2, and an isolated PostgreSQL 18.7 instance with synthetic data.
- GitHub Actions is configured. Hosted execution and deployment are pending.

## 8 December 2026 — reception reliability and interface slice

- Final `bash scripts/check.sh` passed on the Linux LOQ (`casaos`, hostname `raktim-ranjit-LOQ`) against a fresh isolated PostgreSQL database: Go vet, Go tests with race detector, Next.js production build, TypeScript check and all seven Chromium end-to-end tests. Final browser suite: seven passed, zero failed, approximately 3.6 seconds after build/startup. No application dependencies or databases were installed on the Mac.
- API/browser scenarios: registration → booking → check-in → handoff → reload and ordered history; competing service bookings and cancellation; one patient competing across different services; availability bounds and validation; five simultaneous identical idempotent requests; changed-payload key rejection; replay after cancellation without a new booking/event; deliberately lost committed response with browser recovery; read-failure recovery; delayed stale patient search; retaining a selected patient after 101 newer registrations.
- The first browser pass found ambiguous implicit select labels. Explicit label/control IDs fixed patient, service, time and status selection. The full suite then passed. An earlier test-harness failure came from a dependency mount outside Turbopack's workspace root; mounting the existing read-only dependencies inside the workspace fixed the harness without changing application dependencies.
- Visual review used actual Chromium captures at 375, 768 and 1440 px, plus dark mode with reduced motion. Automated checks found no horizontal page overflow at those widths. The reviewed mobile layout stacks controls and renders queue rows vertically. A final desktop adjustment constrained the date control width. Browser tests exercised focus through native labelled controls; formal keyboard-only task completion, screen-reader testing, scanner/device qualification, performance/load targets and facility usability testing remain unverified.
- Focused Cloudflare security guidance and an independent source review covered loopback/browser isolation and booking retry integrity. This was not a full six-phase audit or dependency vulnerability scan. See docs/decisions/RECEPTION_SECURITY.md.
- Untangle source review found no remaining concrete structural issues worth fixing in the scoped reception implementation. Existing meaningful regression tests were retained; the state-helper mirror test was replaced with public endpoint lifecycle checks.
- Execution used a separate user/network namespace, empty allowlisted environment, read-only toolchains/dependencies, 2 GiB writable tmpfs, 4 GiB memory, 256 tasks, two-CPU quota, 128 MiB per-file cap, and a 300-second wall limit. Only synthetic records were used; the database and process state disappeared when the sandbox exited.
- Broader tickets #7 and #38 remain open. This slice fixes concrete defects tracked in #72 and #73. Hosted CI result is recorded separately after push; no live deployment or production readiness is claimed.

## 8 December 2026 — recovery across page closure

- Final isolated LOQ `bash scripts/check.sh` passed Go vet, race-detector tests, production build/TypeScript and all 13 Chromium E2E tests (zero failed; browser suite approximately 7.4 seconds). Existing toolchain/dependencies were reused, with the same no-external-network namespace, fresh synthetic PostgreSQL and resource limits as the previous slice. No builds/tests or dependency installation ran on the Mac.
- New scenarios cover persistence before transport, closing a page with its request in flight, reopening without an automatic POST, exact-key explicit replay, lost committed response followed by cancellation and closure, distinct saved intents and cross-tab synchronization, storage write/corruption/removal failure, rejection of an old database identity before consuming capacity/retry key, and clearing stale patient selections when Refresh observes a replacement database.
- The stronger in-flight closure test initially assumed the original request could not commit after page closure. Playwright/browser behavior disproved that assumption. The corrected test permits either original outcome, verifies that reopening sends no automatic POST, and requires explicit replay to produce exactly one booking and one event. Final full check passed after this test-harness correction.
- Independent focused source review found the database-replacement and stale-selection risks; both were fixed. Its final pass found no further concrete issue worth fixing in this slice. This was guidance-mode security review and scoped Untangle review, not a full security audit.
- Inspected an actual 375px recovery screenshot. The original patient reference/service/time, browser-data warning and explicit retry consequence are readable with no horizontal overflow. Existing checks also cover 375/768/1440 layouts and dark/reduced-motion rendering. Formal screen-reader, keyboard-only completion and load studies remain unverified.
- Fixes #75 and #76 in a follow-up to PR #74; #7/#38 and identity/facility foundation tickets remain open. Hosted CI is recorded separately after the exact source commit is pushed.

## 8 December 2026 — repository presentation

- Added a README banner, actual synthetic LOQ screenshots, documentation index, roadmap, contribution/security guidance and GitHub issue/PR templates. OrderRestro supplied presentation patterns only; no restaurant assets, license or product claims were copied.
- Reused the existing isolated LOQ runner and dependencies against a fresh synthetic PostgreSQL database. Go vet, race tests, production build/TypeScript and all 13 Chromium E2E tests passed (zero failures). No application build, test or dependency installation ran on Mac.
- On LOQ, checked 68 local document/image targets with zero missing files, parsed the SVG XML and both YAML issue forms. Independent read-only source review found no concrete issue worth fixing in the documentation slice. Actual desktop/mobile screenshots were inspected before inclusion; hosted README rendering and formal accessibility studies were not performed.
- Prior main merge CI [47909501183](https://github.com/Raktim94/Vaidyantra/actions/runs/47909501183) completed successfully. Hosted verification for this documentation commit is recorded in its pull request after push.

## 8 December 2026 — queue identity after database replacement

- Isolated LOQ full check passed Go vet, race tests, production build/TypeScript and 14/14 Chromium E2E tests (zero failures). The new Go PostgreSQL integration test captured a queue marker, rotated the database identity and reassigned the appointment ID to another synthetic patient. Stale status/history requests were rejected, replacement status/events stayed unchanged, and fresh requests succeeded. The browser regression supplied one cached stale row and verified the original marker was sent, history/action rejection was visible, and a fresh row completed check-in/handoff/history.
- The first new browser fixture attempted to use `psql`, which is absent from the provisioned LOQ PostgreSQL bundle. Existing 13 tests passed; the new test failed on that missing executable. Replaced the fixture with the existing Go PostgreSQL driver and a separate browser response fixture; no dependency installation or isolation change. The final full check passed. LOQ gofmt reported no differences in changed Go files.
- Independent focused source review found no further concrete issues in the queue fix or revised tests. This was a bounded integrity review, not a complete security audit. Unbound legacy API callers cannot detect stale references; the browser always sends its queue row marker. Patient-reference provenance remains separately tracked in #80; staff identity, facility scope and formal accessibility/load qualification remain open.
- Documentation PR #79 passed hosted runs 47977551153 and 47977619695 and merged as `92c7bf48b8c2b59bc286506795708cc49f3cf4c9`. Its main CI 47977990704 passed. Hosted exact-commit checks for this source fix are recorded in its PR after push.

## 8 December 2026 — patient snapshot provenance

- Final isolated LOQ `bash scripts/check.sh` passed Go vet, race-detector tests, production build/TypeScript and 15/15 Chromium E2E tests (zero failures). Used the existing runner through bash with fresh synthetic PostgreSQL, installed dependencies/toolchain and unchanged no-network/resource controls. No Mac application builds/tests or dependency installs.
- New Go integration coverage captures lookup and registration markers, rotates the singleton and reuses the patient ID with a different alias, then verifies both stale references reject without consuming a booking or retry key. Fresh lookup supports booking and same-key replay. Browser coverage deterministically releases an old lookup after the new marker is visible, excludes its reused ID, rejects a delayed incompatible registration selection, and completes fresh lookup, persisted booking recovery after reload and fresh registration/booking.
- Independent read-only source review found no further concrete correctness issue in this scope. Its test-description observation was corrected: the registration case tests a delayed stale response against an already-known newer marker; the lookup case explicitly gates marker-change response ordering. Only that comment and documentation changed after the passing run.
- Fixes #80; broader identity/facility issues #3/#2 remain open. Unbound legacy API callers cannot detect stale references. This scoped integrity review is not a full security audit or hospital validation. Hosted exact-head checks are recorded in the pull request after push.

## 8 December 2026 — staff write attribution

- Isolated LOQ verification passed Go vet and race tests, the production web build and 15 Chromium checks. The staff integration test covers server-derived attribution across two accounts, booking replay and unchanged public history. The application files in this change matched the tested LOQ source by SHA-256.
- Independent source review found the audit insert and reception mutation share a transaction and use the validated staff session. The synthetic demo remains the verification scope.

## 8 December 2026 — account disabling invalidates sessions

- On isolated LOQ, Go vet and race tests, the production web build, and all 15 Chromium checks passed. The PostgreSQL regression confirms that two old sessions stay invalid after account re-enable and a freshly issued session works.

## 10 December 2026 — birth-date correction history (#6, first slice)

- Added a nullable patient birth date, an append-only amendment ledger (prior value, new value, reason, session actor, request key), a compare-and-set correction endpoint and a history endpoint, both staff mode only. A database trigger rejects edits and deletes of history rows.
- Go vet, race-detector tests and the new PostgreSQL integration test passed on the LOQ against a fresh embedded PostgreSQL 18. The test covers role denial, wrong database, invalid and future dates, missing patient, replay and key reuse with different details, a stale form that cannot overwrite a recorded value, preserved prior values with the correct actor, and immutability.
- Not covered: browser UI for corrections, an identity steward role, near-match detection and temporary-ID reconciliation. #6 stays open.

## 10 December 2026 — registration near-match review (#6, second slice)

- Registration accepts an optional name and birth date. A normalized same-name or same-first-name-and-birth-date match returns 409 with candidate IDs and aliases and creates no chart; `confirmDistinct` registers a separate patient after review. Name-bearing registrations take a transaction-level advisory lock so concurrent requests are reviewed one at a time.
- Go vet and race tests passed on the LOQ against a fresh embedded PostgreSQL 18. The integration test covers case and spacing variants, a possible twin, confirmed distinct registration, unrelated patients, code-only registration and invalid input.
- Not covered: spelling or transliteration variants, shared-phone contacts, a steward role and browser UI. #6 stays open.

## 10 December 2026 — shared phone contacts (#6, third slice)

- Added an append-only patient contact ledger with relationship, actor and idempotent replay, a per-patient list and a phone lookup that returns candidate IDs and aliases only. A shared number lists every matching patient and never selects one.
- Go vet and race tests passed on the LOQ against fresh embedded PostgreSQL 18. The integration test covers number normalization and validation, role denial, missing patient, replay and key reuse, duplicate numbers, a parent and child sharing one number, lookup that exposes no chart data, contacts not leaking across charts, and immutability.
- Not covered: removing or superseding a number, verification of ownership, browser UI. #6 stays open.

## 10 December 2026 — temporary chart reconciliation (#6, fourth slice)

- Temporary charts can be registered, then linked to a permanent chart through an append-only, idempotent, reviewed link. Existing appointments are deliberately not rewritten, because the booking trigger makes the patient immutable and capacity and overlap checks depend on it. A database trigger refuses new bookings and holds on a superseded chart.
- Go vet and race tests passed on the LOQ against fresh embedded PostgreSQL 18. The integration test covers role denial, self and missing targets, temporary-to-temporary and permanent-as-source rejection, replay and key reuse, a second reconciliation, the visit staying on its original chart, links visible from both charts, booking refusal on the superseded chart, and immutability. The fixture visit was inserted with schedule triggers bypassed.
- Not covered: combined history across linked charts in lists and the browser, a steward role, and reconciling orders in modules that do not exist yet. #6 stays open.

## 10 December 2026 — caregiver access grants (#54, first slice)

- Added staff-verified proxy grants (relationship, scopes, expiry, evidence reference, version) with an append-only event history, suspension for disputed guardianship, final revocation, short-lived scoped bearer tokens bound to the grant version, caregiver-facing appointment and history reads, and a sensitive-appointment flag that hides a visit from every caregiver view. A database trigger allows only suspension, revocation and the version counter to change.
- Go vet and race tests passed on the LOQ against fresh embedded PostgreSQL 18. The integration test covers role and database checks, input validation, temporary and undated charts, the parent age rule and an adult-relative grant, replay and key reuse, one live grant per caregiver, token scope and 401 uniformity, sensitive visits hidden and restored, a shared phone number granting no access, suspension and reinstatement killing earlier tokens, revocation deleting tokens and blocking new ones, expiry, a birth-date correction ending parent access, immutability, and audit rows.
- Not covered: caregiver sign-in and account recovery, a steward role for disputes, a log of caregiver reads, download grants (no downloadable records exist yet) and browser UI. #54 stays open.

## 10 December 2026 — shared tasks and notification intents (#5, first slice)

- Added tasks with an origin, one accountable owner, an escalation contact, a due time, completion evidence and a version, plus an append-only event history. Handoffs are offers: ownership changes only on acceptance. Offers and escalations write notification intents in the same transaction, tracked as queued, sent, delivered, acknowledged, actioned or review, with a bound of three failed attempts and an owner-visible review queue.
- Go vet and race tests passed on the LOQ against fresh embedded PostgreSQL 18. The integration test covers role checks, validation, replay and key reuse, stale versions, non-owner and wrong-receiver denials, an unavailable receiver (owner stays accountable, escalation notifies the contact, the disabled receiver's session is rejected), withdraw and re-offer, accept and decline, failed, repeated and out-of-order delivery reports that never close or move a task, retry bound and requeue, recipient-only acknowledgement, completion needing evidence, closed tasks refusing changes, the exact event sequence, immutability, and audit rows.
- The notification tables are named `task_notifications` because `notification_intents` already belongs to cancellation-review escalation.
- Not covered: a delivery worker and channel, timers, due policies, attachments and browser UI. #5 stays open.

## 10 December 2026 — identity steward role (#6, #54)

- Added the `identity_steward` grant role and `identity.resolve` permission. Temporary-chart reconciliation, clearing the sensitive flag and reinstating a suspended caregiver grant now require it; the permission is rechecked in the write transaction.
- Go vet and race tests passed on the LOQ against fresh embedded PostgreSQL 18. Existing reconciliation, proxy-access and task tests were updated: a receptionist now receives 403 for each steward action, a steward succeeds, and suspending and revoking still work for receptionists.
- Not covered: assigning the role through any interface (grants are database rows today), separation of duties between the person who flags and the person who resolves, and steward screens. #6 and #54 stay open.
