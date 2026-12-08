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

## Page-closure recovery — issues #75 and #76

Reception must recover an unresolved booking after losing its page as well as its response. Keep the existing semantic palette, native controls and recovery region; show patient reference, intended service/time, pending count and the effect of retry. The return visit never writes automatically. Broad facility, identity, holds and capacity work remain outside this slice.

Untangle inventory and redesign before implementation:

- The pending request lived in page state, so closing the component destroyed the only link to its durable server key. Colocate persistence, validation and cross-tab synchronization in `front-desk/booking-recovery.ts`; keep HTTP and rendering in their existing modules.
- A shared list snapshot could make independently opened tabs overwrite each other. Give each intent its own storage entry, and clear only that entry after a definitive result. Retain the special case for uncertain transport/server responses because the outcome is genuinely unknown.
- Local storage outlives disposable databases; integer patient IDs can be reused. Record one durable UUID per database and enforce it in Go inside the booking transaction before replay or insert. The reviewer found this concrete risk during the initial source review; it is tracked as #76 and fixed in this slice. Refresh also clears patient/time selections when it observes a changed database identity, preventing a stale selection from acquiring the replacement identity.
- Retain server capacity constraints, payload-bound idempotency and explicit retry. Storage is not an authorization boundary. No speculative generalized persistence framework or additional dependency is needed.

The two optional comment/test cleanups remain approved. New tests exercise observable workflow outcomes and transport/storage failures rather than mirroring helper internals. Formal assistive-technology and facility usability studies remain unverified.


## Queue references across database replacement — issue #78

A queue row's integer ID can be reused after replacement just like a booking's patient ID. Bind the database marker to each queue row in the same SQL query. Status actions carry the row's original marker; fetching a newer global marker must never rebind an old row. Enforce that marker in the same transaction as the status/event and hold a shared singleton lock until completion. History uses the row marker and remounts its local state when that marker changes.

This removes a hidden link between the independently loaded database marker and cached queue IDs. The booking identity check now shares the same transaction helper. Unbound API clients retain compatibility, with their limitation documented; browser requests always bind cached queue references. Regression coverage rotates the synthetic database marker, reuses a queue ID for a different synthetic patient, and checks rejection without replacement writes/events before a fresh queue completes its normal workflow. No staff authentication or facility isolation is claimed.

## Patient snapshot provenance — issue #80

Lookup and registration formerly returned bare patient IDs, while booking paired selection with the independently refreshed global marker. Delayed patient responses could therefore restore an old ID after the marker-change effect and bind it to a replacement database. Return each patient's marker from the same SQL statement as its record. Filter incompatible choices and selected records, and construct the saved booking intent from the selected patient's marker. This removes the hidden response-order dependency without changing the existing recovery format or server transaction guard.

The scoped independent source review covers delayed lookup and registration responses, reused IDs, fresh booking and recovery. Staff/facility identity remains separate unfinished work.
