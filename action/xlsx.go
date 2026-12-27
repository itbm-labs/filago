package action

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/wire"
)

const (
	// ExportFormatCSV exports records as RFC 4180 UTF-8 CSV.
	ExportFormatCSV = "csv"
	// ExportFormatXLSX exports records as an OOXML Excel (.xlsx) workbook.
	ExportFormatXLSX = "xlsx"
)

// xlsxMaxRows is the largest number of rows that an Excel worksheet can hold.
const xlsxMaxRows = 1_048_576

// ErrXLSXRowLimit reports that a worksheet cannot hold all of the rows.
var ErrXLSXRowLimit = fmt.Errorf("filago/action: an XLSX worksheet holds at most %d rows", xlsxMaxRows)

// ExportXLSX streams records matching spec from repo into w as a valid OOXML (.xlsx)
// workbook in bounded page chunks and reports progress after each chunk. It returns
// ErrXLSXRowLimit when the records do not fit in one worksheet.
func ExportXLSX[T any](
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
	xw, err := newXLSXWriter(w, label, exportHeaders(columns))
	if err != nil {
		return wire.JobProgressEvent{}, fmt.Errorf("filago/action: write XLSX header: %w", err)
	}
	return runExport(ctx, jobID, label, repo, spec, columns, reporter, exportSink{
		writeRow: func(row []string) error { return xw.writeRow(row, false) },
		endPage:  xw.sheet.Flush,
		close:    xw.close,
	})
}

// WriteXLSX writes a standards-compliant OOXML Excel (.xlsx) workbook with a bold header row
// and inline-string data rows to w using only the Go standard library.
func WriteXLSX(w io.Writer, sheetName string, headers []string, rows [][]string) error {
	xw, err := newXLSXWriter(w, sheetName, headers)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if err := xw.writeRow(row, false); err != nil {
			return err
		}
	}
	return xw.close()
}

// xlsxWriter writes the rows of a workbook with one worksheet directly to its output.
type xlsxWriter struct {
	zip   *zip.Writer
	sheet *bufio.Writer
	rows  int
}

// newXLSXWriter writes the fixed parts of the workbook, opens the worksheet, and writes
// the header row. The worksheet is the last part, so its rows can follow one by one.
func newXLSXWriter(w io.Writer, sheetName string, headers []string) (*xlsxWriter, error) {
	sheetName = sanitizeWorksheetName(sheetName)
	zw := zip.NewWriter(w)

	files := []struct {
		name    string
		content string
	}{
		{
			name: "[Content_Types].xml",
			content: `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
				`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
				`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
				`<Default Extension="xml" ContentType="application/xml"/>` +
				`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>` +
				`<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>` +
				`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>` +
				`</Types>`,
		},
		{
			name: "_rels/.rels",
			content: `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
				`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
				`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>` +
				`</Relationships>`,
		},
		{
			name: "xl/workbook.xml",
			content: `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
				`<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">` +
				`<sheets><sheet name="` + escapeXMLAttr(sheetName) + `" sheetId="1" r:id="rId1"/></sheets>` +
				`</workbook>`,
		},
		{
			name: "xl/_rels/workbook.xml.rels",
			content: `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
				`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
				`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>` +
				`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>` +
				`</Relationships>`,
		},
		{
			name: "xl/styles.xml",
			content: `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
				`<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` +
				`<fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="11"/><name val="Calibri"/></font></fonts>` +
				`<fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills>` +
				`<borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders>` +
				`<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>` +
				`<cellXfs count="2"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/><xf numFmtId="0" fontId="1" fillId="0" borderId="0" xfId="0" applyFont="1"/></cellXfs>` +
				`</styleSheet>`,
		},
	}

	for _, f := range files {
		entry, err := zw.Create(f.name)
		if err != nil {
			return nil, err
		}
		if _, err := io.WriteString(entry, f.content); err != nil {
			return nil, err
		}
	}

	entry, err := zw.Create("xl/worksheets/sheet1.xml")
	if err != nil {
		return nil, err
	}
	xw := &xlsxWriter{zip: zw, sheet: bufio.NewWriter(entry)}
	if _, err := xw.sheet.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`); err != nil {
		return nil, err
	}
	if len(headers) > 0 {
		if err := xw.writeRow(headers, true); err != nil {
			return nil, err
		}
	}
	return xw, nil
}

// close ends the worksheet and the workbook. It does not close the output.
func (xw *xlsxWriter) close() error {
	// A bufio.Writer keeps its first error, and Flush returns it.
	_, _ = xw.sheet.WriteString(`</sheetData></worksheet>`)
	if err := xw.sheet.Flush(); err != nil {
		return err
	}
	return xw.zip.Close()
}

func (xw *xlsxWriter) writeRow(values []string, isHeader bool) error {
	if xw.rows >= xlsxMaxRows {
		return ErrXLSXRowLimit
	}
	xw.rows++
	var buf bytes.Buffer
	rowNum := strconv.Itoa(xw.rows)
	buf.WriteString(`<row r="`)
	buf.WriteString(rowNum)
	buf.WriteString(`">`)
	for colIdx, raw := range values {
		buf.WriteString(`<c r="`)
		buf.WriteString(xlsxColumnLetters(colIdx + 1))
		buf.WriteString(rowNum)
		buf.WriteString(`" t="inlineStr"`)
		if isHeader {
			buf.WriteString(` s="1"`)
		}
		buf.WriteString(`><is><t`)
		clean := stripInvalidXMLChars(raw)
		if strings.HasPrefix(clean, " ") || strings.HasSuffix(clean, " ") || strings.ContainsAny(clean, "\t\n\r") {
			buf.WriteString(` xml:space="preserve"`)
		}
		buf.WriteByte('>')
		_ = xml.EscapeText(&buf, []byte(clean))
		buf.WriteString(`</t></is></c>`)
	}
	buf.WriteString(`</row>`)
	_, err := xw.sheet.Write(buf.Bytes())
	return err
}

func xlsxColumnLetters(n int) string {
	var chars []byte
	for n > 0 {
		n--
		chars = append(chars, byte('A'+(n%26)))
		n /= 26
	}
	slices.Reverse(chars)
	return string(chars)
}

func sanitizeWorksheetName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "Export"
	}
	replacer := strings.NewReplacer(":", "_", "\\", "_", "/", "_", "?", "_", "*", "_", "[", "_", "]", "_")
	runes := []rune(replacer.Replace(name))
	return string(runes[:min(len(runes), 31)])
}

func stripInvalidXMLChars(s string) string {
	return strings.Map(func(r rune) rune {
		if r == 0x09 || r == 0x0A || r == 0x0D || (r >= 0x20 && r <= 0xD7FF) || (r >= 0xE000 && r <= 0xFFFD) || (r >= 0x10000 && r <= 0x10FFFF) {
			return r
		}
		return -1
	}, s)
}

func escapeXMLAttr(s string) string {
	var buf bytes.Buffer
	_ = xml.EscapeText(&buf, []byte(stripInvalidXMLChars(s)))
	return buf.String()
}
