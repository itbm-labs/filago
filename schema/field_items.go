package schema

import (
	"slices"

	"github.com/itbm-labs/filago/internal/optional"
)

// Repeater creates a UUID-keyed nested item repeater (`items.{uuid}.field`) preventing index-shift bugs.
func Repeater(path string, itemSchema ...Node) *Field {
	f := newField("repeater", path)
	f.props["uuid_keyed"] = true
	return f.ItemSchema(itemSchema...)
}

// NewRepeaterItemKey returns a key for a new item of a repeater or builder. The items are in
// the order of their keys, so make the keys in the order of the items.
func NewRepeaterItemKey() string { return newItemKey() }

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
	f.blocks = make([]BuilderBlock, len(blocks))
	f.blocksByType = make(map[string]*BuilderBlock, len(blocks))
	for i, block := range blocks {
		block.Children = slices.Clone(block.Children)
		f.blocks[i] = block
		f.blocksByType[block.Type] = &f.blocks[i]
	}
	return f
}

func (f *Field) Reorderable(enabled ...bool) *Field {
	f.props["reorderable"] = optional.Bool(enabled)
	return f
}

func (f *Field) Collapsible() *Field {
	f.props["collapsible"] = true
	return f
}

func (f *Field) Collapsed(enabled ...bool) *Field {
	f.props["collapsed"] = optional.Bool(enabled)
	return f
}

func (f *Field) Cloneable(enabled ...bool) *Field {
	f.props["cloneable"] = optional.Bool(enabled)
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
	f.props["table_mode"] = optional.Bool(enabled)
	return f
}

func (f *Field) Simple(enabled ...bool) *Field {
	f.props["simple"] = optional.Bool(enabled)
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
