package filago

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"go.laravel.com/task"
	"go.laravel.com/web"

	"github.com/itbm-labs/filago/action"
	"github.com/itbm-labs/filago/internal/report"
	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/table"
	"github.com/itbm-labs/filago/wire"
)

const (
	defaultSearchLimit    = 5
	maxSearchLimit        = 25
	maxConcurrentSearches = 8
)

// handleGlobalSearch searches all resources that the user can open.
func (p *Panel) handleGlobalSearch(r *web.Request) *web.Response {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	limit, err := strconv.Atoi(r.URL.Query().Get("limit"))
	if err != nil || limit <= 0 || limit > maxSearchLimit {
		limit = defaultSearchLimit
	}

	user, _ := CurrentUser(r.Context())
	var searchable []RegisteredResource
	for _, res := range p.resources {
		if query != "" && res.CanAccess(r.Context(), user, AbilityViewAny, "") {
			searchable = append(searchable, res)
		}
	}
	found, err := task.Map(r.Context(), searchable, maxConcurrentSearches, func(ctx context.Context, res RegisteredResource) ([]wire.SearchResult, error) {
		results, err := res.GlobalSearch(ctx, query, limit)
		if err != nil {
			// The results of the other resources are still useful.
			report.Error(ctx, fmt.Errorf("filago: search %s: %w", res.Slug(), err))
			return nil, nil
		}
		return results, nil
	})
	if err != nil {
		return web.Fail(err)
	}
	results := []wire.SearchResult{}
	for _, part := range found {
		results = append(results, part...)
	}
	return web.JSON(results)
}

// openForm returns the form that a token was issued with, and the context to evaluate it.
func (p *Panel) openForm(r *web.Request, token string) (*schema.Blueprint, *schema.EvalContext, error) {
	target, err := p.openToken(r, token)
	if err != nil {
		return nil, nil, err
	}
	return p.formOf(r, target)
}

// formOf returns the form of target. StoredState of the context holds the saved values.
func (p *Panel) formOf(r *web.Request, target tokenTarget) (*schema.Blueprint, *schema.EvalContext, error) {
	source := target.source()
	if source == nil {
		return p.pageForm(r, target)
	}

	op, key := target.claims.Operation, target.claims.RecordKey
	if op == tableOperation {
		return nil, nil, errForbidden
	}
	pageAbilities := map[string]Ability{"create": AbilityCreate, "edit": AbilityUpdate, "view": AbilityView}
	if ability, isPage := pageAbilities[op]; isPage && target.relation == nil {
		if !target.canAccess(ability, key) {
			return nil, nil, errForbidden
		}
		bp, state, record, err := target.resource.ResolveSchema(target.ctx, op, key)
		if err != nil {
			return nil, nil, err
		}
		ec := source.EvalContext(target.ctx, op, key, record)
		ec.StoredState = state
		ec.ReadOnly = op == "view"
		return bp, ec, nil
	}
	act, ec, err := sourceAction(target.ctx, source, action.ParseOperation(op, key), key)
	if err != nil {
		return nil, nil, err
	}
	return actionForm(act, ec)
}

// actionForm returns the form of act. StoredState of the context holds the values that the
// action fills the form with.
func actionForm(act *action.Action, ec *schema.EvalContext) (*schema.Blueprint, *schema.EvalContext, error) {
	if act.Schema == nil {
		return nil, nil, action.ErrActionNotFound
	}
	ec.ReadOnly = act.ReadOnly
	if !act.Allowed(ec) {
		return nil, nil, action.ErrActionUnauthorized
	}
	var err error
	ec.StoredState, err = act.InitialState(ec)
	return act.Schema, ec, err
}

// sourceAction returns the action that stack names in source, and the context to run it for
// the record with key.
func sourceAction(ctx context.Context, source RecordSource, stack []wire.MountFrame, key string) (*action.Action, *schema.EvalContext, error) {
	act, err := source.ResolveAction(ctx, stack)
	if err != nil {
		return nil, nil, err
	}
	ec := source.EvalContext(ctx, action.OperationName(stack), key, nil)
	if key != "" {
		ec.Record, err = source.LoadRecord(ctx, key)
	}
	return act, ec, err
}

// pageForm returns the form of a custom page, of a dashboard, or of the tenant pages.
func (p *Panel) pageForm(r *web.Request, target tokenTarget) (*schema.Blueprint, *schema.EvalContext, error) {
	ec := newEvalContext(target.ctx, target.claims.Operation)
	switch target.claims.Page {
	case tenantRegistrationClaim:
		registrar, ok := p.tenant.(TenantRegistrar)
		if !ok {
			return nil, nil, errPageNotFound
		}
		return registrar.RegisterTenantSchema(), ec, nil
	case tenantProfileClaim:
		provider, ok := p.tenant.(TenantProfileProvider)
		if !ok {
			return nil, nil, errPageNotFound
		}
		ec, _, err := tenantProfileContext(r, provider)
		return provider.TenantProfileSchema(), ec, err
	}

	page, err := p.openPage(target)
	if err != nil {
		return nil, nil, err
	}
	if actions, ok := page.(ActionablePage); ok {
		stack := action.ParseOperation(ec.Operation, target.claims.RecordKey)
		if act, err := action.NewRegistry(actions.Actions()...).Resolve(stack); err == nil {
			return actionForm(act, ec)
		}
	}
	if resolver, ok := page.(PageSchemaResolver); ok {
		bp, state, err := resolver.ResolvePageSchema(r.WithContext(target.ctx), ec.Operation)
		ec.StoredState = state
		return bp, ec, err
	}
	if form, ok := page.(FormPage); ok {
		return form.FormSchema(), ec, nil
	}
	return nil, nil, errPageNotFound
}

// openPage returns the page that a token was issued with.
func (p *Panel) openPage(target tokenTarget) (Page, error) {
	slug := target.claims.Page
	if slug == rootPageClaim {
		slug = ""
	}
	page, ok := p.pageMap[slug]
	if !ok {
		return nil, errPageNotFound
	}
	if user, ok := CurrentUser(target.ctx); !ok || !page.CanAccess(target.ctx, user) {
		return nil, errForbidden
	}
	return page, nil
}

func (p *Panel) handleSchemaEvaluate(r *web.Request) *web.Response {
	var req wire.SchemaEvalRequest
	if err := r.JSONInto(&req); err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	bp, ec, err := p.openForm(r, req.ContextToken)
	if err != nil {
		return failureResponse(r, err)
	}
	res, err := schema.EvaluatePatch(bp, ec, req)
	if err != nil {
		return failureResponse(r, err)
	}
	return web.JSON(res)
}

func (p *Panel) handleSchemaValidateStep(r *web.Request) *web.Response {
	var req wire.WizardValidateRequest
	if err := r.JSONInto(&req); err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	bp, ec, err := p.openForm(r, req.ContextToken)
	if err != nil {
		return failureResponse(r, err)
	}
	ec.ReceiveState(bp, req.State)
	errs := schema.ValidateWizardStepByID(bp, req.WizardID, req.StepIndex, ec)
	res := web.JSON(wire.WizardValidateResponse{WireVersion: wire.Version, Valid: len(errs) == 0, Errors: errs})
	if len(errs) > 0 {
		res = res.WithStatus(http.StatusUnprocessableEntity)
	}
	return res
}

// handleSchemaOptions searches the options of a form field or of a table filter.
func (p *Panel) handleSchemaOptions(r *web.Request) *web.Response {
	var req wire.SchemaOptionsRequest
	if err := r.JSONInto(&req); err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	options, err := p.searchOptions(r, req)
	switch {
	case errors.Is(err, table.ErrUnknownFilterField):
		return web.Abort(http.StatusForbidden)
	case errors.Is(err, schema.ErrUnknownField):
		return web.Abort(http.StatusNotFound)
	case err != nil:
		return failureResponse(r, err)
	}
	if options == nil {
		options = []wire.SelectOption{}
	}
	return web.JSON(wire.SchemaOptionsResponse{WireVersion: wire.Version, Options: options})
}

func (p *Panel) searchOptions(r *web.Request, req wire.SchemaOptionsRequest) ([]wire.SelectOption, error) {
	target, err := p.openToken(r, req.ContextToken)
	if err != nil {
		return nil, err
	}
	if target.claims.Operation == tableOperation {
		source, err := target.table()
		if err != nil {
			return nil, err
		}
		ec := source.EvalContext(target.ctx, tableOperation, "", nil)
		ec.State = schema.CloneState(req.State)
		return source.SearchFilterOptions(ec, req.Path, req.Search)
	}

	bp, ec, err := p.formOf(r, target)
	if err != nil {
		return nil, err
	}
	ec.ReceiveState(bp, req.State)
	return schema.SearchOptions(bp, ec, req.Path, req.Search)
}

// openTable returns the table that a token was issued with.
func (p *Panel) openTable(r *web.Request, token string) (tokenTarget, RecordSource, error) {
	target, err := p.openToken(r, token)
	if err != nil {
		return tokenTarget{}, nil, err
	}
	source, err := target.table()
	return target, source, err
}

// handleRelationTable returns a page of the table of a relation manager.
func (p *Panel) handleRelationTable(r *web.Request) *web.Response {
	target, _, err := p.openTable(r, r.URL.Query().Get("context_token"))
	if err != nil {
		return failureResponse(r, err)
	}
	if target.relation == nil {
		return web.Abort(http.StatusForbidden)
	}
	// The table gets a new token, so that it stays usable while the page is open.
	token, err := signContextToken(r.Context(), target.claims)
	if err != nil {
		return web.Fail(err)
	}
	payload, err := target.relation.ExecuteTable(target.ctx, parseTableQueryParams(r, table.RequestParams{ContextToken: token}))
	if err != nil {
		return failureResponse(r, err)
	}
	return web.JSON(payload)
}

func (p *Panel) handleTableCellMutation(r *web.Request) *web.Response {
	var req wire.TableCellMutationRequest
	if err := r.JSONInto(&req); err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	target, source, err := p.openTable(r, req.ContextToken)
	if err != nil {
		return failureResponse(r, err)
	}
	result := source.MutateTableCell(target.ctx, req)
	if result.Err != nil && result.Status >= http.StatusInternalServerError {
		r.Report(result.Err)
	}
	if result.Response != nil {
		return web.JSON(result.Response).WithStatus(result.Status)
	}
	return web.JSON(result.ErrBody).WithStatus(result.Status)
}

func (p *Panel) handleTableReorder(r *web.Request) *web.Response {
	var req wire.TableReorderRequest
	if err := r.JSONInto(&req); err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	target, source, err := p.openTable(r, req.ContextToken)
	if err != nil {
		return failureResponse(r, err)
	}
	if err := source.ReorderTable(target.ctx, req.OrderedKeys); err != nil {
		return failureResponse(r, err)
	}
	return web.NoContent()
}

// openAction returns the action that a stack names, and the context to run it. The token is
// the one of the page or table for a mount, and the one of the action for a submit.
func (p *Panel) openAction(r *web.Request, token string, stack []wire.MountFrame) (*action.Action, *schema.EvalContext, tokenTarget, error) {
	fail := func(err error) (*action.Action, *schema.EvalContext, tokenTarget, error) {
		return nil, nil, tokenTarget{}, err
	}
	target, err := p.openToken(r, token)
	if err != nil {
		return fail(err)
	}
	stackKey := action.LastRecordKey(stack)
	if target.claims.RecordKey != "" && stackKey != "" && stackKey != target.claims.RecordKey {
		return fail(errForbidden) // The token is for another record.
	}
	key := cmp.Or(stackKey, target.claims.RecordKey)

	source := target.source()
	if source == nil {
		page, err := p.openPage(target)
		if err != nil {
			return fail(err)
		}
		actions, ok := page.(ActionablePage)
		if !ok {
			return fail(errPageNotFound)
		}
		act, err := action.NewRegistry(actions.Actions()...).Resolve(stack)
		ec := newEvalContext(target.ctx, "")
		ec.RecordKey = key
		return act, ec, target, err
	}

	act, ec, err := sourceAction(target.ctx, source, stack, key)
	return act, ec, target, err
}

func (p *Panel) handleActionMount(r *web.Request) *web.Response {
	var req wire.ActionMountRequest
	if err := r.JSONInto(&req); err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	act, ec, target, err := p.openAction(r, req.ContextToken, req.MountStack)
	if err != nil {
		return failureResponse(r, err)
	}
	result := action.Mount(act, ec, p.signer, target.claims, req.MountStack)
	if result.Err != nil {
		return failureResponse(r, result.Err)
	}
	return web.JSON(result.Response).WithStatus(result.Status)
}

func (p *Panel) handleActionSubmit(r *web.Request) *web.Response {
	var req wire.ActionSubmitRequest
	if err := r.JSONInto(&req); err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	act, ec, target, err := p.openAction(r, req.ActionToken, req.MountStack)
	if err != nil {
		return failureResponse(r, err)
	}
	if target.claims.Operation != action.OperationName(req.MountStack) || target.claims.RecordKey != ec.RecordKey {
		return web.Abort(http.StatusForbidden) // The token is for another action or record.
	}
	if act.RequiresPasswordConfirm {
		user, _ := CurrentUser(r.Context())
		password, _ := req.State["current_password"].(string)
		problem, ok := p.confirmPassword(r, user, password)
		if !ok {
			return web.Abort(http.StatusForbidden)
		}
		if problem != "" {
			return actionHaltResponse(map[string][]string{"current_password": {problem}})
		}
	}

	var options action.SubmitOptions
	if source := target.source(); source != nil {
		options.ResolveBulkKeys = source.ResolveBulkKeys
		options.ValidateBulkKeys = source.FilterAuthorizedBulkKeys
	}
	result := action.SubmitWithOptions(act, ec, req, options)
	if result.Err != nil {
		if errs := fieldValueErrors(r.Context(), result.Err); errs != nil {
			return actionHaltResponse(errs)
		}
		return failureResponse(r, result.Err)
	}
	if outcome := &result.Response.Outcome; outcome.Type == "redirect" && p.broadcaster != nil && r.HasSession() {
		// The page that the user goes to shows the notifications.
		for _, notification := range outcome.Notifications {
			p.broadcaster.SendFlash(r, notification)
		}
		outcome.Notifications = nil
	}
	return web.JSON(result.Response).WithStatus(result.Status)
}

// actionHaltResponse returns field errors and keeps the modal of the action open.
func actionHaltResponse(errs map[string][]string) *web.Response {
	return web.JSON(wire.ActionSubmitResponse{
		WireVersion: wire.Version,
		Outcome:     wire.ActionOutcome{Type: "halt"},
		Errors:      errs,
	}).WithStatus(http.StatusUnprocessableEntity)
}
