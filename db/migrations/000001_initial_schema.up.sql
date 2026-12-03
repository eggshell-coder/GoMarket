BEGIN;

CREATE SCHEMA gomarket;
REVOKE ALL ON SCHEMA gomarket FROM PUBLIC;

CREATE TABLE gomarket.organizations (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name TEXT NOT NULL CHECK (length(btrim(name)) > 0),
    currency_code TEXT NOT NULL DEFAULT 'BDT'
        CHECK (currency_code ~ '^[A-Z]{3}$'),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE gomarket.users (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    organization_id BIGINT NOT NULL
        REFERENCES gomarket.organizations(id) ON DELETE RESTRICT,
    email TEXT NOT NULL
        CHECK (length(email) > 0 AND email = lower(btrim(email))),
    password_hash TEXT NOT NULL CHECK (length(password_hash) > 0),
    status TEXT NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'disabled', 'locked')),
    last_login_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (organization_id, id),
    UNIQUE (organization_id, email)
);

CREATE TABLE gomarket.roles (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    role_key TEXT NOT NULL UNIQUE CHECK (role_key ~ '^[a-z][a-z0-9_]*$'),
    display_name TEXT NOT NULL CHECK (length(btrim(display_name)) > 0),
    is_system BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE gomarket.permissions (
    permission_key TEXT PRIMARY KEY
        CHECK (permission_key ~ '^[a-z][a-z0-9_.]*$'),
    description TEXT NOT NULL CHECK (length(btrim(description)) > 0)
);

CREATE TABLE gomarket.role_permissions (
    role_id BIGINT NOT NULL
        REFERENCES gomarket.roles(id) ON DELETE RESTRICT,
    permission_key TEXT NOT NULL
        REFERENCES gomarket.permissions(permission_key) ON DELETE RESTRICT,
    PRIMARY KEY (role_id, permission_key)
);

CREATE TABLE gomarket.user_roles (
    organization_id BIGINT NOT NULL,
    user_id BIGINT NOT NULL,
    role_id BIGINT NOT NULL
        REFERENCES gomarket.roles(id) ON DELETE RESTRICT,
    assigned_by_user_id BIGINT,
    assigned_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (organization_id, user_id, role_id),
    FOREIGN KEY (organization_id, user_id)
        REFERENCES gomarket.users(organization_id, id) ON DELETE RESTRICT,
    FOREIGN KEY (organization_id, assigned_by_user_id)
        REFERENCES gomarket.users(organization_id, id) ON DELETE RESTRICT
);

CREATE TABLE gomarket.warehouses (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    organization_id BIGINT NOT NULL
        REFERENCES gomarket.organizations(id) ON DELETE RESTRICT,
    code TEXT NOT NULL CHECK (code = upper(btrim(code)) AND length(code) > 0),
    name TEXT NOT NULL CHECK (length(btrim(name)) > 0),
    status TEXT NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'archived')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (organization_id, id),
    UNIQUE (organization_id, code)
);

CREATE TABLE gomarket.user_warehouse_scopes (
    organization_id BIGINT NOT NULL,
    user_id BIGINT NOT NULL,
    warehouse_id BIGINT NOT NULL,
    granted_by_user_id BIGINT,
    granted_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (organization_id, user_id, warehouse_id),
    FOREIGN KEY (organization_id, user_id)
        REFERENCES gomarket.users(organization_id, id) ON DELETE RESTRICT,
    FOREIGN KEY (organization_id, warehouse_id)
        REFERENCES gomarket.warehouses(organization_id, id) ON DELETE RESTRICT,
    FOREIGN KEY (organization_id, granted_by_user_id)
        REFERENCES gomarket.users(organization_id, id) ON DELETE RESTRICT
);

CREATE TABLE gomarket.categories (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    organization_id BIGINT NOT NULL
        REFERENCES gomarket.organizations(id) ON DELETE RESTRICT,
    parent_category_id BIGINT,
    name TEXT NOT NULL CHECK (length(btrim(name)) > 0),
    description TEXT,
    status TEXT NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'archived')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (organization_id, id),
    FOREIGN KEY (organization_id, parent_category_id)
        REFERENCES gomarket.categories(organization_id, id) ON DELETE RESTRICT,
    CHECK (parent_category_id IS NULL OR parent_category_id <> id)
);

CREATE TABLE gomarket.products (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    organization_id BIGINT NOT NULL
        REFERENCES gomarket.organizations(id) ON DELETE RESTRICT,
    category_id BIGINT NOT NULL,
    sku TEXT NOT NULL CHECK (length(btrim(sku)) > 0),
    name TEXT NOT NULL CHECK (length(btrim(name)) > 0),
    description TEXT,
    unit_code TEXT NOT NULL DEFAULT 'each'
        CHECK (unit_code IN ('each', 'kg', 'g', 'l', 'ml', 'm', 'cm', 'box')),
    unit_price NUMERIC(12, 2) NOT NULL CHECK (unit_price > 0),
    status TEXT NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'archived')),
    created_by_user_id BIGINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (organization_id, id),
    FOREIGN KEY (organization_id, category_id)
        REFERENCES gomarket.categories(organization_id, id) ON DELETE RESTRICT,
    FOREIGN KEY (organization_id, created_by_user_id)
        REFERENCES gomarket.users(organization_id, id) ON DELETE RESTRICT
);

CREATE TABLE gomarket.suppliers (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    organization_id BIGINT NOT NULL
        REFERENCES gomarket.organizations(id) ON DELETE RESTRICT,
    code TEXT NOT NULL CHECK (code = upper(btrim(code)) AND length(code) > 0),
    name TEXT NOT NULL CHECK (length(btrim(name)) > 0),
    contact_email TEXT,
    contact_phone TEXT,
    status TEXT NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'archived')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (organization_id, id),
    UNIQUE (organization_id, code)
);

CREATE TABLE gomarket.inventory_lots (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    organization_id BIGINT NOT NULL
        REFERENCES gomarket.organizations(id) ON DELETE RESTRICT,
    product_id BIGINT NOT NULL,
    supplier_id BIGINT NOT NULL,
    supplier_lot_code TEXT,
    expires_on DATE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (organization_id, id),
    FOREIGN KEY (organization_id, product_id)
        REFERENCES gomarket.products(organization_id, id) ON DELETE RESTRICT,
    FOREIGN KEY (organization_id, supplier_id)
        REFERENCES gomarket.suppliers(organization_id, id) ON DELETE RESTRICT,
    CHECK (supplier_lot_code IS NULL OR length(btrim(supplier_lot_code)) > 0)
);

CREATE TABLE gomarket.inventory_transactions (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    organization_id BIGINT NOT NULL
        REFERENCES gomarket.organizations(id) ON DELETE RESTRICT,
    warehouse_id BIGINT NOT NULL,
    actor_user_id BIGINT NOT NULL,
    transaction_type TEXT NOT NULL
        CHECK (transaction_type IN ('receipt', 'adjustment')),
    reason TEXT,
    external_reference TEXT,
    idempotency_key TEXT NOT NULL CHECK (length(btrim(idempotency_key)) > 0),
    request_fingerprint BYTEA NOT NULL
        CHECK (octet_length(request_fingerprint) = 32),
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (organization_id, id),
    UNIQUE (organization_id, idempotency_key),
    FOREIGN KEY (organization_id, warehouse_id)
        REFERENCES gomarket.warehouses(organization_id, id) ON DELETE RESTRICT,
    FOREIGN KEY (organization_id, actor_user_id)
        REFERENCES gomarket.users(organization_id, id) ON DELETE RESTRICT,
    CHECK (
        (transaction_type = 'receipt')
        OR (transaction_type = 'adjustment' AND length(btrim(coalesce(reason, ''))) > 0)
    ),
    CHECK (external_reference IS NULL OR length(btrim(external_reference)) > 0)
);

CREATE TABLE gomarket.inventory_movements (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    organization_id BIGINT NOT NULL,
    inventory_transaction_id BIGINT NOT NULL,
    lot_id BIGINT NOT NULL,
    quantity_delta NUMERIC(14, 3) NOT NULL CHECK (quantity_delta <> 0),
    recorded_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (organization_id, inventory_transaction_id, lot_id),
    FOREIGN KEY (organization_id, inventory_transaction_id)
        REFERENCES gomarket.inventory_transactions(organization_id, id) ON DELETE RESTRICT,
    FOREIGN KEY (organization_id, lot_id)
        REFERENCES gomarket.inventory_lots(organization_id, id) ON DELETE RESTRICT
);

CREATE TABLE gomarket.inventory_balances (
    organization_id BIGINT NOT NULL,
    warehouse_id BIGINT NOT NULL,
    lot_id BIGINT NOT NULL,
    quantity_on_hand NUMERIC(14, 3) NOT NULL DEFAULT 0 CHECK (quantity_on_hand >= 0),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (organization_id, warehouse_id, lot_id),
    FOREIGN KEY (organization_id, warehouse_id)
        REFERENCES gomarket.warehouses(organization_id, id) ON DELETE RESTRICT,
    FOREIGN KEY (organization_id, lot_id)
        REFERENCES gomarket.inventory_lots(organization_id, id) ON DELETE RESTRICT
);

CREATE TABLE gomarket.refresh_sessions (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    organization_id BIGINT NOT NULL,
    user_id BIGINT NOT NULL,
    token_hash BYTEA NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
    family_key TEXT NOT NULL CHECK (length(btrim(family_key)) > 0),
    replaced_by_session_id BIGINT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    UNIQUE (organization_id, id),
    FOREIGN KEY (organization_id, user_id)
        REFERENCES gomarket.users(organization_id, id) ON DELETE RESTRICT,
    FOREIGN KEY (organization_id, replaced_by_session_id)
        REFERENCES gomarket.refresh_sessions(organization_id, id) ON DELETE RESTRICT,
    CHECK (expires_at > created_at),
    CHECK (replaced_by_session_id IS NULL OR revoked_at IS NOT NULL)
);

CREATE TABLE gomarket.audit_events (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    organization_id BIGINT NOT NULL
        REFERENCES gomarket.organizations(id) ON DELETE RESTRICT,
    actor_user_id BIGINT,
    action_key TEXT NOT NULL CHECK (length(btrim(action_key)) > 0),
    entity_type TEXT NOT NULL CHECK (length(btrim(entity_type)) > 0),
    entity_id BIGINT,
    request_id TEXT,
    details JSONB NOT NULL DEFAULT '{}'::jsonb
        CHECK (jsonb_typeof(details) = 'object'),
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (organization_id, actor_user_id)
        REFERENCES gomarket.users(organization_id, id) ON DELETE RESTRICT
);

-- Apply each immutable movement to the balance projection in the same transaction.
-- The conditional upsert makes negative-stock checks safe under concurrent writes.
CREATE FUNCTION gomarket.apply_inventory_movement_to_balance()
RETURNS TRIGGER
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, gomarket
AS $$
DECLARE
    v_warehouse_id BIGINT;
    v_transaction_type TEXT;
    v_updated_rows INTEGER;
BEGIN
    SELECT warehouse_id, transaction_type
      INTO v_warehouse_id, v_transaction_type
      FROM gomarket.inventory_transactions
     WHERE organization_id = NEW.organization_id
       AND id = NEW.inventory_transaction_id;

    IF v_transaction_type = 'receipt' AND NEW.quantity_delta <= 0 THEN
        RAISE EXCEPTION 'Receipt movements must add positive stock'
            USING ERRCODE = '23514';
    END IF;

    INSERT INTO gomarket.inventory_balances
        (organization_id, warehouse_id, lot_id, quantity_on_hand, updated_at)
    VALUES
        (NEW.organization_id, v_warehouse_id, NEW.lot_id, NEW.quantity_delta, CURRENT_TIMESTAMP)
    ON CONFLICT (organization_id, warehouse_id, lot_id)
    DO UPDATE SET
        quantity_on_hand = gomarket.inventory_balances.quantity_on_hand
                           + EXCLUDED.quantity_on_hand,
        updated_at = CURRENT_TIMESTAMP
    WHERE gomarket.inventory_balances.quantity_on_hand
          + EXCLUDED.quantity_on_hand >= 0;

    GET DIAGNOSTICS v_updated_rows = ROW_COUNT;
    IF v_updated_rows = 0 THEN
        RAISE EXCEPTION 'Inventory movement would make stock negative'
            USING ERRCODE = '23514';
    END IF;

    RETURN NEW;
END;
$$;

CREATE TRIGGER inventory_movements_apply_balance_trg
AFTER INSERT ON gomarket.inventory_movements
FOR EACH ROW EXECUTE FUNCTION gomarket.apply_inventory_movement_to_balance();

-- Ledger and audit history are append-only for normal application workflows.
CREATE FUNCTION gomarket.reject_append_only_mutation()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    RAISE EXCEPTION 'Rows in %.% are append-only', TG_TABLE_SCHEMA, TG_TABLE_NAME
        USING ERRCODE = '55000';
END;
$$;

CREATE TRIGGER inventory_movements_append_only_trg
BEFORE UPDATE OR DELETE OR TRUNCATE ON gomarket.inventory_movements
FOR EACH STATEMENT EXECUTE FUNCTION gomarket.reject_append_only_mutation();

CREATE TRIGGER audit_events_append_only_trg
BEFORE UPDATE OR DELETE OR TRUNCATE ON gomarket.audit_events
FOR EACH STATEMENT EXECUTE FUNCTION gomarket.reject_append_only_mutation();

CREATE FUNCTION gomarket.touch_updated_at()
RETURNS TRIGGER
LANGUAGE plpgsql
SET search_path = pg_catalog, gomarket
AS $$
BEGIN
    NEW.updated_at = CURRENT_TIMESTAMP;
    RETURN NEW;
END;
$$;

CREATE TRIGGER organizations_touch_updated_at_trg
BEFORE UPDATE ON gomarket.organizations
FOR EACH ROW EXECUTE FUNCTION gomarket.touch_updated_at();
CREATE TRIGGER users_touch_updated_at_trg
BEFORE UPDATE ON gomarket.users
FOR EACH ROW EXECUTE FUNCTION gomarket.touch_updated_at();
CREATE TRIGGER warehouses_touch_updated_at_trg
BEFORE UPDATE ON gomarket.warehouses
FOR EACH ROW EXECUTE FUNCTION gomarket.touch_updated_at();
CREATE TRIGGER categories_touch_updated_at_trg
BEFORE UPDATE ON gomarket.categories
FOR EACH ROW EXECUTE FUNCTION gomarket.touch_updated_at();
CREATE TRIGGER products_touch_updated_at_trg
BEFORE UPDATE ON gomarket.products
FOR EACH ROW EXECUTE FUNCTION gomarket.touch_updated_at();
CREATE TRIGGER suppliers_touch_updated_at_trg
BEFORE UPDATE ON gomarket.suppliers
FOR EACH ROW EXECUTE FUNCTION gomarket.touch_updated_at();

CREATE UNIQUE INDEX categories_org_name_uq
    ON gomarket.categories (organization_id, lower(name));
CREATE INDEX categories_org_parent_idx
    ON gomarket.categories (organization_id, parent_category_id);
CREATE INDEX products_category_idx
    ON gomarket.products (organization_id, category_id);

CREATE UNIQUE INDEX products_org_sku_uq
    ON gomarket.products (organization_id, lower(sku));
CREATE INDEX products_org_status_category_idx
    ON gomarket.products (organization_id, status, category_id, id);
CREATE INDEX products_created_by_idx
    ON gomarket.products (organization_id, created_by_user_id);

CREATE INDEX user_roles_role_idx
    ON gomarket.user_roles (role_id, organization_id, user_id);
CREATE INDEX role_permissions_permission_idx
    ON gomarket.role_permissions (permission_key, role_id);
CREATE INDEX user_roles_assigned_by_idx
    ON gomarket.user_roles (organization_id, assigned_by_user_id);

CREATE INDEX user_warehouse_scopes_warehouse_idx
    ON gomarket.user_warehouse_scopes (organization_id, warehouse_id, user_id);
CREATE INDEX user_warehouse_scopes_granted_by_idx
    ON gomarket.user_warehouse_scopes (organization_id, granted_by_user_id);

CREATE INDEX inventory_lots_product_idx
    ON gomarket.inventory_lots (organization_id, product_id, id);
CREATE INDEX inventory_lots_supplier_idx
    ON gomarket.inventory_lots (organization_id, supplier_id, id);
CREATE INDEX inventory_lots_expiry_idx
    ON gomarket.inventory_lots (organization_id, expires_on)
    WHERE expires_on IS NOT NULL;
CREATE UNIQUE INDEX inventory_lots_supplier_code_uq
    ON gomarket.inventory_lots
        (organization_id, product_id, supplier_id, lower(supplier_lot_code))
    WHERE supplier_lot_code IS NOT NULL;

CREATE INDEX inventory_transactions_warehouse_time_idx
    ON gomarket.inventory_transactions (organization_id, warehouse_id, occurred_at DESC, id DESC);
CREATE INDEX inventory_transactions_actor_idx
    ON gomarket.inventory_transactions (organization_id, actor_user_id, occurred_at DESC);

CREATE INDEX inventory_movements_lot_idx
    ON gomarket.inventory_movements (organization_id, lot_id, id);

CREATE INDEX inventory_balances_lot_idx
    ON gomarket.inventory_balances (organization_id, lot_id, warehouse_id);

CREATE UNIQUE INDEX refresh_sessions_one_active_per_family_uq
    ON gomarket.refresh_sessions (organization_id, family_key)
    WHERE revoked_at IS NULL;
CREATE INDEX refresh_sessions_user_idx
    ON gomarket.refresh_sessions (organization_id, user_id, created_at DESC);
CREATE INDEX refresh_sessions_replaced_by_idx
    ON gomarket.refresh_sessions (organization_id, replaced_by_session_id)
    WHERE replaced_by_session_id IS NOT NULL;

CREATE INDEX audit_events_org_time_idx
    ON gomarket.audit_events (organization_id, occurred_at DESC, id DESC);
CREATE INDEX audit_events_actor_time_idx
    ON gomarket.audit_events (organization_id, actor_user_id, occurred_at DESC)
    WHERE actor_user_id IS NOT NULL;

INSERT INTO gomarket.permissions (permission_key, description) VALUES
    ('profile.read_own', 'Read the authenticated user profile'),
    ('profile.update_own', 'Update the authenticated user profile'),
    ('catalog.product.read', 'Read active product catalog'),
    ('catalog.product.create', 'Create products'),
    ('catalog.product.update', 'Update products'),
    ('catalog.product.archive', 'Archive products'),
    ('catalog.category.read', 'Read categories'),
    ('catalog.category.manage', 'Create and update categories'),
    ('inventory.read', 'Read inventory balances and movements in scope'),
    ('inventory.receive', 'Receive stock into a warehouse'),
    ('inventory.adjust', 'Adjust stock with a reason'),
    ('users.manage', 'Create, disable, and inspect user accounts'),
    ('roles.assign', 'Assign and revoke user roles'),
    ('warehouse_scopes.manage', 'Assign manager warehouse scopes'),
    ('audit.read', 'Read audit events'),
    ('reports.read', 'Read operational reports')
ON CONFLICT (permission_key) DO NOTHING;

INSERT INTO gomarket.roles (role_key, display_name, is_system) VALUES
    ('admin', 'Administrator', TRUE),
    ('manager', 'Manager', TRUE),
    ('normal_user', 'Normal User', TRUE)
ON CONFLICT (role_key) DO NOTHING;

INSERT INTO gomarket.role_permissions (role_id, permission_key)
SELECT r.id, p.permission_key
FROM gomarket.roles AS r
CROSS JOIN gomarket.permissions AS p
WHERE r.role_key = 'admin'
ON CONFLICT DO NOTHING;

INSERT INTO gomarket.role_permissions (role_id, permission_key)
SELECT r.id, p.permission_key
FROM gomarket.roles AS r
JOIN gomarket.permissions AS p
  ON p.permission_key IN (
      'profile.read_own', 'profile.update_own',
      'catalog.product.read', 'catalog.product.create',
      'catalog.product.update', 'catalog.product.archive',
      'catalog.category.read', 'inventory.read', 'inventory.receive',
      'inventory.adjust', 'reports.read'
  )
WHERE r.role_key = 'manager'
ON CONFLICT DO NOTHING;

INSERT INTO gomarket.role_permissions (role_id, permission_key)
SELECT r.id, p.permission_key
FROM gomarket.roles AS r
JOIN gomarket.permissions AS p
  ON p.permission_key IN (
      'profile.read_own', 'profile.update_own',
      'catalog.product.read', 'catalog.category.read'
  )
WHERE r.role_key = 'normal_user'
ON CONFLICT DO NOTHING;

COMMIT;
