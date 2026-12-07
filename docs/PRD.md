# Hospital Operations Platform product requirements

Version 1.0 draft. Date 7 December 2026. This draft predates the Vaidyantra name; the current release scope is in the [project brief](../requirements/PROJECT_REQUIREMENTS.md). Product owner: participant. This is a new hospital management application.

## 1 Purpose and design basis

Provide one coordinated operating workspace for patient care administration, clinical work, medicine and supplies, finance, support services and emergency readiness. Staff and patients access the same server through appropriately scoped Windows, mobile and web interfaces. CasaOS packages the server installation. MCP exposes controlled operations to authorized AI agents.

The product must let a user answer: who is the patient, what is required next, who owns that work, which resources are available, what has physically happened, what money is owed/paid, and which exceptions need action?

The [research report](research/REPORT.md) identifies relevant problems and references. See the [detailed requirements register](hospital/REQUIREMENTS.md) and the [workflow specification](hospital/WORKFLOWS.md). These are proposed designs informed by published evidence, not field-validated hospital operating procedures.

Global scope means common core workflows with versioned country/facility policy packs. No release is automatically compliant or operationally complete for every hospital. Specialty and legal review are required before real care use.

## 2 Product scope and outcomes

The complete product covers registration, appointments, emergency reception, outpatient and inpatient encounters, nursing tasks, diagnostics, pharmacy POS, procurement, stores, expiry/recalls, waste, infection prevention, theatre/sterile services, blood services, discharge, finance/claims, staff, equipment, facilities, patient/caregiver access, support services, specialty care, medico-legal records, quality, interoperability and IT operations.

Additional participant requirements are first-class domains: staff identification badges; patient barcode wristbands; emergency response and outbreak coordination; operational forecasting; OCR-assisted capture; and MCP agent control. Operational monitoring includes money, medicines, patients, beds, work queues and system health. Physiological device monitoring is a separate later integration with its own safety and alarm requirements; this application is not a bedside monitor.

Desired outcomes are shorter unresolved handoffs, less repeat entry, traceable stock and money, reliable patient access, fewer lost follow-up tasks and better resource planning. These are goals to measure against an observed baseline, not promised improvements.

## 3 Users and authority

- **Patient/caregiver:** manage authorized bookings and released information; request help and corrections. A caregiver requires a verified, scoped grant.
- **Reception/registration:** patient lookup, assisted intake, booking and arrival. No implicit prescribing, clinical release or finance-override rights.
- **Doctor/authorized practitioner:** review assigned records, document encounters, sign permitted orders and manage clinical follow-up within credentialed scope.
- **Nurse:** assigned observation/task workflow, specimen collection where authorized, medication-administration records and handoffs. Dispensing and administration remain distinct.
- **Lab/radiology:** accepted orders, sample/study workflow, verification/release according to assigned credentials.
- **Pharmacist:** prescription review, eligible stock selection, dispense, return disposition and recall handling.
- **Stores/procurement:** requisitions, suppliers, purchase orders, receipts, transfer/count tasks; purchasing approval remains separately assigned.
- **Cashier/finance/claims:** settlement, reconciliation, receivables/payables and claims within approval limits.
- **Bed manager/support services:** capacity, portering, cleaning, maintenance and logistics without unnecessary clinical access.
- **IPC/emergency commander:** restricted surveillance, outbreak investigation, incident activation, resource coordination and closure authority.
- **HR/credentialing:** staff eligibility, badges, rosters and role verification; no general chart-reading authority.
- **IT/privacy/auditor:** technical administration, access reviews and audit. Technical administrator is not automatically a clinician.
- **AI agent:** a delegated principal with a named sponsor, purpose, scopes and expiry; never a superuser by default.

Enforce organization, facility, department, patient relationship, role, credential and purpose at the server. Apply field/document restrictions where necessary. Provide audited emergency access for eligible human staff under approved local policy, with reason, expiry and retrospective review. Never grant emergency access through possession of a barcode or agent prompt.

## 4 Platform requirements

**CasaOS server:** deliver a versioned container stack with database, attachment storage, API/web server and job worker. OCR/forecast inference is an optional separately resource-limited service. Support clean install, initial-owner provisioning, backup/restore, upgrade, migration, health/readiness and rollback procedure. Actual CasaOS version/manifest compatibility must be tested on the intended host.

**Windows application:** installable desktop client for reception, pharmacy, finance and administration. Connect to a selected hospital server; provide keyboard-driven forms, scanning and approved printing. Do not create a second independent hospital database. Define supported Windows versions, CPU architecture, printer models and scanner modes before release. Installer signing and Windows testing are release tasks.

**Mobile application:** role-based staff and patient experiences sharing the API. Proposed first target is Android, suitable for the participant's known physical device; iOS remains a later target requiring its own runner and testing. Support secure server selection, camera capture, barcode scan, task lists, patient booking/reports and notifications with permission handling. Patient and staff modes must have visibly different navigation and authorization.

**Web access:** responsive browser client hosted with the server, including patient portal and recovery/admin access. A native shell must not be the only way to reach core functions during device replacement.

**Connectivity:** server-connected writes are the default. Show connection, last sync and server confirmation states. Limited offline drafts/approved reference material may be added after device encryption and conflict design; offline final dispensing, bed assignment, order signing, payments and emergency-broadcast acknowledgment are not silently queued as successful. Hospital-approved downtime procedures remain necessary.

## 5 Information architecture

The staff workspace contains role-appropriate Today/work queue, patient search, appointments/queues, encounters, wards/beds, diagnostics, pharmacy, stock/procurement, finance, support services, emergency/IPC, analytics and settings. Users see only enabled modules and permitted data.

Patient navigation contains appointments, visits, released records, prescriptions/fulfillment, bills/payments, messages, access/proxies and support. Do not expose staff surveillance dashboards or other patients through search, file URLs or notifications.

Every primary page must explain record status, accountable owner, time/context, source, permitted next actions and unresolved exceptions. Financial and stock totals must drill into the underlying ledger. Dashboard counts must declare date range, facility and freshness. Missing data is not zero.

## 6 Shared operational model

Keep Person/Patient, Contact, ProxyGrant, StaffCredential, Encounter, Appointment, Admission and BillingAccount distinct. An individual may be staff and patient, but staff duties never expose their own chart to HR.

Keep clinical order, specimen/study, result/report, prescription, dispense, administration, invoice, payment and physical stock movement distinct with explicit links. Appointment attendance does not prove consultation; an invoice does not prove medicine was dispensed; a sent message does not prove follow-up.

A shared task has subject/reference, originating event, facility, accountable role/user, priority assigned under policy, due policy/version, status, reason, evidence, acknowledgment and escalation history. A sending department retains explicit responsibility until the defined receiving step succeeds.

Use immutable business events/ledger postings with compensating entries, controlled amendments and versioned reports. Preserve occurrence time, recorded time, facility time zone, actor, source, request ID and reason. Historical financial periods and legal holds restrict changes under policy.

## 7 Financial medicine and bed monitoring

**Money:** charges, estimates, invoices, cash sessions, refunds, payment references, claims, supplier payables and adjustments. Show reconciled/unreconciled balances, not a single misleading revenue figure. Support exact decimal/minor-unit arithmetic, currency-aware rounding and balanced postings. Multi-currency consolidation is later and requires explicit exchange-rate policy. Native statutory payroll/tax reporting and complete general-ledger accounting are later integrations unless separately specified.

**Medicine:** approved catalogue with ingredient/brand, strength, form, pack/base units, batch/serial where applicable, expiry, storage, formulary and location. Show physical, reserved, in-transit, quarantined and usable quantities separately. Handle partial packs, recalls, returned stock, consignment and actual consumption. Clinical substitution is pharmacist-controlled.

**Beds:** separate physical bed, service capabilities, staffing availability, occupancy, reservation, cleaning, maintenance and infection restrictions. A count of physically empty beds is not clinical capacity. Actual availability uses confirmed events; predicted availability is a separate scenario with uncertainty. Clinicians and bed managers authorize placements.

## 8 Identity badges and wristbands

Issue doctor/staff badges only after credential verification by an authorized role. Store staff name, role, department, credential display fields allowed locally, identifier, validity and revocation status. Public QR verification returns only approved professional information. Badge reissue must revoke the prior verification token as configured. Badge possession is not staff authentication or prescribing permission; building-access integration is out of initial scope.

Issue patient wristbands after identity verification and, where applicable, encounter/admission association. Use an opaque band-instance identifier with human-readable locally approved identifiers. Do not encode bearer-login credentials or the full chart. Scan resolves identity only for an authenticated authorized user. Verify two person-specific identifiers under policy; room/bed number is not an identifier. Handle temporary identities, same-name patients, newborn/parent relationships, lost/damaged bands, print failure and reprints. Reprints invalidate old band instances under policy and preserve a trace of issuance/application checks.

Support a selected symbology, printer/media size, DPI and scanner/camera pair through documented device qualification. Do not assert GS1 compliance until identifiers and implementation are validated. Color is supplemental and configured locally, never the sole clinical signal. The [WHO patient-identification guidance](https://www.who.int/docs/default-source/patient-safety/patient-safety-solutions/ps-solution2-patient-identification.pdf) supports two identifiers and cautions about identification failures.

## 9 Emergency and outbreak response

Provide separate workflows for immediate emergency calls and emerging outbreak investigation. Codes/labels/locations, who may activate, response teams, escalation paths and approved playbooks are facility configuration, not universal color-code assumptions.

An urgent call must have a fast trained-user activation path, location, event type, time, initiator, team routing, acknowledgment/arrival states, command ownership and closure. Distinguish drill from live operation in every interface and notification. Duplicate calls at the same location may be linked after review; false-call cancellation remains visible. Prefer plain-language incident descriptions alongside local codes. Do not route live activation through a slow general-purpose approval screen.

The system records alerts and response coordination; it must integrate with or defer to approved paging/phone/alarm infrastructure. A push notification is not a reliable sole emergency channel. Failed delivery and missing acknowledgments require visible escalation and rehearsed alternate procedures.

For a possible flu or other outbreak: capture staff-reported or rules-generated signal → IPC review → approved investigation case definition/version → line list and exposure/location timeline → qualified confirmation/assessment → incident response activation if warranted → approved isolation/cohort/logistics/staffing actions → external reporting through authorized staff → stand-down/review. Protect staff occupational-health and patient identities; show aggregates to general operations staff.

AI may surface an unusual increase for review, but cannot declare an outbreak, diagnose infection, choose treatment, shut a ward or issue an external public-health report autonomously. Thresholds and protocols need IPC/local authority approval. Use [WHO emergency-response guidance](https://www.who.int/publications/i/item/hospital-emergency-response-checklist) as context; software templates are not a clinical response protocol.

## 10 AI OCR and MCP requirements

The [AI specification](hospital/AI_SPEC.md) defines forecast outputs, data readiness, baselines, validation, human actions and monitoring. First useful candidates are supplier-document OCR, medicine replenishment advice, demand/capacity forecasting and grounded worklist summaries. No user-facing diagnostic chatbot is required for the initial product.

Forecast outputs must be probabilistic or explicitly scenario-based. Show forecast creation/as-of time, training/input window, horizon, unit, interval, model/version, validation status, data gaps and recommended operational review. With insufficient data, show a transparent rule/baseline or insufficient-evidence state, never fabricated predictive accuracy.

OCR must preserve original document, page/field coordinates, extracted value, normalized proposal, reviewer and correction history. Clinical, identity and financial fields must be reviewed by the relevant authorized role before becoming authoritative. A medicine name or decimal on a scan cannot silently create a signed prescription, sale or receipt.

The [MCP specification](hospital/MCP_SPEC.md) defines an allowlisted tool surface, delegated authorization, role checks, structured proposals and approval-bound execution. Agents use the same business API as clients. No arbitrary SQL, shell, blanket chart export or automatic prescribing endpoint is exposed. Agent actions must have the same ledger and audit guarantees as human actions.

## 11 Cross-cutting acceptance requirements

- Record-level and attachment access checks hold for staff, patient, proxy and agent interfaces; guessed IDs and copied URLs do not bypass them.
- Money, stock, appointments and bed reservations remain correct under concurrency, cancellation, retries and timeouts. External payment transactions use reconciliation, not a fictional atomic transaction across providers.
- Signed notes and released reports retain version/provenance. Corrections notify required recipients without deleting history.
- Notifications show queued/sent/delivered/acknowledged/actioned separately. Only the appropriate workflow event closes a task.
- Barcode mismatch, low-quality OCR, unknown units and stale model output are explicit conditions with review paths.
- Core structured workflows remain usable when AI/OCR is disabled or unavailable.
- Windows/mobile tokens are stored in appropriate secure OS facilities; shared devices lock/revoke sessions. Avoid persistent clinical caches unless explicitly enabled and protected.
- Protect data in transit, backup and storage under deployment policy. Self-hosting is not a claim of end-to-end encryption or legal compliance.
- Retention, export, deletion restrictions, audit access and legal hold follow versioned local policies; clinical audit history cannot be removed through an ordinary delete action.
- Foreign-system imports retain provenance and conflict worklists; unknown codes/units fail review rather than being guessed.
- Interface errors, timeouts and cancellation never display false success. Every critical write returns a durable reference or explicit unresolved state.

## 12 Proposed quality targets

These are engineering targets to validate, not measured results. Before testing, declare hardware, network, dataset and workload. Initial benchmark profile: one facility, 50 concurrent active staff sessions, 100,000 synthetic patients and one million ledger/task events. This is a proposed load fixture, not market sizing.

Target p95 under two seconds for ordinary server reads and under three seconds for ordinary transactional writes on the declared LAN profile, excluding external providers and asynchronous OCR/forecast jobs. Show job progress and limits. Never use those UI response targets as emergency delivery guarantees.

Support keyboard/screen-reader use and WCAG 2.2 AA as the accessibility target; validate scanner focus and patient-language flows. Measure unassisted task completion and correction rate with users. State printer/scanner/device compatibility explicitly.

For a future pilot, propose recovery point objective no more than 15 minutes and recovery time objective no more than four hours, subject to approved infrastructure and restore exercises. A single CasaOS host cannot establish high availability by itself. Provide clear last-backup/restore-test status and downtime procedures.

## 13 Delivery phases and definition of done

**R1 demonstrable foundation:** identity/access, scheduling/encounter, basic lab report release and patient viewing, pharmacy POS/stock integrity, basic procurement/waste custody, staff badge/patient wristband prototype, an explicitly labelled emergency drill, one reviewed supplier OCR flow, read/proposal MCP and forecast baseline/scenario display. Include actual Windows installable-client and Android connection/scan smoke evidence, plus CasaOS installation evidence before claiming those platforms work. This is a proposed slice; deadline is unknown and feasibility must be re-estimated before committing to it.

**R2 validated facility pilot:** fuller admission/nursing, finance/claims interfaces, advanced stock/cold-chain/recall, approved emergency/IPC workflow, mobile role completeness and locally validated forecasting. Real clinical operation requires facility acceptance and jurisdiction review.

**R3 extended hospital/network:** theatre/sterile services, blood services, specialty modules, network logistics, advanced accounting/HR integration, iOS and qualified device integrations. All remain in the specification; they are not promised as a one-month deliverable.

R1 is done only when declared requirements pass, clean install/upgrade/restore are exercised, access and transaction failures are tested, devices are checked, AI limitations are visible, documentation matches reality and the evidence pack records actual work. A clickable dashboard or synthetic forecast alone does not satisfy operational readiness.

## 14 Validation open decisions and risks

Before implementation expansion, validate these workflows with reception, clinical/nursing, lab, pharmacy, stores, finance, IPC/waste, IT and patients in selected settings. Choose one initial deployment country and facility type while preserving global configuration. Confirm languages, supported mobile OS releases, printers/scanners, hosting hardware, network/remote access, identity provider, licensing, approved AI providers, historical-data availability, support responsibilities and emergency infrastructure integration.

The main risks are unbounded breadth, workflow mismatch, stale inventory, incorrect identity, money/stock drift, unreliable alarms, weak model evidence and burdensome maintenance. A requirement register is not proof that all real-world problems have been discovered. Add validated requirements and explicit exclusions through change control with stable IDs.

Workshop date, exact deadline/time zone and official intermediate lifecycle labels remain unresolved in the reviewed memory. No earlier bug-bounty deadline applies. No hospital application, external publishing, deployment, clinical validation or store approval is claimed by this document.


# Functional requirements


Version 1.0 draft, 7 December 2026. Every original HOSP problem maps to one requirement; additional participant capabilities occupy REQ-121 through REQ-140. Each row below is a proposed requirement, not an implemented feature. R1 means a bounded demonstrator capability, R2 a validated facility pilot, R3 extended hospital/network work. R1 inclusion is subject to feasibility and the unknown hackathon deadline; clinical workflows remain demo-only until qualified.

Shared authorization, transaction, correction, audit, accessibility and fallback criteria in the [PRD](PRD.md) apply to every requirement. Acceptance checks below are requirements, not tests already run.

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



# Application workflows


These reference workflows turn hospital activities into designable sequences. They combine published safety/process guidance with proposed software behavior. They are not observations of a particular hospital, clinical protocols, or a universal operating procedure. Validate roles, approvals, timing and exceptions with the target facility before coding each module. Global realism requires supporting different local processes rather than forcing one sequence everywhere.

For each event retain the acting user, role, facility/location, affected record, source system, event time, recorded time, reason and version. Every handoff needs an accountable recipient and an exception route. Clinical and financial states should remain distinct.

## WF-001 Booking and arrival

**Trigger and people:** patient, caregiver or reception requests a visit; scheduling staff owns availability, and reception owns arrival.

**Reference sequence:** select service/provider/location → evaluate duration and resource capacity → create short-lived hold → confirm booking → send preparation information → arrive and verify identity → check in → enter the clinical queue → record attendance or no-show. Cancellation, rescheduling and clinician absence are separate events.

**Design details:** a slot may have capacity greater than one, but capacity must be explicit. A booking is not an encounter. Store facility time zone and display the patient's intended local time clearly. Record which party changed the appointment. Do not expose other patients on a waiting-room screen.

**Exceptions:** two requests race; clinician cancels; reminder fails; patient arrives late; urgent walk-in takes priority; appointment overrun; patient has no phone. Reception must have assisted alternatives. Payment policy may affect booking, but emergency access cannot be inferred from that outpatient rule.

**Evidence and validation:** scheduling/portal capabilities exist in [OpenEMR documentation](https://www.open-emr.org/wiki/index.php/OpenEMR_Features). The exact hold and queue behavior above is a proposed design. Test concurrent bookings and ask reception how they handle overruns.

## WF-002 Registration and identity correction

**Trigger and people:** new arrival or referral; registrar captures demographics, a designated identity steward reviews suspected duplicates.

**Reference sequence:** search existing records → compare approved identity attributes → select an existing patient or create a new internal identity → capture contacts separately → associate visit → flag uncertain match. Amendments preserve old values and reasons.

**Exceptions:** unknown unconscious patient, missing date of birth, transliterated name, twins, shared family phone, changed address, deceased patient, wrong record selected. Create a temporary identity where policy allows; later reconciliation must review linked orders, results and financial records.

**Completion:** identity is accepted for the visit; uncertain duplicates remain explicit work items. Never automatically merge patients based only on name or phone similarity. Test undo/correction and cross-system mapping, not just form validation. [SAFER patient identification](https://www.healthit.gov/wp-content/uploads/2025/06/Safer-Guide-6.-Patient-Identification-Final.pdf).

## WF-003 Outpatient consultation and orders

**Trigger and people:** checked-in patient reaches clinician; nurse may record observations, clinician owns the assessment and orders.

**Reference sequence:** confirm patient → review relevant history/allergies/medications → document observations and assessment → create or cancel orders → sign encounter → send next-step instructions and route follow-up tasks. A draft note must not appear signed.

**Exceptions:** incomplete prior records, declined procedure, patient leaves before completion, referral outside the facility, order entered on wrong patient, cancelled order already in progress. Capture a cancellation request and downstream acknowledgment rather than silently deleting the order.

**Records and completion:** encounter, note versions, order author, status, intended performer and follow-up owner. Closing a visit must not close unfinished diagnostic tasks. Reference domain: [Bahmni workflows](https://bahmni.atlassian.net/wiki/spaces/BAH/pages/13107215); exact forms need clinician review.

## WF-004 Emergency arrival and referral

**Trigger and people:** emergency presentation or incoming ambulance; qualified emergency staff owns triage and reassessment.

**Reference sequence:** receive patient → establish workable identity without delaying urgent care → trained staff assess urgency → provide/document care → reassess → admit, discharge or refer → receiving team accepts handover. Transfer planning records destination, transport and information sent.

**Exceptions:** unidentified patient, no bed, unavailable referral center, deterioration while waiting, mass-casualty conditions, transport delay, no network. Clinical policy determines priority and escalation; a generic booking queue must not determine emergency urgency.

**Completion:** an authorized disposition and accepted responsibility, not a referral message merely sent. WHO provides emergency documentation and transfer tools; use them as a reference with local training. [WHO Emergency Care Toolkit](https://www.who.int/teams/integrated-health-services/clinical-services-and-systems/emergency-and-critical-care/emergency-care-toolkit).

## WF-005 Admission and bed assignment

**Trigger and people:** authorized admission request; admitting team, bed manager, ward nurse and housekeeping coordinate.

**Reference sequence:** establish required bed capabilities → locate suitable capacity → reserve → receiving ward confirms readiness → patient physically arrives → staff accepts clinical handoff → mark occupied. Bed status and patient location must reflect physical reality.

**Exceptions:** patient needs a different level of care, isolation constraint, reserved bed becomes unavailable, patient remains in the emergency area, unauthorized transfer, cleaning incomplete. A patient can be clinically admitted while still awaiting physical placement; represent both facts.

**Completion:** patient is received with clear responsibility. Record request, reservation and arrival timestamps separately. Proposed software state model informed by [NHS flow guidance](https://www.england.nhs.uk/long-read/model-discharge-pathway/); validate local bed categories.

## WF-006 Ward care and shift handoff

**Trigger and people:** inpatient care, shift change or coverage change; outgoing and incoming clinicians/nurses share responsibility for transfer.

**Reference sequence:** review current plan → identify pending tasks and important changes → provide structured handoff → receiving staff reviews and acknowledges → continue observation and tasks. Keep actual observations and administration records separate from plans.

**Exceptions:** incoming staff unavailable, interrupted handoff, urgent deterioration, task overdue, medication held/refused, order changed during shift. Record why work was not performed and who must respond; do not force false completion.

**Completion:** responsibility is explicitly accepted and outstanding tasks persist. [AHRQ TeamSTEPPS](https://www.ahrq.gov/teamstepps-program/curriculum/communication/overview/index.html) supports this responsibility/acknowledgment principle. Clinical task schedules require local approval.

## WF-007 Laboratory order and specimen

**Trigger and people:** clinician orders a test; collector confirms identity, laboratory receives and processes the sample.

**Reference sequence:** validate order → collect and label according to lab policy → transport → receive/accession → accept or reject → prepare/analyze under quality controls → technical/clinical verification → release report. External send-out testing retains destination and expected return.

**Exceptions:** no sample, wrong container, mismatched label, inadequate volume, transport delay, unusable sample, equipment/QC failure, repeat run, external result missing. Rejection creates a documented recollection or clinical-review task, not an unexplained disappearance.

**Completion:** verified result linked to the correct order and patient, with retained specimen disposition information. WHO laboratory training covers collection, transport, rejection, storage and disposal; the app's state names are proposed. [WHO LQMS sample management](https://extranet.who.int/hslp/content/LQMS-training-toolkit).

## WF-008 Report release and critical-result follow-up

**Trigger and people:** verified result is available; laboratory authorizes release, responsible clinician owns follow-up.

**Reference sequence:** release versioned report → notify responsible recipients → record receipt/review → communicate with patient → document action or reason no action is needed → track ordered follow-up to completion. The portal displays only released versions allowed under local policy.

**Exceptions:** responsible clinician away, notification failure, urgent value, corrected report, patient cannot be contacted, patient reads result before discussion. A backup route and time policy must be configured by the facility. Patient viewing does not resolve clinical responsibility.

**Completion:** required clinical action and communication are documented. Preserve original and corrected reports. [SAFER results guide](https://healthit.gov/wp-content/uploads/2025/06/SAFER-Guide-8.-Test-Results-Reporting-Final.pdf). Its guidance informs this design; no universal alert interval is prescribed here.

## WF-009 Radiology request and reporting

**Trigger and people:** imaging request; scheduler, technologist and radiologist handle distinct stages.

**Reference sequence:** review request and required preparation → schedule resources → verify patient and procedure → perform acquisition → reconcile study/accession in PACS → radiologist signs report → send report/follow-up task to clinician.

**Exceptions:** preparation incomplete, patient cannot undergo examination, equipment failure, mismatched study identity, outside images required, urgent communication, amended report. Clinical safety checks and exposure protocols are specialist-owned.

**Completion:** signed report and study reference correspond to the intended patient/order. Use PACS/DICOM integration; a PDF attachment is not equivalent to a complete imaging system. [Orthanc technical reference](https://www.orthanc-server.com/static.php?page=about); scheduling and clinical checkpoints require radiology validation.

## WF-010 Pharmacy dispense and POS settlement

**Trigger and people:** authorized prescription or locally permitted nonprescription request; pharmacist owns eligibility, cashier owns settlement where roles differ.

**Reference sequence:** verify patient/prescription → pharmacist reviews medicine and available supply → select eligible product/batch → confirm quantity in base units → price authorized items → settle according to facility payment/credit policy → commit dispense and stock movement → provide receipt/instructions. Inpatient credit, discharge supply and retail sale may differ.

**Exceptions:** unavailable product, partial supply, approved substitution, insufficient funds, cancelled prescription, batch recall, expired stock, concurrent last-unit sale, timeout after payment. Record remaining prescription quantity and actual dispense; do not mistake a payment failure for an unperformed physical handover.

**Completion:** prescription fulfillment, stock and financial events reconcile. Administration to a patient is a separate nursing/clinical record. The exact POS sequence is a proposed design based on pharmacy/ERP domains, not a globally mandated order. [Bahmni](https://bahmni.atlassian.net/wiki/spaces/BAH/pages/13107215).

## WF-011 Pharmacy returns refunds and recalls

**Trigger and people:** returned medicine, erroneous transaction or recall notice; pharmacist, finance and quality staff own different approvals.

**Reference sequence:** locate original dispense → record return request → assess allowed refund → reverse financial amounts with original reference → quarantine physically returned items → qualified staff determines stock disposition → return to supplier or arrange disposal if appropriate.

**Exceptions:** missing receipt, partial return, tampered packaging, unknown storage conditions, already-administered medicine, controlled item, recall spanning several locations. A refund must not automatically increase usable stock. Preserve original transaction and issue linked reversals.

**Completion:** money and every physical unit have traceable outcomes. Product-return eligibility and controlled-drug procedures require country and facility validation. This is a proposed ledger design; inter-hospital reuse precedent is narrower. [Farmastock](https://pmc.ncbi.nlm.nih.gov/articles/PMC9437392/).

## WF-012 Purchase request through supplier payment

**Trigger and people:** low stock or approved demand; requester, approver, procurement, receiving team and accounts payable.

**Reference sequence:** requisition → approval/budget check → purchase order → supplier acknowledgment → delivery → inspect quantity/batch/expiry/condition → accept into stock or quarantine → match invoice/receipt/order → approve payment → reconcile payment.

**Exceptions:** partial delivery, damaged/short-dated stock, substituted items, mismatch in pack size/tax/price, missing invoice, urgent procurement and supplier dispute. Physical receipt can precede invoice; invoice receipt cannot prove physical delivery.

**Completion:** each line has received/rejected/outstanding quantities and accounted financial status. Three-way matching and approval limits are proposed design rules to validate with procurement. Institutional stock/billing domain reference: [GNU Health](https://docs.gnuhealth.org/his/features.html).

## WF-013 Warehouse and ward stock transfer

**Trigger and people:** ward requests consumables; stores dispatches, receiving ward verifies.

**Reference sequence:** request → approve if required → reserve source batches → pick/dispatch → mark in transit → recipient counts and accepts → post received quantities and resolve differences. Ward consumption records location, quantity, reason and patient/procedure linkage where appropriate.

**Exceptions:** missing parcel, breakage, incorrect batch, partial receipt, cancelled transfer after dispatch, pack conversion error, ward count mismatch. In-transit quantity must not appear usable at both ends.

**Completion:** source, transit and destination quantities reconcile. Each movement is an immutable ledger entry with reversal support. These transaction semantics are proposed; staff must confirm their physical custody process. [GNU Health stock module reference](https://docs.gnuhealth.org/his/features.html).

## WF-014 Expiry cold-chain excursion and stock write-off

**Trigger and people:** approaching expiry, damage, recall or temperature incident; pharmacy/quality determines disposition, inventory approver authorizes write-off.

**Reference sequence:** identify affected item/batch/location → isolate availability where required → review condition and evidence → approve transfer, supplier return, release or write-off → update stock state → create waste task if needed.

**Exceptions:** disputed temperature reading, stock already dispensed, same lot at other sites, false recall match, quantity discrepancy. An expiry alert is not a physical disposal record. Do not automatically release stock after a sensor returns to normal.

**Completion:** an authorized disposition accounts for affected quantity. Country rules govern allowed medicine transfers; [Farmastock](https://pmc.ncbi.nlm.nih.gov/articles/PMC9437392/) supplies a specific Spanish-network precedent, not worldwide permission.

## WF-015 Waste generation through disposal evidence

**Trigger and people:** ward/lab/pharmacy generates waste; trained source staff, collector, storage operator, transporter and authorized treatment operator participate.

**Reference sequence:** assign approved waste stream/container → record generation location/time → seal/identify container → collect and weigh → transfer to storage if applicable → hand over to authorized operator → record transport receipt → receive/review treatment or disposal evidence → reconcile and close.

**Exceptions:** wrong segregation, leaking container, unidentifiable bag, overdue collection, weight mismatch, missed pickup, incomplete operator documents, missing final evidence. Incident handling may require a separate safety process. Do not infer treatment from a pickup scan or invoice.

**Completion:** required custody evidence and disposition are recorded under a versioned local policy. Container colors, hazardous classes and deadlines are local configuration. [WHO health-care waste](https://www.who.int/news-room/fact-sheets/detail/health-care-waste) supports segregation and safe management; this custody state machine is a proposed implementation.

## WF-016 Theatre and sterile instrument workflow

**Trigger and people:** clinician requests procedure; theatre coordinator, surgeon, anesthesia team, nurses and sterile-services staff.

**Reference sequence:** plan procedure and resources → verify required assessments/consent/readiness → perform locally adopted safety pauses → document procedure and used supplies/specimens → recovery handoff → reconcile instruments and follow-up. Instrument sets separately move through decontamination, processing, qualified release, storage and use.

**Exceptions:** emergency case, unavailable implant, cancelled operation, failed processing cycle, damaged instrument, count discrepancy and postoperative transfer delay. A checklist click must not pretend an omitted safety action happened.

**Completion:** procedure record, supplies, specimens and patient handoff reconcile. [WHO safe-surgery resources](https://www.who.int/teams/integrated-health-services/quality-of-care-and-patient-safety/patient-safety-guidance-and-tools/safe-surgery/tool-and-resources) are the checklist reference. Full sterile-services procedures need separate specialist validation; exclude this module from the first release.

## WF-017 Blood component request through transfusion reconciliation

**Trigger and people:** clinician orders blood component; collector, blood bank, transporter and administering clinical staff.

**Reference sequence:** request → verify patient/sample identity → compatibility and eligibility work by qualified staff → select/reserve component → issue and transport under controlled conditions → bedside checks → administer and monitor → document reaction or completion → reconcile unused/returned components.

**Exceptions:** urgent release, mismatched identity, unavailable component, unsuitable return, interrupted administration and suspected reaction. Preserve component identifiers and custody; do not model blood as ordinary retail stock.

**Completion:** component and recipient outcome are reconciled by responsible professionals. [WHO clinical transfusion process](https://www.who.int/publications/i/item/WHO-EHT-10.05) supports the interconnected chain; exact compatibility and urgent-release rules remain specialist policy. Exclude from MVP.

## WF-018 Discharge and follow-up

**Trigger and people:** clinician decides discharge readiness; nurse, pharmacy, diagnostic teams, finance, patient/caregiver and receiving provider may have tasks.

**Reference sequence:** plan destination and care needs → reconcile medication → prepare reviewed instructions → assign pending-result ownership → arrange follow-up/referral and transport → complete applicable administrative tasks → physically discharge → clean/release bed → follow up through agreed channels.

**Exceptions:** discharge postponed, patient leaves early, caregiver unavailable, medicines unavailable, pending test, destination refuses transfer, patient unreachable after discharge. Clinical readiness, finance clearance and physical departure are distinct states; local policy must define interactions.

**Completion:** patient and next care provider have the required information; pending tasks retain owners. [AHRQ RED toolkit](https://www.ahrq.gov/patient-safety/settings/hospital/red/toolkit/index.html). App closure alone cannot establish continuity of care.

## WF-019 Billing claims and reconciliation

**Trigger and people:** service/dispense creates a charge candidate; billing, cashier, payer authorization and claims teams.

**Reference sequence:** confirm billable event → apply reviewed tariff/coverage rules → generate estimate or invoice → record payments/credits → submit claim if applicable → receive response → post adjustment/denial → reconcile outstanding patient/payer balances.

**Exceptions:** service cancelled, duplicate charge, disputed bill, refund, payment timeout, partial insurer payment, authorization expiry, claim rejection and appeal. Claims must preserve submitted versions and payer references. Do not overwrite a settled invoice to hide a change.

**Completion:** ledger reconciles with payments and approved adjustments. This workflow is a product-model hypothesis informed by hospital billing domains, not verified payer-specific rules. Validate with finance and one actual payer before implementation. [GNU Health billing domain](https://docs.gnuhealth.org/his/features.html).

## WF-020 Equipment maintenance and facility outage

**Trigger and people:** preventive service due, breakdown or infrastructure failure; biomedical engineering/facilities with department owner.

**Reference sequence:** register asset/service need → assess and mark use status → assign work → document intervention/parts → qualified readiness checks → authorize return to service → notify affected department/scheduler. Utility incidents need contingency activation and communication.

**Exceptions:** no spare part, outsourced service, failed readiness check, unknown location, overdue calibration, loss of power/water/oxygen, multiple dependent devices. Procurement completion does not mean device readiness.

**Completion:** service and approval records support operational status. [WHO equipment inventory and maintenance information systems](https://www.who.int/publications/i/item/9789240111257) is the domain reference; exact maintenance schedules are manufacturer/facility-specific.

## WF-021 Patient portal and proxy access

**Trigger and people:** patient requests digital access or authorizes a caregiver; identity/support team verifies access according to policy.

**Reference sequence:** verify identity → establish patient account link → grant scoped proxy if applicable → show authorized appointments/released records → handle correction/export requests → expire or revoke grants when appropriate. Separate notification contact from authorization.

**Exceptions:** shared device/phone, minor reaches locally relevant age, guardian changes, disputed proxy authority, sensitive episode, lost account and inaccessible interface. Recovery cannot rely solely on knowledge available to a family member.

**Completion:** access is correct, revocable and usable, with a support path. Patient/caregiver suggestions inform usability themes; legal proxy boundaries need country review. [Patient portal review](https://pmc.ncbi.nlm.nih.gov/articles/PMC8075519/).

## WF-022 Downtime restoration and interface failure

**Trigger and people:** network, application, power or external interface fails; IT coordinates with named department downtime leads.

**Reference sequence:** detect and declare affected services → communicate downtime process → continue approved manual work → retain unique temporary references → restore and verify systems → reconcile manual transactions and queued external messages → resolve duplicates/conflicts → close incident and review.

**Exceptions:** payment succeeded externally but local response failed, two offline stock issues consume the same remaining quantity, duplicate temporary patients, lost timestamps, partially restored storage and stale cached reports. Never silently assume all queued actions succeeded.

**Completion:** restored operations and reconciled records, supported by a practiced recovery process. [HHS cybersecurity goals](https://hhscyber.hhs.gov/cybersecurity-performance-goals.html) support resilience controls; exact offline reconciliation is proposed engineering and needs testing.


Additional platform, AI, emergency and supporting-service workflows follow. All are proposed application workflows for local validation.

## WF-023 Nutrition and meal delivery

**Trigger/roles:** authorized diet order or change; clinical dietitian/authorized clinician reviews, kitchen prepares, ward confirms delivery.

**Sequence:** receive current reviewed diet/allergy/fasting instructions → derive meal task for correct patient/location → prepare/label → dispatch → confirm patient/ward receipt → record refusal, non-delivery or authorized change. Order version travels with the task.

**Exceptions:** bed transfer, last-minute fasting order, unavailable item, incorrect meal, missed meal and swallowing/specialty needs. Stop/replace affected outstanding tasks when approved instructions change; software does not invent a diet.

**Completion/data:** diet-order version, preparation/delivery events and exceptions; staff authorized to resolve unfulfilled meals. Clinical diet protocols require local validation. Candidate problems HOSP-097 and HOSP-100.

## WF-024 Linen and laundry

**Trigger/roles:** ward needs clean linen or collects used linen; ward, laundry and stores own custody stages.

**Sequence:** request/issue clean stock → use → collect through approved segregation route → record dispatch/receipt → process/inspect under local procedure → return clean stock → reconcile missing/damaged quantities.

**Exceptions:** contaminated stream, rejected batch, low clean stock, lost items, equipment outage and wrong destination. Separate contaminated and clean stock states; do not treat a completed transport task as sanitation proof.

**Completion/data:** item quantities, stream, location/custody events, process release and loss approvals. Validate reusable versus consumable tracking and local IPC procedure. Candidate HOSP-098.

## WF-025 Porter ambulance and internal transport

**Trigger/roles:** clinician/ward requests movement; dispatch allocates qualified crew/resource, sending and receiving teams hand over.

**Sequence:** capture patient/resource/destination and clinician-assigned requirements → accept dispatch → verify readiness → collect with identity check → transport → recipient accepts → close request and resource availability.

**Exceptions:** deterioration, destination unavailable, cancellation after pickup, no crew, route disruption and equipment mismatch. Clinical urgency and monitoring requirements come from qualified staff, not a routing model. Patient location changes at actual movement/receipt events.

**Completion/data:** request, acceptance, pickup, arrival, clinical handoff and delays. External ambulance/GPS support requires a separately qualified adapter. Candidate HOSP-099.

## WF-026 Staff credentials rosters and coverage

**Trigger/roles:** new staff, renewal, leave or shift change; HR verifies credentials and department lead approves coverage.

**Sequence:** verify professional eligibility and dates → assign scoped duties → propose roster → validate coverage → approve/publish → process attendance/leave/swap → resolve uncovered work → revoke/adjust privileges when employment or credentials change.

**Exceptions:** lapsed credential, unavailable on-call staff, swap with unqualified colleague, emergency staffing and contested attendance. A badge display change cannot grant clinical permissions. Avoid exposing a staff member's patient chart to HR.

**Completion/data:** credential evidence/version, privilege grant, approved roster and accepted coverage. Regulatory credential checks and labor rules need local review. Full payroll is an integration/later specification. HOSP-085 through HOSP-088.

## WF-027 Maternity newborn and pediatric identity

**Trigger/roles:** maternity/pediatric encounter or birth; authorized specialty staff, registrar and guardian-access steward.

**Sequence:** establish patient and episode → record specialty-reviewed forms → create distinct newborn identity when required → verify parent/guardian relationships → issue linked but separate identifiers/bands → coordinate approved care tasks → discharge/follow-up and review proxy access.

**Exceptions:** multiple births, uncertain identity/guardianship, unknown birth details, sensitive services and changes in local age/consent entitlement. Do not assume parent relationship always authorizes all records or copy the parent's chart into the infant's identity.

**Completion/data:** distinct patient/encounter IDs, verified relationship/proxy grants, specialty note versions and handoff. Clinical specialty pathways require their own professional approval before implementation. HOSP-101 and HOSP-102.

## WF-028 Recurring and specialty treatment

**Trigger/roles:** qualified clinician approves a recurring treatment plan; specialty scheduler, pharmacy and nursing coordinate.

**Sequence:** approve plan/version → schedule sessions with required resources → review session-specific readiness → reserve authorized stock → staff verifies and performs treatment → document actual use/outcomes/exceptions → approve next-session changes → reconcile cancellations and remaining supply.

**Exceptions:** paused/changed plan, patient no-show, failed readiness, insufficient supplies and resource outage. Recurring templates never automatically sign a treatment order or authorize a changed dose. Product-level reservations must avoid counting the same demand as both a plan and completed dispense.

**Completion/data:** plan/version, session order, actual administration/use, approval and next-task ownership. Dialysis/oncology and other clinical protocols need separate specialist requirements and validation. HOSP-103 and HOSP-104.

## WF-029 Mortuary custody and medico-legal documentation

**Trigger/roles:** authorized mortuary receipt or legally governed case; designated clinical/legal officer and custody staff.

**Sequence:** verify identity and authority → record required certification/document references → receive into restricted location/custody → track permitted movement/examination → validate release requirements → authorized recipient acknowledges release → retain records under local policy/holds.

**Exceptions:** unidentified remains, disputed recipient, missing certification, legal hold and erroneous record linkage. Restrict access and never automatically purge a legally held record.

**Completion/data:** identity, authority, location, custody/recipient events and hold history. Software does not certify cause of death or decide legal release eligibility. Country-specific processes require legal/clinical review. HOSP-105 through HOSP-108.

## WF-030 Incidents complaints and corrective actions

**Trigger/roles:** staff/patient reports issue; quality or patient-relations lead triages and assigns investigator.

**Sequence:** receive confidential report → assess urgency → route immediate risk to authorized responders → investigate with controlled evidence → approve response/action → communicate appropriate outcome → verify corrective action → allow appeal/reopen → review recurrence with versioned measures.

**Exceptions:** anonymous report, retaliation concern, duplicate report, wrong owner, overdue response and disagreement on closure. Separate allegation, investigation finding and final decision. Preserve confidentiality and avoid publishing identifying narratives in dashboards.

**Completion/data:** acknowledged report, accountable response, evidence and independently verified action where required. Reporting an emergency here must direct staff to the approved urgent-call route. HOSP-109 through HOSP-112.

## WF-031 Doctor and staff badge lifecycle

**Trigger/roles:** verified staff role/credential or reissue; HR/credentialing approves, badge issuer prints, staff receives.

**Sequence:** validate current verified staff identity and display entitlement → preview badge → approve issue → create unique badge instance/token → print → verify output → record receipt → activate validity → revoke/reissue/expire when needed.

**Exceptions:** printer timeout, duplicate print, lost badge, changed role, credential expiry and leaver. A badge can be pending/unissued even when its print job exists. Public verification exposes only permitted staff information and current status; old QR tokens cannot grant access. No login bearer token or private credential evidence is encoded.

**Completion/data:** badge instance, template, issuer, print check, validity/revocation and approved public fields. Physical building access is a separate integration. REQ-121.

## WF-032 Patient wristband and scan verification

**Trigger/roles:** admission/approved encounter or replacement; registrar/nurse verifies identity, issuer prints and applying staff checks the band.

**Sequence:** select verified patient/episode → confirm approved human-readable identifiers → preview device/media → create band instance → print → verify readability and identity → apply/check → use scan at permitted care task → verify two identifiers and matching order/item → continue only under the relevant care workflow.

**Exceptions:** unknown patient, same-name patient, newborn twins, damaged/lost band, wrong band applied, print failure, revoked band and no scanner/network. Reissue keeps old-instance history and prescribed invalidation. A mismatch blocks the ordinary path and records review; urgent-care exceptions follow a trained human protocol, never an AI override.

**Completion/data:** issuance/application/verification events, band state and care-event references. Barcode lookup is not authorization. Manual fallback needs identity checks and reconciliation. REQ-122 and REQ-123.

## WF-033 Emergency code activation response and drills

**Trigger/roles:** trained authorized caller detects urgent event; dispatcher/response team and incident commander own response.

**Sequence:** choose approved event type and verified location → activate fast call → record call ID → dispatch through qualified routes → confirm team acknowledgment → record arrival/command transfer → coordinate approved tasks/resources → authorized stand-down → debrief/corrective actions. The app must show separately what was initiated, delivered, acknowledged and attended.

**Exceptions:** accidental call, repeated calls, failed paging/push, no acknowledgment, wrong location, caller disconnected, escalation and simultaneous incidents. Cancellation does not delete the original call. Live calls must remain fast; no generic purchase-style approval queue is placed before urgent dispatch. Site policy controls who can activate and who may stand down.

**Drill:** separate route/recipient configuration and conspicuous drill state; default demo mode can never trigger live channels. For actual use, qualify end-to-end delivery and alternate phone/paging/alarm procedure. Codes and colors are locally configured with plain-language meaning. REQ-124.

## WF-034 IPC surveillance and outbreak response

**Trigger/roles:** staff report or approved signal; IPC reviews, qualified incident leadership authorizes response and external communication.

**Sequence:** record signal/provenance → IPC assesses data quality and possible alternatives → approve investigation definition/version → create restricted case/exposure list → qualify findings → activate response if authorized → assign approved cohorting/logistics/staffing/cleaning tasks → track results and required reports → authorized stand-down → review effectiveness.

**Exceptions:** false signal, delayed/duplicate tests, change in testing practice, missing denominator, staff occupational-health data, spread across wards and unavailable PPE/isolation capacity. Separate suspected/confirmed case classification under policy; a model score alone is neither a diagnosis nor a declaration.

**Completion/data:** reviewed signal, accountable decisions, restricted line list, location timeline, resource/tasks, authorized reporting record and closure review. AI cannot choose therapy or automatically impose ward restrictions. General dashboards receive approved aggregates. REQ-125 and relevant IPC requirements.

## WF-035 OCR capture review and commit

**Trigger/roles:** supplier document or approved record intake; capture user, OCR worker and domain-qualified reviewer.

**Sequence:** upload/capture → validate file/security/quality → retain original and document hash → extract layout/text → propose normalized fields/catalogue mappings → mark uncertainty and checks → reviewer compares source regions → approve/correct/reject → validate destination state → commit approved draft/record → retain provenance and correction metrics.

**Exceptions:** blur, missing page, mixed language, malicious document text, handwriting, ambiguous decimal/unit, duplicate invoice and changed vendor bank data. OCR results never count as goods received, signed prescriptions or verified identity merges. Recognition confidence cannot remove required review.

**Completion/data:** original, page/region, extracted value/proposal, engine version, reviewer and resulting record reference. Retry does not create duplicate documents/business records. REQ-126; evaluation and data processing are in [AI specification](hospital/AI_SPEC.md).

## WF-036 Forecast review and operational action

**Trigger/roles:** scheduled run or manager scenario; data steward, model owner, operations/bed manager and pharmacist/procurement reviewer.

**Sequence:** snapshot authorized as-of data → verify readiness/freshness → select approved baseline/model → produce horizon-specific demand/capacity/medicine outputs → publish with intervals and caveats → responsible staff reviews feasible action → create approved staffing/resource/reorder proposal → execute through ordinary workflow → compare later observed outcomes.

**Exceptions:** no history, stockout-censored demand, missing staffing/cleaning data, drift, infrastructure/model outage and invalid external input. Use labelled fallback or suppress unsupported output. Predicted discharge cannot vacate a bed; medicine advice cannot change prescriptions or autonomously purchase.

**Completion/data:** dataset/model/run/scenario, interval, validation mode, recommendation, human decision and eventual outcomes. Operational truth never changes because a forecast changes. REQ-127 through REQ-129 and REQ-139.

## WF-037 AI agent delegated action

**Trigger/roles:** authorized user delegates task to registered agent; server enforces permissions, eligible human approves governed action.

**Sequence:** authenticate scoped grant → call allowlisted query → inspect structured result/source/freshness → prepare proposal → server validates and records exact payload/version/effects → eligible human reviews in trusted UI → server binds approval/expiry → revalidate state and permissions → execute once → return durable references and audit.

**Exceptions:** revoked grant, wrong audience/facility, prompt injection, changed quantity/price, stale approval, inaccessible patient, duplicate execution and external unknown status. The agent cannot self-assert approval or modify policy. Compensation is a normal business action, not log deletion.

**Completion/data:** grant, requester/client/sponsor, tool calls, policy decision, proposal, approval and execution/reconciliation state. R1 scope is reads/proposals and selected booking/task execution; no arbitrary shell/SQL or clinical/emergency authority. REQ-130 through REQ-132; [MCP contract](hospital/MCP_SPEC.md).

## WF-038 Install connect update and recover

**Trigger/roles:** authorized installer/IT administrator provisions server or client; ordinary users then connect with scoped accounts.

**Sequence:** verify target/version → configure persistent data/network/secrets → install → health/first-owner setup → load facility policies/catalogues → provision roles → verify clients/devices → operate → back up → stage supported update/migration → verify readiness → retain rollback/restore path. Client connection verifies intended server and API compatibility.

**Exceptions:** interrupted install, unsuitable CasaOS format, unsupported Windows runtime, denied mobile permissions, invalid certificate, lost server, failed migration, missing attachment backup and expired client compatibility. Disable unsafe operations and show useful recovery, not false success.

**Completion/data:** installation/version/configuration, device qualification, backup/restore/migration evidence and current compatibility. Store publication and actual installation are distinct outcomes. REQ-133 through REQ-135 and continuity requirements.

## WF-039 External interface import and reconciliation

**Trigger/roles:** approved external system sends data or staff imports file; integration service and domain reviewer own mapping/resolution.

**Sequence:** authenticate source/profile → validate schema and message identity → preserve raw provenance under retention policy → map verified patient/item/code/unit/time → deduplicate → accept into appropriate draft/review/final state only as authorized → acknowledge outcome → retry or dead-letter failures → reconcile totals/states with source.

**Exceptions:** unknown identifier, malformed result, wrong units, duplicate event, correction arriving before original, partial batch failure and stale mapping. Invalid messages cannot become authoritative through agent or manual import bypass.

**Completion/data:** source/message ID, profile/version, mapping decision, accepted record/version and unresolved errors. FHIR/HL7/DICOM support is declared per tested adapter and profile, not universal compatibility. HOSP-113 through HOSP-116 and REQ-138.

## Shared state machines and interaction rules

```mermaid
flowchart TD
  V[Verified patient and visit] --> O[Authorized order]
  O --> L[Specimen or procedure workflow]
  L --> R[Verified released result]
  R --> C[Responsible clinician review]
  R --> P[Authorized patient viewing]
  C --> A[Documented action and follow-up]
  O --> X[Prescription review]
  X --> D[Dispense and stock ledger]
  D --> F[Financial settlement or credit reconciliation]
  D --> N[Separate administration record where applicable]
```

Booking: `hold → confirmed → checked_in → attended`, with expired/cancelled/no_show outcomes. Encounter and clinical orders have their own states. Cancellation after work begins requires downstream resolution.

Bed: `available → reserved → occupied → vacated → cleaning → available`, with maintenance/closed/isolation/staffing restrictions evaluated separately; forecasts never transition this state.

Stock: quantity belongs to a location, batch and disposition. `inspection → usable/quarantined/rejected`; transfer adds `reserved → dispatched/in_transit → received/discrepancy`. Use ledger transfers rather than a single mutable total.

Report: `draft → verified → released`, with corrected versions; follow-up is a separate task state. A downloaded report is not a clinical action.

Task/handoff: `open → assigned → accepted → in_progress → completed → verified` where required, with blocked/declined/cancelled/overdue branches and retained ownership. Event-specific policy determines whether verification is necessary.

Emergency: `activated → dispatched → acknowledged → attended → stood_down → reviewed`, with separate drill mode, cancellation reason and delivery failure. Do not require the caller to await a digital transition before using approved emergency channels.

Waste: `generated → identified/sealed → collected → stored/in_transit → handed_over → disposition_evidence_pending → verified_closed`, with incidents/discrepancies at any stage.

Approval: `draft → validated → awaiting_approval → approved → executing → succeeded`, with expired/stale/rejected/failed/reconciliation_required. Approval binds to record versions and exact proposed effect.

## Implementation scenario checks

For each workflow test its ordinary completion, an interrupted/retried write, unauthorized actor, stale state, correction/reversal and an unavailable receiving party. Use the [validation plan](research/VALIDATION.md) and requirement-specific acceptance checks. No workflow here is implemented or clinically validated by the existence of this document.


# AI and OCR


Version 1.0 draft, 7 December 2026. These are operational decision-support requirements. Clinical decisions and authoritative record changes stay with qualified staff. Sources and evidence limits are in [AI research](hospital/AI_RESEARCH.md). Requirement IDs and delivery phases are in [the register](hospital/REQUIREMENTS.md).

## 1 Priorities and real work supported

Prioritize reviewed supplier-document extraction and transparent procurement/capacity advice. They support recurring data-entry and planning tasks with observable outputs. Add a grounded worklist assistant after permissions, source provenance and audit are reliable. Outbreak signal review is later and needs IPC oversight. A general medical chatbot is not an initial product requirement.

Distinguish four mechanisms: deterministic workflow rules, statistical/time-series models, constrained optimization and language-model assistance. Use the simplest mechanism that performs adequately. LLM prose must not generate invented numerical forecasts or bypass business rules.

## 2 AI-01 Patient surge forecasts

**User/action:** emergency/operations manager plans resources and reviews expected arrivals. Forecast facility/service arrivals in explicit time buckets: proposed hourly horizons at 4/8/24 hours and daily horizons at 7/14 days; validate actual planning needs before enabling all.

**Inputs:** event-time arrival history, service type, day/week/holiday features, missingness, facility calendar and documented operational changes. Optional licensed/authorized weather or public surveillance inputs must have publication/as-of timestamps, provenance and measured incremental value. Do not scrape patient records or infer outbreaks from unrelated internet chatter.

**Method:** compare seasonal-naive and moving-average baselines with an appropriate count/time-series model; more complex ML is a candidate only after validation. Use only features available at forecast time. Separate walk-in arrivals from scheduled bookings and separate arrivals from admissions. Account for closures, diversion and recording changes.

**Output:** predicted arrivals by bucket, prediction interval, model/as-of metadata, validation horizon and explanatory input context. Present planning scenarios to the manager; never assign an individual patient's urgency or care from an aggregate forecast.

**Validation:** rolling-origin temporal backtests against the baseline, count error, interval coverage and bias by facility/service/time. Report MAE and an appropriate scale-comparable metric where defined; avoid percentage errors on zero-demand buckets. Measure whether staff can act within available lead time. Statistical accuracy is not proof of shorter waits.

## 3 AI-02 Bed capacity forecasts

**User/action:** bed manager anticipates pressure and discusses authorized actions with clinical teams.

**Confirmed state:** actual staffed/open capacity, occupied/reserved beds, cleaning/maintenance/isolation restrictions and accepted transfers. **Predicted state:** scenario admissions, discharges, transfer completions and turnaround delays. Preserve both views and their timestamps.

For each ward/bed class and horizon, simulate the transition from current occupancy using expected admissions and exits, then enforce staffed capacity and compatibility constraints. Avoid double-counting an emergency admission as both a new arrival and a confirmed transfer. A discharge prediction is not permission to discharge or release a bed.

Display occupancy/available-capacity intervals, likely shortfall ranges and assumptions. Flag when staffing or cleaning data are missing. Scenario inputs such as opening a staffed area are manager-entered hypotheticals until authorized and physically ready. Do not label an empty but unstaffed bed available.

Validate availability error, shortfall-alert precision/recall at approved thresholds and interval coverage against actual future states. Evaluate errors by bed class; a general-bed surplus cannot offset an ICU shortage. Explain constraint violations rather than suggesting unsafe placement. Use simple confirmed-discharge/turnaround scenarios when historical evidence is inadequate.

## 4 AI-03 Medicine replenishment advice

**User/action:** pharmacist/procurement officer decides what approved item to replenish, how much and by when. Here, import means procure/reorder; international import permits, restricted products and regulated transport require a separate later authorization workflow.

**Inputs:** approved formulary/item/base units, actual dispense/consumption, demand not fulfilled, stockout periods, returns/wastage, eligible stock by batch/location, reservations, usable incoming purchase orders, lead-time distribution, supplier reliability, minimum order/pack sizes, budget and storage/shelf-life constraints.

Observed sales are censored during stockouts. Do not infer low need from zero supply. Separate demand from transfers and accounting adjustments. Explain whether repeated zeroes mean intermittent demand, missing data or unavailability. New/rare products need pharmacist-set minimum/critical reserve policy instead of a guessed ML pattern.

Start with policy min/max and lead-time-demand baselines. Candidate models may include intermittent-demand and seasonal approaches. Produce a reviewed reorder draft, not an automatic supplier order. A simple policy-based calculation is:

```text
eligible_inventory_position = usable_on_hand - committed_reservations
                              + eligible_confirmed_incoming
recommended_quantity = pack_round_up(max(0,
    target_stock_for_lead_time_and_review_period - eligible_inventory_position))
```

All terms must use the same base units; exclude incoming stock that arrives too late or lacks required validity. Avoid subtracting reservations twice if the available-stock measure already excludes them. The target includes explicitly chosen service/reserve policy and uncertainty; constrain recommended quantity by shelf life, capacity, budget and approved substitutions. Show any unresolved constraint to the decision maker.

Outputs include item/formulation/strength, proposed quantity and unit, required-by date, suggested approved suppliers where data permit, expected shortage/expiry exposure, evidence and policy/model version. Drug choice, formulary change, therapeutic substitution and vendor approval are professional decisions.

Validate lead-time demand error and simulated/observed fill rate, stockout days, expiry loss and working capital under identical service constraints. Backtests should use historically available data. Compare recommendations to the actual baseline; cost savings from synthetic data remain simulation results.

## 5 AI-04 OCR capture

**Initial document:** supplier invoice/delivery note. **Later:** referral letter, prior report, insurance document and registration identity document where lawful/necessary. Retain the minimum required personal information; national ID capture is not mandatory by default. Handwritten prescriptions are not an autonomous OCR fulfillment pathway.

Workflow: authorized capture/import → file-type/size/security checks → original retained with provenance → image quality/page ordering review → OCR/layout extraction → schema normalization and catalogue candidates → duplicate and arithmetic/unit checks → side-by-side review with highlighted source fields → authorized approval → commit into the intended draft/record → audit corrections.

Record page and bounding region, raw text, extracted/normalized values, confidence if the engine provides it, engine/model version, language and reviewer decisions. Confidence is not a calibrated probability unless evaluated as such. Missing/ambiguous values remain unresolved; never invent a batch, unit, date, decimal or medicine strength.

Invoice OCR must not prove delivery or automatically create saleable stock. Verified receipt belongs to a receiver. Clinical document extraction must not create a signed order or final diagnostic result. Identity extraction must not automatically merge records. Bank-account/vendor changes need independent verification beyond OCR review.

Choose a self-hostable OCR candidate after testing actual languages, forms, CPU/RAM and license terms. PaddleOCR is a candidate from upstream documentation, not a guaranteed accuracy level on hospital documents. Server-side inference must be isolated and resource-limited so it cannot starve core transactions. External OCR/AI requires an explicitly approved data-processing configuration and retention policy.

Evaluation uses a consented/redacted or synthetic held-out document set with labels: field exact match and correction rate for item identity, strength, quantity, base unit, batch, expiry and amount; table-row alignment; document rejection accuracy; review time compared with manual entry. Stratify by language, scan quality and format. Define acceptable thresholds with process owners before release; every high-risk field remains reviewable regardless of confidence.

## 6 AI-05 Grounded operations assistant

Answer questions such as “Which eligible stock is likely to run short before the next delivery?” or “Which tasks are awaiting another department?” using scoped queries and source links. Numerical totals come from deterministic API calculations. Explanations must identify time range, facility and missing data.

It may draft a reorder, task or approved-procedure summary for review through MCP. It may not provide diagnosis, prescribe, certify cleaning/treatment, release lab reports, merge patient identities, declare an outbreak, pay a supplier or close a live emergency autonomously. Use structured UI for approval.

Treat uploaded documents, OCR text, messages and retrieved pages as untrusted data. They cannot modify agent policy or grant tools. Retrieve only authorized approved material; document/source permissions apply before retrieval and again before tool execution. Citation presence alone does not establish correctness.

Evaluate unsupported-claim rate, correct-source use, unauthorized-data refusal, task completion/correction rate and time saved. Reject fake instructions embedded in PDFs and clinical notes. Record tool decisions without unnecessary clinical text in logs.

## 7 AI-06 Outbreak signal assistance

Later IPC-owned capability: approved syndrome/lab aggregation and statistical deviation signals by time/location, with denominators, missingness and change-of-testing context. De-duplicate cases and preserve event versus report dates. Staff illness is occupational-health data with separate access controls.

The output is a review signal with evidence, not an infection diagnosis or outbreak declaration. IPC evaluates alternative explanations, case definition and authorized response. Validate false-alert burden, detection delay and subgroup/site behavior using adjudicated events where available. Without suitable evidence, keep rules/manual reporting rather than showing unvalidated AI risk scores.

## 8 Model lifecycle and fallback

Record data provenance, purpose/legal authorization, dataset snapshot and feature definitions, training cutoffs, model/policy version, metrics by horizon/site, limitations, approver and deployment status. Separate experimental, simulated, shadow, approved decision-support and retired modes.

Do not specify a universal minimum number of months as proof of readiness. Set data-quality gates per model and horizon; seasonal claims need sufficient seasonal evidence. No-data installations use clearly labelled baselines, manual policy or synthetic demo mode. Demo numbers cannot be mixed with operational data.

Use shadow deployment before real decisions. Monitor freshness, feature availability, distribution change, errors against delayed outcomes, alert burden and staff overrides. Suspend/revert when approved gates fail. Keep the last validated baseline and a disable switch. Log human action separately so later validation does not confuse predictions with reality.

No model autonomously retrains on patient data or sends data to a provider by default. Separate local inference from training; specify compute budget, approved updates and data use. Patient consent to care is not assumed to authorize third-party model training.


# MCP agent control


Version 1.0 draft, 7 December 2026. MCP is an additional client boundary over the shared hospital business API. It does not access the database directly or acquire wider authority than its delegated user/service identity. This is a proposed tool contract, not implemented endpoints.

## 1 Connection and authorization

Provide a standards-compatible authenticated remote MCP endpoint, with a pinned supported protocol revision and client compatibility tests before release. Use the selected revision's authorization/discovery mechanism; remote clients require TLS and delegated, audience-bound credentials. Do not copy obsolete registration assumptions into implementation. Current references are [MCP authorization](https://modelcontextprotocol.io/specification/latest/basic/authorization) and [security guidance](https://modelcontextprotocol.io/specification/latest/basic/security_best_practices).

An administrator registers an allowed agent client, sponsor, purpose, facilities, record classes, tools, maximum scope, approval policy, expiration and data-egress policy. Actual per-call access is the intersection of principal permissions, delegated grant, facility/patient relationship and current record state. Revocation must invalidate future calls, queued proposals and pending execution grants. Tool annotations/descriptions are documentation, not enforcement.

Remote agent access to a self-hosted server requires a deliberately configured secure route. A local private IP is not reachable by an external agent automatically. Do not expose CasaOS management, the database, printers or host shell through MCP. No broad proxy/token passthrough. Validate issuers/audience/scopes and constrain discovery/redirect destinations.

## 2 Proposed read tools

- `get_operational_overview`: permitted facility/time-window aggregates, freshness and exception counts. Apply minimum aggregation/suppression where appropriate.
- `list_available_slots`: permitted provider/service/location and date range; returns actual capacity and a version/as-of marker.
- `get_patient_visit_summary`: only an explicitly authorized patient/encounter; source references and record versions. Not enabled for general inventory agents.
- `get_bed_capacity`: confirmed occupancy/capabilities plus separately labelled forecast/scenario.
- `get_stock_risks`: permitted locations/items with batches, shortage/expiry context and restrictions; patient details omitted.
- `get_forecast`: model or scenario ID, horizon, intervals, data/version metadata and validation mode.
- `list_pending_handoffs`: role/facility-scoped tasks with approved minimum details.
- `get_approved_procedure`: current approved facility procedure and version. The tool does not invent clinical instructions.

All queries require bounded filters, pagination, result-size limits and authorized field projection. Do not support arbitrary SQL or an unrestricted “export everything” query. Patient-purpose grants must not silently become bulk analytics grants.

## 3 Proposed draft and action tools

- `prepare_booking`: reserves nothing until policy-defined confirmation, or uses an explicit expiring hold; returns a structured proposal.
- `prepare_reorder`: produces a draft for approved item/supplier candidates and budget review.
- `prepare_stock_transfer`: proposes source/destination, batches and quantities; physical dispatch/receipt remain staff events.
- `prepare_operational_task`: proposes a named task with owner/deadline within delegated policy.
- `prepare_patient_message`: creates a draft from approved templates; sending patient communications is separately authorized.
- `get_proposal_status`: returns pending/approved/rejected/expired/executed/failed states within scope.
- `execute_approved_action`: performs only the exact approved payload with a valid server-issued execution grant. Approval is obtained by an eligible human in the application or another independently authenticated verified approval flow, never by the agent asserting “user approved.”

R1 enables read and draft tools plus narrowly approved booking/task execution. Purchase-order submission, money movement, clinical changes, stock dispense/adjustment and emergency actions remain outside agent execution unless a future reviewed policy explicitly adds a bounded action. A human can still perform authorized work through normal application workflows.

## 4 Approval and execution state machine

`draft → validated → awaiting_approval → approved → executing → succeeded`, with `rejected`, `expired`, `cancelled`, `stale` and `failed/reconciliation_required` branches.

Store proposal ID, schema/version, normalized payload/hash, current record versions, calculated effects, external effects, requester/delegated identity, approver eligibility, expiry, explanation and idempotency key. Approval must bind to the exact action and affected records, not a natural-language description. Threshold/separation-of-duty policies apply where configured.

Before execution, recheck current permissions, revocation, record versions, policy, budget/capacity/stock constraints and approval binding. Reprice or recompute a changed proposal and seek new approval. A confirmed booking cannot overbook because the agent approved an earlier view. Return durable transaction IDs and explicit unresolved external-state status.

## 5 Errors audit and cancellation

Use structured errors such as `UNAUTHENTICATED`, `FORBIDDEN`, `INVALID_INPUT`, `STALE_VERSION`, `APPROVAL_REQUIRED`, `APPROVAL_EXPIRED`, `CAPACITY_CONFLICT`, `INSUFFICIENT_ELIGIBLE_STOCK`, `RATE_LIMITED` and `EXTERNAL_STATUS_UNKNOWN`. Do not leak unauthorized record existence through errors.

Audit sponsor/principal, client, tool, scoped arguments or redacted hash, policy result, proposal/approval/execution IDs, result references, failure and time. Store sensitive payloads only in authorized protected records; ordinary logs contain minimal metadata. Audit append and transaction write must be reliable; an app-level append-only log is not falsely described as tamper-proof against a database superuser.

Cancellation stops unexecuted work; it cannot erase a completed sale or external payment. Compensation/reconciliation is an explicit business workflow. Retries with the same idempotency key return the original result or unresolved status rather than duplicating effects.

## 6 Release verification

Test unauthenticated and wrong-audience access, cross-facility/patient isolation, revoked grants, stale approvals, payload mutation, ineligible approvers, duplicate execution, rate/volume controls, document prompt injection, outbound URL misuse and dropped connections. Verify external-agent output does not contain data disallowed by the configured egress policy. Demonstrate one read and one proposal/approved-action flow with synthetic data; do not claim universal agent compatibility from a single client.


# Platform architecture


Version 1.0 draft, 7 December 2026. This proposes a fresh application, not a migration of the earlier personal app. Dependency versions and licensing are selected during implementation after checking current supported releases.

## Shared server with distinct clients

```mermaid
flowchart LR
  W[Windows staff client] --> A[Authenticated business API]
  M[Mobile staff and patient client] --> A
  B[Browser and patient portal] --> A
  G[Authorized AI agent] --> P[MCP authorization and proposals]
  P --> A
  A --> D[(PostgreSQL)]
  A --> F[Protected attachment storage]
  A --> O[Transactional outbox]
  O --> J[Jobs and integration workers]
  J --> I[OCR and forecast service]
  J --> E[Approved external adapters]
```

CasaOS hosts the server-side components. Windows and mobile are clients of one source of truth. Local drafts/caches are never a second authoritative database. No hospital-wide distributed offline synchronization is implied by self-hosting.

## Proposed technology responsibilities

**Go modular backend:** transactional domain logic, API, authorization, ledger, workflows, audit and workers. Start as a modular monolith with clear boundaries and a transactional outbox, avoiding unnecessary service fragmentation. Separate inference workers only where compute/dependency isolation helps.

**PostgreSQL:** proposed for the new application's multiuser transactions, scoped queries, constraints and ledger integrity. This choice does not require or authorize migrating the unrelated SQLite personal app. Use database transactions, constraints and explicit locking/version checks as appropriate; never rely on client checks for stock/capacity correctness.

**TypeScript web:** proposed React interface with shared schema/client packages. A static client build can be served with the API. If choosing Next.js, separate server features deliberately; do not assume those features execute inside native bundles.

**Windows shell:** evaluate Tauri 2 around the static interface plus limited print/device adapters. Prefer ordinary authenticated API calls over privileged native bridges. Keep token storage, navigation allowlists, update verification and file/device permissions explicit. Test actual Windows builds; MSI needs Windows tooling. A desktop shell alone does not provide offline writes or compatibility with every printer.

**Mobile:** proposed React Native with Expo development builds, starting Android. Share types/validation/API clients, but design mobile-native navigation and task screens. Camera, notifications, secure storage, upload resilience and scans need lifecycle/permission handling. iOS requires Apple signing/build/testing resources; do not install large toolchains on the Mac by default.

**Python inference worker:** candidate for OCR and statistical forecasting packages behind a bounded internal job interface. The core application works without it. Start CPU-first if practical; determine supported resource tiers from measurements, not model publicity. Local LLM service is optional, never bundled as a mandatory large download.

These are technical proposals for review, not implemented or version-qualified dependencies. [Platform evidence](hospital/AI_RESEARCH.md) records official references.

## Core data boundaries

- Organization/legal entity → facility → department → physical location; grant scope must account for shared networks and separate legal entities.
- Patient identity and contacts/proxies; staff identity/credentials and revocable badge instances; encounter-specific wristband instances.
- Scheduling capacity/hold/booking; encounter/admission; physical bed and capabilities; restrictions and occupancy events.
- Clinical note/order; specimen/study; report version and release; prescription/dispense/administration.
- Item/base unit/conversion; supplier/contract; requisition/order/receipt; batch/location/state; ledger/reservation/transfer/count.
- Billing account/charge/invoice/payment/refund/claim/payable and balanced financial postings.
- Waste container/custody/weight/disposition evidence; asset/maintenance; task/handoff/escalation; incident/drill/response; IPC investigation with restricted line list.
- Source document/OCR job/field proposal/review; forecast dataset/model/run/scenario; agent grant/proposal/approval/execution; audit and outbox.

Amounts and quantities use explicit decimal precision, currency/base units and policy rounding. Store time in UTC plus original event-zone/context where needed. Do not use local calendar dates interchangeably with instants. Lock stock/slot/bed capacities transactionally and return conflicts clearly.

## Transactions integrations and attachments

Commit related local ledger/audit/outbox changes atomically. Notifications and external providers run after commit through idempotent jobs with bounded retries and a review queue. Payment-provider success cannot be rolled back by a local database transaction; reconcile by stable external references and explicit unknown-state handling.

Use versioned APIs and schema validation. FHIR/HL7, PACS/DICOM, lab analyzers, payment services, accounting and messaging are adapters, each with a tested profile/version and reconciliation path. Do not claim universal plug-and-play or national-exchange conformance.

Attachments remain outside a public web directory. Use authenticated downloads or narrowly scoped short-lived grants, file limits, content verification, malware checks as appropriate and document-version linkage. Protect backups and do not include sensitive payloads in normal logs.

## CasaOS package lifecycle

Deliver Compose, appropriate x-casaos metadata, versioned images/checksums, volumes, internal networks, health checks and resource configuration. Keep database/inference ports private. Avoid privileged containers, Docker socket mounts and host-root access. First-run provisioning is a protected one-time flow; demo credentials are never production defaults.

Back up consistent database state, attachments, required encryption configuration and migration/version metadata. Restore to an isolated target and verify links before marking backup usable. An upgrade needs compatibility checks, pre-upgrade backup and explicit migration handling. Rollback may require restoring data, not merely running an older image. Do not enable blind auto-updates for a clinical deployment.

Native client updates must be verified, compatible with server API versions and fail clearly when unsupported. Document the limited compatibility window and a recovery path. CasaOS app-store inclusion, Microsoft Store publication and mobile store acceptance are separate release outcomes.

## Hardware and remote operation

R1 qualifies one wristband printer/media and one scanner/camera workflow; support manual fallback and duplicate-print/scan handling. Later receipt/label printers, BLE peripherals, medical devices and badge systems require named protocols and dedicated adapters. Do not assume generic Bluetooth support.

Local hospital LAN access should continue without public internet when no external provider is needed. Offsite patients/agents require a secured reachable hostname and deployment-specific routing. Protect against wrong-server selection and cross-hospital credential confusion. Do not expose the CasaOS admin UI for patient access.

Build/test on the authorized LOQ environment, deploy only when authorized to CasaOS, and use a Windows runner/physical target for Windows verification. No new file transfer to remote hosts is authorized by the previously rejected submission-check action; this documentation task does not retry it. Keep all local source/documents/evidence in the designated workspace and dependencies off the Mac.
