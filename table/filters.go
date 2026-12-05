package table

import (
	"fmt"
	"strings"

	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/wire"
)

// QueryBuilderRule defines one allowed field rule inside QueryBuilderFilter.
type QueryBuilderRule struct {
	Column    string   `json:"column"`
	Label     string   `json:"label"`
	Operators []string `json:"operators"` // e.g., ["eq", "neq", "contains", "gt", "lt", "between", "null", "not_null"]
}

// Filter defines an immutable server-validated table filter (Toggle, Select, Ternary, Trashed, or QueryBuilder).
type Filter struct {
	key        string
	kind       string // "toggle" | "select" | "ternary" | "trashed" | "query_builder"
	label      string
	column     string
	multiple   bool
	options    []wire.SelectOption
	qbRules    map[string]QueryBuilderRule
	qbRuleList []QueryBuilderRule
	compileFn  func(value any) ([]data.FilterClause, string)
}

// NewFilter creates a boolean toggle filter targeting a server-side clause.
func NewFilter(key string, compile func(active bool) []data.FilterClause) *Filter {
	return &Filter{
		key:    key,
		kind:   "toggle",
		label:  humanizeKey(key),
		column: key,
		compileFn: func(value any) ([]data.FilterClause, string) {
			active, ok := value.(bool)
			if !ok {
				active = fmt.Sprint(value) == "true" || fmt.Sprint(value) == "1"
			}
			if !active {
				return nil, ""
			}
			return compile(true), humanizeKey(key)
		},
	}
}

// SelectFilter filters column against one or more allowed values.
func SelectFilter(key string, opts ...wire.SelectOption) *Filter {
	return &Filter{
		key:     key,
		kind:    "select",
		label:   humanizeKey(key),
		column:  key,
		options: append([]wire.SelectOption(nil), opts...),
	}
}

// TernaryFilter filters a boolean/nullable column by "true", "false", or "" (all).
func TernaryFilter(key string) *Filter {
	return &Filter{
		key:    key,
		kind:   "ternary",
		label:  humanizeKey(key),
		column: key,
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
		key:   "trashed",
		kind:  "trashed",
		label: "Trashed",
		options: []wire.SelectOption{
			{Value: "", Label: "Without trashed"},
			{Value: "with", Label: "With trashed"},
			{Value: "only", Label: "Only trashed"},
		},
	}
}

// QueryBuilderFilter allows nested AND/OR rule groups strictly validated against registered rules.
func QueryBuilderFilter(key string, rules ...QueryBuilderRule) *Filter {
	ruleMap := make(map[string]QueryBuilderRule, len(rules))
	for _, r := range rules {
		if len(r.Operators) == 0 {
			r.Operators = []string{"eq", "neq", "contains", "gt", "gte", "lt", "lte", "in", "null", "not_null"}
		}
		ruleMap[r.Column] = r
	}
	return &Filter{
		key:        key,
		kind:       "query_builder",
		label:      "Query Builder",
		qbRules:    ruleMap,
		qbRuleList: append([]QueryBuilderRule(nil), rules...),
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

func (f *Filter) compile(raw any, bp *Blueprint) ([]data.FilterClause, *wire.FilterIndicator) {
	if f.compileFn != nil {
		clauses, indLabel := f.compileFn(raw)
		if len(clauses) == 0 {
			return nil, nil
		}
		return clauses, &wire.FilterIndicator{
			Filter:    f.key,
			Label:     indLabel,
			RemoveKey: f.key,
		}
	}

	switch f.kind {
	case "select":
		switch vals := raw.(type) {
		case []string:
			if len(vals) == 0 {
				return nil, nil
			}
			return []data.FilterClause{{Key: f.column, Operator: "in", Value: vals}}, &wire.FilterIndicator{
				Filter:    f.key,
				Label:     fmt.Sprintf("%s: %s", f.label, f.formatSelectionLabels(vals)),
				RemoveKey: f.key,
			}
		case []any:
			if len(vals) == 0 {
				return nil, nil
			}
			strs := make([]string, 0, len(vals))
			for _, v := range vals {
				strs = append(strs, fmt.Sprint(v))
			}
			return []data.FilterClause{{Key: f.column, Operator: "in", Value: strs}}, &wire.FilterIndicator{
				Filter:    f.key,
				Label:     fmt.Sprintf("%s: %s", f.label, f.formatSelectionLabels(strs)),
				RemoveKey: f.key,
			}
		default:
			s := fmt.Sprint(raw)
			if s == "" {
				return nil, nil
			}
			return []data.FilterClause{{Key: f.column, Operator: "eq", Value: s}}, &wire.FilterIndicator{
				Filter:    f.key,
				Label:     fmt.Sprintf("%s: %s", f.label, f.formatSelectionLabels([]string{s})),
				RemoveKey: f.key,
			}
		}

	case "ternary":
		s := strings.ToLower(strings.TrimSpace(fmt.Sprint(raw)))
		if s == "true" || s == "1" {
			return []data.FilterClause{{Key: f.column, Operator: "eq", Value: true}}, &wire.FilterIndicator{
				Filter: f.key, Label: f.label + ": Yes", RemoveKey: f.key,
			}
		}
		if s == "false" || s == "0" {
			return []data.FilterClause{{Key: f.column, Operator: "eq", Value: false}}, &wire.FilterIndicator{
				Filter: f.key, Label: f.label + ": No", RemoveKey: f.key,
			}
		}
		return nil, nil

	case "query_builder":
		group, ok := f.parseQueryBuilderNode(raw)
		if !ok {
			return nil, nil
		}
		return []data.FilterClause{group}, &wire.FilterIndicator{
			Filter:    f.key,
			Label:     f.label + " active",
			RemoveKey: f.key,
		}
	}

	_ = bp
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
	return data.FilterClause{Key: rule.Column, Operator: op, Value: c.Value}, true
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

func (f *Filter) toSchemaNode(_ *schema.EvalContext) wire.SchemaNode {
	props := map[string]any{}
	kind := "select"
	switch f.kind {
	case "toggle":
		kind = "toggle"
	case "select", "ternary", "trashed":
		kind = "select"
		props["options"] = f.options
		if f.multiple {
			props["multiple"] = true
		}
	case "query_builder":
		kind = "query_builder"
		props["rules"] = f.qbRuleList
	}
	return wire.SchemaNode{
		ID:      "filter_" + f.key,
		Kind:    kind,
		Path:    f.key,
		Label:   f.label,
		Visible: true,
		Props:   props,
	}
}
