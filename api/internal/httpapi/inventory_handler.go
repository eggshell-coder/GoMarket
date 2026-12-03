package httpapi

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"example.com/gomarket/api/internal/inventory"
	"github.com/go-chi/chi/v5/middleware"
)

type inventoryHandler struct {
	service *inventory.Service
	logger  *slog.Logger
	metrics *httpMetrics
}
type receiptRequest struct {
	WarehouseID       int64  `json:"warehouse_id"`
	ProductID         int64  `json:"product_id"`
	SupplierID        int64  `json:"supplier_id"`
	SupplierLotCode   string `json:"supplier_lot_code"`
	ExpiryDate        string `json:"expiry_date"`
	ExternalReference string `json:"external_reference"`
	Quantity          string `json:"quantity"`
}
type adjustmentRequest struct {
	WarehouseID int64  `json:"warehouse_id"`
	LotID       int64  `json:"lot_id"`
	Delta       string `json:"delta"`
	Reason      string `json:"reason"`
}
type supplierRequest struct {
	Code         string  `json:"code"`
	Name         string  `json:"name"`
	ContactEmail *string `json:"contact_email"`
	ContactPhone *string `json:"contact_phone"`
}

func newInventoryHandler(s *inventory.Service, l *slog.Logger, metrics *httpMetrics) *inventoryHandler {
	return &inventoryHandler{service: s, logger: l, metrics: metrics}
}
func (h *inventoryHandler) listSuppliers(w http.ResponseWriter, r *http.Request) {
	p, ok := h.principal(w, r)
	if !ok {
		return
	}
	items, err := h.service.ListSuppliers(r.Context(), p)
	if err != nil {
		h.failure(w, r, "supplier_list_failed", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}
func (h *inventoryHandler) listWarehouses(w http.ResponseWriter, r *http.Request) {
	p, ok := h.principal(w, r)
	if !ok {
		return
	}
	items, err := h.service.ListWarehouses(r.Context(), p)
	if err != nil {
		h.failure(w, r, "warehouse_list_failed", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}
func (h *inventoryHandler) createSupplier(w http.ResponseWriter, r *http.Request) {
	p, ok := h.principal(w, r)
	if !ok {
		return
	}
	var req supplierRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeDecodeError(w, r, err)
		return
	}
	item, err := h.service.CreateSupplier(r.Context(), p, inventory.SupplierInput{Code: req.Code, Name: req.Name, ContactEmail: req.ContactEmail, ContactPhone: req.ContactPhone})
	if err != nil {
		h.domainError(w, r, err, "supplier_create_failed")
		return
	}
	writeJSON(w, http.StatusCreated, item)
}
func (h *inventoryHandler) receive(w http.ResponseWriter, r *http.Request) {
	p, ok := h.principal(w, r)
	if !ok {
		return
	}
	var req receiptRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeDecodeError(w, r, err)
		return
	}
	result, err := h.service.Receive(r.Context(), p, inventory.ReceiveInput{WarehouseID: req.WarehouseID, ProductID: req.ProductID, SupplierID: req.SupplierID, SupplierLotCode: req.SupplierLotCode, ExpiryDate: req.ExpiryDate, ExternalReference: req.ExternalReference, Quantity: req.Quantity, IdempotencyKey: r.Header.Get("Idempotency-Key")})
	if err != nil {
		h.domainError(w, r, err, "inventory_receipt_failed")
		return
	}
	status := http.StatusCreated
	if result.IdempotentReplay {
		status = http.StatusOK
	}
	writeJSON(w, status, result)
}
func (h *inventoryHandler) adjust(w http.ResponseWriter, r *http.Request) {
	p, ok := h.principal(w, r)
	if !ok {
		return
	}
	var req adjustmentRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeDecodeError(w, r, err)
		return
	}
	result, err := h.service.Adjust(r.Context(), p, inventory.AdjustInput{WarehouseID: req.WarehouseID, LotID: req.LotID, Delta: req.Delta, Reason: req.Reason, IdempotencyKey: r.Header.Get("Idempotency-Key")})
	if err != nil {
		h.domainError(w, r, err, "inventory_adjustment_failed")
		return
	}
	status := http.StatusCreated
	if result.IdempotentReplay {
		status = http.StatusOK
	}
	writeJSON(w, status, result)
}
func (h *inventoryHandler) balances(w http.ResponseWriter, r *http.Request) {
	p, ok := h.principal(w, r)
	if !ok {
		return
	}
	wid, valid := warehouseQuery(w, r)
	if !valid {
		return
	}
	items, err := h.service.ListBalances(r.Context(), p, wid)
	if err != nil {
		h.domainError(w, r, err, "inventory_balance_list_failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}
func (h *inventoryHandler) movements(w http.ResponseWriter, r *http.Request) {
	p, ok := h.principal(w, r)
	if !ok {
		return
	}
	wid, valid := warehouseQuery(w, r)
	if !valid {
		return
	}
	limit := 100
	if raw := r.URL.Query().Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 100 {
			writeError(w, http.StatusBadRequest, "invalid_limit", "limit must be between 1 and 100.", middleware.GetReqID(r.Context()))
			return
		}
		limit = parsed
	}
	items, err := h.service.ListMovements(r.Context(), p, wid, limit)
	if err != nil {
		h.domainError(w, r, err, "inventory_movement_list_failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}
func (h *inventoryHandler) auditEvents(w http.ResponseWriter, r *http.Request) {
	p, ok := h.principal(w, r)
	if !ok {
		return
	}
	limit := 100
	if raw := r.URL.Query().Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 100 {
			writeError(w, http.StatusBadRequest, "invalid_limit", "limit must be between 1 and 100.", middleware.GetReqID(r.Context()))
			return
		}
		limit = parsed
	}
	var beforeID int64
	if raw := r.URL.Query().Get("before_id"); raw != "" {
		parsed, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || parsed < 1 {
			writeError(w, http.StatusBadRequest, "invalid_before_id", "before_id must be a positive integer.", middleware.GetReqID(r.Context()))
			return
		}
		beforeID = parsed
	}
	var actorID int64
	if raw := r.URL.Query().Get("actor_user_id"); raw != "" {
		parsed, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || parsed < 1 {
			writeError(w, http.StatusBadRequest, "invalid_actor_user_id", "actor_user_id must be a positive integer.", middleware.GetReqID(r.Context()))
			return
		}
		actorID = parsed
	}
	items, err := h.service.ListAuditEvents(r.Context(), p.OrganizationID, beforeID, limit, strings.TrimSpace(r.URL.Query().Get("action")), strings.TrimSpace(r.URL.Query().Get("entity_type")), actorID)
	if err != nil {
		h.domainError(w, r, err, "audit_event_list_failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}
func (h *inventoryHandler) principal(w http.ResponseWriter, r *http.Request) (inventory.Principal, bool) {
	p, ok := principalFromContext(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.", middleware.GetReqID(r.Context()))
		return inventory.Principal{}, false
	}
	return inventory.Principal{UserID: p.UserID, OrganizationID: p.OrganizationID, RequestID: middleware.GetReqID(r.Context())}, true
}
func (h *inventoryHandler) domainError(w http.ResponseWriter, r *http.Request, err error, op string) {
	operation := inventoryMetricOperation(op)
	if h.metrics != nil {
		switch {
		case errors.Is(err, inventory.ErrInsufficientStock):
			h.metrics.recordStockConflict()
		case errors.Is(err, inventory.ErrIdempotencyConflict):
			h.metrics.recordInventoryConflict(operation, "idempotency_key_reused")
		case errors.Is(err, inventory.ErrConflict):
			h.metrics.recordInventoryConflict(operation, "duplicate_resource")
		}
	}
	switch {
	case errors.Is(err, inventory.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_inventory_input", "One or more inventory fields are invalid.", middleware.GetReqID(r.Context()))
	case errors.Is(err, inventory.ErrNotFound):
		writeError(w, http.StatusNotFound, "inventory_resource_not_found", "The requested inventory resource was not found.", middleware.GetReqID(r.Context()))
	case errors.Is(err, inventory.ErrConflict):
		writeError(w, http.StatusConflict, "inventory_conflict", "The inventory operation conflicts with existing data.", middleware.GetReqID(r.Context()))
	case errors.Is(err, inventory.ErrIdempotencyConflict):
		writeError(w, http.StatusConflict, "idempotency_key_conflict", "This idempotency key was already used for a different request.", middleware.GetReqID(r.Context()))
	case errors.Is(err, inventory.ErrInsufficientStock):
		writeError(w, http.StatusConflict, "insufficient_stock", "The adjustment would make stock negative.", middleware.GetReqID(r.Context()))
	default:
		h.failure(w, r, op, err)
	}
}

func inventoryMetricOperation(op string) string {
	switch op {
	case "inventory_receipt_failed":
		return "receipt"
	case "inventory_adjustment_failed":
		return "adjustment"
	case "supplier_create_failed":
		return "supplier"
	default:
		return "other"
	}
}
func (h *inventoryHandler) failure(w http.ResponseWriter, r *http.Request, op string, err error) {
	h.logger.ErrorContext(r.Context(), op, "request_id", middleware.GetReqID(r.Context()), "error", err)
	writeError(w, http.StatusServiceUnavailable, "service_unavailable", "The service is temporarily unavailable.", middleware.GetReqID(r.Context()))
}
func warehouseQuery(w http.ResponseWriter, r *http.Request) (int64, bool) {
	raw := strings.TrimSpace(r.URL.Query().Get("warehouse_id"))
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusBadRequest, "invalid_warehouse_id", "warehouse_id must be a positive integer.", middleware.GetReqID(r.Context()))
		return 0, false
	}
	return id, true
}
