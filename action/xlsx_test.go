package action_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/itbm-labs/filago/action"
	"github.com/itbm-labs/filago/data"
)

type xlsxRow struct {
	ID    string
	Name  string
	Notes string
}

func TestExportXLSXAndWriteXLSX(t *testing.T) {
	repo := data.NewMemoryRepository(data.MemoryConfig[xlsxRow]{
		KeyOf: func(r xlsxRow) string { return r.ID },
	},
		xlsxRow{ID: "1", Name: "Alpha & Beta", Notes: "Line <1> \"quoted\""},
		xlsxRow{ID: "2", Name: "Gamma", Notes: "  padded  "},
	)

	var buf bytes.Buffer
	cols := []action.ExportColumn[xlsxRow]{
		{Key: "id", Label: "ID"},
		{Key: "name", Label: "Name"},
		{Key: "notes", Label: "Notes"},
	}

	evt, err := action.Export(context.Background(), action.ExportFormatXLSX, "exp_1", "Orders / Q1:2026", repo, data.QuerySpec{PerPage: 1}, cols, &buf, nil)
	if err != nil {
		t.Fatalf("Export xlsx: %v", err)
	}
	if evt.Status != "completed" || evt.ProcessedRows != 2 || evt.SuccessfulRows != 2 {
		t.Fatalf("unexpected progress event: %+v", evt)
	}

	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatalf("invalid xlsx zip archive: %v", err)
	}

	files := make(map[string]string, len(zr.File))
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open %s: %v", f.Name, err)
		}
		raw, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatalf("read %s: %v", f.Name, err)
		}
		// Verify every XML file inside the workbook parses cleanly.
		var doc any
		if err := xml.Unmarshal(raw, &doc); err != nil {
			t.Fatalf("invalid XML in %s: %v\n%s", f.Name, err, string(raw))
		}
		files[f.Name] = string(raw)
	}

	for _, required := range []string{
		"[Content_Types].xml",
		"_rels/.rels",
		"xl/workbook.xml",
		"xl/_rels/workbook.xml.rels",
		"xl/styles.xml",
		"xl/worksheets/sheet1.xml",
	} {
		if _, ok := files[required]; !ok {
			t.Fatalf("missing required OOXML entry %s", required)
		}
	}

	sheet := files["xl/worksheets/sheet1.xml"]
	if !strings.Contains(sheet, "Alpha &amp; Beta") {
		t.Fatalf("expected XML-escaped content in worksheet, got %s", sheet)
	}
	if !strings.Contains(sheet, `xml:space="preserve"`) {
		t.Fatalf("expected xml:space preserve for padded cell, got %s", sheet)
	}

	// Also verify wide tables (>26 columns) produce AA, AB refs properly.
	wideHeaders := make([]string, 28)
	wideRow := make([]string, 28)
	for i := 0; i < 28; i++ {
		wideHeaders[i] = fmt.Sprintf("H%d", i+1)
		wideRow[i] = fmt.Sprintf("V%d", i+1)
	}
	var wideBuf bytes.Buffer
	if err := action.WriteXLSX(&wideBuf, "Wide", wideHeaders, [][]string{wideRow}); err != nil {
		t.Fatalf("WriteXLSX wide: %v", err)
	}
	wzr, err := zip.NewReader(bytes.NewReader(wideBuf.Bytes()), int64(wideBuf.Len()))
	if err != nil {
		t.Fatalf("wide zip: %v", err)
	}
	foundAB := false
	for _, f := range wzr.File {
		if f.Name == "xl/worksheets/sheet1.xml" {
			rc, _ := f.Open()
			b, _ := io.ReadAll(rc)
			_ = rc.Close()
			if strings.Contains(string(b), `r="AB2"`) {
				foundAB = true
			}
		}
	}
	if !foundAB {
		t.Fatalf("expected cell reference AB2 for 28th column")
	}
}
