package schema

import (
	"strings"

	"github.com/itbm-labs/filago/internal/dotpath"
)

// prefixPathIfNeeded puts the path of a relationship container before path.
func prefixPathIfNeeded(prefix, path string) string {
	if prefix == "" || path == "" {
		return path
	}
	if path == prefix || strings.HasPrefix(path, prefix+".") {
		return path
	}
	return prefix + "." + path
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

// setStatePath writes a dot-notation path as nested maps. It also replaces the value when
// state holds the path as one key.
func setStatePath(state map[string]any, path string, value any) {
	if _, flat := state[path]; flat {
		state[path] = value
		root, _, _ := strings.Cut(path, ".")
		if _, nested := state[root].(map[string]any); !nested {
			return
		}
	}
	dotpath.Set(state, path, value)
}

// CloneState returns a deep copy of the maps and lists in src. The result is never nil.
func CloneState(src map[string]any) map[string]any {
	dst := make(map[string]any, len(src))
	for k, v := range src {
		dst[k] = cloneAny(v)
	}
	return dst
}

func cloneAny(v any) any {
	switch val := v.(type) {
	case map[string]any:
		return CloneState(val)
	case []any:
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = cloneAny(item)
		}
		return out
	default:
		return val
	}
}

// formState returns the values of state that the form shows or changes. The other values of
// the record stay on the server.
func (bp *Blueprint) formState(state map[string]any) map[string]any {
	out := make(map[string]any, len(bp.fieldPaths))
	for path := range bp.fieldPaths {
		if value, ok := dotpath.Lookup(state, path); ok {
			setStatePath(out, path, cloneAny(value))
		}
	}
	return out
}

// ReceiveState sets ec.State to the state that a client sent for bp. The client gets only the
// values of the form, so the other values come from ec.StoredState, and a value that the
// client sends for one of them has no effect.
func (ec *EvalContext) ReceiveState(bp *Blueprint, submitted map[string]any) {
	ec.State = CloneState(submitted)
	if bp != nil {
		bp.restoreStored(ec.State, ec.State, ec.StoredState, "")
	}
}

// restoreStored copies the values of stored that are not in the form to state, which is the
// part of root at prefix.
func (bp *Blueprint) restoreStored(root, state, stored map[string]any, prefix string) {
	for key, value := range stored {
		path := joinStatePath(prefix, key)
		if _, isField := bp.fieldPaths[path]; isField {
			continue
		}
		if _, sent := state[key]; sent && bp.isEntry(path) {
			// A field hook changed the value that the entry shows.
			continue
		}
		if nested, ok := value.(map[string]any); ok && bp.hasPathBelow(path) {
			child, ok := state[key].(map[string]any)
			if !ok {
				child = make(map[string]any, len(nested))
				state[key] = child
			}
			bp.restoreStored(root, child, nested, path)
			continue
		}
		if prefix != "" {
			delete(root, path)
		}
		state[key] = cloneAny(value)
	}
}

func (bp *Blueprint) isEntry(path string) bool {
	_, ok := bp.entryPaths[path]
	return ok
}

func (bp *Blueprint) hasPathBelow(path string) bool {
	_, ok := bp.parentPaths[path]
	return ok
}

// indexPath records that a node shows or changes the value at path.
func (bp *Blueprint) indexPath(path string, isEntry bool) {
	if isEntry {
		bp.entryPaths[path] = struct{}{}
	} else {
		bp.fieldPaths[path] = struct{}{}
	}
	for i := strings.LastIndexByte(path, '.'); i > 0; i = strings.LastIndexByte(path[:i], '.') {
		bp.parentPaths[path[:i]] = struct{}{}
	}
}
