package data_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sync"
	"testing"
	"time"

	"github.com/itbm-labs/filago/data"
)

type address struct {
	City    string `json:"city"`
	Country string `json:"country"`
}

type sampleOrder struct {
	ID         string     `json:"id"`
	TenantID   string     `json:"tenant_id"`
	Number     string     `json:"number"`
	Status     string     `json:"status"`
	TotalCents int64      `json:"total_cents"`
	SortOrder  int        `json:"sort_order"`
	SecretNote string     `json:"secret_note"`
	Flagged    bool       `json:"flagged"`
	Note       *string    `json:"note"`
	IssuedAt   time.Time  `json:"issued_at"`
	DeletedAt  *time.Time `json:"deleted_at"`
	Shipping   address    `json:"shipping"`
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

	// WritePath must properly handle non-nil pointers and typed-nil pointers.
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	if err := data.WritePath(&target, "deleted_at", &now); err != nil {
		t.Fatalf("WritePath non-nil *time.Time: %v", err)
	}
	if target.DeletedAt == nil || !target.DeletedAt.Equal(now) {
		t.Fatalf("expected DeletedAt=%v, got %v", now, target.DeletedAt)
	}
	var nilTime *time.Time
	if err := data.WritePath(&target, "deleted_at", nilTime); err != nil {
		t.Fatalf("WritePath typed-nil *time.Time: %v", err)
	}
	if target.DeletedAt != nil {
		t.Fatalf("expected DeletedAt=nil after typed-nil write, got %v", target.DeletedAt)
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

	// Compile-time interface assertions.
	var _ data.Repository[sampleOrder] = repo
	var _ data.TrashedFinder[sampleOrder] = repo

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

	// Soft delete, trashed query, FindTrashed/IsTrashed, restore, reorder, force delete.
	if err := repo.Delete(ctx, "1", "t1"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := repo.Find(ctx, "1", "t1"); !errors.Is(err, data.ErrNotFound) {
		t.Fatalf("expected soft-deleted record hidden from Find")
	}
	rec1, trashed, err := repo.FindTrashed(ctx, "1", "t1")
	if err != nil || !trashed || rec1.ID != "1" {
		t.Fatalf("expected FindTrashed to locate soft-deleted record 1, got rec=%+v trashed=%v err=%v", rec1, trashed, err)
	}
	if !repo.IsTrashed(rec1) || !data.IsRecordTrashed[sampleOrder](repo, rec1) {
		t.Fatalf("expected IsTrashed=true for soft-deleted record")
	}
	// Active record via FindIncludingTrashed reports isTrashed=false.
	rec2, trashed2, err := data.FindIncludingTrashed[sampleOrder](ctx, repo, "2", "t1")
	if err != nil || trashed2 || rec2.ID != "2" || repo.IsTrashed(rec2) {
		t.Fatalf("expected active record 2 with isTrashed=false, got rec=%+v trashed=%v err=%v", rec2, trashed2, err)
	}
	// Cross-tenant FindTrashed must fail with ErrNotFound.
	if _, _, err := repo.FindTrashed(ctx, "4", "t1"); !errors.Is(err, data.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for cross-tenant FindTrashed, got %v", err)
	}

	onlyTrashed, err := repo.Paginate(ctx, data.QuerySpec{TenantID: "t1", Trashed: "only"}, nil)
	if err != nil || onlyTrashed.Total != 1 || onlyTrashed.Items[0].ID != "1" {
		t.Fatalf("expected 1 trashed item, got %+v err=%v", onlyTrashed, err)
	}
	if err := repo.Restore(ctx, "1", "t1"); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	restored1, trashedAfterRestore, err := repo.FindTrashed(ctx, "1", "t1")
	if err != nil || trashedAfterRestore || repo.IsTrashed(restored1) {
		t.Fatalf("expected restored record 1 to have isTrashed=false, got trashed=%v err=%v", trashedAfterRestore, err)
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

func TestMemoryRepositoryExtendedFilterOperators(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	strPtr := func(s string) *string { return &s }

	d1 := time.Date(2026, 1, 10, 9, 30, 0, 0, time.UTC)
	d2 := time.Date(2026, 2, 15, 22, 45, 0, 0, time.UTC)
	d3 := time.Date(2026, 3, 20, 0, 15, 0, 0, time.UTC)

	repo := data.NewMemoryRepository(data.MemoryConfig[sampleOrder]{
		KeyOf: func(o sampleOrder) string { return o.ID },
	},
		sampleOrder{ID: "1", Number: "ALPHA-001", Status: "pending", Flagged: true, Note: strPtr("vip customer"), IssuedAt: d1},
		sampleOrder{ID: "2", Number: "BETA-002", Status: "paid", Flagged: false, Note: nil, IssuedAt: d2},
		sampleOrder{ID: "3", Number: "ALPHA-999", Status: "refunded", Flagged: true, Note: strPtr("standard order"), IssuedAt: d3},
	)

	cases := []struct {
		name   string
		clause data.FilterClause
		want   []string
	}{
		{
			name:   "not_in",
			clause: data.FilterClause{Key: "status", Operator: "not_in", Value: []string{"pending", "refunded"}},
			want:   []string{"2"},
		},
		{
			name:   "starts_with",
			clause: data.FilterClause{Key: "number", Operator: "starts_with", Value: "alpha"},
			want:   []string{"1", "3"},
		},
		{
			name:   "ends_with",
			clause: data.FilterClause{Key: "number", Operator: "ends_with", Value: "999"},
			want:   []string{"3"},
		},
		{
			name:   "not_contains",
			clause: data.FilterClause{Key: "number", Operator: "not_contains", Value: "alpha"},
			want:   []string{"2"},
		},
		{
			name:   "not_contains_excludes_nil",
			clause: data.FilterClause{Key: "note", Operator: "not_contains", Value: "vip"},
			want:   []string{"3"},
		},
		{
			name:   "date_eq_matches_same_calendar_day",
			clause: data.FilterClause{Key: "issued_at", Operator: "date_eq", Value: "2026-02-15"},
			want:   []string{"2"},
		},
		{
			name:   "date_gt",
			clause: data.FilterClause{Key: "issued_at", Operator: "date_gt", Value: "2026-02-15"},
			want:   []string{"3"},
		},
		{
			name:   "date_lt",
			clause: data.FilterClause{Key: "issued_at", Operator: "date_lt", Value: "2026-02-15"},
			want:   []string{"1"},
		},
		{
			name:   "is_true",
			clause: data.FilterClause{Key: "flagged", Operator: "is_true"},
			want:   []string{"1", "3"},
		},
		{
			name:   "is_false",
			clause: data.FilterClause{Key: "flagged", Operator: "is_false"},
			want:   []string{"2"},
		},
		{
			name: "nested_or_with_extended_operators",
			clause: data.FilterClause{
				Combiner: "or",
				Children: []data.FilterClause{
					{Key: "number", Operator: "ends_with", Value: "001"},
					{Key: "issued_at", Operator: "date_gt", Value: "2026-03-01"},
				},
			},
			want: []string{"1", "3"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := repo.Paginate(ctx, data.QuerySpec{
				Filters: []data.FilterClause{tc.clause},
				Sorts:   []data.SortSpec{{Column: "id", Direction: "asc"}},
			}, nil)
			if err != nil {
				t.Fatalf("Paginate(%s): %v", tc.name, err)
			}
			if len(res.Items) != len(tc.want) {
				t.Fatalf("%s: got %d items (%+v), want %v", tc.name, len(res.Items), res.Items, tc.want)
			}
			for i, id := range tc.want {
				if res.Items[i].ID != id {
					t.Fatalf("%s: index %d got %s, want %s", tc.name, i, res.Items[i].ID, id)
				}
			}
		})
	}
}

func TestMemoryRepositoryOrderCleanupOnPermanentDelete(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	// Hard delete mode (SoftDelete: false).
	hardRepo := data.NewMemoryRepository(data.MemoryConfig[sampleOrder]{
		KeyOf:      func(o sampleOrder) string { return o.ID },
		SoftDelete: false,
	},
		sampleOrder{ID: "A", Number: "1"},
		sampleOrder{ID: "B", Number: "2"},
		sampleOrder{ID: "C", Number: "3"},
	)

	if err := hardRepo.Delete(ctx, "A", ""); err != nil {
		t.Fatalf("Delete A: %v", err)
	}
	// Re-creating A must not duplicate A in r.order and must append A after C.
	recreated := sampleOrder{ID: "A", Number: "1-recreated"}
	if err := hardRepo.Create(ctx, &recreated); err != nil {
		t.Fatalf("Create A again: %v", err)
	}
	page, err := hardRepo.Paginate(ctx, data.QuerySpec{Page: 1, PerPage: 10}, nil)
	if err != nil {
		t.Fatalf("Paginate: %v", err)
	}
	if page.Total != 3 || len(page.Items) != 3 {
		t.Fatalf("expected 3 unique records, got total=%d len=%d", page.Total, len(page.Items))
	}
	if page.Items[0].ID != "B" || page.Items[1].ID != "C" || page.Items[2].ID != "A" {
		t.Fatalf("expected order [B, C, A], got [%s, %s, %s]", page.Items[0].ID, page.Items[1].ID, page.Items[2].ID)
	}

	// Soft delete mode + ForceDelete cleanup.
	softRepo := data.NewMemoryRepository(data.MemoryConfig[sampleOrder]{
		KeyOf:      func(o sampleOrder) string { return o.ID },
		SoftDelete: true,
	},
		sampleOrder{ID: "X", Number: "1"},
		sampleOrder{ID: "Y", Number: "2"},
	)
	if err := softRepo.ForceDelete(ctx, "X", ""); err != nil {
		t.Fatalf("ForceDelete X: %v", err)
	}
	recreatedX := sampleOrder{ID: "X", Number: "1-new"}
	if err := softRepo.Create(ctx, &recreatedX); err != nil {
		t.Fatalf("Create X again: %v", err)
	}
	page2, err := softRepo.Paginate(ctx, data.QuerySpec{Page: 1, PerPage: 10}, nil)
	if err != nil {
		t.Fatalf("Paginate softRepo: %v", err)
	}
	if page2.Total != 2 || len(page2.Items) != 2 || page2.Items[0].ID != "Y" || page2.Items[1].ID != "X" {
		t.Fatalf("expected [Y, X] after ForceDelete+Create, got %+v", page2.Items)
	}
}

func TestCollectMatchingKeys(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	initial := make([]sampleOrder, 0, 12)
	for i := 1; i <= 12; i++ {
		status := "pending"
		if i%2 == 0 {
			status = "paid"
		}
		initial = append(initial, sampleOrder{
			ID:         fmt.Sprintf("ord_%02d", i),
			TenantID:   "t1",
			Status:     status,
			TotalCents: int64(i * 100),
		})
	}
	initial = append(initial, sampleOrder{ID: "other_tenant", TenantID: "t2", Status: "paid"})

	repo := data.NewMemoryRepository(data.MemoryConfig[sampleOrder]{
		KeyOf:    func(o sampleOrder) string { return o.ID },
		TenantOf: func(o sampleOrder) string { return o.TenantID },
	}, initial...)

	// Offset pagination across multiple pages with filter.
	keys, err := data.CollectMatchingKeys[sampleOrder](ctx, repo, data.QuerySpec{
		TenantID: "t1",
		Filters:  []data.FilterClause{{Key: "status", Operator: "eq", Value: "paid"}},
		Sorts:    []data.SortSpec{{Column: "id", Direction: "asc"}},
		PerPage:  2,
	}, 100)
	if err != nil {
		t.Fatalf("CollectMatchingKeys offset: %v", err)
	}
	wantAll := []string{"ord_02", "ord_04", "ord_06", "ord_08", "ord_10", "ord_12"}
	if len(keys) != len(wantAll) {
		t.Fatalf("expected %d keys, got %v", len(wantAll), keys)
	}
	for i, w := range wantAll {
		if keys[i] != w {
			t.Fatalf("key[%d] = %s, want %s", i, keys[i], w)
		}
	}

	// Cap at maxKeys.
	capped, err := data.CollectMatchingKeys[sampleOrder](ctx, repo, data.QuerySpec{
		TenantID: "t1",
		Filters:  []data.FilterClause{{Key: "status", Operator: "eq", Value: "paid"}},
		Sorts:    []data.SortSpec{{Column: "id", Direction: "asc"}},
		PerPage:  2,
	}, 3)
	if err != nil {
		t.Fatalf("CollectMatchingKeys capped: %v", err)
	}
	if len(capped) != 3 || capped[0] != "ord_02" || capped[2] != "ord_06" {
		t.Fatalf("expected first 3 keys, got %v", capped)
	}

	// Cursor pagination mode.
	cursorKeys, err := data.CollectMatchingKeys[sampleOrder](ctx, repo, data.QuerySpec{
		TenantID:   "t1",
		Pagination: "cursor",
		Filters:    []data.FilterClause{{Key: "status", Operator: "eq", Value: "paid"}},
		Sorts:      []data.SortSpec{{Column: "id", Direction: "asc"}},
		PerPage:    2,
	}, 100)
	if err != nil {
		t.Fatalf("CollectMatchingKeys cursor: %v", err)
	}
	if len(cursorKeys) != len(wantAll) {
		t.Fatalf("cursor expected %d keys, got %v", len(wantAll), cursorKeys)
	}

	// Without a limit, all records are collected.
	many := make([]sampleOrder, 0, 10500)
	for i := range 10500 {
		many = append(many, sampleOrder{ID: fmt.Sprintf("m_%05d", i), TenantID: "t1"})
	}
	manyRepo := data.NewMemoryRepository(data.MemoryConfig[sampleOrder]{
		KeyOf: func(o sampleOrder) string { return o.ID },
	}, many...)
	allKeys, err := data.CollectMatchingKeys[sampleOrder](ctx, manyRepo, data.QuerySpec{}, 0)
	if err != nil || len(allKeys) != len(many) {
		t.Fatalf("expected %d keys, got %d err=%v", len(many), len(allKeys), err)
	}

	// Canceled context returns context error.
	canceledCtx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := data.CollectMatchingKeys[sampleOrder](canceledCtx, repo, data.QuerySpec{TenantID: "t1"}, 10); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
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

type treeNode struct {
	ID     string    `json:"id"`
	Name   string    `json:"name"`
	Parent *treeNode `json:"parent"`
}

func TestAccessorSkipsSelfReferentialFields(t *testing.T) {
	acc := data.CompileAccessor[treeNode]()
	state, err := acc.Hydrate(treeNode{ID: "1", Name: "Leaf", Parent: &treeNode{ID: "0"}})
	if err != nil {
		t.Fatalf("Hydrate: %v", err)
	}
	if state["name"] != "Leaf" {
		t.Fatalf("unexpected state: %+v", state)
	}
	if _, ok := data.StructColumns[treeNode]()["parent"]; ok {
		t.Fatal("expected the self-referential field to be left out of the columns")
	}
}

type eventRecord struct {
	ID string    `json:"id"`
	At time.Time `json:"at"`
}

func TestMemoryRepositorySeedKeysAndLargePages(t *testing.T) {
	ctx := context.Background()
	repo := data.NewMemoryRepository(data.MemoryConfig[eventRecord]{}, eventRecord{ID: "1"}, eventRecord{})
	created := &eventRecord{}
	if err := repo.Create(ctx, created); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created.ID != "3" {
		t.Fatalf("expected the next free key 3, got %q", created.ID)
	}
	page, err := repo.Paginate(ctx, data.QuerySpec{Page: math.MaxInt, PerPage: 25}, nil)
	if err != nil || page.Total != 3 || len(page.Items) != 0 {
		t.Fatalf("expected an empty page of 3 records, got %+v, %v", page, err)
	}
}

func TestDehydrateClearsNullableFields(t *testing.T) {
	type record struct {
		DueAt  *time.Time `json:"due_at"`
		Note   *string    `json:"note"`
		Title  string     `json:"title"`
		Active bool       `json:"active"`
	}
	r := record{DueAt: new(time.Now()), Note: new("text"), Title: "text", Active: true}
	accessor := data.CompileAccessor[record]()
	paths := map[string]struct{}{"due_at": {}, "note": {}, "title": {}, "active": {}}
	if err := accessor.Dehydrate(map[string]any{"due_at": "", "note": "", "title": "", "active": ""}, &r, paths); err != nil {
		t.Fatal(err)
	}
	if r != (record{}) {
		t.Errorf("record = %+v, want no values", r)
	}
	if err := accessor.Dehydrate(map[string]any{"active": float64(1)}, &r, paths); err != nil || !r.Active {
		t.Errorf("active = %v, %v", r.Active, err)
	}
}
