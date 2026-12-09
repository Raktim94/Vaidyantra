# Documentation

Start with the [current release brief](../requirements/PROJECT_REQUIREMENTS.md) and [demo setup](../README.md#run-the-demo). The implementation is outpatient reception for one synthetic facility; the wider hospital platform remains a proposal.

## Implemented reception

- [API contract](RECEPTION_API.md): requests, conflicts, retries, database identity and event history.
- [Reliability decisions](decisions/RECEPTION_RELIABILITY.md): workflow boundaries, code structure and issue progress.
- [Focused security review](decisions/RECEPTION_SECURITY.md): source-visible controls and review limits.
- [Verification record](../VERIFICATION.md): checks that ran and qualification still needed.
- [Screenshot provenance](assets/README.md): actual synthetic browser captures and the decorative banner.

## Product and architecture proposals

- [PRD](PRD.md): wider hospital platform and authority model.
- [Requirements register](hospital/REQUIREMENTS.md) and [workflows](hospital/WORKFLOWS.md): candidate behavior, exceptions and acceptance criteria.
- [Architecture](ARCHITECTURE.md): proposed deployment, identity, recovery and client strategy.
- [Operational AI/OCR](hospital/AI_SPEC.md), [AI research](hospital/AI_RESEARCH.md) and [MCP](hospital/MCP_SPEC.md): optional capabilities with access and approval boundaries.
- [Research library](research/README.md): published sources, candidate problems and facility validation plan.

Published-source findings and design proposals do not establish facility validation, compliance or production readiness. Follow the [roadmap](../ROADMAP.md), [contribution guide](../CONTRIBUTING.md) and [security policy](../SECURITY.md) when developing the next slice.

- [Outpatient queue decision](decisions/OUTPATIENT_QUEUE.md): explicit staff policy, capacity-backed walk-ins and private/public queue boundaries.
