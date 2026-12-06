// Package schema implements Filago's unified immutable AST for Forms, Layouts,
// Primes, and Infolists, along with per-request evaluation, reactive delta patching,
// validation, HTML sanitization, and two-phase temporary file upload staging.
package schema

import (
	"context"
	"fmt"
	"strings"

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

type prefixEvaluator interface {
	evaluateWithPrefix(ec *EvalContext, relPrefix string) (wire.SchemaNode, error)
}

func prefixPathIfNeeded(prefix, path string) string {
	if prefix == "" || path == "" {
		return path
	}
	if path == prefix || strings.HasPrefix(path, prefix+".") {
		return path
	}
	return prefix + "." + path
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

type indexedReactive struct {
	node ReactiveNode
	path string
}

// Blueprint is an immutable, boot-compiled Schema AST safe for concurrent HTTP evaluation.
type Blueprint struct {
	nodes           []Node
	columns         *wire.ResponsiveSpan
	byID            map[string]Node
	byPath          map[string]ReactiveNode
	allReactive     []ReactiveNode
	reactiveEntries []indexedReactive
}

// NewBlueprint freezes a tree of schema Nodes into an indexed, immutable Blueprint.
// Duplicate node IDs are deterministically suffixed (_2, _3, ...) before freezing while
// keeping the first occurrence unchanged.
func NewBlueprint(nodes ...Node) *Blueprint {
	bp := &Blueprint{
		nodes:  append([]Node(nil), nodes...),
		byID:   make(map[string]Node),
		byPath: make(map[string]ReactiveNode),
	}
	usedIDs := make(map[string]struct{})
	idCounts := make(map[string]int)
	bp.indexNodes(bp.nodes, "", false, usedIDs, idCounts)
	return bp
}

func (bp *Blueprint) indexNodes(nodes []Node, relPrefix string, inItemTemplate bool, usedIDs map[string]struct{}, idCounts map[string]int) {
	for _, n := range nodes {
		if n == nil {
			continue
		}
		if id := n.ID(); id != "" {
			if _, exists := usedIDs[id]; exists {
				base := id
				count := idCounts[base]
				if count < 1 {
					count = 1
				}
				for {
					count++
					candidate := fmt.Sprintf("%s_%d", base, count)
					if _, taken := usedIDs[candidate]; !taken {
						idCounts[base] = count
						id = candidate
						if setter, ok := n.(idSetter); ok {
							setter.setID(id)
						}
						break
					}
				}
			}
			usedIDs[id] = struct{}{}
			if _, ok := idCounts[id]; !ok {
				idCounts[id] = 1
			}
			bp.byID[id] = n
		}

		if !inItemTemplate {
			if rn, ok := n.(ReactiveNode); ok {
				effPath := prefixPathIfNeeded(relPrefix, rn.Path())
				bp.allReactive = append(bp.allReactive, rn)
				bp.reactiveEntries = append(bp.reactiveEntries, indexedReactive{node: rn, path: effPath})
				if effPath != "" {
					bp.byPath[effPath] = rn
				}
			}
		}

		if f, ok := n.(*Field); ok && f.isItemContainer() {
			if f.kind == "builder" {
				for i := range f.blocks {
					if len(f.blocks[i].Children) > 0 {
						bp.indexNodes(f.blocks[i].Children, "", true, usedIDs, idCounts)
					}
				}
			} else if len(f.children) > 0 {
				bp.indexNodes(f.children, "", true, usedIDs, idCounts)
			}
			continue
		}

		if e, ok := n.(*Entry); ok && e.kind == "repeatable_entry" {
			if len(e.children) > 0 {
				bp.indexNodes(e.children, "", true, usedIDs, idCounts)
			}
			continue
		}

		childRel := relPrefix
		if l, ok := n.(*LayoutNode); ok && l.relationship != "" {
			childRel = prefixPathIfNeeded(relPrefix, l.relationship)
		}
		if children := n.Children(); len(children) > 0 {
			bp.indexNodes(children, childRel, inItemTemplate, usedIDs, idCounts)
		}
	}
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

// ReactiveNodes returns all indexed ReactiveNodes in depth-first order.
func (bp *Blueprint) ReactiveNodes() []ReactiveNode {
	if bp == nil {
		return nil
	}
	return bp.allReactive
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
