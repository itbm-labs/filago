package laravelgo_test

import (
	"errors"
	"strconv"
	"testing"

	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/data/laravelgo"
)

func TestSecurityLikeWildcardEscapingAndFailClosedValidation(t *testing.T) {
	client := newTestClient(t)
	ctx := client.Context()

	repo := laravelgo.New(laravelgo.Config[Invoice]{
		KeyOf:         func(inv Invoice) string { return strconv.FormatInt(inv.ID, 10) },
		TenantColumn:  "tenant_id",
		SearchColumns: []string{"number"},
	})

	for _, inv := range []Invoice{
		{TenantID: "t1", Number: "100%_DISCOUNT", Status: "paid", TotalCents: 1000},
		{TenantID: "t1", Number: "1000XDISCOUNT", Status: "paid", TotalCents: 2000},
		{TenantID: "t1", Number: "PLAIN-001", Status: "draft", TotalCents: 3000},
	} {
		rec := inv
		if err := repo.Create(ctx, &rec); err != nil {
			t.Fatalf("create: %v", err)
		}
	}

	// Searching for literal "100%_" must NOT act as SQL wildcard matching "1000XDISCOUNT"!
	res, err := repo.Paginate(ctx, data.QuerySpec{
		TenantID: "t1",
		Search:   "100%_",
		Page:     1,
		PerPage:  10,
	}, nil)
	if err != nil {
		t.Fatalf("paginate search: %v", err)
	}
	if len(res.Items) != 1 || res.Items[0].Number != "100%_DISCOUNT" {
		t.Fatalf("expected only literal 100%%_DISCOUNT match, got %+v", res.Items)
	}

	// Filter "contains" with literal "_" must also escape wildcards!
	res2, err := repo.Paginate(ctx, data.QuerySpec{
		TenantID: "t1",
		Filters: []data.FilterClause{
			{Key: "number", Operator: "contains", Value: "%_"},
		},
		Page:    1,
		PerPage: 10,
	}, nil)
	if err != nil {
		t.Fatalf("paginate filter contains: %v", err)
	}
	if len(res2.Items) != 1 || res2.Items[0].Number != "100%_DISCOUNT" {
		t.Fatalf("expected only literal %%_ filter match, got %+v", res2.Items)
	}

	// Unknown filter operator MUST be rejected (not silently ignored)!
	_, err = repo.Paginate(ctx, data.QuerySpec{
		TenantID: "t1",
		Filters: []data.FilterClause{
			{Key: "status", Operator: "regex_evil", Value: ".*"},
		},
	}, nil)
	if !errors.Is(err, data.ErrInvalidColumn) {
		t.Fatalf("expected ErrInvalidColumn for unknown operator, got %v", err)
	}

	// Malformed between filter (1 value instead of 2) MUST be rejected!
	_, err = repo.Paginate(ctx, data.QuerySpec{
		TenantID: "t1",
		Filters: []data.FilterClause{
			{Key: "total_cents", Operator: "between", Value: []int{100}},
		},
	}, nil)
	if !errors.Is(err, data.ErrInvalidColumn) {
		t.Fatalf("expected ErrInvalidColumn for malformed between filter, got %v", err)
	}

	// The escape character itself is also literal.
	bang := Invoice{TenantID: "t1", Number: "SALE!_2", Status: "paid", TotalCents: 4000}
	if err := repo.Create(ctx, &bang); err != nil {
		t.Fatalf("create: %v", err)
	}
	res3, err := repo.Paginate(ctx, data.QuerySpec{TenantID: "t1", Search: "!_", Page: 1, PerPage: 10}, nil)
	if err != nil {
		t.Fatalf("paginate search: %v", err)
	}
	if len(res3.Items) != 1 || res3.Items[0].Number != "SALE!_2" {
		t.Fatalf("expected only literal !_ match, got %+v", res3.Items)
	}

	// Explicitly empty AllowedColumns MUST fail closed!
	lockedRepo := laravelgo.New(laravelgo.Config[Invoice]{
		KeyOf:          func(inv Invoice) string { return strconv.FormatInt(inv.ID, 10) },
		AllowedColumns: map[string]struct{}{},
	})
	_, err = lockedRepo.Paginate(ctx, data.QuerySpec{
		Sorts: []data.SortSpec{{Column: "number", Direction: "asc"}},
	}, nil)
	if !errors.Is(err, data.ErrInvalidColumn) {
		t.Fatalf("expected fail-closed ErrInvalidColumn on empty AllowedColumns, got %v", err)
	}
}

func TestSecurityUpdateVerifiesTenantOwnership(t *testing.T) {
	client := newTestClient(t)
	ctx := client.Context()
	repo := laravelgo.New(laravelgo.Config[Invoice]{TenantColumn: "tenant_id"})

	inv := Invoice{TenantID: "t1", Number: "INV-1", Status: "paid", TotalCents: 1000}
	if err := repo.Create(ctx, &inv); err != nil {
		t.Fatalf("create: %v", err)
	}

	stolen := inv
	stolen.TenantID = "t2"
	stolen.Status = "void"
	if err := repo.Update(ctx, &stolen); !errors.Is(err, data.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for a record of another tenant, got %v", err)
	}

	inv.Status = "sent"
	if err := repo.Update(ctx, &inv); err != nil {
		t.Fatalf("update in the same tenant: %v", err)
	}
	got, err := repo.Find(ctx, strconv.FormatInt(inv.ID, 10), "t1")
	if err != nil || got.Status != "sent" {
		t.Fatalf("expected the same-tenant update only, got %+v, %v", got, err)
	}
}
