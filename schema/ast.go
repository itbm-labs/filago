// Package schema implements Filago's unified immutable AST for Forms, Layouts,
// Primes, and Infolists, along with per-request evaluation, reactive delta patching,
// validation, HTML sanitization, and two-phase temporary file upload staging.
package schema

import (
	"context"
	"fmt"
	"slices"

	"github.com/itbm-labs/filago/wire"
)

// Node is an immutable AST element representing any Layout, Field, Entry, or Prime component.
type Node interface {
	ID() string
	Kind() string // "text_input", "select", "section", "repeater", "text_entry", etc.
	Path() string // State key path (empty for purely visual layouts)
	Children() []Node

	// Evaluate produces a fresh wire DTO for the current request without mutating Node.
	Evaluate(ec *EvalContext) (wire.SchemaNode, error)
}

type idSetter interface {
	setID(string)
}

// ReactiveNode extends Node for fields that react to state updates, search options, or validate input.
type ReactiveNode interface {
	Node
	IsDehydrated(ec *EvalContext) bool
	IsDisabled(ec *EvalContext) bool
	IsVisible(ec *EvalContext) bool
	OnStateUpdated(ec *EvalContext, oldVal, newVal any) error
	Validate(ec *EvalContext, value any) []string
	SearchOptions(ec *EvalContext, search string) ([]wire.SelectOption, error)
}

// SanitizerNode is optionally implemented by nodes (such as RichEditor) that sanitize
// string values server-side before dehydration.
type SanitizerNode interface {
	SanitizeValue(value any) any
}

// InlineActionRef describes an action button attached to a field affix or schema slot.
type InlineActionRef struct {
	Name      string `json:"name"`
	Label     string `json:"label,omitempty"`
	Icon      string `json:"icon,omitempty"`
	Color     string `json:"color,omitempty"`
	A11yLabel string `json:"a11y_label,omitempty"`
}

// Blueprint is an immutable, boot-compiled Schema AST safe for concurrent HTTP evaluation.
type Blueprint struct {
	nodes   []Node
	columns *wire.ResponsiveSpan
	byID    map[string]Node
	byPath  map[string]ReactiveNode

	fieldPaths  map[string]struct{} // Paths of the values that the form changes
	entryPaths  map[string]struct{} // Paths of the values that the entries only show
	parentPaths map[string]struct{} // Paths that have one of the other paths below them
}

// NewBlueprint freezes a tree of schema Nodes into an indexed, immutable Blueprint.
// Duplicate node IDs are deterministically suffixed (_2, _3, ...) before freezing while
// keeping the first occurrence unchanged.
func NewBlueprint(nodes ...Node) *Blueprint {
	bp := &Blueprint{
		nodes:       slices.Clone(nodes),
		byID:        make(map[string]Node),
		byPath:      make(map[string]ReactiveNode),
		fieldPaths:  make(map[string]struct{}),
		entryPaths:  make(map[string]struct{}),
		parentPaths: make(map[string]struct{}),
	}
	bp.indexNodes(bp.nodes, "", false)
	return bp
}

// indexNodes gives nodes unique IDs and indexes them. The nodes in an item template have paths
// in an item, so only their IDs are indexed.
func (bp *Blueprint) indexNodes(nodes []Node, relPrefix string, inItemTemplate bool) {
	for _, n := range nodes {
		if n == nil {
			continue
		}
		bp.indexID(n)

		field, _ := n.(*Field)
		entry, _ := n.(*Entry)
		if path := prefixPathIfNeeded(relPrefix, n.Path()); path != "" && !inItemTemplate {
			bp.indexPath(path, entry != nil)
			if rn, ok := n.(ReactiveNode); ok {
				bp.byPath[path] = rn
			}
		}

		switch {
		case field.isItemContainer():
			for _, block := range field.blocks {
				bp.indexNodes(block.Children, "", true)
			}
			bp.indexNodes(field.children, "", true)
		case entry != nil && entry.kind == "repeatable_entry":
			bp.indexNodes(entry.children, "", true)
		default:
			bp.indexNodes(n.Children(), childPrefix(n, relPrefix), inItemTemplate)
		}
	}
}

// indexID adds a number to the ID of n when another node has the same ID.
func (bp *Blueprint) indexID(n Node) {
	id := n.ID()
	if id == "" {
		return
	}
	if _, taken := bp.byID[id]; taken {
		if setter, ok := n.(idSetter); ok {
			for count := 2; taken; count++ {
				id = fmt.Sprintf("%s_%d", n.ID(), count)
				_, taken = bp.byID[id]
			}
			setter.setID(id)
		}
	}
	bp.byID[id] = n
}

// childPrefix returns the path prefix of the children of n. A layout with a relationship adds
// the path of the related record.
func childPrefix(n Node, relPrefix string) string {
	if l, ok := n.(*LayoutNode); ok && l.relationship != "" {
		return prefixPathIfNeeded(relPrefix, l.relationship)
	}
	return relPrefix
}

// Nodes returns the top-level AST nodes.
func (bp *Blueprint) Nodes() []Node {
	if bp == nil {
		return nil
	}
	return bp.nodes
}

// Columns returns the optional top-level grid column configuration.
func (bp *Blueprint) Columns() *wire.ResponsiveSpan {
	if bp == nil {
		return nil
	}
	return bp.columns
}

// NodeByID performs an O(1) lookup by node ID.
func (bp *Blueprint) NodeByID(id string) (Node, bool) {
	if bp == nil {
		return nil, false
	}
	n, ok := bp.byID[id]
	return n, ok
}

// ReactiveByPath performs an O(1) lookup of a ReactiveNode by state path.
func (bp *Blueprint) ReactiveByPath(path string) (ReactiveNode, bool) {
	if bp == nil {
		return nil, false
	}
	n, ok := bp.byPath[path]
	return n, ok
}

// Builder constructs an immutable Blueprint for a resource or modal of record type T.
type Builder[T any] struct {
	nodes   []Node
	columns *wire.ResponsiveSpan
}

// NewBuilder creates a typed schema Builder[T].
func NewBuilder[T any]() *Builder[T] {
	return &Builder[T]{}
}

// Components appends top-level schema nodes.
func (b *Builder[T]) Components(nodes ...Node) *Builder[T] {
	b.nodes = append(b.nodes, nodes...)
	return b
}

// Columns configures the root responsive grid columns.
func (b *Builder[T]) Columns(span wire.ResponsiveSpan) *Builder[T] {
	s := span
	b.columns = &s
	return b
}

// Build freezes the builder into an immutable Blueprint.
func (b *Builder[T]) Build() *Blueprint {
	bp := NewBlueprint(b.nodes...)
	bp.columns = b.columns
	return bp
}

// EnumOption interfaces mirror filago's HasLabel/HasColor/HasIcon/HasDescription
// so Select, Radio, ToggleButtons, and entries auto-detect rich Go enums without import cycles.
type hasLabel interface{ Label() string }
type hasColor interface{ Color() string }
type hasIcon interface{ Icon() string }
type hasDescription interface{ Description() string }

// OptionFromEnum converts a Go enum value into a wire.SelectOption using
// optional Label(), Color(), Icon(), and Description() methods.
func OptionFromEnum(value string, enumVal any) wire.SelectOption {
	opt := wire.SelectOption{Value: value, Label: value}
	if v, ok := enumVal.(hasLabel); ok {
		opt.Label = v.Label()
	}
	if v, ok := enumVal.(hasColor); ok {
		opt.Color = v.Color()
	}
	if v, ok := enumVal.(hasIcon); ok {
		opt.Icon = v.Icon()
	}
	if v, ok := enumVal.(hasDescription); ok {
		opt.Description = v.Description()
	}
	return opt
}

// OptionsFromEnums converts a slice of typed string/int enum values into SelectOptions.
func OptionsFromEnums[E ~string](vals ...E) []wire.SelectOption {
	opts := make([]wire.SelectOption, 0, len(vals))
	for _, v := range vals {
		opts = append(opts, OptionFromEnum(string(v), v))
	}
	return opts
}

// UniqueCheckFunc validates uniqueness (optionally ignoring current record and scoping to tenant).
type UniqueCheckFunc func(ctx context.Context, tenantID, ignoreRecordKey string, value any) (isUnique bool, err error)

// ExistsCheckFunc validates foreign key existence (optionally scoped to tenant).
type ExistsCheckFunc func(ctx context.Context, tenantID string, value any) (exists bool, err error)
