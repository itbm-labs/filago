package table

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"

	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/wire"
)

var (
	// ErrColumnNotEditable indicates a client targeted a non-existent or non-editable table column.
	ErrColumnNotEditable = errors.New("filago/table: column is not inline editable")
	// ErrCellUnauthorized indicates the record policy denied updating this record.
	ErrCellUnauthorized = errors.New("filago/table: unauthorized inline cell mutation")
)

// CellMutationResult returns either the authoritative updated cell (Status 200)
// or a rollback error payload (Status 403 / 404 / 422).
type CellMutationResult struct {
	Status   int
	Response *wire.TableCellMutationResponse
	ErrBody  *wire.TableCellMutationError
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

// MutateCell handles PATCH /{panel}/_table/cell safely:
// 1. Resolves the column from the immutable server AST (rejecting unknown/non-editable columns).
// 2. Loads the target record scoped to tenantID.
// 3. Evaluates authorizeFn (ResourcePolicy.Update) and column ValidateCell hook.
// 4. Returns authoritative PreviousCell on error so the frontend rolls back optimistic state cleanly.
func MutateCell[T any](
	ctx context.Context,
	bp *Blueprint,
	repo data.Repository[T],
	tenantID string,
	req wire.TableCellMutationRequest,
	authorizeFn func(record T) bool,
) CellMutationResult {
	col, ok := bp.ColumnByKey(req.Column)
	if !ok || !col.IsInlineEditable() {
		return cellError(http.StatusForbidden, ErrColumnNotEditable.Error(), wire.CellValue{})
	}

	record, err := repo.Find(ctx, req.RecordKey, tenantID)
	if err != nil {
		return cellError(http.StatusNotFound, "Record not found.", wire.CellValue{})
	}

	prevCell := col.evaluateCell(ctx, record)

	if authorizeFn != nil && !authorizeFn(record) {
		return cellError(http.StatusForbidden, "You are not authorized to update this record.", prevCell)
	}

	// Enforce SelectColumn option allow-list when static options are configured.
	if col.kind == "select_inline" && len(col.options) > 0 {
		valStr := fmt.Sprint(req.Value)
		if !slices.ContainsFunc(col.options, func(o wire.SelectOption) bool { return o.Value == valStr && !o.Disabled }) {
			return cellError(http.StatusUnprocessableEntity, fmt.Sprintf("Invalid option %q for %s.", valStr, col.label), prevCell)
		}
	}

	if col.validateFn != nil {
		if err := col.validateFn(record, req.Value); err != nil {
			return cellError(http.StatusUnprocessableEntity, err.Error(), prevCell)
		}
	}

	if col.updateFn != nil {
		if err := col.updateFn(&record, req.Value); err != nil {
			return cellError(http.StatusUnprocessableEntity, err.Error(), prevCell)
		}
	} else {
		if err := data.WritePath(&record, col.key, req.Value); err != nil {
			return cellError(http.StatusUnprocessableEntity, err.Error(), prevCell)
		}
	}

	if tenantID != "" {
		_ = data.WritePath(&record, "tenant_id", tenantID)
	}

	if err := repo.Update(ctx, &record); err != nil {
		return cellError(http.StatusUnprocessableEntity, err.Error(), prevCell)
	}

	return CellMutationResult{
		Status: http.StatusOK,
		Response: &wire.TableCellMutationResponse{
			WireVersion: wire.Version,
			Cell:        col.evaluateCell(ctx, record),
		},
	}
}
