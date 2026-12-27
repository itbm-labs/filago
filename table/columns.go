package table

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"time"

	"go.laravel.com/storage"

	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/internal/convert"
	"github.com/itbm-labs/filago/internal/naming"
	"github.com/itbm-labs/filago/internal/optional"
	"github.com/itbm-labs/filago/internal/report"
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
	since              bool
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
		label:      naming.HumanizePath(key),
		toggleable: true,
		props:      make(map[string]any),
	}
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
	c.sortable = optional.Bool(v)
	return c
}

func (c *Column) Searchable(v ...bool) *Column {
	c.searchable = optional.Bool(v)
	return c
}

func (c *Column) Toggleable(v ...bool) *Column {
	c.toggleable = optional.Bool(v)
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
		return formatMoney(symbol, val, divideBy)
	}
	return c
}

func (c *Column) DateTime(layout string) *Column {
	if layout == "" {
		layout = "02 Jan 2006 15:04"
	}
	c.formatFn = func(_ any, val any) string {
		if t, ok := convert.Time(val); ok {
			return t.Format(layout)
		}
		switch val.(type) {
		case time.Time, *time.Time:
			return ""
		default:
			return convert.Display(val)
		}
	}
	return c
}

func (c *Column) Boolean() *Column {
	c.props["boolean"] = true
	c.iconFn = func(_ any, val any) string {
		if val == true {
			return "heroicon-o-check-circle"
		}
		return "heroicon-o-x-circle"
	}
	c.colorFn = func(_ any, val any) string {
		if val == true {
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
	c.wrap = optional.Bool(v)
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
	c.since = true
	c.props["since"] = true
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
	decimals = max(decimals, 0)
	c.props["numeric"] = true
	c.props["decimals"] = decimals
	c.formatFn = func(_ any, val any) string {
		if n, ok := convert.Float(val); ok {
			return convert.FormatNumber(n, decimals)
		}
		return convert.Display(val)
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
	c.openURLInNewTab = optional.Bool(v)
	c.props["open_in_new_tab"] = c.openURLInNewTab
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
	c.props["collapsible"] = optional.Bool(v)
	return c
}

func (c *Column) Collapsed(v ...bool) *Column {
	c.props["collapsed"] = optional.Bool(v)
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
	c.props["grow"] = optional.Bool(v)
	return c
}

// --- Relationship Aggregate Column Methods ---

// Counts shows the number of related records.
func (c *Column) Counts(relation string) *Column { return c.aggregateRelation("count", relation, "") }

// Exists shows whether there is a related record.
func (c *Column) Exists(relation string) *Column { return c.aggregateRelation("exists", relation, "") }

// SumRelation shows the sum of column in the related records.
func (c *Column) SumRelation(relation, column string) *Column {
	return c.aggregateRelation("sum", relation, column)
}

// AvgRelation shows the average of column in the related records.
func (c *Column) AvgRelation(relation, column string) *Column {
	return c.aggregateRelation("avg", relation, column)
}

// MinRelation shows the lowest value of column in the related records.
func (c *Column) MinRelation(relation, column string) *Column {
	return c.aggregateRelation("min", relation, column)
}

// MaxRelation shows the highest value of column in the related records.
func (c *Column) MaxRelation(relation, column string) *Column {
	return c.aggregateRelation("max", relation, column)
}

func (c *Column) aggregateRelation(fn, relation, column string) *Column {
	c.relAgg = &data.RelationAggregate{Relation: relation, Column: column, Func: fn}
	return c
}

func (c *Column) Options(opts ...wire.SelectOption) *Column {
	c.options = slices.Clone(opts)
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

// isVisible reports whether the user sees the column. The hiddenColumns are the choice of the
// user, or nil when the user did not choose. Only toggleable columns can change.
func (c *Column) isVisible(hiddenColumns map[string]bool) bool {
	if hiddenColumns != nil && c.toggleable {
		return !hiddenColumns[c.key]
	}
	return !c.hiddenByDefault
}

// columnsToWire returns the columns for the client, and adds the keys of the hidden ones to
// hidden.
func columnsToWire(ec *schema.EvalContext, columns []*Column, hiddenColumns map[string]bool, hidden *[]string) []wire.TableColumn {
	out := make([]wire.TableColumn, len(columns))
	for i, c := range columns {
		visible := c.isVisible(hiddenColumns)
		if !visible {
			*hidden = append(*hidden, c.key)
		}
		out[i] = wire.TableColumn{
			Key:        c.key,
			Kind:       c.kind,
			Label:      ec.Text(c.label),
			Sortable:   c.sortable,
			Toggleable: c.toggleable,
			Visible:    visible,
			Copyable:   c.copyable,
			Align:      c.align,
			Wrap:       c.wrap,
			Props:      c.wireProps(ec),
			Children:   columnsToWire(ec, c.children, hiddenColumns, hidden),
		}
	}
	return out
}

func (c *Column) wireProps(ec *schema.EvalContext) map[string]any {
	props := maps.Clone(c.props)
	if len(c.options) > 0 {
		props["options"] = ec.TranslateOptions(c.options)
	}
	return props
}

func (c *Column) evaluateCell(ec *schema.EvalContext, record any) wire.CellValue {
	val, _ := data.ReadPath(record, c.key)
	cell := wire.CellValue{Extra: make(map[string]any)}
	if c.inlineEditable || c.kind == "icon" || c.kind == "custom" {
		// The other columns show only the text, which FormatStateUsing can make safe to show.
		cell.Value = val
	}

	text := c.cellText(ec, record, val, cell.Extra)
	switch {
	case text != "":
		text = ec.Text(c.prefix) + text + ec.Text(c.suffix)
	case c.placeholder != "":
		text = ec.Text(c.placeholder)
	case c.kind == "image":
		text = c.defaultImageURL
	}
	cell.Formatted = text

	option := c.optionOf(val)
	call := func(fn func(record any, val any) string) string {
		if fn == nil {
			return ""
		}
		return fn(record, val)
	}
	cell.BadgeColor = call(c.colorFn)
	if c.colorFn == nil {
		cell.BadgeColor = option.Color
		if enum, ok := val.(hasColor); ok {
			cell.BadgeColor = enum.Color()
		}
	}
	cell.Icon = call(c.iconFn)
	if c.iconFn == nil {
		cell.Icon = option.Icon
		if enum, ok := val.(hasIcon); ok {
			cell.Icon = enum.Icon()
		}
	}
	cell.URL = schema.SafeURL(call(c.urlFn))
	cell.OpenInNewTab = c.openURLInNewTab && cell.URL != ""
	cell.Tooltip = call(c.tooltipFn)
	cell.Description = call(c.descFn)
	cell.DescriptionAbove = call(c.descAboveFn)
	cell.DescriptionBelow = call(c.descBelowFn)
	return cell
}

// optionOf returns the option for val, or an empty option.
func (c *Column) optionOf(val any) wire.SelectOption {
	if len(c.options) == 0 || isEmptyCellValue(val) {
		return wire.SelectOption{}
	}
	value := convert.Display(val)
	if i := slices.IndexFunc(c.options, func(opt wire.SelectOption) bool { return opt.Value == value }); i >= 0 {
		return c.options[i]
	}
	return wire.SelectOption{}
}

// cellText returns the text of a cell without its prefix and suffix. It adds the items of a
// list and the URLs of the images to extra.
func (c *Column) cellText(ec *schema.EvalContext, record, val any, extra map[string]any) string {
	text := c.formatValue(ec, record, val, extra)
	if c.kind == "image" && !isEmptyCellValue(val) {
		if images := c.imageURLs(ec.Ctx, val, text, extra); len(images) > 0 && c.formatFn == nil {
			text = images[0]
		}
	}
	if words := strings.Fields(text); c.limitWords > 0 && len(words) > c.limitWords {
		text = strings.Join(words[:c.limitWords], " ") + "..."
	}
	if runes := []rune(text); c.limitChars > 0 && len(runes) > c.limitChars {
		text = string(runes[:c.limitChars]) + "..."
	}
	if c.html {
		text = schema.SanitizeHTML(text)
	}
	return text
}

func (c *Column) formatValue(ec *schema.EvalContext, record, val any, extra map[string]any) string {
	if c.formatFn != nil {
		return c.formatFn(record, val)
	}
	if isEmptyCellValue(val) {
		return ""
	}
	if c.since {
		if t, ok := convert.Time(val); ok {
			return ec.Text(convert.RelativeTime(t, time.Now()))
		}
		return convert.Display(val)
	}
	if option := c.optionOf(val); option.Label != "" {
		return ec.Text(option.Label)
	}
	if enum, ok := val.(hasLabel); ok {
		return ec.Text(enum.Label())
	}

	items, isList := c.listItems(val)
	if !isList {
		return convert.Display(val)
	}
	if c.separator != "" || c.listWithLineBreaks || c.bulleted {
		extra["items"] = items
	}
	switch {
	case c.bulleted && len(items) > 0:
		return "• " + strings.Join(items, "\n• ")
	case c.listWithLineBreaks:
		return strings.Join(items, "\n")
	default:
		return strings.Join(items, cmp.Or(c.separator, ", "))
	}
}

// listItems returns the texts of a list. A text is a list when the column has a separator.
func (c *Column) listItems(val any) ([]string, bool) {
	if items, ok := convert.Labels(val); ok {
		return items, true
	}
	text, ok := val.(string)
	if !ok || c.separator == "" {
		return nil, false
	}
	var items []string
	for part := range strings.SplitSeq(text, c.separator) {
		if part = strings.TrimSpace(part); part != "" {
			items = append(items, part)
		}
	}
	return items, true
}

// imageURLs returns the URLs of the images in a cell. For a list of images, it adds the ones
// to show to extra.
func (c *Column) imageURLs(ctx context.Context, val any, text string, extra map[string]any) []string {
	images, isList := convert.Labels(val)
	if !isList {
		images = []string{text}
	}
	if disk, _ := c.props["disk"].(string); disk != "" {
		for i, path := range images {
			images[i] = diskImageURL(ctx, disk, path)
		}
	}
	if isList {
		shown := images
		if c.limitImages > 0 && len(images) > c.limitImages {
			shown = images[:c.limitImages]
			extra["remaining_count"] = len(images) - c.limitImages
		}
		extra["images"] = shown
	}
	return images
}

// diskImageURL returns the public URL of a file on a disk. A value that already is a URL
// does not change. An image of a private disk has no URL, so the cell shows no image.
func diskImageURL(ctx context.Context, disk, path string) string {
	path = strings.TrimSpace(path)
	if path == "" || strings.HasPrefix(path, "/") || strings.Contains(path, "://") || strings.HasPrefix(path, "data:") {
		return path
	}
	url, err := storage.Use(disk).URL(ctx, path)
	if err != nil {
		report.Error(ctx, fmt.Errorf("filago/table: URL of image %q on disk %q: %w", path, disk, err))
		return ""
	}
	return url
}

func isEmptyCellValue(val any) bool {
	switch v := val.(type) {
	case nil:
		return true
	case string:
		return v == ""
	case time.Time:
		return v.IsZero()
	case *time.Time:
		return v == nil || v.IsZero()
	}
	rv := reflect.ValueOf(val)
	switch rv.Kind() {
	case reflect.Pointer:
		return rv.IsNil()
	case reflect.Slice, reflect.Map:
		return rv.Len() == 0
	}
	return false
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
func SplitColumns(key string, cols ...*Column) *Column { return newLayoutColumn("split", key, cols) }

// StackColumns stacks child columns vertically inside a cell or card section.
func StackColumns(key string, cols ...*Column) *Column { return newLayoutColumn("stack", key, cols) }

// PanelColumn renders child columns inside a collapsible detail panel.
func PanelColumn(key string, cols ...*Column) *Column {
	return newLayoutColumn("panel", key, cols).Collapsible()
}

func newLayoutColumn(kind, key string, cols []*Column) *Column {
	c := newColumn(kind, key)
	c.toggleable = false
	c.children = slices.DeleteFunc(slices.Clone(cols), func(child *Column) bool { return child == nil })
	return c
}

// --- Inline Editable Column Constructors ---

func SelectColumn(key string) *Column    { return newInlineColumn("select_inline", key) }
func ToggleColumn(key string) *Column    { return newInlineColumn("toggle_inline", key) }
func TextInputColumn(key string) *Column { return newInlineColumn("text_input_inline", key) }
func CheckboxColumn(key string) *Column  { return newInlineColumn("checkbox_inline", key) }

func newInlineColumn(kind, key string) *Column {
	c := newColumn(kind, key)
	c.inlineEditable = true
	return c
}
