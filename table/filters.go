package table

import (
	"cmp"
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/internal/naming"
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
	if label == "" {
		label = naming.HumanizePath(col)
	}
	return QueryBuilderRule{
		Column:    col,
		Label:     label,
		Kind:      "text",
		Operators: []string{"eq", "neq", "contains", "not_contains", "starts_with", "ends_with", "null", "not_null"},
	}
}

// NumberConstraint creates a typed numeric QueryBuilderRule supporting comparisons, range, and null checks.
func NumberConstraint(col, label string) QueryBuilderRule {
	if label == "" {
		label = naming.HumanizePath(col)
	}
	return QueryBuilderRule{
		Column:    col,
		Label:     label,
		Kind:      "number",
		Operators: []string{"eq", "neq", "gt", "gte", "lt", "lte", "between", "null", "not_null"},
	}
}

// BooleanConstraint creates a typed boolean QueryBuilderRule supporting is_true, is_false, equality, and null checks.
func BooleanConstraint(col, label string) QueryBuilderRule {
	if label == "" {
		label = naming.HumanizePath(col)
	}
	return QueryBuilderRule{
		Column:    col,
		Label:     label,
		Kind:      "boolean",
		Operators: []string{"is_true", "is_false", "eq", "neq", "null", "not_null"},
	}
}

// DateConstraint creates a typed date QueryBuilderRule supporting date comparisons, ranges, and null checks.
func DateConstraint(col, label string) QueryBuilderRule {
	if label == "" {
		label = naming.HumanizePath(col)
	}
	return QueryBuilderRule{
		Column:    col,
		Label:     label,
		Kind:      "date",
		Operators: []string{"date_eq", "date_gt", "date_lt", "eq", "neq", "gt", "gte", "lt", "lte", "between", "null", "not_null"},
	}
}

// SelectConstraint creates a typed select QueryBuilderRule supporting single/multi option matching and null checks.
func SelectConstraint(col, label string, opts ...wire.SelectOption) QueryBuilderRule {
	if label == "" {
		label = naming.HumanizePath(col)
	}
	return QueryBuilderRule{
		Column:    col,
		Label:     label,
		Kind:      "select",
		Operators: []string{"eq", "neq", "in", "not_in", "null", "not_null"},
		Options:   append([]wire.SelectOption(nil), opts...),
	}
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
	trueLabel     string
	falseLabel    string
	defaultVal    any
	hasDefault    bool
	indicateFn    func(val any) string
	options       []wire.SelectOption
	qbRules       map[string]QueryBuilderRule
	qbRuleList    []QueryBuilderRule
	compileFn     func(value any) ([]data.FilterClause, string)
	formBP        *schema.Blueprint
	formCompileFn func(state map[string]any) ([]data.FilterClause, []wire.FilterIndicator)
}

// Key returns the filter identifier.
func (f *Filter) Key() string { return f.key }

// Kind returns the filter kind ("toggle", "select", "ternary", "trashed", "form", or "query_builder").
func (f *Filter) Kind() string { return f.kind }

// DefaultValue returns the configured default value, if any.
func (f *Filter) DefaultValue() (any, bool) {
	if f == nil || !f.hasDefault {
		return nil, false
	}
	return f.defaultVal, true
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
				active = fmt.Sprint(value) == "true" || fmt.Sprint(value) == "1"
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
		options: append([]wire.SelectOption(nil), opts...),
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
		trueLabel:   "Yes",
		falseLabel:  "No",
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
	return &Filter{
		key:           key,
		kind:          "form",
		label:         naming.HumanizePath(key),
		column:        key,
		formBP:        bp,
		formCompileFn: compile,
	}
}

// DateRangeFilter creates a FormFilter with "from" and "until" DatePicker fields targeting column.
func DateRangeFilter(key, column string) *Filter {
	if column == "" {
		column = key
	}
	bp := schema.NewBlueprint(
		schema.DatePicker("from").Label("From"),
		schema.DatePicker("until").Label("Until"),
	)
	var f *Filter
	f = FormFilter(key, bp, func(state map[string]any) ([]data.FilterClause, []wire.FilterIndicator) {
		col := f.column
		if col == "" {
			col = column
		}
		var clauses []data.FilterClause
		var indicators []wire.FilterIndicator
		if rawFrom, ok := state["from"]; ok && rawFrom != nil {
			val, display := normalizeDateBound(rawFrom)
			if display != "" {
				clauses = append(clauses, data.FilterClause{
					Key:      col,
					Operator: "gte",
					Value:    val,
				})
				indicators = append(indicators, wire.FilterIndicator{
					Filter:    f.key,
					Label:     fmt.Sprintf("%s from %s", f.label, display),
					RemoveKey: f.key + ".from",
				})
			}
		}
		if rawUntil, ok := state["until"]; ok && rawUntil != nil {
			val, display := normalizeDateBound(rawUntil)
			if display != "" {
				clauses = append(clauses, untilClause(col, val))
				indicators = append(indicators, wire.FilterIndicator{
					Filter:    f.key,
					Label:     fmt.Sprintf("%s until %s", f.label, display),
					RemoveKey: f.key + ".until",
				})
			}
		}
		return clauses, indicators
	})
	f.column = column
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
		return t, t.Format("2006-01-02")
	case *time.Time:
		if t == nil || t.IsZero() {
			return nil, ""
		}
		return *t, t.Format("2006-01-02")
	default:
		s := strings.TrimSpace(fmt.Sprint(raw))
		if s == "" {
			return nil, ""
		}
		return s, s
	}
}

// QueryBuilderFilter allows nested AND/OR rule groups strictly validated against registered rules.
func QueryBuilderFilter(key string, rules ...QueryBuilderRule) *Filter {
	ruleMap := make(map[string]QueryBuilderRule, len(rules))
	ruleList := make([]QueryBuilderRule, 0, len(rules))
	for _, r := range rules {
		if r.Label == "" {
			r.Label = naming.HumanizePath(r.Column)
		}
		if r.Kind == "" {
			r.Kind = "text"
		}
		if len(r.Operators) == 0 {
			r.Operators = []string{"eq", "neq", "contains", "gt", "gte", "lt", "lte", "in", "null", "not_null"}
		} else {
			r.Operators = append([]string(nil), r.Operators...)
		}
		if len(r.Options) > 0 {
			r.Options = append([]wire.SelectOption(nil), r.Options...)
		}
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
	f.multiple = true
	if len(v) > 0 {
		f.multiple = v[0]
	}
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
	f.searchable = true
	if len(v) > 0 {
		f.searchable = v[0]
	}
	return f
}

// TrueLabel customizes the "true" option and indicator label on a TernaryFilter.
func (f *Filter) TrueLabel(label string) *Filter {
	f.trueLabel = label
	for i := range f.options {
		if f.options[i].Value == "true" {
			f.options[i].Label = label
		}
	}
	return f
}

// FalseLabel customizes the "false" option and indicator label on a TernaryFilter.
func (f *Filter) FalseLabel(label string) *Filter {
	f.falseLabel = label
	for i := range f.options {
		if f.options[i].Value == "false" {
			f.options[i].Label = label
		}
	}
	return f
}

// Placeholder sets the placeholder/blank option label for select and ternary filters.
func (f *Filter) Placeholder(label string) *Filter {
	f.placeholder = label
	for i := range f.options {
		if f.options[i].Value == "" {
			f.options[i].Label = label
		}
	}
	return f
}

// Nullable switches a TernaryFilter from boolean equality to nullability checks
// ("true" -> "not_null", "false" -> "null").
func (f *Filter) Nullable(v ...bool) *Filter {
	f.nullable = true
	if len(v) > 0 {
		f.nullable = v[0]
	}
	return f
}

func (f *Filter) singleIndicator(raw any, defaultLabel string) []wire.FilterIndicator {
	if f.indicateFn != nil {
		lbl := f.indicateFn(raw)
		if lbl == "" {
			return nil
		}
		return []wire.FilterIndicator{{
			Filter:    f.key,
			Label:     lbl,
			RemoveKey: f.key,
		}}
	}
	if defaultLabel == "" {
		return nil
	}
	return []wire.FilterIndicator{{
		Filter:    f.key,
		Label:     defaultLabel,
		RemoveKey: f.key,
	}}
}

func (f *Filter) compileAll(raw any) ([]data.FilterClause, []wire.FilterIndicator) {
	if f.kind == "form" {
		if f.formCompileFn == nil {
			return nil, nil
		}
		var state map[string]any
		switch m := raw.(type) {
		case map[string]any:
			state = m
		case map[string]string:
			state = make(map[string]any, len(m))
			for k, v := range m {
				state[k] = v
			}
		default:
			return nil, nil
		}
		if len(state) == 0 {
			return nil, nil
		}
		clauses, inds := f.formCompileFn(state)
		if len(clauses) == 0 {
			return nil, nil
		}
		if f.indicateFn != nil {
			return clauses, f.singleIndicator(state, "")
		}
		outInds := make([]wire.FilterIndicator, 0, len(inds))
		for _, ind := range inds {
			if ind.Filter == "" {
				ind.Filter = f.key
			}
			if ind.RemoveKey == "" {
				ind.RemoveKey = f.key
			}
			outInds = append(outInds, ind)
		}
		return clauses, outInds
	}

	if f.compileFn != nil {
		clauses, indLabel := f.compileFn(raw)
		if len(clauses) == 0 {
			return nil, nil
		}
		return clauses, f.singleIndicator(raw, indLabel)
	}

	switch f.kind {
	case "select":
		switch vals := raw.(type) {
		case []string:
			if len(vals) == 0 {
				return nil, nil
			}
			return []data.FilterClause{{Key: f.column, Operator: "in", Value: vals}},
				f.singleIndicator(vals, fmt.Sprintf("%s: %s", f.label, f.formatSelectionLabels(vals)))
		case []any:
			if len(vals) == 0 {
				return nil, nil
			}
			strs := make([]string, 0, len(vals))
			for _, v := range vals {
				strs = append(strs, fmt.Sprint(v))
			}
			return []data.FilterClause{{Key: f.column, Operator: "in", Value: strs}},
				f.singleIndicator(strs, fmt.Sprintf("%s: %s", f.label, f.formatSelectionLabels(strs)))
		default:
			s := fmt.Sprint(raw)
			if s == "" {
				return nil, nil
			}
			return []data.FilterClause{{Key: f.column, Operator: "eq", Value: s}},
				f.singleIndicator(s, fmt.Sprintf("%s: %s", f.label, f.formatSelectionLabels([]string{s})))
		}

	case "ternary":
		s := strings.ToLower(strings.TrimSpace(fmt.Sprint(raw)))
		if s == "true" || s == "1" {
			tLbl := cmp.Or(f.trueLabel, "Yes")
			clause := data.FilterClause{Key: f.column, Operator: "eq", Value: true}
			if f.nullable {
				clause = data.FilterClause{Key: f.column, Operator: "not_null"}
			}
			return []data.FilterClause{clause}, f.singleIndicator(raw, f.label+": "+tLbl)
		}
		if s == "false" || s == "0" {
			fLbl := cmp.Or(f.falseLabel, "No")
			clause := data.FilterClause{Key: f.column, Operator: "eq", Value: false}
			if f.nullable {
				clause = data.FilterClause{Key: f.column, Operator: "null"}
			}
			return []data.FilterClause{clause}, f.singleIndicator(raw, f.label+": "+fLbl)
		}
		return nil, nil

	case "query_builder":
		group, ok := f.parseQueryBuilderNode(raw)
		if !ok {
			return nil, nil
		}
		return []data.FilterClause{group}, f.singleIndicator(raw, f.label+" active")
	}

	return nil, nil
}

func (f *Filter) parseQueryBuilderNode(raw any) (data.FilterClause, bool) {
	return f.parseQueryBuilderNodeDepth(raw, 0)
}

func (f *Filter) parseQueryBuilderNodeDepth(raw any, depth int) (data.FilterClause, bool) {
	if depth > 32 {
		return data.FilterClause{}, false
	}
	switch node := raw.(type) {
	case data.FilterClause:
		return f.sanitizeClause(node)
	case map[string]any:
		combiner, _ := node["combiner"].(string)
		if childrenRaw, ok := node["children"].([]any); ok && len(childrenRaw) > 0 {
			var children []data.FilterClause
			for _, cr := range childrenRaw {
				if parsed, valid := f.parseQueryBuilderNodeDepth(cr, depth+1); valid {
					children = append(children, parsed)
				}
			}
			if len(children) == 0 {
				return data.FilterClause{}, false
			}
			if !strings.EqualFold(combiner, "or") {
				combiner = "and"
			}
			return data.FilterClause{Combiner: strings.ToLower(combiner), Children: children}, true
		}
		key, _ := node["key"].(string)
		op, _ := node["operator"].(string)
		return f.sanitizeClause(data.FilterClause{Key: key, Operator: op, Value: node["value"]})
	}
	return data.FilterClause{}, false
}

func (f *Filter) sanitizeClause(c data.FilterClause) (data.FilterClause, bool) {
	if len(c.Children) > 0 {
		var clean []data.FilterClause
		for _, child := range c.Children {
			if sc, ok := f.sanitizeClause(child); ok {
				clean = append(clean, sc)
			}
		}
		if len(clean) == 0 {
			return data.FilterClause{}, false
		}
		comb := "and"
		if strings.EqualFold(c.Combiner, "or") {
			comb = "or"
		}
		return data.FilterClause{Combiner: comb, Children: clean}, true
	}

	rule, allowed := f.qbRules[c.Key]
	if !allowed {
		return data.FilterClause{}, false
	}
	op := strings.ToLower(strings.TrimSpace(c.Operator))
	opAllowed := false
	for _, candidate := range rule.Operators {
		if strings.EqualFold(candidate, op) {
			opAllowed = true
			break
		}
	}
	if !opAllowed {
		return data.FilterClause{}, false
	}
	val := c.Value
	switch op {
	case "is_true":
		val = true
	case "is_false":
		val = false
	}
	return data.FilterClause{Key: rule.Column, Operator: op, Value: val}, true
}

func (f *Filter) formatSelectionLabels(vals []string) string {
	byVal := make(map[string]string, len(f.options))
	for _, o := range f.options {
		byVal[o.Value] = o.Label
	}
	labels := make([]string, 0, len(vals))
	for _, v := range vals {
		if l, ok := byVal[v]; ok {
			labels = append(labels, l)
		} else {
			labels = append(labels, v)
		}
	}
	return strings.Join(labels, ", ")
}

func (f *Filter) toSchemaNode(ec *schema.EvalContext) wire.SchemaNode {
	props := map[string]any{}
	kind := "select"
	var children []wire.SchemaNode

	switch f.kind {
	case "toggle":
		kind = "toggle"
	case "select", "ternary", "trashed":
		kind = "select"
		props["options"] = append([]wire.SelectOption(nil), f.options...)
		if f.multiple {
			props["multiple"] = true
		}
		if f.searchable {
			props["searchable"] = true
		}
	case "form":
		kind = "form"
		if f.formBP != nil {
			ctx := context.Background()
			childEC := schema.NewEvalContext(ctx)
			if ec != nil {
				if ec.Ctx != nil {
					childEC.Ctx = ec.Ctx
				}
				childEC.Operation = ec.Operation
				childEC.PanelID = ec.PanelID
				childEC.TenantID = ec.TenantID
				childEC.UserID = ec.UserID
				childEC.Locale = ec.Locale
				if ec.State != nil {
					if sub, ok := ec.State[f.key].(map[string]any); ok {
						childEC.State = schema.CloneState(sub)
					}
				}
			}
			if payload, err := schema.Evaluate(f.formBP, childEC, "", 1); err == nil {
				children = payload.Nodes
				if len(payload.State) > 0 {
					props["state"] = payload.State
				}
			}
		}
	case "query_builder":
		kind = "query_builder"
		rules := make([]QueryBuilderRule, len(f.qbRuleList))
		for i, r := range f.qbRuleList {
			r.Operators = append([]string(nil), r.Operators...)
			if len(r.Options) > 0 {
				r.Options = append([]wire.SelectOption(nil), r.Options...)
			}
			rules[i] = r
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
		Label:       f.label,
		Placeholder: f.placeholder,
		Visible:     true,
		Props:       props,
		Children:    children,
	}
}
