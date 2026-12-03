# GoMarket Web App — Prioritized Work Breakdown Structure

## Project outcome

Build a production-minded, mobile-accessible inventory management web application. Staff use a responsive web interface; a Go REST API enforces all business rules; PostgreSQL stores normalized operational data, inventory provenance, and audit history.

## Initial technology direction

- **Web:** Next.js App Router, React, TypeScript.
- **API:** Go, Chi, JSON REST API.
- **Database:** PostgreSQL, versioned SQL migrations, pgx/sqlc (introduce sqlc when query shapes settle).
- **API contract:** OpenAPI, maintained alongside the API.
- **Local environment:** Docker Compose for app dependencies.
- **Scope:** One organization with multiple warehouses. Make organization boundaries explicit in the model if multi-organization support is intended, but defer SaaS features.
- **Inventory:** Lot-level provenance for received stock, with an append-only movement history.
- **Interfaces:** Responsive web app first. A remote CLI is a later optional client of the same API. No ordinary direct-to-database CLI mode.

## Priority and dependency guide

P0 = required for a trustworthy first release. P1 = useful after the core workflow works. P2 = optional extension. A later item must not be considered complete until its dependencies are met.

## WBS

### 0. Product definition and acceptance criteria — P0

**0.1 Define the first-release users and workflows**
- Admin creates users, assigns roles, and grants warehouse scope.
- Manager creates and maintains products and categories within permitted scope.
- Manager receives stock into a warehouse, adjusts stock with a reason, and traces lots.
- Staff can find products and inspect current stock and movement history.

**0.2 Define operating rules**
- Single organization, multiple warehouses.
- Stock is never edited as a bare number; every change is a movement with an actor and reason.
- Decide which products require lot tracking and whether expiry dates are optional.
- Define product/category archival and the policy for records referenced by history.
- Define price currency policy, SKU uniqueness scope, and who can view costs/prices.

**0.3 Create acceptance criteria and glossary**
- Define expected outcomes for authorization, inventory concurrency, retries, archival, and mobile layouts.
- Keep a short glossary for terms such as lot, movement, balance, scope, idempotency, and audit event.

**Deliverable:** Approved scope, workflow diagrams, glossary, and acceptance checklist.

**Learning focus:** requirements engineering, domain modeling, functional vs. non-functional requirements, invariants, and acceptance criteria.

### 1. Repository and developer foundation — P0

**1.1 Establish a clear monorepo layout**
- Separate Go API, web frontend, database migrations, API contract, and docs.
- Keep secrets out of source control; add a safe example configuration.

**1.2 Create reproducible local dependencies**
- Start PostgreSQL with Docker Compose and persistent local development storage.
- Add repeatable commands for starting dependencies and running each app.

**1.3 Establish code quality conventions**
- Go formatting, linting, TypeScript strict checking, frontend linting, and CI entry points.
- Add request IDs and structured logs early so failures can be followed across requests.

**Deliverable:** A new developer can clone the repository, start dependencies, and run the empty applications using documented commands.

**Learning focus:** repository structure, reproducible development environments, configuration, environment variables, and CI basics.

### 2. Domain model, normalized database, and migrations — P0

**2.1 Draw and review the ER model before writing application features**
- Core concepts: organizations, users, roles, permissions, warehouses, manager warehouse scopes, categories, products, suppliers, purchase orders/receipts, inventory lots, inventory movements, sessions, and audit events.
- Identify each entity's key, foreign keys, candidate keys, lifecycle, and ownership boundary.

**2.2 Define normalization rules**
- Avoid repeating category, warehouse, supplier, or user details in product and movement rows.
- Store each fact in one authoritative place; reference it by key elsewhere.
- Use a ledger as the historical source for inventory. If a current balance projection is stored for fast reads, define it as derived data and provide reconciliation.

**2.3 Create ordered, reversible or forward-repairable migrations**
- Use constraints for required fields, valid quantities, allowed lifecycle values, and uniqueness.
- Add indexes for measured/query-supported lookups, including foreign keys and common list filters.
- Seed only reference data required for local development; production bootstrap must be controlled.

**Deliverable:** ER diagram, data dictionary, initial migration set, and an empty database that can be created from migrations.

**Learning focus:** relational modeling, 1NF/2NF/3NF, functional dependencies, keys, referential integrity, constraints, indexes, and schema evolution.

### 3. Go API foundation — P0

**3.1 Build server lifecycle**
- Configuration loading and validation.
- Chi router, JSON content handling, request IDs, structured request logging.
- Readiness/liveness endpoints, request size limits, request timeouts, graceful shutdown.

**3.2 Standardize API behavior**
- Version all routes under `/api/v1`.
- Define stable error shape and status-code conventions.
- Define pagination and allowlisted sorting/filtering conventions.
- Write the initial OpenAPI contract.

**3.3 Connect database safely**
- Configure pgx pool bounds and timeouts.
- Implement migration command/workflow separate from normal request startup.
- Use parameterized queries; use transactions for multi-step mutations.

**Deliverable:** Running API connected to PostgreSQL, documented health behavior, and a first contract endpoint.

**Learning focus:** HTTP lifecycle, REST, middleware, dependency boundaries, connection pools, transactions, and API contracts.

### 4. Authentication and authorization foundation — P0

**4.1 Implement identity and sessions**
- Registration creates only a normal-user account.
- Passwords are stored only as slow password hashes.
- Browser session uses secure, HTTP-only cookies with CSRF protection when cookie authentication is used.
- Session refresh material is stored hashed server-side, rotated on refresh, revocable on logout, and invalidated when account/password status requires it.

**4.2 Implement permission checks**
- Seed roles and permissions as data; centralize permission evaluation.
- Enforce account status, permission, organization, and warehouse scope on the server for every protected operation.
- Never trust role, user ID, or scope values supplied in request bodies or flags.

**4.3 Define security response behavior**
- Consistent 401/403 behavior, with a documented 403 vs. 404 policy for inaccessible resources.
- Rate limit login and other abuse-prone routes; avoid leaking whether an email exists where inappropriate.

**Deliverable:** Authenticated web/API request with verified role and scope checks, plus authorization test cases.

**Learning focus:** authentication vs. authorization, RBAC, least privilege, session lifecycle, CSRF, password hashing, and threat modeling.

### 5. Catalog vertical slice — P0

**5.1 Category lifecycle**
- Create, list, update, archive; prevent unsafe deletion when products/history reference a category.

**5.2 Product lifecycle**
- Create, get, list, update, archive products.
- Validate SKU uniqueness, required names, valid price/currency, category state, and permitted warehouse/organization scope.
- Support bounded pagination, text search, filters, and allowlisted sorting.

**5.3 Complete one slice through all layers**
- Migration/query → repository → service validation/authorization → handler → OpenAPI → responsive screen → tests.

**Deliverable:** Admin/manager can securely manage products and categories; normal users can browse permitted active products.

**Learning focus:** vertical-slice architecture, CRUD lifecycle design, validation layers, uniqueness races, pagination, and API/UI state handling.

### 6. Inventory, provenance, and audit — P0 (core differentiator)

**6.1 Supplier and receiving flow**
- Maintain supplier records.
- Record receiving documents and lines; create inventory lots with supplier lot reference, received date, optional expiry, and warehouse.

**6.2 Movement ledger**
- Record receipt, adjustment, transfer, and depletion movements with product, warehouse, lot, quantity delta, reason, actor, timestamp, and operation reference.
- Reject zero/invalid quantities and unauthorized warehouse operations.

**6.3 Concurrency and retries**
- Prevent negative stock atomically under concurrent requests.
- Require idempotency keys for adjustment/receipt operations so retries do not duplicate stock.
- Update movement, current balance projection (if used), audit event, and idempotency record in one transaction.
- Provide a reconciliation query/job to compare balances against movement totals.

**6.4 Provenance queries**
- Trace supplier receipt → lot → movements → current warehouse balance.
- Trace a product/lot forward to transfers and depletion events.
- Preserve lot and movement history when a product or supplier is archived.

**6.5 Audit trail**
- Append-only audit events for inventory, product lifecycle, role/scope changes, account status changes, and authentication/security events.
- Include actor, action, entity reference, timestamp, request/correlation ID, and carefully selected change details.
- Never store passwords, tokens, or unnecessary personal data in audit payloads.

**Deliverable:** End-to-end stock receiving and adjustment with lot traceability, concurrency safety, and audit history.

**Learning focus:** ledger patterns, provenance/data lineage, ACID transactions, row locking or atomic updates, idempotency, append-only logs, and consistency reconciliation.

### 7. Responsive web application — P0

**7.1 Establish accessible responsive shell**
- Semantic navigation, keyboard operation, visible focus, labels, contrast, scalable text, and sensible touch targets.
- Support narrow mobile screens, tablet layouts, and desktop admin workflows.

**7.2 Build screens in workflow order**
- Login/session expiry.
- Product search/list and product detail.
- Category management.
- Warehouse inventory and lot/movement history.
- Receiving and stock adjustment forms with confirmation and reason.
- Admin users, roles, and warehouse scopes.
- Audit search.

**7.3 Handle UI states deliberately**
- Loading, empty, validation failure, unauthorized, not found, stale data, network failure, and retry states.
- Do not rely on hidden UI controls for security; API remains authoritative.

**Deliverable:** Staff can complete the core workflows from a phone and desktop browser.

**Learning focus:** responsive design, accessibility, forms, client/server state, optimistic vs. confirmed updates, and usability testing.

### 8. Operational quality and hardening — P0

**8.1 Testing**
- Unit tests for domain rules and permission logic.
- PostgreSQL integration tests for migrations, constraints, queries, transactions, and rollback.
- API contract tests and browser workflow tests for critical flows.
- Security tests for cross-role/scope access, privilege escalation, session rotation, and replay.
- Concurrency tests for inventory adjustments and idempotency.

**8.2 Observability and recovery**
- Structured logs, request IDs, health/readiness checks, metrics for latency/errors/pool use/stock conflicts.
- Document backup and restore; rehearse restore on a clean environment.
- Safe behavior for database outage, timeout, duplicate retry, and partial client disconnect.

**8.3 Performance evidence**
- Establish a baseline before setting targets.
- Inspect query plans and add indexes based on query patterns and measurements.
- Load-test realistic list/search/stock workflows, not just synthetic health checks.

**Deliverable:** CI quality gates, documented operational procedures, a tested restore, and measured performance baseline.

**Learning focus:** test pyramid, integration fidelity, failure injection, observability, query plans, and capacity measurement.

### 9. Deployment and release — P0

- Build reproducible frontend/API container images.
- Configure separate development, staging, and production settings and secrets.
- Run migrations as a controlled release step with compatibility review.
- Configure TLS, trusted proxy behavior, CORS/CSRF policy, backups, and health checks.
- Document deployment, rollback/forward repair, and incident troubleshooting.

**Deliverable:** A deployable release with a repeatable upgrade and restore procedure.

**Learning focus:** release engineering, deployment configuration, migrations in production, secret management, and rollback strategy.

**WBS 8 progress (2026-12-04):** The API exposes pgx connection-pool gauges/wait counters and separate stock/idempotency conflict counters; Prometheus has seven checked starter rules; a local eight-worker authenticated mixed API run completed 160 receipt/adjustment workflows with reads and verified balances (report in `docs/api-load-baseline.md`). Hosted backup/WAL recovery, Alertmanager notification destination, provider-scale load, and threshold calibration remain outstanding.

**Repository progress (2026-12-04):** Production API/web images built successfully. A disposable PostgreSQL 16 container accepted the built migration/bootstrap commands; API and web reported healthy; Caddy served the web app and proxied readiness over local HTTPS (200); the private metrics endpoint was scraped successfully. The app is now hosted on a dedicated Supabase Free database and two Vercel projects connected to GitHub `main`: `gomarket-learning-api` (Go, `api/`, Mumbai region) and `gomarket-learning-web` (Next.js, `web/`). Both production builds are Ready; web verification returned HTTP 200 and API `/health/live` plus database-backed `/health/ready` returned healthy. The default Vercel domains remain protected by Vercel Authentication, so anonymous mobile access is not yet enabled. WBS 9 is **in progress**: no custom domain/public access decision, hosted backup/WAL recovery, alert notification destination, or provider-scale release exercise yet. See [`docs/release-runbook.md`](release-runbook.md) and [`docs/supabase-postgres-setup.md`](supabase-postgres-setup.md).

**Supabase hosted learning path (2026-12-04):** A dedicated Mumbai Free project is live. The checked-in migration set is applied through version 5, metadata is in the private `gomarket_meta` schema, the API connects with the restricted `gomarket_app` login through the session pooler, and the Data API roles cannot read app tables. A minimal `GoMarket Learning` organization and `MAIN` warehouse are seeded; a bootstrap admin was created. Local secret material remains ignored. See [`docs/supabase-postgres-setup.md`](supabase-postgres-setup.md) for verified project details and limits.

### 10. Optional extensions — P1/P2

- P1: remote Cobra CLI using the same API and OpenAPI contract.
- P1: purchase-order approval workflow and low-stock alerts.
- P1: CSV import/export with validation and dry-run mode.
- P2: progressive web app install/offline read-only catalog (offline stock mutations require a carefully designed sync/conflict model).
- P2: multi-organization SaaS, advanced analytics, barcode scanning, serial tracking, event streaming, or microservices—only after a real requirement exists.

## Definition of first release

The first release is complete when a manager can sign in on mobile, receive stock into a warehouse lot, view product and warehouse balances, make a reasoned adjustment safely, trace the lot’s history, and see who performed each operation. Admin scope management, migration-based setup, authorization tests, concurrency tests, and a documented restore process are also required.

## Progress reporting protocol

At the end of each completed WBS item, provide a concise learning report with:

1. **Built:** user-visible and technical changes.
2. **How it works:** request/data flow and key implementation choices.
3. **Theory:** concepts and terms implemented in that step.
4. **Verification:** checks run and their results; do not claim checks that were not run.
5. **Next:** next WBS item and why it depends on completed work.

Update `PROJECT_MEMORY.md` after every completed WBS item. Keep it factual and concise so future work can resume without re-reading the entire conversation.
