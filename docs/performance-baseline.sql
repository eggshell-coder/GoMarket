-- Run only against a disposable PostgreSQL database. This commits synthetic
-- rows for subsequent pgbench runs. Drop the disposable database afterward;
-- do not use production or the retained development database for this exercise.
\set ON_ERROR_STOP on
BEGIN;
SET LOCAL statement_timeout = '60s';

-- Exercise the functional prefix indexes using a predictable, selective OR.
INSERT INTO gomarket.products
    (organization_id, category_id, sku, name, unit_price, created_by_user_id)
SELECT 1,
       1,
       CASE WHEN n % 997 = 0
            THEN 'BENCHMARK-SKU-' || lpad(n::text, 6, '0')
            ELSE 'PERF-SKU-' || lpad(n::text, 6, '0') END,
       CASE WHEN n % 1000 = 0
            THEN 'Benchmark Name ' || lpad(n::text, 6, '0')
            ELSE 'Synthetic Product ' || lpad(n::text, 6, '0') END,
       1.00,
       1
FROM generate_series(1, 20000) AS n;
ANALYZE gomarket.products;

EXPLAIN (ANALYZE, BUFFERS, SUMMARY)
SELECT p.id, p.category_id, p.sku, p.name, p.unit_price
FROM gomarket.products AS p
WHERE p.organization_id = 1
  AND p.status = 'active'
  AND (lower(p.name) LIKE 'benchmark%' OR lower(p.sku) LIKE 'benchmark%')
ORDER BY lower(p.name), p.id
LIMIT 50;

-- Exercise organization-scoped email prefix lookup and stable ordering.
INSERT INTO gomarket.users (organization_id, email, password_hash, status)
SELECT 1,
       CASE WHEN n % 1000 = 0
            THEN 'benchmark-user-099' || lpad(n::text, 6, '0') || '@example.test'
            ELSE 'synthetic-user-' || lpad(n::text, 6, '0') || '@example.test' END,
       'non-login-performance-fixture',
       'active'
FROM generate_series(1, 10000) AS n;
ANALYZE gomarket.users;

EXPLAIN (ANALYZE, BUFFERS, SUMMARY)
SELECT id, email, status, created_at
FROM gomarket.users
WHERE organization_id = 1
  AND status = 'active'
  AND email LIKE 'benchmark-user-099%' ESCAPE '\'
ORDER BY lower(email), id
LIMIT 50 OFFSET 0;

-- Exercise the organization/action/entity/actor audit filter access path.
INSERT INTO gomarket.audit_events
    (organization_id, actor_user_id, action_key, entity_type, entity_id, details)
SELECT 1,
       1,
       CASE WHEN n % 1000 = 0 THEN 'benchmark.event' ELSE 'noise.event' END,
       CASE WHEN n % 1000 = 0 THEN 'inventory_transaction' ELSE 'user' END,
       n,
       jsonb_build_object('fixture', true)
FROM generate_series(1, 30000) AS n;
ANALYZE gomarket.audit_events;

EXPLAIN (ANALYZE, BUFFERS, SUMMARY)
SELECT id, actor_user_id, action_key, entity_type, entity_id, occurred_at
FROM gomarket.audit_events
WHERE organization_id = 1
  AND action_key = 'benchmark.event'
  AND entity_type = 'inventory_transaction'
  AND actor_user_id = 1
ORDER BY id DESC
LIMIT 50;

-- Seed a bounded warehouse lot/movement read workload, using the same trigger
-- that maintains production balances so the copy reconciles before load tests.
WITH fixture_products AS (
    SELECT id, row_number() OVER (ORDER BY id) AS sequence
    FROM gomarket.products
    WHERE organization_id = 1 AND sku LIKE 'PERF-SKU-%'
    ORDER BY id
    LIMIT 500
)
INSERT INTO gomarket.inventory_lots
    (organization_id, product_id, supplier_id, supplier_lot_code)
SELECT 1, id, 1, 'PERF-LOT-' || lpad(sequence::text, 5, '0')
FROM fixture_products;

INSERT INTO gomarket.inventory_transactions
    (organization_id, warehouse_id, actor_user_id, transaction_type,
     external_reference, idempotency_key, request_fingerprint)
SELECT 1, 1, 1, 'receipt', 'performance fixture',
       'perf-receipt-' || right(supplier_lot_code, 5), decode(repeat('ab', 32), 'hex')
FROM gomarket.inventory_lots
WHERE organization_id = 1 AND supplier_lot_code LIKE 'PERF-LOT-%';

INSERT INTO gomarket.inventory_movements
    (organization_id, inventory_transaction_id, lot_id, quantity_delta)
SELECT 1, t.id, l.id, 10.000
FROM gomarket.inventory_lots AS l
JOIN gomarket.inventory_transactions AS t
  ON t.organization_id = l.organization_id
 AND t.idempotency_key = 'perf-receipt-' || right(l.supplier_lot_code, 5)
WHERE l.organization_id = 1 AND l.supplier_lot_code LIKE 'PERF-LOT-%';

INSERT INTO gomarket.audit_events
    (organization_id, actor_user_id, action_key, entity_type, entity_id, details)
SELECT 1, 1, 'inventory.received', 'inventory_transaction', id,
       jsonb_build_object('fixture', true)
FROM gomarket.inventory_transactions
WHERE organization_id = 1 AND idempotency_key LIKE 'perf-receipt-%';

ANALYZE gomarket.inventory_balances;
ANALYZE gomarket.inventory_movements;
ANALYZE gomarket.inventory_transactions;
ANALYZE gomarket.inventory_lots;

EXPLAIN (ANALYZE, BUFFERS, SUMMARY)
SELECT b.warehouse_id, l.id, p.id, p.sku, p.name, l.supplier_id,
       s.name, l.supplier_lot_code, l.expires_on::text,
       b.quantity_on_hand::text, p.unit_code
FROM gomarket.inventory_balances AS b
JOIN gomarket.inventory_lots AS l
  ON l.organization_id = b.organization_id AND l.id = b.lot_id
JOIN gomarket.products AS p
  ON p.organization_id = l.organization_id AND p.id = l.product_id
JOIN gomarket.suppliers AS s
  ON s.organization_id = l.organization_id AND s.id = l.supplier_id
WHERE b.organization_id = 1 AND b.warehouse_id = 1 AND b.quantity_on_hand > 0
ORDER BY p.name, l.expires_on NULLS LAST, l.id
LIMIT 50;

EXPLAIN (ANALYZE, BUFFERS, SUMMARY)
SELECT m.id, t.id, t.transaction_type, t.warehouse_id, l.id, p.id,
       p.sku, p.name, s.name, l.supplier_lot_code, m.quantity_delta::text,
       t.reason, t.external_reference, t.actor_user_id, t.occurred_at
FROM gomarket.inventory_movements AS m
JOIN gomarket.inventory_transactions AS t
  ON t.organization_id = m.organization_id AND t.id = m.inventory_transaction_id
JOIN gomarket.inventory_lots AS l
  ON l.organization_id = m.organization_id AND l.id = m.lot_id
JOIN gomarket.products AS p
  ON p.organization_id = l.organization_id AND p.id = l.product_id
JOIN gomarket.suppliers AS s
  ON s.organization_id = l.organization_id AND s.id = l.supplier_id
WHERE m.organization_id = 1 AND t.warehouse_id = 1
ORDER BY t.occurred_at DESC, m.id DESC
LIMIT 50;

COMMIT;
