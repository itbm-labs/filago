// Package dotpath reads and writes the values in nested maps with paths such as
// "address.city".
package dotpath

import "strings"

// Lookup returns the value at path. The map can hold the path as one key, or as nested maps.
func Lookup(root map[string]any, path string) (any, bool) {
	if v, ok := root[path]; ok {
		return v, true
	}
	var value any = root
	for segment := range strings.SplitSeq(path, ".") {
		m, ok := value.(map[string]any)
		if !ok {
			return nil, false
		}
		if value, ok = m[segment]; !ok {
			return nil, false
		}
	}
	return value, true
}

// Set writes value at path as nested maps. It replaces a value on the way that is not a map.
func Set(root map[string]any, path string, value any) {
	for {
		segment, rest, more := strings.Cut(path, ".")
		if !more {
			root[segment] = value
			return
		}
		next, ok := root[segment].(map[string]any)
		if !ok {
			next = make(map[string]any)
			root[segment] = next
		}
		root, path = next, rest
	}
}
