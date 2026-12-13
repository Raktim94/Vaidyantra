<div align="center">

<img src="docs/assets/logo.png" alt="Vaidyantra logo" width="96">

<img src="docs/assets/hero-animated.svg" alt="Vaidyantra: hospital operations, starting at reception. Find a patient, book a time, manage arrivals." width="100%">

# Vaidyantra — Open-Source Hospital Management Software

**Open-source hospital management software, starting with outpatient reception.**

Register patients, book appointments, manage arrivals and hand patients off, with capacity and status rules enforced by the server and the database.

[![Reception CI](https://github.com/Raktim94/Vaidyantra/actions/workflows/check.yml/badge.svg?branch=main)](https://github.com/Raktim94/Vaidyantra/actions/workflows/check.yml)
[![Status: pre-pilot](https://img.shields.io/badge/status-pre--pilot-6d4aff)](#project-status)
[![Next.js + TypeScript](https://img.shields.io/badge/web-Next.js_+_TypeScript-3178c6)](web/package.json)
[![Go](https://img.shields.io/badge/API-Go-00add8)](api/go.mod)
[![PostgreSQL](https://img.shields.io/badge/data-PostgreSQL-4169e1)](api/schema.sql)

[Quick start](#quick-start) · [Screenshots](#screenshots) · [Features](#features) · [Architecture](#architecture) · [Tutorial](TUTORIAL.md) · [Documentation](docs/README.md) · [Roadmap](ROADMAP.md) · [Website](https://vaidyantra.raktimranjit.in) ([source](website/)) · [Contributing](CONTRIBUTING.md) · [Security](SECURITY.md)

</div>

## Overview

Small outpatient reception teams juggle patient lookup, appointment slots, walk-ins, delays and hand-offs, often across paper, phone calls and disconnected tools. Vaidyantra brings that front-desk workflow into one system that protects against the failures that matter most at a desk: double bookings, stale screens, lost responses and unclear ownership.

It is built on a Go API, PostgreSQL and a Next.js frontend, and is designed to grow into wider hospital workflows once the reception foundation is validated with a real facility.

> **Project status: pre-pilot, not clinical software.** Vaidyantra currently runs one facility. The demo staff sign-in does not verify real identities. It has not been deployed for, or validated with, real patients. Facility validation, security and operational review are required before any pilot. See [Project status](#project-status).

## Features

- **Patient registration and lookup.** Search by name or four-digit chart code, or by current phone number for signed-in staff. A possible existing chart stops duplicate registration and lists candidates to compare.
- **Appointment booking.** Choose a service and a slot (30 minutes by default). Availability reflects service capacity and the selected patient's bookings across services, and PostgreSQL makes the final decision on overlap and capacity.
- **Arrivals and handoff.** Open the queue for a date, check a patient in, hand off a checked-in appointment, or cancel a scheduled one to release its slot. Every change is persisted with an event history in IST.
- **Safe retries.** Booking retries recover the same appointment after a lost response. Unresolved requests survive closing the page in the same browser and origin, with an explicit retry when reception returns.
- **Staff workspace.** Role-aware Overview, queue admission with policy, delays, rescheduling, affected-visit follow-up, message drafts, shared tasks, cancellation reviews, patient identity corrections and inventory workflows. A **doctor** account sees today's handed-off patients, who is waiting at the desk and who has not arrived, and can sign one **visit note** for each handed-off visit.
- **Signed visit note.** A doctor writes a note for a handed-off visit and signs it. The server allows one signed note per visit, records who signed it in the audit log, and PostgreSQL refuses any later edit or delete. Reception cannot read notes. The note is synthetic demo text, not a clinical record. It has no orders, diagnoses or prescriptions.
- **Catalogue import (fetch and check).** Stores staff paste a CSV (profile `catalogue-csv-v1`, header `name,form,strength,base_unit`). The server checks every row first: unknown units, duplicates in the file and items already in the catalogue are rejected with a reason. Importing writes only the accepted rows, as one versioned batch with the file's SHA-256 and row-level history. Batches cannot be edited.
- **Printable queue ticket.** Prints the service and facility date for an admitted visit, without patient details.
- **AI intake assistant.** Suggests service, urgency, warning signs and a handoff note from a typed reason. The note can be copied or printed (no patient details). Deterministic safety rules always run and a model can never lower their urgency. It is advisory and never changes a record. Without a configured provider, the rules answer on their own.
- **English and Bengali.** Core reception, Overview and intake screens follow the browser language or the saved language choice.
- **Accessible, responsive interface.** Light and dark themes, visible recovery states and a layout checked at 375, 768 and 1440 pixels.

## Screenshots

### Reception front desk

![Desktop reception with patient lookup, appointment booking and an appointment queue](docs/assets/reception-desktop.png)

<details>
<summary>Tablet, mobile, dark theme and booking recovery</summary>

![Tablet reception workspace](docs/assets/reception-tablet.png)

<img src="docs/assets/reception-mobile.png" alt="Mobile reception with an appointment queue" width="300">

![Dark theme reception workspace](docs/assets/reception-dark.png)

<img src="docs/assets/reception-recovery-mobile.png" alt="Mobile reception showing an explicit retry for a saved booking request" width="300">

</details>

### Staff workspace

![Staff reception: outpatient queue admission, follow-up and cancellation reviews](docs/assets/tutorial/staff-queue-admission-retries-with-the-same-policy-and-instance.png)

<details>
<summary>More staff screens</summary>

![Rescheduling options](docs/assets/tutorial/reschedule-confirmation.png)

![A prepared delay message, marked as not sent](docs/assets/tutorial/staff-can-prepare-a-delay-message-without-sending-it.png)

![Cancellation review and its recorded history](docs/assets/tutorial/staff-can-inspect-handoff-history-without-losing-the-current-owner.png)

![Scheduling policy administration](docs/assets/tutorial/scheduling-admin-publishes-a-policy-with-recoverable-session-bound-retry.png)

The full set is in the [tutorial gallery](TUTORIAL.md#workflow-screenshot-gallery).

</details>

Reception and staff captures come from the project's Chromium browser tests; staff screens use mocked sessions and API responses, so they illustrate the interface and do not show live authentication or message delivery. The Overview and AI intake screens, and the Bengali interface, are not yet shown here. Capture dates and provenance are in [docs/assets/README.md](docs/assets/README.md).

## Quick start

### Docker (recommended)

A published image is available at [`ghcr.io/raktim94/vaidyantra:0.1.0`](https://github.com/Raktim94/Vaidyantra/pkgs/container/vaidyantra). The [Compose configuration](compose.yaml) below builds the application from the checkout and adds PostgreSQL.

```bash
git clone https://github.com/Raktim94/Vaidyantra.git
cd Vaidyantra
cp .env.example .env        # then set a unique alphanumeric database password
docker compose up --build
```

Open `http://127.0.0.1:18080` on the Docker host. Data persists in a Docker volume. The configuration binds to loopback only, so other machines cannot reach it. The same sign-in limits apply.

Verification of the packaging is partial: the amd64 image was pulled and passed health and API checks on a test host, and its registry manifest includes arm64. Packaged browser sign-in, ARM64 runtime and the [CasaOS/ZimaOS manifest](casaos/README.md) are not yet verified.

### From source

Requires Node.js 26, Go 1.26.8 or later, and PostgreSQL 18, with an empty database dedicated to sample data.

```bash
npm ci --prefix web
npm run build --prefix web
cd api
export DATABASE_URL='postgres://USER:PASSWORD@127.0.0.1:5432/vaidyantra_dev'
FRONT_DESK_DEMO=1 FRONT_DESK_WEB_DIR=../web/out go run .
```

Open <http://127.0.0.1:8080>, register the code `0042`, pick a date and book a slot, then use the queue to check the patient in and hand off.

### Staff workspace

Start the server with staff sessions and the demo sign-in:

```bash
FRONT_DESK_DEMO=1 FRONT_DESK_ACCESS_MODE=staff FRONT_DESK_DEMO_STAFF_LOGIN=1 FRONT_DESK_WEB_DIR=../web/out go run .
```

Open <http://127.0.0.1:8080/staff/> and choose a demo account. The workspace shows tabs for the signed-in role (Overview, AI intake, queue, follow-up, patients, tasks, cancellation reviews, doctor view, inventory, policy and absences). Arrow keys switch tabs, and an address such as `/staff/#patients` links straight to one.

| Role | What it covers |
| --- | --- |
| Scheduling administrator | Publishes queue policy, message templates and clinician absences; withdraws a mistaken absence or records an early return (the declaration stays on record). |
| Receptionist | Manages the queue, delays, contact attempts, affected visits, rescheduling and message drafts, including absence-notice drafts for every affected visit. Nothing is sent. |
| Receptionist and identity steward | Register patients and correct birth dates, phone numbers and caregiver access. Only a steward can reinstate access or link a temporary chart to a permanent one. |
| Receptionist and identity steward | Create shared tasks, offer them to a colleague by name (ownership moves only on acceptance), escalate overdue work and see notification intents. |

Demo sign-in does not verify identity and is available only when its flag is enabled. Use the loopback setup above for local work. For staff API integration tests, `FRONT_DESK_ACCESS_MODE=staff` enables session and permission checks; see the [staff session decision](docs/decisions/STAFF_SESSION_FOUNDATION.md). OIDC sign-in is tracked in issue #3.

### Guided walkthrough

Use a fresh database and the staff-mode server above. All data is synthetic, and this is a demo, not clinical software. The intake examples work with the built-in safety rules and no AI provider.

1. **Sign in and open Overview.** Choose the demo receptionist and review today's appointment, queue and task counts.
2. **AI intake.** Open **AI intake**. Run the routine example, then the emergency example, and note the advisory result, the urgency and the source badge. Use the built-in text so no patient details are entered.
3. **Register and book.** Open **Search** on the front desk, register an unused four-digit code, find the patient and book a slot.
4. **Queue check-in and handoff.** In **Queue**, check the patient in, then hand off the visit.
5. **Doctor view.** Sign out and choose the demo doctor. **Doctor view** lists today's handed-off visits.
6. **Signed visit note.** Open the visit note for a handed-off visit, write a short note and sign it. A signed note cannot be edited, and reception cannot read it.
7. **Catalogue check, then import.** Choose the demo stores manager and open **Inventory**. Load the example, choose **Check file** (nothing is written), then **Import accepted rows**. Rejected rows stay out and show their reason.
8. **Backup and restore check.** With PostgreSQL 18 client tools installed, run `scripts/backup.sh`, then `scripts/restore-check.sh`, both with `DATABASE_URL` set. The check restores the dump into a scratch database, compares row counts and links, and drops the scratch database. Attachments are not covered yet.

### Overview, AI intake, language menu and AWS

**Overview.** The first tab for every role. Reception sees today's appointment count, who is waiting at the desk, the outpatient queue, open tasks and cancellation reviews, a status bar for today, an hourly chart, "Needs attention" (overdue tasks and reviews) and the next visits needing action. A figure that fails to load shows an en dash and a message, so the rest of the page stays usable. The **AI daily briefing** turns today's counts into a short "what needs attention" note. It sends counts only (never names, phone numbers or patient IDs), caches the answer for five minutes and falls back to rules without a provider.

**AI intake.** Open the **AI intake** tab, type the reason for a visit and choose **Suggest**. The result shows a service, an urgency (routine, expedited or emergency), any warning signs, a handoff note and questions to ask, with a badge naming the source: `AI · <model>` or "Safety rules only". Deterministic red-flag rules always run, and a model can never lower their urgency. Only the typed reason leaves the server, and it is not logged. The result is advice: it never edits a record. While a suggestion is pending, the page shows a loading line.

**Language menu.** The menu at the top switches between English and বাংলা. The default follows the browser language, and a choice from the menu overrides it and is remembered. Translations live in `web/app/i18n.tsx`; new strings go through `t()`, and a missing Bengali entry falls back to English. Bengali clinical wording still needs review by a native speaker.

**AWS.** The demo is designed to run on one EC2 instance with Docker Compose and Caddy (`deploy/aws/`). The AI provider is chosen by environment: `FRONT_DESK_BEDROCK_MODEL` for Amazon Bedrock (model ID supplied by the owner), else `ANTHROPIC_API_KEY`, else rules only. `FRONT_DESK_AI_PER_MINUTE` sets the request budget. **Not yet verified on AWS:** a live `/healthz` and a Bedrock-backed suggestion have not been observed on a deployed host. Steps and open checks are in [docs/AWS_DEPLOYMENT.md](docs/AWS_DEPLOYMENT.md).

## Architecture

- **Browser.** Next.js and TypeScript produce a static frontend with native form controls, visible labels and keyboard focus.
- **Application.** A Go service serves the frontend and implements registration, booking and status changes.
- **Data.** PostgreSQL is the authoritative store for patients, appointments and status events. State changes and their events are written in one transaction, and capacity, overlap and ownership are enforced in the database.
- **AI providers.** Intake runs on deterministic rules alone, or adds an optional Amazon Bedrock or Anthropic API suggestion. Only the typed reason text leaves the server, and the output is advisory.
- **Packaging.** Docker Compose provides a loopback-only setup. Windows and shared mobile clients remain planned.

See the [architecture notes](docs/ARCHITECTURE.md) for the wider design, and the [reception API](docs/RECEPTION_API.md) for requests, conflicts, retry keys and event history.

## Project status

Vaidyantra is an outpatient reception and appointment management system in active development, not yet a complete hospital management system. The latest merged batch is PR #158 (merge `ff8f315`, 13 December 2026). Its code was verified with `scripts/check.sh` on a fresh PostgreSQL 18 database and hosted CI passed on the PR head `822d3a5`. Details and limits are in [docs/SUBMISSION_EVIDENCE.md](docs/SUBMISSION_EVIDENCE.md). It is not a running public service, and the history was later rewritten, so CI for the current `main` commit should be checked on its own SHA.

### Built and complete (for the synthetic demo)

- Patient registration with near-match review, booking with capacity and conflict checks, queue check-in and handoff, reschedule and cancellation. Browser-tested.
- Staff workspace for demo roles: Overview, AI intake (rule-backed, with an optional model), queue, follow-up, tasks, cancellation reviews, provider absences, and inventory receipts and transfers.
- Doctor view for handed-off visits, and one signed, immutable visit note per visit. The doctor role only; reception gets 403.
- Catalogue import (`catalogue-csv-v1`): check first, reject bad rows with a reason, keep an immutable batch history.
- Backup and restore check: `scripts/backup.sh` and `scripts/restore-check.sh`, run once against a scratch database with the timings in [docs/RESTORE_EVIDENCE.md](docs/RESTORE_EVIDENCE.md).

Not complete: real staff sign-in, a live AWS deployment, a live Bedrock call, clinical validation, native Bengali review, attachment backup, and any recovery-time target.

| Area | Status | What remains |
| --- | --- | --- |
| Registration, booking, check-in and handoff | Working | Validation with a facility; real identity and production safeguards. |
| Staff workspace, overview, follow-up, tasks and inventory | Implemented for demo roles and one facility | Broader workflows, real staff identity and complete inventory processes. |
| Doctor visit note | One signed, immutable note per handed-off visit; doctor role only, refused to reception (403) | No orders, diagnoses, prescriptions, doctor assignment or note search; not clinically validated. |
| Catalogue import (`catalogue-csv-v1`) | Check first, row-level rejection, immutable batch history with the file's SHA-256 | Only one CSV profile; no HL7 or FHIR; synthetic catalogue only. |
| Backup and restore check | `scripts/backup.sh` and `scripts/restore-check.sh`; measured on a scratch PostgreSQL 18 (see [submission evidence](docs/SUBMISSION_EVIDENCE.md)) | Database only: attachments are not covered (no attachment store). No scheduled backups, off-site copy or recovery-time target. |
| Printable queue ticket | Chromium print layout verified | A physical printer has not been tested. |
| AI intake | Rule-backed advice works without a model; provider integrations are implemented | Live Bedrock use is unverified; clinical and Bengali wording review is needed. It does not diagnose or change records. |
| English and Bengali | Core reception, Overview and intake screens | Some staff screens and server messages remain English; native-speaker review is pending. |
| Hosting | Local and Docker setups documented; AWS configuration written | No live AWS deployment has been verified, and deployment is currently paused. |
| Security and readiness | Demo sessions and server-side permission checks | Real identity provider, privacy and operational review, backups and pilot validation. |

Billing, clinical orders, diagnoses, prescriptions, a patient portal, live notifications and multi-facility operation are not implemented. Cancellation review can record an internal notification intent but sends nothing; message drafts and contact attempts do not imply delivery. The [backlog](BACKLOG.md) tracks remaining work and the [roadmap](ROADMAP.md) covers broader hospital features. There is no reliable completion percentage or date, because several items depend on owner decisions or real-world validation.

## Testing

Point `DATABASE_URL` at a fresh, disposable database before each run, then from the repository root:

```bash
npm ci --prefix web
(cd web && npx playwright install chromium)
bash scripts/check.sh
```

The script runs Go vet, unit tests with the race detector, the frontend build and type check, and Chromium end-to-end checks against PostgreSQL. Coverage includes registration through handoff, persistence after reload, simultaneous bookings, cancellation, patient conflicts across services, concurrent retries, history integrity, recovery after a deliberately lost response, queue errors, and reflow at 375, 768 and 1440 pixels. [GitHub Actions](https://github.com/Raktim94/Vaidyantra/actions/workflows/check.yml) runs the same checks, and [VERIFICATION.md](VERIFICATION.md) records results and limits.

Backup and restore are checked separately. `scripts/backup.sh` writes a custom-format dump with a SHA-256 file to `BACKUP_DIR` (default `backups/`, git-ignored). `scripts/restore-check.sh` restores the newest dump into a scratch database on the same server, compares row counts with the counts recorded at backup, checks links between appointments, visit notes, catalogue rows and staff audit rows, then drops the scratch database. It needs `pg_dump`, `pg_restore` and `psql` (set `PG_BIN` if they are not on `PATH`). Measured timings and limits are in [docs/RESTORE_EVIDENCE.md](docs/RESTORE_EVIDENCE.md).

## Documentation

- [Tutorial](TUTORIAL.md): step-by-step reception and staff workflows with screenshots.
- [Project brief](requirements/PROJECT_REQUIREMENTS.md): the current release and its acceptance boundaries.
- [Product requirements](docs/PRD.md), the [requirements register](docs/hospital/REQUIREMENTS.md) and [workflow specifications](docs/hospital/WORKFLOWS.md): the wider platform and proposed behavior.
- [Research library](docs/research/README.md): published-source findings and product hypotheses, pending facility validation.
- [Reception API](docs/RECEPTION_API.md), [reliability decisions](docs/decisions/RECEPTION_RELIABILITY.md) and the [focused security review](docs/decisions/RECEPTION_SECURITY.md).
- [AWS deployment notes](docs/AWS_DEPLOYMENT.md), [operational AI and OCR](docs/hospital/AI_SPEC.md) and [MCP](docs/hospital/MCP_SPEC.md): optional proposals with their access and approval boundaries.

## Repository layout

- [`web/`](web/): reception and staff workspace, browser recovery and Chromium workflow tests.
- [`api/`](api/): Go HTTP service, PostgreSQL schema, booking and event transactions.
- [`scripts/`](scripts/): the shared verification entry point.
- [`deploy/`](deploy/), [`casaos/`](casaos/), [`Dockerfile`](Dockerfile) and [`compose.yaml`](compose.yaml): packaging and hosting files.
- [`requirements/`](requirements/) and [`docs/`](docs/README.md): release brief, proposals, research and decisions.
- [`.github/`](.github/): CI and contribution templates.

## Contributing

Read [Contributing](CONTRIBUTING.md) for the workflow and verification steps, [Security](SECURITY.md) for the data boundary and how to report an issue, and the [roadmap](ROADMAP.md) for what comes next. Attach check results to pull requests.
