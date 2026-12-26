package action_test

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/broadcasttest"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/queuetest"

	"github.com/itbm-labs/filago/action"
	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/notify"
	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/security"
	"github.com/itbm-labs/filago/wire"
)

func TestStackedActionMountAndSubmitPatchesParentModal(t *testing.T) {
	t.Parallel()

	signer := security.MustHMACSigner([]byte("test-action-secret-key"))

	createCustomer := action.New("createOption").
		WithLabel("Create Customer").
		WithModal(wire.ModalConfig{
			Heading:     "Create Customer",
			Description: "Adds a new customer and selects it immediately.",
			Width:       "lg",
			SubmitLabel: "Create",
			CancelLabel: "Cancel",
		}).
		WithSchema(schema.NewBlueprint(
			schema.TextInput("name").Label("Company Name").Required(),
			schema.TextInput("email").Email().Required(),
		)).
		WithRun(func(_ *schema.EvalContext, formData map[string]any) (action.Outcome, error) {
			name := formData["name"].(string)
			return action.Close().
				PatchParentState("customer_id", "cust_88").
				PatchParentNode("field_customer_id", wire.NodePatch{
					OptionsAppend: []wire.SelectOption{{Value: "cust_88", Label: name}},
				}).
				WithNotification(wire.Notification{
					ID:         "ntf_91",
					Status:     "success",
					Title:      "Customer created",
					DurationMS: 5000,
				}), nil
		})

	editOrder := action.EditAction().
		WithSchema(schema.NewBlueprint(
			schema.Select("customer_id").CreateOptionAction("Create customer"),
		)).
		RegisterSubAction("customer_id", createCustomer)

	reg := action.NewRegistry(editOrder)
	stack := []wire.MountFrame{
		{Action: "edit", RecordKey: "ord_104"},
		{Action: "createOption", ComponentPath: "customer_id"},
	}

	resolved, err := reg.Resolve(stack)
	if err != nil {
		t.Fatalf("Resolve stack: %v", err)
	}

	ec := schema.NewEvalContext(context.Background())
	baseClaims := security.ContextClaims{
		PanelID:   "admin",
		TenantID:  "org_42",
		UserID:    "usr_7",
		SessionID: "sess_1",
		Resource:  "orders",
	}

	mountRes := action.Mount(resolved, ec, signer, baseClaims, stack)
	if mountRes.Status != http.StatusOK || mountRes.Response.Operation != "edit.createOption" {
		t.Fatalf("unexpected mount result: %+v err=%v", mountRes, mountRes.Err)
	}
	if mountRes.Response.Schema == nil || len(mountRes.Response.Schema.Nodes) != 2 {
		t.Fatalf("expected hydrated 2-field schema on mount")
	}

	// Verify signed action_token enforces user + tenant + operation.
	claims, err := signer.Verify(mountRes.Response.ActionToken, "usr_7", "sess_1", "org_42")
	if err != nil || claims.Operation != "edit.createOption" || claims.RecordKey != "ord_104" {
		t.Fatalf("unexpected verified action token claims: %+v err=%v", claims, err)
	}

	// Invalid submission halts modal with 422 validation errors.
	badSubmit := action.Submit(resolved, schema.NewEvalContext(context.Background()), wire.ActionSubmitRequest{
		WireVersion: wire.Version,
		ActionToken: mountRes.Response.ActionToken,
		MountStack:  stack,
		State:       map[string]any{"name": "", "email": "not-an-email"},
	})
	if badSubmit.Status != http.StatusUnprocessableEntity || badSubmit.Response.Outcome.Type != "halt" {
		t.Fatalf("expected 422 halt on invalid submit, got %+v", badSubmit)
	}

	// Valid submission closes nested modal and patches parent Select field state & options.
	okSubmit := action.Submit(resolved, schema.NewEvalContext(context.Background()), wire.ActionSubmitRequest{
		WireVersion: wire.Version,
		ActionToken: mountRes.Response.ActionToken,
		MountStack:  stack,
		State:       map[string]any{"name": "Globex UK", "email": "billing@globex.co.uk"},
	})
	if okSubmit.Status != http.StatusOK || okSubmit.Response.Outcome.Type != "close" {
		t.Fatalf("expected 200 close outcome, got %+v err=%v", okSubmit, okSubmit.Err)
	}
	if okSubmit.Response.Outcome.ParentStatePatch["customer_id"] != "cust_88" {
		t.Fatalf("expected parent_state_patch customer_id=cust_88, got %+v", okSubmit.Response.Outcome)
	}
	appendOpts := okSubmit.Response.Outcome.ParentNodePatches["field_customer_id"].OptionsAppend
	if len(appendOpts) != 1 || appendOpts[0].Label != "Globex UK" {
		t.Fatalf("expected parent_node_patches options_append Globex UK, got %+v", appendOpts)
	}
}

func TestBulkActionChunkingAndHalt(t *testing.T) {
	t.Parallel()

	var chunks [][]string
	bulk := action.BulkDeleteAction(2, func(_ *schema.EvalContext, keys []string) error {
		cp := append([]string(nil), keys...)
		chunks = append(chunks, cp)
		return nil
	})

	res := action.Submit(bulk, schema.NewEvalContext(context.Background()), wire.ActionSubmitRequest{
		WireVersion:    wire.Version,
		MountStack:     []wire.MountFrame{{Action: "bulk_delete"}},
		BulkRecordKeys: []string{"1", "2", "3", "4", "5"},
	})
	if res.Status != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d err=%v", res.Status, res.Err)
	}
	if len(chunks) != 3 || len(chunks[0]) != 2 || len(chunks[1]) != 2 || len(chunks[2]) != 1 {
		t.Fatalf("expected chunk sizes [2,2,1], got %+v", chunks)
	}

	// Action.Halt() keeps modal open.
	halting := action.New("review").WithRun(func(_ *schema.EvalContext, _ map[string]any) (action.Outcome, error) {
		return action.Halt(), nil
	})
	hRes := action.Submit(halting, schema.NewEvalContext(context.Background()), wire.ActionSubmitRequest{
		MountStack: []wire.MountFrame{{Action: "review"}},
	})
	if hRes.Response.Outcome.Type != "halt" {
		t.Fatalf("expected halt outcome, got %+v", hRes.Response.Outcome)
	}
}

func TestStreamingCSVExportAndImport(t *testing.T) {
	t.Parallel()

	type customer struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		Email string `json:"email"`
	}

	repo := data.NewMemoryRepository(data.MemoryConfig[customer]{
		KeyOf: func(c customer) string { return c.ID },
	},
		customer{ID: "c1", Name: "Northwind", Email: "ops@northwind.test"},
		customer{ID: "c2", Name: "Globex", Email: "billing@globex.test"},
	)

	var buf bytes.Buffer
	var events []wire.JobProgressEvent
	evt, err := action.ExportCSV(
		context.Background(),
		"exp_test",
		"Customers CSV",
		repo,
		data.QuerySpec{PerPage: 1},
		[]action.ExportColumn[customer]{
			{Key: "id", Label: "ID"},
			{Key: "name", Label: "Name"},
			{Key: "email", Label: "Email"},
		},
		&buf,
		func(_ context.Context, e wire.JobProgressEvent) { events = append(events, e) },
	)
	if err != nil {
		t.Fatalf("ExportCSV: %v", err)
	}
	if evt.Status != "completed" || evt.ProcessedRows != 2 || evt.SuccessfulRows != 2 || len(events) < 2 {
		t.Fatalf("unexpected export event: %+v events=%d", evt, len(events))
	}

	// Re-import exported CSV plus one invalid row to verify partial row error tracking.
	csvData := buf.String() + "c3,,bad-email\n"
	var imported []map[string]string
	impRes, err := action.ImportCSV(
		context.Background(),
		"imp_test",
		"Import Customers",
		strings.NewReader(csvData),
		[]action.ImportColumn{
			{Key: "id", Label: "ID", Required: true},
			{Key: "name", Label: "Name", Required: true},
			{Key: "email", Label: "Email", Validate: func(v string) error {
				if !strings.Contains(v, "@") {
					return errors.New("invalid email")
				}
				return nil
			}},
		},
		func(_ context.Context, row map[string]string) error {
			imported = append(imported, row)
			return nil
		},
		nil,
	)
	if err != nil {
		t.Fatalf("ImportCSV: %v", err)
	}
	if impRes.Event.ProcessedRows != 2 || impRes.Event.SuccessfulRows != 2 || impRes.Event.FailedRows != 1 || len(impRes.Errors) != 1 {
		t.Fatalf("unexpected import result: %+v", impRes)
	}
	if impRes.Event.FailedRowsURL == nil || !strings.Contains(*impRes.Event.FailedRowsURL, "imp_test") {
		t.Fatalf("expected FailedRowsURL populated when failed rows exist, got %+v", impRes.Event.FailedRowsURL)
	}
	if len(imported) != 2 || imported[0]["name"] != "Northwind" {
		t.Fatalf("unexpected imported rows: %+v", imported)
	}
}

func TestHiddenActionCannotBeMounted(t *testing.T) {
	t.Parallel()

	signer := security.MustHMACSigner([]byte("hidden-action-secret"))
	act := action.New("hidden").WithVisible(func(*schema.EvalContext) bool { return false })
	stack := []wire.MountFrame{{Action: "hidden"}}
	res := action.Mount(act, schema.NewEvalContext(context.Background()), signer, security.ContextClaims{
		PanelID: "admin", UserID: "usr_1", SessionID: "sess_1",
	}, stack)
	if res.Status != http.StatusForbidden {
		t.Fatalf("expected hidden action mount to be forbidden, got %+v", res)
	}
}

func TestSubmitWithOptionsCommitUploadsAfterAuthAndValidation(t *testing.T) {
	t.Parallel()

	bp := schema.NewBlueprint(
		schema.TextInput("title").Required(),
		schema.FileUpload("attachment").Required(),
		schema.FileUpload("secret_upload").Hidden(),
	)

	commitCalls := 0
	var committedState map[string]any
	opts := action.SubmitOptions{
		CommitUploads: func(_ context.Context, _ *schema.Blueprint, state map[string]any) map[string][]string {
			commitCalls++
			committedState = schema.CloneState(state)
			if tok, ok := state["attachment"].(string); ok && strings.HasPrefix(tok, "up_") {
				state["attachment"] = "uploads/committed.csv"
			}
			return nil
		},
	}

	// 1. Hidden action MUST NOT invoke CommitUploads.
	hiddenAct := action.New("upload_hidden").WithSchema(bp).WithVisible(func(*schema.EvalContext) bool { return false })
	res := action.SubmitWithOptions(hiddenAct, schema.NewEvalContext(context.Background()), wire.ActionSubmitRequest{
		MountStack: []wire.MountFrame{{Action: "upload_hidden"}},
		State:      map[string]any{"title": "Doc", "attachment": "up_tok1"},
	}, opts)
	if res.Status != http.StatusForbidden || commitCalls != 0 {
		t.Fatalf("hidden action should be 403 and never commit uploads: status=%d calls=%d", res.Status, commitCalls)
	}

	// 2. Unauthorized action MUST NOT invoke CommitUploads.
	unauthAct := action.New("upload_unauth").WithSchema(bp).WithAuthorize(func(*schema.EvalContext) bool { return false })
	res = action.SubmitWithOptions(unauthAct, schema.NewEvalContext(context.Background()), wire.ActionSubmitRequest{
		MountStack: []wire.MountFrame{{Action: "upload_unauth"}},
		State:      map[string]any{"title": "Doc", "attachment": "up_tok1"},
	}, opts)
	if res.Status != http.StatusForbidden || commitCalls != 0 {
		t.Fatalf("unauthorized action should be 403 and never commit uploads: status=%d calls=%d", res.Status, commitCalls)
	}

	// 3. Disabled action MUST NOT invoke CommitUploads.
	disabledAct := action.New("upload_disabled").WithSchema(bp).WithDisabled(func(*schema.EvalContext) bool { return true })
	res = action.SubmitWithOptions(disabledAct, schema.NewEvalContext(context.Background()), wire.ActionSubmitRequest{
		MountStack: []wire.MountFrame{{Action: "upload_disabled"}},
		State:      map[string]any{"title": "Doc", "attachment": "up_tok1"},
	}, opts)
	if res.Status != http.StatusForbidden || commitCalls != 0 {
		t.Fatalf("disabled action should be 403 and never commit uploads: status=%d calls=%d", res.Status, commitCalls)
	}

	// 4. Schema validation failure MUST NOT invoke CommitUploads.
	var receivedForm map[string]any
	var receivedECVal any
	validAct := action.New("upload_doc").WithSchema(bp).WithRun(func(ec *schema.EvalContext, formData map[string]any) (action.Outcome, error) {
		receivedForm = formData
		receivedECVal = ec.Get("attachment")
		return action.Close(), nil
	})
	res = action.SubmitWithOptions(validAct, schema.NewEvalContext(context.Background()), wire.ActionSubmitRequest{
		MountStack: []wire.MountFrame{{Action: "upload_doc"}},
		State:      map[string]any{"title": "", "attachment": "up_tok1"},
	}, opts)
	if res.Status != http.StatusUnprocessableEntity || commitCalls != 0 {
		t.Fatalf("invalid form should be 422 and never commit uploads: status=%d calls=%d", res.Status, commitCalls)
	}

	// 5. CommitUploads failure halts submission with 422 errors.
	errRes := action.SubmitWithOptions(validAct, schema.NewEvalContext(context.Background()), wire.ActionSubmitRequest{
		MountStack: []wire.MountFrame{{Action: "upload_doc"}},
		State:      map[string]any{"title": "Doc", "attachment": "up_bad"},
	}, action.SubmitOptions{
		CommitUploads: func(_ context.Context, _ *schema.Blueprint, _ map[string]any) map[string][]string {
			return map[string][]string{"attachment": {"upload token expired"}}
		},
	})
	if errRes.Status != http.StatusUnprocessableEntity || errRes.Response == nil || len(errRes.Response.Errors["attachment"]) != 1 {
		t.Fatalf("expected 422 halt on CommitUploads error, got %+v", errRes)
	}

	// 6. Valid submission commits uploads after validation, strips hidden fields, and passes committed path to Run.
	okRes := action.SubmitWithOptions(validAct, schema.NewEvalContext(context.Background()), wire.ActionSubmitRequest{
		MountStack: []wire.MountFrame{{Action: "upload_doc"}},
		State:      map[string]any{"title": "Doc", "attachment": "up_tok1", "secret_upload": "up_sneaky"},
	}, opts)
	if okRes.Status != http.StatusOK || commitCalls != 1 {
		t.Fatalf("expected 200 OK with 1 commit call, got status=%d calls=%d err=%v", okRes.Status, commitCalls, okRes.Err)
	}
	if _, leaked := committedState["secret_upload"]; leaked {
		t.Fatalf("hidden upload field leaked into CommitUploads state: %+v", committedState)
	}
	if receivedForm["attachment"] != "uploads/committed.csv" || receivedECVal != "uploads/committed.csv" {
		t.Fatalf("expected committed path in formData and ec, got form=%v ec=%v", receivedForm["attachment"], receivedECVal)
	}
}

func TestSubmitWithOptionsSelectAllBulkChunking(t *testing.T) {
	t.Parallel()

	var chunks [][]string
	bulk := action.BulkDeleteAction(3, func(_ *schema.EvalContext, keys []string) error {
		chunks = append(chunks, append([]string(nil), keys...))
		return nil
	})

	var capturedQuery *wire.TableQueryState
	res := action.SubmitWithOptions(bulk, schema.NewEvalContext(context.Background()), wire.ActionSubmitRequest{
		WireVersion:    wire.Version,
		MountStack:     []wire.MountFrame{{Action: "bulk_delete"}},
		BulkRecordKeys: []string{"page1_only"},
		SelectAll:      true,
		TableQuery: &wire.TableQueryState{
			Search: "acme",
			Tab:    "active",
		},
	}, action.SubmitOptions{
		ResolveBulkKeys: func(_ context.Context, query *wire.TableQueryState) ([]string, error) {
			capturedQuery = query
			return []string{"k1", "k2", "k3", "k4", "k5", "k6", "k7"}, nil
		},
	})
	if res.Status != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d err=%v", res.Status, res.Err)
	}
	if capturedQuery == nil || capturedQuery.Search != "acme" || capturedQuery.Tab != "active" {
		t.Fatalf("expected TableQuery forwarded to ResolveBulkKeys, got %+v", capturedQuery)
	}
	if len(chunks) != 3 || len(chunks[0]) != 3 || len(chunks[1]) != 3 || len(chunks[2]) != 1 {
		t.Fatalf("expected chunks [3,3,1] across all pages, got %+v", chunks)
	}
	if chunks[0][0] != "k1" || chunks[2][0] != "k7" {
		t.Fatalf("unexpected chunk contents: %+v", chunks)
	}

	// ResolveBulkKeys error fails with 422 and never runs chunks.
	chunks = nil
	failRes := action.SubmitWithOptions(bulk, schema.NewEvalContext(context.Background()), wire.ActionSubmitRequest{
		MountStack: []wire.MountFrame{{Action: "bulk_delete"}},
		SelectAll:  true,
	}, action.SubmitOptions{
		ResolveBulkKeys: func(context.Context, *wire.TableQueryState) ([]string, error) {
			return nil, errors.New("query failed")
		},
	})
	if failRes.Status != http.StatusUnprocessableEntity || len(chunks) != 0 {
		t.Fatalf("expected 422 on ResolveBulkKeys error, got status=%d chunks=%v", failRes.Status, chunks)
	}
}

func TestActionBuildersDescriptorModalConfigAndPasswordConfirmation(t *testing.T) {
	t.Parallel()

	signer := security.MustHMACSigner([]byte("builder-test-secret"))
	extra := wire.ActionDescriptor{Name: "help", Label: "Learn more", URL: "/docs/purge"}

	act := action.New("purge_archive").
		WithLabel("Purge Archive").
		WithDisabled(func(ec *schema.EvalContext) bool {
			return ec != nil && ec.RecordKey == "locked"
		}).
		WithBadge(func(*schema.EvalContext) string { return "12" }).
		WithBadgeColor("danger").
		WithModalIcon("heroicon-o-exclamation-triangle", "danger").
		WithStickyModalHeader().
		WithStickyModalFooter().
		WithExtraModalFooterActions(extra).
		WithSchema(schema.NewBlueprint(schema.TextInput("reason").Required())).
		RequiresPasswordConfirmation()

	ec := schema.NewEvalContext(context.Background())
	ec.RecordKey = "locked"
	desc, ok := act.Descriptor(ec)
	if !ok {
		t.Fatalf("expected descriptor to be visible")
	}
	if !desc.Disabled || desc.Badge != "12" || desc.BadgeColor != "danger" {
		t.Fatalf("unexpected descriptor fields: %+v", desc)
	}

	// Disabled action cannot be mounted.
	lockedMount := action.Mount(act, ec, signer, security.ContextClaims{PanelID: "admin", UserID: "u1", SessionID: "s1"}, []wire.MountFrame{{Action: "purge_archive", RecordKey: "locked"}})
	if lockedMount.Status != http.StatusForbidden {
		t.Fatalf("expected disabled action mount to return 403, got %+v", lockedMount)
	}

	// Enabled action mounts with full ModalConfig + current_password field.
	ecOpen := schema.NewEvalContext(context.Background())
	mountRes := action.Mount(act, ecOpen, signer, security.ContextClaims{PanelID: "admin", UserID: "u1", SessionID: "s1"}, []wire.MountFrame{{Action: "purge_archive", RecordKey: "rec_1"}})
	if mountRes.Status != http.StatusOK {
		t.Fatalf("Mount failed: %+v err=%v", mountRes, mountRes.Err)
	}
	m := mountRes.Response.Modal
	if m.Icon != "heroicon-o-exclamation-triangle" || m.IconColor != "danger" {
		t.Fatalf("expected modal icon/color propagated, got %+v", m)
	}
	if !m.StickyHeader || !m.StickyFooter {
		t.Fatalf("expected sticky header/footer true, got %+v", m)
	}
	if len(m.ExtraFooterActions) != 1 || m.ExtraFooterActions[0].Name != "help" {
		t.Fatalf("expected extra footer actions propagated, got %+v", m.ExtraFooterActions)
	}
	if m.A11yRole != "alertdialog" || m.CloseByClick {
		t.Fatalf("expected alertdialog with CloseByClick=false for password confirmation, got %+v", m)
	}
	if mountRes.Response.Schema == nil || len(mountRes.Response.Schema.Nodes) != 2 {
		t.Fatalf("expected reason + current_password schema nodes, got %+v", mountRes.Response.Schema)
	}

	// Submitting without current_password fails validation with 422.
	noPw := action.Submit(act, schema.NewEvalContext(context.Background()), wire.ActionSubmitRequest{
		MountStack: []wire.MountFrame{{Action: "purge_archive", RecordKey: "rec_1"}},
		State:      map[string]any{"reason": "cleanup"},
	})
	if noPw.Status != http.StatusUnprocessableEntity || len(noPw.Response.Errors["current_password"]) == 0 {
		t.Fatalf("expected validation error for missing current_password, got %+v", noPw)
	}

	// Submitting with both reason and current_password succeeds.
	withPw := action.Submit(act, schema.NewEvalContext(context.Background()), wire.ActionSubmitRequest{
		MountStack: []wire.MountFrame{{Action: "purge_archive", RecordKey: "rec_1"}},
		State:      map[string]any{"reason": "cleanup", "current_password": "secret-password"},
	})
	if withPw.Status != http.StatusOK {
		t.Fatalf("expected 200 OK with password, got %+v err=%v", withPw, withPw.Err)
	}
}

func TestImportCSVWithMappingSampleAndFailedRowsCSV(t *testing.T) {
	t.Parallel()

	cols := []action.ImportColumn{
		{Key: "id", Label: "ID", Example: "c1", Required: true},
		{Key: "name", Label: "Name", Example: "Acme Corp", Required: true},
		{Key: "email", Label: "Email", Example: "ops@acme.test", Validate: func(v string) error {
			if !strings.Contains(v, "@") {
				return errors.New("invalid email")
			}
			return nil
		}},
	}

	// SampleCSV includes header + example row when Example is provided.
	sample := action.SampleCSV(cols)
	sampleRows, err := csv.NewReader(bytes.NewReader(sample)).ReadAll()
	if err != nil {
		t.Fatalf("parse SampleCSV: %v", err)
	}
	if len(sampleRows) != 2 || sampleRows[0][0] != "ID" || sampleRows[1][1] != "Acme Corp" {
		t.Fatalf("unexpected SampleCSV rows: %+v", sampleRows)
	}

	// SampleCSV with no Example writes headers only.
	headerOnly := action.SampleCSV([]action.ImportColumn{{Key: "sku"}, {Key: "price", Label: "Unit Price"}})
	headerRows, err := csv.NewReader(bytes.NewReader(headerOnly)).ReadAll()
	if err != nil || len(headerRows) != 1 || headerRows[0][0] != "sku" || headerRows[0][1] != "Unit Price" {
		t.Fatalf("unexpected header-only SampleCSV: %+v err=%v", headerRows, err)
	}

	// ImportCSVWithMapping maps custom CSV headers -> column keys.
	rawCSV := "Customer Ref,Full Name,Work Email\nc1,Northwind,ops@northwind.test\nc2,Broken,not-an-email\n"
	var imported []map[string]string
	res, err := action.ImportCSVWithMapping(
		context.Background(),
		"imp_mapped",
		"Mapped Customers",
		strings.NewReader(rawCSV),
		cols,
		map[string]string{
			"Customer Ref": "id",
			"Full Name":    "name",
			"Work Email":   "email",
		},
		func(_ context.Context, row map[string]string) error {
			imported = append(imported, row)
			return nil
		},
		nil,
	)
	if err != nil {
		t.Fatalf("ImportCSVWithMapping: %v", err)
	}
	if res.Event.TotalRows != 2 || res.Event.SuccessfulRows != 1 || res.Event.FailedRows != 1 {
		t.Fatalf("unexpected mapped import counts: %+v", res.Event)
	}
	if res.Event.FailedRowsURL == nil || *res.Event.FailedRowsURL != "/_imports/imp_mapped/failed-rows" {
		t.Fatalf("unexpected FailedRowsURL: %+v", res.Event.FailedRowsURL)
	}
	if len(imported) != 1 || imported[0]["id"] != "c1" || imported[0]["name"] != "Northwind" {
		t.Fatalf("unexpected imported mapped rows: %+v", imported)
	}

	// WriteFailedRowsCSV serializes failed rows cleanly.
	var failedBuf bytes.Buffer
	if err := action.WriteFailedRowsCSV(&failedBuf, res.Errors); err != nil {
		t.Fatalf("WriteFailedRowsCSV: %v", err)
	}
	failedRows, err := csv.NewReader(&failedBuf).ReadAll()
	if err != nil {
		t.Fatalf("read failed rows CSV: %v", err)
	}
	if len(failedRows) != 2 || failedRows[0][0] != "row" || failedRows[0][1] != "error" || failedRows[1][0] != "2" {
		t.Fatalf("unexpected failed rows CSV: %+v", failedRows)
	}
	if !strings.Contains(failedRows[1][1], "invalid email") {
		t.Fatalf("expected invalid email error in failed rows CSV, got %+v", failedRows[1])
	}

	// Zero-error import leaves FailedRowsURL nil.
	okRes, err := action.ImportCSVWithMapping(
		context.Background(),
		"imp_clean",
		"Clean Import",
		strings.NewReader("ID,Name,Email\nc1,Acme,a@b.test\n"),
		cols,
		nil,
		func(context.Context, map[string]string) error { return nil },
		nil,
	)
	if err != nil {
		t.Fatalf("clean ImportCSVWithMapping: %v", err)
	}
	if okRes.Event.FailedRowsURL != nil || okRes.Event.SuccessfulRows != 1 {
		t.Fatalf("expected nil FailedRowsURL and SuccessfulRows=1, got %+v", okRes.Event)
	}
}

func TestExportActionWithColumnsAndImportActionWithMapping(t *testing.T) {
	t.Parallel()

	signer := security.MustHMACSigner([]byte("transfer-actions-secret"))
	claims := security.ContextClaims{PanelID: "admin", UserID: "u1", SessionID: "s1"}

	var selectedCols any
	expAct := action.ExportActionWithColumns("export_orders", "Export Orders", []wire.SelectOption{
		{Value: "id", Label: "Order ID"},
		{Value: "total", Label: "Total"},
	}, func(_ *schema.EvalContext, formData map[string]any) (action.Outcome, error) {
		selectedCols = formData["columns"]
		return action.Close(), nil
	})
	expMount := action.Mount(expAct, schema.NewEvalContext(context.Background()), signer, claims, []wire.MountFrame{{Action: "export_orders"}})
	if expMount.Status != http.StatusOK || expMount.Response.Schema == nil {
		t.Fatalf("mount ExportActionWithColumns failed: %+v", expMount)
	}
	if len(expMount.Response.Schema.Nodes) != 1 || expMount.Response.Schema.Nodes[0].Kind != "checkbox_list" {
		t.Fatalf("expected checkbox_list column selector node, got %+v", expMount.Response.Schema.Nodes)
	}
	expSubmit := action.Submit(expAct, schema.NewEvalContext(context.Background()), wire.ActionSubmitRequest{
		MountStack: []wire.MountFrame{{Action: "export_orders"}},
		State:      map[string]any{"columns": []string{"id"}},
	})
	if expSubmit.Status != http.StatusOK || selectedCols == nil {
		t.Fatalf("submit ExportActionWithColumns failed: %+v", expSubmit)
	}

	var extractedMap map[string]string
	impAct := action.ImportActionWithMapping("import_orders", "Import Orders", []action.ImportColumn{
		{Key: "id", Label: "ID", Required: true},
		{Key: "email", Label: "Email"},
	}, "/admin/_imports/orders/sample.csv", func(_ *schema.EvalContext, formData map[string]any) (action.Outcome, error) {
		extractedMap = action.ExtractColumnMap(formData)
		return action.Close(), nil
	})
	impMount := action.Mount(impAct, schema.NewEvalContext(context.Background()), signer, claims, []wire.MountFrame{{Action: "import_orders"}})
	if impMount.Status != http.StatusOK || impMount.Response.Schema == nil {
		t.Fatalf("mount ImportActionWithMapping failed: %+v", impMount)
	}
	if len(impMount.Response.Modal.ExtraFooterActions) != 1 || impMount.Response.Modal.ExtraFooterActions[0].URL != "/admin/_imports/orders/sample.csv" {
		t.Fatalf("expected sample CSV download extra footer action, got %+v", impMount.Response.Modal.ExtraFooterActions)
	}
	impSubmit := action.Submit(impAct, schema.NewEvalContext(context.Background()), wire.ActionSubmitRequest{
		MountStack: []wire.MountFrame{{Action: "import_orders"}},
		State: map[string]any{
			"file": "uploads/orders.csv",
			"column_map": map[string]any{
				"Work Email": "email",
			},
		},
	})
	if impSubmit.Status != http.StatusOK {
		t.Fatalf("submit ImportActionWithMapping failed: %+v err=%v", impSubmit, impSubmit.Err)
	}
	if extractedMap["Work Email"] != "email" {
		t.Fatalf("expected extracted column_map, got %+v", extractedMap)
	}
}

func TestTransferJobsMemoryFallbackWithoutDBOrQueue(t *testing.T) {
	exporterName := "test_mem_exporter"
	importerName := "test_mem_importer"
	action.RegisterExportJobHandler(exporterName, func(_ context.Context, job action.ExportJob, reporter action.ProgressReporter) (wire.JobProgressEvent, error) {
		evt := wire.JobProgressEvent{
			JobID:          job.ID,
			Status:         "completed",
			TotalRows:      5,
			ProcessedRows:  5,
			SuccessfulRows: 5,
		}
		reporter(context.Background(), evt)
		return evt, nil
	})
	t.Cleanup(func() { action.RegisterExportJobHandler(exporterName, nil) })

	action.RegisterImportJobHandler(importerName, func(_ context.Context, job action.ImportJob, _ action.ProgressReporter) (action.ImportResult, error) {
		return action.ImportResult{
			Event: wire.JobProgressEvent{
				JobID:          job.ID,
				Status:         "completed",
				TotalRows:      3,
				ProcessedRows:  2,
				SuccessfulRows: 2,
				FailedRows:     1,
			},
		}, nil
	})
	t.Cleanup(func() { action.RegisterImportJobHandler(importerName, nil) })

	expID, err := action.DispatchExportJob(context.Background(), action.ExportJob{
		UserID:   "usr_1",
		Exporter: exporterName,
		Label:    "Memory Export",
	})
	if err != nil || expID == "" {
		t.Fatalf("DispatchExportJob without DB/queue failed: id=%q err=%v", expID, err)
	}
	if _, err := action.FindExport(context.Background(), expID, "usr_1", ""); !errors.Is(err, action.ErrTransferNotFound) {
		t.Fatalf("expected ErrTransferNotFound without DB, got %v", err)
	}

	impID, err := action.DispatchImportJob(context.Background(), action.ImportJob{
		UserID:   "usr_1",
		Importer: importerName,
		Label:    "Memory Import",
	})
	if err != nil || impID == "" {
		t.Fatalf("DispatchImportJob without DB/queue failed: id=%q err=%v", impID, err)
	}
	if _, err := action.FindImport(context.Background(), impID, "usr_1", ""); !errors.Is(err, action.ErrTransferNotFound) {
		t.Fatalf("expected ErrTransferNotFound without DB, got %v", err)
	}
}

func TestTransferDBTrackingAndLaravelQueueIntegration(t *testing.T) {
	cfg := laraveltest.Config()
	cfg.Database.URL = "sqlite::memory:"

	client := laraveltest.New(t, laravel.Options{
		Config:     cfg,
		Drivers:    []db.Driver{sqlite.Driver},
		Migrations: notify.Migrations(),
		Jobs:       action.Jobs(),
	}, laraveltest.RefreshDatabase)

	fakeQueue := queuetest.New(client)
	fakeBC := broadcasttest.New(client)
	ctx := client.Context()

	exporterName := "test_db_orders_export"
	action.RegisterExportJobHandler(exporterName, func(hctx context.Context, job action.ExportJob, reporter action.ProgressReporter) (wire.JobProgressEvent, error) {
		evt := wire.JobProgressEvent{
			JobID:          job.ID,
			Kind:           "export",
			Label:          job.Label,
			Status:         "completed",
			TotalRows:      10,
			ProcessedRows:  10,
			SuccessfulRows: 10,
		}
		reporter(hctx, evt)
		return evt, nil
	})
	t.Cleanup(func() { action.RegisterExportJobHandler(exporterName, nil) })

	// 1. DispatchExportJob inserts queued row and pushes ExportJob onto Laravel Queue.
	expID, err := action.DispatchExportJob(ctx, action.ExportJob{
		ID:          "exp_db_1",
		UserID:      "usr_7",
		TenantID:    "org_42",
		Exporter:    exporterName,
		Label:       "Orders Export",
		FileDisk:    "local",
		FileName:    "exports/orders.csv",
		Columns:     []string{"id", "total"},
		Channel:     notify.UserChannel("admin", "org_42", "usr_7"),
		DownloadURL: "/admin/acme/_exports/exp_db_1/download",
	})
	if err != nil || expID != "exp_db_1" {
		t.Fatalf("DispatchExportJob: id=%q err=%v", expID, err)
	}
	fakeQueue.AssertPushed(func(j queuetest.Job[action.ExportJob]) bool {
		return j.Job.ID == "exp_db_1" && j.Job.Exporter == exporterName
	})

	queuedRec, err := action.FindExport(ctx, "exp_db_1", "usr_7", "org_42")
	if err != nil {
		t.Fatalf("FindExport queued: %v", err)
	}
	if queuedRec.Status != "queued" || queuedRec.FileName != "exports/orders.csv" {
		t.Fatalf("unexpected queued export record: %+v", queuedRec)
	}

	// Owner / tenant isolation enforced on FindExport.
	if _, err := action.FindExport(ctx, "exp_db_1", "usr_other", "org_42"); !errors.Is(err, action.ErrTransferNotFound) {
		t.Fatalf("expected ErrTransferNotFound for different user, got %v", err)
	}
	if _, err := action.FindExport(ctx, "exp_db_1", "usr_7", "org_other"); !errors.Is(err, action.ErrTransferNotFound) {
		t.Fatalf("expected ErrTransferNotFound for different tenant, got %v", err)
	}

	// Execute the recorded ExportJob and verify DB updates + Reverb progress event.
	pushedExports := fakeQueue.Pushed[action.ExportJob]()
	if len(pushedExports) != 1 {
		t.Fatalf("expected 1 pushed ExportJob, got %d", len(pushedExports))
	}
	if err := pushedExports[0].Job.Handle(ctx); err != nil {
		t.Fatalf("ExportJob.Handle: %v", err)
	}

	doneRec, err := action.FindExport(ctx, "exp_db_1", "usr_7", "org_42")
	if err != nil {
		t.Fatalf("FindExport completed: %v", err)
	}
	if doneRec.Status != "completed" || doneRec.TotalRows != 10 || doneRec.SuccessfulRows != 10 || doneRec.CompletedAt == nil {
		t.Fatalf("unexpected completed export record: %+v", doneRec)
	}
	if got := fakeBC.Named("filago.job.progress"); len(got) != 1 {
		t.Fatalf("expected 1 filago.job.progress broadcast, got %d", len(got))
	}

	// 2. ImportJob with real ImportCSVWithMapping tracks rows + failed rows in filago_imports.
	importerName := "test_db_customers_import"
	action.RegisterImportJobHandler(importerName, func(hctx context.Context, job action.ImportJob, reporter action.ProgressReporter) (action.ImportResult, error) {
		csvBody := "Ref,Name\nc1,Acme\nc2,\n"
		return action.ImportCSVWithMapping(
			hctx,
			job.ID,
			job.Label,
			strings.NewReader(csvBody),
			[]action.ImportColumn{
				{Key: "id", Required: true},
				{Key: "name", Required: true},
			},
			job.ColumnMap,
			func(context.Context, map[string]string) error { return nil },
			reporter,
		)
	})
	t.Cleanup(func() { action.RegisterImportJobHandler(importerName, nil) })

	impID, err := action.DispatchImportJob(ctx, action.ImportJob{
		ID:        "imp_db_1",
		UserID:    "usr_7",
		TenantID:  "org_42",
		Importer:  importerName,
		Label:     "Import Customers",
		FileName:  "customers.csv",
		FilePath:  "uploads/customers.csv",
		ColumnMap: map[string]string{"Ref": "id"},
	})
	if err != nil || impID != "imp_db_1" {
		t.Fatalf("DispatchImportJob: id=%q err=%v", impID, err)
	}
	pushedImports := fakeQueue.Pushed[action.ImportJob]()
	if len(pushedImports) != 1 {
		t.Fatalf("expected 1 pushed ImportJob, got %d", len(pushedImports))
	}
	if err := pushedImports[0].Job.Handle(ctx); err != nil {
		t.Fatalf("ImportJob.Handle: %v", err)
	}

	impRec, err := action.FindImport(ctx, "imp_db_1", "usr_7", "org_42")
	if err != nil {
		t.Fatalf("FindImport completed: %v", err)
	}
	if impRec.Status != "completed" || impRec.TotalRows != 2 || impRec.ProcessedRows != 1 || impRec.SuccessfulRows != 1 || impRec.FailedRows != 1 || impRec.CompletedAt == nil {
		t.Fatalf("unexpected completed import record: %+v", impRec)
	}
	if _, err := action.FindImport(ctx, "imp_db_1", "usr_other", "org_42"); !errors.Is(err, action.ErrTransferNotFound) {
		t.Fatalf("expected ErrTransferNotFound for different user on FindImport, got %v", err)
	}

	// 3. Unregistered job handler fails cleanly and records failed status in DB.
	err = (action.ImportJob{ID: "imp_missing", UserID: "usr_7", TenantID: "org_42", Importer: "unknown_importer"}).Handle(ctx)
	if !errors.Is(err, action.ErrHandlerNotRegistered) {
		t.Fatalf("expected ErrHandlerNotRegistered, got %v", err)
	}
	failedRec, err := action.FindImport(ctx, "imp_missing", "usr_7", "org_42")
	if err != nil || failedRec.Status != "failed" || failedRec.CompletedAt == nil {
		t.Fatalf("expected failed import record in DB, got %+v err=%v", failedRec, err)
	}
}

type brokenReader struct {
	head io.Reader
	err  error
}

func (r *brokenReader) Read(p []byte) (int, error) {
	n, err := r.head.Read(p)
	if err == io.EOF {
		return n, r.err
	}
	return n, err
}

func TestImportCSVStopsWhenTheSourceFails(t *testing.T) {
	errSource := errors.New("connection reset")
	src := &brokenReader{head: strings.NewReader("name\nAda\n"), err: errSource}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	res, err := action.ImportCSV(ctx, "imp_broken", "People", src,
		[]action.ImportColumn{{Key: "name"}},
		func(context.Context, map[string]string) error { return nil }, nil)
	if !errors.Is(err, errSource) {
		t.Fatalf("expected the source error, got %v", err)
	}
	if res.Event.Status != "failed" || res.Event.SuccessfulRows != 1 {
		t.Fatalf("unexpected final event: %+v", res.Event)
	}
}

func TestImportCSVIgnoresByteOrderMark(t *testing.T) {
	var got string
	_, err := action.ImportCSV(context.Background(), "imp_bom", "People", strings.NewReader("\ufeffname\nAda\n"),
		[]action.ImportColumn{{Key: "name", Required: true}},
		func(_ context.Context, row map[string]string) error {
			got = row["name"]
			return nil
		}, nil)
	if err != nil || got != "Ada" {
		t.Fatalf("got name %q and error %v, want Ada", got, err)
	}
}

func TestExportReadsAllPagesOfACursorTable(t *testing.T) {
	type person struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	repo := data.NewMemoryRepository(data.MemoryConfig[person]{KeyOf: func(p person) string { return p.ID }},
		person{"1", "Ada"}, person{"2", "Grace"}, person{"3", "Edsger"})

	var out bytes.Buffer
	evt, err := action.ExportCSV(context.Background(), "exp_cursor", "People", repo,
		data.QuerySpec{Pagination: "cursor", PerPage: 1},
		[]action.ExportColumn[person]{{Key: "name", Label: "Name"}}, &out, nil)
	if err != nil {
		t.Fatalf("ExportCSV: %v", err)
	}
	if got, want := out.String(), "Name\nAda\nGrace\nEdsger\n"; got != want || evt.ProcessedRows != 3 {
		t.Fatalf("got %q with %d rows, want %q", got, evt.ProcessedRows, want)
	}
}
