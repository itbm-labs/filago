package schema

import (
	"maps"
	"slices"

	"github.com/itbm-labs/filago/internal/naming"
	"github.com/itbm-labs/filago/internal/optional"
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
	blocksByType     map[string]*BuilderBlock
	sanitizeHTML     bool
}

func newField(kind, path string) *Field {
	return &Field{
		id:    "field_" + slugifyID(path),
		kind:  kind,
		path:  path,
		label: naming.HumanizePath(path),
		props: make(map[string]any),
	}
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

// Default sets the value for a form that has no value at path. A record that holds nil keeps
// it.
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
	if count, _ := f.props["default_items"].(int); count > 0 {
		items := make(map[string]any, count)
		for range count {
			items[newItemKey()] = map[string]any{}
		}
		return items, true
	}
	return nil, false
}

// Required marks the field required both in UI metadata and server validation.
func (f *Field) Required(req ...bool) *Field {
	f.requiredFn = func(*EvalContext) bool { return optional.Bool(req) }
	return f
}

// RequiredFn computes dynamic requirement per request.
func (f *Field) RequiredFn(fn func(*EvalContext) bool) *Field {
	f.requiredFn = fn
	return f
}

// Disabled disables the field statically.
func (f *Field) Disabled(d ...bool) *Field {
	f.disabledFn = func(*EvalContext) bool { return optional.Bool(d) }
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
	return f.Visible(!optional.Bool(h))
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
	f.columnSpan = &span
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
	f.props["read_only"] = optional.Bool(ro)
	return f
}

// AutoFocus focuses the input when the form mounts.
func (f *Field) AutoFocus(enabled ...bool) *Field {
	f.props["auto_focus"] = optional.Bool(enabled)
	return f
}

// Autocomplete sets the HTML autocomplete attribute value (e.g., "email", "off").
func (f *Field) Autocomplete(val string) *Field {
	f.props["autocomplete"] = val
	return f
}

// Datalist attaches autocomplete suggestions rendered via an HTML <datalist>.
func (f *Field) Datalist(options ...string) *Field {
	f.props["datalist"] = slices.Clone(options)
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
	maps.Copy(merged, existing)
	maps.Copy(merged, attrs)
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
	f.a11y = &meta
	return f
}

func (f *Field) IsDehydrated(ec *EvalContext) bool {
	if f.dehydratedFn == nil {
		return true
	}
	return f.dehydratedFn(ec)
}

func (f *Field) IsDisabled(ec *EvalContext) bool {
	return ec.ReadOnly || (f.disabledFn != nil && f.disabledFn(ec))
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
	if ec.currentPath == "" {
		ec.currentPath = f.path
		defer func() { ec.currentPath = "" }()
	}
	label := f.resolvedLabel(ec)
	var out []string
	check := func(rule Rule) {
		if msg := rule(ec, label, value); msg != "" {
			out = append(out, msg)
		}
	}
	if f.isRequired(ec) {
		check(Required())
	}
	for _, rule := range f.rules {
		check(rule)
	}
	if f.isChoiceField() {
		check(f.validateChoiceValue)
	}
	if f.kind == "file_upload" {
		out = append(out, f.validateUploadValue(ec, label, value)...)
	}
	return out
}

// Evaluate builds a fresh wire.SchemaNode for the current request without mutating Field.
func (f *Field) Evaluate(ec *EvalContext) (wire.SchemaNode, error) {
	return f.evaluateWithPrefix(ec, "")
}

// resolvedLabel returns the label for the request. A label from LabelFn is not translated,
// because the function has the EvalContext.
func (f *Field) resolvedLabel(ec *EvalContext) string {
	if f.labelFn != nil {
		return f.labelFn(ec)
	}
	return ec.Text(f.label)
}

func (f *Field) evaluateWithPrefix(ec *EvalContext, relPrefix string) (wire.SchemaNode, error) {
	effPath := prefixPathIfNeeded(relPrefix, f.path)

	label := f.resolvedLabel(ec)
	helper := ec.Text(f.helperText)
	if f.helperFn != nil {
		helper = f.helperFn(ec)
	}

	props := ec.nodeProps(f.props)
	f.evaluateOptions(ec, effPath, props)
	disabled := f.IsDisabled(ec)
	suffixActs := f.suffixActs
	if disabled {
		// The field cannot take the new option.
		suffixActs = slices.DeleteFunc(slices.Clone(suffixActs), isCreateOption)
	}
	ec.addActions(props, "prefix_actions", f.prefixActs)
	ec.addActions(props, "suffix_actions", suffixActs)
	ec.addActions(props, "hint_actions", f.hintActs)

	f.evaluateDateLimits(ec, props)

	var children []wire.SchemaNode
	var err error
	if f.isItemContainer() {
		itemsEC := *ec
		readOnly, _ := props["read_only"].(bool)
		itemsEC.ReadOnly = disabled || readOnly
		children, err = f.evaluateItems(&itemsEC, effPath, props)
	} else {
		children, err = evaluateNodes(f.children, ec, relPrefix)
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
		Placeholder: ec.Text(f.placeholder),
		Visible:     f.IsVisible(ec),
		Disabled:    disabled,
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
