BEGIN;

-- Insert a zero projection row before applying the delta. Inserting a negative
-- delta directly into a CHECK(quantity_on_hand >= 0) column fails before
-- PostgreSQL can consider its ON CONFLICT update branch.
CREATE OR REPLACE FUNCTION gomarket.apply_inventory_movement_to_balance()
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
        (NEW.organization_id, v_warehouse_id, NEW.lot_id, 0, CURRENT_TIMESTAMP)
    ON CONFLICT (organization_id, warehouse_id, lot_id) DO NOTHING;

    UPDATE gomarket.inventory_balances
       SET quantity_on_hand = quantity_on_hand + NEW.quantity_delta,
           updated_at = CURRENT_TIMESTAMP
     WHERE organization_id = NEW.organization_id
       AND warehouse_id = v_warehouse_id
       AND lot_id = NEW.lot_id
       AND quantity_on_hand + NEW.quantity_delta >= 0;

    GET DIAGNOSTICS v_updated_rows = ROW_COUNT;
    IF v_updated_rows = 0 THEN
        RAISE EXCEPTION 'Inventory movement would make stock negative'
            USING ERRCODE = '23514';
    END IF;

    RETURN NEW;
END;
$$;

COMMIT;
