package schema_test

import (
	"bytes"
	"context"
	"errors"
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
	}, prevState)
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

	// Abandoned file is pruned by PruneExpired when clock advances.
	if _, _, err := stager.Stage(ctx, "usr_1", "orphan.png", "image/png", strings.NewReader("PNG")); err != nil {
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
	if errs := schema.CommitUploads(context.Background(), bp, stager, "usr_7", state); len(errs) != 0 {
		t.Fatalf("unexpected commit errors: %+v", errs)
	}
	if state["avatar"] != "avatars/up_staged.token" {
		t.Fatalf("expected committed path, got %#v", state["avatar"])
	}
	if len(stager.committed) != 1 || stager.committed[0] != "usr_7|public|avatars|up_staged.token" {
		t.Fatalf("unexpected commit call: %+v", stager.committed)
	}
}
