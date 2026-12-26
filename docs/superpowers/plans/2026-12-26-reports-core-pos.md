# Core POS Reports, Excel Export, and Loose-Coupled Printing Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Deliver Wave 1 of Open POS reporting: four Core POS business reports under `/manage/reports*`, formatted multi-sheet Excel (`.xlsx`) export via a zero-dependency pure-Go OOXML writer, and a loose-coupled `PrintDocument`/`PrintTransport` printing architecture with A4 business report and 80mm/A4 shift handover slip support.

**Architecture:** A new read-only vertical slice `apps/server/internal/reports` executes set-based SQL queries (`sql/queries/reports.sql`) inside `REPEATABLE READ` transactions via `internal/platform/command` with no cross-slice Go imports. Multi-sheet `.xlsx` files are built in `apps/server/internal/platform/xlsx` using Go stdlib (`archive/zip` + `encoding/xml`). The frontend separates printing into pure `PrintDocument` AST builders and a swappable `PrintTransport` interface (`BrowserPrintTransport` in Wave 1; TCP/IP and Bluetooth adapters later).

**Tech Stack:** Go 1.27, Echo v4, pgx/v5, sqlc, swaggo/swag, PostgreSQL 18, React 19, TanStack Router, TanStack Query, Orval, Tailwind CSS v4, Bun test.

**Spec:** `docs/superpowers/specs/2026-12-26-reports-core-pos-design.md`

## Global Constraints

- Money is whole VND stored as `BIGINT` (`int64`). Percentages are `*float64` rounded to 1 decimal place (`null` when denominator is `0`).
- Zero new Go dependencies in `apps/server/go.mod` and zero new charting/Excel npm dependencies in `apps/web/package.json` (preserve ADR-076's `< 30 MB` RSS budget).
- Vertical slice isolation: `internal/reports` must NEVER import `internal/sales`, `internal/shift`, `internal/preparation`, or `internal/inventory`.
- Accounting invariant: `net_revenue_vnd = gross_sales_vnd - comp_vnd` (never subtract `refunded_vnd` from `net_revenue_vnd` because refunds allocate against cancellation/comp/withdrawal adjustments); `net_collected_vnd = valid_payments - completed_refunds`.
- Every read runs inside `command.ExecuteRead` (`REPEATABLE READ`, read-only) reloading authority inside the transaction (ADR-048) and auditing security denials as `reports.authorization_denied`.
- All UI labels, empty states, Excel sheet titles, and printed documents are in natural Vietnamese matching the rest of `apps/web`.
- Run `task server:check`, `task server:test-integration`, `task web:lint`, and `task web:test` cleanly before claiming completion.

---

## File Structure

### Backend (`apps/server/`)
- **Create:** `internal/platform/xlsx/{workbook.go,xml.go,sanitize.go,workbook_test.go}` — Reusable pure-Go OOXML `.xlsx` writer (shared with Wave 2 Inventory Reports).
- **Create:** `internal/platform/database/migrations/000030_add_reports_indexes.sql` — 9 timestamp indexes for report range queries.
- **Create:** `sql/queries/reports.sql` — Set-based sqlc queries for overview, products, shifts, shift handover, and operations.
- **Create:** `internal/reports/{executor.go,period.go,period_test.go,dto.go,overview.go,overview_test.go,products.go,products_test.go,shifts.go,shifts_test.go,operations.go,operations_test.go,export.go,export_test.go,http.go,slices.go,reports_integration_test.go}` — Read-only reports vertical slice.
- **Modify:** `internal/auth/domain.go`, `internal/auth/domain_test.go` — Grant `reports.view` to `MANAGER`.
- **Modify:** `internal/audit/areas.go`, `internal/audit/areas_test.go` — Map `reports.authorization_denied` to `AreaStaff`.
- **Modify:** `cmd/api/main.go` — Wire `reportsSlices`.

### Frontend (`apps/web/`)
- **Create:** `src/lib/printing/{types.ts,service.ts,print.css,builders/shift-handover.ts,builders/business-report.ts,transports/browser-print.ts,printing.test.ts}` — Loose-coupled 3-layer printing system.
- **Create:** `src/features/reports/lib/{period.ts,period.test.ts,format.ts}` — Period presets, URL search codec, formatting helpers.
- **Create:** `src/features/reports/api/use-reports.ts` — TanStack Query hooks + `.xlsx` blob download helper.
- **Create:** `src/features/reports/components/{reports-toolbar.tsx,bar-chart.tsx,overview-view.tsx,products-view.tsx,shifts-view.tsx,shift-detail-drawer.tsx,operations-view.tsx,print-handover-button.tsx,reports-views.test.tsx}` — 4 report views, reusable accessible bar chart, shift drawer, handover print control.
- **Create:** `src/routes/_app/manage/reports.tsx`, `src/routes/_app/manage/reports/{index.tsx,products.tsx,shifts.tsx,operations.tsx}` — TanStack Router routes guarded by `reports.view`.
- **Modify:** `src/features/manage/lib/tabs.ts`, `src/features/manage/lib/tabs.test.ts` — Add `"Báo cáo"` sidebar group and exact-match priority in `activeTabLabel`.
- **Modify:** `src/features/shift/components/{closing-reconciliation-view.tsx,shift-view.tsx}` — Add `PrintHandoverButton` (`80mm / A4`) for Cashiers and Managers.
- **Modify:** `src/features/history/lib/{audit-event-types.json,audit-labels.ts}` — Sync `reports.authorization_denied`.
- **Modify:** `src/index.css` — Import `./lib/printing/print.css`.

### Docs
- **Modify:** `spec/decisions.md` — Append ADRs for `internal/reports`, `internal/platform/xlsx`, and loose-coupled printing.
- **Modify:** `ROADMAP.md` — Record Wave 1 Reports delivered and Wave 2 Inventory Reports queued.

---

### Task 1: Pure-Go OOXML Excel Workbook Package (`internal/platform/xlsx`)

**Files:**
- Create: `apps/server/internal/platform/xlsx/sanitize.go`
- Create: `apps/server/internal/platform/xlsx/workbook.go`
- Create: `apps/server/internal/platform/xlsx/xml.go`
- Test: `apps/server/internal/platform/xlsx/workbook_test.go`

**Interfaces:**
- Consumes: Go stdlib only (`archive/zip`, `bytes`, `encoding/xml`, `fmt`, `io`, `math`, `strconv`, `strings`, `unicode/utf8`).
- Produces:
  - `type StyleID int` with constants `StyleText`, `StyleTitle`, `StyleMeta`, `StyleHeaderLeft`, `StyleHeaderRight`, `StyleVND`, `StylePct`, `StyleTotalText`, `StyleTotalVND`, `StyleTotalPct`.
  - `type Workbook struct`; `func NewWorkbook() *Workbook`
  - `func (w *Workbook) AddSheet(name string) *Sheet`
  - `func (s *Sheet) SetFreezeRow(row int)`
  - `func (s *Sheet) AddRow(cells ...Cell)`
  - `func TextCell(v string, style StyleID) Cell`
  - `func IntCell(v int64, style StyleID) Cell`
  - `func FloatCell(v float64, style StyleID) Cell`
  - `func PctCell(pct *float64, style StyleID) Cell` (stores `pct/100` for Excel `0.0%` format, or `"-"` when `nil`)
  - `func (w *Workbook) WriteTo(out io.Writer) error`

- [ ] **Step 1: Write failing unit tests for `internal/platform/xlsx`**

Create `apps/server/internal/platform/xlsx/workbook_test.go`:

```go
package xlsx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWorkbookWritesValidMultiSheetXLSX(t *testing.T) {
	wb := NewWorkbook()
	s1 := wb.AddSheet("Tong quan")
	s1.SetFreezeRow(3)
	s1.AddRow(TextCell("The MAY Coffee — Báo cáo kinh doanh", StyleTitle))
	s1.AddRow(TextCell("Kỳ: 01/12/2026 - 26/12/2026", StyleMeta))
	s1.AddRow(TextCell("Chỉ tiêu", StyleHeaderLeft), TextCell("Giá trị (VND)", StyleHeaderRight), TextCell("Tỷ trọng", StyleHeaderRight))
	pct := 62.5
	s1.AddRow(TextCell("Doanh thu thuần", StyleText), IntCell(1250000, StyleVND), PctCell(&pct, StylePct))
	s1.AddRow(TextCell("Tổng", StyleTotalText), IntCell(1250000, StyleTotalVND), PctCell(nil, StyleTotalPct))

	s2 := wb.AddSheet("Theo ngay")
	s2.AddRow(TextCell("Ngày", StyleHeaderLeft), TextCell("Doanh thu", StyleHeaderRight))
	s2.AddRow(TextCell("2026-12-26", StyleText), IntCell(500000, StyleVND))

	var buf bytes.Buffer
	require.NoError(t, wb.WriteTo(&buf))

	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	require.NoError(t, err)

	files := map[string]string{}
	for _, f := range zr.File {
		rc, openErr := f.Open()
		require.NoError(t, openErr)
		raw, readErr := io.ReadAll(rc)
		require.NoError(t, rc.Close())
		require.NoError(t, readErr)
		// Every archive entry must be well-formed XML.
		var sink any
		require.NoError(t, xml.Unmarshal(raw, &sink), "invalid XML in %s", f.Name)
		files[f.Name] = string(raw)
	}

	assert.Contains(t, files, "[Content_Types].xml")
	assert.Contains(t, files, "_rels/.rels")
	assert.Contains(t, files, "xl/workbook.xml")
	assert.Contains(t, files, "xl/_rels/workbook.xml.rels")
	assert.Contains(t, files, "xl/styles.xml")
	assert.Contains(t, files, "xl/worksheets/sheet1.xml")
	assert.Contains(t, files, "xl/worksheets/sheet2.xml")

	sheet1 := files["xl/worksheets/sheet1.xml"]
	assert.Contains(t, sheet1, "Báo cáo kinh doanh")
	assert.Contains(t, sheet1, `ySplit="3"`)
	assert.Contains(t, sheet1, "<v>1250000</v>")
	assert.Contains(t, sheet1, "<v>0.625</v>")
	assert.Contains(t, files["xl/styles.xml"], `formatCode="#,##0"`)
	assert.Contains(t, files["xl/styles.xml"], `formatCode="0.0%"`)
}

func TestSanitizeNeutralizesFormulaInjectionAndInvalidSheetNames(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"=SUM(A1:A5)", "'=SUM(A1:A5)"},
		{"+1+2", "'+1+2"},
		{"-100", "'-100"},
		{"@cmd", "'@cmd"},
		{"\t=1", "'\t=1"},
		{"Cà phê sữa đá & kem <ngon>", "Cà phê sữa đá & kem <ngon>"},
		{"", ""},
	}
	for _, tc := range cases {
		assert.Equal(t, tc.want, sanitizeFormula(tc.in))
	}

	// Sheet name strips forbidden Excel characters and caps at 31 runes.
	got := sanitizeSheetName("Món: bán/chạy*?[2026] rất dài vượt quá 31 ký tự")
	assert.LessOrEqual(t, len([]rune(got)), 31)
	for _, bad := range []string{":", "/", "\\", "?", "*", "[", "]"} {
		assert.False(t, strings.Contains(got, bad))
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/platform/xlsx/...` (from `apps/server`)
Expected: FAIL — package / symbols not defined.

- [ ] **Step 3: Implement `sanitize.go`, `workbook.go`, and `xml.go`**

Create `apps/server/internal/platform/xlsx/sanitize.go`:

```go
package xlsx

import (
	"strings"
	"unicode/utf8"
)

// sanitizeFormula neutralizes Excel formula injection on untrusted text cells
// (menu item names, notes, reasons) by prefixing a leading single quote.
func sanitizeFormula(s string) string {
	if s == "" {
		return s
	}
	switch s[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + s
	}
	return s
}

// sanitizeSheetName strips characters disallowed by OOXML sheet names and
// truncates to Excel's 31-character limit.
func sanitizeSheetName(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch r {
		case '\\', '/', '?', '*', '[', ']', ':':
			b.WriteRune(' ')
		default:
			b.WriteRune(r)
		}
	}
	cleaned := strings.TrimSpace(b.String())
	if cleaned == "" {
		return "Sheet"
	}
	if utf8.RuneCountInString(cleaned) > 31 {
		runes := []rune(cleaned)
		cleaned = strings.TrimSpace(string(runes[:31]))
	}
	return cleaned
}

// columnLetters converts a 1-based column index to Excel letters (1->A, 27->AA).
func columnLetters(col int) string {
	var buf [8]byte
	i := len(buf)
	for col > 0 {
		col--
		i--
		buf[i] = byte('A' + col%26)
		col /= 26
	}
	return string(buf[i:])
}
```

Create `apps/server/internal/platform/xlsx/workbook.go`:

```go
package xlsx

import (
	"fmt"
	"math"
	"unicode/utf8"
)

// StyleID selects one predefined cell style from xl/styles.xml.
type StyleID int

const (
	StyleText StyleID = iota
	StyleTitle
	StyleMeta
	StyleHeaderLeft
	StyleHeaderRight
	StyleVND
	StylePct
	StyleTotalText
	StyleTotalVND
	StyleTotalPct
)

type cellKind uint8

const (
	cellKindString cellKind = iota
	cellKindNumber
)

// Cell is one typed, styled spreadsheet cell.
type Cell struct {
	kind   cellKind
	strVal string
	numVal float64
	style  StyleID
}

// TextCell constructs an inline-string cell sanitized against formula injection.
func TextCell(v string, style StyleID) Cell {
	return Cell{kind: cellKindString, strVal: sanitizeFormula(v), style: style}
}

// IntCell constructs a whole-number cell (used for VND and counts).
func IntCell(v int64, style StyleID) Cell {
	return Cell{kind: cellKindNumber, numVal: float64(v), style: style}
}

// FloatCell constructs a numeric cell.
func FloatCell(v float64, style StyleID) Cell {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return TextCell("—", StyleText)
	}
	return Cell{kind: cellKindNumber, numVal: v, style: style}
}

// PctCell stores a percentage (e.g. 62.5 -> 0.625) formatted as 0.0%, or "—" when nil.
func PctCell(pct *float64, style StyleID) Cell {
	if pct == nil || math.IsNaN(*pct) || math.IsInf(*pct, 0) {
		return TextCell("—", style)
	}
	return Cell{kind: cellKindNumber, numVal: *pct / 100.0, style: style}
}

// Sheet holds rows for one worksheet.
type Sheet struct {
	Name      string
	freezeRow int
	rows      [][]Cell
	colWidths []int
}

// SetFreezeRow freezes rows 1..row so table headers stay visible while scrolling.
func (s *Sheet) SetFreezeRow(row int) {
	if row > 0 {
		s.freezeRow = row
	}
}

// AddRow appends one row and updates automatic column widths.
func (s *Sheet) AddRow(cells ...Cell) {
	row := make([]Cell, len(cells))
	copy(row, cells)
	s.rows = append(s.rows, row)
	for i, c := range row {
		if i >= len(s.colWidths) {
			s.colWidths = append(s.colWidths, 10)
		}
		// Skip title/meta banner rows so col A does not stretch across the page.
		if c.style == StyleTitle || c.style == StyleMeta {
			continue
		}
		w := cellDisplayWidth(c)
		if w > s.colWidths[i] {
			s.colWidths[i] = w
		}
	}
}

func cellDisplayWidth(c Cell) int {
	var runes int
	if c.kind == cellKindString {
		runes = utf8.RuneCountInString(c.strVal)
	} else {
		runes = len(fmt.Sprintf("%.0f", math.Abs(c.numVal))) + 4
	}
	w := runes + 4
	if w < 10 {
		w = 10
	}
	if w > 48 {
		w = 48
	}
	return w
}

// Workbook holds an ordered list of worksheets.
type Workbook struct {
	sheets []*Sheet
	used   map[string]int
}

// NewWorkbook creates an empty Excel workbook.
func NewWorkbook() *Workbook {
	return &Workbook{used: make(map[string]int)}
}

// AddSheet registers a new worksheet with a unique sanitized name.
func (w *Workbook) AddSheet(name string) *Sheet {
	base := sanitizeSheetName(name)
	finalName := base
	if count := w.used[base]; count > 0 {
		suffix := fmt.Sprintf(" (%d)", count+1)
		runes := []rune(base)
		if len(runes)+len(suffix) > 31 {
			runes = runes[:31-len(suffix)]
		}
		finalName = string(runes) + suffix
	}
	w.used[base]++
	s := &Sheet{Name: finalName}
	w.sheets = append(w.sheets, s)
	return s
}
```

Create `apps/server/internal/platform/xlsx/xml.go`:

```go
package xlsx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"strconv"
	"strings"
)

const (
	xmlHeader = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"
)

// WriteTo serializes the workbook as an OOXML .xlsx archive to out.
func (w *Workbook) WriteTo(out io.Writer) error {
	zw := zip.NewWriter(out)

	if err := writeEntry(zw, "[Content_Types].xml", w.contentTypesXML()); err != nil {
		return err
	}
	if err := writeEntry(zw, "_rels/.rels", rootRelsXML); err != nil {
		return err
	}
	if err := writeEntry(zw, "xl/workbook.xml", w.workbookXML()); err != nil {
		return err
	}
	if err := writeEntry(zw, "xl/_rels/workbook.xml.rels", w.workbookRelsXML()); err != nil {
		return err
	}
	if err := writeEntry(zw, "xl/styles.xml", stylesXML); err != nil {
		return err
	}
	for i, sheet := range w.sheets {
		path := fmt.Sprintf("xl/worksheets/sheet%d.xml", i+1)
		if err := writeSheetEntry(zw, path, sheet); err != nil {
			return err
		}
	}
	return zw.Close()
}

func writeEntry(zw *zip.Writer, name, content string) error {
	fw, err := zw.Create(name)
	if err != nil {
		return fmt.Errorf("create zip entry %s: %w", name, err)
	}
	if _, err := io.WriteString(fw, content); err != nil {
		return fmt.Errorf("write zip entry %s: %w", name, err)
	}
	return nil
}

func writeSheetEntry(zw *zip.Writer, path string, s *Sheet) error {
	fw, err := zw.Create(path)
	if err != nil {
		return fmt.Errorf("create sheet %s: %w", path, err)
	}
	var b strings.Builder
	b.Grow(4096)
	b.WriteString(xmlHeader)
	b.WriteString(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`)
	if s.freezeRow > 0 {
		fmt.Fprintf(&b, `<sheetViews><sheetView workbookViewId="0"><pane ySplit="%d" topLeftCell="A%d" activePane="bottomLeft" state="frozen"/></sheetView></sheetViews>`,
			s.freezeRow, s.freezeRow+1)
	}
	if len(s.colWidths) > 0 {
		b.WriteString(`<cols>`)
		for i, w := range s.colWidths {
			fmt.Fprintf(&b, `<col min="%d" max="%d" width="%d" customWidth="1"/>`, i+1, i+1, w)
		}
		b.WriteString(`</cols>`)
	}
	b.WriteString(`<sheetData>`)
	for rIdx, row := range s.rows {
		rowNum := rIdx + 1
		fmt.Fprintf(&b, `<row r="%d">`, rowNum)
		for cIdx, c := range row {
			ref := columnLetters(cIdx+1) + strconv.Itoa(rowNum)
			if c.kind == cellKindNumber {
				fmt.Fprintf(&b, `<c r="%s" s="%d"><v>%s</v></c>`,
					ref, c.style, strconv.FormatFloat(c.numVal, 'f', -1, 64))
			} else {
				fmt.Fprintf(&b, `<c r="%s" s="%d" t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`,
					ref, c.style, escapeXMLText(c.strVal))
			}
		}
		b.WriteString(`</row>`)
	}
	b.WriteString(`</sheetData></worksheet>`)
	if _, err := io.WriteString(fw, b.String()); err != nil {
		return fmt.Errorf("write sheet %s: %w", path, err)
	}
	return nil
}

func escapeXMLText(s string) string {
	var buf bytes.Buffer
	_ = xml.EscapeText(&buf, []byte(s))
	return buf.String()
}

func (w *Workbook) contentTypesXML() string {
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">`)
	b.WriteString(`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>`)
	b.WriteString(`<Default Extension="xml" ContentType="application/xml"/>`)
	b.WriteString(`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>`)
	b.WriteString(`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>`)
	for i := range w.sheets {
		fmt.Fprintf(&b, `<Override PartName="/xl/worksheets/sheet%d.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`, i+1)
	}
	b.WriteString(`</Types>`)
	return b.String()
}

func (w *Workbook) workbookXML() string {
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets>`)
	for i, s := range w.sheets {
		fmt.Fprintf(&b, `<sheet name="%s" sheetId="%d" r:id="rId%d"/>`, escapeXMLText(s.Name), i+1, i+1)
	}
	b.WriteString(`</sheets></workbook>`)
	return b.String()
}

func (w *Workbook) workbookRelsXML() string {
	var b strings.Builder
	b.WriteString(xmlHeader)
	b.WriteString(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	for i := range w.sheets {
		fmt.Fprintf(&b, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet%d.xml"/>`, i+1, i+1)
	}
	fmt.Fprintf(&b, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>`, len(w.sheets)+1)
	b.WriteString(`</Relationships>`)
	return b.String()
}

const rootRelsXML = xmlHeader + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
	`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>` +
	`</Relationships>`

// stylesXML defines StyleID 0..9 in exact enum order.
const stylesXML = xmlHeader + `<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` +
	`<numFmts count="2">` +
	`<numFmt numFmtId="164" formatCode="#,##0"/>` +
	`<numFmt numFmtId="165" formatCode="0.0%"/>` +
	`</numFmts>` +
	`<fonts count="4">` +
	`<font><sz val="10"/><name val="Calibri"/></font>` +
	`<font><b/><sz val="14"/><name val="Calibri"/></font>` +
	`<font><sz val="10"/><color rgb="FF555555"/><name val="Calibri"/></font>` +
	`<font><b/><sz val="10"/><name val="Calibri"/></font>` +
	`</fonts>` +
	`<fills count="3">` +
	`<fill><patternFill patternType="none"/></fill>` +
	`<fill><patternFill patternType="gray125"/></fill>` +
	`<fill><patternFill patternType="solid"><fgColor rgb="FFF3F4F6"/><bgColor indexed="64"/></patternFill></fill>` +
	`</fills>` +
	`<borders count="3">` +
	`<border><left/><right/><top/><bottom/><diagonal/></border>` +
	`<border><left/><right/><top/><bottom style="thin"><color rgb="FFD1D5DB"/></bottom><diagonal/></border>` +
	`<border><left/><right/><top style="thin"><color rgb="FF374151"/></top><bottom style="double"><color rgb="FF374151"/></bottom><diagonal/></border>` +
	`</borders>` +
	`<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>` +
	`<cellXfs count="10">` +
	`<xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>` +
	`<xf numFmtId="0" fontId="1" fillId="0" borderId="0" xfId="0" applyFont="1"/>` +
	`<xf numFmtId="0" fontId="2" fillId="0" borderId="0" xfId="0" applyFont="1"/>` +
	`<xf numFmtId="0" fontId="3" fillId="2" borderId="1" xfId="0" applyFont="1" applyFill="1" applyBorder="1" applyAlignment="1"><alignment horizontal="left" vertical="center"/></xf>` +
	`<xf numFmtId="0" fontId="3" fillId="2" borderId="1" xfId="0" applyFont="1" applyFill="1" applyBorder="1" applyAlignment="1"><alignment horizontal="right" vertical="center"/></xf>` +
	`<xf numFmtId="164" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1" applyAlignment="1"><alignment horizontal="right"/></xf>` +
	`<xf numFmtId="165" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1" applyAlignment="1"><alignment horizontal="right"/></xf>` +
	`<xf numFmtId="0" fontId="3" fillId="0" borderId="2" xfId="0" applyFont="1" applyBorder="1"/>` +
	`<xf numFmtId="164" fontId="3" fillId="0" borderId="2" xfId="0" applyNumberFormat="1" applyFont="1" applyBorder="1" applyAlignment="1"><alignment horizontal="right"/></xf>` +
	`<xf numFmtId="165" fontId="3" fillId="0" borderId="2" xfId="0" applyNumberFormat="1" applyFont="1" applyBorder="1" applyAlignment="1"><alignment horizontal="right"/></xf>` +
	`</cellXfs>` +
	`</styleSheet>`
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test -race -v ./internal/platform/xlsx/...` (from `apps/server`)
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add apps/server/internal/platform/xlsx
git commit -m "feat(server): add zero-dependency OOXML xlsx workbook writer"
```

---

### Task 2: Auth Capability, Audit Area Mapping, and Report Indexes Migration

**Files:**
- Modify: `apps/server/internal/auth/domain.go`
- Modify: `apps/server/internal/auth/domain_test.go`
- Modify: `apps/server/internal/audit/areas.go`
- Modify: `apps/server/internal/audit/areas_test.go`
- Modify: `apps/web/src/features/history/lib/audit-event-types.json`
- Modify: `apps/web/src/features/history/lib/audit-labels.ts`
- Create: `apps/server/internal/platform/database/migrations/000030_add_reports_indexes.sql`

**Interfaces:**
- Produces:
  - Capability `"reports.view"` granted to `MANAGER` only.
  - Audit event type `"reports.authorization_denied"` mapped to `audit.AreaStaff` and synced to `audit-event-types.json` + Vietnamese label in `audit-labels.ts`.
  - Migration `000030_add_reports_indexes.sql`.

- [ ] **Step 1: Add failing capability and audit area assertions**

In `apps/server/internal/auth/domain_test.go`, assert `managerCaps` contains `"reports.view"` while `cashierCaps` and `baristaCaps` do NOT contain `"reports.view"`.
In `apps/server/internal/audit/areas_test.go`, add `"reports.authorization_denied": AreaStaff` to `TestAreaOfBusinessMeaning`.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/auth/... ./internal/audit/...` (from `apps/server`)
Expected: FAIL — `"reports.view"` missing from manager capabilities and `AreaOf("reports.authorization_denied") = "other"`.

- [ ] **Step 3: Implement capability, audit area mapping, web audit label, and migration**

1. In `apps/server/internal/auth/domain.go`, add `"reports.view"` to the `RoleManager` capability list (next to `"audit.inspect"`).
2. In `apps/server/internal/audit/areas.go`:
   - Add `"reports.authorization_denied": AreaStaff` to `eventAreas`.
   - Add `"reports": AreaStaff` to `sliceAreas`.
3. Run `UPDATE_AUDIT_TYPES=1 go test ./internal/audit/ -run TestWebEventTypesFileInSync` (from `apps/server`) to update `apps/web/src/features/history/lib/audit-event-types.json`.
4. In `apps/web/src/features/history/lib/audit-labels.ts`, add `"reports.authorization_denied": "Từ chối xem báo cáo"` to the event label map.
5. Create `apps/server/internal/platform/database/migrations/000030_add_reports_indexes.sql`:

```sql
-- Reporting window indexes for Core POS reports (Phase R1).
-- completed_sales(completed_at) is already indexed by migration 000026.

CREATE INDEX IF NOT EXISTS idx_payments_received_at
    ON payments (received_at);

CREATE INDEX IF NOT EXISTS idx_refund_completions_completed_at
    ON refund_completions (completed_at);

CREATE INDEX IF NOT EXISTS idx_shift_closures_closed_at
    ON shift_closures (closed_at);

CREATE INDEX IF NOT EXISTS idx_preparation_units_queued_at
    ON preparation_units (queued_at);

CREATE INDEX IF NOT EXISTS idx_preparation_cancellations_occurred_at
    ON preparation_cancellations (occurred_at);

CREATE INDEX IF NOT EXISTS idx_preparation_wastes_occurred_at
    ON preparation_wastes (occurred_at);

CREATE INDEX IF NOT EXISTS idx_sales_comps_occurred_at
    ON sales_comps (occurred_at);

CREATE INDEX IF NOT EXISTS idx_cash_movements_occurred_at
    ON cash_movements (occurred_at);

CREATE INDEX IF NOT EXISTS idx_charge_adjustments_created_at
    ON charge_adjustments (created_at);
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test -race ./internal/auth/... ./internal/audit/...` (from `apps/server`) and `bun test src/features/history/` (from `apps/web`).
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add apps/server/internal/auth apps/server/internal/audit apps/server/internal/platform/database/migrations/000030_add_reports_indexes.sql apps/web/src/features/history/lib/audit-event-types.json apps/web/src/features/history/lib/audit-labels.ts
git commit -m "feat(reports): add reports.view capability, audit mapping, and reporting indexes"
```

---

### Task 3: Reports Slice Foundation, Period Helpers, DTOs, and SQL Queries

**Files:**
- Create: `apps/server/sql/queries/reports.sql`
- Create: `apps/server/internal/reports/executor.go`
- Create: `apps/server/internal/reports/period.go`
- Create: `apps/server/internal/reports/period_test.go`
- Create: `apps/server/internal/reports/dto.go`
- Generated: `apps/server/internal/platform/database/sqlc/reports.sql.go` (via `sqlc generate`)

**Interfaces:**
- Consumes: `internal/platform/command`, `internal/platform/database/sqlc`, `internal/response`.
- Produces:
  - `CapReportsView = "reports.view"`, `CapSalesShiftOperate = "sales_shift.operate"`, `EventAuthorizationDenied = "reports.authorization_denied"`
  - `ExecuteRead[T any](ctx, r, actor, op, requiredCap, fn)` and `ExecuteReadContext[T any](ctx, r, actor, op, fn)` (for dual-path handover check)
  - `PeriodQuery{From time.Time, To time.Time, TZOffsetMinutes int}`, `ValidatePeriod(PeriodQuery) error`, `PeriodQuery.Location() *time.Location`, `PeriodQuery.Previous() PeriodQuery`, `PeriodQuery.DayKeys() []string`
  - All response DTO types in `dto.go` and sqlc queries in `reports.sql`.

- [ ] **Step 1: Write failing period unit tests**

Create `apps/server/internal/reports/period_test.go`:

```go
package reports

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidatePeriod(t *testing.T) {
	base := time.Date(2026, 12, 1, 17, 0, 0, 0, time.UTC) // 2026-12-02 00:00 UTC+7

	require.NoError(t, ValidatePeriod(PeriodQuery{
		From: base, To: base.Add(24 * time.Hour), TZOffsetMinutes: 420,
	}))
	assert.Error(t, ValidatePeriod(PeriodQuery{
		From: base, To: base, TZOffsetMinutes: 420,
	}))
	assert.Error(t, ValidatePeriod(PeriodQuery{
		From: base, To: base.Add(367 * 24 * time.Hour), TZOffsetMinutes: 420,
	}))
	assert.Error(t, ValidatePeriod(PeriodQuery{
		From: base, To: base.Add(24 * time.Hour), TZOffsetMinutes: 900,
	}))
}

func TestPeriodDayKeysAndPrevious(t *testing.T) {
	// 2026-12-24 00:00 +07 to 2026-12-27 00:00 +07 -> 3 local days: 24, 25, 26
	q := PeriodQuery{
		From:            time.Date(2026, 12, 23, 17, 0, 0, 0, time.UTC),
		To:              time.Date(2026, 12, 26, 17, 0, 0, 0, time.UTC),
		TZOffsetMinutes: 420,
	}
	assert.Equal(t, []string{"2026-12-24", "2026-12-25", "2026-12-26"}, q.DayKeys())

	prev := q.Previous()
	assert.Equal(t, []string{"2026-12-21", "2026-12-22", "2026-12-23"}, prev.DayKeys())
	assert.Equal(t, q.From, prev.To)
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/reports/...` (from `apps/server`)
Expected: FAIL — `ValidatePeriod`, `PeriodQuery` undefined.

- [ ] **Step 3: Create `executor.go`, `period.go`, `dto.go`, and `sql/queries/reports.sql`, then run `sqlc generate`**

1. Create `apps/server/internal/reports/executor.go`:
   - Configure `command.Policy{DenialEventType: EventAuthorizationDenied, LogScope: "reports", Attribution: command.AttributeActorAlways, OnDenialAuditFailure: command.ReturnDenial, AuditReadDenials: true}`.
   - Expose `NewRunner`, `ExecuteRead` (requires `CapReportsView`), and `ExecuteReadContext` (passes `Required: nil` so `shifts.go` can run the dual-path check using `rc.Capabilities` and return `ErrForbidden` to trigger security denial auditing).
2. Create `apps/server/internal/reports/period.go`:
   - `MaxReportDays = 366`, `ValidatePeriod`, `Location()`, `Previous()`, `DayKeys()` (walks local midnight dates inside `[from.In(loc), to.In(loc))`), `IncludesNow(now time.Time) bool`, `Round1(float64) float64`, `SafePct(part, whole int64) *float64`.
3. Create `apps/server/internal/reports/dto.go`:
   - All exported JSON structs with Swagger-friendly types matching Spec §5 & §6.2:
     - `OverviewReportResponse`, `OverviewTotals`, `LiveActiveSummary`, `PaymentMethodBreakdown`, `ServiceModeBreakdown`, `DailyOverviewRow`, `HourlyOverviewRow`
     - `ProductsReportResponse`, `CategorySalesRow`, `ProductSalesRow`, `ProductSizeRow`, `ModifierSalesRow`
     - `ShiftsReportResponse`, `ShiftsPeriodSummary`, `ActiveShiftBanner`, `ClosedShiftReportRow`
     - `ShiftHandoverResponse`, `HandoverStoreInfo`, `HandoverShiftInfo`, `HandoverSalesSummary`, `HandoverReconciliation`, `HandoverCashMovement`, `HandoverDiscrepancy`, `StaffRef`
     - `OperationsReportResponse`, `LossesSummary`, `LossCategoryFigure`, `LossReasonRow`, `RecentIncidentRow`, `KDSSpeedSummary`, `StaffActivityRow`
4. Create `apps/server/sql/queries/reports.sql` with clean, set-based queries:
   - `ReportsGetStoreProfile` (single row from `store_profile`)
   - `ReportsListBillableSaleUnits` (billable non-remake, non-cancelled `preparation_units` joined to `order_items`, `committed_items`, `orders`, `service_sessions`, `completed_sales` where `completed_sales.completed_at >= $1 AND completed_sales.completed_at < $2`)
   - `ReportsListCompletedSalesMeta` (`completed_sales` + `service_sessions.service_mode` in `[from, to)`)
   - `ReportsListPeriodComps` (`charge_adjustments` where `kind = 'COMP'` and (`(scope = 'LIVE_CHECK' AND completed_at ∈ [from, to))` OR `(scope = 'POST_SALE' AND created_at ∈ [from, to))`))
   - `ReportsSumPeriodCancellations` (`charge_adjustments` where `kind = 'CANCELLATION'` and `created_at ∈ [from, to)`)
   - `ReportsListValidPayments` (`payments` excluding `payment_voids` where `received_at ∈ [from, to)`)
   - `ReportsListCompletedRefunds` (`refunds` joined `refund_completions` where `completed_at ∈ [from, to)`)
   - `ReportsGetLiveActiveSummary` (active `service_sessions`, sum of open/settled check charges, sum of valid payments on active sessions)
   - `ReportsListActiveMenuItems` (non-retired `menu_items` + `menu_categories.name` for zero-mover detection)
   - `ReportsListBillableUnitModifiers` (`committed_item_modifier_options` multiplied by billable unit count per `committed_item` in `[from, to)`)
   - `ReportsListClosedShiftsInWindow` (`shift_closures` + opener/closer names + completed sales count in `[from, to)`)
   - `ReportsGetActiveShiftBanner` (`sales_shifts` where `state IN ('OPEN', 'CLOSING')`)
   - `ReportsGetShiftHandoverHeader`, `ReportsGetShiftHandoverReconciliation`, `ReportsListShiftHandoverCashMovements`, `ReportsListShiftHandoverDiscrepancies`, `ReportsGetShiftHandoverSalesSummary`
   - `ReportsListOperationIncidents` (6-branch UNION ALL of cancellations, wastes, remakes, comps, completed refunds, payment voids in `[from, to)` returning `kind`, `occurred_at`, `item_label`, `amount_vnd`, `reason`, `note`, `actor_name`, `approver_name`, `service_session_id`)
   - `ReportsGetKDSSpeedMetrics` (set-based aggregate with `PERCENTILE_CONT(0.9)` on `queued_at`, `in_preparation_at`, first `READY`, first `FULFILLED`)
   - `ReportsListStaffActivity` (per-staff counts and collected payments in `[from, to)`).
5. Run `task server:sqlc` (or `sqlc generate` in `apps/server`) to generate `apps/server/internal/platform/database/sqlc/reports.sql.go`.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test -race -v ./internal/reports/...` (from `apps/server`)
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add apps/server/sql/queries/reports.sql apps/server/internal/platform/database/sqlc apps/server/internal/reports/executor.go apps/server/internal/reports/period.go apps/server/internal/reports/period_test.go apps/server/internal/reports/dto.go
git commit -m "feat(reports): add reports slice foundation, DTOs, and sqlc queries"
```

---

### Task 4: Overview & Products Report Read Handlers

**Files:**
- Create: `apps/server/internal/reports/overview.go`
- Create: `apps/server/internal/reports/overview_test.go`
- Create: `apps/server/internal/reports/products.go`
- Create: `apps/server/internal/reports/products_test.go`

**Interfaces:**
- Consumes: `Runner`, `ExecuteRead`, `PeriodQuery`, `sqlc.Queries`, DTOs from Task 3.
- Produces:
  - `func (r *Reads) Overview(ctx context.Context, actor Actor, q PeriodQuery) (OverviewReportResponse, error)`
  - `func (r *Reads) Products(ctx context.Context, actor Actor, q PeriodQuery) (ProductsReportResponse, error)`
  - Pure aggregators `aggregateOverview(...)` and `aggregateProducts(...)` reusable in tests.

- [ ] **Step 1: Write failing unit tests for Overview & Products accounting invariants**

Create `apps/server/internal/reports/overview_test.go` testing:
1. Standard dine-in + takeaway sales across 2 days in UTC+7 (`tz_offset_minutes = 420`), verifying exact `net_revenue_vnd`, `average_order_value_vnd`, `payment_methods` shares, `service_modes` shares, zero-filled `days[]` and 24 `hours[]`.
2. **No double-deduction invariant**: 50,000 VND sale that is Wasted + Comped (50,000) + Refunded (50,000) yields `gross_sales_vnd = 50000`, `comp_vnd = 50000`, `net_revenue_vnd = 0`, `refunded_vnd = 50000`, `total_net_collected_vnd = 0` (NOT `-50000`).
3. Post-sale comp on a quiet day yields negative `net_revenue_vnd` truthfully and `average_order_value_vnd = nil` when `completed_sales_count == 0`.

Create `apps/server/internal/reports/products_test.go` testing:
1. Category totals, item + nested size breakdown, unit-level comp subtraction, and sorting by `net_revenue_vnd DESC`.
2. Unsold active menu items appear with `units_sold = 0, net_revenue_vnd = 0`.
3. Modifiers sorted by `selection_count DESC, surcharge_total_vnd DESC`.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/reports/...` (from `apps/server`)
Expected: FAIL — `aggregateOverview`, `aggregateProducts` undefined.

- [ ] **Step 3: Implement `overview.go` and `products.go`**

- `overview.go`:
  - `Reads.Overview` validates `PeriodQuery`, enters `ExecuteRead(..., CapReportsView, ...)`, loads current period & previous period facts plus optional `live_active` when `q.IncludesNow(now)`, calls `aggregateOverview` for current & previous periods, and returns `OverviewReportResponse`.
  - Zero-fills every local calendar day in `q.DayKeys()` and all 24 hours `0..23`.
- `products.go`:
  - `Reads.Products` validates `PeriodQuery`, enters `ExecuteRead(..., CapReportsView, ...)`, loads billable units, unit comps, modifiers, and active menu items, calls `aggregateProducts`, and returns `ProductsReportResponse`.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test -race -v ./internal/reports/...` (from `apps/server`)
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add apps/server/internal/reports/overview.go apps/server/internal/reports/overview_test.go apps/server/internal/reports/products.go apps/server/internal/reports/products_test.go
git commit -m "feat(reports): implement overview and products report handlers"
```

---

### Task 5: Shifts, Handover Slip, Operations & Excel Export Handlers

**Files:**
- Create: `apps/server/internal/reports/shifts.go`
- Create: `apps/server/internal/reports/shifts_test.go`
- Create: `apps/server/internal/reports/operations.go`
- Create: `apps/server/internal/reports/operations_test.go`
- Create: `apps/server/internal/reports/export.go`
- Create: `apps/server/internal/reports/export_test.go`

**Interfaces:**
- Consumes: `Reads`, `internal/platform/xlsx`, `Overview` / `Products` from Task 4, `sqlc.Queries` from Task 3.
- Produces:
  - `func (r *Reads) Shifts(ctx context.Context, actor Actor, q PeriodQuery) (ShiftsReportResponse, error)`
  - `func (r *Reads) ShiftHandover(ctx context.Context, actor Actor, shiftID uuid.UUID) (ShiftHandoverResponse, error)`
  - `func (r *Reads) Operations(ctx context.Context, actor Actor, q PeriodQuery) (OperationsReportResponse, error)`
  - `type ExportSection string` (`ExportAll`, `ExportOverview`, `ExportProducts`, `ExportShifts`, `ExportOperations`)
  - `func (r *Reads) ExportXLSX(ctx context.Context, actor Actor, q PeriodQuery, section ExportSection, exportedBy string) (filename string, data []byte, err error)`

- [ ] **Step 1: Write failing unit tests for shifts, handover authorization logic, operations aggregation, and Excel export**

Create:
- `apps/server/internal/reports/shifts_test.go`: tests `canViewHandover(caps, actorID, openerID, reconcilerID, closerID)` matrix (Manager always true; Cashier true only if opener/reconciler/closer; Cashier false on another staff's shift; Barista always false) and `aggregateShiftsSummary`.
- `apps/server/internal/reports/operations_test.go`: tests grouping incidents by kind & reason, capping `recent_incidents` to 50, and KDS waste rate null-safety.
- `apps/server/internal/reports/export_test.go`: builds an `.xlsx` from fixture report structs via `buildExportWorkbook(...)`, opens the resulting bytes with `archive/zip`, and verifies all 6 sheet names (`Tong quan`, `Theo ngay`, `Theo gio`, `Mon ban & Topping`, `Ca lam viec`, `Van hanh & Nhan vien`) for `ExportAll` and exact subset for single-section export.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/reports/...` (from `apps/server`)
Expected: FAIL — undefined symbols.

- [ ] **Step 3: Implement `shifts.go`, `operations.go`, and `export.go`**

1. `shifts.go`:
   - `Reads.Shifts` returns `summary`, `active_shift`, and `shifts[]`.
   - `Reads.ShiftHandover` runs inside `ExecuteReadContext`, checks `hasCap(rc.Capabilities, CapReportsView)` first:
     - If Manager: `404 response.ErrNotFound` when shift missing, `409` (`SHIFT_NOT_RECONCILING_OR_CLOSED`) if shift is still `OPEN` without reconciliation, else returns full `ShiftHandoverResponse`.
     - If non-Manager: requires `CapSalesShiftOperate`, loads shift opener/reconciler/closer; if missing or actor does not match any of them, returns `ErrForbidden` (so `command` writes `reports.authorization_denied` without disclosing whether the UUID exists!).
2. `operations.go`:
   - `Reads.Operations` queries incidents, KDS speed metrics, and staff activity, computes `losses` totals, `by_reason`, top 50 `recent_incidents`, `kds`, and `staff[]`.
3. `export.go`:
   - `Reads.ExportXLSX` runs in ONE `ExecuteRead(..., CapReportsView, ...)` snapshot, loads store profile + requested sections, builds formatted sheets using `internal/platform/xlsx`, and returns filename `bao-cao-kinh-doanh-YYYY-MM-DD_YYYY-MM-DD.xlsx` + bytes.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test -race -v ./internal/reports/...` (from `apps/server`)
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add apps/server/internal/reports/shifts.go apps/server/internal/reports/shifts_test.go apps/server/internal/reports/operations.go apps/server/internal/reports/operations_test.go apps/server/internal/reports/export.go apps/server/internal/reports/export_test.go
git commit -m "feat(reports): implement shifts, handover, operations, and xlsx export"
```

---

### Task 6: HTTP Handlers, Route Wiring, Codegen & Backend Integration Tests

**Files:**
- Create: `apps/server/internal/reports/http.go`
- Create: `apps/server/internal/reports/slices.go`
- Create: `apps/server/internal/reports/reports_integration_test.go`
- Modify: `apps/server/cmd/api/main.go`
- Generated: `apps/server/api/openapi/*`, `apps/web/src/api/generated/*` (via `task codegen`)

**Interfaces:**
- Consumes: `Reads` from Tasks 4–5, `internal/platform/httpx`, `internal/response`.
- Produces:
  - 6 mounted HTTP endpoints under `/api/v1/reports/*`
  - Generated Orval TypeScript hooks & DTOs in `apps/web/src/api/generated/endpoints/reports/reports.ts` and `apps/web/src/api/generated/models/reports*`.

- [ ] **Step 1: Write `slices.go`, `http.go`, wire in `cmd/api/main.go`, and run `task codegen`**

1. Create `apps/server/internal/reports/slices.go` with `NewSlices(db, queries)` and `RegisterRoutes(v1, authMiddleware)`.
2. Create `apps/server/internal/reports/http.go` with Swagger annotations (`@Tags Reports`, `@Security BearerAuth`, `@Router /reports/... [get]`) for all 6 endpoints:
   - `GET /reports/overview`
   - `GET /reports/products`
   - `GET /reports/shifts`
   - `GET /reports/shifts/:shiftId/handover`
   - `GET /reports/operations`
   - `GET /reports/export.xlsx` (sets `Content-Type: application/vnd.openxmlformats-officedocument.spreadsheetml.sheet`, `Content-Disposition: attachment; filename="..."`, `Cache-Control: no-store`).
3. Wire `reportsSlices := reports.NewSlices(db, queries); reportsSlices.RegisterRoutes(v1, authSlices.Middleware)` in `apps/server/cmd/api/main.go`.
4. Run `task codegen` to regenerate sqlc, Swagger OpenAPI spec, and Orval TS client.

- [ ] **Step 2: Write PostgreSQL integration tests (`reports_integration_test.go`)**

Create `apps/server/internal/reports/reports_integration_test.go` (`//go:build integration`) using `testdb.NewTemplateDB(t)`:
- Seeds Manager, Cashier A, Cashier B, Barista; a closed shift with cash + Manual QR payments, a voided payment, a pre-prep cancellation, a wasted + remade + comped item, a completed refund, a pay-in and pay-out, and a cash discrepancy; plus an active dine-in session.
- Asserts exact figures from `Overview`, `Products`, `Shifts`, `ShiftHandover`, `Operations`, and `ExportXLSX` (parses returned `.xlsx` zip!).
- Asserts full authorization matrix:
  - Manager: `200` on all 6 endpoints.
  - Cashier A (opened/closed the shift): `403` + `reports.authorization_denied` row on `Overview`, `Products`, `Shifts`, `Operations`, `ExportXLSX`; **`200` on own `ShiftHandover`**.
  - Cashier B (not involved in that shift): `403` + `reports.authorization_denied` row on Cashier A's `ShiftHandover`.
  - Barista: `403` on all 6 endpoints.

- [ ] **Step 3: Run backend checks and integration tests**

Run:
- `task server:check`
- `task server:test-integration` (requires local Postgres via `task db:up`)
Expected: ALL PASS (including `TestAreaOfMapsEveryDeclaredEventType` and `TestWebEventTypesFileInSync`).

- [ ] **Step 4: Commit**

```bash
git add apps/server/internal/reports apps/server/cmd/api/main.go apps/server/api/openapi apps/web/src/api/generated
git commit -m "feat(reports): mount Core POS report endpoints, regenerate API client, and add integration tests"
```

---

### Task 7: Loose-Coupled Printing Core (`apps/web/src/lib/printing/`)

**Files:**
- Create: `apps/web/src/lib/printing/types.ts`
- Create: `apps/web/src/lib/printing/builders/shift-handover.ts`
- Create: `apps/web/src/lib/printing/builders/business-report.ts`
- Create: `apps/web/src/lib/printing/transports/browser-print.ts`
- Create: `apps/web/src/lib/printing/service.ts`
- Create: `apps/web/src/lib/printing/print.css`
- Modify: `apps/web/src/index.css` (import `./lib/printing/print.css`)
- Test: `apps/web/src/lib/printing/printing.test.ts`

**Interfaces:**
- Consumes: Orval generated types `ReportsShiftHandoverResponse`, `ReportsOverviewReportResponse`, `ReportsProductsReportResponse` from Task 6; `@/lib/utils` (`formatVND`, `formatDateTime`).
- Produces:
  - `PrintPaperSize`, `PrintBlock`, `PrintDocument`, `PrintTransport`
  - `buildShiftHandoverDocument(data, printedBy, printedAt): PrintDocument`
  - `buildBusinessReportDocument(input): PrintDocument`
  - `BrowserPrintTransport`, `printService` (`print(doc, paper?)`, `registerTransport(transport)`, `getHandoverPaper()`, `setHandoverPaper(paper)`).

- [ ] **Step 1: Write failing unit tests for pure `PrintDocument` builders & `PrintService`**

Create `apps/web/src/lib/printing/printing.test.ts`:
- Tests `buildShiftHandoverDocument` produces `defaultPaper: "80mm"`, includes store header, shift metadata, sales summary, cash & VietQR reconciliation rows, cash movements table, discrepancy notes, and 2 signature labels (`"Thu ngân bàn giao"`, `"Quản lý xác nhận"`).
- Tests `buildBusinessReportDocument` produces `defaultPaper: "a4"`, includes KPI summary, payment/service mode tables, daily breakdown rows, and optional top items table.
- Tests `PrintService` delegates to a registered custom mock `PrintTransport` (proving zero coupling to `window.print` when a TCP/IP or Bluetooth adapter is registered later!) and persists `handoverPaper` preference safely.

- [ ] **Step 2: Run test to verify it fails**

Run: `bun test src/lib/printing/printing.test.ts` (from `apps/web`)
Expected: FAIL — modules not found.

- [ ] **Step 3: Implement printing types, pure builders, `BrowserPrintTransport`, `PrintService`, and `print.css`**

1. Create `types.ts` with exact `PrintPaperSize`, `PrintBlock`, `PrintDocument`, `PrintTransport` types from Spec §8.2.
2. Create `builders/shift-handover.ts` and `builders/business-report.ts` as pure functions (zero React/DOM imports).
3. Create `transports/browser-print.ts`: renders `PrintDocument` blocks into a clean `#open-pos-print-root` container (`data-paper="80mm" | "a4"`), injects dynamic `@page { size: 80mm auto; margin: 4mm; }` or `@page { size: A4 portrait; margin: 12mm; }`, calls `window.print()`, and removes the container on `afterprint` (with timeout fallback).
4. Create `print.css` with `@media screen { #open-pos-print-root { display: none; } }` and `@media print { body > *:not(#open-pos-print-root) { display: none !important; } #open-pos-print-root { display: block !important; color: #000; background: #fff; ... } }`. Import it in `apps/web/src/index.css`.
5. Create `service.ts` exporting `createPrintService` and singleton `printService` registered with `new BrowserPrintTransport()`.

- [ ] **Step 4: Run tests and lint**

Run: `bun test src/lib/printing/printing.test.ts` and `bun run lint` (from `apps/web`)
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add apps/web/src/lib/printing apps/web/src/index.css
git commit -m "feat(web): add loose-coupled PrintDocument and PrintTransport printing architecture"
```

---

### Task 8: Reports Feature Foundation, Sidebar Navigation & Overview Page (`/manage/reports`)

**Files:**
- Modify: `apps/web/src/features/manage/lib/tabs.ts`
- Modify: `apps/web/src/features/manage/lib/tabs.test.ts`
- Create: `apps/web/src/features/reports/lib/period.ts`
- Create: `apps/web/src/features/reports/lib/period.test.ts`
- Create: `apps/web/src/features/reports/api/use-reports.ts`
- Create: `apps/web/src/features/reports/components/reports-toolbar.tsx`
- Create: `apps/web/src/features/reports/components/bar-chart.tsx`
- Create: `apps/web/src/features/reports/components/overview-view.tsx`
- Create: `apps/web/src/routes/_app/manage/reports.tsx`
- Create: `apps/web/src/routes/_app/manage/reports/index.tsx`

**Interfaces:**
- Consumes: Orval generated reports hooks from Task 6, `printService` + `buildBusinessReportDocument` from Task 7.
- Produces:
  - Sidebar group `"Báo cáo"` with 4 tabs guarded by `reports.view`.
  - Shared `ReportsToolbar`, `ReportBarChart`, `ReportPeriodState` (`preset`, `from`, `to`), and `useReportPeriod()` synced with TanStack Router search params.
  - `/manage/reports` Overview & Cashflow dashboard.

- [ ] **Step 1: Write failing tests for sidebar tabs (`activeTabLabel` exact-match + `reports.view` guard) and report period helpers**

- Update `apps/web/src/features/manage/lib/tabs.test.ts`:
  - Manager (`reports.view`) sees `"Báo cáo"` group first and `firstPermittedTab` resolves to `/manage/reports`.
  - Cashier / Barista without `reports.view` do NOT see any `"Báo cáo"` tabs.
  - `activeTabLabel("/manage/reports")` → `"Tổng quan & Doanh thu"`, `activeTabLabel("/manage/reports/products")` → `"Thực đơn & Món bán"`, `activeTabLabel("/manage/reports/shifts")` → `"Ca làm việc & Đối soát"`, `activeTabLabel("/manage/reports/operations")` → `"Vận hành & Thất thoát"`.
- Create `apps/web/src/features/reports/lib/period.test.ts`:
  - Tests all 7 presets (`today`, `yesterday`, `7d`, `30d`, `month`, `last_month`, `custom`), `<= 366` day validation, `toReportApiParams`, and `formatDeltaPct` (`null` when `previous <= 0`).

- [ ] **Step 2: Run tests to verify they fail**

Run: `bun test src/features/manage/lib/tabs.test.ts src/features/reports/lib/period.test.ts` (from `apps/web`)
Expected: FAIL.

- [ ] **Step 3: Implement sidebar updates, period helpers, API hooks, shared toolbar/chart, and Overview page**

1. Update `apps/web/src/features/manage/lib/tabs.ts`:
   - `ManageGroup = "Báo cáo" | "Thực đơn" | "Kho" | "Quán"`
   - Add the 4 report tabs (`reports.view`).
   - Update `activeTabLabel(pathname)` to match exact `pathname === t.to` first, then `pathname.startsWith(\`${t.to}/\`)`.
2. Create `period.ts` (presets, date validation, URL search param validation, delta formatter) and `use-reports.ts` (`useOverviewReport`, `useProductsReport`, `useShiftsReport`, `useOperationsReport`, `useShiftHandover`, `downloadReportsXLSX` using `customAxiosInstance` with `responseType: "blob"`).
3. Create `reports-toolbar.tsx` (preset chips, custom date inputs, **Làm mới**, **In báo cáo**, **Xuất Excel** dropdown with "Xuất toàn bộ kỳ (6 sheet)" & "Xuất tab hiện tại").
4. Create `bar-chart.tsx` (accessible lightweight bar chart matching `gross-profit-chart.tsx` patterns with tooltips + collapsible table).
5. Create `overview-view.tsx` (6 KPI cards with previous-period delta badges, optional `live_active` info banner, daily/hourly bar chart + peak-hours chart, payment methods & service modes cards, daily breakdown table).
6. Create `apps/web/src/routes/_app/manage/reports.tsx` (`beforeLoad: () => requireCapability("reports.view")`, shared search params) and `apps/web/src/routes/_app/manage/reports/index.tsx`.

- [ ] **Step 4: Run tests and lint**

Run: `bun test src/features/manage/lib/tabs.test.ts src/features/reports/lib/period.test.ts` and `bun run lint` (from `apps/web`)
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add apps/web/src/features/manage/lib apps/web/src/features/reports apps/web/src/routes/_app/manage/reports.tsx apps/web/src/routes/_app/manage/reports/index.tsx apps/web/src/routeTree.gen.ts
git commit -m "feat(web): add Báo cáo sidebar section, toolbar, Excel export, and Overview page"
```

---

### Task 9: Products, Shifts (with Detail Drawer & Handover Print), Operations Pages, and `/shift` Print Button

**Files:**
- Create: `apps/web/src/features/reports/components/print-handover-button.tsx`
- Create: `apps/web/src/features/reports/components/products-view.tsx`
- Create: `apps/web/src/features/reports/components/shift-detail-drawer.tsx`
- Create: `apps/web/src/features/reports/components/shifts-view.tsx`
- Create: `apps/web/src/features/reports/components/operations-view.tsx`
- Create: `apps/web/src/routes/_app/manage/reports/products.tsx`
- Create: `apps/web/src/routes/_app/manage/reports/shifts.tsx`
- Create: `apps/web/src/routes/_app/manage/reports/operations.tsx`
- Modify: `apps/web/src/features/shift/components/closing-reconciliation-view.tsx`
- Modify: `apps/web/src/features/shift/components/shift-view.tsx`
- Test: `apps/web/src/features/reports/components/reports-views.test.tsx`

**Interfaces:**
- Consumes: `use-reports.ts`, `ReportsToolbar`, `ReportBarChart` from Task 8; `printService` + `buildShiftHandoverDocument` from Task 7; existing `useGetShiftsShiftId` from Orval (`shifts.ts`).
- Produces:
  - `PrintHandoverButton({ shiftId, label? })` reusable in both `/shift` (Cashier & Manager) and `/manage/reports/shifts` (Manager).
  - Complete `/manage/reports/products`, `/manage/reports/shifts`, `/manage/reports/operations` screens.

- [ ] **Step 1: Write failing component render tests (`reports-views.test.tsx`)**

Create `apps/web/src/features/reports/components/reports-views.test.tsx` covering:
- Loading, error (with **Thử lại**), empty ("Chưa có dữ liệu trong khoảng thời gian này"), and populated states for `OverviewPanel`, `ProductsPanel`, `ShiftsPanel`, and `OperationsPanel`.
- `ProductsPanel` displays zero-mover items and expands sizes.
- `ShiftsPanel` displays discrepancy badge and opens shift detail drawer trigger.
- `PrintHandoverButton` toggles `80mm` / `a4` paper size and triggers handover print action.

- [ ] **Step 2: Run test to verify it fails**

Run: `bun test src/features/reports/components/reports-views.test.tsx` (from `apps/web`)
Expected: FAIL — components not found.

- [ ] **Step 3: Implement `print-handover-button.tsx`, the 3 remaining report views, routes, and `/shift` integration**

1. `print-handover-button.tsx`: compact `80mm / A4` toggle (persisted via `printService.getHandoverPaper/setHandoverPaper`) + **In phiếu kết ca** button that fetches `GET /api/v1/reports/shifts/{shiftId}/handover` on demand, builds `PrintDocument`, calls `printService.print(doc, { paper })`, and surfaces errors via toast.
2. `products-view.tsx` + route `reports/products.tsx`: category share bars, searchable/filterable/sortable item table (revenue / quantity ascending or descending to spot slow movers) with expandable sizes, and modifiers table.
3. `shifts-view.tsx` + `shift-detail-drawer.tsx` + route `reports/shifts.tsx`: period KPI summary cards, active shift banner (linking to `/shift`), closed shifts table, and detail drawer wired to `GET /api/v1/shifts/{shiftId}` + `PrintHandoverButton`.
4. `operations-view.tsx` + route `reports/operations.tsx`: 6 loss/adjustment cards, reasons breakdown table, recent incidents list with link to `/history?sale=...`, KDS speed metrics (wait/prep/total/P90/waste rate), and staff activity table.
5. Wire `PrintHandoverButton` into `closing-reconciliation-view.tsx` (for shifts in `CLOSING`) and into `shift-view.tsx` (retaining `lastClosedShiftId` in state immediately after `closeShift` succeeds so the Cashier sees a clear "Ca đã đóng thành công — In phiếu kết ca (80mm / A4)" banner!).

- [ ] **Step 4: Run web tests, lint, and build**

Run: `bun test`, `bun run lint`, `bun run build` (from `apps/web`)
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add apps/web/src/features/reports apps/web/src/features/shift apps/web/src/routes/_app/manage/reports apps/web/src/routeTree.gen.ts
git commit -m "feat(web): implement Products, Shifts, Operations reports and shift handover printing"
```

---

### Task 10: ADRs, Roadmap Update, and Full End-to-End Verification

**Files:**
- Modify: `spec/decisions.md`
- Modify: `ROADMAP.md`

- [ ] **Step 1: Append ADRs to `spec/decisions.md` and update `ROADMAP.md`**

Append:
- **ADR-086**: Read-only `internal/reports` vertical slice & `reports.view` capability (with dual-path own-shift handover authorization).
- **ADR-087**: Zero-dependency pure-Go OOXML `.xlsx` writer (`internal/platform/xlsx`) chosen over `excelize` to preserve ADR-076's single-binary and `< 30 MB` RSS budget.
- **ADR-088**: Loose-coupled 3-layer frontend printing (`PrintDocument` AST + `PrintTransport` interface) enabling future TCP/IP ESC/POS and Bluetooth printer adapters without changing screens.

Update `ROADMAP.md` to record **Core POS Reports (Wave 1)** delivered and note **Inventory Reports (Wave 2)** as the next follow-up built on `internal/platform/xlsx` and `/manage/reports`.

- [ ] **Step 2: Run full repository verification suite**

Run from repo root:
- `task check`
- `task server:test-integration`
- `task web:build`
Expected: ALL PASS with zero lint, type, race, or integration failures.

- [ ] **Step 3: Commit**

```bash
git add spec/decisions.md ROADMAP.md
git commit -m "docs: record Core POS reports ADRs (086-088) and update ROADMAP"
```
