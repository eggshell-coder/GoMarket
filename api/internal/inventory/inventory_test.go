package inventory

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestListAuditEventsRejectsOutOfBoundsInput(t *testing.T) {
	service := &Service{}
	tests := []struct {
		name           string
		organizationID int64
		beforeID       int64
		limit          int
		action         string
		entityType     string
		actorUserID    int64
	}{
		{name: "missing organization", organizationID: 0, limit: 20},
		{name: "negative cursor", organizationID: 1, beforeID: -1, limit: 20},
		{name: "limit over maximum", organizationID: 1, limit: 101},
		{name: "oversized action", organizationID: 1, limit: 20, action: strings.Repeat("a", 101)},
		{name: "oversized entity type", organizationID: 1, limit: 20, entityType: strings.Repeat("a", 101)},
		{name: "negative actor", organizationID: 1, limit: 20, actorUserID: -1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := service.ListAuditEvents(context.Background(), test.organizationID, test.beforeID, test.limit, test.action, test.entityType, test.actorUserID)
			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("ListAuditEvents() error = %v, want %v", err, ErrInvalidInput)
			}
		})
	}
}
