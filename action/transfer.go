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
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"go.laravel.com/broadcast"
	"go.laravel.com/web"

	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/internal/convert"
	"github.com/itbm-labs/filago/internal/report"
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
		if err := broadcast.SendNow(ctx, ch, progressEvent, evt); err != nil {
			report.Error(ctx, fmt.Errorf("filago/action: broadcast progress of %s: %w", evt.JobID, err))
		}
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
			row[i] = convert.Display(val)
		}
	}
	return row
}

// spreadsheetSafe returns value in a form that spreadsheet programs show as text. A
// program can run a cell that starts with =, +, -, @, a tab, or a carriage return as a
// formula, so such a value gets a leading apostrophe. Plain numbers do not change.
func spreadsheetSafe(value string) string {
	if !startsLikeFormula(value) {
		return value
	}
	if _, err := strconv.ParseFloat(value, 64); err == nil {
		return value
	}
	return "'" + value
}

// spreadsheetSafeRow applies spreadsheetSafe to each value of row in place.
func spreadsheetSafeRow(row []string) []string {
	for i, value := range row {
		row[i] = spreadsheetSafe(value)
	}
	return row
}

// fromSpreadsheet reverses spreadsheetSafe, so that an exported file can be imported again.
func fromSpreadsheet(value string) string {
	if rest, quoted := strings.CutPrefix(value, "'"); quoted && startsLikeFormula(rest) {
		return rest
	}
	return value
}

func startsLikeFormula(value string) bool {
	return value != "" && strings.ContainsRune("=+-@\t\r", rune(value[0]))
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
		Event:       progressEvent,
		JobID:       jobID,
		Kind:        "export",
		Label:       label,
		Status:      "running",
	}
	publish := func() {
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
// invoking reporter after each chunk and upon completion. A value that a spreadsheet
// program could run as a formula gets a leading apostrophe.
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
	if err := cw.Write(spreadsheetSafeRow(exportHeaders(columns))); err != nil {
		return wire.JobProgressEvent{}, fmt.Errorf("filago/action: write CSV header: %w", err)
	}
	flush := func() error {
		cw.Flush()
		return cw.Error()
	}
	return runExport(ctx, jobID, label, repo, spec, columns, reporter, exportSink{
		writeRow: func(row []string) error { return cw.Write(spreadsheetSafeRow(row)) },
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
	Validate func(val string) error // The user can read the text of the error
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
// and any captured column values sorted deterministically by column key. Values get the
// same formula protection as in ExportCSV.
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
	if err := cw.Write(spreadsheetSafeRow(header)); err != nil {
		return fmt.Errorf("filago/action: write failed rows CSV header: %w", err)
	}

	rowBuf := make([]string, len(header))
	for _, e := range errs {
		rowBuf[0] = strconv.Itoa(e.Row)
		rowBuf[1] = e.Message
		for i, k := range dataKeys {
			rowBuf[2+i] = e.Data[k]
		}
		if err := cw.Write(spreadsheetSafeRow(rowBuf)); err != nil {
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
// CSV header names to ImportColumn keys (falling back to Key/Label matching). A row that is not
// valid, or that handleRow returns an error for, is in the Errors of the result.
//
// The user can read the Errors. The text of a web.Errorf error with a 4xx status goes there.
// Any other error of handleRow goes to the error log, and the user gets a general text.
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
	cr := csv.NewReader(r)
	headers, err := cr.Read()
	if err != nil {
		return ImportResult{}, fmt.Errorf("filago/action: read CSV header: %w", err)
	}
	positions := columnPositions(headers, columns, columnMap)

	result := ImportResult{Event: wire.JobProgressEvent{
		WireVersion: wire.Version,
		Event:       progressEvent,
		JobID:       cmp.Or(jobID, newTransferID("imp")),
		Kind:        "import",
		Label:       label,
		Status:      "running",
	}}
	evt := &result.Event
	publish := func() {
		if reporter != nil {
			reporter(ctx, *evt)
		}
	}
	finish := func(status string, err error) (ImportResult, error) {
		evt.Status = status
		publish()
		return result, err
	}

	for rowNumber := 1; ; rowNumber++ {
		if err := ctx.Err(); err != nil {
			return finish("failed", err)
		}
		record, err := cr.Read()
		if err == io.EOF {
			return finish("completed", nil)
		}

		var row map[string]string
		var problem string
		if _, isParseError := errors.AsType[*csv.ParseError](err); isParseError {
			problem = err.Error()
		} else if err != nil {
			// The source itself failed, so each later read fails in the same way.
			return finish("failed", fmt.Errorf("filago/action: read CSV row %d: %w", rowNumber, err))
		} else {
			row, problem = importRow(record, columns, positions)
		}
		if problem == "" {
			if err := handleRow(ctx, row); err != nil {
				problem = rowErrorText(ctx, rowNumber, err)
			}
		}

		if problem == "" {
			evt.SuccessfulRows++
		} else {
			evt.FailedRows++
			result.Errors = append(result.Errors, ImportRowError{Row: rowNumber, Data: row, Message: problem})
		}
		evt.ProcessedRows++
		evt.TotalRows++
		if evt.TotalRows%importProgressRows == 0 {
			publish()
		}
	}
}

// importProgressRows is the number of rows between two progress events of an import.
const importProgressRows = 50

// columnPositions returns the position in headers of each column, by column key. The mapping of
// the user has precedence over a header that equals the key or the label.
func columnPositions(headers []string, columns []ImportColumn, columnMap map[string]string) map[string]int {
	normalize := func(header string) string { return strings.ToLower(strings.TrimSpace(header)) }
	byHeader := make(map[string]int, len(headers))
	for i, header := range headers {
		if i == 0 {
			// Excel saves UTF-8 CSV files with a byte order mark before the first header.
			header = strings.TrimPrefix(header, "\ufeff")
		}
		byHeader[normalize(header)] = i
	}

	positions := make(map[string]int, len(columns))
	for header, key := range columnMap {
		if i, ok := byHeader[normalize(header)]; ok {
			positions[strings.TrimSpace(key)] = i
		}
	}
	for _, column := range columns {
		for _, header := range []string{column.Key, column.Label} {
			_, found := positions[column.Key]
			if i, ok := byHeader[normalize(header)]; ok && !found && header != "" {
				positions[column.Key] = i
			}
		}
	}
	return positions
}

// importRow returns the values of a CSV record by column key, and the first problem in them.
func importRow(record []string, columns []ImportColumn, positions map[string]int) (row map[string]string, problem string) {
	row = make(map[string]string, len(columns))
	for _, column := range columns {
		value := ""
		if i, ok := positions[column.Key]; ok && i < len(record) {
			value = fromSpreadsheet(strings.TrimSpace(record[i]))
		}
		row[column.Key] = value

		switch {
		case problem != "":
		case value == "" && column.Required:
			problem = fmt.Sprintf("%s: a value is required", cmp.Or(column.Label, column.Key))
		case value != "" && column.Validate != nil:
			if err := column.Validate(value); err != nil {
				problem = fmt.Sprintf("%s: %v", cmp.Or(column.Label, column.Key), err)
			}
		}
	}
	return row, problem
}

// rowErrorText returns the text about a row that handleRow could not save.
func rowErrorText(ctx context.Context, rowNumber int, err error) string {
	if web.StatusOf(err) < http.StatusInternalServerError {
		return err.Error()
	}
	report.Error(ctx, fmt.Errorf("filago/action: import row %d: %w", rowNumber, err))
	return "This row could not be saved."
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
	out := make(map[string]string)
	switch m := formData["column_map"].(type) {
	case map[string]string:
		maps.Copy(out, m)
	case map[string]any:
		for header, value := range m {
			out[header], _ = value.(string)
		}
	}
	maps.DeleteFunc(out, func(_, key string) bool { return strings.TrimSpace(key) == "" })
	return out
}
