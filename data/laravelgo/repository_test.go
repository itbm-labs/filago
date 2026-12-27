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
	Paid       bool       `db:"paid" json:"paid"`
	Note       *string    `db:"note" json:"note"`
	IssuedAt   *time.Time `db:"issued_at" json:"issued_at"`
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
						t.Boolean("paid").Default(false)
						t.String("note").Nullable()
						t.Timestamp("issued_at").Nullable()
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

	// Compile-time interface assertions.
	var _ data.Repository[Invoice] = repo
	var _ data.TrashedFinder[Invoice] = repo

	inv1 := Invoice{TenantID: "org_1", Number: "INV-101", Status: "pending", TotalCents: 1200, SortOrder: 2}
	inv2 := Invoice{TenantID: "org_1", Number: "INV-102", Status: "paid", TotalCents: 3800, SortOrder: 1}
	inv3 := Invoice{TenantID: "org_1", Number: "INV-103", Status: "pending", TotalCents: 2000, SortOrder: 3}
	invOther := Invoice{TenantID: "org_2", Number: "INV-999", Status: "pending", TotalCents: 9999, SortOrder: 1}

	for _, inv := range []*Invoice{&inv1, &inv2, &inv3, &invOther} {
		if err := repo.Create(ctx, inv); err != nil {
			t.Fatalf("Create %s: %v", inv.Number, err)
		}
	}

	// Cross-tenant isolation check + ErrNotFound sentinel alias check.
	if _, err := repo.Find(ctx, repo.KeyOf(invOther), "org_1"); !errors.Is(err, data.ErrNotFound) || !errors.Is(err, laravelgo.ErrNotFound) {
		t.Fatalf("expected ErrNotFound (matching both data.ErrNotFound and laravelgo.ErrNotFound), got %v", err)
	}
	if laravelgo.ErrNotFound != data.ErrNotFound {
		t.Fatalf("expected laravelgo.ErrNotFound to alias data.ErrNotFound")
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

	// Soft delete + FindTrashed + restore + reorder + force delete.
	if err := repo.Delete(ctx, repo.KeyOf(inv1), "org_1"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := repo.Find(ctx, repo.KeyOf(inv1), "org_1"); !errors.Is(err, data.ErrNotFound) {
		t.Fatalf("expected soft-deleted invoice to be excluded from Find")
	}

	foundTrashed, isTrashed, err := repo.FindTrashed(ctx, repo.KeyOf(inv1), "org_1")
	if err != nil || !isTrashed || foundTrashed.Number != "INV-101" {
		t.Fatalf("expected FindTrashed to locate soft-deleted INV-101, got rec=%+v trashed=%v err=%v", foundTrashed, isTrashed, err)
	}
	if !repo.IsTrashed(foundTrashed) || !data.IsRecordTrashed[Invoice](repo, foundTrashed) {
		t.Fatalf("expected IsTrashed=true for soft-deleted invoice")
	}
	foundActive, activeTrashed, err := data.FindIncludingTrashed[Invoice](ctx, repo, repo.KeyOf(inv2), "org_1")
	if err != nil || activeTrashed || foundActive.Number != "INV-102" || repo.IsTrashed(foundActive) {
		t.Fatalf("expected active INV-102 with isTrashed=false, got rec=%+v trashed=%v err=%v", foundActive, activeTrashed, err)
	}
	if _, _, err := repo.FindTrashed(ctx, repo.KeyOf(invOther), "org_1"); !errors.Is(err, laravelgo.ErrNotFound) {
		t.Fatalf("expected cross-tenant FindTrashed to fail with ErrNotFound, got %v", err)
	}
	if _, _, err := repo.FindTrashed(ctx, "not-an-int", "org_1"); !errors.Is(err, data.ErrNotFound) {
		t.Fatalf("expected invalid key format FindTrashed to return ErrNotFound, got %v", err)
	}

	trashed, err := repo.Paginate(ctx, data.QuerySpec{TenantID: "org_1", Trashed: "only"}, nil)
	if err != nil || trashed.Total != 1 || trashed.Items[0].Number != "INV-101" {
		t.Fatalf("expected 1 trashed invoice, got %+v err=%v", trashed, err)
	}

	if err := repo.Restore(ctx, repo.KeyOf(inv1), "org_1"); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	restored, stillTrashed, err := repo.FindTrashed(ctx, repo.KeyOf(inv1), "org_1")
	if err != nil || stillTrashed || repo.IsTrashed(restored) {
		t.Fatalf("expected restored invoice to have isTrashed=false, got trashed=%v err=%v", stillTrashed, err)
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

func TestLaravelGoRepositoryApplyClauseOperatorsAndOrGroups(t *testing.T) {
	client := newTestClient(t)
	ctx := client.Context()

	repo := laravelgo.New(laravelgo.Config[Invoice]{
		KeyOf:        func(inv Invoice) string { return strconv.FormatInt(inv.ID, 10) },
		TenantColumn: "tenant_id",
	})

	strPtr := func(s string) *string { return &s }
	tPtr := func(y int, m time.Month, d, h int) *time.Time {
		v := time.Date(y, m, d, h, 0, 0, 0, time.UTC)
		return &v
	}

	records := []*Invoice{
		{TenantID: "org_1", Number: "ALPHA-001", Status: "pending", TotalCents: 100, Paid: false, Note: strPtr("vip priority"), IssuedAt: tPtr(2026, 1, 10, 9)},
		{TenantID: "org_1", Number: "BETA-002", Status: "paid", TotalCents: 500, Paid: true, Note: nil, IssuedAt: tPtr(2026, 2, 15, 18)},
		{TenantID: "org_1", Number: "GAMMA-003", Status: "refunded", TotalCents: 900, Paid: false, Note: strPtr("regular order"), IssuedAt: tPtr(2026, 3, 20, 12)},
		{TenantID: "org_1", Number: "ALPHA-999", Status: "void", TotalCents: 1500, Paid: true, Note: strPtr("archived"), IssuedAt: tPtr(2026, 4, 25, 21)},
	}
	for _, rec := range records {
		if err := repo.Create(ctx, rec); err != nil {
			t.Fatalf("Create %s: %v", rec.Number, err)
		}
	}

	queryNumbers := func(t *testing.T, clause data.FilterClause) []string {
		t.Helper()
		res, err := repo.Paginate(ctx, data.QuerySpec{
			TenantID: "org_1",
			Filters:  []data.FilterClause{clause},
			Sorts:    []data.SortSpec{{Column: "total_cents", Direction: "asc"}},
			PerPage:  20,
		}, nil)
		if err != nil {
			t.Fatalf("Paginate(%+v): %v", clause, err)
		}
		out := make([]string, len(res.Items))
		for i, item := range res.Items {
			out[i] = item.Number
		}
		return out
	}

	assertEqual := func(t *testing.T, name string, got, want []string) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("%s: got %v, want %v", name, got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("%s: index %d got %q, want %q (all=%v)", name, i, got[i], want[i], got)
			}
		}
	}

	// Standalone checks (useOr == false) AND OR-branch checks (useOr == true, paired with a disjoint first clause).
	// Pairing with {Key: "status", Operator: "eq", Value: "pending"} (ALPHA-001) ensures useOr MUST widen the set!
	cases := []struct {
		name      string
		clause    data.FilterClause
		wantAlone []string
		wantOr    []string // combined with status == "pending" (ALPHA-001) via OR
	}{
		{
			name:      "in",
			clause:    data.FilterClause{Key: "status", Operator: "in", Value: []string{"paid", "void"}},
			wantAlone: []string{"BETA-002", "ALPHA-999"},
			wantOr:    []string{"ALPHA-001", "BETA-002", "ALPHA-999"},
		},
		{
			name:      "not_in",
			clause:    data.FilterClause{Key: "status", Operator: "not_in", Value: []string{"pending", "paid", "void"}},
			wantAlone: []string{"GAMMA-003"},
			wantOr:    []string{"ALPHA-001", "GAMMA-003"},
		},
		{
			name:      "null",
			clause:    data.FilterClause{Key: "note", Operator: "null"},
			wantAlone: []string{"BETA-002"},
			wantOr:    []string{"ALPHA-001", "BETA-002"},
		},
		{
			name:      "not_null",
			clause:    data.FilterClause{Key: "note", Operator: "not_null"},
			wantAlone: []string{"ALPHA-001", "GAMMA-003", "ALPHA-999"},
			wantOr:    []string{"ALPHA-001", "GAMMA-003", "ALPHA-999"},
		},
		{
			name:      "between",
			clause:    data.FilterClause{Key: "total_cents", Operator: "between", Value: []int64{400, 1000}},
			wantAlone: []string{"BETA-002", "GAMMA-003"},
			wantOr:    []string{"ALPHA-001", "BETA-002", "GAMMA-003"},
		},
		{
			name:      "not_contains",
			clause:    data.FilterClause{Key: "number", Operator: "not_contains", Value: "alpha"},
			wantAlone: []string{"BETA-002", "GAMMA-003"},
			wantOr:    []string{"ALPHA-001", "BETA-002", "GAMMA-003"},
		},
		{
			name:      "starts_with",
			clause:    data.FilterClause{Key: "number", Operator: "starts_with", Value: "gamma"},
			wantAlone: []string{"GAMMA-003"},
			wantOr:    []string{"ALPHA-001", "GAMMA-003"},
		},
		{
			name:      "ends_with",
			clause:    data.FilterClause{Key: "number", Operator: "ends_with", Value: "999"},
			wantAlone: []string{"ALPHA-999"},
			wantOr:    []string{"ALPHA-001", "ALPHA-999"},
		},
		{
			name:      "date_eq",
			clause:    data.FilterClause{Key: "issued_at", Operator: "date_eq", Value: "2026-02-15"},
			wantAlone: []string{"BETA-002"},
			wantOr:    []string{"ALPHA-001", "BETA-002"},
		},
		{
			name:      "date_gt",
			clause:    data.FilterClause{Key: "issued_at", Operator: "date_gt", Value: "2026-03-01"},
			wantAlone: []string{"GAMMA-003", "ALPHA-999"},
			wantOr:    []string{"ALPHA-001", "GAMMA-003", "ALPHA-999"},
		},
		{
			name:      "date_lt",
			clause:    data.FilterClause{Key: "issued_at", Operator: "date_lt", Value: "2026-02-20"},
			wantAlone: []string{"ALPHA-001", "BETA-002"},
			wantOr:    []string{"ALPHA-001", "BETA-002"},
		},
		{
			name:      "is_true",
			clause:    data.FilterClause{Key: "paid", Operator: "is_true"},
			wantAlone: []string{"BETA-002", "ALPHA-999"},
			wantOr:    []string{"ALPHA-001", "BETA-002", "ALPHA-999"},
		},
		{
			name:      "is_false",
			clause:    data.FilterClause{Key: "paid", Operator: "is_false"},
			wantAlone: []string{"ALPHA-001", "GAMMA-003"},
			wantOr:    []string{"ALPHA-001", "GAMMA-003"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertEqual(t, tc.name+" standalone", queryNumbers(t, tc.clause), tc.wantAlone)

			orClause := data.FilterClause{
				Combiner: "or",
				Children: []data.FilterClause{
					{Key: "status", Operator: "eq", Value: "pending"},
					tc.clause,
				},
			}
			assertEqual(t, tc.name+" or_group", queryNumbers(t, orClause), tc.wantOr)
		})
	}
}

// -----------------------------------------------------------------------------
// Relation models for WithCounts, WithAggregates, and RelatedRepository tests
// -----------------------------------------------------------------------------

type Commentable interface {
	commentableMarker()
}

type Author struct {
	ID            int64     `db:"id" json:"id"`
	TenantID      string    `db:"tenant_id" json:"tenant_id"`
	Name          string    `db:"name" json:"name"`
	Email         string    `db:"email" json:"email"`
	Articles      []Article `json:"articles,omitzero" model:"has_many"`
	ArticlesCount *int      `json:"articles_count,omitzero" model:"count"`
	ArticlesSum   *int64    `json:"articles_sum,omitzero" model:"sum=articles.votes"`
	ArticlesAvg   *float64  `json:"articles_avg,omitzero" model:"avg=articles.votes"`
	ArticlesMin   *int64    `json:"articles_min,omitzero" model:"min=articles.votes"`
	ArticlesMax   *int64    `json:"articles_max,omitzero" model:"max=articles.votes"`
	HasArticles   *bool     `json:"has_articles,omitzero" model:"exists=articles"`
}

type Article struct {
	ID        int64     `db:"id" json:"id"`
	TenantID  string    `db:"tenant_id" json:"tenant_id"`
	AuthorID  int64     `db:"author_id" json:"author_id"`
	Title     string    `db:"title" json:"title"`
	Votes     int64     `db:"votes" json:"votes"`
	Comments  []Comment `json:"comments,omitzero" model:"has_many"`
	Tags      []Tag     `json:"tags,omitzero" model:"belongs_to_many"`
	Remarks   []Remark  `json:"remarks,omitzero" model:"morph_many,name=commentable"`
	Topics    []Topic   `json:"topics,omitzero" model:"morph_to_many,name=topicable"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
	UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
}

func (*Article) commentableMarker() {}

type Video struct {
	ID      int64    `db:"id" json:"id"`
	Title   string   `db:"title" json:"title"`
	Remarks []Remark `json:"remarks,omitzero" model:"morph_many,name=commentable"`
	Topics  []Topic  `json:"topics,omitzero" model:"morph_to_many,name=topicable"`
}

func (*Video) commentableMarker() {}

type Comment struct {
	ID        int64      `db:"id" json:"id"`
	TenantID  string     `db:"tenant_id" json:"tenant_id"`
	ArticleID *int64     `db:"article_id" json:"article_id"`
	Article   *Article   `json:"article,omitzero" model:"belongs_to"`
	Body      string     `db:"body" json:"body"`
	SortOrder int        `db:"sort_order" json:"sort_order"`
	CreatedAt time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt time.Time  `db:"updated_at" json:"updated_at"`
	DeletedAt *time.Time `db:"deleted_at" json:"deleted_at"`
}

type Tag struct {
	ID        int64     `db:"id" json:"id"`
	Name      string    `db:"name" json:"name"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
	UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
}

type Remark struct {
	ID              int64       `db:"id" json:"id"`
	Body            string      `db:"body" json:"body"`
	CommentableType *string     `db:"commentable_type" json:"commentable_type"`
	CommentableID   *int64      `db:"commentable_id" json:"commentable_id"`
	Commentable     Commentable `json:"commentable,omitzero" model:"morph_to"`
	CreatedAt       time.Time   `db:"created_at" json:"created_at"`
	UpdatedAt       time.Time   `db:"updated_at" json:"updated_at"`
}

type Topic struct {
	ID   int64  `db:"id" json:"id"`
	Name string `db:"name" json:"name"`
}

type Project struct {
	ID           int64         `db:"id" json:"id"`
	Name         string        `db:"name" json:"name"`
	Environments []Environment `json:"environments,omitzero" model:"has_many"`
	Deployments  []Deployment  `json:"deployments,omitzero" model:"has_many_through,through=environments.deployments"`
}

type Environment struct {
	ID          int64        `db:"id" json:"id"`
	ProjectID   int64        `db:"project_id" json:"project_id"`
	Name        string       `db:"name" json:"name"`
	Deployments []Deployment `json:"deployments,omitzero" model:"has_many"`
}

type Deployment struct {
	ID            int64  `db:"id" json:"id"`
	EnvironmentID int64  `db:"environment_id" json:"environment_id"`
	CommitSHA     string `db:"commit_sha" json:"commit_sha"`
}

func newRelationsTestClient(t *testing.T) *laraveltest.Client {
	t.Helper()
	cfg := laraveltest.Config()
	cfg.Database.URL = "sqlite::memory:"

	opts := laravel.Options{
		Config:  cfg,
		Drivers: []db.Driver{sqlite.Driver},
		Morphs:  []any{Article{}, Video{}},
		Migrations: []db.Migration{
			{
				Name: "2026_12_06_000001_create_relations_tables",
				Run: func(ctx context.Context) error {
					if err := schema.Create(ctx, "authors", func(t *schema.Blueprint) {
						t.ID()
						t.String("tenant_id").Index()
						t.String("name")
						t.String("email")
					}); err != nil {
						return err
					}
					if err := schema.Create(ctx, "articles", func(t *schema.Blueprint) {
						t.ID()
						t.String("tenant_id").Index()
						t.BigInteger("author_id")
						t.String("title")
						t.BigInteger("votes").Default(0)
						t.Timestamps()
					}); err != nil {
						return err
					}
					if err := schema.Create(ctx, "videos", func(t *schema.Blueprint) {
						t.ID()
						t.String("title")
					}); err != nil {
						return err
					}
					if err := schema.Create(ctx, "comments", func(t *schema.Blueprint) {
						t.ID()
						t.String("tenant_id").Default("org_1")
						t.BigInteger("article_id").Nullable()
						t.String("body")
						t.Integer("sort_order").Default(0)
						t.Timestamps()
						t.SoftDeletes()
					}); err != nil {
						return err
					}
					if err := schema.Create(ctx, "tags", func(t *schema.Blueprint) {
						t.ID()
						t.String("name")
						t.Timestamps()
					}); err != nil {
						return err
					}
					if err := schema.Create(ctx, "article_tag", func(t *schema.Blueprint) {
						t.ID()
						t.BigInteger("article_id")
						t.BigInteger("tag_id")
						t.Boolean("pinned").Default(false)
						t.Timestamps()
					}); err != nil {
						return err
					}
					if err := schema.Create(ctx, "remarks", func(t *schema.Blueprint) {
						t.ID()
						t.String("body")
						t.NullableMorphs("commentable")
						t.Timestamps()
					}); err != nil {
						return err
					}
					if err := schema.Create(ctx, "topics", func(t *schema.Blueprint) {
						t.ID()
						t.String("name")
					}); err != nil {
						return err
					}
					if err := schema.Create(ctx, "topicables", func(t *schema.Blueprint) {
						t.BigInteger("topic_id")
						t.Morphs("topicable")
					}); err != nil {
						return err
					}
					if err := schema.Create(ctx, "projects", func(t *schema.Blueprint) {
						t.ID()
						t.String("name")
					}); err != nil {
						return err
					}
					if err := schema.Create(ctx, "environments", func(t *schema.Blueprint) {
						t.ID()
						t.BigInteger("project_id")
						t.String("name")
					}); err != nil {
						return err
					}
					return schema.Create(ctx, "deployments", func(t *schema.Blueprint) {
						t.ID()
						t.BigInteger("environment_id")
						t.String("commit_sha")
					})
				},
			},
		},
	}
	return laraveltest.New(t, opts, laraveltest.RefreshDatabase)
}

func TestLaravelGoRepositoryWithCountsAndWithAggregates(t *testing.T) {
	client := newRelationsTestClient(t)
	ctx := client.Context()

	authorRepo := laravelgo.New(laravelgo.Config[Author]{
		TenantColumn: "tenant_id",
	})

	a1 := Author{TenantID: "org_1", Name: "Ada", Email: "ada@example.com"}
	a2 := Author{TenantID: "org_1", Name: "Grace", Email: "grace@example.com"}
	if err := authorRepo.Create(ctx, &a1); err != nil {
		t.Fatalf("create a1: %v", err)
	}
	if err := authorRepo.Create(ctx, &a2); err != nil {
		t.Fatalf("create a2: %v", err)
	}

	for _, art := range []*Article{
		{TenantID: "org_1", AuthorID: a1.ID, Title: "One", Votes: 10},
		{TenantID: "org_1", AuthorID: a1.ID, Title: "Two", Votes: 30},
		{TenantID: "org_1", AuthorID: a1.ID, Title: "Three", Votes: 50},
	} {
		if err := model.Create(ctx, art); err != nil {
			t.Fatalf("create article: %v", err)
		}
	}

	// Offset Paginate with WithCounts + all WithAggregates (sum, avg, min, max, exists, duplicate count deduped).
	spec := data.QuerySpec{
		TenantID:   "org_1",
		Sorts:      []data.SortSpec{{Column: "id", Direction: "asc"}},
		WithCounts: []string{"articles"},
		WithAggregates: []data.RelationAggregate{
			{Relation: "articles", Func: "count"},
			{Relation: "articles", Column: "votes", Func: "sum"},
			{Relation: "articles", Column: "votes", Func: "avg"},
			{Relation: "articles", Column: "votes", Func: "min"},
			{Relation: "articles", Column: "votes", Func: "max"},
			{Relation: "articles", Func: "exists"},
		},
	}
	page, err := authorRepo.Paginate(ctx, spec, nil)
	if err != nil {
		t.Fatalf("Paginate with counts/aggregates: %v", err)
	}
	if len(page.Items) != 2 {
		t.Fatalf("expected 2 authors, got %d", len(page.Items))
	}

	ada := page.Items[0]
	if ada.ArticlesCount == nil || *ada.ArticlesCount != 3 {
		t.Fatalf("expected Ada ArticlesCount=3, got %v", ada.ArticlesCount)
	}
	if ada.ArticlesSum == nil || *ada.ArticlesSum != 90 {
		t.Fatalf("expected Ada ArticlesSum=90, got %v", ada.ArticlesSum)
	}
	if ada.ArticlesAvg == nil || *ada.ArticlesAvg != 30 {
		t.Fatalf("expected Ada ArticlesAvg=30, got %v", ada.ArticlesAvg)
	}
	if ada.ArticlesMin == nil || *ada.ArticlesMin != 10 {
		t.Fatalf("expected Ada ArticlesMin=10, got %v", ada.ArticlesMin)
	}
	if ada.ArticlesMax == nil || *ada.ArticlesMax != 50 {
		t.Fatalf("expected Ada ArticlesMax=50, got %v", ada.ArticlesMax)
	}
	if ada.HasArticles == nil || !*ada.HasArticles {
		t.Fatalf("expected Ada HasArticles=true, got %v", ada.HasArticles)
	}

	grace := page.Items[1]
	if grace.ArticlesCount == nil || *grace.ArticlesCount != 0 {
		t.Fatalf("expected Grace ArticlesCount=0, got %v", grace.ArticlesCount)
	}
	if grace.HasArticles == nil || *grace.HasArticles {
		t.Fatalf("expected Grace HasArticles=false, got %v", grace.HasArticles)
	}
	if grace.ArticlesSum != nil {
		t.Fatalf("expected Grace ArticlesSum=nil when no related rows, got %v", *grace.ArticlesSum)
	}

	// Cursor pagination must also load WithCounts and WithAggregates.
	cursorSpec := spec
	cursorSpec.Pagination = "cursor"
	cursorSpec.PerPage = 1
	cursorPage, err := authorRepo.Paginate(ctx, cursorSpec, nil)
	if err != nil {
		t.Fatalf("CursorPaginate with counts/aggregates: %v", err)
	}
	if len(cursorPage.Items) != 1 || cursorPage.Items[0].ArticlesCount == nil || *cursorPage.Items[0].ArticlesCount != 3 {
		t.Fatalf("expected cursor page item with ArticlesCount=3, got %+v", cursorPage.Items)
	}

	// Security validation: invalid/unregistered relations, columns, or SQL injection MUST return ErrInvalidColumn (never panic!).
	invalidSpecs := []data.QuerySpec{
		{TenantID: "org_1", WithCounts: []string{"nonexistent; DROP TABLE authors"}},
		{TenantID: "org_1", WithAggregates: []data.RelationAggregate{{Relation: "articles", Column: "evil_col", Func: "sum"}}},
		{TenantID: "org_1", WithAggregates: []data.RelationAggregate{{Relation: "articles", Column: "votes", Func: "drop"}}},
		{TenantID: "org_1", WithAggregates: []data.RelationAggregate{{Relation: "articles", Column: "votes", Func: "exists"}}},
		{TenantID: "org_1", EagerLoads: []string{"unknown_rel"}},
		{TenantID: "org_1", Sorts: []data.SortSpec{{Column: "articles", Direction: "asc"}}},
	}
	for i, bad := range invalidSpecs {
		if _, err := authorRepo.Paginate(ctx, bad, nil); !errors.Is(err, data.ErrInvalidColumn) {
			t.Fatalf("invalid spec %d (%+v): expected ErrInvalidColumn, got %v", i, bad, err)
		}
	}
}

func TestLaravelGoRelatedRepositoryAllRelationTypes(t *testing.T) {
	client := newRelationsTestClient(t)
	ctx := client.Context()

	// Compile-time interface checks.
	var _ data.Repository[Comment] = (*laravelgo.RelatedRepository[Article, Comment])(nil)
	var _ data.TrashedFinder[Comment] = (*laravelgo.RelatedRepository[Article, Comment])(nil)
	var _ data.PivotRepository[Article, Tag] = (*laravelgo.RelatedRepository[Article, Tag])(nil)
	var _ data.AssociateRepository[Article, Comment] = (*laravelgo.RelatedRepository[Article, Comment])(nil)

	author := Author{TenantID: "org_1", Name: "Linus", Email: "linus@example.com"}
	if err := model.Create(ctx, &author); err != nil {
		t.Fatalf("create author: %v", err)
	}
	art1 := Article{TenantID: "org_1", AuthorID: author.ID, Title: "Go Generics"}
	art2 := Article{TenantID: "org_1", AuthorID: author.ID, Title: "Laravel Go"}
	if err := model.Create(ctx, &art1); err != nil {
		t.Fatalf("create art1: %v", err)
	}
	if err := model.Create(ctx, &art2); err != nil {
		t.Fatalf("create art2: %v", err)
	}
	vid1 := Video{Title: "Intro Video"}
	if err := model.Create(ctx, &vid1); err != nil {
		t.Fatalf("create vid1: %v", err)
	}

	// 1. has_many: CRUD, soft deletes, FindTrashed, Reorder, Associate, Dissociate, cross-parent isolation.
	t.Run("has_many", func(t *testing.T) {
		commentsRel := laravelgo.NewRelated[Article, Comment](laravelgo.RelatedConfig[Article, Comment]{
			Relation:         "comments",
			TenantColumn:     "tenant_id",
			SoftDeleteColumn: "deleted_at",
		})
		if commentsRel.Kind() != "has_many" || commentsRel.Relation() != "comments" {
			t.Fatalf("unexpected kind=%q relation=%q", commentsRel.Kind(), commentsRel.Relation())
		}
		// Unbound Paginate returns ErrNoParent.
		if _, err := commentsRel.Paginate(ctx, data.QuerySpec{}, nil); !errors.Is(err, laravelgo.ErrNoParent) {
			t.Fatalf("expected ErrNoParent on unbound RelatedRepository, got %v", err)
		}
		// Pivot methods on has_many must return error, not panic.
		if err := commentsRel.Attach(ctx, art1, "1", nil); err == nil {
			t.Fatalf("expected error calling Attach on has_many relation")
		}

		art1Comments := commentsRel.ForParent(art1)
		art2Comments := commentsRel.ForParent(art2)

		c1 := Comment{TenantID: "org_1", Body: "First comment", SortOrder: 2}
		c2 := Comment{TenantID: "org_1", Body: "Second comment", SortOrder: 1}
		cOther := Comment{TenantID: "org_1", Body: "Other article comment", SortOrder: 1}
		if err := art1Comments.Create(ctx, &c1); err != nil {
			t.Fatalf("Create c1: %v", err)
		}
		if err := art1Comments.Create(ctx, &c2); err != nil {
			t.Fatalf("Create c2: %v", err)
		}
		if err := art2Comments.Create(ctx, &cOther); err != nil {
			t.Fatalf("Create cOther: %v", err)
		}

		// Cross-parent isolation.
		if _, err := art1Comments.Find(ctx, art1Comments.KeyOf(cOther), "org_1"); !errors.Is(err, data.ErrNotFound) {
			t.Fatalf("expected ErrNotFound for child belonging to another parent, got %v", err)
		}

		page, err := commentsRel.ForParent(art1).Paginate(ctx, data.QuerySpec{TenantID: "org_1"}, nil)
		if err != nil || page.Total != 2 {
			t.Fatalf("expected 2 comments on art1, got total=%d err=%v", page.Total, err)
		}

		// Update, Reorder, Delete (soft), FindTrashed, Restore.
		c1.Body = "Updated first comment"
		if err := art1Comments.Update(ctx, &c1); err != nil {
			t.Fatalf("Update c1: %v", err)
		}
		if err := art1Comments.Reorder(ctx, "sort_order", []string{art1Comments.KeyOf(c2), art1Comments.KeyOf(c1)}, "org_1"); err != nil {
			t.Fatalf("Reorder: %v", err)
		}
		gotC2, err := art1Comments.Find(ctx, art1Comments.KeyOf(c2), "org_1")
		if err != nil || gotC2.SortOrder != 1 {
			t.Fatalf("expected c2 sort_order=1, got %d err=%v", gotC2.SortOrder, err)
		}
		if err := art1Comments.Delete(ctx, art1Comments.KeyOf(c1), "org_1"); err != nil {
			t.Fatalf("Soft delete c1: %v", err)
		}
		trashedC1, isTrashed, err := art1Comments.FindTrashed(ctx, art1Comments.KeyOf(c1), "org_1")
		if err != nil || !isTrashed || trashedC1.Body != "Updated first comment" {
			t.Fatalf("expected FindTrashed to return soft-deleted c1, got %+v trashed=%v err=%v", trashedC1, isTrashed, err)
		}
		if err := art1Comments.Restore(ctx, art1Comments.KeyOf(c1), "org_1"); err != nil {
			t.Fatalf("Restore c1: %v", err)
		}

		// Associate & Dissociate an unattached comment.
		orphan := Comment{TenantID: "org_1", Body: "Orphan comment"}
		if err := model.Create(ctx, &orphan); err != nil {
			t.Fatalf("create orphan: %v", err)
		}
		if err := commentsRel.Associate(ctx, art1, commentsRel.KeyOf(orphan)); err != nil {
			t.Fatalf("Associate orphan: %v", err)
		}
		if _, err := art1Comments.Find(ctx, commentsRel.KeyOf(orphan), "org_1"); err != nil {
			t.Fatalf("expected orphan associated with art1: %v", err)
		}
		// Dissociate from wrong parent must fail with ErrNotFound.
		if err := commentsRel.Dissociate(ctx, art2, commentsRel.KeyOf(orphan)); !errors.Is(err, data.ErrNotFound) {
			t.Fatalf("expected ErrNotFound dissociating from wrong parent, got %v", err)
		}
		if err := commentsRel.Dissociate(ctx, art1, commentsRel.KeyOf(orphan)); err != nil {
			t.Fatalf("Dissociate orphan: %v", err)
		}
		if _, err := art1Comments.Find(ctx, commentsRel.KeyOf(orphan), "org_1"); !errors.Is(err, data.ErrNotFound) {
			t.Fatalf("expected orphan dissociated from art1, got %v", err)
		}
		// ForceDelete permanently removes c2.
		if err := art1Comments.ForceDelete(ctx, art1Comments.KeyOf(c2), "org_1"); err != nil {
			t.Fatalf("ForceDelete c2: %v", err)
		}
		if _, _, err := art1Comments.FindTrashed(ctx, art1Comments.KeyOf(c2), "org_1"); !errors.Is(err, data.ErrNotFound) {
			t.Fatalf("expected c2 gone after ForceDelete, got %v", err)
		}
	})

	// 2. has_many_through: read/paginate through intermediate table; Create rejected safely.
	t.Run("has_many_through", func(t *testing.T) {
		proj1 := Project{Name: "Alpha"}
		proj2 := Project{Name: "Beta"}
		_ = model.Create(ctx, &proj1)
		_ = model.Create(ctx, &proj2)
		envProd := Environment{ProjectID: proj1.ID, Name: "prod"}
		envStage := Environment{ProjectID: proj1.ID, Name: "staging"}
		envOther := Environment{ProjectID: proj2.ID, Name: "prod"}
		_ = model.Create(ctx, &envProd)
		_ = model.Create(ctx, &envStage)
		_ = model.Create(ctx, &envOther)

		dep1 := Deployment{EnvironmentID: envProd.ID, CommitSHA: "aaa111"}
		dep2 := Deployment{EnvironmentID: envStage.ID, CommitSHA: "bbb222"}
		depOther := Deployment{EnvironmentID: envOther.ID, CommitSHA: "zzz999"}
		_ = model.Create(ctx, &dep1)
		_ = model.Create(ctx, &dep2)
		_ = model.Create(ctx, &depOther)

		rel := laravelgo.NewRelated[Project, Deployment](laravelgo.RelatedConfig[Project, Deployment]{
			Relation: "deployments",
		})
		if rel.Kind() != "has_many_through" {
			t.Fatalf("expected has_many_through, got %q", rel.Kind())
		}
		page, err := rel.ForParent(proj1).Paginate(ctx, data.QuerySpec{
			Sorts: []data.SortSpec{{Column: "commit_sha", Direction: "asc"}},
		}, nil)
		if err != nil {
			t.Fatalf("PaginateFor has_many_through: %v", err)
		}
		if page.Total != 2 || page.Items[0].CommitSHA != "aaa111" || page.Items[1].CommitSHA != "bbb222" {
			t.Fatalf("unexpected deployments for proj1: %+v", page.Items)
		}
		if _, err := rel.ForParent(proj1).Find(ctx, rel.KeyOf(depOther), ""); !errors.Is(err, data.ErrNotFound) {
			t.Fatalf("expected ErrNotFound for depOther under proj1, got %v", err)
		}
		// Read-only through relation must return error on Create (never panic).
		newDep := Deployment{CommitSHA: "ccc333"}
		if err := rel.ForParent(proj1).Create(ctx, &newDep); err == nil {
			t.Fatalf("expected error calling Create on has_many_through relation")
		}
	})

	// 3. belongs_to_many: Create, Attach, AttachWith pivot, Detach, Sync, ForceDelete.
	t.Run("belongs_to_many", func(t *testing.T) {
		tagsRel := laravelgo.NewRelated[Article, Tag](laravelgo.RelatedConfig[Article, Tag]{
			Relation: "tags",
		})
		if tagsRel.Kind() != "belongs_to_many" {
			t.Fatalf("expected belongs_to_many, got %q", tagsRel.Kind())
		}
		// Associate on belongs_to_many must return error, not panic.
		if err := tagsRel.Associate(ctx, art1, "1"); err == nil {
			t.Fatalf("expected error calling Associate on belongs_to_many")
		}

		tGo := Tag{Name: "go"}
		tSQL := Tag{Name: "sql"}
		tUI := Tag{Name: "ui"}
		_ = model.Create(ctx, &tGo)
		_ = model.Create(ctx, &tSQL)
		_ = model.Create(ctx, &tUI)

		// Attach without pivot and with pivot columns.
		if err := tagsRel.Attach(ctx, art1, tagsRel.KeyOf(tGo), nil); err != nil {
			t.Fatalf("Attach tGo: %v", err)
		}
		if err := tagsRel.Attach(ctx, art1, tagsRel.KeyOf(tSQL), map[string]any{"pinned": true}); err != nil {
			t.Fatalf("AttachWith tSQL: %v", err)
		}
		// Verify pivot column written in join table.
		pinnedVal, err := db.Table("article_tag").
			Where("article_id", "=", art1.ID).
			Where("tag_id", "=", tSQL.ID).
			Value[bool](ctx, "pinned")
		if err != nil || !pinnedVal {
			t.Fatalf("expected pinned=true in article_tag join row, got %v err=%v", pinnedVal, err)
		}

		page, err := tagsRel.ForParent(art1).Paginate(ctx, data.QuerySpec{
			Sorts: []data.SortSpec{{Column: "name", Direction: "asc"}},
		}, nil)
		if err != nil || page.Total != 2 || page.Items[0].Name != "go" || page.Items[1].Name != "sql" {
			t.Fatalf("expected [go, sql] on art1, got %+v err=%v", page.Items, err)
		}

		// Sync replaces [go, sql] with [sql, ui].
		if err := tagsRel.Sync(ctx, art1, []string{tagsRel.KeyOf(tSQL), tagsRel.KeyOf(tUI)}); err != nil {
			t.Fatalf("Sync: %v", err)
		}
		page, err = tagsRel.ForParent(art1).Paginate(ctx, data.QuerySpec{
			Sorts: []data.SortSpec{{Column: "name", Direction: "asc"}},
		}, nil)
		if err != nil || page.Total != 2 || page.Items[0].Name != "sql" || page.Items[1].Name != "ui" {
			t.Fatalf("expected [sql, ui] after Sync, got %+v err=%v", page.Items, err)
		}

		// Detach removes sql.
		if err := tagsRel.Detach(ctx, art1, tagsRel.KeyOf(tSQL)); err != nil {
			t.Fatalf("Detach: %v", err)
		}
		page, err = tagsRel.ForParent(art1).Paginate(ctx, data.QuerySpec{}, nil)
		if err != nil || page.Total != 1 || page.Items[0].Name != "ui" {
			t.Fatalf("expected [ui] after Detach, got %+v err=%v", page.Items, err)
		}

		// Create inserts both Tag and join row atomically.
		tCreated := Tag{Name: "laravel"}
		if err := tagsRel.ForParent(art1).Create(ctx, &tCreated); err != nil {
			t.Fatalf("Create related tag: %v", err)
		}
		page, err = tagsRel.ForParent(art1).Paginate(ctx, data.QuerySpec{}, nil)
		if err != nil || page.Total != 2 {
			t.Fatalf("expected 2 tags after Create, got total=%d err=%v", page.Total, err)
		}

		// ForceDelete detaches and deletes tag.
		if err := tagsRel.ForParent(art1).ForceDelete(ctx, tagsRel.KeyOf(tCreated), ""); err != nil {
			t.Fatalf("ForceDelete related tag: %v", err)
		}
		if err := tagsRel.Sync(ctx, art1, nil); err != nil {
			t.Fatalf("Sync empty: %v", err)
		}
		page, err = tagsRel.ForParent(art1).Paginate(ctx, data.QuerySpec{}, nil)
		if err != nil || page.Total != 0 {
			t.Fatalf("expected 0 tags after empty Sync, got total=%d err=%v", page.Total, err)
		}
	})

	// 4. morph_many: Create, Associate, Dissociate, morph type isolation.
	t.Run("morph_many", func(t *testing.T) {
		artRemarks := laravelgo.NewRelated[Article, Remark](laravelgo.RelatedConfig[Article, Remark]{
			Relation: "remarks",
		})
		vidRemarks := laravelgo.NewRelated[Video, Remark](laravelgo.RelatedConfig[Video, Remark]{
			Relation: "remarks",
		})
		if artRemarks.Kind() != "morph_many" {
			t.Fatalf("expected morph_many, got %q", artRemarks.Kind())
		}

		r1 := Remark{Body: "Article remark"}
		r2 := Remark{Body: "Video remark"}
		if err := artRemarks.ForParent(art1).Create(ctx, &r1); err != nil {
			t.Fatalf("Create article remark: %v", err)
		}
		if err := vidRemarks.ForParent(vid1).Create(ctx, &r2); err != nil {
			t.Fatalf("Create video remark: %v", err)
		}

		// Article and Video both have ID=1, so morph_type MUST isolate them!
		artPage, err := artRemarks.ForParent(art1).Paginate(ctx, data.QuerySpec{}, nil)
		if err != nil || artPage.Total != 1 || artPage.Items[0].Body != "Article remark" {
			t.Fatalf("expected only article remark, got %+v err=%v", artPage.Items, err)
		}
		vidPage, err := vidRemarks.ForParent(vid1).Paginate(ctx, data.QuerySpec{}, nil)
		if err != nil || vidPage.Total != 1 || vidPage.Items[0].Body != "Video remark" {
			t.Fatalf("expected only video remark, got %+v err=%v", vidPage.Items, err)
		}

		// Associate & Dissociate on morph_many (with inverse morph_to relation).
		artRemarksWithInverse := laravelgo.NewRelated[Article, Remark](laravelgo.RelatedConfig[Article, Remark]{
			Relation:        "remarks",
			InverseRelation: "commentable",
		})
		loose := Remark{Body: "Unattached remark"}
		if err := model.Create(ctx, &loose); err != nil {
			t.Fatalf("create loose remark: %v", err)
		}
		if err := artRemarksWithInverse.Associate(ctx, art1, artRemarks.KeyOf(loose)); err != nil {
			t.Fatalf("Associate morph_many: %v", err)
		}
		artPage, err = artRemarks.ForParent(art1).Paginate(ctx, data.QuerySpec{}, nil)
		if err != nil || artPage.Total != 2 {
			t.Fatalf("expected 2 remarks on art1 after Associate, got total=%d err=%v", artPage.Total, err)
		}
		if err := artRemarks.Dissociate(ctx, art1, artRemarks.KeyOf(loose)); err != nil {
			t.Fatalf("Dissociate morph_many: %v", err)
		}
		artPage, err = artRemarks.ForParent(art1).Paginate(ctx, data.QuerySpec{}, nil)
		if err != nil || artPage.Total != 1 {
			t.Fatalf("expected 1 remark on art1 after Dissociate, got total=%d err=%v", artPage.Total, err)
		}
	})

	// 5. morph_to_many: Attach, Detach, Sync, Create, morph type isolation.
	t.Run("morph_to_many", func(t *testing.T) {
		artTopics := laravelgo.NewRelated[Article, Topic](laravelgo.RelatedConfig[Article, Topic]{
			Relation: "topics",
		})
		vidTopics := laravelgo.NewRelated[Video, Topic](laravelgo.RelatedConfig[Video, Topic]{
			Relation: "topics",
		})
		if artTopics.Kind() != "morph_to_many" {
			t.Fatalf("expected morph_to_many, got %q", artTopics.Kind())
		}

		topBackend := Topic{Name: "backend"}
		topMedia := Topic{Name: "media"}
		_ = model.Create(ctx, &topBackend)
		_ = model.Create(ctx, &topMedia)

		if err := artTopics.Attach(ctx, art1, artTopics.KeyOf(topBackend), nil); err != nil {
			t.Fatalf("Attach morph_to_many art1: %v", err)
		}
		if err := vidTopics.Attach(ctx, vid1, vidTopics.KeyOf(topMedia), nil); err != nil {
			t.Fatalf("Attach morph_to_many vid1: %v", err)
		}

		// Morph type isolation when art1.ID == vid1.ID == 1.
		artPage, err := artTopics.ForParent(art1).Paginate(ctx, data.QuerySpec{}, nil)
		if err != nil || artPage.Total != 1 || artPage.Items[0].Name != "backend" {
			t.Fatalf("expected [backend] on art1, got %+v err=%v", artPage.Items, err)
		}
		vidPage, err := vidTopics.ForParent(vid1).Paginate(ctx, data.QuerySpec{}, nil)
		if err != nil || vidPage.Total != 1 || vidPage.Items[0].Name != "media" {
			t.Fatalf("expected [media] on vid1, got %+v err=%v", vidPage.Items, err)
		}

		// Sync & Detach.
		if err := artTopics.Sync(ctx, art1, []string{artTopics.KeyOf(topBackend), artTopics.KeyOf(topMedia)}); err != nil {
			t.Fatalf("Sync morph_to_many: %v", err)
		}
		artPage, err = artTopics.ForParent(art1).Paginate(ctx, data.QuerySpec{}, nil)
		if err != nil || artPage.Total != 2 {
			t.Fatalf("expected 2 topics on art1 after Sync, got total=%d err=%v", artPage.Total, err)
		}
		if err := artTopics.Detach(ctx, art1, artTopics.KeyOf(topBackend)); err != nil {
			t.Fatalf("Detach morph_to_many: %v", err)
		}
		artPage, err = artTopics.ForParent(art1).Paginate(ctx, data.QuerySpec{}, nil)
		if err != nil || artPage.Total != 1 || artPage.Items[0].Name != "media" {
			t.Fatalf("expected [media] on art1 after Detach, got %+v err=%v", artPage.Items, err)
		}
	})
}

func TestLaravelGoUniqueAndExistsChecks(t *testing.T) {
	client := newRelationsTestClient(t)
	ctx := client.Context()

	a1 := Author{TenantID: "org_1", Name: "Ada", Email: "ada@example.com"}
	a2 := Author{TenantID: "org_2", Name: "Ada Other Tenant", Email: "ada@example.com"}
	if err := model.Create(ctx, &a1); err != nil {
		t.Fatalf("create a1: %v", err)
	}
	if err := model.Create(ctx, &a2); err != nil {
		t.Fatalf("create a2: %v", err)
	}

	uniqueEmail := laravelgo.UniqueCheck[Author]("email", "id", "tenant_id")

	// Duplicate in same tenant -> isUnique == false.
	isUnique, err := uniqueEmail(ctx, "org_1", "", "ada@example.com")
	if err != nil || isUnique {
		t.Fatalf("expected duplicate email in org_1 to return isUnique=false, got %v err=%v", isUnique, err)
	}
	// Ignoring own record key -> isUnique == true.
	isUnique, err = uniqueEmail(ctx, "org_1", strconv.FormatInt(a1.ID, 10), "ada@example.com")
	if err != nil || !isUnique {
		t.Fatalf("expected self-ignored email in org_1 to return isUnique=true, got %v err=%v", isUnique, err)
	}
	// Different tenant with no conflicting row -> isUnique == true.
	isUnique, err = uniqueEmail(ctx, "org_3", "", "ada@example.com")
	if err != nil || !isUnique {
		t.Fatalf("expected unused email in org_3 to return isUnique=true, got %v err=%v", isUnique, err)
	}
	// Brand new email in org_1 -> isUnique == true.
	isUnique, err = uniqueEmail(ctx, "org_1", "", "grace@example.com")
	if err != nil || !isUnique {
		t.Fatalf("expected new email to return isUnique=true, got %v err=%v", isUnique, err)
	}
	// Invalid column must return ErrInvalidColumn (not panic).
	badUnique := laravelgo.UniqueCheck[Author]("no_such_col", "id", "tenant_id")
	if _, err := badUnique(ctx, "org_1", "", "x"); !errors.Is(err, data.ErrInvalidColumn) {
		t.Fatalf("expected ErrInvalidColumn for invalid unique column, got %v", err)
	}

	existsID := laravelgo.ExistsCheck[Author]("id", "tenant_id")
	exists, err := existsID(ctx, "org_1", strconv.FormatInt(a1.ID, 10))
	if err != nil || !exists {
		t.Fatalf("expected a1 to exist in org_1, got %v err=%v", exists, err)
	}
	// Cross-tenant exists must return false.
	exists, err = existsID(ctx, "org_2", strconv.FormatInt(a1.ID, 10))
	if err != nil || exists {
		t.Fatalf("expected a1 NOT to exist in org_2, got %v err=%v", exists, err)
	}
	// Unparseable numeric ID returns false, nil cleanly.
	exists, err = existsID(ctx, "org_1", "not-a-number")
	if err != nil || exists {
		t.Fatalf("expected unparseable ID to return false, nil; got %v err=%v", exists, err)
	}
	// Invalid column must return ErrInvalidColumn (not panic).
	badExists := laravelgo.ExistsCheck[Author]("evil_col", "tenant_id")
	if _, err := badExists(ctx, "org_1", "1"); !errors.Is(err, data.ErrInvalidColumn) {
		t.Fatalf("expected ErrInvalidColumn for invalid exists column, got %v", err)
	}
}

func TestLaravelGoCollectMatchingKeys(t *testing.T) {
	client := newTestClient(t)
	ctx := client.Context()

	repo := laravelgo.New(laravelgo.Config[Invoice]{
		KeyOf:        func(inv Invoice) string { return strconv.FormatInt(inv.ID, 10) },
		TenantColumn: "tenant_id",
	})

	for i := 1; i <= 7; i++ {
		status := "pending"
		if i%2 == 0 {
			status = "paid"
		}
		inv := Invoice{TenantID: "org_1", Number: "INV-" + strconv.Itoa(i), Status: status, TotalCents: int64(i * 100)}
		if err := repo.Create(ctx, &inv); err != nil {
			t.Fatalf("Create %d: %v", i, err)
		}
	}

	keys, err := data.CollectMatchingKeys[Invoice](ctx, repo, data.QuerySpec{
		TenantID: "org_1",
		Filters:  []data.FilterClause{{Key: "status", Operator: "eq", Value: "pending"}},
		Sorts:    []data.SortSpec{{Column: "id", Direction: "asc"}},
		PerPage:  2,
	}, 10)
	if err != nil {
		t.Fatalf("CollectMatchingKeys offset: %v", err)
	}
	if len(keys) != 4 {
		t.Fatalf("expected 4 pending invoice keys, got %v", keys)
	}

	cursorCapped, err := data.CollectMatchingKeys[Invoice](ctx, repo, data.QuerySpec{
		TenantID:   "org_1",
		Pagination: "cursor",
		Filters:    []data.FilterClause{{Key: "status", Operator: "eq", Value: "pending"}},
		Sorts:      []data.SortSpec{{Column: "id", Direction: "asc"}},
		PerPage:    2,
	}, 3)
	if err != nil {
		t.Fatalf("CollectMatchingKeys cursor capped: %v", err)
	}
	if len(cursorCapped) != 3 {
		t.Fatalf("expected 3 capped keys, got %v", cursorCapped)
	}
}
