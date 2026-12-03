// Package inventory implements warehouse-scoped stock operations. The database
// ledger is authoritative; balances are a trigger-maintained read projection.
package inventory

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrInvalidInput        = errors.New("invalid inventory input")
	ErrNotFound            = errors.New("inventory resource not found")
	ErrConflict            = errors.New("inventory conflict")
	ErrIdempotencyConflict = errors.New("idempotency key reused with different request")
	ErrInsufficientStock   = errors.New("insufficient stock")
	quantityPattern        = regexp.MustCompile(`^(?:0|[1-9][0-9]{0,10})(?:\.[0-9]{1,3})?$`)
)

type Principal struct {
	UserID, OrganizationID int64
	RequestID              string
}
type Service struct{ repo *repository }
type Warehouse struct {
	ID   int64  `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}
type ReceiveInput struct {
	WarehouseID, ProductID, SupplierID                                       int64
	SupplierLotCode, ExpiryDate, ExternalReference, Quantity, IdempotencyKey string
}
type AdjustInput struct {
	WarehouseID, LotID            int64
	Delta, Reason, IdempotencyKey string
}
type SupplierInput struct {
	Code, Name                 string
	ContactEmail, ContactPhone *string
}
type Supplier struct {
	ID           int64   `json:"id"`
	Code         string  `json:"code"`
	Name         string  `json:"name"`
	ContactEmail *string `json:"contact_email"`
	ContactPhone *string `json:"contact_phone"`
	Status       string  `json:"status"`
}
type Balance struct {
	WarehouseID     int64   `json:"warehouse_id"`
	LotID           int64   `json:"lot_id"`
	ProductID       int64   `json:"product_id"`
	SKU             string  `json:"sku"`
	ProductName     string  `json:"product_name"`
	SupplierID      int64   `json:"supplier_id"`
	SupplierName    string  `json:"supplier_name"`
	SupplierLotCode *string `json:"supplier_lot_code"`
	ExpiryDate      *string `json:"expiry_date"`
	Quantity        string  `json:"quantity_on_hand"`
	UnitCode        string  `json:"unit_code"`
}
type Movement struct {
	ID                int64     `json:"id"`
	TransactionID     int64     `json:"transaction_id"`
	Type              string    `json:"type"`
	WarehouseID       int64     `json:"warehouse_id"`
	LotID             int64     `json:"lot_id"`
	ProductID         int64     `json:"product_id"`
	SKU               string    `json:"sku"`
	ProductName       string    `json:"product_name"`
	SupplierName      string    `json:"supplier_name"`
	SupplierLotCode   *string   `json:"supplier_lot_code"`
	Delta             string    `json:"quantity_delta"`
	Reason            *string   `json:"reason"`
	ExternalReference *string   `json:"external_reference"`
	ActorUserID       int64     `json:"actor_user_id"`
	OccurredAt        time.Time `json:"occurred_at"`
}
type OperationResult struct {
	TransactionID    int64 `json:"transaction_id"`
	MovementID       int64 `json:"movement_id"`
	IdempotentReplay bool  `json:"idempotent_replay"`
}
type AuditEvent struct {
	ID          int64           `json:"id"`
	ActorUserID *int64          `json:"actor_user_id"`
	Action      string          `json:"action"`
	EntityType  string          `json:"entity_type"`
	EntityID    *int64          `json:"entity_id"`
	RequestID   *string         `json:"request_id"`
	Details     json.RawMessage `json:"details"`
	OccurredAt  time.Time       `json:"occurred_at"`
}

func NewService(pool *pgxpool.Pool) (*Service, error) {
	if pool == nil {
		return nil, fmt.Errorf("database pool is required")
	}
	return &Service{repo: newRepository(pool)}, nil
}
func (s *Service) ListSuppliers(ctx context.Context, p Principal) ([]Supplier, error) {
	return s.repo.listSuppliers(ctx, p.OrganizationID)
}
func (s *Service) ListWarehouses(ctx context.Context, p Principal) ([]Warehouse, error) {
	return s.repo.listWarehouses(ctx, p)
}
func (s *Service) CreateSupplier(ctx context.Context, p Principal, in SupplierInput) (Supplier, error) {
	in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
	in.Name = strings.TrimSpace(in.Name)
	if in.Code == "" || len(in.Code) > 64 || in.Name == "" || len(in.Name) > 200 {
		return Supplier{}, ErrInvalidInput
	}
	if in.ContactEmail != nil {
		v := strings.TrimSpace(*in.ContactEmail)
		if len(v) > 320 {
			return Supplier{}, ErrInvalidInput
		}
		in.ContactEmail = &v
	}
	if in.ContactPhone != nil {
		v := strings.TrimSpace(*in.ContactPhone)
		if len(v) > 50 {
			return Supplier{}, ErrInvalidInput
		}
		in.ContactPhone = &v
	}
	return s.repo.createSupplier(ctx, p, in)
}
func (s *Service) Receive(ctx context.Context, p Principal, in ReceiveInput) (OperationResult, error) {
	in.SupplierLotCode = strings.TrimSpace(in.SupplierLotCode)
	in.ExternalReference = strings.TrimSpace(in.ExternalReference)
	in.IdempotencyKey = strings.TrimSpace(in.IdempotencyKey)
	if in.WarehouseID < 1 || in.ProductID < 1 || in.SupplierID < 1 || !validQuantity(in.Quantity) || strings.HasPrefix(in.Quantity, "-") || len(in.IdempotencyKey) < 8 || len(in.IdempotencyKey) > 128 || len(in.SupplierLotCode) > 128 || len(in.ExternalReference) > 128 {
		return OperationResult{}, ErrInvalidInput
	}
	if in.ExpiryDate != "" {
		if _, err := time.Parse("2006-01-02", in.ExpiryDate); err != nil {
			return OperationResult{}, ErrInvalidInput
		}
	}
	fingerprint, err := fingerprint(map[string]any{"type": "receipt", "warehouse_id": in.WarehouseID, "product_id": in.ProductID, "supplier_id": in.SupplierID, "supplier_lot_code": in.SupplierLotCode, "expiry_date": in.ExpiryDate, "external_reference": in.ExternalReference, "quantity": in.Quantity})
	if err != nil {
		return OperationResult{}, err
	}
	return s.repo.receive(ctx, p, in, fingerprint)
}
func (s *Service) Adjust(ctx context.Context, p Principal, in AdjustInput) (OperationResult, error) {
	in.Reason = strings.TrimSpace(in.Reason)
	in.IdempotencyKey = strings.TrimSpace(in.IdempotencyKey)
	if in.WarehouseID < 1 || in.LotID < 1 || !validQuantity(strings.TrimPrefix(in.Delta, "-")) || in.Reason == "" || len(in.Reason) > 500 || len(in.IdempotencyKey) < 8 || len(in.IdempotencyKey) > 128 {
		return OperationResult{}, ErrInvalidInput
	}
	fingerprint, err := fingerprint(map[string]any{"type": "adjustment", "warehouse_id": in.WarehouseID, "lot_id": in.LotID, "delta": in.Delta, "reason": in.Reason})
	if err != nil {
		return OperationResult{}, err
	}
	return s.repo.adjust(ctx, p, in, fingerprint)
}
func (s *Service) ListBalances(ctx context.Context, p Principal, warehouseID int64) ([]Balance, error) {
	if warehouseID < 1 {
		return nil, ErrInvalidInput
	}
	return s.repo.listBalances(ctx, p, warehouseID)
}
func (s *Service) ListMovements(ctx context.Context, p Principal, warehouseID int64, limit int) ([]Movement, error) {
	if warehouseID < 1 || limit < 1 || limit > 100 {
		return nil, ErrInvalidInput
	}
	return s.repo.listMovements(ctx, p, warehouseID, limit)
}
func (s *Service) ListAuditEvents(ctx context.Context, organizationID int64, beforeID int64, limit int, action, entityType string, actorUserID int64) ([]AuditEvent, error) {
	if organizationID < 1 || beforeID < 0 || limit < 1 || limit > 100 || len(action) > 100 || len(entityType) > 100 || actorUserID < 0 {
		return nil, ErrInvalidInput
	}
	return s.repo.listAuditEvents(ctx, organizationID, beforeID, limit, action, entityType, actorUserID)
}
func validQuantity(q string) bool {
	if !quantityPattern.MatchString(q) {
		return false
	}
	nonzero := strings.Trim(strings.ReplaceAll(q, ".", ""), "0") != ""
	return nonzero
}
func fingerprint(value any) ([]byte, error) {
	b, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(b)
	return sum[:], nil
}
func FingerprintHex(b []byte) string { return hex.EncodeToString(b) }
