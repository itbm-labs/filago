package data

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/itbm-labs/filago/internal/convert"
	"github.com/itbm-labs/filago/internal/dotpath"
	"github.com/itbm-labs/filago/internal/naming"
)

var (
	// ErrNumberOutOfRange indicates a number that the model field cannot hold.
	ErrNumberOutOfRange = errors.New("filago/data: number is out of range")
	// ErrNotWholeNumber indicates a number with a fraction for an integer model field.
	ErrNotWholeNumber = errors.New("filago/data: number is not a whole number")
)

// FieldValueError indicates a state value that the model field at Path cannot hold.
// Filago shows it to the user as a validation error of that field.
type FieldValueError struct {
	Path string
	Err  error
}

func (e *FieldValueError) Error() string {
	return fmt.Sprintf("filago/data: dehydrate field %q: %v", e.Path, e.Err)
}

func (e *FieldValueError) Unwrap() error { return e.Err }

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
	return &structAccessor[T]{fields: compileFields(reflect.TypeFor[T]())}
}

func compileFields(t reflect.Type) []compiledField {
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

		name, ok := naming.FieldPath(sf)
		if !ok {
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

// Hydrate reads record into a nested map[string]any keyed by dot-notation segments.
func (a *structAccessor[T]) Hydrate(record T) (map[string]any, error) {
	out := make(map[string]any)
	rv := reflect.Indirect(reflect.ValueOf(record))
	if rv.Kind() != reflect.Struct {
		return out, nil
	}
	for _, f := range a.fields {
		// The fields of a container fill the nested map.
		if !f.container {
			dotpath.Set(out, f.path, interfaceOf(fieldByIndex(rv, f.index)))
		}
	}
	return out, nil
}

// fieldByIndex returns the field at index, or an invalid value when a pointer on the way is
// nil.
func fieldByIndex(rv reflect.Value, index []int) reflect.Value {
	field, err := rv.FieldByIndexErr(index)
	if err != nil {
		return reflect.Value{}
	}
	return field
}

// interfaceOf returns the value of rv, or of the value that it points to. It returns nil for
// a nil pointer.
func interfaceOf(rv reflect.Value) any {
	if rv.Kind() == reflect.Pointer {
		rv = rv.Elem()
	}
	if !rv.IsValid() {
		return nil
	}
	return rv.Interface()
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

		raw, exists := dotpath.Lookup(state, f.path)
		if !exists {
			continue
		}

		fv := ensureFieldByIndex(rv, f.index)
		if !fv.CanSet() {
			continue
		}
		if err := assignValue(fv, raw); err != nil {
			return &FieldValueError{Path: f.path, Err: err}
		}
	}
	return nil
}

// ReadPath returns the field at a dot-notation path of a struct or a map. The result is nil
// for a nil pointer, and false when the record has no such field.
func ReadPath(record any, path string) (any, bool) {
	if m, ok := record.(map[string]any); ok {
		return dotpath.Lookup(m, path)
	}
	rv := reflect.ValueOf(record)
	for segment := range strings.SplitSeq(path, ".") {
		var ok bool
		if rv, ok = findStructField(reflect.Indirect(rv), segment); !ok {
			return nil, false
		}
	}
	return interfaceOf(rv), true
}

// WritePath writes a single dot-notation field into a struct pointer.
func WritePath(target any, path string, value any) error {
	rv := reflect.ValueOf(target)
	if rv.Kind() != reflect.Pointer || rv.IsNil() || rv.Elem().Kind() != reflect.Struct {
		return errors.New("filago/data: WritePath requires a pointer to a struct")
	}
	for segment := range strings.SplitSeq(path, ".") {
		if rv.Kind() == reflect.Pointer {
			if rv.IsNil() {
				rv.Set(reflect.New(rv.Type().Elem()))
			}
			rv = rv.Elem()
		}
		var ok bool
		if rv, ok = findStructField(rv, segment); !ok {
			return fmt.Errorf("%w: %s", ErrInvalidColumn, path)
		}
	}
	return assignValue(rv, value)
}

// StructColumns returns the allow-list of column names derived from struct fields.
func StructColumns[T any]() map[string]struct{} {
	cols := make(map[string]struct{})
	for _, f := range compileFields(reflect.TypeFor[T]()) {
		cols[f.path] = struct{}{}
	}
	return cols
}

// findStructField returns the field of a struct with key as its state key or Go name. It also
// finds the fields of embedded structs.
func findStructField(rv reflect.Value, key string) (reflect.Value, bool) {
	if rv.Kind() != reflect.Struct {
		return reflect.Value{}, false
	}
	t := rv.Type()
	for i := range t.NumField() {
		sf := t.Field(i)
		if !sf.IsExported() {
			continue
		}
		if sf.Anonymous {
			if field, ok := findStructField(reflect.Indirect(rv.Field(i)), key); ok {
				return field, true
			}
		}
		name, ok := naming.FieldPath(sf)
		if ok && (name == key || strings.EqualFold(sf.Name, key)) {
			return rv.Field(i), true
		}
	}
	return reflect.Value{}, false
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

// compareIndexKeys orders the keys of a list that arrived as an object. Numeric keys keep
// their numeric order, so that "10" comes after "2".
func compareIndexKeys(a, b string) int {
	x, errA := strconv.Atoi(a)
	y, errB := strconv.Atoi(b)
	if errA == nil && errB == nil {
		return cmp.Compare(x, y)
	}
	return strings.Compare(a, b)
}

func assignValue(dst reflect.Value, raw any) error {
	if raw == nil {
		dst.SetZero()
		return nil
	}

	rv := reflect.ValueOf(raw)
	if rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			dst.SetZero()
			return nil
		}
		return assignValue(dst, rv.Elem().Interface())
	}

	if dst.Kind() == reflect.Pointer {
		if text, ok := raw.(string); ok && strings.TrimSpace(text) == "" {
			// An input that the user cleared is NULL in a nullable column.
			dst.SetZero()
			return nil
		}
		elem := reflect.New(dst.Type().Elem())
		if err := assignValue(elem.Elem(), raw); err != nil {
			return err
		}
		dst.Set(elem)
		return nil
	}

	if dst.Kind() == reflect.Slice {
		if m, ok := raw.(map[string]any); ok {
			keys := slices.SortedFunc(maps.Keys(m), compareIndexKeys)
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
	if dst.Type() == reflect.TypeFor[time.Time]() {
		if s, ok := raw.(string); ok {
			if strings.TrimSpace(s) == "" {
				dst.SetZero()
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
		dst.SetString(convert.Display(raw))
		return nil
	case reflect.Bool:
		text := strings.TrimSpace(convert.Display(raw))
		if text == "" {
			dst.SetBool(false)
			return nil
		}
		b, err := strconv.ParseBool(text)
		if err != nil {
			return err
		}
		dst.SetBool(b)
		return nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n, err := toInt64(raw)
		if err != nil {
			return err
		}
		if dst.OverflowInt(n) {
			return fmt.Errorf("%w: %v", ErrNumberOutOfRange, raw)
		}
		dst.SetInt(n)
		return nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		n, err := toUint64(raw)
		if err != nil {
			return err
		}
		if dst.OverflowUint(n) {
			return fmt.Errorf("%w: %v", ErrNumberOutOfRange, raw)
		}
		dst.SetUint(n)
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
		if dst.OverflowFloat(f) {
			return fmt.Errorf("%w: %v", ErrNumberOutOfRange, raw)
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

// toInt64 converts v without losing part of the number.
func toInt64(v any) (int64, error) {
	switch rv := reflect.ValueOf(v); rv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return rv.Int(), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		if n := rv.Uint(); n <= math.MaxInt64 {
			return int64(n), nil
		}
		return 0, fmt.Errorf("%w: %v", ErrNumberOutOfRange, v)
	case reflect.Float32, reflect.Float64:
		f := rv.Float()
		if f != math.Trunc(f) {
			return 0, fmt.Errorf("%w: %v", ErrNotWholeNumber, v)
		}
		// The float64 value of MaxInt64 is 2^63, which an int64 cannot hold.
		if f < math.MinInt64 || f >= math.MaxInt64 {
			return 0, fmt.Errorf("%w: %v", ErrNumberOutOfRange, v)
		}
		return int64(f), nil
	case reflect.String:
		text := strings.TrimSpace(rv.String())
		if text == "" {
			return 0, nil
		}
		n, err := strconv.ParseInt(text, 10, 64)
		return n, parsedNumberError(text, err)
	default:
		return 0, fmt.Errorf("cannot convert %T to a whole number", v)
	}
}

func toUint64(v any) (uint64, error) {
	switch rv := reflect.ValueOf(v); rv.Kind() {
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return rv.Uint(), nil
	case reflect.String:
		text := strings.TrimSpace(rv.String())
		if text == "" {
			return 0, nil
		}
		if !strings.HasPrefix(text, "-") {
			n, err := strconv.ParseUint(text, 10, 64)
			return n, parsedNumberError(text, err)
		}
	}
	n, err := toInt64(v)
	if err != nil {
		return 0, err
	}
	if n < 0 {
		return 0, fmt.Errorf("%w: %v", ErrNumberOutOfRange, v)
	}
	return uint64(n), nil
}

// parsedNumberError explains why text is not a valid integer.
func parsedNumberError(text string, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, strconv.ErrRange):
		return fmt.Errorf("%w: %s", ErrNumberOutOfRange, text)
	}
	if f, ferr := strconv.ParseFloat(text, 64); ferr == nil && f != math.Trunc(f) {
		return fmt.Errorf("%w: %s", ErrNotWholeNumber, text)
	}
	return err
}
