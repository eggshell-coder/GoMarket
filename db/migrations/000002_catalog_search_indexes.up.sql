BEGIN;

CREATE INDEX products_org_name_prefix_idx
    ON gomarket.products (organization_id, lower(name) text_pattern_ops)
    WHERE status = 'active';

CREATE INDEX products_org_sku_prefix_idx
    ON gomarket.products (organization_id, lower(sku) text_pattern_ops)
    WHERE status = 'active';

COMMIT;
