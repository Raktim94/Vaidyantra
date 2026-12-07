# Hospital workflow validation guide

## What counts as realistic design

A feature is ready to specify when we know its trigger, user roles, inputs, ordered steps, parallel work, handoff recipient, required approval, failure paths, completion evidence, local variation and accountable process owner. A screen mockup alone does not establish those facts.

Separate three evidence levels: published process/safety guidance; a specific facility's observed workflow; and an author-proposed software mechanism. The current report supplies the first and third levels. Do not describe it as completed field research.

## Interview and observation prompts

Ask each participant about the last real case rather than whether they like a proposed app. Use fictional examples or approved de-identified material in any saved artifact.

- **Reception:** demonstrate returning-patient lookup, an uncertain identity, a walk-in, a cancelled doctor session and an unreachable patient. Who can override a booking conflict?
- **Clinician/nurse:** show how pending work survives shift change, what counts as accepted handoff, and how unavailable coverage is handled. Who owns a result after discharge?
- **Laboratory:** demonstrate a rejected sample, recollection, external send-out, amended report, urgent-result notification and contact failure. Who authorizes release?
- **Pharmacy:** demonstrate partial dispensing, batch choice, prescription change, returned medicine, a failed payment and a recalled lot. Which event changes stock and which records clinical administration?
- **Stores/procurement:** follow a partially delivered purchase order through inspection, invoice mismatch, payment and ward transfer. How are unit conversions and physical discrepancies approved?
- **Waste/housekeeping:** follow a container from generation to pickup and final evidence. Which local rules define categories, labels, storage limits and authorized destinations? What happens if the collector does not arrive?
- **Finance/claims:** demonstrate estimate versus final bill, credit arrangement, refund, rejected claim and reconciliation. Which tasks continue during payment-service failure?
- **IT/security:** identify system owners, available interfaces, identity boundaries, downtime procedure, backup restore evidence and who can authorize a pilot.
- **Patient/caregiver:** observe booking, cancellation, finding a report, understanding the next step, requesting a correction and revoking a caregiver's access. Include low digital literacy and shared-device scenarios.

## Capture template

For each workflow save a short record with facility type and country, interview/observation date, role rather than personal identifiers, consent to record notes, workflow trigger, actual sequence, systems/paper used, handoffs, exceptions, frequency estimate and its basis, consequence, current workaround, improvement desired, integration constraints and unresolved disagreement. Label estimates as estimates.

Ask the process owner to correct the sequence. Capture contradictory practices across facilities rather than merging them into a fictional universal process.

## Required design scenarios

1. Two reception users attempt the last appointment capacity simultaneously.
2. An unidentified emergency patient later matches an existing identity.
3. A clinician cancels an order after the lab has collected the sample.
4. A sample is rejected and the patient needs recollection.
5. A critical result is released while the ordering clinician is unavailable.
6. A corrected report is issued after the original was viewed.
7. Only part of the prescription can be supplied; the patient collects the rest later.
8. Payment succeeds externally but the POS times out before acknowledging it.
9. Two pharmacists try to dispense the same last eligible stock.
10. A return is refunded but is unsuitable for restocking.
11. A supplier sends a different pack size and fewer units than ordered.
12. A ward receives less than stores dispatched.
13. A refrigerated batch has a temperature excursion.
14. A recall affects stock across several wards and some dispensed units.
15. A waste pickup is missed and the policy deadline approaches.
16. Pickup weight differs from generation weight; final evidence never arrives.
17. A bed is vacated physically but is not yet cleaned or ready.
18. A patient leaves before formal discharge while tests remain pending.
19. A caregiver loses authority but still has a logged-in session.
20. Network restoration reveals duplicate manual and electronic transactions.

For each, identify the user who notices, who can resolve it, what the app displays, what is blocked, what can proceed and the audit record. Write acceptance criteria before implementation.

## Traceability and readiness

Link every proposed requirement to a catalogue ID, workflow section, source or field note, acceptance criterion and priority rationale. Record whether the requirement is universal within the product model, configurable by country/facility, or deliberately out of scope.

Use qualitative priorities initially: necessary to complete the selected demo journey; necessary to prevent a serious integrity/access failure; useful after core validation; specialty work deferred. Do not assign artificial numerical demand scores without evidence.

Before a real pilot, confirm one deployment country, approved local operating procedures, role/access matrix, data ownership, integration access, support responsibility, downtime route and safety review. Use synthetic data in the hackathon environment. Staff and patient participation in research has not yet occurred.
