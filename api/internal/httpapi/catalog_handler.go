package httpapi

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"example.com/gomarket/api/internal/catalog"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

type catalogHandler struct {
	service *catalog.Service
	logger  *slog.Logger
}

type categoryWriteRequest struct {
	Name             string  `json:"name"`
	Description      *string `json:"description"`
	ParentCategoryID *int64  `json:"parent_category_id"`
}

type productWriteRequest struct {
	CategoryID  int64   `json:"category_id"`
	SKU         string  `json:"sku"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
	UnitCode    string  `json:"unit_code"`
	UnitPrice   string  `json:"unit_price"`
}

func newCatalogHandler(service *catalog.Service, logger *slog.Logger) *catalogHandler {
	return &catalogHandler{service: service, logger: logger}
}

func (handler *catalogHandler) listCategories(w http.ResponseWriter, r *http.Request) {
	principal, ok := catalogPrincipal(w, r)
	if !ok {
		return
	}
	items, err := handler.service.ListCategories(r.Context(), principal)
	if err != nil {
		handler.internalFailure(w, r, "category_list_failed", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (handler *catalogHandler) createCategory(w http.ResponseWriter, r *http.Request) {
	principal, ok := catalogPrincipal(w, r)
	if !ok {
		return
	}
	var request categoryWriteRequest
	if err := decodeJSON(w, r, &request); err != nil {
		writeDecodeError(w, r, err)
		return
	}
	item, err := handler.service.CreateCategory(r.Context(), principal, request.Name, request.Description, request.ParentCategoryID)
	if err != nil {
		handler.writeCatalogError(w, r, err, "category_create_failed")
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (handler *catalogHandler) updateCategory(w http.ResponseWriter, r *http.Request) {
	principal, ok := catalogPrincipal(w, r)
	if !ok {
		return
	}
	categoryID, ok := pathID(w, r, "categoryID")
	if !ok {
		return
	}
	var request categoryWriteRequest
	if err := decodeJSON(w, r, &request); err != nil {
		writeDecodeError(w, r, err)
		return
	}
	item, err := handler.service.UpdateCategory(r.Context(), principal, categoryID, request.Name, request.Description, request.ParentCategoryID)
	if err != nil {
		handler.writeCatalogError(w, r, err, "category_update_failed")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (handler *catalogHandler) archiveCategory(w http.ResponseWriter, r *http.Request) {
	principal, ok := catalogPrincipal(w, r)
	if !ok {
		return
	}
	categoryID, ok := pathID(w, r, "categoryID")
	if !ok {
		return
	}
	if err := handler.service.ArchiveCategory(r.Context(), principal, categoryID); err != nil {
		handler.writeCatalogError(w, r, err, "category_archive_failed")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (handler *catalogHandler) listProducts(w http.ResponseWriter, r *http.Request) {
	principal, ok := catalogPrincipal(w, r)
	if !ok {
		return
	}
	query := r.URL.Query()
	page, err := queryInt(query.Get("page"), 1)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_page", "Page must be a positive integer.", middleware.GetReqID(r.Context()))
		return
	}
	perPage, err := queryInt(query.Get("per_page"), 20)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_per_page", "per_page must be an integer between 1 and 100.", middleware.GetReqID(r.Context()))
		return
	}
	var categoryID *int64
	if rawCategoryID := query.Get("category_id"); rawCategoryID != "" {
		parsed, parseErr := strconv.ParseInt(rawCategoryID, 10, 64)
		if parseErr != nil || parsed < 1 {
			writeError(w, http.StatusBadRequest, "invalid_category_id", "category_id must be a positive integer.", middleware.GetReqID(r.Context()))
			return
		}
		categoryID = &parsed
	}
	pageResult, err := handler.service.ListProducts(r.Context(), principal, catalog.ProductFilter{
		Search:     query.Get("q"),
		CategoryID: categoryID,
		Page:       page,
		PerPage:    perPage,
		Sort:       query.Get("sort"),
		Direction:  strings.ToLower(query.Get("direction")),
	})
	if err != nil {
		if errors.Is(err, catalog.ErrInvalidInput) {
			writeError(w, http.StatusBadRequest, "invalid_filter", "One or more product filters are invalid.", middleware.GetReqID(r.Context()))
			return
		}
		handler.internalFailure(w, r, "product_list_failed", err)
		return
	}
	writeJSON(w, http.StatusOK, pageResult)
}

func (handler *catalogHandler) getProduct(w http.ResponseWriter, r *http.Request) {
	principal, ok := catalogPrincipal(w, r)
	if !ok {
		return
	}
	productID, ok := pathID(w, r, "productID")
	if !ok {
		return
	}
	item, err := handler.service.GetProduct(r.Context(), principal, productID)
	if err != nil {
		handler.writeCatalogError(w, r, err, "product_load_failed")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (handler *catalogHandler) createProduct(w http.ResponseWriter, r *http.Request) {
	principal, ok := catalogPrincipal(w, r)
	if !ok {
		return
	}
	var request productWriteRequest
	if err := decodeJSON(w, r, &request); err != nil {
		writeDecodeError(w, r, err)
		return
	}
	item, err := handler.service.CreateProduct(r.Context(), principal, productInput(request))
	if err != nil {
		handler.writeCatalogError(w, r, err, "product_create_failed")
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (handler *catalogHandler) updateProduct(w http.ResponseWriter, r *http.Request) {
	principal, ok := catalogPrincipal(w, r)
	if !ok {
		return
	}
	productID, ok := pathID(w, r, "productID")
	if !ok {
		return
	}
	var request productWriteRequest
	if err := decodeJSON(w, r, &request); err != nil {
		writeDecodeError(w, r, err)
		return
	}
	item, err := handler.service.UpdateProduct(r.Context(), principal, productID, productInput(request))
	if err != nil {
		handler.writeCatalogError(w, r, err, "product_update_failed")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (handler *catalogHandler) archiveProduct(w http.ResponseWriter, r *http.Request) {
	principal, ok := catalogPrincipal(w, r)
	if !ok {
		return
	}
	productID, ok := pathID(w, r, "productID")
	if !ok {
		return
	}
	if err := handler.service.ArchiveProduct(r.Context(), principal, productID); err != nil {
		handler.writeCatalogError(w, r, err, "product_archive_failed")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (handler *catalogHandler) writeCatalogError(w http.ResponseWriter, r *http.Request, err error, operation string) {
	switch {
	case errors.Is(err, catalog.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid_catalog_input", "One or more catalog fields are invalid.", middleware.GetReqID(r.Context()))
	case errors.Is(err, catalog.ErrNotFound):
		writeError(w, http.StatusNotFound, "catalog_resource_not_found", "The requested catalog resource was not found.", middleware.GetReqID(r.Context()))
	case errors.Is(err, catalog.ErrConflict):
		writeError(w, http.StatusConflict, "catalog_conflict", "A resource with the same unique value already exists.", middleware.GetReqID(r.Context()))
	case errors.Is(err, catalog.ErrInUse):
		writeError(w, http.StatusConflict, "category_in_use", "Reassign active products and child categories before archiving this category.", middleware.GetReqID(r.Context()))
	default:
		handler.internalFailure(w, r, operation, err)
	}
}

func (handler *catalogHandler) internalFailure(w http.ResponseWriter, r *http.Request, operation string, err error) {
	handler.logger.ErrorContext(r.Context(), operation,
		"request_id", middleware.GetReqID(r.Context()),
		"error", err,
	)
	writeError(w, http.StatusServiceUnavailable, "service_unavailable", "The service is temporarily unavailable.", middleware.GetReqID(r.Context()))
}

func catalogPrincipal(w http.ResponseWriter, r *http.Request) (catalog.Principal, bool) {
	principal, ok := principalFromContext(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.", middleware.GetReqID(r.Context()))
		return catalog.Principal{}, false
	}
	return catalog.Principal{UserID: principal.UserID, OrganizationID: principal.OrganizationID}, true
}

func productInput(request productWriteRequest) catalog.ProductInput {
	return catalog.ProductInput{
		CategoryID:  request.CategoryID,
		SKU:         request.SKU,
		Name:        request.Name,
		Description: request.Description,
		UnitCode:    request.UnitCode,
		UnitPrice:   request.UnitPrice,
	}
}

func pathID(w http.ResponseWriter, r *http.Request, key string) (int64, bool) {
	value, err := strconv.ParseInt(chi.URLParam(r, key), 10, 64)
	if err != nil || value < 1 {
		writeError(w, http.StatusBadRequest, "invalid_resource_id", "Resource ID must be a positive integer.", middleware.GetReqID(r.Context()))
		return 0, false
	}
	return value, true
}

func queryInt(value string, fallback int) (int, error) {
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 1 {
		return 0, errors.New("value must be positive")
	}
	return parsed, nil
}
