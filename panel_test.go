package filago_test

import (
	"context"
	"net/http"
	"sync"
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
	"github.com/itbm-labs/filago/security"
	"github.com/itbm-labs/filago/table"
	"github.com/itbm-labs/filago/widget"
	"github.com/itbm-labs/filago/wire"
)

// --- Test User & Tenant Fixtures ---

type testUser struct {
	ID      string
	Name    string
	Allow   bool
	Tenants []string
	CanEdit bool
}

func (u testUser) FilagoID() string                            { return u.ID }
func (u testUser) FilagoName() string                          { return u.Name }
func (u testUser) FilagoAvatarURL() *string                    { return nil }
func (u testUser) CanAccessPanel(context.Context, string) bool { return u.Allow }

type testTenant struct {
	ID   string
	Slug string
	Name string
}

func (t testTenant) TenantID() string   { return t.ID }
func (t testTenant) TenantSlug() string { return t.Slug }
func (t testTenant) TenantName() string { return t.Name }

type testTenantProvider struct {
	tenants map[string]testTenant
}

func (tp testTenantProvider) SlugParam() string { return "tenant" }
func (tp testTenantProvider) ResolveTenant(r *web.Request) (filago.Tenant, error) {
	t, ok := tp.tenants[r.PathValue("tenant")]
	if !ok {
		return nil, data.ErrNotFound
	}
	return t, nil
}
func (tp testTenantProvider) UserTenants(_ context.Context, user filago.PanelUser) ([]filago.Tenant, error) {
	tu := user.(testUser)
	var out []filago.Tenant
	for _, slug := range tu.Tenants {
		if t, ok := tp.tenants[slug]; ok {
			out = append(out, t)
		}
	}
	return out, nil
}
func (tp testTenantProvider) CanAccessTenant(_ context.Context, user filago.PanelUser, tenantID string) bool {
	tu := user.(testUser)
	for _, slug := range tu.Tenants {
		if t, ok := tp.tenants[slug]; ok && t.ID == tenantID {
			return true
		}
	}
	return false
}

// --- Test Order Resource ---

type orderModel struct {
	ID          string `json:"id"`
	TenantID    string `json:"tenant_id"`
	Number      string `json:"number"`
	Status      string `json:"status"`
	IsTaxExempt bool   `json:"is_tax_exempt"`
	VATNumber   string `json:"vat_number"`
	TotalCents  int64  `json:"total_cents"`
}

type orderPolicy struct {
	filago.AllowAllPolicy[orderModel]
}

func (orderPolicy) Update(_ context.Context, u filago.PanelUser, _ orderModel) bool {
	return u.(testUser).CanEdit
}

type orderResource struct {
	filago.BaseResource[orderModel]
	repo data.Repository[orderModel]
}

func (r *orderResource) Slug() string                              { return "orders" }
func (r *orderResource) Repository() data.Repository[orderModel]   { return r.repo }
func (r *orderResource) Policy() filago.ResourcePolicy[orderModel] { return orderPolicy{} }

func (r *orderResource) Form(b *schema.Builder[orderModel]) *schema.Blueprint {
	return b.Components(
		schema.Section("Order Details",
			schema.TextInput("number").Required(),
			schema.Toggle("is_tax_exempt").Live().AfterStateUpdated(func(ec *schema.EvalContext, _, newVal any) error {
				if b, ok := newVal.(bool); ok && b {
					ec.Set("vat_number", "GB999999973")
				}
				return nil
			}),
			schema.TextInput("vat_number").VisibleFn(func(ec *schema.EvalContext) bool {
				v, _ := ec.Get("is_tax_exempt").(bool)
				return v
			}),
		),
	).Build()
}

func (r *orderResource) Infolist(b *schema.Builder[orderModel]) *schema.Blueprint {
	return b.Components(
		schema.TextEntry("number").Copyable(),
		schema.TextEntry("status").Badge(),
		schema.TextEntry("total_cents").Money("£", 100),
	).Build()
}

func (r *orderResource) Table(b *table.Builder[orderModel]) *table.Blueprint {
	return b.Columns(
		table.TextColumn("number").Sortable().Searchable(),
		table.SelectColumn("status").Options(
			wire.SelectOption{Value: "pending", Label: "Pending", Color: "warning"},
			wire.SelectOption{Value: "paid", Label: "Paid", Color: "success"},
		),
		table.TextColumn("total_cents").Money("£", 100).Summarize(table.Sum().Money("£", 100)),
	).Build()
}

func (r *orderResource) Actions() []*action.Action {
	return []*action.Action{
		action.New("refund").
			WithLabel("Refund").
			WithColor("danger").
			WithSchema(schema.NewBlueprint(schema.TextInput("reason").Required())).
			WithRun(func(_ *schema.EvalContext, formData map[string]any) (action.Outcome, error) {
				return action.Close().WithReload("table").WithNotification(wire.Notification{
					ID:     "ntf_refund",
					Status: "success",
					Title:  "Refunded: " + formData["reason"].(string),
				}), nil
			}),
	}
}

type samplePlugin struct {
	registered bool
	booted     bool
}

func (p *samplePlugin) ID() string { return "acme-analytics" }
func (p *samplePlugin) Register(panel *filago.Panel) error {
	p.registered = true
	panel.RenderHook("panels::topbar.end", func(context.Context) (wire.RenderHookEntry, bool) {
		return wire.RenderHookEntry{Component: "AcmeEnvBanner", Props: map[string]any{"env": "test"}}, true
	})
	return nil
}
func (p *samplePlugin) Boot(*filago.Panel) error {
	p.booted = true
	return nil
}

func TestPanelEndToEndResourcesSubProtocolsAndTenancy(t *testing.T) {
	users := map[string]testUser{
		"alex":   {ID: "usr_7", Name: "Alex Rivera", Allow: true, Tenants: []string{"acme"}, CanEdit: true},
		"viewer": {ID: "usr_8", Name: "Read Only", Allow: true, Tenants: []string{"acme"}, CanEdit: false},
		"other":  {ID: "usr_9", Name: "Other Org", Allow: true, Tenants: []string{"globex"}, CanEdit: true},
	}

	repo := data.NewMemoryRepository(data.MemoryConfig[orderModel]{
		KeyOf:    func(o orderModel) string { return o.ID },
		TenantOf: func(o orderModel) string { return o.TenantID },
	},
		orderModel{ID: "ord_104", TenantID: "org_42", Number: "INV-104", Status: "pending", TotalCents: 184200},
		orderModel{ID: "ord_999", TenantID: "org_99", Number: "INV-999", Status: "pending", TotalCents: 50000},
	)

	plug := &samplePlugin{}
	signer := security.MustHMACSigner([]byte("panel-e2e-signing-secret-key!"))

	panel := filago.NewPanel("admin").
		SetPath("/admin").
		BrandName("Acme Ops").
		Locale("en-GB", "ltr").
		Login().
		MFA().
		WithAuthProvider(filago.BaseAuthProvider{}).
		ContextSigner(signer).
		UserResolver(func(r *web.Request) (filago.PanelUser, bool) {
			u, ok := users[r.Header.Get("X-Test-User")]
			return u, ok
		}).
		Tenant(testTenantProvider{tenants: map[string]testTenant{
			"acme":   {ID: "org_42", Slug: "acme", Name: "Acme Corp"},
			"globex": {ID: "org_99", Slug: "globex", Name: "Globex"},
		}}).
		Widgets(
			widget.NewStatsOverview("revenue", func(context.Context, map[string]any) ([]wire.StatItem, error) {
				return []wire.StatItem{widget.Stat("MRR", "£18,420")}, nil
			}),
		).
		Resources(filago.BindResource(&orderResource{repo: repo})).
		Plugins(plug)

	opts := laravel.Options{
		Config:   laraveltest.Config(),
		Packages: []laravel.Package{filago.Package(panel).WithoutMigrations()},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Web.Append(inertia.Middleware{})
		},
	}

	client := laraveltest.New(t, opts, laraveltest.FakeDisk("local"))
	if !plug.registered || !plug.booted {
		t.Fatalf("expected plugin Register and Boot hooks to execute")
	}

	// Mutating panel after Boot() must panic.
	func() {
		defer func() {
			if recover() == nil {
				t.Fatalf("expected panic mutating booted panel")
			}
		}()
		panel.BrandName("Mutated")
	}()

	// 1. A browser without a user goes to the sign-in page, and an API client gets 401.
	client.WithoutRedirects().Get("/admin/acme").AssertRedirect("/admin/login")
	client.GetJSON("/admin/acme").AssertUnauthorized()

	// 2. Cross-tenant access returns 403.
	client.WithHeader("X-Test-User", "other").Get("/admin/acme").AssertForbidden()

	// 3. Authenticated Dashboard Inertia render with shared props, widgets, and render hook.
	alex := client.WithHeader("X-Test-User", "alex").WithHeader("X-Inertia", "true")
	dashRes := alex.Get("/admin/acme")
	dashRes.AssertOK().AssertInertia("Filago/Dashboard")
	dashRes.AssertProp("filago.wire_version", "1.0")
	dashRes.AssertProp("filago.panel.brand_name", "Acme Ops")
	hooks := dashRes.Prop[map[string][]wire.RenderHookEntry]("filago.render_hooks")
	if len(hooks["panels::topbar.end"]) != 1 || hooks["panels::topbar.end"][0].Component != "AcmeEnvBanner" {
		t.Fatalf("expected AcmeEnvBanner render hook, got %+v", hooks)
	}

	// 4. Resource Index renders table scoped strictly to org_42 (excludes ord_999).
	idxRes := alex.Get("/admin/acme/orders")
	idxRes.AssertOK().AssertInertia("Filago/ResourceIndex")
	idxRes.AssertProp("table.pagination.total", float64(1))
	idxRes.AssertProp("table.rows.0.key", "ord_104")
	tableToken := idxRes.Prop[string]("table.context_token")
	actions := idxRes.Prop[[]wire.ActionDescriptor]("table.rows.0.actions")
	actionNames := make(map[string]bool, len(actions))
	for _, act := range actions {
		actionNames[act.Name] = true
	}
	for _, want := range []string{"view", "edit", "delete"} {
		if !actionNames[want] {
			t.Fatalf("expected row action %q, got %+v", want, actions)
		}
	}

	// 5. Global Search fans out concurrently and respects tenant scope.
	searchRes := client.WithHeader("X-Test-User", "alex").GetJSON("/admin/acme/_search?q=INV")
	searchRes.AssertOK().AssertJSONCount("", 1).AssertJSONPath("0.title", "INV-104")

	// 6. Reactive Form Evaluation (/admin/acme/_schema/evaluate).
	editRes := alex.Get("/admin/acme/orders/ord_104/edit")
	editRes.AssertOK().AssertInertia("Filago/ResourceForm")
	formToken := editRes.Prop[string]("schema.context_token")

	evalRes := client.WithHeader("X-Test-User", "alex").PostJSON("/admin/acme/_schema/evaluate", wire.SchemaEvalRequest{
		WireVersion:  wire.Version,
		ContextToken: formToken,
		Revision:     2,
		TriggerPath:  "is_tax_exempt",
		TriggerEvent: "change",
		State:        map[string]any{"number": "INV-104", "is_tax_exempt": true, "vat_number": ""},
	})
	evalRes.AssertOK().AssertJSONPath("state_patch.vat_number", "GB999999973")

	// Cross-user token replay on _schema/evaluate MUST fail with 403!
	client.WithHeader("X-Test-User", "viewer").PostJSON("/admin/acme/_schema/evaluate", wire.SchemaEvalRequest{
		WireVersion:  wire.Version,
		ContextToken: formToken,
		Revision:     3,
		TriggerPath:  "is_tax_exempt",
		State:        map[string]any{},
	}).AssertForbidden()

	// 7. Inline Table Cell Mutation + Policy Enforcement.
	client.WithHeader("X-Test-User", "alex").PatchJSON("/admin/acme/_table/cell", wire.TableCellMutationRequest{
		WireVersion:  wire.Version,
		ContextToken: tableToken,
		RecordKey:    "ord_104",
		Column:       "status",
		Value:        "paid",
	}).AssertOK().AssertJSONPath("cell.badge_color", "success")

	// Viewer cannot edit inline cells (403 with rollback metadata).
	viewerIdx := client.WithHeader("X-Test-User", "viewer").WithHeader("X-Inertia", "true").Get("/admin/acme/orders")
	viewerTableTok := viewerIdx.Prop[string]("table.context_token")
	client.WithHeader("X-Test-User", "viewer").PatchJSON("/admin/acme/_table/cell", wire.TableCellMutationRequest{
		WireVersion:  wire.Version,
		ContextToken: viewerTableTok,
		RecordKey:    "ord_104",
		Column:       "status",
		Value:        "pending",
	}).AssertForbidden().AssertJSONPath("previous_cell.value", "paid")

	// 8. Lazy Action Mount + Submit.
	mountRes := client.WithHeader("X-Test-User", "alex").PostJSON("/admin/acme/_action/mount", wire.ActionMountRequest{
		WireVersion:  wire.Version,
		ContextToken: tableToken,
		MountStack:   []wire.MountFrame{{Action: "refund", RecordKey: "ord_104"}},
	})
	mountRes.AssertOK().AssertJSONPath("operation", "refund")
	mounted := mountRes.JSON[wire.ActionMountResponse]()

	submitRes := client.WithHeader("X-Test-User", "alex").PostJSON("/admin/acme/_action/submit", wire.ActionSubmitRequest{
		WireVersion: wire.Version,
		ActionToken: mounted.ActionToken,
		MountStack:  []wire.MountFrame{{Action: "refund", RecordKey: "ord_104"}},
		State:       map[string]any{"reason": "Customer requested"},
	})
	submitRes.AssertOK().AssertJSONPath("outcome.type", "close").AssertJSONPath("outcome.notifications.0.title", "Refunded: Customer requested")

	// 9. Upload Staging & Owner Preview Check.
	stager := schema.NewDiskUploadStager(client.Disk("local").Disk, []byte("upload-secret"), schema.WithPreviewBaseURL("/admin/acme/_uploads/preview"))
	uploadPanel := filago.NewPanel("uploads").
		SetPath("/up").
		ContextSigner(signer).
		WithUploadStager(stager).
		UserResolver(func(r *web.Request) (filago.PanelUser, bool) {
			u, ok := users[r.Header.Get("X-Test-User")]
			return u, ok
		})
	upClient := laraveltest.New(t, laravel.Options{
		Config:   laraveltest.Config(),
		Packages: []laravel.Package{filago.Package(uploadPanel).WithoutMigrations()},
	}, laraveltest.FakeDisk("local"))

	stageRes := upClient.WithHeader("X-Test-User", "alex").Upload("/up/_uploads/stage", nil, webtest.File{
		Field:   "file",
		Name:    "receipt.txt",
		Content: []byte("receipt-content"),
	})
	stageRes.AssertCreated()
	staged := stageRes.JSON[wire.UploadStageResponse]()
	upClient.WithHeader("X-Test-User", "alex").Get("/up/_uploads/preview/" + staged.Token).AssertOK().AssertSee("receipt-content")
	upClient.WithHeader("X-Test-User", "viewer").Get("/up/_uploads/preview/" + staged.Token).AssertForbidden()

	// 10. Concurrent HTTP traffic against booted Panel must pass -race cleanly.
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c := client.NewBrowser().WithHeader("X-Test-User", "alex").WithHeader("X-Inertia", "true")
			res := c.Get("/admin/acme/orders")
			if res.Status != http.StatusOK {
				t.Errorf("concurrent index status = %d", res.Status)
			}
		}()
	}
	wg.Wait()
}
