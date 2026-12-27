package schema

import (
	"maps"
	"slices"

	"github.com/google/uuid"

	"github.com/itbm-labs/filago/wire"
)

// prefixEvaluator is a node that can be in a layout with a relationship, or in an item.
type prefixEvaluator interface {
	evaluateWithPrefix(ec *EvalContext, relPrefix string) (wire.SchemaNode, error)
}

// defaultValuer is a node with a default value.
type defaultValuer interface {
	DefaultValue(ec *EvalContext) (any, bool)
}

// Evaluate returns the form or infolist for the state and the record in ec. The payload
// contains only the values of the form fields. An entry has its value in its own node.
func Evaluate(bp *Blueprint, ec *EvalContext, contextToken string, revision int64) (wire.SchemaPayload, error) {
	payload := wire.SchemaPayload{
		ContextToken: contextToken,
		Revision:     max(revision, 1),
		State:        map[string]any{},
		Nodes:        []wire.SchemaNode{},
	}
	if bp == nil {
		return payload, nil
	}
	hydrateState(bp.nodes, ec, "", true)
	nodes, err := evaluateNodes(bp.nodes, ec, "")
	if err != nil {
		return wire.SchemaPayload{}, err
	}
	payload.State = bp.formState(ec.State)
	payload.Nodes = nodes
	return payload, nil
}

func evaluateNodes(nodes []Node, ec *EvalContext, relPrefix string) ([]wire.SchemaNode, error) {
	out := make([]wire.SchemaNode, 0, len(nodes))
	for _, n := range nodes {
		if n == nil {
			continue
		}
		var node wire.SchemaNode
		var err error
		if pe, ok := n.(prefixEvaluator); ok {
			node, err = pe.evaluateWithPrefix(ec, relPrefix)
		} else {
			node, err = n.Evaluate(ec)
			node.Path = prefixPathIfNeeded(relPrefix, node.Path)
		}
		if err != nil {
			return nil, err
		}
		out = append(out, node)
	}
	return out, nil
}

// hydrateState sets the default values of the fields that have no value in the state. With
// format it also runs the FormatStateUsing functions, which must run once for each value.
func hydrateState(nodes []Node, ec *EvalContext, relPrefix string, format bool) {
	for _, n := range nodes {
		if n == nil {
			continue
		}
		field, _ := n.(*Field)
		if path := prefixPathIfNeeded(relPrefix, n.Path()); path != "" {
			hydrateValue(n, field, ec, path, format)
			if field.isItemContainer() {
				field.hydrateItems(ec, path, format)
				continue
			}
		}
		hydrateState(n.Children(), ec, childPrefix(n, relPrefix), format)
	}
}

func hydrateValue(n Node, field *Field, ec *EvalContext, path string, format bool) {
	// A saved record can hold nil on purpose, so only a missing value gets the default.
	value, exists := ec.Lookup(path)
	if !exists {
		if node, ok := n.(defaultValuer); ok {
			if def, ok := node.DefaultValue(ec); ok {
				ec.Set(path, def)
			}
		}
		return
	}
	if value != nil && format && field != nil && field.formatStateFn != nil {
		ec.Set(path, field.formatStateFn(ec, value))
	}
}

func (f *Field) hydrateItems(ec *EvalContext, path string, format bool) {
	if ec.Get(path) == nil {
		return
	}
	items := f.normalizeItemsAt(ec, path)
	for _, key := range slices.Sorted(maps.Keys(items)) {
		item, ok := items[key].(map[string]any)
		if !ok {
			continue
		}
		markStoredItem(item)
		view := f.itemAt(ec, path, key, item)
		hydrateState(view.nodes, view.ec, "", format)
	}
}

// newItemKey returns a key for a repeater or builder item. The keys sort in the order in
// which they were made, which is the order of the items.
func newItemKey() string { return uuid.Must(uuid.NewV7()).String() }
