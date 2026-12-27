# VAIDYANTRA — archived pending work (27 December 2026)

**Status: stopped by owner; archival handoff only, not a release.**

All seven current pending candidates are preserved verbatim as patch files, together with dated handoffs. They are not applied to the application, configuration, or CI workflow in this branch. The source baseline is `2f0dbb2c5f6f33060971486c30b1ceff18eb49eb` and its hosted check run [51757320870](https://github.com/Raktim94/Vaidyantra/actions/runs/51757320870) succeeded. That result is for the baseline only.

The owner stopped continuous development on 27 December. No application tests or builds were performed for the pending candidates. The approved isolated LOQ test runner was unavailable. No issue closed, no release/deployment, no merges, no production changes. Do not merge this archive as implementation or treat these patches as validated. The candidate queue is preserved as-is, including identified outstanding review defects.

## Canonical pending patch queue
1. Transfer version: `vaidyantra-transfer-version-reviewed-2f0dbb2.patch`
2. Wristband clock/context/print: `vaidyantra-wristband-context-print-clock-2f0dbb2.patch`
3. Primary UI and corrected bed refresh: `vaidyantra-ui-rebased-bed-refresh-2f0dbb2.patch`
4. Waitlist facility clock: `vaidyantra-waitlist-facility-clock-2f0dbb2.patch`
5. Optional doctor overview after primary: `vaidyantra-doctor-overview-after-primary-fixture-2f0dbb2.patch`
6. Demo onboarding documentation: `vaidyantra-demo-onboarding-bind-evidence-2f0dbb2.patch`
7. Dependent transfer restart evidence: `vaidyantra-transfer-version-restart-evidence-2f0dbb2.patch` (requires #1).

Verify patch bytes with SHA256SUMS. The first six were composed statically against a partial exact-source snapshot; the seventh was separately statically checked on a disjoint workflow path. None received runtime validation. Older patch variants were superseded and deliberately not duplicated. The 05:43 handoff lists canonical candidate details; 09:45 documents the restart companion and remaining review holds. The earlier 21:40 record is historical and its old candidate list is not current. Public-facing handoff copies omit private runner addresses and private Library references; original handoffs remain saved privately.

## Before any subsequent implementation
Re-read AGENTS.md and current upstream history. Review the wristband issuance race, waitlist clock refresh, and first-run transfer mock fidelity from the latest handoff. Restore authorized isolated LOQ access, ensure fresh synthetic database, and validate the corrected batch before any application-code push or merge; after pushing obtain exact-head CI. Keep broad issues open until all criteria are met. No real patient data.
