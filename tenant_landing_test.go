package filago_test

import (
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/itbm-labs/filago"
	"github.com/itbm-labs/filago/filagotest"
	"github.com/itbm-labs/filago/wire"
)

func oneTenant(domainPattern string) *fullTenantProvider {
	return &fullTenantProvider{
		tenants:      map[string]testTenant{"acme": {ID: "org_acme", Slug: "acme", Name: "Acme"}},
		subscribed:   map[string]bool{"org_acme": true},
		subdomainPat: domainPattern,
	}
}

func TestPanelRootOpensATenant(t *testing.T) {
	provider := oneTenant("")
	panel := filago.NewPanel("admin").SetPath("/admin").Tenant(provider)
	client := filagotest.New(t, panel).ActingAs(parityAdmin{ID: "usr_1", Name: "Admin"}).Client().WithoutRedirects()

	client.Get("/admin").AssertRedirect("/admin/acme")

	provider.tenants = map[string]testTenant{}
	client.Get("/admin").AssertRedirect("/admin/tenants/new")
}

func TestTenantRegistrationPageHasItsOwnFormEndpoints(t *testing.T) {
	panel := filago.NewPanel("admin").SetPath("/admin").Tenant(oneTenant("")).WithAuthProvider(filago.BaseAuthProvider{}).Profile()
	client := filagotest.New(t, panel).ActingAs(parityAdmin{ID: "usr_1", Name: "Admin"}).Client()

	page := client.WithHeader("X-Inertia", "true").Get("/admin/tenants/new").AssertOK()
	shared := page.Prop[wire.SharedProps]("filago")
	if shared.Panel.UploadStageURL != "/admin/tenants/new/_uploads/stage" {
		t.Errorf("upload_stage_url = %q", shared.Panel.UploadStageURL)
	}
	if shared.Panel.GlobalSearchURL != "" || shared.Auth.ProfileURL != "" || len(shared.Navigation) != 0 {
		t.Errorf("the page links to tenant pages: %+v", shared)
	}

	client.PostJSON("/admin/tenants/new/_schema/evaluate", wire.SchemaEvalRequest{
		ContextToken: page.Prop[wire.SchemaPayload]("schema").ContextToken,
		TriggerPath:  "name",
		TriggerEvent: "change",
		Revision:     2,
		State:        map[string]any{"name": ""},
	}).AssertOK().AssertJSONPath("errors.name.0", "The Name field is required.")
}

func TestSubdomainTenantsLinkToTheirOwnHost(t *testing.T) {
	admin := parityAdmin{ID: "usr_1", Name: "Admin"}
	panel := filago.NewPanel("sub").SetPath("/admin").Tenant(oneTenant("{tenant}.example.com")).
		UserResolver(func(*web.Request) (filago.PanelUser, bool) { return admin, true })
	client := laraveltest.New(t, laravel.Options{
		Config:   laraveltest.Config(),
		Packages: []laravel.Package{filago.Package(panel).WithoutMigrations()},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Web.Append(inertia.Middleware{})
		},
	}).WithoutRedirects()

	client.Get("http://example.com/admin").AssertRedirect("http://acme.example.com/admin")
	client.WithHeader("X-Inertia", "true").Get("http://acme.example.com/admin").AssertOK().
		AssertProp("filago.auth.tenants.0.url", "http://acme.example.com/admin")
}
