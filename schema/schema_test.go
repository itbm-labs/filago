package schema_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"

	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/wire"
)

var testPNGBytes = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x02\x00\x00\x00\x90wS\xde")

type orderStatus string

func (s orderStatus) Label() string { return strings.ToUpper(string(s)) }
func (s orderStatus) Color() string {
	if s == "paid" {
		return "success"
	}
	return "warning"
}

func TestReactiveSchemaEvaluationAndDeltaPatch(t *testing.T) {
	t.Parallel()

	bp := schema.NewBlueprint(
		schema.Section("Billing Details",
			schema.Toggle("is_tax_exempt").
				Label("Tax Exempt").
				Live().
				AfterStateUpdated(func(ec *schema.EvalContext, _, newVal any) error {
					if b, ok := newVal.(bool); ok && b {
						ec.Set("vat_number", "GB999999973")
					}
					return nil
				}),
			schema.TextInput("vat_number").
				Label("VAT Number").
				VisibleFn(func(ec *schema.EvalContext) bool {
					b, _ := ec.Get("is_tax_exempt").(bool)
					return b
				}).
				RequiredFn(func(ec *schema.EvalContext) bool {
					b, _ := ec.Get("is_tax_exempt").(bool)
					return b
				}).
				HelperTextFn(func(ec *schema.EvalContext) string {
					if ec.Get("vat_number") != "" {
						return "Auto-populated from customer tax profile."
					}
					return ""
				}),
		).ColumnsCount(2).Collapsible(),
	)

	prevState := map[string]any{
		"is_tax_exempt": false,
		"vat_number":    "",
	}

	// Initial evaluation: VAT field hidden.
	ecInit := schema.NewEvalContext(context.Background())
	ecInit.State = schema.CloneState(prevState)
	payload, err := schema.Evaluate(bp, ecInit, "tok_1", 1)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	vatNode := payload.Nodes[0].Children[1]
	if vatNode.Visible {
		t.Fatalf("expected vat_number initially hidden")
	}

	// Reactive patch: user toggles is_tax_exempt -> true.
	ecPatch := schema.NewEvalContext(context.Background())
	resp, err := schema.EvaluatePatch(bp, ecPatch, wire.SchemaEvalRequest{
		WireVersion:  wire.Version,
		ContextToken: "tok_1",
		Revision:     4,
		TriggerPath:  "is_tax_exempt",
		TriggerEvent: "change",
		DirtyPaths:   []string{"is_tax_exempt"},
		State: map[string]any{
			"is_tax_exempt": true,
			"vat_number":    "",
		},
		PrevState: prevState,
	})
	if err != nil {
		t.Fatalf("EvaluatePatch: %v", err)
	}
	if resp.Revision != 4 {
		t.Fatalf("expected revision 4, got %d", resp.Revision)
	}
	if resp.StatePatch["vat_number"] != "GB999999973" {
		t.Fatalf("expected state_patch vat_number, got %+v", resp.StatePatch)
	}
	patch, ok := resp.NodePatches["field_vat_number"]
	if !ok || patch.Visible == nil || !*patch.Visible || patch.Required == nil || !*patch.Required {
		t.Fatalf("expected visible+required node_patch, got %+v", patch)
	}
	if len(resp.A11yAnnouncements) == 0 || !strings.Contains(resp.A11yAnnouncements[0], "VAT Number") {
		t.Fatalf("expected a11y announcement for VAT Number, got %+v", resp.A11yAnnouncements)
	}
}

func TestServerSideDehydrationSecurityAndSanitization(t *testing.T) {
	t.Parallel()

	bp := schema.NewBlueprint(
		schema.TextInput("email").Email().Required(),
		schema.TextInput("admin_role").Disabled(true),
		schema.TextInput("internal_code").Visible(false),
		schema.RichEditor("bio"),
		schema.TextInput("slug").Rules(schema.Unique(true, true, func(_ context.Context, tenantID, ignoreKey string, val any) (bool, error) {
			if tenantID != "org_42" || ignoreKey != "rec_1" {
				return false, nil
			}
			return val != "taken-slug", nil
		})),
	)

	ec := schema.NewEvalContext(context.Background())
	ec.TenantID = "org_42"
	ec.RecordKey = "rec_1"
	ec.State = map[string]any{
		"email":         "alex@acme.test",
		"admin_role":    "superadmin",
		"internal_code": "HACKED",
		"slug":          "valid-slug",
		"bio":           `<p>Hello <strong onclick="alert(1)">world</strong></p><script>evil()</script><a href="javascript:alert(2)">bad</a><a href="https://filago.dev" target="_blank">good</a>`,
	}

	allowed, errs := schema.ValidateAndCollectDehydratable(bp, ec)
	if len(errs) != 0 {
		t.Fatalf("unexpected validation errors: %+v", errs)
	}
	if _, ok := allowed["email"]; !ok {
		t.Fatalf("expected email in allowed dehydration set")
	}
	if _, ok := allowed["admin_role"]; ok {
		t.Fatalf("disabled field admin_role must not be dehydrated")
	}
	if _, ok := allowed["internal_code"]; ok {
		t.Fatalf("hidden field internal_code must not be dehydrated")
	}

	sanitizedBio := ec.Get("bio").(string)
	if strings.Contains(sanitizedBio, "<script") || strings.Contains(sanitizedBio, "onclick") || strings.Contains(sanitizedBio, "javascript:") {
		t.Fatalf("RichEditor HTML was not sanitized: %s", sanitizedBio)
	}
	if !strings.Contains(sanitizedBio, `href="https://filago.dev"`) || !strings.Contains(sanitizedBio, `rel="noopener noreferrer"`) {
		t.Fatalf("expected safe link with rel=noopener noreferrer, got: %s", sanitizedBio)
	}

	// Duplicate slug fails tenant-scoped Unique validation.
	ec.Set("slug", "taken-slug")
	_, errs = schema.ValidateAndCollectDehydratable(bp, ec)
	if len(errs["slug"]) == 0 {
		t.Fatalf("expected uniqueness validation error on slug")
	}
}

func TestInfolistEntriesAndEnumAutoDetection(t *testing.T) {
	t.Parallel()

	bp := schema.NewBlueprint(
		schema.Section("Order Summary",
			schema.TextEntry("status").Badge(),
			schema.TextEntry("total_cents").Money("£", 100),
			schema.IconEntry("is_paid").Boolean(),
		),
	)

	ec := schema.NewEvalContext(context.Background())
	ec.State = map[string]any{
		"status":      orderStatus("paid"),
		"total_cents": 4950,
		"is_paid":     true,
	}

	payload, err := schema.Evaluate(bp, ec, "tok", 1)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	children := payload.Nodes[0].Children
	if children[0].Props["formatted"] != "PAID" || children[0].Props["color"] != "success" {
		t.Fatalf("expected enum auto-detected label+color, got %+v", children[0].Props)
	}
	if children[1].Props["formatted"] != "£49.50" {
		t.Fatalf("expected £49.50, got %+v", children[1].Props)
	}
	if children[2].Props["icon"] != "heroicon-o-check-circle" {
		t.Fatalf("expected boolean check icon, got %+v", children[2].Props)
	}
}

func TestDiskUploadStagerOwnershipCommitAndPrune(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{Config: laraveltest.Config()}, laraveltest.FakeDisk("local"))
	ctx := client.Context()
	disk := client.Disk("local")

	now := time.Now().UTC()
	stager := schema.NewDiskUploadStager(
		disk.Disk,
		[]byte("upload-hmac-secret-key"),
		schema.WithUploadMaxBytes(1024),
		schema.WithAllowedMIMEs("application/pdf", "image/*"),
		schema.WithPreviewBaseURL("/admin/_uploads/preview"),
		schema.WithUploadClock(func() time.Time { return now }),
	)

	// Disallowed MIME rejected.
	if _, _, err := stager.Stage(ctx, "usr_1", "evil.exe", "application/x-msdownload", strings.NewReader("MZ")); !errors.Is(err, schema.ErrUploadDisallowedMIME) {
		t.Fatalf("expected ErrUploadDisallowedMIME, got %v", err)
	}

	// Oversized file rejected.
	if _, _, err := stager.Stage(ctx, "usr_1", "big.pdf", "application/pdf", bytes.NewReader(make([]byte, 2048))); !errors.Is(err, schema.ErrUploadTooLarge) {
		t.Fatalf("expected ErrUploadTooLarge, got %v", err)
	}

	// Valid stage succeeds.
	tok, meta, err := stager.Stage(ctx, "usr_1", "invoice.pdf", "application/pdf", strings.NewReader("%PDF-1.7"))
	if err != nil {
		t.Fatalf("Stage: %v", err)
	}
	if meta.Name != "invoice.pdf" || !strings.HasPrefix(meta.PreviewURL, "/admin/_uploads/preview/up_") {
		t.Fatalf("unexpected FileMeta: %+v", meta)
	}

	// Different user cannot commit or preview!
	if _, err := stager.Commit(ctx, "usr_2", tok, "", "invoices"); !errors.Is(err, schema.ErrUploadOwnerMismatch) {
		t.Fatalf("expected ErrUploadOwnerMismatch on Commit, got %v", err)
	}
	if _, _, err := stager.Preview(ctx, "usr_2", tok); !errors.Is(err, schema.ErrUploadOwnerMismatch) {
		t.Fatalf("expected ErrUploadOwnerMismatch on Preview, got %v", err)
	}

	// Owner commits file out of filago-tmp/ into invoices/.
	finalPath, err := stager.Commit(ctx, "usr_1", tok, "", "invoices")
	if err != nil {
		t.Fatalf("Commit: %v", err)
	}
	disk.AssertExists(finalPath)
	if err := stager.DeleteTemp(ctx, "usr_1", tok); err != nil {
		t.Fatalf("DeleteTemp: %v", err)
	}

	// Abandoned file is pruned by PruneExpired when clock advances.
	if _, _, err := stager.Stage(ctx, "usr_1", "orphan.png", "image/png", bytes.NewReader(testPNGBytes)); err != nil {
		t.Fatalf("Stage orphan: %v", err)
	}
	pruner := schema.NewDiskUploadStager(
		disk.Disk,
		[]byte("upload-hmac-secret-key"),
		schema.WithUploadClock(func() time.Time { return time.Now().UTC().Add(48 * time.Hour) }),
	)
	pruned, err := pruner.PruneExpired(ctx, 24*time.Hour)
	if err != nil || pruned != 1 {
		t.Fatalf("expected 1 pruned temp file, got pruned=%d err=%v", pruned, err)
	}
}

func TestBlueprintConcurrentEvaluationRaceFree(t *testing.T) {
	t.Parallel()

	bp := schema.NewBlueprint(
		schema.Section("Profile",
			schema.TextInput("name").Required().Live(),
			schema.Select("role").Options(schema.OptionsFromEnums(orderStatus("paid"), orderStatus("pending"))...),
			schema.Repeater("items",
				schema.TextInput("sku").Required(),
				schema.TextInput("qty").Numeric(),
			),
		),
	)

	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			ec := schema.NewEvalContext(context.Background())
			ec.State = map[string]any{"name": "User", "role": "paid"}
			if _, err := schema.Evaluate(bp, ec, "tok", int64(i+1)); err != nil {
				t.Errorf("Evaluate: %v", err)
			}
		}(i)
	}
	wg.Wait()
}

type repeaterItem struct {
	SKU string `json:"sku"`
	Qty int    `json:"qty"`
}

type repeaterForm struct {
	Items []repeaterItem `json:"items"`
}

func TestRepeaterNestedEvaluationValidationAndDehydration(t *testing.T) {
	t.Parallel()

	bp := schema.NewBlueprint(
		schema.Repeater("items",
			schema.TextInput("sku").Required(),
			schema.TextInput("qty").Numeric(),
		),
	)

	ec := schema.NewEvalContext(context.Background())
	ec.State = map[string]any{
		"items": map[string]any{
			"key_a": map[string]any{"sku": "PRO-1", "qty": 2},
			"key_b": map[string]any{"sku": "PRO-2", "qty": 1},
		},
	}
	payload, err := schema.Evaluate(bp, ec, "tok", 1)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if len(payload.Nodes) != 1 || len(payload.Nodes[0].Children) != 2 {
		t.Fatalf("expected two repeater items, got %+v", payload.Nodes)
	}
	item := payload.Nodes[0].Children[0]
	if item.Kind != "repeater_item" || len(item.Children) != 2 || item.Children[0].Path != "items.key_a.sku" {
		t.Fatalf("unexpected repeater item payload: %+v", item)
	}
	items, ok := payload.State["items"].(map[string]any)
	if !ok || len(items) != 2 {
		t.Fatalf("expected UUID-keyed items in state, got %#v", payload.State["items"])
	}

	allowed, errs := schema.ValidateAndCollectDehydratable(bp, ec)
	if len(errs) != 0 {
		t.Fatalf("unexpected validation errors: %+v", errs)
	}
	if _, ok := allowed["items.key_a.sku"]; !ok {
		t.Fatalf("expected nested dehydration path items.key_a.sku, got %+v", allowed)
	}

	filtered := map[string]any{}
	for path := range allowed {
		filtered[path] = ec.Get(path)
	}
	var target repeaterForm
	accessor := data.CompileAccessor[repeaterForm]()
	if err := accessor.Dehydrate(filtered, &target, allowed); err != nil {
		t.Fatalf("Dehydrate: %v", err)
	}
	if len(target.Items) != 2 || target.Items[0].SKU == "" {
		t.Fatalf("expected two dehydrated repeater items, got %+v", target.Items)
	}
}

type fakeUploadStager struct {
	committed []string
}

func (f *fakeUploadStager) Stage(context.Context, string, string, string, io.Reader) (string, wire.FileMeta, error) {
	return "", wire.FileMeta{}, nil
}
func (f *fakeUploadStager) Commit(_ context.Context, ownerID, token, destDisk, destDir string) (string, error) {
	f.committed = append(f.committed, ownerID+"|"+destDisk+"|"+destDir+"|"+token)
	return destDir + "/" + token, nil
}
func (f *fakeUploadStager) DeleteTemp(context.Context, string, string) error { return nil }

func TestCommitUploadsReplacesStagedTokenWithFinalPath(t *testing.T) {
	t.Parallel()

	bp := schema.NewBlueprint(
		schema.FileUpload("avatar").Disk("public").Directory("avatars"),
	)
	stager := &fakeUploadStager{}
	state := map[string]any{"avatar": "up_staged.token"}
	ec := schema.NewEvalContext(context.Background())
	ec.UserID = "usr_7"
	ec.UploadStager = stager
	if _, errs := schema.CommitUploads(ec, bp, state); len(errs) != 0 {
		t.Fatalf("unexpected commit errors: %+v", errs)
	}
	if state["avatar"] != "avatars/up_staged.token" {
		t.Fatalf("expected committed path, got %#v", state["avatar"])
	}
	if len(stager.committed) != 1 || stager.committed[0] != "usr_7|public|avatars|up_staged.token" {
		t.Fatalf("unexpected commit call: %+v", stager.committed)
	}
}

func TestDiskUploadStagerRejectsSpoofedMIMEAndExecutables(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{Config: laraveltest.Config()}, laraveltest.FakeDisk("local"))
	ctx := client.Context()
	disk := client.Disk("local")

	restricted := schema.NewDiskUploadStager(
		disk.Disk,
		[]byte("upload-hmac-secret-key"),
		schema.WithAllowedMIMEs("image/*", "application/pdf"),
	)

	cases := []struct {
		name     string
		filename string
		declared string
		payload  []byte
	}{
		{
			name:     "plain text claiming image/png",
			filename: "fake.png",
			declared: "image/png",
			payload:  []byte("plain text pretending to be a png"),
		},
		{
			name:     "PE executable MZ header claiming image/png",
			filename: "payload.png",
			declared: "image/png",
			payload:  []byte("MZ\x90\x00\x03\x00\x00\x00"),
		},
		{
			name:     "ELF executable claiming application/pdf",
			filename: "doc.pdf",
			declared: "application/pdf",
			payload:  []byte("\x7fELF\x02\x01\x01\x00"),
		},
		{
			name:     "valid PNG claiming application/pdf",
			filename: "mismatch.pdf",
			declared: "application/pdf",
			payload:  testPNGBytes,
		},
	}

	for _, tc := range cases {
		if _, _, err := restricted.Stage(ctx, "usr_1", tc.filename, tc.declared, bytes.NewReader(tc.payload)); !errors.Is(err, schema.ErrUploadDisallowedMIME) {
			t.Fatalf("%s: expected ErrUploadDisallowedMIME, got %v", tc.name, err)
		}
	}

	// Even without WithAllowedMIMEs, executable magic bytes must be rejected.
	unrestricted := schema.NewDiskUploadStager(disk.Disk, []byte("upload-hmac-secret-key"))
	if _, _, err := unrestricted.Stage(ctx, "usr_1", "bin.dat", "application/octet-stream", bytes.NewReader([]byte("MZ\x90\x00"))); !errors.Is(err, schema.ErrUploadDisallowedMIME) {
		t.Fatalf("unrestricted MZ upload: expected ErrUploadDisallowedMIME, got %v", err)
	}
	if _, _, err := unrestricted.Stage(ctx, "usr_1", "bin.elf", "application/octet-stream", bytes.NewReader([]byte("\x7fELF\x02\x01\x01\x00"))); !errors.Is(err, schema.ErrUploadDisallowedMIME) {
		t.Fatalf("unrestricted ELF upload: expected ErrUploadDisallowedMIME, got %v", err)
	}

	// Real PNG bytes claiming image/png succeed.
	_, meta, err := restricted.Stage(ctx, "usr_1", "real.png", "image/png", bytes.NewReader(testPNGBytes))
	if err != nil {
		t.Fatalf("valid PNG Stage failed: %v", err)
	}
	if meta.MIME != "image/png" {
		t.Fatalf("expected verified MIME image/png, got %q", meta.MIME)
	}
}

func TestLayoutNodeIDDeduplication(t *testing.T) {
	t.Parallel()

	bp := schema.NewBlueprint(
		schema.Grid(2,
			schema.TextInput("first_name"),
			schema.TextInput("last_name"),
		),
		schema.Grid(2,
			schema.TextInput("company"),
			schema.TextInput("role"),
		).VisibleFn(func(ec *schema.EvalContext) bool {
			b, _ := ec.Get("show_work").(bool)
			return b
		}),
		schema.Grid(2,
			schema.TextInput("website"),
		),
		schema.Split(
			schema.TextInput("bio"),
		),
		schema.Split(
			schema.TextInput("notes"),
		),
		schema.Flex(
			schema.Toggle("show_work").Live(),
		),
		schema.Flex(
			schema.Toggle("active"),
		),
	)

	expectedIDs := []string{
		"grid_2",
		"grid_2_2",
		"grid_2_3",
		"split_layout",
		"split_layout_2",
		"flex_layout",
		"flex_layout_2",
	}

	ec := schema.NewEvalContext(context.Background())
	ec.State = map[string]any{"show_work": false}
	payload, err := schema.Evaluate(bp, ec, "tok", 1)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if len(payload.Nodes) != len(expectedIDs) {
		t.Fatalf("expected %d top-level layout nodes, got %d", len(expectedIDs), len(payload.Nodes))
	}

	seen := make(map[string]struct{})
	var assertUnique func(nodes []wire.SchemaNode)
	assertUnique = func(nodes []wire.SchemaNode) {
		for _, n := range nodes {
			if _, dup := seen[n.ID]; dup {
				t.Fatalf("duplicate wire node ID %q", n.ID)
			}
			seen[n.ID] = struct{}{}
			assertUnique(n.Children)
		}
	}
	assertUnique(payload.Nodes)

	for i, wantID := range expectedIDs {
		if payload.Nodes[i].ID != wantID {
			t.Fatalf("node[%d]: expected ID %q, got %q", i, wantID, payload.Nodes[i].ID)
		}
		if _, ok := bp.NodeByID(wantID); !ok {
			t.Fatalf("bp.NodeByID(%q) did not find node", wantID)
		}
	}

	// Reactive patch toggling show_work targets grid_2_2 without colliding with grid_2.
	resp, err := schema.EvaluatePatch(bp, schema.NewEvalContext(context.Background()), wire.SchemaEvalRequest{
		WireVersion:  wire.Version,
		ContextToken: "tok",
		Revision:     2,
		TriggerPath:  "show_work",
		TriggerEvent: "change",
		PrevState:    map[string]any{"show_work": false},
		State:        map[string]any{"show_work": true},
	})
	if err != nil {
		t.Fatalf("EvaluatePatch: %v", err)
	}
	patch, ok := resp.NodePatches["grid_2_2"]
	if !ok || patch.Visible == nil || !*patch.Visible {
		t.Fatalf("expected grid_2_2 visible patch, got %+v", resp.NodePatches)
	}
	if _, leaked := resp.NodePatches["grid_2"]; leaked {
		t.Fatalf("grid_2 should not be patched when only grid_2_2 changed: %+v", resp.NodePatches)
	}
}

func TestEvaluatePatchPrevStateAndClearOptions(t *testing.T) {
	t.Parallel()

	t.Run("req.PrevState avoids re-emitting prior patches and duplicate ARIA announcements", func(t *testing.T) {
		t.Parallel()

		bp := schema.NewBlueprint(
			schema.Toggle("is_tax_exempt").Live(),
			schema.TextInput("vat_number").
				Label("VAT Number").
				VisibleFn(func(ec *schema.EvalContext) bool {
					b, _ := ec.Get("is_tax_exempt").(bool)
					return b
				}).
				RequiredFn(func(ec *schema.EvalContext) bool {
					b, _ := ec.Get("is_tax_exempt").(bool)
					return b
				}),
			schema.TextInput("notes").
				Live().
				HelperTextFn(func(ec *schema.EvalContext) string {
					if s, _ := ec.Get("notes").(string); s != "" {
						return "Has notes"
					}
					return ""
				}),
		)

		// Server's initial/DB prevState still has is_tax_exempt=false, but the client
		// already transitioned is_tax_exempt=true on a prior patch and now only edits notes.
		staleDBState := map[string]any{
			"is_tax_exempt": false,
			"vat_number":    "",
			"notes":         "",
		}
		clientPrevState := map[string]any{
			"is_tax_exempt": true,
			"vat_number":    "GB999999973",
			"notes":         "",
		}
		clientCurrState := map[string]any{
			"is_tax_exempt": true,
			"vat_number":    "GB999999973",
			"notes":         "Deliver before noon",
		}

		ec := schema.NewEvalContext(context.Background())
		ec.StoredState = staleDBState
		resp, err := schema.EvaluatePatch(bp, ec, wire.SchemaEvalRequest{
			WireVersion:  wire.Version,
			ContextToken: "tok",
			Revision:     5,
			TriggerPath:  "notes",
			TriggerEvent: "change",
			DirtyPaths:   []string{"notes"},
			PrevState:    clientPrevState,
			State:        clientCurrState,
		})
		if err != nil {
			t.Fatalf("EvaluatePatch: %v", err)
		}
		if _, reemitted := resp.NodePatches["field_vat_number"]; reemitted {
			t.Fatalf("did not expect prior field_vat_number patch to be re-emitted: %+v", resp.NodePatches)
		}
		if len(resp.A11yAnnouncements) != 0 {
			t.Fatalf("did not expect duplicate ARIA announcements, got %+v", resp.A11yAnnouncements)
		}
		notesPatch, ok := resp.NodePatches["field_notes"]
		if !ok || notesPatch.HelperText == nil || *notesPatch.HelperText != "Has notes" {
			t.Fatalf("expected helper text patch on field_notes, got %+v", resp.NodePatches)
		}
	})

	t.Run("NodePatch.ClearOptions emitted when dynamic options become empty", func(t *testing.T) {
		t.Parallel()

		bp := schema.NewBlueprint(
			schema.Select("country").Live().Options(
				wire.SelectOption{Value: "US", Label: "United States"},
				wire.SelectOption{Value: "AQ", Label: "Antarctica"},
			),
			schema.Select("city").OptionsFn(func(ec *schema.EvalContext) []wire.SelectOption {
				if ec.Get("country") == "US" {
					return []wire.SelectOption{
						{Value: "nyc", Label: "New York"},
						{Value: "sf", Label: "San Francisco"},
					}
				}
				return nil
			}),
		)

		// Transition from populated options -> empty options emits ClearOptions=true.
		respClear, err := schema.EvaluatePatch(bp, schema.NewEvalContext(context.Background()), wire.SchemaEvalRequest{
			WireVersion:  wire.Version,
			ContextToken: "tok",
			Revision:     2,
			TriggerPath:  "country",
			TriggerEvent: "change",
			PrevState:    map[string]any{"country": "US", "city": "nyc"},
			State:        map[string]any{"country": "AQ", "city": ""},
		})
		if err != nil {
			t.Fatalf("EvaluatePatch clear: %v", err)
		}
		cityPatch, ok := respClear.NodePatches["field_city"]
		if !ok || !cityPatch.ClearOptions || len(cityPatch.Options) != 0 {
			t.Fatalf("expected ClearOptions=true with empty Options, got %+v", cityPatch)
		}

		// Transition from empty options -> populated options emits Options without ClearOptions.
		respFill, err := schema.EvaluatePatch(bp, schema.NewEvalContext(context.Background()), wire.SchemaEvalRequest{
			WireVersion:  wire.Version,
			ContextToken: "tok",
			Revision:     3,
			TriggerPath:  "country",
			TriggerEvent: "change",
			PrevState:    map[string]any{"country": "AQ", "city": ""},
			State:        map[string]any{"country": "US", "city": ""},
		})
		if err != nil {
			t.Fatalf("EvaluatePatch fill: %v", err)
		}
		cityFill, ok := respFill.NodePatches["field_city"]
		if !ok || cityFill.ClearOptions || len(cityFill.Options) != 2 {
			t.Fatalf("expected 2 Options with ClearOptions=false, got %+v", cityFill)
		}
	})
}

func TestNestedRepeaterReactiveHooksAndParentContext(t *testing.T) {
	t.Parallel()

	var observedOld, observedNew any
	var observedDirty bool

	bp := schema.NewBlueprint(
		schema.TextInput("discount_pct").Numeric(),
		schema.TextInput("grand_total").Numeric(),
		schema.Repeater("items",
			schema.TextInput("qty").Numeric().Live().AfterStateUpdated(func(ec *schema.EvalContext, oldVal, newVal any) error {
				observedOld = oldVal
				observedNew = newVal
				observedDirty = ec.IsDirty("qty")

				qty, _ := newVal.(float64)
				if i, ok := newVal.(int); ok {
					qty = float64(i)
				}
				price, _ := ec.Get("unit_price").(float64)
				if i, ok := ec.Get("unit_price").(int); ok {
					price = float64(i)
				}
				discount, _ := ec.Get("../discount_pct").(float64)
				if i, ok := ec.Get("../discount_pct").(int); ok {
					discount = float64(i)
				}
				lineTotal := qty * price * (1 - discount/100.0)
				ec.Set("line_total", lineTotal)
				ec.Set("../grand_total", lineTotal)
				return nil
			}),
			schema.TextInput("unit_price").Numeric(),
			schema.TextInput("line_total").HelperTextFn(func(ec *schema.EvalContext) string {
				return fmt.Sprintf("Total=%v Discount=%v%%", ec.Get("line_total"), ec.Get("../discount_pct"))
			}),
		),
	)

	prevState := map[string]any{
		"discount_pct": 10,
		"grand_total":  45.0,
		"items": map[string]any{
			"row_1": map[string]any{"qty": 1, "unit_price": 50, "line_total": 45.0},
		},
	}
	currState := map[string]any{
		"discount_pct": 10,
		"grand_total":  45.0,
		"items": map[string]any{
			"row_1": map[string]any{"qty": 3, "unit_price": 50, "line_total": 45.0},
		},
	}

	resp, err := schema.EvaluatePatch(bp, schema.NewEvalContext(context.Background()), wire.SchemaEvalRequest{
		WireVersion:  wire.Version,
		ContextToken: "tok",
		Revision:     2,
		TriggerPath:  "items.row_1.qty",
		TriggerEvent: "change",
		DirtyPaths:   []string{"items.row_1.qty"},
		PrevState:    prevState,
		State:        currState,
	})
	if err != nil {
		t.Fatalf("EvaluatePatch: %v", err)
	}
	if observedOld != 1 || observedNew != 3 || !observedDirty {
		t.Fatalf("unexpected hook observations: old=%v new=%v dirty=%v", observedOld, observedNew, observedDirty)
	}
	if resp.StatePatch["items.row_1.line_total"] != 135.0 {
		t.Fatalf("expected items.row_1.line_total=135, got %+v", resp.StatePatch)
	}
	if resp.StatePatch["grand_total"] != 135.0 {
		t.Fatalf("expected parent grand_total=135, got %+v", resp.StatePatch)
	}
	linePatch, ok := resp.NodePatches["field_line_total_row_1"]
	if !ok || linePatch.HelperText == nil || *linePatch.HelperText != "Total=135 Discount=10%" {
		t.Fatalf("expected updated helper text patch for field_line_total_row_1, got %+v", resp.NodePatches)
	}

	// Triggering an invalid value on a nested repeater field returns field validation errors at the full path.
	invalidResp, err := schema.EvaluatePatch(bp, schema.NewEvalContext(context.Background()), wire.SchemaEvalRequest{
		WireVersion:  wire.Version,
		ContextToken: "tok",
		Revision:     3,
		TriggerPath:  "items.row_1.qty",
		TriggerEvent: "change",
		PrevState:    prevState,
		State: map[string]any{
			"discount_pct": 10,
			"items": map[string]any{
				"row_1": map[string]any{"qty": "not-a-number", "unit_price": 50},
			},
		},
	})
	if err != nil {
		t.Fatalf("EvaluatePatch invalid: %v", err)
	}
	if len(invalidResp.Errors["items.row_1.qty"]) == 0 {
		t.Fatalf("expected numeric error at items.row_1.qty, got %+v", invalidResp.Errors)
	}

	// Double-nested repeater supports ../ and ../../ parent EvalContext.Get/Set propagation.
	nestedBP := schema.NewBlueprint(
		schema.TextInput("tax_rate"),
		schema.TextInput("grand_total"),
		schema.Repeater("groups",
			schema.TextInput("group_total"),
			schema.Repeater("items",
				schema.TextInput("amount").Live().AfterStateUpdated(func(ec *schema.EvalContext, _, newVal any) error {
					rate, _ := ec.Get("../../tax_rate").(int)
					amt, _ := newVal.(int)
					withTax := amt + rate
					ec.Set("computed", withTax)
					ec.Set("../group_total", withTax)
					ec.Set("../../grand_total", withTax)
					return nil
				}),
				schema.TextInput("computed"),
			),
		),
	)
	nestedResp, err := schema.EvaluatePatch(nestedBP, schema.NewEvalContext(context.Background()), wire.SchemaEvalRequest{
		WireVersion:  wire.Version,
		ContextToken: "tok",
		Revision:     1,
		TriggerPath:  "groups.g1.items.i1.amount",
		TriggerEvent: "change",
		PrevState: map[string]any{
			"tax_rate": 5,
			"groups": map[string]any{
				"g1": map[string]any{
					"group_total": 0,
					"items": map[string]any{
						"i1": map[string]any{"amount": 10, "computed": 15},
					},
				},
			},
		},
		State: map[string]any{
			"tax_rate": 5,
			"groups": map[string]any{
				"g1": map[string]any{
					"group_total": 0,
					"items": map[string]any{
						"i1": map[string]any{"amount": 20, "computed": 15},
					},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("EvaluatePatch double-nested: %v", err)
	}
	if nestedResp.StatePatch["groups.g1.items.i1.computed"] != 25 ||
		nestedResp.StatePatch["groups.g1.group_total"] != 25 ||
		nestedResp.StatePatch["grand_total"] != 25 {
		t.Fatalf("expected all three relative mutation levels in StatePatch, got %+v", nestedResp.StatePatch)
	}
}

func TestFormatStateDehydrateStateAndSavedFalse(t *testing.T) {
	t.Parallel()

	savedFalseDehydrateCalled := false
	emailDehydrateCalled := false

	bp := schema.NewBlueprint(
		schema.TextInput("price_cents").
			FormatStateUsing(func(_ *schema.EvalContext, v any) any {
				if cents, ok := v.(int); ok {
					return float64(cents) / 100.0
				}
				return v
			}).
			DehydrateStateUsing(func(_ *schema.EvalContext, v any) any {
				if dollars, ok := v.(float64); ok {
					return int(dollars * 100)
				}
				return v
			}),
		schema.TextInput("email").
			Email().
			Required().
			DehydrateStateUsing(func(_ *schema.EvalContext, v any) any {
				emailDehydrateCalled = true
				return strings.ToLower(strings.TrimSpace(fmt.Sprint(v)))
			}),
		schema.TextInput("password").
			Required().
			Rules(schema.Confirmed()).
			DehydrateStateUsing(func(_ *schema.EvalContext, v any) any {
				return "hashed:" + fmt.Sprint(v)
			}),
		schema.TextInput("password_confirmation").
			Required().
			Saved(false).
			DehydrateStateUsing(func(_ *schema.EvalContext, v any) any {
				savedFalseDehydrateCalled = true
				return v
			}),
		schema.Repeater("tags",
			schema.TextInput("code").
				FormatStateUsing(func(_ *schema.EvalContext, v any) any {
					return strings.ToUpper(fmt.Sprint(v))
				}).
				DehydrateStateUsing(func(_ *schema.EvalContext, v any) any {
					return strings.ToLower(fmt.Sprint(v))
				}),
		),
	)

	// 1. Evaluate runs FormatStateUsing on top-level and repeater fields.
	ecEval := schema.NewEvalContext(context.Background())
	ecEval.State = map[string]any{
		"price_cents": 1995,
		"email":       "Alice@Example.COM",
		"tags": map[string]any{
			"t1": map[string]any{"code": "vip"},
		},
	}
	payload, err := schema.Evaluate(bp, ecEval, "tok", 1)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if payload.State["price_cents"] != 19.95 {
		t.Fatalf("expected FormatStateUsing price_cents=19.95, got %#v", payload.State["price_cents"])
	}
	tagsMap := payload.State["tags"].(map[string]any)
	if tagsMap["t1"].(map[string]any)["code"] != "VIP" {
		t.Fatalf("expected repeater FormatStateUsing code=VIP, got %#v", tagsMap["t1"])
	}

	// 2. Saved(false) field still validates, and invalid fields skip DehydrateStateUsing.
	ecInvalid := schema.NewEvalContext(context.Background())
	ecInvalid.State = map[string]any{
		"price_cents":           19.95,
		"email":                 "not-an-email",
		"password":              "secret123",
		"password_confirmation": "",
	}
	_, errs := schema.ValidateAndCollectDehydratable(bp, ecInvalid)
	if len(errs["password_confirmation"]) == 0 {
		t.Fatalf("expected Saved(false) field to still run Required validation, got %+v", errs)
	}
	if len(errs["email"]) == 0 {
		t.Fatalf("expected email validation error, got %+v", errs)
	}
	if emailDehydrateCalled {
		t.Fatalf("DehydrateStateUsing must not run when field has validation errors")
	}

	// 3. Valid submit runs DehydrateStateUsing on dehydratable fields and omits Saved(false).
	ecValid := schema.NewEvalContext(context.Background())
	ecValid.State = map[string]any{
		"price_cents":           19.95,
		"email":                 "  Alice@Example.COM  ",
		"password":              "secret123",
		"password_confirmation": "secret123",
		"tags": map[string]any{
			"t1": map[string]any{"code": "VIP"},
		},
	}
	allowed, errs := schema.ValidateAndCollectDehydratable(bp, ecValid)
	if len(errs) != 0 {
		t.Fatalf("unexpected validation errors: %+v", errs)
	}
	if _, ok := allowed["password_confirmation"]; ok {
		t.Fatalf("Saved(false) field must not appear in allowed dehydration paths: %+v", allowed)
	}
	if savedFalseDehydrateCalled {
		t.Fatalf("DehydrateStateUsing must not run for Saved(false) field")
	}
	if !emailDehydrateCalled || ecValid.Get("email") != "alice@example.com" {
		t.Fatalf("expected dehydrated email=alice@example.com, got %#v", ecValid.Get("email"))
	}
	if ecValid.Get("price_cents") != 1995 {
		t.Fatalf("expected dehydrated price_cents=1995, got %#v", ecValid.Get("price_cents"))
	}
	if ecValid.Get("password") != "hashed:secret123" {
		t.Fatalf("expected dehydrated password=hashed:secret123, got %#v", ecValid.Get("password"))
	}
	if ecValid.Get("tags.t1.code") != "vip" {
		t.Fatalf("expected dehydrated tags.t1.code=vip, got %#v", ecValid.Get("tags.t1.code"))
	}
}

func TestBuilderFieldSelectiveEvaluationAndValidation(t *testing.T) {
	t.Parallel()

	bp := schema.NewBlueprint(
		schema.BuilderField("content",
			schema.BuilderBlock{
				Type:  "heading",
				Label: "Heading",
				Icon:  "heroicon-o-h1",
				Children: []schema.Node{
					schema.TextInput("text").Required().Live().AfterStateUpdated(func(ec *schema.EvalContext, _, newVal any) error {
						ec.Set("slug", strings.ToLower(strings.ReplaceAll(fmt.Sprint(newVal), " ", "-")))
						return nil
					}),
					schema.TextInput("slug"),
					schema.Select("level").Options(
						wire.SelectOption{Value: "h1", Label: "H1"},
						wire.SelectOption{Value: "h2", Label: "H2"},
					).Default("h2"),
				},
			},
			schema.BuilderBlock{
				Type:  "image",
				Label: "Image",
				Icon:  "heroicon-o-photo",
				Children: []schema.Node{
					schema.TextInput("url").URL().Required(),
					schema.TextInput("caption"),
				},
			},
			schema.BuilderBlock{
				Type:  "callout",
				Label: "Callout",
				Children: []schema.Node{
					schema.Textarea("body").Required(),
				},
			},
		),
	)

	ec := schema.NewEvalContext(context.Background())
	ec.State = map[string]any{
		"content": map[string]any{
			"b1": map[string]any{
				"type": "heading",
				"data": map[string]any{"text": "Hello World"},
			},
			"b2": map[string]any{
				"type": "image",
				"url":  "https://filago.dev/logo.png",
			},
		},
	}

	payload, err := schema.Evaluate(bp, ec, "tok", 1)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	builderNode := payload.Nodes[0]
	templates, ok := builderNode.Props["block_templates"].(map[string][]wire.SchemaNode)
	if !ok || len(templates) != 3 {
		t.Fatalf("expected 3 block_templates (heading, image, callout), got %#v", builderNode.Props["block_templates"])
	}
	if len(templates["heading"]) != 3 || len(templates["image"]) != 2 || len(templates["callout"]) != 1 {
		t.Fatalf("unexpected block_templates structure: %+v", templates)
	}
	if len(builderNode.Children) != 2 {
		t.Fatalf("expected 2 builder_item children, got %d", len(builderNode.Children))
	}

	// b1 uses nested {"type","data"} format and evaluates ONLY heading fields + hydrates default level="h2".
	b1 := builderNode.Children[0]
	if b1.Kind != "builder_item" || b1.Props["block_type"] != "heading" || b1.Props["block_icon"] != "heroicon-o-h1" {
		t.Fatalf("unexpected b1 metadata: %+v", b1)
	}
	if len(b1.Children) != 3 || b1.Children[0].Path != "content.b1.data.text" || b1.Children[2].Path != "content.b1.data.level" {
		t.Fatalf("unexpected b1 children: %+v", b1.Children)
	}
	if ec.Get("content.b1.data.level") != "h2" {
		t.Fatalf("expected hydrated default level=h2, got %#v", ec.Get("content.b1.data.level"))
	}

	// b2 uses flat {"type","url"} format and evaluates ONLY image fields.
	b2 := builderNode.Children[1]
	if b2.Kind != "builder_item" || b2.Props["block_type"] != "image" || len(b2.Children) != 2 || b2.Children[0].Path != "content.b2.url" {
		t.Fatalf("unexpected b2 node: %+v", b2)
	}

	// Selective validation: unselected "callout" block's Required() "body" field must NOT fail validation!
	allowed, errs := schema.ValidateAndCollectDehydratable(bp, ec)
	if len(errs) != 0 {
		t.Fatalf("expected zero errors when selected blocks are valid (unselected callout is Required), got %+v", errs)
	}
	for _, wantPath := range []string{
		"content",
		"content.b1.type",
		"content.b1.data.text",
		"content.b1.data.level",
		"content.b2.type",
		"content.b2.url",
	} {
		if _, exists := allowed[wantPath]; !exists {
			t.Fatalf("expected allowed path %q in %+v", wantPath, allowed)
		}
	}
	if _, leaked := allowed["content.b1.data.body"]; leaked {
		t.Fatalf("unselected block field must not appear in allowed: %+v", allowed)
	}

	// Missing required field on selected block fails specifically on that block's path.
	ecMissing := schema.NewEvalContext(context.Background())
	ecMissing.State = map[string]any{
		"content": map[string]any{
			"b1": map[string]any{
				"type": "heading",
				"data": map[string]any{"text": ""},
			},
		},
	}
	_, errs = schema.ValidateAndCollectDehydratable(bp, ecMissing)
	if len(errs) != 1 || len(errs["content.b1.data.text"]) == 0 {
		t.Fatalf("expected validation error only on content.b1.data.text, got %+v", errs)
	}

	// Reactive patch inside a selected BuilderField block propagates StatePatch.
	patchResp, err := schema.EvaluatePatch(bp, schema.NewEvalContext(context.Background()), wire.SchemaEvalRequest{
		WireVersion:  wire.Version,
		ContextToken: "tok",
		Revision:     2,
		TriggerPath:  "content.b1.data.text",
		TriggerEvent: "change",
		PrevState: map[string]any{
			"content": map[string]any{
				"b1": map[string]any{"type": "heading", "data": map[string]any{"text": "Old Title", "slug": "old-title"}},
			},
		},
		State: map[string]any{
			"content": map[string]any{
				"b1": map[string]any{"type": "heading", "data": map[string]any{"text": "New Title", "slug": "old-title"}},
			},
		},
	})
	if err != nil {
		t.Fatalf("EvaluatePatch builder: %v", err)
	}
	if patchResp.StatePatch["content.b1.data.slug"] != "new-title" {
		t.Fatalf("expected content.b1.data.slug=new-title, got %+v", patchResp.StatePatch)
	}
}

type repeatableInvoiceLine struct {
	SKU            string      `json:"sku"`
	UnitPriceCents int         `filago:"unit_price_cents"`
	Status         orderStatus `json:"status"`
	Shipped        bool        `json:"shipped"`
	Note           string
}

func TestRepeatableEntryEvaluationAndFormatting(t *testing.T) {
	t.Parallel()

	bp := schema.NewBlueprint(
		schema.RepeatableEntry("lines",
			schema.TextEntry("sku"),
			schema.TextEntry("unit_price_cents").Money("$", 100),
			schema.TextEntry("status").Badge(),
			schema.IconEntry("shipped").Boolean(),
			schema.TextEntry("note").FormatStateUsing(func(ec *schema.EvalContext, val any) string {
				return fmt.Sprintf("%v [%v]", val, ec.Get("../currency"))
			}),
		),
	)

	// 1. Typed Go struct slice with json/filago/snake_case extraction and parent context.
	ecStruct := schema.NewEvalContext(context.Background())
	ecStruct.State = map[string]any{
		"currency": "USD",
		"lines": []repeatableInvoiceLine{
			{SKU: "PRO-1", UnitPriceCents: 2500, Status: orderStatus("paid"), Shipped: true, Note: "Priority"},
			{SKU: "PRO-2", UnitPriceCents: 1250, Status: orderStatus("pending"), Shipped: false, Note: "Standard"},
		},
	}
	payload, err := schema.Evaluate(bp, ecStruct, "tok", 1)
	if err != nil {
		t.Fatalf("Evaluate struct slice: %v", err)
	}
	entry := payload.Nodes[0]
	if entry.Kind != "repeatable_entry" || len(entry.Children) != 2 {
		t.Fatalf("expected repeatable_entry with 2 items, got %+v", entry)
	}

	item0 := entry.Children[0]
	if item0.Kind != "repeatable_entry_item" || item0.Path != "lines.0" || len(item0.Children) != 5 {
		t.Fatalf("unexpected item0: %+v", item0)
	}
	if item0.Children[0].Path != "lines.0.sku" || item0.Children[0].Props["formatted"] != "PRO-1" {
		t.Fatalf("unexpected sku entry: %+v", item0.Children[0])
	}
	if item0.Children[1].Props["formatted"] != "$25.00" {
		t.Fatalf("expected $25.00, got %+v", item0.Children[1].Props)
	}
	if item0.Children[2].Props["formatted"] != "PAID" || item0.Children[2].Props["color"] != "success" {
		t.Fatalf("expected PAID/success badge, got %+v", item0.Children[2].Props)
	}
	if item0.Children[3].Props["icon"] != "heroicon-o-check-circle" {
		t.Fatalf("expected shipped check icon, got %+v", item0.Children[3].Props)
	}
	if item0.Children[4].Props["formatted"] != "Priority [USD]" {
		t.Fatalf("expected parent currency formatting, got %+v", item0.Children[4].Props)
	}

	item1 := entry.Children[1]
	if item1.Children[1].Props["formatted"] != "$12.50" ||
		item1.Children[2].Props["formatted"] != "PENDING" ||
		item1.Children[3].Props["icon"] != "heroicon-o-x-circle" {
		t.Fatalf("unexpected item1 formatted entries: %+v", item1.Children)
	}

	// 2. Map-keyed state preserves deterministic sorted keys and unique prefixed IDs.
	ecMap := schema.NewEvalContext(context.Background())
	ecMap.State = map[string]any{
		"currency": "EUR",
		"lines": map[string]any{
			"line_b": map[string]any{"sku": "B-2", "unit_price_cents": 500, "status": orderStatus("pending"), "shipped": false, "note": "Second"},
			"line_a": map[string]any{"sku": "A-1", "unit_price_cents": 990, "status": orderStatus("paid"), "shipped": true, "note": "First"},
		},
	}
	mapPayload, err := schema.Evaluate(bp, ecMap, "tok", 2)
	if err != nil {
		t.Fatalf("Evaluate map: %v", err)
	}
	mapItems := mapPayload.Nodes[0].Children
	if len(mapItems) != 2 || mapItems[0].Path != "lines.line_a" || mapItems[1].Path != "lines.line_b" {
		t.Fatalf("expected sorted map items line_a then line_b, got %+v", mapItems)
	}
	if mapItems[0].Children[0].ID == mapItems[1].Children[0].ID {
		t.Fatalf("expected unique child entry IDs across items, got %q", mapItems[0].Children[0].ID)
	}
	if mapItems[0].Children[1].Props["formatted"] != "$9.90" || mapItems[0].Children[4].Props["formatted"] != "First [EUR]" {
		t.Fatalf("unexpected map item0 formatted values: %+v", mapItems[0].Children)
	}
}

type shippingAddress struct {
	City       string `json:"city"`
	PostalCode string `json:"postal_code"`
}

type shippingOrderForm struct {
	Customer string          `json:"customer"`
	Shipping shippingAddress `json:"shipping"`
}

func TestSectionRelationshipPrefixAcrossEvaluateValidateDehydrate(t *testing.T) {
	t.Parallel()

	bp := schema.NewBlueprint(
		schema.TextInput("customer").Required(),
		schema.Section("Shipping",
			schema.TextInput("city").
				Required().
				Default("London").
				DehydrateStateUsing(func(_ *schema.EvalContext, v any) any {
					return strings.TrimSpace(fmt.Sprint(v))
				}),
			schema.TextInput("postal_code").
				Required().
				Live().
				AfterStateUpdated(func(ec *schema.EvalContext, _, newVal any) error {
					ec.Set("shipping.postal_code", strings.ToUpper(strings.TrimSpace(fmt.Sprint(newVal))))
					return nil
				}),
			schema.TextEntry("city"),
		).Relationship("shipping"),
		schema.Group("customer_group",
			schema.Section("Billing",
				schema.TextInput("tax_id").Required(),
			).Relationship("billing"),
		).Relationship("customer_meta"),
	)

	// Blueprint ReactiveByPath resolves relationship-prefixed paths.
	if _, ok := bp.ReactiveByPath("shipping.city"); !ok {
		t.Fatalf("expected bp.ReactiveByPath(\"shipping.city\") to resolve")
	}
	if _, ok := bp.ReactiveByPath("customer_meta.billing.tax_id"); !ok {
		t.Fatalf("expected nested relationship path customer_meta.billing.tax_id to resolve")
	}

	// 1. Evaluate prefixes child paths and hydrates defaults under shipping.city.
	ecEval := schema.NewEvalContext(context.Background())
	ecEval.State = map[string]any{"customer": "Acme Corp"}
	payload, err := schema.Evaluate(bp, ecEval, "tok", 1)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	secChildren := payload.Nodes[1].Children
	if secChildren[0].Path != "shipping.city" || secChildren[1].Path != "shipping.postal_code" || secChildren[2].Path != "shipping.city" {
		t.Fatalf("expected shipping.* child paths, got %+v", secChildren)
	}
	if secChildren[2].Props["formatted"] != "London" {
		t.Fatalf("expected hydrated default London in TextEntry, got %+v", secChildren[2].Props)
	}
	nestedTaxNode := payload.Nodes[2].Children[0].Children[0]
	if nestedTaxNode.Path != "customer_meta.billing.tax_id" {
		t.Fatalf("expected nested relationship path customer_meta.billing.tax_id, got %q", nestedTaxNode.Path)
	}

	// 2. Reactive EvaluatePatch triggers AfterStateUpdated on relationship-prefixed field.
	patchResp, err := schema.EvaluatePatch(bp, schema.NewEvalContext(context.Background()), wire.SchemaEvalRequest{
		WireVersion:  wire.Version,
		ContextToken: "tok",
		Revision:     2,
		TriggerPath:  "shipping.postal_code",
		TriggerEvent: "change",
		PrevState: map[string]any{
			"shipping": map[string]any{"city": "London", "postal_code": ""},
		},
		State: map[string]any{
			"shipping": map[string]any{"city": "London", "postal_code": " sw1a 1aa "},
		},
	})
	if err != nil {
		t.Fatalf("EvaluatePatch: %v", err)
	}
	if patchResp.StatePatch["shipping.postal_code"] != "SW1A 1AA" {
		t.Fatalf("expected StatePatch shipping.postal_code=SW1A 1AA, got %+v", patchResp.StatePatch)
	}

	// 3. Validate reports errors under prefixed paths.
	ecMissing := schema.NewEvalContext(context.Background())
	ecMissing.State = map[string]any{
		"customer": "Acme Corp",
		"shipping": map[string]any{"city": "London", "postal_code": ""},
	}
	_, errs := schema.ValidateAndCollectDehydratable(bp, ecMissing)
	if len(errs["shipping.postal_code"]) == 0 || len(errs["customer_meta.billing.tax_id"]) == 0 {
		t.Fatalf("expected prefixed validation errors, got %+v", errs)
	}

	// 4. Valid submit collects prefixed allowed paths, runs DehydrateStateUsing, and dehydrates into Go struct.
	ecValid := schema.NewEvalContext(context.Background())
	ecValid.State = map[string]any{
		"customer": "Acme Corp",
		"shipping": map[string]any{"city": "  Manchester  ", "postal_code": "M1 1AE"},
		"customer_meta": map[string]any{
			"billing": map[string]any{"tax_id": "GB12345"},
		},
	}
	allowed, errs := schema.ValidateAndCollectDehydratable(bp, ecValid)
	if len(errs) != 0 {
		t.Fatalf("unexpected validation errors: %+v", errs)
	}
	for _, p := range []string{"customer", "shipping.city", "shipping.postal_code", "customer_meta.billing.tax_id"} {
		if _, ok := allowed[p]; !ok {
			t.Fatalf("expected %q in allowed paths: %+v", p, allowed)
		}
	}
	if ecValid.Get("shipping.city") != "Manchester" {
		t.Fatalf("expected trimmed shipping.city, got %#v", ecValid.Get("shipping.city"))
	}

	var target shippingOrderForm
	accessor := data.CompileAccessor[shippingOrderForm]()
	if err := accessor.Dehydrate(ecValid.State, &target, allowed); err != nil {
		t.Fatalf("Dehydrate: %v", err)
	}
	if target.Customer != "Acme Corp" || target.Shipping.City != "Manchester" || target.Shipping.PostalCode != "M1 1AE" {
		t.Fatalf("unexpected dehydrated order struct: %+v", target)
	}
}

func TestNestedCommitUploadsPerFieldConstraintsInspectAndDeleteTemp(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{Config: laraveltest.Config()}, laraveltest.FakeDisk("local"))
	ctx := client.Context()
	disk := client.Disk("local")

	now := time.Now().UTC()
	clock := func() time.Time { return now }
	stager := schema.NewDiskUploadStager(
		disk.Disk,
		[]byte("nested-upload-secret-key"),
		schema.WithUploadMaxBytes(16*1024),
		schema.WithAllowedMIMEs("image/*", "application/pdf"),
		schema.WithPreviewBaseURL("/admin/_uploads/preview"),
		schema.WithUploadTTL(time.Hour),
		schema.WithUploadClock(clock),
	)

	// Stage valid small PDF, valid small PNG, and oversized 2 KiB PNG.
	pdfTok, _, err := stager.Stage(ctx, "usr_1", "contract.pdf", "application/pdf", strings.NewReader("%PDF-1.7 small"))
	if err != nil {
		t.Fatalf("Stage pdf: %v", err)
	}
	pngTok, _, err := stager.Stage(ctx, "usr_1", "thumb.png", "image/png", bytes.NewReader(testPNGBytes))
	if err != nil {
		t.Fatalf("Stage png: %v", err)
	}
	bigPNG := append(append([]byte(nil), testPNGBytes...), bytes.Repeat([]byte("A"), 2048)...)
	bigPNGTok, _, err := stager.Stage(ctx, "usr_1", "large.png", "image/png", bytes.NewReader(bigPNG))
	if err != nil {
		t.Fatalf("Stage large png: %v", err)
	}

	// Verify Inspect: owner succeeds, wrong owner/tampered/expired fail.
	meta, err := stager.Inspect("usr_1", pdfTok)
	if err != nil {
		t.Fatalf("Inspect owner: %v", err)
	}
	if meta.Name != "contract.pdf" || meta.MIME != "application/pdf" || !strings.HasPrefix(meta.PreviewURL, "/admin/_uploads/preview/up_") {
		t.Fatalf("unexpected Inspect FileMeta: %+v", meta)
	}
	if _, err := stager.Inspect("usr_2", pdfTok); !errors.Is(err, schema.ErrUploadOwnerMismatch) {
		t.Fatalf("expected ErrUploadOwnerMismatch on Inspect, got %v", err)
	}
	if _, err := stager.Inspect("usr_1", pdfTok+"tampered"); !errors.Is(err, schema.ErrUploadTokenInvalid) {
		t.Fatalf("expected ErrUploadTokenInvalid on Inspect, got %v", err)
	}

	// Verify expired token fails Inspect.
	expiredStager := schema.NewDiskUploadStager(
		disk.Disk,
		[]byte("nested-upload-secret-key"),
		schema.WithUploadClock(func() time.Time { return now.Add(2 * time.Hour) }),
	)
	if _, err := expiredStager.Inspect("usr_1", pdfTok); !errors.Is(err, schema.ErrUploadExpired) {
		t.Fatalf("expected ErrUploadExpired on Inspect, got %v", err)
	}

	// Verify DeleteTemp enforces ownership and deletes the temp object from disk.
	tempTok, _, err := stager.Stage(ctx, "usr_1", "temp.png", "image/png", bytes.NewReader(testPNGBytes))
	if err != nil {
		t.Fatalf("Stage temp: %v", err)
	}
	if err := stager.DeleteTemp(ctx, "usr_2", tempTok); !errors.Is(err, schema.ErrUploadOwnerMismatch) {
		t.Fatalf("expected ErrUploadOwnerMismatch on DeleteTemp, got %v", err)
	}
	if err := stager.DeleteTemp(ctx, "usr_1", tempTok); err != nil {
		t.Fatalf("DeleteTemp owner: %v", err)
	}
	if _, _, err := stager.Preview(ctx, "usr_1", tempTok); err == nil {
		t.Fatalf("expected Preview to fail after DeleteTemp removed file")
	}

	// Blueprint with nested Relationship section, Repeater, and BuilderField uploads,
	// each with strict per-field AcceptedFileTypes and MaxSizeKB constraints.
	bp := schema.NewBlueprint(
		schema.Section("Documents",
			schema.FileUpload("contract").
				Directory("contracts").
				AcceptedFileTypes("application/pdf").
				MaxSizeKB(1),
		).Relationship("documents"),
		schema.Repeater("attachments",
			schema.FileUpload("photo").
				Directory("photos").
				AcceptedFileTypes("image/png").
				MaxSizeKB(1),
		),
		schema.BuilderField("gallery",
			schema.BuilderBlock{
				Type:  "slide",
				Label: "Slide",
				Children: []schema.Node{
					schema.FileUpload("asset").
						Directory("slides").
						AcceptedFileTypes("image/png").
						MaxSizeKB(1),
				},
			},
		),
	)

	// Per-field AcceptedFileTypes & MaxSizeKB enforced during ValidateAndCollectDehydratable AND CommitUploads.
	badState := map[string]any{
		"documents": map[string]any{
			"contract": pngTok, // PNG uploaded to PDF-only field
		},
		"attachments": map[string]any{
			"a1": map[string]any{"photo": pdfTok},    // PDF uploaded to PNG-only field
			"a2": map[string]any{"photo": bigPNGTok}, // >1 KB PNG uploaded to MaxSizeKB(1) field
		},
	}
	ecBad := schema.NewEvalContext(ctx)
	ecBad.UserID = "usr_1"
	ecBad.UploadStager = stager
	ecBad.State = schema.CloneState(badState)

	_, valErrs := schema.ValidateAndCollectDehydratable(bp, ecBad)
	for _, key := range []string{"documents.contract", "attachments.a1.photo", "attachments.a2.photo"} {
		if len(valErrs[key]) == 0 {
			t.Fatalf("expected validation error for %q, got %+v", key, valErrs)
		}
	}

	_, commitErrs := schema.CommitUploads(ecBad, bp, badState)
	for _, key := range []string{"documents.contract", "attachments.a1.photo", "attachments.a2.photo"} {
		if len(commitErrs[key]) == 0 {
			t.Fatalf("expected CommitUploads error for %q, got %+v", key, commitErrs)
		}
	}
	// Rejected tokens must remain untouched (not replaced with committed paths).
	if badState["documents"].(map[string]any)["contract"] != pngTok {
		t.Fatalf("rejected token should not be overwritten")
	}

	// Stage one more valid PNG for the BuilderField block so all three targets commit cleanly.
	slideTok, _, err := stager.Stage(ctx, "usr_1", "slide.png", "image/png", bytes.NewReader(testPNGBytes))
	if err != nil {
		t.Fatalf("Stage slide png: %v", err)
	}

	goodState := map[string]any{
		"documents": map[string]any{
			"contract": pdfTok,
		},
		"attachments": map[string]any{
			"a1": map[string]any{"photo": pngTok},
		},
		"gallery": map[string]any{
			"g1": map[string]any{
				"type": "slide",
				"data": map[string]any{"asset": slideTok},
			},
		},
	}
	ecGood := schema.NewEvalContext(ctx)
	ecGood.UserID = "usr_1"
	ecGood.UploadStager = stager
	ecGood.State = schema.CloneState(goodState)
	if _, errs := schema.ValidateAndCollectDehydratable(bp, ecGood); len(errs) != 0 {
		t.Fatalf("unexpected validation errors on valid uploads: %+v", errs)
	}

	uploads, errs := schema.CommitUploads(ecGood, bp, goodState)
	uploads.Finish()
	if len(errs) != 0 {
		t.Fatalf("unexpected CommitUploads errors: %+v", errs)
	}

	contractPath, _ := goodState["documents"].(map[string]any)["contract"].(string)
	photoPath, _ := goodState["attachments"].(map[string]any)["a1"].(map[string]any)["photo"].(string)
	slidePath, _ := goodState["gallery"].(map[string]any)["g1"].(map[string]any)["data"].(map[string]any)["asset"].(string)

	if !strings.HasPrefix(contractPath, "contracts/") || !strings.HasSuffix(contractPath, ".pdf") {
		t.Fatalf("unexpected committed contract path: %q", contractPath)
	}
	if !strings.HasPrefix(photoPath, "photos/") || !strings.HasSuffix(photoPath, ".png") {
		t.Fatalf("unexpected committed photo path: %q", photoPath)
	}
	if !strings.HasPrefix(slidePath, "slides/") || !strings.HasSuffix(slidePath, ".png") {
		t.Fatalf("unexpected committed slide path: %q", slidePath)
	}
	disk.AssertExists(contractPath)
	disk.AssertExists(photoPath)
	disk.AssertExists(slidePath)
}

func TestValidateWizardStepByID(t *testing.T) {
	t.Parallel()

	bp := schema.NewBlueprint(
		schema.Section("Checkout",
			schema.Wizard("checkout",
				schema.WizardStep("Account",
					schema.TextInput("email").Email().Required(),
				),
				schema.WizardStep("Shipping",
					schema.TextInput("city").Required(),
				),
				schema.WizardStep("Review",
					schema.TextInput("coupon_code").Required(),
				),
			),
		).Relationship("order"),
		// Second wizard with same slug gets deduplicated ID "wizard_checkout_2".
		schema.Wizard("checkout",
			schema.WizardStep("Extra",
				schema.TextInput("extra_note").Required(),
			),
		),
	)

	// Step 0 fails ONLY on order.email (does not validate step 1 or step 2).
	ec := schema.NewEvalContext(context.Background())
	ec.State = map[string]any{
		"order": map[string]any{
			"email":       "invalid-email",
			"city":        "",
			"coupon_code": "",
		},
	}
	step0Errs := schema.ValidateWizardStepByID(bp, "wizard_checkout", 0, ec)
	if len(step0Errs) != 1 || len(step0Errs["order.email"]) == 0 {
		t.Fatalf("expected error only on order.email for step 0, got %+v", step0Errs)
	}

	// Valid step 0 passes even while steps 1 and 2 remain empty.
	ec.Set("order.email", "buyer@example.com")
	if errs := schema.ValidateWizardStepByID(bp, "wizard_checkout", 0, ec); len(errs) != 0 {
		t.Fatalf("expected valid step 0 to pass, got %+v", errs)
	}

	// Step 1 validates ONLY order.city.
	step1Errs := schema.ValidateWizardStepByID(bp, "wizard_checkout", 1, ec)
	if len(step1Errs) != 1 || len(step1Errs["order.city"]) == 0 {
		t.Fatalf("expected error only on order.city for step 1, got %+v", step1Errs)
	}
	ec.Set("order.city", "Bristol")
	if errs := schema.ValidateWizardStepByID(bp, "wizard_checkout", 1, ec); len(errs) != 0 {
		t.Fatalf("expected valid step 1 to pass, got %+v", errs)
	}

	// Deduplicated second wizard is validated independently by wizard_checkout_2.
	wiz2Errs := schema.ValidateWizardStepByID(bp, "wizard_checkout_2", 0, ec)
	if len(wiz2Errs) != 1 || len(wiz2Errs["extra_note"]) == 0 {
		t.Fatalf("expected error only on extra_note for wizard_checkout_2, got %+v", wiz2Errs)
	}

	// Edge cases: nil blueprint, unknown ID, negative or out-of-range step index.
	if errs := schema.ValidateWizardStepByID(nil, "wizard_checkout", 0, ec); len(errs) != 0 {
		t.Fatalf("nil blueprint should return empty errors, got %+v", errs)
	}
	if errs := schema.ValidateWizardStepByID(bp, "wizard_missing", 0, ec); len(errs) != 0 {
		t.Fatalf("unknown wizard should return empty errors, got %+v", errs)
	}
	if errs := schema.ValidateWizardStepByID(bp, "wizard_checkout", -1, ec); len(errs) != 0 {
		t.Fatalf("negative step index should return empty errors, got %+v", errs)
	}
	if errs := schema.ValidateWizardStepByID(bp, "wizard_checkout", 99, ec); len(errs) != 0 {
		t.Fatalf("out-of-range step index should return empty errors, got %+v", errs)
	}
}

func TestValidationRulesComprehensive(t *testing.T) {
	t.Parallel()

	checkField := func(t *testing.T, field *schema.Field, state map[string]any, wantErr bool) {
		t.Helper()
		bp := schema.NewBlueprint(field)
		ec := schema.NewEvalContext(context.Background())
		ec.State = schema.CloneState(state)
		_, errs := schema.ValidateAndCollectDehydratable(bp, ec)
		gotErr := len(errs[field.Path()]) > 0
		if gotErr != wantErr {
			t.Fatalf("field %q state=%+v: wantErr=%v gotErr=%v errs=%+v", field.Path(), state, wantErr, gotErr, errs)
		}
	}

	t.Run("Confirmed", func(t *testing.T) {
		t.Parallel()
		f := schema.TextInput("password").Rules(schema.Confirmed())
		checkField(t, f, map[string]any{"password": "secret", "password_confirmation": "secret"}, false)
		checkField(t, f, map[string]any{"password": "secret", "password_confirmation": "other"}, true)
		checkField(t, f, map[string]any{"password": "secret"}, true)

		fExplicit := schema.TextInput("pin").Rules(schema.Confirmed("pin_repeat"))
		checkField(t, fExplicit, map[string]any{"pin": "1234", "pin_repeat": "1234"}, false)
		checkField(t, fExplicit, map[string]any{"pin": "1234", "pin_repeat": "9999"}, true)

		// Confirmed inside a Relationship-prefixed section checks "<rel>.<path>_confirmation".
		relBP := schema.NewBlueprint(
			schema.Section("Auth", schema.TextInput("password").Rules(schema.Confirmed())).Relationship("auth"),
		)
		ecRel := schema.NewEvalContext(context.Background())
		ecRel.State = map[string]any{"auth": map[string]any{"password": "abc", "password_confirmation": "abc"}}
		if _, errs := schema.ValidateAndCollectDehydratable(relBP, ecRel); len(errs) != 0 {
			t.Fatalf("expected relationship Confirmed to pass, got %+v", errs)
		}
		ecRel.Set("auth.password_confirmation", "xyz")
		if _, errs := schema.ValidateAndCollectDehydratable(relBP, ecRel); len(errs["auth.password"]) == 0 {
			t.Fatalf("expected relationship Confirmed mismatch error, got %+v", errs)
		}
	})

	t.Run("Same and Different", func(t *testing.T) {
		t.Parallel()
		fSame := schema.TextInput("confirm_email").Rules(schema.Same("email"))
		checkField(t, fSame, map[string]any{"email": "a@b.com", "confirm_email": "a@b.com"}, false)
		checkField(t, fSame, map[string]any{"email": "a@b.com", "confirm_email": "c@d.com"}, true)

		fDiff := schema.TextInput("new_password").Rules(schema.Different("old_password"))
		checkField(t, fDiff, map[string]any{"old_password": "old", "new_password": "new"}, false)
		checkField(t, fDiff, map[string]any{"old_password": "same", "new_password": "same"}, true)
	})

	t.Run("RequiredIf RequiredUnless RequiredWith RequiredWithout", func(t *testing.T) {
		t.Parallel()
		fIf := schema.TextInput("vat_id").Rules(schema.RequiredIf("account_type", "business"))
		checkField(t, fIf, map[string]any{"account_type": "personal", "vat_id": ""}, false)
		checkField(t, fIf, map[string]any{"account_type": "business", "vat_id": ""}, true)
		checkField(t, fIf, map[string]any{"account_type": "business", "vat_id": "GB123"}, false)

		fUnless := schema.TextInput("reason").Rules(schema.RequiredUnless("status", "approved"))
		checkField(t, fUnless, map[string]any{"status": "approved", "reason": ""}, false)
		checkField(t, fUnless, map[string]any{"status": "rejected", "reason": ""}, true)
		checkField(t, fUnless, map[string]any{"status": "rejected", "reason": "Incomplete"}, false)

		fWith := schema.TextInput("cvv").Rules(schema.RequiredWith("card_number", "expiry"))
		checkField(t, fWith, map[string]any{"card_number": "", "expiry": "", "cvv": ""}, false)
		checkField(t, fWith, map[string]any{"card_number": "4111", "expiry": "", "cvv": ""}, true)
		checkField(t, fWith, map[string]any{"card_number": "4111", "expiry": "", "cvv": "123"}, false)

		fWithout := schema.TextInput("phone").Rules(schema.RequiredWithout("email", "backup_email"))
		checkField(t, fWithout, map[string]any{"email": "a@b.com", "backup_email": "b@b.com", "phone": ""}, false)
		checkField(t, fWithout, map[string]any{"email": "a@b.com", "backup_email": "", "phone": ""}, true)
		checkField(t, fWithout, map[string]any{"email": "a@b.com", "backup_email": "", "phone": "555-0100"}, false)
	})

	t.Run("After AfterOrEqual Before BeforeOrEqual", func(t *testing.T) {
		t.Parallel()
		fAfter := schema.DatePicker("end_date").Rules(schema.After("start_date"))
		checkField(t, fAfter, map[string]any{"start_date": "2026-05-10", "end_date": "2026-05-11"}, false)
		checkField(t, fAfter, map[string]any{"start_date": "2026-05-10", "end_date": "2026-05-10"}, true)
		checkField(t, fAfter, map[string]any{"start_date": "2026-05-10", "end_date": "2026-05-09"}, true)
		checkField(t, fAfter, map[string]any{"start_date": "2026-05-10", "end_date": "not-a-date"}, true)

		fAfterEq := schema.DatePicker("end_date").Rules(schema.AfterOrEqual("2026-05-10"))
		checkField(t, fAfterEq, map[string]any{"end_date": "2026-05-10"}, false)
		checkField(t, fAfterEq, map[string]any{"end_date": "2026-05-11"}, false)
		checkField(t, fAfterEq, map[string]any{"end_date": "2026-05-09"}, true)

		fBefore := schema.DatePicker("start_date").Rules(schema.Before("end_date"))
		checkField(t, fBefore, map[string]any{"start_date": "2026-05-09", "end_date": "2026-05-10"}, false)
		checkField(t, fBefore, map[string]any{"start_date": "2026-05-10", "end_date": "2026-05-10"}, true)
		checkField(t, fBefore, map[string]any{"start_date": "2026-05-11", "end_date": "2026-05-10"}, true)

		fBeforeEq := schema.DatePicker("start_date").Rules(schema.BeforeOrEqual("2026-05-10"))
		checkField(t, fBeforeEq, map[string]any{"start_date": "2026-05-10"}, false)
		checkField(t, fBeforeEq, map[string]any{"start_date": "2026-05-09"}, false)
		checkField(t, fBeforeEq, map[string]any{"start_date": "2026-05-11"}, true)

		// Relative keywords ("yesterday" / "tomorrow") resolve dynamically.
		today := time.Now().UTC().Format("2006-01-02")
		checkField(t, schema.DatePicker("d").Rules(schema.After("yesterday")), map[string]any{"d": today}, false)
		checkField(t, schema.DatePicker("d").Rules(schema.Before("tomorrow")), map[string]any{"d": today}, false)
	})

	t.Run("Between Integer Boolean Alpha AlphaNum UUID IP JSON StartsWith EndsWith NotIn", func(t *testing.T) {
		t.Parallel()
		fBetween := schema.TextInput("score").Rules(schema.Between(10, 20))
		checkField(t, fBetween, map[string]any{"score": 10}, false)
		checkField(t, fBetween, map[string]any{"score": "15.5"}, false)
		checkField(t, fBetween, map[string]any{"score": 20}, false)
		checkField(t, fBetween, map[string]any{"score": 9.9}, true)
		checkField(t, fBetween, map[string]any{"score": 21}, true)

		fInt := schema.TextInput("count").Rules(schema.Integer())
		checkField(t, fInt, map[string]any{"count": 42}, false)
		checkField(t, fInt, map[string]any{"count": float64(7)}, false)
		checkField(t, fInt, map[string]any{"count": "-12"}, false)
		checkField(t, fInt, map[string]any{"count": 3.14}, true)
		checkField(t, fInt, map[string]any{"count": "12.5"}, true)

		fBool := schema.TextInput("flag").Rules(schema.Boolean())
		checkField(t, fBool, map[string]any{"flag": true}, false)
		checkField(t, fBool, map[string]any{"flag": false}, false)
		checkField(t, fBool, map[string]any{"flag": 1}, false)
		checkField(t, fBool, map[string]any{"flag": "false"}, false)
		checkField(t, fBool, map[string]any{"flag": "yes"}, true)
		checkField(t, fBool, map[string]any{"flag": 2}, true)

		fAlpha := schema.TextInput("first_name").Rules(schema.Alpha())
		checkField(t, fAlpha, map[string]any{"first_name": "Éclair"}, false)
		checkField(t, fAlpha, map[string]any{"first_name": "Filago2"}, true)
		checkField(t, fAlpha, map[string]any{"first_name": "two words"}, true)

		fAlphaNum := schema.TextInput("code").Rules(schema.AlphaNum())
		checkField(t, fAlphaNum, map[string]any{"code": "Filago2026"}, false)
		checkField(t, fAlphaNum, map[string]any{"code": "filago_2026"}, true)

		fUUID := schema.TextInput("ref_id").Rules(schema.UUID())
		checkField(t, fUUID, map[string]any{"ref_id": "550e8400-e29b-41d4-a716-446655440000"}, false)
		checkField(t, fUUID, map[string]any{"ref_id": "not-a-uuid"}, true)

		fIP := schema.TextInput("host").Rules(schema.IP())
		checkField(t, fIP, map[string]any{"host": "192.168.1.10"}, false)
		checkField(t, fIP, map[string]any{"host": "2001:db8::1"}, false)
		checkField(t, fIP, map[string]any{"host": "999.0.0.1"}, true)

		fJSON := schema.Textarea("meta").Rules(schema.JSON())
		checkField(t, fJSON, map[string]any{"meta": `{"ok":true}`}, false)
		checkField(t, fJSON, map[string]any{"meta": []byte(`[1,2,3]`)}, false)
		checkField(t, fJSON, map[string]any{"meta": `{invalid`}, true)
		checkField(t, fJSON, map[string]any{"meta": 42}, true)

		fStarts := schema.TextInput("endpoint").Rules(schema.StartsWith("http://", "https://"))
		checkField(t, fStarts, map[string]any{"endpoint": "https://filago.dev"}, false)
		checkField(t, fStarts, map[string]any{"endpoint": "ftp://filago.dev"}, true)

		fEnds := schema.TextInput("filename").Rules(schema.EndsWith(".pdf", ".csv"))
		checkField(t, fEnds, map[string]any{"filename": "export.csv"}, false)
		checkField(t, fEnds, map[string]any{"filename": "export.exe"}, true)

		fNotIn := schema.TextInput("username").Rules(schema.NotIn("root", "admin"))
		checkField(t, fNotIn, map[string]any{"username": "alice"}, false)
		checkField(t, fNotIn, map[string]any{"username": "admin"}, true)
	})

	t.Run("Distinct on slices and repeater siblings", func(t *testing.T) {
		t.Parallel()
		fTags := schema.TagsInput("tags").Rules(schema.Distinct())
		checkField(t, fTags, map[string]any{"tags": []string{"go", "react", "inertia"}}, false)
		checkField(t, fTags, map[string]any{"tags": []string{"go", "react", "go"}}, true)

		repBP := schema.NewBlueprint(
			schema.Repeater("items",
				schema.TextInput("sku").Rules(schema.Distinct()),
			),
		)
		ecUnique := schema.NewEvalContext(context.Background())
		ecUnique.State = map[string]any{
			"items": map[string]any{
				"k1": map[string]any{"sku": "SKU-1"},
				"k2": map[string]any{"sku": "SKU-2"},
			},
		}
		if _, errs := schema.ValidateAndCollectDehydratable(repBP, ecUnique); len(errs) != 0 {
			t.Fatalf("expected unique repeater SKUs to pass, got %+v", errs)
		}

		ecDup := schema.NewEvalContext(context.Background())
		ecDup.State = map[string]any{
			"items": map[string]any{
				"k1": map[string]any{"sku": "SKU-1"},
				"k2": map[string]any{"sku": "SKU-1"},
				"k3": map[string]any{"sku": "SKU-3"},
			},
		}
		_, dupErrs := schema.ValidateAndCollectDehydratable(repBP, ecDup)
		if len(dupErrs["items.k1.sku"]) == 0 || len(dupErrs["items.k2.sku"]) == 0 || len(dupErrs["items.k3.sku"]) != 0 {
			t.Fatalf("expected duplicate errors on k1 and k2 only, got %+v", dupErrs)
		}
	})
}

type orderedLine struct {
	Name string `json:"name"`
}

func TestRepeaterKeepsSliceOrder(t *testing.T) {
	t.Parallel()

	bp := schema.NewBlueprint(schema.Repeater("lines", schema.TextInput("name")))
	lines := make([]orderedLine, 30)
	for i := range lines {
		lines[i].Name = fmt.Sprintf("line %02d", i)
	}
	ec := schema.NewEvalContext(context.Background())
	ec.State = map[string]any{"lines": lines}
	payload, err := schema.Evaluate(bp, ec, "tok", 1)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	items := payload.State["lines"].(map[string]any)
	for i, item := range payload.Nodes[0].Children {
		key := item.Props["item_key"].(string)
		if got := items[key].(map[string]any)["name"]; got != lines[i].Name {
			t.Fatalf("item %d is %v, want %s", i, got, lines[i].Name)
		}
	}
}

func TestEvaluatePatchRemovesDroppedProps(t *testing.T) {
	t.Parallel()

	bp := schema.NewBlueprint(
		schema.TextInput("status").Live(),
		schema.TextEntry("summary").TooltipFn(func(ec *schema.EvalContext, _ any) string {
			if ec.Get("status") == "draft" {
				return "Not published"
			}
			return ""
		}),
	)
	resp, err := schema.EvaluatePatch(bp, schema.NewEvalContext(context.Background()), wire.SchemaEvalRequest{
		Revision:     2,
		TriggerPath:  "status",
		TriggerEvent: "change",
		PrevState:    map[string]any{"status": "draft", "summary": "x"},
		State:        map[string]any{"status": "live", "summary": "x"},
	})
	if err != nil {
		t.Fatalf("EvaluatePatch: %v", err)
	}
	for _, patch := range resp.NodePatches {
		if value, sent := patch.PropsPatch["tooltip"]; sent && value == nil {
			return
		}
	}
	t.Fatalf("expected a patch that clears the tooltip, got %+v", resp.NodePatches)
}

func TestRepeatableEntryItemsKeepPanelServices(t *testing.T) {
	t.Parallel()

	bp := schema.NewBlueprint(schema.RepeatableEntry("lines",
		schema.TextEntry("name").FormatStateUsing(func(ec *schema.EvalContext, _ any) string {
			return ec.T("greeting", "hello", nil)
		}),
	))
	ec := schema.NewEvalContext(context.Background())
	ec.Translate = func(string, string, map[string]any) string { return "bonjour" }
	ec.State = map[string]any{"lines": []orderedLine{{Name: "a"}}}
	payload, err := schema.Evaluate(bp, ec, "tok", 1)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if got := payload.Nodes[0].Children[0].Children[0].Props["formatted"]; got != "bonjour" {
		t.Fatalf("got %v, want the translated text", got)
	}
}

func TestDateTimeEntryAcceptsPointersAndPlainDates(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 12, 26, 9, 30, 0, 0, time.UTC)
	var missing *time.Time
	for _, tc := range []struct {
		value any
		want  string
	}{
		{&at, "26 Dec 2026 09:30"},
		{at, "26 Dec 2026 09:30"},
		{"2026-12-26 09:30:00", "26 Dec 2026 09:30"},
		{"soon", "soon"},
		{missing, ""},
	} {
		ec := schema.NewEvalContext(context.Background())
		ec.State = map[string]any{"at": tc.value}
		payload, err := schema.Evaluate(schema.NewBlueprint(schema.TextEntry("at").DateTime("")), ec, "tok", 1)
		if err != nil {
			t.Fatalf("Evaluate: %v", err)
		}
		if got, _ := payload.Nodes[0].Props["formatted"].(string); got != tc.want {
			t.Errorf("DateTime(%v) = %q, want %q", tc.value, got, tc.want)
		}
	}
}

func TestSanitizeHTMLHardensBlankTargetLinks(t *testing.T) {
	t.Parallel()

	got := schema.SanitizeHTML(`<a href="https://example.com" rel="author" target="_blank">x</a>`)
	if !strings.Contains(got, `rel="author noopener noreferrer"`) {
		t.Fatalf("expected noopener and noreferrer to be added, got %s", got)
	}
}
