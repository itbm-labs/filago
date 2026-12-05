package action_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/itbm-labs/filago/action"
	"github.com/itbm-labs/filago/data"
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
	if evt.Status != "completed" || evt.ProcessedRows != 2 || len(events) < 2 {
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
	if impRes.Event.ProcessedRows != 2 || impRes.Event.FailedRows != 1 || len(impRes.Errors) != 1 {
		t.Fatalf("unexpected import result: %+v", impRes)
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
