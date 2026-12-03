package auth

import (
	"context"
	"errors"
	"testing"
)

func TestSetManagedUserAccessRejectsInvalidAssignments(t *testing.T) {
	service := &Service{}
	actor := Principal{UserID: 1, OrganizationID: 1}
	tests := []struct {
		name         string
		roleKeys     []string
		warehouseIDs []int64
	}{
		{name: "unknown role", roleKeys: []string{"owner"}},
		{name: "duplicate role", roleKeys: []string{"manager", "manager"}},
		{name: "duplicate warehouse", roleKeys: []string{"manager"}, warehouseIDs: []int64{2, 2}},
		{name: "warehouse scope without manager", roleKeys: []string{"normal_user"}, warehouseIDs: []int64{2}},
		{name: "nonpositive warehouse", roleKeys: []string{"manager"}, warehouseIDs: []int64{0}},
		{name: "too many warehouses", roleKeys: []string{"manager"}, warehouseIDs: make([]int64, 101)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := service.SetManagedUserAccess(context.Background(), actor, "request", 2, test.roleKeys, test.warehouseIDs)
			if !errors.Is(err, ErrAdminInvalidInput) {
				t.Fatalf("SetManagedUserAccess() error = %v, want %v", err, ErrAdminInvalidInput)
			}
		})
	}
}

func TestSetManagedUserAccessPreventsSelfLockout(t *testing.T) {
	service := &Service{}
	actor := Principal{UserID: 7, OrganizationID: 1}
	_, err := service.SetManagedUserAccess(context.Background(), actor, "request", actor.UserID, []string{"manager"}, nil)
	if !errors.Is(err, ErrAdminSelfLockout) {
		t.Fatalf("SetManagedUserAccess() error = %v, want %v", err, ErrAdminSelfLockout)
	}
}

func TestListManagedUsersRejectsInvalidPaginationBeforeRepository(t *testing.T) {
	service := &Service{}
	for _, test := range []struct {
		name    string
		page    int
		perPage int
	}{
		{name: "page zero", page: 0, perPage: 20},
		{name: "per page over limit", page: 1, perPage: 101},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := service.ListManagedUsers(context.Background(), 1, "", "", test.page, test.perPage)
			if !errors.Is(err, ErrAdminInvalidInput) {
				t.Fatalf("ListManagedUsers() error = %v, want %v", err, ErrAdminInvalidInput)
			}
		})
	}
}
