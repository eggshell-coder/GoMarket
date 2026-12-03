# Authenticated API mixed-workload baseline

## Method

- Target: production-built Go API container, fresh disposable PostgreSQL 16 container, loopback-only host API binding; no frontend or remote network in the request path.
- Authentication: normal GoMarket administrator login returns the access token used by all requests; protected profile, search, balance, movement, receipt, and adjustment routes execute their real authentication and permission middleware.
- Workload: 8 concurrent workers × 20 workflow iterations. Each workflow performs one receipt and one `-0.100` adjustment against the created lot, verifies the resulting balance is `0.900`, and reads product search, movement history, and balances. Two deliberate negative probes check insufficient stock and idempotency payload mismatch.
- Dataset: isolated demo org/warehouse and one active product/supplier; the run created 160 test lots, 320 successful ledger writes, and corresponding audit records. The disposable PostgreSQL container had no persistent volume.

## Result (2026-12-04)

- 160 authenticated inventory workflows completed in 0.884 seconds wall time (~181 workflows/s on this local workstation).
- 807 total HTTP calls; 0 unexpected failures. Statuses: 484 × 200, 321 × 201, and 2 expected × 409 conflict probes.
- Receipt write: p50 10.647 ms, p95 17.124 ms, p99 66.838 ms.
- Adjustment write: p50 9.764 ms, p95 13.229 ms, p99 17.094 ms.
- Movement history: p50 6.961 ms, p95 13.012 ms, p99 15.865 ms.
- Balance read: p50 6.166 ms, p95 9.593 ms, p99 14.987 ms.
- Product search: p50 4.361 ms, p95 7.812 ms, p99 12.073 ms.
- Pool limit was 10; after the run the API reported 8 idle, 0 acquired, and 8 total connections. Prometheus confirmed the API target was `up`, loaded all 7 alert rules, and queried both pool and stock-conflict series.

The complete raw output is [`../ops/loadtest/api-baseline-local.json`](../ops/loadtest/api-baseline-local.json); rerun instructions are [`../ops/loadtest/README.md`](../ops/loadtest/README.md).

## Interpretation and limits

This verifies authenticated end-to-end API request and transaction paths and that the metrics reach Prometheus. It is not production capacity evidence: it uses one local host, one small dataset, warm caches, one API replica, PostgreSQL 16, and an administrator token. It does not model real users, an external app/database network, larger datasets, provider limits, backups running concurrently, or sustained load. Treat latencies/throughput as a repeatable local baseline only. Configure real SLO thresholds after staging and production-like runs.

Prometheus evaluated the starter rules locally. Notification delivery remains unconfigured until the operator supplies a protected Alertmanager receiver (email, chat, or webhook). The local stack does not configure external email/chat/webhook delivery.
