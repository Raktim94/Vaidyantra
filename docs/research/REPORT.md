# Global hospital management research

Research date: 7 December 2026. Scope: hospitals worldwide, including public, private, rural, district, teaching and multispecialty facilities. This is a secondary research synthesis and product discovery baseline; it is not an exhaustive census or proof of demand for a particular application.

## Recommendation

Build a new open-source hospital operations application around **traceable work across departments**, with a patient portal. Keep the long-term vision broad, but make the hackathon release demonstrate one complete outpatient journey and a small operational traceability workflow. The core question is: what needs to happen next, who owns it, and is there reliable evidence that it happened?

The proposed differentiator is an exception worklist connecting bookings, clinical orders, lab reports, pharmacy fulfillment, stock movements and waste handovers. Each exception has an owner, deadline, reason, escalation and audit trail. This is a product hypothesis to test with staff, not an established market gap. Existing open-source software already covers many requested modules.

Do not equate installing software with fixing hospital operations. Staffing, funding, clinical training, sanitation, physical equipment, procurement authority and disposal infrastructure remain necessary.

## What the evidence establishes

WHO reports that approximately one in ten patients experiences harm in health care; it identifies organizational processes, coordination, technology and communication among contributing factors. This is a global health-care estimate, not a measured rate for the hospitals this app will serve. It supports treating identity, medication and handoffs as safety-sensitive workflows. [WHO patient safety](https://www.who.int/news-room/fact-sheets/detail/patient-safety).

Test handling needs more than a report download. The SAFER guidance covers tracking orders and results, responsibility for follow-up, acknowledgment and escalation. A systematic review also cautions that acknowledgment alone may fail to ensure subsequent action. The application should distinguish delivery, viewing, clinical review and completed follow-up. [SAFER test results guide](https://healthit.gov/wp-content/uploads/2025/06/SAFER-Guide-8.-Test-Results-Reporting-Final.pdf), [JAMIA systematic review](https://academic.oup.com/jamia/article/26/7/678/5445904).

Pharmacy visibility has concrete precedents. A prospective intervention in five hospitals in Cádiz, Spain, used Farmastock to show high-cost medicines available for transfer, including near-expiry stock. It reported €675,757.52 in savings over its study period. This is a specific network's result and cannot be projected onto our app. It supports testing stock visibility and authorized transfer workflows. [Farmastock study](https://pmc.ncbi.nlm.nih.gov/articles/PMC9437392/).

WHO distinguishes general waste from hazardous waste and describes failures involving training, resources, oversight and disposal systems. Tracking bags and handovers can support accountability; it does not perform segregation or treatment. [WHO health-care waste](https://www.who.int/news-room/fact-sheets/detail/health-care-waste).

The WHO infection-prevention report describes infections and WASH deficiencies as continuing risks. A cleaning checklist can document work, but cannot establish that a room or instrument is safe without the required process and supervision. [WHO IPC report](https://www.who.int/publications/i/item/9789240103986/).

Patient-facing features need comprehensible information and help navigating care. Evidence reviews identify requests for clearer information and communication features, while AHRQ emphasizes plain language and checking understanding. A portal should show what a result means for the next administrative step and how to contact the care team, with clinical explanations reviewed by clinicians. [Patient portal suggestions review](https://pmc.ncbi.nlm.nih.gov/articles/PMC8075519/), [AHRQ health literacy toolkit](https://www.ahrq.gov/health-literacy/improve/precautions/index.html).

## Department problem map

The separate [problem catalogue](PROBLEM_CATALOGUE.md) and [structured catalogue](problem-catalogue.json) expand these areas into individual problems, proposed features, owners, automation boundaries, metrics and validation questions. Those entries are candidate requirements; a linked source may establish the workflow or risk without proving every proposed feature is needed everywhere.

### Registration and front desk

Hospitals need to identify returning patients, manage walk-ins and referrals, capture valid demographics, explain costs, and route people to the right service. Duplicate or mixed records can fragment or contaminate clinical information. Registration should suggest possible matches for trained staff review, support uncertain identities and preserve a traceable correction process. [SAFER patient identification](https://www.healthit.gov/wp-content/uploads/2025/06/Safer-Guide-6.-Patient-Identification-Final.pdf).

Proposed capabilities: patient search before creation, unique internal identifiers, configurable demographic validation, appointment and token queues, accessibility/language needs, referral capture, printable slips, deposits and transparent status. Do not make a national identifier or smartphone mandatory for receiving care. Walk-ins and assisted registration must remain usable.

### Scheduling and patient flow

Coordinate clinicians, rooms, equipment and appointment duration. Handle cancellations, leave, overruns, urgent walk-ins and resource conflicts. Display realistic queue status without promising exact treatment times. NHS discharge guidance illustrates how bed availability depends on coordinated discharge work across teams; this is an England-specific operational example, not a global operating rule. [NHS model discharge pathway](https://www.england.nhs.uk/long-read/model-discharge-pathway/).

Proposed capabilities: transactional slot reservation, waitlists, rescheduling, check-in, delay notices, bed status, cleaning dependencies and explicit transfer acceptance. Scheduling algorithms should not assign clinical urgency without an approved triage process.

### Clinical documentation and handoffs

Doctors and nurses need current problems, allergies, medicines, observations, orders and pending tasks. Record authorship, time, status and corrections. AHRQ's handoff guidance emphasizes transfer of responsibility, receiver acknowledgment and opportunity for discussion. A message sent is not a responsibility accepted. [TeamSTEPPS communication](https://www.ahrq.gov/teamstepps-program/curriculum/communication/overview/index.html).

Proposed capabilities: concise encounter forms, structured handoffs, coverage rosters, pending-item lists and signed amendments. AI may draft from selected records with references; the clinician must verify the draft before it enters a signed record.

### Laboratory and imaging

Track an order through specimen collection, receipt, processing, verification and release. Maintain specimen identity, rejection reasons, corrected results and external-test reconciliation. Proposed imaging support should link orders and reports to an established PACS rather than implement image storage and diagnostic viewing from scratch. Orthanc provides a DICOM server and APIs that can support an integration. [Orthanc](https://www.orthanc-server.com/static.php?page=about).

Critical-result notification needs a named clinician, backup contact, receipt confirmation and escalation under hospital policy. Patient portal viewing must not silently close a clinician's follow-up task.

### Pharmacy POS and medication fulfillment

A pharmacy POS must connect financial settlement, prescription authorization and the physical stock ledger. Selling a medicine, dispensing it and administering it are distinct events. Preserve exact product strength, formulation, pack size, units, batch, expiry and location. Barcode scanning is useful only when the encoded identifiers and pack conversions are correct.

Proposed capabilities: prescription-linked basket, pharmacist approval, partial dispensing, earliest-expiry eligible batch suggestions, expired/recalled/quarantined batch blocking, reversals, returns quarantine, receipt printing, cash reconciliation and audit. Support equivalent-product suggestions only through pharmacist authorization and applicable local rules. Clinical interaction checking requires a maintained and appropriately licensed knowledge source; do not substitute an LLM's memory.

### Procurement and hospital stock

Separate purchasing intent, purchase order, physical receipt, inspection, invoice, payment and consumption. Track consumables across central stores, pharmacy, ward cupboards and procedure rooms. Quantities must be represented in explicit base units; a box is not a tablet. Account for damaged goods, consignment, supplier returns, recalls, cold-chain excursions and stock counts.

Proposed automation: low-stock and expiry alerts, reorder drafts, approval routing, variance queues, receipt matching and transfer requests. Start with simple transparent thresholds. Forecasting requires reliable historical demand, stockout periods and supplier lead times; simulated data cannot establish forecast accuracy.

### Waste management

The proposed chain is generation location → identified container → collection → storage → transport handover → treatment/disposal evidence. Record category, weight and unit, timestamps, collector, destination and discrepancies. Keep waste categories, labels, colors, storage limits and licensed operators configurable by jurisdiction. Never apply one country's color scheme globally.

An expired-stock write-off may create a waste task, but must not mark physical disposal complete. Require the actual authorized handover and completion evidence. For a demo, QR scanning can show custody events; a scan proves a recorded event, not treatment quality.

### Administration and supporting services

Long-term scope includes admission/discharge/transfer, billing and claims, staff credentialing and rosters, equipment maintenance, theatre planning, sterile supplies, blood services, nutrition, laundry, cleaning, ambulance dispatch, mortuary records, incident reporting, patient complaints and regulatory reporting. These vary sharply by facility and country. GNU Health's module catalogue demonstrates the breadth of a hospital system, rather than proving that every hospital needs every module. [GNU Health features](https://docs.gnuhealth.org/his/features.html).

Equipment inventory and maintenance merit a distinct subsystem: assets have serial numbers, service histories and calibration obligations, unlike consumable stock. WHO publishes guidance specifically on equipment inventory and maintenance systems. [WHO equipment information systems](https://www.who.int/publications/i/item/9789240111257).

## Patient portal requirements

### Before a visit

Search doctors by specialty, location, language, accessibility and actual bookable availability. Show fees and cancellation policies. Offer booking, cancellation, rescheduling, reminders, referral upload, preparation instructions and assisted booking. Avoid a symptom checker as the initial entry gate. Describe emergency contact routes using locally configured, verified information.

### During care

Show check-in status, queue updates with uncertainty, visit location, orders, billing estimates and who to contact. Patients can provide history and corrections, but submitted information should remain distinguishable from clinician-verified facts. Support multilingual, screen-reader and low-bandwidth use. Sensitive information must not appear on public queue screens.

### After a visit

Provide released lab reports and report versions, visit summaries, prescriptions, medicine fulfillment status, itemized bills, receipts, discharge instructions, follow-up booking and secure non-emergency messaging. Display report units, reference ranges and the performing laboratory's metadata. Do not label an isolated out-of-range value as a diagnosis. Explanations and translation need clinical review.

### Identity and family access

Treat patient, caregiver, guardian, dependent and staff identities separately. Define scoped proxy access, verification, expiry and revocation, including local rules for minors and sensitive services. Shared phone numbers must not imply shared medical access. Patients should request corrections, review relevant sharing permissions, obtain exports and see a clear support path.

### Notifications

Separate queued, sent, delivered, opened and acted-on states. Use minimal-content SMS/email notifications that direct patients into authenticated access. A delivery receipt is not proof of understanding. Include failed-delivery work queues and approved alternate contact procedures. Messaging must state its response expectations and lack of emergency monitoring.

## Global product design

Use a common workflow engine with versioned country and facility configuration. Global scope means adaptability, not simultaneous legal readiness for every country.

- **Low-resource and rural facilities:** minimize bandwidth, shared-device exposure and operational burden; plan downtime workflows and reconcile paper events. Offline writes need deliberate conflict handling, especially for stock and scheduling.
- **District and medium hospitals:** focus on front desk, outpatient work, laboratory, pharmacy and stores; avoid forcing enterprise setup complexity.
- **Large referral and teaching hospitals:** expect many locations, coverage teams, specialist systems, interfaces and complex access rules. A full replacement is a major implementation program.
- **Public networks:** consider referrals, procurement controls and required reporting; authority to share stock or patient data may differ between facilities.
- **Private hospitals:** estimates, deposits, packages, payer authorization and reconciliation can shape workflow, but billing must not obscure clinical task ownership.

Localize currencies, money rounding, tax and invoice rules, names and addresses, dates and time zones, measurement units, drug catalogues, coding systems, consent, proxy access, data location, retention and disposal policies. Separate organization, facility, department, location and legal entity. A hospital network is not necessarily one permission boundary.

FHIR offers a health-data exchange framework. Choose an explicit release and receiving-system profile rather than claiming universal compatibility. Country ecosystems may use a different version from the newest base specification; for example, the current ABDM guide inspected here is 6.5.0 on FHIR R4. [HL7 FHIR](https://www.hl7.org/fhir/), [ABDM guide](https://www.nrces.in/ndhm/fhir/r4/). No production national integration is implied.

This research does not establish compliance with GDPR, HIPAA, Indian privacy law or any other jurisdiction. Before a real pilot, select a country and verify its current privacy, prescribing, pharmacy, laboratory, waste, accessibility, medical-device and billing requirements with responsible local owners.

## Automation opportunities and boundaries

**Good initial candidates:** appointment reminders, overdue-task worklists, reorder drafts, expiry lists, report-availability notices, missing-field checks, waste-pickup reminders and audit exports. Use deterministic rules where the inputs and policy are explicit.

**Require professional approval:** medication substitution, prescription changes, critical-result action, patient-record merge, purchase approval, clinical report release, controlled-drug adjustments, waste classification exceptions and disposal certification.

**AI candidates to test later:** summarize an operational backlog with record links, draft messages, extract fields from supplier invoices for review, explain an inventory variance, and search approved local procedures. Measure correction rates and time saved. Keep an ordinary structured interface for every essential flow.

Do not autonomously diagnose, dose, triage, interpret diagnostic images, certify infection safety or authorize treatment. No third-party AI receives patient information by default. For an operational assistant, authorization must be enforced at the API and record level; natural language is not an access control.

## Existing software and originality

**Bahmni** is the closest broad hospital reference: its documentation covers registration, clinical records, inpatient care, laboratory, pharmacy and administrative integrations. It establishes a substantial existing baseline. Review actual current packaging and licenses before adopting components. [Bahmni features](https://bahmni.atlassian.net/wiki/spaces/BAH/pages/13107215).

**OpenEMR** provides practice management, scheduling, records and a patient portal including lab access, messaging and payments. It is a useful portal and outpatient workflow benchmark; its published features are not an independent usability evaluation. [OpenEMR features](https://www.open-emr.org/wiki/index.php/OpenEMR_Features).

**GNU Health** covers a broad clinical and institutional domain. **OpenMRS** offers a platform and extension ecosystem for medical records. **Orthanc** is a potential imaging integration. These are alternatives and integration candidates, not recommendations to assemble all of them for the hackathon. [GNU Health](https://docs.gnuhealth.org/his/features.html), [OpenMRS](https://openmrs.org/download/), [Orthanc](https://www.orthanc-server.com/static.php?page=about).

The investigation has not established that competitors lack waste tracking, exception queues or specific integrations. Validate those claims through current-version demos and maintainer documentation. Originality should come from a demonstrated improvement in a workflow, simple setup or interoperability, not an unsupported claim to be the first all-in-one hospital system.

## Hackathon release proposal

Build a fresh application with a synthetic outpatient demo. Proposed sequence:

1. A patient books an available slot; concurrent booking of the same capacity is rejected.
2. Reception searches for the existing patient, checks in the booking and starts an encounter.
3. A clinician records a minimal consultation and creates a laboratory order and prescription.
4. A lab user verifies and releases a synthetic report; the patient sees only their released report.
5. A pharmacist partially or fully dispenses from eligible stock; sale and stock mutation commit together.
6. The admin worklist shows unresolved items, owners and escalation history.
7. A separate near-expiry or damaged-stock scenario creates a write-off proposal and a waste handover task, completed by an authorized staff user with recorded evidence.

This is a proposed release, subject to the remaining time after the workshop date is confirmed. Implement booking, report access and pharmacy integrity first; keep waste tracking small. Bed management, full claims, theatre, blood bank, national exchange, diagnostic decision support and native mobile clients belong after the initial release. Use responsive web access for the patient demo.

### Acceptance criteria

- A second patient cannot retrieve another patient's report by changing an identifier or object-storage URL.
- Draft reports remain staff-only; corrections create a version and preserve provenance.
- Concurrent purchases cannot oversell stock; quantities and monetary totals remain exact.
- A timed-out retry cannot duplicate a sale, stock movement or payment event.
- Expired, recalled and quarantined batches cannot be dispensed through the ordinary sale path.
- A return creates a financial reversal and a separate stock disposition; it never automatically makes returned medicine saleable.
- A cancelled appointment releases capacity correctly; daylight-saving and facility-zone cases are explicit.
- A result viewed by the patient leaves required clinician follow-up open.
- Waste handover and disposal completion are distinct states; duplicate scans do not duplicate weight.
- Unauthorized roles cannot release reports, approve write-offs or close disposal tasks.
- A failed notification remains visible; restored backups retain the transaction and audit history.

These are proposed tests, not completed verification. Build and test on LOQ under the recovered workspace preference.

### Proposed delivery order

Start with interviews and workflow sketches, then identity/authorization and the transaction model. Deliver the outpatient journey before extra dashboards. Reserve time for concurrent-write tests, access-control tests, correction/reversal paths, documentation, a clean install and one real scheduled operational job. Do not allocate a dated schedule until the actual deadline is known.

### Measures for a pilot

Measure median and 90th-percentile queue wait; booking no-shows per scheduled appointment; lab turnaround from collection to verified report; follow-up completed by the facility's policy deadline; physical count variance; stockout days per tracked item-location; expired value written off per period; disposal tasks overdue against configured policy; staff task completion time; and patients completing booking/report access without assistance.

Use an observed baseline and consistent denominators. No savings, outcome improvements or adoption rates are forecast here. Revenue, staff speed and patient safety need different measures.

## Validation before implementation expands

Interview reception, a clinician, a nurse, a lab technician, a pharmacist, stores/procurement, waste/housekeeping, finance and IT, plus patients and caregivers. Sample across at least two health-system contexts before claiming global fit. A pragmatic first discovery round could include 8–12 staff and 5–8 patients; these are planning targets, not statistically representative sample sizes.

Ask for the last real workflow failure, its consequence and current workaround. Observe one workflow end to end with permission. Identify who can approve changes, budget and integration access. Test clickable booking, report and dispense flows using fictional data. Record contradictory findings and reasons a hospital would prefer its current system.

Ask which tasks software cannot fix, what happens during an outage, how exceptions are handled, which data are already collected, and whether a new tool would create double entry. Do not collect identifiable clinical records for hackathon research.

## Research scope and remaining gaps

This work prioritizes WHO, public safety guidance, published research, standards and upstream product documentation. Agent Reach and built-in web search were used to discover and read public sources. Social complaints were not treated as prevalence estimates. Full-text access failures are recorded in the methods file.

English-language coverage and international/US/UK/Indian references predominate. This is not country-by-country field research. Detailed specialty workflows, procurement economics, hospital budgets, market size, current competitor usability and country-specific legal requirements remain unvalidated. The catalogue is deliberately broader than the evidence-backed release recommendation.

Read [research methods and scraping tools](METHODS.md), [current project brief](../../requirements/PROJECT_REQUIREMENTS.md), [source register](SOURCES.md) and [problem catalogue](PROBLEM_CATALOGUE.md) for reusable detail.
