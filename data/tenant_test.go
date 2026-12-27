package data_test

import (
	"testing"

	"github.com/itbm-labs/filago/data"
)

type workspaceOrder struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspace_id"`
}

func TestAssignTenantWritesTheConfiguredColumn(t *testing.T) {
	t.Parallel()

	keyOf := func(o workspaceOrder) string { return o.ID }
	custom := data.NewMemoryRepository(data.MemoryConfig[workspaceOrder]{KeyOf: keyOf, TenantColumn: "workspace_id"})
	order := workspaceOrder{ID: "1"}
	if err := data.AssignTenant(custom, &order, "w1"); err != nil {
		t.Fatalf("AssignTenant: %v", err)
	}
	if order.WorkspaceID != "w1" {
		t.Fatalf("expected workspace w1, got %q", order.WorkspaceID)
	}

	wrong := data.NewMemoryRepository(data.MemoryConfig[workspaceOrder]{KeyOf: keyOf, TenantColumn: "missing_id"})
	if err := data.AssignTenant(wrong, &order, "w2"); err == nil {
		t.Fatal("expected an error for a tenant column that the model does not have")
	}
}
