package laravelgo_test

import (
	"errors"
	"strconv"
	"testing"

	"go.laravel.com/model"

	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/data/laravelgo"
)

func TestOrConditionsInScopesStayInsideTheTenant(t *testing.T) {
	client := newTestClient(t)
	ctx := client.Context()

	paidOrOpen := func(q *model.Builder[Invoice]) *model.Builder[Invoice] {
		return q.Where("status", "=", "paid").OrWhere("status", "=", "open")
	}
	repo := laravelgo.New(laravelgo.Config[Invoice]{
		TenantColumn: "tenant_id",
		BaseScope:    paidOrOpen,
		TabScopes:    map[string]func(*model.Builder[Invoice]) *model.Builder[Invoice]{"due": paidOrOpen},
	})

	invoices := []Invoice{
		{TenantID: "org_1", Number: "A", Status: "paid"},
		{TenantID: "org_1", Number: "B", Status: "draft"},
		{TenantID: "org_2", Number: "C", Status: "open"},
	}
	for i := range invoices {
		if err := repo.Create(ctx, &invoices[i]); err != nil {
			t.Fatalf("create: %v", err)
		}
	}
	keyOf := func(i int) string { return strconv.FormatInt(invoices[i].ID, 10) }

	for _, tab := range []string{"", "due"} {
		page, err := repo.Paginate(ctx, data.QuerySpec{TenantID: "org_1", TabKey: tab}, nil)
		if err != nil {
			t.Fatalf("paginate: %v", err)
		}
		if len(page.Items) != 1 || page.Items[0].Number != "A" || page.Total != 1 {
			t.Fatalf("tab %q: expected only invoice A, got %+v", tab, page.Items)
		}
	}
	for i := 1; i <= 2; i++ {
		if _, err := repo.Find(ctx, keyOf(i), "org_1"); !errors.Is(err, data.ErrNotFound) {
			t.Fatalf("expected invoice %s outside the scope, got %v", invoices[i].Number, err)
		}
		if err := repo.Delete(ctx, keyOf(i), "org_1"); !errors.Is(err, data.ErrNotFound) {
			t.Fatalf("expected no delete of invoice %s, got %v", invoices[i].Number, err)
		}
	}
}

func TestAttachAndSyncHonourBaseScope(t *testing.T) {
	client := newRelationsTestClient(t)
	ctx := client.Context()

	article := Article{TenantID: "org_1", AuthorID: 1, Title: "Scopes"}
	if err := model.Create(ctx, &article); err != nil {
		t.Fatalf("create article: %v", err)
	}
	public, hidden := Tag{Name: "public"}, Tag{Name: "hidden"}
	for _, tag := range []*Tag{&public, &hidden} {
		if err := model.Create(ctx, tag); err != nil {
			t.Fatalf("create tag: %v", err)
		}
	}
	tags := laravelgo.NewRelated[Article, Tag](laravelgo.RelatedConfig[Article, Tag]{
		Relation: "tags",
		BaseScope: func(q *model.Builder[Tag]) *model.Builder[Tag] {
			return q.Where("name", "=", "public")
		},
	})

	if err := tags.Attach(ctx, article, tags.KeyOf(public), nil); err != nil {
		t.Fatalf("attach a tag inside the scope: %v", err)
	}
	if err := tags.Attach(ctx, article, tags.KeyOf(hidden), nil); !errors.Is(err, data.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for a tag outside the scope, got %v", err)
	}
	if err := tags.Sync(ctx, article, []string{tags.KeyOf(public), tags.KeyOf(hidden)}); !errors.Is(err, data.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for a sync outside the scope, got %v", err)
	}
}
