package data

import (
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/itbm-labs/filago/internal/convert"
)

type compiledField struct {
	path  string
	index []int
	// container marks a struct field whose own fields are compiled as separate paths.
	container bool
}

type structAccessor[T any] struct {
	fields []compiledField
}

// CompileAccessor inspects T once at Panel boot and builds an immutable,
// race-free FieldAccessor[T] mapping dot-notation paths to struct field indices.
func CompileAccessor[T any]() FieldAccessor[T] {
	var zero T
	t := reflect.TypeOf(zero)
	return &structAccessor[T]{fields: compileFields(t)}
}

func compileFields(t reflect.Type) []compiledField {
	if t == nil {
		return nil
	}
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return nil
	}
	return compileStructFields(t, nil, "", nil)
}

// compileStructFields returns the fields of t and of the structs nested in it. The
// ancestors are the struct types that enclose t. A field that refers back to one of
// them, such as Category.Parent, is not followed because its paths never end.
func compileStructFields(t reflect.Type, prefixIdx []int, prefixPath string, ancestors []reflect.Type) []compiledField {
	var fields []compiledField
	ancestors = append(slices.Clip(ancestors), t)
	for i := range t.NumField() {
		sf := t.Field(i)
		if !sf.IsExported() {
			continue
		}

		name, skip := fieldPathName(sf)
		if skip {
			continue
		}

		idx := append(slices.Clip(prefixIdx), i)
		ft := sf.Type
		if ft.Kind() == reflect.Pointer {
			ft = ft.Elem()
		}
		if slices.Contains(ancestors, ft) {
			continue
		}

		// Anonymous embedded struct promotes its fields without adding a path prefix.
		if sf.Anonymous && ft.Kind() == reflect.Struct && ft != reflect.TypeFor[time.Time]() {
			fields = append(fields, compileStructFields(ft, idx, prefixPath, ancestors)...)
			continue
		}

		fullPath := name
		if prefixPath != "" {
			fullPath = prefixPath + "." + name
		}

		field := compiledField{path: fullPath, index: idx}

		// Index nested plain structs, except time.Time and types with their own JSON form.
		var children []compiledField
		if ft.Kind() == reflect.Struct && ft != reflect.TypeFor[time.Time]() && !implementsJSON(ft) {
			children = compileStructFields(ft, idx, fullPath, ancestors)
			field.container = len(children) > 0
		}
		fields = append(fields, field)
		fields = append(fields, children...)
	}
	return fields
}

func implementsJSON(t reflect.Type) bool {
	jsonMarshaler := reflect.TypeFor[json.Marshaler]()
	return t.Implements(jsonMarshaler) || reflect.PointerTo(t).Implements(jsonMarshaler)
}

func fieldPathName(sf reflect.StructField) (string, bool) {
	for _, tagKey := range []string{"filago", "json", "db"} {
		tag, ok := sf.Tag.Lookup(tagKey)
		if !ok {
			continue
		}
		name := strings.Split(tag, ",")[0]
		if name == "-" {
			return "", true
		}
		if name != "" {
			return name, false
		}
	}
	return ToSnakeCase(sf.Name), false
}

// ToSnakeCase converts CamelCase Go identifiers into snake_case column/state keys.
func ToSnakeCase(s string) string {
	var b strings.Builder
	runes := []rune(s)
	for i, r := range runes {
		if unicode.IsUpper(r) {
			if i > 0 {
				prev := runes[i-1]
				nextLower := i+1 < len(runes) && unicode.IsLower(runes[i+1])
				if unicode.IsLower(prev) || unicode.IsDigit(prev) || (unicode.IsUpper(prev) && nextLower) {
					b.WriteByte('_')
				}
			}
			b.WriteRune(unicode.ToLower(r))
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Hydrate reads record into a nested map[string]any keyed by dot-notation segments.
func (a *structAccessor[T]) Hydrate(record T) (map[string]any, error) {
	out := make(map[string]any)
	rv := reflect.ValueOf(record)
	if !rv.IsValid() {
		return out, nil
	}
	if rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return out, nil
		}
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Struct {
		return out, nil
	}

	for _, f := range a.fields {
		// Skip parent struct entries that have child sub-paths; leaf fields populate nested maps.
		if f.container {
			continue
		}
		val, ok := fieldValueByIndex(rv, f.index)
		if !ok {
			setNestedPath(out, f.path, nil)
			continue
		}
		if val.Kind() == reflect.Pointer {
			if val.IsNil() {
				setNestedPath(out, f.path, nil)
				continue
			}
			val = val.Elem()
		}
		setNestedPath(out, f.path, val.Interface())
	}
	return out, nil
}

// Dehydrate writes state values back into target, strictly honoring allowedPaths
// when non-nil so tampered hidden, disabled, or non-dehydrated fields are ignored.
func (a *structAccessor[T]) Dehydrate(state map[string]any, target *T, allowedPaths map[string]struct{}) error {
	if target == nil || state == nil {
		return nil
	}
	rv := reflect.ValueOf(target).Elem()
	if rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			rv.Set(reflect.New(rv.Type().Elem()))
		}
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Struct {
		return nil
	}

	for _, f := range a.fields {
		if f.container {
			continue
		}
		if allowedPaths != nil {
			if _, ok := allowedPaths[f.path]; !ok {
				continue
			}
		}

		raw, exists := getNestedPath(state, f.path)
		if !exists {
			continue
		}

		fv := ensureFieldByIndex(rv, f.index)
		if !fv.CanSet() {
			continue
		}
		if err := assignValue(fv, raw); err != nil {
			return fmt.Errorf("filago/data: dehydrate field %q: %w", f.path, err)
		}
	}
	return nil
}

// ReadPath extracts a single dot-notation field from any struct value.
func ReadPath(record any, path string) (any, bool) {
	rv := reflect.ValueOf(record)
	if !rv.IsValid() {
		return nil, false
	}
	if m, ok := record.(map[string]any); ok {
		return getNestedPath(m, path)
	}
	if rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return nil, false
		}
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Struct {
		return nil, false
	}

	parts := strings.Split(path, ".")
	curr := rv
	for _, seg := range parts {
		if curr.Kind() == reflect.Pointer {
			if curr.IsNil() {
				return nil, false
			}
			curr = curr.Elem()
		}
		if curr.Kind() != reflect.Struct {
			return nil, false
		}
		found, ok := findStructField(curr, seg)
		if !ok {
			return nil, false
		}
		curr = found
	}
	if curr.Kind() == reflect.Pointer {
		if curr.IsNil() {
			return nil, true
		}
		curr = curr.Elem()
	}
	return curr.Interface(), true
}

// WritePath writes a single dot-notation field into a struct pointer.
func WritePath(target any, path string, value any) error {
	rv := reflect.ValueOf(target)
	if !rv.IsValid() || rv.Kind() != reflect.Pointer || rv.IsNil() {
		return fmt.Errorf("filago/data: WritePath requires non-nil pointer")
	}
	rv = rv.Elem()
	if rv.Kind() != reflect.Struct {
		return fmt.Errorf("filago/data: WritePath requires struct pointer")
	}

	parts := strings.Split(path, ".")
	curr := rv
	for i, seg := range parts {
		if curr.Kind() == reflect.Pointer {
			if curr.IsNil() {
				curr.Set(reflect.New(curr.Type().Elem()))
			}
			curr = curr.Elem()
		}
		found, ok := findStructField(curr, seg)
		if !ok {
			return fmt.Errorf("%w: %s", ErrInvalidColumn, path)
		}
		if i == len(parts)-1 {
			return assignValue(found, value)
		}
		curr = found
	}
	return nil
}

// StructColumns returns the allow-list of column names derived from struct fields.
func StructColumns[T any]() map[string]struct{} {
	var zero T
	t := reflect.TypeOf(zero)
	cols := make(map[string]struct{})
	for _, f := range compileFields(t) {
		cols[f.path] = struct{}{}
	}
	return cols
}

func findStructField(rv reflect.Value, key string) (reflect.Value, bool) {
	t := rv.Type()
	for i := 0; i < t.NumField(); i++ {
		sf := t.Field(i)
		if !sf.IsExported() {
			continue
		}
		if sf.Anonymous {
			fv := rv.Field(i)
			if fv.Kind() == reflect.Pointer && !fv.IsNil() {
				fv = fv.Elem()
			}
			if fv.Kind() == reflect.Struct {
				if sub, ok := findStructField(fv, key); ok {
					return sub, true
				}
			}
		}
		name, skip := fieldPathName(sf)
		if !skip && (name == key || strings.EqualFold(sf.Name, key)) {
			return rv.Field(i), true
		}
	}
	return reflect.Value{}, false
}

func fieldValueByIndex(rv reflect.Value, index []int) (reflect.Value, bool) {
	curr := rv
	for _, i := range index {
		if curr.Kind() == reflect.Pointer {
			if curr.IsNil() {
				return reflect.Value{}, false
			}
			curr = curr.Elem()
		}
		curr = curr.Field(i)
	}
	return curr, true
}

// ensureFieldByIndex returns the field at index and allocates nil struct pointers on the way.
func ensureFieldByIndex(rv reflect.Value, index []int) reflect.Value {
	curr := rv
	for _, i := range index {
		if curr.Kind() == reflect.Pointer {
			if curr.IsNil() {
				curr.Set(reflect.New(curr.Type().Elem()))
			}
			curr = curr.Elem()
		}
		curr = curr.Field(i)
	}
	return curr
}

func setNestedPath(root map[string]any, path string, value any) {
	parts := strings.Split(path, ".")
	curr := root
	for i := 0; i < len(parts)-1; i++ {
		seg := parts[i]
		next, ok := curr[seg].(map[string]any)
		if !ok {
			next = make(map[string]any)
			curr[seg] = next
		}
		curr = next
	}
	curr[parts[len(parts)-1]] = value
}

func getNestedPath(root map[string]any, path string) (any, bool) {
	if v, ok := root[path]; ok {
		return v, true
	}
	parts := strings.Split(path, ".")
	var curr any = root
	for _, seg := range parts {
		m, ok := curr.(map[string]any)
		if !ok {
			return nil, false
		}
		val, exists := m[seg]
		if !exists {
			return nil, false
		}
		curr = val
	}
	return curr, true
}

func assignValue(dst reflect.Value, raw any) error {
	if raw == nil {
		dst.Set(reflect.Zero(dst.Type()))
		return nil
	}

	rv := reflect.ValueOf(raw)
	if rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			dst.Set(reflect.Zero(dst.Type()))
			return nil
		}
		return assignValue(dst, rv.Elem().Interface())
	}

	if dst.Kind() == reflect.Pointer {
		elem := reflect.New(dst.Type().Elem())
		if err := assignValue(elem.Elem(), raw); err != nil {
			return err
		}
		dst.Set(elem)
		return nil
	}

	if dst.Kind() == reflect.Slice {
		if m, ok := raw.(map[string]any); ok {
			keys := slices.Sorted(maps.Keys(m))
			out := reflect.MakeSlice(dst.Type(), 0, len(keys))
			for _, key := range keys {
				item := m[key]
				if item == nil {
					continue
				}
				elem := reflect.New(dst.Type().Elem()).Elem()
				if err := assignValue(elem, item); err != nil {
					return err
				}
				out = reflect.Append(out, elem)
			}
			dst.Set(out)
			return nil
		}
	}
	if rv.Type().AssignableTo(dst.Type()) {
		dst.Set(rv)
		return nil
	}

	// Special handling for time.Time from RFC3339/ISO date strings.
	if dst.Type() == reflect.TypeOf(time.Time{}) {
		if s, ok := raw.(string); ok {
			if strings.TrimSpace(s) == "" {
				dst.Set(reflect.Zero(dst.Type()))
				return nil
			}
			if parsed, ok := convert.Time(s); ok {
				dst.Set(reflect.ValueOf(parsed))
				return nil
			}
			return fmt.Errorf("cannot parse time %q", s)
		}
	}

	switch dst.Kind() {
	case reflect.String:
		dst.SetString(fmt.Sprint(raw))
		return nil
	case reflect.Bool:
		switch v := raw.(type) {
		case bool:
			dst.SetBool(v)
			return nil
		case string:
			b, err := strconv.ParseBool(v)
			if err != nil {
				return err
			}
			dst.SetBool(b)
			return nil
		}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, err := toInt64(raw)
		if err != nil {
			return err
		}
		dst.SetInt(n)
		return nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		n, err := toInt64(raw)
		if err != nil || n < 0 {
			return fmt.Errorf("cannot convert %v to unsigned integer", raw)
		}
		dst.SetUint(uint64(n))
		return nil
	case reflect.Float32, reflect.Float64:
		if s, isString := raw.(string); isString && strings.TrimSpace(s) == "" {
			dst.SetFloat(0)
			return nil
		}
		f, ok := convert.Float(raw)
		if !ok {
			return fmt.Errorf("cannot convert %v to a number", raw)
		}
		dst.SetFloat(f)
		return nil
	}

	if rv.Type().ConvertibleTo(dst.Type()) {
		dst.Set(rv.Convert(dst.Type()))
		return nil
	}

	// Fallback: JSON round-trip for slices, maps, or nested structs.
	encoded, err := json.Marshal(raw)
	if err != nil {
		return err
	}
	ptr := reflect.New(dst.Type())
	if err := json.Unmarshal(encoded, ptr.Interface()); err != nil {
		return err
	}
	dst.Set(ptr.Elem())
	return nil
}

func toInt64(v any) (int64, error) {
	switch n := v.(type) {
	case int:
		return int64(n), nil
	case int8:
		return int64(n), nil
	case int16:
		return int64(n), nil
	case int32:
		return int64(n), nil
	case int64:
		return n, nil
	case uint:
		return int64(n), nil
	case uint8:
		return int64(n), nil
	case uint16:
		return int64(n), nil
	case uint32:
		return int64(n), nil
	case uint64:
		return int64(n), nil
	case float32:
		return int64(n), nil
	case float64:
		return int64(n), nil
	case json.Number:
		return n.Int64()
	case string:
		if strings.TrimSpace(n) == "" {
			return 0, nil
		}
		return strconv.ParseInt(strings.TrimSpace(n), 10, 64)
	default:
		return 0, fmt.Errorf("cannot convert %T to int64", v)
	}
}
