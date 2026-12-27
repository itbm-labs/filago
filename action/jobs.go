package action

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"

	"go.laravel.com/broadcast"
	"go.laravel.com/queue"
	"go.laravel.com/storage"

	"github.com/itbm-labs/filago/internal/report"
	"github.com/itbm-labs/filago/wire"
)

// ErrHandlerNotRegistered indicates that no handler has the importer or exporter name of a job.
var ErrHandlerNotRegistered = errors.New("filago/action: job handler not registered")

const progressEvent = "filago.job.progress"

// try calls fn, and returns false when it panics. The packages of go.laravel.com panic without
// an application, for example in a unit test.
func try(fn func() bool) (ok bool) {
	defer func() { _ = recover() }()
	return fn()
}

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

func lookupJobHandler[H any](handlers map[string]H, name string) (H, error) {
	jobRegistryMu.RLock()
	defer jobRegistryMu.RUnlock()
	handler, ok := handlers[name]
	if !ok {
		return handler, fmt.Errorf("%w: %q", ErrHandlerNotRegistered, name)
	}
	return handler, nil
}

// Jobs returns zero values of Filago's queue-compatible ExportJob and ImportJob structs
// for registration in laravel.Options.Jobs.
func Jobs() []any {
	return []any{ExportJob{}, ImportJob{}}
}

// ExportJob is a queue job that runs the handler of an exporter, saves its progress in
// filago_exports, and broadcasts it.
type ExportJob struct {
	ID       string `json:"id"`
	UserID   string `json:"user_id"`
	TenantID string `json:"tenant_id,omitempty"`
	Exporter string `json:"exporter"`
	Label    string `json:"label,omitempty"`
	Format   string `json:"format,omitempty"` // "csv" (default) | "xlsx"
	// FileDisk is the disk that the handler writes FileName to. It is empty for the default disk.
	FileDisk string   `json:"file_disk,omitempty"`
	FileName string   `json:"file_name,omitempty"`
	Columns  []string `json:"columns,omitempty"`
	Channel  string   `json:"channel,omitempty"`
	// PanelURL is filago.CurrentPanelURL of the request. The progress events use it to link to
	// the file, when DownloadURL is empty.
	PanelURL    string         `json:"panel_url,omitempty"`
	DownloadURL string         `json:"download_url,omitempty"`
	Params      map[string]any `json:"params,omitempty"`
}

// JobName returns the name of ExportJob in the queue.
func (ExportJob) JobName() string { return "filago.export" }

func (j ExportJob) record(status string) ExportRecord {
	return ExportRecord{
		ID: j.ID, UserID: j.UserID, TenantID: j.TenantID, Exporter: j.Exporter,
		FileDisk: j.FileDisk, FileName: j.FileName, Status: status,
	}
}

// Handle runs the ExportJobHandler of the exporter.
func (j ExportJob) Handle(ctx context.Context) error {
	j.ID = cmp.Or(j.ID, newTransferID("exp"))
	report.Error(ctx, ensureTransfer(ctx, exportsTable, j.ID, func() error { return CreateExportRecord(ctx, j.record("queued")) }))
	transfer := transferRun{
		kind:    "export",
		id:      j.ID,
		label:   cmp.Or(j.Label, j.Exporter),
		channel: j.Channel,
		save: func(ctx context.Context, evt wire.JobProgressEvent) error {
			return UpdateExportRecord(ctx, j.ID, evt, j.FileName)
		},
		addLinks: func(evt *wire.JobProgressEvent) {
			link := j.DownloadURL
			if link == "" && j.PanelURL != "" {
				link = j.PanelURL + "/_exports/download?id=" + url.QueryEscape(j.ID)
			}
			if evt.DownloadURL == nil && link != "" && evt.Status == "completed" {
				evt.DownloadURL = &link
			}
		},
	}
	return transfer.run(ctx, func(progress ProgressReporter) (wire.JobProgressEvent, error) {
		handler, err := lookupJobHandler(exportJobHandlers, j.Exporter)
		if err != nil {
			return wire.JobProgressEvent{}, err
		}
		return handler(ctx, j, progress)
	})
}

// ImportJob is a queue job that runs the handler of an importer, saves its progress in
// filago_imports, and broadcasts it. When rows fail, it saves a report about them that the
// user can download.
type ImportJob struct {
	ID        string            `json:"id"`
	UserID    string            `json:"user_id"`
	TenantID  string            `json:"tenant_id,omitempty"`
	Importer  string            `json:"importer"`
	Label     string            `json:"label,omitempty"`
	FileName  string            `json:"file_name,omitempty"`
	FilePath  string            `json:"file_path,omitempty"`
	ColumnMap map[string]string `json:"column_map,omitempty"`
	Channel   string            `json:"channel,omitempty"`
	// PanelURL is filago.CurrentPanelURL of the request. The progress events use it to link to
	// the report about the failed rows, when FailedRowsURL is empty.
	PanelURL      string         `json:"panel_url,omitempty"`
	FailedRowsURL string         `json:"failed_rows_url,omitempty"`
	Params        map[string]any `json:"params,omitempty"`
}

// JobName returns the name of ImportJob in the queue.
func (ImportJob) JobName() string { return "filago.import" }

func (j ImportJob) record(status string) ImportRecord {
	return ImportRecord{
		ID: j.ID, UserID: j.UserID, TenantID: j.TenantID, Importer: j.Importer,
		FileName: j.FileName, FilePath: j.FilePath, Status: status,
	}
}

// Handle runs the ImportJobHandler of the importer.
func (j ImportJob) Handle(ctx context.Context) error {
	j.ID = cmp.Or(j.ID, newTransferID("imp"))
	report.Error(ctx, ensureTransfer(ctx, importsTable, j.ID, func() error { return CreateImportRecord(ctx, j.record("queued")) }))
	hasReport := false
	transfer := transferRun{
		kind:    "import",
		id:      j.ID,
		label:   cmp.Or(j.Label, j.Importer),
		channel: j.Channel,
		save: func(ctx context.Context, evt wire.JobProgressEvent) error {
			return UpdateImportRecord(ctx, j.ID, evt)
		},
		addLinks: func(evt *wire.JobProgressEvent) {
			link := j.FailedRowsURL
			if link == "" && j.PanelURL != "" && hasReport {
				link = j.PanelURL + "/_imports/failed?id=" + url.QueryEscape(j.ID)
			}
			if evt.FailedRowsURL == nil && link != "" && evt.FailedRows > 0 {
				evt.FailedRowsURL = &link
			}
		},
	}
	return transfer.run(ctx, func(progress ProgressReporter) (wire.JobProgressEvent, error) {
		handler, err := lookupJobHandler(importJobHandlers, j.Importer)
		if err != nil {
			return wire.JobProgressEvent{}, err
		}
		result, err := handler(ctx, j, progress)
		if len(result.Errors) > 0 {
			reportErr := saveFailedRows(ctx, j.ID, result.Errors)
			report.Error(ctx, reportErr)
			hasReport = reportErr == nil
		}
		return result.Event, err
	})
}

// FailedRowsPath returns the path, on the default disk, of the report about the rows that an
// import could not save.
func FailedRowsPath(importID string) string {
	return "filago-imports/" + importID + "-failed.csv"
}

func saveFailedRows(ctx context.Context, importID string, rows []ImportRowError) error {
	if !try(func() bool { return storage.From(ctx) != nil }) {
		return errors.New("filago/action: no storage for the report about failed rows")
	}
	var buf bytes.Buffer
	if err := WriteFailedRowsCSV(&buf, rows); err != nil {
		return err
	}
	return storage.Put(ctx, FailedRowsPath(importID), buf.Bytes())
}

// transferRun runs one import or export and publishes its progress.
type transferRun struct {
	kind, id, label, channel string

	save     func(ctx context.Context, evt wire.JobProgressEvent) error
	addLinks func(evt *wire.JobProgressEvent)
}

func (t transferRun) run(ctx context.Context, handle func(ProgressReporter) (wire.JobProgressEvent, error)) error {
	t.publish(ctx, wire.JobProgressEvent{Status: "running"})
	evt, err := handle(func(ctx context.Context, evt wire.JobProgressEvent) {
		// The final event follows when the handler returns, with its links.
		if !isTerminalStatus(evt.Status) {
			t.publish(ctx, evt)
		}
	})
	switch {
	case err != nil:
		evt.Status = "failed"
	case evt.Status != "failed":
		evt.Status = "completed"
	}
	if evt.SuccessfulRows == 0 && evt.FailedRows == 0 {
		evt.SuccessfulRows = evt.ProcessedRows
	}
	t.publish(ctx, evt)
	return err
}

// publish saves and broadcasts evt. A failure does not stop the transfer.
func (t transferRun) publish(ctx context.Context, evt wire.JobProgressEvent) {
	evt.WireVersion = wire.Version
	evt.Event = progressEvent
	evt.JobID = t.id
	evt.Kind = t.kind
	evt.Label = cmp.Or(evt.Label, t.label)
	t.addLinks(&evt)

	if err := t.save(ctx, evt); err != nil {
		report.Error(ctx, fmt.Errorf("filago/action: save progress of %s: %w", t.id, err))
	}
	if t.channel == "" || !try(func() bool { return broadcast.From(ctx) != nil }) {
		return
	}
	channel := broadcast.Private(strings.TrimPrefix(t.channel, "private-"))
	if err := broadcast.SendNow(ctx, channel, progressEvent, evt); err != nil {
		report.Error(ctx, fmt.Errorf("filago/action: broadcast progress of %s: %w", t.id, err))
	}
}

// DispatchExportJob adds a row to filago_exports and queues job. Without a queue, it runs job
// before it returns. The result is the ID of the export.
func DispatchExportJob(ctx context.Context, job ExportJob) (string, error) {
	job.ID = cmp.Or(job.ID, newTransferID("exp"))
	if err := CreateExportRecord(ctx, job.record("queued")); err != nil {
		return job.ID, fmt.Errorf("filago/action: create export record: %w", err)
	}
	return job.ID, dispatchOrRun(ctx, job)
}

// DispatchImportJob adds a row to filago_imports and queues job. Without a queue, it runs job
// before it returns. The result is the ID of the import.
func DispatchImportJob(ctx context.Context, job ImportJob) (string, error) {
	job.ID = cmp.Or(job.ID, newTransferID("imp"))
	if err := CreateImportRecord(ctx, job.record("queued")); err != nil {
		return job.ID, fmt.Errorf("filago/action: create import record: %w", err)
	}
	return job.ID, dispatchOrRun(ctx, job)
}

func dispatchOrRun[J interface{ Handle(context.Context) error }](ctx context.Context, job J) error {
	if !try(func() bool { return queue.From(ctx) != nil }) {
		return job.Handle(ctx)
	}
	_, err := queue.Dispatch(ctx, job)
	return err
}
