# Security policy

## Current support boundary

The current branch is a loopback-only synthetic reception demo. The default demo runs without staff authentication. The [optional staff session foundation](docs/decisions/STAFF_SESSION_FOUNDATION.md) protects API routes when enabled and has no live identity-provider integration. Use the repository with synthetic data only. Do not expose it through a public proxy or tunnel. The demo's host/origin checks are browser-boundary controls, not staff authentication.

Use only synthetic records in the demo, tests, logs and screenshots. Read the [focused reception security decisions](docs/decisions/RECEPTION_SECURITY.md), [verification limits](VERIFICATION.md) and [pilot prerequisites](ROADMAP.md#before-a-hospital-pilot). The repository does not claim a complete security audit, compliance certification or production support.

## Reporting a vulnerability

Avoid posting exploit details, secrets or patient information in a public issue. If GitHub private vulnerability reporting is available for this repository, use its **Security → Report a vulnerability** flow. Otherwise contact the [maintainer](https://github.com/Raktim94) through the contact options on their profile to arrange a private channel before sending sensitive details. Availability of that GitHub reporting feature and a response deadline are not guaranteed here.

Provide the affected commit/path, intended trust boundary, synthetic reproduction, expected versus observed result and minimum impact evidence. Keep reproduction local and bounded. Do not probe hospitals, deployed services or other users' records. A public issue is suitable for a non-sensitive hardening proposal after sensitive details have been removed.
