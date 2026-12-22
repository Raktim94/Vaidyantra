# Codex-assisted delivery record (22 December 2026)

This records how OpenAI Codex CLI generated code for the open Vaidyantra issues, what it produced, what was verified, and what was not. Synthetic data only.

## Method

- **Code generation:** Codex CLI (`gpt-6.1-terra`, medium reasoning effort) on the owner's Mac, in a sandboxed clone (no network, no Postgres). Codex wrote the code and tests; the orchestrator committed after each round and pushed the branch.
- **Testing:** a separate Linux host on the LAN (192.168.1.76, not production) pulled each branch and ran `scripts/check.sh` against a throwaway PostgreSQL 18: `go vet`, `go test -race`, web build, and the browser e2e suites.
- **Gates:** a branch reached `main` only after the full check passed. An issue was closed only after a read-only Codex audit named a passing test for every acceptance criterion.
- **Rounds:** each issue got up to 40 short Codex rounds (about 30 minutes), then up to five test-and-fix cycles.
- An earlier, thinner pass on the same host (Codex on 192.168.1.76, workspace sandbox) produced the first slice of #4 (attachments), pushed as `9fac4b6`.

## Results

| Issue | Outcome |
|---|---|
| #4 protected attachments | First slice on `main` (`9fac4b6`): validated uploads, expiring revocable grants, audited access. Open: cross-facility test, policy on patient/proxy/agent paths, encryption at rest. |
| #5 shared tasks and handoffs | Merged and closed (`9112399`) after the full check and a Codex audit passed. Not independently reviewed by a human. |
| #9, #10 | Round work merged to `main` (`0f7e407`), full check green. Codex's audit found criteria gaps, so both stay open with a comment. |
| #3, #6, #8 | Code on branches `work/i3`, `work/i6`, `work/i8`. They failed the full check after five fix attempts (for example `TestReceptionStaffSessions`, `TestSchedulingPolicyVersions`, and two tests returning 415 instead of 400 for #8). Not merged. |
| #11 and later | Not reached. Codex usage ran out. |

Also merged on the owner's instruction: PRs #211, #213, #214 (admission and bed handoff, waitlist freshness, account and rescheduling recovery states), each with green hosted CI.

## Limits and honesty notes

- The sandboxed Codex wrote little code per round (tens to a few hundred lines), well under the target volume.
- Self-reported "all criteria met" lines were not trusted; they only unlocked a separate audit.
- Closed-issue claims rest on the passing automated check plus the Codex audit, not on human review or a real facility pilot.
- The first-attempt branches on `work/i*` are unreviewed generated code; treat them as drafts.

## Next steps

1. Fix the failing tests on `work/i3`, `work/i6`, `work/i8` and rerun the check.
2. Resume the queue from #11 when Codex capacity returns.
3. Human review of the #5, #9, #10 changes before relying on them.
