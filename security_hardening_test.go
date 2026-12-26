package filago_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"go.laravel.com/web"

	"github.com/itbm-labs/filago"
	"github.com/itbm-labs/filago/action"
	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/filagotest"
	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/security"
	"github.com/itbm-labs/filago/table"
	"github.com/itbm-labs/filago/wire"
)

type secUser struct {
	id   string
	name string
}

func (u secUser) FilagoID() string                            { return u.id }
func (u secUser) FilagoName() string                          { return u.name }
func (u secUser) FilagoAvatarURL() *string                    { return nil }
func (u secUser) CanAccessPanel(context.Context, string) bool { return true }

type secDoc struct {
	ID         string `json:"id"`
	TenantID   string `json:"tenant_id"`
	Title      string `json:"title"`
	Category   string `json:"category"`
	CustomerID string `json:"customer_id"`
	Attachment string `json:"attachment"`
}

type secCustomer struct {
	ID       string `json:"id"`
	TenantID string `json:"tenant_id"`
	Name     string `json:"name"`
}

type secChild struct {
	ID       string `json:"id"`
	DocID    string `json:"doc_id"`
	TenantID string `json:"tenant_id"`
	Label    string `json:"label"`
	Position int    `json:"position"`
}

type readOnlyDocPolicy struct {
	filago.AllowAllPolicy[secDoc]
}

func (readOnlyDocPolicy) Update(context.Context, filago.PanelUser, secDoc) bool { return false }
func (readOnlyDocPolicy) Create(context.Context, filago.PanelUser) bool         { return false }
func (readOnlyDocPolicy) Delete(context.Context, filago.PanelUser, secDoc) bool { return false }

type secDocResource struct {
	filago.BaseResource[secDoc]
	repo        data.Repository[secDoc]
	children    data.Repository[secChild]
	policy      filago.ResourcePolicy[secDoc]
	extraActs   []*action.Action
	withAttach  bool
	attachedLog *[]string
}

func (r *secDocResource) Slug() string                        { return "docs" }
func (r *secDocResource) Repository() data.Repository[secDoc] { return r.repo }
func (r *secDocResource) Policy() filago.ResourcePolicy[secDoc] {
	return r.policy
}

func (r *secDocResource) Form(b *schema.Builder[secDoc]) *schema.Blueprint {
	return b.Components(
		schema.TextInput("title").Label("Title").Required(),
		schema.Select("category").Label("Category").Options(
			wire.SelectOption{Value: "finance", Label: "Finance"},
			wire.SelectOption{Value: "legal", Label: "Legal"},
		),
		schema.Select("customer_id").Label("Customer").Relationship("customers", "name").Preload(),
		schema.FileUpload("attachment").Label("Attachment"),
	).Build()
}

func (r *secDocResource) Table(b *table.Builder[secDoc]) *table.Blueprint {
	return b.Columns(
		table.TextColumn("title").Sortable().Searchable(),
		table.TextColumn("category"),
	).Build()
}

func (r *secDocResource) Actions() []*action.Action {
	return r.extraActs
}

func (r *secDocResource) RelationManagers() []filago.RegisteredRelationManager {
	if r.children == nil {
		return nil
	}
	rm := filago.RelationManager[secDoc, secChild]{
		RelationKey: "children",
		Label:       "Children",
		Kind:        "has_many",
		ForeignKey:  "doc_id",
		Repo:        r.children,
		Form: func(b *schema.Builder[secChild]) *schema.Blueprint {
			return b.Components(
				schema.TextInput("label").Required(),
			).Build()
		},
		BuildTable: func(b *table.Builder[secChild]) *table.Blueprint {
			return b.Reorderable("position").Columns(
				table.TextInputColumn("label"),
				table.TextColumn("position"),
			).Build()
		},
	}
	if r.withAttach {
		rm.AttachFn = func(_ context.Context, _ secDoc, childKey string, _ map[string]any) error {
			if r.attachedLog != nil {
				*r.attachedLog = append(*r.attachedLog, childKey)
			}
			return nil
		}
	}
	return []filago.RegisteredRelationManager{filago.BindRelationManager(rm)}
}

type secCustomerResource struct {
	filago.BaseResource[secCustomer]
	repo data.Repository[secCustomer]
}

func (r *secCustomerResource) Slug() string                             { return "customers" }
func (r *secCustomerResource) Repository() data.Repository[secCustomer] { return r.repo }
func (r *secCustomerResource) Table(b *table.Builder[secCustomer]) *table.Blueprint {
	return b.Columns(table.TextColumn("name").Searchable()).Build()
}

// 1. StrictAuthorization defaults to DenyAllPolicy when Resource.Policy() returns nil.
func TestSecurityStrictAuthorizationDefaultDeny(t *testing.T) {
	docs := data.NewMemoryRepository(data.MemoryConfig[secDoc]{
		KeyOf: func(d secDoc) string { return d.ID },
	}, secDoc{ID: "d1", Title: "Secret"})

	panel := filago.NewPanel("admin").
		SetPath("/admin").
		StrictAuthorization().
		Resources(filago.BindResource(&secDocResource{repo: docs}))

	ft := filagotest.New(t, panel).ActingAs(secUser{id: "u1", name: "User"})
	ft.VisitResource("docs").AssertForbidden()
	ft.FillForm("docs", map[string]any{"title": "Nope"}).AssertForbidden()
	ft.DeleteResource("docs", "d1").AssertForbidden()
}

//  2. Read-only parent user cannot create/edit/delete/attach/inline-mutate/reorder children,
//     AND unsigned /_relation/table is rejected with 403 Forbidden.
func TestSecurityRelationManagerReadOnlyAndSignedToken(t *testing.T) {
	docs := data.NewMemoryRepository(data.MemoryConfig[secDoc]{
		KeyOf: func(d secDoc) string { return d.ID },
	}, secDoc{ID: "d1", Title: "Parent Doc"})
	children := data.NewMemoryRepository(data.MemoryConfig[secChild]{
		KeyOf: func(c secChild) string { return c.ID },
	}, secChild{ID: "c1", DocID: "d1", Label: "Item 1", Position: 1})

	var attached []string
	panel := filago.NewPanel("admin").
		SetPath("/admin").
		Resources(filago.BindResource(&secDocResource{
			repo:        docs,
			children:    children,
			policy:      readOnlyDocPolicy{},
			withAttach:  true,
			attachedLog: &attached,
		}))

	ft := filagotest.New(t, panel).ActingAs(secUser{id: "u_ro", name: "Viewer"})

	// Unsigned /_relation/table MUST be 403 Forbidden.
	ft.FetchRelationTableRaw("docs", "d1", "children").AssertForbidden()

	// Signed relation table works for read-only viewer.
	ft.FetchRelationTable("docs", "d1", "children").AssertOK()

	// Extract signed relation context token from View page.
	view := ft.VisitView("docs", "d1")
	view.AssertOK()
	relTok := view.Prop[string]("relation_managers.0.table.context_token")
	if relTok == "" {
		t.Fatalf("expected signed relation context_token")
	}

	// Read-only viewer MUST be blocked from create, edit, delete, attach, cell mutation, and reorder!
	ft.MountAction(wire.ActionMountRequest{
		ContextToken: relTok,
		MountStack:   []wire.MountFrame{{Action: "create"}},
	}).AssertForbidden()
	ft.MountAction(wire.ActionMountRequest{
		ContextToken: relTok,
		MountStack:   []wire.MountFrame{{Action: "edit", RecordKey: "c1"}},
	}).AssertForbidden()
	ft.MountAction(wire.ActionMountRequest{
		ContextToken: relTok,
		MountStack:   []wire.MountFrame{{Action: "delete", RecordKey: "c1"}},
	}).AssertForbidden()
	ft.MountAction(wire.ActionMountRequest{
		ContextToken: relTok,
		MountStack:   []wire.MountFrame{{Action: "attach"}},
	}).AssertForbidden()
	ft.MutateCell(wire.TableCellMutationRequest{
		ContextToken: relTok,
		RecordKey:    "c1",
		Column:       "label",
		Value:        "Tampered",
	}).AssertForbidden()
	ft.Client().PostJSON("/admin/_table/reorder", wire.TableReorderRequest{
		WireVersion:  wire.Version,
		ContextToken: relTok,
		OrderedKeys:  []string{"c1"},
	}).AssertForbidden()
}

//  3. Upload arbitrary path injection rejected; existing committed upload path preserved on update.
//     Also tests Select option allowlist validation and Relationship auto-loading!
func TestSecurityUploadPathInjectionAndChoiceAllowlist(t *testing.T) {
	docs := data.NewMemoryRepository(data.MemoryConfig[secDoc]{
		KeyOf: func(d secDoc) string { return d.ID },
	}, secDoc{ID: "d1", Title: "Existing", Category: "finance", Attachment: "uploads/existing.pdf"})

	customers := data.NewMemoryRepository(data.MemoryConfig[secCustomer]{
		KeyOf: func(c secCustomer) string { return c.ID },
	},
		secCustomer{ID: "cust_1", Name: "Northwind"},
		secCustomer{ID: "cust_2", Name: "Contoso"},
	)

	panel := filago.NewPanel("admin").
		SetPath("/admin").
		Resources(
			filago.BindResource(&secDocResource{repo: docs}),
			filago.BindResource(&secCustomerResource{repo: customers}),
		)

	ft := filagotest.New(t, panel).ActingAs(secUser{id: "u1", name: "Admin"})

	// Arbitrary path injection on Create must fail with 422!
	badCreate := ft.StoreResource("docs", map[string]any{
		"title":      "Malicious",
		"category":   "finance",
		"attachment": "../../.env",
	})
	filagotest.AssertValidationError(t, badCreate, "attachment")

	// Arbitrary path injection on Update (path not matching existing record) must fail with 422!
	badUpdate := ft.UpdateResource("docs", "d1", map[string]any{
		"title":      "Updated",
		"category":   "finance",
		"attachment": "other-tenant/secret.pdf",
	})
	filagotest.AssertValidationError(t, badUpdate, "attachment")

	// Preserving the record's own existing committed upload path on Update succeeds!
	okUpdate := ft.UpdateResource("docs", "d1", map[string]any{
		"title":      "Updated Clean",
		"category":   "legal",
		"attachment": "uploads/existing.pdf",
	})
	filagotest.AssertFormHasNoErrors(t, okUpdate)

	// Invalid Select option value must be rejected server-side with 422!
	badOpt := ft.StoreResource("docs", map[string]any{
		"title":    "Bad Cat",
		"category": "hacked_category",
	})
	filagotest.AssertValidationError(t, badOpt, "category")

	// Select.Relationship("customers", "name").Preload() auto-populates options from Panel's customers resource!
	createPage := ft.VisitCreate("docs")
	createPage.AssertOK()
	schemaPayload := createPage.Prop[wire.SchemaPayload]("schema")
	var custOpts []any
	for _, n := range schemaPayload.Nodes {
		if n.Path == "customer_id" && n.Props != nil {
			custOpts, _ = n.Props["options"].([]any)
		}
	}
	if len(custOpts) != 2 {
		t.Fatalf("expected 2 preloaded relationship options for customer_id, got %d (%+v)", len(custOpts), custOpts)
	}

	// Table context token MUST be rejected with 403 on /_schema/options!
	idx := ft.VisitResource("docs")
	tblTok := filagotest.TableToken(t, idx)
	ft.Client().GetJSON("/admin/_schema/options?context_token=" + tblTok + "&path=customer_id&q=North").AssertForbidden()
}

//  4. Custom bulk action filters out cross-tenant / non-existent keys;
//     Schema-less action receives empty formData;
//     RequiresPasswordConfirm fails closed when no PasswordVerifier is configured.
func TestSecurityBulkKeyValidationSchemalessActionAndPasswordConfirm(t *testing.T) {
	docs := data.NewMemoryRepository(data.MemoryConfig[secDoc]{
		KeyOf:    func(d secDoc) string { return d.ID },
		TenantOf: func(d secDoc) string { return d.TenantID },
	},
		secDoc{ID: "d_t1", TenantID: "t1", Title: "Tenant 1 Doc"},
		secDoc{ID: "d_t2", TenantID: "t2", Title: "Tenant 2 Doc"},
	)

	var seenBulkKeys []string
	var seenSchemalessData map[string]any

	bulkAct := action.New("tag_all").
		AsBulk().
		ChunkSelectedRecords(100, func(_ *schema.EvalContext, keys []string, _ map[string]any) error {
			seenBulkKeys = append(seenBulkKeys, keys...)
			return nil
		})

	schemalessAct := action.New("ping").
		AsHeader().
		WithRun(func(_ *schema.EvalContext, data map[string]any) (action.Outcome, error) {
			seenSchemalessData = data
			return action.Close(), nil
		})

	pwAct := action.New("nuke").
		AsHeader().
		RequiresPasswordConfirmation().
		WithRun(func(_ *schema.EvalContext, _ map[string]any) (action.Outcome, error) {
			return action.Close(), nil
		})

	tenantProv := &secTenantProvider{
		tenants: map[string]secTenant{
			"acme": {id: "t1", slug: "acme", name: "Acme"},
		},
	}

	panel := filago.NewPanel("admin").
		SetPath("/admin").
		Tenant(tenantProv).
		Resources(filago.BindResource(&secDocResource{
			repo:      docs,
			extraActs: []*action.Action{bulkAct, schemalessAct, pwAct},
		}))

	ft := filagotest.New(t, panel).ActingAs(secUser{id: "u1", name: "Admin"}).Tenant("acme")

	// Bulk action submitting d_t1 + cross-tenant d_t2 + bogus key -> ONLY d_t1 reaches handler!
	res := ft.CallBulkAction("docs", "tag_all", []string{"d_t1", "d_t2", "does_not_exist"}, nil)
	res.AssertOK()
	if len(seenBulkKeys) != 1 || seenBulkKeys[0] != "d_t1" {
		t.Fatalf("expected only tenant-authorized key [d_t1], got %v", seenBulkKeys)
	}

	// Schema-less action MUST NOT receive arbitrary client-smuggled fields!
	ft.CallAction("docs", "ping", map[string]any{"is_admin": true, "tenant_id": "t2"}).AssertOK()
	if len(seenSchemalessData) != 0 {
		t.Fatalf("expected empty sanitized state for schema-less action, got %v", seenSchemalessData)
	}

	// RequiresPasswordConfirmation MUST fail closed (403) when panel has no PasswordVerifier!
	ft.CallAction("docs", "nuke", map[string]any{"current_password": "any"}).AssertForbidden()
}

type secTenant struct {
	id, slug, name string
}

func (t secTenant) TenantID() string   { return t.id }
func (t secTenant) TenantSlug() string { return t.slug }
func (t secTenant) TenantName() string { return t.name }

type secTenantProvider struct {
	tenants map[string]secTenant
}

func (*secTenantProvider) SlugParam() string { return "tenant" }
func (p *secTenantProvider) ResolveTenant(r *web.Request) (filago.Tenant, error) {
	t, ok := p.tenants[r.PathValue("tenant")]
	if !ok {
		return nil, data.ErrNotFound
	}
	return t, nil
}
func (p *secTenantProvider) UserTenants(context.Context, filago.PanelUser) ([]filago.Tenant, error) {
	var out []filago.Tenant
	for _, t := range p.tenants {
		out = append(out, t)
	}
	return out, nil
}
func (*secTenantProvider) CanAccessTenant(context.Context, filago.PanelUser, string) bool {
	return true
}

//  5. RequireMFA enrolment flow (setup -> QR SVG -> enable -> unlock), Email OTP challenge,
//     MFAStatus error fail-closed 503, and TOTP replay + QR code generation.
type hardenedMFAProvider struct {
	filago.BaseAuthProvider
	mu           sync.Mutex
	mfaEnabled   bool
	totpSecret   string
	lastStep     int64
	emailCode    string
	statusErr    error
	recoveryLeft []string
}

func (a *hardenedMFAProvider) ResolveUser(*web.Request) (filago.PanelUser, bool) {
	return secUser{id: "u_mfa", name: "MFA User"}, true
}
func (a *hardenedMFAProvider) Login(*web.Request, filago.LoginInput) (filago.PanelUser, error) {
	return secUser{id: "u_mfa", name: "MFA User"}, nil
}
func (a *hardenedMFAProvider) MFAStatus(_ context.Context, _ filago.PanelUser) (filago.MFAStatus, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.statusErr != nil {
		return filago.MFAStatus{}, a.statusErr
	}
	return filago.MFAStatus{
		Enabled:       a.mfaEnabled,
		Required:      true,
		Methods:       []string{"totp", "email_otp"},
		EmailVerified: true,
	}, nil
}
func (a *hardenedMFAProvider) SetupTOTP(_ *web.Request, _ filago.PanelUser) (filago.TOTPSetup, error) {
	sec, err := security.GenerateTOTPSecret()
	if err != nil {
		return filago.TOTPSetup{}, err
	}
	cfg := security.TOTPConfig{Issuer: "Acme Admin"}
	uri := security.TOTPProvisioningURI(sec, "mfa@example.com", cfg)
	svg, err := security.GenerateQRCodeSVG(uri)
	if err != nil {
		return filago.TOTPSetup{}, err
	}
	a.mu.Lock()
	a.totpSecret = sec
	a.mu.Unlock()
	return filago.TOTPSetup{Secret: sec, ProvisioningURI: uri, QRSVG: svg}, nil
}
func (a *hardenedMFAProvider) EnableTOTP(_ *web.Request, _ filago.PanelUser, secret, code string) ([]string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if secret == "" {
		secret = a.totpSecret
	}
	step, ok := security.VerifyTOTPStep(secret, code, time.Now(), security.TOTPConfig{})
	if !ok {
		return nil, filago.ErrInvalidMFACode
	}
	a.totpSecret = secret
	a.mfaEnabled = true
	a.lastStep = step
	codes, _, _ := security.GenerateRecoveryCodes(4)
	a.recoveryLeft = codes
	return codes, nil
}
func (a *hardenedMFAProvider) VerifyMFA(_ *web.Request, _ filago.PanelUser, code string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	for i, c := range a.recoveryLeft {
		if c == code {
			a.recoveryLeft = append(a.recoveryLeft[:i], a.recoveryLeft[i+1:]...)
			return nil
		}
	}
	if a.emailCode != "" && code == a.emailCode {
		a.emailCode = ""
		return nil
	}
	if step, ok := security.VerifyTOTPStep(a.totpSecret, code, time.Now(), security.TOTPConfig{}); ok {
		if step <= a.lastStep {
			return filago.ErrInvalidMFACode
		}
		a.lastStep = step
		return nil
	}
	return filago.ErrInvalidMFACode
}
func (a *hardenedMFAProvider) SendEmailOTP(_ *web.Request, _ filago.PanelUser) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	code, err := security.GenerateNumericOTP(6)
	if err != nil {
		return err
	}
	a.emailCode = code
	return nil
}
func (a *hardenedMFAProvider) VerifyEmailOTP(_ *web.Request, _ filago.PanelUser, code string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.emailCode != "" && code == a.emailCode {
		a.emailCode = ""
		return nil
	}
	return filago.ErrInvalidMFACode
}

func TestSecurityRequireMFAEnrollmentEmailOTPAndFailClosed(t *testing.T) {
	prov := &hardenedMFAProvider{}
	panel := filago.NewPanel("admin").
		SetPath("/admin").
		Login().
		MFA().
		WithAuthProvider(prov)

	ft := filagotest.New(t, panel)

	// 1. User without MFA enrolled when MFAStatus.Required=true is blocked from dashboard,
	//    directed to /admin/mfa with mfa_enrollment_required=true, and CAN enrol via /admin/mfa/setup + /admin/mfa/enable!
	ft.Visit("").AssertForbidden()
	mfaPage := ft.Client().WithHeader("X-Inertia", "true").Get("/admin/mfa")
	mfaPage.AssertOK()
	mfaPage.AssertProp("mfa_enrollment_required", true)

	setupRes := ft.Client().PostJSON("/admin/mfa/setup", map[string]any{})
	setupRes.AssertOK()
	setup := setupRes.JSON[filago.TOTPSetup]()
	if setup.Secret == "" || !strings.Contains(setup.QRSVG, "<svg") {
		t.Fatalf("expected TOTP secret and SVG QR code, got %+v", setup)
	}

	totpCode, err := security.GenerateTOTP(setup.Secret, time.Now(), security.TOTPConfig{})
	if err != nil {
		t.Fatalf("GenerateTOTP: %v", err)
	}
	ft.Client().PostJSON("/admin/mfa/enable", map[string]any{
		"secret": setup.Secret,
		"code":   totpCode,
	}).
		AssertOK().
		AssertJSONPath("enabled", true)

	// Panel is now unlocked immediately after enrolment!
	ft.Visit("").AssertOK()

	// 2. MFAStatus error MUST fail closed with 503 Service Unavailable (not bypass MFA!).
	prov.mu.Lock()
	prov.statusErr = errors.New("database unreachable")
	prov.mu.Unlock()
	if resp := ft.Visit(""); resp.Status != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 Service Unavailable when MFAStatus fails, got %d", resp.Status)
	}

	// Clear error and test Email OTP send + verification on a fresh harness.
	prov.mu.Lock()
	prov.statusErr = nil
	prov.mu.Unlock()

	ft2 := filagotest.New(t, panel)
	ft2.Visit("").AssertForbidden()

	// A session that has passed only the password step cannot replace the enabled factor.
	ft2.Client().PostJSON("/admin/mfa/setup", map[string]any{}).AssertForbidden()
	attackerSecret, err := security.GenerateTOTPSecret()
	if err != nil {
		t.Fatalf("GenerateTOTPSecret: %v", err)
	}
	attackerCode, err := security.GenerateTOTP(attackerSecret, time.Now(), security.TOTPConfig{})
	if err != nil {
		t.Fatalf("GenerateTOTP: %v", err)
	}
	ft2.Client().PostJSON("/admin/mfa/enable", map[string]any{
		"secret": attackerSecret,
		"code":   attackerCode,
	}).AssertForbidden()
	ft2.Visit("").AssertForbidden()

	ft2.Client().PostJSON("/admin/mfa/email-otp/send", map[string]any{}).AssertOK()
	prov.mu.Lock()
	emailed := prov.emailCode
	prov.mu.Unlock()
	if len(emailed) != 6 {
		t.Fatalf("expected 6-digit email OTP, got %q", emailed)
	}
	ft2.Client().PostJSON("/admin/mfa", map[string]any{"code": emailed}).AssertOK().AssertJSONPath("verified", true)
	ft2.Visit("").AssertOK()
}

// 6. Localization (Panel.Translations) + DashboardPage.WithCanAccess + QR code generator.
func TestI18nDashboardAccessAndQRCode(t *testing.T) {
	docs := data.NewMemoryRepository(data.MemoryConfig[secDoc]{
		KeyOf: func(d secDoc) string { return d.ID },
	})

	dash := filago.NewDashboard("Executive").
		WithCanAccess(func(_ context.Context, user filago.PanelUser) bool {
			return user != nil && user.FilagoID() == "boss"
		})

	panel := filago.NewPanel("admin").
		SetPath("/admin").
		Locale("fr", "ltr").
		Translations("fr", map[string]string{
			"validation.required": "Le champ :attribute est obligatoire.",
			"ui.save":             "Enregistrer",
		}).
		Pages(dash).
		Resources(filago.BindResource(&secDocResource{repo: docs}))

	ft := filagotest.New(t, panel).ActingAs(secUser{id: "intern", name: "Intern"})

	// DashboardWithCanAccess denies intern (403) and allows boss (200).
	ft.Visit("").AssertForbidden()
	ft.ActingAs(secUser{id: "boss", name: "Boss"})
	dashRes := ft.Visit("")
	dashRes.AssertOK()
	dashRes.AssertProp("filago.panel.translations.save", "Enregistrer")

	// Validation message localized in French!
	valRes := ft.StoreResource("docs", map[string]any{"title": ""})
	if valRes.Status != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d", valRes.Status)
	}
	if !strings.Contains(valRes.Body, "Le champ Title est obligatoire.") {
		t.Fatalf("expected French validation message, got %s", valRes.Body)
	}

	// QR code SVG sanity check for long otpauth URI.
	svg, err := security.GenerateQRCodeSVG("otpauth://totp/Acme%20Admin:alice%40example.com?secret=JBSWY3DPEHPK3PXP&issuer=Acme%20Admin")
	if err != nil || !strings.HasPrefix(svg, "<svg ") || !strings.Contains(svg, "<path ") {
		t.Fatalf("expected valid QR SVG, err=%v svg=%q", err, svg)
	}
}
