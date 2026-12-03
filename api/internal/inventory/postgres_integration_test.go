package inventory

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// This opt-in integration test writes an isolated receipt, a successful stock
// adjustment, and an audit trail to the configured test database. It leaves
// the immutable ledger rows in place, so run it only against a disposable DB.
func TestPostgresConcurrentAdjustmentsDoNotOverdraw(t *testing.T) {
	databaseURL := strings.TrimSpace(os.Getenv("GOMARKET_TEST_DATABASE_URL"))
	if databaseURL == "" {
		t.Skip("set GOMARKET_TEST_DATABASE_URL to opt in to PostgreSQL integration tests")
	}
	orgID, err := strconv.ParseInt(strings.TrimSpace(os.Getenv("GOMARKET_TEST_ORGANIZATION_ID")), 10, 64)
	if err != nil || orgID < 1 {
		t.Fatal("GOMARKET_TEST_ORGANIZATION_ID must identify the disposable test organization's ID")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatalf("connect to PostgreSQL test database: %v", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("ping PostgreSQL test database: %v", err)
	}

	var userID, warehouseID, productID, supplierID int64
	err = pool.QueryRow(ctx, `
		SELECT u.id
		FROM gomarket.users u
		JOIN gomarket.user_roles ur ON ur.organization_id = u.organization_id AND ur.user_id = u.id
		JOIN gomarket.roles r ON r.id = ur.role_id
		WHERE u.organization_id = $1 AND u.status = 'active' AND r.role_key = 'admin'
		ORDER BY u.id LIMIT 1`, orgID).Scan(&userID)
	if err != nil {
		t.Fatalf("find active test administrator: %v", err)
	}
	err = pool.QueryRow(ctx, `SELECT id FROM gomarket.warehouses WHERE organization_id=$1 AND status='active' ORDER BY id LIMIT 1`, orgID).Scan(&warehouseID)
	if err != nil {
		t.Fatalf("find active test warehouse: %v", err)
	}
	err = pool.QueryRow(ctx, `SELECT id FROM gomarket.products WHERE organization_id=$1 AND status='active' ORDER BY id LIMIT 1`, orgID).Scan(&productID)
	if err != nil {
		t.Fatalf("find active test product: %v", err)
	}
	err = pool.QueryRow(ctx, `SELECT id FROM gomarket.suppliers WHERE organization_id=$1 AND status='active' ORDER BY id LIMIT 1`, orgID).Scan(&supplierID)
	if err != nil {
		t.Fatalf("find active test supplier: %v", err)
	}

	keyBytes := make([]byte, 12)
	if _, err := rand.Read(keyBytes); err != nil {
		t.Fatalf("generate unique test operation key: %v", err)
	}
	key := "it_" + hex.EncodeToString(keyBytes)
	principal := Principal{UserID: userID, OrganizationID: orgID, RequestID: "postgres-integration-test"}
	service, err := NewService(pool)
	if err != nil {
		t.Fatal(err)
	}

	receiptInput := ReceiveInput{
		WarehouseID: warehouseID, ProductID: productID, SupplierID: supplierID,
		SupplierLotCode: "integration-" + hex.EncodeToString(keyBytes),
		Quantity:        "1.000", IdempotencyKey: key + "_receipt",
	}
	receipt, err := service.Receive(ctx, principal, receiptInput)
	if err != nil {
		t.Fatalf("create isolated test receipt: %v", err)
	}
	replay, err := service.Receive(ctx, principal, receiptInput)
	if err != nil || !replay.IdempotentReplay || replay.TransactionID != receipt.TransactionID || replay.MovementID != receipt.MovementID {
		t.Fatalf("identical receipt retry = %+v, %v; want replay of %+v", replay, err, receipt)
	}
	conflictingInput := receiptInput
	conflictingInput.Quantity = "2.000"
	if _, err := service.Receive(ctx, principal, conflictingInput); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("same idempotency key with different payload error = %v, want %v", err, ErrIdempotencyConflict)
	}

	var lotID int64
	if err := pool.QueryRow(ctx, `SELECT lot_id FROM gomarket.inventory_movements WHERE organization_id=$1 AND id=$2`, orgID, receipt.MovementID).Scan(&lotID); err != nil {
		t.Fatalf("resolve receipt lot: %v", err)
	}
	var initialQuantity string
	if err := pool.QueryRow(ctx, `SELECT quantity_on_hand::text FROM gomarket.inventory_balances WHERE organization_id=$1 AND warehouse_id=$2 AND lot_id=$3`, orgID, warehouseID, lotID).Scan(&initialQuantity); err != nil {
		t.Fatalf("read initial receipt balance: %v", err)
	}
	if initialQuantity != "1.000" {
		t.Fatalf("initial receipt balance = %q, want 1.000", initialQuantity)
	}

	start := make(chan struct{})
	results := make(chan error, 2)
	var workers sync.WaitGroup
	for i := 0; i < 2; i++ {
		workers.Add(1)
		go func(index int) {
			defer workers.Done()
			<-start
			_, adjustErr := service.Adjust(ctx, principal, AdjustInput{
				WarehouseID: warehouseID, LotID: lotID, Delta: "-1.000",
				Reason:         "concurrent integration overdraw check",
				IdempotencyKey: fmt.Sprintf("%s_adjust_%d", key, index),
			})
			results <- adjustErr
		}(i)
	}
	close(start)
	workers.Wait()
	close(results)

	succeeded, rejected := 0, 0
	var errorsSeen []string
	for adjustErr := range results {
		if adjustErr != nil {
			errorsSeen = append(errorsSeen, adjustErr.Error())
		}
		switch {
		case adjustErr == nil:
			succeeded++
		case errors.Is(adjustErr, ErrInsufficientStock):
			rejected++
		default:
			t.Fatalf("concurrent adjustment returned unexpected error: %v", adjustErr)
		}
	}
	if succeeded != 1 || rejected != 1 {
		t.Fatalf("concurrent adjustments: succeeded=%d rejected=%d errors=%v; want one of each", succeeded, rejected, errorsSeen)
	}

	var quantity string
	if err := pool.QueryRow(ctx, `SELECT quantity_on_hand::text FROM gomarket.inventory_balances WHERE organization_id=$1 AND warehouse_id=$2 AND lot_id=$3`, orgID, warehouseID, lotID).Scan(&quantity); err != nil {
		t.Fatalf("read final balance: %v", err)
	}
	if quantity != "0.000" {
		t.Fatalf("final balance = %q, want 0.000", quantity)
	}
	var movementCount, transactionCount, operationAuditCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM gomarket.inventory_movements WHERE organization_id=$1 AND lot_id=$2`, orgID, lotID).Scan(&movementCount); err != nil {
		t.Fatalf("count ledger movements: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM gomarket.inventory_transactions WHERE organization_id=$1 AND left(idempotency_key, length($2)) = $2`, orgID, key).Scan(&transactionCount); err != nil {
		t.Fatalf("count operation headers: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		SELECT count(*) FROM gomarket.audit_events
		WHERE organization_id=$1 AND entity_type='inventory_transaction'
		  AND entity_id IN (
			SELECT id FROM gomarket.inventory_transactions
			WHERE organization_id=$1 AND left(idempotency_key, length($2)) = $2
		  )`, orgID, key).Scan(&operationAuditCount); err != nil {
		t.Fatalf("count operation audit events: %v", err)
	}
	if movementCount != 2 || transactionCount != 2 || operationAuditCount != 2 {
		t.Fatalf("persisted effects: headers=%d movements=%d audits=%d; want exactly 2 each", transactionCount, movementCount, operationAuditCount)
	}
}
