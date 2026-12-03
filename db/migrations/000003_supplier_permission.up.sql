BEGIN;

INSERT INTO gomarket.permissions (permission_key, description)
VALUES ('suppliers.manage', 'Create and maintain supplier records')
ON CONFLICT (permission_key) DO NOTHING;

INSERT INTO gomarket.role_permissions (role_id, permission_key)
SELECT id, 'suppliers.manage'
FROM gomarket.roles
WHERE role_key = 'admin'
ON CONFLICT DO NOTHING;

COMMIT;
