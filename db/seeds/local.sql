-- Local development seed only. This does not create users or admin privileges.
BEGIN;

INSERT INTO gomarket.organizations (name, currency_code)
SELECT 'GoMarket Demo', 'BDT'
WHERE NOT EXISTS (
    SELECT 1
    FROM gomarket.organizations
    WHERE lower(name) = lower('GoMarket Demo')
);

INSERT INTO gomarket.warehouses (organization_id, code, name)
SELECT id, 'MAIN', 'Main Warehouse'
FROM gomarket.organizations
WHERE lower(name) = lower('GoMarket Demo')
ON CONFLICT (organization_id, code) DO NOTHING;

COMMIT;
