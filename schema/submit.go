package schema

import (
	"maps"
	"reflect"
	"slices"
)

// ValidateAndCollectDehydratable checks a submitted form. It returns the paths that the user
// may save, and the validation errors by path. A hidden or disabled field, or a field that is
// not dehydrated, has no allowed path, whatever the client sends.
//
// It also sanitizes HTML, and runs the DehydrateStateUsing functions on the state of ec.
func ValidateAndCollectDehydratable(bp *Blueprint, ec *EvalContext) (map[string]struct{}, map[string][]string) {
	sub := newSubmission()
	if bp != nil {
		sub.collect(bp.nodes, ec, "", "")
	}
	return sub.allowed, sub.errs
}

type submission struct {
	allowed map[string]struct{}
	errs    map[string][]string
}

func newSubmission() *submission {
	return &submission{allowed: make(map[string]struct{}), errs: make(map[string][]string)}
}

// validateAt validates value as the value at path of ec, for the rules that use the path.
func validateAt(node ReactiveNode, ec *EvalContext, path string, value any) []string {
	previous := ec.currentPath
	ec.currentPath = path
	defer func() { ec.currentPath = previous }()
	return node.Validate(ec, value)
}

// collect checks the visible nodes. The itemPrefix is the full path of the item that holds
// the state of ec, or an empty string for the form itself.
func (sub *submission) collect(nodes []Node, ec *EvalContext, itemPrefix, relPrefix string) {
	for _, n := range nodes {
		if n == nil || !isVisible(n, ec) {
			continue
		}
		localPath := prefixPathIfNeeded(relPrefix, n.Path())
		if f, ok := n.(*Field); ok && f.isItemContainer() {
			sub.collectItems(f, ec, localPath, joinStatePath(itemPrefix, localPath))
			continue
		}
		if rn, ok := n.(ReactiveNode); ok && localPath != "" {
			sub.collectField(rn, ec, localPath, joinStatePath(itemPrefix, localPath))
		}
		sub.collect(n.Children(), ec, itemPrefix, childPrefix(n, relPrefix))
	}
}

func (sub *submission) collectField(rn ReactiveNode, ec *EvalContext, localPath, fullPath string) {
	value, sent := ec.Lookup(localPath)
	if sanitizer, ok := rn.(SanitizerNode); ok && sent {
		if clean := sanitizer.SanitizeValue(value); !reflect.DeepEqual(clean, value) {
			ec.Set(localPath, clean)
			value = clean
		}
	}
	if rn.IsDisabled(ec) {
		return
	}
	errs := validateAt(rn, ec, localPath, value)
	if len(errs) > 0 {
		sub.errs[fullPath] = append(sub.errs[fullPath], errs...)
	}
	if !rn.IsDehydrated(ec) {
		return
	}
	sub.allowed[fullPath] = struct{}{}
	if f, ok := rn.(*Field); ok && f.dehydrateStateFn != nil && len(errs) == 0 {
		ec.Set(localPath, f.dehydrateStateFn(ec, value))
	}
}

// collectItems checks a repeater or a builder. The value to save has the items that the user
// sent, with the saved values of the fields that the user cannot change.
func (sub *submission) collectItems(f *Field, ec *EvalContext, localPath, fullPath string) {
	if f.IsDisabled(ec) || fullPath == "" {
		return
	}
	_, sent := ec.Lookup(localPath)
	items := f.normalizeItemsAt(ec, localPath)
	errs := validateAt(f, ec, localPath, items)
	if len(errs) > 0 {
		sub.errs[fullPath] = append(sub.errs[fullPath], errs...)
	}
	if !sent {
		// The client did not send the items, so the saved items stay.
		return
	}

	stored := f.storedItems(ec, localPath)
	saved := make(map[string]any, len(items))
	itemPaths := make(map[string]struct{})
	for _, key := range slices.Sorted(maps.Keys(items)) {
		item, ok := items[key].(map[string]any)
		if !ok {
			continue
		}
		storedItem := takeStoredItem(stored, item)
		view := f.itemAt(ec, localPath, key, item)
		if f.kind == "builder" {
			if storedItem["type"] != item["type"] {
				storedItem = nil
			}
			if view.block == nil {
				// A block type that the form no longer knows keeps its saved data.
				if storedItem != nil {
					saved[key] = storedItem
				}
				continue
			}
		}

		storedView := f.itemAt(ec, localPath, key, storedItem)
		if storedItem != nil && storedView.nested != view.nested {
			// The items have different forms, so the paths of one do not fit the other.
			storedItem = nil
			storedView = f.itemAt(ec, localPath, key, nil)
		}
		view.ec.StoredState = storedView.ec.State
		itemPrefix := joinStatePath(fullPath, view.path[len(localPath)+1:])
		child := &submission{allowed: make(map[string]struct{}), errs: sub.errs}
		child.collect(view.nodes, view.ec, itemPrefix, "")
		merged := mergeAllowedItemState(storedView.ec.State, view.ec.State, child.allowed, itemPrefix)

		if f.kind == "builder" {
			if view.nested {
				outer := storedItem
				if outer == nil {
					outer = make(map[string]any, 2)
				}
				outer["data"] = merged
				merged = outer
			}
			merged["type"] = view.block.Type
			itemPaths[fullPath+"."+key+".type"] = struct{}{}
		}
		saved[key] = merged
		maps.Copy(itemPaths, child.allowed)
	}

	if !f.IsDehydrated(ec) {
		return
	}
	sub.allowed[fullPath] = struct{}{}
	maps.Copy(sub.allowed, itemPaths)
	ec.Set(localPath, saved)
	if f.dehydrateStateFn != nil && len(errs) == 0 {
		ec.Set(localPath, f.dehydrateStateFn(ec, saved))
	}
}

// ValidateWizardStepByID validates the fields of one step of a wizard. The first step has
// stepIndex 0.
func ValidateWizardStepByID(bp *Blueprint, wizardID string, stepIndex int, ec *EvalContext) map[string][]string {
	sub := newSubmission()
	if bp == nil {
		return sub.errs
	}
	wizard, relPrefix := findWizard(bp.nodes, wizardID, "")
	if wizard != nil && stepIndex >= 0 && stepIndex < len(wizard.children) {
		sub.collect(wizard.children[stepIndex:stepIndex+1], ec, "", childPrefix(wizard, relPrefix))
	}
	return sub.errs
}

func findWizard(nodes []Node, wizardID, relPrefix string) (*LayoutNode, string) {
	for _, n := range nodes {
		if n == nil {
			continue
		}
		if l, ok := n.(*LayoutNode); ok && l.kind == "wizard" && l.id == wizardID {
			return l, relPrefix
		}
		if found, prefix := findWizard(n.Children(), wizardID, childPrefix(n, relPrefix)); found != nil {
			return found, prefix
		}
	}
	return nil, ""
}
