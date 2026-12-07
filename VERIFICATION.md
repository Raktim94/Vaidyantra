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
