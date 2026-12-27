package schema_test

import (
	"testing"
	"time"

	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/wire"
)

func evaluateOne(t *testing.T, state map[string]any, node schema.Node) wire.SchemaNode {
	t.Helper()
	ec := schema.NewEvalContext(t.Context())
	ec.State = state
	payload, err := schema.Evaluate(schema.NewBlueprint(node), ec, "token", 1)
	if err != nil {
		t.Fatal(err)
	}
	return payload.Nodes[0]
}

func TestTheFieldsOfALockedRepeaterAreDisabled(t *testing.T) {
	for name, lock := range map[string]func(*schema.Field) *schema.Field{
		"disabled":  func(f *schema.Field) *schema.Field { return f.Disabled() },
		"read-only": func(f *schema.Field) *schema.Field { return f.ReadOnly() },
	} {
		state := map[string]any{"items": map[string]any{"a": map[string]any{"name": "Pen"}}}
		node := evaluateOne(t, state, lock(schema.Repeater("items", schema.TextInput("name"))))
		if field := node.Children[0].Children[0]; !field.Disabled {
			t.Errorf("%s: the field in the item can change", name)
		}
	}
}

func TestDateLimitsReachTheClientAsDates(t *testing.T) {
	state := map[string]any{"starts_at": "2026-03-05"}
	node := evaluateOne(t, state, schema.DatePicker("ends_at").MinDate("starts_at").MaxDate("today"))
	if got := node.Props["min_date"]; got != "2026-03-05T00:00:00" {
		t.Errorf("min_date = %v", got)
	}
	if got, want := node.Props["max_date"], time.Now().UTC().Format("2006-01-02")+"T00:00:00"; got != want {
		t.Errorf("max_date = %v, want %v", got, want)
	}

	node = evaluateOne(t, map[string]any{}, schema.DatePicker("ends_at").MinDate("starts_at"))
	if limit, ok := node.Props["min_date"]; ok {
		t.Errorf("min_date = %v, want none while the other field is empty", limit)
	}
}
