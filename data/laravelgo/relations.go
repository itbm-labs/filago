package laravelgo

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/internal/convert"
)

// ErrNoParent indicates a parent-bound Repository[Child] method was invoked on an
// unbound RelatedRepository[Parent, Child] before calling ForParent(parent).
var ErrNoParent = errors.New("filago/data/laravelgo: RelatedRepository requires a bound parent via ForParent")

// RelatedConfig configures a relationship-scoped Laravel Go repository backed by
// go.laravel.com/model.Related[Child](&parent, Relation).
type RelatedConfig[Parent, Child any] struct {
	// Relation is the snake_case relationship name declared on Parent's struct tag
	// (e.g., "comments", "tags", "deployments"). Required.
	Relation string
	// Kind optionally specifies the relationship kind:
	// "has_many", "has_many_through", "belongs_to_many", "morph_many", "morph_to_many".
	// When empty, automatically detected from Parent's model struct tag for Relation.
	Kind string
	// ForeignKey overrides the foreign key column on Child cleared by Dissociate
	// (e.g., "post_id" or "commentable_id"). Auto-detected from Parent's tag when empty.
	ForeignKey string
	// MorphTypeColumn overrides the morph type column on Child cleared by Dissociate
	// for morph_many relations (e.g., "commentable_type"). Auto-detected when empty.
	MorphTypeColumn string
	// InverseRelation optionally names Child's belongs_to or morph_to relationship
	// to use with model.Associate during Associate. When empty, model.Relate is used.
	InverseRelation string
	// KeyOf extracts the string primary key from a Child model. Defaults to reading KeyColumn.
	KeyOf func(Child) string
	// KeyColumn is the SQL primary key column on Child (default "id").
	KeyColumn string
	// TenantColumn enables automatic multi-tenant WHERE scoping on Child (e.g., "tenant_id").
	TenantColumn string
	// SoftDeleteColumn enables soft deletes on Child via a nullable timestamp column (e.g., "deleted_at").
	SoftDeleteColumn string
	// AllowedColumns strictly allow-lists client-accessible sort, filter, search, and aggregate columns on Child.
	// When nil, automatically derived from database-mapped struct fields on Child.
	AllowedColumns map[string]struct{}
	// SearchColumns lists columns searched when QuerySpec.Search is non-empty.
	SearchColumns []string
	// TabScopes maps tab keys to query modifiers on Child.
	TabScopes map[string]func(*model.Builder[Child]) *model.Builder[Child]
	// BaseScope limits the Child records that the repository can read, change, attach, and
	// associate. Its conditions are grouped, so an OR condition cannot widen the tenant scope.
	BaseScope func(*model.Builder[Child]) *model.Builder[Child]
}

// RelatedRepository adapts go.laravel.com/model relationships (has_many, has_many_through,
// belongs_to_many, morph_many, morph_to_many) to Filago's data.Repository[Child],
// data.TrashedFinder[Child], data.PivotRepository[Parent, Child], and
// data.AssociateRepository[Parent, Child] contracts.
//
// RelatedRepository is immutable after construction. Call ForParent(parent) to obtain a
// request-scoped Repository[Child] bound to a specific parent record without mutating the
// shared instance.
type RelatedRepository[Parent, Child any] struct {
	rows[Child]
	parent          *Parent
	relation        string
	inverseRelation string
	relationExists  bool
	inverseExists   bool
	kind            string
	foreignKey      string
	morphTypeColumn string
}

// NewRelated constructs an immutable RelatedRepository[Parent, Child].
func NewRelated[Parent, Child any](cfg RelatedConfig[Parent, Child]) *RelatedRepository[Parent, Child] {
	r := &RelatedRepository[Parent, Child]{
		rows: newRows(rows[Child]{
			keyOf:            cfg.KeyOf,
			keyColumn:        cfg.KeyColumn,
			tenantColumn:     cfg.TenantColumn,
			softDeleteColumn: cfg.SoftDeleteColumn,
			allowedColumns:   cfg.AllowedColumns,
			searchColumns:    cfg.SearchColumns,
			tabScopes:        cfg.TabScopes,
			baseScope:        cfg.BaseScope,
		}),
		relation:        cfg.Relation,
		inverseRelation: cfg.InverseRelation,
		kind:            cfg.Kind,
		foreignKey:      cfg.ForeignKey,
		morphTypeColumn: cfg.MorphTypeColumn,
	}
	parentType := unwrapElementModelType(reflect.TypeFor[Parent]())
	info, exists := modelMeta(parentType).relations[cfg.Relation]
	if exists {
		r.relationExists = true
		r.kind = cmp.Or(r.kind, info.kind)
		switch info.kind {
		case "has_many", "has_one":
			r.foreignKey = cmp.Or(r.foreignKey, info.foreignKey, db.ColumnName(parentType.Name())+"_id")
		case "morph_many", "morph_one":
			if info.morph != "" {
				r.foreignKey = cmp.Or(r.foreignKey, info.morph+"_id")
				r.morphTypeColumn = cmp.Or(r.morphTypeColumn, info.morph+"_type")
			}
		}
	}
	inverse := r.meta.relations[cfg.InverseRelation]
	r.inverseExists = inverse.kind == "belongs_to" || inverse.kind == "morph_to"
	return r
}

// ForParent returns an immutable shallow copy scoped to parent so it can be used directly
// as a data.Repository[Child] and data.TrashedFinder[Child].
func (r *RelatedRepository[Parent, Child]) ForParent(parent Parent) *RelatedRepository[Parent, Child] {
	clone := *r
	clone.parent = &parent
	return &clone
}

// BindParent is ForParent for data.ParentBinder.
func (r *RelatedRepository[Parent, Child]) BindParent(parent Parent) data.Repository[Child] {
	return r.ForParent(parent)
}

// Relation returns the configured relationship name on Parent.
func (r *RelatedRepository[Parent, Child]) Relation() string { return r.relation }

// Kind returns the resolved relationship kind ("has_many", "has_many_through",
// "belongs_to_many", "morph_many", or "morph_to_many").
func (r *RelatedRepository[Parent, Child]) Kind() string { return r.kind }

// children returns the query for the children of the bound parent.
func (r *RelatedRepository[Parent, Child]) children(tenantID, trashed string) (*model.Builder[Child], error) {
	if err := r.requireBoundParent(); err != nil {
		return nil, err
	}
	return r.scope(model.Related[Child](r.parent, r.relation), tenantID, trashed), nil
}

// anyChild returns the query for all Child records, whatever their parent is.
func (r *RelatedRepository[Parent, Child]) anyChild(tenantID string) *model.Builder[Child] {
	return r.scope(model.Query[Child](), tenantID, "")
}

func (r *RelatedRepository[Parent, Child]) findChild(ctx context.Context, key, tenantID, trashed string) (Child, error) {
	q, err := r.children(tenantID, trashed)
	if err != nil {
		var zero Child
		return zero, err
	}
	return r.first(ctx, q, key)
}

// Find loads a single child record scoped to the bound parent and tenantID, excluding soft-deleted rows.
func (r *RelatedRepository[Parent, Child]) Find(ctx context.Context, key string, tenantID string) (Child, error) {
	return r.findChild(ctx, key, tenantID, "")
}

// FindTrashed loads a single child record scoped to the bound parent and tenantID regardless
// of soft-delete state, reporting whether it is currently trashed.
func (r *RelatedRepository[Parent, Child]) FindTrashed(ctx context.Context, key string, tenantID string) (Child, bool, error) {
	child, err := r.findChild(ctx, key, tenantID, "with")
	return child, err == nil && r.IsTrashed(child), err
}

// Paginate queries related children of the bound parent via model.Related[Child].
func (r *RelatedRepository[Parent, Child]) Paginate(ctx context.Context, spec data.QuerySpec, aggregates []data.AggregateRequest) (data.PageResult[Child], error) {
	q, err := r.children(spec.TenantID, spec.Trashed)
	if err != nil {
		return data.PageResult[Child]{}, err
	}
	return r.paginate(ctx, q, spec, aggregates)
}

// Create inserts a new child model associated with the bound parent via model.CreateRelated.
// For belongs_to_many and morph_to_many relations, both the child row and join row are created atomically.
func (r *RelatedRepository[Parent, Child]) Create(ctx context.Context, record *Child) error {
	if err := r.requireBoundParent(); err != nil {
		return err
	}
	if r.kind == "has_many_through" || r.kind == "has_one_through" {
		return fmt.Errorf("filago/data/laravelgo: cannot create directly through read-only %s relation %q", r.kind, r.relation)
	}
	return r.wrap("create", "", model.CreateRelated(ctx, r.parent, r.relation, record))
}

// Update saves changes to an existing child record after verifying membership under the bound parent.
func (r *RelatedRepository[Parent, Child]) Update(ctx context.Context, record *Child) error {
	if err := r.requireBoundParent(); err != nil {
		return err
	}
	key := r.KeyOf(*record)
	if _, err := r.findChild(ctx, key, r.relationTenantID(ctx, *r.parent), "with"); err != nil {
		return err
	}
	return r.wrap("update", key, model.Save(ctx, record))
}

// Delete soft-deletes (when SoftDeleteColumn is configured) or permanently removes a child
// belonging to the bound parent.
func (r *RelatedRepository[Parent, Child]) Delete(ctx context.Context, key string, tenantID string) error {
	if r.softDeleteColumn == "" {
		return r.ForceDelete(ctx, key, tenantID)
	}
	if _, err := r.findChild(ctx, key, tenantID, ""); err != nil {
		return err
	}
	return r.softDelete(ctx, key, tenantID)
}

// Restore clears SoftDeleteColumn on a trashed child belonging to the bound parent.
func (r *RelatedRepository[Parent, Child]) Restore(ctx context.Context, key string, tenantID string) error {
	if r.softDeleteColumn == "" {
		return nil
	}
	if _, err := r.findChild(ctx, key, tenantID, "only"); err != nil {
		return err
	}
	return r.restore(ctx, key, tenantID)
}

// ForceDelete permanently removes a child belonging to the bound parent (detaching its
// join row first for many-to-many relations inside a transaction).
func (r *RelatedRepository[Parent, Child]) ForceDelete(ctx context.Context, key string, tenantID string) error {
	if _, err := r.findChild(ctx, key, tenantID, "with"); err != nil {
		return err
	}
	return db.Transaction(ctx, func(ctx context.Context) error {
		if r.isPivotRelation() {
			if err := r.Detach(ctx, *r.parent, key); err != nil {
				return err
			}
		}
		return r.forceDelete(ctx, key, tenantID)
	})
}

// Reorder puts the listed children of the bound parent in the order of orderedKeys.
func (r *RelatedRepository[Parent, Child]) Reorder(ctx context.Context, column string, orderedKeys []string, tenantID string) error {
	q, err := r.children(tenantID, "with")
	if err != nil {
		return err
	}
	return r.reorder(ctx, q, column, orderedKeys, tenantID)
}

// Attach inserts a join table row linking parent to childKey via model.Attach or model.AttachWith
// after verifying the child exists within parent's tenant scope.
// Implements data.PivotRepository[Parent, Child].
func (r *RelatedRepository[Parent, Child]) Attach(ctx context.Context, parent Parent, childKey string, pivot map[string]any) error {
	if err := r.requireKind("Attach", pivotKinds); err != nil {
		return err
	}
	if _, err := r.first(ctx, r.anyChild(r.relationTenantID(ctx, parent)), childKey); err != nil {
		return err
	}
	parsedKey, _ := parseColumnValue(r.keyType, childKey)
	if len(pivot) == 0 {
		return r.wrap("attach", childKey, model.Attach(ctx, &parent, r.relation, parsedKey))
	}
	values := make(db.Values, len(pivot))
	maps.Copy(values, pivot)
	return r.wrap("attach", childKey, model.AttachWith(ctx, &parent, r.relation, map[any]db.Values{parsedKey: values}))
}

// Detach deletes the join table row linking parent to childKey via model.Detach.
// Implements data.PivotRepository[Parent, Child].
func (r *RelatedRepository[Parent, Child]) Detach(ctx context.Context, parent Parent, childKey string) error {
	if err := r.requireKind("Detach", pivotKinds); err != nil {
		return err
	}
	parsedKey, ok := parseColumnValue(r.keyType, childKey)
	if !ok {
		return data.ErrNotFound
	}
	_, err := model.Detach(ctx, &parent, r.relation, parsedKey)
	return r.wrap("detach", childKey, err)
}

// Sync reconciles parent's join table rows to match childKeys exactly via model.Sync
// after verifying every child exists within parent's tenant scope.
// Implements data.PivotRepository[Parent, Child].
func (r *RelatedRepository[Parent, Child]) Sync(ctx context.Context, parent Parent, childKeys []string) error {
	if err := r.requireKind("Sync", pivotKinds); err != nil {
		return err
	}
	tenantID := r.relationTenantID(ctx, parent)
	parsedKeys := make([]any, len(childKeys))
	for i, key := range childKeys {
		if _, err := r.first(ctx, r.anyChild(tenantID), key); err != nil {
			return r.wrap("sync", key, err)
		}
		parsedKeys[i], _ = parseColumnValue(r.keyType, key)
	}
	_, err := model.Sync(ctx, &parent, r.relation, parsedKeys)
	return r.wrap("sync", "", err)
}

// Associate links an existing Child record to parent (setting foreign key and morph type when applicable).
// Implements data.AssociateRepository[Parent, Child].
func (r *RelatedRepository[Parent, Child]) Associate(ctx context.Context, parent Parent, childKey string) error {
	if err := r.requireKind("Associate", ownerKinds); err != nil {
		return err
	}
	if r.inverseRelation != "" && !r.inverseExists {
		return fmt.Errorf("%w: inverse relation %q", data.ErrInvalidColumn, r.inverseRelation)
	}
	child, err := r.first(ctx, r.anyChild(r.relationTenantID(ctx, parent)), childKey)
	if err != nil {
		return err
	}
	if r.inverseRelation != "" {
		model.Associate(&child, r.inverseRelation, &parent)
	} else if err := model.Relate(&parent, r.relation, &child); err != nil {
		return r.wrap("associate", childKey, err)
	}
	return r.wrap("associate", childKey, model.Save(ctx, &child))
}

// Dissociate clears the foreign key (and morph type for morph_many) on a Child record
// currently associated with parent.
// Implements data.AssociateRepository[Parent, Child].
func (r *RelatedRepository[Parent, Child]) Dissociate(ctx context.Context, parent Parent, childKey string) error {
	if err := r.requireKind("Dissociate", ownerKinds); err != nil {
		return err
	}
	cleared := db.Values{r.foreignKey: nil}
	if r.kind == "morph_many" || r.kind == "morph_one" {
		cleared[r.morphTypeColumn] = nil
	}
	if _, missing := cleared[""]; missing {
		return fmt.Errorf("%w: relation %q has no known foreign key or morph type column", data.ErrInvalidColumn, r.relation)
	}
	tenantID := r.relationTenantID(ctx, parent)
	if _, err := r.ForParent(parent).Find(ctx, childKey, tenantID); err != nil {
		return err
	}
	return r.write("dissociate", childKey, r.anyChild(tenantID), func(q *model.Builder[Child]) (int64, error) {
		return q.Update(ctx, cleared)
	})
}

// The kinds of relationship that Attach and Associate support.
var (
	pivotKinds = []string{"belongs_to_many", "morph_to_many", "morphed_by_many"}
	ownerKinds = []string{"has_many", "has_one", "morph_many", "morph_one"}
)

func (r *RelatedRepository[Parent, Child]) isPivotRelation() bool {
	return slices.Contains(pivotKinds, r.kind)
}

func (r *RelatedRepository[Parent, Child]) requireRelation() error {
	if !r.relationExists {
		return fmt.Errorf("%w: relation %q on %v", data.ErrInvalidColumn, r.relation, reflect.TypeFor[Parent]())
	}
	return nil
}

func (r *RelatedRepository[Parent, Child]) requireKind(operation string, kinds []string) error {
	if err := r.requireRelation(); err != nil {
		return err
	}
	if !slices.Contains(kinds, r.kind) {
		return fmt.Errorf("filago/data/laravelgo: %s does not support the %q relation %q", operation, r.kind, r.relation)
	}
	return nil
}

func (r *RelatedRepository[Parent, Child]) requireBoundParent() error {
	if err := r.requireRelation(); err != nil {
		return err
	}
	if r.parent == nil {
		return ErrNoParent
	}
	return nil
}

// wrap adds the operation, the relation, and the key to err.
func (r *RelatedRepository[Parent, Child]) wrap(operation, key string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("filago/data/laravelgo: %s related %s(%s): %w", operation, r.relation, key, err)
}

// relationTenantID returns the tenant that children of parent must belong to: the active
// tenant of the request, or else the tenant of the parent.
func (r *RelatedRepository[Parent, Child]) relationTenantID(ctx context.Context, parent Parent) string {
	if r.tenantColumn == "" {
		return ""
	}
	if tenantID := data.TenantFromContext(ctx); tenantID != "" {
		return tenantID
	}
	if val, ok := data.ReadPath(parent, r.tenantColumn); ok && val != nil {
		return convert.Display(val)
	}
	return ""
}
