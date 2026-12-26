package xlsx

import (
	"strings"
	"unicode/utf8"
)

// needsQuotePrefix reports whether s starts with a character that spreadsheet
// applications can interpret as a formula or command when copied or edited.
func needsQuotePrefix(s string) bool {
	if s == "" {
		return false
	}
	switch s[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return true
	}
	return false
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
	if utf8.RuneCountInString(cleaned) > 31 {
		runes := []rune(cleaned)
		cleaned = strings.TrimSpace(string(runes[:31]))
	}
	if cleaned == "" {
		return "Sheet"
	}
	return cleaned
}

// columnLetters converts a 1-based column index to Excel letters (1->A, 27->AA).
func columnLetters(col int) string {
	if col <= 0 {
		return ""
	}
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
