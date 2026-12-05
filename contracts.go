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

// RegisteredRelationManager is the non-generic wrapper for RelationManager[Parent, Child].
type RegisteredRelationManager interface {
	Key() string
	Title(ctx context.Context) string
	RelationshipType() string // "has_many" | "has_many_through" | "belongs_to_many" | "morph_many" | "morph_to_many"
	CanViewForParent(ctx context.Context, parent any) bool
	ResolveTable(ctx context.Context, parentKey string) (*table.Blueprint, error)
	ExecuteTable(ctx context.Context, parentKey string, params table.RequestParams) (wire.TablePayload, error)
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
