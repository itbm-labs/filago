package table

import (
	"errors"
	"net/http"
	"slices"

	"go.laravel.com/web"

	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/internal/convert"
	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/wire"
)

// CellMutationResult returns either the authoritative updated cell (Status 200)
// or a rollback error payload (Status 403 / 404 / 422).
type CellMutationResult struct {
	Status   int
	Response *wire.TableCellMutationResponse
	ErrBody  *wire.TableCellMutationError
	Err      error // Cause of a server error, for the log
}

func cellError(status int, message string, previous wire.CellValue) CellMutationResult {
	return CellMutationResult{
		Status: status,
		ErrBody: &wire.TableCellMutationError{
			WireVersion:  wire.Version,
			Error:        message,
			PreviousCell: previous,
		},
	}
}

// cellFailure returns the response for an error from application code. The user sees the
// text of the error only when web.Errorf made it with a 4xx status.
func cellFailure(ec *schema.EvalContext, err error, previous wire.CellValue) CellMutationResult {
	status := web.StatusOf(err)
	message := ec.Text("The value could not be saved. Try again.")
	if visible, ok := errors.AsType[*web.Error](err); ok && status < http.StatusInternalServerError && visible.Message != "" {
		message = visible.Message
	}
	result := cellError(status, message, previous)
	result.Err = err
	return result
}

// MutateCell handles PATCH /{panel}/_table/cell safely:
// 1. Resolves the column from the immutable server AST (rejecting unknown/non-editable columns).
// 2. Loads the target record scoped to tenantID.
// 3. Evaluates authorizeFn (ResourcePolicy.Update) and column ValidateCell hook.
// 4. Returns authoritative PreviousCell on error so the frontend rolls back optimistic state cleanly.
func MutateCell[T any](
	ec *schema.EvalContext,
	bp *Blueprint,
	repo data.Repository[T],
	tenantID string,
	req wire.TableCellMutationRequest,
	authorizeFn func(record T) bool,
) CellMutationResult {
	ctx := ec.Ctx
	col, ok := bp.ColumnByKey(req.Column)
	if !ok || !col.IsInlineEditable() {
		return cellError(http.StatusForbidden, ec.Text("This column cannot be edited."), wire.CellValue{})
	}

	record, err := repo.Find(ctx, req.RecordKey, tenantID)
	if errors.Is(err, data.ErrNotFound) {
		return cellError(http.StatusNotFound, ec.Text("Record not found."), wire.CellValue{})
	}
	if err != nil {
		return cellFailure(ec, err, wire.CellValue{})
	}

	prevCell := col.evaluateCell(ec, record)

	if authorizeFn != nil && !authorizeFn(record) {
		return cellError(http.StatusForbidden, ec.Text("You are not authorized to update this record."), prevCell)
	}

	// Enforce SelectColumn option allow-list when static options are configured.
	if col.kind == "select_inline" && len(col.options) > 0 {
		valStr := convert.Display(req.Value)
		if !slices.ContainsFunc(col.options, func(o wire.SelectOption) bool { return o.Value == valStr && !o.Disabled }) {
			return cellError(http.StatusUnprocessableEntity, ec.T("validation.in", "The selected :attribute is invalid.", map[string]any{"attribute": ec.Text(col.label)}), prevCell)
		}
	}

	if col.validateFn != nil {
		if err := col.validateFn(record, req.Value); err != nil {
			return cellError(http.StatusUnprocessableEntity, err.Error(), prevCell)
		}
	}

	if col.updateFn != nil {
		if err := col.updateFn(&record, req.Value); err != nil {
			return cellFailure(ec, err, prevCell)
		}
	} else if err := data.WritePath(&record, col.key, req.Value); err != nil {
		return cellError(http.StatusUnprocessableEntity, ec.T("validation.invalid", "The :attribute value is not valid.", map[string]any{"attribute": ec.Text(col.label)}), prevCell)
	}

	if err := data.AssignTenant(repo, &record, tenantID); err != nil {
		return cellFailure(ec, err, prevCell)
	}
	if err := repo.Update(ctx, &record); err != nil {
		return cellFailure(ec, err, prevCell)
	}

	return CellMutationResult{
		Status: http.StatusOK,
		Response: &wire.TableCellMutationResponse{
			WireVersion: wire.Version,
			Cell:        col.evaluateCell(ec, record),
		},
	}
}
