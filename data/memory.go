package data

import (
	"context"
	"encoding/base64"
	"fmt"
	"math"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// MemoryConfig configures optional hooks on MemoryRepository[T].
type MemoryConfig[T any] struct {
	KeyOf          func(T) string
	SetKey         func(*T, string)
	TenantOf       func(T) string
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
}

// NewMemoryRepository constructs a thread-safe MemoryRepository seeded with initial records.
func NewMemoryRepository[T any](cfg MemoryConfig[T], initial ...T) *MemoryRepository[T] {
	if cfg.KeyOf == nil {
		cfg.KeyOf = defaultKeyOf[T]
	}
	if cfg.AllowedColumns == nil {
		cfg.AllowedColumns = StructColumns[T]()
	}

	r := &MemoryRepository[T]{
		cfg:     cfg,
		entries: make(map[string]*memoryEntry[T], len(initial)),
		order:   make([]string, 0, len(initial)),
	}
	for _, rec := range initial {
		key := r.cfg.KeyOf(rec)
		if key == "" {
			r.nextSeq++
			key = strconv.FormatInt(r.nextSeq, 10)
			if r.cfg.SetKey != nil {
				r.cfg.SetKey(&rec, key)
			}
		}
		if _, exists := r.entries[key]; !exists {
			r.order = append(r.order, key)
		}
		r.entries[key] = &memoryEntry[T]{record: rec}
	}
	return r
}

func defaultKeyOf[T any](record T) string {
	if val, ok := ReadPath(record, "id"); ok && val != nil {
		s := fmt.Sprint(val)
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
	entry, ok := r.entries[key]
	if !ok || entry.deletedAt != nil {
		return zero, ErrNotFound
	}
	if tenantID != "" && r.cfg.TenantOf != nil && r.cfg.TenantOf(entry.record) != tenantID {
		return zero, ErrNotFound
	}
	return entry.record, nil
}

// FindTrashed locates a record by key regardless of soft-delete state, enforcing tenantID when configured.
func (r *MemoryRepository[T]) FindTrashed(_ context.Context, key string, tenantID string) (T, bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var zero T
	entry, ok := r.entries[key]
	if !ok {
		return zero, false, ErrNotFound
	}
	if tenantID != "" && r.cfg.TenantOf != nil && r.cfg.TenantOf(entry.record) != tenantID {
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

	key := r.cfg.KeyOf(*record)
	if key == "" {
		r.nextSeq++
		key = strconv.FormatInt(r.nextSeq, 10)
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

	entry, ok := r.entries[key]
	if !ok {
		return ErrNotFound
	}
	if tenantID != "" && r.cfg.TenantOf != nil && r.cfg.TenantOf(entry.record) != tenantID {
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

	entry, ok := r.entries[key]
	if !ok {
		return ErrNotFound
	}
	if tenantID != "" && r.cfg.TenantOf != nil && r.cfg.TenantOf(entry.record) != tenantID {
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

	entry, ok := r.entries[key]
	if !ok {
		return ErrNotFound
	}
	if tenantID != "" && r.cfg.TenantOf != nil && r.cfg.TenantOf(entry.record) != tenantID {
		return ErrNotFound
	}
	delete(r.entries, key)
	r.removeOrderKeyLocked(key)
	return nil
}

func (r *MemoryRepository[T]) removeOrderKeyLocked(key string) {
	out := r.order[:0]
	for _, k := range r.order {
		if k != key {
			out = append(out, k)
		}
	}
	for i := len(out); i < len(r.order); i++ {
		r.order[i] = ""
	}
	r.order = out
}

// Reorder updates column on every listed record key to its 1-based position.
func (r *MemoryRepository[T]) Reorder(_ context.Context, column string, orderedKeys []string, tenantID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if !r.columnAllowed(column) {
		return fmt.Errorf("%w: %s", ErrInvalidColumn, column)
	}
	for idx, key := range orderedKeys {
		entry, ok := r.entries[key]
		if !ok {
			continue
		}
		if tenantID != "" && r.cfg.TenantOf != nil && r.cfg.TenantOf(entry.record) != tenantID {
			continue
		}
		if err := WritePath(&entry.record, column, idx+1); err != nil {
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
		if spec.TenantID != "" && r.cfg.TenantOf != nil && r.cfg.TenantOf(entry.record) != spec.TenantID {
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
		sort.SliceStable(matched, func(i, j int) bool {
			for _, s := range spec.Sorts {
				vi, _ := ReadPath(matched[i], s.Column)
				vj, _ := ReadPath(matched[j], s.Column)
				cmp := compareValues(vi, vj)
				if cmp == 0 {
					continue
				}
				if strings.EqualFold(s.Direction, "desc") {
					return cmp > 0
				}
				return cmp < 0
			}
			return r.cfg.KeyOf(matched[i]) < r.cfg.KeyOf(matched[j])
		})
	}

	summaries := computeMemorySummaries(matched, aggregates)
	total := int64(len(matched))

	perPage := spec.PerPage
	if perPage <= 0 {
		perPage = 25
	}
	page := spec.Page
	if page <= 0 {
		page = 1
	}

	start := (page - 1) * perPage
	if spec.Cursor != "" {
		if decoded, err := decodeOffsetCursor(spec.Cursor); err == nil && decoded >= 0 {
			start = decoded
		}
	}
	if start > len(matched) {
		start = len(matched)
	}
	end := start + perPage
	if end > len(matched) {
		end = len(matched)
	}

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
		if len(c.Children) > 0 {
			if err := r.validateFilters(c.Children); err != nil {
				return err
			}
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
	cols := make([]string, 0, len(r.cfg.AllowedColumns))
	for k := range r.cfg.AllowedColumns {
		cols = append(cols, k)
	}
	return cols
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
		if strings.Contains(strings.ToLower(fmt.Sprint(val)), q) {
			return true
		}
	}
	return false
}

func matchesFilters(record any, clauses []FilterClause) bool {
	for _, c := range clauses {
		if !matchClause(record, c) {
			return false
		}
	}
	return true
}

func matchClause(record any, c FilterClause) bool {
	if len(c.Children) > 0 {
		if strings.EqualFold(c.Combiner, "or") {
			for _, child := range c.Children {
				if matchClause(record, child) {
					return true
				}
			}
			return false
		}
		for _, child := range c.Children {
			if !matchClause(record, child) {
				return false
			}
		}
		return true
	}

	val, exists := ReadPath(record, c.Key)
	op := strings.ToLower(c.Operator)
	if op == "" {
		op = "eq"
	}

	switch op {
	case "null":
		return !exists || isNilValue(val)
	case "not_null":
		return exists && !isNilValue(val)
	case "eq":
		return compareValues(val, c.Value) == 0
	case "neq":
		return compareValues(val, c.Value) != 0
	case "gt":
		return compareValues(val, c.Value) > 0
	case "gte":
		return compareValues(val, c.Value) >= 0
	case "lt":
		return compareValues(val, c.Value) < 0
	case "lte":
		return compareValues(val, c.Value) <= 0
	case "contains":
		if !exists || isNilValue(val) {
			return false
		}
		return strings.Contains(strings.ToLower(fmt.Sprint(val)), strings.ToLower(fmt.Sprint(c.Value)))
	case "not_contains":
		if !exists || isNilValue(val) {
			return false
		}
		return !strings.Contains(strings.ToLower(fmt.Sprint(val)), strings.ToLower(fmt.Sprint(c.Value)))
	case "starts_with":
		if !exists || isNilValue(val) {
			return false
		}
		return strings.HasPrefix(strings.ToLower(fmt.Sprint(val)), strings.ToLower(fmt.Sprint(c.Value)))
	case "ends_with":
		if !exists || isNilValue(val) {
			return false
		}
		return strings.HasSuffix(strings.ToLower(fmt.Sprint(val)), strings.ToLower(fmt.Sprint(c.Value)))
	case "in":
		return valueInSlice(val, c.Value)
	case "not_in":
		return !valueInSlice(val, c.Value)
	case "between":
		rv := reflect.ValueOf(c.Value)
		if rv.IsValid() && (rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array) && rv.Len() == 2 {
			low := rv.Index(0).Interface()
			high := rv.Index(1).Interface()
			return compareValues(val, low) >= 0 && compareValues(val, high) <= 0
		}
		return false
	case "date_eq":
		da, oka := extractDateString(val)
		db, okb := extractDateString(c.Value)
		return exists && oka && okb && da == db
	case "date_gt":
		da, oka := extractDateString(val)
		db, okb := extractDateString(c.Value)
		return exists && oka && okb && da > db
	case "date_lt":
		da, oka := extractDateString(val)
		db, okb := extractDateString(c.Value)
		return exists && oka && okb && da < db
	case "is_true":
		b, ok := asBoolValue(val)
		return exists && ok && b
	case "is_false":
		b, ok := asBoolValue(val)
		return exists && ok && !b
	default:
		return false
	}
}

func extractDateString(v any) (string, bool) {
	if isNilValue(v) {
		return "", false
	}
	switch d := v.(type) {
	case time.Time:
		if d.IsZero() {
			return "", false
		}
		return d.Format(time.DateOnly), true
	case *time.Time:
		if d == nil || d.IsZero() {
			return "", false
		}
		return d.Format(time.DateOnly), true
	case string:
		s := strings.TrimSpace(d)
		if s == "" {
			return "", false
		}
		for _, layout := range []string{
			time.DateOnly,
			time.RFC3339Nano,
			time.RFC3339,
			"2006-01-02 15:04:05",
			"2006-01-02T15:04:05",
			"2006-01-02T15:04",
		} {
			if parsed, err := time.Parse(layout, s); err == nil {
				return parsed.Format(time.DateOnly), true
			}
		}
		return "", false
	default:
		return "", false
	}
}

func asBoolValue(v any) (bool, bool) {
	if isNilValue(v) {
		return false, false
	}
	switch b := v.(type) {
	case bool:
		return b, true
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		n, err := toInt64(b)
		return n != 0, err == nil
	case string:
		parsed, err := strconv.ParseBool(strings.TrimSpace(b))
		return parsed, err == nil
	default:
		return false, false
	}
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

func valueInSlice(target any, list any) bool {
	rv := reflect.ValueOf(list)
	if !rv.IsValid() || (rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array) {
		return compareValues(target, list) == 0
	}
	for i := 0; i < rv.Len(); i++ {
		if compareValues(target, rv.Index(i).Interface()) == 0 {
			return true
		}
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

	if ta, ok := a.(time.Time); ok {
		if tb, ok := b.(time.Time); ok {
			return ta.Compare(tb)
		}
	}

	fa, erra := toFloat64(a)
	fb, errb := toFloat64(b)
	if erra == nil && errb == nil {
		if fa < fb {
			return -1
		}
		if fa > fb {
			return 1
		}
		return 0
	}

	return strings.Compare(fmt.Sprint(a), fmt.Sprint(b))
}

func computeMemorySummaries[T any](items []T, aggregates []AggregateRequest) map[string]map[string]any {
	if len(aggregates) == 0 {
		return nil
	}
	out := make(map[string]map[string]any)
	for _, agg := range aggregates {
		colMap, ok := out[agg.Column]
		if !ok {
			colMap = make(map[string]any)
			out[agg.Column] = colMap
		}
		fn := strings.ToLower(agg.Func)
		switch fn {
		case "count":
			colMap[fn] = int64(len(items))
		case "sum", "avg", "min", "max":
			var sum float64
			var count int
			minVal := math.Inf(1)
			maxVal := math.Inf(-1)
			for _, item := range items {
				val, exists := ReadPath(item, agg.Column)
				if !exists || isNilValue(val) {
					continue
				}
				f, err := toFloat64(val)
				if err != nil {
					continue
				}
				sum += f
				count++
				if f < minVal {
					minVal = f
				}
				if f > maxVal {
					maxVal = f
				}
			}
			switch fn {
			case "sum":
				colMap[fn] = sum
			case "avg":
				if count > 0 {
					colMap[fn] = sum / float64(count)
				} else {
					colMap[fn] = 0.0
				}
			case "min":
				if count > 0 {
					colMap[fn] = minVal
				}
			case "max":
				if count > 0 {
					colMap[fn] = maxVal
				}
			}
		}
	}
	return out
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

const defaultMaxCollectedKeys = 10000

// CollectMatchingKeys paginates through repo with spec and collects all matching
// primary keys up to maxKeys (defaults to 10,000 when maxKeys <= 0).
func CollectMatchingKeys[T any](ctx context.Context, repo Repository[T], spec QuerySpec, maxKeys int) ([]string, error) {
	if repo == nil {
		return []string{}, nil
	}
	if maxKeys <= 0 {
		maxKeys = defaultMaxCollectedKeys
	}

	pageSpec := spec
	pageSpec.Page = 1
	pageSpec.Cursor = ""
	pageSpec.EagerLoads = nil
	pageSpec.WithCounts = nil
	pageSpec.WithAggregates = nil
	if pageSpec.PerPage <= 0 || pageSpec.PerPage > 500 {
		pageSpec.PerPage = 500
	}
	if pageSpec.PerPage > maxKeys {
		pageSpec.PerPage = maxKeys
	}

	useCursor := strings.EqualFold(pageSpec.Pagination, "cursor")
	keys := make([]string, 0)
	seen := make(map[string]struct{})

	for len(keys) < maxKeys {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		res, err := repo.Paginate(ctx, pageSpec, nil)
		if err != nil {
			return nil, err
		}
		if len(res.Items) == 0 {
			break
		}
		for _, item := range res.Items {
			key := repo.KeyOf(item)
			if key == "" {
				continue
			}
			if _, dup := seen[key]; dup {
				continue
			}
			seen[key] = struct{}{}
			keys = append(keys, key)
			if len(keys) >= maxKeys {
				return keys, nil
			}
		}
		if useCursor {
			if res.NextCursor == "" {
				break
			}
			pageSpec.Cursor = res.NextCursor
		} else {
			if len(res.Items) < pageSpec.PerPage {
				break
			}
			if res.Total > 0 && int64(pageSpec.Page*pageSpec.PerPage) >= res.Total {
				break
			}
			pageSpec.Page++
		}
	}

	return keys, nil
}
