package laravelgo_test

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"

	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/data/laravelgo"
)

type Invoice struct {
	ID         int64      `db:"id" json:"id"`
	TenantID   string     `db:"tenant_id" json:"tenant_id"`
	Number     string     `db:"number" json:"number"`
	Status     string     `db:"status" json:"status"`
	TotalCents int64      `db:"total_cents" json:"total_cents"`
	SortOrder  int        `db:"sort_order" json:"sort_order"`
	CreatedAt  time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt  time.Time  `db:"updated_at" json:"updated_at"`
	DeletedAt  *time.Time `db:"deleted_at" json:"deleted_at"`
}

func newTestClient(t *testing.T) *laraveltest.Client {
	t.Helper()
	cfg := laraveltest.Config()
	cfg.Database.URL = "sqlite::memory:"

	opts := laravel.Options{
		Config:  cfg,
		Drivers: []db.Driver{sqlite.Driver},
		Migrations: []db.Migration{
			{
				Name: "2026_12_04_000001_create_invoices_table",
				Run: func(ctx context.Context) error {
					return schema.Create(ctx, "invoices", func(t *schema.Blueprint) {
						t.ID()
						t.String("tenant_id").Index()
						t.String("number")
						t.String("status")
						t.BigInteger("total_cents")
						t.Integer("sort_order").Default(0)
						t.Timestamps()
						t.SoftDeletes()
					})
				},
			},
		},
	}
	return laraveltest.New(t, opts, laraveltest.RefreshDatabase)
}

func TestLaravelGoRepositoryEndToEndSQLite(t *testing.T) {
	client := newTestClient(t)
	ctx := client.Context()

	repo := laravelgo.New(laravelgo.Config[Invoice]{
		KeyOf:            func(inv Invoice) string { return strconv.FormatInt(inv.ID, 10) },
		TenantColumn:     "tenant_id",
		SoftDeleteColumn: "deleted_at",
		SearchColumns:    []string{"number", "status"},
		TabScopes: map[string]func(*model.Builder[Invoice]) *model.Builder[Invoice]{
			"unpaid": func(q *model.Builder[Invoice]) *model.Builder[Invoice] {
				return q.WhereEq("status", "pending")
			},
		},
	})

	inv1 := Invoice{TenantID: "org_1", Number: "INV-101", Status: "pending", TotalCents: 1200, SortOrder: 2}
	inv2 := Invoice{TenantID: "org_1", Number: "INV-102", Status: "paid", TotalCents: 3800, SortOrder: 1}
	inv3 := Invoice{TenantID: "org_1", Number: "INV-103", Status: "pending", TotalCents: 2000, SortOrder: 3}
	invOther := Invoice{TenantID: "org_2", Number: "INV-999", Status: "pending", TotalCents: 9999, SortOrder: 1}

	for _, inv := range []*Invoice{&inv1, &inv2, &inv3, &invOther} {
		if err := repo.Create(ctx, inv); err != nil {
			t.Fatalf("Create %s: %v", inv.Number, err)
		}
	}

	// Cross-tenant isolation check.
	if _, err := repo.Find(ctx, repo.KeyOf(invOther), "org_1"); !errors.Is(err, data.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for cross-tenant Find, got %v", err)
	}

	// Tab + search + sort + concurrent aggregates.
	page, err := repo.Paginate(ctx, data.QuerySpec{
		TenantID: "org_1",
		TabKey:   "unpaid",
		Search:   "INV-10",
		Sorts:    []data.SortSpec{{Column: "total_cents", Direction: "desc"}},
		Page:     1,
		PerPage:  10,
	}, []data.AggregateRequest{
		{Column: "total_cents", Func: "sum"},
		{Column: "total_cents", Func: "avg"},
		{Column: "total_cents", Func: "count"},
	})
	if err != nil {
		t.Fatalf("Paginate: %v", err)
	}
	if page.Total != 2 || len(page.Items) != 2 {
		t.Fatalf("expected 2 unpaid invoices, got total=%d len=%d", page.Total, len(page.Items))
	}
	if page.Items[0].Number != "INV-103" || page.Items[1].Number != "INV-101" {
		t.Fatalf("unexpected order: %+v", page.Items)
	}
	if page.Summaries["total_cents"]["sum"] != float64(3200) {
		t.Fatalf("expected sum 3200, got %v", page.Summaries["total_cents"]["sum"])
	}
	if page.Summaries["total_cents"]["avg"] != float64(1600) {
		t.Fatalf("expected avg 1600, got %v", page.Summaries["total_cents"]["avg"])
	}

	// Soft delete + restore + reorder + force delete.
	if err := repo.Delete(ctx, repo.KeyOf(inv1), "org_1"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := repo.Find(ctx, repo.KeyOf(inv1), "org_1"); !errors.Is(err, data.ErrNotFound) {
		t.Fatalf("expected soft-deleted invoice to be excluded from Find")
	}

	trashed, err := repo.Paginate(ctx, data.QuerySpec{TenantID: "org_1", Trashed: "only"}, nil)
	if err != nil || trashed.Total != 1 || trashed.Items[0].Number != "INV-101" {
		t.Fatalf("expected 1 trashed invoice, got %+v err=%v", trashed, err)
	}

	if err := repo.Restore(ctx, repo.KeyOf(inv1), "org_1"); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if err := repo.Reorder(ctx, "sort_order", []string{repo.KeyOf(inv3), repo.KeyOf(inv1), repo.KeyOf(inv2)}, "org_1"); err != nil {
		t.Fatalf("Reorder: %v", err)
	}
	reloaded, err := repo.Find(ctx, repo.KeyOf(inv3), "org_1")
	if err != nil || reloaded.SortOrder != 1 {
		t.Fatalf("expected inv3 sort_order=1, got %d err=%v", reloaded.SortOrder, err)
	}

	// Invalid SQL column rejected before touching DB.
	if _, err := repo.Paginate(ctx, data.QuerySpec{
		TenantID: "org_1",
		Sorts:    []data.SortSpec{{Column: "1; DROP TABLE invoices", Direction: "asc"}},
	}, nil); !errors.Is(err, data.ErrInvalidColumn) {
		t.Fatalf("expected ErrInvalidColumn, got %v", err)
	}
}

func TestLaravelGoRepositoryCursorPagination(t *testing.T) {
	client := newTestClient(t)
	ctx := client.Context()
	repo := laravelgo.New(laravelgo.Config[Invoice]{
		KeyOf:        func(inv Invoice) string { return strconv.FormatInt(inv.ID, 10) },
		TenantColumn: "tenant_id",
	})
	for i := 1; i <= 5; i++ {
		inv := Invoice{TenantID: "org_1", Number: "INV-C" + strconv.Itoa(i), Status: "pending", TotalCents: int64(i * 100)}
		if err := repo.Create(ctx, &inv); err != nil {
			t.Fatalf("Create: %v", err)
		}
	}

	first, err := repo.Paginate(ctx, data.QuerySpec{
		TenantID:   "org_1",
		Pagination: "cursor",
		PerPage:    2,
		Sorts:      []data.SortSpec{{Column: "id", Direction: "asc"}},
	}, nil)
	if err != nil {
		t.Fatalf("first cursor page: %v", err)
	}
	if len(first.Items) != 2 || first.NextCursor == "" {
		t.Fatalf("expected 2 items and next cursor, got %+v", first)
	}
	second, err := repo.Paginate(ctx, data.QuerySpec{
		TenantID:   "org_1",
		Pagination: "cursor",
		PerPage:    2,
		Cursor:     first.NextCursor,
		Sorts:      []data.SortSpec{{Column: "id", Direction: "asc"}},
	}, nil)
	if err != nil {
		t.Fatalf("second cursor page: %v", err)
	}
	if len(second.Items) != 2 || second.Items[0].ID <= first.Items[1].ID {
		t.Fatalf("expected next cursor page after %d, got %+v", first.Items[1].ID, second.Items)
	}
}
