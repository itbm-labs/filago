package dotpath

import (
	"reflect"
	"testing"
)

func TestSetAndLookup(t *testing.T) {
	root := map[string]any{"a": 1, "flat.key": 2}
	Set(root, "a.b.c", 3)
	Set(root, "a.b.d", nil)
	want := map[string]any{"a": map[string]any{"b": map[string]any{"c": 3, "d": nil}}, "flat.key": 2}
	if !reflect.DeepEqual(root, want) {
		t.Errorf("root = %v, want %v", root, want)
	}
	for path, want := range map[string]struct {
		value any
		ok    bool
	}{
		"a.b.c": {3, true}, "a.b.d": {nil, true}, "flat.key": {2, true}, "a.x": {nil, false}, "a.b.c.d": {nil, false}, "": {nil, false},
	} {
		if value, ok := Lookup(root, path); value != want.value || ok != want.ok {
			t.Errorf("Lookup(%q) = %v, %v", path, value, ok)
		}
	}
}
