# Reception reliability and code structure — 8 December 2026

## User and design direction

Reception staff need to find/register a synthetic patient, book a service time, and track arrival through handoff. The main risk is acting on stale availability or interpreting an unknown network result as a failed booking. This is an operational workspace, with restrained violet actions, warm neutral surfaces, numbered find/book steps, and an arrival queue. The selected date governs booking and queue together. Native controls, explicit labels and local recovery actions retain the established web approach.

The participant requested their previously researched workflow guidance. The chat “Create hackathon design research skill” (01a2519a-e70e-7071-bce8-8aa5a52b3030) was read; its general task sequencing and recovery guidance informs this hospital workflow. No previous non-hospital application code, assets or requirements were imported. The saved Product Design System handbook and UI/UX Mastery theory also informed semantic tokens, contrast, mobile reflow, recognition over recall and preserved inputs. System fonts remain a deliberate offline-friendly exception to the handbook's Geist preference; no new font download or component dependency is needed.

## Untangle decision log

The participant approved both optional comment and test cleanup. Inventory and redesign decisions:

- Colocate endpoint behavior by workflow and leave process initialization in main.go.
  - main.go mixes startup, JSON transport, patient registration and appointment state changes; unrelated edits require reading the entire executable.
- Keep HTTP reading/error handling and browser resource state in their own focused modules.
  - page.tsx mixed fetch implementation, cancellation/race policy, date labels and all reception rendering.
  - Repeated effect code had different loading/error behavior; stale patient responses could remain actionable while filters changed.
- Keep booking window policy in one Go definition, and validate its public contract with availability integration tests.
  - Availability enumeration and booking validation must change together.
  - Browser-generated fixed slots hid database conflicts until submission.
- Model a booking retry as one explicit intent with a durable request key.
  - A lost response is ambiguous; a new submission could no longer identify the committed appointment.
  - A pending intent must keep its original details and prevent conflicting local queue mutations.
- Load history on demand in its own small component.
  - Audit/history loading changes independently from primary queue rendering.
- Retain status labels in the client and database constraints as explicit API contract copies, covered by lifecycle tests. Do not add code generation or a shared runtime for four stable states.
- Retain expected-state database updates and unique active-slot indexes; they are the authoritative concurrency boundaries.
- Retain the bounded startup readiness retry in check.sh; process readiness is asynchronous. Retain required cancellation confirmation and optional idempotency handling for existing API clients.
- Existing tests cover real invalid-time, invalid-body and lifecycle regressions. Preserve them and extend coverage of new public behavior rather than replacing them with implementation assertions.

## Delivery scope and limits

This slice advances issues #7 (availability and retry safety) and #38 (responsive states and validation), with history visibility supporting later access/audit work. It does not complete either broad issue: booking holds/resources and formal accessibility/performance qualification remain open. This is still a loopback synthetic demo with no individual accounts or production patient data support. The browser perimeter is hardening, not authentication.

## Ongoing delivery goal

Continue completing and fixing GitHub issues, fix confirmed bugs when discovered, and raise new actionable issues for uncovered gaps. Each delivery loop reads the relevant PRD/workflow, implements a coherent slice, runs required checks, reviews the result, and updates the tracker/evidence. Do not mark broad phase tickets complete for partial work. Pause when accumulated old context costs more than it contributes, leaving a concise continuation record.

Tracked concrete defects for this slice: #72 (ambiguous booking result recovery) and #73 (stale patient choices). The original #7 and #38 remain broader scope.
