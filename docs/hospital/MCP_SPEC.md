# Hospital MCP agent control specification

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
