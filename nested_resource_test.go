package filago_test

import (
	"context"
	"net/http"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/itbm-labs/filago"
	"github.com/itbm-labs/filago/action"
	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/table"
	"github.com/itbm-labs/filago/wire"
)

type nestedOrg struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type nestedProject struct {
	ID    string `json:"id"`
	OrgID string `json:"org_id"`
	Name  string `json:"name"`
}

type nestedOrgResource struct {
	filago.BaseResource[nestedOrg]
	repo data.Repository[nestedOrg]
}

func (r *nestedOrgResource) Slug() string { return "orgs" }
func (r *nestedOrgResource) Repository() data.Repository[nestedOrg] {
	return r.repo
}
func (r *nestedOrgResource) Table(b *table.Builder[nestedOrg]) *table.Blueprint {
	return b.Columns(table.TextColumn("name").Sortable().Searchable()).Build()
}

type nestedProjectResource struct {
	filago.BaseResource[nestedProject]
	repo data.Repository[nestedProject]
}

func (r *nestedProjectResource) Slug() string                               { return "projects" }
func (r *nestedProjectResource) Repository() data.Repository[nestedProject] { return r.repo }
func (r *nestedProjectResource) ParentResourceSlug() string                 { return "orgs" }
func (r *nestedProjectResource) ParentForeignKey() string                   { return "org_id" }
func (r *nestedProjectResource) Form(b *schema.Builder[nestedProject]) *schema.Blueprint {
	return b.Components(
		schema.TextInput("name").Required(),
	).Build()
}
func (r *nestedProjectResource) Table(b *table.Builder[nestedProject]) *table.Blueprint {
	return b.Columns(table.TextColumn("name").Sortable().Searchable()).Build()
}

type nestedUser struct{}

func (nestedUser) FilagoID() string                            { return "usr_nested" }
func (nestedUser) FilagoName() string                          { return "Nested User" }
func (nestedUser) FilagoAvatarURL() *string                    { return nil }
func (nestedUser) CanAccessPanel(context.Context, string) bool { return true }

func TestNestedResourceScopingURLsAndParentAuthorization(t *testing.T) {
	orgRepo := data.NewMemoryRepository(data.MemoryConfig[nestedOrg]{
		KeyOf: func(o nestedOrg) string { return o.ID },
	},
		nestedOrg{ID: "org_1", Name: "Acme"},
		nestedOrg{ID: "org_2", Name: "Globex"},
	)
	projectRepo := data.NewMemoryRepository(data.MemoryConfig[nestedProject]{
		KeyOf: func(p nestedProject) string { return p.ID },
	},
		nestedProject{ID: "prj_1", OrgID: "org_1", Name: "Alpha"},
		nestedProject{ID: "prj_2", OrgID: "org_2", Name: "Beta"},
	)

	panel := filago.NewPanel("admin").
		SetPath("/admin").
		UserResolver(func(*web.Request) (filago.PanelUser, bool) { return nestedUser{}, true }).
		Resources(
			filago.BindResource(&nestedOrgResource{repo: orgRepo}),
			filago.BindResource(&nestedProjectResource{repo: projectRepo}),
		)

	client := laraveltest.New(t, laravel.Options{
		Config:   laraveltest.Config(),
		Packages: []laravel.Package{filago.Package(panel).WithoutMigrations()},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Web.Append(inertia.Middleware{})
		},
	})
	authed := client.WithHeader("X-Inertia", "true")

	// Parent-scoped index only exposes projects belonging to org_1.
	res := authed.Get("/admin/orgs/org_1/projects")
	res.AssertOK()
	res.AssertProp("table.pagination.total", float64(1))
	res.AssertProp("table.rows.0.key", "prj_1")

	// A child record from another parent is not reachable through this parent.
	authed.Get("/admin/orgs/org_1/projects/prj_2").AssertNotFound()
	authed.Get("/admin/orgs/org_1/projects/prj_1").AssertOK()

	// Missing parent records are rejected before the child handler runs.
	authed.Get("/admin/orgs/org_missing/projects").AssertForbidden()

	// Generated create/view URLs retain the active parent path.
	create := authed.Get("/admin/orgs/org_1/projects/create")
	create.AssertOK()
	create.AssertProp("submit_url", "/admin/orgs/org_1/projects")

	store := client.PostJSON("/admin/orgs/org_1/projects", map[string]any{
		"state": map[string]any{"name": "Created under org_1"},
	})
	store.AssertCreated()
	created := store.JSON[map[string]any]()
	if created["key"] == nil {
		t.Fatalf("expected created project key, got %s", store.Body)
	}
	orgID, _ := data.ReadPath(mustFindProject(t, projectRepo, created["key"].(string)), "org_id")
	if orgID != "org_1" {
		t.Fatalf("expected created project scoped to org_1, got %v", orgID)
	}

	// The parent record must still exist; an unknown parent is forbidden by the
	// parent policy path rather than leaking the child table.
	authed.Get("/admin/orgs/org_2/projects").AssertOK()
	if status := authed.Get("/admin/orgs/org_2/projects").Status; status != http.StatusOK {
		t.Fatalf("expected org_2 index 200, got %d", status)
	}
}

func mustFindProject(t *testing.T, repo data.Repository[nestedProject], key string) nestedProject {
	t.Helper()
	rec, err := repo.Find(context.Background(), key, "")
	if err != nil {
		t.Fatalf("find created project: %v", err)
	}
	return rec
}

// nestedActionProjectResource adds an unguarded row action that records the
// project it ran against.
type nestedActionProjectResource struct {
	nestedProjectResource
	ran []string
}

func (r *nestedActionProjectResource) Actions() []*action.Action {
	return []*action.Action{{
		Name:   "archive",
		Target: action.TargetRow,
		Run: func(ec *schema.EvalContext, _ map[string]any) (action.Outcome, error) {
			project, _ := schema.RecordAs[nestedProject](ec)
			r.ran = append(r.ran, project.ID)
			return action.Close(), nil
		},
	}}
}

func TestNestedResourceSubProtocolsKeepParentScope(t *testing.T) {
	orgRepo := data.NewMemoryRepository(data.MemoryConfig[nestedOrg]{
		KeyOf: func(o nestedOrg) string { return o.ID },
	}, nestedOrg{ID: "org_1", Name: "Acme"}, nestedOrg{ID: "org_2", Name: "Globex"})
	projectRepo := data.NewMemoryRepository(data.MemoryConfig[nestedProject]{
		KeyOf: func(p nestedProject) string { return p.ID },
	},
		nestedProject{ID: "prj_1", OrgID: "org_1", Name: "Alpha"},
		nestedProject{ID: "prj_2", OrgID: "org_2", Name: "Beta"},
	)
	projects := &nestedActionProjectResource{nestedProjectResource: nestedProjectResource{repo: projectRepo}}

	panel := filago.NewPanel("admin").
		SetPath("/admin").
		UserResolver(func(*web.Request) (filago.PanelUser, bool) { return nestedUser{}, true }).
		Resources(
			filago.BindResource(&nestedOrgResource{repo: orgRepo}),
			filago.BindResource(projects),
		)
	client := laraveltest.New(t, laravel.Options{
		Config:   laraveltest.Config(),
		Packages: []laravel.Package{filago.Package(panel).WithoutMigrations()},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Web.Append(inertia.Middleware{})
		},
	})

	index := client.WithHeader("X-Inertia", "true").Get("/admin/orgs/org_1/projects")
	index.AssertOK()
	token := index.Prop[string]("table.context_token")
	mount := func(action, key string) *webtest.Response {
		return client.PostJSON("/admin/_action/mount", wire.ActionMountRequest{
			WireVersion:  wire.Version,
			ContextToken: token,
			MountStack:   []wire.MountFrame{{Action: action, RecordKey: key}},
		})
	}

	// A token for org_1 cannot reach a project of org_2, or a project that does not exist.
	mount("archive", "prj_2").AssertNotFound()
	mount("archive", "prj_missing").AssertNotFound()

	mounted := mount("archive", "prj_1")
	mounted.AssertOK()
	client.PostJSON("/admin/_action/submit", wire.ActionSubmitRequest{
		WireVersion: wire.Version,
		ActionToken: mounted.JSON[wire.ActionMountResponse]().ActionToken,
		MountStack:  []wire.MountFrame{{Action: "archive", RecordKey: "prj_1"}},
	}).AssertOK()
	if len(projects.ran) != 1 || projects.ran[0] != "prj_1" {
		t.Fatalf("expected the action to run once for prj_1, got %v", projects.ran)
	}
}

type clusteredOrgResource struct {
	*nestedOrgResource
}

func (r *clusteredOrgResource) ClusterSlug() string { return "settings" }

func TestClusterLandingRedirectsToFirstAuthorizedItem(t *testing.T) {
	repo := data.NewMemoryRepository(data.MemoryConfig[nestedOrg]{
		KeyOf: func(o nestedOrg) string { return o.ID },
	}, nestedOrg{ID: "org_1", Name: "Acme"})

	panel := filago.NewPanel("admin").
		SetPath("/admin").
		UserResolver(func(*web.Request) (filago.PanelUser, bool) { return nestedUser{}, true }).
		Clusters(filago.Cluster{Slug: "settings", Title: "Settings", Sort: 1}).
		Resources(filago.BindResource(&clusteredOrgResource{&nestedOrgResource{repo: repo}}))

	client := laraveltest.New(t, laravel.Options{
		Config:   laraveltest.Config(),
		Packages: []laravel.Package{filago.Package(panel).WithoutMigrations()},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Web.Append(inertia.Middleware{})
		},
	})

	client.WithoutRedirects().Get("/admin/settings").AssertFound()
}
