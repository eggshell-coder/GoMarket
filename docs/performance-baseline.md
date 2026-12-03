# Local PostgreSQL read workload baseline

## Method

- Target: a disposable restored copy of `gomarket_dev`, PostgreSQL 18.6 in WSL.
- Synthetic rows: 20,000 products, 10,000 users, 30,000 audit events, and 500 receipt lots/movements/balances. `performance-baseline.sql` seeds these rows, runs `EXPLAIN (ANALYZE, BUFFERS)`, and commits; run it only on a disposable database.
- Workload: `performance-smoke.pgbench` executes product prefix search, admin email-prefix search, filtered audit history, inventory balance listing, and movement history as one read-only transaction.
- Load: `pgbench -c 8 -j 4 -T 15` on WSL loopback, warmed local cache. The temporary restored database and dump were dropped after the run.

## Captured result

| Query path | Plan/access path | Rows returned | Execution time |
|---|---|---:|---:|
| Product prefix search | Bitmap OR of `products_org_name_prefix_idx` and `products_org_sku_prefix_idx`; top-N sort | 40 | 0.125 ms |
| Admin email prefix | `users_org_email_prefix_idx`; small sort | 10 | 0.058 ms |
| Filtered audit history | `audit_events_org_action_id_idx` | 30 | 0.064 ms |
| Inventory balances | Join over the 500 synthetic lots; top-N sort | 50 | 0.759 ms |
| Movement history | Join over the 500 synthetic movements; top-N sort | 50 | 1.242 ms |

The 15-second, 8-client run processed 25,855 transactions: **1,724.36 transactions/second**, **4.637 ms average transaction latency** (0.938 ms standard deviation), and **0 failed transactions**. Average statement latencies were 0.388 ms for product search, 0.254 ms for user search, 0.259 ms for audit, 1.273 ms for balances, and 2.462 ms for movement history.

## Limits and next measurement

This is a local, warm-cache, read-only SQL workload on synthetic data. It is a repeatable plan/load smoke baseline, not a production SLO or capacity estimate. It does not exercise browser/API network overhead, concurrent stock writes, cold cache, large multi-warehouse distributions, backups running alongside traffic, or production hardware. Do not set latency targets from these numbers.

The next performance pass should replay authenticated API workflows against a realistic data volume, include concurrent receipt/adjustment writes and idempotent retries, capture p50/p95/p99/error rates and pool saturation, and compare PostgreSQL 17 and the eventual hosted database. Use the explicit plans to decide whether movement-history access needs another index; do not add one until the larger API workload shows a bottleneck.
