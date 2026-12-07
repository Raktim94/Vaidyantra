# Global hospital problem catalogue

These 120 entries are author-created problem and requirement candidates across 30 workflow areas. They are not 120 observed hospital incidents or independently verified global complaints. Source numbers link to SOURCES.md and support domain context; entries without sources are explicitly workflow hypotheses. Confirm local practice with the named owner before implementation.

## 1 Registration and identity

Accountable discovery contact: Registration supervisor. Context sources: 8.

### HOSP-001 Possible duplicates and mixed identities

Proposed response: Search before creation and queue uncertain matches for human review.
Validation: Walk through the most recent example of: possible duplicates and mixed identities. Who handled it, what failed, and what existing tool was used?

### HOSP-002 Incorrect or incomplete demographics

Proposed response: Validate configurable fields and preserve correction history.
Validation: Walk through the most recent example of: incorrect or incomplete demographics. Who handled it, what failed, and what existing tool was used?

### HOSP-003 Unidentified emergency arrival

Proposed response: Create temporary identity with controlled later reconciliation.
Validation: Walk through the most recent example of: unidentified emergency arrival. Who handled it, what failed, and what existing tool was used?

### HOSP-004 Shared phone numbers and family records

Proposed response: Separate patient identity from contact and proxy identity.
Validation: Walk through the most recent example of: shared phone numbers and family records. Who handled it, what failed, and what existing tool was used?

## 2 Appointments and queues

Accountable discovery contact: Reception manager. Context sources: 15.

### HOSP-005 Two users claim the same slot

Proposed response: Reserve capacity atomically with expiring holds.
Validation: Walk through the most recent example of: two users claim the same slot. Who handled it, what failed, and what existing tool was used?

### HOSP-006 Clinician leave and overruns

Proposed response: Reschedule affected bookings and communicate uncertain delay.
Validation: Walk through the most recent example of: clinician leave and overruns. Who handled it, what failed, and what existing tool was used?

### HOSP-007 Walk-ins compete with booked visits

Proposed response: Support locally approved queue and urgent-care policies.
Validation: Walk through the most recent example of: walk-ins compete with booked visits. Who handled it, what failed, and what existing tool was used?

### HOSP-008 Cancelled slots remain unused

Proposed response: Offer waitlist invitations with explicit expiry.
Validation: Walk through the most recent example of: cancelled slots remain unused. Who handled it, what failed, and what existing tool was used?

## 3 Outpatient consultation

Accountable discovery contact: Clinical lead. Context sources: 14, 16.

### HOSP-009 Relevant history is difficult to find

Proposed response: Show longitudinal summary with source and date.
Validation: Walk through the most recent example of: relevant history is difficult to find. Who handled it, what failed, and what existing tool was used?

### HOSP-010 Unsigned or stale clinical notes

Proposed response: Track draft and signed records with amendments.
Validation: Walk through the most recent example of: unsigned or stale clinical notes. Who handled it, what failed, and what existing tool was used?

### HOSP-011 Orders lack an accountable owner

Proposed response: Assign order destination and responsible clinician.
Validation: Walk through the most recent example of: orders lack an accountable owner. Who handled it, what failed, and what existing tool was used?

### HOSP-012 Specialty forms differ

Proposed response: Use versioned specialty templates after staff validation.
Validation: Walk through the most recent example of: specialty forms differ. Who handled it, what failed, and what existing tool was used?

## 4 Emergency department

Accountable discovery contact: Emergency clinical lead. Context sources: 1.

### HOSP-013 Unknown identity during urgent arrival

Proposed response: Permit temporary registration without delaying care.
Validation: Walk through the most recent example of: unknown identity during urgent arrival. Who handled it, what failed, and what existing tool was used?

### HOSP-014 Triage and reassessment tasks get lost

Proposed response: Track clinician-approved priority and reassessment ownership.
Validation: Walk through the most recent example of: triage and reassessment tasks get lost. Who handled it, what failed, and what existing tool was used?

### HOSP-015 Boarding obscures patient location

Proposed response: Record actual location and accepted transfer status.
Validation: Walk through the most recent example of: boarding obscures patient location. Who handled it, what failed, and what existing tool was used?

### HOSP-016 Emergency downtime blocks access

Proposed response: Provide rehearsed paper workflow and reconciliation.
Validation: Walk through the most recent example of: emergency downtime blocks access. Who handled it, what failed, and what existing tool was used?

## 5 Admission transfer and beds

Accountable discovery contact: Bed manager. Context sources: 22.

### HOSP-017 A physically occupied bed looks available

Proposed response: Separate reserved occupied cleaning and unavailable states.
Validation: Walk through the most recent example of: a physically occupied bed looks available. Who handled it, what failed, and what existing tool was used?

### HOSP-018 Transfer request mistaken for acceptance

Proposed response: Require receiving-team acknowledgment.
Validation: Walk through the most recent example of: transfer request mistaken for acceptance. Who handled it, what failed, and what existing tool was used?

### HOSP-019 Bed type does not fit clinical needs

Proposed response: Record clinician-verified resource constraints.
Validation: Walk through the most recent example of: bed type does not fit clinical needs. Who handled it, what failed, and what existing tool was used?

### HOSP-020 Discharge paperwork delays bed turnover

Proposed response: Coordinate readiness tasks and cleaning notification.
Validation: Walk through the most recent example of: discharge paperwork delays bed turnover. Who handled it, what failed, and what existing tool was used?

## 6 Nursing and medication administration

Accountable discovery contact: Nurse lead. Context sources: 1, 4.

### HOSP-021 Shift tasks disappear at handover

Proposed response: Transfer pending tasks with receiver acknowledgment.
Validation: Walk through the most recent example of: shift tasks disappear at handover. Who handled it, what failed, and what existing tool was used?

### HOSP-022 Medication omitted or given twice

Proposed response: Record administration separately from dispensing.
Validation: Walk through the most recent example of: medication omitted or given twice. Who handled it, what failed, and what existing tool was used?

### HOSP-023 Deterioration reassessment is missed

Proposed response: Schedule locally approved observation tasks and escalation.
Validation: Walk through the most recent example of: deterioration reassessment is missed. Who handled it, what failed, and what existing tool was used?

### HOSP-024 Falls and pressure-care checks lack ownership

Proposed response: Use approved care tasks with completion and exception reasons.
Validation: Walk through the most recent example of: falls and pressure-care checks lack ownership. Who handled it, what failed, and what existing tool was used?

## 7 Laboratory specimens

Accountable discovery contact: Laboratory supervisor. Context sources: 7.

### HOSP-025 Wrong or unlabelled specimen

Proposed response: Match order patient and specimen at collection.
Validation: Walk through the most recent example of: wrong or unlabelled specimen. Who handled it, what failed, and what existing tool was used?

### HOSP-026 Sample unsuitable for analysis

Proposed response: Record rejection reason and recollection task.
Validation: Walk through the most recent example of: sample unsuitable for analysis. Who handled it, what failed, and what existing tool was used?

### HOSP-027 External send-out test disappears

Proposed response: Track destination expected return and reconciliation.
Validation: Walk through the most recent example of: external send-out test disappears. Who handled it, what failed, and what existing tool was used?

### HOSP-028 Analyzer results mismatch local test codes

Proposed response: Review mappings units and rejected interface messages.
Validation: Walk through the most recent example of: analyzer results mismatch local test codes. Who handled it, what failed, and what existing tool was used?

## 8 Results and follow-up

Accountable discovery contact: Ordering clinician. Context sources: 7, 9.

### HOSP-029 Report delivered but no action taken

Proposed response: Track review communication and follow-up separately.
Validation: Walk through the most recent example of: report delivered but no action taken. Who handled it, what failed, and what existing tool was used?

### HOSP-030 Responsible clinician is unavailable

Proposed response: Escalate to configured coverage staff.
Validation: Walk through the most recent example of: responsible clinician is unavailable. Who handled it, what failed, and what existing tool was used?

### HOSP-031 Corrected report leaves old advice in use

Proposed response: Version reports and notify responsible recipients.
Validation: Walk through the most recent example of: corrected report leaves old advice in use. Who handled it, what failed, and what existing tool was used?

### HOSP-032 Patient cannot access released report

Proposed response: Provide authenticated report access and support queue.
Validation: Walk through the most recent example of: patient cannot access released report. Who handled it, what failed, and what existing tool was used?

## 9 Radiology and imaging

Accountable discovery contact: Radiology lead. Context sources: 18.

### HOSP-033 Order appointment and report are disconnected

Proposed response: Track request scheduling performance and signed report.
Validation: Walk through the most recent example of: order appointment and report are disconnected. Who handled it, what failed, and what existing tool was used?

### HOSP-034 Patient or study identity mismatch

Proposed response: Reconcile patient and accession identifiers.
Validation: Walk through the most recent example of: patient or study identity mismatch. Who handled it, what failed, and what existing tool was used?

### HOSP-035 Equipment unavailability causes cancellations

Proposed response: Link maintenance status and affected appointments.
Validation: Walk through the most recent example of: equipment unavailability causes cancellations. Who handled it, what failed, and what existing tool was used?

### HOSP-036 Outside images are unavailable

Proposed response: Use authorized PACS import and provenance workflow.
Validation: Walk through the most recent example of: outside images are unavailable. Who handled it, what failed, and what existing tool was used?

## 10 Pharmacy POS

Accountable discovery contact: Pharmacist in charge. Context sources: 12, 14.

### HOSP-037 Dispensing chooses an ineligible batch

Proposed response: Block expired recalled and quarantined stock.
Validation: Walk through the most recent example of: dispensing chooses an ineligible batch. Who handled it, what failed, and what existing tool was used?

### HOSP-038 Prescription cannot be filled completely

Proposed response: Record partial dispense and remaining authorized quantity.
Validation: Walk through the most recent example of: prescription cannot be filled completely. Who handled it, what failed, and what existing tool was used?

### HOSP-039 POS retry creates duplicate transaction

Proposed response: Use idempotent sale and stock transactions.
Validation: Walk through the most recent example of: pos retry creates duplicate transaction. Who handled it, what failed, and what existing tool was used?

### HOSP-040 Returns silently re-enter saleable stock

Proposed response: Separate refund from pharmacist-approved stock disposition.
Validation: Walk through the most recent example of: returns silently re-enter saleable stock. Who handled it, what failed, and what existing tool was used?

## 11 Medication procurement

Accountable discovery contact: Procurement manager. Context sources: 12, 16.

### HOSP-041 Purchase order receipt and invoice disagree

Proposed response: Match quantities and prices with discrepancy approval.
Validation: Walk through the most recent example of: purchase order receipt and invoice disagree. Who handled it, what failed, and what existing tool was used?

### HOSP-042 Supplier lead time is uncertain

Proposed response: Track actual lead times and overdue orders.
Validation: Walk through the most recent example of: supplier lead time is uncertain. Who handled it, what failed, and what existing tool was used?

### HOSP-043 Emergency purchases bypass accountability

Proposed response: Use explicit urgent approval path and audit.
Validation: Walk through the most recent example of: emergency purchases bypass accountability. Who handled it, what failed, and what existing tool was used?

### HOSP-044 Rejected goods are counted as usable

Proposed response: Receive into inspection then accept or quarantine.
Validation: Walk through the most recent example of: rejected goods are counted as usable. Who handled it, what failed, and what existing tool was used?

## 12 Stores and ward stock

Accountable discovery contact: Stores manager. Context sources: 16.

### HOSP-045 Ward cupboards are invisible to central stock

Proposed response: Track item batch location and movement.
Validation: Walk through the most recent example of: ward cupboards are invisible to central stock. Who handled it, what failed, and what existing tool was used?

### HOSP-046 Pack conversion corrupts quantities

Proposed response: Define base units and verified conversion factors.
Validation: Walk through the most recent example of: pack conversion corrupts quantities. Who handled it, what failed, and what existing tool was used?

### HOSP-047 Physical counts disagree with ledger

Proposed response: Record blind counts and approved adjustments.
Validation: Walk through the most recent example of: physical counts disagree with ledger. Who handled it, what failed, and what existing tool was used?

### HOSP-048 Inter-ward transfer arrives short

Proposed response: Require dispatch receipt and discrepancy resolution.
Validation: Walk through the most recent example of: inter-ward transfer arrives short. Who handled it, what failed, and what existing tool was used?

## 13 Expiry recalls and cold chain

Accountable discovery contact: Pharmacist and quality lead. Context sources: 12.

### HOSP-049 Near-expiry stock is discovered too late

Proposed response: List eligible batches and propose authorized transfer.
Validation: Walk through the most recent example of: near-expiry stock is discovered too late. Who handled it, what failed, and what existing tool was used?

### HOSP-050 Recalled stock is still available

Proposed response: Quarantine matching lots across locations.
Validation: Walk through the most recent example of: recalled stock is still available. Who handled it, what failed, and what existing tool was used?

### HOSP-051 Temperature excursion is ignored

Proposed response: Record excursion and qualified disposition.
Validation: Walk through the most recent example of: temperature excursion is ignored. Who handled it, what failed, and what existing tool was used?

### HOSP-052 Write-off is confused with disposal

Proposed response: Create separate write-off and waste custody tasks.
Validation: Walk through the most recent example of: write-off is confused with disposal. Who handled it, what failed, and what existing tool was used?

## 14 Waste generation and segregation

Accountable discovery contact: Waste management lead. Context sources: 2.

### HOSP-053 Waste category or container is wrong

Proposed response: Apply facility-approved category and container policy.
Validation: Walk through the most recent example of: waste category or container is wrong. Who handled it, what failed, and what existing tool was used?

### HOSP-054 Waste origin cannot be traced

Proposed response: Identify container generation location and time.
Validation: Walk through the most recent example of: waste origin cannot be traced. Who handled it, what failed, and what existing tool was used?

### HOSP-055 Manual weight entry is unreliable

Proposed response: Store unit tare gross and net with validation.
Validation: Walk through the most recent example of: manual weight entry is unreliable. Who handled it, what failed, and what existing tool was used?

### HOSP-056 Sharps or chemical incidents are unreported

Proposed response: Route incident to responsible safety staff.
Validation: Walk through the most recent example of: sharps or chemical incidents are unreported. Who handled it, what failed, and what existing tool was used?

## 15 Waste collection and disposal

Accountable discovery contact: Waste management lead. Context sources: 2.

### HOSP-057 Collection is overdue

Proposed response: Alert against versioned local storage policy.
Validation: Walk through the most recent example of: collection is overdue. Who handled it, what failed, and what existing tool was used?

### HOSP-058 Pickup has no verifiable handover

Proposed response: Record sender receiver time and destination.
Validation: Walk through the most recent example of: pickup has no verifiable handover. Who handled it, what failed, and what existing tool was used?

### HOSP-059 Treatment proof is missing

Proposed response: Keep disposal pending until authorized evidence reviewed.
Validation: Walk through the most recent example of: treatment proof is missing. Who handled it, what failed, and what existing tool was used?

### HOSP-060 Duplicate scans inflate waste totals

Proposed response: Use unique container events and deduplicated weights.
Validation: Walk through the most recent example of: duplicate scans inflate waste totals. Who handled it, what failed, and what existing tool was used?

## 16 Infection prevention and housekeeping

Accountable discovery contact: IPC lead. Context sources: 3.

### HOSP-061 Room status changes before cleaning is complete

Proposed response: Require defined cleaning task and supervisor exception.
Validation: Walk through the most recent example of: room status changes before cleaning is complete. Who handled it, what failed, and what existing tool was used?

### HOSP-062 Isolation requirements are not communicated

Proposed response: Display scoped approved precautions to relevant staff.
Validation: Walk through the most recent example of: isolation requirements are not communicated. Who handled it, what failed, and what existing tool was used?

### HOSP-063 Cleaning supplies run out

Proposed response: Link housekeeping stock to reorder tasks.
Validation: Walk through the most recent example of: cleaning supplies run out. Who handled it, what failed, and what existing tool was used?

### HOSP-064 Surveillance data lacks denominators

Proposed response: Record locally defined definitions and denominator sources.
Validation: Walk through the most recent example of: surveillance data lacks denominators. Who handled it, what failed, and what existing tool was used?

## 17 Theatre and sterile services

Accountable discovery contact: Theatre coordinator. Context sources: None directly reviewed for this specialty; field validation required.

### HOSP-065 Team room and equipment availability conflict

Proposed response: Coordinate resource readiness and approved scheduling.
Validation: Walk through the most recent example of: team room and equipment availability conflict. Who handled it, what failed, and what existing tool was used?

### HOSP-066 Required implant or instrument is missing

Proposed response: Reserve supplies and confirm readiness.
Validation: Walk through the most recent example of: required implant or instrument is missing. Who handled it, what failed, and what existing tool was used?

### HOSP-067 Sterilized tray cannot be traced

Proposed response: Record tray cycle release and procedure linkage.
Validation: Walk through the most recent example of: sterilized tray cannot be traced. Who handled it, what failed, and what existing tool was used?

### HOSP-068 Case cancellation reason is lost

Proposed response: Capture reason and downstream stock or booking changes.
Validation: Walk through the most recent example of: case cancellation reason is lost. Who handled it, what failed, and what existing tool was used?

## 18 Blood bank and transfusion

Accountable discovery contact: Blood bank lead. Context sources: None directly reviewed for this specialty; field validation required.

### HOSP-069 Component availability and expiry are unclear

Proposed response: Track component-level state and controlled reservations.
Validation: Walk through the most recent example of: component availability and expiry are unclear. Who handled it, what failed, and what existing tool was used?

### HOSP-070 Sample and recipient identities diverge

Proposed response: Use approved identity and compatibility checkpoints.
Validation: Walk through the most recent example of: sample and recipient identities diverge. Who handled it, what failed, and what existing tool was used?

### HOSP-071 Issued component is not reconciled

Proposed response: Track issue return transfusion and disposal outcomes.
Validation: Walk through the most recent example of: issued component is not reconciled. Who handled it, what failed, and what existing tool was used?

### HOSP-072 Transfusion reaction is not escalated

Proposed response: Provide clinician-led reaction reporting and investigation.
Validation: Walk through the most recent example of: transfusion reaction is not escalated. Who handled it, what failed, and what existing tool was used?

## 19 Discharge and continuity

Accountable discovery contact: Ward clinical lead. Context sources: 5.

### HOSP-073 Discharge tasks have no common owner

Proposed response: Show readiness and named pending dependencies.
Validation: Walk through the most recent example of: discharge tasks have no common owner. Who handled it, what failed, and what existing tool was used?

### HOSP-074 Pending tests are abandoned after discharge

Proposed response: Assign continuing result follow-up responsibility.
Validation: Walk through the most recent example of: pending tests are abandoned after discharge. Who handled it, what failed, and what existing tool was used?

### HOSP-075 Patient does not understand instructions

Proposed response: Provide reviewed plain-language plan and teach-back record.
Validation: Walk through the most recent example of: patient does not understand instructions. Who handled it, what failed, and what existing tool was used?

### HOSP-076 Follow-up appointment is not arranged

Proposed response: Track booked appointment or documented referral handover.
Validation: Walk through the most recent example of: follow-up appointment is not arranged. Who handled it, what failed, and what existing tool was used?

## 20 Billing and cashier

Accountable discovery contact: Finance supervisor. Context sources: 14, 16.

### HOSP-077 Services performed are missing from charges

Proposed response: Reconcile completed billable services with charge ledger.
Validation: Walk through the most recent example of: services performed are missing from charges. Who handled it, what failed, and what existing tool was used?

### HOSP-078 Discounts refunds and voids lack approval

Proposed response: Use approval limits and immutable reversal records.
Validation: Walk through the most recent example of: discounts refunds and voids lack approval. Who handled it, what failed, and what existing tool was used?

### HOSP-079 Payment status is guessed after timeout

Proposed response: Reconcile provider references before marking paid.
Validation: Walk through the most recent example of: payment status is guessed after timeout. Who handled it, what failed, and what existing tool was used?

### HOSP-080 Cash totals differ at shift close

Proposed response: Use till sessions reconciliation and variance explanation.
Validation: Walk through the most recent example of: cash totals differ at shift close. Who handled it, what failed, and what existing tool was used?

## 21 Insurance and payer claims

Accountable discovery contact: Claims supervisor. Context sources: None directly reviewed for this specialty; field validation required.

### HOSP-081 Coverage authorization is missing

Proposed response: Track payer response documents and expiry.
Validation: Walk through the most recent example of: coverage authorization is missing. Who handled it, what failed, and what existing tool was used?

### HOSP-082 Claims rejected for incomplete data

Proposed response: Validate required payer fields and manage rejection queue.
Validation: Walk through the most recent example of: claims rejected for incomplete data. Who handled it, what failed, and what existing tool was used?

### HOSP-083 Patient liability is unclear

Proposed response: Show estimates and reconciled final responsibility.
Validation: Walk through the most recent example of: patient liability is unclear. Who handled it, what failed, and what existing tool was used?

### HOSP-084 Denied claim loses appeal deadline

Proposed response: Assign appeal ownership and policy deadline.
Validation: Walk through the most recent example of: denied claim loses appeal deadline. Who handled it, what failed, and what existing tool was used?

## 22 Staff rosters and credentials

Accountable discovery contact: HR and department lead. Context sources: None directly reviewed for this specialty; field validation required.

### HOSP-085 Leave creates uncovered roles

Proposed response: Flag coverage gaps for manager assignment.
Validation: Walk through the most recent example of: leave creates uncovered roles. Who handled it, what failed, and what existing tool was used?

### HOSP-086 Credential renewal is missed

Proposed response: Track verification and renewal tasks.
Validation: Walk through the most recent example of: credential renewal is missed. Who handled it, what failed, and what existing tool was used?

### HOSP-087 Shift swaps bypass approval

Proposed response: Require role eligibility and supervisor acceptance.
Validation: Walk through the most recent example of: shift swaps bypass approval. Who handled it, what failed, and what existing tool was used?

### HOSP-088 Attendance metrics hide unsafe workload

Proposed response: Show workload context with restricted staff access.
Validation: Walk through the most recent example of: attendance metrics hide unsafe workload. Who handled it, what failed, and what existing tool was used?

## 23 Equipment and facilities

Accountable discovery contact: Biomedical engineering lead. Context sources: 13.

### HOSP-089 Device location and availability are unknown

Proposed response: Maintain asset inventory and service state.
Validation: Walk through the most recent example of: device location and availability are unknown. Who handled it, what failed, and what existing tool was used?

### HOSP-090 Calibration or preventive service is overdue

Proposed response: Schedule maintenance and restrict use per policy.
Validation: Walk through the most recent example of: calibration or preventive service is overdue. Who handled it, what failed, and what existing tool was used?

### HOSP-091 Repair does not restore readiness reliably

Proposed response: Record qualified return-to-service confirmation.
Validation: Walk through the most recent example of: repair does not restore readiness reliably. Who handled it, what failed, and what existing tool was used?

### HOSP-092 Oxygen power or water disruption is missed

Proposed response: Log infrastructure incidents and contingency ownership.
Validation: Walk through the most recent example of: oxygen power or water disruption is missed. Who handled it, what failed, and what existing tool was used?

## 24 Patient portal and caregivers

Accountable discovery contact: Patient services lead. Context sources: 10, 11.

### HOSP-093 Patients cannot complete booking unaided

Proposed response: Provide accessible assisted and multilingual pathways.
Validation: Walk through the most recent example of: patients cannot complete booking unaided. Who handled it, what failed, and what existing tool was used?

### HOSP-094 Lab values appear without next steps

Proposed response: Show reviewed context and care-team contact.
Validation: Walk through the most recent example of: lab values appear without next steps. Who handled it, what failed, and what existing tool was used?

### HOSP-095 Caregiver access is too broad

Proposed response: Use verified scoped revocable proxy grants.
Validation: Walk through the most recent example of: caregiver access is too broad. Who handled it, what failed, and what existing tool was used?

### HOSP-096 Patient corrections silently overwrite records

Proposed response: Route correction requests through accountable review.
Validation: Walk through the most recent example of: patient corrections silently overwrite records. Who handled it, what failed, and what existing tool was used?

## 25 Nutrition laundry and transport

Accountable discovery contact: Support services manager. Context sources: None directly reviewed for this specialty; field validation required.

### HOSP-097 Meals conflict with current authorized diet

Proposed response: Track reviewed diet order and delivery exceptions.
Validation: Walk through the most recent example of: meals conflict with current authorized diet. Who handled it, what failed, and what existing tool was used?

### HOSP-098 Linen availability or segregation fails

Proposed response: Record issue return collection and stock status.
Validation: Walk through the most recent example of: linen availability or segregation fails. Who handled it, what failed, and what existing tool was used?

### HOSP-099 Porter or ambulance request has no owner

Proposed response: Assign request acceptance pickup and arrival.
Validation: Walk through the most recent example of: porter or ambulance request has no owner. Who handled it, what failed, and what existing tool was used?

### HOSP-100 Support work competes without prioritization

Proposed response: Show service queue with department-approved priorities.
Validation: Walk through the most recent example of: support work competes without prioritization. Who handled it, what failed, and what existing tool was used?

## 26 Maternity pediatrics and specialty care

Accountable discovery contact: Specialty clinical lead. Context sources: None directly reviewed for this specialty; field validation required.

### HOSP-101 Newborn and parent records are confused

Proposed response: Maintain verified relationship and distinct identities.
Validation: Walk through the most recent example of: newborn and parent records are confused. Who handled it, what failed, and what existing tool was used?

### HOSP-102 Age or specialty changes consent needs

Proposed response: Configure reviewed local consent and proxy policies.
Validation: Walk through the most recent example of: age or specialty changes consent needs. Who handled it, what failed, and what existing tool was used?

### HOSP-103 Recurring treatment has linked resource needs

Proposed response: Coordinate longitudinal appointments and supplies.
Validation: Walk through the most recent example of: recurring treatment has linked resource needs. Who handled it, what failed, and what existing tool was used?

### HOSP-104 Specialty orders require extra safeguards

Proposed response: Use specialty-reviewed protocols outside generic MVP.
Validation: Walk through the most recent example of: specialty orders require extra safeguards. Who handled it, what failed, and what existing tool was used?

## 27 Mortuary and medico-legal records

Accountable discovery contact: Authorized hospital officer. Context sources: None directly reviewed for this specialty; field validation required.

### HOSP-105 Identity and custody documentation is incomplete

Proposed response: Require controlled identity and custody checkpoints.
Validation: Walk through the most recent example of: identity and custody documentation is incomplete. Who handled it, what failed, and what existing tool was used?

### HOSP-106 Release authority is unclear

Proposed response: Record required authorization and recipient verification.
Validation: Walk through the most recent example of: release authority is unclear. Who handled it, what failed, and what existing tool was used?

### HOSP-107 Sensitive documents have broad access

Proposed response: Restrict roles and retain auditable access.
Validation: Walk through the most recent example of: sensitive documents have broad access. Who handled it, what failed, and what existing tool was used?

### HOSP-108 Legal hold conflicts with normal deletion

Proposed response: Track hold review and approved retention exceptions.
Validation: Walk through the most recent example of: legal hold conflicts with normal deletion. Who handled it, what failed, and what existing tool was used?

## 28 Quality incidents and complaints

Accountable discovery contact: Quality and patient relations lead. Context sources: 1.

### HOSP-109 Near misses go unreported

Proposed response: Provide accessible reporting and feedback process.
Validation: Walk through the most recent example of: near misses go unreported. Who handled it, what failed, and what existing tool was used?

### HOSP-110 Complaint is closed without resolution

Proposed response: Assign investigation response and appeal ownership.
Validation: Walk through the most recent example of: complaint is closed without resolution. Who handled it, what failed, and what existing tool was used?

### HOSP-111 Corrective actions are not completed

Proposed response: Track action due date verification and recurrence.
Validation: Walk through the most recent example of: corrective actions are not completed. Who handled it, what failed, and what existing tool was used?

### HOSP-112 Metrics hide definition changes

Proposed response: Version measure definitions and preserve source denominators.
Validation: Walk through the most recent example of: metrics hide definition changes. Who handled it, what failed, and what existing tool was used?

## 29 Interoperability and data quality

Accountable discovery contact: Integration lead. Context sources: 19, 20.

### HOSP-113 Multiple systems use different identifiers

Proposed response: Maintain verified cross-system identity mappings.
Validation: Walk through the most recent example of: multiple systems use different identifiers. Who handled it, what failed, and what existing tool was used?

### HOSP-114 Units codes or timestamps lose meaning

Proposed response: Validate mappings profiles units and time zones.
Validation: Walk through the most recent example of: units codes or timestamps lose meaning. Who handled it, what failed, and what existing tool was used?

### HOSP-115 Failed interface messages vanish

Proposed response: Use retry dead-letter queue and reconciliation.
Validation: Walk through the most recent example of: failed interface messages vanish. Who handled it, what failed, and what existing tool was used?

### HOSP-116 Import creates duplicate orders or results

Proposed response: Use source identifiers idempotency and provenance.
Validation: Walk through the most recent example of: import creates duplicate orders or results. Who handled it, what failed, and what existing tool was used?

## 30 Security privacy and downtime

Accountable discovery contact: IT and privacy lead. Context sources: 21.

### HOSP-117 Shared accounts remove accountability

Proposed response: Use individual identities roles and session controls.
Validation: Walk through the most recent example of: shared accounts remove accountability. Who handled it, what failed, and what existing tool was used?

### HOSP-118 Record links leak patient information

Proposed response: Enforce record-level authorization and scoped downloads.
Validation: Walk through the most recent example of: record links leak patient information. Who handled it, what failed, and what existing tool was used?

### HOSP-119 Backup exists but cannot be restored

Proposed response: Exercise restore with documented recovery objectives.
Validation: Walk through the most recent example of: backup exists but cannot be restored. Who handled it, what failed, and what existing tool was used?

### HOSP-120 Network outage breaks daily work

Proposed response: Use approved downtime procedure and conflict review.
Validation: Walk through the most recent example of: network outage breaks daily work. Who handled it, what failed, and what existing tool was used?
