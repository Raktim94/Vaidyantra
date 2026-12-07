# Vaidyantra

Vaidyantra is hospital management software. The current release is a local demo for outpatient reception. Register a synthetic patient with a four digit code, find that patient, and book a half hour appointment. The daily queue supports check-in, handoff, and cancellation. PostgreSQL prevents double booking at the same time for the same patient or service. Appointment creation and status changes record events in the same transaction.

The demo uses one facility in the Asia/Kolkata time zone and one appointment per service per slot. Its API and UI are served from the same loopback address. Use a dedicated synthetic database. Staff authentication, access controls, and facility policy are required before a pilot.

## Run

1. Use Node.js 26, Go 1.26.8 or later, and PostgreSQL 18.
2. Provision a dedicated database and set `DATABASE_URL` to its connection string.
3. In `web/`, run `npm ci` and `npm run build`.
4. In `api/`, run `FRONT_DESK_DEMO=1 FRONT_DESK_WEB_DIR=../web/out go run .`.
5. Open http://127.0.0.1:8080. Select a date, register a demo code such as `0042`, then book it from the appointment form.

The frontend follows Google's [web.dev forms guidance](https://web.dev/learn/html/forms) and [responsive accessibility guidance](https://web.dev/learn/design/accessibility) for labeled native controls, keyboard focus, and layouts that adapt to smaller screens.

## Verify

Use a fresh test database for every run. Run `npm ci` and `npx playwright install chromium` from `web/`, then run `bash scripts/check.sh` from the project root. The script runs Go vet and unit tests with the race detector, builds the Next.js static frontend, and runs Chromium tests against the Go API and PostgreSQL. The workflow in `.github/workflows/check.yml` invokes these checks for pushes and pull requests.

See the [project requirements](requirements/PROJECT_REQUIREMENTS.md) and [verification record](VERIFICATION.md).
