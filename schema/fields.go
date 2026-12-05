package schema

import (
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/itbm-labs/filago/wire"
)

// Field is an immutable-after-boot ReactiveNode implementing all Filago form inputs.
type Field struct {
	id           string
	kind         string
	path         string
	label        string
	labelFn      func(*EvalContext) string
	helperText   string
	helperFn     func(*EvalContext) string
	placeholder  string
	defaultVal   any
	hasDefault   bool
	defaultFn    func(*EvalContext) any
	requiredFn   func(*EvalContext) bool
	disabledFn   func(*EvalContext) bool
	visibleFn    func(*EvalContext) bool
	dehydratedFn func(*EvalContext) bool
	live         *wire.LiveConfig
	columnSpan   *wire.ResponsiveSpan
	a11y         *wire.A11yMeta
	rules        []Rule
	onUpdated    func(ec *EvalContext, oldVal, newVal any) error
	options      []wire.SelectOption
	optionsFn    func(*EvalContext) []wire.SelectOption
	searchFn     func(ec *EvalContext, search string) ([]wire.SelectOption, error)
	prefixActs   []InlineActionRef
	suffixActs   []InlineActionRef
	props        map[string]any
	children     []Node
	sanitizeHTML bool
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

// Dehydrated controls whether this field's value is written back to the model on submit.
func (f *Field) Dehydrated(d bool) *Field {
	f.dehydratedFn = func(*EvalContext) bool { return d }
	return f
}

// DehydratedFn computes dehydration eligibility dynamically per request.
func (f *Field) DehydratedFn(fn func(*EvalContext) bool) *Field {
	f.dehydratedFn = fn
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

// --- Rich / Upload / Repeater helpers ---

func (f *Field) Rows(n int) *Field {
	f.props["rows"] = n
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

func (f *Field) CustomBlocks(blocks ...string) *Field {
	f.props["custom_blocks"] = blocks
	return f
}

func (f *Field) MergeTags(tags ...string) *Field {
	f.props["merge_tags"] = tags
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
	f.props["accepted_file_types"] = mimes
	return f
}

func (f *Field) MaxSizeKB(kb int64) *Field {
	f.props["max_size_kb"] = kb
	return f
}

func (f *Field) ImageEditor() *Field {
	f.props["image_editor"] = true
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
	return out
}

func (f *Field) SearchOptions(ec *EvalContext, search string) ([]wire.SelectOption, error) {
	if f.searchFn != nil {
		return f.searchFn(ec, search)
	}
	opts := f.resolvedOptions(ec)
	q := strings.ToLower(strings.TrimSpace(search))
	if q == "" {
		return opts, nil
	}
	filtered := make([]wire.SelectOption, 0, len(opts))
	for _, opt := range opts {
		if strings.Contains(strings.ToLower(opt.Label), q) ||
			strings.Contains(strings.ToLower(opt.Value), q) {
			filtered = append(filtered, opt)
		}
	}
	return filtered, nil
}

func (f *Field) resolvedOptions(ec *EvalContext) []wire.SelectOption {
	if f.optionsFn != nil {
		return f.optionsFn(ec)
	}
	return f.options
}

// Evaluate builds a fresh wire.SchemaNode for the current request without mutating Field.
func (f *Field) Evaluate(ec *EvalContext) (wire.SchemaNode, error) {
	label := f.label
	if f.labelFn != nil {
		label = f.labelFn(ec)
	}
	helper := f.helperText
	if f.helperFn != nil {
		helper = f.helperFn(ec)
	}

	props := make(map[string]any, len(f.props)+4)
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

	children, err := evaluateNodes(f.children, ec)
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
		Path:        f.path,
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
func FileUpload(path string) *Field     { return newField("file_upload", path) }
func TagsInput(path string) *Field      { return newField("tags_input", path) }
func KeyValue(path string) *Field       { return newField("key_value", path) }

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
	blockMeta := make([]map[string]any, 0, len(blocks))
	for _, b := range blocks {
		blockMeta = append(blockMeta, map[string]any{
			"type":  b.Type,
			"label": b.Label,
			"icon":  b.Icon,
		})
		f.children = append(f.children, newLayout("builder_block", fmt.Sprintf("block_%s_%s", slugifyID(path), slugifyID(b.Type)), b.Label).
			Icon(b.Icon).
			Prop("block_type", b.Type).
			Schema(b.Children...))
	}
	f.props["blocks"] = blockMeta
	return f
}
