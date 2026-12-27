package database

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestQueriesUseSharedMoneyViews enforces ADR-095: core money predicates are
// defined once in migration 000036 and must not be copied by hand into
// sql/queries/*.sql.
func TestQueriesUseSharedMoneyViews(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "..", "sql", "queries", "*.sql"))
	if err != nil {
		t.Fatalf("glob queries: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("expected sql/queries/*.sql files to check")
	}

	reVoidNotExists := regexp.MustCompile(`(?is)\bNOT\s+EXISTS\s*\(\s*SELECT\s+1\s+FROM\s+payment_voids\b`)
	reJoinRefundComp := regexp.MustCompile(`(?is)(LEFT\s+(?:OUTER\s+)?)?JOIN\s+refund_completions\b`)
	reCancelNotExists := regexp.MustCompile(`(?is)\bNOT\s+EXISTS\s*\(\s*SELECT\s+1\s+FROM\s+preparation_cancellations\b`)
	reSumBaseCharge := regexp.MustCompile(`(?is)\bSUM\s*\(\s*\w+\.quantity(?:::BIGINT)?\s*\*\s*\w+\.unit_price_vnd\s*\)`)

	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}
		sqlText := stripSQLComments(string(raw))
		name := filepath.Base(file)

		if reVoidNotExists.MatchString(sqlText) {
			t.Errorf("%s: use valid_payments view instead of NOT EXISTS on payment_voids", name)
		}
		for _, m := range reJoinRefundComp.FindAllStringSubmatch(sqlText, -1) {
			if strings.TrimSpace(m[1]) == "" {
				t.Errorf("%s: use completed_refunds view instead of inner JOIN refund_completions", name)
			}
		}
		if reCancelNotExists.MatchString(sqlText) {
			t.Errorf("%s: use billable_preparation_units view instead of NOT EXISTS on preparation_cancellations", name)
		}
		if reSumBaseCharge.MatchString(sqlText) {
			t.Errorf("%s: use check_financials view instead of summing charge_allocations * unit_price_vnd", name)
		}
	}
}

func stripSQLComments(src string) string {
	lines := strings.Split(src, "\n")
	for i, line := range lines {
		if idx := strings.Index(line, "--"); idx >= 0 {
			lines[i] = line[:idx]
		}
	}
	return strings.Join(lines, "\n")
}
