BEGIN;

DELETE FROM gomarket.role_permissions WHERE permission_key = 'suppliers.manage';
DELETE FROM gomarket.permissions WHERE permission_key = 'suppliers.manage';

COMMIT;
