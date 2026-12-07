# Front desk verification

## 8 December 2026

- The participant requested hospital software, a GitHub CI workflow, current stable frontend tools, and all builds and tests on the LOQ.
- Codex implemented synthetic registration and lookup, appointment booking, queue actions, PostgreSQL constraints, and transactional appointment events.
- On the Linux LOQ, `bash scripts/check.sh` passed Go vet, unit tests with the race detector, the Next.js static build and TypeScript check, and two end-to-end tests. The browser followed registration through handoff and verified the queue after reload. Concurrent API requests verified one booking wins and cancellation releases the slot.
- The first browser run exposed an ambiguous label on the patient selector. An explicit label fixed the issue and the full suite passed on rerun.
- The LOQ run used Go 1.26.8, Node.js 26.14.0, Next.js 16.5.1, TypeScript 7.0.2, Playwright 1.65.2, and an isolated PostgreSQL 18.7 instance with synthetic data.
- GitHub Actions is configured. Hosted execution and deployment are pending.
