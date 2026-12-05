package table

import (
	"fmt"
	"strings"
	"time"

	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/wire"
)

type hasLabel interface{ Label() string }
type hasColor interface{ Color() string }
type hasIcon interface{ Icon() string }

// Column defines an immutable display or inline-editable table column.
type Column struct {
	key             string
	kind            string
	label           string
	sortable        bool
	searchable      bool
	toggleable      bool
	hiddenByDefault bool
	copyable        bool
	badge           bool
	inlineEditable  bool
	formatFn        func(record any, val any) string
	colorFn         func(record any, val any) string
	iconFn          func(record any, val any) string
	urlFn           func(record any, val any) string
	tooltipFn       func(record any, val any) string
	descFn          func(record any, val any) string
	options         []wire.SelectOption
	validateFn      func(record any, newVal any) error
	updateFn        func(record any, newVal any) error
	summaries       []*Summarizer
	props           map[string]any
}

func newColumn(kind, key string) *Column {
	return &Column{
		key:        key,
		kind:       kind,
		label:      humanizeKey(key),
		toggleable: true,
		props:      make(map[string]any),
	}
}

func humanizeKey(key string) string {
	parts := strings.Split(key, ".")
	words := strings.Split(parts[len(parts)-1], "_")
	for i, w := range words {
		if len(w) > 0 {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(words, " ")
}

func (c *Column) Key() string            { return c.key }
func (c *Column) Kind() string           { return c.kind }
func (c *Column) IsSortable() bool       { return c.sortable }
func (c *Column) IsSearchable() bool     { return c.searchable }
func (c *Column) IsInlineEditable() bool { return c.inlineEditable }

func (c *Column) Label(label string) *Column {
	c.label = label
	return c
}

func (c *Column) Sortable(v ...bool) *Column {
	c.sortable = true
	if len(v) > 0 {
		c.sortable = v[0]
	}
	return c
}

func (c *Column) Searchable(v ...bool) *Column {
	c.searchable = true
	if len(v) > 0 {
		c.searchable = v[0]
	}
	return c
}

func (c *Column) Toggleable(v ...bool) *Column {
	c.toggleable = true
	if len(v) > 0 {
		c.toggleable = v[0]
	}
	return c
}

func (c *Column) HiddenByDefault() *Column {
	c.toggleable = true
	c.hiddenByDefault = true
	return c
}

func (c *Column) Copyable() *Column {
	c.copyable = true
	return c
}

func (c *Column) Badge() *Column {
	c.badge = true
	c.props["badge"] = true
	return c
}

func (c *Column) Color(color string) *Column {
	c.colorFn = func(any, any) string { return color }
	return c
}

func (c *Column) ColorFn(fn func(record any, val any) string) *Column {
	c.colorFn = fn
	return c
}

func (c *Column) Icon(icon string) *Column {
	c.iconFn = func(any, any) string { return icon }
	return c
}

func (c *Column) IconFn(fn func(record any, val any) string) *Column {
	c.iconFn = fn
	return c
}

func (c *Column) URLFn(fn func(record any, val any) string) *Column {
	c.urlFn = fn
	return c
}

func (c *Column) TooltipFn(fn func(record any, val any) string) *Column {
	c.tooltipFn = fn
	return c
}

func (c *Column) DescriptionFn(fn func(record any, val any) string) *Column {
	c.descFn = fn
	return c
}

func (c *Column) FormatStateUsing(fn func(record any, val any) string) *Column {
	c.formatFn = fn
	return c
}

func (c *Column) Money(symbol string, divideBy float64) *Column {
	if divideBy <= 0 {
		divideBy = 100
	}
	c.formatFn = func(_ any, val any) string {
		if val == nil {
			return ""
		}
		return formatMoney(symbol, val, divideBy)
	}
	return c
}

func (c *Column) DateTime(layout string) *Column {
	if layout == "" {
		layout = "02 Jan 2006 15:04"
	}
	c.formatFn = func(_ any, val any) string {
		switch t := val.(type) {
		case time.Time:
			if t.IsZero() {
				return ""
			}
			return t.Format(layout)
		case *time.Time:
			if t == nil || t.IsZero() {
				return ""
			}
			return t.Format(layout)
		default:
			return fmt.Sprint(val)
		}
	}
	return c
}

func (c *Column) Boolean() *Column {
	c.props["boolean"] = true
	c.iconFn = func(_ any, val any) string {
		if b, ok := val.(bool); ok && b {
			return "heroicon-o-check-circle"
		}
		return "heroicon-o-x-circle"
	}
	c.colorFn = func(_ any, val any) string {
		if b, ok := val.(bool); ok && b {
			return "success"
		}
		return "danger"
	}
	return c
}

func (c *Column) Circular() *Column {
	c.props["circular"] = true
	return c
}

func (c *Column) Options(opts ...wire.SelectOption) *Column {
	c.options = append([]wire.SelectOption(nil), opts...)
	c.props["options"] = c.options
	return c
}

// ValidateCell registers a domain validation hook run on PATCH /_table/cell before persistence.
func (c *Column) ValidateCell(fn func(record any, newVal any) error) *Column {
	c.validateFn = fn
	return c
}

// UpdateCell registers a custom mutation hook run on PATCH /_table/cell.
// If unset, data.WritePath(&record, column.Key(), newVal) is applied automatically.
func (c *Column) UpdateCell(fn func(record any, newVal any) error) *Column {
	c.updateFn = fn
	return c
}

// Summarize attaches one or more Summarizer definitions (Sum, Average, Count, Range).
func (c *Column) Summarize(s ...*Summarizer) *Column {
	c.summaries = append(c.summaries, s...)
	return c
}

func (c *Column) Prop(key string, val any) *Column {
	c.props[key] = val
	return c
}

func (c *Column) toWire(visible bool) wire.TableColumn {
	var props map[string]any
	if len(c.props) > 0 {
		props = make(map[string]any, len(c.props))
		for k, v := range c.props {
			props[k] = v
		}
	}
	return wire.TableColumn{
		Key:        c.key,
		Kind:       c.kind,
		Label:      c.label,
		Sortable:   c.sortable,
		Toggleable: c.toggleable,
		Visible:    visible,
		Copyable:   c.copyable,
		Props:      props,
	}
}

func (c *Column) evaluateCell(record any) wire.CellValue {
	val, _ := data.ReadPath(record, c.key)
	cell := wire.CellValue{Value: val}

	if c.formatFn != nil {
		cell.Formatted = c.formatFn(record, val)
	} else if hl, ok := val.(hasLabel); ok {
		cell.Formatted = hl.Label()
	} else if val != nil {
		cell.Formatted = fmt.Sprint(val)
	}

	if c.colorFn != nil {
		cell.BadgeColor = c.colorFn(record, val)
	} else if hc, ok := val.(hasColor); ok {
		cell.BadgeColor = hc.Color()
	} else if len(c.options) > 0 && val != nil {
		s := fmt.Sprint(val)
		for _, opt := range c.options {
			if opt.Value == s && opt.Color != "" {
				cell.BadgeColor = opt.Color
				break
			}
		}
	}

	if c.iconFn != nil {
		cell.Icon = c.iconFn(record, val)
	} else if hi, ok := val.(hasIcon); ok {
		cell.Icon = hi.Icon()
	}
	if c.urlFn != nil {
		cell.URL = c.urlFn(record, val)
	}
	if c.tooltipFn != nil {
		cell.Tooltip = c.tooltipFn(record, val)
	}
	if c.descFn != nil {
		cell.Description = c.descFn(record, val)
	}

	return cell
}

// --- Display Column Constructors ---

func TextColumn(key string) *Column  { return newColumn("text", key) }
func IconColumn(key string) *Column  { return newColumn("icon", key) }
func ImageColumn(key string) *Column { return newColumn("image", key) }
func ColorColumn(key string) *Column { return newColumn("color", key) }

func CustomColumn(key, component string) *Column {
	return newColumn("custom", key).Prop("component", component)
}

// --- Inline Editable Column Constructors ---

func SelectColumn(key string) *Column {
	c := newColumn("select_inline", key)
	c.inlineEditable = true
	return c
}

func ToggleColumn(key string) *Column {
	c := newColumn("toggle_inline", key)
	c.inlineEditable = true
	return c
}

func TextInputColumn(key string) *Column {
	c := newColumn("text_input_inline", key)
	c.inlineEditable = true
	return c
}

func CheckboxColumn(key string) *Column {
	c := newColumn("checkbox_inline", key)
	c.inlineEditable = true
	return c
}
