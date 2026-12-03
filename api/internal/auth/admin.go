package auth

import (
	"context"
	"errors"
	"strings"
	"time"
)

var (
	ErrAdminInvalidInput = errors.New("invalid administration input")
	ErrAdminNotFound     = errors.New("administration resource not found")
	ErrAdminConflict     = errors.New("administration conflict")
	ErrLastAdministrator = errors.New("cannot remove the last active administrator")
	ErrAdminSelfLockout  = errors.New("cannot remove your own administrator access or disable your account")
)

type ManagedUser struct {
	ID           int64      `json:"id"`
	Email        string     `json:"email"`
	Status       string     `json:"status"`
	Roles        []string   `json:"roles"`
	WarehouseIDs []int64    `json:"warehouse_ids"`
	CreatedAt    time.Time  `json:"created_at"`
	LastLoginAt  *time.Time `json:"last_login_at"`
}
type ManagedUserPage struct {
	Items      []ManagedUser `json:"items"`
	Page       int           `json:"page"`
	PerPage    int           `json:"per_page"`
	TotalItems int64         `json:"total_items"`
	TotalPages int64         `json:"total_pages"`
}
type ManagedRole struct {
	Key         string   `json:"key"`
	Name        string   `json:"name"`
	Permissions []string `json:"permissions"`
}
type CreateManagedUserInput struct {
	Email, Password, RoleKey string
	WarehouseIDs             []int64
}

func (service *Service) ListManagedUsers(ctx context.Context, organizationID int64, search, status string, page, perPage int) (ManagedUserPage, error) {
	search = strings.ToLower(strings.TrimSpace(search))
	if organizationID < 1 || len(search) > 100 || page < 1 || page > 1_000_000 || perPage < 1 || perPage > 100 || (status != "" && status != "active" && status != "disabled" && status != "locked") {
		return ManagedUserPage{}, ErrAdminInvalidInput
	}
	return service.repository.listManagedUsers(ctx, organizationID, search, status, page, perPage)
}
func (service *Service) ListManagedRoles(ctx context.Context) ([]ManagedRole, error) {
	return service.repository.listManagedRoles(ctx)
}
func (service *Service) CreateManagedUser(ctx context.Context, actor Principal, requestID string, input CreateManagedUserInput) (ManagedUser, error) {
	email, err := normalizeEmail(input.Email)
	if err != nil {
		return ManagedUser{}, ErrAdminInvalidInput
	}
	if input.RoleKey != "normal_user" && input.RoleKey != "manager" && input.RoleKey != "admin" {
		return ManagedUser{}, ErrAdminInvalidInput
	}
	passwordHash, err := service.hashPassword(ctx, input.Password)
	if err != nil {
		return ManagedUser{}, err
	}
	return service.repository.createManagedUser(ctx, actor, requestID, email, passwordHash, input.RoleKey, input.WarehouseIDs)
}
func (service *Service) SetManagedUserRoles(ctx context.Context, actor Principal, requestID string, userID int64, roleKeys []string) (ManagedUser, error) {
	if userID < 1 || len(roleKeys) == 0 || len(roleKeys) > 3 {
		return ManagedUser{}, ErrAdminInvalidInput
	}
	seen := make(map[string]struct{}, len(roleKeys))
	for _, key := range roleKeys {
		if key != "normal_user" && key != "manager" && key != "admin" {
			return ManagedUser{}, ErrAdminInvalidInput
		}
		if _, ok := seen[key]; ok {
			return ManagedUser{}, ErrAdminInvalidInput
		}
		seen[key] = struct{}{}
	}
	if actor.UserID == userID && !containsRole(roleKeys, "admin") {
		return ManagedUser{}, ErrAdminSelfLockout
	}
	return service.repository.setManagedUserRoles(ctx, actor, requestID, userID, roleKeys)
}
func (service *Service) SetManagedUserAccess(ctx context.Context, actor Principal, requestID string, userID int64, roleKeys []string, warehouseIDs []int64) (ManagedUser, error) {
	if userID < 1 || len(roleKeys) == 0 || len(roleKeys) > 3 || len(warehouseIDs) > 100 {
		return ManagedUser{}, ErrAdminInvalidInput
	}
	seenRoles := make(map[string]struct{}, len(roleKeys))
	for _, key := range roleKeys {
		if key != "normal_user" && key != "manager" && key != "admin" {
			return ManagedUser{}, ErrAdminInvalidInput
		}
		if _, ok := seenRoles[key]; ok {
			return ManagedUser{}, ErrAdminInvalidInput
		}
		seenRoles[key] = struct{}{}
	}
	seenWarehouses := make(map[int64]struct{}, len(warehouseIDs))
	for _, id := range warehouseIDs {
		if id < 1 {
			return ManagedUser{}, ErrAdminInvalidInput
		}
		if _, ok := seenWarehouses[id]; ok {
			return ManagedUser{}, ErrAdminInvalidInput
		}
		seenWarehouses[id] = struct{}{}
	}
	if actor.UserID == userID && !containsRole(roleKeys, "admin") {
		return ManagedUser{}, ErrAdminSelfLockout
	}
	if !containsRole(roleKeys, "manager") && len(warehouseIDs) > 0 {
		return ManagedUser{}, ErrAdminInvalidInput
	}
	return service.repository.setManagedUserAccess(ctx, actor, requestID, userID, roleKeys, warehouseIDs)
}
func (service *Service) SetManagedUserScopes(ctx context.Context, actor Principal, requestID string, userID int64, warehouseIDs []int64) (ManagedUser, error) {
	if userID < 1 || len(warehouseIDs) > 100 {
		return ManagedUser{}, ErrAdminInvalidInput
	}
	seen := make(map[int64]struct{}, len(warehouseIDs))
	for _, id := range warehouseIDs {
		if id < 1 {
			return ManagedUser{}, ErrAdminInvalidInput
		}
		if _, ok := seen[id]; ok {
			return ManagedUser{}, ErrAdminInvalidInput
		}
		seen[id] = struct{}{}
	}
	return service.repository.setManagedUserScopes(ctx, actor, requestID, userID, warehouseIDs)
}
func (service *Service) SetManagedUserStatus(ctx context.Context, actor Principal, requestID string, userID int64, status string) (ManagedUser, error) {
	if userID < 1 || (status != "active" && status != "disabled") {
		return ManagedUser{}, ErrAdminInvalidInput
	}
	if actor.UserID == userID && status != "active" {
		return ManagedUser{}, ErrAdminSelfLockout
	}
	return service.repository.setManagedUserStatus(ctx, actor, requestID, userID, status)
}
