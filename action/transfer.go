package action

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"strings"

	"github.com/google/uuid"
	"go.laravel.com/broadcast"

	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/schema"
	"github.com/itbm-labs/filago/wire"
)

// ExportColumn maps one CSV/spreadsheet export column from a record.
type ExportColumn[T any] struct {
	Key    string
	Label  string
	Format func(record T) string
}

// ProgressReporter receives real-time job progress snapshots (e.g. to broadcast over Reverb).
type ProgressReporter func(ctx context.Context, evt wire.JobProgressEvent)

// ReverbProgressReporter builds a ProgressReporter that publishes wire.JobProgressEvent
// onto the private user Reverb channel (`filago.{panel}.tenant.{tenantID}.user.{userID}`).
func ReverbProgressReporter(channelName string) ProgressReporter {
	ch := broadcast.Private(channelName)
	return func(ctx context.Context, evt wire.JobProgressEvent) {
		_ = broadcast.SendNow(ctx, ch, "filago.job.progress", evt)
	}
}

// ExportCSV streams records matching spec from repo into w as CSV in bounded page chunks,
// invoking reporter after each chunk and upon completion.
func ExportCSV[T any](
	ctx context.Context,
	jobID string,
	label string,
	repo data.Repository[T],
	spec data.QuerySpec,
	columns []ExportColumn[T],
	w io.Writer,
	reporter ProgressReporter,
) (wire.JobProgressEvent, error) {
	if jobID == "" {
		jobID = "exp_" + uuid.NewString()[:8]
	}

	cw := csv.NewWriter(w)
	headers := make([]string, len(columns))
	for i, c := range columns {
		if c.Label != "" {
			headers[i] = c.Label
		} else {
			headers[i] = c.Key
		}
	}
	if err := cw.Write(headers); err != nil {
		return wire.JobProgressEvent{}, fmt.Errorf("filago/action: write CSV header: %w", err)
	}

	if spec.PerPage <= 0 {
		spec.PerPage = 500
	}
	spec.Page = 1

	evt := wire.JobProgressEvent{
		WireVersion: wire.Version,
		Event:       "filago.job.progress",
		JobID:       jobID,
		Kind:        "export",
		Label:       label,
		Status:      "running",
	}

	for {
		pageRes, err := repo.Paginate(ctx, spec, nil)
		if err != nil {
			evt.Status = "failed"
			if reporter != nil {
				reporter(ctx, evt)
			}
			return evt, fmt.Errorf("filago/action: export page %d: %w", spec.Page, err)
		}
		evt.TotalRows = pageRes.Total

		rowBuf := make([]string, len(columns))
		for _, rec := range pageRes.Items {
			for i, col := range columns {
				if col.Format != nil {
					rowBuf[i] = col.Format(rec)
				} else if val, ok := data.ReadPath(rec, col.Key); ok && val != nil {
					rowBuf[i] = fmt.Sprint(val)
				} else {
					rowBuf[i] = ""
				}
			}
			if err := cw.Write(rowBuf); err != nil {
				evt.Status = "failed"
				return evt, fmt.Errorf("filago/action: write CSV row: %w", err)
			}
			evt.ProcessedRows++
		}
		cw.Flush()
		if err := cw.Error(); err != nil {
			evt.Status = "failed"
			return evt, err
		}
		if reporter != nil {
			reporter(ctx, evt)
		}

		if len(pageRes.Items) == 0 || evt.ProcessedRows >= evt.TotalRows {
			break
		}
		spec.Page++
	}

	evt.Status = "completed"
	if reporter != nil {
		reporter(ctx, evt)
	}
	return evt, nil
}

// ImportColumn defines one expected CSV import column and validation rules.
type ImportColumn struct {
	Key      string
	Label    string
	Required bool
	Validate func(val string) error
}

// ImportRowError records a failed row number and reason during streaming CSV import.
type ImportRowError struct {
	Row     int
	Message string
}

// ImportResult summarizes a completed streaming CSV import.
type ImportResult struct {
	Event  wire.JobProgressEvent
	Errors []ImportRowError
}

// ImportCSV streams CSV rows from r, validates columns, calls handleRow for each valid row,
// and emits real-time progress events without aborting the entire import on single-row failures.
func ImportCSV(
	ctx context.Context,
	jobID string,
	label string,
	r io.Reader,
	columns []ImportColumn,
	handleRow func(ctx context.Context, row map[string]string) error,
	reporter ProgressReporter,
) (ImportResult, error) {
	if jobID == "" {
		jobID = "imp_" + uuid.NewString()[:8]
	}

	cr := csv.NewReader(r)
	headerRow, err := cr.Read()
	if err != nil {
		return ImportResult{}, fmt.Errorf("filago/action: read CSV header: %w", err)
	}

	headerIndex := make(map[string]int, len(headerRow))
	for i, h := range headerRow {
		norm := strings.ToLower(strings.TrimSpace(h))
		headerIndex[norm] = i
	}

	colIndex := make(map[string]int, len(columns))
	for _, c := range columns {
		if idx, ok := headerIndex[strings.ToLower(c.Key)]; ok {
			colIndex[c.Key] = idx
		} else if c.Label != "" {
			if idx, ok := headerIndex[strings.ToLower(c.Label)]; ok {
				colIndex[c.Key] = idx
			}
		}
	}

	evt := wire.JobProgressEvent{
		WireVersion: wire.Version,
		Event:       "filago.job.progress",
		JobID:       jobID,
		Kind:        "import",
		Label:       label,
		Status:      "running",
	}
	var rowErrors []ImportRowError
	rowNum := 1 // 1-based data row index (excluding header)

	for {
		if err := ctx.Err(); err != nil {
			evt.Status = "failed"
			return ImportResult{Event: evt, Errors: rowErrors}, err
		}

		record, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			evt.FailedRows++
			rowErrors = append(rowErrors, ImportRowError{Row: rowNum, Message: err.Error()})
			rowNum++
			continue
		}

		rowMap := make(map[string]string, len(columns))
		var validationErr string
		for _, c := range columns {
			val := ""
			if idx, ok := colIndex[c.Key]; ok && idx < len(record) {
				val = strings.TrimSpace(record[idx])
			}
			if c.Required && val == "" {
				validationErr = fmt.Sprintf("column %q is required", c.Key)
				break
			}
			if c.Validate != nil && val != "" {
				if verr := c.Validate(val); verr != nil {
					validationErr = fmt.Sprintf("column %q: %v", c.Key, verr)
					break
				}
			}
			rowMap[c.Key] = val
		}

		if validationErr != "" {
			evt.FailedRows++
			rowErrors = append(rowErrors, ImportRowError{Row: rowNum, Message: validationErr})
		} else if err := handleRow(ctx, rowMap); err != nil {
			evt.FailedRows++
			rowErrors = append(rowErrors, ImportRowError{Row: rowNum, Message: err.Error()})
		} else {
			evt.ProcessedRows++
		}
		evt.TotalRows++
		if reporter != nil && evt.TotalRows%50 == 0 {
			reporter(ctx, evt)
		}
		rowNum++
	}

	evt.Status = "completed"
	if reporter != nil {
		reporter(ctx, evt)
	}
	return ImportResult{Event: evt, Errors: rowErrors}, nil
}

// ExportAction builds a standard Filament-style Export header Action with modal confirmation.
func ExportAction(name, label string, dispatch func(ec *schema.EvalContext, formData map[string]any) (Outcome, error)) *Action {
	return New(name).
		WithLabel(label).
		WithIcon("heroicon-o-arrow-down-tray").
		WithColor("gray").
		AsHeader().
		WithModal(wire.ModalConfig{
			Heading:     label,
			Description: "Export matching records as a CSV file.",
			Width:       "md",
			SubmitLabel: "Start Export",
			CancelLabel: "Cancel",
		}).
		WithRun(dispatch)
}

// ImportAction builds a standard Filament-style Import header Action with a CSV FileUpload field.
func ImportAction(name, label string, dispatch func(ec *schema.EvalContext, formData map[string]any) (Outcome, error)) *Action {
	return New(name).
		WithLabel(label).
		WithIcon("heroicon-o-arrow-up-tray").
		WithColor("gray").
		AsHeader().
		WithSchema(schema.NewBlueprint(
			schema.FileUpload("file").
				Label("CSV File").
				AcceptedFileTypes("text/csv", "application/vnd.ms-excel").
				Required(),
		)).
		WithModal(wire.ModalConfig{
			Heading:     label,
			Description: "Upload a CSV file to import records in the background.",
			Width:       "lg",
			SubmitLabel: "Start Import",
			CancelLabel: "Cancel",
		}).
		WithRun(dispatch)
}
