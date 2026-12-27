package schema

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/itbm-labs/filago/internal/dotpath"
	"github.com/itbm-labs/filago/internal/message"
	"github.com/itbm-labs/filago/wire"
)

// TranslateFunc looks up a localized message by key with optional placeholder substitutions
// (e.g. ":attribute", ":min") and returns fallback when no translation matches.
type TranslateFunc func(key, fallback string, params map[string]any) string

// RelationshipOptionsQuery selects the options of a Field.Relationship(name, titleAttr) field.
type RelationshipOptionsQuery struct {
	Relation       string
	TitleAttribute string
	Search         string
	Limit          int // 0 uses the default of the loader
	// Keys limits the result to the options with these values, whatever Search and Limit are.
	// A nil slice means no limit, and an empty slice matches nothing.
	Keys []string
}

// RelationshipOptionsFunc loads the options that the current user can select, from the host
// Panel or a repository.
type RelationshipOptionsFunc func(ec *EvalContext, query RelationshipOptionsQuery) ([]wire.SelectOption, error)

// EvalContext is allocated per HTTP request and passed to every dynamic closure.
// Never store or share EvalContext across concurrent requests.
type EvalContext struct {
	Ctx                     context.Context
	Operation               string // "create", "edit", "view", or the open actions, e.g. "edit/createOption@customer_id"
	ReadOnly                bool   // Disables every field, for a form that only shows a record
	PanelID                 string
	TenantID                string
	UserID                  string
	RecordKey               string
	Locale                  string
	Record                  any // Typed record accessible via schema.RecordAs[T](ec)
	State                   map[string]any
	StoredState             map[string]any // State of the saved record. A submit keeps its values for item fields that the user cannot change
	Dirty                   map[string]struct{}
	Mutations               map[string]any // Captures ec.Set(...) calls to compute reactive state_patch
	Parent                  *EvalContext   // Enclosing EvalContext for repeater/builder/infolist items (enables "../" paths)
	UploadStager            TempUploadStager
	Translate               TranslateFunc
	LoadRelationshipOptions RelationshipOptionsFunc

	currentPath       string // Path of the field that Validate checks
	itemContainerPath string // Path in Parent of the repeater or builder that holds this item
	itemPath          string // Path in Parent of the state of this item
	concealed         bool   // A layout around the current nodes is hidden
}

// T resolves a localized message via ec.Translate (falling back to fallback with :param replacement).
func (ec *EvalContext) T(key, fallback string, params map[string]any) string {
	if ec != nil && ec.Translate != nil {
		if translated := ec.Translate(key, fallback, params); translated != "" {
			return translated
		}
	}
	return message.Format(fallback, params)
}

// Text returns text in the language of the panel. The English text is the key of the
// translation. Filago uses it for every label, so labels need no separate keys:
//
//	translator.Add("fr", map[string]string{"Delete selected": "Supprimer la sélection"})
func (ec *EvalContext) Text(text string, params ...map[string]any) string {
	if text == "" {
		return ""
	}
	var values map[string]any
	if len(params) > 0 {
		values = params[0]
	}
	return ec.T(text, text, values)
}

// TranslateOptions returns a copy of options with their labels in the language of the panel.
func (ec *EvalContext) TranslateOptions(options []wire.SelectOption) []wire.SelectOption {
	out := slices.Clone(options)
	for i := range out {
		out[i].Label = ec.Text(out[i].Label)
	}
	return out
}

// invalid returns the validation message for key. The label replaces ":attribute" in it.
func (ec *EvalContext) invalid(key, text, label string, params map[string]any) string {
	values := map[string]any{"attribute": label}
	maps.Copy(values, params)
	return ec.T(key, text, values)
}

// textProps are the node properties that hold text for the user.
var textProps = []string{
	"hint", "prefix", "suffix", "add_action_label", "delete_action_label", "key_label", "value_label",
}

// nodeProps returns a copy of props with its texts in the language of the panel.
func (ec *EvalContext) nodeProps(props map[string]any) map[string]any {
	out := make(map[string]any, len(props)+4)
	maps.Copy(out, props)
	for _, key := range textProps {
		if text, ok := out[key].(string); ok {
			out[key] = ec.Text(text)
		}
	}
	return out
}

// addActions adds actions to props, with their labels in the language of the panel.
func (ec *EvalContext) addActions(props map[string]any, key string, actions []InlineActionRef) {
	if len(actions) == 0 {
		return
	}
	translated := make([]InlineActionRef, len(actions))
	for i, act := range actions {
		translated[i] = ec.translateAction(act)
	}
	props[key] = translated
}

func (ec *EvalContext) translateAction(act InlineActionRef) InlineActionRef {
	act.Label = ec.Text(act.Label)
	act.A11yLabel = ec.Text(act.A11yLabel)
	return act
}

// NewEvalContext initializes a per-request EvalContext with non-nil maps.
func NewEvalContext(ctx context.Context) *EvalContext {
	if ctx == nil {
		ctx = context.Background()
	}
	return &EvalContext{
		Ctx:       ctx,
		State:     make(map[string]any),
		Dirty:     make(map[string]struct{}),
		Mutations: make(map[string]any),
	}
}

// WithState returns an EvalContext for a separate form that holds state, with the user,
// record, and services of ec.
func (ec *EvalContext) WithState(state map[string]any) *EvalContext {
	child := NewEvalContext(ec.Ctx)
	child.Operation = ec.Operation
	child.ReadOnly = ec.ReadOnly
	child.PanelID = ec.PanelID
	child.TenantID = ec.TenantID
	child.UserID = ec.UserID
	child.RecordKey = ec.RecordKey
	child.Locale = ec.Locale
	child.Record = ec.Record
	child.UploadStager = ec.UploadStager
	child.Translate = ec.Translate
	child.LoadRelationshipOptions = ec.LoadRelationshipOptions
	if state != nil {
		child.State = state
	}
	return child
}

// itemContext returns a child EvalContext for one repeater, builder, or infolist item. The
// item is in the container at containerPath, and itemPath is the path of its state.
func (ec *EvalContext) itemContext(state map[string]any, containerPath, itemPath string) *EvalContext {
	child := ec.WithState(state)
	child.Parent = ec
	child.itemContainerPath = containerPath
	child.itemPath = itemPath
	child.concealed = ec.concealed
	return child
}

func (ec *EvalContext) resolveRelative(path string) (*EvalContext, string, bool) {
	curr := ec
	rem := path
	for strings.HasPrefix(rem, "../") {
		if curr == nil || curr.Parent == nil {
			return nil, "", false
		}
		curr = curr.Parent
		rem = strings.TrimPrefix(rem, "../")
	}
	if curr == nil || rem == "" {
		return nil, "", false
	}
	return curr, rem, true
}

// Get reads a value from ec.State using dot-notation (e.g., "shipping.city" or "items.{uuid}.qty")
// and supports "../" relative parent path prefixes when Parent is set.
func (ec *EvalContext) Get(path string) any {
	value, _ := ec.Lookup(path)
	return value
}

// Lookup reads a value as Get does and reports whether the state contains path. A path
// that holds nil is present.
func (ec *EvalContext) Lookup(path string) (any, bool) {
	target, resolved, ok := ec.resolveRelative(path)
	if !ok || target.State == nil {
		return nil, false
	}
	return dotpath.Lookup(target.State, resolved)
}

// Collect returns the values that the state contains for paths, keyed by path. A path that
// the state does not contain is left out, so that it does not clear a saved value.
func (ec *EvalContext) Collect(paths map[string]struct{}) map[string]any {
	values := make(map[string]any, len(paths))
	for path := range paths {
		if value, ok := ec.Lookup(path); ok {
			values[path] = value
		}
	}
	return values
}

// Set mutates a dot-notation value in ec.State (supporting "../" parent prefixes)
// and records it in Mutations so reactive /_schema/evaluate calls emit targeted state_patch deltas.
func (ec *EvalContext) Set(path string, value any) {
	target, resolved, ok := ec.resolveRelative(path)
	if !ok {
		return
	}
	if target.State == nil {
		target.State = make(map[string]any)
	}
	if target.Mutations == nil {
		target.Mutations = make(map[string]any)
	}

	setStatePath(target.State, resolved, value)
	target.Mutations[resolved] = value
}

// IsDirty reports whether the user changed path since the form opened.
func (ec *EvalContext) IsDirty(path string) bool {
	target, resolved, ok := ec.resolveRelative(path)
	if !ok {
		return false
	}
	root, full := target.rootPath(resolved)
	_, exists := root.Dirty[full]
	return exists
}

// rootPath returns the context of the full form, and the path in it of the path in ec.
func (ec *EvalContext) rootPath(path string) (*EvalContext, string) {
	for ec.Parent != nil {
		path = joinStatePath(ec.itemPath, path)
		ec = ec.Parent
	}
	return ec, path
}

// RecordAs extracts the typed record T from EvalContext, handling both T and *T transparently.
func RecordAs[T any](ec *EvalContext) (T, bool) {
	var zero T
	if ec == nil || ec.Record == nil {
		return zero, false
	}
	if v, ok := ec.Record.(T); ok {
		return v, true
	}
	if ptr, ok := ec.Record.(*T); ok && ptr != nil {
		return *ptr, true
	}
	return zero, false
}
