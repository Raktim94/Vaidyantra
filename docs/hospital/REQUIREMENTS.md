# Hospital functional requirements register

Version 1.0 draft, 7 December 2026. Every original HOSP problem maps to one requirement; additional participant capabilities occupy REQ-121 through REQ-140. Each row below is a proposed requirement, not an implemented feature. R1 means a bounded demonstrator capability, R2 a validated facility pilot, R3 extended hospital/network work. R1 inclusion is subject to feasibility and the unknown hackathon deadline; clinical workflows remain demo-only until qualified.

Shared authorization, transaction, correction, audit, accessibility and fallback criteria in the [PRD](../PRD.md) apply to every requirement. Acceptance checks below are requirements, not tests already run.

## REQ-001 Possible duplicates and mixed identities

Module: MOD-01 Registration and identity. Delivery: R1. Origin: HOSP-001.
Owner: Registration supervisor. Workflow: WF-002.

The system shall search before creation and queue uncertain matches for human review.

Acceptance: A near-match prompts review without combining charts.

## REQ-002 Incorrect or incomplete demographics

Module: MOD-01 Registration and identity. Delivery: R1. Origin: HOSP-002.
Owner: Registration supervisor. Workflow: WF-002.

The system shall validate configurable fields and preserve correction history.

Acceptance: A corrected birth date preserves the prior value and actor.

## REQ-003 Unidentified emergency arrival

Module: MOD-01 Registration and identity. Delivery: R1. Origin: HOSP-003.
Owner: Registration supervisor. Workflow: WF-002.

The system shall create temporary identity with controlled later reconciliation.

Acceptance: A temporary identity can be reconciled without orphaning orders.

## REQ-004 Shared phone numbers and family records

Module: MOD-01 Registration and identity. Delivery: R1. Origin: HOSP-004.
Owner: Registration supervisor. Workflow: WF-002.

The system shall separate patient identity from contact and proxy identity.

Acceptance: A shared phone never grants access to a relative chart.

## REQ-005 Two users claim the same slot

Module: MOD-02 Appointments and queues. Delivery: R1. Origin: HOSP-005.
Owner: Reception manager. Workflow: WF-001.

The system shall reserve capacity atomically with expiring holds.

Acceptance: Two requests for one remaining capacity yield one confirmation.

## REQ-006 Clinician leave and overruns

Module: MOD-02 Appointments and queues. Delivery: R1. Origin: HOSP-006.
Owner: Reception manager. Workflow: WF-001.

The system shall reschedule affected bookings and communicate uncertain delay.

Acceptance: Clinician absence produces an affected-bookings list and retryable notices.

## REQ-007 Walk-ins compete with booked visits

Module: MOD-02 Appointments and queues. Delivery: R1. Origin: HOSP-007.
Owner: Reception manager. Workflow: WF-001.

The system shall support locally approved queue and urgent-care policies.

Acceptance: Walk-in priority uses authorized staff policy rather than payment amount.

## REQ-008 Cancelled slots remain unused

Module: MOD-02 Appointments and queues. Delivery: R2. Origin: HOSP-008.
Owner: Reception manager. Workflow: WF-001.

The system shall offer waitlist invitations with explicit expiry.

Acceptance: An expired waitlist invitation cannot consume another confirmed slot.

## REQ-009 Relevant history is difficult to find

Module: MOD-03 Outpatient consultation. Delivery: R1. Origin: HOSP-009.
Owner: Clinical lead. Workflow: WF-003.

The system shall show longitudinal summary with source and date.

Acceptance: Every summary item links to its dated source record.

## REQ-010 Unsigned or stale clinical notes

Module: MOD-03 Outpatient consultation. Delivery: R1. Origin: HOSP-010.
Owner: Clinical lead. Workflow: WF-003.

The system shall track draft and signed records with amendments.

Acceptance: Signed notes require an amendment rather than silent overwrite.

## REQ-011 Orders lack an accountable owner

Module: MOD-03 Outpatient consultation. Delivery: R1. Origin: HOSP-011.
Owner: Clinical lead. Workflow: WF-003.

The system shall assign order destination and responsible clinician.

Acceptance: A cancelled order already in progress appears in a resolution queue.

## REQ-012 Specialty forms differ

Module: MOD-03 Outpatient consultation. Delivery: R3. Origin: HOSP-012.
Owner: Clinical lead. Workflow: WF-003.

The system shall use versioned specialty templates after staff validation.

Acceptance: A changed specialty template does not rewrite past encounters.

## REQ-013 Unknown identity during urgent arrival

Module: MOD-04 Emergency department. Delivery: R2. Origin: HOSP-013.
Owner: Emergency clinical lead. Workflow: WF-004.

The system shall permit temporary registration without delaying care.

Acceptance: An unidentified urgent arrival can be recorded without national ID.

## REQ-014 Triage and reassessment tasks get lost

Module: MOD-04 Emergency department. Delivery: R2. Origin: HOSP-014.
Owner: Emergency clinical lead. Workflow: WF-004.

The system shall track clinician-approved priority and reassessment ownership.

Acceptance: Only authorized trained roles assign or change triage priority.

## REQ-015 Boarding obscures patient location

Module: MOD-04 Emergency department. Delivery: R2. Origin: HOSP-015.
Owner: Emergency clinical lead. Workflow: WF-004.

The system shall record actual location and accepted transfer status.

Acceptance: Admitted-but-waiting and physically transferred patients remain distinct.

## REQ-016 Emergency downtime blocks access

Module: MOD-04 Emergency department. Delivery: R2. Origin: HOSP-016.
Owner: Emergency clinical lead. Workflow: WF-004.

The system shall provide rehearsed paper workflow and reconciliation.

Acceptance: Downtime records have unique references and reviewed reconciliation.

## REQ-017 A physically occupied bed looks available

Module: MOD-05 Admission transfer and beds. Delivery: R2. Origin: HOSP-017.
Owner: Bed manager. Workflow: WF-005.

The system shall separate reserved occupied cleaning and unavailable states.

Acceptance: An occupied or cleaning bed cannot be reserved as ready.

## REQ-018 Transfer request mistaken for acceptance

Module: MOD-05 Admission transfer and beds. Delivery: R2. Origin: HOSP-018.
Owner: Bed manager. Workflow: WF-005.

The system shall require receiving-team acknowledgment.

Acceptance: A receiving ward explicitly accepts the handoff.

## REQ-019 Bed type does not fit clinical needs

Module: MOD-05 Admission transfer and beds. Delivery: R2. Origin: HOSP-019.
Owner: Bed manager. Workflow: WF-005.

The system shall record clinician-verified resource constraints.

Acceptance: A placement conflicting with approved capabilities is blocked or escalated.

## REQ-020 Discharge paperwork delays bed turnover

Module: MOD-05 Admission transfer and beds. Delivery: R2. Origin: HOSP-020.
Owner: Bed manager. Workflow: WF-005.

The system shall coordinate readiness tasks and cleaning notification.

Acceptance: Physical discharge produces a cleaning task, not automatic readiness.

## REQ-021 Shift tasks disappear at handover

Module: MOD-06 Nursing and medication administration. Delivery: R2. Origin: HOSP-021.
Owner: Nurse lead. Workflow: WF-006.

The system shall transfer pending tasks with receiver acknowledgment.

Acceptance: An unaccepted shift handoff retains visible responsibility.

## REQ-022 Medication omitted or given twice

Module: MOD-06 Nursing and medication administration. Delivery: R2. Origin: HOSP-022.
Owner: Nurse lead. Workflow: WF-006.

The system shall record administration separately from dispensing.

Acceptance: A held/refused dose is distinct from an administered dose.

## REQ-023 Deterioration reassessment is missed

Module: MOD-06 Nursing and medication administration. Delivery: R2. Origin: HOSP-023.
Owner: Nurse lead. Workflow: WF-006.

The system shall schedule locally approved observation tasks and escalation.

Acceptance: Overdue observation work escalates under versioned local policy.

## REQ-024 Falls and pressure-care checks lack ownership

Module: MOD-06 Nursing and medication administration. Delivery: R2. Origin: HOSP-024.
Owner: Nurse lead. Workflow: WF-006.

The system shall use approved care tasks with completion and exception reasons.

Acceptance: A skipped care check retains a reason and accountable reviewer.

## REQ-025 Wrong or unlabelled specimen

Module: MOD-07 Laboratory specimens. Delivery: R1. Origin: HOSP-025.
Owner: Laboratory supervisor. Workflow: WF-007.

The system shall match order patient and specimen at collection.

Acceptance: Order-patient-specimen mismatch prevents ordinary collection acceptance.

## REQ-026 Sample unsuitable for analysis

Module: MOD-07 Laboratory specimens. Delivery: R1. Origin: HOSP-026.
Owner: Laboratory supervisor. Workflow: WF-007.

The system shall record rejection reason and recollection task.

Acceptance: Rejection creates a reasoned recollection/review task.

## REQ-027 External send-out test disappears

Module: MOD-07 Laboratory specimens. Delivery: R2. Origin: HOSP-027.
Owner: Laboratory supervisor. Workflow: WF-007.

The system shall track destination expected return and reconciliation.

Acceptance: An overdue send-out result remains visible to its owner.

## REQ-028 Analyzer results mismatch local test codes

Module: MOD-07 Laboratory specimens. Delivery: R3. Origin: HOSP-028.
Owner: Laboratory supervisor. Workflow: WF-007.

The system shall review mappings units and rejected interface messages.

Acceptance: Unknown analyzer codes or units enter review without guessed conversion.

## REQ-029 Report delivered but no action taken

Module: MOD-08 Results and follow-up. Delivery: R1. Origin: HOSP-029.
Owner: Ordering clinician. Workflow: WF-008.

The system shall track review communication and follow-up separately.

Acceptance: Patient report viewing cannot close required clinician follow-up.

## REQ-030 Responsible clinician is unavailable

Module: MOD-08 Results and follow-up. Delivery: R2. Origin: HOSP-030.
Owner: Ordering clinician. Workflow: WF-008.

The system shall escalate to configured coverage staff.

Acceptance: Unavailable clinicians route through an approved coverage chain.

## REQ-031 Corrected report leaves old advice in use

Module: MOD-08 Results and follow-up. Delivery: R1. Origin: HOSP-031.
Owner: Ordering clinician. Workflow: WF-008.

The system shall version reports and notify responsible recipients.

Acceptance: Corrected report versions preserve the original and notify required recipients.

## REQ-032 Patient cannot access released report

Module: MOD-08 Results and follow-up. Delivery: R1. Origin: HOSP-032.
Owner: Ordering clinician. Workflow: WF-008.

The system shall provide authenticated report access and support queue.

Acceptance: A patient cannot fetch a different patient report by changing an ID.

## REQ-033 Order appointment and report are disconnected

Module: MOD-09 Radiology and imaging. Delivery: R3. Origin: HOSP-033.
Owner: Radiology lead. Workflow: WF-009.

The system shall track request scheduling performance and signed report.

Acceptance: The signed report and PACS study resolve to the same patient/order.

## REQ-034 Patient or study identity mismatch

Module: MOD-09 Radiology and imaging. Delivery: R3. Origin: HOSP-034.
Owner: Radiology lead. Workflow: WF-009.

The system shall reconcile patient and accession identifiers.

Acceptance: An accession mismatch is quarantined for reconciliation.

## REQ-035 Equipment unavailability causes cancellations

Module: MOD-09 Radiology and imaging. Delivery: R3. Origin: HOSP-035.
Owner: Radiology lead. Workflow: WF-009.

The system shall link maintenance status and affected appointments.

Acceptance: Device outage identifies affected appointments without false completion.

## REQ-036 Outside images are unavailable

Module: MOD-09 Radiology and imaging. Delivery: R3. Origin: HOSP-036.
Owner: Radiology lead. Workflow: WF-009.

The system shall use authorized PACS import and provenance workflow.

Acceptance: Outside images retain source and permitted-access provenance.

## REQ-037 Dispensing chooses an ineligible batch

Module: MOD-10 Pharmacy POS. Delivery: R1. Origin: HOSP-037.
Owner: Pharmacist in charge. Workflow: WF-010, WF-011.

The system shall block expired recalled and quarantined stock.

Acceptance: Expired recalled and quarantined batches cannot dispense normally.

## REQ-038 Prescription cannot be filled completely

Module: MOD-10 Pharmacy POS. Delivery: R1. Origin: HOSP-038.
Owner: Pharmacist in charge. Workflow: WF-010, WF-011.

The system shall record partial dispense and remaining authorized quantity.

Acceptance: A partial dispense leaves an exact authorized remainder.

## REQ-039 POS retry creates duplicate transaction

Module: MOD-10 Pharmacy POS. Delivery: R1. Origin: HOSP-039.
Owner: Pharmacist in charge. Workflow: WF-010, WF-011.

The system shall use idempotent sale and stock transactions.

Acceptance: A replayed sale key does not duplicate money or stock events.

## REQ-040 Returns silently re-enter saleable stock

Module: MOD-10 Pharmacy POS. Delivery: R1. Origin: HOSP-040.
Owner: Pharmacist in charge. Workflow: WF-010, WF-011.

The system shall separate refund from pharmacist-approved stock disposition.

Acceptance: A refund does not add returned medicine to usable stock automatically.

## REQ-041 Purchase order receipt and invoice disagree

Module: MOD-11 Medication procurement. Delivery: R2. Origin: HOSP-041.
Owner: Procurement manager. Workflow: WF-012.

The system shall match quantities and prices with discrepancy approval.

Acceptance: Receipt/order/invoice discrepancies prevent unreviewed settlement.

## REQ-042 Supplier lead time is uncertain

Module: MOD-11 Medication procurement. Delivery: R2. Origin: HOSP-042.
Owner: Procurement manager. Workflow: WF-012.

The system shall track actual lead times and overdue orders.

Acceptance: Overdue supplier lines retain quantity and actual lead-time history.

## REQ-043 Emergency purchases bypass accountability

Module: MOD-11 Medication procurement. Delivery: R2. Origin: HOSP-043.
Owner: Procurement manager. Workflow: WF-012.

The system shall use explicit urgent approval path and audit.

Acceptance: An urgent purchase records the designated approver and reason.

## REQ-044 Rejected goods are counted as usable

Module: MOD-11 Medication procurement. Delivery: R1. Origin: HOSP-044.
Owner: Procurement manager. Workflow: WF-012.

The system shall receive into inspection then accept or quarantine.

Acceptance: Uninspected or rejected deliveries do not count as usable stock.

## REQ-045 Ward cupboards are invisible to central stock

Module: MOD-12 Stores and ward stock. Delivery: R1. Origin: HOSP-045.
Owner: Stores manager. Workflow: WF-013.

The system shall track item batch location and movement.

Acceptance: Stock reports distinguish central ward and in-transit quantities.

## REQ-046 Pack conversion corrupts quantities

Module: MOD-12 Stores and ward stock. Delivery: R1. Origin: HOSP-046.
Owner: Stores manager. Workflow: WF-013.

The system shall define base units and verified conversion factors.

Acceptance: A pack conversion uses verified base units and cannot change history.

## REQ-047 Physical counts disagree with ledger

Module: MOD-12 Stores and ward stock. Delivery: R2. Origin: HOSP-047.
Owner: Stores manager. Workflow: WF-013.

The system shall record blind counts and approved adjustments.

Acceptance: Count adjustments require authorized approval and a preserved variance.

## REQ-048 Inter-ward transfer arrives short

Module: MOD-12 Stores and ward stock. Delivery: R1. Origin: HOSP-048.
Owner: Stores manager. Workflow: WF-013.

The system shall require dispatch receipt and discrepancy resolution.

Acceptance: Short receipt preserves dispatch quantity and opens a discrepancy task.

## REQ-049 Near-expiry stock is discovered too late

Module: MOD-13 Expiry recalls and cold chain. Delivery: R2. Origin: HOSP-049.
Owner: Pharmacist and quality lead. Workflow: WF-014.

The system shall list eligible batches and propose authorized transfer.

Acceptance: A transfer proposal cannot use expired or ineligible receiving stock.

## REQ-050 Recalled stock is still available

Module: MOD-13 Expiry recalls and cold chain. Delivery: R2. Origin: HOSP-050.
Owner: Pharmacist and quality lead. Workflow: WF-014.

The system shall quarantine matching lots across locations.

Acceptance: Recall lot matching identifies all known affected locations.

## REQ-051 Temperature excursion is ignored

Module: MOD-13 Expiry recalls and cold chain. Delivery: R2. Origin: HOSP-051.
Owner: Pharmacist and quality lead. Workflow: WF-014.

The system shall record excursion and qualified disposition.

Acceptance: Restored normal temperature does not auto-release quarantined stock.

## REQ-052 Write-off is confused with disposal

Module: MOD-13 Expiry recalls and cold chain. Delivery: R2. Origin: HOSP-052.
Owner: Pharmacist and quality lead. Workflow: WF-014.

The system shall create separate write-off and waste custody tasks.

Acceptance: A financial write-off leaves physical disposal unresolved until evidenced.

## REQ-053 Waste category or container is wrong

Module: MOD-14 Waste generation and segregation. Delivery: R1. Origin: HOSP-053.
Owner: Waste management lead. Workflow: WF-015.

The system shall apply facility-approved category and container policy.

Acceptance: Waste stream and container policy have an approved version.

## REQ-054 Waste origin cannot be traced

Module: MOD-14 Waste generation and segregation. Delivery: R1. Origin: HOSP-054.
Owner: Waste management lead. Workflow: WF-015.

The system shall identify container generation location and time.

Acceptance: Every container links to a generation location and recorded time.

## REQ-055 Manual weight entry is unreliable

Module: MOD-14 Waste generation and segregation. Delivery: R1. Origin: HOSP-055.
Owner: Waste management lead. Workflow: WF-015.

The system shall store unit tare gross and net with validation.

Acceptance: Net weight cannot be calculated from incompatible or negative units.

## REQ-056 Sharps or chemical incidents are unreported

Module: MOD-14 Waste generation and segregation. Delivery: R2. Origin: HOSP-056.
Owner: Waste management lead. Workflow: WF-015.

The system shall route incident to responsible safety staff.

Acceptance: A reported sharps incident routes to the designated safety role.

## REQ-057 Collection is overdue

Module: MOD-15 Waste collection and disposal. Delivery: R1. Origin: HOSP-057.
Owner: Waste management lead. Workflow: WF-015.

The system shall alert against versioned local storage policy.

Acceptance: Pickup reminders use the active local policy and preserve historical rules.

## REQ-058 Pickup has no verifiable handover

Module: MOD-15 Waste collection and disposal. Delivery: R1. Origin: HOSP-058.
Owner: Waste management lead. Workflow: WF-015.

The system shall record sender receiver time and destination.

Acceptance: Handover records identify sender recipient destination and time.

## REQ-059 Treatment proof is missing

Module: MOD-15 Waste collection and disposal. Delivery: R1. Origin: HOSP-059.
Owner: Waste management lead. Workflow: WF-015.

The system shall keep disposal pending until authorized evidence reviewed.

Acceptance: Pickup confirmation cannot substitute for final disposition evidence.

## REQ-060 Duplicate scans inflate waste totals

Module: MOD-15 Waste collection and disposal. Delivery: R1. Origin: HOSP-060.
Owner: Waste management lead. Workflow: WF-015.

The system shall use unique container events and deduplicated weights.

Acceptance: A repeated scan cannot add the same container weight twice.

## REQ-061 Room status changes before cleaning is complete

Module: MOD-16 Infection prevention and housekeeping. Delivery: R2. Origin: HOSP-061.
Owner: IPC lead. Workflow: WF-034.

The system shall require defined cleaning task and supervisor exception.

Acceptance: A cleaning task must meet approved completion criteria before readiness.

## REQ-062 Isolation requirements are not communicated

Module: MOD-16 Infection prevention and housekeeping. Delivery: R2. Origin: HOSP-062.
Owner: IPC lead. Workflow: WF-034.

The system shall display scoped approved precautions to relevant staff.

Acceptance: Precautions are visible only to relevant permitted staff.

## REQ-063 Cleaning supplies run out

Module: MOD-16 Infection prevention and housekeeping. Delivery: R2. Origin: HOSP-063.
Owner: IPC lead. Workflow: WF-034.

The system shall link housekeeping stock to reorder tasks.

Acceptance: Supply shortage tasks reference item/location and actual stock.

## REQ-064 Surveillance data lacks denominators

Module: MOD-16 Infection prevention and housekeeping. Delivery: R2. Origin: HOSP-064.
Owner: IPC lead. Workflow: WF-034.

The system shall record locally defined definitions and denominator sources.

Acceptance: A surveillance metric declares case definition period and denominator.

## REQ-065 Team room and equipment availability conflict

Module: MOD-17 Theatre and sterile services. Delivery: R3. Origin: HOSP-065.
Owner: Theatre coordinator. Workflow: WF-016.

The system shall coordinate resource readiness and approved scheduling.

Acceptance: A theatre booking checks named team room and required resources.

## REQ-066 Required implant or instrument is missing

Module: MOD-17 Theatre and sterile services. Delivery: R3. Origin: HOSP-066.
Owner: Theatre coordinator. Workflow: WF-016.

The system shall reserve supplies and confirm readiness.

Acceptance: Missing implant/tray readiness remains an explicit unresolved dependency.

## REQ-067 Sterilized tray cannot be traced

Module: MOD-17 Theatre and sterile services. Delivery: R3. Origin: HOSP-067.
Owner: Theatre coordinator. Workflow: WF-016.

The system shall record tray cycle release and procedure linkage.

Acceptance: A failed processing cycle cannot release a sterile tray.

## REQ-068 Case cancellation reason is lost

Module: MOD-17 Theatre and sterile services. Delivery: R3. Origin: HOSP-068.
Owner: Theatre coordinator. Workflow: WF-016.

The system shall capture reason and downstream stock or booking changes.

Acceptance: Cancelled procedures preserve reasons and reconcile reserved resources.

## REQ-069 Component availability and expiry are unclear

Module: MOD-18 Blood bank and transfusion. Delivery: R3. Origin: HOSP-069.
Owner: Blood bank lead. Workflow: WF-017.

The system shall track component-level state and controlled reservations.

Acceptance: Component identity and allowed state are preserved through reservation.

## REQ-070 Sample and recipient identities diverge

Module: MOD-18 Blood bank and transfusion. Delivery: R3. Origin: HOSP-070.
Owner: Blood bank lead. Workflow: WF-017.

The system shall use approved identity and compatibility checkpoints.

Acceptance: Recipient/sample mismatch stops the ordinary compatibility path.

## REQ-071 Issued component is not reconciled

Module: MOD-18 Blood bank and transfusion. Delivery: R3. Origin: HOSP-071.
Owner: Blood bank lead. Workflow: WF-017.

The system shall track issue return transfusion and disposal outcomes.

Acceptance: Issued component has a documented transfused returned or disposed outcome.

## REQ-072 Transfusion reaction is not escalated

Module: MOD-18 Blood bank and transfusion. Delivery: R3. Origin: HOSP-072.
Owner: Blood bank lead. Workflow: WF-017.

The system shall provide clinician-led reaction reporting and investigation.

Acceptance: Reaction reporting creates immediate professional review under local policy.

## REQ-073 Discharge tasks have no common owner

Module: MOD-19 Discharge and continuity. Delivery: R2. Origin: HOSP-073.
Owner: Ward clinical lead. Workflow: WF-018.

The system shall show readiness and named pending dependencies.

Acceptance: Discharge readiness shows each required owner and outstanding dependency.

## REQ-074 Pending tests are abandoned after discharge

Module: MOD-19 Discharge and continuity. Delivery: R2. Origin: HOSP-074.
Owner: Ward clinical lead. Workflow: WF-018.

The system shall assign continuing result follow-up responsibility.

Acceptance: Pending tests retain a named owner after physical departure.

## REQ-075 Patient does not understand instructions

Module: MOD-19 Discharge and continuity. Delivery: R2. Origin: HOSP-075.
Owner: Ward clinical lead. Workflow: WF-018.

The system shall provide reviewed plain-language plan and teach-back record.

Acceptance: Instructions are versioned reviewed and available in the selected language.

## REQ-076 Follow-up appointment is not arranged

Module: MOD-19 Discharge and continuity. Delivery: R2. Origin: HOSP-076.
Owner: Ward clinical lead. Workflow: WF-018.

The system shall track booked appointment or documented referral handover.

Acceptance: Referral is complete only at the defined receiving acknowledgment.

## REQ-077 Services performed are missing from charges

Module: MOD-20 Billing and cashier. Delivery: R1. Origin: HOSP-077.
Owner: Finance supervisor. Workflow: WF-019.

The system shall reconcile completed billable services with charge ledger.

Acceptance: A cancelled service cannot remain an unexplained final charge.

## REQ-078 Discounts refunds and voids lack approval

Module: MOD-20 Billing and cashier. Delivery: R1. Origin: HOSP-078.
Owner: Finance supervisor. Workflow: WF-019.

The system shall use approval limits and immutable reversal records.

Acceptance: Refund or void preserves original transaction and approval authority.

## REQ-079 Payment status is guessed after timeout

Module: MOD-20 Billing and cashier. Delivery: R1. Origin: HOSP-079.
Owner: Finance supervisor. Workflow: WF-019.

The system shall reconcile provider references before marking paid.

Acceptance: Unknown payment status triggers reconciliation rather than a new charge.

## REQ-080 Cash totals differ at shift close

Module: MOD-20 Billing and cashier. Delivery: R1. Origin: HOSP-080.
Owner: Finance supervisor. Workflow: WF-019.

The system shall use till sessions reconciliation and variance explanation.

Acceptance: Cash-session close records variance and accountable review.

## REQ-081 Coverage authorization is missing

Module: MOD-21 Insurance and payer claims. Delivery: R2. Origin: HOSP-081.
Owner: Claims supervisor. Workflow: WF-019.

The system shall track payer response documents and expiry.

Acceptance: Expired payer authorization is flagged before the governed claim step.

## REQ-082 Claims rejected for incomplete data

Module: MOD-21 Insurance and payer claims. Delivery: R2. Origin: HOSP-082.
Owner: Claims supervisor. Workflow: WF-019.

The system shall validate required payer fields and manage rejection queue.

Acceptance: Rejected claims preserve submitted versions and correction history.

## REQ-083 Patient liability is unclear

Module: MOD-21 Insurance and payer claims. Delivery: R2. Origin: HOSP-083.
Owner: Claims supervisor. Workflow: WF-019.

The system shall show estimates and reconciled final responsibility.

Acceptance: Estimate and reconciled patient/payer liability display separately.

## REQ-084 Denied claim loses appeal deadline

Module: MOD-21 Insurance and payer claims. Delivery: R2. Origin: HOSP-084.
Owner: Claims supervisor. Workflow: WF-019.

The system shall assign appeal ownership and policy deadline.

Acceptance: Appeal deadlines produce assigned tasks with policy provenance.

## REQ-085 Leave creates uncovered roles

Module: MOD-22 Staff rosters and credentials. Delivery: R2. Origin: HOSP-085.
Owner: HR and department lead. Workflow: WF-026.

The system shall flag coverage gaps for manager assignment.

Acceptance: Uncovered qualified roles remain visible after approved leave.

## REQ-086 Credential renewal is missed

Module: MOD-22 Staff rosters and credentials. Delivery: R2. Origin: HOSP-086.
Owner: HR and department lead. Workflow: WF-026.

The system shall track verification and renewal tasks.

Acceptance: Expired credentials remove governed permissions without erasing history.

## REQ-087 Shift swaps bypass approval

Module: MOD-22 Staff rosters and credentials. Delivery: R2. Origin: HOSP-087.
Owner: HR and department lead. Workflow: WF-026.

The system shall require role eligibility and supervisor acceptance.

Acceptance: Shift swaps require eligibility and configured approval.

## REQ-088 Attendance metrics hide unsafe workload

Module: MOD-22 Staff rosters and credentials. Delivery: R2. Origin: HOSP-088.
Owner: HR and department lead. Workflow: WF-026.

The system shall show workload context with restricted staff access.

Acceptance: Restricted workload data are not exposed to unrelated users.

## REQ-089 Device location and availability are unknown

Module: MOD-23 Equipment and facilities. Delivery: R2. Origin: HOSP-089.
Owner: Biomedical engineering lead. Workflow: WF-020.

The system shall maintain asset inventory and service state.

Acceptance: An unavailable asset is not advertised as usable capacity.

## REQ-090 Calibration or preventive service is overdue

Module: MOD-23 Equipment and facilities. Delivery: R2. Origin: HOSP-090.
Owner: Biomedical engineering lead. Workflow: WF-020.

The system shall schedule maintenance and restrict use per policy.

Acceptance: Overdue calibration/service produces an actionable owner task.

## REQ-091 Repair does not restore readiness reliably

Module: MOD-23 Equipment and facilities. Delivery: R2. Origin: HOSP-091.
Owner: Biomedical engineering lead. Workflow: WF-020.

The system shall record qualified return-to-service confirmation.

Acceptance: Return-to-service requires a qualified recorded check.

## REQ-092 Oxygen power or water disruption is missed

Module: MOD-23 Equipment and facilities. Delivery: R2. Origin: HOSP-092.
Owner: Biomedical engineering lead. Workflow: WF-020.

The system shall log infrastructure incidents and contingency ownership.

Acceptance: Utility outage links affected areas and contingency ownership.

## REQ-093 Patients cannot complete booking unaided

Module: MOD-24 Patient portal and caregivers. Delivery: R1. Origin: HOSP-093.
Owner: Patient services lead. Workflow: WF-021.

The system shall provide accessible assisted and multilingual pathways.

Acceptance: Booking and report tasks support assisted and accessible alternatives.

## REQ-094 Lab values appear without next steps

Module: MOD-24 Patient portal and caregivers. Delivery: R1. Origin: HOSP-094.
Owner: Patient services lead. Workflow: WF-021.

The system shall show reviewed context and care-team contact.

Acceptance: Released lab data show units ranges source and contact route.

## REQ-095 Caregiver access is too broad

Module: MOD-24 Patient portal and caregivers. Delivery: R2. Origin: HOSP-095.
Owner: Patient services lead. Workflow: WF-021.

The system shall use verified scoped revocable proxy grants.

Acceptance: Revoking a proxy blocks new reads and invalidates future download grants.

## REQ-096 Patient corrections silently overwrite records

Module: MOD-24 Patient portal and caregivers. Delivery: R1. Origin: HOSP-096.
Owner: Patient services lead. Workflow: WF-021.

The system shall route correction requests through accountable review.

Acceptance: A correction request cannot overwrite signed clinical content.

## REQ-097 Meals conflict with current authorized diet

Module: MOD-25 Nutrition laundry and transport. Delivery: R3. Origin: HOSP-097.
Owner: Support services manager. Workflow: WF-023, WF-024, WF-025.

The system shall track reviewed diet order and delivery exceptions.

Acceptance: A changed reviewed diet order updates outstanding meal tasks.

## REQ-098 Linen availability or segregation fails

Module: MOD-25 Nutrition laundry and transport. Delivery: R3. Origin: HOSP-098.
Owner: Support services manager. Workflow: WF-023, WF-024, WF-025.

The system shall record issue return collection and stock status.

Acceptance: Linen issue and return quantities reconcile with loss reasons.

## REQ-099 Porter or ambulance request has no owner

Module: MOD-25 Nutrition laundry and transport. Delivery: R3. Origin: HOSP-099.
Owner: Support services manager. Workflow: WF-023, WF-024, WF-025.

The system shall assign request acceptance pickup and arrival.

Acceptance: Transport requires a receiving acknowledgment and failure route.

## REQ-100 Support work competes without prioritization

Module: MOD-25 Nutrition laundry and transport. Delivery: R3. Origin: HOSP-100.
Owner: Support services manager. Workflow: WF-023, WF-024, WF-025.

The system shall show service queue with department-approved priorities.

Acceptance: Support priority changes retain authorized actor and reason.

## REQ-101 Newborn and parent records are confused

Module: MOD-26 Maternity pediatrics and specialty care. Delivery: R3. Origin: HOSP-101.
Owner: Specialty clinical lead. Workflow: WF-027, WF-028.

The system shall maintain verified relationship and distinct identities.

Acceptance: Newborn and parent have distinct verified-linked identities.

## REQ-102 Age or specialty changes consent needs

Module: MOD-26 Maternity pediatrics and specialty care. Delivery: R3. Origin: HOSP-102.
Owner: Specialty clinical lead. Workflow: WF-027, WF-028.

The system shall configure reviewed local consent and proxy policies.

Acceptance: Consent/proxy transitions use approved local age/service policy.

## REQ-103 Recurring treatment has linked resource needs

Module: MOD-26 Maternity pediatrics and specialty care. Delivery: R3. Origin: HOSP-103.
Owner: Specialty clinical lead. Workflow: WF-027, WF-028.

The system shall coordinate longitudinal appointments and supplies.

Acceptance: Recurring treatment reserves named resources without duplicating demand.

## REQ-104 Specialty orders require extra safeguards

Module: MOD-26 Maternity pediatrics and specialty care. Delivery: R3. Origin: HOSP-104.
Owner: Specialty clinical lead. Workflow: WF-027, WF-028.

The system shall use specialty-reviewed protocols outside generic MVP.

Acceptance: Specialty protocol versions require clinical approval before use.

## REQ-105 Identity and custody documentation is incomplete

Module: MOD-27 Mortuary and medico-legal records. Delivery: R3. Origin: HOSP-105.
Owner: Authorized hospital officer. Workflow: WF-029.

The system shall require controlled identity and custody checkpoints.

Acceptance: Mortuary receipt and each custody event preserve verified identity.

## REQ-106 Release authority is unclear

Module: MOD-27 Mortuary and medico-legal records. Delivery: R3. Origin: HOSP-106.
Owner: Authorized hospital officer. Workflow: WF-029.

The system shall record required authorization and recipient verification.

Acceptance: Release requires the configured authorized person and evidence.

## REQ-107 Sensitive documents have broad access

Module: MOD-27 Mortuary and medico-legal records. Delivery: R3. Origin: HOSP-107.
Owner: Authorized hospital officer. Workflow: WF-029.

The system shall restrict roles and retain auditable access.

Acceptance: Sensitive medico-legal records enforce restricted access and audit.

## REQ-108 Legal hold conflicts with normal deletion

Module: MOD-27 Mortuary and medico-legal records. Delivery: R3. Origin: HOSP-108.
Owner: Authorized hospital officer. Workflow: WF-029.

The system shall track hold review and approved retention exceptions.

Acceptance: A legal hold prevents prohibited routine deletion.

## REQ-109 Near misses go unreported

Module: MOD-28 Quality incidents and complaints. Delivery: R2. Origin: HOSP-109.
Owner: Quality and patient relations lead. Workflow: WF-030.

The system shall provide accessible reporting and feedback process.

Acceptance: Incident reports retain provenance and appropriate confidentiality.

## REQ-110 Complaint is closed without resolution

Module: MOD-28 Quality incidents and complaints. Delivery: R2. Origin: HOSP-110.
Owner: Quality and patient relations lead. Workflow: WF-030.

The system shall assign investigation response and appeal ownership.

Acceptance: A complaint outcome includes response evidence and appeal route.

## REQ-111 Corrective actions are not completed

Module: MOD-28 Quality incidents and complaints. Delivery: R2. Origin: HOSP-111.
Owner: Quality and patient relations lead. Workflow: WF-030.

The system shall track action due date verification and recurrence.

Acceptance: Corrective action cannot close without the required verification.

## REQ-112 Metrics hide definition changes

Module: MOD-28 Quality incidents and complaints. Delivery: R2. Origin: HOSP-112.
Owner: Quality and patient relations lead. Workflow: WF-030.

The system shall version measure definitions and preserve source denominators.

Acceptance: Changed metric definitions do not relabel historical values silently.

## REQ-113 Multiple systems use different identifiers

Module: MOD-29 Interoperability and data quality. Delivery: R2. Origin: HOSP-113.
Owner: Integration lead. Workflow: WF-039.

The system shall maintain verified cross-system identity mappings.

Acceptance: Cross-system identity mappings require verified provenance.

## REQ-114 Units codes or timestamps lose meaning

Module: MOD-29 Interoperability and data quality. Delivery: R2. Origin: HOSP-114.
Owner: Integration lead. Workflow: WF-039.

The system shall validate mappings profiles units and time zones.

Acceptance: Unknown codes units or timestamp semantics enter review.

## REQ-115 Failed interface messages vanish

Module: MOD-29 Interoperability and data quality. Delivery: R2. Origin: HOSP-115.
Owner: Integration lead. Workflow: WF-039.

The system shall use retry dead-letter queue and reconciliation.

Acceptance: Repeated interface failures reach an owned dead-letter queue.

## REQ-116 Import creates duplicate orders or results

Module: MOD-29 Interoperability and data quality. Delivery: R2. Origin: HOSP-116.
Owner: Integration lead. Workflow: WF-039.

The system shall use source identifiers idempotency and provenance.

Acceptance: Replayed source message IDs do not duplicate orders or results.

## REQ-117 Shared accounts remove accountability

Module: MOD-30 Security privacy and downtime. Delivery: R1. Origin: HOSP-117.
Owner: IT and privacy lead. Workflow: WF-022.

The system shall use individual identities roles and session controls.

Acceptance: Each write records the individual/delegated principal, not a shared username.

## REQ-118 Record links leak patient information

Module: MOD-30 Security privacy and downtime. Delivery: R1. Origin: HOSP-118.
Owner: IT and privacy lead. Workflow: WF-022.

The system shall enforce record-level authorization and scoped downloads.

Acceptance: Direct attachment requests enforce current record permissions.

## REQ-119 Backup exists but cannot be restored

Module: MOD-30 Security privacy and downtime. Delivery: R1. Origin: HOSP-119.
Owner: IT and privacy lead. Workflow: WF-022.

The system shall exercise restore with documented recovery objectives.

Acceptance: A restore exercise verifies records attachments and audit links.

## REQ-120 Network outage breaks daily work

Module: MOD-30 Security privacy and downtime. Delivery: R1. Origin: HOSP-120.
Owner: IT and privacy lead. Workflow: WF-022.

The system shall use approved downtime procedure and conflict review.

Acceptance: Offline/manual conflicts are reviewed before authoritative posting.

## REQ-121 Doctor and staff badges

Module: MOD-X Platform AI identity and response. Delivery: R1. Origin: current participant request.
Owner: Named domain owner in PRD; product owner assigns before implementation. Workflow: WF-031.

The system shall issue verified revocable staff badge instances with approved display fields.

Acceptance: Reissued/revoked badges cannot resolve as currently valid; badge scan never authenticates staff.

## REQ-122 Patient barcode wristbands

Module: MOD-X Platform AI identity and response. Delivery: R1. Origin: current participant request.
Owner: Named domain owner in PRD; product owner assigns before implementation. Workflow: WF-032.

The system shall issue print and revoke encounter-linked band instances with human-readable approved identifiers.

Acceptance: A lost-band reprint has a new instance and the old instance is flagged invalid.

## REQ-123 Two-identifier scan verification

Module: MOD-X Platform AI identity and response. Delivery: R1. Origin: current participant request.
Owner: Named domain owner in PRD; product owner assigns before implementation. Workflow: WF-032.

The system shall require the approved identity checks before governed care events, with mismatch and downtime routes.

Acceptance: A correct-looking barcode on the wrong patient does not remove the required two-identifier check.

## REQ-124 Emergency calls and drills

Module: MOD-X Platform AI identity and response. Delivery: R1. Origin: current participant request.
Owner: Named domain owner in PRD; product owner assigns before implementation. Workflow: WF-033.

The system shall support fast authorized live-call activation, scoped team routing, acknowledgment and stand-down with drill isolation.

Acceptance: The R1 drill cannot contact a live responder route; live operation remains gated by facility qualification.

## REQ-125 Outbreak and IPC response

Module: MOD-X Platform AI identity and response. Delivery: R2. Origin: current participant request.
Owner: Named domain owner in PRD; product owner assigns before implementation. Workflow: WF-034.

The system shall support reviewed signals, versioned case definition, restricted investigation and authorized response.

Acceptance: A statistical signal alone cannot declare an outbreak or automatically close a ward.

## REQ-126 Reviewed OCR capture

Module: MOD-X Platform AI identity and response. Delivery: R1. Origin: current participant request.
Owner: Named domain owner in PRD; product owner assigns before implementation. Workflow: WF-035.

The system shall extract supplier-document fields into a reviewable proposal linked to original source regions.

Acceptance: Incorrect unit batch expiry or amount can be corrected before commit; OCR cannot prove delivery.

## REQ-127 Patient surge forecast

Module: MOD-X Platform AI identity and response. Delivery: R1. Origin: current participant request.
Owner: Named domain owner in PRD; product owner assigns before implementation. Workflow: WF-036.

The system shall provide time-bucketed demand baselines and validated probabilistic forecasts where data permit.

Acceptance: A no-data install shows a labelled baseline/scenario or insufficient-data state, not fabricated accuracy.

## REQ-128 Bed capacity forecast

Module: MOD-X Platform AI identity and response. Delivery: R1. Origin: current participant request.
Owner: Named domain owner in PRD; product owner assigns before implementation. Workflow: WF-036.

The system shall separate actual staffed usable capacity from future scenario intervals and constraints.

Acceptance: Predicted discharge cannot release an occupied bed; R1 output is clearly labelled scenario/baseline.

## REQ-129 Medicine reorder advice

Module: MOD-X Platform AI identity and response. Delivery: R1. Origin: current participant request.
Owner: Named domain owner in PRD; product owner assigns before implementation. Workflow: WF-036.

The system shall produce policy/data-grounded reorder drafts constrained by unit lead time stock validity and approvals.

Acceptance: The proposal cannot become a supplier order without authorized procurement review.

## REQ-130 Grounded operational assistant

Module: MOD-X Platform AI identity and response. Delivery: R2. Origin: current participant request.
Owner: Named domain owner in PRD; product owner assigns before implementation. Workflow: WF-037.

The system shall explain permitted operational records with source links and deterministic totals.

Acceptance: A prompt asking for an unauthorized chart is refused without leaking it through a summary.

## REQ-131 MCP scoped reads and drafts

Module: MOD-X Platform AI identity and response. Delivery: R1. Origin: current participant request.
Owner: Named domain owner in PRD; product owner assigns before implementation. Workflow: WF-037.

The system shall expose allowlisted reads/proposals using delegated scoped credentials and shared API rules.

Acceptance: Wrong-audience and revoked credentials fail; inventory-only agents cannot access clinical records.

## REQ-132 MCP approval-bound execution

Module: MOD-X Platform AI identity and response. Delivery: R1. Origin: current participant request.
Owner: Named domain owner in PRD; product owner assigns before implementation. Workflow: WF-037.

The system shall bind any permitted action to exact payload version eligible approval expiry and idempotency.

Acceptance: Changing quantity patient or target after approval invalidates execution; repeated execution is not duplicated.

## REQ-133 CasaOS package

Module: MOD-X Platform AI identity and response. Delivery: R1. Origin: current participant request.
Owner: Named domain owner in PRD; product owner assigns before implementation. Workflow: WF-038.

The system shall deliver a qualified persistent container stack with setup health migrations backup and restore.

Acceptance: The declared CasaOS version installs and retains synthetic records across restart; restore is demonstrated.

## REQ-134 Windows application

Module: MOD-X Platform AI identity and response. Delivery: R1. Origin: current participant request.
Owner: Named domain owner in PRD; product owner assigns before implementation. Workflow: WF-038.

The system shall deliver an installable server-connected Windows client with qualified print/scan paths.

Acceptance: Install login scan print and reconnect are evidenced on the declared Windows target.

## REQ-135 Mobile application

Module: MOD-X Platform AI identity and response. Delivery: R1. Origin: current participant request.
Owner: Named domain owner in PRD; product owner assigns before implementation. Workflow: WF-038.

The system shall deliver Android staff/patient role experiences with secure connection camera scan and reviewed capture.

Acceptance: The physical device handles camera denial interruption wrong-server and cross-role access correctly.

## REQ-136 Unified operational monitoring

Module: MOD-X Platform AI identity and response. Delivery: R1. Origin: current participant request.
Owner: Named domain owner in PRD; product owner assigns before implementation. Workflow: WF-005.

The system shall show role-scoped money medicine patient bed task and system status with source drill-down.

Acceptance: Dashboard totals reconcile to source events and separate actual from projected or unavailable data.

## REQ-137 Core operation without AI

Module: MOD-X Platform AI identity and response. Delivery: R1. Origin: current participant request.
Owner: Named domain owner in PRD; product owner assigns before implementation. Workflow: WF-022.

The system shall keep structured operational work usable during model OCR or external-service failures.

Acceptance: Disabling the inference service does not prevent an authorized structured booking or dispense.

## REQ-138 Interoperability profiles

Module: MOD-X Platform AI identity and response. Delivery: R2. Origin: current participant request.
Owner: Named domain owner in PRD; product owner assigns before implementation. Workflow: WF-039.

The system shall use explicit versioned mappings and reconciliation for approved external systems.

Acceptance: An unknown unit/code cannot silently enter a signed report or dispense record.

## REQ-139 AI lifecycle and evidence

Module: MOD-X Platform AI identity and response. Delivery: R1. Origin: current participant request.
Owner: Named domain owner in PRD; product owner assigns before implementation. Workflow: WF-036.

The system shall register data/model versions evaluations freshness approvals fallbacks and disable controls.

Acceptance: Synthetic and unvalidated model runs cannot present as approved operational forecasts.

## REQ-140 Global facility policy configuration

Module: MOD-X Platform AI identity and response. Delivery: R1. Origin: current participant request.
Owner: Named domain owner in PRD; product owner assigns before implementation. Workflow: WF-034.

The system shall version localized identity currency unit consent retention waste emergency and approval policies.

Acceptance: An emergency-code label or waste category change preserves the version used by past events.
