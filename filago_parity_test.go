package filago_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/hash"
	"go.laravel.com/inertia"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	dbschema "go.laravel.com/schema"
	"go.laravel.com/storage"
	"go.laravel.com/web"

	"github.com/itbm-labs/filago"
	"github.com/itbm-labs/filago/action"
	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/filagotest"
	"github.com/itbm-labs/filago/notify"
	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/security"
	"github.com/itbm-labs/filago/table"
	"github.com/itbm-labs/filago/widget"
	"github.com/itbm-labs/filago/wire"
)

// -----------------------------------------------------------------------------
// Shared Test Helpers & Counting Repository Wrapper
// -----------------------------------------------------------------------------

type countingRepo[T any] struct {
	inner            data.Repository[T]
	findCalls        atomic.Int64
	findTrashedCalls atomic.Int64
}

func (c *countingRepo[T]) KeyOf(record T) string { return c.inner.KeyOf(record) }
func (c *countingRepo[T]) Find(ctx context.Context, key, tid string) (T, error) {
	c.findCalls.Add(1)
	return c.inner.Find(ctx, key, tid)
}
func (c *countingRepo[T]) FindTrashed(ctx context.Context, key, tid string) (T, bool, error) {
	c.findTrashedCalls.Add(1)
	return data.FindIncludingTrashed(ctx, c.inner, key, tid)
}
func (c *countingRepo[T]) IsTrashed(rec T) bool {
	return data.IsRecordTrashed(c.inner, rec)
}
func (c *countingRepo[T]) Paginate(ctx context.Context, spec data.QuerySpec, aggs []data.AggregateRequest) (data.PageResult[T], error) {
	return c.inner.Paginate(ctx, spec, aggs)
}
func (c *countingRepo[T]) Create(ctx context.Context, rec *T) error { return c.inner.Create(ctx, rec) }
func (c *countingRepo[T]) Update(ctx context.Context, rec *T) error { return c.inner.Update(ctx, rec) }
func (c *countingRepo[T]) Delete(ctx context.Context, key, tid string) error {
	return c.inner.Delete(ctx, key, tid)
}
func (c *countingRepo[T]) Restore(ctx context.Context, key, tid string) error {
	return c.inner.Restore(ctx, key, tid)
}
func (c *countingRepo[T]) ForceDelete(ctx context.Context, key, tid string) error {
	return c.inner.ForceDelete(ctx, key, tid)
}
func (c *countingRepo[T]) Reorder(ctx context.Context, col string, keys []string, tid string) error {
	return c.inner.Reorder(ctx, col, keys, tid)
}

type parityAdmin struct {
	ID         string
	Name       string
	Email      string
	CanRestore bool
}

func (u parityAdmin) FilagoID() string                            { return u.ID }
func (u parityAdmin) FilagoName() string                          { return u.Name }
func (u parityAdmin) FilagoAvatarURL() *string                    { return nil }
func (u parityAdmin) CanAccessPanel(context.Context, string) bool { return true }

type parityItem struct {
	ID         string     `json:"id"`
	TenantID   string     `json:"tenant_id"`
	Number     string     `json:"number"`
	Status     string     `json:"status"`
	CustomerID string     `json:"customer_id"`
	Position   int        `json:"position"`
	TotalCents int64      `json:"total_cents"`
	DeletedAt  *time.Time `json:"deleted_at,omitempty"`
}

type parityItemPolicy struct {
	filago.AllowAllPolicy[parityItem]
}

func (parityItemPolicy) Restore(_ context.Context, u filago.PanelUser, _ parityItem) bool {
	if pa, ok := u.(parityAdmin); ok {
		return pa.CanRestore
	}
	return true
}

// -----------------------------------------------------------------------------
// 1. Bug 3.1: Soft-Delete Restore & ForceDelete Authorization + Visibility
// -----------------------------------------------------------------------------

type softDeleteItemResource struct {
	filago.BaseResource[parityItem]
	repo data.Repository[parityItem]
}

func (r *softDeleteItemResource) Slug() string                            { return "items" }
func (r *softDeleteItemResource) Repository() data.Repository[parityItem] { return r.repo }
func (r *softDeleteItemResource) Policy() filago.ResourcePolicy[parityItem] {
	return parityItemPolicy{}
}
func (r *softDeleteItemResource) Table(b *table.Builder[parityItem]) *table.Blueprint {
	return b.
		Columns(
			table.TextColumn("number").Sortable().Searchable(),
			table.TextColumn("status").Sortable(),
		).
		Filters(table.TrashedFilter()).
		Build()
}

func TestSoftDeleteRestoreAndForceDeleteVisibilityAndAuthorization(t *testing.T) {
	repo := data.NewMemoryRepository(data.MemoryConfig[parityItem]{
		KeyOf:      func(i parityItem) string { return i.ID },
		SoftDelete: true,
	},
		parityItem{ID: "it_1", Number: "IT-001", Status: "active"},
		parityItem{ID: "it_2", Number: "IT-002", Status: "active"},
	)

	panel := filago.NewPanel("admin").
		SetPath("/admin").
		Resources(filago.BindResource(&softDeleteItemResource{repo: repo}))

	admin := parityAdmin{ID: "u1", Name: "Admin", CanRestore: true}
	noRestore := parityAdmin{ID: "u2", Name: "Limited", CanRestore: false}
	ft := filagotest.New(t, panel).ActingAs(admin)

	// Non-trashed rows MUST expose delete, view, edit — and NEVER restore or force_delete.
	idx := ft.VisitResource("items")
	idx.AssertOK()
	tbl := idx.Prop[wire.TablePayload]("table")
	if tbl.Pagination.Total != 2 {
		t.Fatalf("expected 2 active items, got %d", tbl.Pagination.Total)
	}
	rowActs := actionNameSet(tbl.Rows[0].Actions)
	if !rowActs["delete"] || !rowActs["view"] || !rowActs["edit"] {
		t.Fatalf("expected view/edit/delete on active row, got %v", rowActs)
	}
	if rowActs["restore"] || rowActs["force_delete"] {
		t.Fatalf("did not expect restore/force_delete on active row, got %v", rowActs)
	}

	// Soft-delete it_1 through the delete action.
	mountedDel := ft.MountAction(wire.ActionMountRequest{
		ContextToken: tbl.ContextToken,
		MountStack:   []wire.MountFrame{{Action: "delete", RecordKey: "it_1"}},
	})
	mountedDel.AssertOK()
	ft.SubmitAction(wire.ActionSubmitRequest{
		ActionToken: mountedDel.JSON[wire.ActionMountResponse]().ActionToken,
		MountStack:  []wire.MountFrame{{Action: "delete", RecordKey: "it_1"}},
	}).AssertOK()

	// Active list now has only 1 item.
	filagotest.AssertTableTotal(t, ft.VisitResource("items"), 1)

	// Trashed-only filter lists it_1 with restore + force_delete, and NO delete action!
	trashedIdx := ft.Visit(`items?filters={"trashed":"only"}`)
	trashedIdx.AssertOK()
	trashedTbl := trashedIdx.Prop[wire.TablePayload]("table")
	if trashedTbl.Pagination.Total != 1 || trashedTbl.Rows[0].Key != "it_1" || !trashedTbl.Rows[0].Trashed {
		t.Fatalf("expected 1 trashed row it_1, got %+v", trashedTbl.Rows)
	}
	trashedActs := actionNameSet(trashedTbl.Rows[0].Actions)
	if !trashedActs["restore"] || !trashedActs["force_delete"] {
		t.Fatalf("expected restore & force_delete on trashed row, got %v", trashedActs)
	}
	if trashedActs["delete"] {
		t.Fatalf("did not expect delete action on trashed row, got %v", trashedActs)
	}

	// User without Restore policy permission MUST get 403 mounting restore.
	ft.ActingAs(noRestore)
	limitedTok := filagotest.TableToken(t, ft.Visit(`items?filters={"trashed":"only"}`))
	ft.MountAction(wire.ActionMountRequest{
		ContextToken: limitedTok,
		MountStack:   []wire.MountFrame{{Action: "restore", RecordKey: "it_1"}},
	}).AssertForbidden()

	// Admin CAN mount + submit restore on soft-deleted record.
	ft.ActingAs(admin)
	adminTrashedTok := filagotest.TableToken(t, ft.Visit(`items?filters={"trashed":"only"}`))
	mountedRestore := ft.MountAction(wire.ActionMountRequest{
		ContextToken: adminTrashedTok,
		MountStack:   []wire.MountFrame{{Action: "restore", RecordKey: "it_1"}},
	})
	mountedRestore.AssertOK()
	ft.SubmitAction(wire.ActionSubmitRequest{
		ActionToken: mountedRestore.JSON[wire.ActionMountResponse]().ActionToken,
		MountStack:  []wire.MountFrame{{Action: "restore", RecordKey: "it_1"}},
	}).AssertOK()

	filagotest.AssertTableTotal(t, ft.VisitResource("items"), 2)

	// Soft-delete again, then ForceDelete permanently.
	activeTok := filagotest.TableToken(t, ft.VisitResource("items"))
	md2 := ft.MountAction(wire.ActionMountRequest{
		ContextToken: activeTok,
		MountStack:   []wire.MountFrame{{Action: "delete", RecordKey: "it_1"}},
	})
	ft.SubmitAction(wire.ActionSubmitRequest{
		ActionToken: md2.JSON[wire.ActionMountResponse]().ActionToken,
		MountStack:  []wire.MountFrame{{Action: "delete", RecordKey: "it_1"}},
	}).AssertOK()

	trashedTok2 := filagotest.TableToken(t, ft.Visit(`items?filters={"trashed":"only"}`))
	mountedFD := ft.MountAction(wire.ActionMountRequest{
		ContextToken: trashedTok2,
		MountStack:   []wire.MountFrame{{Action: "force_delete", RecordKey: "it_1"}},
	})
	mountedFD.AssertOK()
	ft.SubmitAction(wire.ActionSubmitRequest{
		ActionToken: mountedFD.JSON[wire.ActionMountResponse]().ActionToken,
		MountStack:  []wire.MountFrame{{Action: "force_delete", RecordKey: "it_1"}},
	}).AssertOK()

	filagotest.AssertTableTotal(t, ft.Visit(`items?filters={"trashed":"with"}`), 1)
}

// -----------------------------------------------------------------------------
// 2. Bug 3.2: Eliminate N+1 Queries on HandleIndex
// -----------------------------------------------------------------------------

func TestHandleIndexEliminatesNPlusOneFindQueries(t *testing.T) {
	seed := make([]parityItem, 10)
	for i := range seed {
		seed[i] = parityItem{
			ID:     fmt.Sprintf("it_%d", i+1),
			Number: fmt.Sprintf("NUM-%03d", i+1),
			Status: "active",
		}
	}
	mem := data.NewMemoryRepository(data.MemoryConfig[parityItem]{
		KeyOf:      func(i parityItem) string { return i.ID },
		SoftDelete: true,
	}, seed...)
	counted := &countingRepo[parityItem]{inner: mem}

	panel := filago.NewPanel("admin").
		SetPath("/admin").
		Resources(filago.BindResource(&softDeleteItemResource{repo: counted}))

	ft := filagotest.New(t, panel).ActingAs(parityAdmin{ID: "u1", Name: "Admin", CanRestore: true})

	idx := ft.VisitResource("items")
	idx.AssertOK()
	tbl := idx.Prop[wire.TablePayload]("table")
	if len(tbl.Rows) != 10 {
		t.Fatalf("expected 10 rows, got %d", len(tbl.Rows))
	}
	for _, row := range tbl.Rows {
		acts := actionNameSet(row.Actions)
		if !acts["view"] || !acts["edit"] || !acts["delete"] {
			t.Fatalf("row %s missing expected actions: %v", row.Key, acts)
		}
	}
	if got := counted.findCalls.Load(); got != 0 {
		t.Fatalf("expected 0 repo.Find calls during 10-row HandleIndex (N+1 regression!), got %d", got)
	}
	if got := counted.findTrashedCalls.Load(); got != 0 {
		t.Fatalf("expected 0 repo.FindTrashed calls during 10-row HandleIndex, got %d", got)
	}
}

// -----------------------------------------------------------------------------
// 3. Bug 3.3 + Wizard Validate Step: ec.Record Populated in Schema Sub-Protocols
// -----------------------------------------------------------------------------

type wizardRecordResource struct {
	filago.BaseResource[parityItem]
	repo data.Repository[parityItem]
}

func (r *wizardRecordResource) Slug() string                            { return "orders" }
func (r *wizardRecordResource) Repository() data.Repository[parityItem] { return r.repo }
func (r *wizardRecordResource) Form(b *schema.Builder[parityItem]) *schema.Blueprint {
	return b.Components(
		schema.Wizard("checkout",
			schema.WizardStep("Basics",
				schema.TextInput("number").Required().Live().AfterStateUpdated(func(ec *schema.EvalContext, _, _ any) error {
					rec, ok := schema.RecordAs[parityItem](ec)
					if ok {
						ec.Set("status", "from_record:"+rec.Number)
					}
					return nil
				}),
				schema.TextInput("status").Rules(func(ec *schema.EvalContext, _ string, val any) string {
					rec, ok := schema.RecordAs[parityItem](ec)
					if ok && fmt.Sprint(val) == "forbidden_"+rec.Number {
						return "Status conflicts with record number."
					}
					return ""
				}),
			),
			schema.WizardStep("Customer",
				schema.Select("customer_id").Searchable().GetSearchResultsUsing(func(ec *schema.EvalContext, search string) ([]wire.SelectOption, error) {
					rec, ok := schema.RecordAs[parityItem](ec)
					prefix := "new"
					if ok {
						prefix = rec.Number
					}
					return []wire.SelectOption{
						{Value: "cust_1", Label: prefix + ":" + search},
					}, nil
				}),
			),
		),
	).Build()
}

func TestSchemaSubProtocolsPopulateRecordAndValidateWizardStep(t *testing.T) {
	repo := data.NewMemoryRepository(data.MemoryConfig[parityItem]{
		KeyOf: func(i parityItem) string { return i.ID },
	}, parityItem{ID: "ord_7", Number: "ORD-777", Status: "pending"})

	panel := filago.NewPanel("admin").
		SetPath("/admin").
		Resources(filago.BindResource(&wizardRecordResource{repo: repo}))

	ft := filagotest.New(t, panel).ActingAs(parityAdmin{ID: "u1", Name: "Admin"})

	edit := ft.VisitEdit("orders", "ord_7")
	edit.AssertOK()
	tok := filagotest.SchemaToken(t, edit)

	// 1. /_schema/evaluate populates ec.Record so schema.RecordAs[parityItem](ec) succeeds.
	evalRes := ft.EvaluateSchema(wire.SchemaEvalRequest{
		ContextToken: tok,
		Revision:     2,
		TriggerPath:  "number",
		TriggerEvent: "change",
		State:        map[string]any{"number": "ORD-777-NEW", "status": "pending"},
	})
	evalRes.AssertOK().AssertJSONPath("state_patch.status", "from_record:ORD-777")

	// 2. /_schema/options populates ec.Record as well.
	optRes := ft.Client().GetJSON("/admin/_schema/options?context_token=" + tok + "&path=customer_id&search=acme")
	optRes.AssertOK().AssertJSONPath("options.0.label", "ORD-777:acme")

	// 3. /_schema/validate-step rejects invalid step 0 (both required rule & record-aware custom rule) with 422.
	badStep := ft.ValidateWizardStep(wire.WizardValidateRequest{
		ContextToken: tok,
		WizardID:     "wizard_checkout",
		StepIndex:    0,
		State:        map[string]any{"number": "", "status": "forbidden_ORD-777"},
	})
	if badStep.Status != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for invalid wizard step, got %d (%s)", badStep.Status, badStep.Body)
	}
	badBody := badStep.JSON[wire.WizardValidateResponse]()
	if badBody.Valid || len(badBody.Errors["number"]) == 0 || len(badBody.Errors["status"]) == 0 {
		t.Fatalf("expected step validation errors on number & status, got %+v", badBody)
	}

	// Valid step 0 returns 200 with valid: true.
	okStep := ft.ValidateWizardStep(wire.WizardValidateRequest{
		ContextToken: tok,
		WizardID:     "wizard_checkout",
		StepIndex:    0,
		State:        map[string]any{"number": "ORD-777", "status": "paid"},
	})
	okStep.AssertOK().AssertJSONPath("valid", true)
}

// -----------------------------------------------------------------------------
// 4. Bug 3.4 + DELETE /_uploads/{token}: Deferred Upload Commit on Action Submit
// -----------------------------------------------------------------------------

type uploadActionResource struct {
	filago.BaseResource[parityItem]
	repo          data.Repository[parityItem]
	committedPath string
}

func (r *uploadActionResource) Slug() string                            { return "docs" }
func (r *uploadActionResource) Repository() data.Repository[parityItem] { return r.repo }
func (r *uploadActionResource) Actions() []*action.Action {
	return []*action.Action{
		action.New("attach_receipt").
			WithSchema(schema.NewBlueprint(
				schema.TextInput("reason").Required(),
				schema.FileUpload("receipt").Directory("receipts").Required(),
			)).
			WithRun(func(_ *schema.EvalContext, formData map[string]any) (action.Outcome, error) {
				r.committedPath = fmt.Sprint(formData["receipt"])
				return action.Close(), nil
			}),
	}
}

func TestActionUploadCommitDeferredAndDeleteUploadEndpoint(t *testing.T) {
	repo := data.NewMemoryRepository(data.MemoryConfig[parityItem]{
		KeyOf: func(i parityItem) string { return i.ID },
	}, parityItem{ID: "d1", Number: "DOC-1"})

	res := &uploadActionResource{repo: repo}

	// Build app with FakeDisk and a stager using storage.From(ctx) (nil disk falls back to request storage).
	stager := schema.NewDiskUploadStager(nil, []byte("test-upload-signing-secret-32-bytes"))
	panel := filago.NewPanel("admin").
		SetPath("/admin").
		WithUploadStager(stager).
		Resources(filago.BindResource(res))

	owner := parityAdmin{ID: "usr_owner", Name: "Owner"}
	other := parityAdmin{ID: "usr_other", Name: "Other"}
	ft := filagotest.New(t, panel, filagotest.WithLaravelOptions(laraveltest.FakeDisk("local"))).ActingAs(owner)

	// Stage a file and test DELETE /_uploads/{token}.
	toDelete := ft.StageUpload("temp.txt", []byte("delete-me"))
	toDelete.AssertCreated()
	delTok := toDelete.JSON[wire.UploadStageResponse]().Token

	// Different user cannot delete owner's staged upload.
	ft.ActingAs(other)
	ft.DeleteUpload(delTok).AssertForbidden()

	// Owner can delete staged upload -> 204, and preview afterwards returns 404.
	ft.ActingAs(owner)
	ft.DeleteUpload(delTok).AssertNoContent()
	ft.Client().Get("/admin/_uploads/preview/" + delTok).AssertNotFound()

	// Stage a receipt file for an action submit.
	staged := ft.StageUpload("receipt.txt", []byte("paid-in-full"))
	staged.AssertCreated()
	uploadTok := staged.JSON[wire.UploadStageResponse]().Token

	idx := ft.VisitResource("docs")
	tblTok := filagotest.TableToken(t, idx)
	mounted := ft.MountAction(wire.ActionMountRequest{
		ContextToken: tblTok,
		MountStack:   []wire.MountFrame{{Action: "attach_receipt", RecordKey: "d1"}},
	})
	mounted.AssertOK()
	actTok := mounted.JSON[wire.ActionMountResponse]().ActionToken

	// Submit with INVALID required field ("reason" empty): upload MUST NOT be committed yet!
	badSubmit := ft.SubmitAction(wire.ActionSubmitRequest{
		ActionToken: actTok,
		MountStack:  []wire.MountFrame{{Action: "attach_receipt", RecordKey: "d1"}},
		State:       map[string]any{"reason": "", "receipt": uploadTok},
	})
	filagotest.AssertValidationError(t, badSubmit, "reason")

	// Temp file must still be previewable (was NOT moved/committed before validation!).
	ft.Client().Get("/admin/_uploads/preview/" + uploadTok).AssertOK().AssertSee("paid-in-full")

	// Now submit with VALID data -> upload commits AFTER validation and action receives committed path!
	okSubmit := ft.SubmitAction(wire.ActionSubmitRequest{
		ActionToken: actTok,
		MountStack:  []wire.MountFrame{{Action: "attach_receipt", RecordKey: "d1"}},
		State:       map[string]any{"reason": "Audit compliance", "receipt": uploadTok},
	})
	okSubmit.AssertOK()

	if !strings.HasPrefix(res.committedPath, "receipts/") || strings.HasPrefix(res.committedPath, "up_") {
		t.Fatalf("expected committed path under receipts/, got %q", res.committedPath)
	}
	ft.Client().Disk("local").AssertExists(res.committedPath)
}

// -----------------------------------------------------------------------------
// 5. Bug 3.7 + Resource Features: Universal Actions, FormSubActions, Replicate,
//    SimpleModalMode ViewAction, CreateAnother, DeferLoading
// -----------------------------------------------------------------------------

type fullFeatureResource struct {
	filago.BaseResource[parityItem]
	repo           data.Repository[parityItem]
	createdOptions []string
	deferLoading   bool
	modalMode      bool
}

func (r *fullFeatureResource) Slug() string                            { return "orders" }
func (r *fullFeatureResource) Repository() data.Repository[parityItem] { return r.repo }
func (r *fullFeatureResource) Replicable() bool                        { return true }
func (r *fullFeatureResource) SimpleModalMode() bool                   { return r.modalMode }
func (r *fullFeatureResource) MutateRecordBeforeReplicate(_ context.Context, rec *parityItem) error {
	rec.Number = rec.Number + "-COPY"
	return nil
}
func (r *fullFeatureResource) Form(b *schema.Builder[parityItem]) *schema.Blueprint {
	return b.Components(
		schema.TextInput("number").Required(),
		schema.Select("customer_id").Label("Customer"),
	).Build()
}
func (r *fullFeatureResource) Infolist(b *schema.Builder[parityItem]) *schema.Blueprint {
	return b.Components(schema.TextEntry("number")).Build()
}
func (r *fullFeatureResource) Table(b *table.Builder[parityItem]) *table.Blueprint {
	return b.
		DeferLoading(r.deferLoading).
		Columns(table.TextColumn("number").Sortable()).
		Build()
}
func (r *fullFeatureResource) HeaderWidgets(page string) []widget.Widget {
	return []widget.Widget{
		widget.NewStatsOverview("hdr_"+page, func(context.Context, map[string]any) ([]wire.StatItem, error) {
			return []wire.StatItem{widget.Stat("Page", page)}, nil
		}),
	}
}
func (r *fullFeatureResource) FooterWidgets(page string) []widget.Widget {
	return []widget.Widget{
		widget.NewStatsOverview("ftr_"+page, func(context.Context, map[string]any) ([]wire.StatItem, error) {
			return []wire.StatItem{widget.Stat("Footer", page)}, nil
		}),
	}
}
func (r *fullFeatureResource) Actions() []*action.Action {
	return []*action.Action{
		action.New("export_all").AsHeader().WithLabel("Export All").
			WithRun(func(_ *schema.EvalContext, _ map[string]any) (action.Outcome, error) {
				return action.Close(), nil
			}),
		action.New("approve").AsRow().WithLabel("Approve").
			WithRun(func(_ *schema.EvalContext, _ map[string]any) (action.Outcome, error) {
				return action.Close(), nil
			}),
	}
}
func (r *fullFeatureResource) FormSubActions() map[string]*action.Action {
	return map[string]*action.Action{
		"customer_id:createOption": action.New("createOption").
			WithSchema(schema.NewBlueprint(
				schema.TextInput("name").Required().Live().AfterStateUpdated(func(ec *schema.EvalContext, _, newVal any) error {
					ec.Set("slug", strings.ToLower(fmt.Sprint(newVal)))
					return nil
				}),
				schema.TextInput("slug"),
			)).
			WithRun(func(_ *schema.EvalContext, formData map[string]any) (action.Outcome, error) {
				name := fmt.Sprint(formData["name"])
				r.createdOptions = append(r.createdOptions, name)
				return action.Close().PatchParentState("customer_id", "cust_"+name), nil
			}),
	}
}

func TestUniversalActionsFormSubActionsReplicateCreateAnotherAndDeferLoading(t *testing.T) {
	repo := data.NewMemoryRepository(data.MemoryConfig[parityItem]{
		KeyOf: func(i parityItem) string { return i.ID },
	}, parityItem{ID: "ord_1", Number: "INV-1", Status: "pending"})

	res := &fullFeatureResource{repo: repo, deferLoading: true}
	panel := filago.NewPanel("admin").
		SetPath("/admin").
		Resources(filago.BindResource(res))

	ft := filagotest.New(t, panel).ActingAs(parityAdmin{ID: "u1", Name: "Admin"})

	// 1. HandleIndex with DeferLoading defers "table" on initial load and hydrates on partial reload.
	initialIdx := ft.VisitResource("orders")
	initialIdx.AssertOK()
	partialIdx := ft.Client().
		WithHeader("X-Inertia", "true").
		WithHeader("X-Inertia-Partial-Component", "Filago/ResourceIndex").
		WithHeader("X-Inertia-Partial-Data", "table").
		Get("/admin/orders")
	partialIdx.AssertOK()
	tbl := partialIdx.Prop[wire.TablePayload]("table")
	if tbl.Pagination.Total != 1 {
		t.Fatalf("expected 1 deferred row, got %d", tbl.Pagination.Total)
	}

	// 2. ReplicateAction duplicates ord_1 with MutateRecordBeforeReplicate.
	mRep := ft.MountAction(wire.ActionMountRequest{
		ContextToken: tbl.ContextToken,
		MountStack:   []wire.MountFrame{{Action: "replicate", RecordKey: "ord_1"}},
	})
	mRep.AssertOK()
	ft.SubmitAction(wire.ActionSubmitRequest{
		ActionToken: mRep.JSON[wire.ActionMountResponse]().ActionToken,
		MountStack:  []wire.MountFrame{{Action: "replicate", RecordKey: "ord_1"}},
	}).AssertOK()

	pageRes, _ := repo.Paginate(context.Background(), data.QuerySpec{Page: 1, PerPage: 10}, nil)
	if pageRes.Total != 2 {
		t.Fatalf("expected 2 records after replicate, got %d", pageRes.Total)
	}
	foundCopy := false
	for _, it := range pageRes.Items {
		if it.Number == "INV-1-COPY" {
			foundCopy = true
		}
	}
	if !foundCopy {
		t.Fatalf("expected replicated INV-1-COPY record, got %+v", pageRes.Items)
	}

	// 3. HandleCreate, HandleView, HandleEdit expose header_actions + header_widgets + footer_widgets.
	createPage := ft.VisitCreate("orders")
	createPage.AssertOK()
	createPage.AssertProp("header_widgets.0.id", "hdr_create")
	createPage.AssertProp("footer_widgets.0.id", "ftr_create")
	if !actionNameSet(createPage.Prop[[]wire.ActionDescriptor]("header_actions"))["export_all"] {
		t.Fatalf("expected export_all in HandleCreate header_actions")
	}

	viewPage := ft.VisitView("orders", "ord_1")
	viewPage.AssertOK()
	viewHdrActs := actionNameSet(viewPage.Prop[[]wire.ActionDescriptor]("header_actions"))
	if !viewHdrActs["approve"] || !viewHdrActs["replicate"] || !viewHdrActs["delete"] {
		t.Fatalf("expected approve/replicate/delete in HandleView header_actions, got %v", viewHdrActs)
	}

	editPage := ft.VisitEdit("orders", "ord_1")
	editPage.AssertOK()
	editPage.AssertProp("header_widgets.0.id", "hdr_edit")
	editPage.AssertProp("footer_widgets.0.id", "ftr_edit")
	editHdrActs := actionNameSet(editPage.Prop[[]wire.ActionDescriptor]("header_actions"))
	if !editHdrActs["approve"] || !editHdrActs["delete"] {
		t.Fatalf("expected approve/delete in HandleEdit header_actions, got %v", editHdrActs)
	}

	// 4. FormSubActions (CreateOptionAction) work on standard Edit page (modalMode == false),
	//    both single-frame and two-frame, including reactive /_schema/evaluate inside the modal!
	editTok := filagotest.SchemaToken(t, editPage)
	mSub := ft.MountAction(wire.ActionMountRequest{
		ContextToken: editTok,
		MountStack:   []wire.MountFrame{{Action: "createOption", ComponentPath: "customer_id"}},
	})
	mSub.AssertOK()
	subMount := mSub.JSON[wire.ActionMountResponse]()

	// Reactive evaluation inside the CreateOptionAction modal!
	subEval := ft.EvaluateSchema(wire.SchemaEvalRequest{
		ContextToken: subMount.ActionToken,
		Revision:     2,
		TriggerPath:  "name",
		TriggerEvent: "change",
		State:        map[string]any{"name": "Globex"},
	})
	subEval.AssertOK().AssertJSONPath("state_patch.slug", "globex")

	subSubmit := ft.SubmitAction(wire.ActionSubmitRequest{
		ActionToken: subMount.ActionToken,
		MountStack:  []wire.MountFrame{{Action: "createOption", ComponentPath: "customer_id"}},
		State:       map[string]any{"name": "Globex"},
	})
	subSubmit.AssertOK().AssertJSONPath("outcome.parent_state_patch.customer_id", "cust_Globex")

	// Also test 2-frame mount stack ["edit", "customer_id:createOption"].
	mSub2 := ft.MountAction(wire.ActionMountRequest{
		ContextToken: editTok,
		MountStack: []wire.MountFrame{
			{Action: "edit", RecordKey: "ord_1"},
			{Action: "createOption", ComponentPath: "customer_id"},
		},
	})
	mSub2.AssertOK()
	ft.SubmitAction(wire.ActionSubmitRequest{
		ActionToken: mSub2.JSON[wire.ActionMountResponse]().ActionToken,
		MountStack: []wire.MountFrame{
			{Action: "edit", RecordKey: "ord_1"},
			{Action: "createOption", ComponentPath: "customer_id"},
		},
		State: map[string]any{"name": "Initech"},
	}).AssertOK()
	if len(res.createdOptions) != 2 {
		t.Fatalf("expected 2 sub-action executions, got %v", res.createdOptions)
	}

	// 5. HandleStore with create_another: true returns redirect_url to /create.
	storeRes := ft.Client().PostJSON("/admin/orders", map[string]any{
		"create_another": true,
		"state":          map[string]any{"number": "INV-ANOTHER"},
	})
	storeRes.AssertCreated().AssertJSONPath("redirect_url", "/admin/orders/create")

	// 6. SimpleModalMode exposes modal ViewAction (infolist inside modal) alongside Create & Edit.
	modalPanel := filago.NewPanel("modal").
		SetPath("/modal").
		Resources(filago.BindResource(&fullFeatureResource{repo: repo, modalMode: true}))
	mft := filagotest.New(t, modalPanel).ActingAs(parityAdmin{ID: "u1", Name: "Admin"})
	mIdx := mft.VisitResource("orders")
	mIdx.AssertOK()
	mTbl := mIdx.Prop[wire.TablePayload]("table")
	mView := mft.MountAction(wire.ActionMountRequest{
		ContextToken: mTbl.ContextToken,
		MountStack:   []wire.MountFrame{{Action: "view", RecordKey: "ord_1"}},
	})
	mView.AssertOK().AssertJSONPath("schema.state.number", "INV-1")
}

// -----------------------------------------------------------------------------
// 6. Bug 3.8: RelationManager /_relation/table, CRUD, Inline Cell, Reorder, Pivot
// -----------------------------------------------------------------------------

type relLineItem struct {
	ID       string `json:"id"`
	OrderID  string `json:"order_id"`
	SKU      string `json:"sku"`
	Status   string `json:"status"`
	Position int    `json:"position"`
}

type relTag struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type mockPivotTagRepo struct {
	*data.MemoryRepository[relTag]
	mu       sync.Mutex
	attached map[string]map[string]map[string]any // parentID -> tagID -> pivot
}

func (r *mockPivotTagRepo) Attach(_ context.Context, parent parityItem, childKey string, pivot map[string]any) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.attached == nil {
		r.attached = make(map[string]map[string]map[string]any)
	}
	if r.attached[parent.ID] == nil {
		r.attached[parent.ID] = make(map[string]map[string]any)
	}
	r.attached[parent.ID][childKey] = pivot
	return nil
}

func (r *mockPivotTagRepo) Detach(_ context.Context, parent parityItem, childKey string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.attached != nil && r.attached[parent.ID] != nil {
		delete(r.attached[parent.ID], childKey)
	}
	return nil
}

func (r *mockPivotTagRepo) Sync(_ context.Context, _ parityItem, _ []string) error { return nil }

type orderWithRelationsResource struct {
	filago.BaseResource[parityItem]
	orders    data.Repository[parityItem]
	lineItems data.Repository[relLineItem]
	tags      *mockPivotTagRepo
}

func (r *orderWithRelationsResource) Slug() string                            { return "orders" }
func (r *orderWithRelationsResource) Repository() data.Repository[parityItem] { return r.orders }
func (r *orderWithRelationsResource) RelationManagers() []filago.RegisteredRelationManager {
	return []filago.RegisteredRelationManager{
		filago.BindRelationManager(filago.RelationManager[parityItem, relLineItem]{
			RelationKey: "line_items",
			Label:       "Line Items",
			Kind:        "has_many",
			ForeignKey:  "order_id",
			Repo:        r.lineItems,
			BuildTable: func(b *table.Builder[relLineItem]) *table.Blueprint {
				return b.
					Reorderable("position").
					Columns(
						table.TextColumn("sku").Sortable().Searchable(),
						table.SelectColumn("status").Options(
							wire.SelectOption{Value: "draft", Label: "Draft"},
							wire.SelectOption{Value: "packed", Label: "Packed"},
						),
						table.TextColumn("position").Sortable(),
					).Build()
			},
			Form: func(b *schema.Builder[relLineItem]) *schema.Blueprint {
				return b.Components(
					schema.TextInput("sku").Required(),
					schema.TextInput("status").Default("draft"),
				).Build()
			},
			Infolist: func(b *schema.Builder[relLineItem]) *schema.Blueprint {
				return b.Components(schema.TextEntry("sku")).Build()
			},
		}),
		filago.BindRelationManager(filago.RelationManager[parityItem, relTag]{
			RelationKey: "tags",
			Label:       "Tags",
			Kind:        "belongs_to_many",
			Repo:        r.tags,
			BuildTable: func(b *table.Builder[relTag]) *table.Blueprint {
				return b.Columns(table.TextColumn("name").Searchable()).Build()
			},
			PivotSchema: func(b *schema.Builder[map[string]any]) *schema.Blueprint {
				return b.Components(schema.TextInput("note").Required()).Build()
			},
			SearchAttachableOptions: func(_ context.Context, parent parityItem, search string) ([]wire.SelectOption, error) {
				return []wire.SelectOption{
					{Value: "tag_vip", Label: parent.Number + ":VIP:" + search},
				}, nil
			},
		}),
	}
}

func TestRelationManagerInteractiveCRUDCellReorderAndPivot(t *testing.T) {
	orders := data.NewMemoryRepository(data.MemoryConfig[parityItem]{
		KeyOf: func(i parityItem) string { return i.ID },
	}, parityItem{ID: "ord_1", Number: "ORD-1"})

	lineItems := data.NewMemoryRepository(data.MemoryConfig[relLineItem]{
		KeyOf: func(i relLineItem) string { return i.ID },
	},
		relLineItem{ID: "li_1", OrderID: "ord_1", SKU: "PRO-1", Status: "draft", Position: 1},
		relLineItem{ID: "li_2", OrderID: "ord_1", SKU: "ADDON-2", Status: "draft", Position: 2},
		relLineItem{ID: "li_other", OrderID: "ord_2", SKU: "OTHER-9", Status: "draft", Position: 1},
	)

	tags := &mockPivotTagRepo{
		MemoryRepository: data.NewMemoryRepository(data.MemoryConfig[relTag]{
			KeyOf: func(t relTag) string { return t.ID },
		}, relTag{ID: "tag_vip", Name: "VIP"}),
	}

	panel := filago.NewPanel("admin").
		SetPath("/admin").
		Resources(filago.BindResource(&orderWithRelationsResource{orders: orders, lineItems: lineItems, tags: tags}))

	ft := filagotest.New(t, panel).ActingAs(parityAdmin{ID: "u1", Name: "Admin"})

	// 1. GET /_relation/table returns parent-scoped, searchable wire.TablePayload JSON.
	relRes := ft.FetchRelationTable("orders", "ord_1", "line_items", "search=PRO")
	relRes.AssertOK()
	relTbl := relRes.JSON[wire.TablePayload]()
	if relTbl.Pagination.Total != 1 || relTbl.Rows[0].Key != "li_1" {
		t.Fatalf("expected 1 matching line item li_1, got %+v", relTbl.Rows)
	}
	if !actionNameSet(relTbl.HeaderActions)["create"] {
		t.Fatalf("expected create header action on relation table, got %+v", relTbl.HeaderActions)
	}

	// 1b. GET /_relation/table?context_token=... (used by @filago/react InteractiveRelationSection) works & enforces HMAC.
	byTokRes := ft.Client().Get("/admin/_relation/table?context_token=" + url.QueryEscape(relTbl.ContextToken) + "&search=ADDON")
	byTokRes.AssertOK()
	if byTokTbl := byTokRes.JSON[wire.TablePayload](); byTokTbl.Pagination.Total != 1 || byTokTbl.Rows[0].Key != "li_2" {
		t.Fatalf("expected context_token relation query to return li_2, got %+v", byTokTbl.Rows)
	}
	ft.Client().Get("/admin/_relation/table?context_token=tampered").AssertForbidden()

	// Unauthorized/missing parent returns 403.
	ft.FetchRelationTable("orders", "ord_missing", "line_items").AssertForbidden()

	// 2. Relation Create modal action creates a child scoped to ord_1.
	mCreate := ft.MountAction(wire.ActionMountRequest{
		ContextToken: relTbl.ContextToken,
		MountStack:   []wire.MountFrame{{Action: "create"}},
	})
	mCreate.AssertOK()
	ft.SubmitAction(wire.ActionSubmitRequest{
		ActionToken: mCreate.JSON[wire.ActionMountResponse]().ActionToken,
		MountStack:  []wire.MountFrame{{Action: "create"}},
		State:       map[string]any{"sku": "NEW-SKU", "status": "packed"},
	}).AssertOK()

	afterCreate := ft.FetchRelationTable("orders", "ord_1", "line_items").JSON[wire.TablePayload]()
	if afterCreate.Pagination.Total != 3 {
		t.Fatalf("expected 3 line items after create, got %d", afterCreate.Pagination.Total)
	}

	// 3. Inline cell mutation on relation table via PATCH /_table/cell.
	ft.MutateCell(wire.TableCellMutationRequest{
		ContextToken: relTbl.ContextToken,
		RecordKey:    "li_1",
		Column:       "status",
		Value:        "packed",
	}).AssertOK().AssertJSONPath("cell.value", "packed")

	// Cross-parent cell mutation MUST be rejected (404).
	ft.MutateCell(wire.TableCellMutationRequest{
		ContextToken: relTbl.ContextToken,
		RecordKey:    "li_other",
		Column:       "status",
		Value:        "packed",
	}).AssertNotFound()

	// 4. Drag-and-drop reorder on relation table via POST /_table/reorder.
	ft.Client().PostJSON("/admin/_table/reorder", wire.TableReorderRequest{
		WireVersion:  wire.Version,
		ContextToken: relTbl.ContextToken,
		OrderedKeys:  []string{"li_2", "li_1"},
	}).AssertNoContent()
	li2, _ := lineItems.Find(context.Background(), "li_2", "")
	if li2.Position != 1 {
		t.Fatalf("expected li_2 reordered to position 1, got %d", li2.Position)
	}

	// 5. Pivot Attach + SearchAttachableOptions + Detach via PivotRepository auto-detection.
	tagTbl := ft.FetchRelationTable("orders", "ord_1", "tags").JSON[wire.TablePayload]()
	mAttach := ft.MountAction(wire.ActionMountRequest{
		ContextToken: tagTbl.ContextToken,
		MountStack:   []wire.MountFrame{{Action: "attach"}},
	})
	mAttach.AssertOK()
	attachTok := mAttach.JSON[wire.ActionMountResponse]().ActionToken

	// Search attachable options through /_schema/options using the relation action token!
	optRes := ft.Client().GetJSON("/admin/_schema/options?context_token=" + attachTok + "&path=record_id&search=gold")
	optRes.AssertOK().AssertJSONPath("options.0.label", "ORD-1:VIP:gold")

	// Submit attach with pivot payload.
	ft.SubmitAction(wire.ActionSubmitRequest{
		ActionToken: attachTok,
		MountStack:  []wire.MountFrame{{Action: "attach"}},
		State:       map[string]any{"record_id": "tag_vip", "note": "priority"},
	}).AssertOK()
	if got := tags.attached["ord_1"]["tag_vip"]["note"]; got != "priority" {
		t.Fatalf("expected pivot note=priority, got %+v", tags.attached)
	}

	// Detach tag_vip.
	mDetach := ft.MountAction(wire.ActionMountRequest{
		ContextToken: tagTbl.ContextToken,
		MountStack:   []wire.MountFrame{{Action: "detach", RecordKey: "tag_vip"}},
	})
	mDetach.AssertOK()
	ft.SubmitAction(wire.ActionSubmitRequest{
		ActionToken: mDetach.JSON[wire.ActionMountResponse]().ActionToken,
		MountStack:  []wire.MountFrame{{Action: "detach", RecordKey: "tag_vip"}},
	}).AssertOK()
	if _, stillAttached := tags.attached["ord_1"]["tag_vip"]; stillAttached {
		t.Fatalf("expected tag_vip to be detached")
	}
}

// -----------------------------------------------------------------------------
// 7. Bug 3.11: Session Table Preferences Selective Merge & Hidden Columns
// -----------------------------------------------------------------------------

type sessionTableResource struct {
	filago.BaseResource[parityItem]
	repo data.Repository[parityItem]
}

func (r *sessionTableResource) Slug() string                            { return "items" }
func (r *sessionTableResource) Repository() data.Repository[parityItem] { return r.repo }
func (r *sessionTableResource) Table(b *table.Builder[parityItem]) *table.Blueprint {
	return b.
		PersistSession(true).
		PerPage(1).
		Columns(
			table.TextColumn("number").Sortable().Searchable(),
			table.TextColumn("status").Sortable(),
			table.TextColumn("total_cents").Toggleable(),
		).
		Filters(table.SelectFilter("status",
			wire.SelectOption{Value: "paid", Label: "Paid"},
			wire.SelectOption{Value: "pending", Label: "Pending"},
		)).
		Build()
}

func TestSessionTablePreferencesSelectiveMergeAndHiddenColumns(t *testing.T) {
	repo := data.NewMemoryRepository(data.MemoryConfig[parityItem]{
		KeyOf: func(i parityItem) string { return i.ID },
	},
		parityItem{ID: "i1", Number: "A-1", Status: "paid", TotalCents: 100},
		parityItem{ID: "i2", Number: "A-2", Status: "paid", TotalCents: 200},
		parityItem{ID: "i3", Number: "B-1", Status: "pending", TotalCents: 300},
	)

	panel := filago.NewPanel("admin").
		SetPath("/admin").
		Resources(filago.BindResource(&sessionTableResource{repo: repo}))

	ft := filagotest.New(t, panel).ActingAs(parityAdmin{ID: "u1", Name: "Admin"})

	// First visit saves filter, sort, and hidden_columns in session.
	r1 := ft.Visit(`items?filters={"status":"paid"}&sort=number&dir=desc&hidden_columns=total_cents`)
	r1.AssertOK()
	t1 := r1.Prop[wire.TablePayload]("table")
	if t1.Pagination.Total != 2 || t1.Rows[0].Key != "i2" {
		t.Fatalf("expected 2 paid rows sorted desc (i2 first), got total=%d rows=%+v", t1.Pagination.Total, t1.Rows)
	}
	if len(t1.HiddenColumns) != 1 || t1.HiddenColumns[0] != "total_cents" {
		t.Fatalf("expected total_cents hidden, got %+v", t1.HiddenColumns)
	}

	// Second visit with ONLY ?page=2 MUST preserve saved filters, sort, and hidden_columns!
	r2 := ft.Visit("items?page=2")
	r2.AssertOK()
	t2 := r2.Prop[wire.TablePayload]("table")
	if t2.Pagination.Total != 2 || len(t2.Rows) != 1 || t2.Rows[0].Key != "i1" {
		t.Fatalf("expected page 2 to preserve paid filter + desc sort (row i1), got total=%d rows=%+v", t2.Pagination.Total, t2.Rows)
	}
	if len(t2.HiddenColumns) != 1 || t2.HiddenColumns[0] != "total_cents" {
		t.Fatalf("expected hidden_columns preserved on ?page=2, got %+v", t2.HiddenColumns)
	}

	// Reset session preferences via ?reset_table=1 -> all 3 records visible again and no hidden columns.
	r3 := ft.Visit("items?reset_table=1")
	r3.AssertOK()
	t3 := r3.Prop[wire.TablePayload]("table")
	if t3.Pagination.Total != 3 || len(t3.HiddenColumns) != 0 {
		t.Fatalf("expected reset_table=1 to restore 3 rows and 0 hidden columns, got total=%d hidden=%v", t3.Pagination.Total, t3.HiddenColumns)
	}
}

// -----------------------------------------------------------------------------
// 8. Bug 3.12: Singular Resource URLs & Nested parentScopedRepo Tenant Isolation
// -----------------------------------------------------------------------------

type singularSettingsResource struct {
	filago.BaseResource[parityItem]
	repo data.Repository[parityItem]
}

func (r *singularSettingsResource) Slug() string                             { return "settings" }
func (r *singularSettingsResource) Repository() data.Repository[parityItem]  { return r.repo }
func (r *singularSettingsResource) Singular() bool                           { return true }
func (r *singularSettingsResource) SingularRecordKey(context.Context) string { return "singleton" }
func (r *singularSettingsResource) Form(b *schema.Builder[parityItem]) *schema.Blueprint {
	return b.Components(schema.TextInput("number").Required()).Build()
}

type tenantedNestedChild struct {
	ID       string `json:"id"`
	TenantID string `json:"tenant_id"`
	OrgID    string `json:"org_id"`
	Name     string `json:"name"`
}

type tenantedOrgResource struct {
	filago.BaseResource[parityItem]
	repo data.Repository[parityItem]
}

func (r *tenantedOrgResource) Slug() string                            { return "orgs" }
func (r *tenantedOrgResource) Repository() data.Repository[parityItem] { return r.repo }

type tenantedProjectResource struct {
	filago.BaseResource[tenantedNestedChild]
	repo data.Repository[tenantedNestedChild]
}

func (r *tenantedProjectResource) Slug() string                                     { return "projects" }
func (r *tenantedProjectResource) Repository() data.Repository[tenantedNestedChild] { return r.repo }
func (r *tenantedProjectResource) ParentResourceSlug() string                       { return "orgs" }
func (r *tenantedProjectResource) ParentForeignKey() string                         { return "org_id" }
func (r *tenantedProjectResource) Form(b *schema.Builder[tenantedNestedChild]) *schema.Blueprint {
	return b.Components(schema.TextInput("name").Required()).Build()
}

func TestSingularResourceURLsAndNestedTenantIsolation(t *testing.T) {
	settingsRepo := data.NewMemoryRepository(data.MemoryConfig[parityItem]{
		KeyOf: func(i parityItem) string { return i.ID },
	}, parityItem{ID: "singleton", Number: "CFG-1"})

	orgsRepo := data.NewMemoryRepository(data.MemoryConfig[parityItem]{
		KeyOf:    func(i parityItem) string { return i.ID },
		TenantOf: func(i parityItem) string { return i.TenantID },
	}, parityItem{ID: "org_1", TenantID: "t_acme", Number: "Acme Org"})

	projRepo := data.NewMemoryRepository(data.MemoryConfig[tenantedNestedChild]{
		KeyOf:    func(c tenantedNestedChild) string { return c.ID },
		TenantOf: func(c tenantedNestedChild) string { return c.TenantID },
	},
		tenantedNestedChild{ID: "p_acme", TenantID: "t_acme", OrgID: "org_1", Name: "Acme Proj"},
		tenantedNestedChild{ID: "p_globex", TenantID: "t_globex", OrgID: "org_1", Name: "Globex Secret"},
	)

	tp := testTenantProvider{tenants: map[string]testTenant{
		"acme": {ID: "t_acme", Slug: "acme", Name: "Acme"},
	}}

	panel := filago.NewPanel("admin").
		SetPath("/admin").
		Tenant(tp).
		Resources(
			filago.BindResource(&singularSettingsResource{repo: settingsRepo}),
			filago.BindResource(&tenantedOrgResource{repo: orgsRepo}),
			filago.BindResource(&tenantedProjectResource{repo: projRepo}),
		)

	user := testUser{ID: "u1", Name: "Admin", Allow: true, Tenants: []string{"acme"}, CanEdit: true}
	ft := filagotest.New(t, panel).ActingAs(user).Tenant("acme")

	// Singular resource View page emits edit_url without "/singleton" and disables delete.
	view := ft.Visit("settings")
	view.AssertOK()
	view.AssertProp("edit_url", "/admin/acme/settings/edit")
	view.AssertProp("delete_url", "")
	view.AssertProp("can_delete", false)

	// Nested child belonging to another tenant CANNOT be updated through parentScopedRepo.
	ft.Client().PutJSON("/admin/acme/orgs/org_1/projects/p_globex", map[string]any{
		"state": map[string]any{"name": "Hijacked"},
	}).AssertNotFound()

	// Own tenant child CAN be updated cleanly.
	ft.Client().PutJSON("/admin/acme/orgs/org_1/projects/p_acme", map[string]any{
		"state": map[string]any{"name": "Updated Proj"},
	}).AssertOK()
	got, _ := projRepo.Find(context.Background(), "p_acme", "t_acme")
	if got.Name != "Updated Proj" {
		t.Fatalf("expected Updated Proj, got %q", got.Name)
	}
}

// -----------------------------------------------------------------------------
// 9. Native Auth, Register, Password Reset, Email Verification, Profile & MFA
// -----------------------------------------------------------------------------

type mockAuthUser struct {
	ID            string
	Name          string
	Email         string
	Password      string
	EmailVerified bool
	TOTPSecret    string
	MFAEnabled    bool
	RecoveryHash  []string
}

func (u *mockAuthUser) FilagoID() string                            { return u.ID }
func (u *mockAuthUser) FilagoName() string                          { return u.Name }
func (u *mockAuthUser) FilagoAvatarURL() *string                    { return nil }
func (u *mockAuthUser) CanAccessPanel(context.Context, string) bool { return true }

type mockAuthProvider struct {
	filago.BaseAuthProvider
	mu               sync.Mutex
	usersByEmail     map[string]*mockAuthUser
	usersByID        map[string]*mockAuthUser
	resetTokens      map[string]string // token -> email
	verificationSent int
	fixedTime        time.Time
}

func newMockAuthProvider() *mockAuthProvider {
	return &mockAuthProvider{
		usersByEmail: make(map[string]*mockAuthUser),
		usersByID:    make(map[string]*mockAuthUser),
		resetTokens:  make(map[string]string),
		fixedTime:    time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC),
	}
}

func (a *mockAuthProvider) ResolveUser(r *web.Request) (filago.PanelUser, bool) {
	if !r.HasSession() {
		return nil, false
	}
	uid, ok := r.Session().Get("mock_uid").(string)
	if !ok || uid == "" {
		return nil, false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	u, exists := a.usersByID[uid]
	return u, exists
}

func (a *mockAuthProvider) Login(r *web.Request, in filago.LoginInput) (filago.PanelUser, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	u, ok := a.usersByEmail[in.Email]
	if !ok || u.Password != in.Password {
		return nil, filago.ErrInvalidCredentials
	}
	if r.HasSession() {
		r.Session().Put("mock_uid", u.ID)
	}
	return u, nil
}

func (a *mockAuthProvider) Logout(r *web.Request) error {
	if r.HasSession() {
		r.Session().Forget("mock_uid")
	}
	return nil
}

func (a *mockAuthProvider) Register(r *web.Request, in filago.RegisterInput) (filago.PanelUser, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, exists := a.usersByEmail[in.Email]; exists {
		return nil, errors.New("email already taken")
	}
	u := &mockAuthUser{
		ID:            fmt.Sprintf("usr_%d", len(a.usersByID)+1),
		Name:          in.Name,
		Email:         in.Email,
		Password:      in.Password,
		EmailVerified: false,
	}
	a.usersByEmail[in.Email] = u
	a.usersByID[u.ID] = u
	if r.HasSession() {
		r.Session().Put("mock_uid", u.ID)
	}
	return u, nil
}

func (a *mockAuthProvider) SendPasswordReset(_ *web.Request, email string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.resetTokens["reset_tok_123"] = email
	return nil
}

func (a *mockAuthProvider) ResetPassword(_ *web.Request, in filago.ResetPasswordInput) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.resetTokens[in.Token] != in.Email {
		return filago.ErrInvalidResetToken
	}
	u, ok := a.usersByEmail[in.Email]
	if !ok {
		return filago.ErrInvalidResetToken
	}
	u.Password = in.Password
	delete(a.resetTokens, in.Token)
	return nil
}

func (a *mockAuthProvider) SendVerificationEmail(_ *web.Request, _ filago.PanelUser) error {
	a.mu.Lock()
	a.verificationSent++
	a.mu.Unlock()
	return nil
}

func (a *mockAuthProvider) VerifyEmail(_ *web.Request, user filago.PanelUser, id, h string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if user.FilagoID() != id || h != "validhash" {
		return filago.ErrInvalidVerification
	}
	a.usersByID[id].EmailVerified = true
	return nil
}

func (a *mockAuthProvider) IsEmailVerified(_ context.Context, user filago.PanelUser) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if u, ok := a.usersByID[user.FilagoID()]; ok {
		return u.EmailVerified
	}
	return false
}

func (a *mockAuthProvider) UpdateProfile(_ *web.Request, user filago.PanelUser, in filago.ProfileInput) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	u := a.usersByID[user.FilagoID()]
	delete(a.usersByEmail, u.Email)
	u.Name = in.Name
	u.Email = in.Email
	a.usersByEmail[in.Email] = u
	return nil
}

func (a *mockAuthProvider) UpdatePassword(_ *web.Request, user filago.PanelUser, in filago.PasswordUpdateInput) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	u := a.usersByID[user.FilagoID()]
	if u.Password != in.CurrentPassword {
		return filago.ErrInvalidCredentials
	}
	u.Password = in.Password
	return nil
}

func (a *mockAuthProvider) MFAStatus(_ context.Context, user filago.PanelUser) (filago.MFAStatus, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	u := a.usersByID[user.FilagoID()]
	return filago.MFAStatus{
		Enabled:            u.MFAEnabled,
		RecoveryCodesCount: len(u.RecoveryHash),
		EmailVerified:      u.EmailVerified,
	}, nil
}

func (a *mockAuthProvider) SetupTOTP(_ *web.Request, user filago.PanelUser) (filago.TOTPSetup, error) {
	secret, err := security.GenerateTOTPSecret()
	if err != nil {
		return filago.TOTPSetup{}, err
	}
	return filago.TOTPSetup{
		Secret:          secret,
		ProvisioningURI: security.TOTPProvisioningURI(secret, user.FilagoName(), security.TOTPConfig{Issuer: "Filago"}),
	}, nil
}

func (a *mockAuthProvider) EnableTOTP(_ *web.Request, user filago.PanelUser, secret, code string) ([]string, error) {
	if !security.VerifyTOTP(secret, code, a.fixedTime, security.TOTPConfig{}) {
		return nil, filago.ErrInvalidMFACode
	}
	plain, hashes, err := security.GenerateRecoveryCodes(8)
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	u := a.usersByID[user.FilagoID()]
	u.TOTPSecret = secret
	u.MFAEnabled = true
	u.RecoveryHash = hashes
	a.mu.Unlock()
	return plain, nil
}

func (a *mockAuthProvider) DisableMFA(_ *web.Request, user filago.PanelUser, password string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	u := a.usersByID[user.FilagoID()]
	if password == "" || u.Password != password {
		return filago.ErrInvalidCredentials
	}
	u.MFAEnabled = false
	u.TOTPSecret = ""
	u.RecoveryHash = nil
	return nil
}

func (a *mockAuthProvider) VerifyMFA(_ *web.Request, user filago.PanelUser, code string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	u := a.usersByID[user.FilagoID()]
	if security.VerifyTOTP(u.TOTPSecret, code, a.fixedTime, security.TOTPConfig{}) {
		return nil
	}
	if idx := security.VerifyRecoveryCode(code, u.RecoveryHash); idx >= 0 {
		u.RecoveryHash = append(u.RecoveryHash[:idx], u.RecoveryHash[idx+1:]...)
		return nil
	}
	return filago.ErrInvalidMFACode
}

func TestNativeAuthRegisterPasswordResetEmailVerifyProfileAndMFA(t *testing.T) {
	ap := newMockAuthProvider()
	panel := filago.NewPanel("admin").
		SetPath("/admin").
		Login().
		Registration().
		PasswordReset().
		EmailVerification().
		Profile().
		MFA().
		WithAuthProvider(ap)

	ft := filagotest.New(t, panel)

	// 1. Unauthenticated browser request redirects to /admin/login; JSON/Inertia gets 401.
	ft.Client().WithoutRedirects().WithHeader("Accept", "text/html").Get("/admin").
		AssertRedirect("/admin/login")
	ft.Visit("").AssertUnauthorized()

	// 2. Register a new account -> sends verification email, redirects to /admin/email/verify.
	regRes := ft.Client().PostJSON("/admin/register", filago.RegisterInput{
		Name:                 "Ada Lovelace",
		Email:                "ada@example.com",
		Password:             "secretpass123",
		PasswordConfirmation: "secretpass123",
	})
	regRes.AssertCreated().AssertJSONPath("redirect_url", "/admin/email/verify")

	// Unverified browser is redirected to /admin/email/verify; Inertia/JSON gets 403.
	ft.Client().WithoutRedirects().WithHeader("Accept", "text/html").Get("/admin").
		AssertRedirect("/admin/email/verify")
	ft.Visit("").AssertForbidden()

	// Resend verification & verify email link.
	ft.Client().PostJSON("/admin/email/verification-notification", map[string]any{}).AssertOK()
	ft.Client().GetJSON("/admin/email/verify/usr_1/wronghash").AssertForbidden()
	ft.Client().GetJSON("/admin/email/verify/usr_1/validhash").AssertOK().AssertJSONPath("verified", true)

	// Now Dashboard succeeds and exposes AuthURLs + ProfileURL + LogoutURL!
	dash := ft.Visit("")
	dash.AssertOK()
	dash.AssertProp("filago.panel.auth_urls.login", "/admin/login")
	dash.AssertProp("filago.panel.auth_urls.profile", "/admin/profile")
	dash.AssertProp("filago.auth.profile_url", "/admin/profile")
	dash.AssertProp("filago.auth.logout_url", "/admin/logout")

	// 3. Profile view, update, and password change.
	ft.VisitProfile().AssertOK().AssertInertia("Filago/Profile")
	ft.Client().PutJSON("/admin/profile", filago.ProfileInput{
		Name:  "Ada Byron",
		Email: "ada.byron@example.com",
	}).AssertOK()
	ft.Client().PutJSON("/admin/profile/password", filago.PasswordUpdateInput{
		CurrentPassword:      "secretpass123",
		Password:             "newsecretpass456",
		PasswordConfirmation: "newsecretpass456",
	}).AssertOK()

	// 4. Enable TOTP MFA on Profile (verify both qr_uri and provisioning_uri + unified POST /admin/profile/mfa).
	setupRes := ft.Client().PostJSON("/admin/profile/mfa", map[string]any{"action": "setup"})
	setupRes.AssertOK()
	setup := setupRes.JSON[struct {
		Secret          string `json:"secret"`
		QRURI           string `json:"qr_uri"`
		ProvisioningURI string `json:"provisioning_uri"`
	}]()
	if setup.Secret == "" || !strings.HasPrefix(setup.QRURI, "otpauth://totp/") || setup.QRURI != setup.ProvisioningURI {
		t.Fatalf("expected valid TOTP setup with qr_uri, got %+v", setup)
	}
	validCode, err := security.GenerateTOTP(setup.Secret, ap.fixedTime, security.TOTPConfig{})
	if err != nil {
		t.Fatalf("GenerateTOTP: %v", err)
	}
	enableRes := ft.Client().PostJSON("/admin/profile/mfa", map[string]any{
		"action": "confirm",
		"code":   validCode, // relies on pending session secret!
	})
	enableRes.AssertOK().AssertJSONPath("enabled", true).AssertJSONPath("confirmed", true)
	recoveryCodes := enableRes.JSON[struct {
		RecoveryCodes []string `json:"recovery_codes"`
	}]().RecoveryCodes
	if len(recoveryCodes) != 8 {
		t.Fatalf("expected 8 recovery codes, got %d", len(recoveryCodes))
	}

	// 5. Logout, Password Reset, and Login with MFA challenge!
	ft.Logout().AssertOK()
	ft.Visit("").AssertUnauthorized()

	ft.Client().PostJSON("/admin/password-reset", map[string]any{"email": "ada.byron@example.com"}).AssertOK()
	ft.Client().PostJSON("/admin/password-reset/reset_tok_123", filago.ResetPasswordInput{
		Email:                "ada.byron@example.com",
		Password:             "resetpass789",
		PasswordConfirmation: "resetpass789",
	}).AssertOK()

	// Login with old password fails (422); login with reset password requires MFA!
	ft.Login("ada.byron@example.com", "newsecretpass456").AssertUnprocessable()
	loginRes := ft.Login("ada.byron@example.com", "resetpass789")
	loginRes.AssertOK().AssertJSONPath("mfa_required", true).AssertJSONPath("redirect_url", "/admin/mfa")

	// Before MFA verification, /admin redirects browser to /admin/mfa and blocks Inertia with 403.
	ft.Client().WithoutRedirects().WithHeader("Accept", "text/html").Get("/admin").
		AssertRedirect("/admin/mfa")
	ft.Visit("").AssertForbidden()

	// Wrong MFA code returns 422; valid recovery_code unlocks panel (and is single-use!).
	ft.Client().PostJSON("/admin/mfa", map[string]any{"code": "000000"}).AssertUnprocessable()
	ft.Client().PostJSON("/admin/mfa", map[string]any{"recovery_code": recoveryCodes[0]}).AssertOK().AssertJSONPath("verified", true)
	ft.Visit("").AssertOK()

	// Disabling MFA requires the current password (empty or wrong password -> 422).
	ft.Client().DeleteJSON("/admin/profile/mfa").AssertUnprocessable()
	ft.Client().PostJSON("/admin/profile/mfa", map[string]any{
		"action":   "disable",
		"password": "wrong-password",
	}).AssertUnprocessable()
	ft.Client().PostJSON("/admin/profile/mfa", map[string]any{
		"action":   "disable",
		"password": "resetpass789",
	}).AssertOK().AssertJSONPath("enabled", false)
}

// Also verify LaravelAuthProvider[U] against real go.laravel.com/auth.Session + SQLite DB.
type laravelDemoUser struct {
	ID            int64   `db:"id"`
	Name          string  `db:"name"`
	Email         string  `db:"email"`
	Password      string  `db:"password"`
	RememberToken *string `db:"remember_token"`
}

func (laravelDemoUser) TableName() string                             { return "users" }
func (u laravelDemoUser) FilagoID() string                            { return fmt.Sprintf("%d", u.ID) }
func (u laravelDemoUser) FilagoName() string                          { return u.Name }
func (u laravelDemoUser) FilagoAvatarURL() *string                    { return nil }
func (u laravelDemoUser) CanAccessPanel(context.Context, string) bool { return true }

func TestLaravelAuthProviderWithSessionGuard(t *testing.T) {
	usersMigration := db.Migration{
		Name: "0001_create_users_table",
		Run: func(ctx context.Context) error {
			return dbschema.Create(ctx, "users", func(tbl *dbschema.Blueprint) {
				tbl.ID()
				tbl.String("name")
				tbl.String("email").Unique()
				tbl.String("password")
				tbl.String("remember_token").Nullable()
			})
		},
	}

	panel := filago.NewPanel("admin").
		SetPath("/admin").
		Login().
		Profile()
	filago.WithLaravelAuth[laravelDemoUser](panel)

	appCfg := laraveltest.Config()
	appCfg.Database.URL = "sqlite::memory:"
	client := laraveltest.New(t, laravel.Options{
		Config:     appCfg,
		Drivers:    []db.Driver{sqlite.Driver},
		Migrations: []db.Migration{usersMigration},
		Packages:   []laravel.Package{filago.Package(panel).WithoutMigrations()},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Web.Append(auth.Session[laravelDemoUser]{})
			m.Web.Append(inertia.Middleware{})
		},
	}, laraveltest.RefreshDatabase)

	hashed, err := hash.Make(client.Context(), "supersecret123")
	if err != nil {
		t.Fatalf("hash.Make: %v", err)
	}
	u := laravelDemoUser{Name: "Grace Hopper", Email: "grace@example.com", Password: hashed}
	if err := model.Create(client.Context(), &u); err != nil {
		t.Fatalf("model.Create: %v", err)
	}

	client.PostJSON("/admin/login", filago.LoginInput{
		Email:    "grace@example.com",
		Password: "supersecret123",
	}).AssertOK().AssertJSONPath("user.name", "Grace Hopper")

	client.WithHeader("X-Inertia", "true").Get("/admin").AssertOK().
		AssertProp("filago.auth.user.name", "Grace Hopper")

	client.PostJSON("/admin/logout", map[string]any{}).AssertOK()
	client.WithHeader("X-Inertia", "true").Get("/admin").AssertUnauthorized()
}

// -----------------------------------------------------------------------------
// 10. Multi-Tenancy Lifecycle (Register, Profile, Billing, Subdomain) + Nav/Notifs
// -----------------------------------------------------------------------------

type fullTenantProvider struct {
	mu           sync.Mutex
	tenants      map[string]testTenant
	subscribed   map[string]bool
	subdomainPat string
}

func (tp *fullTenantProvider) SlugParam() string { return "tenant" }
func (tp *fullTenantProvider) TenantDomainPattern() string {
	return tp.subdomainPat
}
func (tp *fullTenantProvider) ResolveTenant(r *web.Request) (filago.Tenant, error) {
	tp.mu.Lock()
	defer tp.mu.Unlock()
	t, ok := tp.tenants[r.PathValue("tenant")]
	if !ok {
		return nil, data.ErrNotFound
	}
	return t, nil
}
func (tp *fullTenantProvider) UserTenants(_ context.Context, _ filago.PanelUser) ([]filago.Tenant, error) {
	tp.mu.Lock()
	defer tp.mu.Unlock()
	out := make([]filago.Tenant, 0, len(tp.tenants))
	for _, t := range tp.tenants {
		out = append(out, t)
	}
	return out, nil
}
func (tp *fullTenantProvider) CanAccessTenant(_ context.Context, _ filago.PanelUser, tenantID string) bool {
	tp.mu.Lock()
	defer tp.mu.Unlock()
	for _, t := range tp.tenants {
		if t.ID == tenantID {
			return true
		}
	}
	return false
}
func (tp *fullTenantProvider) RegisterTenantSchema() *schema.Blueprint {
	return schema.NewBlueprint(
		schema.TextInput("name").Required(),
		schema.TextInput("slug").Required(),
	)
}
func (tp *fullTenantProvider) CreateTenant(_ context.Context, _ filago.PanelUser, state map[string]any) (filago.Tenant, error) {
	tp.mu.Lock()
	defer tp.mu.Unlock()
	t := testTenant{
		ID:   "org_" + fmt.Sprint(state["slug"]),
		Slug: fmt.Sprint(state["slug"]),
		Name: fmt.Sprint(state["name"]),
	}
	tp.tenants[t.Slug] = t
	tp.subscribed[t.ID] = true
	return t, nil
}
func (tp *fullTenantProvider) TenantProfileSchema() *schema.Blueprint {
	return schema.NewBlueprint(schema.TextInput("name").Required())
}
func (tp *fullTenantProvider) HydrateTenant(_ context.Context, tenant filago.Tenant) (map[string]any, error) {
	return map[string]any{"name": tenant.TenantName()}, nil
}
func (tp *fullTenantProvider) UpdateTenant(_ context.Context, tenant filago.Tenant, state map[string]any) error {
	tp.mu.Lock()
	defer tp.mu.Unlock()
	t := tp.tenants[tenant.TenantSlug()]
	t.Name = fmt.Sprint(state["name"])
	tp.tenants[t.Slug] = t
	return nil
}
func (tp *fullTenantProvider) BillingURL(_ context.Context, tenant filago.Tenant) string {
	return "https://billing.example.com/" + tenant.TenantSlug()
}
func (tp *fullTenantProvider) EnsureSubscribed(_ *web.Request, tenant filago.Tenant) *web.Response {
	tp.mu.Lock()
	ok := tp.subscribed[tenant.TenantID()]
	tp.mu.Unlock()
	if !ok {
		return web.Redirect("https://billing.example.com/" + tenant.TenantSlug())
	}
	return nil
}

func TestMultiTenancyRegistrationProfileBillingSubdomainNavAndNotifications(t *testing.T) {
	tp := &fullTenantProvider{
		tenants: map[string]testTenant{
			"acme":   {ID: "org_acme", Slug: "acme", Name: "Acme"},
			"unpaid": {ID: "org_unpaid", Slug: "unpaid", Name: "Unpaid Org"},
		},
		subscribed: map[string]bool{
			"org_acme":   true,
			"org_unpaid": false,
		},
	}

	panel := filago.NewPanel("admin").
		SetPath("/admin").
		Tenant(tp).
		SubNavigationPosition("top").
		DatabaseNotifications(true, "30s").
		TenantMenuItems(wire.UserMenuItem{Label: "Billing Portal", URL: "/billing"}).
		NavigationGroups(filago.NavGroupConfig{Label: "Links", Icon: "heroicon-o-link", Collapsible: true, Collapsed: true, Sort: 50}).
		NavigationItems(wire.NavItem{Label: "Docs", URL: "https://docs.example.com", Group: "Links", External: true, OpenInNewTab: true})

	admin := parityAdmin{ID: "usr_1", Name: "Admin"}
	ft := filagotest.New(t, panel,
		filagotest.WithMigrations(),
		filagotest.WithSQLite(),
	).ActingAs(admin).Tenant("acme")

	// Seed 2 unread notifications in DB to verify UnreadNotificationsCount & DELETE endpoints.
	bc := notify.NewLaravelBroadcaster()
	if err := bc.SendDatabase(ft.Client().Context(), "usr_1", "org_acme", notify.Info("First").ID("n1").Build()); err != nil {
		t.Fatalf("SendDatabase n1: %v", err)
	}
	if err := bc.SendDatabase(ft.Client().Context(), "usr_1", "org_acme", notify.Info("Second").ID("n2").Build()); err != nil {
		t.Fatalf("SendDatabase n2: %v", err)
	}

	// 1. Subscribed tenant loads Dashboard with all tenancy URLs, nav group config, & unread count = 2.
	dash := ft.Visit("")
	dash.AssertOK()
	dash.AssertProp("filago.auth.tenant_registration_url", "/admin/tenants/new")
	dash.AssertProp("filago.auth.tenant_profile_url", "/admin/acme/tenant-profile")
	dash.AssertProp("filago.auth.tenant_billing_url", "https://billing.example.com/acme")
	dash.AssertProp("filago.auth.tenant_menu.0.label", "Billing Portal")
	dash.AssertProp("filago.panel.sub_navigation_position", "top")
	dash.AssertProp("filago.panel.database_notifications", true)
	dash.AssertProp("filago.panel.notifications_poll_interval", "30s")
	dash.AssertProp("filago.panel.unread_notifications_count", float64(2))

	// Delete single notification & clear remaining.
	ft.Client().DeleteJSON("/admin/acme/_notifications/n1").AssertNoContent()
	ft.Visit("").AssertProp("filago.panel.unread_notifications_count", float64(1))
	ft.Client().DeleteJSON("/admin/acme/_notifications").AssertNoContent()
	ft.Visit("").AssertProp("filago.panel.unread_notifications_count", float64(0))

	// 2. Unsubscribed tenant is redirected by TenantBillingProvider.EnsureSubscribed.
	ft.Client().WithoutRedirects().Get("/admin/unpaid").
		AssertRedirect("https://billing.example.com/unpaid")

	// 3. Tenant Registration creates a new workspace.
	ft.Client().WithHeader("X-Inertia", "true").Get("/admin/tenants/new").
		AssertOK().AssertInertia("Filago/TenantForm").
		AssertProp("mode", "register")
	ft.Client().PostJSON("/admin/tenants/new", map[string]any{
		"state": map[string]any{"name": "Stark Industries", "slug": "stark"},
	}).AssertCreated().AssertJSONPath("redirect_url", "/admin/stark").AssertJSONPath("slug", "stark")

	// 4. Tenant Profile hydrates and updates workspace settings.
	ft.Visit("tenant-profile").AssertOK().AssertInertia("Filago/TenantForm").
		AssertProp("mode", "profile").
		AssertProp("schema.state.name", "Acme")
	ft.Client().PutJSON("/admin/acme/tenant-profile", map[string]any{
		"state": map[string]any{"name": "Acme Corp Updated"},
	}).AssertOK()
	if tp.tenants["acme"].Name != "Acme Corp Updated" {
		t.Fatalf("expected updated tenant name, got %+v", tp.tenants["acme"])
	}

	// 5. SubdomainTenantProvider mounts panel without path slug prefix.
	subTP := &fullTenantProvider{
		tenants:      map[string]testTenant{"acme": {ID: "org_acme", Slug: "acme", Name: "Acme"}},
		subscribed:   map[string]bool{"org_acme": true},
		subdomainPat: "{tenant}.example.com",
	}
	subPanel := filago.NewPanel("sub").
		SetPath("/admin").
		Tenant(subTP).
		UserResolver(func(*web.Request) (filago.PanelUser, bool) { return admin, true })

	subClient := laraveltest.New(t, laravel.Options{
		Config:   laraveltest.Config(),
		Packages: []laravel.Package{filago.Package(subPanel).WithoutMigrations()},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Web.Append(inertia.Middleware{})
		},
	})
	subRes := subClient.WithHeader("X-Inertia", "true").Get("http://acme.example.com/admin")
	subRes.AssertOK().AssertProp("filago.auth.tenant.slug", "acme")
}

// -----------------------------------------------------------------------------
// 11. Breadcrumbs & Sub-Navigation (Clusters, Nested, RecordTitleResource)
// -----------------------------------------------------------------------------

type titledOrgResource struct {
	filago.BaseResource[parityItem]
	repo data.Repository[parityItem]
}

func (r *titledOrgResource) Slug() string                            { return "orgs" }
func (r *titledOrgResource) ClusterSlug() string                     { return "directory" }
func (r *titledOrgResource) Repository() data.Repository[parityItem] { return r.repo }
func (r *titledOrgResource) RecordTitle(rec parityItem) string       { return rec.Number }

type titledProjectResource struct {
	filago.BaseResource[tenantedNestedChild]
	repo data.Repository[tenantedNestedChild]
}

func (r *titledProjectResource) Slug() string                                     { return "projects" }
func (r *titledProjectResource) ClusterSlug() string                              { return "directory" }
func (r *titledProjectResource) ParentResourceSlug() string                       { return "orgs" }
func (r *titledProjectResource) ParentForeignKey() string                         { return "org_id" }
func (r *titledProjectResource) Repository() data.Repository[tenantedNestedChild] { return r.repo }
func (r *titledProjectResource) RecordTitle(rec tenantedNestedChild) string       { return rec.Name }

func TestBreadcrumbsAndSubNavigationForClustersNestedAndRecordTitles(t *testing.T) {
	orgs := data.NewMemoryRepository(data.MemoryConfig[parityItem]{
		KeyOf: func(i parityItem) string { return i.ID },
	}, parityItem{ID: "org_1", Number: "Acme Holdings"})

	projs := data.NewMemoryRepository(data.MemoryConfig[tenantedNestedChild]{
		KeyOf: func(c tenantedNestedChild) string { return c.ID },
	}, tenantedNestedChild{ID: "prj_1", OrgID: "org_1", Name: "Apollo Launch"})

	panel := filago.NewPanel("admin").
		SetPath("/admin").
		BrandName("Ops").
		Clusters(filago.Cluster{Slug: "directory", Title: "Directory", Sort: 1}).
		Resources(
			filago.BindResource(&titledOrgResource{repo: orgs}),
			filago.BindResource(&titledProjectResource{repo: projs}),
		)

	ft := filagotest.New(t, panel).ActingAs(parityAdmin{ID: "u1", Name: "Admin"})

	// Viewing clustered parent record includes Cluster crumb, RecordTitle crumb, and automatic SubNavigation (View, Edit, Projects).
	viewOrg := ft.Visit("directory/orgs/org_1")
	viewOrg.AssertOK()
	crumbs := viewOrg.Prop[[]wire.Breadcrumb]("filago.breadcrumbs")
	wantLabels := []string{"Ops", "Directory", "Orgs", "Acme Holdings"}
	if len(crumbs) != len(wantLabels) {
		t.Fatalf("expected breadcrumbs %v, got %+v", wantLabels, crumbs)
	}
	for i, w := range wantLabels {
		if crumbs[i].Label != w {
			t.Fatalf("crumb[%d] = %q, want %q", i, crumbs[i].Label, w)
		}
	}
	subNav := viewOrg.Prop[[]wire.NavItem]("filago.sub_navigation")
	if len(subNav) != 3 || subNav[0].Label != "View" || subNav[1].Label != "Edit" || subNav[2].Label != "Projects" {
		t.Fatalf("expected View/Edit/Projects sub-navigation, got %+v", subNav)
	}

	// Editing nested child record includes full chain: Ops -> Directory -> Orgs -> Acme Holdings -> Projects -> Apollo Launch -> Edit.
	editProj := ft.Visit("directory/orgs/org_1/projects/prj_1/edit")
	editProj.AssertOK()
	nestedCrumbs := editProj.Prop[[]wire.Breadcrumb]("filago.breadcrumbs")
	wantNested := []string{"Ops", "Directory", "Orgs", "Acme Holdings", "Projects", "Apollo Launch", "Edit"}
	if len(nestedCrumbs) != len(wantNested) {
		t.Fatalf("expected nested breadcrumbs %v, got %+v", wantNested, nestedCrumbs)
	}
	for i, w := range wantNested {
		if nestedCrumbs[i].Label != w {
			t.Fatalf("nested crumb[%d] = %q, want %q", i, nestedCrumbs[i].Label, w)
		}
	}
}

// -----------------------------------------------------------------------------
// 12. Page Forms, Page Actions, Dashboard Actions, Bulk Select-All & Transfers
// -----------------------------------------------------------------------------

func TestPageFormsPageActionsDashboardActionsBulkSelectAllAndTransfers(t *testing.T) {
	var savedSettings map[string]any
	var pageActionRan, dashActionRan bool

	settingsPage := filago.NewPage("settings", "App Settings").
		WithSchema(schema.NewBlueprint(
			schema.TextInput("site_name").Required().Live().AfterStateUpdated(func(ec *schema.EvalContext, _, newVal any) error {
				ec.Set("slug", strings.ToLower(strings.ReplaceAll(fmt.Sprint(newVal), " ", "-")))
				return nil
			}),
			schema.TextInput("slug"),
		)).
		InitialState(func(_ *web.Request) (map[string]any, error) {
			return map[string]any{"site_name": "Initial"}, nil
		}).
		OnSubmit(func(_ *web.Request, state map[string]any) error {
			savedSettings = state
			return nil
		}).
		WithActions(
			action.New("clear_cache").AsHeader().WithLabel("Clear Cache").
				RequiresConfirmation("Clear Cache", "Flush all caches?").
				WithRun(func(_ *schema.EvalContext, _ map[string]any) (action.Outcome, error) {
					pageActionRan = true
					return action.Close().WithNotification(notify.Success("Cache cleared").Build()), nil
				}),
		).
		HeaderWidgets(widget.NewStatsOverview("pg_hdr", func(context.Context, map[string]any) ([]wire.StatItem, error) {
			return []wire.StatItem{widget.Stat("Status", "Healthy")}, nil
		}))

	dashPage := filago.NewDashboard("Executive Dashboard",
		widget.NewStatsOverview("dash_kpi", func(context.Context, map[string]any) ([]wire.StatItem, error) {
			return []wire.StatItem{widget.Stat("KPI", "42")}, nil
		}).WithLiveEvents("filago.resource.changed"),
	).
		WithFiltersSchema(schema.NewBlueprint(
			schema.TextInput("period").Live().AfterStateUpdated(func(ec *schema.EvalContext, _, newVal any) error {
				ec.Set("label", "Period: "+fmt.Sprint(newVal))
				return nil
			}),
			schema.TextInput("label"),
		)).
		WithActions(
			action.New("sync_metrics").AsHeader().WithLabel("Sync").
				RequiresConfirmation("Sync", "Sync now?").
				WithRun(func(_ *schema.EvalContext, _ map[string]any) (action.Outcome, error) {
					dashActionRan = true
					return action.Close(), nil
				}),
		)

	itemsRepo := data.NewMemoryRepository(data.MemoryConfig[parityItem]{
		KeyOf: func(i parityItem) string { return i.ID },
	},
		parityItem{ID: "b1", Number: "B-1", Status: "pending"},
		parityItem{ID: "b2", Number: "B-2", Status: "pending"},
		parityItem{ID: "b3", Number: "B-3", Status: "pending"},
		parityItem{ID: "b4", Number: "B-4", Status: "paid"},
	)

	panel := filago.NewPanel("admin").
		SetPath("/admin").
		Pages(dashPage, settingsPage).
		Resources(filago.BindResource(&sessionTableResource{repo: itemsRepo}))

	owner := parityAdmin{ID: "usr_owner", Name: "Owner"}
	other := parityAdmin{ID: "usr_other", Name: "Other"}
	ft := filagotest.New(t, panel,
		filagotest.WithMigrations(),
		filagotest.WithSQLite(),
		filagotest.WithLaravelOptions(laraveltest.FakeDisk("local")),
	).ActingAs(owner)

	// 1. Custom Page Form GET + /_schema/evaluate + POST validation + POST submit + Page Action.
	pg := ft.Visit("settings")
	pg.AssertOK()
	pg.AssertProp("schema.state.site_name", "Initial")
	pg.AssertProp("header_widgets.0.id", "pg_hdr")
	pgTok := filagotest.SchemaToken(t, pg)

	ft.EvaluateSchema(wire.SchemaEvalRequest{
		ContextToken: pgTok,
		Revision:     2,
		TriggerPath:  "site_name",
		TriggerEvent: "change",
		State:        map[string]any{"site_name": "Acme Cloud"},
	}).AssertOK().AssertJSONPath("state_patch.slug", "acme-cloud")

	filagotest.AssertValidationError(t, ft.Client().PostJSON("/admin/settings", map[string]any{
		"state": map[string]any{"site_name": ""},
	}), "site_name")

	ft.Client().PostJSON("/admin/settings", map[string]any{
		"state": map[string]any{"site_name": "Acme Cloud", "slug": "acme-cloud"},
	}).AssertOK().AssertJSONPath("ok", true)
	if savedSettings["site_name"] != "Acme Cloud" {
		t.Fatalf("expected OnSubmit savedSettings, got %+v", savedSettings)
	}

	mPgAct := ft.MountAction(wire.ActionMountRequest{
		ContextToken: pgTok,
		MountStack:   []wire.MountFrame{{Action: "clear_cache"}},
	})
	mPgAct.AssertOK()
	ft.SubmitAction(wire.ActionSubmitRequest{
		ActionToken: mPgAct.JSON[wire.ActionMountResponse]().ActionToken,
		MountStack:  []wire.MountFrame{{Action: "clear_cache"}},
	}).AssertOK()
	if !pageActionRan {
		t.Fatalf("expected custom page action to execute")
	}

	// 2. Dashboard Page Action + Reactive Dashboard Filter Schema.
	dash := ft.Visit("")
	dash.AssertOK()
	dashTok := dash.Prop[string]("context_token")
	ft.EvaluateSchema(wire.SchemaEvalRequest{
		ContextToken: dashTok,
		Revision:     2,
		TriggerPath:  "period",
		TriggerEvent: "change",
		State:        map[string]any{"period": "Q4"},
	}).AssertOK().AssertJSONPath("state_patch.label", "Period: Q4")

	mDashAct := ft.MountAction(wire.ActionMountRequest{
		ContextToken: dashTok,
		MountStack:   []wire.MountFrame{{Action: "sync_metrics"}},
	})
	mDashAct.AssertOK()
	ft.SubmitAction(wire.ActionSubmitRequest{
		ActionToken: mDashAct.JSON[wire.ActionMountResponse]().ActionToken,
		MountStack:  []wire.MountFrame{{Action: "sync_metrics"}},
	}).AssertOK()
	if !dashActionRan {
		t.Fatalf("expected dashboard action to execute")
	}

	// 3. Bulk SelectAll across pages deletes ALL 3 matching "pending" records (even though PerPage == 1)
	//    while leaving the "paid" record b4 untouched!
	idx := ft.VisitResource("items")
	tblTok := filagotest.TableToken(t, idx)
	mBulk := ft.MountAction(wire.ActionMountRequest{
		ContextToken: tblTok,
		MountStack:   []wire.MountFrame{{Action: "bulk_delete"}},
		SelectAll:    true,
		TableQuery:   &wire.TableQueryState{Filters: map[string]any{"status": "pending"}},
	})
	mBulk.AssertOK()
	ft.SubmitAction(wire.ActionSubmitRequest{
		ActionToken: mBulk.JSON[wire.ActionMountResponse]().ActionToken,
		MountStack:  []wire.MountFrame{{Action: "bulk_delete"}},
		SelectAll:   true,
		TableQuery:  &wire.TableQueryState{Filters: map[string]any{"status": "pending"}},
	}).AssertOK()

	remaining, _ := itemsRepo.Paginate(context.Background(), data.QuerySpec{Page: 1, PerPage: 10}, nil)
	if remaining.Total != 1 || remaining.Items[0].ID != "b4" {
		t.Fatalf("expected only paid record b4 to remain after select-all bulk delete, got %+v", remaining.Items)
	}

	// 4. Export download & Import failed-rows download enforce user ownership.
	if err := storage.Put(ft.Client().Context(), "exports/orders.csv", []byte("id,number\n1,INV-1\n")); err != nil {
		t.Fatalf("storage.Put export: %v", err)
	}
	if err := action.CreateExportRecord(ft.Client().Context(), action.ExportRecord{
		ID:       "exp_1",
		UserID:   "usr_owner",
		Exporter: "orders",
		FileDisk: "local",
		FileName: "exports/orders.csv",
		Status:   "completed",
	}); err != nil {
		t.Fatalf("CreateExportRecord: %v", err)
	}
	if err := storage.Put(ft.Client().Context(), "filago-imports/imp_1-failed.csv", []byte("row,error\n2,invalid\n")); err != nil {
		t.Fatalf("storage.Put failed rows: %v", err)
	}
	if err := action.CreateImportRecord(ft.Client().Context(), action.ImportRecord{
		ID:       "imp_1",
		UserID:   "usr_owner",
		Importer: "orders",
		FileName: "orders.csv",
		Status:   "completed",
	}); err != nil {
		t.Fatalf("CreateImportRecord: %v", err)
	}

	ft.Client().Get("/admin/_exports/download?id=exp_1").AssertOK().AssertSee("INV-1")
	ft.Client().Get("/admin/_imports/failed?id=imp_1").AssertOK().AssertSee("2,invalid")

	ft.ActingAs(other)
	ft.Client().Get("/admin/_exports/download?id=exp_1").AssertNotFound()
	ft.Client().Get("/admin/_imports/failed?id=imp_1").AssertNotFound()
}

func actionNameSet(actions []wire.ActionDescriptor) map[string]bool {
	out := make(map[string]bool, len(actions))
	for _, a := range actions {
		out[a.Name] = true
	}
	return out
}
