package filago

import (
	"cmp"
	"context"
	"errors"
	"net/url"
	"strings"

	"github.com/itbm-labs/filago/action"
	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/internal/convert"
	"github.com/itbm-labs/filago/internal/naming"
	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/table"
	"github.com/itbm-labs/filago/wire"
)

// defaultSingularKey is the key of the record of a singular resource that names none.
const defaultSingularKey = "singleton"

// boundResource is the type-erased immutable runtime adapter created by BindResource[T].
type boundResource[T any] struct {
	res        Resource[T]
	slug       string
	cluster    string
	parentSlug string
	parentFK   string
	singular   bool
	modalMode  bool
	replicable bool

	accessor      data.FieldAccessor[T]
	formBP        *schema.Blueprint
	infolistBP    *schema.Blueprint
	tableBP       *table.Blueprint
	actions       *action.Registry
	formActions   *action.Registry // Actions of form fields, for the pages that have no root action
	relations     map[string]RegisteredRelationManager
	relationOrder []RegisteredRelationManager
}

// BindResource compiles a generic Resource[T] into an immutable, race-free RegisteredResource.
func BindResource[T any](res Resource[T]) RegisteredResource {
	b := &boundResource[T]{
		res:         res,
		slug:        strings.Trim(res.Slug(), "/"),
		accessor:    data.CompileAccessor[T](),
		actions:     action.NewRegistry(),
		formActions: action.NewRegistry(),
		relations:   make(map[string]RegisteredRelationManager),
	}
	if r, ok := res.(ClusteredResource); ok {
		b.cluster = strings.Trim(r.ClusterSlug(), "/")
	}
	if r, ok := res.(NestedResource); ok {
		b.parentSlug = strings.Trim(r.ParentResourceSlug(), "/")
	}
	if r, ok := res.(ParentScopedResource); ok {
		b.parentFK = strings.TrimSpace(r.ParentForeignKey())
	}
	if r, ok := res.(SingularResource); ok {
		b.singular = r.Singular()
	}
	if r, ok := res.(ModalResource); ok {
		b.modalMode = r.SimpleModalMode()
	}
	if r, ok := res.(ReplicableResource); ok {
		b.replicable = r.Replicable()
	}

	if b.formBP = res.Form(schema.NewBuilder[T]()); b.formBP == nil {
		// Without a form there is no value that a user may change.
		b.formBP = schema.NewBlueprint()
	}
	b.infolistBP = res.Infolist(schema.NewBuilder[T]())
	tableBuilder := table.NewBuilder[T](b.slug + "_index")
	if tabs := res.Tabs(); len(tabs) > 0 {
		tableBuilder.Tabs(tabs...)
	}
	b.tableBP = res.Table(tableBuilder)

	for _, rm := range res.RelationManagers() {
		if rm != nil {
			b.relations[rm.Key()] = rm
			b.relationOrder = append(b.relationOrder, rm)
		}
	}

	if r, ok := res.(FormSubActionsResource); ok {
		for key, sub := range r.FormSubActions() {
			b.formActions.AddAs(key, sub)
		}
	}
	b.registerActions()
	return b
}

func (b *boundResource[T]) Slug() string       { return b.slug }
func (b *boundResource[T]) Cluster() string    { return b.cluster }
func (b *boundResource[T]) ParentSlug() string { return b.parentSlug }
func (b *boundResource[T]) IsSingular() bool   { return b.singular }

func (b *boundResource[T]) SingularKey(ctx context.Context) string {
	if r, ok := b.res.(SingularResource); ok {
		return cmp.Or(r.SingularRecordKey(ctx), defaultSingularKey)
	}
	return defaultSingularKey
}

func (b *boundResource[T]) RelationManagerByKey(key string) (RegisteredRelationManager, bool) {
	rm, ok := b.relations[key]
	return rm, ok
}

// viewSchema returns the blueprint that shows a record: the infolist, or else the form.
func (b *boundResource[T]) viewSchema() *schema.Blueprint {
	if b.infolistBP != nil {
		return b.infolistBP
	}
	return b.formBP
}

// policy returns the policy of the resource. Strict authorization denies each operation
// that no policy defines.
func (b *boundResource[T]) policy(ctx context.Context) ResourcePolicy[T] {
	panel, _ := CurrentPanel(ctx)
	strict := panel != nil && panel.StrictAuthorizationEnabled()
	policy := b.res.Policy()
	switch {
	case policy == nil && strict:
		return DenyAllPolicy[T]{}
	case policy == nil:
		return AllowAllPolicy[T]{}
	case strict:
		if p, ok := policy.(strictPolicy[T]); ok {
			return p.strictCopy()
		}
	}
	return policy
}

func (b *boundResource[T]) CanAccess(ctx context.Context, user PanelUser, ability Ability, recordKey string) bool {
	if user == nil {
		return false
	}
	policy := b.policy(ctx)
	switch ability {
	case AbilityViewAny:
		return policy.ViewAny(ctx, user)
	case AbilityCreate:
		return policy.Create(ctx, user)
	case AbilityReorder:
		return policy.Reorder(ctx, user)
	}

	record, trashed, err := b.findIncludingTrashed(ctx, recordKey)
	if err != nil {
		return false
	}
	switch ability {
	case AbilityRestore:
		return policy.Restore(ctx, user, record)
	case AbilityForceDelete:
		return policy.ForceDelete(ctx, user, record)
	}
	if trashed {
		return false
	}
	switch ability {
	case AbilityView:
		return policy.View(ctx, user, record)
	case AbilityUpdate:
		return policy.Update(ctx, user, record)
	case AbilityDelete:
		return policy.Delete(ctx, user, record)
	}
	return false
}

// tenantID returns the tenant that limits the records, or an empty string when the records
// of the resource belong to no tenant.
func (b *boundResource[T]) tenantID(ctx context.Context) string {
	if !b.res.IsScopedToTenant() {
		return ""
	}
	return CurrentTenantID(ctx)
}

// repository returns the repository of the resource. For a nested resource, it holds only the
// records of the active parent record.
func (b *boundResource[T]) repository(ctx context.Context) data.Repository[T] {
	base := b.res.Repository()
	parentKey := parentKeyOf(ctx, b.parentSlug)
	if b.parentSlug == "" || b.parentFK == "" || parentKey == "" {
		return base
	}
	return &parentScopedRepo[T]{
		inner:      base,
		foreignKey: b.parentFK,
		parentKey:  parentKey,
		tenantID:   b.tenantID(ctx),
	}
}

func (b *boundResource[T]) find(ctx context.Context, key string) (T, error) {
	return b.repository(ctx).Find(ctx, key, b.tenantID(ctx))
}

func (b *boundResource[T]) findIncludingTrashed(ctx context.Context, key string) (record T, trashed bool, err error) {
	if key == "" {
		return record, false, data.ErrNotFound
	}
	return data.FindIncludingTrashed(ctx, b.repository(ctx), key, b.tenantID(ctx))
}

func (b *boundResource[T]) LoadRecord(ctx context.Context, recordKey string) (any, error) {
	record, _, err := b.findIncludingTrashed(ctx, recordKey)
	if err != nil {
		return nil, err
	}
	return record, nil
}

func (b *boundResource[T]) RecordTitle(ctx context.Context, recordKey string) string {
	_, hasTitle := b.res.(RecordTitleResource[T])
	_, hasSearchTitle := b.res.(GlobalSearchableResource[T])
	if !hasTitle && !hasSearchTitle {
		return ""
	}
	record, _, err := b.findIncludingTrashed(ctx, recordKey)
	if err != nil {
		return ""
	}
	return b.titleOf(record)
}

// titleOf returns the title that the resource gives to record, or an empty string.
func (b *boundResource[T]) titleOf(record T) string {
	if r, ok := b.res.(RecordTitleResource[T]); ok {
		if title := r.RecordTitle(record); title != "" {
			return title
		}
	}
	if r, ok := b.res.(GlobalSearchableResource[T]); ok {
		return r.GlobalSearchTitle(record)
	}
	return ""
}

func (b *boundResource[T]) RecordSubNavigation(ctx context.Context, recordKey, recordURL string) ([]wire.NavItem, bool) {
	r, ok := b.res.(RecordSubNavigationResource[T])
	if !ok {
		return nil, false
	}
	record, _, err := b.findIncludingTrashed(ctx, recordKey)
	if err != nil {
		return nil, false
	}
	return r.RecordSubNavigation(ctx, record, recordURL), true
}

func (b *boundResource[T]) LoadRelationshipOptions(ctx context.Context, user PanelUser, query schema.RelationshipOptionsQuery) ([]wire.SelectOption, error) {
	policy := b.policy(ctx)
	if !policy.ViewAny(ctx, user) {
		return []wire.SelectOption{}, nil
	}
	titleAttr := cmp.Or(query.TitleAttribute, "name")
	records, err := b.relatedRecords(ctx, query, titleAttr)
	if err != nil {
		return nil, err
	}

	repo := b.repository(ctx)
	options := make([]wire.SelectOption, 0, len(records))
	for _, record := range records {
		if !policy.View(ctx, user, record) {
			continue
		}
		key := repo.KeyOf(record)
		label := key
		if value, ok := data.ReadPath(record, titleAttr); ok && value != nil {
			label = cmp.Or(convert.Display(value), key)
		}
		options = append(options, wire.SelectOption{Value: key, Label: label})
	}
	return options, nil
}

// relatedRecords returns the records for query: the ones that it names, or a page of matches.
func (b *boundResource[T]) relatedRecords(ctx context.Context, query schema.RelationshipOptionsQuery, titleAttr string) ([]T, error) {
	if query.Keys == nil {
		spec := data.QuerySpec{TenantID: b.tenantID(ctx), Search: query.Search, Page: 1, PerPage: query.Limit}
		if spec.PerPage <= 0 {
			spec.PerPage = 50
		}
		if query.Search != "" {
			spec.SearchColumns = []string{titleAttr}
		}
		page, err := b.repository(ctx).Paginate(ctx, spec, nil)
		return page.Items, err
	}

	records := make([]T, 0, len(query.Keys))
	for _, key := range query.Keys {
		record, err := b.find(ctx, key)
		if errors.Is(err, data.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		records = append(records, record)
	}
	return records, nil
}

func (b *boundResource[T]) GlobalSearch(ctx context.Context, query string, limit int) ([]wire.SearchResult, error) {
	user, ok := CurrentUser(ctx)
	// The page of a nested record exists only below a parent record, so there is no URL for it.
	if !ok || b.parentSlug != "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 5
	}
	columns := b.tableBP.SearchableColumns()
	if r, ok := b.res.(GloballySearchableAttributesResource); ok {
		if attributes := r.GloballySearchableAttributes(); len(attributes) > 0 {
			columns = attributes
		}
	}
	page, err := b.repository(ctx).Paginate(ctx, data.QuerySpec{
		TenantID:      b.tenantID(ctx),
		Search:        query,
		SearchColumns: columns,
		Page:          1,
		PerPage:       limit,
	}, nil)
	if err != nil {
		return nil, err
	}

	policy := b.policy(ctx)
	results := make([]wire.SearchResult, 0, len(page.Items))
	for _, record := range page.Items {
		if policy.View(ctx, user, record) {
			results = append(results, b.searchResult(ctx, record, columns))
		}
	}
	return results, nil
}

func (b *boundResource[T]) searchResult(ctx context.Context, record T, columns []string) wire.SearchResult {
	key := b.repository(ctx).KeyOf(record)
	title := ""
	if r, ok := b.res.(GlobalSearchableResource[T]); ok {
		title = r.GlobalSearchTitle(record)
	}
	title = cmp.Or(title, b.titleOf(record))
	if title == "" && len(columns) > 0 {
		if value, ok := data.ReadPath(record, columns[0]); ok && value != nil {
			title = convert.Display(value)
		}
	}
	panel, _ := CurrentPanel(ctx)
	result := wire.SearchResult{
		Resource:      b.slug,
		ResourceLabel: panel.text(b.pluralLabel()),
		Title:         cmp.Or(title, key),
		URL:           b.recordURL(ctx, key),
	}
	if r, ok := b.res.(GlobalSearchableResource[T]); ok {
		result.Details = r.GlobalSearchDetails(record)
	}
	if r, ok := b.res.(GlobalSearchURLResource[T]); ok {
		result.URL = cmp.Or(strings.TrimSpace(r.GlobalSearchURL(record, b.baseURL(ctx))), result.URL)
	}
	if r, ok := b.res.(GlobalSearchActionsResource[T]); ok {
		result.Actions = r.GlobalSearchActions(ctx, record)
	}
	return result
}

// baseURL returns the URL of the index page, or of the only page of a singular resource.
func (b *boundResource[T]) baseURL(ctx context.Context) string {
	panel, ok := CurrentPanel(ctx)
	if !ok {
		return "/" + b.slug
	}
	return panel.resourceBaseURL(ctx, b)
}

func (b *boundResource[T]) recordURL(ctx context.Context, key string) string {
	if b.singular {
		return b.baseURL(ctx)
	}
	return b.baseURL(ctx) + "/" + url.PathEscape(key)
}

// navLabel returns the name of the resource in menus.
func (b *boundResource[T]) navLabel(p *Panel) string {
	if r, ok := b.res.(interface{ NavLabel() string }); ok && r.NavLabel() != "" {
		return p.text(r.NavLabel())
	}
	return p.text(b.pluralLabel())
}

// pluralLabel returns the English name of the records.
func (b *boundResource[T]) pluralLabel() string {
	if r, ok := b.res.(LabelledResource); ok && r.PluralLabel() != "" {
		return r.PluralLabel()
	}
	if r, ok := b.res.(interface{ NavLabel() string }); ok && r.NavLabel() != "" {
		return r.NavLabel()
	}
	return humanizeSlug(b.slug)
}

// singularLabel returns the English name of one record.
func (b *boundResource[T]) singularLabel() string {
	if r, ok := b.res.(LabelledResource); ok && r.SingularLabel() != "" {
		return r.SingularLabel()
	}
	return naming.Singular(b.pluralLabel())
}

// recordLabel returns message key with the name of one record, for example "Edit Order".
func (b *boundResource[T]) recordLabel(ctx context.Context, key string) string {
	panel, _ := CurrentPanel(ctx)
	return panel.recordMessage(key, b.singularLabel())
}

func (b *boundResource[T]) Navigation(ctx context.Context, basePath string) wire.NavItem {
	panel, _ := CurrentPanel(ctx)
	item := wire.NavItem{
		Label: b.navLabel(panel),
		URL:   basePath + "/" + b.slug,
		Icon:  "heroicon-o-rectangle-stack",
	}
	if b.cluster != "" {
		item.URL = basePath + "/" + b.cluster + "/" + b.slug
	}
	if r, ok := b.res.(interface{ NavIcon() string }); ok {
		item.Icon = cmp.Or(r.NavIcon(), item.Icon)
	}
	if r, ok := b.res.(interface{ NavGroup() string }); ok {
		item.Group = panel.text(r.NavGroup())
	}
	if r, ok := b.res.(interface{ NavSort() int }); ok {
		item.Sort = r.NavSort()
	}
	if r, ok := b.res.(interface {
		NavBadge(context.Context) *wire.NavBadge
	}); ok {
		item.Badge = r.NavBadge(ctx)
	}
	return item
}
