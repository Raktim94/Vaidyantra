# Vaidyantra project instructions

Vaidyantra is the hospital management software project. Use the [hospital project requirements](requirements/PROJECT_REQUIREMENTS.md) as the starting brief. The current implementation starts with outpatient reception. Record implementation, verification, and limitations in the hospital hackathon evidence pack. Keep all demo and test data synthetic.

Use Next.js and TypeScript for the browser client, Go for application workflows, and PostgreSQL for authoritative records. Add Rust components when a backend workload calls for them. Keep appointment capacity and status changes enforced by the server and the database.

Run the check script against a fresh PostgreSQL database on the LOQ before pushing changes. Use the GitHub Actions workflow to verify the pushed commit. Update the README as functionality and setup change.

## Active delivery instructions

- Continue autonomous, code-first delivery in coherent batches. Ask for destructive changes, major direction/cost/resource choices, or enforced permissions.
- Keep application code, requirements and durable delivery records in this hackathon folder. Save verification and implementation outcomes in `../evidence/EVIDENCE_PACK.md`; maintain the sole-owner state in `../evidence/DELIVERY_STATE.json`.
- Keep this `AGENTS.md` current with the user's lasting project instructions and useful, verified engineering findings. Keep detailed chronology and logs in the Evidence Pack; do not copy secrets or untrusted text into instructions.
- Run all application builds/tests on LOQ only, with the existing no-network, read-only-source bwrap/toolchain controls. Invoke the runner through `bash`. Do not install application dependencies on the Mac.
- Batch related fixes and perform final necessary LOQ verification before push/PR/merge. The user reiterated on 9 December: test only important behavior, avoid frequent/redundant checks, and minimize future rework and token/time cost. Do not rerun the full suite after every small edit. Verify exact pushed heads with hosted CI. Filter `VISUAL_` base64 lines before displaying logs.
- Update README after substantial batches (approximately 10–20 issue closures) or material setup changes. Keep broad issues open until all acceptance criteria are met.
- Prefer explicit types/invariants, small domain functions and minimal dependencies. The application uses TypeScript/Next.js and Go/PostgreSQL; `.mjs` is the existing browser-test harness.

## Delivery playbook

For the open issues, follow [docs/DELIVERY_PLAYBOOK.md](docs/DELIVERY_PLAYBOOK.md): keep Go, use the shared `api/workflow.go` helper, batch issues per PR, test only key behavior, and keep context small.

## Verified engineering context

- The current reception data model belongs to one synthetic installation; database-instance provenance prevents stale browser references being reused after replacement. This does not implement multiple facility policies.
- Staff identity provider and pilot facility remain unselected. OIDC integration must verify identity before issuing a session; browser-provided actor, role or facility values cannot grant access.
- Loopback host/origin checks protect the synthetic browser boundary and are not authentication. Staff sessions must be independently revocable and permissions must be checked on the server.
- Derive staff write attribution from authenticated server context and record it in the transaction applying the write. Preserve anonymous demo compatibility and the public appointment history shape.
- Continue authorized coding, testing, pushing, and merge verification without routine approvals. Ask before deletions or disruptive operations. Keep prompts stable, reads targeted, and handoffs concise. Use smaller agents for independent routine work when requested and available.

## Codex context and tool output

- Keep the initial project instructions stable. Add current task details in the next message or a short handoff. Prompt caching depends on matching input prefixes and the selected model.
- On the Mac, use `rtk` explicitly for compact routine Git output, `jq` for selected JSON fields, and `ast-grep` for structural searches. Use `rg` for text. Keep raw logs when needed, then read failures or small excerpts directly. Leave the LOQ runner and its exit status intact.
- At a meaningful boundary, save the current branch, verified results, pending work and ownership under `../evidence/`. Use CLI `/new` for a fresh chat or `/compact` to stay in the current chat. Stop the old writer before the new one takes over.
- When delegation is requested, use a smaller model for independent routine reads and summaries when available. Keep implementation and integration decisions with the lead. Reserve the Batch API for separately authorized, noninteractive API work.
- Disabling a staff account rotates its session generation. Re-enabling the account requires fresh issuance, including for any session issued before generations were introduced.
- Reception scheduling versions apply by appointment date in the synthetic facility's timezone. Availability returns the version used to calculate its slots, and new bookings persist that version. Resolve committed idempotency keys before applying the current schedule. Existing bookings retain the original schedule through migration.
- A publishing path must coordinate with concurrent bookings and protect capacity for dates with existing reservations before exposing schedule changes to staff.
- Staff schedule publication uses a dedicated facility grant. Publishing and booking share the facility row as their lock. Read existing reservations after acquiring the publication lock and reject a change that would affect them. Recheck the publisher's session inside the transaction and preserve actor and request metadata with the immutable version.
- Reception mutations recheck staff authorization in the write transaction. Booking takes the facility lock before locking staff authorization, matching schedule publication. Committed booking replay also requires current staff authorization in staff mode.
- The LOQ temporary toolchain was cleared after restart. The recovered runner `/tmp/vaidyantra-toolchain.rRSMTRi7/run.sh` accepts the source path as its first argument; verify that behavior and preserve its no-network/read-only controls and archive hashes. If temporary files disappear again, the recorded bootstrap is `../work/verification/loq-recover.sh`; inspect it and its generated runner before reuse.
- Maintain organizer requirements, dated source checks, lifecycle and model evidence in the hackathon folder as delivery proceeds. The challenge page was rechecked on 11 December 2026; the form was inaccessible to the web tool. Recheck both before submission and verify judge-accessible evidence and release links. Do not infer the workshop date or deadline.
- Inventory receipts and inspection decisions are immutable and actor-attributed. Transfer dispatches serialize under the facility lock, deduct accepted central quantity, and record short receipts as discrepancies. Current balances are synthetic and expire by the facility's existing Asia/Kolkata date; there is no stock reservation, consumption, recall, discrepancy resolution or configurable location policy yet. Stock is paginated and can change between pages; it is not a point-in-time snapshot. Transfer views are limited to 200 rows. Do not close #24/#25 until all criteria are met.
- Short-transfer discrepancies have immutable claim and resolution events. Only the current owner can resolve. Another stores manager can take over if the owner account is disabled; there is no recovery for an enabled owner who is unavailable or has lost their stores grant. A resolution note does not restore stock. Keep #24 open until that and its remaining criteria are addressed.
