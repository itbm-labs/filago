package schema

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"github.com/google/uuid"

	"github.com/itbm-labs/filago/wire"
)

// Field is an immutable-after-boot ReactiveNode implementing all Filago form inputs.
type Field struct {
	id               string
	kind             string
	path             string
	label            string
	labelFn          func(*EvalContext) string
	helperText       string
	helperFn         func(*EvalContext) string
	placeholder      string
	defaultVal       any
	hasDefault       bool
	defaultFn        func(*EvalContext) any
	requiredFn       func(*EvalContext) bool
	disabledFn       func(*EvalContext) bool
	visibleFn        func(*EvalContext) bool
	dehydratedFn     func(*EvalContext) bool
	formatStateFn    func(*EvalContext, any) any
	dehydrateStateFn func(*EvalContext, any) any
	itemLabelFn      func(map[string]any) string
	live             *wire.LiveConfig
	columnSpan       *wire.ResponsiveSpan
	a11y             *wire.A11yMeta
	rules            []Rule
	onUpdated        func(ec *EvalContext, oldVal, newVal any) error
	options          []wire.SelectOption
	optionsFn        func(*EvalContext) []wire.SelectOption
	searchFn         func(ec *EvalContext, search string) ([]wire.SelectOption, error)
	prefixActs       []InlineActionRef
	suffixActs       []InlineActionRef
	hintActs         []InlineActionRef
	props            map[string]any
	children         []Node
	blocks           []BuilderBlock
	blocksByType     map[string]BuilderBlock
	sanitizeHTML     bool
}

func newField(kind, path string) *Field {
	label := humanizePath(path)
	return &Field{
		id:    "field_" + slugifyID(path),
		kind:  kind,
		path:  path,
		label: label,
		props: make(map[string]any),
	}
}

func humanizePath(path string) string {
	parts := strings.Split(path, ".")
	last := parts[len(parts)-1]
	words := strings.Split(last, "_")
	for i, w := range words {
		if len(w) > 0 {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(words, " ")
}

func (f *Field) ID() string       { return f.id }
func (f *Field) Kind() string     { return f.kind }
func (f *Field) Path() string     { return f.path }
func (f *Field) Children() []Node { return f.children }
func (f *Field) setID(id string)  { f.id = id }

// WithID overrides the auto-generated node ID.
func (f *Field) WithID(id string) *Field {
	f.id = id
	return f
}

// Label sets a static field label.
func (f *Field) Label(label string) *Field {
	f.label = label
	return f
}

// LabelFn computes a dynamic label per request.
func (f *Field) LabelFn(fn func(*EvalContext) string) *Field {
	f.labelFn = fn
	return f
}

// HelperText sets static helper copy beneath the field.
func (f *Field) HelperText(text string) *Field {
	f.helperText = text
	return f
}

// HelperTextFn computes dynamic helper copy per request.
func (f *Field) HelperTextFn(fn func(*EvalContext) string) *Field {
	f.helperFn = fn
	return f
}

// Placeholder sets input placeholder text.
func (f *Field) Placeholder(text string) *Field {
	f.placeholder = text
	return f
}

// Default sets a static default value applied when state[path] is unset.
func (f *Field) Default(val any) *Field {
	f.defaultVal = val
	f.hasDefault = true
	return f
}

// DefaultFn computes a default value dynamically per request.
func (f *Field) DefaultFn(fn func(*EvalContext) any) *Field {
	f.defaultFn = fn
	return f
}

// DefaultValue returns the evaluated default value if configured.
func (f *Field) DefaultValue(ec *EvalContext) (any, bool) {
	if f.defaultFn != nil {
		return f.defaultFn(ec), true
	}
	if f.hasDefault {
		return f.defaultVal, true
	}
	return nil, false
}

// Required marks the field required both in UI metadata and server validation.
func (f *Field) Required(req ...bool) *Field {
	v := true
	if len(req) > 0 {
		v = req[0]
	}
	f.requiredFn = func(*EvalContext) bool { return v }
	return f
}

// RequiredFn computes dynamic requirement per request.
func (f *Field) RequiredFn(fn func(*EvalContext) bool) *Field {
	f.requiredFn = fn
	return f
}

// Disabled disables the field statically.
func (f *Field) Disabled(d ...bool) *Field {
	v := true
	if len(d) > 0 {
		v = d[0]
	}
	f.disabledFn = func(*EvalContext) bool { return v }
	return f
}

// DisabledFn computes dynamic disabled state per request.
func (f *Field) DisabledFn(fn func(*EvalContext) bool) *Field {
	f.disabledFn = fn
	return f
}

// Visible sets static visibility.
func (f *Field) Visible(v bool) *Field {
	f.visibleFn = func(*EvalContext) bool { return v }
	return f
}

// VisibleFn sets dynamic per-request visibility.
func (f *Field) VisibleFn(fn func(*EvalContext) bool) *Field {
	f.visibleFn = fn
	return f
}

// Hidden hides the field statically.
func (f *Field) Hidden(h ...bool) *Field {
	v := true
	if len(h) > 0 {
		v = h[0]
	}
	return f.Visible(!v)
}

// HiddenFn hides the field dynamically per request.
func (f *Field) HiddenFn(fn func(*EvalContext) bool) *Field {
	f.visibleFn = func(ec *EvalContext) bool { return !fn(ec) }
	return f
}

// Dehydrated controls whether this field's value is written back to the model on submit.
func (f *Field) Dehydrated(d bool) *Field {
	f.dehydratedFn = func(*EvalContext) bool { return d }
	return f
}

// Saved is a Filament-compatible alias for Dehydrated.
func (f *Field) Saved(s bool) *Field {
	return f.Dehydrated(s)
}

// DehydratedFn computes dehydration eligibility dynamically per request.
func (f *Field) DehydratedFn(fn func(*EvalContext) bool) *Field {
	f.dehydratedFn = fn
	return f
}

// FormatStateUsing transforms the hydrated state value during initial Evaluate when present.
func (f *Field) FormatStateUsing(fn func(*EvalContext, any) any) *Field {
	f.formatStateFn = fn
	return f
}

// DehydrateStateUsing transforms the submitted state value during ValidateAndCollectDehydratable
// on dehydratable fields, mutating ec.State before returning allowed paths.
func (f *Field) DehydrateStateUsing(fn func(*EvalContext, any) any) *Field {
	f.dehydrateStateFn = fn
	return f
}

// Live enables reactive evaluation on every value change.
func (f *Field) Live() *Field {
	f.live = &wire.LiveConfig{Mode: "change"}
	return f
}

// LiveOnBlur enables reactive evaluation when the input loses focus.
func (f *Field) LiveOnBlur() *Field {
	f.live = &wire.LiveConfig{Mode: "blur"}
	return f
}

// LiveDebounce enables debounced reactive evaluation on value changes.
func (f *Field) LiveDebounce(ms int) *Field {
	f.live = &wire.LiveConfig{Mode: "change", DebounceMS: ms}
	return f
}

// AfterStateUpdated registers a server-side reactive callback invoked on /_schema/evaluate.
func (f *Field) AfterStateUpdated(fn func(ec *EvalContext, oldVal, newVal any) error) *Field {
	f.onUpdated = fn
	return f
}

// Rules appends server-side validation rules.
func (f *Field) Rules(rules ...Rule) *Field {
	f.rules = append(f.rules, rules...)
	return f
}

// ColumnSpan configures how many grid columns this field spans.
func (f *Field) ColumnSpan(span wire.ResponsiveSpan) *Field {
	s := span
	f.columnSpan = &s
	return f
}

// ColumnSpanFull spans all 12 columns of the parent grid.
func (f *Field) ColumnSpanFull() *Field {
	return f.ColumnSpan(wire.ResponsiveSpan{Default: 12})
}

// Prefix attaches a text prefix inside the input frame.
func (f *Field) Prefix(text string) *Field {
	f.props["prefix"] = text
	return f
}

// Suffix attaches a text suffix inside the input frame.
func (f *Field) Suffix(text string) *Field {
	f.props["suffix"] = text
	return f
}

// PrefixIcon attaches a leading icon inside the input frame.
func (f *Field) PrefixIcon(icon string) *Field {
	f.props["prefix_icon"] = icon
	return f
}

// SuffixIcon attaches a trailing icon inside the input frame.
func (f *Field) SuffixIcon(icon string) *Field {
	f.props["suffix_icon"] = icon
	return f
}

// ReadOnly marks the input read-only (submitted with form unlike Disabled).
func (f *Field) ReadOnly(ro ...bool) *Field {
	v := true
	if len(ro) > 0 {
		v = ro[0]
	}
	f.props["read_only"] = v
	return f
}

// AutoFocus focuses the input when the form mounts.
func (f *Field) AutoFocus(enabled ...bool) *Field {
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	f.props["auto_focus"] = v
	return f
}

// Autocomplete sets the HTML autocomplete attribute value (e.g., "email", "off").
func (f *Field) Autocomplete(val string) *Field {
	f.props["autocomplete"] = val
	return f
}

// Datalist attaches autocomplete suggestions rendered via an HTML <datalist>.
func (f *Field) Datalist(options ...string) *Field {
	f.props["datalist"] = append([]string(nil), options...)
	return f
}

// Hint sets inline hint copy rendered beside the field label.
func (f *Field) Hint(text string) *Field {
	f.props["hint"] = text
	return f
}

// HintIcon sets an icon beside the field hint.
func (f *Field) HintIcon(icon string) *Field {
	f.props["hint_icon"] = icon
	return f
}

// HintColor sets a semantic color token on the field hint.
func (f *Field) HintColor(color string) *Field {
	f.props["hint_color"] = color
	return f
}

// HintAction attaches a clickable action button beside the field label/hint.
func (f *Field) HintAction(act InlineActionRef) *Field {
	f.hintActs = append(f.hintActs, act)
	return f
}

// ExtraAttributes merges arbitrary HTML attributes rendered on the field element.
func (f *Field) ExtraAttributes(attrs map[string]string) *Field {
	existing, _ := f.props["extra_attributes"].(map[string]string)
	merged := make(map[string]string, len(existing)+len(attrs))
	for k, v := range existing {
		merged[k] = v
	}
	for k, v := range attrs {
		merged[k] = v
	}
	f.props["extra_attributes"] = merged
	return f
}

// PrefixAction attaches a clickable action button to the start of the input.
func (f *Field) PrefixAction(act InlineActionRef) *Field {
	f.prefixActs = append(f.prefixActs, act)
	return f
}

// SuffixAction attaches a clickable action button to the end of the input (e.g., createOption).
func (f *Field) SuffixAction(act InlineActionRef) *Field {
	f.suffixActs = append(f.suffixActs, act)
	return f
}

// Prop sets a custom serializable frontend prop on the field.
func (f *Field) Prop(key string, val any) *Field {
	f.props[key] = val
	return f
}

// A11y attaches explicit ARIA metadata.
func (f *Field) A11y(meta wire.A11yMeta) *Field {
	m := meta
	f.a11y = &m
	return f
}

// --- TextInput helpers ---

func (f *Field) Email() *Field {
	f.props["input_type"] = "email"
	return f.Rules(Email())
}

func (f *Field) Password(revealable ...bool) *Field {
	f.props["input_type"] = "password"
	if len(revealable) > 0 && revealable[0] {
		f.props["revealable"] = true
	}
	return f
}

func (f *Field) Numeric() *Field {
	f.props["input_type"] = "number"
	return f.Rules(Numeric())
}

func (f *Field) Tel() *Field {
	f.props["input_type"] = "tel"
	return f
}

func (f *Field) URL() *Field {
	f.props["input_type"] = "url"
	return f.Rules(URL())
}

func (f *Field) Mask(mask string) *Field {
	f.props["mask"] = mask
	return f
}

// MoneyMask formats the TextInput as a localized currency mask on the frontend.
func (f *Field) MoneyMask(currency string, decimals ...int) *Field {
	dec := 2
	if len(decimals) > 0 && decimals[0] >= 0 {
		dec = decimals[0]
	}
	f.props["mask"] = "money"
	f.props["money_currency"] = currency
	f.props["money_decimals"] = dec
	if currency != "" {
		if _, hasPrefix := f.props["prefix"]; !hasPrefix {
			f.props["prefix"] = currency
		}
	}
	return f
}

func (f *Field) MinLength(n int) *Field {
	f.props["min_length"] = n
	return f.Rules(MinLength(n))
}

func (f *Field) MaxLength(n int) *Field {
	f.props["max_length"] = n
	return f.Rules(MaxLength(n))
}

func (f *Field) MinValue(n float64) *Field {
	f.props["min"] = n
	return f.Rules(Min(n))
}

func (f *Field) MaxValue(n float64) *Field {
	f.props["max"] = n
	return f.Rules(Max(n))
}

func (f *Field) Step(step float64) *Field {
	f.props["step"] = step
	return f
}

// --- Selection helpers ---

func (f *Field) Options(opts ...wire.SelectOption) *Field {
	f.options = append([]wire.SelectOption(nil), opts...)
	return f
}

func (f *Field) OptionsMap(m map[string]string) *Field {
	opts := make([]wire.SelectOption, 0, len(m))
	for k, v := range m {
		opts = append(opts, wire.SelectOption{Value: k, Label: v})
	}
	f.options = opts
	return f
}

func (f *Field) OptionsFn(fn func(*EvalContext) []wire.SelectOption) *Field {
	f.optionsFn = fn
	return f
}

func (f *Field) Searchable(enabled ...bool) *Field {
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	f.props["searchable"] = v
	return f
}

func (f *Field) GetSearchResultsUsing(fn func(ec *EvalContext, search string) ([]wire.SelectOption, error)) *Field {
	f.searchFn = fn
	f.props["searchable"] = true
	f.props["async_options"] = true
	return f
}

func (f *Field) Multiple(enabled ...bool) *Field {
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	f.props["multiple"] = v
	return f
}

func (f *Field) CreateOptionAction(a11yLabel string) *Field {
	return f.SuffixAction(InlineActionRef{
		Name:      "createOption",
		Icon:      "heroicon-m-plus",
		A11yLabel: a11yLabel,
	})
}

func (f *Field) EditOptionAction(a11yLabel string) *Field {
	return f.SuffixAction(InlineActionRef{
		Name:      "editOption",
		Icon:      "heroicon-m-pencil-square",
		A11yLabel: a11yLabel,
	})
}

func (f *Field) Relationship(name, titleAttr string) *Field {
	f.props["relationship"] = name
	f.props["relationship_title_attribute"] = titleAttr
	f.props["async_options"] = true
	return f
}

func (f *Field) Preload(enabled ...bool) *Field {
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	f.props["preload"] = v
	return f
}

func (f *Field) Native(enabled ...bool) *Field {
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	f.props["native"] = v
	return f
}

func (f *Field) OptionsLimit(n int) *Field {
	f.props["options_limit"] = n
	return f
}

func (f *Field) AllowHTML(enabled ...bool) *Field {
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	f.props["allow_html"] = v
	return f
}

func (f *Field) SelectablePlaceholder(enabled ...bool) *Field {
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	f.props["selectable_placeholder"] = v
	return f
}

func (f *Field) BulkToggleable(enabled ...bool) *Field {
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	f.props["bulk_toggleable"] = v
	return f
}

func (f *Field) ColumnsCount(n int) *Field {
	f.props["columns"] = n
	return f
}

func (f *Field) Inline(enabled ...bool) *Field {
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	f.props["inline"] = v
	return f
}

func (f *Field) Grouped(enabled ...bool) *Field {
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	f.props["grouped"] = v
	return f
}

func (f *Field) Colors(m map[string]string) *Field {
	cp := make(map[string]string, len(m))
	for k, v := range m {
		cp[k] = v
	}
	f.props["colors"] = cp
	return f
}

func (f *Field) Icons(m map[string]string) *Field {
	cp := make(map[string]string, len(m))
	for k, v := range m {
		cp[k] = v
	}
	f.props["icons"] = cp
	return f
}

// --- Date/Time, Rich, Upload, Repeater, Tags, KeyValue, Slider & Color helpers ---

func (f *Field) Rows(n int) *Field {
	f.props["rows"] = n
	return f
}

// Autosize configures a Textarea to automatically grow vertically as the user types.
func (f *Field) Autosize(enabled ...bool) *Field {
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	f.props["autosize"] = v
	return f
}

func (f *Field) Language(lang string) *Field {
	f.props["language"] = lang
	return f
}

func (f *Field) Timezone(tz string) *Field {
	f.props["timezone"] = tz
	return f
}

func (f *Field) Format(layout string) *Field {
	f.props["format"] = layout
	return f
}

func (f *Field) DisplayFormat(layout string) *Field {
	f.props["display_format"] = layout
	return f
}

func (f *Field) Seconds(enabled ...bool) *Field {
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	f.props["seconds"] = v
	return f
}

func (f *Field) MinDate(date string) *Field {
	f.props["min_date"] = date
	return f.Rules(AfterOrEqual(date))
}

func (f *Field) MaxDate(date string) *Field {
	f.props["max_date"] = date
	return f.Rules(BeforeOrEqual(date))
}

func (f *Field) DisabledDates(dates ...string) *Field {
	list := append([]string(nil), dates...)
	f.props["disabled_dates"] = list
	set := make(map[string]struct{}, len(list))
	for _, d := range list {
		set[strings.TrimSpace(d)] = struct{}{}
	}
	return f.Rules(func(ec *EvalContext, label string, value any) string {
		if isEmptyValue(value) {
			return ""
		}
		raw := strings.TrimSpace(fmt.Sprint(value))
		if _, blocked := set[raw]; blocked {
			return ec.T("validation.disabled_date", fmt.Sprintf("The selected %s date is unavailable.", label), map[string]any{"attribute": label})
		}
		if t, ok := parseDateTime(value); ok {
			if _, blocked := set[t.Format("2006-01-02")]; blocked {
				return ec.T("validation.disabled_date", fmt.Sprintf("The selected %s date is unavailable.", label), map[string]any{"attribute": label})
			}
		}
		return ""
	})
}

func (f *Field) CustomBlocks(blocks ...string) *Field {
	f.props["custom_blocks"] = append([]string(nil), blocks...)
	return f
}

func (f *Field) MergeTags(tags ...string) *Field {
	f.props["merge_tags"] = append([]string(nil), tags...)
	return f
}

func (f *Field) ToolbarButtons(buttons ...string) *Field {
	f.props["toolbar_buttons"] = append([]string(nil), buttons...)
	return f
}

func (f *Field) DisableToolbarButtons(buttons ...string) *Field {
	f.props["disable_toolbar_buttons"] = append([]string(nil), buttons...)
	return f
}

func (f *Field) Disk(name string) *Field {
	f.props["disk"] = name
	return f
}

func (f *Field) Directory(dir string) *Field {
	f.props["directory"] = dir
	return f
}

func (f *Field) AcceptedFileTypes(mimes ...string) *Field {
	f.props["accepted_file_types"] = append([]string(nil), mimes...)
	return f
}

func (f *Field) MaxSizeKB(kb int64) *Field {
	f.props["max_size_kb"] = kb
	return f
}

func (f *Field) MinSizeKB(kb int64) *Field {
	f.props["min_size_kb"] = kb
	return f
}

func (f *Field) MaxFiles(n int) *Field {
	f.props["max_files"] = n
	return f
}

func (f *Field) MinFiles(n int) *Field {
	f.props["min_files"] = n
	return f
}

func (f *Field) Image(enabled ...bool) *Field {
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	f.props["image"] = v
	if v {
		if _, has := f.props["accepted_file_types"]; !has {
			f.props["accepted_file_types"] = []string{"image/*"}
		}
	}
	return f
}

func (f *Field) Avatar(enabled ...bool) *Field {
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	f.props["avatar"] = v
	if v {
		f.Image(true)
	}
	return f
}

func (f *Field) ImageEditor() *Field {
	f.props["image_editor"] = true
	return f
}

func (f *Field) ImageEditorAspectRatios(ratios ...string) *Field {
	f.props["image_editor"] = true
	f.props["image_editor_aspect_ratios"] = append([]string(nil), ratios...)
	return f
}

func (f *Field) Downloadable(enabled ...bool) *Field {
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	f.props["downloadable"] = v
	return f
}

func (f *Field) Openable(enabled ...bool) *Field {
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	f.props["openable"] = v
	return f
}

func (f *Field) Previewable(enabled ...bool) *Field {
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	f.props["previewable"] = v
	return f
}

func (f *Field) PreserveFilenames(enabled ...bool) *Field {
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	f.props["preserve_filenames"] = v
	return f
}

func (f *Field) Reorderable(enabled ...bool) *Field {
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	f.props["reorderable"] = v
	return f
}

func (f *Field) Collapsible() *Field {
	f.props["collapsible"] = true
	return f
}

func (f *Field) Collapsed(enabled ...bool) *Field {
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	f.props["collapsed"] = v
	return f
}

func (f *Field) Cloneable(enabled ...bool) *Field {
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	f.props["cloneable"] = v
	return f
}

func (f *Field) AddActionLabel(label string) *Field {
	f.props["add_action_label"] = label
	return f
}

func (f *Field) DeleteActionLabel(label string) *Field {
	f.props["delete_action_label"] = label
	return f
}

func (f *Field) ItemLabel(fn func(map[string]any) string) *Field {
	f.itemLabelFn = fn
	return f
}

func (f *Field) GridColumns(n int) *Field {
	f.props["grid_columns"] = n
	return f
}

func (f *Field) TableMode(enabled ...bool) *Field {
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	f.props["table_mode"] = v
	return f
}

func (f *Field) Simple(enabled ...bool) *Field {
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	f.props["simple"] = v
	return f
}

func (f *Field) DefaultItems(n int) *Field {
	f.props["default_items"] = n
	return f
}

func (f *Field) ItemSchema(children ...Node) *Field {
	f.children = append(f.children, children...)
	return f
}

func (f *Field) MinItems(n int) *Field {
	f.props["min_items"] = n
	return f.Rules(MinLength(n))
}

func (f *Field) MaxItems(n int) *Field {
	f.props["max_items"] = n
	return f.Rules(MaxLength(n))
}

func (f *Field) Separator(sep string) *Field {
	f.props["separator"] = sep
	return f
}

func (f *Field) Suggestions(items ...string) *Field {
	f.props["suggestions"] = append([]string(nil), items...)
	return f
}

func (f *Field) SplitKeys(keys ...string) *Field {
	f.props["split_keys"] = append([]string(nil), keys...)
	return f
}

func (f *Field) KeyLabel(label string) *Field {
	f.props["key_label"] = label
	return f
}

func (f *Field) ValueLabel(label string) *Field {
	f.props["value_label"] = label
	return f
}

func (f *Field) EditableKeys(enabled ...bool) *Field {
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	f.props["editable_keys"] = v
	return f
}

func (f *Field) EditableValues(enabled ...bool) *Field {
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	f.props["editable_values"] = v
	return f
}

func (f *Field) Range(min, max float64) *Field {
	f.props["min"] = min
	f.props["max"] = max
	f.props["range"] = true
	return f
}

func (f *Field) Pips(enabled ...bool) *Field {
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	f.props["pips"] = v
	return f
}

func (f *Field) Tooltips(enabled ...bool) *Field {
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	f.props["tooltips"] = v
	return f
}

func (f *Field) RGB() *Field {
	f.props["format"] = "rgb"
	return f
}

func (f *Field) HSL() *Field {
	f.props["format"] = "hsl"
	return f
}

func (f *Field) RGBA() *Field {
	f.props["format"] = "rgba"
	return f
}

// --- ReactiveNode Implementation ---

func (f *Field) IsDehydrated(ec *EvalContext) bool {
	if f.dehydratedFn == nil {
		return true
	}
	return f.dehydratedFn(ec)
}

func (f *Field) IsDisabled(ec *EvalContext) bool {
	if f.disabledFn == nil {
		return false
	}
	return f.disabledFn(ec)
}

func (f *Field) IsVisible(ec *EvalContext) bool {
	if f.visibleFn == nil {
		return true
	}
	return f.visibleFn(ec)
}

func (f *Field) isRequired(ec *EvalContext) bool {
	if f.requiredFn == nil {
		return false
	}
	return f.requiredFn(ec)
}

func (f *Field) OnStateUpdated(ec *EvalContext, oldVal, newVal any) error {
	if f.onUpdated == nil {
		return nil
	}
	return f.onUpdated(ec, oldVal, newVal)
}

// SanitizeValue sanitizes HTML for RichEditor fields prior to validation and dehydration.
func (f *Field) SanitizeValue(value any) any {
	if !f.sanitizeHTML {
		return value
	}
	if s, ok := value.(string); ok {
		return SanitizeHTML(s)
	}
	return value
}

func (f *Field) Validate(ec *EvalContext, value any) []string {
	if ec != nil {
		prevPath := ec.currentPath
		if ec.currentPath == "" {
			ec.currentPath = f.path
		}
		defer func() { ec.currentPath = prevPath }()
	}

	label := f.label
	if f.labelFn != nil {
		label = f.labelFn(ec)
	}
	var out []string
	if f.isRequired(ec) {
		if msg := Required()(ec, label, value); msg != "" {
			out = append(out, msg)
		}
	}
	for _, r := range f.rules {
		if msg := r(ec, label, value); msg != "" {
			out = append(out, msg)
		}
	}
	if f.kind == "file_upload" {
		out = append(out, f.validateUploadValue(ec, label, value)...)
	}
	if f.isChoiceField() {
		if msg := f.validateChoiceValue(ec, label, value); msg != "" {
			out = append(out, msg)
		}
	}
	return out
}

func (f *Field) isChoiceField() bool {
	switch f.kind {
	case "select", "radio", "toggle_buttons", "checkbox_list", "table_select", "modal_table_select":
		return true
	default:
		return false
	}
}

func (f *Field) hasCreateOptionAction() bool {
	for _, act := range f.suffixActs {
		if act.Name == "createOption" {
			return true
		}
	}
	return false
}

func (f *Field) validateChoiceValue(ec *EvalContext, label string, value any) string {
	if isEmptyValue(value) || f.hasCreateOptionAction() {
		return ""
	}
	// Custom async search without static/dynamic option list cannot be checked against an enumerated allowlist.
	if f.searchFn != nil && len(f.options) == 0 && f.optionsFn == nil {
		return ""
	}
	opts := f.resolvedOptionsForValidation(ec)
	if len(opts) == 0 {
		return ""
	}
	allowed := make(map[string]struct{}, len(opts))
	for _, opt := range opts {
		if opt.Disabled {
			continue
		}
		allowed[opt.Value] = struct{}{}
	}
	var vals []string
	switch v := value.(type) {
	case []string:
		vals = v
	case []any:
		vals = make([]string, 0, len(v))
		for _, item := range v {
			if item != nil {
				vals = append(vals, fmt.Sprint(item))
			}
		}
	default:
		rv := reflect.ValueOf(value)
		if rv.IsValid() && (rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array) {
			vals = make([]string, 0, rv.Len())
			for i := 0; i < rv.Len(); i++ {
				vals = append(vals, fmt.Sprint(rv.Index(i).Interface()))
			}
		} else {
			vals = []string{fmt.Sprint(value)}
		}
	}
	for _, v := range vals {
		if _, ok := allowed[v]; !ok {
			return ec.T("validation.in", fmt.Sprintf("The selected %s is invalid.", label), map[string]any{"attribute": label})
		}
	}
	return ""
}

func (f *Field) validateUploadValue(ec *EvalContext, label string, value any) []string {
	if isEmptyValue(value) {
		return nil
	}
	var tokens []string
	switch v := value.(type) {
	case string:
		if strings.TrimSpace(v) != "" {
			tokens = []string{v}
		}
	case []string:
		for _, s := range v {
			if strings.TrimSpace(s) != "" {
				tokens = append(tokens, s)
			}
		}
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				tokens = append(tokens, s)
			}
		}
	}

	var errs []string
	if minFiles, ok := f.props["min_files"].(int); ok && minFiles > 0 && len(tokens) < minFiles {
		errs = append(errs, fmt.Sprintf("The %s field must have at least %d files.", label, minFiles))
	}
	if maxFiles, ok := f.props["max_files"].(int); ok && maxFiles > 0 && len(tokens) > maxFiles {
		errs = append(errs, fmt.Sprintf("The %s field must not have more than %d files.", label, maxFiles))
	}

	if ec != nil && ec.UploadStager != nil {
		if inspector, ok := ec.UploadStager.(UploadInspector); ok {
			for _, tok := range tokens {
				if !strings.HasPrefix(tok, "up_") {
					continue
				}
				meta, err := inspector.Inspect(ec.UserID, tok)
				if err != nil {
					errs = append(errs, err.Error())
					continue
				}
				if err := f.validateUploadMeta(meta); err != nil {
					errs = append(errs, err.Error())
				}
			}
		}
	}
	return errs
}

func (f *Field) validateUploadMeta(meta wire.FileMeta) error {
	if accepted, ok := f.props["accepted_file_types"].([]string); ok && len(accepted) > 0 {
		if !mimeMatchesList(meta.MIME, meta.Name, accepted) {
			return fmt.Errorf("%w: %s", ErrUploadDisallowedMIME, meta.MIME)
		}
	}
	if maxKB, ok := f.props["max_size_kb"].(int64); ok && maxKB > 0 && meta.SizeBytes > maxKB*1024 {
		return fmt.Errorf("%w: maximum size is %d KB", ErrUploadTooLarge, maxKB)
	}
	if minKB, ok := f.props["min_size_kb"].(int64); ok && minKB > 0 && meta.SizeBytes < minKB*1024 {
		return fmt.Errorf("filago/schema: uploaded file must be at least %d KB", minKB)
	}
	return nil
}

func (f *Field) optionsLimit() int {
	if limit, ok := f.props["options_limit"].(int); ok && limit > 0 {
		return limit
	}
	return 0
}

func (f *Field) SearchOptions(ec *EvalContext, search string) ([]wire.SelectOption, error) {
	if f.searchFn != nil {
		opts, err := f.searchFn(ec, search)
		if err != nil {
			return nil, err
		}
		return f.decorateAndLimitOptions(opts), nil
	}
	if relName, _ := f.props["relationship"].(string); relName != "" && ec != nil && ec.LoadRelationshipOptions != nil {
		titleAttr, _ := f.props["relationship_title_attribute"].(string)
		opts, err := ec.LoadRelationshipOptions(ec, relName, titleAttr, search, f.optionsLimit())
		if err != nil {
			return nil, err
		}
		return f.decorateAndLimitOptions(opts), nil
	}
	opts := f.resolvedOptions(ec)
	q := strings.ToLower(strings.TrimSpace(search))
	if q == "" {
		return f.applyOptionsLimit(opts), nil
	}
	filtered := make([]wire.SelectOption, 0, len(opts))
	for _, opt := range opts {
		if strings.Contains(strings.ToLower(opt.Label), q) ||
			strings.Contains(strings.ToLower(opt.Value), q) {
			filtered = append(filtered, opt)
		}
	}
	return f.applyOptionsLimit(filtered), nil
}

func (f *Field) applyOptionsLimit(opts []wire.SelectOption) []wire.SelectOption {
	if limit := f.optionsLimit(); limit > 0 && len(opts) > limit {
		return opts[:limit]
	}
	return opts
}

func (f *Field) resolvedOptions(ec *EvalContext) []wire.SelectOption {
	var opts []wire.SelectOption
	if f.optionsFn != nil {
		opts = f.optionsFn(ec)
	} else if len(f.options) > 0 {
		opts = f.options
	} else if relName, _ := f.props["relationship"].(string); relName != "" && ec != nil && ec.LoadRelationshipOptions != nil {
		preload, _ := f.props["preload"].(bool)
		searchable, _ := f.props["searchable"].(bool)
		if preload || !searchable {
			titleAttr, _ := f.props["relationship_title_attribute"].(string)
			if loaded, err := ec.LoadRelationshipOptions(ec, relName, titleAttr, "", f.optionsLimit()); err == nil {
				opts = loaded
			}
		}
	}
	return f.decorateAndLimitOptions(opts)
}

func (f *Field) resolvedOptionsForValidation(ec *EvalContext) []wire.SelectOption {
	if f.optionsFn != nil {
		return f.optionsFn(ec)
	}
	if len(f.options) > 0 {
		return f.options
	}
	if relName, _ := f.props["relationship"].(string); relName != "" && ec != nil && ec.LoadRelationshipOptions != nil {
		titleAttr, _ := f.props["relationship_title_attribute"].(string)
		if loaded, err := ec.LoadRelationshipOptions(ec, relName, titleAttr, "", 1000); err == nil {
			return loaded
		}
	}
	return nil
}

func (f *Field) decorateAndLimitOptions(opts []wire.SelectOption) []wire.SelectOption {
	if len(opts) == 0 {
		return opts
	}
	opts = f.applyOptionsLimit(opts)
	colors, _ := f.props["colors"].(map[string]string)
	icons, _ := f.props["icons"].(map[string]string)
	allowHTML, _ := f.props["allow_html"].(bool)
	if len(colors) == 0 && len(icons) == 0 && !allowHTML {
		return opts
	}
	enriched := make([]wire.SelectOption, len(opts))
	for i, opt := range opts {
		if allowHTML {
			opt.Label = SanitizeHTML(opt.Label)
		}
		if opt.Color == "" && len(colors) > 0 {
			if c, ok := colors[opt.Value]; ok {
				opt.Color = c
			}
		}
		if opt.Icon == "" && len(icons) > 0 {
			if ic, ok := icons[opt.Value]; ok {
				opt.Icon = ic
			}
		}
		enriched[i] = opt
	}
	return enriched
}

// Evaluate builds a fresh wire.SchemaNode for the current request without mutating Field.
func (f *Field) Evaluate(ec *EvalContext) (wire.SchemaNode, error) {
	return f.evaluateWithPrefix(ec, "")
}

func (f *Field) evaluateWithPrefix(ec *EvalContext, relPrefix string) (wire.SchemaNode, error) {
	effPath := prefixPathIfNeeded(relPrefix, f.path)

	label := f.label
	if f.labelFn != nil {
		label = f.labelFn(ec)
	}
	helper := f.helperText
	if f.helperFn != nil {
		helper = f.helperFn(ec)
	}

	props := make(map[string]any, len(f.props)+6)
	for k, v := range f.props {
		props[k] = v
	}
	if opts := f.resolvedOptions(ec); len(opts) > 0 {
		props["options"] = opts
	}
	if len(f.prefixActs) > 0 {
		props["prefix_actions"] = f.prefixActs
	}
	if len(f.suffixActs) > 0 {
		props["suffix_actions"] = f.suffixActs
	}
	if len(f.hintActs) > 0 {
		props["hint_actions"] = f.hintActs
	}

	var children []wire.SchemaNode
	var err error
	if f.kind == "builder" {
		var blockTemplates map[string][]wire.SchemaNode
		children, blockTemplates, err = f.evaluateBuilderItems(ec, effPath)
		if len(blockTemplates) > 0 {
			props["block_templates"] = blockTemplates
		}
	} else if f.kind == "repeater" {
		var template []wire.SchemaNode
		children, template, err = f.evaluateRepeaterItems(ec, effPath)
		if len(template) > 0 {
			props["template"] = template
		}
	} else {
		children, err = evaluateNodesWithPrefix(f.children, ec, relPrefix)
	}
	if err != nil {
		return wire.SchemaNode{}, err
	}

	a11y := f.a11y
	if a11y == nil && helper != "" {
		a11y = &wire.A11yMeta{DescribedBy: f.id + "_hint"}
	}

	node := wire.SchemaNode{
		ID:          f.id,
		Kind:        f.kind,
		Path:        effPath,
		Label:       label,
		HelperText:  helper,
		Placeholder: f.placeholder,
		Visible:     f.IsVisible(ec),
		Disabled:    f.IsDisabled(ec),
		Required:    f.isRequired(ec),
		ColumnSpan:  f.columnSpan,
		Live:        f.live,
		A11y:        a11y,
		Children:    children,
	}
	if len(props) > 0 {
		node.Props = props
	}
	return node, nil
}

func (f *Field) isItemContainer() bool {
	return f != nil && (f.kind == "repeater" || f.kind == "builder")
}

// normalizeItems converts repeater/builder state into the UUID-keyed item map used by
// the wire protocol. Struct slices hydrate as []any; they are assigned stable
// generated keys before being sent to the client.
func (f *Field) normalizeItems(ec *EvalContext) map[string]any {
	return f.normalizeItemsAt(ec, f.path)
}

func (f *Field) normalizeItemsAt(ec *EvalContext, effPath string) map[string]any {
	if f == nil || !f.isItemContainer() {
		return nil
	}
	value := ec.Get(effPath)
	switch v := value.(type) {
	case map[string]any:
		return v
	case []any:
		items := make(map[string]any, len(v))
		for _, item := range v {
			if m, ok := itemAsMap(item); ok {
				items[uuid.NewString()] = m
			}
		}
		ec.Set(effPath, items)
		return items
	default:
		items := make(map[string]any)
		if value != nil {
			rv := reflect.ValueOf(value)
			if rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array {
				for i := 0; i < rv.Len(); i++ {
					if m, ok := itemAsMap(rv.Index(i).Interface()); ok {
						items[uuid.NewString()] = m
					}
				}
				ec.Set(effPath, items)
				return items
			}
			ec.Set(effPath, items)
		}
		return items
	}
}

func itemAsMap(item any) (map[string]any, bool) {
	if item == nil {
		return nil, false
	}
	if m, ok := item.(map[string]any); ok {
		return m, true
	}
	encoded, err := json.Marshal(item)
	if err != nil {
		return nil, false
	}
	var m map[string]any
	if err := json.Unmarshal(encoded, &m); err != nil {
		return nil, false
	}
	return m, true
}

func (f *Field) evaluateRepeaterItems(ec *EvalContext, effPath string) ([]wire.SchemaNode, []wire.SchemaNode, error) {
	items := f.normalizeItemsAt(ec, effPath)
	templateEC := f.itemContextAt(ec, map[string]any{}, effPath)
	template, err := evaluateNodesWithPrefix(f.children, templateEC, "")
	if err != nil {
		return nil, nil, err
	}

	keys := make([]string, 0, len(items))
	for key := range items {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	if len(keys) == 0 {
		return nil, template, nil
	}

	out := make([]wire.SchemaNode, 0, len(keys))
	for _, key := range keys {
		item, _ := items[key].(map[string]any)
		if item == nil {
			item = map[string]any{}
		}
		itemEC := f.itemContextAt(ec, item, effPath)
		nodes, err := evaluateNodesWithPrefix(f.children, itemEC, "")
		if err != nil {
			return nil, nil, err
		}
		prefixed := make([]wire.SchemaNode, 0, len(nodes))
		for _, node := range nodes {
			prefixed = append(prefixed, prefixSchemaNode(node, effPath+"."+key, key))
		}
		itemProps := map[string]any{"item_key": key}
		itemLabel := ""
		if f.itemLabelFn != nil {
			itemLabel = f.itemLabelFn(item)
			if itemLabel != "" {
				itemProps["item_label"] = itemLabel
			}
		}
		out = append(out, wire.SchemaNode{
			ID:       f.id + "_item_" + key,
			Kind:     "repeater_item",
			Path:     effPath + "." + key,
			Label:    itemLabel,
			Visible:  true,
			Props:    itemProps,
			Children: prefixed,
		})
	}
	return out, template, nil
}

func (f *Field) evaluateBuilderItems(ec *EvalContext, effPath string) ([]wire.SchemaNode, map[string][]wire.SchemaNode, error) {
	items := f.normalizeItemsAt(ec, effPath)
	blockTemplates := make(map[string][]wire.SchemaNode, len(f.blocks))
	for _, b := range f.blocks {
		templateEC := f.itemContextAt(ec, map[string]any{}, effPath)
		tplNodes, err := evaluateNodesWithPrefix(b.Children, templateEC, "")
		if err != nil {
			return nil, nil, err
		}
		blockTemplates[b.Type] = tplNodes
	}

	keys := make([]string, 0, len(items))
	for key := range items {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	if len(keys) == 0 {
		return nil, blockTemplates, nil
	}

	out := make([]wire.SchemaNode, 0, len(keys))
	for _, key := range keys {
		item, _ := items[key].(map[string]any)
		if item == nil {
			item = map[string]any{}
		}
		blockType, _ := item["type"].(string)
		block, ok := f.blocksByType[blockType]

		itemState, childPathPrefix := builderItemStateAndPrefix(effPath, key, item)
		var prefixed []wire.SchemaNode
		if ok {
			itemEC := f.itemContextAt(ec, itemState, effPath)
			nodes, err := evaluateNodesWithPrefix(block.Children, itemEC, "")
			if err != nil {
				return nil, nil, err
			}
			prefixed = make([]wire.SchemaNode, 0, len(nodes))
			for _, node := range nodes {
				prefixed = append(prefixed, prefixSchemaNode(node, childPathPrefix, key))
			}
		}

		itemProps := map[string]any{
			"item_key":   key,
			"block_type": blockType,
		}
		if block.Icon != "" {
			itemProps["block_icon"] = block.Icon
		}
		itemLabel := block.Label
		if f.itemLabelFn != nil {
			if custom := f.itemLabelFn(itemState); custom != "" {
				itemLabel = custom
				itemProps["item_label"] = custom
			}
		}
		out = append(out, wire.SchemaNode{
			ID:       f.id + "_item_" + key,
			Kind:     "builder_item",
			Path:     effPath + "." + key,
			Label:    itemLabel,
			Visible:  true,
			Props:    itemProps,
			Children: prefixed,
		})
	}
	return out, blockTemplates, nil
}

// builderItemStateAndPrefix supports both Filament's nested {"type": "...", "data": {...}}
// and flat {"type": "...", ...} builder item layouts.
func builderItemStateAndPrefix(containerPath, key string, item map[string]any) (map[string]any, string) {
	if dataMap, hasData := item["data"].(map[string]any); hasData {
		return dataMap, containerPath + "." + key + ".data"
	}
	return item, containerPath + "." + key
}

func (f *Field) itemContext(ec *EvalContext, state map[string]any) *EvalContext {
	return f.itemContextAt(ec, state, f.path)
}

func (f *Field) itemContextAt(ec *EvalContext, state map[string]any, containerPath string) *EvalContext {
	child := NewEvalContext(ec.Ctx)
	child.Operation = ec.Operation
	child.PanelID = ec.PanelID
	child.TenantID = ec.TenantID
	child.UserID = ec.UserID
	child.RecordKey = ec.RecordKey
	child.Locale = ec.Locale
	child.Record = ec.Record
	child.UploadStager = ec.UploadStager
	child.Translate = ec.Translate
	child.LoadRelationshipOptions = ec.LoadRelationshipOptions
	child.Parent = ec
	child.itemContainerPath = containerPath
	child.State = state
	return child
}

func prefixSchemaNode(node wire.SchemaNode, prefix, key string) wire.SchemaNode {
	if node.Path != "" {
		node.Path = prefix + "." + node.Path
	}
	if node.ID != "" {
		node.ID = node.ID + "_" + key
	}
	if len(node.Children) > 0 {
		children := make([]wire.SchemaNode, 0, len(node.Children))
		for _, child := range node.Children {
			children = append(children, prefixSchemaNode(child, prefix, key))
		}
		node.Children = children
	}
	return node
}

// --- Complete Filament v5 Form Field Constructors ---

func TextInput(path string) *Field      { return newField("text_input", path) }
func Textarea(path string) *Field       { return newField("textarea", path) }
func HiddenField(path string) *Field    { return newField("hidden", path) }
func Slider(path string) *Field         { return newField("slider", path) }
func ColorPicker(path string) *Field    { return newField("color_picker", path) }
func CodeEditor(path string) *Field     { return newField("code_editor", path) }
func Select(path string) *Field         { return newField("select", path) }
func Checkbox(path string) *Field       { return newField("checkbox", path) }
func CheckboxList(path string) *Field   { return newField("checkbox_list", path) }
func Toggle(path string) *Field         { return newField("toggle", path) }
func ToggleButtons(path string) *Field  { return newField("toggle_buttons", path) }
func Radio(path string) *Field          { return newField("radio", path) }
func DateTimePicker(path string) *Field { return newField("datetime_picker", path) }
func DatePicker(path string) *Field     { return newField("date_picker", path) }
func TimePicker(path string) *Field     { return newField("time_picker", path) }
func MarkdownEditor(path string) *Field { return newField("markdown_editor", path) }

// TableSelect renders a searchable tabular option picker (single or multiple) backed by Options or Relationship.
func TableSelect(path string) *Field { return newField("table_select", path).Searchable() }

// ModalTableSelect renders a modal-based searchable tabular option picker backed by Options or Relationship.
func ModalTableSelect(path string) *Field { return newField("modal_table_select", path).Searchable() }

// CustomField renders a custom React component registered in createFilagoReactApp.
func CustomField(path, component string) *Field {
	return newField("custom_field", path).Prop("component", component)
}

// ViewField is a Filament-compatible alias for CustomField rendering a registered custom component.
func ViewField(path, component string) *Field {
	return CustomField(path, component)
}

// FileUpload creates a file upload field. Configure its destination with Disk
// and Directory; the resource lifecycle commits staged tokens before dehydration.
func FileUpload(path string) *Field { return newField("file_upload", path) }

// UploadTarget reports the destination disk/directory configured for a
// FileUpload field. It returns ok=false for non-upload fields.
func (f *Field) UploadTarget() (disk string, directory string, ok bool) {
	if f == nil || f.kind != "file_upload" {
		return "", "", false
	}
	disk, _ = f.props["disk"].(string)
	directory, _ = f.props["directory"].(string)
	return disk, directory, true
}

// UploadMultiple reports whether this upload field accepts multiple files.
func (f *Field) UploadMultiple() bool {
	if f == nil {
		return false
	}
	v, _ := f.props["multiple"].(bool)
	return v
}
func TagsInput(path string) *Field { return newField("tags_input", path) }
func KeyValue(path string) *Field  { return newField("key_value", path) }

// RichEditor creates a rich HTML editor field with automatic server-side HTML sanitization.
func RichEditor(path string) *Field {
	f := newField("rich_editor", path)
	f.sanitizeHTML = true
	return f
}

// Repeater creates a UUID-keyed nested item repeater (`items.{uuid}.field`) preventing index-shift bugs.
func Repeater(path string, itemSchema ...Node) *Field {
	f := newField("repeater", path)
	f.props["uuid_keyed"] = true
	f.children = append(f.children, itemSchema...)
	return f
}

// NewRepeaterItemKey generates a fresh UUID key for Repeater item state maps.
func NewRepeaterItemKey() string {
	return uuid.NewString()
}

// BuilderBlock defines one block type selectable inside BuilderField.
type BuilderBlock struct {
	Type     string
	Label    string
	Icon     string
	Children []Node
}

// BuilderField creates a Filament Builder field supporting typed repeatable content blocks.
func BuilderField(path string, blocks ...BuilderBlock) *Field {
	f := newField("builder", path)
	f.props["uuid_keyed"] = true
	f.blocks = make([]BuilderBlock, 0, len(blocks))
	f.blocksByType = make(map[string]BuilderBlock, len(blocks))
	blockMeta := make([]map[string]any, 0, len(blocks))
	for _, b := range blocks {
		bCopy := BuilderBlock{
			Type:     b.Type,
			Label:    b.Label,
			Icon:     b.Icon,
			Children: append([]Node(nil), b.Children...),
		}
		f.blocks = append(f.blocks, bCopy)
		f.blocksByType[b.Type] = bCopy
		blockMeta = append(blockMeta, map[string]any{
			"type":  b.Type,
			"label": b.Label,
			"icon":  b.Icon,
		})
	}
	f.props["blocks"] = blockMeta
	return f
}
