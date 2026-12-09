package laravelgo

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/itbm-labs/filago/data"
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
	// KeyOf extracts the string primary key from a Child model. Defaults to reading KeyColumn / "id".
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
	// BaseScope applies an optional base query modifier to every read query on Child.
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
	cfg             RelatedConfig[Parent, Child]
	parent          *Parent
	parentType      reflect.Type
	childType       reflect.Type
	childKeyType    reflect.Type
	childMeta       compiledModelMeta
	relationExists  bool
	inverseExists   bool
	kind            string
	foreignKey      string
	morphTypeColumn string
}

// NewRelated constructs an immutable RelatedRepository[Parent, Child].
func NewRelated[Parent, Child any](cfg RelatedConfig[Parent, Child]) *RelatedRepository[Parent, Child] {
	if cfg.KeyColumn == "" {
		cfg.KeyColumn = "id"
	}
	if cfg.KeyOf == nil {
		keyCol := cfg.KeyColumn
		cfg.KeyOf = func(rec Child) string {
			if val, ok := data.ReadPath(rec, keyCol); ok && val != nil {
				return fmt.Sprint(val)
			}
			if val, ok := data.ReadPath(rec, "id"); ok && val != nil {
				return fmt.Sprint(val)
			}
			return ""
		}
	}

	parentType := unwrapElementModelType(reflect.TypeFor[Parent]())
	childType := reflect.TypeFor[Child]()
	if cfg.AllowedColumns == nil {
		cfg.AllowedColumns = defaultModelColumns(childType)
	}

	parentMeta := compileModelMeta(parentType)
	childMeta := compileModelMeta(childType)
	childKeyType, _ := fieldTypeForDBColumn(childType, cfg.KeyColumn)

	relInfo, relExists := parentMeta.relations[cfg.Relation]
	kind := cfg.Kind
	if kind == "" && relExists {
		kind = relInfo.kind
	}

	foreignKey := cfg.ForeignKey
	morphTypeCol := cfg.MorphTypeColumn
	if relExists {
		switch relInfo.kind {
		case "has_many", "has_one":
			if foreignKey == "" {
				if relInfo.foreignKey != "" {
					foreignKey = relInfo.foreignKey
				} else if parentType != nil {
					foreignKey = db.ColumnName(parentType.Name()) + "_id"
				}
			}
		case "morph_many", "morph_one":
			if foreignKey == "" && relInfo.morph != "" {
				foreignKey = relInfo.morph + "_id"
			}
			if morphTypeCol == "" && relInfo.morph != "" {
				morphTypeCol = relInfo.morph + "_type"
			}
		}
	}

	inverseExists := false
	if cfg.InverseRelation != "" {
		if inv, ok := childMeta.relations[cfg.InverseRelation]; ok && (inv.kind == "belongs_to" || inv.kind == "morph_to") {
			inverseExists = true
		}
	}

	return &RelatedRepository[Parent, Child]{
		cfg:             cfg,
		parentType:      parentType,
		childType:       childType,
		childKeyType:    childKeyType,
		childMeta:       childMeta,
		relationExists:  relExists,
		inverseExists:   inverseExists,
		kind:            kind,
		foreignKey:      foreignKey,
		morphTypeColumn: morphTypeCol,
	}
}

// ForParent returns an immutable shallow copy scoped to parent so it can be used directly
// as a data.Repository[Child] and data.TrashedFinder[Child].
func (r *RelatedRepository[Parent, Child]) ForParent(parent Parent) *RelatedRepository[Parent, Child] {
	p := parent
	clone := *r
	clone.parent = &p
	return &clone
}

// Relation returns the configured relationship name on Parent.
func (r *RelatedRepository[Parent, Child]) Relation() string {
	return r.cfg.Relation
}

// Kind returns the resolved relationship kind ("has_many", "has_many_through",
// "belongs_to_many", "morph_many", or "morph_to_many").
func (r *RelatedRepository[Parent, Child]) Kind() string {
	return r.kind
}

// KeyOf returns the string primary key of record.
func (r *RelatedRepository[Parent, Child]) KeyOf(record Child) string {
	return r.cfg.KeyOf(record)
}

// Find loads a single child record scoped to the bound parent and tenantID, excluding soft-deleted rows.
func (r *RelatedRepository[Parent, Child]) Find(ctx context.Context, key string, tenantID string) (Child, error) {
	var zero Child
	q, err := r.baseQuery(tenantID, "")
	if err != nil {
		return zero, err
	}
	parsedKey, ok := parseModelKey(r.childKeyType, key)
	if !ok {
		return zero, data.ErrNotFound
	}
	rec, err := q.WhereEq(r.cfg.KeyColumn, parsedKey).First(ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return zero, data.ErrNotFound
		}
		return rec, fmt.Errorf("filago/data/laravelgo: related find %s(%s): %w", r.cfg.Relation, key, err)
	}
	return rec, nil
}

// FindTrashed loads a single child record scoped to the bound parent and tenantID regardless
// of soft-delete state, reporting whether it is currently trashed.
func (r *RelatedRepository[Parent, Child]) FindTrashed(ctx context.Context, key string, tenantID string) (Child, bool, error) {
	var zero Child
	q, err := r.baseQuery(tenantID, "with")
	if err != nil {
		return zero, false, err
	}
	parsedKey, ok := parseModelKey(r.childKeyType, key)
	if !ok {
		return zero, false, data.ErrNotFound
	}
	rec, err := q.WhereEq(r.cfg.KeyColumn, parsedKey).First(ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return zero, false, data.ErrNotFound
		}
		return rec, false, fmt.Errorf("filago/data/laravelgo: related find trashed %s(%s): %w", r.cfg.Relation, key, err)
	}
	return rec, r.IsTrashed(rec), nil
}

// IsTrashed reports whether record is soft-deleted based on SoftDeleteColumn.
func (r *RelatedRepository[Parent, Child]) IsTrashed(record Child) bool {
	if r.cfg.SoftDeleteColumn == "" {
		return false
	}
	return isSoftDeleted(record, r.cfg.SoftDeleteColumn)
}

// Paginate queries related children of the bound parent via model.Related[Child].
func (r *RelatedRepository[Parent, Child]) Paginate(ctx context.Context, spec data.QuerySpec, aggregates []data.AggregateRequest) (data.PageResult[Child], error) {
	if err := validateQuerySpec(r.cfg.AllowedColumns, r.childType, r.childMeta, spec, aggregates); err != nil {
		return data.PageResult[Child]{}, err
	}
	base, err := r.baseQuery(spec.TenantID, spec.Trashed)
	if err != nil {
		return data.PageResult[Child]{}, err
	}
	return executePaginate(ctx, base, spec, aggregates, r.cfg.KeyColumn, r.cfg.SearchColumns, r.cfg.TabScopes)
}

// PaginateFor is a convenience helper equivalent to r.ForParent(parent).Paginate(ctx, spec, aggregates).
func (r *RelatedRepository[Parent, Child]) PaginateFor(ctx context.Context, parent Parent, spec data.QuerySpec, aggregates []data.AggregateRequest) (data.PageResult[Child], error) {
	return r.ForParent(parent).Paginate(ctx, spec, aggregates)
}

// Create inserts a new child model associated with the bound parent via model.CreateRelated.
// For belongs_to_many and morph_to_many relations, both the child row and join row are created atomically.
func (r *RelatedRepository[Parent, Child]) Create(ctx context.Context, record *Child) error {
	if err := r.requireBoundParent(); err != nil {
		return err
	}
	if r.kind == "has_many_through" || r.kind == "has_one_through" {
		return fmt.Errorf("filago/data/laravelgo: cannot create directly through read-only %s relation %q", r.kind, r.cfg.Relation)
	}
	if err := model.CreateRelated(ctx, r.parent, r.cfg.Relation, record); err != nil {
		return fmt.Errorf("filago/data/laravelgo: create related %s: %w", r.cfg.Relation, err)
	}
	return nil
}

// Update saves changes to an existing child record after verifying membership under the bound parent.
func (r *RelatedRepository[Parent, Child]) Update(ctx context.Context, record *Child) error {
	if record == nil {
		return data.ErrNotFound
	}
	if err := r.requireBoundParent(); err != nil {
		return err
	}
	q, err := r.baseQuery(r.parentTenantID(*r.parent), "with")
	if err != nil {
		return err
	}
	key := r.KeyOf(*record)
	parsedKey, ok := parseModelKey(r.childKeyType, key)
	if !ok {
		return data.ErrNotFound
	}
	exists, err := q.WhereEq(r.cfg.KeyColumn, parsedKey).Exists(ctx)
	if err != nil {
		return fmt.Errorf("filago/data/laravelgo: verify related update %s(%s): %w", r.cfg.Relation, key, err)
	}
	if !exists {
		return data.ErrNotFound
	}
	if err := model.Save(ctx, record); err != nil {
		return fmt.Errorf("filago/data/laravelgo: update related %s(%s): %w", r.cfg.Relation, key, err)
	}
	return nil
}

// Delete soft-deletes (when SoftDeleteColumn is configured) or permanently removes a child
// belonging to the bound parent.
func (r *RelatedRepository[Parent, Child]) Delete(ctx context.Context, key string, tenantID string) error {
	if r.cfg.SoftDeleteColumn != "" {
		q, err := r.baseQuery(tenantID, "")
		if err != nil {
			return err
		}
		parsedKey, ok := parseModelKey(r.childKeyType, key)
		if !ok {
			return data.ErrNotFound
		}
		exists, err := q.WhereEq(r.cfg.KeyColumn, parsedKey).Exists(ctx)
		if err != nil {
			return fmt.Errorf("filago/data/laravelgo: verify related delete %s(%s): %w", r.cfg.Relation, key, err)
		}
		if !exists {
			return data.ErrNotFound
		}
		now := date.Now(ctx)
		affected, err := r.directChildQuery(tenantID, "").WhereEq(r.cfg.KeyColumn, parsedKey).Update(ctx, db.Values{
			r.cfg.SoftDeleteColumn: now,
		})
		if err != nil {
			return fmt.Errorf("filago/data/laravelgo: soft delete related %s(%s): %w", r.cfg.Relation, key, err)
		}
		if affected == 0 {
			return data.ErrNotFound
		}
		return nil
	}
	return r.ForceDelete(ctx, key, tenantID)
}

// Restore clears SoftDeleteColumn on a trashed child belonging to the bound parent.
func (r *RelatedRepository[Parent, Child]) Restore(ctx context.Context, key string, tenantID string) error {
	if r.cfg.SoftDeleteColumn == "" {
		return nil
	}
	q, err := r.baseQuery(tenantID, "only")
	if err != nil {
		return err
	}
	parsedKey, ok := parseModelKey(r.childKeyType, key)
	if !ok {
		return data.ErrNotFound
	}
	exists, err := q.WhereEq(r.cfg.KeyColumn, parsedKey).Exists(ctx)
	if err != nil {
		return fmt.Errorf("filago/data/laravelgo: verify related restore %s(%s): %w", r.cfg.Relation, key, err)
	}
	if !exists {
		return data.ErrNotFound
	}
	affected, err := r.directChildQuery(tenantID, "only").WhereEq(r.cfg.KeyColumn, parsedKey).Update(ctx, db.Values{
		r.cfg.SoftDeleteColumn: nil,
	})
	if err != nil {
		return fmt.Errorf("filago/data/laravelgo: restore related %s(%s): %w", r.cfg.Relation, key, err)
	}
	if affected == 0 {
		return data.ErrNotFound
	}
	return nil
}

// ForceDelete permanently removes a child belonging to the bound parent (detaching its
// join row first for many-to-many relations inside a transaction).
func (r *RelatedRepository[Parent, Child]) ForceDelete(ctx context.Context, key string, tenantID string) error {
	q, err := r.baseQuery(tenantID, "with")
	if err != nil {
		return err
	}
	parsedKey, ok := parseModelKey(r.childKeyType, key)
	if !ok {
		return data.ErrNotFound
	}
	exists, err := q.WhereEq(r.cfg.KeyColumn, parsedKey).Exists(ctx)
	if err != nil {
		return fmt.Errorf("filago/data/laravelgo: verify related force delete %s(%s): %w", r.cfg.Relation, key, err)
	}
	if !exists {
		return data.ErrNotFound
	}
	return db.Transaction(ctx, func(txCtx context.Context) error {
		if r.isPivotRelation() {
			if _, err := model.Detach(txCtx, r.parent, r.cfg.Relation, parsedKey); err != nil {
				return fmt.Errorf("filago/data/laravelgo: detach before force delete %s(%s): %w", r.cfg.Relation, key, err)
			}
		}
		affected, err := r.directChildQuery(tenantID, "with").WhereEq(r.cfg.KeyColumn, parsedKey).Delete(txCtx)
		if err != nil {
			return fmt.Errorf("filago/data/laravelgo: force delete related %s(%s): %w", r.cfg.Relation, key, err)
		}
		if affected == 0 {
			return data.ErrNotFound
		}
		return nil
	})
}

// Reorder updates column on listed child records belonging to the bound parent to 1-based positions.
func (r *RelatedRepository[Parent, Child]) Reorder(ctx context.Context, column string, orderedKeys []string, tenantID string) error {
	if !columnAllowed(r.cfg.AllowedColumns, column) {
		return fmt.Errorf("%w: reorder %q", data.ErrInvalidColumn, column)
	}
	if err := r.requireBoundParent(); err != nil {
		return err
	}
	return db.Transaction(ctx, func(txCtx context.Context) error {
		for idx, key := range orderedKeys {
			parsedKey, ok := parseModelKey(r.childKeyType, key)
			if !ok {
				continue
			}
			q, err := r.baseQuery(tenantID, "")
			if err != nil {
				return err
			}
			exists, err := q.WhereEq(r.cfg.KeyColumn, parsedKey).Exists(txCtx)
			if err != nil {
				return fmt.Errorf("filago/data/laravelgo: verify related reorder %s(%s): %w", r.cfg.Relation, key, err)
			}
			if !exists {
				continue
			}
			if _, err := r.directChildQuery(tenantID, "").WhereEq(r.cfg.KeyColumn, parsedKey).Update(txCtx, db.Values{
				column: idx + 1,
			}); err != nil {
				return fmt.Errorf("filago/data/laravelgo: reorder related %s(%s): %w", r.cfg.Relation, key, err)
			}
		}
		return nil
	})
}

// Attach inserts a join table row linking parent to childKey via model.Attach or model.AttachWith
// after verifying the child exists within parent's tenant scope.
// Implements data.PivotRepository[Parent, Child].
func (r *RelatedRepository[Parent, Child]) Attach(ctx context.Context, parent Parent, childKey string, pivot map[string]any) error {
	if err := r.requireRelation(); err != nil {
		return err
	}
	if !r.isPivotRelation() {
		return fmt.Errorf("filago/data/laravelgo: Attach requires a belongs_to_many, morph_to_many, or morphed_by_many relation, got %q", r.kind)
	}
	parsedKey, ok := parseModelKey(r.childKeyType, childKey)
	if !ok {
		return fmt.Errorf("%w: invalid child key %q", data.ErrNotFound, childKey)
	}
	tenantID := r.parentTenantID(parent)
	exists, err := r.directChildQuery(tenantID, "").WhereEq(r.cfg.KeyColumn, parsedKey).Exists(ctx)
	if err != nil {
		return fmt.Errorf("filago/data/laravelgo: verify attach %s(%s): %w", r.cfg.Relation, childKey, err)
	}
	if !exists {
		return data.ErrNotFound
	}
	if len(pivot) > 0 {
		vals := make(db.Values, len(pivot))
		maps.Copy(vals, pivot)
		if err := model.AttachWith(ctx, &parent, r.cfg.Relation, map[any]db.Values{
			parsedKey: vals,
		}); err != nil {
			return fmt.Errorf("filago/data/laravelgo: attach %s(%s): %w", r.cfg.Relation, childKey, err)
		}
		return nil
	}
	if err := model.Attach(ctx, &parent, r.cfg.Relation, parsedKey); err != nil {
		return fmt.Errorf("filago/data/laravelgo: attach %s(%s): %w", r.cfg.Relation, childKey, err)
	}
	return nil
}

// Detach deletes the join table row linking parent to childKey via model.Detach.
// Implements data.PivotRepository[Parent, Child].
func (r *RelatedRepository[Parent, Child]) Detach(ctx context.Context, parent Parent, childKey string) error {
	if err := r.requireRelation(); err != nil {
		return err
	}
	if !r.isPivotRelation() {
		return fmt.Errorf("filago/data/laravelgo: Detach requires a belongs_to_many, morph_to_many, or morphed_by_many relation, got %q", r.kind)
	}
	parsedKey, ok := parseModelKey(r.childKeyType, childKey)
	if !ok {
		return fmt.Errorf("%w: invalid child key %q", data.ErrNotFound, childKey)
	}
	if _, err := model.Detach(ctx, &parent, r.cfg.Relation, parsedKey); err != nil {
		return fmt.Errorf("filago/data/laravelgo: detach %s(%s): %w", r.cfg.Relation, childKey, err)
	}
	return nil
}

// Sync reconciles parent's join table rows to match childKeys exactly via model.Sync
// after verifying every child exists within parent's tenant scope.
// Implements data.PivotRepository[Parent, Child].
func (r *RelatedRepository[Parent, Child]) Sync(ctx context.Context, parent Parent, childKeys []string) error {
	if err := r.requireRelation(); err != nil {
		return err
	}
	if !r.isPivotRelation() {
		return fmt.Errorf("filago/data/laravelgo: Sync requires a belongs_to_many, morph_to_many, or morphed_by_many relation, got %q", r.kind)
	}
	tenantID := r.parentTenantID(parent)
	parsedKeys := make([]any, 0, len(childKeys))
	for _, key := range childKeys {
		parsedKey, ok := parseModelKey(r.childKeyType, key)
		if !ok {
			return fmt.Errorf("%w: invalid child key %q", data.ErrNotFound, key)
		}
		exists, err := r.directChildQuery(tenantID, "").WhereEq(r.cfg.KeyColumn, parsedKey).Exists(ctx)
		if err != nil {
			return fmt.Errorf("filago/data/laravelgo: verify sync %s(%s): %w", r.cfg.Relation, key, err)
		}
		if !exists {
			return fmt.Errorf("%w: child key %q", data.ErrNotFound, key)
		}
		parsedKeys = append(parsedKeys, parsedKey)
	}
	if _, err := model.Sync(ctx, &parent, r.cfg.Relation, parsedKeys); err != nil {
		return fmt.Errorf("filago/data/laravelgo: sync %s: %w", r.cfg.Relation, err)
	}
	return nil
}

// Associate links an existing Child record to parent (setting foreign key and morph type when applicable).
// Implements data.AssociateRepository[Parent, Child].
func (r *RelatedRepository[Parent, Child]) Associate(ctx context.Context, parent Parent, childKey string) error {
	if err := r.requireRelation(); err != nil {
		return err
	}
	if !r.isAssociateRelation() {
		return fmt.Errorf("filago/data/laravelgo: Associate requires a has_many or morph_many relation, got %q", r.kind)
	}
	parsedKey, ok := parseModelKey(r.childKeyType, childKey)
	if !ok {
		return data.ErrNotFound
	}
	tenantID := r.parentTenantID(parent)
	child, err := r.directChildQuery(tenantID, "").WhereEq(r.cfg.KeyColumn, parsedKey).First(ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return data.ErrNotFound
		}
		return fmt.Errorf("filago/data/laravelgo: associate find %s(%s): %w", r.cfg.Relation, childKey, err)
	}
	if r.cfg.InverseRelation != "" {
		if !r.inverseExists {
			return fmt.Errorf("%w: inverse relation %q", data.ErrInvalidColumn, r.cfg.InverseRelation)
		}
		model.Associate(&child, r.cfg.InverseRelation, &parent)
	} else {
		if err := model.Relate(&parent, r.cfg.Relation, &child); err != nil {
			return fmt.Errorf("filago/data/laravelgo: relate %s(%s): %w", r.cfg.Relation, childKey, err)
		}
	}
	if err := model.Save(ctx, &child); err != nil {
		return fmt.Errorf("filago/data/laravelgo: associate save %s(%s): %w", r.cfg.Relation, childKey, err)
	}
	return nil
}

// Dissociate clears the foreign key (and morph type for morph_many) on a Child record
// currently associated with parent.
// Implements data.AssociateRepository[Parent, Child].
func (r *RelatedRepository[Parent, Child]) Dissociate(ctx context.Context, parent Parent, childKey string) error {
	if err := r.requireRelation(); err != nil {
		return err
	}
	if !r.isAssociateRelation() {
		return fmt.Errorf("filago/data/laravelgo: Dissociate requires a has_many or morph_many relation, got %q", r.kind)
	}
	if r.foreignKey == "" {
		return fmt.Errorf("%w: foreign key for relation %q", data.ErrInvalidColumn, r.cfg.Relation)
	}
	parsedKey, ok := parseModelKey(r.childKeyType, childKey)
	if !ok {
		return data.ErrNotFound
	}
	tenantID := r.parentTenantID(parent)
	scoped, err := r.ForParent(parent).baseQuery(tenantID, "")
	if err != nil {
		return err
	}
	exists, err := scoped.WhereEq(r.cfg.KeyColumn, parsedKey).Exists(ctx)
	if err != nil {
		return fmt.Errorf("filago/data/laravelgo: verify dissociate %s(%s): %w", r.cfg.Relation, childKey, err)
	}
	if !exists {
		return data.ErrNotFound
	}
	clearVals := db.Values{r.foreignKey: nil}
	if r.kind == "morph_many" || r.kind == "morph_one" {
		if r.morphTypeColumn == "" {
			return fmt.Errorf("%w: morph type column for relation %q", data.ErrInvalidColumn, r.cfg.Relation)
		}
		clearVals[r.morphTypeColumn] = nil
	}
	affected, err := r.directChildQuery(tenantID, "").WhereEq(r.cfg.KeyColumn, parsedKey).Update(ctx, clearVals)
	if err != nil {
		return fmt.Errorf("filago/data/laravelgo: dissociate %s(%s): %w", r.cfg.Relation, childKey, err)
	}
	if affected == 0 {
		return data.ErrNotFound
	}
	return nil
}

func (r *RelatedRepository[Parent, Child]) requireRelation() error {
	if !r.relationExists {
		return fmt.Errorf("%w: relation %q on %v", data.ErrInvalidColumn, r.cfg.Relation, r.parentType)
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

func (r *RelatedRepository[Parent, Child]) isPivotRelation() bool {
	switch r.kind {
	case "belongs_to_many", "morph_to_many", "morphed_by_many":
		return true
	default:
		return false
	}
}

func (r *RelatedRepository[Parent, Child]) isAssociateRelation() bool {
	switch r.kind {
	case "has_many", "has_one", "morph_many", "morph_one":
		return true
	default:
		return false
	}
}

func (r *RelatedRepository[Parent, Child]) parentTenantID(parent Parent) string {
	if r.cfg.TenantColumn == "" {
		return ""
	}
	if val, ok := data.ReadPath(parent, r.cfg.TenantColumn); ok && val != nil {
		return fmt.Sprint(val)
	}
	return ""
}

func (r *RelatedRepository[Parent, Child]) baseQuery(tenantID string, trashed string) (*model.Builder[Child], error) {
	if err := r.requireBoundParent(); err != nil {
		return nil, err
	}
	q := model.Related[Child](r.parent, r.cfg.Relation)
	if r.cfg.BaseScope != nil {
		q = r.cfg.BaseScope(q)
	}
	if r.cfg.TenantColumn != "" && tenantID != "" {
		q = q.WhereEq(r.cfg.TenantColumn, tenantID)
	}
	if r.cfg.SoftDeleteColumn != "" {
		switch trashed {
		case "with":
			// Include active and trashed rows.
		case "only":
			q = q.WhereNotNull(r.cfg.SoftDeleteColumn)
		default:
			q = q.WhereNull(r.cfg.SoftDeleteColumn)
		}
	}
	return q, nil
}

func (r *RelatedRepository[Parent, Child]) directChildQuery(tenantID string, trashed string) *model.Builder[Child] {
	q := model.Query[Child]()
	if r.cfg.TenantColumn != "" && tenantID != "" {
		q = q.WhereEq(r.cfg.TenantColumn, tenantID)
	}
	if r.cfg.SoftDeleteColumn != "" {
		switch trashed {
		case "with":
			// Include active and trashed rows.
		case "only":
			q = q.WhereNotNull(r.cfg.SoftDeleteColumn)
		default:
			q = q.WhereNull(r.cfg.SoftDeleteColumn)
		}
	}
	return q
}

// UniqueCheck returns a validation callback compatible with schema.UniqueCheckFunc
// backed by go.laravel.com/model. It returns (true, nil) when value is unique
// (no conflicting row exists) and (false, nil) when a duplicate row exists.
func UniqueCheck[T any](column, keyColumn, tenantColumn string) func(ctx context.Context, tenantID, ignoreRecordKey string, value any) (bool, error) {
	if keyColumn == "" {
		keyColumn = "id"
	}
	modelType := reflect.TypeFor[T]()
	colType, colOK := fieldTypeForDBColumn(modelType, column)
	keyType, keyOK := fieldTypeForDBColumn(modelType, keyColumn)
	tenantOK := tenantColumn == "" || hasDBColumn(modelType, tenantColumn)

	return func(ctx context.Context, tenantID, ignoreRecordKey string, value any) (bool, error) {
		if !colOK {
			return false, fmt.Errorf("%w: unique check column %q", data.ErrInvalidColumn, column)
		}
		if !tenantOK {
			return false, fmt.Errorf("%w: unique check tenant column %q", data.ErrInvalidColumn, tenantColumn)
		}
		if ignoreRecordKey != "" && !keyOK {
			return false, fmt.Errorf("%w: unique check key column %q", data.ErrInvalidColumn, keyColumn)
		}

		queryVal := value
		if s, isStr := value.(string); isStr {
			parsed, ok := parseModelKey(colType, s)
			if !ok {
				return true, nil
			}
			queryVal = parsed
		}

		q := model.Query[T]().WhereEq(column, queryVal)
		if tenantColumn != "" && tenantID != "" {
			q = q.WhereEq(tenantColumn, tenantID)
		}
		if ignoreRecordKey != "" {
			if parsedKey, ok := parseModelKey(keyType, ignoreRecordKey); ok {
				q = q.WhereNe(keyColumn, parsedKey)
			}
		}

		exists, err := q.Exists(ctx)
		if err != nil {
			return false, fmt.Errorf("filago/data/laravelgo: unique check %s: %w", column, err)
		}
		return !exists, nil
	}
}

// ExistsCheck returns a validation callback compatible with schema.ExistsCheckFunc
// backed by go.laravel.com/model. It returns (true, nil) when at least one row
// matching value exists (scoped to tenantID when tenantColumn and tenantID are non-empty).
func ExistsCheck[T any](column, tenantColumn string) func(ctx context.Context, tenantID string, value any) (bool, error) {
	if column == "" {
		column = "id"
	}
	modelType := reflect.TypeFor[T]()
	colType, colOK := fieldTypeForDBColumn(modelType, column)
	tenantOK := tenantColumn == "" || hasDBColumn(modelType, tenantColumn)

	return func(ctx context.Context, tenantID string, value any) (bool, error) {
		if !colOK {
			return false, fmt.Errorf("%w: exists check column %q", data.ErrInvalidColumn, column)
		}
		if !tenantOK {
			return false, fmt.Errorf("%w: exists check tenant column %q", data.ErrInvalidColumn, tenantColumn)
		}

		queryVal := value
		if s, isStr := value.(string); isStr {
			parsed, ok := parseModelKey(colType, s)
			if !ok {
				return false, nil
			}
			queryVal = parsed
		}

		q := model.Query[T]().WhereEq(column, queryVal)
		if tenantColumn != "" && tenantID != "" {
			q = q.WhereEq(tenantColumn, tenantID)
		}

		exists, err := q.Exists(ctx)
		if err != nil {
			return false, fmt.Errorf("filago/data/laravelgo: exists check %s: %w", column, err)
		}
		return exists, nil
	}
}
