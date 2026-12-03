# Prometheus metrics and alerts

The API exposes `/metrics` only on its internal port. The production Caddy routes do not expose it publicly. The production Compose file includes an optional Prometheus service under the `monitoring` profile; its UI binds only to `127.0.0.1:9090`, and it scrapes the API over the private Compose network. Start it with `docker compose --env-file .env.production -f docker-compose.production.yml --profile monitoring up -d prometheus`. Do not publish the API metrics endpoint to the internet.

The starter thresholds in `gomarket-alerts.yml` are placeholders. Review them after staging load and normal operation; business stock conflicts can be expected, so tune the warning threshold to the real order volume. Prometheus evaluates the alert rules, but no notifications are delivered until an Alertmanager and a protected receiver (email, chat, or webhook) are configured for the chosen environment. The local 8-worker load run confirmed the API target is `up`, all seven rules load, and pool/stock series are queryable; see [`docs/api-load-baseline.md`](../../docs/api-load-baseline.md).

## Metrics

- `gomarket_db_pool_connections{state="acquired|idle|total|max"}` reports pool saturation.
- `gomarket_db_pool_empty_acquire_total` and `gomarket_db_pool_empty_acquire_wait_seconds_total` show connection-pool wait pressure.
- `gomarket_stock_conflicts_total{operation="adjustment"}` increments only when a stock adjustment is rejected because it would make stock negative.
- `gomarket_inventory_conflicts_total{operation,reason}` separates duplicate-resource and idempotency-key payload conflicts.
- `gomarket_http_requests_total` and `gomarket_http_request_duration_seconds` report HTTP status/latency by route template.
