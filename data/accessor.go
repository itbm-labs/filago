package data

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

type compiledField struct {
	path  string
	index []int
	typ   reflect.Type
}

type structAccessor[T any] struct {
	fields    []compiledField
	byPath    map[string]compiledField
	isPointer bool
	elemType  reflect.Type
}

// CompileAccessor inspects T once at Panel boot and builds an immutable,
// race-free FieldAccessor[T] mapping dot-notation paths to struct field indices.
func CompileAccessor[T any]() FieldAccessor[T] {
	var zero T
	t := reflect.TypeOf(zero)
	acc := &structAccessor[T]{
		byPath: make(map[string]compiledField),
	}
	if t == nil {
		return acc
	}
	if t.Kind() == reflect.Pointer {
		acc.isPointer = true
		t = t.Elem()
	}
	acc.elemType = t
	if t.Kind() != reflect.Struct {
		return acc
	}

	compileStructFields(t, nil, "", &acc.fields, acc.byPath)
	return acc
}

func compileStructFields(t reflect.Type, prefixIdx []int, prefixPath string, list *[]compiledField, byPath map[string]compiledField) {
	for i := 0; i < t.NumField(); i++ {
		sf := t.Field(i)
		if !sf.IsExported() {
			continue
		}

		name, skip := fieldPathName(sf)
		if skip {
			continue
		}

		idx := make([]int, len(prefixIdx)+1)
		copy(idx, prefixIdx)
		idx[len(prefixIdx)] = i

		ft := sf.Type
		ftDeref := ft
		if ftDeref.Kind() == reflect.Pointer {
			ftDeref = ftDeref.Elem()
		}

		// Anonymous embedded struct promotes its fields without adding a path prefix.
		if sf.Anonymous && ftDeref.Kind() == reflect.Struct && ftDeref != reflect.TypeOf(time.Time{}) {
			compileStructFields(ftDeref, idx, prefixPath, list, byPath)
			continue
		}

		fullPath := name
		if prefixPath != "" {
			fullPath = prefixPath + "." + name
		}

		cf := compiledField{
			path:  fullPath,
			index: idx,
			typ:   ft,
		}
		*list = append(*list, cf)
		byPath[fullPath] = cf

		// Recursively index nested plain structs (excluding time.Time and custom marshalers).
		if ftDeref.Kind() == reflect.Struct && ftDeref != reflect.TypeOf(time.Time{}) && !implementsTextOrJSON(ftDeref) {
			compileStructFields(ftDeref, idx, fullPath, list, byPath)
		}
	}
}

func implementsTextOrJSON(t reflect.Type) bool {
	jsonMarshaler := reflect.TypeOf((*json.Marshaler)(nil)).Elem()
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
		if isNestedContainer(f.typ) && a.hasChildren(f.path) {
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

func isNestedContainer(t reflect.Type) bool {
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t.Kind() == reflect.Struct && t != reflect.TypeOf(time.Time{}) && !implementsTextOrJSON(t)
}

func (a *structAccessor[T]) hasChildren(prefix string) bool {
	dot := prefix + "."
	for _, f := range a.fields {
		if strings.HasPrefix(f.path, dot) {
			return true
		}
	}
	return false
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
		if isNestedContainer(f.typ) && a.hasChildren(f.path) {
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

		fv, err := ensureFieldByIndex(rv, f.index)
		if err != nil {
			return fmt.Errorf("filago/data: locate field %q: %w", f.path, err)
		}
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
	if t == nil {
		return cols
	}
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return cols
	}
	var fields []compiledField
	byPath := make(map[string]compiledField)
	compileStructFields(t, nil, "", &fields, byPath)
	for path := range byPath {
		cols[path] = struct{}{}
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

func ensureFieldByIndex(rv reflect.Value, index []int) (reflect.Value, error) {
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
	return curr, nil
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
			keys := make([]string, 0, len(m))
			for key := range m {
				keys = append(keys, key)
			}
			sort.Strings(keys)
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
			for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04", "2006-01-02"} {
				if parsed, err := time.Parse(layout, s); err == nil {
					dst.Set(reflect.ValueOf(parsed))
					return nil
				}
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
		f, err := toFloat64(raw)
		if err != nil {
			return err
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

func toFloat64(v any) (float64, error) {
	switch n := v.(type) {
	case float64:
		return n, nil
	case float32:
		return float64(n), nil
	case int:
		return float64(n), nil
	case int8:
		return float64(n), nil
	case int16:
		return float64(n), nil
	case int32:
		return float64(n), nil
	case int64:
		return float64(n), nil
	case uint:
		return float64(n), nil
	case uint8:
		return float64(n), nil
	case uint16:
		return float64(n), nil
	case uint32:
		return float64(n), nil
	case uint64:
		return float64(n), nil
	case json.Number:
		return n.Float64()
	case string:
		if strings.TrimSpace(n) == "" {
			return 0, nil
		}
		return strconv.ParseFloat(strings.TrimSpace(n), 64)
	default:
		return 0, fmt.Errorf("cannot convert %T to float64", v)
	}
}
