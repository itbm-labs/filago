package action

import (
	"bytes"
	"cmp"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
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

// newTransferID returns a unique job ID such as "exp_<uuid>".
func newTransferID(prefix string) string { return prefix + "_" + uuid.NewString() }

func isTerminalStatus(status string) bool { return status == "completed" || status == "failed" }

// exportHeaders returns the header row for columns, with the key used for a column
// that has no label.
func exportHeaders[T any](columns []ExportColumn[T]) []string {
	headers := make([]string, len(columns))
	for i, c := range columns {
		headers[i] = cmp.Or(c.Label, c.Key)
	}
	return headers
}

func exportRow[T any](columns []ExportColumn[T], rec T) []string {
	row := make([]string, len(columns))
	for i, col := range columns {
		if col.Format != nil {
			row[i] = col.Format(rec)
		} else if val, ok := data.ReadPath(rec, col.Key); ok && val != nil {
			row[i] = fmt.Sprint(val)
		}
	}
	return row
}

// exportSink receives export rows. close runs once after the last row.
type exportSink struct {
	writeRow func(row []string) error
	endPage  func() error
	close    func() error
}

// runExport reads every record that matches spec in bounded pages, sends the rows to
// sink, and reports progress after each page and at the end.
func runExport[T any](
	ctx context.Context,
	jobID string,
	label string,
	repo data.Repository[T],
	spec data.QuerySpec,
	columns []ExportColumn[T],
	reporter ProgressReporter,
	sink exportSink,
) (wire.JobProgressEvent, error) {
	if spec.PerPage <= 0 {
		spec.PerPage = 500
	}
	// An export always reads all pages in order, whatever pagination the table uses.
	spec.Pagination = "offset"
	spec.Cursor = ""
	spec.Page = 1

	evt := wire.JobProgressEvent{
		WireVersion: wire.Version,
		Event:       "filago.job.progress",
		JobID:       jobID,
		Kind:        "export",
		Label:       label,
		Status:      "running",
	}
	trackDB := hasTransferTable(ctx, "filago_exports")
	publish := func() {
		if trackDB {
			_ = updateExportProgress(ctx, jobID, evt, "")
		}
		if reporter != nil {
			reporter(ctx, evt)
		}
	}
	fail := func(err error) (wire.JobProgressEvent, error) {
		evt.Status = "failed"
		publish()
		return evt, err
	}

	for {
		page, err := repo.Paginate(ctx, spec, nil)
		if err != nil {
			return fail(fmt.Errorf("filago/action: export page %d: %w", spec.Page, err))
		}
		evt.TotalRows = page.Total
		for _, rec := range page.Items {
			if err := sink.writeRow(exportRow(columns, rec)); err != nil {
				return fail(fmt.Errorf("filago/action: write export row: %w", err))
			}
			evt.ProcessedRows++
			evt.SuccessfulRows++
		}
		if err := sink.endPage(); err != nil {
			return fail(fmt.Errorf("filago/action: write export page %d: %w", spec.Page, err))
		}
		publish()
		if len(page.Items) == 0 || evt.ProcessedRows >= evt.TotalRows {
			break
		}
		spec.Page++
	}

	if err := sink.close(); err != nil {
		return fail(fmt.Errorf("filago/action: finish export: %w", err))
	}
	evt.Status = "completed"
	publish()
	return evt, nil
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
		jobID = newTransferID("exp")
	}

	cw := csv.NewWriter(w)
	if err := cw.Write(exportHeaders(columns)); err != nil {
		return wire.JobProgressEvent{}, fmt.Errorf("filago/action: write CSV header: %w", err)
	}
	flush := func() error {
		cw.Flush()
		return cw.Error()
	}
	return runExport(ctx, jobID, label, repo, spec, columns, reporter, exportSink{
		writeRow: cw.Write,
		endPage:  flush,
		close:    flush,
	})
}

// ImportColumn defines one expected CSV import column and validation rules.
type ImportColumn struct {
	Key      string
	Label    string
	Example  string
	Required bool
	Validate func(val string) error
}

// ImportRowError records a failed row number, optional captured values, and reason during streaming CSV import.
type ImportRowError struct {
	Row     int
	Data    map[string]string
	Message string
}

// ImportResult summarizes a completed streaming CSV import.
type ImportResult struct {
	Event  wire.JobProgressEvent
	Errors []ImportRowError
}

// SampleCSV generates a downloadable CSV template containing headers (and an example row
// when any ImportColumn defines an Example value).
func SampleCSV(columns []ImportColumn) []byte {
	var buf bytes.Buffer
	cw := csv.NewWriter(&buf)

	headers := make([]string, len(columns))
	examples := make([]string, len(columns))
	hasExamples := false
	for i, c := range columns {
		headers[i] = cmp.Or(c.Label, c.Key)
		examples[i] = c.Example
		if c.Example != "" {
			hasExamples = true
		}
	}
	_ = cw.Write(headers)
	if hasExamples {
		_ = cw.Write(examples)
	}
	cw.Flush()
	return buf.Bytes()
}

// WriteFailedRowsCSV writes failed import rows to w as CSV containing row, error,
// and any captured column values sorted deterministically by column key.
func WriteFailedRowsCSV(w io.Writer, errs []ImportRowError) error {
	cw := csv.NewWriter(w)

	keySet := make(map[string]struct{})
	for _, e := range errs {
		for k := range e.Data {
			keySet[k] = struct{}{}
		}
	}
	dataKeys := slices.Sorted(maps.Keys(keySet))

	header := make([]string, 0, 2+len(dataKeys))
	header = append(header, "row", "error")
	header = append(header, dataKeys...)
	if err := cw.Write(header); err != nil {
		return fmt.Errorf("filago/action: write failed rows CSV header: %w", err)
	}

	rowBuf := make([]string, len(header))
	for _, e := range errs {
		rowBuf[0] = strconv.Itoa(e.Row)
		rowBuf[1] = e.Message
		for i, k := range dataKeys {
			rowBuf[2+i] = e.Data[k]
		}
		if err := cw.Write(rowBuf); err != nil {
			return fmt.Errorf("filago/action: write failed rows CSV row: %w", err)
		}
	}
	cw.Flush()
	return cw.Error()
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
	return ImportCSVWithMapping(ctx, jobID, label, r, columns, nil, handleRow, reporter)
}

// ImportCSVWithMapping streams CSV rows from r using an optional columnMap mapping
// CSV header names to ImportColumn keys (falling back to Key/Label matching), validates
// columns, populates SuccessfulRows and FailedRowsURL when errors occur, and updates DB
// tracking when filago_imports is available.
func ImportCSVWithMapping(
	ctx context.Context,
	jobID string,
	label string,
	r io.Reader,
	columns []ImportColumn,
	columnMap map[string]string,
	handleRow func(ctx context.Context, row map[string]string) error,
	reporter ProgressReporter,
) (ImportResult, error) {
	if jobID == "" {
		jobID = newTransferID("imp")
	}

	cr := csv.NewReader(r)
	headerRow, err := cr.Read()
	if err != nil {
		return ImportResult{}, fmt.Errorf("filago/action: read CSV header: %w", err)
	}

	// Excel saves UTF-8 CSV files with a byte order mark before the first header.
	headerRow[0] = strings.TrimPrefix(headerRow[0], "\ufeff")

	headerIndex := make(map[string]int, len(headerRow))
	for i, h := range headerRow {
		norm := strings.ToLower(strings.TrimSpace(h))
		headerIndex[norm] = i
	}

	colIndex := make(map[string]int, len(columns))
	for csvHeader, colKey := range columnMap {
		colKey = strings.TrimSpace(colKey)
		if colKey == "" {
			continue
		}
		normHeader := strings.ToLower(strings.TrimSpace(csvHeader))
		if idx, ok := headerIndex[normHeader]; ok {
			colIndex[colKey] = idx
		}
	}
	for _, c := range columns {
		if _, mapped := colIndex[c.Key]; mapped {
			continue
		}
		if idx, ok := headerIndex[strings.ToLower(strings.TrimSpace(c.Key))]; ok {
			colIndex[c.Key] = idx
		} else if c.Label != "" {
			if idx, ok := headerIndex[strings.ToLower(strings.TrimSpace(c.Label))]; ok {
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
	trackDB := hasTransferTable(ctx, "filago_imports")
	publish := func() {
		if trackDB {
			_ = updateImportProgress(ctx, jobID, evt)
		}
		if reporter != nil {
			reporter(ctx, evt)
		}
	}
	var rowErrors []ImportRowError
	finish := func(status string, err error) (ImportResult, error) {
		evt.Status = status
		if evt.FailedRows > 0 {
			u := failedRowsURL(jobID)
			evt.FailedRowsURL = &u
		}
		publish()
		return ImportResult{Event: evt, Errors: rowErrors}, err
	}
	rowNum := 1 // 1-based data row index (excluding header)

	for {
		if err := ctx.Err(); err != nil {
			return finish("failed", err)
		}

		record, err := cr.Read()
		if err == io.EOF {
			break
		}
		var parseErr *csv.ParseError
		if errors.As(err, &parseErr) {
			evt.FailedRows++
			evt.TotalRows++
			rowErrors = append(rowErrors, ImportRowError{Row: rowNum, Message: err.Error()})
			rowNum++
			continue
		}
		if err != nil {
			// The source itself failed, so each later read fails in the same way.
			return finish("failed", fmt.Errorf("filago/action: read CSV row %d: %w", rowNum, err))
		}

		rowMap := make(map[string]string, len(columns))
		var validationErr string
		for _, c := range columns {
			val := ""
			if idx, ok := colIndex[c.Key]; ok && idx < len(record) {
				val = strings.TrimSpace(record[idx])
			}
			rowMap[c.Key] = val
			if validationErr == "" {
				if c.Required && val == "" {
					validationErr = fmt.Sprintf("column %q is required", c.Key)
				} else if c.Validate != nil && val != "" {
					if verr := c.Validate(val); verr != nil {
						validationErr = fmt.Sprintf("column %q: %v", c.Key, verr)
					}
				}
			}
		}

		if validationErr != "" {
			evt.FailedRows++
			rowErrors = append(rowErrors, ImportRowError{Row: rowNum, Data: rowMap, Message: validationErr})
		} else if err := handleRow(ctx, rowMap); err != nil {
			evt.FailedRows++
			rowErrors = append(rowErrors, ImportRowError{Row: rowNum, Data: rowMap, Message: err.Error()})
		} else {
			evt.ProcessedRows++
			evt.SuccessfulRows++
		}
		evt.TotalRows++
		if evt.TotalRows%50 == 0 {
			publish()
		}
		rowNum++
	}

	return finish("completed", nil)
}

func failedRowsURL(jobID string) string {
	return fmt.Sprintf("/_imports/%s/failed-rows", jobID)
}

func transferAction(
	name, label, icon string,
	bp *schema.Blueprint,
	modal wire.ModalConfig,
	dispatch func(ec *schema.EvalContext, formData map[string]any) (Outcome, error),
) *Action {
	modal.Heading = label
	modal.CancelLabel = "Cancel"
	act := New(name).WithLabel(label).WithIcon(icon).WithColor("gray").AsHeader()
	if bp != nil {
		act.WithSchema(bp)
	}
	return act.WithModal(modal).WithRun(dispatch)
}

func exportColumnsField(cols []wire.SelectOption, helperText string) *schema.Field {
	defaults := make([]string, 0, len(cols))
	for _, c := range cols {
		defaults = append(defaults, c.Value)
	}
	return schema.CheckboxList("columns").
		Label("Columns").
		HelperText(helperText).
		Options(cols...).
		Default(defaults).
		Required()
}

func importFileField() *schema.Field {
	return schema.FileUpload("file").
		Label("CSV File").
		AcceptedFileTypes("text/csv", "application/vnd.ms-excel").
		Required()
}

// ExportAction builds a standard Filament-style Export header Action with modal confirmation.
func ExportAction(name, label string, dispatch func(ec *schema.EvalContext, formData map[string]any) (Outcome, error)) *Action {
	return transferAction(name, label, "heroicon-o-arrow-down-tray", nil, wire.ModalConfig{
		Description: "Export matching records as a CSV file.",
		Width:       "md",
		SubmitLabel: "Start Export",
	}, dispatch)
}

// ExportActionWithColumns builds an Export header Action whose modal presents a
// CheckboxList allowing users to pick which columns to include in the export.
func ExportActionWithColumns(
	name, label string,
	cols []wire.SelectOption,
	dispatch func(ec *schema.EvalContext, formData map[string]any) (Outcome, error),
) *Action {
	bp := schema.NewBlueprint(exportColumnsField(cols, "Choose the columns to include in the exported CSV."))
	return transferAction(name, label, "heroicon-o-arrow-down-tray", bp, wire.ModalConfig{
		Description: "Choose columns and export matching records as a CSV file.",
		Width:       "md",
		SubmitLabel: "Start Export",
	}, dispatch)
}

// ExportActionWithFormat builds an Export header Action letting users choose both
// columns and the output format (CSV or XLSX).
func ExportActionWithFormat(
	name, label string,
	cols []wire.SelectOption,
	dispatch func(ec *schema.EvalContext, formData map[string]any) (Outcome, error),
) *Action {
	bp := schema.NewBlueprint(
		schema.Select("format").
			Label("Format").
			Options(
				wire.SelectOption{Value: ExportFormatCSV, Label: "CSV (.csv)"},
				wire.SelectOption{Value: ExportFormatXLSX, Label: "Excel (.xlsx)"},
			).
			Default(ExportFormatCSV).
			Required(),
		exportColumnsField(cols, "Choose the columns to include in the export."),
	)
	return transferAction(name, label, "heroicon-o-arrow-down-tray", bp, wire.ModalConfig{
		Description: "Choose format and columns to export matching records.",
		Width:       "md",
		SubmitLabel: "Start Export",
	}, dispatch)
}

// Export streams records in either CSV ("csv") or Excel ("xlsx") format into w.
func Export[T any](
	ctx context.Context,
	format string,
	jobID string,
	label string,
	repo data.Repository[T],
	spec data.QuerySpec,
	columns []ExportColumn[T],
	w io.Writer,
	reporter ProgressReporter,
) (wire.JobProgressEvent, error) {
	if strings.EqualFold(strings.TrimSpace(format), ExportFormatXLSX) {
		return ExportXLSX(ctx, jobID, label, repo, spec, columns, w, reporter)
	}
	return ExportCSV(ctx, jobID, label, repo, spec, columns, w, reporter)
}

// ImportAction builds a standard Filament-style Import header Action with a CSV FileUpload field.
func ImportAction(name, label string, dispatch func(ec *schema.EvalContext, formData map[string]any) (Outcome, error)) *Action {
	return transferAction(name, label, "heroicon-o-arrow-up-tray", schema.NewBlueprint(importFileField()), wire.ModalConfig{
		Description: "Upload a CSV file to import records in the background.",
		Width:       "lg",
		SubmitLabel: "Start Import",
	}, dispatch)
}

// ImportActionWithMapping builds an Import header Action presenting a CSV FileUpload field,
// optional sample CSV download link, and optional column-mapping inputs (CSV header -> column key).
func ImportActionWithMapping(
	name, label string,
	cols []ImportColumn,
	sampleURL string,
	dispatch func(ec *schema.EvalContext, formData map[string]any) (Outcome, error),
) *Action {
	var nodes []schema.Node
	if sampleURL != "" {
		nodes = append(nodes,
			schema.Callout("Sample CSV", "Download a sample CSV file with the expected column headers.").
				Icon("heroicon-o-document-arrow-down").
				Prop("url", sampleURL),
		)
	}

	nodes = append(nodes, importFileField())

	targetCols := make([]wire.SelectOption, 0, len(cols))
	for _, c := range cols {
		targetCols = append(targetCols, wire.SelectOption{Value: c.Key, Label: cmp.Or(c.Label, c.Key)})
	}
	mappingField := schema.KeyValue("column_map").
		Label("Column Mapping").
		HelperText("Optionally map custom CSV column headers to import column keys.").
		Prop("key_label", "CSV Header").
		Prop("value_label", "Column Key").
		Prop("target_columns", targetCols)

	nodes = append(nodes,
		schema.Section("Column Mapping", mappingField).
			Description("Leave empty to automatically match CSV headers by column key or label.").
			Collapsible(true),
	)

	act := transferAction(name, label, "heroicon-o-arrow-up-tray", schema.NewBlueprint(nodes...), wire.ModalConfig{
		Description: "Upload a CSV file and optionally map column headers before importing.",
		Width:       "lg",
		SubmitLabel: "Start Import",
	}, dispatch)

	if sampleURL != "" {
		act.WithExtraModalFooterActions(wire.ActionDescriptor{
			Name:  "download_sample_csv",
			Label: "Download Sample CSV",
			Icon:  "heroicon-o-arrow-down-tray",
			Color: "gray",
			URL:   sampleURL,
		})
	}
	return act
}

// ExtractColumnMap converts formData["column_map"] (map[string]string or map[string]any)
// into a clean map[string]string suitable for ImportCSVWithMapping.
func ExtractColumnMap(formData map[string]any) map[string]string {
	switch m := formData["column_map"].(type) {
	case map[string]string:
		if len(m) == 0 {
			return nil
		}
		return maps.Clone(m)
	case map[string]any:
		out := make(map[string]string, len(m))
		for k, v := range m {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				out[k] = strings.TrimSpace(s)
			}
		}
		if len(out) == 0 {
			return nil
		}
		return out
	default:
		return nil
	}
}
