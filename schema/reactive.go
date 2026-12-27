package schema

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/itbm-labs/filago/wire"
)

// EvaluatePatch runs the hook of the field that the user changed, and returns the changes to
// the state and to the nodes of the form.
func EvaluatePatch(bp *Blueprint, ec *EvalContext, req wire.SchemaEvalRequest) (wire.SchemaEvalResponse, error) {
	resp := wire.SchemaEvalResponse{
		WireVersion: wire.Version,
		Revision:    req.Revision,
		Errors:      make(map[string][]string),
	}
	if bp == nil {
		return resp, nil
	}

	// The patches are the differences with the form that the user sees now.
	beforeEC := ec.WithState(nil)
	beforeEC.StoredState = ec.StoredState
	if len(req.PrevState) > 0 {
		beforeEC.ReceiveState(bp, req.PrevState)
	} else {
		beforeEC.State = CloneState(ec.StoredState)
		hydrateState(bp.nodes, beforeEC, "", false)
	}
	before, err := evaluateFlat(bp, beforeEC)
	if err != nil {
		return resp, err
	}

	ec.ReceiveState(bp, req.State)
	ec.Mutations = make(map[string]any)
	ec.Dirty = make(map[string]struct{}, len(req.DirtyPaths)+1)
	for _, path := range req.DirtyPaths {
		ec.Dirty[path] = struct{}{}
	}
	if req.TriggerPath != "" {
		ec.Dirty[req.TriggerPath] = struct{}{}
		errs, err := runTrigger(bp, ec, req.TriggerPath, beforeEC.Get(req.TriggerPath))
		if err != nil {
			return resp, err
		}
		if len(errs) > 0 {
			resp.Errors[req.TriggerPath] = errs
		}
	}
	if len(ec.Mutations) > 0 {
		resp.StatePatch = CloneState(ec.Mutations)
	}

	after, err := evaluateFlat(bp, ec)
	if err != nil {
		return resp, err
	}
	patches := make(map[string]wire.NodePatch)
	for _, id := range slices.Sorted(maps.Keys(after)) {
		old, existed := before[id]
		if !existed {
			continue // The patch of the item container holds the new item.
		}
		if patch, changed := diffNode(old, after[id]); changed {
			patches[id] = patch
		}
		if old.Visible != after[id].Visible {
			resp.A11yAnnouncements = append(resp.A11yAnnouncements, visibilityAnnouncement(ec, after[id]))
		}
	}
	if len(patches) > 0 {
		resp.NodePatches = patches
	}
	return resp, nil
}

// runTrigger runs the hook of the visible field at path, and returns its validation errors.
func runTrigger(bp *Blueprint, ec *EvalContext, path string, oldValue any) ([]string, error) {
	field, fieldEC, localPath := visibleFieldAt(bp.nodes, ec, path, "")
	if field == nil {
		return nil, nil
	}
	if err := field.OnStateUpdated(fieldEC, oldValue, fieldEC.Get(localPath)); err != nil {
		return nil, fmt.Errorf("filago/schema: OnStateUpdated(%s): %w", path, err)
	}
	// The hook can change values of the item, and of the items and the form around it.
	for item := fieldEC; item != ec; item = item.Parent {
		for key, value := range item.Mutations {
			root, full := item.rootPath(key)
			root.Mutations[full] = value
		}
	}
	if !field.IsVisible(fieldEC) || field.IsDisabled(fieldEC) {
		return nil, nil
	}
	return validateAt(field, fieldEC, localPath, fieldEC.Get(localPath)), nil
}

// ErrUnknownField is returned for a path that is not a visible field of the schema.
var ErrUnknownField = errors.New("filago/schema: unknown field")

// SearchOptions searches the options of the field at path. The state of ec decides which
// fields are visible, so it must hold the current state of the form.
func SearchOptions(bp *Blueprint, ec *EvalContext, path string, search string) ([]wire.SelectOption, error) {
	if bp != nil && path != "" {
		if field, fieldEC, _ := visibleFieldAt(bp.nodes, ec, path, ""); field != nil {
			return field.SearchOptions(fieldEC, search)
		}
	}
	return nil, fmt.Errorf("%w: %q", ErrUnknownField, path)
}

// visibleFieldAt finds the field at path. It returns the context that holds the state of the
// field, and the path of the field in it. For a field in a repeater or builder item, this is
// the context of the item. It returns nil when the field or one of the nodes around it is
// hidden.
func visibleFieldAt(nodes []Node, ec *EvalContext, path, relPrefix string) (ReactiveNode, *EvalContext, string) {
	for _, n := range nodes {
		if n == nil || !isVisible(n, ec) {
			continue
		}
		localPath := prefixPathIfNeeded(relPrefix, n.Path())
		if rn, ok := n.(ReactiveNode); ok && localPath == path {
			return rn, ec, path
		}
		if f, ok := n.(*Field); ok && f.isItemContainer() {
			if rest, inside := strings.CutPrefix(path, localPath+"."); inside {
				key, _, _ := strings.Cut(rest, ".")
				view := f.itemAt(ec, localPath, key, lookupItem(ec, localPath, key))
				fieldPath, _ := strings.CutPrefix(path, view.path+".")
				return visibleFieldAt(view.nodes, view.ec, fieldPath, "")
			}
			continue
		}
		if field, fieldEC, fieldPath := visibleFieldAt(n.Children(), ec, path, childPrefix(n, relPrefix)); field != nil {
			return field, fieldEC, fieldPath
		}
	}
	return nil, nil, ""
}

func isVisible(n Node, ec *EvalContext) bool {
	node, ok := n.(interface{ IsVisible(*EvalContext) bool })
	return !ok || node.IsVisible(ec)
}

func lookupItem(ec *EvalContext, containerPath, key string) map[string]any {
	items, _ := ec.Get(containerPath).(map[string]any)
	item, _ := items[key].(map[string]any)
	if item == nil {
		return map[string]any{}
	}
	return item
}

// evaluateFlat returns all nodes of the form by ID.
func evaluateFlat(bp *Blueprint, ec *EvalContext) (map[string]wire.SchemaNode, error) {
	nodes, err := evaluateNodes(bp.nodes, ec, "")
	if err != nil {
		return nil, err
	}
	byID := make(map[string]wire.SchemaNode)
	flattenNodes(nodes, byID)
	return byID, nil
}

func flattenNodes(nodes []wire.SchemaNode, byID map[string]wire.SchemaNode) {
	for _, n := range nodes {
		if n.ID != "" {
			byID[n.ID] = n
		}
		flattenNodes(n.Children, byID)
	}
}

func visibilityAnnouncement(ec *EvalContext, node wire.SchemaNode) string {
	attribute := map[string]any{"attribute": cmp.Or(node.Label, node.Path)}
	switch {
	case !node.Visible:
		return ec.Text("The :attribute field is now hidden.", attribute)
	case node.Required:
		return ec.Text("The :attribute field is now visible and required.", attribute)
	default:
		return ec.Text("The :attribute field is now visible.", attribute)
	}
}

// changedValue returns a pointer to after when it is not equal to before. It sets changed
// then.
func changedValue[V comparable](before, after V, changed *bool) *V {
	if before == after {
		return nil
	}
	*changed = true
	return &after
}

func diffNode(before, after wire.SchemaNode) (patch wire.NodePatch, changed bool) {
	patch.Visible = changedValue(before.Visible, after.Visible, &changed)
	patch.Disabled = changedValue(before.Disabled, after.Disabled, &changed)
	patch.Required = changedValue(before.Required, after.Required, &changed)
	patch.Label = changedValue(before.Label, after.Label, &changed)
	patch.HelperText = changedValue(before.HelperText, after.HelperText, &changed)

	oldOptions, _ := before.Props["options"].([]wire.SelectOption)
	options, _ := after.Props["options"].([]wire.SelectOption)
	if !slices.Equal(oldOptions, options) {
		patch.Options = options
		patch.ClearOptions = len(options) == 0
		changed = true
	}

	// Clients merge props_patch into the current props, so a removed prop is sent as nil.
	props := make(map[string]any)
	for key, value := range after.Props {
		if key != "options" && !reflect.DeepEqual(before.Props[key], value) {
			props[key] = value
		}
	}
	for key := range before.Props {
		if _, kept := after.Props[key]; !kept && key != "options" {
			props[key] = nil
		}
	}
	if len(props) > 0 {
		patch.PropsPatch = props
		changed = true
	}

	switch after.Kind {
	case "repeater", "builder", "repeatable_entry":
		if !slices.EqualFunc(before.Children, after.Children, sameItem) {
			patch.Children = after.Children
			changed = true
		}
	}
	return patch, changed
}

func sameItem(a, b wire.SchemaNode) bool {
	return a.ID == b.ID && a.Kind == b.Kind && a.Props["block_type"] == b.Props["block_type"]
}
