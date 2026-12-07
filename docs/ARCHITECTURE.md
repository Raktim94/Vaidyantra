# Vaidyantra cloud architecture

Architecture proposal · 8 December 2026 · Based on the hospital PRD v1.0 draft, its requirement register and workflow specification, and the updated stack and release order.

**Decision:** Build one transactional backend and ship it first with Docker Compose, then release the Windows client, then iOS and Android from one mobile codebase. AWS is the reference for a managed deployment. Provider, region and hosting mode for each facility remain deployment decisions.

## System and deployment boundaries

```mermaid
flowchart LR
    B[Browser: Next.js and TypeScript] --> E[HTTPS ingress]
    W[Windows client] --> E
    M[Shared iOS and Android client] --> E
    E --> F[Static frontend]
    E --> G[Go API and domain modules]
    G --> P[(PostgreSQL)]
    G --> S[(Private attachment storage)]
    P --> J[Go background worker]
    J --> S
    J --> R[Isolated Rust worker]
    J --> X[Approved external services]
```

- **Web and apps.** Static Next.js/TypeScript frontend with a typed client generated from a versioned OpenAPI contract. The web deployment serves UI assets and Go API under one origin. Workflows fetch protected data at runtime. Tauri is a candidate shell for Windows and shared iOS/Android UI. Validate secure storage, login redirects, scanners, printing and push separately on target devices. Keep camera/notification adapters behind shared interfaces. Windows and mobile connect to the facility HTTPS endpoint and use the same business rules.
- **Go and PostgreSQL.** Go owns authentication integration, authorization, state transitions, audit and transactions. Start with a modular application and explicit domain interfaces for identity, visits, tasks, diagnostics, pharmacy/stock, finance and facility administration. Keep patient identity separate from contacts and proxy grants. Keep appointments, encounters, orders, released results, dispenses, administrations, payments and stock postings distinct. PostgreSQL is authoritative. Use foreign keys, unique constraints and transactional capacity checks, explicit version checks for concurrent edits, and idempotency records for retryable writes. Record business events and audit entries with durable references. Corrections use new versions or compensating entries as appropriate.
- **Jobs and Rust.** Write a durable outbox record in the same transaction as the business change. A separate Go worker leases work, retries with backoff, and flags exhausted or externally ambiguous work for reconciliation. Consumers deduplicate because delivery can repeat. Rust owns isolated systems or performance-sensitive work. A candidate is bounded inspection of untrusted documents, with Go retaining approval and commit authority. Give the Rust task a narrow job interface, short-lived input/output access, time and memory limits, and no direct database access. Benchmark before choosing additional Rust components.
- **Attachments.** Private storage with PostgreSQL metadata, checksums and stable object version references. Upload into quarantine, validate before availability, and authorize each read through Go. Use short-lived download grants only where the access model permits and keep them out of logs. Verify that read access follows report release and proxy rules. Use coordinated cleanup for failed uploads and orphaned objects.

## Infrastructure profiles

### Docker Compose first

A TLS reverse proxy serves the static bundle and routes API traffic to Go. Run the API, Go worker, migration job, PostgreSQL and private attachment storage on internal networks. Enable the Rust worker when its feature is configured. Publish the proxy only. Use pinned images, health and readiness checks, least privilege runtime credentials and file-based secrets. Persist the database and attachment store outside container layers. Run backups to encrypted storage outside the host and keep a written restore procedure. Qualify the same images and configuration on the intended CasaOS host before claiming CasaOS support. Each installation is a single authority for its data. During connectivity loss, clients show pending or unavailable states and the facility follows its downtime procedures.

### Managed cloud reference on AWS

- **Network and compute.** One approved region, two Availability Zones. Route 53 DNS and ACM-managed TLS at an Application Load Balancer, with AWS WAF for public ingress. Split public patient routes from private staff/admin routes using separate listeners or load balancers and distinct ingress rules. Reach staff routes over approved private connectivity. ECS Fargate runs UI/API and worker tasks in private subnets without public IPs. Restrict task-to-task and database access with security groups and control outbound access through endpoints or approved egress. For a pilot, place at least two API tasks across zones and cap scaling based on PostgreSQL connection capacity.
- **Data services.** Private RDS for PostgreSQL with Multi-AZ for the pilot, separate migration and runtime roles, encryption and automated point-in-time recovery. Block public access on the encrypted, versioned S3 attachment bucket and use separate task roles and scoped access. KMS and Secrets Manager handle keys and credentials. Keep development and synthetic staging separate from pilot data and credentials.
- **Identity and authorization.** Use OIDC for identity, with staff MFA and a separate patient access policy. Go owns the permission matrix for facility, department, record, role and verified proxy relationship. Browser sessions use secure HTTP-only cookies and CSRF protection. Installed apps use system-browser authorization with PKCE and OS secure storage. Treat database row policies as an extra layer where appropriate, exercised under the real runtime role. Protect access logs and separate them from operational telemetry. Avoid patient data in telemetry, push payloads, crash reports and CI.
- **Delivery and operations.** Define cloud resources in infrastructure as code. CI builds immutable images and the static frontend, scans dependencies and publishes images to ECR. Use short-lived CI credentials, staged promotion and a one-off migration task. Evolutions of the database schema must let the old and new API coexist during rolling deployment. Image rollback and database recovery have separate runbooks. Track request latency and errors, queue age, database connections and storage, failed access, backup age and restore evidence. Define alert owners and an escalation path. Set budgets and bound log retention, egress and worker scaling. Size from the PRD's synthetic workload before committing to capacity or costs.

## Failure and recovery

- **Contention and retries.** Booking the final slot, reserving eligible stock and recording ledger updates need explicit database invariants. A client timeout leaves the result unknown until it queries durable status or retries with the same idempotency key. External settlement or notifications use provider references and reconciliation. A successful submission, delivery and human acknowledgment are separate states.
- **Database and attachment restore.** Restore PostgreSQL to an isolated instance, recover the object versions referenced by the restored database, verify checksums and record counts, and reconcile outstanding jobs and external effects before reopening writes. For an early pilot, the PRD proposes at most 15 minutes of data loss and four hours to recover. Measure both with a recovery exercise that includes attachments and cutover. Multi-AZ addresses a zone failure. Any cross-region recovery requires an approved destination and explicit residency, cost and recovery decisions.
- **Optional integrations.** MCP uses scoped reads and drafts via Go, with separate human approval for governed actions. OCR and forecasts are optional, reviewable workloads. Core flows continue when they are unavailable. Any FHIR adapter must declare its supported profiles and reuse normal access and audit checks. Emergency drill traffic stays isolated from live channels.

## PRD coverage and decisions for review

- **PRD §§3, 6, 11; WF-001/002/008:** identity separation, role and record access, booking concurrency and versioned report release shape the shared backend.
- **PRD §4; REQ-133–135; WF-038:** Compose/CasaOS, Windows and shared iOS/Android clients use one API. The updated mobile requirement supersedes the draft's later-iOS assumption.
- **PRD §§10–12; REQ-126–132 and 136–140; WF-035–039:** govern OCR/forecast/MCP, operations, fallback, integration and facility configuration.
- **Open before a pilot:** facility and jurisdiction, approved data region and retention, staff/patient identity providers, public/private access model, recovery objectives and support ownership. The [project brief](../requirements/PROJECT_REQUIREMENTS.md) records the first workflow slice. Native shell selection remains open. The architecture does not designate the full PRD as scope for the first release.

## References

- [Next.js static exports](https://nextjs.org/docs/app/guides/static-exports) and [Tauri Next.js integration](https://v2.tauri.app/start/frontend/nextjs/)
- [Tauri platform prerequisites](https://v2.tauri.app/start/prerequisites/) and [mobile plugins](https://v2.tauri.app/develop/plugins/develop-mobile/)
- [Docker Compose in production](https://docs.docker.com/compose/how-tos/production/) and [Compose secrets](https://docs.docker.com/compose/how-tos/use-secrets/)
- [Go SQL transactions](https://go.dev/doc/database/execute-transactions) and [PostgreSQL row policies](https://www.postgresql.org/docs/current/ddl-rowsecurity.html)
- [ECS load balancing](https://docs.aws.amazon.com/AmazonECS/latest/developerguide/service-load-balancing.html) and [Fargate networking](https://docs.aws.amazon.com/AmazonECS/latest/developerguide/fargate-task-networking.html)
- [RDS Multi-AZ](https://docs.aws.amazon.com/AmazonRDS/latest/UserGuide/Concepts.MultiAZSingleStandby.html), [point-in-time restore](https://docs.aws.amazon.com/AmazonRDS/latest/UserGuide/USER_PIT.html) and [S3 versioning](https://docs.aws.amazon.com/AmazonS3/latest/userguide/Versioning.html)
