<div align="center">

<img src="docs/assets/hero-animated.svg" alt="Vaidyantra: hospital operations, starting at reception. Find a patient, book a time, manage arrivals." width="100%">

# Vaidyantra — Open-Source Hospital Management Software

**Hospital management software · Outpatient reception first**

[![Reception CI](https://github.com/Raktim94/Vaidyantra/actions/workflows/check.yml/badge.svg?branch=main)](https://github.com/Raktim94/Vaidyantra/actions/workflows/check.yml)
[![Status: synthetic demo](https://img.shields.io/badge/status-synthetic_demo-6d4aff)](requirements/PROJECT_REQUIREMENTS.md)
[![Next.js + TypeScript](https://img.shields.io/badge/web-Next.js_+_TypeScript-3178c6)](web/package.json)
[![Go](https://img.shields.io/badge/API-Go-00add8)](api/go.mod)
[![PostgreSQL](https://img.shields.io/badge/data-PostgreSQL-4169e1)](api/schema.sql)

[Run the demo](#run-the-hospital-reception-demo) · [Screenshots](#screenshots) · [Tutorial](TUTORIAL.md) · [Documentation](docs/README.md) · [Roadmap](ROADMAP.md) · [Contribute](CONTRIBUTING.md) · [Security](SECURITY.md)

</div>

Vaidyantra is an open-source hospital management software project focused first on outpatient reception. Its synthetic demo supports patient registration, appointment scheduling, check-in and queue handoff. A Go API, PostgreSQL and a Next.js frontend provide the foundation for broader hospital workflows.

> **Status: working synthetic demo; not clinical software.** The demo supports one facility and synthetic records only. Optional staff mode includes synthetic browser sign-in and server-side session permissions; it does not verify real identities. No live deployment or real patient use has been verified. Facility validation, security and operational review are required before a pilot.

## Project status and remaining work

Vaidyantra is an outpatient reception and appointment management prototype, not a complete hospital management system. The latest verified main release as of 13 December 2026 is `b1b8f69`: its isolated LOQ run passed the Go/PostgreSQL and frontend checks and 41 browser scenarios; [main CI passed](https://github.com/Raktim94/Vaidyantra/actions/runs/49065130141). This records a tested source revision, not a currently running public service.

| Area | Status | What remains |
| --- | --- | --- |
| Patient registration, appointment booking, check-in and administrative handoff | Working in the synthetic demo | Validate workflows with a facility; real identity and production safeguards remain open. |
| Staff workspace, overview, follow-up, shared tasks and inventory | Implemented for synthetic roles and a single facility | Broader workflows, real staff identity and complete inventory processes remain open. |
| Printable queue ticket | Chromium print layout verified | Physical printer has not been tested. |
| AI intake | Rule-backed advisory suggestions work without a model; optional provider integrations are implemented | Live Bedrock use is unverified; clinical and Bengali wording review is needed. It does not diagnose or change records. |
| English and Bengali | Core reception, Overview and intake flows support both | Some staff screens and server messages remain in English; native-speaker review is pending. |
| Hosting | Local demo and AWS configuration are documented | No live AWS deployment or Bedrock-backed suggestion has been verified. Deployment is currently paused. |
| Security and hospital readiness | Synthetic sessions and server-side permission checks are implemented | Real identity provider, privacy and operational review, backups, pilot validation and other production controls remain open. |

The [backlog](BACKLOG.md) tracks the remaining submission work and visible polish; the [roadmap](ROADMAP.md) covers broader hospital features. There is no reliable percentage or completion date: several open items require owner decisions, real-world validation or work that has not yet been estimated. Billing, clinical consultation, patient portal, live notifications and multi-facility operation are not implemented as production capabilities.

## Features in the synthetic demo

- **Outpatient reception:** register and find synthetic patients, book appointments, check in, hand off and review visit history.
- **Staff dashboard and workflows:** role-aware overview, queue, follow-up, shared tasks, cancellation reviews and inventory workflows.
- **Printable queue ticket:** prints a selected admitted visit's ticket, service and facility date without patient details.
- **AI intake assistant:** suggests service, urgency, warning signs and a handoff note from a typed reason. Deterministic safety rules always run and answer alone if no provider is configured. The result is advisory.
- **English and Bengali:** supported core screens follow browser language or the saved language choice; coverage remains incomplete.

## Screenshots

The screenshots below show the earlier English front desk captured in Chromium on LOQ on 10 December 2026. Overview and AI intake captures are not shown here. The handoff shown records reception progress, not a clinical consultation.

![Desktop outpatient reception with patient lookup, appointment booking and a synthetic handoff](docs/assets/reception-desktop.png)

<details>
<summary>Tablet and mobile reception views</summary>

![Tablet outpatient reception workspace](docs/assets/reception-tablet.png)

<img src="docs/assets/reception-mobile.png" alt="Mobile outpatient reception with a synthetic appointment queue" width="300">

</details>

<details>
<summary>Dark theme and booking recovery</summary>

![Dark theme outpatient reception workspace](docs/assets/reception-dark.png)

<img src="docs/assets/reception-recovery-mobile.png" alt="Mobile reception showing an explicit retry for a saved synthetic booking request" width="300">

</details>

## What works today

1. **Find or register a demo patient.** Search by name or four-digit chart code. Signed-in reception staff can also search by current phone number. Use a new code to create a synthetic patient.
2. **Book an appointment.** Choose general outpatient or follow-up service and a slot (30 minutes by default). The demo uses one facility in Asia/Kolkata. The default schedule allows one place per service. PostgreSQL checks patient overlap and [configured service, provider, location and resource limits](docs/RECEPTION_API.md#assigning-capacity-to-a-schedule) throughout each visit.
3. **See availability before booking.** Available times respect both the service capacity and the selected patient’s bookings across services. The database confirms the final result. API clients can also [hold a slot for two minutes](docs/RECEPTION_API.md#optional-two-minute-holds) before confirming. The browser books immediately. Keyed retries recover the same appointment after a lost response, including after later cancellation. Unresolved requests survive page closure in the same browser and origin, with an explicit retry when reception returns.
4. **Review appointment history.** Expand a queue item to see its persisted status events and their recorded times in IST.
5. **Manage arrivals.** Open the queue for a date, check a patient in, hand off a checked-in appointment, or cancel a scheduled appointment to release its slot. Changes are persisted and recorded as appointment events.

The reception workspace follows a shared semantic token palette with light/dark themes, visible recovery states, status filtering, and a mobile layout. Queue totals describe the selected facility date; unavailable data is shown as unknown.

Browser recovery stores only the synthetic patient ID, service, local time, request key and demo database ID. Keep this site’s browser data until requests are resolved. Storage denial blocks new bookings; clearing browser data or changing browser/origin removes this recovery path. A replaced demo database rejects old intents before booking. Queue actions and history also carry the displayed row’s database identity, so a stale row cannot target a reused appointment ID.

### Staff workflows in the synthetic API

The staff-mode API and workspace include authorized rescheduling, affected-appointment and follow-up lists, delay and notice-attempt records, outpatient queue policy, and cancellation reviews with ownership, offers, response targets and escalation work. Some administrative functions require a staff session provisioned for integration testing; browser sign-in is available only through the synthetic demo option below; production sign-in remains pending. See the [reception API](docs/RECEPTION_API.md) and [staff session decision](docs/decisions/STAFF_SESSION_FOUNDATION.md).

Cancellation review creates an internal notification intent when escalation is configured. It does not send a message: delivery processing, a provider and failure-review handling remain open. Message drafts and recorded contact attempts likewise do not imply delivery. Clinical, pharmacy, finance, patient portal and native client capabilities remain proposals in the design documents.

### Who is this for?

Developers and contributors can explore an outpatient reception and appointment management prototype, review the Go and PostgreSQL workflows, or help advance the [open roadmap](ROADMAP.md). It is not ready for real patient information or hospital deployment.

## Docker and CasaOS packages

A local [Docker Compose configuration](compose.yaml) built and passed basic service checks on an amd64 Docker host; the [CasaOS/ZimaOS manifest](casaos/README.md) is a draft awaiting CasaOS device testing. The published image is [`ghcr.io/raktim94/vaidyantra:0.1.0`](https://github.com/Raktim94/Vaidyantra/pkgs/container/vaidyantra); its amd64 image was pulled and health-checked on the test host, and its registry manifest includes arm64. No app-store listing is claimed. Both use a separate PostgreSQL database and synthetic staff sign-in; they are not suitable for real patient data.

For a local Docker trial, copy `.env.example` to `.env`, replace the password with a unique alphanumeric value, then run `docker compose up --build`. Open `http://127.0.0.1:18080` on the Docker host. Data persists in a Docker volume. This configuration binds to loopback and does not provide access from other machines.

## Run the hospital reception demo

Prerequisites are Node.js 26, Go 1.26.8 or later, and PostgreSQL 18. Provision an empty PostgreSQL database dedicated to demo data and supply its connection string.

From a fresh checkout:

```bash
npm ci --prefix web
npm run build --prefix web
cd api
export DATABASE_URL='postgres://USER:PASSWORD@127.0.0.1:5432/vaidyantra_demo'
FRONT_DESK_DEMO=1 FRONT_DESK_WEB_DIR=../web/out go run .
```

Open [localhost:8080](http://127.0.0.1:8080). Register code `0042`, choose the date, and book a slot. Use the queue to check the patient in and hand off the appointment.

### Try the staff workspace

Start the same server with staff sessions and the synthetic sign-in:

```bash
FRONT_DESK_DEMO=1 FRONT_DESK_ACCESS_MODE=staff FRONT_DESK_DEMO_STAFF_LOGIN=1 FRONT_DESK_WEB_DIR=../web/out go run .
```

Open [localhost:8080/staff](http://127.0.0.1:8080/staff/) and choose a synthetic account. The workspace is split into sections shown as tabs for the signed-in role (Overview, AI intake, queue, follow-up, patients, tasks, cancellation reviews, inventory, or policy and absences); arrow keys switch tabs and the address (`/staff/#patients`) links to one. A scheduling administrator publishes queue policy, message templates and clinician absences, and can withdraw a mistaken absence or record the clinician's early return (the declaration stays on record). A receptionist manages the queue, delays, contact attempts, affected visits, rescheduling and message drafts (including one-click absence notice drafts for every affected visit; nothing is sent). Receptionists and identity stewards also use the patient identity screen to register patients (a possible existing chart stops registration and lists candidates to open and compare; the person then confirms a different patient or leaves) and for birth-date corrections, phone numbers (add, remove or replace; retired numbers stay on record and stop matching lookups) and caregiver access: a receptionist can grant, suspend or revoke access, while only a steward can reinstate it or link a temporary chart to a permanent one. The shared tasks screen creates tasks, offers them to a colleague chosen by name from the staff directory (ownership moves only when they accept), escalates overdue work and shows notification intents; nothing is sent. Synthetic sign-in does not verify identity. It is available only when the demo sign-in flag is enabled. Use the loopback setup above for local demos. See [AWS deployment](docs/AWS_DEPLOYMENT.md) for the optional synthetic public demo. OIDC remains open (#3).

For staff API integration tests, `FRONT_DESK_ACCESS_MODE=staff` enables session
and permission checks on the loopback server. See
the [staff session decision](docs/decisions/STAFF_SESSION_FOUNDATION.md).

### Three-minute demo walkthrough

Use a fresh synthetic database and the staff-mode server above. Pick a future slot before the walkthrough. The intake examples also work with the local safety rules and no AI provider configured.

1. **Sign in and open Overview.** Choose **Demo receptionist** and show today’s appointment, queue and task counts.
2. **Try AI intake.** Use the built-in routine example, then the emergency example. Point out the advisory result and the provider badge. Use the built-in text so the demonstration contains no patient details.
3. **Find or register and book.** Use **Search** in the sidebar to open the front desk. Register an unused four-digit demo code, select the patient and book an available slot. The booking confirmation also opens a reschedule action.
4. **Check in and hand off.** In **Today**, use **Check in**, point out the waiting time, then use **Hand off**.
5. **Switch to Bengali.** Choose **বাংলা** from the language menu and show the translated queue and appointment history. Open the staff workspace again to show Bengali Overview and intake.

## How it fits together

- **Browser:** Next.js and TypeScript build a static frontend. Forms use native controls, visible labels, and keyboard focus based on [web.dev guidance](https://web.dev/learn/html/forms).
- **Application:** The Go service serves the frontend and handles registration, bookings, and status changes.
- **Data:** PostgreSQL stores patients, appointments, and status events. State changes and their events are written atomically.
- **Packaging and planned clients:** Docker Compose is available for a loopback-only synthetic demo; Windows and shared mobile clients remain planned. The architecture also describes managed hosting and narrowly scoped Rust workloads.

## Product design and research

- [Project brief](requirements/PROJECT_REQUIREMENTS.md) explains the current release and its acceptance boundaries.
- [Product requirements document](docs/PRD.md) covers the wider platform. The [requirements register](docs/hospital/REQUIREMENTS.md) and [workflow specifications](docs/hospital/WORKFLOWS.md) document proposed behavior, exceptions, and acceptance criteria.
- [Research library](docs/research/README.md) includes the report, source register, 120 candidate problems, workflow discovery, and the validation plan. These are published-source findings and product hypotheses pending facility validation.
- [Deployment architecture](docs/ARCHITECTURE.md) describes the Compose and managed cloud proposals, identity, background jobs, and recovery.
- [Operational AI and OCR](docs/hospital/AI_SPEC.md) and [MCP](docs/hospital/MCP_SPEC.md) describe optional proposals and their access and approval boundaries.

## Tests and CI

Set `DATABASE_URL` to a fresh disposable database before each run. From the repository root:

```bash
npm ci --prefix web
(cd web && npx playwright install chromium)
bash scripts/check.sh
```

The browser suite also checks patient conflicts across services, concurrent retries, history integrity, recovery after a deliberately lost response, queue errors, and reflow at 375/768/1440 pixels.

The script runs Go vet, unit tests with the race detector, the frontend build and type check, and Chromium end-to-end checks against PostgreSQL. The tests cover registration through handoff, persistence after reload, simultaneous bookings, and cancellation. [GitHub Actions](https://github.com/Raktim94/Vaidyantra/actions/workflows/check.yml) runs the same checks. See [verification notes](VERIFICATION.md) for recorded LOQ results.

## Reception API and design decisions

- [API contract](docs/RECEPTION_API.md) documents availability, booking retry keys and event history.
- [Reliability and code structure](docs/decisions/RECEPTION_RELIABILITY.md) records the design brief, refactor inventory and scoped issue progress.
- [Focused security review](docs/decisions/RECEPTION_SECURITY.md) records source-visible controls and review limits.

## Repository guide

- [`web/`](web/) — reception workspace, browser recovery and Chromium workflow tests.
- [`api/`](api/) — Go HTTP service, PostgreSQL schema, booking and event transactions.
- [`scripts/`](scripts/) — shared verification entry point.
- [`requirements/`](requirements/) — current release brief.
- [`docs/`](docs/README.md) — product proposals, research, API contract and decisions.
- [`.github/`](.github/) — CI and contribution templates.

Start with [Contributing](CONTRIBUTING.md) for workflow and verification, [Security](SECURITY.md) for the demo boundary and reporting, and the [roadmap](ROADMAP.md) for what remains. Keep sample records synthetic and attach check results to pull requests.
