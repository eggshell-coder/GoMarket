# GoMarket

GoMarket is a mobile-friendly inventory operations application built as a deep learning project. It starts with familiar catalog and administration screens, then follows stock through receiving, warehouse storage, adjustments, audit history, and lot provenance. The goal is to learn how a dependable business system is designed—not only how to make forms write rows.

## Live learning deployment

- Web app: [gomarket-learning-web.vercel.app](https://gomarket-learning-web.vercel.app)
- API: [gomarket-learning-api.vercel.app](https://gomarket-learning-api.vercel.app)
- API health: [`/health/live`](https://gomarket-learning-api.vercel.app/health/live) and [`/health/ready`](https://gomarket-learning-api.vercel.app/health/ready)
- Database: dedicated Supabase PostgreSQL project in Mumbai; schema is applied by checked-in migrations.

The app is public and intended for learning. Do not enter real customer, supplier, or business data. The hosted database currently has only its learning organization and primary warehouse seeded; create or register app data through the UI. Never put database credentials or signing secrets in browser code.

## What it does

- Maintains products, categories, suppliers, warehouses, users, roles, and warehouse scopes.
- Receives stock into traceable lots, adjusts stock with a reason, and shows current balances and movement history.
- Records provenance such as supplier, supplier lot code, expiry date, and the movements that changed a lot.
- Writes append-only audit events for important business and security actions.
- Provides responsive catalog, inventory, and administrator workspaces for mobile and desktop browsers.
- Exposes an authenticated Go API with validation, pagination, health checks, structured logs, and operational metrics.

## Why this is harder than a normal CRUD project

A basic CRUD app can insert, display, edit, and delete one record at a time. Inventory data creates relationships and invariants across many records, so each operation must keep the whole system consistent:

1. **Stock is a ledger, not just an editable number.** A receipt or adjustment writes an operation, one or more movements, a balance change, and an audit event together. PostgreSQL transactions ensure either all of those changes commit or none do.
2. **Concurrent requests can race.** Two users may adjust the same lot at the same time. Database locking and constraints prevent overselling and negative stock; application checks alone cannot safely handle that race.
3. **Retries must not duplicate stock.** A client may time out after the database commits and retry. Idempotency keys make a repeated request safe, while rejecting reuse of the same key for a different payload.
4. **Provenance must survive change.** A balance answers “how much is here?”; lot and movement history answer “where did it come from, what happened to it, and where did it go?” Product or supplier archival must not erase that history.
5. **Authorization depends on both the person and the resource.** Roles grant named permissions, while warehouse scopes narrow where inventory permissions apply. The API checks these rules on every protected operation; hiding a button in the browser is not security.
6. **Authentication is a lifecycle.** Password hashing, short-lived access tokens, rotating refresh sessions, CSRF defenses, logout, account deactivation, and replay detection all need to work together across browsers and the API.
7. **The database is treated as a shared boundary.** Versioned migrations, a normalized schema, foreign keys, uniqueness/check constraints, private migration metadata, and a least-privilege runtime role protect correctness even when code has a bug.
8. **A working screen is not the end of release engineering.** Pool limits, serverless execution, connection failures, health/readiness, metrics, secrets, backups, restore practice, and deployment access rules matter once the app leaves a laptop.

These are the reasons this project goes beyond an intermediate CRUD tutorial: the difficult part is preserving correctness, security, and traceability through failures, retries, concurrency, and operational changes.

## Architecture

```mermaid
flowchart LR
  U[Mobile or desktop browser] --> W[Next.js web app on Vercel]
  W -->|HTTPS JSON API, cookies, CSRF| A[Go modular monolith on Vercel]
  A -->|restricted PostgreSQL login, Mumbai session pooler| D[(Supabase PostgreSQL)]
  M[Versioned SQL migrations] --> D
```

The browser talks to the Go API. The Go API owns validation, authorization, business rules, and database access. The browser does not use Supabase Auth, the Supabase Data API, `supabase-js`, or Firebase. PostgreSQL is the system of record; the API connects as a restricted application role, while schema changes use a separate migration role.

## Technology

| Layer | Choice | What it teaches |
|---|---|---|
| Web | Next.js App Router, React, TypeScript | Responsive UI, typed API clients, session-aware workflows |
| API | Go, Chi, pgx | Modular monolith design, HTTP middleware, explicit transactions |
| Database | PostgreSQL, SQL migrations | 3NF modeling, constraints, row locking, indexes, least privilege |
| Authentication | Argon2id, signed access tokens, rotating refresh sessions | Password safety, session lifecycle, CSRF and replay defenses |
| Hosting | Vercel Free + Supabase Free | Serverless runtime configuration, managed Postgres connectivity, free-tier limits |
| Operations | Prometheus metrics, health endpoints, load/recovery runbooks | Pool behavior, conflict monitoring, alerting, capacity and restore planning |

## Data and consistency design

The core schema separates organizations, users, roles, permissions, products, categories, suppliers, warehouses, lots, inventory operations, movements, and audit events. Join tables represent many-to-many relationships such as role permissions and user warehouse scopes. Foreign keys, unique constraints, check constraints, and transactions enforce the relationships in the database rather than relying only on frontend behavior.

Inventory writes preserve both a usable current balance and an append-only movement history. A receipt or adjustment carries an idempotency key and payload fingerprint. The same key with the same request can be safely retried; the same key with different input is rejected. Stock-changing rows are locked within the transaction to prevent simultaneous requests from creating an invalid balance. See the migrations and [`docs/GO_MARKET_WBS.md`](docs/GO_MARKET_WBS.md) for the full model and build sequence.

## Local development

### Prerequisites

- Go 1.27 or newer
- Node.js and npm
- Docker with Docker Compose

### Start PostgreSQL and apply the schema

From the repository root:

```powershell
docker compose up -d postgres
cd api
$env:MIGRATIONS_DATABASE_URL = "postgres://gomarket_dev:gomarket_local_only@localhost:5432/gomarket_dev?sslmode=disable"
go run ./cmd/migrate
```

From a second PowerShell window, seed the local organization and warehouse:

```powershell
Get-Content -Raw db/seeds/local.sql | docker compose exec -T postgres psql -U gomarket_dev -d gomarket_dev
```

Create the first local administrator using the one-time command and environment variables described in [`api/README.md`](api/README.md). Keep local-only credentials out of Git.

### Run the API

In `api/`, set the local values in the current PowerShell session, then start the server:

```powershell
$env:DATABASE_URL = "postgres://gomarket_dev:gomarket_local_only@localhost:5432/gomarket_dev?sslmode=disable"
$env:AUTH_ACCESS_TOKEN_SECRET = "replace-with-a-random-secret-at-least-32-bytes"
$env:APP_ORIGIN = "http://localhost:3000"
$env:AUTH_COOKIE_SECURE = "false"
go run ./cmd/api
```

### Run the web app

In another terminal:

```powershell
cd web
npm install
npm run dev
```

The web client defaults to `http://localhost:8080` for the API. To change it, copy `web/.env.example` to `web/.env.local` and set the local API URL.

See [`api/README.md`](api/README.md) for configuration, bootstrap, authentication details, and disposable-database integration checks.

## Repository map

```text
api/                 Go API, domain modules, migrations and admin commands
db/migrations/       Versioned PostgreSQL schema changes
db/seeds/            Local and hosted learning data
web/                 Next.js responsive client
ops/                 Prometheus configuration and alert rules
docs/                WBS, architecture notes, runbooks and load baseline
PROJECT_MEMORY.md    Step-by-step implementation and learning record
```

## Learning path

Use [`docs/GO_MARKET_WBS.md`](docs/GO_MARKET_WBS.md) as the prioritized work breakdown structure. It explains what to build first, what each stage teaches, and how the stages depend on one another. [`PROJECT_MEMORY.md`](PROJECT_MEMORY.md) is the running record of completed work and current limitations. Good study topics include:

- Functional dependencies and third normal form (3NF)
- ACID transactions, row-level locking, idempotency, and reconciliation
- Provenance/lineage and append-only audit trails
- RBAC, resource-level authorization, token rotation, and CSRF
- Connection pools, serverless concurrency, metrics, and alert thresholds
- Migration ownership, rollback/forward repair, backup, and restore drills

## Deployment status and limitations

The public learning deployment uses separate Vercel projects for the web app and Go API, connected to GitHub `main`. Supabase hosts PostgreSQL in Mumbai. Secrets are configured server-side in Vercel and are excluded from the repository and deployment uploads.

This is not a production service. The API pool is intentionally small for the free-tier/serverless setup. A hosted scheduled-backup and restore drill, delivered alert notifications, and a realistic authenticated load run against the hosted provider remain open hardening work. Do not rely on this environment for important business data or production availability.

For deployment and recovery procedures, see [`docs/release-runbook.md`](docs/release-runbook.md) and [`docs/supabase-postgres-setup.md`](docs/supabase-postgres-setup.md). Firebase is not a fit for this design because the application depends on relational PostgreSQL transactions and constraints.
