<div align="center">

<img src="docs/assets/logo.png" alt="Vaidyantra logo" width="96">

<img src="docs/assets/hero-animated.svg" alt="Vaidyantra: hospital operations, starting at reception. Find a patient, book a time, manage arrivals." width="100%">

# Vaidyantra — Open-Source Hospital Management Software

**Open-source hospital management software, starting with outpatient reception.**

Designed, built and maintained by **[Raktim Ranjit](https://raktimranjit.com/)**

Register patients, book appointments, manage arrivals and hand patients off, with capacity and status rules enforced by the server and the database.

[![Reception CI](https://github.com/Raktim94/Vaidyantra/actions/workflows/check.yml/badge.svg?branch=main)](https://github.com/Raktim94/Vaidyantra/actions/workflows/check.yml)
[![License: AGPL v3](https://img.shields.io/badge/license-AGPL--3.0-blue.svg)](./LICENSE)
[![Status: pre-pilot](https://img.shields.io/badge/status-pre--pilot-6d4aff)](#project-status)
[![Next.js + TypeScript](https://img.shields.io/badge/web-Next.js_+_TypeScript-3178c6)](web/package.json)
[![Go](https://img.shields.io/badge/API-Go-00add8)](api/go.mod)
[![PostgreSQL](https://img.shields.io/badge/data-PostgreSQL-4169e1)](api/schema.sql)

[Get it on Microsoft Store](https://apps.microsoft.com/detail/9p6stth53zt8?hl=en-US&gl=US) · [Quick start](#quick-start) · [Screenshots](#screenshots) · [Features](#features) · [Architecture](#architecture) · [Tutorial](TUTORIAL.md) · [Documentation](docs/README.md) · [Roadmap](ROADMAP.md) · [Website](https://vaidyantra.raktimranjit.in) ([source](website/)) · [Contributing](CONTRIBUTING.md) · [Security](SECURITY.md)

</div>

<p align="center">
  <a href="https://vaidyantra-demo.nodedrdev.com/staff/"><img src="https://img.shields.io/badge/Try%20the-live%20demo-0f766e?style=for-the-badge" alt="Open the Vaidyantra live demo"></a>
  <a href="https://vaidyantra.raktimranjit.in/"><img src="https://img.shields.io/badge/Visit-vaidyantra.raktimranjit.in-6d4aff?style=for-the-badge" alt="Visit the Vaidyantra website"></a>
</p>

**Live demo:** <https://vaidyantra-demo.nodedrdev.com/staff/> opens straight into the staff workspace with synthetic data and no password. It is reset every three hours, so please do not enter real information.

## Install in one command

<p align="center">
  <img src="docs/assets/install-animated.svg" alt="Terminal animation: run the one-line installer, open the address, paste the setup token" width="100%">
</p>

```bash
curl -fsSL https://raw.githubusercontent.com/Raktim94/Vaidyantra/main/install.sh | bash
```

Needs Docker with Compose. It starts the app and PostgreSQL, waits until they are healthy and prints the address and a one-time setup token. Open the address, paste the token and create your administrator; then add staff from the **Team** tab. More options (Docker by hand, from source) are under [Quick start](#quick-start).

## Overview

Small outpatient reception teams juggle patient lookup, appointment slots, walk-ins, delays and hand-offs, often across paper, phone calls and disconnected tools. Vaidyantra brings that front-desk workflow into one system that protects against the failures that matter most at a desk: double bookings, stale screens, lost responses and unclear ownership.

It is built on a Go API, PostgreSQL and a Next.js frontend, and is designed to grow into wider hospital workflows once the reception foundation is validated with a real facility.

> **Project status: pre-pilot, not clinical software.** Vaidyantra currently runs one facility, with first-run setup and per-person password accounts. It has not been deployed for, or validated with, real patients. Facility validation, security and operational review are required before any pilot. See [Project status](#project-status).

## Features

- **Patient registration and lookup.** Search by name or four-digit chart code, or by current phone number for signed-in staff. A possible existing chart stops duplicate registration and lists candidates to compare.
- **Appointment booking.** Choose a service and a slot (30 minutes by default). Availability reflects service capacity and the selected patient's bookings across services, and PostgreSQL makes the final decision on overlap and capacity.
- **Arrivals and handoff.** Open the queue for a date, check a patient in, hand off a checked-in appointment, or cancel a scheduled one to release its slot. Every change is persisted with an event history in IST.
- **Safe retries.** Booking retries recover the same appointment after a lost response. Unresolved requests survive closing the page in the same browser and origin, with an explicit retry when reception returns.
- **Staff workspace.** Role-aware Overview, queue admission with policy, delays, rescheduling, affected-visit follow-up, message drafts, shared tasks, cancellation reviews, patient identity corrections and inventory workflows. A **doctor** account sees today's handed-off patients, who is waiting at the desk and who has not arrived, and can sign one **visit note** for each handed-off visit.
- **Signed visit note.** A doctor writes a note for a handed-off visit and signs it. The server allows one signed note per visit, records who signed it in the audit log, and PostgreSQL refuses any later edit or delete. Reception cannot read notes. The note contains free-text complaint, findings, diagnosis and plan; it is not a clinically validated record.
- **Catalogue import (fetch and check).** Stores staff paste a CSV (profile `catalogue-csv-v1`, header `name,form,strength,base_unit`). The server checks every row first: unknown units, duplicates in the file and items already in the catalogue are rejected with a reason. Importing writes only the accepted rows, as one versioned batch with the file's SHA-256 and row-level history. Batches cannot be edited.
- **Patient accounts and appointment requests.** Off until an administrator publishes the public profile. Patients create an account at `/account/`, add family members and ask for a visit; reception sees the request in the Online requests tab and replies with a confirmed time or a reason. A request is not an appointment: the visit is still booked in the Queue tab, so capacity rules apply. Patients see only their own data, and no clinical records are involved. Not tested: email or SMS delivery, password reset, and any provider other than this installation.
- **Waitlist (issue #39, first slice).** Reception queues a patient for a full day and service (Waitlist tab). When a place is released, "Invite next person" offers one exact time to the next person in arrival order, with an answer-by time (5–240 minutes, never later than the visit). An invitation holds nothing: accepting books through the same database capacity check as any booking, so an ordinary booking and an acceptance racing for the last place give one confirmation, and an expired, declined or already-used invitation cannot take a place. Declined, expired, withdrawn and "patient told" outcomes are kept in an append-only history. Not built: automatic messaging (reception tells the patient and records it), automatic offers when a visit is cancelled, and patient self-service acceptance. Verified by a Go race test and a browser flow on a fresh database.
- **Wristbands (issue #31, first slice).** Reception issues one band per visit (Wristbands tab). A band holds only a random 32-character code, never a name or an ID number, and it cannot sign anyone in. A lost, damaged, misprinted or wrong-patient band is replaced by a *new* instance and the old one is flagged invalid in the same step; a cancelled or missed visit invalidates its band. Checking a band (scan, or a manual fallback with a recorded reason when the scanner is down) always needs two identifiers read from the patient or chart (name, date of birth, chart code): the barcode alone is refused, and any conflicting identifier fails the check even on a valid band, including two patients with the same name. Every attempt, successful or not, is kept in an append-only history. Not done: a qualified printer, scanner or camera (the label is returned as data and printed from the browser), checks inside nursing and pharmacy workflows, and inpatient encounters; this covers outpatient visits only.
- **Admission, beds and transfers (issue #41, in progress).** A bed manager or administrator defines wards and staffed beds, records an admission and reserves a compatible bed. An inpatient nurse reviews the listed capabilities before reservation; the receiving ward accepts the planned handoff and confirms physical arrival separately. A ward nurse can record a separate responsibility acknowledgement for each arrival; this does not itself transfer a clinical record. For a transfer, the original bed remains the patient's recorded location until arrival in the accepted destination, then becomes a cleaning task. Changes to reviewed requirements release pending plans and require a new handoff; an occupied bed remains the recorded location. Discharge also creates a cleaning task, and a department-scoped housekeeping assignment or ward nurse can complete it before the bed becomes ready. The database protects the shared bed claims, and review history records the assignment and reason for changes. Existing admissions start without an inferred clinical review. This is synthetic role enforcement, not credential verification or clinical validation. Patient-sex and isolation-cohort policies and linkage to an inpatient clinical record remain open; conflicts are blocked rather than escalated. A manager routes an unplaced admission to an inpatient review department; reassignment invalidates the previous review. Legacy unassigned admissions require routing. The broader read scope and concurrent permission changes still need review.
- **Ward service requests (in progress).** A synthetic custody worklist tracks diet, linen and internal transport. Doctors and nurses can order diet; nurses stand in for ward/diet delivery and transport staff, and housekeeping stands in for laundry staff. These are role mappings, not dedicated dietitian, porter or laundry accounts. Service audit records are kept in a separate immutable service audit table. The worklist does not yet support diet order amendments, quantities or actual meal, laundry or transport integrations.
- **Printable queue ticket.** Prints the service and facility date for an admitted visit, without patient details.
- **AI intake assistant.** Suggests service, urgency, warning signs and a handoff note from a typed reason. The note can be copied or printed (no patient details). Deterministic safety rules always run and a model can never lower their urgency. It is advisory and never changes a record. Without a configured provider, the rules answer on their own.
- **English interface.** A Bengali dictionary is kept in the code but not offered; add `"bn"` to the `enabled` list in `web/app/i18n.tsx` to bring the language menu back.
- **Accessible, responsive interface.** Light and dark themes, visible recovery states and a layout checked at 375, 768 and 1440 pixels.

## Screenshots

<!-- BEGIN SYNTHETIC SCREENSHOT GALLERY -->
### Earlier candidate application gallery

Captured 2026-12-19 from an uncommitted candidate based on `890f26a` (diff SHA-256 `26a605df63433bbee90b0c2ea00b6b00d76010b1713e360c4dd21e35cbc11ce2`) on a disposable test installation with synthetic data. These images show an earlier prototype candidate and do not reflect subsequent changes.

<details><summary>Account</summary>

![Account screen in the Vaidyantra prototype](website/public/screenshots/account.png)

</details>

<details><summary>Admin beds</summary>

![Admin beds screen in the Vaidyantra prototype](website/public/screenshots/admin-beds.png)

</details>

<details><summary>Admin cancellation reviews</summary>

![Admin cancellation reviews screen in the Vaidyantra prototype](website/public/screenshots/admin-cancellation-reviews.png)

</details>

<details><summary>Admin departments</summary>

![Admin departments screen in the Vaidyantra prototype](website/public/screenshots/admin-departments.png)

</details>

<details><summary>Admin follow up</summary>

![Admin follow up screen in the Vaidyantra prototype](website/public/screenshots/admin-follow-up.png)

</details>

<details><summary>Admin inventory</summary>

![Admin inventory screen in the Vaidyantra prototype](website/public/screenshots/admin-inventory.png)

</details>

<details><summary>Admin online requests</summary>

![Admin online requests screen in the Vaidyantra prototype](website/public/screenshots/admin-online-requests.png)

</details>

<details><summary>Admin organization</summary>

![Admin organization screen in the Vaidyantra prototype](website/public/screenshots/admin-organization.png)

</details>

<details><summary>Admin overview</summary>

![Admin overview screen in the Vaidyantra prototype](website/public/screenshots/admin-overview.png)

</details>

<details><summary>Admin patients</summary>

![Admin patients screen in the Vaidyantra prototype](website/public/screenshots/admin-patients.png)

</details>

<details><summary>Admin policy and absences</summary>

![Admin policy and absences screen in the Vaidyantra prototype](website/public/screenshots/admin-policy-and-absences.png)

</details>

<details><summary>Admin queue</summary>

![Admin queue screen in the Vaidyantra prototype](website/public/screenshots/admin-queue.png)

</details>

<details><summary>Admin tasks</summary>

![Admin tasks screen in the Vaidyantra prototype](website/public/screenshots/admin-tasks.png)

</details>

<details><summary>Admin team</summary>

![Admin team screen in the Vaidyantra prototype](website/public/screenshots/admin-team.png)

</details>

<details><summary>Admin waitlist</summary>

![Admin waitlist screen in the Vaidyantra prototype](website/public/screenshots/admin-waitlist.png)

</details>

<details><summary>Admin wristbands</summary>

![Admin wristbands screen in the Vaidyantra prototype](website/public/screenshots/admin-wristbands.png)

</details>

<details><summary>Demo doctor doctor view</summary>

![Demo doctor doctor view screen in the Vaidyantra prototype](website/public/screenshots/demo-doctor-doctor-view.png)

</details>

<details><summary>Demo doctor overview</summary>

![Demo doctor overview screen in the Vaidyantra prototype](website/public/screenshots/demo-doctor-overview.png)

</details>

<details><summary>Demo identity steward ai intake</summary>

![Demo identity steward ai intake screen in the Vaidyantra prototype](website/public/screenshots/demo-identity-steward-ai-intake.png)

</details>

<details><summary>Demo identity steward cancellation reviews</summary>

![Demo identity steward cancellation reviews screen in the Vaidyantra prototype](website/public/screenshots/demo-identity-steward-cancellation-reviews.png)

</details>

<details><summary>Demo identity steward follow up</summary>

![Demo identity steward follow up screen in the Vaidyantra prototype](website/public/screenshots/demo-identity-steward-follow-up.png)

</details>

<details><summary>Demo identity steward overview</summary>

![Demo identity steward overview screen in the Vaidyantra prototype](website/public/screenshots/demo-identity-steward-overview.png)

</details>

<details><summary>Demo identity steward patients</summary>

![Demo identity steward patients screen in the Vaidyantra prototype](website/public/screenshots/demo-identity-steward-patients.png)

</details>

<details><summary>Demo identity steward queue</summary>

![Demo identity steward queue screen in the Vaidyantra prototype](website/public/screenshots/demo-identity-steward-queue.png)

</details>

<details><summary>Demo identity steward tasks</summary>

![Demo identity steward tasks screen in the Vaidyantra prototype](website/public/screenshots/demo-identity-steward-tasks.png)

</details>

<details><summary>Demo laboratory technician laboratory</summary>

![Demo laboratory technician laboratory screen in the Vaidyantra prototype](website/public/screenshots/demo-laboratory-technician-laboratory.png)

</details>

<details><summary>Demo nurse nursing worklist</summary>

![Demo nurse nursing worklist screen in the Vaidyantra prototype](website/public/screenshots/demo-nurse-nursing-worklist.png)

</details>

<details><summary>Demo pharmacist pharmacy</summary>

![Demo pharmacist pharmacy screen in the Vaidyantra prototype](website/public/screenshots/demo-pharmacist-pharmacy.png)

</details>

<details><summary>Demo reception viewer cancellation reviews</summary>

![Demo reception viewer cancellation reviews screen in the Vaidyantra prototype](website/public/screenshots/demo-reception-viewer-cancellation-reviews.png)

</details>

<details><summary>Demo reception viewer follow up</summary>

![Demo reception viewer follow up screen in the Vaidyantra prototype](website/public/screenshots/demo-reception-viewer-follow-up.png)

</details>

<details><summary>Demo reception viewer overview</summary>

![Demo reception viewer overview screen in the Vaidyantra prototype](website/public/screenshots/demo-reception-viewer-overview.png)

</details>

<details><summary>Demo reception viewer patients</summary>

![Demo reception viewer patients screen in the Vaidyantra prototype](website/public/screenshots/demo-reception-viewer-patients.png)

</details>

<details><summary>Demo reception viewer queue</summary>

![Demo reception viewer queue screen in the Vaidyantra prototype](website/public/screenshots/demo-reception-viewer-queue.png)

</details>

<details><summary>Demo receptionist ai intake</summary>

![Demo receptionist ai intake screen in the Vaidyantra prototype](website/public/screenshots/demo-receptionist-ai-intake.png)

</details>

<details><summary>Demo receptionist cancellation reviews</summary>

![Demo receptionist cancellation reviews screen in the Vaidyantra prototype](website/public/screenshots/demo-receptionist-cancellation-reviews.png)

</details>

<details><summary>Demo receptionist follow up</summary>

![Demo receptionist follow up screen in the Vaidyantra prototype](website/public/screenshots/demo-receptionist-follow-up.png)

</details>

<details><summary>Demo receptionist overview</summary>

![Demo receptionist overview screen in the Vaidyantra prototype](website/public/screenshots/demo-receptionist-overview.png)

</details>

<details><summary>Demo receptionist patients</summary>

![Demo receptionist patients screen in the Vaidyantra prototype](website/public/screenshots/demo-receptionist-patients.png)

</details>

<details><summary>Demo receptionist queue</summary>

![Demo receptionist queue screen in the Vaidyantra prototype](website/public/screenshots/demo-receptionist-queue.png)

</details>

<details><summary>Demo receptionist tasks</summary>

![Demo receptionist tasks screen in the Vaidyantra prototype](website/public/screenshots/demo-receptionist-tasks.png)

</details>

<details><summary>Demo scheduling administrator overview</summary>

![Demo scheduling administrator overview screen in the Vaidyantra prototype](website/public/screenshots/demo-scheduling-administrator-overview.png)

</details>

<details><summary>Demo scheduling administrator policy and absences</summary>

![Demo scheduling administrator policy and absences screen in the Vaidyantra prototype](website/public/screenshots/demo-scheduling-administrator-policy-and-absences.png)

</details>

<details><summary>Demo stores manager inventory</summary>

![Demo stores manager inventory screen in the Vaidyantra prototype](website/public/screenshots/demo-stores-manager-inventory.png)

</details>

<details><summary>Demo stores manager overview</summary>

![Demo stores manager overview screen in the Vaidyantra prototype](website/public/screenshots/demo-stores-manager-overview.png)

</details>

<details><summary>Demo stores viewer inventory</summary>

![Demo stores viewer inventory screen in the Vaidyantra prototype](website/public/screenshots/demo-stores-viewer-inventory.png)

</details>

<details><summary>Demo stores viewer overview</summary>

![Demo stores viewer overview screen in the Vaidyantra prototype](website/public/screenshots/demo-stores-viewer-overview.png)

</details>

<details><summary>Find</summary>

![Find screen in the Vaidyantra prototype](website/public/screenshots/find.png)

</details>

<details><summary>Front desk</summary>

![Front desk screen in the Vaidyantra prototype](website/public/screenshots/front-desk.png)

</details>

<details><summary>Staff sign in</summary>

![Staff sign in screen in the Vaidyantra prototype](website/public/screenshots/staff-sign-in.png)

</details>

<!-- END SYNTHETIC SCREENSHOT GALLERY -->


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

Reception and staff captures come from the project's Chromium browser tests; staff screens use mocked sessions and API responses, so they illustrate the interface and do not show live authentication or message delivery. The earlier gallery below does not include Overview, AI intake, or Bengali screens. Capture dates and provenance are in [docs/assets/README.md](docs/assets/README.md).

## Quick start

### Windows (Microsoft Store)

Vaidyantra is on the [Microsoft Store](https://apps.microsoft.com/detail/9p6stth53zt8?hl=en-US&gl=US). Install it from the Store page on Windows. The Store app has the same pre-pilot limits as the rest of this project: synthetic data only, not clinical software.

Vaidyantra installs as a real application: an empty database, a one-time setup token, your own administrator, then your own staff. Nothing is pre-filled, and there are no built-in accounts.

### One command (Docker)

```bash
curl -fsSL https://raw.githubusercontent.com/Raktim94/Vaidyantra/main/install.sh | bash
```

It needs Docker with Compose, creates a `vaidyantra` folder with a random database password, starts the app and PostgreSQL, waits until it is healthy and prints the address and the one-time setup token. Re-running it is safe. From a clone, `./install.sh` builds the image from source instead. This pulls the published multi-architecture image `ghcr.io/raktim94/vaidyantra:0.3.1`. The [One-command installer workflow](https://github.com/Raktim94/Vaidyantra/actions/workflows/installer.yml) runs it on a clean GitHub runner and checks that first-run setup is offered; it has not been run on other operating systems.

### Docker, by hand

```bash
git clone https://github.com/Raktim94/Vaidyantra.git
cd Vaidyantra
cp .env.example .env            # set DB_PASSWORD to a unique alphanumeric value
docker compose up -d --build
docker compose logs app | grep "FIRST-RUN SETUP"
```

1. Open `http://127.0.0.1:18080` (set `VAIDYANTRA_BIND=0.0.0.0` in `.env` to reach it from other computers on your network).
2. The setup wizard has six steps: welcome, **setup token** (from the log line above; also saved as `setup-token` in the data volume; checked by the server before you continue), **hospital** details (name, type, optional address, phone, email, registration number), the **administrator** account, **departments** (pick common ones, add your own, or skip) and a review with editable hospital, administrator and department sections. A progress indicator shows where you are. Nothing is saved until you confirm the review, and then setup closes for good. A refresh keeps the hospital and department entries (never the token or password).
3. Open **Organization** to edit the hospital details and add, rename or switch off departments. Open **Team** and add each colleague with a role, an optional department and a temporary password. They choose their own password at first sign-in. Profile, department and department-assignment changes are written to an audit table (`facility_audit`).

In **Team**, administrators can add up to 19 additional active role-and-department assignments per account and retire them. Staff switch between their own assignments; each session uses one assignment at a time. Existing sessions are bound to their original grant during upgrade. The primary assignment remains the sign-in default; administrator is available only as a primary role. Removing a selected assignment ends access through that session, and add/retire events are recorded. This is still a single synthetic facility, not a multi-facility or clinical-credentialing system.

The assignment migration changes the grant and session schema. Older application versions assume exactly one grant per person and facility: do not run an older version against a database containing additional assignments. A rollback requires a separately verified backup and matching application version; backup and restore have not yet been qualified for this release.

The operating time zone is still fixed (Asia/Kolkata): appointments, queues and stock dates use it, and the Organization tab shows it read-only. One installation is one facility; there is no hospital switcher and no multi-hospital isolation. Departments organise staff, and a booking can name one (optional **Department** field on the booking form). The administrator's **Departments** tab shows one day's figures per department: booked, checked in, waiting now, handed off, no-show and average check-in-to-handoff wait, with a date and department filter. Visits booked without a department appear as "No department". Appointment and outpatient queue views can be filtered by department or unassigned visits. These filters organize the worklist. Doctor appointment and outpatient worklists, visit notes and lab orders are limited to the doctor’s assigned department; an unassigned doctor sees unassigned visits. Laboratory technicians see orders routed to their own department, or unassigned orders when they have no department. Department-based access control for other roles and workflows remains incomplete. Laboratory staff have a worklist; pharmacy has a read-only catalogue. Prescribing, dispensing and billing screens are not yet available.

Data persists in Docker volumes. Staff sign in with a username and password (PBKDF2-SHA-256, 600,000 iterations); ten wrong attempts lock an account for 15 minutes; an administrator can reset a password, change a role or disable an account, which ends that person's sessions, and the last administrator cannot be removed. Over plain HTTP on a trusted network the session cookie is not marked Secure; put HTTPS in front of the app (for example Caddy, see [AWS deployment](docs/AWS_DEPLOYMENT.md)) before using it more widely.

Packaging status: the Compose file, Dockerfile and [CasaOS/ZimaOS manifest](casaos/README.md) changed for this flow and have **not** been run in Docker or CasaOS yet; the Go and browser tests below ran against a real PostgreSQL database.

### From source

Requires Node.js 26, Go 1.26.8 or later, and PostgreSQL 18 with an empty database.

```bash
npm ci --prefix web
npm run build --prefix web
cd api
export DATABASE_URL='postgres://USER:PASSWORD@127.0.0.1:5432/vaidyantra'
FRONT_DESK_WEB_DIR=../web/out go run .
```

The server prints `FIRST-RUN SETUP: ... setup token: ...`. Open <http://127.0.0.1:8080>, finish setup, and add staff. Set `FRONT_DESK_SETUP_TOKEN` (16+ characters) to choose the token yourself, and `FRONT_DESK_DATA_DIR` to also save it as a file.

### Evaluation demo (synthetic data)

To try the screens with fixed synthetic accounts instead, start the server in demo mode. This is the only mode with demo accounts and the "Demo Patient" charts; it does not verify identity and must never hold real patient data.

```bash
FRONT_DESK_DEMO=1 FRONT_DESK_ACCESS_MODE=staff FRONT_DESK_DEMO_STAFF_LOGIN=1 FRONT_DESK_WEB_DIR=../web/out go run .
```

### Staff workspace

After sign-in the workspace shows tabs for the signed-in role (Overview, AI intake, queue, follow-up, patients, tasks, cancellation reviews, doctor view, inventory, policy and absences, and Team for administrators). Arrow keys switch tabs, and an address such as `/staff/#patients` links straight to one.

| Role | What it covers |
| --- | --- |
| Administrator | Adds and removes staff, resets passwords, changes roles; also publishes policy and can do any reception or stores task. Cannot read or sign clinical notes. |
| Scheduling administrator | Publishes queue policy, message templates and clinician absences; withdraws a mistaken absence or records an early return (the declaration stays on record). |
| Receptionist | Manages the queue, delays, contact attempts, affected visits, rescheduling and message drafts, including absence-notice drafts for every affected visit. Nothing is sent. |
| Receptionist and identity steward | Register patients (the server assigns the chart number) and correct birth dates, phone numbers and caregiver access. Only a steward can reinstate access or link a temporary chart to a permanent one. |
| Receptionist and identity steward | Create shared tasks, offer them to a colleague by name (ownership moves only on acceptance), escalate overdue work and see notification intents. |
| Doctor | Sees today's handed-off patients and signs one visit note per handed-off visit. |
| Nurse | Views today's reception handoffs in the selected department. This is read-only progress, not individual patient assignment or a record of nursing care. |
| Stores manager / viewer | Manage or view the item catalogue, receipts, stock and transfers. |

See the [staff session decision](docs/decisions/STAFF_SESSION_FOUNDATION.md). Single sign-on (OIDC) is tracked in issue #3.

### Guided walkthrough

Use a fresh database and the [evaluation demo](#evaluation-demo-synthetic-data) server above. All data is synthetic, and this is a demo, not clinical software. The intake examples work with the built-in safety rules and no AI provider.

1. **Sign in and open Overview.** Choose the demo receptionist and review today's appointment, queue and task counts.
2. **AI intake.** Open **AI intake**. Run the routine example, then the emergency example, and note the advisory result, the urgency and the source badge. Use the built-in text so no patient details are entered.
3. **Register and book.** Open **Search** on the front desk, register an unused four-digit code, find the patient and book a slot.
4. **Queue check-in and handoff.** In **Queue**, check the patient in, then hand off the visit.
5. **Doctor view.** Sign out and choose the demo doctor. **Doctor view** lists today's handed-off visits.
6. **Signed visit note.** Open the visit note for a handed-off visit, enter the complaint, findings, diagnosis and plan, then sign the note. A signed note cannot be edited, and reception cannot read it.
7. **Catalogue check, then import.** Choose the demo stores manager and open **Inventory**. Load the example, choose **Check file** (nothing is written), then **Import accepted rows**. Rejected rows stay out and show their reason.
8. **Backup and restore check.** With PostgreSQL 18 client tools installed, run `scripts/backup.sh`, then `scripts/restore-check.sh`, both with `DATABASE_URL` set. The check restores the dump into a scratch database, compares row counts and links, and drops the scratch database. Attachments are not covered yet.

### Overview, AI intake, language menu and AWS

**Overview.** The first tab for every role. Reception sees today's appointment count, who is waiting at the desk, the outpatient queue, open tasks and cancellation reviews, a status bar for today, an hourly chart, "Needs attention" (overdue tasks and reviews) and the next visits needing action. A figure that fails to load shows an en dash and a message, so the rest of the page stays usable. The **AI daily briefing** turns today's counts into a short "what needs attention" note. It sends counts only (never names, phone numbers or patient IDs), caches the answer for five minutes and falls back to rules without a provider.

**AI intake.** Open the **AI intake** tab, type the reason for a visit and choose **Suggest**. The result shows a service, an urgency (routine, expedited or emergency), any warning signs, a handoff note and questions to ask, with a badge naming the source: `AI · <model>` or "Safety rules only". Deterministic red-flag rules always run, and a model can never lower their urgency. Only the typed reason leaves the server, and it is not logged. The result is advice: it never edits a record. While a suggestion is pending, the page shows a loading line.

**Language.** The app is offered in English only. Translations live in `web/app/i18n.tsx`; the `enabled` list there controls which languages users can choose.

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
- Doctor view for a selected facility date, with a patient-alias filter, handed-off visits and one signed, immutable visit note per visit. The doctor role only; reception gets 403.
- Catalogue import (`catalogue-csv-v1`): check first, reject bad rows with a reason, keep an immutable batch history.
- Backup and restore check: `scripts/backup.sh` and `scripts/restore-check.sh`, run once against a scratch database with the timings in [docs/RESTORE_EVIDENCE.md](docs/RESTORE_EVIDENCE.md).

Not complete: real staff sign-in, a live AWS deployment, a live Bedrock call, clinical validation, native Bengali review, attachment backup, and any recovery-time target.

| Area | Status | What remains |
| --- | --- | --- |
| Registration, booking, check-in and handoff | Working | Validation with a facility; real identity and production safeguards. |
| Staff workspace, overview, follow-up, tasks and inventory | Implemented for demo roles and one facility | Broader workflows, real staff identity and complete inventory processes. |
| Arrival history | Facility administrators can review recorded check-ins by event date and service for the last 14 completed facility days. | Missing dates are unknown; no forecast or data-coverage guarantee. |
| Bed planning | Manual, non-persistent general and isolation scenarios show a range of possible unmet demand. | Hypothetical assumptions only; no live bed records, validated forecast, or allocation. |
| Pharmacy | Pharmacists can search the stores-approved catalogue by name, form or strength. | Approval does not establish stock, clinical suitability or medication status; prescribing and dispensing are not implemented. |
| Laboratory | Doctors order a test for a handed-off visit and can choose a laboratory department; technicians collect and record results for their own department or unassigned orders if they have no department. Collection requires the sample's entered patient alias to match the order. | The alias comparison is synthetic and does not verify specimen identity. Three predefined tests; the worklist can filter by status and patient alias. Orders are paged and may change between pages. No integrations or clinical validation. |
| Doctor visit note | One signed, immutable note per handed-off visit with complaint, findings, diagnosis and plan; doctors can review up to 50 earlier signed notes and 50 completed lab results for the same patient and outpatient department | No structured diagnosis coding, prescriptions, doctor assignment or general note search; each history is limited to 50 entries and is not clinically validated. |
| Catalogue import (`catalogue-csv-v1`) | Check first, row-level rejection, immutable batch history with the file's SHA-256 | Only one CSV profile; no HL7 or FHIR; synthetic catalogue only. |
| Backup and restore check | `scripts/backup.sh` and `scripts/restore-check.sh`; measured on a scratch PostgreSQL 18 (see [submission evidence](docs/SUBMISSION_EVIDENCE.md)) | Database only: attachments are not covered (no attachment store). No scheduled backups, off-site copy or recovery-time target. |
| Printable queue ticket | Chromium print layout verified | A physical printer has not been tested. |
| AI intake | Rule-backed advice works without a model; provider integrations are implemented | Live Bedrock use is unverified; clinical and Bengali wording review is needed. It does not diagnose or change records. |
| Language | English only; a Bengali dictionary is kept but hidden | Native-speaker review before offering Bengali again. |
| Hosting | Local and Docker setups documented; AWS configuration written | No live AWS deployment has been verified. The public demo runs on a self-hosted Docker host (`deploy/demo/`), not on AWS. |
| Security and readiness | Demo sessions and server-side permission checks | Real identity provider, privacy and operational review, backups and pilot validation. |

Billing, clinical orders beyond the laboratory workflow, coded diagnoses, prescriptions, a patient portal, live notifications and multi-facility operation are not implemented. Cancellation review can record an internal notification intent but sends nothing; message drafts and contact attempts do not imply delivery. The [backlog](BACKLOG.md) tracks remaining work and the [roadmap](ROADMAP.md) covers broader hospital features. There is no reliable completion percentage or date, because several items depend on owner decisions or real-world validation.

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

## License

Vaidyantra is free software under the [GNU Affero General Public License v3.0](./LICENSE) (AGPL-3.0). Copyright (C) 2026 [Raktim Ranjit](https://raktimranjit.com/). If you run a modified version as a network service, the AGPL requires you to offer its users the corresponding source code. See [NOTICE](./NOTICE).
