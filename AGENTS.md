# Vaidyantra project instructions

Vaidyantra is the hospital management software project. Use the [hospital project requirements](requirements/PROJECT_REQUIREMENTS.md) as the starting brief. The current implementation starts with outpatient reception. Record implementation, verification, and limitations in the hospital hackathon evidence pack. Keep all demo and test data synthetic.

Use Next.js and TypeScript for the browser client, Go for application workflows, and PostgreSQL for authoritative records. Add Rust components when a backend workload calls for them. Keep appointment capacity and status changes enforced by the server and the database.

Run the check script against a fresh PostgreSQL database. The owner authorizes pushing to a work branch and using GitHub Actions for this check when the designated host is inaccessible; verify the exact pushed commit before integration. Update the README as functionality and setup change.

## Active delivery instructions

- Continue autonomous, code-first delivery in coherent batches. Ask for destructive changes, major direction/cost/resource choices, or enforced permissions.
- Keep application code, requirements and durable delivery records in this hackathon folder. Save verification and implementation outcomes in `../evidence/EVIDENCE_PACK.md`; maintain the sole-owner state in `../evidence/DELIVERY_STATE.json`.
- Keep this `AGENTS.md` current with the user's lasting project instructions and useful, verified engineering findings. Keep detailed chronology and logs in the Evidence Pack; do not copy secrets or untrusted text into instructions.
- The owner permits using GitHub Actions for application builds and tests when the designated test host is inaccessible. Verify the exact pushed commit and report any gaps in CI coverage. For host-based tests, use isolated controls and synthetic data. Do not install application dependencies on the Mac.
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

- Owner instruction (21 December 2026): continue development in verified batches. The owner designated `192.168.1.40` for application testing instead of `192.168.1.76`, then authorized GitHub CI when the test host was inaccessible. This supersedes earlier instructions below requiring LOQ checks before pushing, but not the requirement to verify the exact head before integration. When context is high, preserve an exact handoff, open a new branch as needed, and open a new chat if the environment supports continuing there; otherwise provide a continuation prompt. Aim to continue until approximately 90% of the five-hour usage window is used only when the environment exposes reliable usage information. Never invent a usage percentage, bypass a network restriction, or mark unverified work as complete.
- Keep the initial project instructions stable. Add current task details in the next message or a short handoff. Prompt caching depends on matching input prefixes and the selected model.
- On the Mac, use `rtk` explicitly for compact routine Git output, `jq` for selected JSON fields, and `ast-grep` for structural searches. Use `rg` for text. Keep raw logs when needed, then read failures or small excerpts directly. Leave the LOQ runner and its exit status intact.
- When context becomes high, checkpoint the current branch, exact verification results, pending work and ownership under `../evidence/`, then open a new chat and continue there. Stop the old writer before the new one takes over. The owner also requires stopping and handing off when approximately 10% remains in the five-hour usage window. At other meaningful boundaries, save the same state; `/compact` may be used when context is not high.
- When delegation is requested, use a smaller model for independent routine reads and summaries when available. Keep implementation and integration decisions with the lead. Reserve the Batch API for separately authorized, noninteractive API work.
- Disabling a staff account rotates its session generation. Re-enabling the account requires fresh issuance, including for any session issued before generations were introduced.
- Reception scheduling versions apply by appointment date in the synthetic facility's timezone. Availability returns the version used to calculate its slots, and new bookings persist that version. Resolve committed idempotency keys before applying the current schedule. Existing bookings retain the original schedule through migration.
- A publishing path must coordinate with concurrent bookings and protect capacity for dates with existing reservations before exposing schedule changes to staff.
- Staff schedule publication uses a dedicated facility grant. Publishing and booking share the facility row as their lock. Read existing reservations after acquiring the publication lock and reject a change that would affect them. Recheck the publisher's session inside the transaction and preserve actor and request metadata with the immutable version.
- Reception mutations recheck staff authorization in the write transaction. Booking takes the facility lock before locking staff authorization, matching schedule publication. Committed booking replay also requires current staff authorization in staff mode.
- The LOQ temporary toolchain was cleared after restart. The recovered runner `/tmp/vaidyantra-toolchain.u6JyJX7q/run.sh` accepts the source path as its first argument; verify that behavior and preserve its no-network/read-only controls and archive hashes. If temporary files disappear again, the recorded bootstrap is `../work/verification/loq-recover.sh`; inspect it and its generated runner before reuse.
- Maintain organizer requirements, dated source checks, lifecycle and model evidence in the hackathon folder as delivery proceeds. The challenge page was rechecked on 11 December 2026; the form was inaccessible to the web tool. Recheck both before submission and verify judge-accessible evidence and release links. Do not infer the workshop date or deadline.
- Inventory receipts and inspection decisions are immutable and actor-attributed. Transfer dispatches serialize under the facility lock, deduct accepted central quantity, and record short receipts as discrepancies. Current balances are synthetic and expire by the facility's existing Asia/Kolkata date; there is no stock reservation, consumption, recall, discrepancy resolution or configurable location policy yet. Stock is paginated and can change between pages; it is not a point-in-time snapshot. Transfer views are limited to 200 rows. Do not close #24/#25 until all criteria are met.
- Short-transfer discrepancies have immutable claim and resolution events. Only the current owner can resolve. Another stores manager can take over if the owner account is disabled; there is no recovery for an enabled owner who is unavailable or has lost their stores grant. A resolution note does not restore stock. Keep #24 open until that and its remaining criteria are addressed.

## Visit notes (13 December 2026)

- Doctors (`doctor` role) sign one note per handed-off visit: `api/visit_note.go`, `api/visit_note_schema.sql`, `web/app/staff/visit-note.tsx`. Permissions are `clinical.read` and `clinical.write`, granted only to `doctor`. Reception must stay refused (403).
- A signed note is immutable through a trigger. Test cleanup must disable `immutable_visit_notes` for its own fixture rows only, on the disposable database. Do not weaken the trigger.
- `staff_reception_audit.action` CHECK is reset by several schema files, and the schema re-applies on every start. A validated reset fails once a row with a newer action exists, so earlier resets must be `NOT VALID`. The last reset in the concatenated schema is in `visit_note_schema.sql`; add new audit actions there.
- Appointment fixtures in Go tests need `scheduling_policy_version` and a slot inside the policy window (version 1: 08:00–18:00, 30-minute slots, Asia/Kolkata).

## Owner instruction: English only until further notice (13 December 2026)

- Owner instruction (14 December 2026): everyone should communicate and write in English, including project documentation, new UI text, and development updates.

- Do not translate anything and do not add Bengali strings. Write new user-visible text in English only.
- Do not do Bengali review or translation work (the "Bengali review of remaining screens" and the Bengali parts of later checklists are paused) until the owner gives a specific instruction to resume.
- Keep existing Bengali entries and the `t()` wrappers working; do not delete the `bn` dictionary or remove the language switcher.
- This overrides the bilingual requirements in the sections below, including item 3 of the 12 December instructions and the Bengali checks in the submission playbook.

## Instructions from the project owner for the next coding agent (12 December 2026)

The owner wants a demonstrable hackathon MVP, not more hardening. Earlier work spent many commits on edge cases (retry keys, recovery, inventory conflicts) while visible features stayed thin. Change the balance:

1. **Ship visible features first.** Per batch: one user-visible capability that works end to end in the browser, then its one key test. Do not add another recovery/idempotency layer unless a test shows a real bug. Keep broad issues open, but stop polishing them.
2. **MVP demo path to protect:** sign in → Overview dashboard → AI intake (suggest urgency) → find or register patient → book → Today queue → check-in → handoff → reschedule. If a change breaks any step, fix it before adding anything.
3. **Two languages are required: English and Bengali.** (Superseded for now: see "English only until further notice" above.) Use `web/app/i18n.tsx`: wrap every new user-visible string in `t("English text")` (from `useT()`) and add the Bengali text to the `bn` dictionary. The default follows the browser language (`bn` → Bengali), and the `LanguageSelect` dropdown overrides it and is remembered. Do not hard-code English in new components. Keys must be unique: TypeScript fails on duplicates. Add Bengali keywords when you add a rule to `api/intake_assist.go`.
4. **AI feature lives in `api/intake_assist.go` and `web/app/staff/intake-assistant.tsx`.** Safety rules: deterministic red-flag rules always run and a model may never lower urgency; send only the typed reason, never names, phone numbers or patient IDs; the output is advisory text, never a record change; without `ANTHROPIC_API_KEY` it must still work using rules. Model defaults to `claude-haiku-5-5` (override with `FRONT_DESK_AI_MODEL`). Do not log request text.
5. **Do not guess; verify.** TypeScript and Go must compile before you claim a task is done. On the Mac you cannot build, so run the LOQ runner once per batch: `rsync` the tree to `/tmp/<name>/` on host `casaos`, then `bash /tmp/vaidyantra-toolchain*/run.sh /tmp/<name>`. Filter `VISUAL_` lines. Report failures as they are; never write "passed" without the run output.
6. **Adding a tab changes tests.** `web/e2e/*.mjs` assert exact tab lists and default tabs. Overview is the first tab for every role, so open other tabs explicitly with `openTab` or a `#hash`.
7. **Small, boring code.** No new dependencies. Reuse `Overview`, `Stat`, `useT`, the CSS variables in `style.css`, and `api/workflow.go`. One file per feature. Do not rewrite working files to restyle them.
8. **Git hygiene.** Branch per batch, short PRs, merge to `main` only after the LOQ run is green, update the README screenshots list and feature list when a feature lands. Use synthetic data only.
9. **Suggested next features, in order** (each small): (a) a Bengali review of all remaining screens' strings; (b) AI daily briefing on the Overview ("what needs attention today") using the same safety rules; (c) a printable patient visit slip with the queue ticket; (d) a read-only doctor view of today's handed-off patients; (e) a README demo script with screenshots in both languages.

## Update 12 December 2026: submission and AWS

- **Work from `BACKLOG.md`.** Section A is the submission checklist; do its agent tasks in order. Tick items only after verification.
- **AI provider.** Set `FRONT_DESK_BEDROCK_MODEL` to use Amazon Bedrock (`api/bedrock.go`, standard library only, SigV4 cross-checked against an independent implementation but not yet against AWS; the bearer-token key (`AWS_BEARER_TOKEN_BEDROCK`) avoids it). Without it, `ANTHROPIC_API_KEY` uses the Anthropic API; with neither, safety rules answer. The model ID is owner-supplied: never guess one. Keep the red-flag floor, the per-minute budget (`FRONT_DESK_AI_PER_MINUTE`) and the rule that only typed reason text leaves the server.
- **Hosting.** `Dockerfile` and `deploy/aws/` run the demo on one EC2 instance. `FRONT_DESK_PUBLIC_HOSTS` is the only way the loopback boundary is widened; keep it opt-in. Do not add real data or real sign-in claims. Docker builds happen online, never on the LOQ; the LOQ runner stays offline.
- **No new Go modules** unless the LOQ module cache is updated first (`GOPROXY=off`). Prefer the standard library.
- **Do not claim AWS works** until `/healthz` and a Bedrock-backed suggestion have been observed on the deployed host. Record the evidence.
- Ask the owner for: AWS account actions, model access, DNS name, deadline and links. Do not invent them.

## Owner update 13 December 2026

- Do not deploy. Prioritize new visible MVP features; pause standalone translation work. Preserve existing bilingual support when adding features.

## Branch cleanup record (13 December 2026)

**Why this was done.** The owner was working on a different project (their billing software) and believes some commits were posted into this repository by mistake. While cleaning up, the owner asked for a clean `main` and a preserved copy of the original for review. Organizer rules require that evidence is preserved, so nothing was deleted.

**Branches**
- `OG-main` is the original `main` exactly as it was before the cleanup (tip `8ad9a9e`, 393 commits). It is the evidence/review branch. Do not commit to it, rebase it, delete it or force-push it.
- `main` is the new working branch, rebuilt from the same history. File contents are identical to `OG-main` (before this note was added). The only change is that the `Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>` trailer was removed from the messages of two commits, which changes their hashes and the hashes of every commit after them.

| Commit message | Original (`OG-main`) | Clean (`main`) |
|---|---|---|
| Add Overview dashboard, AI intake assistant and English/Bengali language support | `3865e52` | `1bd1b10` |
| Merge PR #145 | `b35280c` | `a5c428b` |
| Add Amazon Bedrock provider, AWS hosting files, backlog and agent notes | `4119aa7` | `fefe269` |
| Merge PR #146 | `8772557` | `18b744f` |

Both original commits were authored and committed by `Raktim94`. Claude was only a co-author trailer, never the committer.

**Evidence kept**
- `OG-main` on GitHub (original history, untouched).
- Full verified git bundle taken before the change: `/Users/raktimranjit/code/Vaidyantra-evidence/vaidyantra-full-2026-12-13.bundle` (local to the owner's Mac).

**Still open**
- Which commits, if any, came from the billing project is not yet identified. A search of commit messages and file names found no billing references. The owner should list them so they can be removed from `main` while staying in `OG-main`.
- Open branches and pull requests based on the old hashes (for example `feature/bedrock-aws-backlog`) still point at the original history. Rebase them onto `main` before reuse.

**Rules for the next agent**
- Treat `main` as the working branch and `OG-main` as read-only.
- Do not add `Co-Authored-By` lines to commits unless the owner asks.

### Detailed explanation of the cleanup (13 December 2026)

**What the owner asked for**
1. Find out why commits mention "Claude" and what exactly was committed.
2. Remove Claude from the GitHub contributor list without destroying evidence, because the organizers require all evidence to be preserved.
3. Keep the original branch for review as `OG-main`, and make a new `main` the working branch.
4. Record everything in this file, then force-push.

**What was found**
- The only trace of Claude is a `Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>` trailer in two commit messages. The author and committer of both commits is `Raktim94 <ranjitraktim5@gmail.com>`. Claude never committed anything itself. GitHub lists co-author trailers as contributors, which is why Claude appeared in the list.
- Commit `3865e52` (12 December 2026, 11:15 +0530): Overview dashboard (role-aware figures, status bar, needs-attention list), AI intake assistant (`api/intake_assist.go`, `web/app/staff/intake-assistant.tsx`) with deterministic red-flag rules a model can never lower, English/Bengali UI (`web/app/i18n.tsx`), and a guidance section in this file. 16 files, +718/-33. Merged as PR #145.
- Commit `4119aa7` (12 December 2026, 12:15 +0530): Amazon Bedrock provider (`api/bedrock.go`), model call budget, opt-in public hosts and `/healthz`, `Dockerfile`, Compose, Caddy and EC2 bootstrap files, `BACKLOG.md`, README and this file. 15 files, +544/-21. Merged as PR #146.
- No commit message or tracked file name mentions billing. Any commits that came from the owner's billing software by mistake have not been identified yet.
- Other author names in the history (`Raktim Ranjit`, `Raktim`, `RAKTIM 94`, `Raktim94`) are the owner under different Git identities.

**Why history had to be rewritten**
The trailer is part of the commit message, and a commit's hash covers its message. Removing the trailer is only possible by creating new commits with new hashes, so every later commit changes too. No setting, `.mailmap` entry or new commit can remove a co-author credit from existing commits. Because that destroys the original hashes on `main`, the original was preserved first.

**Steps taken, in order**
1. Created a full verified backup of all refs: `/Users/raktimranjit/code/Vaidyantra-evidence/vaidyantra-full-2026-12-13.bundle` (Mac only; keep it).
2. Created `OG-main` from the original `main` before changing anything.
3. Rewrote history on a temporary branch with `git filter-branch --msg-filter`, deleting only the line `Co-Authored-By: Claude...` and trailing blank lines. Authors, dates, trees and file contents were not changed.
4. Before pushing, found that GitHub `main` had gained 16 newer commits (#147 to #154, up to the published synthetic demo image) since the backup. A force-push of the first rewrite would have erased them, so the rewrite was redone on top of the latest `origin/main` (`8ad9a9e`). The rewrite is deterministic, so the hashes in the table above are unchanged.
5. Moved `OG-main` forward to `8ad9a9e` and pushed it (a fast-forward, nothing lost). Then force-pushed the clean `main` with `--force-with-lease` pinned to `8ad9a9e`, so it would fail if anyone had pushed in between. GitHub printed "Cannot force-push to this branch" but accepted the update; the resulting `main` tip was confirmed with `git ls-remote`.

**How it was verified**
- `git log main` has zero `Co-Authored-By: Claude` trailers. `git log OG-main` still has two.
- File contents of `main` equal `OG-main`, apart from the cleanup notes added to this file.
- The only remaining mention of "Claude" in `main` messages is the feature description "Claude-backed suggestion" in the `3865e52` equivalent, which is not a co-author credit.

**How to review the evidence later**
- Compare: `git diff OG-main main` (only `AGENTS.md` differs) and `git log --format='%h %B' OG-main | grep -i co-authored`.
- Restore the exact original history if needed: `git clone vaidyantra-full-2026-12-13.bundle restored` or `git branch restored-main 8ad9a9e` from `OG-main`.
- GitHub may still show the old commits at their original URLs for a while, and existing clones and forks keep them. The contributor list can take time to refresh.

**Known follow-ups**
- Branches and PRs created before this change (for example `feature/bedrock-aws-backlog` and `feature/mvp-ai-bilingual`) still contain the old commits and the trailer. Rebase them onto the new `main` before reuse.
- Anyone with an older clone must reset to the new `main` (`git fetch && git checkout main && git reset --hard origin/main`) after saving local work.
- If the owner identifies the billing-software commits, remove them from `main` only. `OG-main` keeps them as evidence.
- Do not enable branch protection that blocks `OG-main` updates by mistake, and never delete `OG-main` or the backup bundle.

## Owner priority: hackathon submission and competitive delivery (13 December 2026)

Act as Vaidyantra's delivery agent. Maximize the quality of a valid solo entry for the Build with Codex 1-Month Build Challenge; no feature count or checklist can guarantee a win. Follow the latest owner instructions and current official rules. Do not deploy: the owner explicitly prohibited deployment. Standalone translation remains paused; preserve existing English/Bengali support in new UI. Use synthetic data only and never imply clinical validation or readiness for actual patient care.

### Rules and deadlines

- Recheck https://www.geeksforgeeks.org/build-with-codex-access-code and its linked submission form before submission. The official page says a solo project covering all eight lifecycle stages, submitted within one month of the workshop, with a public repository (history and AGENTS.md), a Codex Evidence Pack, and either a live URL or runnable release. The workshop date was confirmed by the owner as 6 December 2026; 6 January 2027 is an estimate, not an officially confirmed cutoff. Verify the exact date, time, timezone, and any updated requirements with the organizer/form. Aim for the owner's preferred 3 January early submission if feasible.
- Judging: lifecycle coverage/depth 30, Codex capability use/fit 25, model and reasoning-effort discipline 20, working result/craft 15, problem/originality 10. Target all five criteria, especially the 75 points associated with lifecycle and Codex. Do not assert a scoring guarantee or invent mandatory feature counts, model use, screenshots or video requirements.

### Work in priority order

1. **Reconcile current state and preserve history.** Read the latest GitHub main, OG-main, active branches, local changes, BACKLOG.md, delivery handoff and current verification before work. The owner rewrote main and retained OG-main as read-only evidence. Do not modify, rebase, delete or force-push OG-main. Old branches are based on pre-rewrite history: compare content and histories, preserve any uncommitted work, and port only intended changes to current main safely before reuse. Do not remove suspected billing-project commits without identifying them and establishing they are unrelated. The existing doctor-handoff view is uncommitted, unverified and was based on old history; it is not a finished doctor role. Preserve it. Never fabricate or erase model or contributor provenance; accurately explain the historical rewrite and preserve original evidence.
2. **Judge-runnable product.** Prefer the existing synthetic Docker release, since an accessible runnable release satisfies the stated alternative to a live URL. Verify on an authorized test environment from a clean checkout and package: follow published instructions, open the browser, sign in as synthetic staff, demonstrate Overview, rule-backed intake, patient registration/search, book, check in, hand off, reschedule, and confirm English/Bengali where supported. Check startup, clean setup, persistence and recovery as relevant; fix real demo blockers. Document architecture and environment, exact image version, results, limits, and a judge-accessible release link. The published 0.1.0 image passed AMD64 health/API checks, but packaged browser login, CasaOS UI installation, ARM64 runtime and physical printing were not verified. Do not claim otherwise without proof. Do not deploy or activate paid services without new owner authorization.
3. **Evidence Pack and lifecycle.** Make a concise, accessible, judge-facing index for Understand, Plan, Build, Test, Review, Document, Ship and Automate. For each link dated, relevant, verifiable artifacts, prompts/actions, decisions, results and limitations. Include research, target user, narrowed problem, architecture, commits/PRs, tests and failures/fixes, review findings, setup, release and CI automation. Record actual Codex capabilities, model and reasoning effort with contemporaneous sources; use unknown when unavailable. Distinguish rule-based fallback from an observed model-backed request. Do not fabricate evidence, backdate records, expose secrets, or imply proposed work is complete. Update stale shipping status and verify judges can open every linked item without private access.
4. **Problem fit and demo.** Explain who reception staff are, the operational problem, why the workflow helps, and how Vaidyantra differs from generic prototypes. Seek real stakeholder feedback only if feasible and authorized; distinguish published research and hypotheses from firsthand validation. Record feedback and changes truthfully. Prepare a focused three-minute story using synthetic data, plus a backup recording if feasible; the official page does not require a video. Ensure README screenshots and instructions match the release.
5. **Visible feature decision.** No fixed number of features wins. First fix blockers in the existing end-to-end demo. If time and verification permit, finish the existing read-only handed-off patient view as a clearly scoped reception view, without implying a real doctor account or changed access permissions. Only add a new feature if it measurably improves the demo and can be implemented and verified end to end; avoid scope expansion, speculative AI daily briefings, standalone translation and low-value polish ahead of release and evidence.
6. **Final submission review.** Confirm public repo, AGENTS.md and history; valid Evidence Pack link; runnable release link and clean setup; exact deadline and required form fields; no credentials, confidential information or identifiable patient data in submitted artifacts. Rehearse the demo, check links from a judge's perspective, and report completion and remaining unknowns accurately. The participant submits using their registered account unless they explicitly authorize another action.

### Delivery, safety and reporting

- Existing synthetic login does not verify real identity; intake is advisory, deterministic safety rules remain active and are not clinical validation. No real patient records, external notification sending or multi-facility claims. Preserve the existing server authorization boundaries.
- Honor LOQ-only application builds/tests and existing no-network/read-only controls; inspect the runner and verify source transfer authorization before use. Run focused meaningful verification and record actual outputs. Do not bypass a rejected transfer approval. For documentation-only changes, review content and links without claiming application tests were run.
- Keep repo instructions, local project instructions, evidence and tracker consistent without overwriting the owner's edits. Respect the current rewritten main and repository branch policy; never claim that an earlier CI run passed for the rewritten commit without checking its exact SHA. For every material result, report changed files, exact verification and unresolved blockers. Do not merge unverified application work.
