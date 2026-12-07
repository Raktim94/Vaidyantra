# Vaidyantra hospital management software

## Product scope

Vaidyantra is the hospital operations project for this hackathon. It starts with outpatient reception for one facility. The broader direction covers encounters, wards, diagnostics, pharmacy and inventory, billing, and patient access. Each area needs its own workflow, access rules, and verification before release.

The first release is a synthetic demo for reception staff. The workflow begins with a patient lookup and ends when reception hands the appointment off. A handoff records an administrative status. It makes no claim about the care delivered.

## First workflow

- Find an existing synthetic patient using a four digit demo code or register a new code.
- Book a 30-minute appointment for general outpatient or follow-up service. The demo has one slot per service per half hour in Asia/Kolkata. PostgreSQL prevents simultaneous reservations for the same service slot or the same patient at that time.
- View the queue for a selected date. Reception can cancel a scheduled appointment, check a scheduled patient in, and hand off a checked-in patient.
- Record each appointment status change in PostgreSQL in the same transaction as the change. Cancellation releases the slot.
- Show failed writes and conflicts so that staff can refresh and see the recorded state.

## Architecture

Next.js and TypeScript provide the web client. Go implements HTTP endpoints and business rules. PostgreSQL holds the authoritative records. Rust is available for backend components with a specific workload. A supported pilot will need staff identity, authorization, facility policy, and operational review. Use synthetic records in the public repository, checks, and demo.

See the [README](../README.md) for setup and the [verification record](../VERIFICATION.md) for checks that actually ran.
