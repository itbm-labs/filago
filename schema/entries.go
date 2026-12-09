package schema

import (
	"fmt"
	"math"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/itbm-labs/filago/wire"
)

// Entry implements immutable Filament v5 Infolist display components as native schema.Nodes,
// usable on View pages, Modals, or mixed directly alongside editable Form fields.
type Entry struct {
	id              string
	kind            string
	path            string
	label           string
	labelFn         func(*EvalContext) string
	helperText      string
	placeholder     string
	visibleFn       func(*EvalContext) bool
	formatFn        func(ec *EvalContext, val any) string
	colorFn         func(ec *EvalContext, val any) string
	iconFn          func(ec *EvalContext, val any) string
	urlFn           func(ec *EvalContext, val any) string
	tooltipFn       func(ec *EvalContext, val any) string
	hintActs        []InlineActionRef
	suffixActs      []InlineActionRef
	badge           bool
	copyable        bool
	html            bool
	limit           int
	words           int
	defaultImageURL string
	columnSpan      *wire.ResponsiveSpan
	props           map[string]any
	children        []Node
}

func newEntry(kind, path string) *Entry {
	return &Entry{
		id:    "entry_" + slugifyID(path),
		kind:  kind,
		path:  path,
		label: humanizePath(path),
		props: make(map[string]any),
	}
}

func (e *Entry) ID() string       { return e.id }
func (e *Entry) Kind() string     { return e.kind }
func (e *Entry) Path() string     { return e.path }
func (e *Entry) Children() []Node { return e.children }
func (e *Entry) setID(id string)  { e.id = id }

func (e *Entry) IsVisible(ec *EvalContext) bool {
	if e.visibleFn == nil {
		return true
	}
	return e.visibleFn(ec)
}

func (e *Entry) WithID(id string) *Entry {
	e.id = id
	return e
}

func (e *Entry) Label(label string) *Entry {
	e.label = label
	return e
}

func (e *Entry) LabelFn(fn func(*EvalContext) string) *Entry {
	e.labelFn = fn
	return e
}

func (e *Entry) HelperText(text string) *Entry {
	e.helperText = text
	return e
}

func (e *Entry) Hint(text string) *Entry {
	e.props["hint"] = text
	return e
}

func (e *Entry) HintAction(act InlineActionRef) *Entry {
	e.hintActs = append(e.hintActs, act)
	return e
}

func (e *Entry) SuffixAction(act InlineActionRef) *Entry {
	e.suffixActs = append(e.suffixActs, act)
	return e
}

func (e *Entry) Placeholder(text string) *Entry {
	e.placeholder = text
	return e
}

func (e *Entry) Visible(v bool) *Entry {
	e.visibleFn = func(*EvalContext) bool { return v }
	return e
}

func (e *Entry) VisibleFn(fn func(*EvalContext) bool) *Entry {
	e.visibleFn = fn
	return e
}

func (e *Entry) Hidden(h ...bool) *Entry {
	v := true
	if len(h) > 0 {
		v = h[0]
	}
	return e.Visible(!v)
}

func (e *Entry) HiddenFn(fn func(*EvalContext) bool) *Entry {
	e.visibleFn = func(ec *EvalContext) bool { return !fn(ec) }
	return e
}

func (e *Entry) Badge() *Entry {
	e.badge = true
	return e
}

func (e *Entry) Copyable() *Entry {
	e.copyable = true
	return e
}

func (e *Entry) Color(color string) *Entry {
	e.colorFn = func(*EvalContext, any) string { return color }
	return e
}

func (e *Entry) ColorFn(fn func(ec *EvalContext, val any) string) *Entry {
	e.colorFn = fn
	return e
}

func (e *Entry) Icon(icon string) *Entry {
	e.iconFn = func(*EvalContext, any) string { return icon }
	return e
}

func (e *Entry) IconFn(fn func(ec *EvalContext, val any) string) *Entry {
	e.iconFn = fn
	return e
}

func (e *Entry) URLFn(fn func(ec *EvalContext, val any) string) *Entry {
	e.urlFn = fn
	return e
}

func (e *Entry) Tooltip(text string) *Entry {
	e.tooltipFn = func(*EvalContext, any) string { return text }
	return e
}

func (e *Entry) TooltipFn(fn func(ec *EvalContext, val any) string) *Entry {
	e.tooltipFn = fn
	return e
}

func (e *Entry) FormatStateUsing(fn func(ec *EvalContext, val any) string) *Entry {
	e.formatFn = fn
	return e
}

// Limit truncates the formatted display text to at most n runes with an ellipsis.
func (e *Entry) Limit(n int) *Entry {
	e.limit = n
	e.props["limit"] = n
	return e
}

// Words truncates the formatted display text to at most n words with an ellipsis.
func (e *Entry) Words(n int) *Entry {
	e.words = n
	e.props["words"] = n
	return e
}

// Since formats time.Time or date strings as human-readable relative time (e.g., "5 minutes ago").
func (e *Entry) Since() *Entry {
	e.props["since"] = true
	e.formatFn = func(_ *EvalContext, val any) string {
		t, ok := parseDateTime(val)
		if !ok {
			return fmt.Sprint(val)
		}
		return formatRelativeTime(t, time.Now())
	}
	return e
}

// Markdown marks the text entry for Markdown rendering on the frontend.
func (e *Entry) Markdown(enabled ...bool) *Entry {
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	e.props["markdown"] = v
	return e
}

// HTML marks the text entry as HTML and sanitizes its formatted output via SanitizeHTML.
func (e *Entry) HTML(enabled ...bool) *Entry {
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	e.html = v
	e.props["html"] = v
	return e
}

// ListWithLineBreaks renders multi-value slices separated by line breaks.
func (e *Entry) ListWithLineBreaks(enabled ...bool) *Entry {
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	e.props["list_with_line_breaks"] = v
	return e
}

// Bulleted renders multi-value slices as a bulleted list.
func (e *Entry) Bulleted(enabled ...bool) *Entry {
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	e.props["bulleted"] = v
	return e
}

// Numeric formats numbers with thousands grouping separators and optional decimalPlaces.
func (e *Entry) Numeric(decimalPlaces ...int) *Entry {
	e.props["numeric"] = true
	places := -1
	if len(decimalPlaces) > 0 && decimalPlaces[0] >= 0 {
		places = decimalPlaces[0]
		e.props["decimal_places"] = places
	}
	e.formatFn = func(_ *EvalContext, val any) string {
		n, ok := asFloat(val)
		if !ok {
			return fmt.Sprint(val)
		}
		return formatNumeric(n, places)
	}
	return e
}

// Weight configures font weight styling (e.g., "medium", "semibold", "bold").
func (e *Entry) Weight(w string) *Entry {
	e.props["weight"] = w
	return e
}

// Money formats integer minor units (e.g., cents/pence) with currency prefix.
func (e *Entry) Money(symbol string, divideBy float64) *Entry {
	if divideBy <= 0 {
		divideBy = 100
	}
	e.formatFn = func(_ *EvalContext, val any) string {
		n, ok := asFloat(val)
		if !ok {
			return fmt.Sprint(val)
		}
		return symbol + formatNumeric(n/divideBy, 2)
	}
	return e
}

// DateTime formats time.Time or RFC3339 strings using the supplied Go layout.
func (e *Entry) DateTime(layout string) *Entry {
	if layout == "" {
		layout = "02 Jan 2006 15:04"
	}
	e.formatFn = func(_ *EvalContext, val any) string {
		switch t := val.(type) {
		case time.Time:
			if t.IsZero() {
				return ""
			}
			return t.Format(layout)
		case string:
			if parsed, err := time.Parse(time.RFC3339, t); err == nil {
				return parsed.Format(layout)
			}
			return t
		default:
			return fmt.Sprint(val)
		}
	}
	return e
}

func (e *Entry) Boolean() *Entry {
	e.props["boolean"] = true
	e.iconFn = func(_ *EvalContext, val any) string {
		if b, ok := val.(bool); ok && b {
			return "heroicon-o-check-circle"
		}
		return "heroicon-o-x-circle"
	}
	e.colorFn = func(_ *EvalContext, val any) string {
		if b, ok := val.(bool); ok && b {
			return "success"
		}
		return "danger"
	}
	return e
}

func (e *Entry) Circular() *Entry {
	e.props["circular"] = true
	return e
}

func (e *Entry) Size(px int) *Entry {
	e.props["size"] = px
	return e
}

func (e *Entry) Stacked(enabled ...bool) *Entry {
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	e.props["stacked"] = v
	return e
}

func (e *Entry) LimitImages(n int) *Entry {
	e.props["limit_images"] = n
	return e
}

func (e *Entry) Ring(px int) *Entry {
	e.props["ring"] = px
	return e
}

func (e *Entry) DefaultImageURL(url string) *Entry {
	e.defaultImageURL = url
	e.props["default_image_url"] = url
	return e
}

func (e *Entry) Language(lang string) *Entry {
	e.props["language"] = lang
	return e
}

func (e *Entry) ColumnSpan(span wire.ResponsiveSpan) *Entry {
	s := span
	e.columnSpan = &s
	return e
}

func (e *Entry) ColumnSpanFull() *Entry {
	return e.ColumnSpan(wire.ResponsiveSpan{Default: 12})
}

func (e *Entry) Prop(key string, val any) *Entry {
	e.props[key] = val
	return e
}

func (e *Entry) Evaluate(ec *EvalContext) (wire.SchemaNode, error) {
	return e.evaluateWithPrefix(ec, "")
}

func (e *Entry) evaluateWithPrefix(ec *EvalContext, relPrefix string) (wire.SchemaNode, error) {
	effPath := prefixPathIfNeeded(relPrefix, e.path)

	label := e.label
	if e.labelFn != nil {
		label = e.labelFn(ec)
	}

	val := ec.Get(effPath)
	props := make(map[string]any, len(e.props)+12)
	for k, v := range e.props {
		props[k] = v
	}
	props["value"] = val

	if len(e.hintActs) > 0 {
		props["hint_actions"] = e.hintActs
	}
	if len(e.suffixActs) > 0 {
		props["suffix_actions"] = e.suffixActs
	}

	if e.kind == "repeatable_entry" {
		children, err := e.evaluateRepeatableItems(ec, effPath, val)
		if err != nil {
			return wire.SchemaNode{}, err
		}
		if e.tooltipFn != nil {
			if tip := e.tooltipFn(ec, val); tip != "" {
				props["tooltip"] = tip
			}
		}
		return wire.SchemaNode{
			ID:          e.id,
			Kind:        e.kind,
			Path:        effPath,
			Label:       label,
			HelperText:  e.helperText,
			Placeholder: e.placeholder,
			Visible:     e.IsVisible(ec),
			ColumnSpan:  e.columnSpan,
			Props:       props,
			Children:    children,
		}, nil
	}

	// Enum auto-detection for Label/Color/Icon when no explicit closure overrides.
	formatted := ""
	if e.formatFn != nil && val != nil {
		formatted = e.formatFn(ec, val)
	} else if hl, ok := val.(hasLabel); ok {
		formatted = hl.Label()
	} else if listItems, isList := sliceAsStrings(val); isList && (boolProp(e.props, "list_with_line_breaks") || boolProp(e.props, "bulleted")) {
		props["items"] = listItems
		formatted = strings.Join(listItems, "\n")
	} else if val != nil {
		formatted = fmt.Sprint(val)
	} else if e.kind == "image_entry" && e.defaultImageURL != "" {
		formatted = e.defaultImageURL
	} else if e.placeholder != "" {
		formatted = e.placeholder
	}

	if e.kind == "image_entry" && strings.TrimSpace(formatted) == "" && e.defaultImageURL != "" {
		formatted = e.defaultImageURL
	}

	if e.words > 0 && formatted != "" {
		fields := strings.Fields(formatted)
		if len(fields) > e.words {
			formatted = strings.Join(fields[:e.words], " ") + "..."
		}
	}
	if e.limit > 0 && formatted != "" {
		runes := []rune(formatted)
		if len(runes) > e.limit {
			formatted = string(runes[:e.limit]) + "..."
		}
	}
	if e.html {
		formatted = SanitizeHTML(formatted)
	}
	props["formatted"] = formatted

	if e.badge {
		props["badge"] = true
	}
	if e.copyable {
		props["copyable"] = true
	}

	if e.colorFn != nil {
		props["color"] = e.colorFn(ec, val)
	} else if hc, ok := val.(hasColor); ok {
		props["color"] = hc.Color()
	}

	if e.iconFn != nil {
		props["icon"] = e.iconFn(ec, val)
	} else if hi, ok := val.(hasIcon); ok {
		props["icon"] = hi.Icon()
	}

	if e.urlFn != nil {
		if u := e.urlFn(ec, val); u != "" {
			props["url"] = u
		}
	}

	if e.tooltipFn != nil {
		if tip := e.tooltipFn(ec, val); tip != "" {
			props["tooltip"] = tip
		}
	}

	children, err := evaluateNodesWithPrefix(e.children, ec, relPrefix)
	if err != nil {
		return wire.SchemaNode{}, err
	}

	return wire.SchemaNode{
		ID:          e.id,
		Kind:        e.kind,
		Path:        effPath,
		Label:       label,
		HelperText:  e.helperText,
		Placeholder: e.placeholder,
		Visible:     e.IsVisible(ec),
		ColumnSpan:  e.columnSpan,
		Props:       props,
		Children:    children,
	}, nil
}

type repeatableEntryItem struct {
	key  string
	data map[string]any
}

func (e *Entry) evaluateRepeatableItems(ec *EvalContext, effPath string, raw any) ([]wire.SchemaNode, error) {
	items := normalizeEntryItems(raw)
	if len(items) == 0 {
		return nil, nil
	}
	out := make([]wire.SchemaNode, 0, len(items))
	for _, it := range items {
		itemEC := NewEvalContext(ec.Ctx)
		itemEC.Operation = ec.Operation
		itemEC.PanelID = ec.PanelID
		itemEC.TenantID = ec.TenantID
		itemEC.UserID = ec.UserID
		itemEC.RecordKey = ec.RecordKey
		itemEC.Locale = ec.Locale
		itemEC.Record = ec.Record
		itemEC.UploadStager = ec.UploadStager
		itemEC.Parent = ec
		itemEC.State = it.data

		nodes, err := evaluateNodesWithPrefix(e.children, itemEC, "")
		if err != nil {
			return nil, err
		}
		itemPrefix := effPath + "." + it.key
		prefixed := make([]wire.SchemaNode, 0, len(nodes))
		for _, node := range nodes {
			prefixed = append(prefixed, prefixSchemaNode(node, itemPrefix, it.key))
		}
		out = append(out, wire.SchemaNode{
			ID:       e.id + "_item_" + it.key,
			Kind:     "repeatable_entry_item",
			Path:     itemPrefix,
			Visible:  true,
			Props:    map[string]any{"item_key": it.key},
			Children: prefixed,
		})
	}
	return out, nil
}

func normalizeEntryItems(raw any) []repeatableEntryItem {
	if raw == nil {
		return nil
	}
	switch v := raw.(type) {
	case map[string]any:
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		out := make([]repeatableEntryItem, 0, len(keys))
		for _, k := range keys {
			if m, ok := entryItemAsMap(v[k]); ok {
				out = append(out, repeatableEntryItem{key: k, data: m})
			}
		}
		return out
	case []any:
		out := make([]repeatableEntryItem, 0, len(v))
		for i, item := range v {
			if m, ok := entryItemAsMap(item); ok {
				out = append(out, repeatableEntryItem{key: strconv.Itoa(i), data: m})
			}
		}
		return out
	default:
		rv := reflect.ValueOf(raw)
		if rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array {
			out := make([]repeatableEntryItem, 0, rv.Len())
			for i := 0; i < rv.Len(); i++ {
				if m, ok := entryItemAsMap(rv.Index(i).Interface()); ok {
					out = append(out, repeatableEntryItem{key: strconv.Itoa(i), data: m})
				}
			}
			return out
		}
		return nil
	}
}

func entryItemAsMap(item any) (map[string]any, bool) {
	if item == nil {
		return nil, false
	}
	if m, ok := item.(map[string]any); ok {
		return m, true
	}
	rv := reflect.ValueOf(item)
	if rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return nil, false
		}
		rv = rv.Elem()
	}
	if rv.Kind() == reflect.Struct {
		out := make(map[string]any)
		extractStructToMap(rv, out)
		return out, true
	}
	return itemAsMap(item)
}

func extractStructToMap(rv reflect.Value, out map[string]any) {
	t := rv.Type()
	for i := 0; i < t.NumField(); i++ {
		sf := t.Field(i)
		if !sf.IsExported() {
			continue
		}
		fv := rv.Field(i)
		if sf.Anonymous {
			sub := fv
			if sub.Kind() == reflect.Pointer && !sub.IsNil() {
				sub = sub.Elem()
			}
			if sub.Kind() == reflect.Struct && sub.Type() != reflect.TypeOf(time.Time{}) {
				extractStructToMap(sub, out)
				continue
			}
		}
		key, skip := entryStructFieldKey(sf)
		if skip {
			continue
		}
		out[key] = fv.Interface()
	}
}

func entryStructFieldKey(sf reflect.StructField) (string, bool) {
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
	return camelToSnake(sf.Name), false
}

func camelToSnake(s string) string {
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

func sliceAsStrings(val any) ([]string, bool) {
	if val == nil {
		return nil, false
	}
	switch v := val.(type) {
	case []string:
		return append([]string(nil), v...), true
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if hl, ok := item.(hasLabel); ok {
				out = append(out, hl.Label())
			} else if item != nil {
				out = append(out, fmt.Sprint(item))
			}
		}
		return out, true
	default:
		rv := reflect.ValueOf(val)
		if rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array {
			out := make([]string, 0, rv.Len())
			for i := 0; i < rv.Len(); i++ {
				elem := rv.Index(i).Interface()
				if hl, ok := elem.(hasLabel); ok {
					out = append(out, hl.Label())
				} else if elem != nil {
					out = append(out, fmt.Sprint(elem))
				}
			}
			return out, true
		}
		return nil, false
	}
}

func boolProp(props map[string]any, key string) bool {
	v, _ := props[key].(bool)
	return v
}

func formatNumeric(n float64, decimalPlaces int) string {
	neg := n < 0
	absVal := math.Abs(n)
	raw := strconv.FormatFloat(absVal, 'f', decimalPlaces, 64)
	intPart, fracPart, hasFrac := strings.Cut(raw, ".")

	var grouped strings.Builder
	rem := len(intPart) % 3
	if rem > 0 {
		grouped.WriteString(intPart[:rem])
	}
	for i := rem; i < len(intPart); i += 3 {
		if grouped.Len() > 0 {
			grouped.WriteByte(',')
		}
		grouped.WriteString(intPart[i : i+3])
	}
	out := grouped.String()
	if hasFrac {
		out += "." + fracPart
	}
	if neg {
		return "-" + out
	}
	return out
}

func formatRelativeTime(t time.Time, now time.Time) string {
	diff := now.Sub(t)
	future := diff < 0
	if future {
		diff = -diff
	}
	var unit string
	switch {
	case diff < 5*time.Second:
		return "just now"
	case diff < time.Minute:
		secs := int(diff.Seconds())
		if secs == 1 {
			unit = "1 second"
		} else {
			unit = fmt.Sprintf("%d seconds", secs)
		}
	case diff < time.Hour:
		mins := int(diff.Minutes())
		if mins == 1 {
			unit = "1 minute"
		} else {
			unit = fmt.Sprintf("%d minutes", mins)
		}
	case diff < 24*time.Hour:
		hrs := int(diff.Hours())
		if hrs == 1 {
			unit = "1 hour"
		} else {
			unit = fmt.Sprintf("%d hours", hrs)
		}
	case diff < 30*24*time.Hour:
		days := int(diff.Hours() / 24)
		if days == 1 {
			unit = "1 day"
		} else {
			unit = fmt.Sprintf("%d days", days)
		}
	case diff < 365*24*time.Hour:
		months := int(diff.Hours() / (24 * 30))
		if months == 1 {
			unit = "1 month"
		} else {
			unit = fmt.Sprintf("%d months", months)
		}
	default:
		years := int(diff.Hours() / (24 * 365))
		if years == 1 {
			unit = "1 year"
		} else {
			unit = fmt.Sprintf("%d years", years)
		}
	}
	if future {
		return "in " + unit
	}
	return unit + " ago"
}

// --- Complete Filament v5 Infolist Entry Constructors ---

func TextEntry(path string) *Entry     { return newEntry("text_entry", path) }
func IconEntry(path string) *Entry     { return newEntry("icon_entry", path) }
func ImageEntry(path string) *Entry    { return newEntry("image_entry", path) }
func ColorEntry(path string) *Entry    { return newEntry("color_entry", path) }
func CodeEntry(path string) *Entry     { return newEntry("code_entry", path) }
func KeyValueEntry(path string) *Entry { return newEntry("key_value_entry", path) }

// RepeatableEntry renders a nested slice/map of read-only items using itemSchema.
func RepeatableEntry(path string, itemSchema ...Node) *Entry {
	e := newEntry("repeatable_entry", path)
	e.children = append(e.children, itemSchema...)
	return e
}

// CustomEntry renders a custom React/Vue component registered in createFilagoApp.
func CustomEntry(path, component string) *Entry {
	return newEntry("custom_entry", path).Prop("component", component)
}

// ViewEntry is a Filament-compatible alias for CustomEntry rendering a registered custom component.
func ViewEntry(path, component string) *Entry {
	return CustomEntry(path, component)
}
