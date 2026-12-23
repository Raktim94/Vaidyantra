# Guidelines for Codex raw-code rounds

Read before writing code. The orchestrator reviews and tests every round on a separate host, so output that cannot be verified is rejected.

## Where tests run (overrides any LOQ wording in AGENTS.md)
- You are already on the designated test host (192.168.1.76), inside a git worktree with its own throwaway PostgreSQL (`.codex-env` has DATABASE_URL; `set -a; . ./.codex-env; set +a`). Run Go, TypeScript and e2e checks directly here. No LOQ runner, bwrap wrapper or recovery script is needed or expected; never stop for their absence.
- `GOCACHE` may be read-only: use `export GOCACHE=$PWD/.codex-gocache` (git-ignored via `.codex-*`).
- Do not use ports 8080 or 18080; pick another and stop your server by pid.
- New `staff_reception_audit.action` values go ONLY in `api/audit_actions_schema.sql` (the authoritative last reset, embedded last in `api/main.go`). Feature schema files must not redefine that CHECK; any older reset stays `NOT VALID`.
- Leave changes uncommitted; the orchestrator commits and pushes. That is expected, not a blocker.

## Scope
- Work only on the batch brief you were given. Do not touch unrelated files, restyle working screens, or rewrite files for taste.
- Languages stay fixed: Go (backend, standard library only, no new modules), TypeScript/Next.js (browser), PostgreSQL. No new npm dependencies.
- Synthetic data only. UI text in English only; wrap new visible strings with `t("...")` from `useT()` (keep the existing `bn` dictionary untouched; do not add Bengali).
- Follow `AGENTS.md` and `docs/DELIVERY_PLAYBOOK.md`. Read only the issue, those two files, `api/workflow.go`, and the one nearest existing handler. Use `rg` and line ranges, not whole-folder reads.

## No bogus code
1. **Compile before claiming.** `cd api && go vet ./... && go build ./...` and `cd web && npx tsc --noEmit` must pass before you stop. If you cannot run them, say so plainly. Never write "passes" without the command output.
2. **No invention.** Do not call functions, columns, routes, CSS variables, or props you have not seen in the repo (`rg` for them first). If something is missing, add it in the same change.
3. **No placeholders.** No TODO stubs, fake data, `panic("unimplemented")`, commented-out code, or handlers that return constants. Either implement the behavior or leave it out and list it as not done.
4. **No fake tests.** A test must fail if the behavior is broken. Do not assert on mocks of the code under test, do not weaken or delete existing tests to get green, do not add `t.Skip`.
5. **Server-side safety.** Browser-provided actor, role or facility never grants access. Recheck the session inside the write transaction, take the facility lock first, write the audit row, keep events immutable (corrections are new rows). Reuse `api/workflow.go`.
6. **Schema is additive.** New `*_schema.sql` files only; never edit applied statements. Schema re-applies on every start, so it must be idempotent (`IF NOT EXISTS`, `NOT VALID` CHECK widening).
7. **No claims beyond the code.** Do not mention certification, clinical validation, vendor qualification, or real integrations. Mock adapters are labelled as mock.
8. **Small, readable diffs.** Match local style. One concern per file. Prefer deleting code to adding it.

## UI and UX rules
- No decorative badges, pills, tags or "status" chips. Show state as plain text or in the section it belongs to. A pill is allowed only for a control the user can press (filter toggle) or a state that changes what the user must do next (for example "Late").
- No duplicated labels (the same fact in an eyebrow, a heading and a pill). Prefer one clear heading and one primary action per screen.
- Keyboard and screen-reader support stays intact: visible focus, labels on icon-only buttons, not colour alone. Light and dark themes both work. 375px width must not scroll horizontally.
- Reuse CSS variables from `web/app/style.css`. No new fonts, no gradients or glows, no emoji.
- Brand mark is the real app icon (`web/public/logo.png`), never a letter placeholder.

## Hand-off format (last message)
List: files changed, behavior added, commands run with real exit status, what is not done or not verified. Keep it under 25 lines.
