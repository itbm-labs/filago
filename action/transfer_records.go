package action

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"github.com/itbm-labs/filago/wire"
)

const (
	importsTable = "filago_imports"
	exportsTable = "filago_exports"

	defaultTransferListLimit = 25
)

// ErrTransferNotFound indicates that the user and tenant have no such import or export.
var ErrTransferNotFound = errors.New("filago/action: transfer record not found")

// ImportRecord is a row of the filago_imports table.
type ImportRecord struct {
	ID             string     `db:"id" json:"id"`
	UserID         string     `db:"user_id" json:"user_id"`
	TenantID       string     `db:"tenant_id" json:"tenant_id"`
	Importer       string     `db:"importer" json:"importer"`
	FileName       string     `db:"file_name" json:"file_name"`
	FilePath       string     `db:"file_path" json:"file_path"`
	Status         string     `db:"status" json:"status"`
	TotalRows      int64      `db:"total_rows" json:"total_rows"`
	ProcessedRows  int64      `db:"processed_rows" json:"processed_rows"`
	SuccessfulRows int64      `db:"successful_rows" json:"successful_rows"`
	FailedRows     int64      `db:"failed_rows" json:"failed_rows"`
	CompletedAt    *time.Time `db:"completed_at" json:"completed_at,omitempty"`
	CreatedAt      time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt      time.Time  `db:"updated_at" json:"updated_at"`
}

// ExportRecord is a row of the filago_exports table.
type ExportRecord struct {
	ID             string     `db:"id" json:"id"`
	UserID         string     `db:"user_id" json:"user_id"`
	TenantID       string     `db:"tenant_id" json:"tenant_id"`
	Exporter       string     `db:"exporter" json:"exporter"`
	FileDisk       string     `db:"file_disk" json:"file_disk"` // Empty for the default disk
	FileName       string     `db:"file_name" json:"file_name"`
	Status         string     `db:"status" json:"status"`
	TotalRows      int64      `db:"total_rows" json:"total_rows"`
	ProcessedRows  int64      `db:"processed_rows" json:"processed_rows"`
	SuccessfulRows int64      `db:"successful_rows" json:"successful_rows"`
	CompletedAt    *time.Time `db:"completed_at" json:"completed_at,omitempty"`
	CreatedAt      time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt      time.Time  `db:"updated_at" json:"updated_at"`
}

func hasDatabase(ctx context.Context) bool {
	return try(func() bool { return db.From(ctx) != nil })
}

// hasTransferTable reports whether the application stores transfers. Imports and exports also
// work without a database, and then nothing tracks them.
func hasTransferTable(ctx context.Context, table string) bool {
	if !hasDatabase(ctx) {
		return false
	}
	exists, err := db.From(ctx).Schema().HasTable(ctx, table)
	return err == nil && exists
}

// CreateImportRecord adds a row to filago_imports. It does nothing without that table.
func CreateImportRecord(ctx context.Context, rec ImportRecord) error {
	return createTransfer(ctx, importsTable, rec.CreatedAt, db.Values{
		"id":              cmp.Or(rec.ID, newTransferID("imp")),
		"user_id":         rec.UserID,
		"tenant_id":       rec.TenantID,
		"importer":        rec.Importer,
		"file_name":       rec.FileName,
		"file_path":       rec.FilePath,
		"status":          cmp.Or(rec.Status, "queued"),
		"total_rows":      rec.TotalRows,
		"processed_rows":  rec.ProcessedRows,
		"successful_rows": rec.SuccessfulRows,
		"failed_rows":     rec.FailedRows,
		"completed_at":    rec.CompletedAt,
	})
}

// CreateExportRecord adds a row to filago_exports. It does nothing without that table.
func CreateExportRecord(ctx context.Context, rec ExportRecord) error {
	return createTransfer(ctx, exportsTable, rec.CreatedAt, db.Values{
		"id":              cmp.Or(rec.ID, newTransferID("exp")),
		"user_id":         rec.UserID,
		"tenant_id":       rec.TenantID,
		"exporter":        rec.Exporter,
		"file_disk":       rec.FileDisk,
		"file_name":       rec.FileName,
		"status":          cmp.Or(rec.Status, "queued"),
		"total_rows":      rec.TotalRows,
		"processed_rows":  rec.ProcessedRows,
		"successful_rows": rec.SuccessfulRows,
		"completed_at":    rec.CompletedAt,
	})
}

func createTransfer(ctx context.Context, table string, createdAt time.Time, values db.Values) error {
	if !hasTransferTable(ctx, table) {
		return nil
	}
	now := date.Now(ctx)
	values["created_at"] = now
	if !createdAt.IsZero() {
		values["created_at"] = createdAt
	}
	values["updated_at"] = now
	return db.Table(table).Insert(ctx, values)
}

// UpdateImportRecord saves the status and row counts of evt to filago_imports.
func UpdateImportRecord(ctx context.Context, id string, evt wire.JobProgressEvent) error {
	values := progressValues(evt)
	values["failed_rows"] = evt.FailedRows
	return updateTransfer(ctx, importsTable, id, evt.Status, values)
}

// UpdateExportRecord saves the status and row counts of evt to filago_exports, and the file
// name when it is not empty.
func UpdateExportRecord(ctx context.Context, id string, evt wire.JobProgressEvent, fileName string) error {
	values := progressValues(evt)
	if fileName != "" {
		values["file_name"] = fileName
	}
	return updateTransfer(ctx, exportsTable, id, evt.Status, values)
}

func progressValues(evt wire.JobProgressEvent) db.Values {
	return db.Values{
		"status":          evt.Status,
		"total_rows":      evt.TotalRows,
		"processed_rows":  evt.ProcessedRows,
		"successful_rows": evt.SuccessfulRows,
	}
}

// ensureTransfer calls create when the table has no row for id, because the application queued
// the job itself.
func ensureTransfer(ctx context.Context, table, id string, create func() error) error {
	if !hasTransferTable(ctx, table) {
		return nil
	}
	if exists, err := db.Table(table).WhereEq("id", id).Exists(ctx); exists || err != nil {
		return err
	}
	return create()
}

func updateTransfer(ctx context.Context, table, id, status string, values db.Values) error {
	if !hasTransferTable(ctx, table) {
		return nil
	}
	now := date.Now(ctx)
	values["updated_at"] = now
	if isTerminalStatus(status) {
		values["completed_at"] = now
	}
	_, err := db.Table(table).WhereEq("id", id).Update(ctx, values)
	return err
}

// transfersOf returns the query for the transfers of a user. An empty tenantID selects the
// transfers of every tenant.
func transfersOf(table, userID, tenantID string) *db.Query {
	query := db.Table(table).WhereEq("user_id", userID)
	if tenantID != "" {
		query = query.WhereEq("tenant_id", tenantID)
	}
	return query
}

func findTransfer[R any](ctx context.Context, table, id, userID, tenantID string) (R, error) {
	var none R
	if !hasTransferTable(ctx, table) {
		return none, ErrTransferNotFound
	}
	record, err := transfersOf(table, userID, tenantID).WhereEq("id", id).First[R](ctx)
	if _, notFound := errors.AsType[*db.NotFoundError](err); notFound {
		return none, fmt.Errorf("%w: %s", ErrTransferNotFound, id)
	}
	if err != nil {
		return none, fmt.Errorf("filago/action: find %s in %s: %w", id, table, err)
	}
	return record, nil
}

func listTransfers[R any](ctx context.Context, table, userID, tenantID string, limit int) ([]R, error) {
	if !hasTransferTable(ctx, table) {
		return nil, nil
	}
	if limit <= 0 {
		limit = defaultTransferListLimit
	}
	return transfersOf(table, userID, tenantID).OrderByDesc("created_at").Limit(limit).Get[R](ctx)
}

// FindImport returns an import of the user. The tenant must match when tenantID is not empty.
func FindImport(ctx context.Context, id, userID, tenantID string) (ImportRecord, error) {
	return findTransfer[ImportRecord](ctx, importsTable, id, userID, tenantID)
}

// FindExport returns an export of the user. The tenant must match when tenantID is not empty.
func FindExport(ctx context.Context, id, userID, tenantID string) (ExportRecord, error) {
	return findTransfer[ExportRecord](ctx, exportsTable, id, userID, tenantID)
}

// ListImports returns the newest imports of the user, 25 when limit is zero.
func ListImports(ctx context.Context, userID, tenantID string, limit int) ([]ImportRecord, error) {
	return listTransfers[ImportRecord](ctx, importsTable, userID, tenantID, limit)
}

// ListExports returns the newest exports of the user, 25 when limit is zero.
func ListExports(ctx context.Context, userID, tenantID string, limit int) ([]ExportRecord, error) {
	return listTransfers[ExportRecord](ctx, exportsTable, userID, tenantID, limit)
}
