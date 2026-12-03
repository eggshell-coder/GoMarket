# GoMarket release and deployment runbook

This is the provider-neutral single-host Docker Compose release shape. It runs the Next.js standalone server and Go API behind Caddy, while PostgreSQL stays managed separately. The API has no published host port; only Caddy publishes 80/443. Choose a provider that supports durable Caddy volumes, static outbound IP if required by the database, scheduled database backups, and the PostgreSQL 17 compatibility target.

## Required environment setup

1. Choose a Linux host, managed PostgreSQL 17 service, DNS hostname, and recovery objectives. Point the hostname A/AAAA records at the host and allow inbound TCP 80/443 (and UDP 443 if HTTP/3 is desired). Restrict PostgreSQL ingress to the application host/network.
2. Provision separate database principals: a schema owner/migrator for the one-shot migration job, a least-privilege runtime user for normal DML, and a backup identity with read access. Do not give the API runtime user DDL or bootstrap-admin privileges. Apply grants after creating the schema and review each migration's object ownership and privileges.
3. Copy `.env.production.example` to a secret-managed `.env.production`. Replace every sample value. Generate the token secret with a cryptographic generator; use the database provider's TLS-verifying connection strings. Keep this file outside Git and restrict host permissions.
4. Set `APP_NETWORK_CIDR` to a private subnet that does not overlap the host/VPN/container networks and set `APP_PROXY_IP` to an unused address inside it. Compose pins Caddy to that address; `TRUSTED_PROXY_CIDRS` trusts only that proxy address. The API uses `X-Forwarded-For` for throttling only when the direct peer matches this allowlist; arbitrary callers cannot spoof their limiter identity. If the proxy/network changes, update both values together and verify the ingress is the only route to the API.
5. Configure an ingress-level/shared rate limit for login, registration, and account creation before adding API replicas. The application's limiter is in-process and does not coordinate across replicas; proxy address parsing alone does not make it distributed.

For Supabase specifically, follow [`supabase-postgres-setup.md`](supabase-postgres-setup.md) and its staged role/grant SQL. It keeps the schema under `gomarket`, prevents Supabase API roles from reaching app tables, and uses the existing Go migration runner.

## Build and first release

Run commands from the repository root on the host with Docker Engine/Compose installed:

```powershell
docker compose --env-file .env.production -f docker-compose.production.yml config --quiet
docker compose --env-file .env.production -f docker-compose.production.yml build --pull
docker compose --env-file .env.production -f docker-compose.production.yml run --rm --profile operations migrate
docker compose --env-file .env.production -f docker-compose.production.yml up -d
docker compose --env-file .env.production -f docker-compose.production.yml ps
```

Migration is a separate, deliberate release operation. Confirm migration output and schema state before starting/replacing API replicas. Caddy requests and stores TLS certificates; preserve `gomarket_caddy_data` and `gomarket_caddy_config` across restarts. Validate HTTPS, `/health/ready`, login/refresh/logout, a mobile receive and adjustment flow, manager warehouse boundaries, audit visibility, and the database reconciliation query before opening traffic.

## Upgrade and rollback

- Tag each release immutably and record image digests, migration version, and source revision.
- Review SQL for lock duration, table rewrites, backward/forward compatibility, and privilege needs. Take and verify a fresh backup before any destructive or data-rewriting migration.
- Build and smoke-test the new images, run the one-shot migrator, then replace services. The API must never run schema migrations at startup.
- A code-only rollback is allowed only when the expanded schema remains compatible with the old image. Do not blindly reverse a migration after writes; use a reviewed forward repair or restore into a separate database and validate before cutover.
- Test failure paths: unavailable database, unhealthy API/web, failed migration, host restart, stale DNS/TLS, exhausted connection pool, and restore from backup.

## Current release gates

- The API/web images have been built locally. A disposable PostgreSQL 16 smoke environment verified migrations/bootstrap, API/web health, local HTTPS routing, and readiness proxying. No cloud provider, domain, managed database, production secrets, or production account has been selected. Do not call WBS 9 complete or put real data in service until the config is exercised on the selected staging/production target.
- Local SQL and authenticated mixed HTTP baselines now exist in `performance-baseline.md` and `api-load-baseline.md`; they verify routes, writes, p95/p99, expected conflict behavior, pool metrics, and local Prometheus scraping. Production-like scale/provider benchmarking and a scheduled hosted restore drill remain required before production capacity/recovery claims.
- The API exposes a Prometheus-compatible `/metrics` endpoint with request counts and latency histograms by normalized route/method/status, pgx pool utilization/wait metrics, stock and idempotency conflict counters, and Go/process metrics. Production Compose has an optional Prometheus profile that scrapes over the private network; its UI binds to localhost only. Starter rules are in `ops/prometheus/gomarket-alerts.yml`. Thresholds still need staging calibration, and notifications require a separately configured Alertmanager receiver.

An in-network Prometheus scraper can use `api:8080` and `/metrics`; do not publish that endpoint to the public internet. The `gomarket_http_requests_total` counter and `gomarket_http_request_duration_seconds` histogram use bounded method, route-template, and status labels. Example latency query: `histogram_quantile(0.95, sum by (le, route) (rate(gomarket_http_request_duration_seconds_bucket[5m])))`. Select SLO/alert thresholds from staging evidence rather than the local synthetic SQL baseline.
