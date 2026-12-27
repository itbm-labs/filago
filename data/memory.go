package data

import (
	"cmp"
	"context"
	"encoding/base64"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/itbm-labs/filago/internal/convert"
)

// MemoryConfig configures optional hooks on MemoryRepository[T].
type MemoryConfig[T any] struct {
	KeyOf          func(T) string
	SetKey         func(*T, string)
	TenantOf       func(T) string
	TenantColumn   string // Column that new records get their tenant in (default "tenant_id")
	SoftDelete     bool
	AllowedColumns map[string]struct{}
	SearchColumns  []string
	TabPredicates  map[string]func(T) bool
}

type memoryEntry[T any] struct {
	record    T
	deletedAt *time.Time
}

// MemoryRepository is a thread-safe in-memory Repository[T] supporting
// tenant scoping, soft deletes, nested QueryBuilder AND/OR filters, search,
// offset/cursor pagination, summaries, and drag-and-drop reordering.
type MemoryRepository[T any] struct {
	mu      sync.RWMutex
	cfg     MemoryConfig[T]
	entries map[string]*memoryEntry[T]
	order   []string
	nextSeq int64

	structColumns map[string]struct{}
}

// NewMemoryRepository constructs a thread-safe MemoryRepository seeded with initial records.
func NewMemoryRepository[T any](cfg MemoryConfig[T], initial ...T) *MemoryRepository[T] {
	if cfg.KeyOf == nil {
		cfg.KeyOf = defaultKeyOf[T]
	}
	columns := StructColumns[T]()
	if cfg.AllowedColumns == nil {
		cfg.AllowedColumns = columns
	}

	r := &MemoryRepository[T]{
		cfg:     cfg,
		entries: make(map[string]*memoryEntry[T], len(initial)),
		order:   make([]string, 0, len(initial)),

		structColumns: columns,
	}
	for _, rec := range initial {
		r.insertLocked(&rec)
	}
	return r
}

// insertLocked stores record. It first assigns the next free sequence number as the key
// when the record has no key.
func (r *MemoryRepository[T]) insertLocked(record *T) {
	key := r.cfg.KeyOf(*record)
	if key == "" {
		for taken := true; taken; _, taken = r.entries[key] {
			r.nextSeq++
			key = strconv.FormatInt(r.nextSeq, 10)
		}
		if r.cfg.SetKey != nil {
			r.cfg.SetKey(record, key)
		} else {
			_ = WritePath(record, "id", key)
		}
	}
	if _, exists := r.entries[key]; !exists {
		r.order = append(r.order, key)
	}
	r.entries[key] = &memoryEntry[T]{record: *record}
}

// inTenant reports whether record belongs to tenantID. An empty tenantID, or a
// repository without TenantOf, applies no tenant scope.
func (r *MemoryRepository[T]) inTenant(record T, tenantID string) bool {
	return tenantID == "" || r.cfg.TenantOf == nil || r.cfg.TenantOf(record) == tenantID
}

// entryLocked returns the entry for key when it belongs to tenantID.
func (r *MemoryRepository[T]) entryLocked(key, tenantID string) (*memoryEntry[T], bool) {
	entry, ok := r.entries[key]
	return entry, ok && r.inTenant(entry.record, tenantID)
}

// TenantColumn returns the column that holds the tenant of a record, or an empty string
// when the records do not belong to a tenant. It implements TenantColumnProvider.
func (r *MemoryRepository[T]) TenantColumn() string {
	if r.cfg.TenantColumn != "" {
		return r.cfg.TenantColumn
	}
	if _, exists := r.structColumns[defaultTenantColumn]; exists || r.cfg.TenantOf != nil {
		return defaultTenantColumn
	}
	return ""
}

// SoftDeletes reports whether deleted records stay in the trash. It implements TrashedFinder.
func (r *MemoryRepository[T]) SoftDeletes() bool { return r.cfg.SoftDelete }

func defaultKeyOf[T any](record T) string {
	if val, ok := ReadPath(record, "id"); ok && val != nil {
		s := convert.Display(val)
		if s != "" && s != "0" {
			return s
		}
	}
	return ""
}

// KeyOf returns the string primary key of record.
func (r *MemoryRepository[T]) KeyOf(record T) string {
	return r.cfg.KeyOf(record)
}

// Find locates a non-deleted record by key, enforcing tenantID when configured.
func (r *MemoryRepository[T]) Find(_ context.Context, key string, tenantID string) (T, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var zero T
	entry, ok := r.entryLocked(key, tenantID)
	if !ok || entry.deletedAt != nil {
		return zero, ErrNotFound
	}
	return entry.record, nil
}

// FindTrashed locates a record by key regardless of soft-delete state, enforcing tenantID when configured.
func (r *MemoryRepository[T]) FindTrashed(_ context.Context, key string, tenantID string) (T, bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var zero T
	entry, ok := r.entryLocked(key, tenantID)
	if !ok {
		return zero, false, ErrNotFound
	}
	return entry.record, entry.deletedAt != nil, nil
}

// IsTrashed reports whether record is currently soft-deleted in this repository.
func (r *MemoryRepository[T]) IsTrashed(record T) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if key := r.cfg.KeyOf(record); key != "" {
		if entry, ok := r.entries[key]; ok {
			return entry.deletedAt != nil
		}
	}
	val, exists := ReadPath(record, "deleted_at")
	if !exists || isNilValue(val) {
		return false
	}
	if t, ok := val.(time.Time); ok {
		return !t.IsZero()
	}
	return true
}

// Create stores a new record, generating a sequential key if KeyOf returns empty.
func (r *MemoryRepository[T]) Create(_ context.Context, record *T) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.entries[r.cfg.KeyOf(*record)]; exists {
		return ErrDuplicateKey
	}
	r.insertLocked(record)
	return nil
}

// Update replaces an existing record matched by KeyOf.
func (r *MemoryRepository[T]) Update(_ context.Context, record *T) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	key := r.cfg.KeyOf(*record)
	entry, ok := r.entries[key]
	if !ok {
		return ErrNotFound
	}
	entry.record = *record
	return nil
}

// Delete soft-deletes (when SoftDelete is enabled) or removes the record.
func (r *MemoryRepository[T]) Delete(_ context.Context, key string, tenantID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	entry, ok := r.entryLocked(key, tenantID)
	if !ok {
		return ErrNotFound
	}
	if r.cfg.SoftDelete {
		now := time.Now().UTC()
		entry.deletedAt = &now
		_ = WritePath(&entry.record, "deleted_at", &now)
		return nil
	}
	delete(r.entries, key)
	r.removeOrderKeyLocked(key)
	return nil
}

// Restore reverses a soft delete on a trashed record.
func (r *MemoryRepository[T]) Restore(_ context.Context, key string, tenantID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	entry, ok := r.entryLocked(key, tenantID)
	if !ok {
		return ErrNotFound
	}
	entry.deletedAt = nil
	_ = WritePath(&entry.record, "deleted_at", nil)
	return nil
}

// ForceDelete permanently removes a record regardless of soft-delete state.
func (r *MemoryRepository[T]) ForceDelete(_ context.Context, key string, tenantID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := r.entryLocked(key, tenantID); !ok {
		return ErrNotFound
	}
	delete(r.entries, key)
	r.removeOrderKeyLocked(key)
	return nil
}

func (r *MemoryRepository[T]) removeOrderKeyLocked(key string) {
	r.order = slices.DeleteFunc(r.order, func(k string) bool { return k == key })
}

// Reorder updates column on every listed record key to its 1-based position.
func (r *MemoryRepository[T]) Reorder(_ context.Context, column string, orderedKeys []string, tenantID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if !r.columnAllowed(column) {
		return fmt.Errorf("%w: %s", ErrInvalidColumn, column)
	}
	rows := make([]RowPosition, 0, len(r.order))
	for _, key := range r.order {
		if entry, ok := r.entries[key]; ok && r.inTenant(entry.record, tenantID) {
			rows = append(rows, RowPositionOf(key, entry.record, column))
		}
	}
	slices.SortFunc(rows, func(a, b RowPosition) int {
		return cmp.Or(cmp.Compare(a.Position, b.Position), cmp.Compare(a.Key, b.Key))
	})
	for _, row := range MoveRows(rows, orderedKeys) {
		if err := WritePath(&r.entries[row.Key].record, column, row.Position); err != nil {
			return err
		}
	}
	return nil
}

// Paginate applies tenant scoping, soft deletes, tabs, filters, search, sorting,
// summaries, and offset/cursor pagination safely against allow-listed columns.
func (r *MemoryRepository[T]) Paginate(_ context.Context, spec QuerySpec, aggregates []AggregateRequest) (PageResult[T], error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if err := r.validateSpec(spec, aggregates); err != nil {
		return PageResult[T]{}, err
	}

	matched := make([]T, 0, len(r.order))
	for _, key := range r.order {
		entry, ok := r.entries[key]
		if !ok {
			continue
		}
		if !matchesTrashed(entry, spec.Trashed) {
			continue
		}
		if !r.inTenant(entry.record, spec.TenantID) {
			continue
		}
		if spec.TabKey != "" && r.cfg.TabPredicates != nil {
			if pred, ok := r.cfg.TabPredicates[spec.TabKey]; ok && !pred(entry.record) {
				continue
			}
		}
		if !matchesSearch(entry.record, spec.Search, r.effectiveSearchColumns(spec)) {
			continue
		}
		if !matchesFilters(entry.record, spec.Filters) {
			continue
		}
		matched = append(matched, entry.record)
	}

	if len(spec.Sorts) > 0 {
		slices.SortStableFunc(matched, func(a, b T) int {
			for _, s := range spec.Sorts {
				va, _ := ReadPath(a, s.Column)
				vb, _ := ReadPath(b, s.Column)
				if strings.EqualFold(s.Direction, "desc") {
					va, vb = vb, va
				}
				if order := compareValues(va, vb); order != 0 {
					return order
				}
			}
			return cmp.Compare(r.cfg.KeyOf(a), r.cfg.KeyOf(b))
		})
	}

	summaries := memorySummaries(matched, aggregates)
	total := int64(len(matched))

	perPage := spec.PerPage
	if perPage <= 0 {
		perPage = 25
	}
	page := max(spec.Page, 1)

	// Compare in pages before multiplying, so that a huge page number cannot overflow.
	start := len(matched)
	if page-1 <= len(matched)/perPage {
		start = (page - 1) * perPage
	}
	if spec.Cursor != "" {
		if decoded, err := decodeOffsetCursor(spec.Cursor); err == nil && decoded >= 0 {
			start = decoded
		}
	}
	start = min(start, len(matched))
	end := start + min(perPage, len(matched)-start)

	items := make([]T, end-start)
	copy(items, matched[start:end])

	var nextCursor string
	if end < len(matched) {
		nextCursor = encodeOffsetCursor(end)
	}

	return PageResult[T]{
		Items:      items,
		Total:      total,
		Page:       page,
		PerPage:    perPage,
		NextCursor: nextCursor,
		Summaries:  summaries,
	}, nil
}

func (r *MemoryRepository[T]) columnAllowed(col string) bool {
	if len(r.cfg.AllowedColumns) == 0 {
		return true
	}
	_, ok := r.cfg.AllowedColumns[col]
	return ok
}

func (r *MemoryRepository[T]) validateSpec(spec QuerySpec, aggregates []AggregateRequest) error {
	for _, s := range spec.Sorts {
		if !r.columnAllowed(s.Column) {
			return fmt.Errorf("%w: sort %q", ErrInvalidColumn, s.Column)
		}
	}
	if err := r.validateFilters(spec.Filters); err != nil {
		return err
	}
	for _, a := range aggregates {
		if a.Column != "" && !r.columnAllowed(a.Column) {
			return fmt.Errorf("%w: aggregate %q", ErrInvalidColumn, a.Column)
		}
	}
	return nil
}

func (r *MemoryRepository[T]) validateFilters(clauses []FilterClause) error {
	for _, c := range clauses {
		if c.Key != "" && !r.columnAllowed(c.Key) {
			return fmt.Errorf("%w: filter %q", ErrInvalidColumn, c.Key)
		}
		if err := c.Validate(); err != nil {
			return err
		}
		if err := r.validateFilters(c.Children); err != nil {
			return err
		}
	}
	return nil
}

func (r *MemoryRepository[T]) effectiveSearchColumns(spec QuerySpec) []string {
	if len(spec.SearchColumns) > 0 {
		return spec.SearchColumns
	}
	if len(r.cfg.SearchColumns) > 0 {
		return r.cfg.SearchColumns
	}
	return slices.Collect(maps.Keys(r.cfg.AllowedColumns))
}

func matchesTrashed[T any](entry *memoryEntry[T], trashed string) bool {
	switch trashed {
	case "with":
		return true
	case "only":
		return entry.deletedAt != nil
	default:
		return entry.deletedAt == nil
	}
}

func matchesSearch(record any, query string, columns []string) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return true
	}
	for _, col := range columns {
		val, ok := ReadPath(record, col)
		if !ok || val == nil {
			continue
		}
		if strings.Contains(strings.ToLower(convert.Display(val)), q) {
			return true
		}
	}
	return false
}

func matchesFilters(record any, clauses []FilterClause) bool {
	return !slices.ContainsFunc(clauses, func(c FilterClause) bool { return !matchClause(record, c) })
}

func matchClause(record any, c FilterClause) bool {
	if len(c.Children) > 0 {
		if strings.EqualFold(c.Combiner, "or") {
			return slices.ContainsFunc(c.Children, func(child FilterClause) bool { return matchClause(record, child) })
		}
		return matchesFilters(record, c.Children)
	}

	value, _ := ReadPath(record, c.Key)
	isNull := isNilValue(value)
	switch c.Operator {
	case "null":
		return isNull
	case "not_null":
		return !isNull
	case "", "eq":
		if isNilValue(c.Value) {
			return isNull
		}
	}
	if isNull {
		return false
	}

	order := compareValues(value, c.Value)
	text, search := strings.ToLower(convert.Display(value)), strings.ToLower(convert.Display(c.Value))
	switch c.Operator {
	case "", "eq":
		return order == 0
	case "neq":
		return order != 0
	case "gt":
		return order > 0
	case "gte":
		return order >= 0
	case "lt":
		return order < 0
	case "lte":
		return order <= 0
	case "contains":
		return strings.Contains(text, search)
	case "not_contains":
		return !strings.Contains(text, search)
	case "starts_with":
		return strings.HasPrefix(text, search)
	case "ends_with":
		return strings.HasSuffix(text, search)
	case "in":
		return valueInList(value, c.Value)
	case "not_in":
		return !valueInList(value, c.Value)
	case "between":
		low, high, ok := c.Bounds()
		return ok && compareValues(value, low) >= 0 && compareValues(value, high) <= 0
	case "date_eq":
		return compareDays(value, c.Value, func(order int) bool { return order == 0 })
	case "date_gt":
		return compareDays(value, c.Value, func(order int) bool { return order > 0 })
	case "date_lt":
		return compareDays(value, c.Value, func(order int) bool { return order < 0 })
	case "is_true", "is_false":
		isTrue, err := strconv.ParseBool(text)
		return err == nil && isTrue == (c.Operator == "is_true")
	default:
		return false
	}
}

func compareDays(a, b any, valid func(order int) bool) bool {
	timeA, okA := convert.Time(a)
	timeB, okB := convert.Time(b)
	return okA && okB && valid(strings.Compare(timeA.Format(time.DateOnly), timeB.Format(time.DateOnly)))
}

func isNilValue(v any) bool {
	if v == nil {
		return true
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Map, reflect.Interface:
		return rv.IsNil()
	}
	return false
}

func valueInList(value, list any) bool {
	rv := reflect.ValueOf(list)
	if rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array {
		return compareValues(value, list) == 0
	}
	for i := range rv.Len() {
		if compareValues(value, rv.Index(i).Interface()) == 0 {
			return true
		}
	}
	return false
}

func isTimeValue(v any) bool {
	switch v.(type) {
	case time.Time, *time.Time:
		return true
	}
	return false
}

func compareValues(a, b any) int {
	if isNilValue(a) && isNilValue(b) {
		return 0
	}
	if isNilValue(a) {
		return -1
	}
	if isNilValue(b) {
		return 1
	}

	if isTimeValue(a) || isTimeValue(b) {
		ta, okA := convert.Time(a)
		tb, okB := convert.Time(b)
		if okA && okB {
			return ta.Compare(tb)
		}
	}

	fa, okA := convert.Float(a)
	fb, okB := convert.Float(b)
	if okA && okB {
		return cmp.Compare(fa, fb)
	}

	return strings.Compare(convert.Display(a), convert.Display(b))
}

func memorySummaries[T any](items []T, aggregates []AggregateRequest) map[string]map[string]any {
	if len(aggregates) == 0 {
		return nil
	}
	out := make(map[string]map[string]any)
	for _, request := range aggregates {
		var value any = int64(len(items))
		if request.Func != "count" {
			value = memoryAggregate(items, request)
		}
		if value == nil {
			continue
		}
		if out[request.Column] == nil {
			out[request.Column] = make(map[string]any)
		}
		out[request.Column][request.Func] = value
	}
	return out
}

func memoryAggregate[T any](items []T, request AggregateRequest) any {
	var values []any
	var sum float64
	for _, item := range items {
		if value, _ := ReadPath(item, request.Column); !isNilValue(value) {
			values = append(values, value)
			n, _ := convert.Float(value)
			sum += n
		}
	}
	switch {
	case request.Func == "sum":
		return sum
	case len(values) == 0:
		return nil
	case request.Func == "avg":
		return sum / float64(len(values))
	case request.Func == "min":
		return slices.MinFunc(values, compareValues)
	case request.Func == "max":
		return slices.MaxFunc(values, compareValues)
	default:
		return nil
	}
}

func encodeOffsetCursor(offset int) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.Itoa(offset)))
}

func decodeOffsetCursor(cursor string) (int, error) {
	b, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(string(b))
}
