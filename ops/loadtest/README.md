# Authenticated mixed API load run

This disposable workload uses a signed-in GoMarket administrator via the normal login endpoint and authorization middleware. Each workflow performs product search, movement history, and balance reads; a receipt write; and a reasoned adjustment write. It verifies the lot projection after each write pair and deliberately checks insufficient-stock and mismatched-idempotency-key conflicts.

The runner is dependency-free Node.js 24. It emits request count, per-route p50/p95/p99, HTTP status counts, and the PostgreSQL pool/conflict metric scrape. The authenticated bearer token is held only in process memory. Fixture rows and append-only operation/audit records are written only to the disposable local test database.

## Run safely

From the repository root, use the production Dockerfiles/Compose service definitions with the disposable overlay. The overlay binds the API to `127.0.0.1:18080`, creates a fresh PostgreSQL 16 container without a persistent volume, and overrides all API/migration credentials with test-only values.

```powershell
$env:RELEASE_TAG = "2026.12.03-1"
docker compose -p gomarket-loadtest --env-file .env.production.example -f docker-compose.production.yml -f docker-compose.loadtest.yml up -d postgres api
docker compose -p gomarket-loadtest --env-file .env.production.example -f docker-compose.production.yml -f docker-compose.loadtest.yml --profile operations run --rm migrate
docker cp db/seeds/local.sql gomarket-loadtest-postgres-1:/tmp/local.sql
docker exec gomarket-loadtest-postgres-1 psql -v ON_ERROR_STOP=1 -U postgres -d gomarket_loadtest -f /tmp/local.sql
docker compose -p gomarket-loadtest --env-file .env.production.example -f docker-compose.production.yml -f docker-compose.loadtest.yml --profile operations run --rm bootstrap-admin
docker cp ops/loadtest/fixtures.sql gomarket-loadtest-postgres-1:/tmp/fixtures.sql
docker exec gomarket-loadtest-postgres-1 psql -v ON_ERROR_STOP=1 -U postgres -d gomarket_loadtest -f /tmp/fixtures.sql
$env:GOMARKET_LOAD_WORKERS = "8"
$env:GOMARKET_LOAD_ITERATIONS = "20"
node ops/loadtest/mixed-api.mjs
```

To scrape and evaluate alert rules during the run, start Prometheus on the same test network:

```powershell
docker compose -p gomarket-loadtest --env-file .env.production.example -f docker-compose.production.yml -f docker-compose.loadtest.yml --profile monitoring up -d prometheus
Invoke-RestMethod http://127.0.0.1:9090/api/v1/targets
Invoke-RestMethod http://127.0.0.1:9090/api/v1/rules
```

Stop/remove only the disposable test project after the run. Avoid running this against a production database: each workflow deliberately writes lots, movements, and audit rows.

## Recorded local baseline

`api-baseline-local.json` records a run on the GoMarket containers and a fresh PostgreSQL 16 container. It is a local warm-cache smoke baseline, not a hosted capacity promise or service-level objective. Repeat at production-like scale and on the selected database/provider before setting SLOs.
