BEGIN;

INSERT INTO gomarket.categories (organization_id, name)
SELECT id, 'Load Test Category'
FROM gomarket.organizations
WHERE lower(name) = lower('GoMarket Demo')
  AND NOT EXISTS (
    SELECT 1 FROM gomarket.categories c
    WHERE c.organization_id = gomarket.organizations.id AND c.name = 'Load Test Category'
  );

INSERT INTO gomarket.products (organization_id, category_id, sku, name, unit_price, created_by_user_id)
SELECT o.id, c.id, 'LOAD-0001', 'Load Test Product', 1.00, u.id
FROM gomarket.organizations o
JOIN gomarket.categories c ON c.organization_id = o.id AND c.name = 'Load Test Category'
JOIN gomarket.users u ON u.organization_id = o.id AND u.email = 'load-admin@gomarket.invalid'
WHERE lower(o.name) = lower('GoMarket Demo')
  AND NOT EXISTS (
    SELECT 1 FROM gomarket.products existing
    WHERE existing.organization_id = o.id AND lower(existing.sku) = lower('LOAD-0001')
  );

INSERT INTO gomarket.suppliers (organization_id, code, name)
SELECT id, 'LOAD-SUP-01', 'Load Test Supplier'
FROM gomarket.organizations
WHERE lower(name) = lower('GoMarket Demo')
ON CONFLICT (organization_id, code) DO NOTHING;

COMMIT;
