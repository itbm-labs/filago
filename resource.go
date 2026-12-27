package filago

import (
	"context"

	"github.com/itbm-labs/filago/action"
	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/table"
	"github.com/itbm-labs/filago/widget"
	"github.com/itbm-labs/filago/wire"
)

// Resource[T] is implemented by host application resources and wrapped via BindResource(res).
type Resource[T any] interface {
	Slug() string
	Repository() data.Repository[T]

	// Blueprint builders called once at BindResource / Panel boot (resulting AST is immutable).
	Form(b *schema.Builder[T]) *schema.Blueprint
	Infolist(b *schema.Builder[T]) *schema.Blueprint
	Table(b *table.Builder[T]) *table.Blueprint

	// Optional extensions provided with defaults via BaseResource[T].
	IsScopedToTenant() bool
	Tabs() []table.Tab[T]
	RelationManagers() []RegisteredRelationManager
	HeaderWidgets(page string) []widget.Widget
	FooterWidgets(page string) []widget.Widget
	Hooks() LifecycleHooks[T]
	Policy() ResourcePolicy[T]
}

// Optional resource extension interfaces detected automatically by BindResource.

// NamedResource customizes navigation label, group, icon, sort order, and dynamic badge.
type NamedResource interface {
	NavLabel() string
	NavIcon() string
	NavGroup() string
	NavSort() int
	NavBadge(ctx context.Context) *wire.NavBadge
}

// LabelledResource sets the names of the records of a Resource, for page titles and buttons.
// Without it, Filago uses NavLabel or the slug, and removes an English plural ending for the
// singular name.
type LabelledResource interface {
	SingularLabel() string
	PluralLabel() string
}

// ClusteredResource assigns a Resource to a Cluster URL prefix and sub-navigation bar.
type ClusteredResource interface {
	ClusterSlug() string
}

// NestedResource mounts a child Resource beneath a parent Resource (`/{parent}/{parentRecord}/{slug}`).
type NestedResource interface {
	ParentResourceSlug() string
}

// ParentScopedResource is optionally implemented by NestedResource to tell
// Filago which child column stores the parent record key. When set, every
// nested CRUD/query path is automatically scoped to the active parent.
type ParentScopedResource interface {
	ParentForeignKey() string
}

// SingularResource marks a single-record Resource without an Index route.
type SingularResource interface {
	Singular() bool
	SingularRecordKey(ctx context.Context) string
}

// ModalResource runs Create/Edit/View inside Action modals over the Index table (ManageRecords mode).
type ModalResource interface {
	SimpleModalMode() bool
}

// GlobalSearchableResource customizes Cmd+K search titles and detail badges for T.
type GlobalSearchableResource[T any] interface {
	GlobalSearchTitle(record T) string
	GlobalSearchDetails(record T) map[string]string
}

// GloballySearchableAttributesResource overrides the columns searched by GlobalSearch
// (instead of defaulting to the table's searchable columns).
type GloballySearchableAttributesResource interface {
	GloballySearchableAttributes() []string
}

// GlobalSearchURLResource overrides the URL linked by a GlobalSearch result for T.
type GlobalSearchURLResource[T any] interface {
	GlobalSearchURL(record T, baseURL string) string
}

// GlobalSearchActionsResource attaches quick ActionDescriptors to each GlobalSearch hit.
type GlobalSearchActionsResource[T any] interface {
	GlobalSearchActions(ctx context.Context, record T) []wire.ActionDescriptor
}

// RecordTitleResource returns a human-readable title for a single record (used in breadcrumbs and headers).
type RecordTitleResource[T any] interface {
	RecordTitle(record T) string
}

// RecordSubNavigationResource customizes the record-level sub-navigation links shown on View/Edit pages.
type RecordSubNavigationResource[T any] interface {
	RecordSubNavigation(ctx context.Context, record T, baseURL string) []wire.NavItem
}

// ReplicableResource opts a Resource into the built-in ReplicateAction.
type ReplicableResource interface {
	Replicable() bool
}

// ReplicateMutator customizes a cloned record before ReplicateAction persists it.
type ReplicateMutator[T any] interface {
	MutateRecordBeforeReplicate(ctx context.Context, record *T) error
}

// FormSubActionsResource registers affix/embedded form sub-actions (such as Select
// CreateOptionAction / EditOptionAction) usable on standard Create & Edit pages as well as modals.
type FormSubActionsResource interface {
	FormSubActions() map[string]*action.Action
}

// ActionableResource registers custom header, row, bulk, and nested form modal actions.
type ActionableResource interface {
	Actions() []*action.Action
}

// LifecycleHooks defines all Filament v5 CRUD lifecycle interception points for T.
type LifecycleHooks[T any] struct {
	MutateFormDataBeforeFill   func(ctx context.Context, record T, state map[string]any) (map[string]any, error)
	MutateFormDataBeforeCreate func(ctx context.Context, state map[string]any) (map[string]any, error)
	BeforeCreate               func(ctx context.Context, record *T) error
	AfterCreate                func(ctx context.Context, record T) error
	MutateFormDataBeforeSave   func(ctx context.Context, record T, state map[string]any) (map[string]any, error)
	BeforeSave                 func(ctx context.Context, record *T) error
	AfterSave                  func(ctx context.Context, record T) error
	BeforeDelete               func(ctx context.Context, record T) error
	AfterDelete                func(ctx context.Context, record T) error
}

// BaseResource[T] provides sensible defaults so concrete resources only override what they need.
type BaseResource[T any] struct{}

func (BaseResource[T]) Form(*schema.Builder[T]) *schema.Blueprint     { return schema.NewBlueprint() }
func (BaseResource[T]) Infolist(*schema.Builder[T]) *schema.Blueprint { return nil }
func (BaseResource[T]) Table(b *table.Builder[T]) *table.Blueprint    { return b.Build() }
func (BaseResource[T]) IsScopedToTenant() bool                        { return true }
func (BaseResource[T]) Tabs() []table.Tab[T]                          { return nil }
func (BaseResource[T]) RelationManagers() []RegisteredRelationManager { return nil }
func (BaseResource[T]) HeaderWidgets(string) []widget.Widget          { return nil }
func (BaseResource[T]) FooterWidgets(string) []widget.Widget          { return nil }
func (BaseResource[T]) Hooks() LifecycleHooks[T]                      { return LifecycleHooks[T]{} }
func (BaseResource[T]) Policy() ResourcePolicy[T]                     { return nil }
