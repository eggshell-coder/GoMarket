package httpapi

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"example.com/gomarket/api/internal/auth"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

type adminHandler struct {
	service *auth.Service
	logger  *slog.Logger
}
type createManagedUserRequest struct {
	Email        string  `json:"email"`
	Password     string  `json:"password"`
	RoleKey      string  `json:"role_key"`
	WarehouseIDs []int64 `json:"warehouse_ids"`
}
type updateUserRolesRequest struct {
	RoleKeys []string `json:"role_keys"`
}
type updateUserScopesRequest struct {
	WarehouseIDs []int64 `json:"warehouse_ids"`
}
type updateUserAccessRequest struct {
	RoleKeys     []string `json:"role_keys"`
	WarehouseIDs []int64  `json:"warehouse_ids"`
}
type updateUserStatusRequest struct {
	Status string `json:"status"`
}

func newAdminHandler(service *auth.Service, logger *slog.Logger) *adminHandler {
	return &adminHandler{service: service, logger: logger}
}
func (h *adminHandler) listUsers(w http.ResponseWriter, r *http.Request) {
	p, ok := principalFromContext(r)
	if !ok {
		adminUnauthorized(w, r)
		return
	}
	q := r.URL.Query()
	page, err := queryInt(q.Get("page"), 1)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_page", "page must be a positive integer.", middleware.GetReqID(r.Context()))
		return
	}
	perPage, err := queryInt(q.Get("per_page"), 20)
	if err != nil || perPage > 100 {
		writeError(w, http.StatusBadRequest, "invalid_per_page", "per_page must be between 1 and 100.", middleware.GetReqID(r.Context()))
		return
	}
	result, err := h.service.ListManagedUsers(r.Context(), p.OrganizationID, q.Get("q"), q.Get("status"), page, perPage)
	if err != nil {
		h.writeAdminError(w, r, err, "managed_user_list_failed")
		return
	}
	writeJSON(w, http.StatusOK, result)
}
func (h *adminHandler) listRoles(w http.ResponseWriter, r *http.Request) {
	items, err := h.service.ListManagedRoles(r.Context())
	if err != nil {
		h.failure(w, r, "managed_role_list_failed", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}
func (h *adminHandler) createUser(w http.ResponseWriter, r *http.Request) {
	p, ok := principalFromContext(r)
	if !ok {
		adminUnauthorized(w, r)
		return
	}
	var req createManagedUserRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeDecodeError(w, r, err)
		return
	}
	item, err := h.service.CreateManagedUser(r.Context(), p, middleware.GetReqID(r.Context()), auth.CreateManagedUserInput{Email: req.Email, Password: req.Password, RoleKey: req.RoleKey, WarehouseIDs: req.WarehouseIDs})
	if err != nil {
		h.writeAdminError(w, r, err, "managed_user_create_failed")
		return
	}
	writeJSON(w, http.StatusCreated, item)
}
func (h *adminHandler) setRoles(w http.ResponseWriter, r *http.Request) {
	p, ok := principalFromContext(r)
	if !ok {
		adminUnauthorized(w, r)
		return
	}
	userID, ok := adminPathID(w, r)
	if !ok {
		return
	}
	var req updateUserRolesRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeDecodeError(w, r, err)
		return
	}
	item, err := h.service.SetManagedUserRoles(r.Context(), p, middleware.GetReqID(r.Context()), userID, req.RoleKeys)
	if err != nil {
		h.writeAdminError(w, r, err, "managed_user_roles_update_failed")
		return
	}
	writeJSON(w, http.StatusOK, item)
}
func (h *adminHandler) setAccess(w http.ResponseWriter, r *http.Request) {
	p, ok := principalFromContext(r)
	if !ok {
		adminUnauthorized(w, r)
		return
	}
	userID, ok := adminPathID(w, r)
	if !ok {
		return
	}
	var req updateUserAccessRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeDecodeError(w, r, err)
		return
	}
	item, err := h.service.SetManagedUserAccess(r.Context(), p, middleware.GetReqID(r.Context()), userID, req.RoleKeys, req.WarehouseIDs)
	if err != nil {
		h.writeAdminError(w, r, err, "managed_user_access_update_failed")
		return
	}
	writeJSON(w, http.StatusOK, item)
}
func (h *adminHandler) setScopes(w http.ResponseWriter, r *http.Request) {
	p, ok := principalFromContext(r)
	if !ok {
		adminUnauthorized(w, r)
		return
	}
	userID, ok := adminPathID(w, r)
	if !ok {
		return
	}
	var req updateUserScopesRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeDecodeError(w, r, err)
		return
	}
	item, err := h.service.SetManagedUserScopes(r.Context(), p, middleware.GetReqID(r.Context()), userID, req.WarehouseIDs)
	if err != nil {
		h.writeAdminError(w, r, err, "managed_user_scopes_update_failed")
		return
	}
	writeJSON(w, http.StatusOK, item)
}
func (h *adminHandler) setStatus(w http.ResponseWriter, r *http.Request) {
	p, ok := principalFromContext(r)
	if !ok {
		adminUnauthorized(w, r)
		return
	}
	userID, ok := adminPathID(w, r)
	if !ok {
		return
	}
	var req updateUserStatusRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeDecodeError(w, r, err)
		return
	}
	item, err := h.service.SetManagedUserStatus(r.Context(), p, middleware.GetReqID(r.Context()), userID, req.Status)
	if err != nil {
		h.writeAdminError(w, r, err, "managed_user_status_update_failed")
		return
	}
	writeJSON(w, http.StatusOK, item)
}
func (h *adminHandler) writeAdminError(w http.ResponseWriter, r *http.Request, err error, operation string) {
	switch {
	case errors.Is(err, auth.ErrAdminInvalidInput), errors.Is(err, auth.ErrInvalidEmail), errors.Is(err, auth.ErrPasswordPolicy):
		writeError(w, http.StatusBadRequest, "invalid_admin_input", "One or more administration fields are invalid.", middleware.GetReqID(r.Context()))
	case errors.Is(err, auth.ErrAdminNotFound):
		writeError(w, http.StatusNotFound, "admin_resource_not_found", "The requested account or warehouse was not found.", middleware.GetReqID(r.Context()))
	case errors.Is(err, auth.ErrAdminConflict), errors.Is(err, auth.ErrEmailAlreadyRegistered):
		writeError(w, http.StatusConflict, "admin_conflict", "The change conflicts with existing account data.", middleware.GetReqID(r.Context()))
	case errors.Is(err, auth.ErrLastAdministrator):
		writeError(w, http.StatusConflict, "last_administrator", "At least one active administrator must remain.", middleware.GetReqID(r.Context()))
	case errors.Is(err, auth.ErrAdminSelfLockout):
		writeError(w, http.StatusConflict, "self_lockout_prevented", "Ask another administrator to change your own administrator access or account status.", middleware.GetReqID(r.Context()))
	default:
		h.failure(w, r, operation, err)
	}
}
func (h *adminHandler) failure(w http.ResponseWriter, r *http.Request, operation string, err error) {
	h.logger.ErrorContext(r.Context(), operation, "request_id", middleware.GetReqID(r.Context()), "error", err)
	writeError(w, http.StatusServiceUnavailable, "service_unavailable", "The service is temporarily unavailable.", middleware.GetReqID(r.Context()))
}
func adminPathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "userID"), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusBadRequest, "invalid_user_id", "userID must be a positive integer.", middleware.GetReqID(r.Context()))
		return 0, false
	}
	return id, true
}
func adminUnauthorized(w http.ResponseWriter, r *http.Request) {
	writeError(w, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.", middleware.GetReqID(r.Context()))
}
