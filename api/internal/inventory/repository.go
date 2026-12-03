package inventory

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type repository struct{ pool *pgxpool.Pool }

func newRepository(pool *pgxpool.Pool) *repository { return &repository{pool: pool} }

func (r *repository) listSuppliers(ctx context.Context, org int64) ([]Supplier, error) {
	rows, err := r.pool.Query(ctx, `SELECT id,code,name,contact_email,contact_phone,status FROM gomarket.suppliers WHERE organization_id=$1 AND status='active' ORDER BY lower(name),id`, org)
	if err != nil {
		return nil, fmt.Errorf("list suppliers: %w", err)
	}
	defer rows.Close()
	items := make([]Supplier, 0)
	for rows.Next() {
		var i Supplier
		if err := rows.Scan(&i.ID, &i.Code, &i.Name, &i.ContactEmail, &i.ContactPhone, &i.Status); err != nil {
			return nil, err
		}
		items = append(items, i)
	}
	return items, rows.Err()
}
func (r *repository) listWarehouses(ctx context.Context, p Principal) ([]Warehouse, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT w.id, w.code, w.name
		FROM gomarket.warehouses AS w
		WHERE w.organization_id = $1 AND w.status = 'active'
		  AND (EXISTS (
			SELECT 1 FROM gomarket.user_roles AS ur
			JOIN gomarket.roles AS role ON role.id = ur.role_id
			WHERE ur.organization_id = $1 AND ur.user_id = $2 AND role.role_key = 'admin'
		  ) OR EXISTS (
			SELECT 1 FROM gomarket.user_warehouse_scopes AS scope
			WHERE scope.organization_id = $1 AND scope.user_id = $2 AND scope.warehouse_id = w.id
		  ))
		ORDER BY w.code, w.id`, p.OrganizationID, p.UserID)
	if err != nil {
		return nil, fmt.Errorf("list authorized warehouses: %w", err)
	}
	defer rows.Close()
	items := make([]Warehouse, 0)
	for rows.Next() {
		var item Warehouse
		if err := rows.Scan(&item.ID, &item.Code, &item.Name); err != nil {
			return nil, fmt.Errorf("scan warehouse: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate warehouses: %w", err)
	}
	return items, nil
}
func (r *repository) createSupplier(ctx context.Context, p Principal, in SupplierInput) (Supplier, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Supplier{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var item Supplier
	err = tx.QueryRow(ctx, `INSERT INTO gomarket.suppliers(organization_id,code,name,contact_email,contact_phone) VALUES($1,$2,$3,$4,$5) RETURNING id,code,name,contact_email,contact_phone,status`, p.OrganizationID, in.Code, in.Name, in.ContactEmail, in.ContactPhone).Scan(&item.ID, &item.Code, &item.Name, &item.ContactEmail, &item.ContactPhone, &item.Status)
	if err != nil {
		if uniqueViolation(err) {
			return Supplier{}, ErrConflict
		}
		return Supplier{}, fmt.Errorf("create supplier: %w", err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO gomarket.audit_events(organization_id,actor_user_id,action_key,entity_type,entity_id,request_id,details) VALUES($1,$2,'supplier.created','supplier',$3,$4,jsonb_build_object('code',$5::text,'name',$6::text))`, p.OrganizationID, p.UserID, item.ID, p.RequestID, item.Code, item.Name); err != nil {
		return Supplier{}, fmt.Errorf("audit supplier creation: %w", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return Supplier{}, fmt.Errorf("commit supplier creation: %w", err)
	}
	return item, nil
}

func (r *repository) receive(ctx context.Context, p Principal, in ReceiveInput, fp []byte) (OperationResult, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return OperationResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockIdempotency(ctx, tx, p.OrganizationID, in.IdempotencyKey); err != nil {
		return OperationResult{}, err
	}
	if prior, err := replay(ctx, tx, p.OrganizationID, in.IdempotencyKey, fp); err != nil || prior != nil {
		if err != nil {
			return OperationResult{}, err
		}
		prior.IdempotentReplay = true
		return *prior, tx.Commit(ctx)
	}
	if err := requireWarehouseScope(ctx, tx, p, in.WarehouseID); err != nil {
		return OperationResult{}, err
	}
	var productOK bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM gomarket.products WHERE organization_id=$1 AND id=$2 AND status='active')`, p.OrganizationID, in.ProductID).Scan(&productOK)
	if err != nil {
		return OperationResult{}, err
	}
	if !productOK {
		return OperationResult{}, ErrNotFound
	}
	var supplierOK bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM gomarket.suppliers WHERE organization_id=$1 AND id=$2 AND status='active')`, p.OrganizationID, in.SupplierID).Scan(&supplierOK)
	if err != nil {
		return OperationResult{}, err
	}
	if !supplierOK {
		return OperationResult{}, ErrNotFound
	}
	var transactionID, lotID, movementID int64
	err = tx.QueryRow(ctx, `INSERT INTO gomarket.inventory_transactions(organization_id,warehouse_id,actor_user_id,transaction_type,external_reference,idempotency_key,request_fingerprint) VALUES($1,$2,$3,'receipt',NULLIF($4,''),$5,$6) RETURNING id`, p.OrganizationID, in.WarehouseID, p.UserID, in.ExternalReference, in.IdempotencyKey, fp).Scan(&transactionID)
	if err != nil {
		return OperationResult{}, mapInsertError(err)
	}
	err = tx.QueryRow(ctx, `INSERT INTO gomarket.inventory_lots(organization_id,product_id,supplier_id,supplier_lot_code,expires_on) VALUES($1,$2,$3,NULLIF($4,''),NULLIF($5,'')::date) RETURNING id`, p.OrganizationID, in.ProductID, in.SupplierID, in.SupplierLotCode, in.ExpiryDate).Scan(&lotID)
	if err != nil {
		if uniqueViolation(err) {
			return OperationResult{}, ErrConflict
		}
		return OperationResult{}, fmt.Errorf("create inventory lot: %w", err)
	}
	err = tx.QueryRow(ctx, `INSERT INTO gomarket.inventory_movements(organization_id,inventory_transaction_id,lot_id,quantity_delta) VALUES($1,$2,$3,$4::numeric) RETURNING id`, p.OrganizationID, transactionID, lotID, in.Quantity).Scan(&movementID)
	if err != nil {
		return OperationResult{}, fmt.Errorf("record receipt movement: %w", err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO gomarket.audit_events(organization_id,actor_user_id,action_key,entity_type,entity_id,request_id,details) VALUES($1,$2,'inventory.received','inventory_transaction',$3,$4,jsonb_build_object('warehouse_id',$5::bigint,'lot_id',$6::bigint,'quantity',$7::text))`, p.OrganizationID, p.UserID, transactionID, p.RequestID, in.WarehouseID, lotID, in.Quantity); err != nil {
		return OperationResult{}, fmt.Errorf("audit receipt: %w", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return OperationResult{}, fmt.Errorf("commit receipt: %w", err)
	}
	return OperationResult{TransactionID: transactionID, MovementID: movementID}, nil
}
func (r *repository) adjust(ctx context.Context, p Principal, in AdjustInput, fp []byte) (OperationResult, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return OperationResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockIdempotency(ctx, tx, p.OrganizationID, in.IdempotencyKey); err != nil {
		return OperationResult{}, err
	}
	if prior, err := replay(ctx, tx, p.OrganizationID, in.IdempotencyKey, fp); err != nil || prior != nil {
		if err != nil {
			return OperationResult{}, err
		}
		prior.IdempotentReplay = true
		return *prior, tx.Commit(ctx)
	}
	if err := requireWarehouseScope(ctx, tx, p, in.WarehouseID); err != nil {
		return OperationResult{}, err
	}
	var active bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM gomarket.inventory_lots l JOIN gomarket.products pr ON pr.organization_id=l.organization_id AND pr.id=l.product_id WHERE l.organization_id=$1 AND l.id=$2 AND pr.status='active')`, p.OrganizationID, in.LotID).Scan(&active)
	if err != nil {
		return OperationResult{}, err
	}
	if !active {
		return OperationResult{}, ErrNotFound
	}
	var transactionID, movementID int64
	err = tx.QueryRow(ctx, `INSERT INTO gomarket.inventory_transactions(organization_id,warehouse_id,actor_user_id,transaction_type,reason,idempotency_key,request_fingerprint) VALUES($1,$2,$3,'adjustment',$4,$5,$6) RETURNING id`, p.OrganizationID, in.WarehouseID, p.UserID, in.Reason, in.IdempotencyKey, fp).Scan(&transactionID)
	if err != nil {
		return OperationResult{}, mapInsertError(err)
	}
	err = tx.QueryRow(ctx, `INSERT INTO gomarket.inventory_movements(organization_id,inventory_transaction_id,lot_id,quantity_delta) VALUES($1,$2,$3,$4::numeric) RETURNING id`, p.OrganizationID, transactionID, in.LotID, in.Delta).Scan(&movementID)
	if err != nil {
		if checkConstraint(err) {
			return OperationResult{}, ErrInsufficientStock
		}
		return OperationResult{}, fmt.Errorf("record adjustment movement: %w", err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO gomarket.audit_events(organization_id,actor_user_id,action_key,entity_type,entity_id,request_id,details) VALUES($1,$2,'inventory.adjusted','inventory_transaction',$3,$4,jsonb_build_object('warehouse_id',$5::bigint,'lot_id',$6::bigint,'delta',$7::text,'reason',$8::text))`, p.OrganizationID, p.UserID, transactionID, p.RequestID, in.WarehouseID, in.LotID, in.Delta, in.Reason); err != nil {
		return OperationResult{}, fmt.Errorf("audit adjustment: %w", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return OperationResult{}, fmt.Errorf("commit adjustment: %w", err)
	}
	return OperationResult{TransactionID: transactionID, MovementID: movementID}, nil
}
func lockIdempotency(ctx context.Context, tx pgx.Tx, org int64, key string) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1::bigint::text || ':' || $2,0))`, org, key)
	return err
}
func replay(ctx context.Context, tx pgx.Tx, org int64, key string, fp []byte) (*OperationResult, error) {
	var result OperationResult
	var stored []byte
	err := tx.QueryRow(ctx, `SELECT t.id,m.id,t.request_fingerprint FROM gomarket.inventory_transactions t JOIN gomarket.inventory_movements m ON m.organization_id=t.organization_id AND m.inventory_transaction_id=t.id WHERE t.organization_id=$1 AND t.idempotency_key=$2 ORDER BY m.id LIMIT 1`, org, key).Scan(&result.TransactionID, &result.MovementID, &stored)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !equalBytes(stored, fp) {
		return nil, ErrIdempotencyConflict
	}
	return &result, nil
}
func requireWarehouseScope(ctx context.Context, tx pgx.Tx, p Principal, warehouseID int64) error {
	var allowed bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM gomarket.warehouses w WHERE w.organization_id=$1 AND w.id=$2 AND w.status='active' AND (EXISTS(SELECT 1 FROM gomarket.user_roles ur JOIN gomarket.roles r ON r.id=ur.role_id WHERE ur.organization_id=$1 AND ur.user_id=$3 AND r.role_key='admin') OR EXISTS(SELECT 1 FROM gomarket.user_warehouse_scopes s WHERE s.organization_id=$1 AND s.user_id=$3 AND s.warehouse_id=$2)))`, p.OrganizationID, warehouseID, p.UserID).Scan(&allowed)
	if err != nil {
		return fmt.Errorf("check warehouse scope: %w", err)
	}
	if !allowed {
		return ErrNotFound
	}
	return nil
}
func (r *repository) listBalances(ctx context.Context, p Principal, warehouseID int64) ([]Balance, error) {
	if err := r.checkReadScope(ctx, p, warehouseID); err != nil {
		return nil, err
	}
	rows, err := r.pool.Query(ctx, `SELECT b.warehouse_id,l.id,pr.id,pr.sku,pr.name,l.supplier_id,s.name,l.supplier_lot_code,l.expires_on::text,b.quantity_on_hand::text,pr.unit_code FROM gomarket.inventory_balances b JOIN gomarket.inventory_lots l ON l.organization_id=b.organization_id AND l.id=b.lot_id JOIN gomarket.products pr ON pr.organization_id=l.organization_id AND pr.id=l.product_id JOIN gomarket.suppliers s ON s.organization_id=l.organization_id AND s.id=l.supplier_id WHERE b.organization_id=$1 AND b.warehouse_id=$2 AND b.quantity_on_hand>0 ORDER BY pr.name,l.expires_on NULLS LAST,l.id`, p.OrganizationID, warehouseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]Balance, 0)
	for rows.Next() {
		var x Balance
		if err := rows.Scan(&x.WarehouseID, &x.LotID, &x.ProductID, &x.SKU, &x.ProductName, &x.SupplierID, &x.SupplierName, &x.SupplierLotCode, &x.ExpiryDate, &x.Quantity, &x.UnitCode); err != nil {
			return nil, err
		}
		items = append(items, x)
	}
	return items, rows.Err()
}
func (r *repository) listMovements(ctx context.Context, p Principal, warehouseID int64, limit int) ([]Movement, error) {
	if err := r.checkReadScope(ctx, p, warehouseID); err != nil {
		return nil, err
	}
	rows, err := r.pool.Query(ctx, `SELECT m.id,t.id,t.transaction_type,t.warehouse_id,l.id,pr.id,pr.sku,pr.name,s.name,l.supplier_lot_code,m.quantity_delta::text,t.reason,t.external_reference,t.actor_user_id,t.occurred_at FROM gomarket.inventory_movements m JOIN gomarket.inventory_transactions t ON t.organization_id=m.organization_id AND t.id=m.inventory_transaction_id JOIN gomarket.inventory_lots l ON l.organization_id=m.organization_id AND l.id=m.lot_id JOIN gomarket.products pr ON pr.organization_id=l.organization_id AND pr.id=l.product_id JOIN gomarket.suppliers s ON s.organization_id=l.organization_id AND s.id=l.supplier_id WHERE m.organization_id=$1 AND t.warehouse_id=$2 ORDER BY t.occurred_at DESC,m.id DESC LIMIT $3`, p.OrganizationID, warehouseID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]Movement, 0)
	for rows.Next() {
		var x Movement
		if err := rows.Scan(&x.ID, &x.TransactionID, &x.Type, &x.WarehouseID, &x.LotID, &x.ProductID, &x.SKU, &x.ProductName, &x.SupplierName, &x.SupplierLotCode, &x.Delta, &x.Reason, &x.ExternalReference, &x.ActorUserID, &x.OccurredAt); err != nil {
			return nil, err
		}
		items = append(items, x)
	}
	return items, rows.Err()
}
func (r *repository) checkReadScope(ctx context.Context, p Principal, wid int64) error {
	var allowed bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM gomarket.warehouses w WHERE w.organization_id=$1 AND w.id=$2 AND (EXISTS(SELECT 1 FROM gomarket.user_roles ur JOIN gomarket.roles r ON r.id=ur.role_id WHERE ur.organization_id=$1 AND ur.user_id=$3 AND r.role_key='admin') OR EXISTS(SELECT 1 FROM gomarket.user_warehouse_scopes s WHERE s.organization_id=$1 AND s.user_id=$3 AND s.warehouse_id=$2)))`, p.OrganizationID, wid, p.UserID).Scan(&allowed)
	if err != nil {
		return err
	}
	if !allowed {
		return ErrNotFound
	}
	return nil
}

func (r *repository) listAuditEvents(ctx context.Context, org int64, beforeID int64, limit int, action, entityType string, actorUserID int64) ([]AuditEvent, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, actor_user_id, action_key, entity_type, entity_id, request_id, details, occurred_at
		FROM gomarket.audit_events
		WHERE organization_id = $1 AND ($2 = 0 OR id < $2)
		  AND ($3 = '' OR action_key = $3)
		  AND ($4 = '' OR entity_type = $4)
		  AND ($5 = 0 OR actor_user_id = $5)
		ORDER BY id DESC
		LIMIT $6`, org, beforeID, action, entityType, actorUserID, limit)
	if err != nil {
		return nil, fmt.Errorf("list audit events: %w", err)
	}
	defer rows.Close()
	items := make([]AuditEvent, 0)
	for rows.Next() {
		var item AuditEvent
		if err := rows.Scan(&item.ID, &item.ActorUserID, &item.Action, &item.EntityType, &item.EntityID, &item.RequestID, &item.Details, &item.OccurredAt); err != nil {
			return nil, fmt.Errorf("scan audit event: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate audit events: %w", err)
	}
	return items, nil
}
func mapInsertError(err error) error {
	if uniqueViolation(err) {
		return ErrConflict
	}
	return fmt.Errorf("insert inventory transaction: %w", err)
}
func uniqueViolation(err error) bool {
	var e *pgconn.PgError
	return errors.As(err, &e) && e.Code == "23505"
}
func checkConstraint(err error) bool {
	var e *pgconn.PgError
	return errors.As(err, &e) && e.Code == "23514"
}
func equalBytes(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	var different byte
	for i := range a {
		different |= a[i] ^ b[i]
	}
	return different == 0
}
func _trimUnused(s string) string { return strings.TrimSpace(s) }
