package schema

import (
	"fmt"
	"time"

	"github.com/itbm-labs/filago/wire"
)

// Entry implements immutable Filament v5 Infolist display components as native schema.Nodes,
// usable on View pages, Modals, or mixed directly alongside editable Form fields.
type Entry struct {
	id          string
	kind        string
	path        string
	label       string
	labelFn     func(*EvalContext) string
	placeholder string
	visibleFn   func(*EvalContext) bool
	formatFn    func(ec *EvalContext, val any) string
	colorFn     func(ec *EvalContext, val any) string
	iconFn      func(ec *EvalContext, val any) string
	urlFn       func(ec *EvalContext, val any) string
	badge       bool
	copyable    bool
	columnSpan  *wire.ResponsiveSpan
	props       map[string]any
	children    []Node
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

func (e *Entry) FormatStateUsing(fn func(ec *EvalContext, val any) string) *Entry {
	e.formatFn = fn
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
		return fmt.Sprintf("%s%.2f", symbol, n/divideBy)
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

func (e *Entry) Language(lang string) *Entry {
	e.props["language"] = lang
	return e
}

func (e *Entry) ColumnSpan(span wire.ResponsiveSpan) *Entry {
	s := span
	e.columnSpan = &s
	return e
}

func (e *Entry) Prop(key string, val any) *Entry {
	e.props[key] = val
	return e
}

func (e *Entry) Evaluate(ec *EvalContext) (wire.SchemaNode, error) {
	label := e.label
	if e.labelFn != nil {
		label = e.labelFn(ec)
	}

	val := ec.Get(e.path)
	props := make(map[string]any, len(e.props)+8)
	for k, v := range e.props {
		props[k] = v
	}
	props["value"] = val

	// Enum auto-detection for Label/Color/Icon when no explicit closure overrides.
	formatted := ""
	if e.formatFn != nil && val != nil {
		formatted = e.formatFn(ec, val)
	} else if hl, ok := val.(hasLabel); ok {
		formatted = hl.Label()
	} else if val != nil {
		formatted = fmt.Sprint(val)
	} else if e.placeholder != "" {
		formatted = e.placeholder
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

	children, err := evaluateNodes(e.children, ec)
	if err != nil {
		return wire.SchemaNode{}, err
	}

	return wire.SchemaNode{
		ID:          e.id,
		Kind:        e.kind,
		Path:        e.path,
		Label:       label,
		Placeholder: e.placeholder,
		Visible:     e.IsVisible(ec),
		ColumnSpan:  e.columnSpan,
		Props:       props,
		Children:    children,
	}, nil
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
