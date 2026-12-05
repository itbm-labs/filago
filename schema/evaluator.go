package schema

import (
	"fmt"
	"reflect"

	"github.com/itbm-labs/filago/wire"
)

// Evaluate renders an immutable Blueprint against a per-request EvalContext into a wire.SchemaPayload.
func Evaluate(bp *Blueprint, ec *EvalContext, contextToken string, revision int64) (wire.SchemaPayload, error) {
	if revision <= 0 {
		revision = 1
	}
	payload := wire.SchemaPayload{
		ContextToken: contextToken,
		Revision:     revision,
		State:        CloneState(ec.State),
		Nodes:        make([]wire.SchemaNode, 0),
	}
	if bp == nil {
		return payload, nil
	}

	// Populate missing field defaults into state before evaluating visual nodes.
	for _, rn := range bp.ReactiveNodes() {
		if df, ok := rn.(interface {
			DefaultValue(*EvalContext) (any, bool)
		}); ok {
			if rn.Path() != "" && ec.Get(rn.Path()) == nil {
				if v, has := df.DefaultValue(ec); has {
					ec.Set(rn.Path(), v)
				}
			}
		}
	}
	payload.State = CloneState(ec.State)

	nodes, err := evaluateNodes(bp.Nodes(), ec)
	if err != nil {
		return wire.SchemaPayload{}, err
	}
	payload.State = CloneState(ec.State)
	payload.Nodes = nodes
	return payload, nil
}

// EvaluatePatch handles POST /{panel}/_schema/evaluate by running reactive hooks
// against the immutable Blueprint and returning revision-guarded delta patches.
func EvaluatePatch(bp *Blueprint, ec *EvalContext, req wire.SchemaEvalRequest, prevState map[string]any) (wire.SchemaEvalResponse, error) {
	resp := wire.SchemaEvalResponse{
		WireVersion: wire.Version,
		Revision:    req.Revision,
		Errors:      make(map[string][]string),
	}
	if bp == nil {
		return resp, nil
	}

	// Snapshot prior node states (before trigger) so we can compute minimal node_patches & a11y announcements.
	beforeEC := &EvalContext{
		Ctx:       ec.Ctx,
		Operation: ec.Operation,
		PanelID:   ec.PanelID,
		TenantID:  ec.TenantID,
		UserID:    ec.UserID,
		RecordKey: ec.RecordKey,
		Locale:    ec.Locale,
		Record:    ec.Record,
		State:     CloneState(prevState),
		Dirty:     make(map[string]struct{}),
		Mutations: make(map[string]any),
	}
	beforeNodes, err := evaluateFlat(bp.Nodes(), beforeEC)
	if err != nil {
		return resp, err
	}

	// Prepare current evaluation context with incoming state and dirty paths.
	ec.State = CloneState(req.State)
	ec.Mutations = make(map[string]any)
	ec.Dirty = make(map[string]struct{}, len(req.DirtyPaths)+1)
	for _, p := range req.DirtyPaths {
		ec.Dirty[p] = struct{}{}
	}
	if req.TriggerPath != "" {
		ec.Dirty[req.TriggerPath] = struct{}{}
	}

	// Execute OnStateUpdated on triggered reactive node.
	if req.TriggerPath != "" {
		if rn, ok := bp.ReactiveByPath(req.TriggerPath); ok {
			oldVal := beforeEC.Get(req.TriggerPath)
			newVal := ec.Get(req.TriggerPath)
			if err := rn.OnStateUpdated(ec, oldVal, newVal); err != nil {
				return resp, fmt.Errorf("filago/schema: OnStateUpdated(%s): %w", req.TriggerPath, err)
			}
			// Validate triggered field when visible and enabled.
			if rn.IsVisible(ec) && !rn.IsDisabled(ec) {
				if errs := rn.Validate(ec, ec.Get(req.TriggerPath)); len(errs) > 0 {
					resp.Errors[req.TriggerPath] = errs
				}
			}
		}
	}

	if len(ec.Mutations) > 0 {
		resp.StatePatch = CloneState(ec.Mutations)
	}

	afterNodes, err := evaluateFlat(bp.Nodes(), ec)
	if err != nil {
		return resp, err
	}

	patches := make(map[string]wire.NodePatch)
	var announcements []string
	for id, after := range afterNodes {
		before, existed := beforeNodes[id]
		if !existed {
			continue
		}
		patch, changed, a11y := diffSchemaNode(before, after)
		if changed {
			patches[id] = patch
		}
		if a11y != "" {
			announcements = append(announcements, a11y)
		}
	}
	if len(patches) > 0 {
		resp.NodePatches = patches
	}
	if len(announcements) > 0 {
		resp.A11yAnnouncements = announcements
	}
	return resp, nil
}

// ValidateAndCollectDehydratable enforces Security Invariant #1 on final POST/PUT
// and /_action/submit: re-evaluates visibility, disabled state, dehydration eligibility,
// HTML sanitization, and validation rules server-side.
func ValidateAndCollectDehydratable(bp *Blueprint, ec *EvalContext) (map[string]struct{}, map[string][]string) {
	allowed := make(map[string]struct{})
	errs := make(map[string][]string)
	if bp == nil {
		return allowed, errs
	}

	walkDehydratable(bp.Nodes(), ec, true, allowed, errs)
	return allowed, errs
}

func walkDehydratable(nodes []Node, ec *EvalContext, parentVisible bool, allowed map[string]struct{}, errs map[string][]string) {
	walkDehydratablePrefixed(nodes, ec, parentVisible, "", allowed, errs)
}

func walkDehydratablePrefixed(nodes []Node, ec *EvalContext, parentVisible bool, prefix string, allowed map[string]struct{}, errs map[string][]string) {
	for _, n := range nodes {
		if n == nil {
			continue
		}
		if f, ok := n.(*Field); ok && f.isItemContainer() {
			walkRepeaterItems(f, ec, parentVisible, prefix, allowed, errs)
			continue
		}

		nodeVisible := parentVisible
		if rn, ok := n.(ReactiveNode); ok {
			nodeVisible = parentVisible && rn.IsVisible(ec)
			if nodeVisible {
				path := joinStatePath(prefix, rn.Path())
				val := ec.Get(rn.Path())

				// Sanitize RichEditor / custom sanitizer fields in-place before validation & dehydration.
				if sn, ok := rn.(SanitizerNode); ok && rn.Path() != "" {
					sanitized := sn.SanitizeValue(val)
					if !reflect.DeepEqual(sanitized, val) {
						ec.Set(rn.Path(), sanitized)
						val = sanitized
					}
				}

				if !rn.IsDisabled(ec) {
					if fieldErrs := rn.Validate(ec, val); len(fieldErrs) > 0 && path != "" {
						errs[path] = append(errs[path], fieldErrs...)
					}
					if rn.IsDehydrated(ec) && path != "" {
						allowed[path] = struct{}{}
					}
				}
			}
		} else {
			// Check container visibility without mutating AST.
			if vis, ok := n.(interface{ IsVisible(*EvalContext) bool }); ok {
				nodeVisible = parentVisible && vis.IsVisible(ec)
			}
		}

		if children := n.Children(); len(children) > 0 {
			walkDehydratablePrefixed(children, ec, nodeVisible, prefix, allowed, errs)
		}
	}
}

func walkRepeaterItems(f *Field, ec *EvalContext, parentVisible bool, prefix string, allowed map[string]struct{}, errs map[string][]string) {
	if !parentVisible || f.IsVisible(ec) == false {
		return
	}
	fullPath := joinStatePath(prefix, f.Path())
	items := f.normalizeItems(ec)

	if f.IsDisabled(ec) {
		return
	}
	if fieldErrs := f.Validate(ec, items); len(fieldErrs) > 0 && fullPath != "" {
		errs[fullPath] = append(errs[fullPath], fieldErrs...)
	}
	if f.IsDehydrated(ec) && fullPath != "" {
		allowed[fullPath] = struct{}{}
	}

	for key, rawItem := range items {
		item, ok := rawItem.(map[string]any)
		if !ok {
			continue
		}
		itemEC := f.itemContext(ec, item)
		childPrefix := fullPath + "." + key
		for _, child := range f.children {
			walkDehydratablePrefixed([]Node{child}, itemEC, true, childPrefix, allowed, errs)
		}
	}
}

func joinStatePath(prefix, path string) string {
	if prefix == "" {
		return path
	}
	if path == "" {
		return prefix
	}
	return prefix + "." + path
}

// SearchOptions resolves async searchable Select/Relationship options from the AST registry.
func SearchOptions(bp *Blueprint, ec *EvalContext, path string, search string) ([]wire.SelectOption, error) {
	if bp == nil {
		return nil, fmt.Errorf("filago/schema: blueprint is nil")
	}
	rn, ok := bp.ReactiveByPath(path)
	if !ok {
		return nil, fmt.Errorf("filago/schema: unknown field path %q", path)
	}
	if !rn.IsVisible(ec) {
		return nil, fmt.Errorf("filago/schema: field %q is not accessible", path)
	}
	return rn.SearchOptions(ec, search)
}

func evaluateNodes(nodes []Node, ec *EvalContext) ([]wire.SchemaNode, error) {
	out := make([]wire.SchemaNode, 0, len(nodes))
	for _, n := range nodes {
		if n == nil {
			continue
		}
		dto, err := n.Evaluate(ec)
		if err != nil {
			return nil, err
		}
		out = append(out, dto)
	}
	return out, nil
}

func evaluateFlat(nodes []Node, ec *EvalContext) (map[string]wire.SchemaNode, error) {
	flat := make(map[string]wire.SchemaNode)
	evaluated, err := evaluateNodes(nodes, ec)
	if err != nil {
		return nil, err
	}
	flattenWireNodes(evaluated, flat)
	return flat, nil
}

func flattenWireNodes(nodes []wire.SchemaNode, out map[string]wire.SchemaNode) {
	for _, n := range nodes {
		if n.ID != "" {
			out[n.ID] = n
		}
		if len(n.Children) > 0 {
			flattenWireNodes(n.Children, out)
		}
	}
}

func diffSchemaNode(before, after wire.SchemaNode) (wire.NodePatch, bool, string) {
	var patch wire.NodePatch
	changed := false
	var a11y string

	if before.Visible != after.Visible {
		v := after.Visible
		patch.Visible = &v
		changed = true
		label := after.Label
		if label == "" {
			label = after.Path
		}
		if after.Visible {
			if after.Required {
				a11y = fmt.Sprintf("%s field is now visible and required.", label)
			} else {
				a11y = fmt.Sprintf("%s field is now visible.", label)
			}
		} else {
			a11y = fmt.Sprintf("%s field is now hidden.", label)
		}
	}
	if before.Disabled != after.Disabled {
		v := after.Disabled
		patch.Disabled = &v
		changed = true
	}
	if before.Required != after.Required {
		v := after.Required
		patch.Required = &v
		changed = true
	}
	if before.Label != after.Label {
		v := after.Label
		patch.Label = &v
		changed = true
	}
	if before.HelperText != after.HelperText {
		v := after.HelperText
		patch.HelperText = &v
		changed = true
	}

	// Check dynamic options or props deltas.
	beforeOpts, _ := before.Props["options"].([]wire.SelectOption)
	afterOpts, _ := after.Props["options"].([]wire.SelectOption)
	if !reflect.DeepEqual(beforeOpts, afterOpts) && len(afterOpts) > 0 {
		patch.Options = afterOpts
		changed = true
	}

	if len(after.Props) > 0 {
		propsDiff := make(map[string]any)
		for k, v := range after.Props {
			if k == "options" {
				continue
			}
			if !reflect.DeepEqual(before.Props[k], v) {
				propsDiff[k] = v
			}
		}
		if len(propsDiff) > 0 {
			patch.PropsPatch = propsDiff
			changed = true
		}
	}

	return patch, changed, a11y
}
