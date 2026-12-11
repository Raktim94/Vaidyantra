# Delivery playbook: build features fast, with fewer tokens and fewer bugs

Rules for any agent working on the open issues. Language stays Go (backend), TypeScript/Next.js (browser), PostgreSQL (records). Do not rewrite or switch languages.

## Why this exists
- Go is not the bottleneck: build ~2s, vet <1s, CI ~2 min.
- Time and tokens go to re-reading large files, re-learning the `AGENTS.md` safety rules, and repeating the same schema/handler/UI/test slice per issue.

## Rules
1. **Use the shared workflow helper.** Almost every open issue is: a custody/handoff record + an immutable event + a role-scoped worklist + an audit entry. Put the common transaction wrapper in `api/workflow.go`: recheck the staff session inside the transaction, take the facility lock in the documented order, write the audit row with actor and request metadata. A new issue adds only its schema file, one handler file and one test file. Do not copy these steps by hand; extend the helper if it is missing something.
2. **One PR per batch, not per issue.** Close several issues per PR.
   - Inventory and pharmacy: #43-#47
   - Infection control and safety: #48, #49
   - Discharge, claims, roster: #50-#52
   - Ward services: #61-#68 (linen, diet, transport, theatre, blood, mortuary)
   - Integrations (last): #56, #57, #59, #60, #70
3. **Test only important behavior.** One Go DB test per rule: authorization, lock ordering/concurrency, immutability, idempotent replay. One Playwright smoke test per batch. Run `scripts/check.sh` once per batch before push, not after each edit. Verify the pushed head with GitHub Actions.
4. **Generic worklist UI.** Add one worklist tab component in `web/app/staff` and register each new area as a config entry (title, role, endpoint, columns, actions). No bespoke page per issue.
5. **Small context per issue.** Read only the issue, `AGENTS.md`, `api/workflow.go` and the one nearest existing handler (`task.go` or `message.go`). Do not read the whole `api/` folder. Prefer `rg` and targeted line ranges.
6. **Integration issues (#56, #59, #60, #70):** deliver the contract, schema and a mock adapter; keep the issue open with a note that real devices/vendors are pending. Do not claim vendor qualification.
7. **Keep broad issues open** until every acceptance criterion is met. #71 is the tracker; update it after each batch.
8. **Safety invariants stay server-side.** Browser-provided actor, role or facility never grants access. Re-check authorization in the write transaction. Synthetic data only.
9. **Housekeeping.** Commit as `mail@raktimranjit.com`, no co-author trailers. Push to `main` and leave the tree clean (delete built binaries like `api/frontdesk`). Update the README after about 10-20 issue closures.

## Per-issue checklist
- [ ] Schema file added (additive, migration-safe)
- [ ] Handler uses `workflow.go` helper (session recheck, facility lock, audit)
- [ ] Events are immutable (insert-only, corrections are new events)
- [ ] Role-scoped list endpoint
- [ ] DB test for the key rules above
- [ ] Worklist config entry in the staff UI
- [ ] Issue acceptance criteria checked against the code before closing
