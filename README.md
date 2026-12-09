<div align="center">

<img src="docs/assets/overview.svg" alt="Vaidyantra: hospital operations, starting at reception. Find a patient, book a time, manage arrivals." width="100%">

# Vaidyantra

**Hospital management software · Outpatient reception first**

[![Reception CI](https://github.com/Raktim94/Vaidyantra/actions/workflows/check.yml/badge.svg?branch=main)](https://github.com/Raktim94/Vaidyantra/actions/workflows/check.yml)
[![Status: synthetic demo](https://img.shields.io/badge/status-synthetic_demo-6d4aff)](requirements/PROJECT_REQUIREMENTS.md)
[![Next.js + TypeScript](https://img.shields.io/badge/web-Next.js_+_TypeScript-3178c6)](web/package.json)
[![Go](https://img.shields.io/badge/API-Go-00add8)](api/go.mod)
[![PostgreSQL](https://img.shields.io/badge/data-PostgreSQL-4169e1)](api/schema.sql)

[Run the demo](#run-the-demo) · [Screenshots](#screenshots) · [Documentation](docs/README.md) · [Roadmap](ROADMAP.md) · [Contribute](CONTRIBUTING.md) · [Security](SECURITY.md)

</div>

Vaidyantra is hospital management software that starts at outpatient reception. The first working release gives reception staff a way to find a patient, book an appointment, and track the visit from arrival to handoff.

> **Current release:** a loopback demo using synthetic records, one facility and no staff sign-in. Use it to explore reception workflows. Staff identity, authorization and facility policy are prerequisites for a hospital pilot. See the [roadmap](ROADMAP.md).

## Screenshots

Actual Chromium captures from isolated LOQ checks on 8 December 2026, using synthetic data. The desktop view shows reception handoff; the mobile view shows explicit recovery after an interrupted booking. These are interface examples, not evidence of a clinical consultation.

![Desktop reception workspace with patient lookup, booking controls and a handed-off synthetic appointment](docs/assets/reception-desktop.png)

<details>
<summary>Mobile booking recovery at 375px</summary>

<img src="docs/assets/reception-recovery-mobile.png" alt="Mobile front desk with a saved synthetic booking request and explicit Retry original booking button" width="300">

</details>

## What works today

1. **Find or register a demo patient.** Search the register by four digit code or create a synthetic patient using a new code.
2. **Book an appointment.** Choose general outpatient or follow-up service and a slot (30 minutes by default). The demo uses one facility in Asia/Kolkata. The default schedule allows one place per service. PostgreSQL checks patient overlap and [configured service, provider, location and resource limits](docs/RECEPTION_API.md#assigning-capacity-to-a-schedule) throughout each visit.
3. **See availability before booking.** Available times respect both the service capacity and the selected patient’s bookings across services. The database confirms the final result. API clients can also [hold a slot for two minutes](docs/RECEPTION_API.md#optional-two-minute-holds) before confirming. The browser books immediately. Keyed retries recover the same appointment after a lost response, including after later cancellation. Unresolved requests survive page closure in the same browser and origin, with an explicit retry when reception returns.
4. **Review appointment history.** Expand a queue item to see its persisted status events and their recorded times in IST.
5. **Manage arrivals.** Open the queue for a date, check a patient in, hand off a checked-in appointment, or cancel a scheduled appointment to release its slot. Changes are persisted and recorded as appointment events.

The reception workspace follows a shared semantic token palette with light/dark themes, visible recovery states, status filtering, and a mobile layout. Queue totals describe the selected facility date; unavailable data is shown as unknown.

Browser recovery stores only the synthetic patient ID, service, local time, request key and demo database ID. Keep this site’s browser data until requests are resolved. Storage denial blocks new bookings; clearing browser data or changing browser/origin removes this recovery path. A replaced demo database rejects old intents before booking. Queue actions and history also carry the displayed row’s database identity, so a stale row cannot target a reused appointment ID.

The current release is a loopback demo with synthetic data. A hospital pilot requires staff accounts and authorization, facility-specific workflows, and operational review. Clinical, pharmacy, finance, patient portal, and native client capabilities are covered in the design documents.

## Run the demo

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

For staff API integration tests, `FRONT_DESK_ACCESS_MODE=staff` enables session
and permission checks on the loopback server. Browser sign-in is pending. See
the [staff session decision](docs/decisions/STAFF_SESSION_FOUNDATION.md).

## How it fits together

- **Browser:** Next.js and TypeScript build a static frontend. Forms use native controls, visible labels, and keyboard focus based on [web.dev guidance](https://web.dev/learn/html/forms).
- **Application:** The Go service serves the frontend and handles registration, bookings, and status changes.
- **Data:** PostgreSQL stores patients, appointments, and status events. State changes and their events are written atomically.
- **Planned clients and deployment:** Docker Compose is the proposed first deployment target, followed by Windows and shared mobile clients. The architecture also describes managed hosting and narrowly scoped Rust workloads.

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
