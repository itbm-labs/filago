// Package optional reads the variadic arguments used by the fluent builders.
package optional

// Bool returns the first value in enabled, or true when enabled is empty. It backs
// builder methods such as Required(), which take an optional bool.
func Bool(enabled []bool) bool {
	return len(enabled) == 0 || enabled[0]
}
