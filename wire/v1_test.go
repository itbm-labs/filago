package wire_test

import (
	"encoding/json"
	"testing"

	"github.com/itbm-labs/filago/wire"
)

func TestWireV1JSONContract(t *testing.T) {
	t.Parallel()

	shared := wire.SharedProps{
		WireVersion: wire.Version,
		Panel: wire.PanelConfig{
			ID:        "admin",
			Path:      "/admin",
			BrandName: "Acme Ops",
			Locale:    "en-GB",
			Dir:       "ltr",
			DarkMode:  "system",
			Colors: wire.ColorPalette{
				Primary: "amber",
				Danger:  "rose",
				Success: "emerald",
				Warning: "amber",
				Info:    "sky",
				Gray:    "zinc",
			},
			Layout: wire.LayoutConfig{
				SidebarCollapsible: true,
				SPAPrefetch:        true,
			},
			GlobalSearchURL: "/admin/acme/_search",
			Reverb: wire.ReverbConfig{
				UserChannel:  "filago.admin.tenant.org_42.user.usr_7",
				PanelChannel: "filago.admin.tenant.org_42.broadcast",
			},
		},
		Auth: wire.AuthProps{
			User: &wire.UserSummary{ID: "usr_7", Name: "Alex Rivera"},
			Tenant: &wire.TenantSummary{
				ID: "org_42", Slug: "acme", Name: "Acme Corp",
			},
		},
		Navigation: []wire.NavGroup{
			{
				Group:       "Commerce",
				Collapsible: true,
				Items: []wire.NavItem{
					{
						Label:  "Orders",
						URL:    "/admin/acme/orders",
						Icon:   "heroicon-o-shopping-bag",
						Active: true,
						Sort:   10,
						Group:  "Commerce",
						Badge:  &wire.NavBadge{Label: "14", Color: "primary", Live: true},
					},
				},
			},
		},
	}

	raw, err := json.Marshal(shared)
	if err != nil {
		t.Fatalf("marshal SharedProps: %v", err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal SharedProps map: %v", err)
	}

	if decoded["wire_version"] != "1.0" {
		t.Fatalf("expected wire_version 1.0, got %v", decoded["wire_version"])
	}

	// Verify NavItem.Sort and NavItem.Group are excluded from JSON (`json:"-"`).
	navGroups := decoded["navigation"].([]any)
	firstGroup := navGroups[0].(map[string]any)
	firstItem := firstGroup["items"].([]any)[0].(map[string]any)
	if _, hasSort := firstItem["sort"]; hasSort {
		t.Fatalf("expected NavItem.Sort to be omitted from JSON")
	}
	if _, hasGroup := firstItem["group"]; hasGroup {
		t.Fatalf("expected NavItem.Group to be omitted from JSON")
	}

	// Round-trip into typed struct.
	var roundTripped wire.SharedProps
	if err := json.Unmarshal(raw, &roundTripped); err != nil {
		t.Fatalf("round-trip SharedProps: %v", err)
	}
	if roundTripped.Panel.ID != "admin" || roundTripped.Auth.Tenant.Slug != "acme" {
		t.Fatalf("unexpected round-tripped payload: %+v", roundTripped)
	}
}

func TestActionOutcomeAndSchemaPatchJSON(t *testing.T) {
	t.Parallel()

	visible := true
	required := true
	helper := "Auto-populated from customer tax profile."

	resp := wire.SchemaEvalResponse{
		WireVersion: wire.Version,
		Revision:    4,
		StatePatch:  map[string]any{"vat_number": "GB999999973"},
		NodePatches: map[string]wire.NodePatch{
			"field_vat_number": {
				Visible:    &visible,
				Required:   &required,
				HelperText: &helper,
			},
		},
		A11yAnnouncements: []string{"VAT Number field is now visible and required."},
	}

	raw, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal SchemaEvalResponse: %v", err)
	}

	var got wire.SchemaEvalResponse
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal SchemaEvalResponse: %v", err)
	}
	if got.Revision != 4 || got.StatePatch["vat_number"] != "GB999999973" {
		t.Fatalf("unexpected eval response: %+v", got)
	}
	patch := got.NodePatches["field_vat_number"]
	if patch.Visible == nil || !*patch.Visible || patch.Required == nil || !*patch.Required {
		t.Fatalf("unexpected node patch: %+v", patch)
	}
}
