# Backlog and hackathon submission checklist

Owner priority (12 December 2026): a demonstrable MVP, submitted on time. Read this and `AGENTS.md` before starting. Pick the top unchecked item, finish it end to end, verify on the LOQ, then tick it here.

## A. Must finish before submission

Owner-only (needs the owner's accounts or decisions; an agent cannot do these):
- [ ] Confirm the **workshop date** and submission deadline. The owner said "6 December", which is already past; do not infer a date.
- [ ] Confirm the organizer **submission form** is accessible in the owner’s browser. The linked form fields were read and recorded on 12 December.
- [ ] AWS: enable the Bedrock model, create the instance role, launch EC2, point DNS. Steps in `docs/AWS_DEPLOYMENT.md`.
- [ ] Choose and record the judge-accessible **Evidence Pack link** and the **live demo link**.
- [ ] Set an AWS Budget alert before making the demo public.

Agent tasks, in order:
- [ ] Deploy to AWS using `deploy/aws/` and fix whatever breaks; record the result in the Evidence Pack. Never claim it works until `https://<host>/healthz` and one Bedrock-backed suggestion succeed.
- [ ] One real Bedrock call: confirm the badge shows `AI · <model>`; check Bengali output quality.
- [ ] Bengali for the remaining screens: patient records, tasks, follow-up, inventory, remaining buttons and errors. Use `t()` and the `bn` map in `web/app/i18n.tsx`. Booking, the front-desk queue and its visit history were verified in Bengali on LOQ.
- [x] README: add Overview, AI intake, language menu and AWS sections, with screenshots as needed (bilingual screenshots are not required by the owner).
- [x] 3-minute demo script in the README: sign in, Overview, AI intake (routine, then emergency), register and book, queue check-in and handoff, switch to Bengali.
- [ ] Evidence Pack: verification output, limitations, model and AWS evidence, requirement-to-feature map.
- [ ] Record a backup demo video in case the live site is down.

## B. Should finish (visible polish)
- [ ] Empty states and loading states on Overview and AI intake.
- [x] Mobile layout check at 375 px for Overview, AI intake and the language menu.
- [ ] Accessibility pass: focus order and a screen-reader check remain open. Verified 13 December: every urgency and status text pair meets WCAG AA (4.5:1) in light and dark themes (lowest 5.37:1), and the AI result is a `role="status"` live region.
- [x] AI daily briefing on Overview (same safety rules, advisory only).
- [x] Printable queue ticket with facility date and service; patient details are omitted.
- [x] Read-only doctor view of today's handed-off patients (`doctor` role, Doctor view tab).
- [x] Catalogue import with check-first, row-level rejection and immutable batch history (issue #56, first profile `catalogue-csv-v1`; no HL7/FHIR yet).
- [x] Signed outpatient visit note for a handed-off visit (issue #20, first slice): doctor-only, one note per visit, audited, immutable in PostgreSQL, hidden from reception. Go integration test and browser test pass; no orders, diagnoses or prescriptions yet.

## C. Later (not for the MVP)
Real staff sign-in (OIDC), doctor and room records, live reminders, billing, dedicated walk-in intake, multi-facility policy, audit export. See `ROADMAP.md`.

## D. Known limits to state honestly in the submission
- Synthetic data only, single facility, demo sign-in does not verify identity, not clinical software.
- The AI assistant is advisory and rule-backed; it has not been clinically validated. Bengali clinical wording needs native-speaker review.
- The public demo should be torn down after judging.

## E. Mistakes to avoid (from earlier batches)
- Do not spend a batch on retry/recovery edge cases. Ship a visible feature instead.
- Do not claim a result without the LOQ run output. The Mac cannot build.
- Adding a tab or heading breaks `web/e2e/*.mjs` assertions; update them in the same change.
- i18n keys must be unique and every new string goes through `t()`.
- Do not guess external IDs (Bedrock model IDs, ARNs, URLs). Read the AWS or Anthropic docs, or ask the owner.
