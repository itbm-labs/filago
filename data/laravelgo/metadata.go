package laravelgo

import (
	"reflect"
	"strings"
	"sync"

	"go.laravel.com/db"
)

type relationAggKey struct {
	fn       string
	relation string
	column   string
}

type relationTagInfo struct {
	name       string
	kind       string
	related    reflect.Type
	foreignKey string
	morph      string
}

type compiledModelMeta struct {
	relations  map[string]relationTagInfo
	aggregates map[relationAggKey]struct{}
}

// unwrapElementModelType returns the model in a struct that joins a model with other data,
// such as its pivot row, or t itself.
func unwrapElementModelType(t reflect.Type) reflect.Type {
	if t == nil {
		return nil
	}
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return t
	}
	hasJoin := false
	var embedded reflect.Type
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if f.Tag.Get("model") == "join" && f.Type.Kind() == reflect.Struct {
			hasJoin = true
		} else if f.Anonymous && f.Type.Kind() == reflect.Struct && f.IsExported() {
			embedded = f.Type
		}
	}
	if hasJoin && embedded != nil {
		return embedded
	}
	return t
}

// modelColumns returns the database columns of a model type.
func modelColumns(t reflect.Type) map[string]struct{} {
	cols := make(map[string]struct{})
	t = unwrapElementModelType(t)
	if t == nil || t.Kind() != reflect.Struct {
		return cols
	}
	for _, f := range db.Fields(t) {
		cols[f.Column] = struct{}{}
	}
	return cols
}

// columnType returns the Go type of the field for a database column of a model type.
func columnType(t reflect.Type, col string) (reflect.Type, bool) {
	t = unwrapElementModelType(t)
	if t == nil || t.Kind() != reflect.Struct {
		return nil, false
	}
	for _, f := range db.Fields(t) {
		if f.Column == col {
			return t.FieldByIndex(f.Index).Type, true
		}
	}
	return nil, false
}

// modelMetas holds the metadata of each model type.
var modelMetas sync.Map

// modelMeta returns the relationships and relationship aggregates of a model type.
func modelMeta(t reflect.Type) compiledModelMeta {
	if meta, ok := modelMetas.Load(t); ok {
		return meta.(compiledModelMeta)
	}
	meta, _ := modelMetas.LoadOrStore(t, compileModelMeta(t))
	return meta.(compiledModelMeta)
}

func compileModelMeta(t reflect.Type) compiledModelMeta {
	meta := compiledModelMeta{
		relations:  make(map[string]relationTagInfo),
		aggregates: make(map[relationAggKey]struct{}),
	}
	t = unwrapElementModelType(t)
	if t == nil || t.Kind() != reflect.Struct {
		return meta
	}

	type pendingAgg struct {
		fn       string
		relation string
		column   string
		field    reflect.StructField
	}
	var pending []pendingAgg

	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		tag, ok := f.Tag.Lookup("model")
		if !ok {
			continue
		}
		kind, opts, _ := strings.Cut(tag, ",")
		if kind == "count" {
			pending = append(pending, pendingAgg{fn: "count", field: f})
			continue
		}
		if fn, target, hasEq := strings.Cut(kind, "="); hasEq && fn != "count" && isRelationAggFunc(fn) {
			rel, col, _ := strings.Cut(target, ".")
			pending = append(pending, pendingAgg{fn: fn, relation: rel, column: col, field: f})
			continue
		}
		if !isModelRelationKind(kind) {
			continue
		}

		info := relationTagInfo{
			name: db.ColumnName(f.Name),
			kind: kind,
		}
		switch kind {
		case "morph_to":
			info.related = f.Type
		case "belongs_to", "has_one", "morph_one", "has_one_through":
			if f.Type.Kind() == reflect.Pointer {
				info.related = f.Type.Elem()
			}
		default:
			if f.Type.Kind() == reflect.Slice {
				info.related = f.Type.Elem()
			}
		}
		for _, opt := range strings.Split(opts, ",") {
			if opt == "" {
				continue
			}
			k, v, _ := strings.Cut(opt, "=")
			switch k {
			case "foreign_key":
				info.foreignKey = v
			case "name":
				info.morph = v
			}
		}
		meta.relations[info.name] = info
	}

	for _, p := range pending {
		relName := p.relation
		if p.fn == "count" {
			var ok bool
			relName, ok = strings.CutSuffix(db.ColumnName(p.field.Name), "_count")
			if !ok {
				continue
			}
		}
		relInfo, ok := meta.relations[relName]
		if !ok || relInfo.kind == "morph_to" {
			continue
		}
		if p.fn == "count" || p.fn == "exists" {
			if p.column != "" {
				continue
			}
			meta.aggregates[relationAggKey{fn: p.fn, relation: relName}] = struct{}{}
			continue
		}
		if _, ok := columnType(relInfo.related, p.column); !ok {
			continue
		}
		meta.aggregates[relationAggKey{fn: p.fn, relation: relName, column: p.column}] = struct{}{}
	}

	return meta
}

func validateEagerLoadPath(rootType reflect.Type, path string) bool {
	if strings.TrimSpace(path) == "" {
		return false
	}
	currType := rootType
	segments := strings.Split(path, ".")
	for i, seg := range segments {
		if seg == "" {
			return false
		}
		m := modelMeta(currType)
		rel, ok := m.relations[seg]
		if !ok {
			return false
		}
		if rel.kind == "morph_to" {
			return i == len(segments)-1
		}
		if rel.related == nil {
			return false
		}
		currType = rel.related
	}
	return true
}

func isRelationAggFunc(fn string) bool {
	switch fn {
	case "count", "sum", "avg", "min", "max", "exists":
		return true
	default:
		return false
	}
}

func isModelRelationKind(kind string) bool {
	switch kind {
	case "belongs_to", "has_one", "has_many", "belongs_to_many",
		"morph_to", "morph_one", "morph_many",
		"morph_to_many", "morphed_by_many",
		"has_one_through", "has_many_through":
		return true
	default:
		return false
	}
}
