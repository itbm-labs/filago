package action_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"io"
	"net/http"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"go.laravel.com/web"

	"github.com/itbm-labs/filago/action"
	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/wire"
)

type exportNote struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

func noteRepository(texts ...string) *data.MemoryRepository[exportNote] {
	repo := data.NewMemoryRepository[exportNote](data.MemoryConfig[exportNote]{})
	for _, text := range texts {
		_ = repo.Create(context.Background(), &exportNote{Text: text})
	}
	return repo
}

var noteColumns = []action.ExportColumn[exportNote]{{Key: "text", Label: "Text"}}

func TestCSVExportProtectsFormulasAndImportRestoresThem(t *testing.T) {
	t.Parallel()

	values := []string{`=HYPERLINK("https://evil.test")`, "+cmd", "-cmd", "@SUM(A1)", "\tx", "-12.50", "+44", "O'Brien", "plain"}
	want := []string{`'=HYPERLINK("https://evil.test")`, "'+cmd", "'-cmd", "'@SUM(A1)", "'\tx", "-12.50", "+44", "O'Brien", "plain"}

	var buf bytes.Buffer
	if _, err := action.ExportCSV(context.Background(), "", "Notes", noteRepository(values...), data.QuerySpec{}, noteColumns, &buf, nil); err != nil {
		t.Fatalf("ExportCSV: %v", err)
	}
	rows, err := csv.NewReader(bytes.NewReader(buf.Bytes())).ReadAll()
	if err != nil {
		t.Fatalf("read exported CSV: %v", err)
	}
	for i, expected := range want {
		if got := rows[i+1][0]; got != expected {
			t.Errorf("row %d: got %q, want %q", i, got, expected)
		}
	}

	var imported []string
	_, err = action.ImportCSV(context.Background(), "", "Notes", &buf, []action.ImportColumn{{Key: "text"}},
		func(_ context.Context, row map[string]string) error {
			imported = append(imported, row["text"])
			return nil
		}, nil)
	if err != nil {
		t.Fatalf("ImportCSV: %v", err)
	}
	for i, value := range values {
		if imported[i] != value {
			t.Errorf("imported row %d: got %q, want %q", i, imported[i], value)
		}
	}
}

func TestFailedRowsCSVProtectsFormulas(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	err := action.WriteFailedRowsCSV(&buf, []action.ImportRowError{{Row: 1, Message: "bad", Data: map[string]string{"name": "=1+1"}}})
	if err != nil {
		t.Fatalf("WriteFailedRowsCSV: %v", err)
	}
	if got := buf.String(); !strings.Contains(got, "1,bad,'=1+1") {
		t.Fatalf("expected a protected value, got %q", got)
	}
}

// countingRepository generates rows on demand, so that only the exporter can hold them.
type countingRepository struct {
	data.Repository[exportNote]
	total int
	text  string
}

func (r countingRepository) Paginate(_ context.Context, spec data.QuerySpec, _ []data.AggregateRequest) (data.PageResult[exportNote], error) {
	start := (spec.Page - 1) * spec.PerPage
	items := make([]exportNote, max(0, min(spec.PerPage, r.total-start)))
	for i := range items {
		items[i] = exportNote{Text: r.text}
	}
	return data.PageResult[exportNote]{Items: items, Total: int64(r.total)}, nil
}

func TestXLSXExportStreamsRows(t *testing.T) {
	repo := countingRepository{total: 20_000, text: strings.Repeat("abcdefgh", 256)} // 40 MiB of cell text
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)

	peak := uint64(0)
	written := &peakWriter{onWrite: func() {
		runtime.ReadMemStats(&after)
		peak = max(peak, after.HeapInuse)
	}}
	if _, err := action.ExportXLSX(context.Background(), "", "Notes", repo, data.QuerySpec{}, noteColumns, written, nil); err != nil {
		t.Fatalf("ExportXLSX: %v", err)
	}
	if peak > before.HeapInuse+20<<20 {
		t.Fatalf("export held %d MiB in memory", (peak-before.HeapInuse)>>20)
	}

	archive, err := zip.NewReader(bytes.NewReader(written.buf.Bytes()), int64(written.buf.Len()))
	if err != nil {
		t.Fatalf("open workbook: %v", err)
	}
	sheet, err := archive.Open("xl/worksheets/sheet1.xml")
	if err != nil {
		t.Fatalf("open worksheet: %v", err)
	}
	xml, err := io.ReadAll(sheet)
	if err != nil || strings.Count(string(xml), "<row ") != 20_001 || !strings.HasSuffix(string(xml), "</worksheet>") {
		t.Fatalf("unexpected worksheet: %d rows, err=%v", strings.Count(string(xml), "<row "), err)
	}
}

type peakWriter struct {
	buf     bytes.Buffer
	onWrite func()
}

func (w *peakWriter) Write(p []byte) (int, error) {
	w.onWrite()
	return w.buf.Write(p)
}

func TestImportShowsOnlyTheErrorsForTheUser(t *testing.T) {
	csv := "\ufeffSKU,Name\nA1,Bolt\nA2,\nA3,Nut\nA4,Screw\nA5,Pin,extra\n"
	columns := []action.ImportColumn{{Key: "sku", Label: "SKU"}, {Key: "name", Label: "Name", Required: true}}
	result, err := action.ImportCSV(t.Context(), "", "Stock", strings.NewReader(csv), columns, func(_ context.Context, row map[string]string) error {
		switch row["sku"] {
		case "A3":
			return errors.New("dial tcp 10.0.0.5: refused")
		case "A4":
			return web.Errorf(http.StatusUnprocessableEntity, "The SKU is not free.")
		}
		return nil
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := map[int]string{2: "Name: a value is required", 3: "This row could not be saved.", 4: "The SKU is not free."}
	for _, rowError := range result.Errors {
		if text, ok := want[rowError.Row]; ok && rowError.Message != text {
			t.Errorf("row %d: %q, want %q", rowError.Row, rowError.Message, text)
		}
	}
	if len(result.Errors) != 4 || result.Event.SuccessfulRows != 1 || result.Event.FailedRows != 4 || result.Event.ProcessedRows != 5 {
		t.Errorf("result = %+v", result)
	}
}

func TestOperationNamesKeepTheActionStack(t *testing.T) {
	stack := []wire.MountFrame{{Action: "edit", RecordKey: "7"}, {Action: "createOption", ComponentPath: "customer_id", RecordKey: "7"}}
	name := action.OperationName(stack)
	if name != "edit/createOption@customer_id" || !reflect.DeepEqual(action.ParseOperation(name, "7"), stack) {
		t.Errorf("%q gives %+v", name, action.ParseOperation(name, "7"))
	}
}
