import { randomUUID } from "node:crypto";
import { performance } from "node:perf_hooks";

const baseURL = (process.env.GOMARKET_API_URL ?? "http://127.0.0.1:18080").replace(/\/$/, "");
const email = process.env.GOMARKET_LOAD_EMAIL ?? "load-admin@gomarket.invalid";
const password = process.env.GOMARKET_LOAD_PASSWORD ?? "LoadTest-Only-Admin-2026!";
const workers = positiveInteger("GOMARKET_LOAD_WORKERS", 8);
const iterations = positiveInteger("GOMARKET_LOAD_ITERATIONS", 20);
const warehouseID = positiveInteger("GOMARKET_LOAD_WAREHOUSE_ID", 1);
const productID = positiveInteger("GOMARKET_LOAD_PRODUCT_ID", 1);
const supplierID = positiveInteger("GOMARKET_LOAD_SUPPLIER_ID", 1);
const measurements = [];
let failureCount = 0;

function positiveInteger(name, fallback) {
  const parsed = Number.parseInt(process.env[name] ?? String(fallback), 10);
  if (!Number.isSafeInteger(parsed) || parsed < 1) throw new Error(`${name} must be a positive safe integer`);
  return parsed;
}

async function request(name, path, { method = "GET", token, body, idempotencyKey } = {}) {
  const started = performance.now();
  try {
    const response = await fetch(`${baseURL}${path}`, {
      method,
      headers: {
        ...(body ? { "content-type": "application/json" } : {}),
        ...(token ? { authorization: `Bearer ${token}` } : {}),
        ...(idempotencyKey ? { "Idempotency-Key": idempotencyKey } : {}),
      },
      body: body ? JSON.stringify(body) : undefined,
    });
    const text = await response.text();
    let payload;
    try { payload = text ? JSON.parse(text) : null; } catch { payload = text; }
    measurements.push({ name, durationMs: performance.now() - started, status: response.status });
    return { response, payload };
  } catch (error) {
    measurements.push({ name, durationMs: performance.now() - started, status: 0 });
    failureCount++;
    throw error;
  }
}

function requireStatus(result, expected, label) {
  if (result.response.status !== expected) {
    failureCount++;
    throw new Error(`${label}: HTTP ${result.response.status}; expected ${expected}; response=${JSON.stringify(result.payload)}`);
  }
  return result.payload;
}

async function metrics(token) {
  const login = requireStatus(await request("login", "/api/v1/auth/login", {
    method: "POST", body: { email, password },
  }), 200, "admin login");
  if (!login.access_token) throw new Error("login response did not contain access_token");
  token = login.access_token;

  const profile = requireStatus(await request("authenticated_profile", "/api/v1/users/me", { token }), 200, "profile read");
  if (!profile.id) throw new Error("authenticated profile has no user ID");

  const started = Date.now();
  const jobs = Array.from({ length: workers }, (_, worker) => (async () => {
    for (let iteration = 0; iteration < iterations; iteration++) {
      const key = `load-${worker}-${iteration}-${randomUUID()}`;
      const receipt = requireStatus(await request("inventory_receipt", "/api/v1/inventory/receipts", {
        method: "POST", token, idempotencyKey: `${key}-receipt`,
        body: {
          warehouse_id: warehouseID, product_id: productID, supplier_id: supplierID,
          quantity: "1.000", supplier_lot_code: `${worker}-${iteration}-${randomUUID()}`,
          external_reference: "GoMarket disposable authenticated load run",
        },
      }), 201, "receipt write");

      const movements = requireStatus(await request("movement_history", `/api/v1/inventory/movements?warehouse_id=${warehouseID}&limit=100`, { token }), 200, "movement read");
      const receiptMovement = movements.items?.find((item) => item.id === receipt.movement_id);
      if (!receiptMovement?.lot_id) throw new Error(`could not resolve lot for movement ${receipt.movement_id}; reduce workers/iterations per pass`);

      requireStatus(await request("inventory_adjustment", "/api/v1/inventory/adjustments", {
        method: "POST", token, idempotencyKey: `${key}-adjustment`,
        body: {
          warehouse_id: warehouseID, lot_id: receiptMovement.lot_id,
          delta: "-0.100", reason: "Authenticated load-test consumption",
        },
      }), 201, "adjustment write");

      const balances = requireStatus(await request("inventory_balances", `/api/v1/inventory/balances?warehouse_id=${warehouseID}`, { token }), 200, "balance read");
      const balance = balances.items?.find((item) => item.lot_id === receiptMovement.lot_id);
      if (balance?.quantity_on_hand !== "0.900") throw new Error(`lot ${receiptMovement.lot_id} balance=${balance?.quantity_on_hand}; expected 0.900`);

      requireStatus(await request("product_search", "/api/v1/products?page=1&per_page=25&q=LOAD", { token }), 200, "product search");
    }
  })());
  await Promise.all(jobs);

  const probeKey = `load-probe-${randomUUID()}`;
  const probeReceipt = requireStatus(await request("conflict_probe_receipt", "/api/v1/inventory/receipts", {
    method: "POST", token, idempotencyKey: `${probeKey}-receipt`,
    body: { warehouse_id: warehouseID, product_id: productID, supplier_id: supplierID, quantity: "1.000", supplier_lot_code: `probe-${randomUUID()}` },
  }), 201, "conflict probe receipt");
  const probeMovements = requireStatus(await request("conflict_probe_movement_lookup", `/api/v1/inventory/movements?warehouse_id=${warehouseID}&limit=100`, { token }), 200, "conflict probe movement lookup");
  const probeLot = probeMovements.items?.find((item) => item.id === probeReceipt.movement_id)?.lot_id;
  if (!probeLot) throw new Error("could not find the conflict probe lot");
  const stockConflict = await request("expected_stock_conflict", "/api/v1/inventory/adjustments", {
    method: "POST", token, idempotencyKey: `${probeKey}-negative`,
    body: { warehouse_id: warehouseID, lot_id: probeLot, delta: "-2.000", reason: "Expected load-test insufficient-stock probe" },
  });
  requireStatus(stockConflict, 409, "expected insufficient-stock conflict");
  if (stockConflict.payload?.error?.code !== "insufficient_stock") throw new Error("expected insufficient_stock response code");

  const mismatch = await request("expected_idempotency_conflict", "/api/v1/inventory/receipts", {
    method: "POST", token, idempotencyKey: `${probeKey}-receipt`,
    body: { warehouse_id: warehouseID, product_id: productID, supplier_id: supplierID, quantity: "2.000", supplier_lot_code: `probe-${randomUUID()}` },
  });
  requireStatus(mismatch, 409, "expected idempotency mismatch conflict");
  if (mismatch.payload?.error?.code !== "idempotency_key_conflict") throw new Error("expected idempotency_key_conflict response code");

  const scrape = requireStatus(await request("metrics_scrape", "/metrics"), 200, "metrics scrape");
  const text = scrape;
  for (const metric of ["gomarket_db_pool_connections", "gomarket_db_pool_empty_acquire_total", "gomarket_db_pool_empty_acquire_wait_seconds_total", "gomarket_stock_conflicts_total", "gomarket_inventory_conflicts_total"]) {
    if (!text.includes(metric)) throw new Error(`metrics scrape did not include ${metric}`);
  }

  const statuses = Object.groupBy(measurements, (item) => item.status);
  const summaries = Object.groupBy(measurements, (item) => item.name);
  const endpoints = Object.fromEntries(Object.entries(summaries).map(([name, items]) => [name, {
    requests: items.length,
    p50_ms: percentile(items.map((item) => item.durationMs), 0.50),
    p95_ms: percentile(items.map((item) => item.durationMs), 0.95),
    p99_ms: percentile(items.map((item) => item.durationMs), 0.99),
    statuses: Object.fromEntries(Object.entries(Object.groupBy(items, (item) => item.status)).map(([code, values]) => [code, values.length])),
  }]));
  console.log(JSON.stringify({
    authenticated_user_id: profile.id,
    workers,
    iterations_per_worker: iterations,
    total_duration_seconds: Number(((Date.now() - started) / 1000).toFixed(3)),
    workflow_transactions: workers * iterations,
    total_http_requests: measurements.length,
    failures: failureCount,
    statuses: Object.fromEntries(Object.entries(statuses).map(([code, items]) => [code, items.length])),
    expected_probes: { insufficient_stock: 1, idempotency_payload_mismatch: 1 },
    endpoints,
    metrics_excerpt: text.split("\n").filter((line) => /^(gomarket_db_pool_connections|gomarket_db_pool_empty_acquire_total|gomarket_db_pool_empty_acquire_wait_seconds_total|gomarket_stock_conflicts_total|gomarket_inventory_conflicts_total)/.test(line)),
  }, null, 2));
}

function percentile(values, quantile) {
  const sorted = [...values].sort((a, b) => a - b);
  return Number(sorted[Math.min(sorted.length - 1, Math.ceil(quantile * sorted.length) - 1)].toFixed(3));
}

metrics().catch((error) => {
  console.error(error);
  process.exitCode = 1;
});
