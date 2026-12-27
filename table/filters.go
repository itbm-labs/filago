package table

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/internal/convert"
	"github.com/itbm-labs/filago/internal/naming"
	"github.com/itbm-labs/filago/internal/optional"
	"github.com/itbm-labs/filago/internal/report"
	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/wire"
)

// QueryBuilderRule defines one allowed field constraint inside QueryBuilderFilter.
type QueryBuilderRule struct {
	Column    string              `json:"column"`
	Label     string              `json:"label"`
	Kind      string              `json:"kind,omitempty"` // "text" | "number" | "boolean" | "date" | "select"
	Operators []string            `json:"operators"`
	Options   []wire.SelectOption `json:"options,omitempty"`
}

// TextConstraint creates a typed text QueryBuilderRule supporting string matching and null checks.
func TextConstraint(col, label string) QueryBuilderRule {
	return newConstraint(col, label, "text", "eq", "neq", "contains", "not_contains", "starts_with", "ends_with", "null", "not_null")
}

// NumberConstraint creates a typed numeric QueryBuilderRule supporting comparisons, range, and null checks.
func NumberConstraint(col, label string) QueryBuilderRule {
	return newConstraint(col, label, "number", "eq", "neq", "gt", "gte", "lt", "lte", "between", "null", "not_null")
}

// BooleanConstraint creates a typed boolean QueryBuilderRule supporting is_true, is_false, equality, and null checks.
func BooleanConstraint(col, label string) QueryBuilderRule {
	return newConstraint(col, label, "boolean", "is_true", "is_false", "eq", "neq", "null", "not_null")
}

// DateConstraint creates a typed date QueryBuilderRule supporting date comparisons, ranges, and null checks.
func DateConstraint(col, label string) QueryBuilderRule {
	return newConstraint(col, label, "date",
		"date_eq", "date_gt", "date_lt", "eq", "neq", "gt", "gte", "lt", "lte", "between", "null", "not_null")
}

// SelectConstraint creates a typed select QueryBuilderRule supporting single/multi option matching and null checks.
func SelectConstraint(col, label string, opts ...wire.SelectOption) QueryBuilderRule {
	rule := newConstraint(col, label, "select", "eq", "neq", "in", "not_in", "null", "not_null")
	rule.Options = slices.Clone(opts)
	return rule
}

func newConstraint(col, label, kind string, operators ...string) QueryBuilderRule {
	return QueryBuilderRule{Column: col, Label: cmp.Or(label, naming.HumanizePath(col)), Kind: kind, Operators: operators}
}

// Filter defines an immutable server-validated table filter (Toggle, Select, Ternary, Trashed, Form, or QueryBuilder).
type Filter struct {
	key           string
	kind          string // "toggle" | "select" | "ternary" | "trashed" | "form" | "query_builder"
	label         string
	column        string
	multiple      bool
	searchable    bool
	nullable      bool
	placeholder   string
	defaultVal    any
	hasDefault    bool
	indicateFn    func(val any) string
	options       []wire.SelectOption
	qbRules       map[string]QueryBuilderRule
	qbRuleList    []QueryBuilderRule
	compileFn     func(value any) ([]data.FilterClause, string)
	formBP        *schema.Blueprint
	formCompileFn func(ec *schema.EvalContext, state map[string]any) ([]data.FilterClause, []wire.FilterIndicator)
}

// Key returns the filter identifier.
func (f *Filter) Key() string { return f.key }

// Kind returns the filter kind ("toggle", "select", "ternary", "trashed", "form", or "query_builder").
func (f *Filter) Kind() string { return f.kind }

// DefaultValue returns the configured default value, if any.
func (f *Filter) DefaultValue() (any, bool) {
	return f.defaultVal, f.hasDefault
}

// NewFilter creates a boolean toggle filter targeting a server-side clause.
func NewFilter(key string, compile func(active bool) []data.FilterClause) *Filter {
	var f *Filter
	f = &Filter{
		key:    key,
		kind:   "toggle",
		label:  naming.HumanizePath(key),
		column: key,
		compileFn: func(value any) ([]data.FilterClause, string) {
			active, ok := value.(bool)
			if !ok {
				active = convert.Display(value) == "true" || convert.Display(value) == "1"
			}
			if !active {
				return nil, ""
			}
			return compile(true), f.label
		},
	}
	return f
}

// SelectFilter filters column against one or more allowed values.
func SelectFilter(key string, opts ...wire.SelectOption) *Filter {
	return &Filter{
		key:     key,
		kind:    "select",
		label:   naming.HumanizePath(key),
		column:  key,
		options: slices.Clone(opts),
	}
}

// TernaryFilter filters a boolean/nullable column by "true", "false", or "" (all).
func TernaryFilter(key string) *Filter {
	return &Filter{
		key:         key,
		kind:        "ternary",
		label:       naming.HumanizePath(key),
		column:      key,
		placeholder: "All",
		options: []wire.SelectOption{
			{Value: "", Label: "All"},
			{Value: "true", Label: "Yes"},
			{Value: "false", Label: "No"},
		},
	}
}

// TrashedFilter toggles soft-deleted record visibility ("", "with", "only").
func TrashedFilter() *Filter {
	return &Filter{
		key:         "trashed",
		kind:        "trashed",
		label:       "Trashed",
		placeholder: "Without trashed",
		options: []wire.SelectOption{
			{Value: "", Label: "Without trashed"},
			{Value: "with", Label: "With trashed"},
			{Value: "only", Label: "Only trashed"},
		},
	}
}

// FormFilter builds a custom schema-backed filter whose UI embeds bp nodes evaluated via schema.Evaluate.
func FormFilter(
	key string,
	bp *schema.Blueprint,
	compile func(state map[string]any) ([]data.FilterClause, []wire.FilterIndicator),
) *Filter {
	f := &Filter{
		key:    key,
		kind:   "form",
		label:  naming.HumanizePath(key),
		column: key,
		formBP: bp,
	}
	if compile != nil {
		f.formCompileFn = func(_ *schema.EvalContext, state map[string]any) ([]data.FilterClause, []wire.FilterIndicator) {
			return compile(state)
		}
	}
	return f
}

// DateRangeFilter creates a FormFilter with "from" and "until" DatePicker fields targeting column.
func DateRangeFilter(key, column string) *Filter {
	f := FormFilter(key, schema.NewBlueprint(
		schema.DatePicker("from").Label("From"),
		schema.DatePicker("until").Label("Until"),
	), nil)
	f.column = cmp.Or(column, key)
	f.formCompileFn = func(ec *schema.EvalContext, state map[string]any) ([]data.FilterClause, []wire.FilterIndicator) {
		var clauses []data.FilterClause
		var indicators []wire.FilterIndicator
		add := func(field, text string, clause func(bound any) data.FilterClause) {
			bound, date := normalizeDateBound(state[field])
			if date == "" {
				return
			}
			clauses = append(clauses, clause(bound))
			indicators = append(indicators, wire.FilterIndicator{
				Filter:    f.key,
				Label:     ec.Text(text, map[string]any{"filter": ec.Text(f.label), "date": date}),
				RemoveKey: f.key + "." + field,
			})
		}
		add("from", ":filter from :date", func(from any) data.FilterClause {
			return data.FilterClause{Key: f.column, Operator: "gte", Value: from}
		})
		add("until", ":filter until :date", func(until any) data.FilterClause { return untilClause(f.column, until) })
		return clauses, indicators
	}
	return f
}

// untilClause matches dates up to and including until. For a date without a time, it
// compares with the start of the next day so that the whole last day is included.
func untilClause(column string, until any) data.FilterClause {
	if s, ok := until.(string); ok {
		if day, err := time.Parse(time.DateOnly, s); err == nil {
			return data.FilterClause{Key: column, Operator: "lt", Value: day.AddDate(0, 0, 1).Format(time.DateOnly)}
		}
	}
	return data.FilterClause{Key: column, Operator: "lte", Value: until}
}

func normalizeDateBound(raw any) (any, string) {
	switch t := raw.(type) {
	case time.Time:
		if t.IsZero() {
			return nil, ""
		}
		return t, t.Format(time.DateOnly)
	case *time.Time:
		if t == nil {
			return nil, ""
		}
		return normalizeDateBound(*t)
	default:
		s := strings.TrimSpace(convert.Display(raw))
		return s, s
	}
}

// QueryBuilderFilter allows nested AND/OR rule groups strictly validated against registered rules.
func QueryBuilderFilter(key string, rules ...QueryBuilderRule) *Filter {
	ruleMap := make(map[string]QueryBuilderRule, len(rules))
	ruleList := make([]QueryBuilderRule, 0, len(rules))
	for _, r := range rules {
		r.Label = cmp.Or(r.Label, naming.HumanizePath(r.Column))
		r.Kind = cmp.Or(r.Kind, "text")
		r.Operators = slices.Clone(r.Operators)
		if len(r.Operators) == 0 {
			r.Operators = []string{"eq", "neq", "contains", "gt", "gte", "lt", "lte", "in", "null", "not_null"}
		}
		r.Options = slices.Clone(r.Options)
		ruleMap[r.Column] = r
		ruleList = append(ruleList, r)
	}
	return &Filter{
		key:        key,
		kind:       "query_builder",
		label:      "Query Builder",
		qbRules:    ruleMap,
		qbRuleList: ruleList,
	}
}

func (f *Filter) Label(label string) *Filter {
	f.label = label
	return f
}

func (f *Filter) Column(col string) *Filter {
	f.column = col
	return f
}

func (f *Filter) Multiple(v ...bool) *Filter {
	f.multiple = optional.Bool(v)
	return f
}

// Default configures a default filter value applied whenever the filter is absent from request params.
func (f *Filter) Default(val any) *Filter {
	f.defaultVal = val
	f.hasDefault = true
	return f
}

// IndicateUsing customizes the removable indicator chip label for this filter.
// Returning an empty string suppresses the indicator chip.
func (f *Filter) IndicateUsing(fn func(val any) string) *Filter {
	f.indicateFn = fn
	return f
}

// Searchable enables searchable option filtering on SelectFilter UIs.
func (f *Filter) Searchable(v ...bool) *Filter {
	f.searchable = optional.Bool(v)
	return f
}

// TrueLabel customizes the "true" option and indicator label on a TernaryFilter.
func (f *Filter) TrueLabel(label string) *Filter { return f.labelOption("true", label) }

// FalseLabel customizes the "false" option and indicator label on a TernaryFilter.
func (f *Filter) FalseLabel(label string) *Filter { return f.labelOption("false", label) }

// Placeholder sets the placeholder/blank option label for select and ternary filters.
func (f *Filter) Placeholder(label string) *Filter {
	f.placeholder = label
	return f.labelOption("", label)
}

func (f *Filter) labelOption(value, label string) *Filter {
	for i := range f.options {
		if f.options[i].Value == value {
			f.options[i].Label = label
		}
	}
	return f
}

// Nullable switches a TernaryFilter from boolean equality to nullability checks
// ("true" -> "not_null", "false" -> "null").
func (f *Filter) Nullable(v ...bool) *Filter {
	f.nullable = optional.Bool(v)
	return f
}

// indicate returns the label that shows the active filter, or nothing when the label is empty.
func (f *Filter) indicate(value any, label string) []wire.FilterIndicator {
	if f.indicateFn != nil {
		label = f.indicateFn(value)
	}
	if label == "" {
		return nil
	}
	return []wire.FilterIndicator{{Filter: f.key, Label: label, RemoveKey: f.key}}
}

// compileAll returns the query conditions for a filter value and the labels that show it.
func (f *Filter) compileAll(ec *schema.EvalContext, raw any) ([]data.FilterClause, []wire.FilterIndicator) {
	switch f.kind {
	case "form":
		return f.compileForm(ec, raw)
	case "toggle":
		if clauses, label := f.compileFn(raw); len(clauses) > 0 {
			return clauses, f.indicate(raw, ec.Text(label))
		}
	case "select":
		return f.compileSelect(ec, raw)
	case "ternary":
		return f.compileTernary(ec, raw)
	case "query_builder":
		if group, ok := f.parseQueryBuilderNode(raw, 0); ok {
			label := ec.Text(":filter active", map[string]any{"filter": ec.Text(f.label)})
			return []data.FilterClause{group}, f.indicate(raw, label)
		}
	}
	return nil, nil
}

func (f *Filter) compileForm(ec *schema.EvalContext, raw any) ([]data.FilterClause, []wire.FilterIndicator) {
	state, ok := raw.(map[string]any)
	if !ok || len(state) == 0 || f.formCompileFn == nil {
		return nil, nil
	}
	clauses, indicators := f.formCompileFn(ec, state)
	if len(clauses) == 0 {
		return nil, nil
	}
	if f.indicateFn != nil {
		return clauses, f.indicate(state, "")
	}
	indicators = slices.Clone(indicators)
	for i := range indicators {
		indicators[i].Filter = cmp.Or(indicators[i].Filter, f.key)
		indicators[i].RemoveKey = cmp.Or(indicators[i].RemoveKey, f.key)
	}
	return clauses, indicators
}

func (f *Filter) compileSelect(ec *schema.EvalContext, raw any) ([]data.FilterClause, []wire.FilterIndicator) {
	if values, isList := convert.Labels(raw); isList {
		if len(values) == 0 {
			return nil, nil
		}
		return []data.FilterClause{{Key: f.column, Operator: "in", Value: values}},
			f.indicate(values, f.selectionLabel(ec, values))
	}
	value := convert.Display(raw)
	if value == "" {
		return nil, nil
	}
	return []data.FilterClause{{Key: f.column, Operator: "eq", Value: value}},
		f.indicate(value, f.selectionLabel(ec, []string{value}))
}

func (f *Filter) compileTernary(ec *schema.EvalContext, raw any) ([]data.FilterClause, []wire.FilterIndicator) {
	var isTrue bool
	switch strings.ToLower(strings.TrimSpace(convert.Display(raw))) {
	case "true", "1":
		isTrue = true
	case "false", "0":
	default:
		return nil, nil
	}
	clause := data.FilterClause{Key: f.column, Operator: "eq", Value: isTrue}
	if f.nullable {
		clause = data.FilterClause{Key: f.column, Operator: "null"}
		if isTrue {
			clause.Operator = "not_null"
		}
	}
	return []data.FilterClause{clause}, f.indicate(raw, f.selectionLabel(ec, []string{strconv.FormatBool(isTrue)}))
}

// maxQueryBuilderDepth is the highest number of groups inside each other in a QueryBuilder.
const maxQueryBuilderDepth = 32

// parseQueryBuilderNode returns the condition for one rule or group that the client sent. It
// leaves out the rules that the filter does not allow.
func (f *Filter) parseQueryBuilderNode(raw any, depth int) (data.FilterClause, bool) {
	node, ok := raw.(map[string]any)
	if !ok || depth > maxQueryBuilderDepth {
		return data.FilterClause{}, false
	}
	if children, _ := node["children"].([]any); len(children) > 0 {
		group := data.FilterClause{Combiner: "and"}
		if combiner, _ := node["combiner"].(string); strings.EqualFold(combiner, "or") {
			group.Combiner = "or"
		}
		for _, child := range children {
			if clause, ok := f.parseQueryBuilderNode(child, depth+1); ok {
				group.Children = append(group.Children, clause)
			}
		}
		return group, len(group.Children) > 0
	}

	key, _ := node["key"].(string)
	operator, _ := node["operator"].(string)
	operator = strings.ToLower(strings.TrimSpace(operator))
	rule, ok := f.qbRules[key]
	if !ok || !slices.Contains(rule.Operators, operator) {
		return data.FilterClause{}, false
	}
	clause := data.FilterClause{Key: rule.Column, Operator: operator, Value: node["value"]}
	switch operator {
	case "is_true":
		clause.Value = true
	case "is_false":
		clause.Value = false
	}
	return clause, true
}

// selectionLabel describes the selected options, for example "Status: Paid, Shipped".
func (f *Filter) selectionLabel(ec *schema.EvalContext, vals []string) string {
	labels := make([]string, 0, len(vals))
	for _, v := range vals {
		label := v
		if i := slices.IndexFunc(f.options, func(o wire.SelectOption) bool { return o.Value == v }); i >= 0 {
			label = ec.Text(f.options[i].Label)
		}
		labels = append(labels, label)
	}
	return ec.Text(f.label) + ": " + strings.Join(labels, ", ")
}

func (f *Filter) toSchemaNode(ec *schema.EvalContext) wire.SchemaNode {
	props := map[string]any{}
	kind := f.kind
	var children []wire.SchemaNode

	switch f.kind {
	case "select", "ternary", "trashed":
		kind = "select"
		props["options"] = ec.TranslateOptions(f.options)
		if f.multiple {
			props["multiple"] = true
		}
		if f.searchable {
			props["searchable"] = true
		}
	case "form":
		payload, err := schema.Evaluate(f.formBP, f.formContext(ec), "", 1)
		if err != nil {
			report.Error(ec.Ctx, fmt.Errorf("filago/table: evaluate filter %q: %w", f.key, err))
			break
		}
		children = payload.Nodes
		if len(payload.State) > 0 {
			props["state"] = payload.State
		}
	case "query_builder":
		rules := slices.Clone(f.qbRuleList)
		for i, rule := range rules {
			rules[i].Label = ec.Text(rule.Label)
			rules[i].Options = ec.TranslateOptions(rule.Options)
		}
		props["rules"] = rules
	}
	if f.hasDefault {
		props["default"] = f.defaultVal
	}

	return wire.SchemaNode{
		ID:          "filter_" + f.key,
		Kind:        kind,
		Path:        f.key,
		Label:       ec.Text(f.label),
		Placeholder: ec.Text(f.placeholder),
		Visible:     true,
		Props:       props,
		Children:    children,
	}
}

// formContext returns the EvalContext of the form in a FormFilter. The state of ec holds
// the values of all filters.
func (f *Filter) formContext(ec *schema.EvalContext) *schema.EvalContext {
	state, _ := ec.State[f.key].(map[string]any)
	return ec.WithState(schema.CloneState(state))
}

// ErrUnknownFilterField is returned for a path that is not a field in a table filter.
var ErrUnknownFilterField = errors.New("filago/table: unknown filter field")

// SearchFilterOptions searches the options of a field in a FormFilter. The path is the key
// of the filter and the path of the field, for example "period.customer_id".
func (bp *Blueprint) SearchFilterOptions(ec *schema.EvalContext, path, search string) ([]wire.SelectOption, error) {
	key, fieldPath, _ := strings.Cut(path, ".")
	for _, f := range bp.filters {
		if f.key != key || f.formBP == nil {
			continue
		}
		opts, err := schema.SearchOptions(f.formBP, f.formContext(ec), fieldPath, search)
		if errors.Is(err, schema.ErrUnknownField) {
			break
		}
		return opts, err
	}
	return nil, fmt.Errorf("%w: %q", ErrUnknownFilterField, path)
}
