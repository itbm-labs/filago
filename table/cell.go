package table

import (
	"context"
	"errors"
	"fmt"
	"net/http"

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

// MutateCell handles PATCH /{panel}/_table/cell safely:
//  1. Resolves the column from the immutable server AST (rejecting unknown/non-editable columns).
//  2. Loads the target record scoped to tenantID.
//  3. Evaluates authorizeFn (ResourcePolicy.Update) and column ValidateCell hook.
//  4. Returns authoritative PreviousCell on 422/403-with-record errors so the frontend rolls back
//     optimistic state cleanly; PreviousCell is omitted when no record/cell could be resolved.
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
		return CellMutationResult{
			Status: http.StatusForbidden,
			ErrBody: &wire.TableCellMutationError{
				WireVersion: wire.Version,
				Error:       ErrColumnNotEditable.Error(),
			},
		}
	}

	record, err := repo.Find(ctx, req.RecordKey, tenantID)
	if err != nil {
		return CellMutationResult{
			Status: http.StatusNotFound,
			ErrBody: &wire.TableCellMutationError{
				WireVersion: wire.Version,
				Error:       "Record not found.",
			},
		}
	}

	prevCell := col.evaluateCell(record)

	if authorizeFn != nil && !authorizeFn(record) {
		return CellMutationResult{
			Status: http.StatusForbidden,
			ErrBody: &wire.TableCellMutationError{
				WireVersion:  wire.Version,
				Error:        "You are not authorized to update this record.",
				PreviousCell: &prevCell,
			},
		}
	}

	// Enforce SelectColumn option allow-list when static options are configured.
	if col.kind == "select_inline" && len(col.options) > 0 {
		valStr := fmt.Sprint(req.Value)
		validOpt := false
		for _, o := range col.options {
			if o.Value == valStr && !o.Disabled {
				validOpt = true
				break
			}
		}
		if !validOpt {
			return CellMutationResult{
				Status: http.StatusUnprocessableEntity,
				ErrBody: &wire.TableCellMutationError{
					WireVersion:  wire.Version,
					Error:        fmt.Sprintf("Invalid option %q for %s.", valStr, col.label),
					PreviousCell: &prevCell,
				},
			}
		}
	}

	if col.validateFn != nil {
		if err := col.validateFn(record, req.Value); err != nil {
			return CellMutationResult{
				Status: http.StatusUnprocessableEntity,
				ErrBody: &wire.TableCellMutationError{
					WireVersion:  wire.Version,
					Error:        err.Error(),
					PreviousCell: &prevCell,
				},
			}
		}
	}

	if col.updateFn != nil {
		if err := col.updateFn(&record, req.Value); err != nil {
			return CellMutationResult{
				Status: http.StatusUnprocessableEntity,
				ErrBody: &wire.TableCellMutationError{
					WireVersion:  wire.Version,
					Error:        err.Error(),
					PreviousCell: &prevCell,
				},
			}
		}
	} else {
		if err := data.WritePath(&record, col.key, req.Value); err != nil {
			return CellMutationResult{
				Status: http.StatusUnprocessableEntity,
				ErrBody: &wire.TableCellMutationError{
					WireVersion:  wire.Version,
					Error:        err.Error(),
					PreviousCell: &prevCell,
				},
			}
		}
	}

	if err := repo.Update(ctx, &record); err != nil {
		return CellMutationResult{
			Status: http.StatusUnprocessableEntity,
			ErrBody: &wire.TableCellMutationError{
				WireVersion:  wire.Version,
				Error:        err.Error(),
				PreviousCell: &prevCell,
			},
		}
	}

	return CellMutationResult{
		Status: http.StatusOK,
		Response: &wire.TableCellMutationResponse{
			WireVersion: wire.Version,
			Cell:        col.evaluateCell(record),
		},
	}
}
