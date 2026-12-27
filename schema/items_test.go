package schema_test

import (
	"maps"
	"reflect"
	"slices"
	"testing"

	"github.com/itbm-labs/filago/schema"
)

// submitItems renders the form for stored, applies change to the item list in the form
// state, and returns the items that a submit saves.
func submitItems(t *testing.T, bp *schema.Blueprint, stored map[string]any, change func(items map[string]any, keys []string)) []map[string]any {
	t.Helper()
	ec := schema.NewEvalContext(t.Context())
	ec.State = schema.CloneState(stored)
	payload, err := schema.Evaluate(bp, ec, "tok", 1)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	items := payload.State["items"].(map[string]any)
	change(items, slices.Sorted(maps.Keys(items)))

	submit := schema.NewEvalContext(t.Context())
	submit.State = payload.State
	submit.StoredState = stored
	if _, errs := schema.ValidateAndCollectDehydratable(bp, submit); len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	saved := submit.State["items"].(map[string]any)
	out := make([]map[string]any, 0, len(saved))
	for _, key := range slices.Sorted(maps.Keys(saved)) {
		out = append(out, saved[key].(map[string]any))
	}
	return out
}

func TestRepeaterSavesOnlyAllowedChildFields(t *testing.T) {
	t.Parallel()

	bp := schema.NewBlueprint(schema.Repeater("items",
		schema.TextInput("name"),
		schema.TextInput("price").Disabled(),
		schema.TextInput("cost").Hidden(),
	))
	stored := map[string]any{"items": []any{
		map[string]any{"id": "1", "name": "A", "price": "10", "cost": "5"},
		map[string]any{"id": "2", "name": "B", "price": "20", "cost": "6"},
	}}

	got := submitItems(t, bp, stored, func(items map[string]any, keys []string) {
		first, second := items[keys[0]].(map[string]any), items[keys[1]].(map[string]any)
		first["name"] = "A2"
		first["price"] = "0"
		first["cost"] = "0"
		first["admin"] = true
		// The user moves the second item to the top and adds an item.
		items[keys[0]], items[keys[1]] = second, first
		items["zz"] = map[string]any{"name": "C", "price": "1", "id": "9"}
	})

	want := []map[string]any{
		{"id": "2", "name": "B", "price": "20", "cost": "6"},
		{"id": "1", "name": "A2", "price": "10", "cost": "5"},
		{"name": "C"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %v\nwant %v", got, want)
	}
}

func TestNestedAndBuilderItemsKeepStoredFields(t *testing.T) {
	t.Parallel()

	bp := schema.NewBlueprint(schema.BuilderField("items",
		schema.BuilderBlock{Type: "list", Children: []schema.Node{
			schema.TextInput("title"),
			schema.Repeater("rows", schema.TextInput("text"), schema.TextInput("score").Disabled()),
		}},
	))
	stored := map[string]any{"items": []any{
		map[string]any{"type": "legacy", "data": map[string]any{"x": "1"}},
		map[string]any{"type": "list", "data": map[string]any{
			"title": "T", "slug": "t",
			"rows": []any{map[string]any{"text": "r", "score": "3"}},
		}},
	}}

	got := submitItems(t, bp, stored, func(items map[string]any, keys []string) {
		list := items[keys[1]].(map[string]any)["data"].(map[string]any)
		list["title"] = "T2"
		list["slug"] = "tampered"
		for _, row := range list["rows"].(map[string]any) {
			row.(map[string]any)["score"] = "99"
		}
		items["zz"] = map[string]any{"type": "unknown", "data": map[string]any{"x": "2"}}
	})

	if len(got) != 2 {
		t.Fatalf("expected the unknown new block to be dropped, got %v", got)
	}
	if !reflect.DeepEqual(got[0], stored["items"].([]any)[0]) {
		t.Fatalf("expected the legacy block to stay, got %v", got[0])
	}
	list := got[1]["data"].(map[string]any)
	if list["title"] != "T2" || list["slug"] != "t" {
		t.Fatalf("unexpected block data: %v", list)
	}
	for _, row := range list["rows"].(map[string]any) {
		if want := map[string]any{"text": "r", "score": "3"}; !reflect.DeepEqual(row, want) {
			t.Fatalf("unexpected nested row %v, want %v", row, want)
		}
	}
}
