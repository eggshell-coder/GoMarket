# GoMarket Project Memory

Last updated: 2026-12-04

## Current audited status — 2026-12-04

- WBS 0–7: implemented. WBS 8: substantial hardening is implemented, including PG17/18 migration and transaction checks, authorization/concurrency regressions, mobile browser workflows, local restore exercise, SQL and authenticated HTTP baselines, pgx pool and stock-conflict metrics, and Prometheus alert-rule evaluation. It is **not complete**: production Alertmanager notification delivery, provider-backed scheduled backup/WAL restore, and production-like/provider load calibration remain.
- WBS 9: free-tier hosted learning deployment is configured and both Vercel projects build successfully. The Go API and Next.js web project are connected to the same GitHub repository with separate project roots; API uses Mumbai function region and production secrets stay in Vercel. At the user's request, Vercel Authentication was disabled for both projects so the default `vercel.app` URLs are publicly reachable. This is a learning deployment, not a production release: hosted backup/WAL recovery, alert delivery, and provider-scale exercise remain.
- Supabase: created dedicated Free project `gomarket-learning` in Mumbai (`rvhzzfyrgrvqsybvbvdo`). Applied migrations through version 5 (`dirty=false`, 17 application tables), separate migrator/runtime/app roles and grants, and the hosted learning organization plus `MAIN` warehouse seed. The Go API connects directly as `gomarket_app` through the Mumbai session pooler; Supabase Auth and Data API are not used. A bootstrap admin exists for org 1; its generated password is stored only in ignored `.dev-secrets/supabase.json`.
- GitHub/Vercel: `main` is pushed to `eggshell-coder/GoMarket`; Vercel projects `gomarket-learning-api` and `gomarket-learning-web` link to that repository with `api` and `web` roots. Production builds are Ready; `/health/live` and database-backed `/health/ready` returned `{"status":"ok"}` and `{"status":"ready"}` through the protected API. `.vercelignore` excludes local secrets and generated artifacts from CLI uploads.
- Supabase SQL verification: on a fresh disposable PostgreSQL 16 instance, created `gomarket_migrator`, `gomarket_runtime`, `gomarket_app`, and an isolated `gomarket_meta` migration schema; applied migrations via `x-migrations-table` configuration (version 5, `dirty=false`, 17 app tables); applied runtime/default grants; reran migrations idempotently. Verified future table/identity-sequence privileges, app-role DDL denial, and no `anon` usage of app or migration metadata schemas. This validates PostgreSQL mechanics only, not an actual Supabase project.
- WBS 10: optional P1/P2 scope, intentionally deferred; it is not a prerequisite for first release.
- Current production concern: the API's limiter is process-local, so configure shared/ingress rate limiting before scaling replicas. The single-proxy Compose shape trusts only Caddy's fixed internal IP for client address forwarding.
- Latest verification: all earlier local WBS 8 checks remain as recorded below. Hosted verification on 2026-12-04: Vercel API and web production builds Ready; web deployment verify returned HTTP 200 and title `GoMarket — Inventory Operations`; API `/health/live` returned `{"status":"ok"}` and database-backed `/health/ready` returned `{"status":"ready"}`. After public access was enabled, anonymous HTTP requests to the web app and API health routes also succeeded. Fixed Windows drive-path normalization in the migration file URL builder; native `go test ./...` and Linux-container `go test -race ./...` pass. Fixed the web CI typecheck failure by typing root layout children as `ReactNode`; `npm run lint`, `npx tsc --noEmit`, and `npm run build` pass. Native Windows race mode is unavailable here because CGO is disabled and no GCC compiler is installed.

## Purpose

Persistent handoff note for the GoMarket learning project. Update this file after each completed WBS item. The detailed prioritized plan is in [`docs/GO_MARKET_WBS.md`](docs/GO_MARKET_WBS.md).

## User goals

- Learn deeply by building a substantial project, not a toy CRUD demo.
- Build a web app that works well on mobile browsers.
- Learn the technical implementation and the theory behind each completed step.
- Receive a concise progress/learning report after each step.
- Keep a running memory file so work can continue across sessions.
- Prioritize the work step by step using a WBS.

## Current project direction

- Project: GoMarket, a multi-warehouse inventory control web application.
- Backend: Go REST API, modular monolith.
- Frontend: Next.js App Router, React, TypeScript.
- Database: PostgreSQL with migration-managed schema and normalized core entities.
- Inventory: Lot-level provenance plus inventory movement history.
- Audit: Append-only events for security and business changes.
- Primary client: responsive web app. A remote API-based CLI is optional later.
- Do not build ordinary direct-to-database CLI access.

## Status

- Planning document created: `docs/GO_MARKET_WBS.md`.
- This memory file created.
- Initial product requirements and workflow baseline created: `docs/requirements-and-glossary.md`.
- WBS 0 (product definition) is complete as an initial baseline; several deployment and policy questions remain explicitly open in the requirements file.
- WBS 1 (repository/developer foundation) is complete: Git initialized; Next.js frontend scaffolded; Go module directory, Compose PostgreSQL, local environment example, docs, and editor/ignore settings created.
- Go 1.27.4 was installed successfully. Its binary is `C:\Program Files\Go\bin\go.exe`; the current shell environment does not resolve `go` by name yet, so use the absolute binary or refresh PATH.
- Frontend dependencies are installed. `npm run lint` and `npm run build` passed; npm reported zero vulnerabilities. `docker compose config -q` passed. No automated tests were added or run.
- WBS 2 (data model and initial migration) is complete: see `docs/data-model.md` and `db/migrations/000001_initial_schema.up.sql` / `.down.sql`.
- Migration smoke check passed in temporary PGlite: created 17 tables and seeded 3 roles/16 permissions; receipt updated balance; negative stock and ledger update were rejected. This is PostgreSQL-compatible WASM validation, not a real PostgreSQL server run.
- Docker CLI is installed but its engine is not running/available; actual migration execution against PostgreSQL remains pending.
- WBS 3 (Go API foundation) is complete: server lifecycle, request IDs, structured request logs, panic recovery, bounded HTTP timeouts, PostgreSQL pool setup, health/readiness routes, graceful shutdown, and initial OpenAPI contract are in `api/`.
- Go `fmt`, `build`, and `vet` passed. HTTP smoke check returned `/health/live` 200 and `/health/ready` 503 while PostgreSQL was unavailable, as expected. The local DB-backed ready path has not yet been verified against a real server.
- WBS 4 authentication/session/permission foundation has been implemented in Go; source and learning notes are in `api/internal/auth/`, `api/internal/httpapi/`, and `api/README.md`.
- Verification: Go format/build/vet passed. Runtime route smoke check verified registration path wiring, a foreign Origin is rejected with 403, and registration fails safely with 503 when PostgreSQL is unavailable. A successful database-backed login/refresh flow remains unverified because no local PostgreSQL server is running.
- WBS 5 catalog vertical slice is implemented: organization-scoped product/category APIs, search/paging, integrity rules, audit-on-write, responsive sign-in/catalog UI, bootstrap-admin command, and tracked migration runner.
- Added `000002_catalog_search_indexes`; contract and learning notes are in `api/openapi.yaml` and `docs/catalog-vertical-slice.md`.
- Verification: Go format/build/vet, Next.js lint/build, OpenAPI parse, and PGlite migration/query smoke checks passed. Docker engine is unavailable, so the real PostgreSQL HTTP workflow remains unverified. No automated test suite was added or run.
- WBS 6 inventory backend slice is implemented: supplier list/create, warehouse-scoped receipt and adjustment, lot balance and movement history, audit-event history, retry-safe idempotency, request fingerprints, atomic audit/ledger/projection writes, and database-enforced non-negative stock.
- Added `000003_supplier_permission`, a scope-filtered `GET /api/v1/warehouses`, inventory API contract, learning notes, and a read-only ledger/projection reconciliation query in `api/openapi.yaml`, `docs/inventory-workflows.md`, and `docs/inventory-reconciliation.sql`.
- Current policy: stocked products use lots; expiry and receipt reference are optional; managers require explicit warehouse scope; administrators have organization-wide warehouse scope. Transfers and depletion remain deferred pending explicit operation semantics.
- Verification: WBS 6 Go formatting, build, and vet passed; OpenAPI YAML parsed as 3.1 with 19 paths. Docker engine is unavailable, so PostgreSQL migration, transaction, concurrency, and HTTP workflow checks remain pending. No automated tests were added or run.
- WBS 7 inventory UI slice is implemented: mobile-friendly warehouse selector, lot balances, supplier-aware receipt form, reasoned adjustment form, movement history, and administrator audit trail with cursor paging.
- Inventory form retries preserve the same idempotency key for an unchanged payload. Search, permission, empty, missing-scope, loading, success, stale-request, and refresh-error states are handled in the client; authorization remains server-side.
- WBS 7 administrator and audit UI/API slice is implemented: paginated account search/status filtering, account creation, system role assignment, manager warehouse grants, access edits, account activation/deactivation, and audit filters for action/entity/actor.
- Role and warehouse-grant replacement is atomic and audited with before/after values. Admin changes are protected against concurrent removal of the final active administrator; self-lockout is rejected. Account status changes revoke refresh sessions, and reactivation does not revive old sessions.
- Added migration `000004_admin_audit_indexes` for organization-scoped email-prefix and audit-filter access paths. Account search is normalized and uses an escaped prefix pattern. Audit filters retain descending event-ID cursor pagination.
- Learning concepts: RBAC (role-based access control), least privilege, resource-level warehouse scope, transactional atomicity, advisory transaction locks, session revocation, append-only audit evidence, normalized role/scope relations, B-tree prefix indexes, and keyset pagination.
- Verification: Go format/build/vet passed; frontend ESLint and production build passed; OpenAPI YAML parsed as 3.1 with 26 paths; migration files and transaction wrappers were inspected. Docker engine is unavailable, so the new migration and database-backed account/audit workflows have not been executed on PostgreSQL. No automated tests were added or run.
- WBS 8 quality hardening has started. A local PostgreSQL 18.6 server is running in WSL on port 5433. Migrations 000001–000004 applied through `api/cmd/migrate`; migration version is 4 with `dirty=false`, and 17 `gomarket` tables exist. The server is PostgreSQL 18.6 rather than the PostgreSQL 17 declared by Docker Compose; repeat the integration checks on 17 when Docker is available.
- The local database has disposable workflow fixtures: `admin@gomarket.local`, `manager@gomarket.local`, `staff@gomarket.local`, two warehouses, a category, product, supplier, one receipt/lot, one movement, and audit events. The initial test administrator password is `GoMarket-Admin-Local-2026!`; local test credentials must never be reused outside this database.
- Real-server checks passed for bootstrap, app readiness under a separate runtime role, admin/manager login, admin account/role listing and creation, case-normalized email prefix search, category/product/supplier writes, role and warehouse scope replacement, manager and standard-user 403/404 authorization, receipt plus exact idempotent replay and mismatched-key 409, movement/balance/audit filtering, disable/reactivate session revocation, and transaction rollback when audit insertion was denied. The failed adjustment left no operation header, movement, audit event, or balance change.
- Live execution exposed and fixed Windows migration file-URL parsing, integer-to-text pgx binding in advisory locks, and untyped pgx parameters inside `jsonb_build_object`. Added regression unit tests for migration URL construction, admin input guardrails, and audit-filter bounds.
- Verification: `go test ./...`, Go format/build/vet, frontend ESLint/production build, OpenAPI YAML parsing (3.1, 26 paths), and `git diff --check` passed. The browser was opened at a 400-pixel responsive viewport, but a pre-existing DevTools XHR breakpoint paused app fetches and Chrome displayed its password-save prompt; the complete UI workflow was therefore not treated as visually verified. API workflow checks did complete.
- Verification: frontend ESLint and production build passed; Go format/build/vet passed; OpenAPI YAML parsed as 3.1 with 20 paths. No browser visual review or live PostgreSQL workflow was performed; Docker engine is unavailable. No automated test suite was added or run.
- Next planned work: expand WBS 8 with repeatable PostgreSQL integration and concurrency tests, rerun against PostgreSQL 17, complete browser-level mobile workflows, and document backup/restore and operational failure procedures.

## Decisions still open

- BDT is the v1 price-entry currency; confirm with the business owner before production use.
- All stocked products currently require lot tracking; expiry and receipt external reference are optional.
- Transfers and depletion are deferred; implement them as explicit transaction types when the workflow requires them.
- Decide same-origin reverse proxy vs. separate frontend/API origins before deployment; auth currently requires one exact `APP_ORIGIN`.
- Catalog visibility is organization-wide for users with catalog permissions; inventory reads and writes are warehouse-scoped.

## Learning/reporting convention

For each finished WBS item, report: what was built, how data/request flow works, theory and terminology, verification actually performed, and the next dependent item. Update this memory with completed work, key decisions, verification results, and the next item. Keep it short and factual.

## Progress log

### 2026-12-01 — Planning baseline

- Produced a prioritized WBS covering requirements, foundation, normalized data design, API, authentication/authorization, catalog, inventory/provenance/audit, responsive frontend, quality, deployment, and optional extensions.
- No implementation or verification was performed.

### 2026-12-01 — WBS 0: Product definition baseline

- Defined the v1 actors and workflows, initial stock/catalog/security rules, included/deferred scope, acceptance criteria, and glossary in `docs/requirements-and-glossary.md`.
- Chosen initial shape: one organization with multiple warehouses; responsive web app; Go API; PostgreSQL; lot-level stock provenance; remote API as the later CLI mode.
- Verification: reviewed the requirements for coverage against the WBS and the user's stated learning goals. No executable app or automated tests exist yet.
- Environment finding: `go` command is unavailable; Node.js 24.14.1, npm 11.11.0, and Docker 29.7.2 are available.
- Next: WBS 1 repository/developer foundation, then database/API setup. Resolve Go toolchain availability before API execution.

### 2026-12-01 — WBS 1: Repository and developer foundation

- Initialized Git and scaffolded the Next.js App Router/React/TypeScript frontend in `web/`.
- Added local PostgreSQL Compose service, `.env.example`, root `.gitignore`, `.editorconfig`, root README, and API module metadata.
- Installed Go 1.27.4; Go is at `C:\Program Files\Go\bin`. The existing shell process needs PATH refresh; absolute binary invocation works.
- Verification: Next.js production build passed; ESLint passed; `docker compose config -q` passed; Go version and module path checked using the absolute binary. npm reported zero vulnerabilities. No tests were added or run.
- Next: WBS 2 — design the ER model and implement normalized PostgreSQL migrations; then exercise migrations against local PostgreSQL.

### 2026-12-01 — WBS 2: Normalized model and initial migration

- Added the ER model and normalization/invariant notes in `docs/data-model.md`.
- Added initial up/down PostgreSQL migrations under `db/migrations/`; seeded three roles and 16 permission keys.
- Schema has explicit organization-scoped foreign keys, unique/indexed access paths, supplier-linked lots, idempotent inventory operation headers, append-only movement/audit tables, and a trigger-maintained inventory-balance projection.
- Verification: applied the migration in temporary PGlite and checked it created 17 tables; verified a receipt creates a balance, an adjustment that would go negative is rejected, and movement updates are rejected. Docker engine was unavailable, so this was not verified on a real PostgreSQL server. No automated test suite was added.
- Decision: current DDL only models v1 receipt and adjustment operations. Warehouse transfers need an explicit source/destination operation and will not be represented as two unrelated adjustments. Currency defaults to BDT for now and is flagged for confirmation before price-entry workflows.
- Next: WBS 3 — implement and verify the Go HTTP server foundation.

### 2026-12-01 — WBS 3: Go API foundation

- Added the Go Chi server entry point, environment configuration, pgx connection pool setup, request ID and structured request logging, panic recovery, bounded HTTP timeouts, and graceful shutdown in `api/`.
- Added `/health/live` and database-backed `/health/ready`, plus their initial OpenAPI contract.
- Reliability choice: the process can start when PostgreSQL is unavailable; liveness remains 200 while readiness returns 503 until the database responds.
- Verification: `go fmt ./...`, `go build ./...`, and `go vet ./...` passed. Runtime smoke check observed liveness 200 and readiness 503 with the local database unavailable. The server was stopped after the check. No project tests were added or run.
- Next: WBS 4 — implement authentication/session lifecycle and centralized permission/scope checks before adding catalog mutations.

### 2026-12-01 — WBS 4: Authentication and authorization foundation

- Implemented Argon2id password hashing/verification with bounded concurrent KDF work; account registration creates only `normal_user` and records an audit event transactionally.
- Implemented short-lived JWT access tokens and random opaque refresh tokens stored as SHA-256 hashes; refresh rotation, replay family revocation, logout, disabled-account checks, and auth audit events are transactional.
- Added exact-origin validation, secure HttpOnly SameSite refresh cookie, double-submit CSRF token checks for refresh/logout, strict JSON/body validation, and bounded in-memory per-IP throttling for login/registration.
- Added server-side bearer authentication and named-permission middleware; `/api/v1/users/me` is protected by `profile.read_own` and session-family status is checked against PostgreSQL for immediate revocation.
- Documented configuration, auth protocol, edge cases, and learning terms in `api/README.md`; expanded `api/openapi.yaml`.
- Verification: Go `fmt`, `build`, and `vet` passed. Runtime smoke check verified foreign Origin returns 403 and a DB-backed registration route returns safe 503 while PostgreSQL is unavailable. Successful login/refresh/logout/profile was not exercised against PostgreSQL because the Docker engine is unavailable and no local PostgreSQL server is installed. No automated test suite was added or run.
- Next: WBS 5 — implement catalog API and responsive product/category slice; first restore local database availability so DB-backed auth/catalog flows can be verified.

### 2026-12-01 — WBS 5: Catalog vertical slice

- Added catalog service/repository/HTTP routes with server-side permission checks for products/categories, scoped by organization.
- Implemented search prefix, category filter, stable pagination, sort allowlist, exact decimal price strings, input bounds, category active checks, cycle-safe category parent edits, and archive conflict rules.
- Product/category writes and audit events commit together. Added product prefix indexes in migration `000002` and a separate version-tracked migration command (`api/cmd/migrate`). Added one-time initial administrator bootstrap command using a separate bootstrap connection.
- Built the responsive Next.js sign-in/catalog interface: login/register, product list/search/filter/pagination, product create/edit/archive, admin category CRUD/archive, session restore/refresh/logout, keyboard-operable mobile/desktop editor sheets, loading/empty/error/permission states.
- Verification: Go format/build/vet passed; `npm run lint` and `npm run build` passed; OpenAPI parsed successfully. PGlite validated migration application and product prefix search; this is not a substitute for a real PostgreSQL run. Docker engine remains unavailable, so auth/catalog routes and the migration runner were not verified against a real PostgreSQL instance.
- Next: WBS 6 — inventory receiving and lot provenance with stock movement ledger, idempotency, concurrency controls, and operator-facing history; first activate local PostgreSQL for end-to-end integration.

### 2026-12-01 — WBS 6: Inventory ledger, provenance, and audit API

- Added supplier list/create (admin-only create), warehouse-scoped receive and adjustment operations, lot balances, movement history, and admin audit-event history endpoints.
- A receipt creates a supplier-linked lot and positive movement. An adjustment applies a signed delta with a required reason. Both use an organization-scoped idempotency key and SHA-256 request fingerprint; an identical retry returns the original IDs, while a mismatched payload returns 409.
- The existing movement trigger updates the balance projection atomically and rejects negative stock under concurrent balance writes. Operation header, movement, projection change, and audit event commit or roll back together. Ledger and audit rows remain append-only.
- Added `000003_supplier_permission`, request/correlation IDs on inventory audit rows, expanded OpenAPI contract, inventory learning documentation, and a read-only ledger-versus-projection reconciliation query.
- Edge handling includes bounded decimal quantity strings (up to three fractional digits), non-zero deltas, active product/supplier checks, explicit warehouse scope, hidden inaccessible warehouses (404), insufficient-stock conflict, and request-key mismatch conflict.
- Verification: Go formatting, `go build ./...`, and `go vet ./...` passed; OpenAPI YAML parsed as 3.1 with 19 paths. Docker engine is unavailable, so migrations and concurrent transactions were not exercised against PostgreSQL. No automated tests were added or run.
- Next: WBS 7 — build the mobile receiving and adjustment UI and connect warehouse balances, provenance, and audit views; then verify workflows against PostgreSQL.

### 2026-12-01 — WBS 7: Responsive inventory workflow UI slice

- Added a mobile and desktop inventory workspace with server-authorized warehouse selection, on-hand lots and supplier provenance, receipt and adjustment forms, movement history, and an admin-only audit trail.
- Added client API types/methods for warehouses, suppliers, balances, movements, audit events, receipt, adjustment, and supplier creation. Added warehouse listing endpoint so the client receives only active warehouses permitted by server-side scope.
- Receipt fields include product, supplier, exact decimal quantity, optional supplier lot code/expiry/reference. Adjustment fields include lot, signed delta, and required reason; a negative change prompts confirmation.
- Client keeps an idempotency key for the exact payload across an uncertain retry. It resets the key only after a confirmed response, and separates successful writes from later balance-refresh failures to avoid claiming a committed write failed.
- Added loading, empty, no-warehouse, no-supplier, validation/API error, refresh, and success states; mobile sheet layout, touch targets, Tab trapping, Escape close, and focus return.
- Learning concepts: client/server state boundaries, API client abstractions, exact decimal strings, idempotency, stale-request protection, permission vs. resource scope, accessible modal behavior, and audit cursors.
- Verification: `npm run lint`, `npm run build`, Go format/build/vet passed; OpenAPI YAML parsed as 3.1 with 20 paths. Docker engine is unavailable, so end-to-end/PostgreSQL and concurrency workflows remain unverified. No browser visual review and no automated test suite were run.
- Added a responsive administrator workspace for account list/search/status, account creation with initial role and optional warehouse grants, atomic role/scope editing, and account activation/deactivation. Admin navigation is shown for administrators, but server permissions remain authoritative.
- Added APIs for managed users and system roles. Organization is derived from the authenticated principal. User, role, and warehouse changes share database transactions with audit events; scope grants accept only active warehouses in the same organization.
- Added guardrails for at least one active administrator, self-lockout prevention, role/scope compatibility, bounded pagination, duplicate role/scope input, and refresh-session revocation after status changes. Re-enabling an account does not restore old refresh sessions.
- Extended audit browsing with exact action, entity type, and actor filters. Added migration `000004_admin_audit_indexes` and a reversible down migration. Account search uses a normalized, wildcard-escaped email prefix query.
- Learning concepts: RBAC, least privilege, transactional atomicity, advisory transaction locks, session revocation, append-only audit evidence, normalized role/scope relations, B-tree indexes, and keyset pagination.
- Verification: Go format/build/vet passed; frontend ESLint and production build passed; OpenAPI YAML parsed as 3.1 with 26 paths; `git diff --check` passed. Docker engine is unavailable, so PostgreSQL migration and workflow execution remain pending. No automated tests were added or run.
- Next: expand WBS 8 with repeatable PostgreSQL integration/concurrency tests and browser-level mobile workflows; then document backup/restore and operational failure procedures.

### 2026-12-01 — WBS 8: Real PostgreSQL validation and first hardening slice

- Installed and started PostgreSQL 18.6 in the existing WSL distro after Docker Desktop's Linux engine was unavailable. Created separate local migration-owner and API-runtime roles and a `gomarket_dev` test database. Applied all four migrations with the project's versioned migration command; version is 4 and clean, with 17 application tables.
- Real DB/API checks covered readiness, authentication, account/role/scope management, catalog/supplier writes, receipt/idempotency, balance and movement reads, audit filters, server-side 403/404 rules, account disable/reactivation, and session revocation. A forced audit insert permission failure returned 503 and proved the stock operation, movement, and audit work all roll back together.
- Fixed three DB/runtime defects discovered by these checks: Windows drive-letter migration URLs, pgx advisory-lock parameters incorrectly inferred as text, and untyped polymorphic audit JSON parameters.
- Added initial Go regression tests for migration URL construction, admin assignment validation/self-lockout, and audit-filter input limits.
- Verification: `go test ./...`, Go format/build/vet, frontend lint/build, OpenAPI parse, and whitespace checks passed. PostgreSQL 17 parity and browser-level UI interaction remain outstanding; Chrome's pre-existing XHR breakpoint and password-save UI prevented a complete browser walkthrough, so only the API workflow is considered verified.
- Next: WBS 8.1 automated PostgreSQL integration/concurrency and browser workflow suites; WBS 8.2 backup/restore and outage procedures; WBS 8.3 query-plan/load baseline.

### 2026-12-02 — WBS 8: Mobile UI and role-scoped browser validation

- Restarted the local PostgreSQL 18.6 test cluster, Go API, and Next.js development server. PostgreSQL runs in WSL on port 5433; keep the WSL distro alive while using the app because its service stops when the distro exits.
- Used a 390 × 844 mobile viewport to sign into the local web app and inspect the sign-in, product list, inventory balances, movement provenance, audit trail, administrator team list, access editor, receipt form, and adjustment form.
- Confirmed the tested screens had no horizontal document overflow. Admin could access team management and audit history. Manager only received the granted MAIN warehouse in the selector; Team navigation and Audit trail were absent. No write was submitted from the browser during this walkthrough.
- The first login attempt returned 503 because WSL had stopped PostgreSQL after the earlier short-lived WSL command exited. Kept a WSL process running, retried, and confirmed browser sign-in succeeded. This is a local development lifecycle issue, not an API or database defect.
- Signed out after testing and reset the browser viewport. Local app remains reachable at `http://localhost:3000` while the API (`127.0.0.1:8080`) and PostgreSQL (port 5433 in WSL) are running.
- Follow-up checks: `go test ./...` and `npm run lint` passed; API readiness returned HTTP 200; PostgreSQL reported migration version `4`, `dirty=false`, and 17 application tables.
- Remaining WBS 8 work: repeat migration and integration checks on PostgreSQL 17 (the Compose target), automate DB-backed transaction/concurrency tests and browser flows, document backup/restore and outage recovery, and capture query-plan/load baselines.

### 2026-12-02 — WBS 8: Inventory concurrency hardening

- Added migration `000005_safe_negative_inventory_adjustments` after the opt-in real-PostgreSQL integration test exposed a database edge case: PostgreSQL checks the proposed INSERT row's `quantity_on_hand >= 0` constraint before considering the `ON CONFLICT` update branch, so a negative adjustment could fail even when the lot had sufficient stock.
- Reworked the movement trigger to create a zero-valued balance row with `ON CONFLICT DO NOTHING`, then apply the movement through a conditional UPDATE. Row locking and the nonnegative predicate serialize competing decrements; a rejected update raises a check violation and rolls back the operation transaction. Added a down migration restoring the prior trigger function.
- Added `api/internal/inventory/postgres_integration_test.go`, an opt-in test that verifies receipt idempotent replay, key/payload mismatch rejection, concurrent stock removals (one winner/one insufficient-stock rejection), final zero balance, and matching operation-header/movement/audit counts. Documented invocation and its append-only test data behavior in `api/README.md`.
- Applied migration 5 to PostgreSQL 18.6. The integration test passed against the real database. A live authenticated HTTP receipt of `0.005` followed by an adjustment of `-0.005` also succeeded and left a `0.000` balance.
- Verification: full `go test ./...`, the opt-in PostgreSQL integration test, `go vet ./...`, `go build ./...`, migration rerun (version 5, `dirty=false`, 17 application tables), and API readiness HTTP 200 passed.
- Updated `docs/inventory-workflows.md` to explain why the trigger inserts zero before applying signed deltas. Added `docs/operations-recovery.md` with backup, isolated restore, validation, and cutover guidance.
- Restore drill: made a custom-format PostgreSQL 18.6 dump and restored it into a fresh temporary database. The restored copy had migration `5:false`, 17 tables, 9 inventory movements, 36 audit events, and zero inventory reconciliation mismatches. Removed the temporary database and dump afterward.
- The opt-in concurrency check was run against the local `gomarket_dev` database rather than a fresh disposable database. Two pre-fix attempts left test receipt lots with 1.000 on hand; after applying the fix, I recorded audited `-1.000` cleanup adjustments through the API. No positive stock remains in the integration-created lots, though append-only test ledger and audit rows remain in this local development DB. Future runs should use a disposable database as documented.
- Remaining after the PG18 hardening pass and PG17 parity: automated browser UI flows, query-plan/load baselines, and production backup/WAL recovery setup.

### 2026-12-02 — WBS 8: PostgreSQL 17 parity

- Kali Rolling's configured repository did not provide PostgreSQL 17, and Docker Desktop's Linux engine was unavailable. Built PostgreSQL 17.12 from the official PostgreSQL source archive in a temporary `/tmp` prefix after verifying the published SHA-256. Installed Bison/Flex build dependencies from the configured Kali repository. The existing PostgreSQL 18 cluster on port 5433 was not changed.
- Started an isolated PostgreSQL 17.12 cluster on loopback port 5434, created a fresh test database, and applied the complete migration chain through version 5. Seeded a demo org/warehouse, bootstrapped a test admin, and added catalog fixtures.
- The opt-in concurrent-adjustment integration regression passed against PG17.12. Re-running the migration command was idempotent. Final database checks: `5:false`, 17 application tables, zero inventory reconciliation mismatches.
- Stopped the temporary PG17 server and removed its isolated source/build/data directory after verification. PostgreSQL 18 remains available on port 5433.
- Remaining after PostgreSQL 17 parity: automate browser UI flows; capture query-plan and load baselines; configure scheduled backups/WAL point-in-time recovery with the eventual hosting provider.

### 2026-12-02 — WBS 8: Automated mobile browser workflows

- Added `@playwright/test`, a serial mobile viewport configuration, required environment-based local test credentials, and failure-only screenshots/traces. No credentials are committed.
- Added two end-to-end workflows: admin views inventory provenance/audit/team access and opens the access, receipt, and adjustment forms without submitting changes; manager sees only MAIN scope and has no Team or Audit trail navigation. Both sign out after execution.
- Documented prerequisites and invocation in `web/README.md`; ignored Playwright output directories in `.gitignore`.
- Verification: `npm run e2e` passed both tests using installed Chrome at 390 × 844; `npm run lint`, `npx tsc --noEmit`, and `npm run build` passed.
- Remaining WBS 8 work: query-plan/load baselines and production scheduled backup/WAL point-in-time recovery configuration with the eventual hosting provider.

### 2026-12-03 — WBS 8 evidence and WBS 9 release preparation

- Ran repeatable EXPLAIN ANALYZE and pgbench read workload against a temporary restored PostgreSQL 18.6 copy. Product, admin-user, and audit queries used their intended indexes; 500-row balance and movement plans completed in 0.759 ms and 1.242 ms. An 8-client/4-job 15-second local run completed 25,855 read-only transactions (1,724.36 TPS; 4.637 ms mean transaction latency; zero failures). The temporary database and dump were removed. Exact environment and limitations: `docs/performance-baseline.md`.
- Added a Prometheus-compatible private `/metrics` handler with HTTP request counters, route-template/method/status-bounded latency histograms, Go/process collectors, and unit coverage proving labels remain bounded. Pool-saturation and business conflict counters still need work.
- Added production API/web multi-stage Dockerfiles, Next standalone output, hardened Compose app services, Caddy HTTPS/reverse routing, a separately invoked migration job, GitHub Actions Go/Node checks and container builds, production environment template, and release/rollback runbook.
- Fixed proxy-aware login/register/account-create throttling: forwarded addresses are consulted only when the immediate peer is within configured `TRUSTED_PROXY_CIDRS`, and the rightmost trusted-proxy chain is walked safely. Production Compose trusts only its Caddy IP; untrusted or malformed forwarding falls back to the direct peer. Added tests for spoofed, trusted, malformed, and unconfigured proxy cases.
- Verification: `go test ./...`, `go vet ./...`, API/migration/bootstrap builds, `npm run lint`, `npx tsc --noEmit`, `npm run build`, Compose validation, API/web Docker builds, and local container health/routing/metrics smoke checks passed. Smoke used temporary PostgreSQL 16 only; PostgreSQL 17 parity was separately verified in the WBS 8 history. Windows race-test mode was unavailable without CGO; CI's Ubuntu runner can run it.
- Smoke resources were stopped after checks. Automatic review rejected the follow-up removal of the exact temporary env file and stopped Compose containers/volumes; the throwaway-only credentials are in the temp env file, not source. Caddy no longer holds public ports. The disposable PostgreSQL container was removed automatically on stop; the stopped GoMarket app containers and their empty Caddy volumes remain locally.
- Historical 2026-12-03 remaining note was resolved/further tested in the 2026-12-04 entry below. Remaining now: Alertmanager notification receiver, hosted backup/WAL restore, production-like load calibration, and the selected provider/domain staging release.

### 2026-12-04 — WBS 8: Pool/conflict metrics, Prometheus rules, authenticated API load

- Exposed live pgx pool connection-state, empty-acquire/wait-duration, and acquisition metrics; added separate stock-insufficient and inventory idempotency/duplicate conflict counters. Unit tests verify pool gauges and that deliberate 409 types increment the correct bounded counters.
- Added Prometheus configuration, seven starter alert rules (target down, 5xx ratio, p95 latency, pool near limit, pool wait, stock-conflict spike, and idempotency-conflict spike), and an optional private monitoring profile bound to localhost. Thresholds are provisional; notification delivery requires a protected Alertmanager receiver.
- Added a disposable PostgreSQL 16 Compose load-test overlay and Node runner using the real login/access-token flow. Ran eight concurrent workers × 20 receipt/adjustment workflows with product, movement, and balance reads and per-lot balance verification. 160 workflows took 0.884 seconds on this local host; 807 HTTP requests completed with zero unexpected failures and two expected 409 probes. Raw result and limits are in `docs/api-load-baseline.md` and `ops/loadtest/api-baseline-local.json`.
- Local Prometheus target `http://api:8080/metrics` became `up`; all seven rules loaded; query API returned stock-conflict value 2 and pool maximum 10. Promtool config/rule validation passed.
- Remaining WBS 8: configure Alertmanager notification delivery and tune thresholds for the chosen destination/real workload; add provider-scale load, and execute provider-scheduled backup/WAL restore. WBS 9 remains incomplete: no provider/domain/production database/secrets selected; staging/release remains. Supabase account inspection found only unrelated inactive projects; do not reuse them.
