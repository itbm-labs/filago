package action

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.laravel.com/broadcast"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/queue"

	"github.com/itbm-labs/filago/wire"
)

var (
	// ErrTransferNotFound indicates the requested import or export tracking row does not exist
	// (or is not accessible to the requesting user/tenant).
	ErrTransferNotFound = errors.New("filago/action: transfer record not found")
	// ErrHandlerNotRegistered indicates no job handler was registered for the job's importer/exporter name.
	ErrHandlerNotRegistered = errors.New("filago/action: job handler not registered")
)

// ImportRecord mirrors a row in the canonical filago_imports database table.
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

// ExportRecord mirrors a row in the canonical filago_exports database table.
type ExportRecord struct {
	ID             string     `db:"id" json:"id"`
	UserID         string     `db:"user_id" json:"user_id"`
	TenantID       string     `db:"tenant_id" json:"tenant_id"`
	Exporter       string     `db:"exporter" json:"exporter"`
	FileDisk       string     `db:"file_disk" json:"file_disk"`
	FileName       string     `db:"file_name" json:"file_name"`
	Status         string     `db:"status" json:"status"`
	TotalRows      int64      `db:"total_rows" json:"total_rows"`
	ProcessedRows  int64      `db:"processed_rows" json:"processed_rows"`
	SuccessfulRows int64      `db:"successful_rows" json:"successful_rows"`
	CompletedAt    *time.Time `db:"completed_at" json:"completed_at,omitempty"`
	CreatedAt      time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt      time.Time  `db:"updated_at" json:"updated_at"`
}

// hasDatabase reports whether ctx carries an initialized go.laravel.com/db connection
// without panicking in memory-only tests.
func hasDatabase(ctx context.Context) (ok bool) {
	if ctx == nil {
		return false
	}
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	return db.From(ctx) != nil
}

func hasTransferTable(ctx context.Context, table string) bool {
	if !hasDatabase(ctx) {
		return false
	}
	exists, err := db.From(ctx).Schema().HasTable(ctx, table)
	return err == nil && exists
}

func hasQueue(ctx context.Context) (ok bool) {
	if ctx == nil {
		return false
	}
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	return queue.From(ctx) != nil
}

func hasBroadcast(ctx context.Context) (ok bool) {
	if ctx == nil {
		return false
	}
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	return broadcast.From(ctx) != nil
}

func nowTime(ctx context.Context) (t time.Time) {
	if ctx == nil {
		return time.Now().UTC()
	}
	defer func() {
		if recover() != nil {
			t = time.Now().UTC()
		}
	}()
	return date.Now(ctx)
}

func tryBroadcastProgress(ctx context.Context, channelName string, evt wire.JobProgressEvent) {
	if channelName == "" || !hasBroadcast(ctx) {
		return
	}
	ch := broadcast.Private(strings.TrimPrefix(channelName, "private-"))
	_ = broadcast.SendNow(ctx, ch, "filago.job.progress", evt)
}

// CreateImportRecord inserts a new tracking row into filago_imports when a database
// with that table is active on ctx (no-ops gracefully in memory-only contexts).
func CreateImportRecord(ctx context.Context, rec ImportRecord) error {
	if !hasTransferTable(ctx, "filago_imports") {
		return nil
	}
	if rec.ID == "" {
		rec.ID = "imp_" + uuid.NewString()[:8]
	}
	if rec.Status == "" {
		rec.Status = "queued"
	}
	now := nowTime(ctx)
	createdAt := rec.CreatedAt
	if createdAt.IsZero() {
		createdAt = now
	}
	updatedAt := rec.UpdatedAt
	if updatedAt.IsZero() {
		updatedAt = now
	}
	return db.Table("filago_imports").Insert(ctx, db.Values{
		"id":              rec.ID,
		"user_id":         rec.UserID,
		"tenant_id":       rec.TenantID,
		"importer":        rec.Importer,
		"file_name":       rec.FileName,
		"file_path":       rec.FilePath,
		"status":          rec.Status,
		"total_rows":      rec.TotalRows,
		"processed_rows":  rec.ProcessedRows,
		"successful_rows": rec.SuccessfulRows,
		"failed_rows":     rec.FailedRows,
		"completed_at":    rec.CompletedAt,
		"created_at":      createdAt,
		"updated_at":      updatedAt,
	})
}

// UpdateImportRecord updates row counts, status, and completion timestamp in filago_imports.
func UpdateImportRecord(ctx context.Context, id string, evt wire.JobProgressEvent) error {
	if !hasTransferTable(ctx, "filago_imports") {
		return nil
	}
	return updateImportProgress(ctx, id, evt)
}

func updateImportProgress(ctx context.Context, id string, evt wire.JobProgressEvent) error {
	now := nowTime(ctx)
	vals := db.Values{
		"status":          evt.Status,
		"total_rows":      evt.TotalRows,
		"processed_rows":  evt.ProcessedRows,
		"successful_rows": evt.SuccessfulRows,
		"failed_rows":     evt.FailedRows,
		"updated_at":      now,
	}
	if evt.Status == "completed" || evt.Status == "failed" {
		vals["completed_at"] = now
	}
	_, err := db.Table("filago_imports").WhereEq("id", id).Update(ctx, vals)
	return err
}

// FindImport fetches an ImportRecord by ID strictly scoped to userID (and tenantID when non-empty).
func FindImport(ctx context.Context, id, userID, tenantID string) (ImportRecord, error) {
	if !hasTransferTable(ctx, "filago_imports") {
		return ImportRecord{}, ErrTransferNotFound
	}
	q := db.Table("filago_imports").WhereEq("id", id).WhereEq("user_id", userID)
	if tenantID != "" {
		q = q.WhereEq("tenant_id", tenantID)
	}
	rec, err := q.First[ImportRecord](ctx)
	if err != nil {
		var notFound *db.NotFoundError
		if errors.As(err, &notFound) {
			return ImportRecord{}, fmt.Errorf("%w: import %s", ErrTransferNotFound, id)
		}
		return ImportRecord{}, fmt.Errorf("filago/action: find import %s: %w", id, err)
	}
	return rec, nil
}

// ListImports fetches recent ImportRecords for userID (scoped to tenantID when non-empty).
func ListImports(ctx context.Context, userID, tenantID string, limit int) ([]ImportRecord, error) {
	if !hasTransferTable(ctx, "filago_imports") {
		return nil, nil
	}
	if limit <= 0 {
		limit = 25
	}
	q := db.Table("filago_imports").WhereEq("user_id", userID)
	if tenantID != "" {
		q = q.WhereEq("tenant_id", tenantID)
	}
	return q.OrderByDesc("created_at").Limit(limit).Get[ImportRecord](ctx)
}

// CreateExportRecord inserts a new tracking row into filago_exports when a database
// with that table is active on ctx (no-ops gracefully in memory-only contexts).
func CreateExportRecord(ctx context.Context, rec ExportRecord) error {
	if !hasTransferTable(ctx, "filago_exports") {
		return nil
	}
	if rec.ID == "" {
		rec.ID = "exp_" + uuid.NewString()[:8]
	}
	if rec.FileDisk == "" {
		rec.FileDisk = "local"
	}
	if rec.Status == "" {
		rec.Status = "queued"
	}
	now := nowTime(ctx)
	createdAt := rec.CreatedAt
	if createdAt.IsZero() {
		createdAt = now
	}
	updatedAt := rec.UpdatedAt
	if updatedAt.IsZero() {
		updatedAt = now
	}
	return db.Table("filago_exports").Insert(ctx, db.Values{
		"id":              rec.ID,
		"user_id":         rec.UserID,
		"tenant_id":       rec.TenantID,
		"exporter":        rec.Exporter,
		"file_disk":       rec.FileDisk,
		"file_name":       rec.FileName,
		"status":          rec.Status,
		"total_rows":      rec.TotalRows,
		"processed_rows":  rec.ProcessedRows,
		"successful_rows": rec.SuccessfulRows,
		"completed_at":    rec.CompletedAt,
		"created_at":      createdAt,
		"updated_at":      updatedAt,
	})
}

// UpdateExportRecord updates row counts, optional file name, status, and completion timestamp in filago_exports.
func UpdateExportRecord(ctx context.Context, id string, evt wire.JobProgressEvent, fileName string) error {
	if !hasTransferTable(ctx, "filago_exports") {
		return nil
	}
	return updateExportProgress(ctx, id, evt, fileName)
}

func updateExportProgress(ctx context.Context, id string, evt wire.JobProgressEvent, fileName string) error {
	now := nowTime(ctx)
	vals := db.Values{
		"status":          evt.Status,
		"total_rows":      evt.TotalRows,
		"processed_rows":  evt.ProcessedRows,
		"successful_rows": evt.SuccessfulRows,
		"updated_at":      now,
	}
	if fileName != "" {
		vals["file_name"] = fileName
	}
	if evt.Status == "completed" || evt.Status == "failed" {
		vals["completed_at"] = now
	}
	_, err := db.Table("filago_exports").WhereEq("id", id).Update(ctx, vals)
	return err
}

// FindExport fetches an ExportRecord by ID strictly scoped to userID (and tenantID when non-empty).
func FindExport(ctx context.Context, id, userID, tenantID string) (ExportRecord, error) {
	if !hasTransferTable(ctx, "filago_exports") {
		return ExportRecord{}, ErrTransferNotFound
	}
	q := db.Table("filago_exports").WhereEq("id", id).WhereEq("user_id", userID)
	if tenantID != "" {
		q = q.WhereEq("tenant_id", tenantID)
	}
	rec, err := q.First[ExportRecord](ctx)
	if err != nil {
		var notFound *db.NotFoundError
		if errors.As(err, &notFound) {
			return ExportRecord{}, fmt.Errorf("%w: export %s", ErrTransferNotFound, id)
		}
		return ExportRecord{}, fmt.Errorf("filago/action: find export %s: %w", id, err)
	}
	return rec, nil
}

// ListExports fetches recent ExportRecords for userID (scoped to tenantID when non-empty).
func ListExports(ctx context.Context, userID, tenantID string, limit int) ([]ExportRecord, error) {
	if !hasTransferTable(ctx, "filago_exports") {
		return nil, nil
	}
	if limit <= 0 {
		limit = 25
	}
	q := db.Table("filago_exports").WhereEq("user_id", userID)
	if tenantID != "" {
		q = q.WhereEq("tenant_id", tenantID)
	}
	return q.OrderByDesc("created_at").Limit(limit).Get[ExportRecord](ctx)
}

// -----------------------------------------------------------------------------
// go.laravel.com/queue-compatible ExportJob & ImportJob + Thread-Safe Registry
// -----------------------------------------------------------------------------

// ExportJobHandler executes a queued or inline ExportJob and returns its final progress event.
type ExportJobHandler func(ctx context.Context, job ExportJob, reporter ProgressReporter) (wire.JobProgressEvent, error)

// ImportJobHandler executes a queued or inline ImportJob and returns its final ImportResult.
type ImportJobHandler func(ctx context.Context, job ImportJob, reporter ProgressReporter) (ImportResult, error)

var (
	jobRegistryMu     sync.RWMutex
	exportJobHandlers = make(map[string]ExportJobHandler)
	importJobHandlers = make(map[string]ImportJobHandler)
)

// RegisterExportJobHandler registers (or unregisters when handler is nil) a named ExportJobHandler.
func RegisterExportJobHandler(name string, handler ExportJobHandler) {
	jobRegistryMu.Lock()
	defer jobRegistryMu.Unlock()
	if handler == nil {
		delete(exportJobHandlers, name)
		return
	}
	exportJobHandlers[name] = handler
}

// RegisterImportJobHandler registers (or unregisters when handler is nil) a named ImportJobHandler.
func RegisterImportJobHandler(name string, handler ImportJobHandler) {
	jobRegistryMu.Lock()
	defer jobRegistryMu.Unlock()
	if handler == nil {
		delete(importJobHandlers, name)
		return
	}
	importJobHandlers[name] = handler
}

func lookupExportJobHandler(name string) (ExportJobHandler, bool) {
	jobRegistryMu.RLock()
	defer jobRegistryMu.RUnlock()
	h, ok := exportJobHandlers[name]
	return h, ok
}

func lookupImportJobHandler(name string) (ImportJobHandler, bool) {
	jobRegistryMu.RLock()
	defer jobRegistryMu.RUnlock()
	h, ok := importJobHandlers[name]
	return h, ok
}

// Jobs returns zero values of Filago's queue-compatible ExportJob and ImportJob structs
// for registration in laravel.Options.Jobs.
func Jobs() []any {
	return []any{ExportJob{}, ImportJob{}}
}

// ExportJob is a go.laravel.com/queue-compatible job that runs a registered export handler,
// tracks progress in filago_exports, and optionally broadcasts updates over Reverb.
type ExportJob struct {
	ID          string         `json:"id"`
	UserID      string         `json:"user_id"`
	TenantID    string         `json:"tenant_id,omitempty"`
	Exporter    string         `json:"exporter"`
	Label       string         `json:"label,omitempty"`
	Format      string         `json:"format,omitempty"` // "csv" (default) | "xlsx"
	FileDisk    string         `json:"file_disk,omitempty"`
	FileName    string         `json:"file_name,omitempty"`
	Columns     []string       `json:"columns,omitempty"`
	Channel     string         `json:"channel,omitempty"`
	DownloadURL string         `json:"download_url,omitempty"`
	Params      map[string]any `json:"params,omitempty"`
}

// JobName returns the stable queue payload identifier for ExportJob.
func (ExportJob) JobName() string { return "filago.export" }

// Handle executes the registered ExportJobHandler, syncing DB progress and Reverb broadcasts.
func (j ExportJob) Handle(ctx context.Context) error {
	if j.ID == "" {
		j.ID = "exp_" + uuid.NewString()[:8]
	}
	if j.FileDisk == "" {
		j.FileDisk = "local"
	}
	label := j.Label
	if label == "" {
		label = j.Exporter
	}

	trackDB := hasTransferTable(ctx, "filago_exports")
	ensureExportRow := func(status string) {
		if !trackDB {
			return
		}
		now := nowTime(ctx)
		n, err := db.Table("filago_exports").WhereEq("id", j.ID).Update(ctx, db.Values{
			"status":     status,
			"updated_at": now,
		})
		if err == nil && n == 0 {
			_ = CreateExportRecord(ctx, ExportRecord{
				ID:       j.ID,
				UserID:   j.UserID,
				TenantID: j.TenantID,
				Exporter: j.Exporter,
				FileDisk: j.FileDisk,
				FileName: j.FileName,
				Status:   status,
			})
		}
	}

	handler, ok := lookupExportJobHandler(j.Exporter)
	if !ok {
		ensureExportRow("failed")
		if trackDB {
			_ = updateExportProgress(ctx, j.ID, wire.JobProgressEvent{Status: "failed"}, j.FileName)
		}
		return fmt.Errorf("%w: exporter %q", ErrHandlerNotRegistered, j.Exporter)
	}

	ensureExportRow("running")

	var reportedTerminal bool
	reporter := func(rctx context.Context, evt wire.JobProgressEvent) {
		if evt.WireVersion == "" {
			evt.WireVersion = wire.Version
		}
		if evt.Event == "" {
			evt.Event = "filago.job.progress"
		}
		if evt.JobID == "" {
			evt.JobID = j.ID
		}
		if evt.Kind == "" {
			evt.Kind = "export"
		}
		if evt.Label == "" {
			evt.Label = label
		}
		if evt.DownloadURL == nil && j.DownloadURL != "" && evt.Status == "completed" {
			dl := j.DownloadURL
			evt.DownloadURL = &dl
		}
		if evt.Status == "completed" || evt.Status == "failed" {
			reportedTerminal = true
		}
		if trackDB {
			_ = updateExportProgress(rctx, j.ID, evt, j.FileName)
		}
		tryBroadcastProgress(rctx, j.Channel, evt)
	}

	evt, err := handler(ctx, j, reporter)
	if evt.WireVersion == "" {
		evt.WireVersion = wire.Version
	}
	if evt.Event == "" {
		evt.Event = "filago.job.progress"
	}
	if evt.JobID == "" {
		evt.JobID = j.ID
	}
	if evt.Kind == "" {
		evt.Kind = "export"
	}
	if evt.Label == "" {
		evt.Label = label
	}

	if err != nil {
		evt.Status = "failed"
		if trackDB {
			_ = updateExportProgress(ctx, j.ID, evt, j.FileName)
		}
		if !reportedTerminal {
			tryBroadcastProgress(ctx, j.Channel, evt)
		}
		return err
	}

	if evt.Status == "" || evt.Status == "running" || evt.Status == "queued" {
		evt.Status = "completed"
	}
	if evt.SuccessfulRows == 0 && evt.ProcessedRows > 0 && evt.FailedRows == 0 {
		evt.SuccessfulRows = evt.ProcessedRows
	}
	if evt.DownloadURL == nil && j.DownloadURL != "" {
		dl := j.DownloadURL
		evt.DownloadURL = &dl
	}
	if trackDB {
		_ = updateExportProgress(ctx, j.ID, evt, j.FileName)
	}
	if !reportedTerminal {
		tryBroadcastProgress(ctx, j.Channel, evt)
	}
	return nil
}

// ImportJob is a go.laravel.com/queue-compatible job that runs a registered import handler,
// tracks progress in filago_imports, and optionally broadcasts updates over Reverb.
type ImportJob struct {
	ID            string            `json:"id"`
	UserID        string            `json:"user_id"`
	TenantID      string            `json:"tenant_id,omitempty"`
	Importer      string            `json:"importer"`
	Label         string            `json:"label,omitempty"`
	FileName      string            `json:"file_name,omitempty"`
	FilePath      string            `json:"file_path,omitempty"`
	ColumnMap     map[string]string `json:"column_map,omitempty"`
	Channel       string            `json:"channel,omitempty"`
	FailedRowsURL string            `json:"failed_rows_url,omitempty"`
	Params        map[string]any    `json:"params,omitempty"`
}

// JobName returns the stable queue payload identifier for ImportJob.
func (ImportJob) JobName() string { return "filago.import" }

// Handle executes the registered ImportJobHandler, syncing DB progress and Reverb broadcasts.
func (j ImportJob) Handle(ctx context.Context) error {
	if j.ID == "" {
		j.ID = "imp_" + uuid.NewString()[:8]
	}
	label := j.Label
	if label == "" {
		label = j.Importer
	}

	trackDB := hasTransferTable(ctx, "filago_imports")
	ensureImportRow := func(status string) {
		if !trackDB {
			return
		}
		now := nowTime(ctx)
		n, err := db.Table("filago_imports").WhereEq("id", j.ID).Update(ctx, db.Values{
			"status":     status,
			"updated_at": now,
		})
		if err == nil && n == 0 {
			_ = CreateImportRecord(ctx, ImportRecord{
				ID:       j.ID,
				UserID:   j.UserID,
				TenantID: j.TenantID,
				Importer: j.Importer,
				FileName: j.FileName,
				FilePath: j.FilePath,
				Status:   status,
			})
		}
	}

	handler, ok := lookupImportJobHandler(j.Importer)
	if !ok {
		ensureImportRow("failed")
		if trackDB {
			_ = updateImportProgress(ctx, j.ID, wire.JobProgressEvent{Status: "failed"})
		}
		return fmt.Errorf("%w: importer %q", ErrHandlerNotRegistered, j.Importer)
	}

	ensureImportRow("running")

	var reportedTerminal bool
	reporter := func(rctx context.Context, evt wire.JobProgressEvent) {
		if evt.WireVersion == "" {
			evt.WireVersion = wire.Version
		}
		if evt.Event == "" {
			evt.Event = "filago.job.progress"
		}
		if evt.JobID == "" {
			evt.JobID = j.ID
		}
		if evt.Kind == "" {
			evt.Kind = "import"
		}
		if evt.Label == "" {
			evt.Label = label
		}
		if evt.FailedRows > 0 && evt.FailedRowsURL == nil {
			u := j.FailedRowsURL
			if u == "" {
				u = failedRowsURL(j.ID)
			}
			evt.FailedRowsURL = &u
		}
		if evt.Status == "completed" || evt.Status == "failed" {
			reportedTerminal = true
		}
		if trackDB {
			_ = updateImportProgress(rctx, j.ID, evt)
		}
		tryBroadcastProgress(rctx, j.Channel, evt)
	}

	res, err := handler(ctx, j, reporter)
	evt := res.Event
	if evt.WireVersion == "" {
		evt.WireVersion = wire.Version
	}
	if evt.Event == "" {
		evt.Event = "filago.job.progress"
	}
	if evt.JobID == "" {
		evt.JobID = j.ID
	}
	if evt.Kind == "" {
		evt.Kind = "import"
	}
	if evt.Label == "" {
		evt.Label = label
	}
	if evt.FailedRows > 0 && evt.FailedRowsURL == nil {
		u := j.FailedRowsURL
		if u == "" {
			u = failedRowsURL(j.ID)
		}
		evt.FailedRowsURL = &u
	}

	if err != nil {
		evt.Status = "failed"
		if trackDB {
			_ = updateImportProgress(ctx, j.ID, evt)
		}
		if !reportedTerminal {
			tryBroadcastProgress(ctx, j.Channel, evt)
		}
		return err
	}

	if evt.Status == "" || evt.Status == "running" || evt.Status == "queued" {
		evt.Status = "completed"
	}
	if trackDB {
		_ = updateImportProgress(ctx, j.ID, evt)
	}
	if !reportedTerminal {
		tryBroadcastProgress(ctx, j.Channel, evt)
	}
	return nil
}

// DispatchExportJob records a queued row in filago_exports (when DB is available) and
// dispatches job via go.laravel.com/queue.Dispatch when a queue with ExportJob registered
// is active on ctx, falling back to inline execution otherwise.
func DispatchExportJob(ctx context.Context, job ExportJob) (string, error) {
	if job.ID == "" {
		job.ID = "exp_" + uuid.NewString()[:8]
	}
	if job.FileDisk == "" {
		job.FileDisk = "local"
	}
	if err := CreateExportRecord(ctx, ExportRecord{
		ID:       job.ID,
		UserID:   job.UserID,
		TenantID: job.TenantID,
		Exporter: job.Exporter,
		FileDisk: job.FileDisk,
		FileName: job.FileName,
		Status:   "queued",
	}); err != nil {
		return job.ID, fmt.Errorf("filago/action: create export record: %w", err)
	}

	if hasQueue(ctx) {
		_, err := queue.Dispatch(ctx, job)
		if err == nil {
			return job.ID, nil
		}
		if !isUnregisteredQueueJobError(err) {
			return job.ID, err
		}
	}
	return job.ID, job.Handle(ctx)
}

// DispatchImportJob records a queued row in filago_imports (when DB is available) and
// dispatches job via go.laravel.com/queue.Dispatch when a queue with ImportJob registered
// is active on ctx, falling back to inline execution otherwise.
func DispatchImportJob(ctx context.Context, job ImportJob) (string, error) {
	if job.ID == "" {
		job.ID = "imp_" + uuid.NewString()[:8]
	}
	if err := CreateImportRecord(ctx, ImportRecord{
		ID:       job.ID,
		UserID:   job.UserID,
		TenantID: job.TenantID,
		Importer: job.Importer,
		FileName: job.FileName,
		FilePath: job.FilePath,
		Status:   "queued",
	}); err != nil {
		return job.ID, fmt.Errorf("filago/action: create import record: %w", err)
	}

	if hasQueue(ctx) {
		_, err := queue.Dispatch(ctx, job)
		if err == nil {
			return job.ID, nil
		}
		if !isUnregisteredQueueJobError(err) {
			return job.ID, err
		}
	}
	return job.ID, job.Handle(ctx)
}

func isUnregisteredQueueJobError(err error) bool {
	return err != nil && strings.Contains(err.Error(), "isn't a job the application knows")
}
