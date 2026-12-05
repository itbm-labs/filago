package schema

import (
	"fmt"
	"strings"

	"github.com/itbm-labs/filago/wire"
)

// LayoutNode implements immutable Filament v5 layout and prime schema containers:
// Grid, Section, Tabs, Tab, Wizard, WizardStep, Fieldset, Split, Flex, Callout,
// EmptyState, Group, Text, Image, Icon, UnorderedList, and EmbeddedActions.
type LayoutNode struct {
	id           string
	kind         string
	label        string
	labelFn      func(*EvalContext) string
	description  string
	icon         string
	color        string
	collapsible  bool
	collapsed    bool
	relationship string
	columns      *wire.ResponsiveSpan
	columnSpan   *wire.ResponsiveSpan
	visibleFn    func(*EvalContext) bool
	props        map[string]any
	children     []Node
}

func newLayout(kind, id, label string) *LayoutNode {
	if id == "" {
		id = kind + "_" + slugifyID(label)
	}
	return &LayoutNode{
		id:    id,
		kind:  kind,
		label: label,
		props: make(map[string]any),
	}
}

func slugifyID(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return "node"
	}
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return strings.Trim(b.String(), "_")
}

func (l *LayoutNode) ID() string       { return l.id }
func (l *LayoutNode) Kind() string     { return l.kind }
func (l *LayoutNode) Path() string     { return "" }
func (l *LayoutNode) Children() []Node { return l.children }

// IsVisible evaluates container visibility without mutating the AST.
func (l *LayoutNode) IsVisible(ec *EvalContext) bool {
	if l.visibleFn == nil {
		return true
	}
	return l.visibleFn(ec)
}

// WithID overrides the deterministic node ID.
func (l *LayoutNode) WithID(id string) *LayoutNode {
	l.id = id
	return l
}

// Label sets a static heading/label.
func (l *LayoutNode) Label(label string) *LayoutNode {
	l.label = label
	return l
}

// LabelFn computes a dynamic heading/label per request.
func (l *LayoutNode) LabelFn(fn func(*EvalContext) string) *LayoutNode {
	l.labelFn = fn
	return l
}

// Description attaches supporting copy beneath the heading.
func (l *LayoutNode) Description(desc string) *LayoutNode {
	l.description = desc
	return l
}

// Icon sets an icon name (e.g., "heroicon-o-credit-card").
func (l *LayoutNode) Icon(icon string) *LayoutNode {
	l.icon = icon
	return l
}

// Color sets a semantic color token ("primary", "danger", "success", "warning", "info", "gray").
func (l *LayoutNode) Color(color string) *LayoutNode {
	l.color = color
	return l
}

// Collapsible allows the section/panel to collapse in the UI.
func (l *LayoutNode) Collapsible(collapsed ...bool) *LayoutNode {
	l.collapsible = true
	if len(collapsed) > 0 {
		l.collapsed = collapsed[0]
	}
	return l
}

// Relationship binds a Section or Group to a nested HasOne/BelongsTo state path.
func (l *LayoutNode) Relationship(name string) *LayoutNode {
	l.relationship = name
	return l
}

// Columns configures the responsive grid columns inside this container.
func (l *LayoutNode) Columns(span wire.ResponsiveSpan) *LayoutNode {
	s := span
	l.columns = &s
	return l
}

// ColumnsCount is a convenience shorthand setting default=1 and md=n.
func (l *LayoutNode) ColumnsCount(n int) *LayoutNode {
	return l.Columns(wire.ResponsiveSpan{Default: 1, MD: n})
}

// ColumnSpan sets how many parent grid columns this container spans.
func (l *LayoutNode) ColumnSpan(span wire.ResponsiveSpan) *LayoutNode {
	s := span
	l.columnSpan = &s
	return l
}

// ColumnSpanFull spans all 12 columns of the parent grid.
func (l *LayoutNode) ColumnSpanFull() *LayoutNode {
	return l.ColumnSpan(wire.ResponsiveSpan{Default: 12})
}

// Visible sets static visibility.
func (l *LayoutNode) Visible(v bool) *LayoutNode {
	l.visibleFn = func(*EvalContext) bool { return v }
	return l
}

// VisibleFn sets dynamic per-request visibility.
func (l *LayoutNode) VisibleFn(fn func(*EvalContext) bool) *LayoutNode {
	l.visibleFn = fn
	return l
}

// Prop attaches an arbitrary serializable UI property.
func (l *LayoutNode) Prop(key string, val any) *LayoutNode {
	l.props[key] = val
	return l
}

// Schema sets child AST nodes for this layout container.
func (l *LayoutNode) Schema(children ...Node) *LayoutNode {
	l.children = append(l.children, children...)
	return l
}

// Evaluate produces a fresh wire.SchemaNode without mutating LayoutNode.
func (l *LayoutNode) Evaluate(ec *EvalContext) (wire.SchemaNode, error) {
	label := l.label
	if l.labelFn != nil {
		label = l.labelFn(ec)
	}
	visible := l.IsVisible(ec)

	props := make(map[string]any, len(l.props)+4)
	for k, v := range l.props {
		props[k] = v
	}
	if l.description != "" {
		props["description"] = l.description
	}
	if l.icon != "" {
		props["icon"] = l.icon
	}
	if l.color != "" {
		props["color"] = l.color
	}
	if l.collapsed {
		props["collapsed"] = true
	}
	if l.relationship != "" {
		props["relationship"] = l.relationship
	}

	children, err := evaluateNodes(l.children, ec)
	if err != nil {
		return wire.SchemaNode{}, err
	}

	node := wire.SchemaNode{
		ID:          l.id,
		Kind:        l.kind,
		Label:       label,
		Visible:     visible,
		Collapsible: l.collapsible,
		Columns:     l.columns,
		ColumnSpan:  l.columnSpan,
		Children:    children,
	}
	if len(props) > 0 {
		node.Props = props
	}
	return node, nil
}

// --- Layout & Prime Constructors ---

// Grid creates a responsive CSS grid layout container.
func Grid(columns int, children ...Node) *LayoutNode {
	return newLayout("grid", fmt.Sprintf("grid_%d", columns), "").
		ColumnsCount(columns).
		Schema(children...)
}

// Section creates a titled card container supporting collapsible headers and relationships.
func Section(heading string, children ...Node) *LayoutNode {
	return newLayout("section", "section_"+slugifyID(heading), heading).Schema(children...)
}

// Tabs creates a tabbed container holding Tab(...) children.
func Tabs(id string, tabs ...*LayoutNode) *LayoutNode {
	n := newLayout("tabs", "tabs_"+slugifyID(id), id)
	for _, t := range tabs {
		n.children = append(n.children, t)
	}
	return n
}

// Tab creates a single tab panel inside Tabs(...).
func Tab(label string, children ...Node) *LayoutNode {
	return newLayout("tab", "tab_"+slugifyID(label), label).Schema(children...)
}

// Wizard creates a multi-step server-validated wizard container holding WizardStep(...) children.
func Wizard(id string, steps ...*LayoutNode) *LayoutNode {
	n := newLayout("wizard", "wizard_"+slugifyID(id), id)
	for _, s := range steps {
		n.children = append(n.children, s)
	}
	return n
}

// WizardStep creates one step inside Wizard(...).
func WizardStep(label string, children ...Node) *LayoutNode {
	return newLayout("wizard_step", "step_"+slugifyID(label), label).Schema(children...)
}

// ValidateWizardStep validates only the reactive fields inside stepIndex (0-based) of a Wizard node.
func ValidateWizardStep(wizard *LayoutNode, stepIndex int, ec *EvalContext) map[string][]string {
	errs := make(map[string][]string)
	if wizard == nil || stepIndex < 0 || stepIndex >= len(wizard.children) {
		return errs
	}
	allowed := make(map[string]struct{})
	walkDehydratable([]Node{wizard.children[stepIndex]}, ec, true, allowed, errs)
	return errs
}

// Fieldset creates an HTML <fieldset> with legend.
func Fieldset(label string, children ...Node) *LayoutNode {
	return newLayout("fieldset", "fieldset_"+slugifyID(label), label).Schema(children...)
}

// Split creates a responsive split layout (e.g., main column + sidebar metadata).
func Split(children ...Node) *LayoutNode {
	return newLayout("split", "split_layout", "").Schema(children...)
}

// Flex creates a flexbox container.
func Flex(children ...Node) *LayoutNode {
	return newLayout("flex", "flex_layout", "").Schema(children...)
}

// Group groups child nodes logically without extra visual card borders.
func Group(id string, children ...Node) *LayoutNode {
	return newLayout("group", "group_"+slugifyID(id), "").Schema(children...)
}

// Callout renders a highlighted informational/warning/danger notice block.
func Callout(heading, body string) *LayoutNode {
	return newLayout("callout", "callout_"+slugifyID(heading), heading).
		Description(body).
		Color("info")
}

// EmptyState renders a placeholder state with icon, heading, and description.
func EmptyState(heading, description string) *LayoutNode {
	return newLayout("empty_state", "empty_"+slugifyID(heading), heading).
		Description(description)
}

// TextPrime renders a static or dynamic text prime component inside any schema.
func TextPrime(id, content string) *LayoutNode {
	return newLayout("text_prime", "text_"+slugifyID(id), content)
}

// ImagePrime renders an image prime element.
func ImagePrime(id, src, alt string) *LayoutNode {
	return newLayout("image_prime", "image_"+slugifyID(id), alt).
		Prop("src", src).
		Prop("alt", alt)
}

// IconPrime renders an icon prime element.
func IconPrime(id, icon string) *LayoutNode {
	return newLayout("icon_prime", "icon_"+slugifyID(id), "").
		Icon(icon)
}

// UnorderedListPrime renders a bulleted list prime element.
func UnorderedListPrime(id string, items ...string) *LayoutNode {
	return newLayout("unordered_list", "list_"+slugifyID(id), "").
		Prop("items", items)
}

// EmbeddedActions renders a row of Action trigger buttons inline inside a Form or Infolist.
func EmbeddedActions(id string, actions ...InlineActionRef) *LayoutNode {
	return newLayout("actions", "actions_"+slugifyID(id), "").
		Prop("actions", actions)
}
