# Evidence Pack notes (draft input, not the Evidence Pack itself)

The owner chooses where the judge-facing Evidence Pack lives. These notes hold only facts verified in this repository, so they can be copied in. Dated 13 December 2026.

## Verification run

Command: `bash scripts/check.sh` against a fresh throwaway PostgreSQL 18 database, on the development laptop, at commit `c5ec152`.

| Step | Result |
| --- | --- |
| `go vet ./...`, `go test -race -count=1 ./...` | exit 0 (`ok hospital/frontdesk`) |
| `npm run build` (Next.js static export) | compiled and generated static pages |
| Front-desk browser tests (Playwright) | 30 tests, 30 pass, 0 fail |
| Staff-workspace browser tests (Playwright) | 16 tests, 16 pass, 0 fail |
| Script exit code | 0 |

Not covered by this run: any AWS host, any real Bedrock or Anthropic request, real devices.

## Requirement to feature map

| Need | Where it lives | Check |
| --- | --- | --- |
| Reception sees the day at a glance | Overview tab (`web/app/staff/overview.tsx`, `overview-charts.tsx`) | staff-workspace e2e, including a partial-failure case at 375 px |
| AI-assisted intake that cannot lower urgency | `api/intake_assist.go`, `web/app/staff/intake-assistant.tsx` | Go tests; e2e covers routine, emergency and the pending state |
| Daily "what needs attention" note, counts only | `api/daily_briefing.go`, `web/app/staff/daily-briefing.tsx` | Go tests and e2e |
| Doctor sees handed-off patients, read only | Doctor view tab | e2e (cannot change anything) |
| Printable queue ticket without patient details | Queue ticket | e2e |
| English and Bengali | `web/app/i18n.tsx`, language menu | e2e switches language and checks queue, patients, follow-up, tasks and inventory headings in Bengali |
| Safe retries, no double booking | `api/` plus PostgreSQL constraints | Go tests and front-desk e2e |

## Model and AWS evidence

- Provider order: Amazon Bedrock (`FRONT_DESK_BEDROCK_MODEL`), then `ANTHROPIC_API_KEY`, then safety rules only.
- **No model-backed request has been observed.** Every AI result seen in tests came from the rule fallback, and the UI badge says "Safety rules only" in that case.
- **AWS is not deployed.** `/healthz` on a deployed host and a Bedrock-backed suggestion have not been seen. See `docs/AWS_DEPLOYMENT.md`.

## Limitations to state

- Synthetic data only, one facility, demo sign-in does not verify identity, not clinical software.
- AI output is advisory and not clinically validated.
- Bengali wording has not had native-speaker review.
- The e2e suite runs against a local server; no load, penetration or accessibility-tool audit has been run. Dark-mode urgency colours were checked by calculation (lowest pair 5.94:1).
