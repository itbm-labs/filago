package table

import (
	"context"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/storage"

	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/wire"
)

type hasLabel interface{ Label() string }
type hasColor interface{ Color() string }
type hasIcon interface{ Icon() string }

// Column defines an immutable display, layout, or inline-editable table column.
type Column struct {
	key                string
	kind               string
	label              string
	sortable           bool
	searchable         bool
	toggleable         bool
	hiddenByDefault    bool
	copyable           bool
	badge              bool
	inlineEditable     bool
	align              string // "start" | "center" | "end"
	wrap               bool
	limitChars         int
	limitWords         int
	limitImages        int
	html               bool
	markdown           bool
	listWithLineBreaks bool
	bulleted           bool
	separator          string
	placeholder        string
	prefix             string
	suffix             string
	openURLInNewTab    bool
	defaultImageURL    string
	formatFn           func(record any, val any) string
	colorFn            func(record any, val any) string
	iconFn             func(record any, val any) string
	urlFn              func(record any, val any) string
	tooltipFn          func(record any, val any) string
	descFn             func(record any, val any) string
	descAboveFn        func(record any, val any) string
	descBelowFn        func(record any, val any) string
	options            []wire.SelectOption
	validateFn         func(record any, newVal any) error
	updateFn           func(record any, newVal any) error
	summaries          []*Summarizer
	relAgg             *data.RelationAggregate
	children           []*Column
	props              map[string]any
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
func (c *Column) Children() []*Column    { return c.children }

func (c *Column) isLayout() bool {
	return c.kind == "split" || c.kind == "stack" || c.kind == "panel"
}

// RelationAggregate returns a copy of the column's relationship aggregate config, if any.
func (c *Column) RelationAggregate() *data.RelationAggregate {
	if c == nil || c.relAgg == nil {
		return nil
	}
	cp := *c.relAgg
	return &cp
}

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

// --- Display Alignment, Wrapping, Text & Formatting Helpers ---

func (c *Column) AlignStart() *Column {
	c.align = "start"
	return c
}

func (c *Column) AlignCenter() *Column {
	c.align = "center"
	return c
}

func (c *Column) AlignEnd() *Column {
	c.align = "end"
	return c
}

func (c *Column) Wrap(v ...bool) *Column {
	c.wrap = true
	if len(v) > 0 {
		c.wrap = v[0]
	}
	return c
}

func (c *Column) Limit(chars int) *Column {
	c.limitChars = chars
	if chars > 0 {
		c.props["limit"] = chars
	}
	return c
}

func (c *Column) Words(n int) *Column {
	c.limitWords = n
	if n > 0 {
		c.props["words"] = n
	}
	return c
}

// Since formats a time.Time, *time.Time, or RFC3339 string as a relative human-readable offset.
func (c *Column) Since() *Column {
	c.props["since"] = true
	c.formatFn = func(_ any, val any) string {
		t, ok := parseCellTime(val)
		if !ok {
			if isEmptyCellValue(val) {
				return ""
			}
			return fmt.Sprint(val)
		}
		return formatSince(t, time.Now())
	}
	return c
}

// Markdown flags the column value to be rendered as Markdown on the frontend.
func (c *Column) Markdown() *Column {
	c.markdown = true
	c.props["markdown"] = true
	return c
}

// HTML flags the column value as HTML and strictly sanitizes it server-side via schema.SanitizeHTML.
func (c *Column) HTML() *Column {
	c.html = true
	c.props["html"] = true
	return c
}

// Numeric formats numeric values with thousands separators and the given decimal precision.
func (c *Column) Numeric(decimals int) *Column {
	if decimals < 0 {
		decimals = 0
	}
	c.props["numeric"] = true
	c.props["decimals"] = decimals
	c.formatFn = func(_ any, val any) string {
		if isEmptyCellValue(val) {
			return ""
		}
		return formatNumeric(val, decimals)
	}
	return c
}

func (c *Column) ListWithLineBreaks() *Column {
	c.listWithLineBreaks = true
	c.props["list_with_line_breaks"] = true
	return c
}

func (c *Column) Bulleted() *Column {
	c.bulleted = true
	c.props["bulleted"] = true
	return c
}

func (c *Column) Separator(sep string) *Column {
	c.separator = sep
	c.props["separator"] = sep
	return c
}

func (c *Column) Placeholder(text string) *Column {
	c.placeholder = text
	c.props["placeholder"] = text
	return c
}

func (c *Column) Prefix(s string) *Column {
	c.prefix = s
	c.props["prefix"] = s
	return c
}

func (c *Column) Suffix(s string) *Column {
	c.suffix = s
	c.props["suffix"] = s
	return c
}

func (c *Column) OpenURLInNewTab(v ...bool) *Column {
	val := true
	if len(v) > 0 {
		val = v[0]
	}
	c.openURLInNewTab = val
	if val {
		c.props["open_in_new_tab"] = true
	} else {
		delete(c.props, "open_in_new_tab")
	}
	return c
}

func (c *Column) DescriptionAbove(fn func(record any, val any) string) *Column {
	c.descAboveFn = fn
	return c
}

func (c *Column) DescriptionBelow(fn func(record any, val any) string) *Column {
	c.descBelowFn = fn
	return c
}

func (c *Column) Weight(w string) *Column {
	c.props["weight"] = w
	return c
}

// --- ImageColumn Helpers ---

func (c *Column) Square() *Column {
	c.props["square"] = true
	return c
}

func (c *Column) Size(px int) *Column {
	c.props["size"] = px
	return c
}

func (c *Column) Width(w string) *Column {
	c.props["width"] = w
	return c
}

func (c *Column) Height(h string) *Column {
	c.props["height"] = h
	return c
}

func (c *Column) Stacked() *Column {
	c.props["stacked"] = true
	return c
}

func (c *Column) Ring(n int) *Column {
	c.props["ring"] = n
	return c
}

func (c *Column) Overlap(n int) *Column {
	c.props["overlap"] = n
	return c
}

func (c *Column) LimitImages(n int) *Column {
	c.limitImages = n
	c.props["limit_images"] = n
	return c
}

func (c *Column) DefaultImageURL(url string) *Column {
	c.defaultImageURL = url
	c.props["default_image_url"] = url
	return c
}

func (c *Column) Disk(d string) *Column {
	c.props["disk"] = d
	return c
}

// --- Layout Column Modifiers ---

func (c *Column) Collapsible(v ...bool) *Column {
	val := true
	if len(v) > 0 {
		val = v[0]
	}
	c.props["collapsible"] = val
	return c
}

func (c *Column) Collapsed(v ...bool) *Column {
	val := true
	if len(v) > 0 {
		val = v[0]
	}
	c.props["collapsed"] = val
	return c
}

func (c *Column) FromBreakpoint(bp string) *Column {
	c.props["from"] = bp
	return c
}

func (c *Column) Space(n int) *Column {
	c.props["space"] = n
	return c
}

func (c *Column) Grow(v ...bool) *Column {
	val := true
	if len(v) > 0 {
		val = v[0]
	}
	c.props["grow"] = val
	return c
}

// --- Relationship Aggregate Column Methods ---

func (c *Column) Counts(relation string) *Column {
	relation = strings.TrimSpace(relation)
	if relation != "" {
		c.relAgg = &data.RelationAggregate{Relation: relation, Func: "count"}
		c.props["counts"] = relation
	}
	return c
}

func (c *Column) Exists(relation string) *Column {
	relation = strings.TrimSpace(relation)
	if relation != "" {
		c.relAgg = &data.RelationAggregate{Relation: relation, Func: "exists"}
		c.props["exists"] = relation
	}
	return c
}

func (c *Column) SumRelation(relation, column string) *Column {
	relation = strings.TrimSpace(relation)
	column = strings.TrimSpace(column)
	if relation != "" && column != "" {
		c.relAgg = &data.RelationAggregate{Relation: relation, Column: column, Func: "sum"}
		c.props["relation_aggregate"] = map[string]string{"func": "sum", "relation": relation, "column": column}
	}
	return c
}

func (c *Column) AvgRelation(relation, column string) *Column {
	relation = strings.TrimSpace(relation)
	column = strings.TrimSpace(column)
	if relation != "" && column != "" {
		c.relAgg = &data.RelationAggregate{Relation: relation, Column: column, Func: "avg"}
		c.props["relation_aggregate"] = map[string]string{"func": "avg", "relation": relation, "column": column}
	}
	return c
}

func (c *Column) MinRelation(relation, column string) *Column {
	relation = strings.TrimSpace(relation)
	column = strings.TrimSpace(column)
	if relation != "" && column != "" {
		c.relAgg = &data.RelationAggregate{Relation: relation, Column: column, Func: "min"}
		c.props["relation_aggregate"] = map[string]string{"func": "min", "relation": relation, "column": column}
	}
	return c
}

func (c *Column) MaxRelation(relation, column string) *Column {
	relation = strings.TrimSpace(relation)
	column = strings.TrimSpace(column)
	if relation != "" && column != "" {
		c.relAgg = &data.RelationAggregate{Relation: relation, Column: column, Func: "max"}
		c.props["relation_aggregate"] = map[string]string{"func": "max", "relation": relation, "column": column}
	}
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

func (c *Column) resolveVisible(hiddenColumns map[string]bool) bool {
	visible := !c.hiddenByDefault
	if hiddenColumns != nil {
		if hidden, explicit := hiddenColumns[c.key]; explicit && c.toggleable {
			visible = !hidden
		}
	}
	return visible
}

func (c *Column) toWire(visible bool, hiddenColumns map[string]bool, hiddenOut *[]string) wire.TableColumn {
	var props map[string]any
	if len(c.props) > 0 {
		props = make(map[string]any, len(c.props))
		for k, v := range c.props {
			props[k] = v
		}
	}
	var children []wire.TableColumn
	if len(c.children) > 0 {
		children = make([]wire.TableColumn, 0, len(c.children))
		for _, child := range c.children {
			if child == nil {
				continue
			}
			childVisible := child.resolveVisible(hiddenColumns)
			if !childVisible && hiddenOut != nil {
				*hiddenOut = append(*hiddenOut, child.key)
			}
			children = append(children, child.toWire(childVisible, hiddenColumns, hiddenOut))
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
		Align:      c.align,
		Wrap:       c.wrap,
		Props:      props,
		Children:   children,
	}
}

func (c *Column) evaluateCell(ctx context.Context, record any) wire.CellValue {
	val, _ := data.ReadPath(record, c.key)
	cell := wire.CellValue{Value: val}
	setExtra := func(k string, v any) {
		if cell.Extra == nil {
			cell.Extra = make(map[string]any)
		}
		cell.Extra[k] = v
	}

	isEmpty := isEmptyCellValue(val)
	formatted := ""
	if c.formatFn != nil {
		formatted = c.formatFn(record, val)
	} else if !isEmpty && (c.separator != "" || c.listWithLineBreaks || c.bulleted) {
		items, isList := extractCellList(val, c.separator)
		if isList {
			if len(items) > 0 {
				setExtra("items", items)
				switch {
				case c.bulleted:
					bulleted := make([]string, len(items))
					for i, item := range items {
						bulleted[i] = "• " + item
					}
					formatted = strings.Join(bulleted, "\n")
				case c.listWithLineBreaks:
					formatted = strings.Join(items, "\n")
				case c.separator != "":
					formatted = strings.Join(items, c.separator)
				}
			}
		} else if hl, ok := val.(hasLabel); ok {
			formatted = hl.Label()
		} else {
			formatted = fmt.Sprint(val)
		}
	} else if hl, ok := val.(hasLabel); ok {
		formatted = hl.Label()
	} else if !isEmpty {
		formatted = fmt.Sprint(val)
	}

	// Image list overflow metadata and Disk URL resolution for ImageColumn.
	if c.kind == "image" && !isEmpty {
		diskName, _ := c.props["disk"].(string)
		if imgs, isSlice := extractSliceStrings(val); isSlice && len(imgs) > 0 {
			if diskName != "" {
				resolved := make([]string, len(imgs))
				for i, p := range imgs {
					resolved[i] = resolveDiskImageURL(ctx, diskName, p)
				}
				imgs = resolved
			}
			if c.limitImages > 0 && len(imgs) > c.limitImages {
				setExtra("images", imgs[:c.limitImages])
				setExtra("remaining_count", len(imgs)-c.limitImages)
			} else {
				setExtra("images", imgs)
			}
			if len(imgs) > 0 && c.formatFn == nil {
				formatted = imgs[0]
			}
		} else if diskName != "" && formatted != "" && c.formatFn == nil {
			formatted = resolveDiskImageURL(ctx, diskName, formatted)
		}
	}

	if formatted != "" {
		if c.limitWords > 0 {
			words := strings.Fields(formatted)
			if len(words) > c.limitWords {
				formatted = strings.Join(words[:c.limitWords], " ") + "..."
			}
		}
		if c.limitChars > 0 {
			runes := []rune(formatted)
			if len(runes) > c.limitChars {
				formatted = string(runes[:c.limitChars]) + "..."
			}
		}
	}

	if c.html && formatted != "" {
		formatted = schema.SanitizeHTML(formatted)
	}

	if formatted == "" {
		if c.placeholder != "" {
			formatted = c.placeholder
		} else if c.kind == "image" && c.defaultImageURL != "" {
			formatted = c.defaultImageURL
		}
	} else if c.prefix != "" || c.suffix != "" {
		formatted = c.prefix + formatted + c.suffix
	}
	cell.Formatted = formatted

	if c.colorFn != nil {
		cell.BadgeColor = c.colorFn(record, val)
	} else if hc, ok := val.(hasColor); ok {
		cell.BadgeColor = hc.Color()
	} else if len(c.options) > 0 && !isEmpty {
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
	if c.openURLInNewTab && cell.URL != "" {
		cell.OpenInNewTab = true
	}
	if c.tooltipFn != nil {
		cell.Tooltip = c.tooltipFn(record, val)
	}
	if c.descFn != nil {
		cell.Description = c.descFn(record, val)
	}
	if c.descAboveFn != nil {
		cell.DescriptionAbove = c.descAboveFn(record, val)
	}
	if c.descBelowFn != nil {
		cell.DescriptionBelow = c.descBelowFn(record, val)
	}

	return cell
}

func resolveDiskImageURL(ctx context.Context, diskName, raw string) (resolved string) {
	resolved = raw
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" ||
		strings.HasPrefix(trimmed, "http://") ||
		strings.HasPrefix(trimmed, "https://") ||
		strings.HasPrefix(trimmed, "data:") ||
		strings.HasPrefix(trimmed, "/") {
		return raw
	}
	if ctx == nil {
		return raw
	}
	defer func() {
		if recover() != nil {
			resolved = raw
		}
	}()
	disk := storage.Use(diskName)
	if disk == nil {
		return raw
	}
	if link, err := disk.URL(ctx, trimmed); err == nil && link != "" {
		return link
	}
	return raw
}

func isEmptyCellValue(val any) bool {
	if val == nil {
		return true
	}
	switch v := val.(type) {
	case string:
		return v == ""
	case time.Time:
		return v.IsZero()
	case *time.Time:
		return v == nil || v.IsZero()
	}
	rv := reflect.ValueOf(val)
	switch rv.Kind() {
	case reflect.Pointer, reflect.Interface:
		return rv.IsNil()
	case reflect.Slice, reflect.Map:
		return rv.IsNil() || rv.Len() == 0
	}
	return false
}

func extractSliceStrings(val any) ([]string, bool) {
	if val == nil {
		return nil, false
	}
	rv := reflect.ValueOf(val)
	if rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array {
		return nil, false
	}
	items := make([]string, 0, rv.Len())
	for i := 0; i < rv.Len(); i++ {
		elem := rv.Index(i).Interface()
		if elem == nil {
			continue
		}
		var s string
		if hl, ok := elem.(hasLabel); ok {
			s = hl.Label()
		} else {
			s = fmt.Sprint(elem)
		}
		if s != "" {
			items = append(items, s)
		}
	}
	return items, true
}

func extractCellList(val any, sep string) ([]string, bool) {
	if items, ok := extractSliceStrings(val); ok {
		return items, true
	}
	if s, ok := val.(string); ok && sep != "" {
		rawParts := strings.Split(s, sep)
		items := make([]string, 0, len(rawParts))
		for _, p := range rawParts {
			p = strings.TrimSpace(p)
			if p != "" {
				items = append(items, p)
			}
		}
		return items, true
	}
	return nil, false
}

func parseCellTime(val any) (time.Time, bool) {
	switch t := val.(type) {
	case time.Time:
		if t.IsZero() {
			return time.Time{}, false
		}
		return t, true
	case *time.Time:
		if t == nil || t.IsZero() {
			return time.Time{}, false
		}
		return *t, true
	case string:
		s := strings.TrimSpace(t)
		if s == "" {
			return time.Time{}, false
		}
		for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05", "2006-01-02"} {
			if parsed, err := time.Parse(layout, s); err == nil {
				return parsed, true
			}
		}
	}
	return time.Time{}, false
}

func formatSince(t time.Time, now time.Time) string {
	diff := now.Sub(t)
	future := false
	if diff < 0 {
		future = true
		diff = -diff
	}
	if diff < 5*time.Second {
		return "just now"
	}
	plural := func(n int, unit string) string {
		if n == 1 {
			return "1 " + unit
		}
		return fmt.Sprintf("%d %ss", n, unit)
	}
	var label string
	switch {
	case diff < time.Minute:
		label = plural(int(diff.Seconds()), "second")
	case diff < time.Hour:
		label = plural(int(diff.Minutes()), "minute")
	case diff < 24*time.Hour:
		label = plural(int(diff.Hours()), "hour")
	case diff < 7*24*time.Hour:
		label = plural(int(diff.Hours()/24), "day")
	case diff < 30*24*time.Hour:
		label = plural(int(diff.Hours()/(24*7)), "week")
	case diff < 365*24*time.Hour:
		label = plural(int(diff.Hours()/(24*30)), "month")
	default:
		label = plural(int(diff.Hours()/(24*365)), "year")
	}
	if future {
		return "in " + label
	}
	return label + " ago"
}

func formatNumeric(val any, decimals int) string {
	var f float64
	switch n := val.(type) {
	case float64:
		f = n
	case float32:
		f = float64(n)
	case int:
		f = float64(n)
	case int8:
		f = float64(n)
	case int16:
		f = float64(n)
	case int32:
		f = float64(n)
	case int64:
		f = float64(n)
	case uint:
		f = float64(n)
	case uint8:
		f = float64(n)
	case uint16:
		f = float64(n)
	case uint32:
		f = float64(n)
	case uint64:
		f = float64(n)
	default:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(fmt.Sprint(val)), 64)
		if err != nil {
			return fmt.Sprint(val)
		}
		f = parsed
	}
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return fmt.Sprint(val)
	}
	neg := f < 0
	if neg {
		f = -f
	}
	raw := fmt.Sprintf("%.*f", decimals, f)
	formatted := formatCommas(raw)
	if neg && strings.Trim(raw, "0.") != "" {
		return "-" + formatted
	}
	return formatted
}

// --- Display Column Constructors ---

func TextColumn(key string) *Column  { return newColumn("text", key) }
func IconColumn(key string) *Column  { return newColumn("icon", key) }
func ImageColumn(key string) *Column { return newColumn("image", key) }
func ColorColumn(key string) *Column { return newColumn("color", key) }

func CustomColumn(key, component string) *Column {
	return newColumn("custom", key).Prop("component", component)
}

// --- Layout Column Constructors (CardGrid & Collapsible Row Panels) ---

// SplitColumns arranges child columns side-by-side in a split flex layout.
func SplitColumns(key string, cols ...*Column) *Column {
	c := newColumn("split", key)
	c.toggleable = false
	for _, child := range cols {
		if child != nil {
			c.children = append(c.children, child)
		}
	}
	return c
}

// StackColumns stacks child columns vertically inside a cell or card section.
func StackColumns(key string, cols ...*Column) *Column {
	c := newColumn("stack", key)
	c.toggleable = false
	for _, child := range cols {
		if child != nil {
			c.children = append(c.children, child)
		}
	}
	return c
}

// PanelColumn renders child columns inside a collapsible detail panel.
func PanelColumn(key string, cols ...*Column) *Column {
	c := newColumn("panel", key)
	c.toggleable = false
	c.props["collapsible"] = true
	for _, child := range cols {
		if child != nil {
			c.children = append(c.children, child)
		}
	}
	return c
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
