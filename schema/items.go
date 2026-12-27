package schema

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"iter"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/itbm-labs/filago/internal/dotpath"
	"github.com/itbm-labs/filago/wire"
)

// isItemContainer reports whether f is a repeater or a builder. It is safe to call on nil.
func (f *Field) isItemContainer() bool {
	return f != nil && (f.kind == "repeater" || f.kind == "builder")
}

// itemView is what the code needs to work with one item of a repeater or builder.
type itemView struct {
	nodes  []Node        // The nodes of the item, or of its block type
	ec     *EvalContext  // The context that holds the state of the item
	path   string        // The path of that state in the context of the container
	block  *BuilderBlock // The block type of a builder item, or nil when the form has no such type
	nested bool          // The builder item holds its state in "data"
}

// itemAt returns the view of the item with key in the container at path. A builder item is
// {"type": "...", "data": {...}} or, without a separate map, {"type": "...", ...}.
func (f *Field) itemAt(ec *EvalContext, path, key string, item map[string]any) itemView {
	view := itemView{nodes: f.children, path: path + "." + key}
	state := item
	if f.kind == "builder" {
		view.nodes = nil
		blockType, _ := item["type"].(string)
		if block, ok := f.blocksByType[blockType]; ok {
			view.block, view.nodes = block, block.Children
		}
		if data, ok := item["data"].(map[string]any); ok {
			state = data
			view.nested = true
			view.path += ".data"
		}
	}
	view.ec = ec.itemContext(state, path, view.path)
	return view
}

// normalizeItemsAt returns the items at path by key. It gives a list from a record keys in
// the order of the list, and writes the result to the state.
func (f *Field) normalizeItemsAt(ec *EvalContext, path string) map[string]any {
	value := ec.Get(path)
	if items, ok := value.(map[string]any); ok {
		return items
	}
	items := make(map[string]any)
	if value == nil {
		return items
	}
	for _, item := range eachItem(value, itemAsMap) {
		// The copy protects the record, because formatters change the item in place.
		items[newItemKey()] = CloneState(item)
	}
	ec.Set(path, items)
	return items
}

// evaluateItems returns a node for each item, and adds the templates for new items to props.
func (f *Field) evaluateItems(ec *EvalContext, path string, props map[string]any) ([]wire.SchemaNode, error) {
	template := func(nodes []Node) ([]wire.SchemaNode, error) {
		return evaluateNodes(nodes, ec.itemContext(nil, path, ""), "")
	}
	if f.kind == "builder" {
		blocks := make([]map[string]any, len(f.blocks))
		templates := make(map[string][]wire.SchemaNode, len(f.blocks))
		for i, block := range f.blocks {
			nodes, err := template(block.Children)
			if err != nil {
				return nil, err
			}
			blocks[i] = map[string]any{"type": block.Type, "label": ec.Text(block.Label), "icon": block.Icon}
			templates[block.Type] = nodes
		}
		props["blocks"] = blocks
		props["block_templates"] = templates
	} else if len(f.children) > 0 {
		nodes, err := template(f.children)
		if err != nil {
			return nil, err
		}
		props["template"] = nodes
	}

	items := f.normalizeItemsAt(ec, path)
	out := make([]wire.SchemaNode, 0, len(items))
	for _, key := range slices.Sorted(maps.Keys(items)) {
		item, _ := items[key].(map[string]any)
		node, err := f.evaluateItem(ec, path, key, item)
		if err != nil {
			return nil, err
		}
		out = append(out, node)
	}
	return out, nil
}

func (f *Field) evaluateItem(ec *EvalContext, path, key string, item map[string]any) (wire.SchemaNode, error) {
	view := f.itemAt(ec, path, key, item)
	nodes, err := evaluateNodes(view.nodes, view.ec, "")
	if err != nil {
		return wire.SchemaNode{}, err
	}
	for i := range nodes {
		nodes[i] = prefixSchemaNode(nodes[i], view.path, key)
	}

	node := wire.SchemaNode{
		ID:       f.id + "_item_" + key,
		Kind:     f.kind + "_item",
		Path:     path + "." + key,
		Visible:  true,
		Props:    map[string]any{"item_key": key},
		Children: nodes,
	}
	if f.kind == "builder" {
		node.Props["block_type"] = item["type"]
	}
	if view.block != nil {
		node.Label = ec.Text(view.block.Label)
		if view.block.Icon != "" {
			node.Props["block_icon"] = view.block.Icon
		}
	}
	if f.itemLabelFn != nil {
		if label := f.itemLabelFn(view.ec.State); label != "" {
			node.Label = label
			node.Props["item_label"] = label
		}
	}
	return node, nil
}

// prefixSchemaNode puts prefix before the paths of node and of its children, and makes their
// IDs unique with the key of the item.
func prefixSchemaNode(node wire.SchemaNode, prefix, key string) wire.SchemaNode {
	if node.Path != "" {
		node.Path = prefix + "." + node.Path
	}
	if node.ID != "" {
		node.ID += "_" + key
	}
	node.Children = slices.Clone(node.Children)
	for i, child := range node.Children {
		node.Children[i] = prefixSchemaNode(child, prefix, key)
	}
	return node
}

func itemAsMap(item any) (map[string]any, bool) {
	if m, ok := item.(map[string]any); ok {
		return m, m != nil
	}
	encoded, err := json.Marshal(item)
	if err != nil {
		return nil, false
	}
	var m map[string]any
	if err := json.Unmarshal(encoded, &m); err != nil || m == nil {
		return nil, false
	}
	return m, true
}

// storedItemKey is the reserved item key that links a repeater or builder item in the
// form to the saved item it came from. It holds a hash of the saved item, so the link
// stays correct when the user moves, adds, or removes items. It is never saved.
const storedItemKey = "_filago_item"

func storedItemHash(item map[string]any) string {
	encoded, err := json.Marshal(item)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:16])
}

// eachItem returns the items of a repeater, builder, or infolist value in order, with their
// keys. The value is a list, or a map with keys that sort in the order of the items. The
// asMap function converts one item, and an item that it refuses is left out.
func eachItem(value any, asMap func(item any) (map[string]any, bool)) iter.Seq2[string, map[string]any] {
	return func(yield func(string, map[string]any) bool) {
		if m, ok := value.(map[string]any); ok {
			for _, key := range slices.Sorted(maps.Keys(m)) {
				if item, ok := asMap(m[key]); ok && !yield(key, item) {
					return
				}
			}
			return
		}
		rv := reflect.ValueOf(value)
		if !rv.IsValid() || (rv.Kind() != reflect.Slice && rv.Kind() != reflect.Array) {
			return
		}
		for i := range rv.Len() {
			if item, ok := asMap(rv.Index(i).Interface()); ok && !yield(strconv.Itoa(i), item) {
				return
			}
		}
	}
}

// markStoredItem adds the link to the saved item. It must run before a formatter changes
// the item.
func markStoredItem(item map[string]any) {
	if _, marked := item[storedItemKey]; marked || len(item) == 0 {
		return
	}
	if hash := storedItemHash(item); hash != "" {
		item[storedItemKey] = hash
	}
}

// storedItems returns the saved items of the container at localPath by hash.
func (f *Field) storedItems(ec *EvalContext, localPath string) map[string][]map[string]any {
	value, ok := dotpath.Lookup(ec.StoredState, localPath)
	if !ok || value == nil {
		return nil
	}
	if f.formatStateFn != nil {
		value = f.formatStateFn(ec, value)
	}
	byHash := make(map[string][]map[string]any)
	for _, item := range eachItem(value, itemAsMap) {
		hash := storedItemHash(item)
		byHash[hash] = append(byHash[hash], item)
	}
	return byHash
}

// takeStoredItem returns a copy of the saved item that item came from, or nil for a new
// item. Each saved item is used once, so a clone counts as a new item. It removes the
// link from item.
func takeStoredItem(stored map[string][]map[string]any, item map[string]any) map[string]any {
	hash, _ := item[storedItemKey].(string)
	delete(item, storedItemKey)
	matches := stored[hash]
	if hash == "" || len(matches) == 0 {
		return nil
	}
	stored[hash] = matches[1:]
	return CloneState(matches[0])
}

// mergeAllowedItemState returns the item state to save. It starts from the saved item, so
// that hidden, disabled, and unknown fields keep their saved values, and takes only the
// allowed paths from the submitted state.
func mergeAllowedItemState(stored, submitted map[string]any, allowed map[string]struct{}, prefix string) map[string]any {
	merged := stored
	if merged == nil {
		merged = make(map[string]any, len(allowed))
	}
	for fullPath := range allowed {
		path := strings.TrimPrefix(fullPath, prefix+".")
		if hasAllowedAncestor(path, prefix, allowed) {
			continue
		}
		if value, ok := dotpath.Lookup(submitted, path); ok {
			setStatePath(merged, path, value)
		}
	}
	return merged
}

// hasAllowedAncestor reports whether a container of path is allowed. The container value
// then already holds the value at path.
func hasAllowedAncestor(path, prefix string, allowed map[string]struct{}) bool {
	for i := strings.LastIndexByte(path, '.'); i > 0; i = strings.LastIndexByte(path[:i], '.') {
		if _, ok := allowed[prefix+"."+path[:i]]; ok {
			return true
		}
	}
	return false
}
