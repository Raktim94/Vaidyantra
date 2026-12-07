# Hospital AI and OCR requirements

Version 1.0 draft, 7 December 2026. These are operational decision-support requirements. Clinical decisions and authoritative record changes stay with qualified staff. Sources and evidence limits are in [AI research](AI_RESEARCH.md). Requirement IDs and delivery phases are in [the register](REQUIREMENTS.md).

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
