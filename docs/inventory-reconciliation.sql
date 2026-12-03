-- Read-only consistency check: ledger sum must equal the maintained projection.
-- Empty results mean every recorded lot balance reconciles.
WITH ledger_totals AS (
    SELECT
        t.organization_id,
        t.warehouse_id,
        m.lot_id,
        SUM(m.quantity_delta) AS ledger_quantity
    FROM gomarket.inventory_movements AS m
    JOIN gomarket.inventory_transactions AS t
      ON t.organization_id = m.organization_id
     AND t.id = m.inventory_transaction_id
    GROUP BY t.organization_id, t.warehouse_id, m.lot_id
), comparison AS (
    SELECT
        COALESCE(l.organization_id, b.organization_id) AS organization_id,
        COALESCE(l.warehouse_id, b.warehouse_id) AS warehouse_id,
        COALESCE(l.lot_id, b.lot_id) AS lot_id,
        COALESCE(l.ledger_quantity, 0::numeric) AS ledger_quantity,
        COALESCE(b.quantity_on_hand, 0::numeric) AS projected_quantity
    FROM ledger_totals AS l
    FULL OUTER JOIN gomarket.inventory_balances AS b
      ON b.organization_id = l.organization_id
     AND b.warehouse_id = l.warehouse_id
     AND b.lot_id = l.lot_id
)
SELECT organization_id, warehouse_id, lot_id, ledger_quantity, projected_quantity
FROM comparison
WHERE ledger_quantity <> projected_quantity
ORDER BY organization_id, warehouse_id, lot_id;
