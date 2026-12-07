# Hospital application workflow specification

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

**Completion/data:** original, page/region, extracted value/proposal, engine version, reviewer and resulting record reference. Retry does not create duplicate documents/business records. REQ-126; evaluation and data processing are in [AI specification](AI_SPEC.md).

## WF-036 Forecast review and operational action

**Trigger/roles:** scheduled run or manager scenario; data steward, model owner, operations/bed manager and pharmacist/procurement reviewer.

**Sequence:** snapshot authorized as-of data → verify readiness/freshness → select approved baseline/model → produce horizon-specific demand/capacity/medicine outputs → publish with intervals and caveats → responsible staff reviews feasible action → create approved staffing/resource/reorder proposal → execute through ordinary workflow → compare later observed outcomes.

**Exceptions:** no history, stockout-censored demand, missing staffing/cleaning data, drift, infrastructure/model outage and invalid external input. Use labelled fallback or suppress unsupported output. Predicted discharge cannot vacate a bed; medicine advice cannot change prescriptions or autonomously purchase.

**Completion/data:** dataset/model/run/scenario, interval, validation mode, recommendation, human decision and eventual outcomes. Operational truth never changes because a forecast changes. REQ-127 through REQ-129 and REQ-139.

## WF-037 AI agent delegated action

**Trigger/roles:** authorized user delegates task to registered agent; server enforces permissions, eligible human approves governed action.

**Sequence:** authenticate scoped grant → call allowlisted query → inspect structured result/source/freshness → prepare proposal → server validates and records exact payload/version/effects → eligible human reviews in trusted UI → server binds approval/expiry → revalidate state and permissions → execute once → return durable references and audit.

**Exceptions:** revoked grant, wrong audience/facility, prompt injection, changed quantity/price, stale approval, inaccessible patient, duplicate execution and external unknown status. The agent cannot self-assert approval or modify policy. Compensation is a normal business action, not log deletion.

**Completion/data:** grant, requester/client/sponsor, tool calls, policy decision, proposal, approval and execution/reconciliation state. R1 scope is reads/proposals and selected booking/task execution; no arbitrary shell/SQL or clinical/emergency authority. REQ-130 through REQ-132; [MCP contract](MCP_SPEC.md).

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

For each workflow test its ordinary completion, an interrupted/retried write, unauthorized actor, stale state, correction/reversal and an unavailable receiving party. Use the [validation plan](../research/VALIDATION.md) and requirement-specific acceptance checks. No workflow here is implemented or clinically validated by the existence of this document.
