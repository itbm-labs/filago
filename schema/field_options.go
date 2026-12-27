package schema

import (
	"cmp"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/itbm-labs/filago/internal/convert"
	"github.com/itbm-labs/filago/internal/dotpath"
	"github.com/itbm-labs/filago/internal/optional"
	"github.com/itbm-labs/filago/internal/report"
	"github.com/itbm-labs/filago/wire"
)

func (f *Field) Options(opts ...wire.SelectOption) *Field {
	f.options = slices.Clone(opts)
	return f
}

// OptionsMap sets static options from a value-to-label map, sorted by label.
func (f *Field) OptionsMap(m map[string]string) *Field {
	opts := make([]wire.SelectOption, 0, len(m))
	for k, v := range m {
		opts = append(opts, wire.SelectOption{Value: k, Label: v})
	}
	slices.SortFunc(opts, func(a, b wire.SelectOption) int {
		return cmp.Or(strings.Compare(a.Label, b.Label), strings.Compare(a.Value, b.Value))
	})
	f.options = opts
	return f
}

func (f *Field) OptionsFn(fn func(*EvalContext) []wire.SelectOption) *Field {
	f.optionsFn = fn
	return f
}

func (f *Field) Searchable(enabled ...bool) *Field {
	f.props["searchable"] = optional.Bool(enabled)
	return f
}

// GetSearchResultsUsing sets the function that finds options for the text that the user types.
// Filago cannot check a submitted value against such a search, so add a Rule that does it.
func (f *Field) GetSearchResultsUsing(fn func(ec *EvalContext, search string) ([]wire.SelectOption, error)) *Field {
	f.searchFn = fn
	f.props["searchable"] = true
	f.props["async_options"] = true
	return f
}

func (f *Field) Multiple(enabled ...bool) *Field {
	f.props["multiple"] = optional.Bool(enabled)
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
	f.props["preload"] = optional.Bool(enabled)
	return f
}

func (f *Field) Native(enabled ...bool) *Field {
	f.props["native"] = optional.Bool(enabled)
	return f
}

func (f *Field) OptionsLimit(n int) *Field {
	f.props["options_limit"] = n
	return f
}

func (f *Field) AllowHTML(enabled ...bool) *Field {
	f.props["allow_html"] = optional.Bool(enabled)
	return f
}

func (f *Field) SelectablePlaceholder(enabled ...bool) *Field {
	f.props["selectable_placeholder"] = optional.Bool(enabled)
	return f
}

func (f *Field) BulkToggleable(enabled ...bool) *Field {
	f.props["bulk_toggleable"] = optional.Bool(enabled)
	return f
}

func (f *Field) Colors(m map[string]string) *Field {
	f.props["colors"] = maps.Clone(m)
	return f
}

func (f *Field) Icons(m map[string]string) *Field {
	f.props["icons"] = maps.Clone(m)
	return f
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
	return slices.ContainsFunc(f.suffixActs, isCreateOption)
}

func isCreateOption(act InlineActionRef) bool { return act.Name == "createOption" }

func (f *Field) validateChoiceValue(ec *EvalContext, label string, value any) string {
	// The option list of a field with its own search holds only some of the options, so a value
	// that is not in the list can be valid.
	if isEmptyValue(value) || f.searchFn != nil {
		return ""
	}
	values := choiceValues(value)
	allowed, known := f.selectableValues(ec, values)
	if !known {
		return ""
	}
	for _, v := range values {
		if _, ok := allowed[v]; !ok {
			return ec.invalid("validation.in", "The selected :attribute is invalid.", label, nil)
		}
	}
	return ""
}

// choiceValues returns the option values that a choice field holds.
func choiceValues(value any) []string {
	if isEmptyValue(value) {
		return nil
	}
	if list, ok := value.([]string); ok {
		return list
	}
	rv := reflect.ValueOf(value)
	if rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array {
		return []string{convert.Display(value)}
	}
	values := make([]string, 0, rv.Len())
	for i := range rv.Len() {
		if item := rv.Index(i).Interface(); item != nil {
			values = append(values, convert.Display(item))
		}
	}
	return values
}

// selectableValues returns which of values the user can select. The second result is false
// when the field has no source of options to compare with.
func (f *Field) selectableValues(ec *EvalContext, values []string) (map[string]struct{}, bool) {
	var opts []wire.SelectOption
	allowed := make(map[string]struct{}, len(values))
	switch {
	case f.optionsFn != nil:
		opts = f.optionsFn(ec)
	case len(f.options) > 0 && f.hasCreateOptionAction():
		// A new option is not in the fixed list.
		return nil, false
	case len(f.options) > 0:
		opts = f.options
	case f.usesRelationshipOptions(ec):
		// A record can keep a related record that the user cannot select now, for example
		// one that is in the trash.
		if stored, ok := dotpath.Lookup(ec.StoredState, cmp.Or(ec.currentPath, f.path)); ok {
			for _, v := range choiceValues(stored) {
				allowed[v] = struct{}{}
			}
		}
		opts = f.relationshipOptionsByKey(ec, values)
	default:
		return nil, false
	}
	for _, opt := range opts {
		if !opt.Disabled {
			allowed[opt.Value] = struct{}{}
		}
	}
	return allowed, true
}

func (f *Field) optionsLimit() int {
	limit, _ := f.props["options_limit"].(int)
	return max(limit, 0)
}

func (f *Field) SearchOptions(ec *EvalContext, search string) ([]wire.SelectOption, error) {
	switch {
	case f.searchFn != nil:
		opts, err := f.searchFn(ec, search)
		return f.decorateOptions(f.applyOptionsLimit(opts)), err
	case f.usesRelationshipOptions(ec):
		opts, err := ec.LoadRelationshipOptions(ec, f.relationshipQuery(search))
		return f.decorateOptions(f.applyOptionsLimit(opts)), err
	}
	opts := f.listedOptions(ec)
	if query := strings.ToLower(strings.TrimSpace(search)); query != "" {
		opts = slices.DeleteFunc(slices.Clone(opts), func(opt wire.SelectOption) bool {
			return !strings.Contains(strings.ToLower(opt.Label), query) &&
				!strings.Contains(strings.ToLower(opt.Value), query)
		})
	}
	return f.decorateOptions(f.applyOptionsLimit(opts)), nil
}

func (f *Field) applyOptionsLimit(opts []wire.SelectOption) []wire.SelectOption {
	if limit := f.optionsLimit(); limit > 0 && len(opts) > limit {
		return opts[:limit]
	}
	return opts
}

// listedOptions returns the options that the field declares itself.
func (f *Field) listedOptions(ec *EvalContext) []wire.SelectOption {
	if f.optionsFn != nil {
		return f.optionsFn(ec)
	}
	return ec.TranslateOptions(f.options)
}

func (f *Field) usesRelationshipOptions(ec *EvalContext) bool {
	relation, _ := f.props["relationship"].(string)
	return relation != "" && f.optionsFn == nil && len(f.options) == 0 && ec.LoadRelationshipOptions != nil
}

func (f *Field) relationshipQuery(search string) RelationshipOptionsQuery {
	relation, _ := f.props["relationship"].(string)
	titleAttr, _ := f.props["relationship_title_attribute"].(string)
	return RelationshipOptionsQuery{
		Relation:       relation,
		TitleAttribute: titleAttr,
		Search:         search,
		Limit:          f.optionsLimit(),
	}
}

// relationshipOptionsByKey loads the options for keys. It reports an error and returns no
// options, so that a value that cannot be checked is not accepted.
func (f *Field) relationshipOptionsByKey(ec *EvalContext, keys []string) []wire.SelectOption {
	if len(keys) == 0 {
		return nil
	}
	query := f.relationshipQuery("")
	query.Keys = keys
	opts, err := ec.LoadRelationshipOptions(ec, query)
	if err != nil {
		report.Error(ec.Ctx, err)
		return nil
	}
	return opts
}

// evaluateOptions adds the options to show for the value at path to props. The options that
// are selected are always in the list, because the client needs their labels.
func (f *Field) evaluateOptions(ec *EvalContext, path string, props map[string]any) {
	selected := choiceValues(ec.Get(path))
	notIn := func(shown []wire.SelectOption) []string {
		return slices.DeleteFunc(slices.Clone(selected), func(key string) bool {
			return slices.ContainsFunc(shown, func(opt wire.SelectOption) bool { return opt.Value == key })
		})
	}

	var shown []wire.SelectOption
	if f.usesRelationshipOptions(ec) {
		preload, _ := f.props["preload"].(bool)
		searchable, _ := f.props["searchable"].(bool)
		if preload || !searchable {
			opts, err := ec.LoadRelationshipOptions(ec, f.relationshipQuery(""))
			report.Error(ec.Ctx, err)
			shown = f.applyOptionsLimit(opts)
		}
		shown = append(slices.Clip(shown), f.relationshipOptionsByKey(ec, notIn(shown))...)
	} else {
		all := f.listedOptions(ec)
		shown = f.applyOptionsLimit(all)
		if hidden := all[len(shown):]; len(hidden) > 0 {
			// The client has only a part of the options, so the server searches them.
			props["async_options"] = true
			missing := notIn(shown)
			shown = slices.Clip(shown)
			for _, opt := range hidden {
				if slices.Contains(missing, opt.Value) {
					shown = append(shown, opt)
				}
			}
		}
	}
	if len(shown) > 0 {
		props["options"] = f.decorateOptions(shown)
	}
}

func (f *Field) decorateOptions(opts []wire.SelectOption) []wire.SelectOption {
	if len(opts) == 0 {
		return opts
	}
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
		opt.Color = cmp.Or(opt.Color, colors[opt.Value])
		opt.Icon = cmp.Or(opt.Icon, icons[opt.Value])
		enriched[i] = opt
	}
	return enriched
}
