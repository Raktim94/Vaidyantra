# Security policy

## Current support boundary

A real installation (the default) requires first-run setup with a one-time token, then per-person password accounts: PBKDF2-SHA-256 (600,000 iterations), a 15-minute lockout after ten wrong attempts, administrator-controlled roles, session revocation on password reset, role change and disable, and at least one enabled administrator at all times. Over plain HTTP the session cookie is not Secure: put HTTPS in front of any deployment beyond a trusted network. It has no live identity-provider integration ([staff session decision](docs/decisions/STAFF_SESSION_FOUNDATION.md)) and has not been independently audited. The loopback demo (`FRONT_DESK_DEMO=1`) is synthetic-data only: its sign-in does not verify identity and must not be exposed publicly; its host/origin checks are browser-boundary controls, not staff authentication.

Use only synthetic records in the demo, tests, logs and screenshots. Read the [focused reception security decisions](docs/decisions/RECEPTION_SECURITY.md), [verification limits](VERIFICATION.md) and [pilot prerequisites](ROADMAP.md#before-a-hospital-pilot). The repository does not claim a complete security audit, compliance certification or production support.

## Reporting a vulnerability

Avoid posting exploit details, secrets or patient information in a public issue. If GitHub private vulnerability reporting is available for this repository, use its **Security → Report a vulnerability** flow. Otherwise contact the [maintainer](https://github.com/Raktim94) through the contact options on their profile to arrange a private channel before sending sensitive details. Availability of that GitHub reporting feature and a response deadline are not guaranteed here.

Provide the affected commit/path, intended trust boundary, synthetic reproduction, expected versus observed result and minimum impact evidence. Keep reproduction local and bounded. Do not probe hospitals, deployed services or other users' records. A public issue is suitable for a non-sensitive hardening proposal after sensitive details have been removed.
