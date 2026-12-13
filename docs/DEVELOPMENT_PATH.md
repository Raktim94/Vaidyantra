# Development path

How to continue building Vaidyantra. Read `README.md`, `ROADMAP.md` and `BACKLOG.md` first.

## Start of every session
1. Confirm `main` has a green CI run and the working tree holds only your own changes.
2. Start a disposable PostgreSQL and set `DATABASE_URL`. Never use real data.
3. Stop any process or container you started when you finish.

## Rules
- The Go API is the only backend. It owns authentication, sessions, permissions, transactions and every database write. New application code is TypeScript (strict). No second server, no rewrite of working Go.
- Every new route uses `requireStaff(<permission>, ...)` and re-checks the live session inside the write transaction (`authorizeStaffWrite`). Hiding a control in the UI is not authorization.
- Never trust browser-supplied role, facility or identity.
- `facility_admin` must not read clinical notes. Reception must receive 403 on clinical routes.
- Schema changes are idempotent (`IF NOT EXISTS`) and re-applied at every start. New audit actions go in the last audit CHECK reset; earlier resets are `NOT VALID`.
- English only. Keep existing `t()` wrappers working; do not add translations.
- Synthetic data only. Do not claim a feature that was not verified.
- Commits describe the code change only. Review `git diff --stat` before every push.

## Per batch
1. Write the server rule and its one key Go test first (allowed role, plus 401 and 403 cases).
2. Build the UI with loading, empty, error and success states.
3. Check in a browser at 375, 768 and 1440 px: no sideways scroll, visible keyboard focus.
4. Run `scripts/check.sh` once (go vet, go test -race, tsc, all browser suites).
5. Update the README, push to `main`, wait for CI to pass.
6. Record what was and was not verified.

## Order of work
| Batch | Delivers | Key test |
|---|---|---|
| Doctor encounter | Extend the signed visit note: complaint, findings, diagnosis, plan, then sign. Signed notes are immutable (trigger). Visible to `clinical.read` only. | Reception and admin get 403; edit after signing is refused |
| Lab orders | Doctor orders from a test catalogue; lab staff enter results. Statuses ordered, collected, resulted, each with actor and time. Needs a lab role. | Only lab staff write results; states cannot be skipped |
| Department routing | Queue and appointments filter by department; lab and pharmacy work screens before billing. | Staff see only their department's work |
| Facility time zone | Replace the fixed Asia/Kolkata with a facility setting used by appointments, queues and stock dates. | Tests under a non-Kolkata zone |
| Multi-hospital | Only after an explicit decision. Write the tenant-isolation test plan first, then change the schema. | Cross-tenant reads and writes fail |

## Known gaps
- Publish the 0.2.0 image; test the CasaOS manifest on a real CasaOS and on ARM64.
- Add a dedicated manager role (today `facility_admin` holds `operations.read`).
- Pharmacy and billing screens follow department routing.

Ask the project owner before deletions, destructive data changes, cost, or a change of direction.
