# Roadmap

This roadmap separates the working synthetic reception demo from proposed hospital capabilities. Sequence is provisional; facility workflow validation and access policy decisions guide the next releases. No release dates or production qualification are implied.

## Working reception demo

- Synthetic patient lookup/registration and a date-based appointment queue.
- Database-enforced service and patient slot conflicts; cancellation releases capacity.
- Patient-aware availability, check-in, administrative handoff and persisted status history.
- Keyed booking replay, explicit recovery after page closure, cross-tab synchronization and replaced-database rejection.
- Responsive light/dark workspace and isolated PostgreSQL/Chromium checks. See [verification](VERIFICATION.md) for the evidence and its limits.

## Next foundations

1. **Staff identity and authorization ([#3](https://github.com/Raktim94/Vaidyantra/issues/3)).** Define identity-provider integration, session lifecycle and server-owned permissions. Verify denied as well as permitted requests. The [staff session foundation](docs/decisions/STAFF_SESSION_FOUNDATION.md) adds opt-in API authorization and atomic staff attribution for synthetic reception writes. OIDC sign-in, protected audit access and broader authorization remain open.
2. **Facility scope and policy ([#2](https://github.com/Raktim94/Vaidyantra/issues/2)).** Model facility/time-zone context, access isolation and versioned policy before widening deployment.
3. **Booking resources and holds ([#7](https://github.com/Raktim94/Vaidyantra/issues/7)).** Validate resource/capacity requirements, hold expiry and concurrent allocation. Existing retry safety does not complete this issue.
4. **Workflow and accessibility qualification ([#38](https://github.com/Raktim94/Vaidyantra/issues/38)).** Extend keyboard-only and assistive-technology studies, operational error recovery and measured performance. Responsive browser checks cover only part of this work.

## Broader platform proposals

The [PRD](docs/PRD.md) and [requirements register](docs/hospital/REQUIREMENTS.md) cover encounters, wards, diagnostics, pharmacy/stock, finance, patient/caregiver access, staff badges, wristbands, emergency coordination and governed AI/MCP. Each needs a bounded workflow, permissions, exceptions and verification before becoming a release claim.

Docker Compose/CasaOS packaging, Windows and shared mobile clients are described in the [architecture](docs/ARCHITECTURE.md); they are not shipped install targets today.

## Before a hospital pilot

Confirm facility/jurisdiction, identity and authorization policy, privacy/retention, qualified workflow review, deployment hardening, backup/restore and support ownership. Validate workflows with hospital stakeholders and qualify devices, accessibility and load for the intended setting. Use synthetic data until that work is approved and complete.
