package xlsx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"math"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func readAndValidateXLSX(t *testing.T, raw []byte) map[string]string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	require.NoError(t, err)

	files := make(map[string]string, len(zr.File))
	for _, f := range zr.File {
		rc, openErr := f.Open()
		require.NoError(t, openErr)
		entryRaw, readErr := io.ReadAll(rc)
		require.NoError(t, rc.Close())
		require.NoError(t, readErr)

		// Every archive entry must be well-formed XML.
		var sink any
		require.NoError(t, xml.Unmarshal(entryRaw, &sink), "invalid XML in %s", f.Name)
		files[f.Name] = string(entryRaw)
	}
	return files
}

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
	require.NoError(t, wb.Encode(&buf))

	files := readAndValidateXLSX(t, buf.Bytes())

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
	assert.Contains(t, sheet1, `topLeftCell="A4"`)
	assert.Contains(t, sheet1, "<v>1250000</v>")
	assert.Contains(t, sheet1, "<v>0.625</v>")
	assert.Contains(t, sheet1, `<t xml:space="preserve">—</t>`)
	assert.Contains(t, files["xl/styles.xml"], `formatCode="#,##0"`)
	assert.Contains(t, files["xl/styles.xml"], `formatCode="0.0%"`)

	// Automatic column width is capped at 48 chars and ignores title/meta rows.
	sLong := wb.AddSheet("ColWidth")
	sLong.AddRow(TextCell(strings.Repeat("A", 120), StyleText))
	var buf2 bytes.Buffer
	require.NoError(t, wb.Encode(&buf2))
	files2 := readAndValidateXLSX(t, buf2.Bytes())
	assert.Contains(t, files2["xl/worksheets/sheet3.xml"], `width="48"`)
}

func TestSanitizeNeutralizesFormulaInjectionAndInvalidSheetNames(t *testing.T) {
	cases := []struct {
		in     string
		quoted bool
	}{
		{"=SUM(A1:A5)", true},
		{"+ Trân châu", true},
		{"-100", true},
		{"@cmd", true},
		{"\t=1", true},
		{"\r=1", true},
		{"Cà phê sữa đá & kem <ngon>", false},
		{"", false},
	}
	wb := NewWorkbook()
	s := wb.AddSheet("QuoteTest")
	for _, tc := range cases {
		assert.Equal(t, tc.quoted, needsQuotePrefix(tc.in))
		c := TextCell(tc.in, StyleText)
		assert.Equal(t, tc.in, c.strVal)
		if tc.quoted {
			assert.Equal(t, styleTextQuoted, c.style)
		} else {
			assert.Equal(t, StyleText, c.style)
		}
		s.AddRow(c)
	}
	var qbuf bytes.Buffer
	require.NoError(t, wb.Encode(&qbuf))
	qfiles := readAndValidateXLSX(t, qbuf.Bytes())
	assert.Contains(t, qfiles["xl/styles.xml"], `quotePrefix="1"`)
	assert.Contains(t, qfiles["xl/worksheets/sheet1.xml"], `<c r="A1" s="12" t="inlineStr"><is><t xml:space="preserve">=SUM(A1:A5)</t></is></c>`)
	assert.Contains(t, qfiles["xl/worksheets/sheet1.xml"], `<c r="A2" s="12" t="inlineStr"><is><t xml:space="preserve">+ Trân châu</t></is></c>`)

	// Sheet name strips forbidden Excel characters and caps at 31 runes.
	got := sanitizeSheetName("Món: bán/chạy*?[2026] rất dài vượt quá 31 ký tự")
	assert.LessOrEqual(t, utf8.RuneCountInString(got), 31)
	for _, bad := range []string{":", "/", "\\", "?", "*", "[", "]"} {
		assert.False(t, strings.Contains(got, bad))
	}

	// Blank or forbidden-only sheet names fall back to "Sheet".
	assert.Equal(t, "Sheet", sanitizeSheetName("   ://?*[]   "))

	// Duplicate sheet names are deduplicated cleanly, even with >31 runes or pre-existing suffixes.
	wbDup := NewWorkbook()
	a := wbDup.AddSheet("Món bán chạy rất dài vượt quá ba mươi mốt ký tự")
	b := wbDup.AddSheet("Món bán chạy rất dài vượt quá ba mươi mốt ký tự")
	c := wbDup.AddSheet("Báo cáo (2)")
	d := wbDup.AddSheet("Báo cáo")
	e := wbDup.AddSheet("Báo cáo")

	names := []string{a.Name, b.Name, c.Name, d.Name, e.Name}
	seen := make(map[string]bool, len(names))
	for _, n := range names {
		assert.LessOrEqual(t, utf8.RuneCountInString(n), 31)
		assert.False(t, seen[n], "duplicate sheet name %q", n)
		seen[n] = true
	}
}

func TestEmptyWorkbookAndFloatSafety(t *testing.T) {
	// Empty workbook writes a valid zip with well-formed XML entries.
	empty := NewWorkbook()
	var emptyBuf bytes.Buffer
	require.NoError(t, empty.Encode(&emptyBuf))
	emptyFiles := readAndValidateXLSX(t, emptyBuf.Bytes())
	assert.Contains(t, emptyFiles, "[Content_Types].xml")
	assert.Contains(t, emptyFiles, "xl/workbook.xml")
	assert.Contains(t, emptyFiles, "xl/styles.xml")

	// NaN / Inf floats and pct values safely render "—".
	wb := NewWorkbook()
	s := wb.AddSheet("Safety")
	nanVal := math.NaN()
	infVal := math.Inf(1)
	negInfVal := math.Inf(-1)
	s.AddRow(
		FloatCell(math.NaN(), StyleVND),
		FloatCell(math.Inf(1), StyleVND),
		FloatCell(math.Inf(-1), StyleVND),
		FloatCell(12.5, StylePct),
		PctCell(&nanVal, StylePct),
		PctCell(&infVal, StylePct),
		PctCell(&negInfVal, StylePct),
	)

	var buf bytes.Buffer
	require.NoError(t, wb.Encode(&buf))
	files := readAndValidateXLSX(t, buf.Bytes())
	sheet := files["xl/worksheets/sheet1.xml"]
	assert.Equal(t, 6, strings.Count(sheet, `<t xml:space="preserve">—</t>`))
	assert.Contains(t, sheet, "<v>12.5</v>")
}

func TestColumnLetters(t *testing.T) {
	assert.Equal(t, "A", columnLetters(1))
	assert.Equal(t, "Z", columnLetters(26))
	assert.Equal(t, "AA", columnLetters(27))
	assert.Equal(t, "AZ", columnLetters(52))
	assert.Equal(t, "BA", columnLetters(53))
}

func TestWorkbook_DecimalStyles(t *testing.T) {
	assert.Equal(t, StyleID(10), StyleDecimal)
	assert.Equal(t, StyleID(11), StyleTotalDecimal)

	wb := NewWorkbook()
	s := wb.AddSheet("Kho")
	s.AddRow(
		FloatCell(12.5, StyleDecimal),
		FloatCell(0.125, StyleTotalDecimal),
		FloatCell(12, StyleDecimal),
		FloatCell(500, StyleTotalDecimal),
	)

	var buf bytes.Buffer
	require.NoError(t, wb.Encode(&buf))

	files := readAndValidateXLSX(t, buf.Bytes())
	styles := files["xl/styles.xml"]
	assert.Contains(t, styles, `<numFmts count="3">`)
	assert.Contains(t, styles, `<numFmt numFmtId="166" formatCode="#,##0.###"/>`)
	assert.Contains(t, styles, `<cellXfs count="16">`)

	sheet := files["xl/worksheets/sheet1.xml"]
	assert.Contains(t, sheet, `<c r="A1" s="10"><v>12.5</v></c>`)
	assert.Contains(t, sheet, `<c r="B1" s="11"><v>0.125</v></c>`)
	// Whole numbers drop the decimal format so Excel does not display "12." / "12,".
	assert.Contains(t, sheet, `<c r="C1" s="5"><v>12</v></c>`)
	assert.Contains(t, sheet, `<c r="D1" s="8"><v>500</v></c>`)
}
