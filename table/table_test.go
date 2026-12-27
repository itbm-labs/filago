package table_test

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/table"
	"github.com/itbm-labs/filago/wire"
)

type orderRecord struct {
	ID         string `json:"id"`
	TenantID   string `json:"tenant_id"`
	Number     string `json:"number"`
	Status     string `json:"status"`
	TotalCents int64  `json:"total_cents"`
	LineItems  int    `json:"line_items"`
}

func buildOrdersTable() *table.Blueprint {
	return table.NewBuilder[orderRecord]("orders_index").
		PersistSession(true).
		DefaultSort("total_cents", "desc").
		Tabs(
			table.Tab[orderRecord]{Key: "all", Label: "All", Badge: "3"},
			table.Tab[orderRecord]{Key: "unpaid", Label: "Unpaid", Color: "warning"},
		).
		Columns(
			table.TextColumn("number").Label("Order #").Sortable().Searchable().Copyable(),
			table.SelectColumn("status").Label("Status").Sortable().
				Options(
					wire.SelectOption{Value: "pending", Label: "Pending", Color: "warning"},
					wire.SelectOption{Value: "paid", Label: "Paid", Color: "success"},
				).
				ValidateCell(func(rec any, newVal any) error {
					ord := rec.(orderRecord)
					if newVal == "paid" && ord.LineItems == 0 {
						return errors.New("Cannot mark an order with zero line items as paid.")
					}
					return nil
				}),
			table.TextColumn("total_cents").Label("Total").Sortable().Money("£", 100).
				Summarize(table.Sum().Label("Total").Money("£", 100), table.Range().Money("£", 100)),
		).
		Filters(
			table.SelectFilter("status",
				wire.SelectOption{Value: "pending", Label: "Pending"},
				wire.SelectOption{Value: "paid", Label: "Paid"},
			).Multiple(),
			table.QueryBuilderFilter("qb",
				table.QueryBuilderRule{Column: "total_cents", Label: "Total", Operators: []string{"gt", "lt", "eq"}},
				table.QueryBuilderRule{Column: "number", Label: "Order #", Operators: []string{"contains", "eq"}},
			),
			table.TrashedFilter(),
		).
		Groups(table.GroupConfig{Key: "status", Label: "Status", Collapsible: true}).
		RowActions(func(_ context.Context, _ orderRecord, key string) []wire.ActionDescriptor {
			return []wire.ActionDescriptor{
				{Name: "view", Label: "View", URL: "/admin/acme/orders/" + key, OpensModal: false},
				{Name: "refund", Label: "Refund", Color: "danger", OpensModal: true},
			}
		}).
		Build()
}

func TestTableExecuteQueryBuilderSummariesAndSession(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	bp := buildOrdersTable()
	repo := data.NewMemoryRepository(data.MemoryConfig[orderRecord]{
		KeyOf:    func(o orderRecord) string { return o.ID },
		TenantOf: func(o orderRecord) string { return o.TenantID },
		TabPredicates: map[string]func(orderRecord) bool{
			"unpaid": func(o orderRecord) bool { return o.Status == "pending" },
		},
	},
		orderRecord{ID: "ord_101", TenantID: "org_1", Number: "INV-101", Status: "pending", TotalCents: 100000, LineItems: 0},
		orderRecord{ID: "ord_102", TenantID: "org_1", Number: "INV-102", Status: "paid", TotalCents: 1842000, LineItems: 3},
		orderRecord{ID: "ord_103", TenantID: "org_1", Number: "INV-103", Status: "pending", TotalCents: 250000, LineItems: 2},
	)

	// Persist preferences in session, then reload without query params.
	store := table.NewMemorySessionStore()
	saved := table.MergeSessionPreferences(bp, store, "usr_1", table.RequestParams{
		TenantID: "org_1",
		Filters: map[string]any{
			"qb": map[string]any{
				"combiner": "or",
				"children": []any{
					map[string]any{"key": "number", "operator": "contains", "value": "102"},
					map[string]any{"key": "total_cents", "operator": "gt", "value": 200000},
					// Disallowed column injected by tampered client must be silently ignored.
					map[string]any{"key": "secret_col", "operator": "eq", "value": "hack"},
				},
			},
		},
		GroupBy:      "status",
		ExplicitKeys: map[string]bool{"filters": true, "group_by": true},
	})

	reloaded := table.MergeSessionPreferences(bp, store, "usr_1", table.RequestParams{
		TenantID: "org_1",
	})
	if reloaded.GroupBy != "status" || len(reloaded.Filters) != 1 {
		t.Fatalf("expected persisted session preferences, got %+v", reloaded)
	}

	payload, err := table.Execute(ctx, bp, repo, saved)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if payload.Pagination.Total != 2 || len(payload.Rows) != 2 {
		t.Fatalf("expected 2 matching rows, got total=%d rows=%d", payload.Pagination.Total, len(payload.Rows))
	}
	if payload.Rows[0].Key != "ord_102" || payload.Rows[0].Group != "paid" {
		t.Fatalf("unexpected first row: %+v", payload.Rows[0])
	}
	if len(payload.Summaries["total_cents"]) != 2 || payload.Summaries["total_cents"][0].Formatted != "£20,920.00" {
		t.Fatalf("unexpected summaries: %+v", payload.Summaries)
	}
}

func TestInlineCellMutationRollbackAndAuthorization(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	bp := buildOrdersTable()
	repo := data.NewMemoryRepository(data.MemoryConfig[orderRecord]{
		KeyOf:    func(o orderRecord) string { return o.ID },
		TenantOf: func(o orderRecord) string { return o.TenantID },
	},
		orderRecord{ID: "ord_101", TenantID: "org_1", Number: "INV-101", Status: "pending", TotalCents: 10000, LineItems: 0},
		orderRecord{ID: "ord_103", TenantID: "org_1", Number: "INV-103", Status: "pending", TotalCents: 25000, LineItems: 2},
	)

	// Non-editable column rejected with 403.
	res := table.MutateCell(schema.NewEvalContext(ctx), bp, repo, "org_1", wire.TableCellMutationRequest{
		WireVersion: wire.Version,
		RecordKey:   "ord_103",
		Column:      "number",
		Value:       "HACKED",
	}, nil)
	if res.Status != http.StatusForbidden {
		t.Fatalf("expected 403 on non-editable column, got %d", res.Status)
	}

	// Policy denial returns 403 with PreviousCell for rollback.
	res = table.MutateCell(schema.NewEvalContext(ctx), bp, repo, "org_1", wire.TableCellMutationRequest{
		WireVersion: wire.Version,
		RecordKey:   "ord_103",
		Column:      "status",
		Value:       "paid",
	}, func(orderRecord) bool { return false })
	if res.Status != http.StatusForbidden || res.ErrBody.PreviousCell.Value != "pending" {
		t.Fatalf("expected 403 with previous cell rollback, got %+v", res)
	}

	// Validation failure returns 422 with authoritative PreviousCell rollback metadata.
	res = table.MutateCell(schema.NewEvalContext(ctx), bp, repo, "org_1", wire.TableCellMutationRequest{
		WireVersion: wire.Version,
		RecordKey:   "ord_101",
		Column:      "status",
		Value:       "paid",
	}, func(orderRecord) bool { return true })
	if res.Status != http.StatusUnprocessableEntity || res.ErrBody.PreviousCell.BadgeColor != "warning" {
		t.Fatalf("expected 422 rollback with warning badge, got %+v", res)
	}

	// Valid inline mutation updates repo and returns 200 with updated cell metadata.
	res = table.MutateCell(schema.NewEvalContext(ctx), bp, repo, "org_1", wire.TableCellMutationRequest{
		WireVersion: wire.Version,
		RecordKey:   "ord_103",
		Column:      "status",
		Value:       "paid",
	}, func(orderRecord) bool { return true })
	if res.Status != http.StatusOK || res.Response.Cell.Value != "paid" || res.Response.Cell.BadgeColor != "success" {
		t.Fatalf("expected 200 with success badge, got %+v", res)
	}
}

func TestTableClampsPerPageAndRejectsUnknownGroupBy(t *testing.T) {
	t.Parallel()

	bp := buildOrdersTable()
	repo := data.NewMemoryRepository(data.MemoryConfig[orderRecord]{
		KeyOf: func(o orderRecord) string { return o.ID },
	}, orderRecord{ID: "ord_1", Number: "INV-1", Status: "pending"})

	payload, err := table.Execute(context.Background(), bp, repo, table.RequestParams{
		PerPage: 100000,
		GroupBy: "secret_col; DROP TABLE orders",
	})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if payload.Pagination.PerPage > 100 {
		t.Fatalf("expected per_page clamp, got %d", payload.Pagination.PerPage)
	}
	if payload.Query.GroupBy != "" {
		t.Fatalf("expected unknown group_by to be dropped, got %q", payload.Query.GroupBy)
	}
}

type richRecord struct {
	ID           string     `json:"id"`
	TenantID     string     `json:"tenant_id"`
	Number       string     `json:"number"`
	Status       string     `json:"status"`
	Bio          string     `json:"bio"`
	RawHTML      string     `json:"raw_html"`
	MarkdownBody string     `json:"markdown_body"`
	Amount       float64    `json:"amount"`
	OptionalNum  *float64   `json:"optional_num"`
	Tags         []string   `json:"tags"`
	TagCSV       string     `json:"tag_csv"`
	Avatar       string     `json:"avatar"`
	Gallery      []string   `json:"gallery"`
	IsVIP        bool       `json:"is_vip"`
	ItemsCount   int        `json:"items_count"`
	HasRefunds   bool       `json:"has_refunds"`
	ItemsSum     float64    `json:"items_sum"`
	ItemsAvg     float64    `json:"items_avg"`
	ItemsMin     float64    `json:"items_min"`
	ItemsMax     float64    `json:"items_max"`
	InternalNote string     `json:"internal_note"`
	CreatedDate  string     `json:"created_date"`
	OccurredAt   time.Time  `json:"occurred_at"`
	VerifiedAt   *time.Time `json:"verified_at"`
	DeletedAt    *time.Time `json:"deleted_at"`
}

func TestExecuteWithRecordsTrashedAndPayloadConfig(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	bp := table.NewBuilder[richRecord]("rich_orders").
		EmptyState("No orders yet", "Create your first order.", "heroicon-o-inbox",
			wire.ActionDescriptor{Name: "create", Label: "New Order", OpensModal: true},
		).
		RecordURL(func(_ context.Context, r richRecord, key string) string {
			return "/admin/orders/" + key + "?num=" + r.Number
		}).
		RecordAction("quick_edit").
		Poll("10s").
		Striped().
		DeferLoading().
		DeferFilters().
		SelectAllAcrossPages().
		DeselectAfterBulk().
		EagerLoad("customer", "items", "customer").
		DefaultSort("number", "asc").
		Columns(
			table.TextColumn("number").Toggleable(false).Sortable().Searchable(),
			table.TextColumn("status").Sortable(),
			table.TextColumn("internal_note").HiddenByDefault(),
			table.TextColumn("items_count").Counts("items"),
			table.IconColumn("has_refunds").Exists("refunds"),
			table.TextColumn("items_sum").SumRelation("items", "total_cents"),
			table.TextColumn("items_avg").AvgRelation("items", "total_cents"),
			table.TextColumn("items_min").MinRelation("items", "total_cents"),
			table.TextColumn("items_max").MaxRelation("items", "total_cents"),
		).
		Filters(table.TrashedFilter()).
		Build()

	spec, activeSort, _, _ := bp.BuildQuerySpec(table.RequestParams{TenantID: "t1"})
	if !reflect.DeepEqual(spec.EagerLoads, []string{"customer", "items"}) {
		t.Fatalf("unexpected EagerLoads: %#v", spec.EagerLoads)
	}
	if !reflect.DeepEqual(spec.WithCounts, []string{"items"}) {
		t.Fatalf("unexpected WithCounts: %#v", spec.WithCounts)
	}
	wantAggs := []data.RelationAggregate{
		{Relation: "refunds", Func: "exists"},
		{Relation: "items", Column: "total_cents", Func: "sum"},
		{Relation: "items", Column: "total_cents", Func: "avg"},
		{Relation: "items", Column: "total_cents", Func: "min"},
		{Relation: "items", Column: "total_cents", Func: "max"},
	}
	if !reflect.DeepEqual(spec.WithAggregates, wantAggs) {
		t.Fatalf("unexpected WithAggregates:\ngot:  %#v\nwant: %#v", spec.WithAggregates, wantAggs)
	}
	if activeSort == nil || activeSort.Column != "number" || activeSort.Direction != "asc" {
		t.Fatalf("unexpected default sort: %+v", activeSort)
	}

	repo := data.NewMemoryRepository(data.MemoryConfig[richRecord]{
		KeyOf:      func(r richRecord) string { return r.ID },
		TenantOf:   func(r richRecord) string { return r.TenantID },
		SoftDelete: true,
	},
		richRecord{ID: "r1", TenantID: "t1", Number: "ORD-001", Status: "paid"},
		richRecord{ID: "r2", TenantID: "t1", Number: "ORD-002", Status: "pending"},
	)
	if err := repo.Delete(ctx, "r2", "t1"); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	payload, records, err := table.ExecuteWithRecords(ctx, bp, repo, table.RequestParams{
		TenantID: "t1",
		Filters:  map[string]any{"trashed": "with"},
		HiddenColumns: map[string]bool{
			"internal_note": false, // explicitly show hidden-by-default column
			"status":        true,  // hide toggleable column
			"number":        true,  // non-toggleable: must stay visible
		},
	})
	if err != nil {
		t.Fatalf("ExecuteWithRecords: %v", err)
	}
	if len(records) != 2 || len(payload.Rows) != 2 {
		t.Fatalf("expected 2 records & rows, got records=%d rows=%d", len(records), len(payload.Rows))
	}
	if records[0].ID != "r1" || records[1].ID != "r2" {
		t.Fatalf("records order mismatch: %+v", records)
	}
	if payload.Rows[0].Trashed || !payload.Rows[1].Trashed {
		t.Fatalf("expected r1 trashed=false and r2 trashed=true, got %v / %v", payload.Rows[0].Trashed, payload.Rows[1].Trashed)
	}
	if payload.Rows[0].URL != "/admin/orders/r1?num=ORD-001" || payload.Rows[0].RecordAction != "quick_edit" {
		t.Fatalf("unexpected row URL/RecordAction: %+v", payload.Rows[0])
	}
	if !payload.DeferLoading || !payload.DeferFilters || !payload.Striped || payload.PollInterval != "10s" || !payload.SelectAllAcrossPages || !payload.DeselectAfterBulk {
		t.Fatalf("unexpected TablePayload flags: %+v", payload)
	}
	if payload.EmptyState == nil || payload.EmptyState.Heading != "No orders yet" || payload.EmptyState.Icon != "heroicon-o-inbox" || len(payload.EmptyState.Actions) != 1 {
		t.Fatalf("unexpected EmptyState: %+v", payload.EmptyState)
	}
	if !reflect.DeepEqual(payload.HiddenColumns, []string{"status"}) {
		t.Fatalf("expected HiddenColumns=[status], got %#v", payload.HiddenColumns)
	}
}

func TestSelectiveSessionMergingAndReset(t *testing.T) {
	t.Parallel()

	bp := buildOrdersTable()
	store := table.NewMemorySessionStore()

	// Initial query explicitly sets search, sort, filters, group_by, per_page, and hidden_columns.
	first := table.MergeSessionPreferences(bp, store, "usr_42", table.RequestParams{
		TenantID:      "org_1",
		Tab:           "unpaid",
		Search:        "INV-10",
		SortColumn:    "total_cents",
		SortDirection: "desc",
		Filters:       map[string]any{"status": "pending"},
		GroupBy:       "status",
		PerPage:       50,
		HiddenColumns: map[string]bool{"number": true},
		ExplicitKeys: map[string]bool{
			"tab":            true,
			"search":         true,
			"sort":           true,
			"dir":            true,
			"filters":        true,
			"group_by":       true,
			"per_page":       true,
			"hidden_columns": true,
		},
	})
	if first.Search != "INV-10" || first.PerPage != 50 {
		t.Fatalf("unexpected initial params: %+v", first)
	}

	// Navigating to ?page=2 MUST preserve all saved preferences instead of wiping them.
	pageTwo := table.MergeSessionPreferences(bp, store, "usr_42", table.RequestParams{
		TenantID:     "org_1",
		Page:         2,
		ExplicitKeys: map[string]bool{"page": true},
	})
	if pageTwo.Page != 2 ||
		pageTwo.Tab != "unpaid" ||
		pageTwo.Search != "INV-10" ||
		pageTwo.SortColumn != "total_cents" ||
		pageTwo.SortDirection != "desc" ||
		pageTwo.Filters["status"] != "pending" ||
		pageTwo.GroupBy != "status" ||
		pageTwo.PerPage != 50 ||
		!pageTwo.HiddenColumns["number"] {
		t.Fatalf("?page=2 wiped persisted preferences: %+v", pageTwo)
	}

	// Changing only sort updates sort while keeping search, filters, and hidden columns intact.
	resorted := table.MergeSessionPreferences(bp, store, "usr_42", table.RequestParams{
		TenantID:      "org_1",
		SortColumn:    "number",
		SortDirection: "asc",
		ExplicitKeys:  map[string]bool{"sort": true, "dir": true},
	})
	if resorted.SortColumn != "number" || resorted.SortDirection != "asc" || resorted.Search != "INV-10" || resorted.Filters["status"] != "pending" {
		t.Fatalf("selective sort update failed: %+v", resorted)
	}

	// Explicitly clearing search (?search=) clears only search and preserves other keys.
	clearedSearch := table.MergeSessionPreferences(bp, store, "usr_42", table.RequestParams{
		TenantID:     "org_1",
		Search:       "",
		ExplicitKeys: map[string]bool{"search": true},
	})
	if clearedSearch.Search != "" || clearedSearch.SortColumn != "number" || clearedSearch.Filters["status"] != "pending" {
		t.Fatalf("selective search clear failed: %+v", clearedSearch)
	}

	// ResetSession clears saved preferences completely.
	_ = table.MergeSessionPreferences(bp, store, "usr_42", table.RequestParams{
		TenantID:     "org_1",
		ResetSession: true,
	})
	afterReset := table.MergeSessionPreferences(bp, store, "usr_42", table.RequestParams{
		TenantID: "org_1",
	})
	if afterReset.Tab != "" || afterReset.Search != "" || afterReset.SortColumn != "" || len(afterReset.Filters) != 0 || afterReset.PerPage != 0 || len(afterReset.HiddenColumns) != 0 {
		t.Fatalf("expected cleared preferences after ResetSession, got %+v", afterReset)
	}
}

func TestLayoutColumnsSerializationAndCellEvaluation(t *testing.T) {
	t.Parallel()

	bp := table.NewBuilder[richRecord]("cards_table").
		CardGrid(wire.ResponsiveSpan{Default: 1, MD: 2, XL: 3}).
		Columns(
			table.SplitColumns("card_split",
				table.ImageColumn("avatar").Circular().Size(40),
				table.StackColumns("card_stack",
					table.TextColumn("number").Sortable().Searchable().Weight("bold"),
					table.TextColumn("status").Badge(),
				).Space(2),
			).FromBreakpoint("md"),
			table.PanelColumn("details_panel",
				table.TextColumn("bio").Words(3),
				table.TextColumn("amount").Numeric(2).Prefix("$").Summarize(table.Sum().Label("Total")),
			).Collapsed(),
		).
		Build()

	// Nested leaf columns must be indexed in AST for sorting, searching, and inline edits.
	if col, ok := bp.ColumnByKey("number"); !ok || !col.IsSortable() {
		t.Fatalf("expected nested 'number' column indexed in Blueprint")
	}
	if !reflect.DeepEqual(bp.SearchableColumns(), []string{"number"}) {
		t.Fatalf("expected searchable column 'number', got %#v", bp.SearchableColumns())
	}

	repo := data.NewMemoryRepository(data.MemoryConfig[richRecord]{
		KeyOf: func(r richRecord) string { return r.ID },
	},
		richRecord{ID: "1", Number: "ORD-1", Status: "paid", Avatar: "/a.png", Bio: "One two three four five", Amount: 125.5},
		richRecord{ID: "2", Number: "ORD-2", Status: "pending", Avatar: "/b.png", Bio: "Short bio", Amount: 74.5},
	)

	payload, _, err := table.ExecuteWithRecords(context.Background(), bp, repo, table.RequestParams{})
	if err != nil {
		t.Fatalf("ExecuteWithRecords: %v", err)
	}

	if len(payload.Columns) != 2 {
		t.Fatalf("expected 2 top-level layout columns, got %d", len(payload.Columns))
	}
	splitCol := payload.Columns[0]
	if splitCol.Kind != "split" || len(splitCol.Children) != 2 {
		t.Fatalf("unexpected split column: %+v", splitCol)
	}
	stackCol := splitCol.Children[1]
	if stackCol.Kind != "stack" || len(stackCol.Children) != 2 || stackCol.Children[0].Key != "number" {
		t.Fatalf("unexpected stack column: %+v", stackCol)
	}
	panelCol := payload.Columns[1]
	if panelCol.Kind != "panel" || len(panelCol.Children) != 2 || panelCol.Props["collapsible"] != true || panelCol.Props["collapsed"] != true {
		t.Fatalf("unexpected panel column: %+v", panelCol)
	}

	// Row cells must contain all leaf columns and no layout container keys.
	cells := payload.Rows[0].Cells
	if _, hasLayoutCell := cells["card_split"]; hasLayoutCell {
		t.Fatalf("layout container key should not have a cell entry")
	}
	if cells["number"].Formatted != "ORD-1" ||
		cells["bio"].Formatted != "One two three..." ||
		cells["amount"].Formatted != "$125.50" ||
		cells["avatar"].Formatted != "/a.png" {
		t.Fatalf("unexpected leaf cells inside layout columns: %+v", cells)
	}
	if len(payload.Summaries["amount"]) != 1 || payload.Summaries["amount"][0].Formatted != "200" {
		t.Fatalf("expected nested column summary=200, got %+v", payload.Summaries)
	}
}

func TestFormFilterDateRangeTernaryNullableDefaultsAndIndicators(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	verifiedTime := time.Date(2026, 2, 10, 12, 0, 0, 0, time.UTC)

	amountBP := schema.NewBlueprint(
		schema.TextInput("min").Label("Min Amount").Numeric(),
		schema.TextInput("max").Label("Max Amount").Numeric(),
	)

	bp := table.NewBuilder[richRecord]("filter_test").
		Columns(table.TextColumn("number"), table.TextColumn("status")).
		Filters(
			table.SelectFilter("status",
				wire.SelectOption{Value: "paid", Label: "Paid"},
				wire.SelectOption{Value: "pending", Label: "Pending"},
			).Searchable().Default("paid").IndicateUsing(func(val any) string {
				return "State = " + strings.ToUpper(val.(string))
			}),
			table.DateRangeFilter("created_date", "created_date").Label("Order Date"),
			table.TernaryFilter("verified_at").
				Label("Email Verification").
				Placeholder("All records").
				TrueLabel("Verified only").
				FalseLabel("Unverified only").
				Nullable(),
			table.FormFilter("amount_band", amountBP, func(state map[string]any) ([]data.FilterClause, []wire.FilterIndicator) {
				var clauses []data.FilterClause
				var inds []wire.FilterIndicator
				if v, ok := state["min"]; ok && v != "" {
					clauses = append(clauses, data.FilterClause{Key: "amount", Operator: "gte", Value: v})
					inds = append(inds, wire.FilterIndicator{Label: "Min >= 100", RemoveKey: "amount_band.min"})
				}
				if v, ok := state["max"]; ok && v != "" {
					clauses = append(clauses, data.FilterClause{Key: "amount", Operator: "lte", Value: v})
					inds = append(inds, wire.FilterIndicator{Label: "Max <= 500", RemoveKey: "amount_band.max"})
				}
				return clauses, inds
			}).Label("Amount Band"),
		).
		Build()

	repo := data.NewMemoryRepository(data.MemoryConfig[richRecord]{
		KeyOf: func(r richRecord) string { return r.ID },
	},
		richRecord{ID: "1", Number: "A1", Status: "paid", CreatedDate: "2026-01-15", Amount: 50, VerifiedAt: &verifiedTime},
		richRecord{ID: "2", Number: "A2", Status: "paid", CreatedDate: "2026-02-14", Amount: 250, VerifiedAt: &verifiedTime},
		richRecord{ID: "3", Number: "A3", Status: "paid", CreatedDate: "2026-02-20", Amount: 400, VerifiedAt: nil},
		richRecord{ID: "4", Number: "A4", Status: "pending", CreatedDate: "2026-02-18", Amount: 300, VerifiedAt: nil},
	)

	// 1. Default filter applies when absent + custom IndicateUsing label + FiltersSchema serialization.
	defPayload, err := table.Execute(ctx, bp, repo, table.RequestParams{})
	if err != nil {
		t.Fatalf("Execute default: %v", err)
	}
	if defPayload.Pagination.Total != 3 {
		t.Fatalf("expected 3 paid rows via default filter, got %d", defPayload.Pagination.Total)
	}
	if len(defPayload.ActiveIndicators) != 1 || defPayload.ActiveIndicators[0].Label != "State = PAID" {
		t.Fatalf("unexpected default filter indicators: %+v", defPayload.ActiveIndicators)
	}

	// Verify FiltersSchema nodes: searchable select, date range form with 2 date_pickers, customized ternary, custom form.
	if defPayload.FiltersSchema == nil || len(defPayload.FiltersSchema.Nodes) != 4 {
		t.Fatalf("unexpected filters schema: %+v", defPayload.FiltersSchema)
	}
	statusNode := defPayload.FiltersSchema.Nodes[0]
	if statusNode.Props["searchable"] != true || statusNode.Props["default"] != "paid" {
		t.Fatalf("unexpected status filter node props: %+v", statusNode.Props)
	}
	dateNode := defPayload.FiltersSchema.Nodes[1]
	if dateNode.Kind != "form" || len(dateNode.Children) != 2 || dateNode.Children[0].Kind != "date_picker" || dateNode.Children[1].Path != "until" {
		t.Fatalf("unexpected DateRangeFilter schema node: %+v", dateNode)
	}
	ternaryNode := defPayload.FiltersSchema.Nodes[2]
	opts, _ := ternaryNode.Props["options"].([]wire.SelectOption)
	if ternaryNode.Placeholder != "All records" || len(opts) != 3 || opts[0].Label != "All records" || opts[1].Label != "Verified only" || opts[2].Label != "Unverified only" {
		t.Fatalf("unexpected TernaryFilter schema node: %+v", ternaryNode)
	}

	// 2. Explicitly clearing default filter via status="" returns all 4 records.
	clearedOne, err := table.Execute(ctx, bp, repo, table.RequestParams{
		Filters: map[string]any{"status": ""},
	})
	if err != nil || clearedOne.Pagination.Total != 4 {
		t.Fatalf("expected 4 rows when status explicitly cleared, got total=%d err=%v", clearedOne.Pagination.Total, err)
	}

	// 3. Explicitly clearing all filters via ExplicitKeys["filters"] with empty map skips defaults.
	clearedAll, err := table.Execute(ctx, bp, repo, table.RequestParams{
		Filters:      map[string]any{},
		ExplicitKeys: map[string]bool{"filters": true},
	})
	if err != nil || clearedAll.Pagination.Total != 4 {
		t.Fatalf("expected 4 rows when all filters explicitly cleared, got total=%d err=%v", clearedAll.Pagination.Total, err)
	}

	// 4. DateRangeFilter + FormFilter multi-indicators + TernaryFilter.Nullable("true" -> not_null).
	combined, err := table.Execute(ctx, bp, repo, table.RequestParams{
		Filters: map[string]any{
			"status":       "",
			"created_date": map[string]any{"from": "2026-02-01", "until": "2026-02-28"},
			"verified_at":  "true",
			"amount_band":  map[string]any{"min": 100, "max": 500},
		},
	})
	if err != nil {
		t.Fatalf("Execute combined: %v", err)
	}
	if combined.Pagination.Total != 1 || combined.Rows[0].Key != "2" {
		t.Fatalf("expected only record 2, got total=%d rows=%+v", combined.Pagination.Total, combined.Rows)
	}
	// Indicators: 2 from DateRangeFilter + 1 from TernaryFilter + 2 from FormFilter = 5.
	if len(combined.ActiveIndicators) != 5 {
		t.Fatalf("expected 5 indicators, got %d: %+v", len(combined.ActiveIndicators), combined.ActiveIndicators)
	}
	if combined.ActiveIndicators[0].Label != "Order Date from 2026-02-01" || combined.ActiveIndicators[0].RemoveKey != "created_date.from" {
		t.Fatalf("unexpected first date indicator: %+v", combined.ActiveIndicators[0])
	}
	if combined.ActiveIndicators[1].Label != "Order Date until 2026-02-28" || combined.ActiveIndicators[1].RemoveKey != "created_date.until" {
		t.Fatalf("unexpected second date indicator: %+v", combined.ActiveIndicators[1])
	}
	if combined.ActiveIndicators[2].Label != "Email Verification: Verified only" {
		t.Fatalf("unexpected ternary indicator: %+v", combined.ActiveIndicators[2])
	}
	if combined.ActiveIndicators[3].Filter != "amount_band" || combined.ActiveIndicators[3].RemoveKey != "amount_band.min" {
		t.Fatalf("unexpected form filter indicator: %+v", combined.ActiveIndicators[3])
	}

	// 5. TernaryFilter.Nullable("false" -> null) matches records 3 and 4.
	unverified, err := table.Execute(ctx, bp, repo, table.RequestParams{
		Filters: map[string]any{
			"status":      "",
			"verified_at": "false",
		},
	})
	if err != nil || unverified.Pagination.Total != 2 {
		t.Fatalf("expected 2 unverified rows, got total=%d err=%v", unverified.Pagination.Total, err)
	}
	if len(unverified.ActiveIndicators) != 1 || unverified.ActiveIndicators[0].Label != "Email Verification: Unverified only" {
		t.Fatalf("unexpected unverified indicator: %+v", unverified.ActiveIndicators)
	}
}

func TestTypedQueryBuilderConstraints(t *testing.T) {
	t.Parallel()

	statusOpts := []wire.SelectOption{
		{Value: "paid", Label: "Paid", Color: "success"},
		{Value: "pending", Label: "Pending", Color: "warning"},
	}
	bp := table.NewBuilder[richRecord]("qb_typed").
		Columns(table.TextColumn("number")).
		Filters(
			table.QueryBuilderFilter("qb",
				table.TextConstraint("number", "Order #"),
				table.NumberConstraint("amount", "Amount"),
				table.BooleanConstraint("is_vip", "VIP Customer"),
				table.DateConstraint("created_date", "Created Date"),
				table.SelectConstraint("status", "Status", statusOpts...),
			),
		).
		Build()

	// Verify all 20 operators are accepted on their matching typed constraints, while disallowed pairs are dropped.
	allChildren := []any{
		map[string]any{"key": "number", "operator": "eq", "value": "ORD-1"},
		map[string]any{"key": "number", "operator": "neq", "value": "ORD-9"},
		map[string]any{"key": "number", "operator": "contains", "value": "ORD"},
		map[string]any{"key": "number", "operator": "not_contains", "value": "TEST"},
		map[string]any{"key": "number", "operator": "starts_with", "value": "ORD-"},
		map[string]any{"key": "number", "operator": "ends_with", "value": "-1"},
		map[string]any{"key": "amount", "operator": "gt", "value": 10},
		map[string]any{"key": "amount", "operator": "gte", "value": 10},
		map[string]any{"key": "amount", "operator": "lt", "value": 500},
		map[string]any{"key": "amount", "operator": "lte", "value": 500},
		map[string]any{"key": "amount", "operator": "between", "value": []any{10, 500}},
		map[string]any{"key": "status", "operator": "in", "value": []string{"paid", "pending"}},
		map[string]any{"key": "status", "operator": "not_in", "value": []string{"refunded"}},
		map[string]any{"key": "created_date", "operator": "date_eq", "value": "2026-02-10"},
		map[string]any{"key": "created_date", "operator": "date_gt", "value": "2026-01-01"},
		map[string]any{"key": "created_date", "operator": "date_lt", "value": "2026-12-31"},
		map[string]any{"key": "is_vip", "operator": "is_true"},
		map[string]any{"key": "is_vip", "operator": "is_false"},
		map[string]any{"key": "number", "operator": "null"},
		map[string]any{"key": "number", "operator": "not_null"},
		// Tampered / disallowed pairs that MUST be stripped:
		map[string]any{"key": "amount", "operator": "starts_with", "value": "1"},
		map[string]any{"key": "number", "operator": "gt", "value": 5},
		map[string]any{"key": "secret_col", "operator": "eq", "value": "x"},
	}

	spec, _, _, _ := bp.BuildQuerySpec(table.RequestParams{
		Filters: map[string]any{
			"qb": map[string]any{
				"combiner": "and",
				"children": allChildren,
			},
		},
	})
	if len(spec.Filters) != 1 || len(spec.Filters[0].Children) != 20 {
		t.Fatalf("expected 20 sanitized clauses (3 tampered dropped), got %d: %+v", len(spec.Filters[0].Children), spec.Filters)
	}
	if spec.Filters[0].Children[16].Operator != "is_true" || spec.Filters[0].Children[16].Value != true {
		t.Fatalf("expected is_true normalized to Value=true, got %+v", spec.Filters[0].Children[16])
	}
	if spec.Filters[0].Children[17].Operator != "is_false" || spec.Filters[0].Children[17].Value != false {
		t.Fatalf("expected is_false normalized to Value=false, got %+v", spec.Filters[0].Children[17])
	}

	// Verify serialized schema node exposes Kind and Options for React type-aware rendering.
	repo := data.NewMemoryRepository(data.MemoryConfig[richRecord]{KeyOf: func(r richRecord) string { return r.ID }})
	payload, err := table.Execute(context.Background(), bp, repo, table.RequestParams{})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	rules, ok := payload.FiltersSchema.Nodes[0].Props["rules"].([]table.QueryBuilderRule)
	if !ok || len(rules) != 5 {
		t.Fatalf("expected 5 typed QueryBuilderRules in props, got %#v", payload.FiltersSchema.Nodes[0].Props["rules"])
	}
	wantKinds := []string{"text", "number", "boolean", "date", "select"}
	for i, k := range wantKinds {
		if rules[i].Kind != k {
			t.Fatalf("rule %d: expected kind=%q, got %q", i, k, rules[i].Kind)
		}
	}
	if len(rules[4].Options) != 2 || rules[4].Options[0].Value != "paid" {
		t.Fatalf("expected select constraint options serialized, got %+v", rules[4].Options)
	}
}

func TestColumnFormattersAndImageHelpers(t *testing.T) {
	t.Parallel()

	twoHoursAgo := time.Now().Add(-2*time.Hour - 5*time.Minute)
	bp := table.NewBuilder[richRecord]("formatters").
		Columns(
			table.TextColumn("number").
				AlignStart().
				Prefix("ORD#").
				Suffix("!").
				Weight("semibold").
				URLFn(func(_ any, val any) string { return "/orders/" + val.(string) }).
				OpenURLInNewTab().
				DescriptionAbove(func(_ any, _ any) string { return "Above label" }).
				DescriptionBelow(func(_ any, _ any) string { return "Below label" }),
			table.TextColumn("bio").AlignCenter().Wrap().Limit(10),
			table.TextColumn("status").Words(2),
			table.TextColumn("occurred_at").Since(),
			table.TextColumn("verified_at").Since().Placeholder("Never"),
			table.TextColumn("markdown_body").Markdown(),
			table.TextColumn("raw_html").HTML(),
			table.TextColumn("amount").AlignEnd().Numeric(2).Prefix("$").Suffix(" USD"),
			table.TextColumn("optional_num").Numeric(0).Prefix("$").Placeholder("—"),
			table.TextColumn("tags").Bulleted(),
			table.TextColumn("tag_csv").Separator(",").ListWithLineBreaks(),
			table.ImageColumn("avatar").Square().Size(48).Width("48px").Height("48px").DefaultImageURL("/img/fallback.png").Disk("s3"),
			table.ImageColumn("gallery").Stacked().Ring(2).Overlap(4).LimitImages(2),
		).
		Build()

	repo := data.NewMemoryRepository(data.MemoryConfig[richRecord]{
		KeyOf: func(r richRecord) string { return r.ID },
	}, richRecord{
		ID:           "1",
		Number:       "101",
		Bio:          "Héllo wörld beyond ten chars",
		Status:       "one two three four",
		OccurredAt:   twoHoursAgo,
		VerifiedAt:   nil,
		MarkdownBody: "**Important** note",
		RawHTML:      `<p>Safe <strong>text</strong></p><script>alert("xss")</script><a href="javascript:evil()" onclick="steal()">link</a>`,
		Amount:       12345.6,
		OptionalNum:  nil,
		Tags:         []string{"vip", "priority"},
		TagCSV:       "alpha, beta, gamma",
		Avatar:       "",
		Gallery:      []string{"/1.png", "/2.png", "/3.png", "/4.png"},
	})

	payload, err := table.Execute(context.Background(), bp, repo, table.RequestParams{})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}

	// Verify wire.TableColumn metadata.
	colByKey := make(map[string]wire.TableColumn, len(payload.Columns))
	for _, c := range payload.Columns {
		colByKey[c.Key] = c
	}
	if colByKey["number"].Align != "start" || colByKey["bio"].Align != "center" || colByKey["amount"].Align != "end" {
		t.Fatalf("unexpected column alignments: %v / %v / %v", colByKey["number"].Align, colByKey["bio"].Align, colByKey["amount"].Align)
	}
	if !colByKey["bio"].Wrap || colByKey["number"].Props["weight"] != "semibold" || colByKey["markdown_body"].Props["markdown"] != true || colByKey["raw_html"].Props["html"] != true {
		t.Fatalf("unexpected column props/wrap: bio=%+v number=%+v md=%+v html=%+v", colByKey["bio"], colByKey["number"], colByKey["markdown_body"], colByKey["raw_html"])
	}
	imgProps := colByKey["avatar"].Props
	if imgProps["square"] != true || imgProps["size"] != 48 || imgProps["width"] != "48px" || imgProps["height"] != "48px" || imgProps["default_image_url"] != "/img/fallback.png" || imgProps["disk"] != "s3" {
		t.Fatalf("unexpected avatar image props: %+v", imgProps)
	}
	galProps := colByKey["gallery"].Props
	if galProps["stacked"] != true || galProps["ring"] != 2 || galProps["overlap"] != 4 || galProps["limit_images"] != 2 {
		t.Fatalf("unexpected gallery image props: %+v", galProps)
	}

	// Verify evaluated wire.CellValue fields.
	cells := payload.Rows[0].Cells
	if cells["number"].Formatted != "ORD#101!" || !cells["number"].OpenInNewTab || cells["number"].URL != "/orders/101" ||
		cells["number"].DescriptionAbove != "Above label" || cells["number"].DescriptionBelow != "Below label" {
		t.Fatalf("unexpected number cell: %+v", cells["number"])
	}
	if cells["bio"].Formatted != "Héllo wörl..." {
		t.Fatalf("expected UTF-8 safe Limit(10) 'Héllo wörl...', got %q", cells["bio"].Formatted)
	}
	if cells["status"].Formatted != "one two..." {
		t.Fatalf("expected Words(2) 'one two...', got %q", cells["status"].Formatted)
	}
	if cells["occurred_at"].Formatted != "2 hours ago" {
		t.Fatalf("expected Since() '2 hours ago', got %q", cells["occurred_at"].Formatted)
	}
	if cells["verified_at"].Formatted != "Never" {
		t.Fatalf("expected nil Since() placeholder 'Never', got %q", cells["verified_at"].Formatted)
	}
	if cells["markdown_body"].Formatted != "**Important** note" {
		t.Fatalf("unexpected markdown cell: %+v", cells["markdown_body"])
	}
	sanitized := cells["raw_html"].Formatted
	if strings.Contains(sanitized, "<script") || strings.Contains(sanitized, "javascript:") || strings.Contains(sanitized, "onclick") || !strings.Contains(sanitized, "<strong>text</strong>") {
		t.Fatalf("HTML() did not sanitize properly: %q", sanitized)
	}
	if cells["amount"].Formatted != "$12,345.60 USD" {
		t.Fatalf("expected '$12,345.60 USD', got %q", cells["amount"].Formatted)
	}
	if cells["optional_num"].Formatted != "—" {
		t.Fatalf("expected placeholder '—' without prefix wrapping, got %q", cells["optional_num"].Formatted)
	}
	if cells["tags"].Formatted != "• vip\n• priority" {
		t.Fatalf("expected bulleted tags, got %q", cells["tags"].Formatted)
	}
	if cells["tag_csv"].Formatted != "alpha\nbeta\ngamma" {
		t.Fatalf("expected line-break CSV tags, got %q", cells["tag_csv"].Formatted)
	}
	if !reflect.DeepEqual(cells["tag_csv"].Extra["items"], []string{"alpha", "beta", "gamma"}) {
		t.Fatalf("expected Extra[items], got %#v", cells["tag_csv"].Extra)
	}
	if cells["avatar"].Formatted != "/img/fallback.png" {
		t.Fatalf("expected DefaultImageURL fallback, got %q", cells["avatar"].Formatted)
	}
	if !reflect.DeepEqual(cells["gallery"].Extra["images"], []string{"/1.png", "/2.png"}) || cells["gallery"].Extra["remaining_count"] != 2 {
		t.Fatalf("expected LimitImages(2) extra metadata, got %#v", cells["gallery"].Extra)
	}

	// Concurrent ExecuteWithRecords against shared immutable Blueprint under -race.
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, _, err := table.ExecuteWithRecords(context.Background(), bp, repo, table.RequestParams{}); err != nil {
				t.Errorf("concurrent ExecuteWithRecords: %v", err)
			}
		}()
	}
	wg.Wait()
}

func TestDateRangeFilterIncludesTheWholeLastDay(t *testing.T) {
	type event struct {
		ID string    `json:"id"`
		At time.Time `json:"at"`
	}
	repo := data.NewMemoryRepository(data.MemoryConfig[event]{},
		event{ID: "before", At: time.Date(2026, 2, 27, 23, 0, 0, 0, time.UTC)},
		event{ID: "last-day", At: time.Date(2026, 2, 28, 18, 30, 0, 0, time.UTC)},
		event{ID: "after", At: time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)},
	)
	bp := table.NewBuilder[event]("events").
		Columns(table.TextColumn("id")).
		Filters(table.DateRangeFilter("at", "at")).
		Build()
	res, err := table.Execute(context.Background(), bp, repo, table.RequestParams{
		Filters: map[string]any{"at": map[string]any{"from": "2026-02-28", "until": "2026-02-28"}},
	})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(res.Rows) != 1 || res.Rows[0].Key != "last-day" {
		t.Fatalf("expected only the record on the last day, got %+v", res.Rows)
	}
}

func TestSummariesOfNoRowsAreEmpty(t *testing.T) {
	repo := data.NewMemoryRepository(data.MemoryConfig[orderRecord]{})
	bp := table.NewBuilder[orderRecord]("orders").
		Columns(table.TextColumn("total_cents").Summarize(table.Average().Money("$", 100), table.Range())).
		Build()
	res, err := table.Execute(context.Background(), bp, repo, table.RequestParams{})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	for _, item := range res.Summaries["total_cents"] {
		if strings.Contains(item.Formatted, "nil") {
			t.Fatalf("summary exposes a nil value: %+v", item)
		}
	}
}
