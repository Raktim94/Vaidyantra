# Evidence for useful hospital AI and platform choices

Research date 7 December 2026. This supplements the [hospital source register](../research/SOURCES.md). It identifies precedents and implementation constraints; it does not validate our models or prove competitors lack these features.

## Forecasts that support an actual decision

**Demand:** a UK government announcement dated 28 December 2025 describes an A&E forecasting tool used by 50 NHS organizations for planning. It references temporal, weather and admissions-related inputs. This establishes a deployed planning precedent; it is a government report and does not provide a controlled estimate of outcome improvement. Product implication: forecasts should support a named staffing/capacity decision with a useful planning horizon. [Government announcement](https://www.gov.uk/government/news/faster-treatments-and-support-for-health-workers-as-ai-tackles-ae-bottlenecks).

**Beds:** NHS England's Kettering case study describes combining forecasts with bed-management modeling and emphasizes data-quality and patient-needs complexity. Product implication: forecast pressure separately from actual usable capacity and retain constraints. This case study is not evidence that our future system improves bed allocation. [NHS bed-allocation case study](https://nhsengland.github.io/datascience/our_work/bed-allocation/).

**Medicine:** the previously inspected Farmastock study provides a specific five-hospital precedent for visibility and authorized sharing of high-cost/near-expiry medicines. It supports expiry/availability work, not a claim that ML is required. A newly discovered pharmaceutical-forecasting scoping review was available through an indexed summary; direct extraction failed, so no precise performance or superiority claim is based on it. Product implication: start with clean movement/lead-time data and policy baselines, then evaluate whether forecasting adds value. [Farmastock study](https://pmc.ncbi.nlm.nih.gov/articles/PMC9437392/), [forecasting review lead](https://www.sciencedirect.com/science/article/pii/S2211883726001711).

## OCR and operational assistance

PaddleOCR's upstream repository describes text recognition and structured document parsing. It is a candidate for self-hosted extraction; its public benchmark claims cannot establish accuracy on local supplier invoices, medicine labels or handwriting. Product implication: preserve source regions, evaluate local documents and require review. [PaddleOCR repository](https://github.com/PaddlePaddle/PaddleOCR).

WHO's guidance on large multimodal models highlights governance and risks in health uses. Product implication: keep professional approval, source provenance and evaluation, especially where generated text could influence clinical action. The guidance is not a certification checklist for our product. [WHO guidance](https://www.who.int/publications/i/item/9789240084759).

The promising product gap is a hypothesis: staff may benefit when an identified risk becomes a traceable, reviewable next action rather than another dashboard alert. Test whether reviewed OCR reduces entry time, whether stock suggestions are acted on, and whether forecasts change a feasible planning decision. Existing hospital systems already provide many analytics and workflow functions; no first-of-its-kind claim is justified.

## Identification and response coordination

WHO's identification guidance recommends two identifiers and explains that wristbands/barcodes still depend on proper care processes. Room number is unsuitable as an identifier. Product implication: band scanning retrieves a candidate identity and supports staff verification; it is not permission or proof the correct patient is physically present. [WHO identification guidance](https://www.who.int/docs/default-source/patient-safety/patient-safety-solutions/ps-solution2-patient-identification.pdf).

A GS1 member-organization page describes identification of patients/staff with standardized identifiers and barcode media. Product implication: assess GS1 requirements for actual deployment, but do not claim conformance simply because a barcode prints. [GS1 patient/staff identification](https://www.gs1bg.org/en/sectors/healthcare/identification-of-patients-and-staff/).

WHO's hospital emergency-response checklist is an all-hazards planning tool, including resource surge and infrastructure disruptions. Product implication: emergency software must support defined command, communication, logistics and recovery. It cannot replace trained responders or qualified clinical/outbreak decisions. [WHO checklist](https://www.who.int/publications/i/item/hospital-emergency-response-checklist).

## MCP and application delivery

The current MCP documentation inspected through latest-version links redirects to 2026-07-28 material and discusses authorization, delegation and security risks. Product implication: pin a protocol revision and compatible SDK at implementation, validate scopes/audience and do not assume older client-registration behavior. No live MCP endpoint was built/tested. [Authorization](https://modelcontextprotocol.io/specification/latest/basic/authorization), [security](https://modelcontextprotocol.io/specification/latest/basic/security_best_practices).

The upstream CasaOS-AppStore documentation now includes ZimaOS/new-store material alongside Compose/x-casaos definitions. Product implication: Docker Compose portability does not establish compatibility with the participant's installed CasaOS release; test that exact host/version and document the manifest used. [Upstream Compose metadata](https://github.com/IceWhaleTech/CasaOS-AppStore/blob/main/docs/specs/compose-and-x-casaos.md).

Tauri documents Windows installers and the requirement to build MSI on Windows; WebView2 installation must be considered. Product implication: a Linux build does not validate the Windows package. Use a Windows runner/device for the target release. [Tauri Windows packaging](https://v2.tauri.app/distribute/windows-installer/).

Expo's camera documentation describes camera/barcode capabilities and document scanning. Product implication: React Native/Expo is a reasonable mobile candidate, but exact barcode types, permissions, printer/device protocols and background behavior need physical-device testing. No hardware support is promised from documentation alone. [Expo camera](https://docs.expo.dev/versions/latest/sdk/camera/).

## Research confidence and follow-up

Official pages above were opened during this task except the forecasting review, whose indexed summary was available and direct open failed. No models, OCR engines, packages or hardware integrations were benchmarked. No paid services, external patient datasets or hospital integrations were used.

Before implementation: check current releases and licenses, choose representative documents/historical data and baseline decisions, specify professional reviewers and define rejection criteria. Before a clinical pilot: select a jurisdiction and confirm current legal and clinical obligations with responsible owners. Performance and usability must be measured in the intended setting.
