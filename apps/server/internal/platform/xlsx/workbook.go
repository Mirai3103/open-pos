package xlsx

import (
	"fmt"
	"math"
	"strings"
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
	StyleDecimal
	StyleTotalDecimal
)

// Internal quotePrefix style indices in xl/styles.xml (12..15) so text starting
// with =, +, -, @, \t, or \r stays strictly literal without displaying a
// visible leading apostrophe in Excel.
const (
	styleTextQuoted      StyleID = 12
	styleTitleQuoted     StyleID = 13
	styleMetaQuoted      StyleID = 14
	styleTotalTextQuoted StyleID = 15
	maxStyleID           StyleID = styleTotalTextQuoted
)

func quotedStyleFor(style StyleID) StyleID {
	switch style {
	case StyleTitle:
		return styleTitleQuoted
	case StyleMeta:
		return styleMetaQuoted
	case StyleTotalText:
		return styleTotalTextQuoted
	default:
		return styleTextQuoted
	}
}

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

// TextCell constructs an inline-string cell protected against formula
// interpretation via OOXML quotePrefix when the text starts with =, +, -, @,
// \t, or \r, keeping the displayed text free of visible apostrophes.
func TextCell(v string, style StyleID) Cell {
	if needsQuotePrefix(v) {
		style = quotedStyleFor(style)
	}
	return Cell{kind: cellKindString, strVal: v, style: style}
}

// IntCell constructs a whole-number cell (used for VND and counts).
func IntCell(v int64, style StyleID) Cell {
	return Cell{kind: cellKindNumber, numVal: float64(v), style: style}
}

// FloatCell constructs a numeric cell, rendering "—" when v is NaN or Inf.
// Whole numbers using StyleDecimal or StyleTotalDecimal switch to integer
// formatting (#,##0) so Excel does not render a trailing decimal separator.
func FloatCell(v float64, style StyleID) Cell {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return TextCell("—", style)
	}
	if v == 0 {
		v = 0 // Avoid "-0" formatting in XML.
	}
	if math.Trunc(v) == v {
		switch style {
		case StyleDecimal:
			style = StyleVND
		case StyleTotalDecimal:
			style = StyleTotalVND
		}
	}
	return Cell{kind: cellKindNumber, numVal: v, style: style}
}

// PctCell stores a percentage (e.g. 62.5 -> 0.625) formatted as 0.0%, or "—" when nil.
func PctCell(pct *float64, style StyleID) Cell {
	if pct == nil || math.IsNaN(*pct) || math.IsInf(*pct, 0) {
		return TextCell("—", style)
	}
	v := *pct / 100.0
	if v == 0 {
		v = 0
	}
	return Cell{kind: cellKindNumber, numVal: v, style: style}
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
		return
	}
	s.freezeRow = 0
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
	sheets   []*Sheet
	used     map[string]int
	existing map[string]bool
}

// NewWorkbook creates an empty Excel workbook.
func NewWorkbook() *Workbook {
	return &Workbook{
		used:     make(map[string]int),
		existing: make(map[string]bool),
	}
}

// AddSheet registers a new worksheet with a unique sanitized name.
func (w *Workbook) AddSheet(name string) *Sheet {
	base := sanitizeSheetName(name)
	finalName := base
	if w.used[base] > 0 || w.existing[finalName] {
		n := w.used[base] + 1
		if n < 2 {
			n = 2
		}
		for {
			suffix := fmt.Sprintf(" (%d)", n)
			runes := []rune(base)
			maxPrefix := 31 - utf8.RuneCountInString(suffix)
			if len(runes) > maxPrefix {
				runes = runes[:maxPrefix]
			}
			candidate := strings.TrimSpace(string(runes)) + suffix
			if !w.existing[candidate] {
				finalName = candidate
				break
			}
			n++
		}
	}
	w.used[base]++
	w.existing[finalName] = true
	s := &Sheet{Name: finalName}
	w.sheets = append(w.sheets, s)
	return s
}
