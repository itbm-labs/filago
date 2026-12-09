package schema

import (
	"fmt"
	"reflect"
	"sort"
	"strings"

	"github.com/google/uuid"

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

	// Hydrate state (FormatStateUsing on present values + missing field defaults / DefaultItems).
	hydrateBlueprintState(bp.Nodes(), ec, "", true)
	payload.State = CloneState(ec.State)

	nodes, err := evaluateNodesWithPrefix(bp.Nodes(), ec, "")
	if err != nil {
		return wire.SchemaPayload{}, err
	}
	if nodes == nil {
		nodes = make([]wire.SchemaNode, 0)
	}
	payload.State = CloneState(ec.State)
	payload.Nodes = nodes
	return payload, nil
}

func hydrateBlueprintState(nodes []Node, ec *EvalContext, relPrefix string, runFormatters bool) {
	for _, n := range nodes {
		if n == nil {
			continue
		}
		if l, ok := n.(*LayoutNode); ok {
			childRel := relPrefix
			if l.relationship != "" {
				childRel = prefixPathIfNeeded(relPrefix, l.relationship)
			}
			if len(l.children) > 0 {
				hydrateBlueprintState(l.children, ec, childRel, runFormatters)
			}
			continue
		}
		if f, ok := n.(*Field); ok {
			effPath := prefixPathIfNeeded(relPrefix, f.path)
			if effPath != "" {
				val := ec.Get(effPath)
				if val != nil {
					if runFormatters && f.formatStateFn != nil {
						ec.Set(effPath, f.formatStateFn(ec, val))
					}
				} else {
					if v, has := f.DefaultValue(ec); has {
						ec.Set(effPath, v)
					} else if runFormatters && f.kind == "repeater" {
						if defItems, ok := f.props["default_items"].(int); ok && defItems > 0 {
							items := make(map[string]any, defItems)
							for i := 0; i < defItems; i++ {
								items[uuid.NewString()] = map[string]any{}
							}
							ec.Set(effPath, items)
						}
					}
				}
			}

			if f.isItemContainer() {
				if effPath != "" && ec.Get(effPath) != nil {
					items := f.normalizeItemsAt(ec, effPath)
					keys := make([]string, 0, len(items))
					for k := range items {
						keys = append(keys, k)
					}
					sort.Strings(keys)
					for _, key := range keys {
						itemMap, ok := items[key].(map[string]any)
						if !ok || itemMap == nil {
							continue
						}
						if f.kind == "builder" {
							blockType, _ := itemMap["type"].(string)
							block, exists := f.blocksByType[blockType]
							if !exists {
								continue
							}
							itemState, _ := builderItemStateAndPrefix(effPath, key, itemMap)
							itemEC := f.itemContextAt(ec, itemState, effPath)
							hydrateBlueprintState(block.Children, itemEC, "", runFormatters)
						} else {
							itemEC := f.itemContextAt(ec, itemMap, effPath)
							hydrateBlueprintState(f.children, itemEC, "", runFormatters)
						}
					}
				}
				continue
			}

			if len(f.children) > 0 {
				hydrateBlueprintState(f.children, ec, relPrefix, runFormatters)
			}
			continue
		}

		if rn, ok := n.(ReactiveNode); ok {
			effPath := prefixPathIfNeeded(relPrefix, rn.Path())
			if df, hasDef := rn.(interface {
				DefaultValue(*EvalContext) (any, bool)
			}); hasDef && effPath != "" && ec.Get(effPath) == nil {
				if v, has := df.DefaultValue(ec); has {
					ec.Set(effPath, v)
				}
			}
		}
		if children := n.Children(); len(children) > 0 {
			hydrateBlueprintState(children, ec, relPrefix, runFormatters)
		}
	}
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

	// Prefer client-supplied prev_state when present so diffs reflect the true pre-trigger
	// client state rather than stale DB values; fall back to prevState when omitted.
	beforeState := prevState
	if len(req.PrevState) > 0 {
		beforeState = req.PrevState
	}

	// Snapshot prior node states (before trigger) so we can compute minimal node_patches & a11y announcements.
	beforeEC := &EvalContext{
		Ctx:                     ec.Ctx,
		Operation:               ec.Operation,
		PanelID:                 ec.PanelID,
		TenantID:                ec.TenantID,
		UserID:                  ec.UserID,
		RecordKey:               ec.RecordKey,
		Locale:                  ec.Locale,
		Record:                  ec.Record,
		UploadStager:            ec.UploadStager,
		Translate:               ec.Translate,
		LoadRelationshipOptions: ec.LoadRelationshipOptions,
		State:                   CloneState(beforeState),
		Dirty:                   make(map[string]struct{}),
		Mutations:               make(map[string]any),
	}
	if len(req.PrevState) == 0 {
		hydrateBlueprintState(bp.Nodes(), beforeEC, "", false)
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

	// Execute OnStateUpdated on triggered reactive node (top-level, relationship-prefixed, or nested item).
	if req.TriggerPath != "" {
		if rn, ok := bp.ReactiveByPath(req.TriggerPath); ok {
			oldVal := beforeEC.Get(req.TriggerPath)
			newVal := ec.Get(req.TriggerPath)
			if err := rn.OnStateUpdated(ec, oldVal, newVal); err != nil {
				return resp, fmt.Errorf("filago/schema: OnStateUpdated(%s): %w", req.TriggerPath, err)
			}
			// Validate triggered field when visible and enabled.
			if rn.IsVisible(ec) && !rn.IsDisabled(ec) {
				prevPath := ec.currentPath
				ec.currentPath = req.TriggerPath
				errs := rn.Validate(ec, ec.Get(req.TriggerPath))
				ec.currentPath = prevPath
				if len(errs) > 0 {
					resp.Errors[req.TriggerPath] = errs
				}
			}
		} else {
			if _, err := dispatchNestedTrigger(bp.Nodes(), ec, beforeEC, req.TriggerPath, req.TriggerPath, "", "", ec, &resp); err != nil {
				return resp, err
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

func dispatchNestedTrigger(
	nodes []Node,
	currEC *EvalContext,
	beforeCurrEC *EvalContext,
	fullTriggerPath string,
	remainingTrigger string,
	itemPrefix string,
	relPrefix string,
	rootEC *EvalContext,
	resp *wire.SchemaEvalResponse,
) (bool, error) {
	for _, n := range nodes {
		if n == nil {
			continue
		}
		if l, ok := n.(*LayoutNode); ok {
			childRel := relPrefix
			if l.relationship != "" {
				childRel = prefixPathIfNeeded(relPrefix, l.relationship)
			}
			if len(l.children) > 0 {
				handled, err := dispatchNestedTrigger(l.children, currEC, beforeCurrEC, fullTriggerPath, remainingTrigger, itemPrefix, childRel, rootEC, resp)
				if handled || err != nil {
					return handled, err
				}
			}
			continue
		}

		if f, ok := n.(*Field); ok && f.isItemContainer() {
			containerPath := prefixPathIfNeeded(relPrefix, f.path)
			if containerPath != "" && strings.HasPrefix(remainingTrigger, containerPath+".") {
				afterContainer := strings.TrimPrefix(remainingTrigger, containerPath+".")
				itemKey, rest, hasRest := strings.Cut(afterContainer, ".")
				if !hasRest {
					continue
				}
				itemMap := lookupOrEnsureItemMap(currEC, containerPath, itemKey)
				beforeItemMap := lookupItemMap(beforeCurrEC, containerPath, itemKey)

				if f.kind == "builder" {
					blockType, _ := itemMap["type"].(string)
					block, exists := f.blocksByType[blockType]
					if !exists {
						return false, nil
					}
					var itemState, beforeState map[string]any
					var nextRest, childItemPrefix string
					if strings.HasPrefix(rest, "data.") {
						nextRest = strings.TrimPrefix(rest, "data.")
						itemState = ensureSubMap(itemMap, "data")
						beforeState = getSubMap(beforeItemMap, "data")
						childItemPrefix = joinStatePath(itemPrefix, containerPath+"."+itemKey+".data")
					} else if dataMap, hasData := itemMap["data"].(map[string]any); hasData {
						nextRest = rest
						itemState = dataMap
						beforeState = getSubMap(beforeItemMap, "data")
						childItemPrefix = joinStatePath(itemPrefix, containerPath+"."+itemKey+".data")
					} else {
						nextRest = rest
						itemState = itemMap
						beforeState = beforeItemMap
						childItemPrefix = joinStatePath(itemPrefix, containerPath+"."+itemKey)
					}

					itemEC := f.itemContextAt(currEC, itemState, containerPath)
					populateItemDirty(itemEC, rootEC, childItemPrefix)
					beforeItemEC := f.itemContextAt(beforeCurrEC, beforeState, containerPath)

					handled, err := dispatchNestedTrigger(block.Children, itemEC, beforeItemEC, fullTriggerPath, nextRest, childItemPrefix, "", rootEC, resp)
					if handled && err == nil {
						propagateItemMutations(rootEC, itemEC, childItemPrefix)
					}
					return handled, err
				}

				// Repeater item dispatch.
				childItemPrefix := joinStatePath(itemPrefix, containerPath+"."+itemKey)
				itemEC := f.itemContextAt(currEC, itemMap, containerPath)
				populateItemDirty(itemEC, rootEC, childItemPrefix)
				beforeItemEC := f.itemContextAt(beforeCurrEC, beforeItemMap, containerPath)

				handled, err := dispatchNestedTrigger(f.children, itemEC, beforeItemEC, fullTriggerPath, rest, childItemPrefix, "", rootEC, resp)
				if handled && err == nil {
					propagateItemMutations(rootEC, itemEC, childItemPrefix)
				}
				return handled, err
			}
			continue
		}

		if rn, ok := n.(ReactiveNode); ok {
			localPath := prefixPathIfNeeded(relPrefix, rn.Path())
			if localPath != "" && localPath == remainingTrigger {
				oldVal := beforeCurrEC.Get(localPath)
				newVal := currEC.Get(localPath)
				if err := rn.OnStateUpdated(currEC, oldVal, newVal); err != nil {
					return true, fmt.Errorf("filago/schema: OnStateUpdated(%s): %w", fullTriggerPath, err)
				}
				if rn.IsVisible(currEC) && !rn.IsDisabled(currEC) {
					prevPath := currEC.currentPath
					currEC.currentPath = localPath
					errs := rn.Validate(currEC, currEC.Get(localPath))
					currEC.currentPath = prevPath
					if len(errs) > 0 {
						resp.Errors[fullTriggerPath] = errs
					}
				}
				return true, nil
			}
		}

		if children := n.Children(); len(children) > 0 {
			handled, err := dispatchNestedTrigger(children, currEC, beforeCurrEC, fullTriggerPath, remainingTrigger, itemPrefix, relPrefix, rootEC, resp)
			if handled || err != nil {
				return handled, err
			}
		}
	}
	return false, nil
}

func populateItemDirty(itemEC, rootEC *EvalContext, itemPrefix string) {
	if itemEC == nil || rootEC == nil || itemPrefix == "" {
		return
	}
	dotPrefix := itemPrefix + "."
	for dirty := range rootEC.Dirty {
		if strings.HasPrefix(dirty, dotPrefix) {
			itemEC.Dirty[strings.TrimPrefix(dirty, dotPrefix)] = struct{}{}
		}
	}
}

func propagateItemMutations(rootEC, itemEC *EvalContext, itemPrefix string) {
	if rootEC == nil || itemEC == nil || len(itemEC.Mutations) == 0 {
		return
	}
	if rootEC.Mutations == nil {
		rootEC.Mutations = make(map[string]any)
	}
	for k, v := range itemEC.Mutations {
		fullKey := joinStatePath(itemPrefix, k)
		rootEC.Mutations[fullKey] = v
	}
}

func lookupOrEnsureItemMap(ec *EvalContext, containerPath, key string) map[string]any {
	if ec == nil {
		return map[string]any{}
	}
	container, ok := ec.Get(containerPath).(map[string]any)
	if !ok || container == nil {
		container = make(map[string]any)
		// Write directly into state without recording a spurious mutation on the container.
		setStateWithoutMutation(ec.State, containerPath, container)
	}
	item, ok := container[key].(map[string]any)
	if !ok || item == nil {
		item = make(map[string]any)
		container[key] = item
	}
	return item
}

func lookupItemMap(ec *EvalContext, containerPath, key string) map[string]any {
	if ec == nil {
		return map[string]any{}
	}
	container, ok := ec.Get(containerPath).(map[string]any)
	if !ok || container == nil {
		return map[string]any{}
	}
	item, ok := container[key].(map[string]any)
	if !ok || item == nil {
		return map[string]any{}
	}
	return item
}

func ensureSubMap(parent map[string]any, key string) map[string]any {
	if sub, ok := parent[key].(map[string]any); ok && sub != nil {
		return sub
	}
	sub := make(map[string]any)
	parent[key] = sub
	return sub
}

func getSubMap(parent map[string]any, key string) map[string]any {
	if sub, ok := parent[key].(map[string]any); ok && sub != nil {
		return sub
	}
	return map[string]any{}
}

func setStateWithoutMutation(state map[string]any, path string, value any) {
	if state == nil || path == "" {
		return
	}
	parts := strings.Split(path, ".")
	if len(parts) == 1 {
		state[path] = value
		return
	}
	curr := state
	for i := 0; i < len(parts)-1; i++ {
		next, ok := curr[parts[i]].(map[string]any)
		if !ok {
			next = make(map[string]any)
			curr[parts[i]] = next
		}
		curr = next
	}
	curr[parts[len(parts)-1]] = value
}

// ValidateAndCollectDehydratable enforces Security Invariant #1 on final POST/PUT
// and /_action/submit: re-evaluates visibility, disabled state, dehydration eligibility,
// HTML sanitization, validation rules, and DehydrateStateUsing transforms server-side.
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
	walkDehydratablePrefixed(nodes, ec, parentVisible, "", "", allowed, errs)
}

func walkDehydratablePrefixed(nodes []Node, ec *EvalContext, parentVisible bool, itemPrefix string, relPrefix string, allowed map[string]struct{}, errs map[string][]string) {
	for _, n := range nodes {
		if n == nil {
			continue
		}
		if f, ok := n.(*Field); ok && f.isItemContainer() {
			walkRepeaterItems(f, ec, parentVisible, itemPrefix, relPrefix, allowed, errs)
			continue
		}

		nodeVisible := parentVisible
		childRel := relPrefix
		if rn, ok := n.(ReactiveNode); ok {
			nodeVisible = parentVisible && rn.IsVisible(ec)
			if nodeVisible {
				localPath := prefixPathIfNeeded(relPrefix, rn.Path())
				fullPath := joinStatePath(itemPrefix, localPath)
				val := ec.Get(localPath)

				// Sanitize RichEditor / custom sanitizer fields in-place before validation & dehydration.
				if sn, ok := rn.(SanitizerNode); ok && localPath != "" {
					sanitized := sn.SanitizeValue(val)
					if !reflect.DeepEqual(sanitized, val) {
						ec.Set(localPath, sanitized)
						val = sanitized
					}
				}

				if !rn.IsDisabled(ec) {
					var fieldErrs []string
					if localPath != "" {
						prevPath := ec.currentPath
						ec.currentPath = localPath
						fieldErrs = rn.Validate(ec, val)
						ec.currentPath = prevPath
					} else {
						fieldErrs = rn.Validate(ec, val)
					}
					if len(fieldErrs) > 0 && fullPath != "" {
						errs[fullPath] = append(errs[fullPath], fieldErrs...)
					}
					if rn.IsDehydrated(ec) && fullPath != "" {
						allowed[fullPath] = struct{}{}
						if len(fieldErrs) == 0 {
							if f, isField := rn.(*Field); isField && f.dehydrateStateFn != nil && localPath != "" {
								ec.Set(localPath, f.dehydrateStateFn(ec, val))
							}
						}
					}
				}
			}
		} else {
			// Check container visibility without mutating AST.
			if vis, ok := n.(interface{ IsVisible(*EvalContext) bool }); ok {
				nodeVisible = parentVisible && vis.IsVisible(ec)
			}
			if l, ok := n.(*LayoutNode); ok && l.relationship != "" {
				childRel = prefixPathIfNeeded(relPrefix, l.relationship)
			}
		}

		if children := n.Children(); len(children) > 0 {
			walkDehydratablePrefixed(children, ec, nodeVisible, itemPrefix, childRel, allowed, errs)
		}
	}
}

func walkRepeaterItems(f *Field, ec *EvalContext, parentVisible bool, itemPrefix string, relPrefix string, allowed map[string]struct{}, errs map[string][]string) {
	if !parentVisible || !f.IsVisible(ec) {
		return
	}
	localPath := prefixPathIfNeeded(relPrefix, f.Path())
	fullPath := joinStatePath(itemPrefix, localPath)
	items := f.normalizeItemsAt(ec, localPath)

	if f.IsDisabled(ec) {
		return
	}
	fieldErrs := f.Validate(ec, items)
	if len(fieldErrs) > 0 && fullPath != "" {
		errs[fullPath] = append(errs[fullPath], fieldErrs...)
	}
	dehydrated := f.IsDehydrated(ec)
	if dehydrated && fullPath != "" {
		allowed[fullPath] = struct{}{}
	}

	keys := make([]string, 0, len(items))
	for key := range items {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	for _, key := range keys {
		item, ok := items[key].(map[string]any)
		if !ok {
			continue
		}
		if f.kind == "builder" {
			blockType, _ := item["type"].(string)
			block, exists := f.blocksByType[blockType]
			if !exists {
				continue
			}
			if dehydrated && fullPath != "" {
				allowed[fullPath+"."+key+".type"] = struct{}{}
			}
			itemState, childPrefix := builderItemStateAndPrefix(fullPath, key, item)
			itemEC := f.itemContextAt(ec, itemState, localPath)
			walkDehydratablePrefixed(block.Children, itemEC, true, childPrefix, "", allowed, errs)
			continue
		}

		itemEC := f.itemContextAt(ec, item, localPath)
		childPrefix := fullPath + "." + key
		walkDehydratablePrefixed(f.children, itemEC, true, childPrefix, "", allowed, errs)
	}

	if dehydrated && f.dehydrateStateFn != nil && len(fieldErrs) == 0 && localPath != "" {
		ec.Set(localPath, f.dehydrateStateFn(ec, ec.Get(localPath)))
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
	return evaluateNodesWithPrefix(nodes, ec, "")
}

func evaluateNodesWithPrefix(nodes []Node, ec *EvalContext, relPrefix string) ([]wire.SchemaNode, error) {
	out := make([]wire.SchemaNode, 0, len(nodes))
	for _, n := range nodes {
		if n == nil {
			continue
		}
		var dto wire.SchemaNode
		var err error
		if pe, ok := n.(prefixEvaluator); ok {
			dto, err = pe.evaluateWithPrefix(ec, relPrefix)
		} else {
			dto, err = n.Evaluate(ec)
			if err == nil && relPrefix != "" && dto.Path != "" {
				dto.Path = prefixPathIfNeeded(relPrefix, dto.Path)
			}
		}
		if err != nil {
			return nil, err
		}
		out = append(out, dto)
	}
	return out, nil
}

func evaluateFlat(nodes []Node, ec *EvalContext) (map[string]wire.SchemaNode, error) {
	flat := make(map[string]wire.SchemaNode)
	evaluated, err := evaluateNodesWithPrefix(nodes, ec, "")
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

	// Check dynamic options deltas (including clearing all options).
	beforeOpts, _ := before.Props["options"].([]wire.SelectOption)
	afterOpts, _ := after.Props["options"].([]wire.SelectOption)
	if !reflect.DeepEqual(beforeOpts, afterOpts) {
		if len(afterOpts) > 0 {
			patch.Options = afterOpts
			changed = true
		} else if len(beforeOpts) > 0 {
			patch.ClearOptions = true
			changed = true
		}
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

	// Emit Children replacement when dynamic item containers add/remove/reorder items.
	if after.Kind == "repeater" || after.Kind == "builder" || after.Kind == "repeatable_entry" {
		if !childStructureEqual(before.Children, after.Children) {
			patch.Children = after.Children
			changed = true
		}
	}

	return patch, changed, a11y
}

func childStructureEqual(a, b []wire.SchemaNode) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID || a[i].Kind != b[i].Kind {
			return false
		}
		if a[i].Props["block_type"] != b[i].Props["block_type"] {
			return false
		}
	}
	return true
}
