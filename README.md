# GoMarket

GoMarket is a learning project for a mobile-accessible, multi-warehouse inventory management web application. The current product scope and build order are documented in [`docs/requirements-and-glossary.md`](docs/requirements-and-glossary.md) and [`docs/GO_MARKET_WBS.md`](docs/GO_MARKET_WBS.md). Ongoing decisions and completed work are recorded in [`PROJECT_MEMORY.md`](PROJECT_MEMORY.md).

## Planned stack

- Web: Next.js App Router, React, TypeScript
- API: Go REST API
- Database: PostgreSQL, managed through versioned SQL migrations

## Local prerequisites

- Node.js and npm
- Docker with Docker Compose
- Go 1.27 or newer

## Start local PostgreSQL

Copy `.env.example` to `.env` if you want to override local defaults, then run:

```powershell
docker compose up -d postgres
docker compose ps
```

These credentials are for local development only. Replace them with managed secrets in any shared or deployed environment.

## Run the web app

```powershell
cd web
npm install
npm run dev
```

Copy `web/.env.example` to `web/.env.local` if the API is not at `http://localhost:8080`. The responsive catalog UI now uses the Go API for sign-in, product/category management, search, and pagination. First create the database and initial administrator as described in [`api/README.md`](api/README.md).

## Run the API

After PostgreSQL is running, set the connection string in the current PowerShell session (or your process environment):

```powershell
cd api
$env:DATABASE_URL = "postgres://gomarket_dev:gomarket_local_only@localhost:5432/gomarket_dev?sslmode=disable"
$env:AUTH_ACCESS_TOKEN_SECRET = "replace-with-a-random-secret-at-least-32-bytes"
$env:APP_ORIGIN = "http://localhost:3000"
$env:AUTH_COOKIE_SECURE = "false"
go run ./cmd/api
```

The API exposes `/health/live` and `/health/ready`; readiness checks PostgreSQL and liveness does not. Apply schema migrations with the separate `go run ./cmd/migrate` command, then seed local organization data and create the first administrator as described in [API setup](api/README.md).

## Production release preparation

The production Compose shape, TLS reverse proxy, controlled migration job, trusted-proxy settings, and release checklist are in [`docs/release-runbook.md`](docs/release-runbook.md). The checked-in files are deployment templates; a real release still needs an externally managed PostgreSQL service, provider/domain, secret configuration, container build/health verification, monitoring, and a hosted restore drill.

Supabase is an optional PostgreSQL host, not a requirement. If selected, follow [`docs/supabase-postgres-setup.md`](docs/supabase-postgres-setup.md) to provision separate migration/runtime roles and run the existing migrations. Firebase is not compatible with this PostgreSQL schema/API architecture.
