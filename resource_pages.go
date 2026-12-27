package filago

import (
	"context"
	"fmt"
	"net/http"
	"slices"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"github.com/itbm-labs/filago/action"
	"github.com/itbm-labs/filago/internal/report"
	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/security"
	"github.com/itbm-labs/filago/table"
	"github.com/itbm-labs/filago/widget"
	"github.com/itbm-labs/filago/wire"
)

// tableOperation is the operation of a token that a table was issued with.
const tableOperation = "table"

func (b *boundResource[T]) HandleIndex(r *web.Request) *web.Response {
	ctx := r.Context()
	user, _ := CurrentUser(ctx)
	policy := b.policy(ctx)
	if !policy.ViewAny(ctx, user) {
		return web.Abort(http.StatusForbidden)
	}

	token, err := b.signToken(ctx, tableOperation, "")
	if err != nil {
		return web.Fail(err)
	}
	params := parseTableQueryParams(r, table.RequestParams{
		TenantID:     b.tenantID(ctx),
		ContextToken: token,
		EvalContext:  b.EvalContext(ctx, tableOperation, "", nil),
	})
	if r.HasSession() {
		params = table.MergeSessionPreferences(b.tableBP, table.NewRequestSessionStore(r), user.FilagoID(), params)
	}

	panel, _ := CurrentPanel(ctx)
	props := inertia.Props{
		"title":        panel.text(b.pluralLabel()),
		"can_create":   policy.Create(ctx, user) && !b.modalMode,
		"create_url":   b.baseURL(ctx) + "/create",
		"create_label": b.recordLabel(ctx, "ui.new_record"),
		"modal_mode":   b.modalMode,
	}
	loadTable := func(ctx context.Context) (wire.TablePayload, error) { return b.loadTable(ctx, params) }
	if b.tableBP.DeferLoading() {
		props["table"] = inertia.Defer(loadTable)
	} else if props["table"], err = loadTable(ctx); err != nil {
		return web.Fail(err)
	}
	return b.render(ctx, "Filago/ResourceIndex", "index", "", props)
}

func (b *boundResource[T]) loadTable(ctx context.Context, params table.RequestParams) (wire.TablePayload, error) {
	payload, records, err := table.ExecuteWithRecords(ctx, b.tableBP, b.repository(ctx), params)
	if err != nil {
		return wire.TablePayload{}, err
	}
	user, _ := CurrentUser(ctx)
	if !b.policy(ctx).Reorder(ctx, user) {
		payload.Reorderable.Enabled = false
	}
	payload.HeaderActions = appendUniqueActions(payload.HeaderActions, b.tableActions(ctx, action.TargetHeader, "", nil)...)
	payload.BulkActions = appendUniqueActions(payload.BulkActions, b.tableActions(ctx, action.TargetBulk, "", nil)...)
	for i, record := range records {
		row := &payload.Rows[i]
		actions := b.tableActions(ctx, action.TargetRow, row.Key, record)
		if !b.modalMode && !row.Trashed {
			// The links come first, but an action with the same name replaces a link.
			links := slices.DeleteFunc(b.pageLinks(ctx, user, row.Key, record), func(link wire.ActionDescriptor) bool {
				return slices.ContainsFunc(actions, func(act wire.ActionDescriptor) bool { return act.Name == link.Name })
			})
			actions = append(links, actions...)
		}
		row.Actions = appendUniqueActions(row.Actions, actions...)
	}
	return payload, nil
}

// pageLinks returns the links from a table row to the pages of its record.
func (b *boundResource[T]) pageLinks(ctx context.Context, user PanelUser, key string, record T) []wire.ActionDescriptor {
	panel, _ := CurrentPanel(ctx)
	policy := b.policy(ctx)
	var links []wire.ActionDescriptor
	if policy.View(ctx, user, record) {
		links = append(links, wire.ActionDescriptor{
			Name:  "view",
			Label: panel.message("ui.view", nil),
			Icon:  "heroicon-m-eye",
			URL:   b.recordURL(ctx, key),
		})
	}
	if policy.Update(ctx, user, record) {
		links = append(links, wire.ActionDescriptor{
			Name:  "edit",
			Label: panel.message("ui.edit", nil),
			Icon:  "heroicon-m-pencil-square",
			URL:   b.recordURL(ctx, key) + "/edit",
		})
	}
	return links
}

func (b *boundResource[T]) HandleCreate(r *web.Request) *web.Response {
	ctx := r.Context()
	user, _ := CurrentUser(ctx)
	if !b.policy(ctx).Create(ctx, user) {
		return web.Abort(http.StatusForbidden)
	}

	ec := b.EvalContext(ctx, "create", "", nil)
	payload, err := b.evaluate(ec, b.formBP)
	if err != nil {
		return web.Fail(err)
	}
	return b.render(ctx, "Filago/ResourceForm", "create", "", inertia.Props{
		"operation":      "create",
		"title":          b.recordLabel(ctx, "ui.create_record"),
		"submit_url":     b.baseURL(ctx),
		"cancel_url":     b.baseURL(ctx),
		"method":         "post",
		"csrf_token":     csrfToken(r),
		"schema":         payload,
		"header_actions": b.pageActions(ec),
	})
}

func (b *boundResource[T]) HandleStore(r *web.Request) *web.Response {
	ctx := r.Context()
	user, _ := CurrentUser(ctx)
	if !b.policy(ctx).Create(ctx, user) {
		return web.Abort(http.StatusForbidden)
	}
	body, err := decodeFormBody(r)
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}

	ec := b.EvalContext(ctx, "create", "", nil)
	ec.State = body.State
	var key string
	if res := saveForm(r, b.formBP, ec, func(state map[string]any) error {
		return inTransaction(ctx, func(ctx context.Context) error {
			record, err := b.create(ctx, state)
			key = b.repository(ctx).KeyOf(record)
			return err
		})
	}); res != nil {
		return res
	}

	panel, _ := CurrentPanel(ctx)
	panel.flashSuccess(r, "messages.created")
	dest := b.recordURL(ctx, key)
	if body.CreateAnother {
		dest = b.baseURL(ctx) + "/create"
	}
	if wantsPlainJSON(r) {
		return web.Created(map[string]any{"wire_version": wire.Version, "key": key, "redirect_url": dest})
	}
	return web.Redirect(dest)
}

func (b *boundResource[T]) HandleView(r *web.Request) *web.Response {
	ctx := r.Context()
	key, record, res := b.pageRecord(r, ResourcePolicy[T].View)
	if res != nil {
		return res
	}
	ec := b.EvalContext(ctx, "view", key, record)
	ec.ReadOnly = true
	payload, err := b.evaluateRecord(ec, b.viewSchema(), record)
	if err != nil {
		return web.Fail(err)
	}
	relations, err := b.relationTabs(ctx, record, key)
	if err != nil {
		return web.Fail(err)
	}

	user, _ := CurrentUser(ctx)
	policy := b.policy(ctx)
	title := b.titleOf(record)
	if title == "" {
		title = b.recordLabel(ctx, "ui.view_record")
	}
	props := inertia.Props{
		"title":             title,
		"can_edit":          policy.Update(ctx, user, record),
		"edit_url":          b.recordURL(ctx, key) + "/edit",
		"can_delete":        false,
		"index_url":         b.baseURL(ctx),
		"infolist":          payload,
		"header_actions":    b.pageActions(ec),
		"relation_managers": relations,
	}
	if !b.singular {
		props["can_delete"] = policy.Delete(ctx, user, record)
		props["delete_url"] = b.recordURL(ctx, key)
	}
	return b.render(ctx, "Filago/ResourceView", "view", key, props)
}

func (b *boundResource[T]) HandleEdit(r *web.Request) *web.Response {
	ctx := r.Context()
	key, record, res := b.pageRecord(r, ResourcePolicy[T].Update)
	if res != nil {
		return res
	}
	ec := b.EvalContext(ctx, "edit", key, record)
	payload, err := b.evaluateRecord(ec, b.formBP, record)
	if err != nil {
		return web.Fail(err)
	}
	relations, err := b.relationTabs(ctx, record, key)
	if err != nil {
		return web.Fail(err)
	}
	recordURL := b.recordURL(ctx, key)
	return b.render(ctx, "Filago/ResourceForm", "edit", key, inertia.Props{
		"operation":         "edit",
		"title":             b.recordLabel(ctx, "ui.edit_record"),
		"submit_url":        recordURL,
		"cancel_url":        b.baseURL(ctx),
		"redirect_url":      recordURL,
		"method":            "put",
		"csrf_token":        csrfToken(r),
		"schema":            payload,
		"header_actions":    b.pageActions(ec),
		"relation_managers": relations,
	})
}

func (b *boundResource[T]) HandleUpdate(r *web.Request) *web.Response {
	ctx := r.Context()
	key, record, res := b.pageRecord(r, ResourcePolicy[T].Update)
	if res != nil {
		return res
	}
	body, err := decodeFormBody(r)
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}

	ec := b.EvalContext(ctx, "edit", key, record)
	ec.State = body.State
	if ec.StoredState, err = b.hydrate(ctx, record); err != nil {
		return web.Fail(err)
	}
	if res := saveForm(r, b.formBP, ec, func(state map[string]any) error {
		return inTransaction(ctx, func(ctx context.Context) error { return b.update(ctx, key, state) })
	}); res != nil {
		return res
	}

	panel, _ := CurrentPanel(ctx)
	panel.flashSuccess(r, "messages.changes_saved")
	if wantsPlainJSON(r) {
		return web.JSON(map[string]any{"wire_version": wire.Version, "key": key})
	}
	return web.Redirect(b.recordURL(ctx, key))
}

func (b *boundResource[T]) HandleDelete(r *web.Request) *web.Response {
	ctx := r.Context()
	_, record, res := b.pageRecord(r, ResourcePolicy[T].Delete)
	if res != nil {
		return res
	}
	if err := inTransaction(ctx, func(ctx context.Context) error { return b.delete(ctx, record) }); err != nil {
		return failureResponse(r, err)
	}

	panel, _ := CurrentPanel(ctx)
	panel.flashSuccess(r, "messages.deleted")
	if wantsPlainJSON(r) {
		return web.NoContent()
	}
	return web.Redirect(b.baseURL(ctx))
}

// pageRecord returns the record that the URL of the page names. When the record does not
// exist or check denies it, the response is not nil.
func (b *boundResource[T]) pageRecord(r *web.Request, check recordCheck[T]) (key string, record T, res *web.Response) {
	ctx := r.Context()
	key = r.PathValue("record")
	if b.singular {
		key = b.SingularKey(ctx)
	}
	record, err := b.find(ctx, key)
	if err != nil {
		return key, record, failureResponse(r, err)
	}
	user, ok := CurrentUser(ctx)
	if !ok || !check(b.policy(ctx), ctx, user, record) {
		return key, record, web.Abort(http.StatusForbidden)
	}
	return key, record, nil
}

func (b *boundResource[T]) evaluateRecord(ec *schema.EvalContext, bp *schema.Blueprint, record T) (wire.SchemaPayload, error) {
	state, err := b.hydrate(ec.Ctx, record)
	if err != nil {
		return wire.SchemaPayload{}, err
	}
	ec.State = schema.CloneState(state)
	return b.evaluate(ec, bp)
}

func (b *boundResource[T]) evaluate(ec *schema.EvalContext, bp *schema.Blueprint) (wire.SchemaPayload, error) {
	token, err := b.signToken(ec.Ctx, ec.Operation, ec.RecordKey)
	if err != nil {
		return wire.SchemaPayload{}, err
	}
	return schema.Evaluate(bp, ec, token, 1)
}

// render returns a page with props and the parts that all pages of a resource have.
func (b *boundResource[T]) render(ctx context.Context, component, page, recordKey string, props inertia.Props) *web.Response {
	filters := map[string]any{"tenant_id": b.tenantID(ctx)}
	if recordKey != "" {
		filters["record_key"] = recordKey
		props["record_key"] = recordKey
	}
	header, err := widget.EvaluateAll(ctx, b.res.HeaderWidgets(page), filters)
	if err != nil {
		return web.Fail(err)
	}
	footer, err := widget.EvaluateAll(ctx, b.res.FooterWidgets(page), filters)
	if err != nil {
		return web.Fail(err)
	}
	props["resource"] = b.slug
	props["header_widgets"] = header
	props["footer_widgets"] = footer
	return inertia.Render(component, props)
}

func (b *boundResource[T]) signToken(ctx context.Context, op, recordKey string) (string, error) {
	return signContextToken(ctx, security.ContextClaims{
		Resource:  b.slug,
		RecordKey: recordKey,
		ParentKey: CurrentParentKey(ctx),
		Operation: op,
	})
}

// relationTab is one relation manager on the page of a record.
type relationTab struct {
	Key              string            `json:"key"`
	Title            string            `json:"title"`
	RelationshipType string            `json:"relationship_type"`
	Table            wire.TablePayload `json:"table"`
	Failed           bool              `json:"failed,omitempty"` // The table could not be loaded
}

func (b *boundResource[T]) relationTabs(ctx context.Context, record T, key string) ([]relationTab, error) {
	user, _ := CurrentUser(ctx)
	relationCtx := withRelationParent(ctx, b.slug, key, record, b.policy(ctx).Update(ctx, user, record))
	var tabs []relationTab
	for _, rm := range b.relationOrder {
		if !rm.CanViewForParent(relationCtx, record) {
			continue
		}
		token, err := signContextToken(ctx, security.ContextClaims{
			Resource:  b.slug,
			ParentKey: CurrentParentKey(ctx),
			Page:      relationClaim(rm.Key(), key),
			Operation: tableOperation,
		})
		if err != nil {
			return nil, err
		}
		payload, err := rm.ExecuteTable(relationCtx, table.RequestParams{ContextToken: token})
		if err != nil {
			report.Error(ctx, fmt.Errorf("filago: load relation %s of %s: %w", rm.Key(), b.slug, err))
		}
		tabs = append(tabs, relationTab{
			Key:              rm.Key(),
			Title:            rm.Title(relationCtx),
			RelationshipType: rm.RelationshipType(),
			Table:            payload,
			Failed:           err != nil,
		})
	}
	return tabs, nil
}
