package schema

import (
	"reflect"
	"strings"
	"time"

	"github.com/itbm-labs/filago/internal/convert"
	"github.com/itbm-labs/filago/internal/naming"
	"github.com/itbm-labs/filago/internal/optional"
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
		label: naming.HumanizePath(path),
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
	return e.Visible(!optional.Bool(h))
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
	e.formatFn = func(ec *EvalContext, val any) string {
		t, ok := convert.Time(val)
		if !ok {
			return convert.Display(val)
		}
		text, params := convert.RelativeTime(t, time.Now())
		return ec.Text(text, params)
	}
	return e
}

// Markdown marks the text entry for Markdown rendering on the frontend.
func (e *Entry) Markdown(enabled ...bool) *Entry {
	e.props["markdown"] = optional.Bool(enabled)
	return e
}

// HTML marks the text entry as HTML and sanitizes its formatted output via SanitizeHTML.
func (e *Entry) HTML(enabled ...bool) *Entry {
	e.html = optional.Bool(enabled)
	e.props["html"] = e.html
	return e
}

// ListWithLineBreaks renders multi-value slices separated by line breaks.
func (e *Entry) ListWithLineBreaks(enabled ...bool) *Entry {
	e.props["list_with_line_breaks"] = optional.Bool(enabled)
	return e
}

// Bulleted renders multi-value slices as a bulleted list.
func (e *Entry) Bulleted(enabled ...bool) *Entry {
	e.props["bulleted"] = optional.Bool(enabled)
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
		n, ok := convert.Float(val)
		if !ok {
			return convert.Display(val)
		}
		return convert.FormatNumber(n, places)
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
		n, ok := convert.Float(val)
		if !ok {
			return convert.Display(val)
		}
		return convert.FormatMoney(symbol, n, divideBy)
	}
	return e
}

// DateTime formats time.Time, *time.Time, or date strings using the supplied Go layout.
// Strings that are not a recognized date are shown unchanged.
func (e *Entry) DateTime(layout string) *Entry {
	if layout == "" {
		layout = "02 Jan 2006 15:04"
	}
	e.formatFn = func(_ *EvalContext, val any) string {
		if t, ok := convert.Time(val); ok {
			return t.Format(layout)
		}
		switch val.(type) {
		case nil, time.Time, *time.Time:
			return ""
		default:
			return convert.Display(val)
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
	e.props["stacked"] = optional.Bool(enabled)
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
	e.columnSpan = &span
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

	label := ec.Text(e.label)
	if e.labelFn != nil {
		label = e.labelFn(ec)
	}

	node := wire.SchemaNode{ID: e.id, Kind: e.kind, Path: effPath, Label: label, ColumnSpan: e.columnSpan}

	// The value of a hidden entry stays on the server, because visibility can depend on
	// the permissions of the user.
	if ec.concealed || !e.IsVisible(ec) {
		return node, nil
	}

	val := ec.Get(effPath)
	props := ec.nodeProps(e.props)
	ec.addActions(props, "hint_actions", e.hintActs)
	ec.addActions(props, "suffix_actions", e.suffixActs)
	if e.tooltipFn != nil {
		if tip := ec.Text(e.tooltipFn(ec, val)); tip != "" {
			props["tooltip"] = tip
		}
	}

	var err error
	if e.kind == "repeatable_entry" {
		node.Children, err = e.evaluateItems(ec, effPath, val)
	} else {
		e.evaluateValue(ec, val, props)
		node.Children, err = evaluateNodes(e.children, ec, relPrefix)
	}
	if err != nil {
		return wire.SchemaNode{}, err
	}
	node.HelperText = ec.Text(e.helperText)
	node.Placeholder = ec.Text(e.placeholder)
	node.Visible = true
	node.Props = props
	return node, nil
}

// evaluateValue adds the text of val, and the properties that depend on val, to props.
func (e *Entry) evaluateValue(ec *EvalContext, val any, props map[string]any) {
	switch e.kind {
	case "icon_entry", "image_entry", "key_value_entry", "custom_entry":
		// The other entries show only the text, which FormatStateUsing can make safe to show.
		props["value"] = val
	}

	formatted := e.formattedText(ec, val, props)
	if strings.TrimSpace(formatted) == "" {
		formatted = ec.Text(e.placeholder)
		if e.kind == "image_entry" {
			formatted = e.defaultImageURL
		}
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
	} else if enum, ok := val.(hasColor); ok {
		props["color"] = enum.Color()
	}
	if e.iconFn != nil {
		props["icon"] = e.iconFn(ec, val)
	} else if enum, ok := val.(hasIcon); ok {
		props["icon"] = enum.Icon()
	}
	if e.urlFn != nil {
		if url := SafeURL(e.urlFn(ec, val)); url != "" {
			props["url"] = url
		}
	}
}

func (e *Entry) formattedText(ec *EvalContext, val any, props map[string]any) string {
	if val == nil {
		return ""
	}
	var formatted string
	items, isList := convert.Labels(val)
	switch {
	case e.formatFn != nil:
		formatted = e.formatFn(ec, val)
	case isList && (props["list_with_line_breaks"] == true || props["bulleted"] == true):
		props["items"] = items
		formatted = strings.Join(items, "\n")
	case isList:
		formatted = strings.Join(items, ", ")
	default:
		formatted = convert.Display(val)
		if enum, ok := val.(hasLabel); ok {
			formatted = ec.Text(enum.Label())
		}
	}

	if words := strings.Fields(formatted); e.words > 0 && len(words) > e.words {
		formatted = strings.Join(words[:e.words], " ") + "..."
	}
	if runes := []rune(formatted); e.limit > 0 && len(runes) > e.limit {
		formatted = string(runes[:e.limit]) + "..."
	}
	if e.html {
		formatted = SanitizeHTML(formatted)
	}
	return formatted
}

// evaluateItems returns a node for each item of a repeatable entry.
func (e *Entry) evaluateItems(ec *EvalContext, path string, value any) ([]wire.SchemaNode, error) {
	var out []wire.SchemaNode
	for key, item := range eachItem(value, entryItemAsMap) {
		itemPath := path + "." + key
		nodes, err := evaluateNodes(e.children, ec.itemContext(item, path, itemPath), "")
		if err != nil {
			return nil, err
		}
		for i := range nodes {
			nodes[i] = prefixSchemaNode(nodes[i], itemPath, key)
		}
		out = append(out, wire.SchemaNode{
			ID:       e.id + "_item_" + key,
			Kind:     "repeatable_entry_item",
			Path:     itemPath,
			Visible:  true,
			Props:    map[string]any{"item_key": key},
			Children: nodes,
		})
	}
	return out, nil
}

// entryItemAsMap returns the state of one item. It reads the fields of a struct with the
// names that the fields of a record have, and keeps their Go types.
func entryItemAsMap(item any) (map[string]any, bool) {
	rv := reflect.Indirect(reflect.ValueOf(item))
	if rv.IsValid() && rv.Kind() == reflect.Struct {
		out := make(map[string]any, rv.NumField())
		structToMap(rv, out)
		return out, true
	}
	return itemAsMap(item)
}

func structToMap(rv reflect.Value, out map[string]any) {
	for i := range rv.NumField() {
		field := rv.Type().Field(i)
		if !field.IsExported() {
			continue
		}
		if field.Anonymous {
			embedded := reflect.Indirect(rv.Field(i))
			if embedded.IsValid() && embedded.Kind() == reflect.Struct && embedded.Type() != reflect.TypeFor[time.Time]() {
				structToMap(embedded, out)
				continue
			}
		}
		if key, ok := naming.FieldPath(field); ok {
			out[key] = rv.Field(i).Interface()
		}
	}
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
