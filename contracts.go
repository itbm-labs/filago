// Package filago provides FilamentPHP v5-inspired Admin Panels, Unified Schemas,
// Tables, Lazy Action Stacks, Widgets, Notifications, Multi-Tenancy, and Plugins
// built natively for Official Laravel Go (go.laravel.com).
package filago

import (
	"context"

	"go.laravel.com/web"

	"github.com/itbm-labs/filago/action"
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

// RegisteredResource is the non-generic runtime interface stored by Panel so
// heterogeneous Resource[T] types coexist without Go generic slice covariance issues.
type RegisteredResource interface {
	Slug() string
	Cluster() string
	ParentSlug() string
	IsSingular() bool
	Navigation(ctx context.Context, basePath string) wire.NavItem
	CanAccess(ctx context.Context, user PanelUser, ability string, recordKey string) bool
	GlobalSearch(ctx context.Context, query string, limit int) ([]wire.SearchResult, error)

	// Unified Laravel Go handlers invoked by Panel's router.
	HandleIndex(r *web.Request) *web.Response
	HandleCreate(r *web.Request) *web.Response
	HandleStore(r *web.Request) *web.Response
	HandleView(r *web.Request) *web.Response
	HandleEdit(r *web.Request) *web.Response
	HandleUpdate(r *web.Request) *web.Response
	HandleDelete(r *web.Request) *web.Response

	// Sub-protocol evaluators invoked by Panel's central sub-protocol routes.
	ResolveSchema(ctx context.Context, op string, recordKey string) (*schema.Blueprint, map[string]any, error)
	ResolveTable(ctx context.Context, relation string, parentKey string) (*table.Blueprint, error)
	ResolveAction(ctx context.Context, stack []wire.MountFrame) (*action.Action, error)
	MutateTableCell(ctx context.Context, user PanelUser, tenantID string, req wire.TableCellMutationRequest) table.CellMutationResult
	ReorderTable(ctx context.Context, user PanelUser, tenantID string, orderedKeys []string) error
}

// RecordSchemaResolver is optionally implemented by RegisteredResource to return
// the loaded typed record alongside the schema Blueprint and hydrated state so
// schema.RecordAs[T](ec) works during /_schema/evaluate, /_schema/options, and
// /_schema/validate-step sub-protocol calls.
type RecordSchemaResolver interface {
	ResolveSchemaWithRecord(ctx context.Context, op string, recordKey string) (*schema.Blueprint, map[string]any, any, error)
}

// RecordLoader is optionally implemented by RegisteredResource so sub-protocol
// handlers can populate EvalContext.Record (including soft-deleted records).
type RecordLoader interface {
	LoadRecord(ctx context.Context, recordKey string) (any, error)
}

// BulkKeyResolver is optionally implemented by RegisteredResource to resolve all
// matching record keys across every page for SelectAll bulk actions.
type BulkKeyResolver interface {
	ResolveBulkKeys(ctx context.Context, tenantID string, query *wire.TableQueryState) ([]string, error)
}

// BulkKeyValidator is optionally implemented by RegisteredResource (and InteractiveRelationManager)
// to verify and filter client-supplied bulk_record_keys against tenant/parent scope and view access.
type BulkKeyValidator interface {
	FilterAuthorizedBulkKeys(ctx context.Context, user PanelUser, tenantID string, keys []string) ([]string, error)
}

// RelationshipOptionSource is optionally implemented by RegisteredResource to back
// schema.Select(...).Relationship(name, titleAttr) fields automatically.
type RelationshipOptionSource interface {
	LoadRelationshipOptions(ctx context.Context, user PanelUser, titleAttr, search string, limit int) ([]wire.SelectOption, error)
}

// RecordStateHydrator is optionally implemented by RegisteredResource to hydrate an existing
// record into state before validating upload references during action submits.
type RecordStateHydrator interface {
	HydrateRecordState(ctx context.Context, record any) (map[string]any, error)
}

// RelationManagerLookup is optionally implemented by RegisteredResource so Panel
// sub-protocol routes can look up a bound relation manager by key.
type RelationManagerLookup interface {
	RelationManagerByKey(key string) (RegisteredRelationManager, bool)
}

// RecordNavigationProvider is optionally implemented by RegisteredResource so
// Panel breadcrumbs and record sub-navigation can inspect record titles and links.
type RecordNavigationProvider interface {
	RecordTitleByKey(ctx context.Context, recordKey string) string
	RecordSubNavigationByKey(ctx context.Context, recordKey string, baseURL string) ([]wire.NavItem, bool)
}

// RegisteredRelationManager is the non-generic wrapper for RelationManager[Parent, Child].
type RegisteredRelationManager interface {
	Key() string
	Title(ctx context.Context) string
	RelationshipType() string // "has_many" | "has_many_through" | "belongs_to_many" | "morph_many" | "morph_to_many"
	CanViewForParent(ctx context.Context, parent any) bool
	ResolveTable(ctx context.Context, parentKey string) (*table.Blueprint, error)
	ExecuteTable(ctx context.Context, parentKey string, params table.RequestParams) (wire.TablePayload, error)
}

// InteractiveRelationManager extends RegisteredRelationManager with full CRUD actions,
// reactive modal schemas, inline cell mutations, drag-and-drop reordering, and bulk key resolution.
type InteractiveRelationManager interface {
	RegisteredRelationManager
	ResolveAction(ctx context.Context, parentKey string, stack []wire.MountFrame) (*action.Action, error)
	ResolveSchema(ctx context.Context, parentKey string, op string, recordKey string) (*schema.Blueprint, map[string]any, any, error)
	MutateTableCell(ctx context.Context, user PanelUser, tenantID string, parentKey string, req wire.TableCellMutationRequest) table.CellMutationResult
	ReorderTable(ctx context.Context, user PanelUser, tenantID string, parentKey string, orderedKeys []string) error
	ResolveBulkKeys(ctx context.Context, tenantID string, parentKey string, query *wire.TableQueryState) ([]string, error)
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
type PageSchemaResolver interface {
	ResolvePageSchema(ctx context.Context, op string) (*schema.Blueprint, map[string]any, error)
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

// Enum helper interfaces auto-detected by Columns, Entries, Filters, and Select fields.
type HasLabel interface{ Label() string }
type HasColor interface{ Color() string }
type HasIcon interface{ Icon() string }
type HasDescription interface{ Description() string }

// Security type aliases exposed at the root filago package for ergonomic imports.
type ContextSigner = security.ContextSigner
type ContextClaims = security.ContextClaims

// Request context keys for active Panel, PanelUser, Tenant, and SessionID.
type ctxKey int

const (
	ctxKeyPanel ctxKey = iota + 1
	ctxKeyUser
	ctxKeyTenant
	ctxKeySessionID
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
	}
	ctx = context.WithValue(ctx, ctxKeySessionID, sessionID)
	return r.WithContext(ctx)
}

func withParentKey(r *web.Request, parentKey string) *web.Request {
	if parentKey == "" {
		return r
	}
	ctx := context.WithValue(r.Context(), ctxKeyParentKey, parentKey)
	return r.WithContext(ctx)
}

func withParentRecord(ctx context.Context, parent any) context.Context {
	if parent == nil {
		return ctx
	}
	return context.WithValue(ctx, ctxKeyParentRecord, parent)
}

func withParentCanUpdate(ctx context.Context, allowed bool) context.Context {
	return context.WithValue(ctx, ctxKeyParentCanUpdate, allowed)
}
