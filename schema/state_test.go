package schema_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/wire"
)

func evaluate(t *testing.T, bp *schema.Blueprint, state map[string]any) wire.SchemaPayload {
	t.Helper()
	ec := schema.NewEvalContext(context.Background())
	ec.State = state
	payload, err := schema.Evaluate(bp, ec, "tok", 1)
	if err != nil {
		t.Fatal(err)
	}
	return payload
}

// submit sends state for a record with the saved values stored, and returns the values to save.
func submit(t *testing.T, bp *schema.Blueprint, stored, state map[string]any) (*schema.EvalContext, map[string]any) {
	t.Helper()
	ec := schema.NewEvalContext(context.Background())
	ec.StoredState = stored
	ec.ReceiveState(bp, state)
	allowed, errs := schema.ValidateAndCollectDehydratable(bp, ec)
	if len(errs) > 0 {
		t.Fatalf("errors = %v", errs)
	}
	return ec, ec.Collect(allowed)
}

func TestValuesOutsideTheFormStayOnTheServer(t *testing.T) {
	bp := schema.NewBlueprint(
		schema.TextInput("name"),
		schema.TextInput("address.city"),
		schema.TextEntry("hidden_entry").Hidden(),
		schema.Section("Private", schema.TextEntry("in_hidden_section")).Hidden(),
		schema.TextEntry("card_number").FormatStateUsing(func(_ *schema.EvalContext, val any) string {
			return "**** " + val.(string)[12:]
		}),
	)
	payload := evaluate(t, bp, map[string]any{
		"name":              "Ada",
		"address":           map[string]any{"city": "London", "door_code": "secret-door"},
		"password_hash":     "secret-hash",
		"hidden_entry":      "secret-hidden",
		"in_hidden_section": "secret-section",
		"card_number":       "4242secret424242",
	})
	encoded, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "secret") {
		t.Errorf("the payload has a value that the form does not show: %s", encoded)
	}
	want := map[string]any{"name": "Ada", "address": map[string]any{"city": "London"}}
	if !reflect.DeepEqual(payload.State, want) {
		t.Errorf("state = %v, want %v", payload.State, want)
	}
}

func TestTheClientCannotReplaceValuesOutsideTheForm(t *testing.T) {
	bp := schema.NewBlueprint(
		schema.TextInput("discount").DisabledFn(func(ec *schema.EvalContext) bool { return ec.Get("role") != "admin" }),
		schema.TextInput("address.city").VisibleFn(func(ec *schema.EvalContext) bool { return ec.Get("address.locked") != true }),
	)
	stored := map[string]any{
		"discount": 5, "role": "member", "address": map[string]any{"city": "London", "locked": true},
	}
	for _, sent := range []map[string]any{
		{"discount": 90, "role": "admin", "address": map[string]any{"city": "Paris", "locked": false}},
		{"discount": 90, "role": "admin", "address.city": "Paris", "address.locked": false},
	} {
		if _, saved := submit(t, bp, stored, sent); len(saved) != 0 {
			t.Errorf("saved = %v for %v", saved, sent)
		}
	}
}

func TestADefaultDoesNotReplaceASavedNil(t *testing.T) {
	bp := schema.NewBlueprint(schema.TextInput("status").Default("draft"))
	if got := evaluate(t, bp, map[string]any{"status": nil}).State["status"]; got != nil {
		t.Errorf("status of a saved record = %v, want nil", got)
	}
	if got := evaluate(t, bp, map[string]any{}).State["status"]; got != "draft" {
		t.Errorf("status of a new record = %v, want the default", got)
	}
}

func TestDefaultItemsOfARepeater(t *testing.T) {
	bp := schema.NewBlueprint(schema.Repeater("lines", schema.TextInput("qty").Default(1)).DefaultItems(2))
	lines, _ := evaluate(t, bp, map[string]any{}).State["lines"].(map[string]any)
	if len(lines) != 2 {
		t.Fatalf("lines = %v, want 2 items", lines)
	}
	for key, line := range lines {
		if line.(map[string]any)["qty"] != 1 {
			t.Errorf("line %s = %v, want its default quantity", key, line)
		}
	}
}

func TestItemsThatTheClientDidNotSendStay(t *testing.T) {
	bp := schema.NewBlueprint(schema.TextInput("name"), schema.Repeater("lines", schema.TextInput("qty")))
	stored := map[string]any{"name": "A", "lines": []any{map[string]any{"qty": 3}}}
	if _, saved := submit(t, bp, stored, map[string]any{"name": "B"}); !reflect.DeepEqual(saved, map[string]any{"name": "B"}) {
		t.Errorf("saved = %v, want only the name", saved)
	}
}

func TestABuilderItemThatChangesItsForm(t *testing.T) {
	bp := schema.NewBlueprint(schema.BuilderField("blocks", schema.BuilderBlock{
		Type: "text", Children: []schema.Node{schema.TextInput("body"), schema.TextInput("author").Disabled()},
	}))
	flat := map[string]any{"type": "text", "body": "Old", "author": "Ada"}
	nested := map[string]any{"type": "text", "data": map[string]any{"body": "Old", "author": "Ada"}}
	for _, stored := range []map[string]any{flat, nested} {
		saved := map[string]any{"blocks": []any{stored}}
		items := evaluate(t, bp, schema.CloneState(saved)).State["blocks"].(map[string]any)
		for key, item := range items {
			link := item.(map[string]any)["_filago_item"]
			for _, sent := range []map[string]any{
				{"type": "text", "body": "New", "_filago_item": link},
				{"type": "text", "data": map[string]any{"body": "New"}, "_filago_item": link},
			} {
				_, values := submit(t, bp, saved, map[string]any{"blocks": map[string]any{key: sent}})
				encoded, err := json.Marshal(values)
				if err != nil {
					t.Fatalf("stored %v, sent %v: %v", stored, sent, err)
				}
				if !strings.Contains(string(encoded), `"body":"New"`) {
					t.Errorf("stored %v, sent %v: saved %s", stored, sent, encoded)
				}
			}
		}
	}
}

func TestOptionsAfterTheLimit(t *testing.T) {
	options := make([]wire.SelectOption, 30)
	for i := range options {
		options[i] = wire.SelectOption{Value: fmt.Sprintf("v%02d", i), Label: fmt.Sprintf("Option %02d", i)}
	}
	field := schema.Select("choice").Options(options...).OptionsLimit(5)
	bp := schema.NewBlueprint(field)

	node := evaluate(t, bp, map[string]any{"choice": "v20"}).Nodes[0]
	shown, _ := node.Props["options"].([]wire.SelectOption)
	if len(shown) != 6 || shown[5].Value != "v20" {
		t.Errorf("options = %v, want the first 5 and the selected option", shown)
	}
	if node.Props["async_options"] != true {
		t.Error("the client must search the options on the server")
	}

	found, err := schema.SearchOptions(bp, schema.NewEvalContext(context.Background()), "choice", "option 27")
	if err != nil || len(found) != 1 || found[0].Value != "v27" {
		t.Errorf("search = %v, %v, want the option after the limit", found, err)
	}
}

func TestACreatedOptionOfARelationshipIsChecked(t *testing.T) {
	create := schema.InlineActionRef{Name: "createOption"}
	listed := schema.Select("tag").Options(wire.SelectOption{Value: "a", Label: "A"}).SuffixAction(create)
	related := schema.Select("owner_id").Relationship("owner", "name").SuffixAction(create)
	ec := schema.NewEvalContext(context.Background())
	ec.LoadRelationshipOptions = func(*schema.EvalContext, schema.RelationshipOptionsQuery) ([]wire.SelectOption, error) {
		return nil, nil
	}
	if errs := listed.Validate(ec, "new"); len(errs) > 0 {
		t.Errorf("a new value of a fixed list has errors: %v", errs)
	}
	if errs := related.Validate(ec, "other-tenant"); len(errs) == 0 {
		t.Error("a key that the relationship does not offer has no error")
	}
}

func TestTextsOfNodesAreTranslated(t *testing.T) {
	ec := schema.NewEvalContext(context.Background())
	ec.Translate = func(_, fallback string, _ map[string]any) string { return "fr:" + fallback }
	bp := schema.NewBlueprint(
		schema.TextInput("name").Hint("Hint").Prefix("Prefix").SuffixAction(schema.InlineActionRef{Name: "go", Label: "Go"}),
		schema.BuilderField("blocks", schema.BuilderBlock{Type: "text", Label: "Block"}).AddActionLabel("Add"),
		schema.TextEntry("bio").Placeholder("None").HelperText("Help"),
		schema.UnorderedListPrime("list", "First"),
	)
	payload, err := schema.Evaluate(bp, ec, "tok", 1)
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(payload)
	for _, text := range []string{"Hint", "Prefix", "Go", "Block", "Add", "None", "Help", "First"} {
		if !strings.Contains(string(encoded), `"fr:`+text+`"`) {
			t.Errorf("%q is not translated", text)
		}
	}
}

func TestValidationMessagesNameTheOtherField(t *testing.T) {
	ec := schema.NewEvalContext(context.Background())
	ec.State = map[string]any{"start_date": "2026-05-02", "billing": map[string]any{"account_type": "company"}}
	for _, tc := range []struct {
		rule  schema.Rule
		value any
		want  string
	}{
		{schema.After("start_date"), "2026-05-01", "The End field must be a date after Start Date."},
		{schema.BeforeOrEqual("2026-01-01"), "2026-05-01", "The End field must be a date before or equal to 2026-01-01."},
		{schema.RequiredIf("billing.account_type", "company"), "", "The End field is required when Account Type is company."},
		{schema.RequiredWithout("vat_number"), "", "The End field is required when Vat Number is not present."},
		{schema.Max(1e7), 2e7, "The End field must not exceed 10000000."},
		{schema.Exists(false, func(context.Context, string, any) (bool, error) { return false, errors.New("down") }), "x",
			"The End could not be checked. Try again."},
	} {
		if got := tc.rule(ec, "End", tc.value); got != tc.want {
			t.Errorf("message = %q, want %q", got, tc.want)
		}
	}
}
