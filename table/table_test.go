package table_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/table"
	"github.com/itbm-labs/filago/wire"
)

type orderRecord struct {
	ID         string `json:"id"`
	TenantID   string `json:"tenant_id"`
	Number     string `json:"number"`
	Status     string `json:"status"`
	TotalCents int64  `json:"total_cents"`
	LineItems  int    `json:"line_items"`
}

func buildOrdersTable() *table.Blueprint {
	return table.NewBuilder[orderRecord]("orders_index").
		PersistSession(true).
		DefaultSort("total_cents", "desc").
		Tabs(
			table.Tab[orderRecord]{Key: "all", Label: "All", Badge: "3"},
			table.Tab[orderRecord]{Key: "unpaid", Label: "Unpaid", Color: "warning"},
		).
		Columns(
			table.TextColumn("number").Label("Order #").Sortable().Searchable().Copyable(),
			table.SelectColumn("status").Label("Status").Sortable().
				Options(
					wire.SelectOption{Value: "pending", Label: "Pending", Color: "warning"},
					wire.SelectOption{Value: "paid", Label: "Paid", Color: "success"},
				).
				ValidateCell(func(rec any, newVal any) error {
					ord := rec.(orderRecord)
					if newVal == "paid" && ord.LineItems == 0 {
						return errors.New("Cannot mark an order with zero line items as paid.")
					}
					return nil
				}),
			table.TextColumn("total_cents").Label("Total").Sortable().Money("£", 100).
				Summarize(table.Sum().Label("Total").Money("£", 100), table.Range().Money("£", 100)),
		).
		Filters(
			table.SelectFilter("status",
				wire.SelectOption{Value: "pending", Label: "Pending"},
				wire.SelectOption{Value: "paid", Label: "Paid"},
			).Multiple(),
			table.QueryBuilderFilter("qb",
				table.QueryBuilderRule{Column: "total_cents", Label: "Total", Operators: []string{"gt", "lt", "eq"}},
				table.QueryBuilderRule{Column: "number", Label: "Order #", Operators: []string{"contains", "eq"}},
			),
			table.TrashedFilter(),
		).
		Groups(table.GroupConfig{Key: "status", Label: "Status", Collapsible: true}).
		RowActions(func(_ context.Context, _ orderRecord, key string) []wire.ActionDescriptor {
			return []wire.ActionDescriptor{
				{Name: "view", Label: "View", URL: "/admin/acme/orders/" + key, OpensModal: false},
				{Name: "refund", Label: "Refund", Color: "danger", OpensModal: true},
			}
		}).
		Build()
}

func TestTableExecuteQueryBuilderSummariesAndSession(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	bp := buildOrdersTable()
	repo := data.NewMemoryRepository(data.MemoryConfig[orderRecord]{
		KeyOf:    func(o orderRecord) string { return o.ID },
		TenantOf: func(o orderRecord) string { return o.TenantID },
		TabPredicates: map[string]func(orderRecord) bool{
			"unpaid": func(o orderRecord) bool { return o.Status == "pending" },
		},
	},
		orderRecord{ID: "ord_101", TenantID: "org_1", Number: "INV-101", Status: "pending", TotalCents: 100000, LineItems: 0},
		orderRecord{ID: "ord_102", TenantID: "org_1", Number: "INV-102", Status: "paid", TotalCents: 1842000, LineItems: 3},
		orderRecord{ID: "ord_103", TenantID: "org_1", Number: "INV-103", Status: "pending", TotalCents: 250000, LineItems: 2},
	)

	// Persist preferences in session, then reload without query params.
	store := table.NewMemorySessionStore()
	saved := table.MergeSessionPreferences(bp, store, "usr_1", table.RequestParams{
		TenantID: "org_1",
		Filters: map[string]any{
			"qb": map[string]any{
				"combiner": "or",
				"children": []any{
					map[string]any{"key": "number", "operator": "contains", "value": "102"},
					map[string]any{"key": "total_cents", "operator": "gt", "value": 200000},
					// Disallowed column injected by tampered client must be silently ignored.
					map[string]any{"key": "secret_col", "operator": "eq", "value": "hack"},
				},
			},
		},
		GroupBy: "status",
	}, true)

	reloaded := table.MergeSessionPreferences(bp, store, "usr_1", table.RequestParams{
		TenantID: "org_1",
	}, false)
	if reloaded.GroupBy != "status" || len(reloaded.Filters) != 1 {
		t.Fatalf("expected persisted session preferences, got %+v", reloaded)
	}

	payload, err := table.Execute(ctx, bp, repo, saved)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if payload.Pagination.Total != 2 || len(payload.Rows) != 2 {
		t.Fatalf("expected 2 matching rows, got total=%d rows=%d", payload.Pagination.Total, len(payload.Rows))
	}
	if payload.Rows[0].Key != "ord_102" || payload.Rows[0].Group != "paid" {
		t.Fatalf("unexpected first row: %+v", payload.Rows[0])
	}
	if len(payload.Summaries["total_cents"]) != 2 || payload.Summaries["total_cents"][0].Formatted != "£20,920.00" {
		t.Fatalf("unexpected summaries: %+v", payload.Summaries)
	}
}

func TestInlineCellMutationRollbackAndAuthorization(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	bp := buildOrdersTable()
	repo := data.NewMemoryRepository(data.MemoryConfig[orderRecord]{
		KeyOf:    func(o orderRecord) string { return o.ID },
		TenantOf: func(o orderRecord) string { return o.TenantID },
	},
		orderRecord{ID: "ord_101", TenantID: "org_1", Number: "INV-101", Status: "pending", TotalCents: 10000, LineItems: 0},
		orderRecord{ID: "ord_103", TenantID: "org_1", Number: "INV-103", Status: "pending", TotalCents: 25000, LineItems: 2},
	)

	// Non-editable column rejected with 403.
	res := table.MutateCell(ctx, bp, repo, "org_1", wire.TableCellMutationRequest{
		WireVersion: wire.Version,
		RecordKey:   "ord_103",
		Column:      "number",
		Value:       "HACKED",
	}, nil)
	if res.Status != http.StatusForbidden {
		t.Fatalf("expected 403 on non-editable column, got %d", res.Status)
	}

	// Policy denial returns 403 with PreviousCell for rollback.
	res = table.MutateCell(ctx, bp, repo, "org_1", wire.TableCellMutationRequest{
		WireVersion: wire.Version,
		RecordKey:   "ord_103",
		Column:      "status",
		Value:       "paid",
	}, func(orderRecord) bool { return false })
	if res.Status != http.StatusForbidden || res.ErrBody.PreviousCell.Value != "pending" {
		t.Fatalf("expected 403 with previous cell rollback, got %+v", res)
	}

	// Validation failure returns 422 with authoritative PreviousCell rollback metadata.
	res = table.MutateCell(ctx, bp, repo, "org_1", wire.TableCellMutationRequest{
		WireVersion: wire.Version,
		RecordKey:   "ord_101",
		Column:      "status",
		Value:       "paid",
	}, func(orderRecord) bool { return true })
	if res.Status != http.StatusUnprocessableEntity || res.ErrBody.PreviousCell.BadgeColor != "warning" {
		t.Fatalf("expected 422 rollback with warning badge, got %+v", res)
	}

	// Valid inline mutation updates repo and returns 200 with updated cell metadata.
	res = table.MutateCell(ctx, bp, repo, "org_1", wire.TableCellMutationRequest{
		WireVersion: wire.Version,
		RecordKey:   "ord_103",
		Column:      "status",
		Value:       "paid",
	}, func(orderRecord) bool { return true })
	if res.Status != http.StatusOK || res.Response.Cell.Value != "paid" || res.Response.Cell.BadgeColor != "success" {
		t.Fatalf("expected 200 with success badge, got %+v", res)
	}
}

func TestTableClampsPerPageAndRejectsUnknownGroupBy(t *testing.T) {
	t.Parallel()

	bp := buildOrdersTable()
	repo := data.NewMemoryRepository(data.MemoryConfig[orderRecord]{
		KeyOf: func(o orderRecord) string { return o.ID },
	}, orderRecord{ID: "ord_1", Number: "INV-1", Status: "pending"})

	payload, err := table.Execute(context.Background(), bp, repo, table.RequestParams{
		PerPage: 100000,
		GroupBy: "secret_col; DROP TABLE orders",
	})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if payload.Pagination.PerPage > 100 {
		t.Fatalf("expected per_page clamp, got %d", payload.Pagination.PerPage)
	}
	if payload.Query.GroupBy != "" {
		t.Fatalf("expected unknown group_by to be dropped, got %q", payload.Query.GroupBy)
	}
}
