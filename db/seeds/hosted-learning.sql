-- One-time learning environment seed for a fresh hosted GoMarket database.
-- Creates only the tenant and its primary warehouse; no users or credentials.
BEGIN;

INSERT INTO gomarket.organizations (name, currency_code)
SELECT 'GoMarket Learning', 'BDT'
WHERE NOT EXISTS (
    SELECT 1
    FROM gomarket.organizations
    WHERE lower(name) = lower('GoMarket Learning')
);

INSERT INTO gomarket.warehouses (organization_id, code, name)
SELECT id, 'MAIN', 'Main Warehouse'
FROM gomarket.organizations
WHERE lower(name) = lower('GoMarket Learning')
ON CONFLICT (organization_id, code) DO NOTHING;

COMMIT;
