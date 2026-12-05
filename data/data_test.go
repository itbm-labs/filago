package data_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/itbm-labs/filago/data"
)

type address struct {
	City    string `json:"city"`
	Country string `json:"country"`
}

type sampleOrder struct {
	ID         string  `json:"id"`
	TenantID   string  `json:"tenant_id"`
	Number     string  `json:"number"`
	Status     string  `json:"status"`
	TotalCents int64   `json:"total_cents"`
	SortOrder  int     `json:"sort_order"`
	SecretNote string  `json:"secret_note"`
	Shipping   address `json:"shipping"`
}

func TestFieldAccessorHydrateAndDehydrateSecurity(t *testing.T) {
	t.Parallel()

	acc := data.CompileAccessor[sampleOrder]()

	orig := sampleOrder{
		ID:         "ord_1",
		Number:     "INV-100",
		Status:     "pending",
		TotalCents: 4900,
		SecretNote: "internal-only",
		Shipping:   address{City: "London", Country: "GB"},
	}

	state, err := acc.Hydrate(orig)
	if err != nil {
		t.Fatalf("Hydrate: %v", err)
	}
	if state["number"] != "INV-100" {
		t.Fatalf("expected number INV-100, got %v", state["number"])
	}
	shipping := state["shipping"].(map[string]any)
	if shipping["city"] != "London" {
		t.Fatalf("expected shipping.city London, got %v", shipping["city"])
	}

	// Dehydrate with explicit allowedPaths must strip tampered disallowed paths (secret_note).
	target := orig
	tamperedState := map[string]any{
		"status":      "paid",
		"total_cents": float64(7500),
		"secret_note": "HACKED",
		"shipping":    map[string]any{"city": "Manchester", "country": "GB"},
	}
	allowed := map[string]struct{}{
		"status":        {},
		"total_cents":   {},
		"shipping.city": {},
	}

	if err := acc.Dehydrate(tamperedState, &target, allowed); err != nil {
		t.Fatalf("Dehydrate: %v", err)
	}
	if target.Status != "paid" || target.TotalCents != 7500 || target.Shipping.City != "Manchester" {
		t.Fatalf("expected allowed paths to dehydrate, got %+v", target)
	}
	if target.SecretNote != "internal-only" {
		t.Fatalf("disallowed field secret_note was mutated: %q", target.SecretNote)
	}
}

func TestMemoryRepositoryQueriesAggregatesAndSoftDeletes(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repo := data.NewMemoryRepository(data.MemoryConfig[sampleOrder]{
		KeyOf:      func(o sampleOrder) string { return o.ID },
		TenantOf:   func(o sampleOrder) string { return o.TenantID },
		SoftDelete: true,
		TabPredicates: map[string]func(sampleOrder) bool{
			"unpaid": func(o sampleOrder) bool { return o.Status == "pending" },
		},
	},
		sampleOrder{ID: "1", TenantID: "t1", Number: "INV-001", Status: "pending", TotalCents: 1000, SortOrder: 2},
		sampleOrder{ID: "2", TenantID: "t1", Number: "INV-002", Status: "paid", TotalCents: 2500, SortOrder: 1},
		sampleOrder{ID: "3", TenantID: "t1", Number: "INV-003", Status: "pending", TotalCents: 1500, SortOrder: 3},
		sampleOrder{ID: "4", TenantID: "t2", Number: "INV-999", Status: "pending", TotalCents: 9999, SortOrder: 1},
	)

	// Cross-tenant Find must fail with ErrNotFound.
	if _, err := repo.Find(ctx, "4", "t1"); !errors.Is(err, data.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for cross-tenant record, got %v", err)
	}

	// Disallowed sort column must fail with ErrInvalidColumn.
	if _, err := repo.Paginate(ctx, data.QuerySpec{
		TenantID: "t1",
		Sorts:    []data.SortSpec{{Column: "id; DROP TABLE orders--", Direction: "asc"}},
	}, nil); !errors.Is(err, data.ErrInvalidColumn) {
		t.Fatalf("expected ErrInvalidColumn for unknown sort column, got %v", err)
	}

	// Nested OR filter + aggregates scoped to tenant t1.
	res, err := repo.Paginate(ctx, data.QuerySpec{
		TenantID: "t1",
		TabKey:   "unpaid",
		Sorts:    []data.SortSpec{{Column: "total_cents", Direction: "desc"}},
		Filters: []data.FilterClause{
			{
				Combiner: "or",
				Children: []data.FilterClause{
					{Key: "number", Operator: "contains", Value: "001"},
					{Key: "total_cents", Operator: "gte", Value: 1500},
				},
			},
		},
		Page:    1,
		PerPage: 10,
	}, []data.AggregateRequest{
		{Column: "total_cents", Func: "sum"},
		{Column: "total_cents", Func: "avg"},
		{Column: "total_cents", Func: "count"},
	})
	if err != nil {
		t.Fatalf("Paginate: %v", err)
	}
	if res.Total != 2 || len(res.Items) != 2 {
		t.Fatalf("expected 2 items, got total=%d len=%d", res.Total, len(res.Items))
	}
	if res.Items[0].ID != "3" || res.Items[1].ID != "1" {
		t.Fatalf("expected descending total order [3,1], got [%s,%s]", res.Items[0].ID, res.Items[1].ID)
	}
	if res.Summaries["total_cents"]["sum"] != float64(2500) {
		t.Fatalf("expected sum 2500, got %v", res.Summaries["total_cents"]["sum"])
	}

	// Soft delete, trashed query, restore, reorder, force delete.
	if err := repo.Delete(ctx, "1", "t1"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := repo.Find(ctx, "1", "t1"); !errors.Is(err, data.ErrNotFound) {
		t.Fatalf("expected soft-deleted record hidden from Find")
	}
	onlyTrashed, err := repo.Paginate(ctx, data.QuerySpec{TenantID: "t1", Trashed: "only"}, nil)
	if err != nil || onlyTrashed.Total != 1 || onlyTrashed.Items[0].ID != "1" {
		t.Fatalf("expected 1 trashed item, got %+v err=%v", onlyTrashed, err)
	}
	if err := repo.Restore(ctx, "1", "t1"); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if err := repo.Reorder(ctx, "sort_order", []string{"3", "1", "2"}, "t1"); err != nil {
		t.Fatalf("Reorder: %v", err)
	}
	rec3, _ := repo.Find(ctx, "3", "t1")
	if rec3.SortOrder != 1 {
		t.Fatalf("expected rec3 sort_order=1 after reorder, got %d", rec3.SortOrder)
	}
	if err := repo.ForceDelete(ctx, "1", "t1"); err != nil {
		t.Fatalf("ForceDelete: %v", err)
	}
	withTrashed, _ := repo.Paginate(ctx, data.QuerySpec{TenantID: "t1", Trashed: "with"}, nil)
	if withTrashed.Total != 2 {
		t.Fatalf("expected 2 remaining records after ForceDelete, got %d", withTrashed.Total)
	}
}

func TestMemoryRepositoryConcurrentReadsAndWrites(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repo := data.NewMemoryRepository(data.MemoryConfig[sampleOrder]{
		KeyOf: func(o sampleOrder) string { return o.ID },
	})

	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			rec := sampleOrder{Number: "INV", TotalCents: int64(i * 100)}
			if err := repo.Create(ctx, &rec); err != nil {
				t.Errorf("Create: %v", err)
			}
			if _, err := repo.Paginate(ctx, data.QuerySpec{Page: 1, PerPage: 10}, nil); err != nil {
				t.Errorf("Paginate: %v", err)
			}
		}(i)
	}
	wg.Wait()
}
