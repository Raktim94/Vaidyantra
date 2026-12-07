# Hospital workflow design playbook

These reference workflows turn hospital activities into designable sequences. They combine published safety/process guidance with proposed software behavior. They are not observations of a particular hospital, clinical protocols, or a universal operating procedure. Validate roles, approvals, timing and exceptions with the target facility before coding each module. Global realism requires supporting different local processes rather than forcing one sequence everywhere.

For each event retain the acting user, role, facility/location, affected record, source system, event time, recorded time, reason and version. Every handoff needs an accountable recipient and an exception route. Clinical and financial states should remain distinct.

## 1 Booking and arrival

**Trigger and people:** patient, caregiver or reception requests a visit; scheduling staff owns availability, and reception owns arrival.

**Reference sequence:** select service/provider/location → evaluate duration and resource capacity → create short-lived hold → confirm booking → send preparation information → arrive and verify identity → check in → enter the clinical queue → record attendance or no-show. Cancellation, rescheduling and clinician absence are separate events.

**Design details:** a slot may have capacity greater than one, but capacity must be explicit. A booking is not an encounter. Store facility time zone and display the patient's intended local time clearly. Record which party changed the appointment. Do not expose other patients on a waiting-room screen.

**Exceptions:** two requests race; clinician cancels; reminder fails; patient arrives late; urgent walk-in takes priority; appointment overrun; patient has no phone. Reception must have assisted alternatives. Payment policy may affect booking, but emergency access cannot be inferred from that outpatient rule.

**Evidence and validation:** scheduling/portal capabilities exist in [OpenEMR documentation](https://www.open-emr.org/wiki/index.php/OpenEMR_Features). The exact hold and queue behavior above is a proposed design. Test concurrent bookings and ask reception how they handle overruns.

## 2 Registration and identity correction

**Trigger and people:** new arrival or referral; registrar captures demographics, a designated identity steward reviews suspected duplicates.

**Reference sequence:** search existing records → compare approved identity attributes → select an existing patient or create a new internal identity → capture contacts separately → associate visit → flag uncertain match. Amendments preserve old values and reasons.

**Exceptions:** unknown unconscious patient, missing date of birth, transliterated name, twins, shared family phone, changed address, deceased patient, wrong record selected. Create a temporary identity where policy allows; later reconciliation must review linked orders, results and financial records.

**Completion:** identity is accepted for the visit; uncertain duplicates remain explicit work items. Never automatically merge patients based only on name or phone similarity. Test undo/correction and cross-system mapping, not just form validation. [SAFER patient identification](https://www.healthit.gov/wp-content/uploads/2025/06/Safer-Guide-6.-Patient-Identification-Final.pdf).

## 3 Outpatient consultation and orders

**Trigger and people:** checked-in patient reaches clinician; nurse may record observations, clinician owns the assessment and orders.

**Reference sequence:** confirm patient → review relevant history/allergies/medications → document observations and assessment → create or cancel orders → sign encounter → send next-step instructions and route follow-up tasks. A draft note must not appear signed.

**Exceptions:** incomplete prior records, declined procedure, patient leaves before completion, referral outside the facility, order entered on wrong patient, cancelled order already in progress. Capture a cancellation request and downstream acknowledgment rather than silently deleting the order.

**Records and completion:** encounter, note versions, order author, status, intended performer and follow-up owner. Closing a visit must not close unfinished diagnostic tasks. Reference domain: [Bahmni workflows](https://bahmni.atlassian.net/wiki/spaces/BAH/pages/13107215); exact forms need clinician review.

## 4 Emergency arrival and referral

**Trigger and people:** emergency presentation or incoming ambulance; qualified emergency staff owns triage and reassessment.

**Reference sequence:** receive patient → establish workable identity without delaying urgent care → trained staff assess urgency → provide/document care → reassess → admit, discharge or refer → receiving team accepts handover. Transfer planning records destination, transport and information sent.

**Exceptions:** unidentified patient, no bed, unavailable referral center, deterioration while waiting, mass-casualty conditions, transport delay, no network. Clinical policy determines priority and escalation; a generic booking queue must not determine emergency urgency.

**Completion:** an authorized disposition and accepted responsibility, not a referral message merely sent. WHO provides emergency documentation and transfer tools; use them as a reference with local training. [WHO Emergency Care Toolkit](https://www.who.int/teams/integrated-health-services/clinical-services-and-systems/emergency-and-critical-care/emergency-care-toolkit).

## 5 Admission and bed assignment

**Trigger and people:** authorized admission request; admitting team, bed manager, ward nurse and housekeeping coordinate.

**Reference sequence:** establish required bed capabilities → locate suitable capacity → reserve → receiving ward confirms readiness → patient physically arrives → staff accepts clinical handoff → mark occupied. Bed status and patient location must reflect physical reality.

**Exceptions:** patient needs a different level of care, isolation constraint, reserved bed becomes unavailable, patient remains in the emergency area, unauthorized transfer, cleaning incomplete. A patient can be clinically admitted while still awaiting physical placement; represent both facts.

**Completion:** patient is received with clear responsibility. Record request, reservation and arrival timestamps separately. Proposed software state model informed by [NHS flow guidance](https://www.england.nhs.uk/long-read/model-discharge-pathway/); validate local bed categories.

## 6 Ward care and shift handoff

**Trigger and people:** inpatient care, shift change or coverage change; outgoing and incoming clinicians/nurses share responsibility for transfer.

**Reference sequence:** review current plan → identify pending tasks and important changes → provide structured handoff → receiving staff reviews and acknowledges → continue observation and tasks. Keep actual observations and administration records separate from plans.

**Exceptions:** incoming staff unavailable, interrupted handoff, urgent deterioration, task overdue, medication held/refused, order changed during shift. Record why work was not performed and who must respond; do not force false completion.

**Completion:** responsibility is explicitly accepted and outstanding tasks persist. [AHRQ TeamSTEPPS](https://www.ahrq.gov/teamstepps-program/curriculum/communication/overview/index.html) supports this responsibility/acknowledgment principle. Clinical task schedules require local approval.

## 7 Laboratory order and specimen

**Trigger and people:** clinician orders a test; collector confirms identity, laboratory receives and processes the sample.

**Reference sequence:** validate order → collect and label according to lab policy → transport → receive/accession → accept or reject → prepare/analyze under quality controls → technical/clinical verification → release report. External send-out testing retains destination and expected return.

**Exceptions:** no sample, wrong container, mismatched label, inadequate volume, transport delay, unusable sample, equipment/QC failure, repeat run, external result missing. Rejection creates a documented recollection or clinical-review task, not an unexplained disappearance.

**Completion:** verified result linked to the correct order and patient, with retained specimen disposition information. WHO laboratory training covers collection, transport, rejection, storage and disposal; the app's state names are proposed. [WHO LQMS sample management](https://extranet.who.int/hslp/content/LQMS-training-toolkit).

## 8 Report release and critical-result follow-up

**Trigger and people:** verified result is available; laboratory authorizes release, responsible clinician owns follow-up.

**Reference sequence:** release versioned report → notify responsible recipients → record receipt/review → communicate with patient → document action or reason no action is needed → track ordered follow-up to completion. The portal displays only released versions allowed under local policy.

**Exceptions:** responsible clinician away, notification failure, urgent value, corrected report, patient cannot be contacted, patient reads result before discussion. A backup route and time policy must be configured by the facility. Patient viewing does not resolve clinical responsibility.

**Completion:** required clinical action and communication are documented. Preserve original and corrected reports. [SAFER results guide](https://healthit.gov/wp-content/uploads/2025/06/SAFER-Guide-8.-Test-Results-Reporting-Final.pdf). Its guidance informs this design; no universal alert interval is prescribed here.

## 9 Radiology request and reporting

**Trigger and people:** imaging request; scheduler, technologist and radiologist handle distinct stages.

**Reference sequence:** review request and required preparation → schedule resources → verify patient and procedure → perform acquisition → reconcile study/accession in PACS → radiologist signs report → send report/follow-up task to clinician.

**Exceptions:** preparation incomplete, patient cannot undergo examination, equipment failure, mismatched study identity, outside images required, urgent communication, amended report. Clinical safety checks and exposure protocols are specialist-owned.

**Completion:** signed report and study reference correspond to the intended patient/order. Use PACS/DICOM integration; a PDF attachment is not equivalent to a complete imaging system. [Orthanc technical reference](https://www.orthanc-server.com/static.php?page=about); scheduling and clinical checkpoints require radiology validation.

## 10 Pharmacy dispense and POS settlement

**Trigger and people:** authorized prescription or locally permitted nonprescription request; pharmacist owns eligibility, cashier owns settlement where roles differ.

**Reference sequence:** verify patient/prescription → pharmacist reviews medicine and available supply → select eligible product/batch → confirm quantity in base units → price authorized items → settle according to facility payment/credit policy → commit dispense and stock movement → provide receipt/instructions. Inpatient credit, discharge supply and retail sale may differ.

**Exceptions:** unavailable product, partial supply, approved substitution, insufficient funds, cancelled prescription, batch recall, expired stock, concurrent last-unit sale, timeout after payment. Record remaining prescription quantity and actual dispense; do not mistake a payment failure for an unperformed physical handover.

**Completion:** prescription fulfillment, stock and financial events reconcile. Administration to a patient is a separate nursing/clinical record. The exact POS sequence is a proposed design based on pharmacy/ERP domains, not a globally mandated order. [Bahmni](https://bahmni.atlassian.net/wiki/spaces/BAH/pages/13107215).

## 11 Pharmacy returns refunds and recalls

**Trigger and people:** returned medicine, erroneous transaction or recall notice; pharmacist, finance and quality staff own different approvals.

**Reference sequence:** locate original dispense → record return request → assess allowed refund → reverse financial amounts with original reference → quarantine physically returned items → qualified staff determines stock disposition → return to supplier or arrange disposal if appropriate.

**Exceptions:** missing receipt, partial return, tampered packaging, unknown storage conditions, already-administered medicine, controlled item, recall spanning several locations. A refund must not automatically increase usable stock. Preserve original transaction and issue linked reversals.

**Completion:** money and every physical unit have traceable outcomes. Product-return eligibility and controlled-drug procedures require country and facility validation. This is a proposed ledger design; inter-hospital reuse precedent is narrower. [Farmastock](https://pmc.ncbi.nlm.nih.gov/articles/PMC9437392/).

## 12 Purchase request through supplier payment

**Trigger and people:** low stock or approved demand; requester, approver, procurement, receiving team and accounts payable.

**Reference sequence:** requisition → approval/budget check → purchase order → supplier acknowledgment → delivery → inspect quantity/batch/expiry/condition → accept into stock or quarantine → match invoice/receipt/order → approve payment → reconcile payment.

**Exceptions:** partial delivery, damaged/short-dated stock, substituted items, mismatch in pack size/tax/price, missing invoice, urgent procurement and supplier dispute. Physical receipt can precede invoice; invoice receipt cannot prove physical delivery.

**Completion:** each line has received/rejected/outstanding quantities and accounted financial status. Three-way matching and approval limits are proposed design rules to validate with procurement. Institutional stock/billing domain reference: [GNU Health](https://docs.gnuhealth.org/his/features.html).

## 13 Warehouse and ward stock transfer

**Trigger and people:** ward requests consumables; stores dispatches, receiving ward verifies.

**Reference sequence:** request → approve if required → reserve source batches → pick/dispatch → mark in transit → recipient counts and accepts → post received quantities and resolve differences. Ward consumption records location, quantity, reason and patient/procedure linkage where appropriate.

**Exceptions:** missing parcel, breakage, incorrect batch, partial receipt, cancelled transfer after dispatch, pack conversion error, ward count mismatch. In-transit quantity must not appear usable at both ends.

**Completion:** source, transit and destination quantities reconcile. Each movement is an immutable ledger entry with reversal support. These transaction semantics are proposed; staff must confirm their physical custody process. [GNU Health stock module reference](https://docs.gnuhealth.org/his/features.html).

## 14 Expiry cold-chain excursion and stock write-off

**Trigger and people:** approaching expiry, damage, recall or temperature incident; pharmacy/quality determines disposition, inventory approver authorizes write-off.

**Reference sequence:** identify affected item/batch/location → isolate availability where required → review condition and evidence → approve transfer, supplier return, release or write-off → update stock state → create waste task if needed.

**Exceptions:** disputed temperature reading, stock already dispensed, same lot at other sites, false recall match, quantity discrepancy. An expiry alert is not a physical disposal record. Do not automatically release stock after a sensor returns to normal.

**Completion:** an authorized disposition accounts for affected quantity. Country rules govern allowed medicine transfers; [Farmastock](https://pmc.ncbi.nlm.nih.gov/articles/PMC9437392/) supplies a specific Spanish-network precedent, not worldwide permission.

## 15 Waste generation through disposal evidence

**Trigger and people:** ward/lab/pharmacy generates waste; trained source staff, collector, storage operator, transporter and authorized treatment operator participate.

**Reference sequence:** assign approved waste stream/container → record generation location/time → seal/identify container → collect and weigh → transfer to storage if applicable → hand over to authorized operator → record transport receipt → receive/review treatment or disposal evidence → reconcile and close.

**Exceptions:** wrong segregation, leaking container, unidentifiable bag, overdue collection, weight mismatch, missed pickup, incomplete operator documents, missing final evidence. Incident handling may require a separate safety process. Do not infer treatment from a pickup scan or invoice.

**Completion:** required custody evidence and disposition are recorded under a versioned local policy. Container colors, hazardous classes and deadlines are local configuration. [WHO health-care waste](https://www.who.int/news-room/fact-sheets/detail/health-care-waste) supports segregation and safe management; this custody state machine is a proposed implementation.

## 16 Theatre and sterile instrument workflow

**Trigger and people:** clinician requests procedure; theatre coordinator, surgeon, anesthesia team, nurses and sterile-services staff.

**Reference sequence:** plan procedure and resources → verify required assessments/consent/readiness → perform locally adopted safety pauses → document procedure and used supplies/specimens → recovery handoff → reconcile instruments and follow-up. Instrument sets separately move through decontamination, processing, qualified release, storage and use.

**Exceptions:** emergency case, unavailable implant, cancelled operation, failed processing cycle, damaged instrument, count discrepancy and postoperative transfer delay. A checklist click must not pretend an omitted safety action happened.

**Completion:** procedure record, supplies, specimens and patient handoff reconcile. [WHO safe-surgery resources](https://www.who.int/teams/integrated-health-services/quality-of-care-and-patient-safety/patient-safety-guidance-and-tools/safe-surgery/tool-and-resources) are the checklist reference. Full sterile-services procedures need separate specialist validation; exclude this module from the first release.

## 17 Blood component request through transfusion reconciliation

**Trigger and people:** clinician orders blood component; collector, blood bank, transporter and administering clinical staff.

**Reference sequence:** request → verify patient/sample identity → compatibility and eligibility work by qualified staff → select/reserve component → issue and transport under controlled conditions → bedside checks → administer and monitor → document reaction or completion → reconcile unused/returned components.

**Exceptions:** urgent release, mismatched identity, unavailable component, unsuitable return, interrupted administration and suspected reaction. Preserve component identifiers and custody; do not model blood as ordinary retail stock.

**Completion:** component and recipient outcome are reconciled by responsible professionals. [WHO clinical transfusion process](https://www.who.int/publications/i/item/WHO-EHT-10.05) supports the interconnected chain; exact compatibility and urgent-release rules remain specialist policy. Exclude from MVP.

## 18 Discharge and follow-up

**Trigger and people:** clinician decides discharge readiness; nurse, pharmacy, diagnostic teams, finance, patient/caregiver and receiving provider may have tasks.

**Reference sequence:** plan destination and care needs → reconcile medication → prepare reviewed instructions → assign pending-result ownership → arrange follow-up/referral and transport → complete applicable administrative tasks → physically discharge → clean/release bed → follow up through agreed channels.

**Exceptions:** discharge postponed, patient leaves early, caregiver unavailable, medicines unavailable, pending test, destination refuses transfer, patient unreachable after discharge. Clinical readiness, finance clearance and physical departure are distinct states; local policy must define interactions.

**Completion:** patient and next care provider have the required information; pending tasks retain owners. [AHRQ RED toolkit](https://www.ahrq.gov/patient-safety/settings/hospital/red/toolkit/index.html). App closure alone cannot establish continuity of care.

## 19 Billing claims and reconciliation

**Trigger and people:** service/dispense creates a charge candidate; billing, cashier, payer authorization and claims teams.

**Reference sequence:** confirm billable event → apply reviewed tariff/coverage rules → generate estimate or invoice → record payments/credits → submit claim if applicable → receive response → post adjustment/denial → reconcile outstanding patient/payer balances.

**Exceptions:** service cancelled, duplicate charge, disputed bill, refund, payment timeout, partial insurer payment, authorization expiry, claim rejection and appeal. Claims must preserve submitted versions and payer references. Do not overwrite a settled invoice to hide a change.

**Completion:** ledger reconciles with payments and approved adjustments. This workflow is a product-model hypothesis informed by hospital billing domains, not verified payer-specific rules. Validate with finance and one actual payer before implementation. [GNU Health billing domain](https://docs.gnuhealth.org/his/features.html).

## 20 Equipment maintenance and facility outage

**Trigger and people:** preventive service due, breakdown or infrastructure failure; biomedical engineering/facilities with department owner.

**Reference sequence:** register asset/service need → assess and mark use status → assign work → document intervention/parts → qualified readiness checks → authorize return to service → notify affected department/scheduler. Utility incidents need contingency activation and communication.

**Exceptions:** no spare part, outsourced service, failed readiness check, unknown location, overdue calibration, loss of power/water/oxygen, multiple dependent devices. Procurement completion does not mean device readiness.

**Completion:** service and approval records support operational status. [WHO equipment inventory and maintenance information systems](https://www.who.int/publications/i/item/9789240111257) is the domain reference; exact maintenance schedules are manufacturer/facility-specific.

## 21 Patient portal and proxy access

**Trigger and people:** patient requests digital access or authorizes a caregiver; identity/support team verifies access according to policy.

**Reference sequence:** verify identity → establish patient account link → grant scoped proxy if applicable → show authorized appointments/released records → handle correction/export requests → expire or revoke grants when appropriate. Separate notification contact from authorization.

**Exceptions:** shared device/phone, minor reaches locally relevant age, guardian changes, disputed proxy authority, sensitive episode, lost account and inaccessible interface. Recovery cannot rely solely on knowledge available to a family member.

**Completion:** access is correct, revocable and usable, with a support path. Patient/caregiver suggestions inform usability themes; legal proxy boundaries need country review. [Patient portal review](https://pmc.ncbi.nlm.nih.gov/articles/PMC8075519/).

## 22 Downtime restoration and interface failure

**Trigger and people:** network, application, power or external interface fails; IT coordinates with named department downtime leads.

**Reference sequence:** detect and declare affected services → communicate downtime process → continue approved manual work → retain unique temporary references → restore and verify systems → reconcile manual transactions and queued external messages → resolve duplicates/conflicts → close incident and review.

**Exceptions:** payment succeeded externally but local response failed, two offline stock issues consume the same remaining quantity, duplicate temporary patients, lost timestamps, partially restored storage and stale cached reports. Never silently assume all queued actions succeeded.

**Completion:** restored operations and reconciled records, supported by a practiced recovery process. [HHS cybersecurity goals](https://hhscyber.hhs.gov/cybersecurity-performance-goals.html) support resilience controls; exact offline reconciliation is proposed engineering and needs testing.

## 23 Supporting and specialty services

The following are discovery templates requiring additional primary workflow validation. They are included so a broad hospital design does not omit them, but none is a clinically validated process specification.

- **Nutrition:** reviewed diet order → meal plan → preparation → patient/ward delivery → intake/exception record. Handle fasting orders, late changes and allergy information under qualified supervision.
- **Laundry:** issue linen → collect by appropriate stream → process → inspect → return/reconcile. Handle damaged stock and isolation-related requirements.
- **Porter/ambulance:** request → accept → prepare → collect → transport → receiving handover → complete. Handle deterioration, destination change and unavailable transport.
- **Roster/credentialing:** verify role eligibility → assign shifts → approve leave/swaps → resolve coverage → review attendance. Handle expired credentials and on-call escalation.
- **Maternity/newborn:** distinct linked identities → admission and specialty documentation → procedure/care tasks → discharge/follow-up. Handle identity uncertainty and locally governed guardian access.
- **Dialysis/oncology/recurring care:** clinician-approved plan → coordinated recurring visits/resources → treatment-specific verification → documentation → next visit. Medication and clinical protocol details require specialty review.
- **Mortuary:** authorized receipt/identity → secure custody/location → required review/documentation → authorized release → custody acknowledgment. Handle disputed identity and legal restrictions.
- **Complaints/incidents:** report → assess urgency → assign → investigate → approved response/corrective action → verify resolution → review recurrence. Protect reporter/patient confidentiality and appeal routes.

## Cross-department design rules

Never combine patient identity, visit, admission and financial account into one object. Never combine order, performed service, report, dispense, administration and payment into one status. Preserve links between them.

Use a common task structure: type, subject/reference, source event, accountable role/user, facility, due policy, state, reason, evidence and escalation. Policies must be versioned so a historical deadline can be explained after configuration changes.

Model cancellation after work begins as a request with downstream resolution. Keep return, reversal, correction and amendment actions explicit. Distinguish physical stock from financial value, and timestamp an event separately from when someone entered it.

Agree the minimum handoff record and the person responsible for exceptions before drawing screens. Validate these workflows by asking staff to demonstrate their last failure case with fictional or properly de-identified examples.
