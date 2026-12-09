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
	id            string
	kind          string
	label         string
	labelFn       func(*EvalContext) string
	badgeFn       func(*EvalContext) string
	description   string
	icon          string
	color         string
	collapsible   bool
	collapsed     bool
	relationship  string
	columns       *wire.ResponsiveSpan
	columnSpan    *wire.ResponsiveSpan
	visibleFn     func(*EvalContext) bool
	headerActions []InlineActionRef
	footerActions []InlineActionRef
	actions       []InlineActionRef
	props         map[string]any
	children      []Node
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
func (l *LayoutNode) setID(id string)  { l.id = id }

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

// Hidden hides the layout statically.
func (l *LayoutNode) Hidden(h ...bool) *LayoutNode {
	v := true
	if len(h) > 0 {
		v = h[0]
	}
	return l.Visible(!v)
}

// HiddenFn hides the layout dynamically per request.
func (l *LayoutNode) HiddenFn(fn func(*EvalContext) bool) *LayoutNode {
	l.visibleFn = func(ec *EvalContext) bool { return !fn(ec) }
	return l
}

// StartOnStep sets the initial Wizard step (e.g. 1-based or 0-based as configured).
func (l *LayoutNode) StartOnStep(step int) *LayoutNode {
	l.props["start_on_step"] = step
	return l
}

// Skippable permits jumping across Wizard steps without strict sequential completion.
func (l *LayoutNode) Skippable(enabled ...bool) *LayoutNode {
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	l.props["skippable"] = v
	return l
}

// SubmitAction configures a custom submit action button rendered on the final Wizard step.
func (l *LayoutNode) SubmitAction(act InlineActionRef) *LayoutNode {
	l.props["submit_action"] = act
	return l
}

// PersistStepInQueryString syncs the active Wizard step with a URL query parameter (default "step").
func (l *LayoutNode) PersistStepInQueryString(param ...string) *LayoutNode {
	key := "step"
	if len(param) > 0 && param[0] != "" {
		key = param[0]
	}
	l.props["persist_step_in_query_string"] = key
	return l
}

// PersistTabInQueryString syncs the active Tab with a URL query parameter (default "tab").
func (l *LayoutNode) PersistTabInQueryString(param ...string) *LayoutNode {
	key := "tab"
	if len(param) > 0 && param[0] != "" {
		key = param[0]
	}
	l.props["persist_tab_in_query_string"] = key
	return l
}

// ActiveTab selects the initial active tab index inside Tabs(...).
func (l *LayoutNode) ActiveTab(index int) *LayoutNode {
	l.props["active_tab"] = index
	return l
}

// Contained toggles the outer card container styling on Tabs or Sections.
func (l *LayoutNode) Contained(enabled ...bool) *LayoutNode {
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	l.props["contained"] = v
	return l
}

// Badge sets a static badge label (commonly used on Tab or WizardStep).
func (l *LayoutNode) Badge(badge string) *LayoutNode {
	l.badgeFn = func(*EvalContext) string { return badge }
	return l
}

// BadgeFn computes a dynamic badge label per request.
func (l *LayoutNode) BadgeFn(fn func(*EvalContext) string) *LayoutNode {
	l.badgeFn = fn
	return l
}

// BadgeColor sets the semantic color token for a layout badge.
func (l *LayoutNode) BadgeColor(color string) *LayoutNode {
	l.props["badge_color"] = color
	return l
}

// Aside renders a Section heading and description alongside its content in a two-column split.
func (l *LayoutNode) Aside(enabled ...bool) *LayoutNode {
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	l.props["aside"] = v
	return l
}

// Compact reduces internal padding on a Section or container.
func (l *LayoutNode) Compact(enabled ...bool) *LayoutNode {
	v := true
	if len(enabled) > 0 {
		v = enabled[0]
	}
	l.props["compact"] = v
	return l
}

// HeaderActions attaches action buttons to the header of a Section or container.
func (l *LayoutNode) HeaderActions(actions ...InlineActionRef) *LayoutNode {
	l.headerActions = append(l.headerActions, actions...)
	return l
}

// FooterActions attaches action buttons to the footer of a Section or container.
func (l *LayoutNode) FooterActions(actions ...InlineActionRef) *LayoutNode {
	l.footerActions = append(l.footerActions, actions...)
	return l
}

// Actions attaches inline action buttons (used on Callout, EmptyState, and EmbeddedActions).
func (l *LayoutNode) Actions(actions ...InlineActionRef) *LayoutNode {
	l.actions = append(l.actions, actions...)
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
	return l.evaluateWithPrefix(ec, "")
}

func (l *LayoutNode) evaluateWithPrefix(ec *EvalContext, relPrefix string) (wire.SchemaNode, error) {
	label := l.label
	if l.labelFn != nil {
		label = l.labelFn(ec)
	}
	visible := l.IsVisible(ec)

	props := make(map[string]any, len(l.props)+8)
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
	if l.badgeFn != nil {
		if b := l.badgeFn(ec); b != "" {
			props["badge"] = b
		}
	}
	if len(l.headerActions) > 0 {
		props["header_actions"] = l.headerActions
	}
	if len(l.footerActions) > 0 {
		props["footer_actions"] = l.footerActions
	}
	if len(l.actions) > 0 {
		props["actions"] = l.actions
	}

	childRel := relPrefix
	if l.relationship != "" {
		childRel = prefixPathIfNeeded(relPrefix, l.relationship)
	}
	children, err := evaluateNodesWithPrefix(l.children, ec, childRel)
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
	walkDehydratablePrefixed([]Node{wizard.children[stepIndex]}, ec, true, "", wizard.relationship, allowed, errs)
	return errs
}

// ValidateWizardStepByID locates a Wizard node by ID inside bp and validates only the
// reactive fields within stepIndex (0-based), honoring any enclosing Relationship prefix.
func ValidateWizardStepByID(bp *Blueprint, wizardID string, stepIndex int, ec *EvalContext) map[string][]string {
	errs := make(map[string][]string)
	if bp == nil || wizardID == "" || stepIndex < 0 {
		return errs
	}
	wiz, relPrefix := findWizardWithPrefix(bp.Nodes(), wizardID, "")
	if wiz == nil || stepIndex >= len(wiz.children) {
		return errs
	}
	if wiz.relationship != "" {
		relPrefix = prefixPathIfNeeded(relPrefix, wiz.relationship)
	}
	allowed := make(map[string]struct{})
	walkDehydratablePrefixed([]Node{wiz.children[stepIndex]}, ec, true, "", relPrefix, allowed, errs)
	return errs
}

func findWizardWithPrefix(nodes []Node, wizardID string, relPrefix string) (*LayoutNode, string) {
	for _, n := range nodes {
		if n == nil {
			continue
		}
		if l, ok := n.(*LayoutNode); ok {
			if l.kind == "wizard" && l.id == wizardID {
				return l, relPrefix
			}
			childRel := relPrefix
			if l.relationship != "" {
				childRel = prefixPathIfNeeded(relPrefix, l.relationship)
			}
			if found, prefix := findWizardWithPrefix(l.children, wizardID, childRel); found != nil {
				return found, prefix
			}
		} else if children := n.Children(); len(children) > 0 {
			if found, prefix := findWizardWithPrefix(children, wizardID, relPrefix); found != nil {
				return found, prefix
			}
		}
	}
	return nil, ""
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

// FusedGroup visually fuses adjacent input fields (e.g., currency + amount or country + phone)
// into a single contiguous control group, matching Filament v5's FusedGroup layout.
func FusedGroup(children ...Node) *LayoutNode {
	return newLayout("fused_group", "fused_group", "").Schema(children...)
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
		Actions(actions...)
}
