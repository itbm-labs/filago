// Package action implements Filago's unified Action system across page headers,
// table rows, bulk toolbars, form/infolist affixes, and notifications, featuring
// lazy modal hydration, nested modal stacks, bulk chunking, and streaming Import/Export.
package action

import (
	"cmp"
	"slices"

	"github.com/google/uuid"

	"github.com/itbm-labs/filago/internal/naming"
	"github.com/itbm-labs/filago/internal/optional"
	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/wire"
)

// Outcome describes how the frontend transitions the modal stack and page state after Action execution.
type Outcome struct {
	Type              string // "close" | "halt" | "push_modal" | "redirect" | "reload" | "download"
	RedirectURL       string
	DownloadURL       string
	ReloadProps       []string
	PushFrame         *wire.MountFrame
	ParentStatePatch  map[string]any
	ParentNodePatches map[string]wire.NodePatch
	Notifications     []wire.Notification
}

// Close closes the active modal (optionally patching parent modal state or reloading props).
func Close() Outcome { return Outcome{Type: "close"} }

// Halt keeps the active modal open (matching Filament's Action::halt()).
func Halt() Outcome { return Outcome{Type: "halt"} }

// PushModal pushes another lazy modal onto the stack.
func PushModal(frame wire.MountFrame) Outcome {
	return Outcome{Type: "push_modal", PushFrame: &frame}
}

// Redirect navigates the user to url.
func Redirect(url string) Outcome { return Outcome{Type: "redirect", RedirectURL: url} }

// Reload triggers an Inertia partial reload of the specified props.
func Reload(props ...string) Outcome { return Outcome{Type: "reload", ReloadProps: props} }

// Download triggers a browser download of url.
func Download(url string) Outcome { return Outcome{Type: "download", DownloadURL: url} }

func (o Outcome) WithNotification(n wire.Notification) Outcome {
	o.Notifications = append(o.Notifications, n)
	return o
}

func (o Outcome) WithReload(props ...string) Outcome {
	o.ReloadProps = append(o.ReloadProps, props...)
	return o
}

func (o Outcome) PatchParentState(path string, value any) Outcome {
	if o.ParentStatePatch == nil {
		o.ParentStatePatch = make(map[string]any)
	}
	o.ParentStatePatch[path] = value
	return o
}

func (o Outcome) PatchParentNode(nodeID string, patch wire.NodePatch) Outcome {
	if o.ParentNodePatches == nil {
		o.ParentNodePatches = make(map[string]wire.NodePatch)
	}
	o.ParentNodePatches[nodeID] = patch
	return o
}

// toWire returns the outcome for the client, with notifications in the language of the panel.
func (o Outcome) toWire(ec *schema.EvalContext) wire.ActionOutcome {
	notifications := slices.Clone(o.Notifications)
	for i := range notifications {
		notifications[i].Title = ec.Text(notifications[i].Title)
		notifications[i].Body = ec.Text(notifications[i].Body)
	}
	return wire.ActionOutcome{
		Type:              cmp.Or(o.Type, "close"),
		RedirectURL:       o.RedirectURL,
		DownloadURL:       o.DownloadURL,
		ReloadProps:       o.ReloadProps,
		PushFrame:         o.PushFrame,
		ParentStatePatch:  o.ParentStatePatch,
		ParentNodePatches: o.ParentNodePatches,
		Notifications:     notifications,
	}
}

// ActionTarget selects where an action is surfaced when a resource exposes its
// action registry automatically (table header, record row, or bulk toolbar).
type ActionTarget string

const (
	TargetRow    ActionTarget = "row"
	TargetHeader ActionTarget = "header"
	TargetBulk   ActionTarget = "bulk"
)

// Action is an immutable, boot-configured server action evaluated lazily on /_action/mount and /_action/submit.
type Action struct {
	Name                    string
	Target                  ActionTarget
	Label                   func(ec *schema.EvalContext) string
	Icon                    string
	Color                   string
	URL                     func(ec *schema.EvalContext) string
	KeyBindings             []string
	RequiresConfirm         bool
	RequiresPasswordConfirm bool
	Modal                   *wire.ModalConfig
	ModalHeading            func(ec *schema.EvalContext) string // Replaces Modal.Heading, for a heading that depends on the request
	ReadOnly                bool                                // The modal shows the schema, and there is nothing to submit
	Schema                  *schema.Blueprint                   // Evaluated ONLY on /_action/mount and /_action/submit
	Authorize               func(ec *schema.EvalContext) bool
	Visible                 func(ec *schema.EvalContext) bool
	Disabled                func(ec *schema.EvalContext) bool
	Badge                   func(ec *schema.EvalContext) string
	BadgeColor              string
	FillForm                func(ec *schema.EvalContext) (map[string]any, error)
	Before                  func(ec *schema.EvalContext, formData map[string]any) error
	Run                     func(ec *schema.EvalContext, formData map[string]any) (Outcome, error)
	After                   func(ec *schema.EvalContext, formData map[string]any) error
	BulkChunkSize           int
	RunBulkChunk            func(ec *schema.EvalContext, recordKeys []string, formData map[string]any) error
	SubActions              map[string]*Action // Nested modal actions keyed by "componentPath:actionName" or "actionName"
}

const defaultBulkChunkSize = 100

// New creates a new Action with sensible modal defaults.
func New(name string) *Action {
	label := naming.Humanize(name, "-_")
	return &Action{
		Name:       name,
		Target:     TargetRow,
		Label:      func(*schema.EvalContext) string { return label },
		SubActions: make(map[string]*Action),
	}
}

func (a *Action) WithLabel(label string) *Action {
	a.Label = func(*schema.EvalContext) string { return label }
	return a
}

func (a *Action) WithLabelFn(fn func(*schema.EvalContext) string) *Action {
	a.Label = fn
	return a
}

func (a *Action) WithIcon(icon string) *Action {
	a.Icon = icon
	return a
}

func (a *Action) WithColor(color string) *Action {
	a.Color = color
	return a
}

// AsHeader surfaces the action in table header/toolbar action lists.
func (a *Action) AsHeader() *Action {
	a.Target = TargetHeader
	return a
}

// AsRow surfaces the action in each table record row (the default).
func (a *Action) AsRow() *Action {
	a.Target = TargetRow
	return a
}

// AsBulk surfaces the action in the table bulk-action toolbar.
func (a *Action) AsBulk() *Action {
	a.Target = TargetBulk
	return a
}

func (a *Action) WithURL(fn func(*schema.EvalContext) string) *Action {
	a.URL = fn
	return a
}

func (a *Action) WithKeyBindings(bindings ...string) *Action {
	a.KeyBindings = slices.Clone(bindings)
	return a
}

// WithModalHeadingFn sets a modal heading that depends on the request, such as the title of
// the record. It replaces the heading of WithModal.
func (a *Action) WithModalHeadingFn(fn func(*schema.EvalContext) string) *Action {
	a.ensureModal()
	a.ModalHeading = fn
	return a
}

// AsReadOnly makes a modal that only shows its schema. The fields are disabled, and the modal
// has a button to close it but none to submit it.
func (a *Action) AsReadOnly() *Action {
	a.ensureModal().CloseByClick = true
	a.ReadOnly = true
	return a
}

func (a *Action) ensureModal() *wire.ModalConfig {
	if a.Modal == nil {
		a.WithModal(wire.ModalConfig{Heading: a.resolveLabel(nil)})
	}
	return a.Modal
}

func (a *Action) RequiresConfirmation(heading, description string) *Action {
	a.RequiresConfirm = true
	return a.WithModal(wire.ModalConfig{
		Heading:     heading,
		Description: description,
		Width:       "md",
		SubmitLabel: "Confirm",
		A11yRole:    "alertdialog",
	})
}

// RequiresPasswordConfirmation enables confirmation modal semantics and ensures
// the action's modal schema contains a required current_password field.
func (a *Action) RequiresPasswordConfirmation() *Action {
	a.RequiresConfirm = true
	a.RequiresPasswordConfirm = true
	if a.Modal == nil {
		a.WithModal(wire.ModalConfig{
			Heading:     "Confirm password",
			Description: "Please enter your current password to confirm this action.",
			Width:       "md",
			SubmitLabel: "Confirm",
		})
	}
	a.Modal.Icon = cmp.Or(a.Modal.Icon, "heroicon-o-lock-closed")
	a.Modal.IconColor = cmp.Or(a.Modal.IconColor, "warning")
	a.Modal.CloseByClick = false
	a.Modal.A11yRole = "alertdialog"
	a.ensurePasswordField()
	return a
}

func (a *Action) ensurePasswordField() {
	pwField := schema.TextInput("current_password").
		Label("Current Password").
		Password(true).
		Required()
	if a.Schema == nil {
		a.Schema = schema.NewBlueprint(pwField)
		return
	}
	if _, exists := a.Schema.ReactiveByPath("current_password"); !exists {
		a.Schema = schema.NewBlueprint(append(slices.Clone(a.Schema.Nodes()), pwField)...)
	}
}

// WithModal sets the texts and the behaviour of the modal. It keeps the options of an earlier
// call, such as the icon, that cfg leaves out.
func (a *Action) WithModal(cfg wire.ModalConfig) *Action {
	if previous := a.Modal; previous != nil {
		cfg.Icon = cmp.Or(cfg.Icon, previous.Icon)
		cfg.IconColor = cmp.Or(cfg.IconColor, previous.IconColor)
		cfg.SlideOver = cfg.SlideOver || previous.SlideOver
		cfg.StickyHeader = cfg.StickyHeader || previous.StickyHeader
		cfg.StickyFooter = cfg.StickyFooter || previous.StickyFooter
		cfg.SubmitColor = cmp.Or(cfg.SubmitColor, previous.SubmitColor)
		cfg.CloseByEscape = cmp.Or(cfg.CloseByEscape, previous.CloseByEscape)
		if len(cfg.ExtraFooterActions) == 0 {
			cfg.ExtraFooterActions = previous.ExtraFooterActions
		}
	}
	cfg.Width = cmp.Or(cfg.Width, "lg")
	cfg.SubmitLabel = cmp.Or(cfg.SubmitLabel, "Submit")
	cfg.CancelLabel = cmp.Or(cfg.CancelLabel, "Cancel")
	cfg.A11yRole = cmp.Or(cfg.A11yRole, "dialog")
	cfg.ExtraFooterActions = slices.Clone(cfg.ExtraFooterActions)
	a.Modal = &cfg
	return a
}

// WithModalIcon sets the icon and semantic color displayed in the action modal header.
func (a *Action) WithModalIcon(icon, color string) *Action {
	m := a.ensureModal()
	m.Icon = icon
	m.IconColor = color
	return a
}

// WithStickyModalHeader keeps the modal header pinned while modal content scrolls.
func (a *Action) WithStickyModalHeader(v ...bool) *Action {
	a.ensureModal().StickyHeader = optional.Bool(v)
	return a
}

// WithStickyModalFooter keeps the modal footer pinned while modal content scrolls.
func (a *Action) WithStickyModalFooter(v ...bool) *Action {
	a.ensureModal().StickyFooter = optional.Bool(v)
	return a
}

// WithExtraModalFooterActions appends secondary action descriptors to the modal footer.
func (a *Action) WithExtraModalFooterActions(actions ...wire.ActionDescriptor) *Action {
	m := a.ensureModal()
	m.ExtraFooterActions = append(m.ExtraFooterActions, actions...)
	return a
}

// WithModalSubmitColor overrides the semantic color token of the modal's primary submit button.
func (a *Action) WithModalSubmitColor(color string) *Action {
	a.ensureModal().SubmitColor = color
	return a
}

// WithCloseByEscape configures whether pressing Escape closes this action modal (default true).
func (a *Action) WithCloseByEscape(enabled bool) *Action {
	a.ensureModal().CloseByEscape = &enabled
	return a
}

// SlideOver shows the modal as a panel at the side of the page.
func (a *Action) SlideOver() *Action {
	a.ensureModal().SlideOver = true
	return a
}

func (a *Action) WithSchema(bp *schema.Blueprint) *Action {
	a.Schema = bp
	if a.RequiresPasswordConfirm {
		a.ensurePasswordField()
	}
	a.ensureModal()
	return a
}

func (a *Action) WithAuthorize(fn func(*schema.EvalContext) bool) *Action {
	a.Authorize = fn
	return a
}

func (a *Action) WithVisible(fn func(*schema.EvalContext) bool) *Action {
	a.Visible = fn
	return a
}

// WithDisabled configures a per-request predicate controlling whether the action button is disabled.
func (a *Action) WithDisabled(fn func(*schema.EvalContext) bool) *Action {
	a.Disabled = fn
	return a
}

// WithBadge configures a per-request predicate returning a badge label rendered on the action button.
func (a *Action) WithBadge(fn func(*schema.EvalContext) string) *Action {
	a.Badge = fn
	return a
}

// WithBadgeColor sets the semantic color token for the action button badge.
func (a *Action) WithBadgeColor(color string) *Action {
	a.BadgeColor = color
	return a
}

func (a *Action) WithFillForm(fn func(*schema.EvalContext) (map[string]any, error)) *Action {
	a.FillForm = fn
	return a
}

// InitialState returns a copy of the values that FillForm fills the form with.
func (a *Action) InitialState(ec *schema.EvalContext) (map[string]any, error) {
	if a.FillForm == nil {
		return make(map[string]any), nil
	}
	state, err := a.FillForm(ec)
	return schema.CloneState(state), err
}

func (a *Action) WithBefore(fn func(*schema.EvalContext, map[string]any) error) *Action {
	a.Before = fn
	return a
}

func (a *Action) WithRun(fn func(*schema.EvalContext, map[string]any) (Outcome, error)) *Action {
	a.Run = fn
	return a
}

func (a *Action) WithAfter(fn func(*schema.EvalContext, map[string]any) error) *Action {
	a.After = fn
	return a
}

// ChunkSelectedRecords executes RunBulkChunk in batches of chunkSize records, or of 100
// when chunkSize is 0 or less, for bulk actions.
func (a *Action) ChunkSelectedRecords(chunkSize int, fn func(ec *schema.EvalContext, keys []string, formData map[string]any) error) *Action {
	a.BulkChunkSize = chunkSize
	a.RunBulkChunk = fn
	return a
}

// RegisterSubAction registers a nested modal action (e.g., componentPath="customer_id", sub.Name="createOption").
func (a *Action) RegisterSubAction(componentPath string, sub *Action) *Action {
	if a.SubActions == nil {
		a.SubActions = make(map[string]*Action)
	}
	key := sub.Name
	if componentPath != "" {
		key = componentPath + ":" + sub.Name
	}
	a.SubActions[key] = sub
	return a
}

// OpensModal reports whether invoking this action lazily hydrates a modal.
func (a *Action) OpensModal() bool {
	return a.RequiresConfirm || a.Modal != nil || a.Schema != nil
}

// Descriptor produces a lightweight ActionDescriptor for embedding in tables/headers.
// Modal schemas are intentionally excluded and hydrated lazily via /_action/mount.
func (a *Action) Descriptor(ec *schema.EvalContext) (wire.ActionDescriptor, bool) {
	if a.Visible != nil && !a.Visible(ec) {
		return wire.ActionDescriptor{}, false
	}
	if a.Authorize != nil && !a.Authorize(ec) {
		return wire.ActionDescriptor{}, false
	}
	desc := wire.ActionDescriptor{
		Name:        a.Name,
		Label:       a.resolveLabel(ec),
		Icon:        a.Icon,
		Color:       a.Color,
		OpensModal:  a.OpensModal(),
		BadgeColor:  a.BadgeColor,
		KeyBindings: a.KeyBindings,
	}
	if a.Disabled != nil {
		desc.Disabled = a.Disabled(ec)
	}
	if a.Badge != nil {
		desc.Badge = a.Badge(ec)
	}
	if a.URL != nil {
		desc.URL = schema.SafeURL(a.URL(ec))
	}
	return desc, true
}

func (a *Action) resolveLabel(ec *schema.EvalContext) string {
	if a.Label != nil {
		return ec.Text(a.Label(ec))
	}
	return ec.Text(naming.Humanize(a.Name, "-_"))
}

// resolvedModal returns the modal for the request, in the language of the panel.
func (a *Action) resolvedModal(ec *schema.EvalContext) wire.ModalConfig {
	m := wire.ModalConfig{Width: "md", SubmitLabel: "Confirm", CloseByClick: true}
	if a.Modal != nil {
		m = *a.Modal
	}
	m.Heading = cmp.Or(ec.Text(m.Heading), a.resolveLabel(ec))
	if a.ModalHeading != nil {
		m.Heading = cmp.Or(a.ModalHeading(ec), m.Heading)
	}
	m.Description = ec.Text(m.Description)
	m.Width = cmp.Or(m.Width, "lg")
	m.SubmitLabel = ec.Text(cmp.Or(m.SubmitLabel, "Submit"))
	m.SubmitColor = cmp.Or(m.SubmitColor, a.Color, "primary")
	m.CancelLabel = ec.Text(cmp.Or(m.CancelLabel, "Cancel"))
	if a.ReadOnly {
		m.SubmitLabel = ""
		m.CancelLabel = ec.Text("Close")
	}
	m.A11yRole = cmp.Or(m.A11yRole, "dialog")
	m.ExtraFooterActions = slices.Clone(m.ExtraFooterActions)
	for i := range m.ExtraFooterActions {
		m.ExtraFooterActions[i].Label = ec.Text(m.ExtraFooterActions[i].Label)
	}
	return m
}

// ActionGroup bundles multiple actions into a single dropdown menu descriptor.
func ActionGroup(name, label, icon string, ec *schema.EvalContext, actions ...*Action) (wire.ActionDescriptor, bool) {
	children := make([]wire.ActionDescriptor, 0, len(actions))
	for _, act := range actions {
		if act == nil {
			continue
		}
		if d, ok := act.Descriptor(ec); ok {
			children = append(children, d)
		}
	}
	if len(children) == 0 {
		return wire.ActionDescriptor{}, false
	}
	return wire.ActionDescriptor{
		Name:  name,
		Label: ec.Text(label),
		Icon:  icon,
		Group: children,
	}, true
}

// --- Built-in Standard CRUD & Relation Action Factories ---

func CreateAction() *Action {
	return New("create").WithLabel("Create").WithIcon("heroicon-m-plus").WithColor("primary").AsHeader()
}

func EditAction() *Action {
	return New("edit").WithLabel("Edit").WithIcon("heroicon-m-pencil-square").AsRow()
}

func ViewAction() *Action {
	return New("view").WithLabel("View").WithIcon("heroicon-m-eye").AsRow()
}

func DeleteAction() *Action {
	return New("delete").
		WithLabel("Delete").
		WithIcon("heroicon-m-trash").
		WithColor("danger").
		AsRow().
		RequiresConfirmation("Delete record", "Are you sure you want to delete this record?")
}

func RestoreAction() *Action {
	return New("restore").
		WithLabel("Restore").
		WithIcon("heroicon-m-arrow-uturn-left").
		WithColor("success").
		AsRow().
		RequiresConfirmation("Restore record", "Restore this trashed record?")
}

func ForceDeleteAction() *Action {
	return New("force_delete").
		WithLabel("Delete permanently").
		WithIcon("heroicon-m-trash").
		WithColor("danger").
		AsRow().
		RequiresConfirmation("Permanently delete", "This action cannot be undone.")
}

func ReplicateAction() *Action {
	return New("replicate").WithLabel("Replicate").WithIcon("heroicon-m-document-duplicate").WithColor("gray")
}

func AttachAction() *Action {
	return New("attach").WithLabel("Attach").WithIcon("heroicon-m-link").WithColor("primary")
}

func DetachAction() *Action {
	return New("detach").WithLabel("Detach").WithIcon("heroicon-m-link-slash").WithColor("danger").
		RequiresConfirmation("Detach record", "Detach this related record?")
}

func AssociateAction() *Action {
	return New("associate").WithLabel("Associate").WithIcon("heroicon-m-plus-circle").WithColor("primary")
}

func DissociateAction() *Action {
	return New("dissociate").WithLabel("Dissociate").WithIcon("heroicon-m-minus-circle").WithColor("danger").
		RequiresConfirmation("Dissociate record", "Dissociate this related record?")
}

// bulkAction builds a confirmed, chunked bulk action that reloads reloadTarget and
// shows successTitle when every chunk has completed.
func bulkAction(
	name, label, icon, color string,
	confirmHeading, confirmBody string,
	reloadTarget, successTitle string,
	chunkSize int,
	fn func(ec *schema.EvalContext, keys []string) error,
) *Action {
	return New(name).
		WithLabel(label).
		WithIcon(icon).
		WithColor(color).
		AsBulk().
		RequiresConfirmation(confirmHeading, confirmBody).
		ChunkSelectedRecords(chunkSize, func(ec *schema.EvalContext, keys []string, _ map[string]any) error {
			return fn(ec, keys)
		}).
		WithRun(func(*schema.EvalContext, map[string]any) (Outcome, error) {
			return Close().WithReload(reloadTarget).WithNotification(wire.Notification{
				ID:         "ntf_" + uuid.NewString(),
				Status:     "success",
				Title:      successTitle,
				DurationMS: 4000,
			}), nil
		})
}

// BulkDeleteAction creates a chunked bulk delete action executing fn in batches.
func BulkDeleteAction(chunkSize int, fn func(ec *schema.EvalContext, keys []string) error) *Action {
	return bulkAction("bulk_delete", "Delete selected", "heroicon-m-trash", "danger",
		"Delete selected records", "Are you sure you want to delete the selected records?",
		"table", "Selected records deleted", chunkSize, fn)
}

// BulkRestoreAction creates a chunked bulk restore action for soft-deleted records.
func BulkRestoreAction(chunkSize int, fn func(ec *schema.EvalContext, keys []string) error) *Action {
	return bulkAction("bulk_restore", "Restore selected", "heroicon-m-arrow-uturn-left", "success",
		"Restore selected records", "Restore all selected trashed records?",
		"table", "Selected records restored", chunkSize, fn)
}

// BulkForceDeleteAction creates a chunked bulk permanent-delete action for soft-deleted records.
func BulkForceDeleteAction(chunkSize int, fn func(ec *schema.EvalContext, keys []string) error) *Action {
	return bulkAction("bulk_force_delete", "Force delete selected", "heroicon-m-trash", "danger",
		"Permanently delete selected records", "This action cannot be undone.",
		"table", "Selected records permanently deleted", chunkSize, fn)
}

// DetachBulkAction creates a chunked bulk detach action for pivot relation managers.
func DetachBulkAction(chunkSize int, fn func(ec *schema.EvalContext, keys []string) error) *Action {
	return bulkAction("bulk_detach", "Detach selected", "heroicon-m-link-slash", "danger",
		"Detach selected records", "Detach all selected related records?",
		"relation_managers", "Selected records detached", chunkSize, fn)
}

// DissociateBulkAction creates a chunked bulk dissociate action for has-many/morph-many relation managers.
func DissociateBulkAction(chunkSize int, fn func(ec *schema.EvalContext, keys []string) error) *Action {
	return bulkAction("bulk_dissociate", "Dissociate selected", "heroicon-m-minus-circle", "danger",
		"Dissociate selected records", "Dissociate all selected related records?",
		"relation_managers", "Selected records dissociated", chunkSize, fn)
}
