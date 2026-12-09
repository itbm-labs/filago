package action

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/itbm-labs/filago/data"
	"github.com/itbm-labs/filago/wire"
)

const (
	// ExportFormatCSV exports records as RFC 4180 UTF-8 CSV.
	ExportFormatCSV = "csv"
	// ExportFormatXLSX exports records as an OOXML Excel (.xlsx) workbook.
	ExportFormatXLSX = "xlsx"
)

// ExportXLSX streams records matching spec from repo into w as a valid OOXML (.xlsx)
// workbook in bounded page chunks, reporting progress after each chunk and upon completion.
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
		jobID = "exp_" + uuid.NewString()[:8]
	}

	headers := make([]string, len(columns))
	for i, c := range columns {
		if c.Label != "" {
			headers[i] = c.Label
		} else {
			headers[i] = c.Key
		}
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
	trackDB := hasTransferTable(ctx, "filago_exports")

	sheetName := sanitizeWorksheetName(label)
	var rows [][]string

	for {
		pageRes, err := repo.Paginate(ctx, spec, nil)
		if err != nil {
			evt.Status = "failed"
			if trackDB {
				_ = updateExportProgress(ctx, jobID, evt, "")
			}
			if reporter != nil {
				reporter(ctx, evt)
			}
			return evt, fmt.Errorf("filago/action: export xlsx page %d: %w", spec.Page, err)
		}
		evt.TotalRows = pageRes.Total

		for _, rec := range pageRes.Items {
			row := make([]string, len(columns))
			for i, col := range columns {
				if col.Format != nil {
					row[i] = col.Format(rec)
				} else if val, ok := data.ReadPath(rec, col.Key); ok && val != nil {
					row[i] = fmt.Sprint(val)
				}
			}
			rows = append(rows, row)
			evt.ProcessedRows++
			evt.SuccessfulRows++
		}

		if trackDB {
			_ = updateExportProgress(ctx, jobID, evt, "")
		}
		if reporter != nil {
			reporter(ctx, evt)
		}

		if len(pageRes.Items) == 0 || evt.ProcessedRows >= evt.TotalRows {
			break
		}
		spec.Page++
	}

	if err := WriteXLSX(w, sheetName, headers, rows); err != nil {
		evt.Status = "failed"
		if trackDB {
			_ = updateExportProgress(ctx, jobID, evt, "")
		}
		if reporter != nil {
			reporter(ctx, evt)
		}
		return evt, fmt.Errorf("filago/action: write xlsx: %w", err)
	}

	evt.Status = "completed"
	if trackDB {
		_ = updateExportProgress(ctx, jobID, evt, "")
	}
	if reporter != nil {
		reporter(ctx, evt)
	}
	return evt, nil
}

// WriteXLSX writes a standards-compliant OOXML Excel (.xlsx) workbook with a bold header row
// and inline-string data rows to w using only the Go standard library.
func WriteXLSX(w io.Writer, sheetName string, headers []string, rows [][]string) error {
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
			_ = zw.Close()
			return err
		}
		if _, err := io.WriteString(entry, f.content); err != nil {
			_ = zw.Close()
			return err
		}
	}

	sheetEntry, err := zw.Create("xl/worksheets/sheet1.xml")
	if err != nil {
		_ = zw.Close()
		return err
	}
	if err := writeWorksheetXML(sheetEntry, headers, rows); err != nil {
		_ = zw.Close()
		return err
	}
	return zw.Close()
}

func writeWorksheetXML(w io.Writer, headers []string, rows [][]string) error {
	var buf bytes.Buffer
	buf.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	buf.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`)

	rowNum := 1
	if len(headers) > 0 {
		writeXLSXRow(&buf, rowNum, headers, true)
		rowNum++
	}
	for _, r := range rows {
		writeXLSXRow(&buf, rowNum, r, false)
		rowNum++
	}

	buf.WriteString(`</sheetData></worksheet>`)
	_, err := w.Write(buf.Bytes())
	return err
}

func writeXLSXRow(buf *bytes.Buffer, rowNum int, values []string, isHeader bool) {
	buf.WriteString(`<row r="`)
	buf.WriteString(strconv.Itoa(rowNum))
	buf.WriteString(`">`)
	for colIdx, raw := range values {
		ref := xlsxColumnLetters(colIdx+1) + strconv.Itoa(rowNum)
		buf.WriteString(`<c r="`)
		buf.WriteString(ref)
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
		_ = xml.EscapeText(buf, []byte(clean))
		buf.WriteString(`</t></is></c>`)
	}
	buf.WriteString(`</row>`)
}

func xlsxColumnLetters(n int) string {
	var chars []byte
	for n > 0 {
		n--
		chars = append(chars, byte('A'+(n%26)))
		n /= 26
	}
	for i, j := 0, len(chars)-1; i < j; i, j = i+1, j-1 {
		chars[i], chars[j] = chars[j], chars[i]
	}
	return string(chars)
}

func sanitizeWorksheetName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "Export"
	}
	replacer := strings.NewReplacer(":", "_", "\\", "_", "/", "_", "?", "_", "*", "_", "[", "_", "]", "_")
	name = replacer.Replace(name)
	runes := []rune(name)
	if len(runes) > 31 {
		name = string(runes[:31])
	}
	if name == "" {
		return "Export"
	}
	return name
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
