# Contributing to Vaidyantra

Start with [AGENTS.md](AGENTS.md), the [current release brief](requirements/PROJECT_REQUIREMENTS.md), the relevant [workflow](docs/hospital/WORKFLOWS.md) and [API contract](docs/RECEPTION_API.md). Use the [documentation index](docs/README.md) to find design decisions before changing behavior.

## Work on a bounded workflow

1. Describe the concrete trigger, expected behavior and exception path in an issue. Keep broad roadmap tickets open until their full scope is delivered.
2. Create a focused branch. Keep business invariants enforced in Go/PostgreSQL and their status events atomic. Treat browser state as untrusted input.
3. Add regression coverage for changed behavior and failure modes. Use synthetic patient records, credentials and fixtures only.
4. Run the full check against a fresh disposable PostgreSQL database on the Linux LOQ before pushing, following the repository's [verification instructions](README.md#tests-and-ci). The project owner's standing direction is to run builds/tests on LOQ, with no application dependency installs on Mac. Coordinate runner access with the maintainer; do not substitute an unverified local result.
5. Open a pull request with the problem, resulting behavior, exact verification and remaining limits. Confirm GitHub Actions passes for the pushed commit before merging. Update the README/API/decision records when functionality or setup changes.

## Verification boundary

`bash scripts/check.sh` runs Go vet, race tests, the production frontend build/type check and Chromium E2E checks against a fresh database. Check setup is in the [README](README.md#tests-and-ci); recorded environments and limitations are in [VERIFICATION.md](VERIFICATION.md).

Project-controlled execution uses an isolated LOQ sandbox with no external test network, an explicit environment, read-only installed dependencies/toolchains and bounded resources. Reuse provisioned dependencies; do not weaken these controls to make a check pass. Report blocked checks and their missing prerequisites accurately.

Inspect actual responsive screenshots for visual changes. Formal accessibility, hospital workflow, load, security and device qualification need their own evidence. Do not infer them from a green build.

## Reports and data

Use the issue templates for reproducible bugs and workflow proposals. Include steps, expected/actual results and synthetic examples. For suspected vulnerabilities, follow [SECURITY.md](SECURITY.md) before sharing details. Never include real patient records, confidential hospital material, secrets or identifiable screenshots in issues, PRs, fixtures or logs.
