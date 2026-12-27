package filago_test

import (
	"context"
	"errors"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/itbm-labs/filago"
	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/table"
)

type failingPlugin struct{ registered int }

func (*failingPlugin) ID() string                     { return "failing" }
func (p *failingPlugin) Register(*filago.Panel) error { p.registered++; return nil }
func (*failingPlugin) Boot(*filago.Panel) error       { return errors.New("no license") }

func TestBootReportsAFailedPluginEveryTime(t *testing.T) {
	plugin := &failingPlugin{}
	panel := filago.NewPanel("admin").Plugins(plugin)
	for range 2 {
		if err := panel.Boot(); err == nil {
			t.Fatal("expected the error of the plugin")
		}
	}
	if plugin.registered != 1 {
		t.Fatalf("expected one registration, got %d", plugin.registered)
	}
}

func TestBootRejectsInvalidClusters(t *testing.T) {
	duplicate := filago.NewPanel("admin").Clusters(
		filago.Cluster{Slug: "settings", Title: "Settings"},
		filago.Cluster{Slug: "/settings/", Title: "Other settings"},
	)
	if err := duplicate.Boot(); !errors.Is(err, filago.ErrDuplicateSlug) {
		t.Fatalf("expected ErrDuplicateSlug, got %v", err)
	}
	if err := filago.NewPanel("admin").Clusters(filago.Cluster{Title: "No slug"}).Boot(); err == nil {
		t.Fatal("expected an error for a cluster without a slug")
	}
}

type hiddenClusterPolicy struct {
	filago.AllowAllPolicy[nestedOrg]
}

func (hiddenClusterPolicy) ViewAny(context.Context, filago.PanelUser) bool { return false }

type hiddenClusteredResource struct{ *clusteredOrgResource }

func (hiddenClusteredResource) Policy() filago.ResourcePolicy[nestedOrg] {
	return hiddenClusterPolicy{}
}

// brokenRepo fails every query for more than one record.
type brokenRepo struct{ data.Repository[nestedOrg] }

func (brokenRepo) Paginate(context.Context, data.QuerySpec, []data.AggregateRequest) (data.PageResult[nestedOrg], error) {
	return data.PageResult[nestedOrg]{}, errors.New("connection lost")
}

type orgWithBrokenRelation struct {
	*nestedOrgResource
	children data.Repository[nestedOrg]
}

func (r *orgWithBrokenRelation) RelationManagers() []filago.RegisteredRelationManager {
	return []filago.RegisteredRelationManager{filago.BindRelationManager(filago.RelationManager[nestedOrg, nestedOrg]{
		RelationKey: "children", Label: "Children", Kind: "has_many", ForeignKey: "id", Repo: r.children,
		BuildTable: func(b *table.Builder[nestedOrg]) *table.Blueprint {
			return b.Columns(table.TextColumn("name")).Build()
		},
	})}
}

func newOrgClient(t *testing.T, panel *filago.Panel) *laraveltest.Client {
	t.Helper()
	panel.SetPath("/admin").UserResolver(func(*web.Request) (filago.PanelUser, bool) { return nestedUser{}, true })
	return laraveltest.New(t, laravel.Options{
		Config:   laraveltest.Config(),
		Packages: []laravel.Package{filago.Package(panel).WithoutMigrations()},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Web.Append(inertia.Middleware{})
		},
	}).WithHeader("X-Inertia", "true")
}

func newOrgRepo() data.Repository[nestedOrg] {
	return data.NewMemoryRepository(data.MemoryConfig[nestedOrg]{
		KeyOf: func(o nestedOrg) string { return o.ID },
	}, nestedOrg{ID: "org_1", Name: "Acme"})
}

func TestNavigationHidesClustersWithoutAnItemForTheUser(t *testing.T) {
	resource := &clusteredOrgResource{&nestedOrgResource{repo: newOrgRepo()}}
	visible := newOrgClient(t, filago.NewPanel("admin").
		Clusters(filago.Cluster{Slug: "settings", Title: "Company settings"}).
		Resources(filago.BindResource(resource)))
	visible.Get("/admin").AssertOK().AssertSee("Company settings")

	hidden := newOrgClient(t, filago.NewPanel("admin").
		Clusters(filago.Cluster{Slug: "settings", Title: "Company settings"}).
		Resources(filago.BindResource(hiddenClusteredResource{resource})))
	hidden.Get("/admin").AssertOK().AssertDontSee("Company settings")
}

func TestAFailedRelationKeepsItsTab(t *testing.T) {
	client := newOrgClient(t, filago.NewPanel("admin").Resources(filago.BindResource(&orgWithBrokenRelation{
		nestedOrgResource: &nestedOrgResource{repo: newOrgRepo()},
		children:          brokenRepo{newOrgRepo()},
	})))
	client.Get("/admin/orgs/org_1").AssertOK().
		AssertProp("relation_managers.0.key", "children").
		AssertProp("relation_managers.0.failed", true)
}
