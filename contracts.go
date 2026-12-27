// Package filago provides FilamentPHP v5-inspired Admin Panels, Unified Schemas,
// Tables, Lazy Action Stacks, Widgets, Notifications, Multi-Tenancy, and Plugins
// built natively for Official Laravel Go (go.laravel.com).
package filago

import (
	"context"

	"go.laravel.com/web"

	"github.com/itbm-labs/filago/action"
	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/security"
	"github.com/itbm-labs/filago/table"
	"github.com/itbm-labs/filago/wire"
)

// PanelUser must be implemented by the host application's authenticated user model.
type PanelUser interface {
	FilagoID() string
	FilagoName() string
	FilagoAvatarURL() *string
	CanAccessPanel(ctx context.Context, panelID string) bool
}

// UserResolver extracts the authenticated PanelUser from a Laravel Go request.
type UserResolver func(r *web.Request) (PanelUser, bool)

// Tenant represents an active workspace/organization in a multi-tenant panel.
type Tenant interface {
	TenantID() string
	TenantSlug() string
	TenantName() string
}

// TenantProvider resolves and authorizes tenants on every panel request.
type TenantProvider interface {
	SlugParam() string
	ResolveTenant(r *web.Request) (Tenant, error)
	UserTenants(ctx context.Context, user PanelUser) ([]Tenant, error)
	CanAccessTenant(ctx context.Context, user PanelUser, tenantID string) bool
}

// TenantRegistrar is optionally implemented by a TenantProvider to allow authenticated
// users to create new tenants via GET/POST {path}/tenants/new.
type TenantRegistrar interface {
	RegisterTenantSchema() *schema.Blueprint
	CreateTenant(ctx context.Context, user PanelUser, state map[string]any) (Tenant, error)
}

// TenantProfileProvider is optionally implemented by a TenantProvider to expose
// tenant profile settings at GET/PUT {base}/tenant-profile.
type TenantProfileProvider interface {
	TenantProfileSchema() *schema.Blueprint
	HydrateTenant(ctx context.Context, tenant Tenant) (map[string]any, error)
	UpdateTenant(ctx context.Context, tenant Tenant, state map[string]any) error
}

// TenantBillingProvider is optionally implemented by a TenantProvider to expose
// a tenant billing link and enforce active subscription access in Panel middleware.
type TenantBillingProvider interface {
	BillingURL(ctx context.Context, tenant Tenant) string
	EnsureSubscribed(r *web.Request, tenant Tenant) *web.Response
}

// SubdomainTenantProvider is optionally implemented by a TenantProvider to mount
// tenant-scoped panel routes on a subdomain pattern (e.g. "{tenant}.example.com")
// without a path slug prefix.
type SubdomainTenantProvider interface {
	TenantDomainPattern() string
}

// NavGroupConfig configures icon, collapsibility, initial collapsed state, and sort order
// for a named navigation group on a Panel.
type NavGroupConfig struct {
	Label       string
	Icon        string
	Collapsible bool
	Collapsed   bool
	Sort        int
}

// Ability is an operation that a ResourcePolicy can permit.
type Ability string

// The abilities that RegisteredResource.CanAccess checks.
const (
	AbilityViewAny     Ability = "viewAny"
	AbilityView        Ability = "view"
	AbilityCreate      Ability = "create"
	AbilityUpdate      Ability = "update"
	AbilityDelete      Ability = "delete"
	AbilityRestore     Ability = "restore"
	AbilityForceDelete Ability = "forceDelete"
	AbilityReorder     Ability = "reorder"
)

// RecordSource is the table of a resource or of a relation manager, with its records and
// actions. The sub-protocol routes of the Panel use it. The methods check the policy for the
// current user, and they reach only the records of the current tenant and parent record.
type RecordSource interface {
	// EvalContext returns the context to evaluate a form or an action of a record.
	EvalContext(ctx context.Context, op, recordKey string, record any) *schema.EvalContext
	// LoadRecord returns a record, also when it is in the trash.
	LoadRecord(ctx context.Context, recordKey string) (any, error)
	ResolveAction(ctx context.Context, stack []wire.MountFrame) (*action.Action, error)
	MutateTableCell(ctx context.Context, req wire.TableCellMutationRequest) table.CellMutationResult
	ReorderTable(ctx context.Context, orderedKeys []string) error
	// ResolveBulkKeys returns the keys of all records that match the table state.
	ResolveBulkKeys(ctx context.Context, query *wire.TableQueryState) ([]string, error)
	// FilterAuthorizedBulkKeys removes the keys of unknown records from keys. It returns
	// action.ErrActionUnauthorized when the user cannot view one of the records.
	FilterAuthorizedBulkKeys(ctx context.Context, keys []string) ([]string, error)
	SearchFilterOptions(ec *schema.EvalContext, path, search string) ([]wire.SelectOption, error)
}

// RegisteredResource is the non-generic runtime interface stored by Panel so
// heterogeneous Resource[T] types coexist without Go generic slice covariance issues.
// BindResource returns one.
type RegisteredResource interface {
	RecordSource

	Slug() string
	Cluster() string
	ParentSlug() string
	IsSingular() bool
	// SingularKey returns the key of the only record of a singular resource.
	SingularKey(ctx context.Context) string
	Navigation(ctx context.Context, basePath string) wire.NavItem
	CanAccess(ctx context.Context, user PanelUser, ability Ability, recordKey string) bool
	GlobalSearch(ctx context.Context, query string, limit int) ([]wire.SearchResult, error)

	// ResolveSchema returns the form of the "create", "edit", or "view" page, with the saved
	// state and the record.
	ResolveSchema(ctx context.Context, op, recordKey string) (*schema.Blueprint, map[string]any, any, error)
	// RecordTitle returns the title of a record, or an empty string when it has none.
	RecordTitle(ctx context.Context, recordKey string) string
	// RecordSubNavigation returns the links of a record page. The result is false when the
	// resource has no links of its own.
	RecordSubNavigation(ctx context.Context, recordKey, recordURL string) ([]wire.NavItem, bool)
	RelationManagerByKey(key string) (RegisteredRelationManager, bool)
	// LoadRelationshipOptions returns the options of schema.Select(...).Relationship fields
	// that refer to this resource.
	LoadRelationshipOptions(ctx context.Context, user PanelUser, query schema.RelationshipOptionsQuery) ([]wire.SelectOption, error)

	// Unified Laravel Go handlers invoked by Panel's router.
	HandleIndex(r *web.Request) *web.Response
	HandleCreate(r *web.Request) *web.Response
	HandleStore(r *web.Request) *web.Response
	HandleView(r *web.Request) *web.Response
	HandleEdit(r *web.Request) *web.Response
	HandleUpdate(r *web.Request) *web.Response
	HandleDelete(r *web.Request) *web.Response
}

// RegisteredRelationManager is the non-generic wrapper for RelationManager[Parent, Child].
// BindRelationManager returns one. The context must carry the parent record, which the Panel
// adds for each request.
type RegisteredRelationManager interface {
	RecordSource

	Key() string
	Title(ctx context.Context) string
	RelationshipType() string // "has_many" | "has_many_through" | "belongs_to_many" | "morph_many" | "morph_to_many"
	CanViewForParent(ctx context.Context, parent any) bool
	ExecuteTable(ctx context.Context, params table.RequestParams) (wire.TablePayload, error)
}

// Page defines a custom page mounted inside a Panel.
type Page interface {
	Slug() string
	Title(ctx context.Context) string
	Navigation(ctx context.Context, basePath string) wire.NavItem
	CanAccess(ctx context.Context, user PanelUser) bool
	Handle(r *web.Request) *web.Response
}

// ClusteredPage is optionally implemented by Pages belonging to a Cluster.
type ClusteredPage interface {
	Cluster() string
}

// ActionablePage is optionally implemented by Pages (including Dashboards) that
// expose lazy header or modal Actions resolved through /_action/mount and /_action/submit.
type ActionablePage interface {
	Actions() []*action.Action
}

// FormPage is optionally implemented by custom Pages that render and accept POST
// submissions for a schema.Blueprint form (e.g. settings pages).
type FormPage interface {
	FormSchema() *schema.Blueprint
	HandleSubmit(r *web.Request) *web.Response
}

// PageSchemaResolver is optionally implemented by Pages exposing reactive schemas
// (such as custom form pages or dashboard filter forms) to /_schema/* sub-protocols.
// ResolvePageSchema returns the form and its saved values.
type PageSchemaResolver interface {
	ResolvePageSchema(r *web.Request, op string) (*schema.Blueprint, map[string]any, error)
}

// Cluster groups related Resources and Pages under a shared URL prefix,
// breadcrumb segment, and secondary sub-navigation bar.
type Cluster struct {
	Slug  string
	Title string
	Icon  string
	Group string
	Sort  int
}

// Plugin extends a Panel cleanly without forking core.
type Plugin interface {
	ID() string
	Register(p *Panel) error
	Boot(p *Panel) error
}

// RenderHookFunc produces a frontend component injection entry for a named Render Hook slot.
type RenderHookFunc func(ctx context.Context) (wire.RenderHookEntry, bool)

// Middleware wraps a Laravel Go handler inside Panel's execution pipeline.
type Middleware func(next func(*web.Request) *web.Response) func(*web.Request) *web.Response

// Columns, entries, filters, and select fields use these methods of an enum value.
type (
	HasLabel       interface{ Label() string }
	HasColor       interface{ Color() string }
	HasIcon        interface{ Icon() string }
	HasDescription interface{ Description() string }
)

// Aliases for the types that Panel.ContextSigner uses.
type (
	ContextSigner = security.ContextSigner
	ContextClaims = security.ContextClaims
)

// Request context keys for active Panel, PanelUser, Tenant, and SessionID.
type ctxKey int

const (
	ctxKeyPanel ctxKey = iota + 1
	ctxKeyUser
	ctxKeyTenant
	ctxKeySessionID
	ctxKeyResource
	ctxKeyPage
	ctxKeyParentSlug
	ctxKeyParentKey
	ctxKeyParentRecord
	ctxKeyParentCanUpdate
)

// CurrentPanel returns the active *Panel attached to the request context.
func CurrentPanel(ctx context.Context) (*Panel, bool) {
	p, ok := ctx.Value(ctxKeyPanel).(*Panel)
	return p, ok && p != nil
}

// CurrentUser returns the authenticated PanelUser attached to the request context.
func CurrentUser(ctx context.Context) (PanelUser, bool) {
	u, ok := ctx.Value(ctxKeyUser).(PanelUser)
	return u, ok && u != nil
}

// CurrentTenant returns the active Tenant (if any) attached to the request context.
func CurrentTenant(ctx context.Context) (Tenant, bool) {
	t, ok := ctx.Value(ctxKeyTenant).(Tenant)
	return t, ok && t != nil
}

// CurrentTenantID returns the active tenant ID or empty string when single-tenant.
func CurrentTenantID(ctx context.Context) string {
	if t, ok := CurrentTenant(ctx); ok {
		return t.TenantID()
	}
	return ""
}

// CurrentPanelURL returns the path of the active panel, with the tenant, without a slash at the
// end. Use it to make links to the pages and downloads of the panel.
func CurrentPanelURL(ctx context.Context) string {
	panel, ok := CurrentPanel(ctx)
	if !ok {
		return ""
	}
	tenant, _ := CurrentTenant(ctx)
	return panel.activeBaseURL(tenant)
}

// CurrentSessionID returns the bound session identifier attached to the request context.
func CurrentSessionID(ctx context.Context) string {
	s, _ := ctx.Value(ctxKeySessionID).(string)
	return s
}

// CurrentParentKey returns the active parent record key for a nested resource,
// or an empty string for a top-level resource.
func CurrentParentKey(ctx context.Context) string {
	s, _ := ctx.Value(ctxKeyParentKey).(string)
	return s
}

// CurrentParentRecord returns the loaded parent record attached during RelationManager
// execution, if available.
func CurrentParentRecord(ctx context.Context) (any, bool) {
	v := ctx.Value(ctxKeyParentRecord)
	return v, v != nil
}

// ParentCanUpdate reports whether the authenticated user is authorized to update the
// enclosing parent record during RelationManager evaluation (default false when unknown).
func ParentCanUpdate(ctx context.Context) bool {
	v, ok := ctx.Value(ctxKeyParentCanUpdate).(bool)
	return ok && v
}

func withRequestContext(r *web.Request, p *Panel, user PanelUser, tenant Tenant, sessionID string) *web.Request {
	ctx := r.Context()
	ctx = context.WithValue(ctx, ctxKeyPanel, p)
	ctx = context.WithValue(ctx, ctxKeyUser, user)
	if tenant != nil {
		ctx = context.WithValue(ctx, ctxKeyTenant, tenant)
		ctx = data.ContextWithTenant(ctx, tenant.TenantID())
	}
	ctx = context.WithValue(ctx, ctxKeySessionID, sessionID)
	return r.WithContext(ctx)
}

// withParent returns the context for the records that belong to one record of the resource
// parentSlug.
func withParent(ctx context.Context, parentSlug, parentKey string) context.Context {
	ctx = context.WithValue(ctx, ctxKeyParentSlug, parentSlug)
	return context.WithValue(ctx, ctxKeyParentKey, parentKey)
}

// parentKeyOf returns the key of the active parent record when it is a record of the
// resource parentSlug, or else an empty string.
func parentKeyOf(ctx context.Context, parentSlug string) string {
	if active, _ := ctx.Value(ctxKeyParentSlug).(string); active != parentSlug {
		return ""
	}
	return CurrentParentKey(ctx)
}

// withRelationParent returns the context for the relation managers of a record of the
// resource parentSlug.
func withRelationParent(ctx context.Context, parentSlug, parentKey string, parent any, canUpdate bool) context.Context {
	ctx = withParent(ctx, parentSlug, parentKey)
	ctx = context.WithValue(ctx, ctxKeyParentRecord, parent)
	return context.WithValue(ctx, ctxKeyParentCanUpdate, canUpdate)
}
