package database

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// moneyViewGuardAllowlist lists every sql/queries/*.sql query allowed to
// reference payment_voids, refund_completions, or preparation_cancellations,
// or to multiply a quantity by unit_price_vnd directly instead of using the
// ADR-095 shared views. Each entry must exist and still need its exception.
var moneyViewGuardAllowlist = map[string]string{
	// Write queries that append raw fact rows.
	"InsertPreparationCancellation": "inserts a preparation_cancellations fact row",
	"InsertPaymentVoid":             "inserts a payment_voids fact row",
	"InsertRefundCompletion":        "inserts a refund_completions fact row",

	// Reads that need both standing and voided/pending rows or aggregate raw events.
	"ListCheckPayments":                    "LEFT JOINs payment_voids to project standing and voided payments with void evidence",
	"ListCheckPaymentsByCheckIDs":          "LEFT JOINs payment_voids to project standing and voided payments with void evidence across checks",
	"ListCompletedSaleSummaries":           "checks EXISTS on payment_voids to compute has_corrections",
	"LockRefundForConfirmation":            "LEFT JOINs refund_completions to lock a refund and inspect completion evidence",
	"ListCheckRefunds":                     "LEFT JOINs refund_completions to return pending and completed live refunds",
	"ListCheckRefundsByCheckIDs":           "LEFT JOINs refund_completions to return pending and completed live refunds across checks",
	"ListPaymentRefundAllocations":         "LEFT JOINs refund_completions so pending refunds reserve payment capacity",
	"ListAdjustmentRefundAllocations":      "LEFT JOINs refund_completions so pending refunds reserve adjustment capacity",
	"ListCompletedSalePostSaleCorrections": "LEFT JOINs refund_completions for pending and completed post-sale refund history",
	"GetSessionHeldMoney":                  "checks NOT EXISTS on refund_completions to count pending refunds",
	"GetShiftReconciliationTotals":         "sums payment_voids separately from gross payments for immutable shift snapshots",
	"ReportsGetShiftLiveDrawerTotals":      "sums payment_voids separately from gross payments for live OPEN shift drawer totals",
	"ReportsListShiftUnpaidItems":          "multiplies billable_preparation_units counts (or unsubmitted draft quantities) by unit_price_vnd for per-item OPEN check display totals",
	"GetGlobalShiftClosureBlockers":        "checks NOT EXISTS on refund_completions to count pending refunds",
	"ReportsGetShiftSalesSummary":          "counts preparation_cancellations rows for the shift",
	"ReportsGetLossesByKindAndReason":      "aggregates loss events from preparation_cancellations and payment_voids by reason",
	"ReportsListRecentIncidents":           "lists incident rows from preparation_cancellations and payment_voids",
	"ReportsGetStaffActivity":              "counts preparation_cancellations and payment_voids per staff identity",
	"ListCheckBillDiscountBase":            "per-allocation menu value less other discounts, to share a bill discount on Split; no view is per allocation and Split refuses adjusted Checks",
}

type namedSQLQuery struct {
	File string
	Name string
	SQL  string
}

var (
	reSQLQueryName   = regexp.MustCompile(`^\s*--\s*name:\s*(\S+)`)
	reOwnedMoneyTbls = []*regexp.Regexp{
		regexp.MustCompile(`(?i)\bpayment_voids\b`),
		regexp.MustCompile(`(?i)\brefund_completions\b`),
		regexp.MustCompile(`(?i)\bpreparation_cancellations\b`),
	}
	ownedMoneyRuleNames = []string{
		"payment_voids",
		"refund_completions",
		"preparation_cancellations",
	}
	reCastSuffix     = regexp.MustCompile(`(?i)::\s*(?:double\s+precision|character\s+varying|[\w."]+)(?:\s*\([^)]*\))?\s*$`)
	reCastFunc       = regexp.MustCompile(`(?is)^CAST\s*\((.+)\s+AS\s+(?:double\s+precision|character\s+varying|[\w."]+)(?:\s*\([^)]*\))?\s*\)$`)
	reCoalesceFunc   = regexp.MustCompile(`(?is)^COALESCE\s*\((.+)\)$`)
	reQtyIdent       = regexp.MustCompile(`(?i)^(?:[\w"]+\.)?[\w"]*(?:quantity|qty)[\w"]*$`)
	reUnitPriceIdent = regexp.MustCompile(`(?i)^(?:[\w"]+\.)?"?unit_price_vnd"?$`)
)

// TestQueriesUseSharedMoneyViews enforces ADR-095: core money predicates are
// defined once in migration 000036 and must not be copied by hand into
// sql/queries/*.sql outside the documented allowlist.
func TestQueriesUseSharedMoneyViews(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "..", "sql", "queries", "*.sql"))
	require.NoError(t, err)
	require.NotEmpty(t, files, "expected sql/queries/*.sql files to check")
	sort.Strings(files)

	var queries []namedSQLQuery
	for _, file := range files {
		raw, err := os.ReadFile(file)
		require.NoError(t, err)
		queries = append(queries, splitNamedSQLQueries(filepath.Base(file), string(raw))...)
	}

	violations := checkMoneyViewOwnership(queries, moneyViewGuardAllowlist)
	assert.Empty(t, violations, "money view ownership violations:\n%s", strings.Join(violations, "\n"))
}

func checkMoneyViewOwnership(queries []namedSQLQuery, allowlist map[string]string) []string {
	var violations []string
	seen := make(map[string]string, len(queries))
	matchedAllow := make(map[string]bool, len(allowlist))

	for _, q := range queries {
		if prevFile, dup := seen[q.Name]; dup && q.Name != "<unnamed>" {
			violations = append(violations, fmt.Sprintf("duplicate query name %q in %s and %s", q.Name, prevFile, q.File))
		}
		seen[q.Name] = q.File

		cleaned := stripSQLCommentsAndStrings(q.SQL)
		rules := matchedMoneyOwnershipRules(cleaned)
		reason, allowed := allowlist[q.Name]

		if len(rules) > 0 {
			if !allowed {
				violations = append(violations, fmt.Sprintf("%s (%s): matches %s; use shared money views or add an allowlist entry with a reason", q.File, q.Name, strings.Join(rules, ", ")))
				continue
			}
			if strings.TrimSpace(reason) == "" {
				violations = append(violations, fmt.Sprintf("%s (%s): allowlist entry requires a non-empty reason", q.File, q.Name))
			}
			matchedAllow[q.Name] = true
		} else if allowed {
			violations = append(violations, fmt.Sprintf("%s (%s): allowlist entry is no longer needed; remove it", q.File, q.Name))
			matchedAllow[q.Name] = true
		}
	}

	var stale []string
	for name := range allowlist {
		if !matchedAllow[name] {
			stale = append(stale, name)
		}
	}
	sort.Strings(stale)
	for _, name := range stale {
		violations = append(violations, fmt.Sprintf("allowlisted query %q no longer exists; remove it", name))
	}

	return violations
}

func splitNamedSQLQueries(file, src string) []namedSQLQuery {
	lines := strings.Split(src, "\n")
	var queries []namedSQLQuery
	var curName string
	var buf []string

	flush := func() {
		body := strings.Join(buf, "\n")
		if curName != "" {
			queries = append(queries, namedSQLQuery{File: file, Name: curName, SQL: body})
		} else if strings.TrimSpace(stripSQLCommentsAndStrings(body)) != "" {
			queries = append(queries, namedSQLQuery{File: file, Name: "<unnamed>", SQL: body})
		}
		buf = nil
	}

	for _, line := range lines {
		if m := reSQLQueryName.FindStringSubmatch(line); m != nil {
			flush()
			curName = m[1]
			continue
		}
		buf = append(buf, line)
	}
	flush()
	return queries
}

func stripSQLCommentsAndStrings(src string) string {
	var b strings.Builder
	b.Grow(len(src))

	i := 0
	for i < len(src) {
		ch := src[i]
		if ch == '-' && i+1 < len(src) && src[i+1] == '-' {
			i += 2
			for i < len(src) && src[i] != '\n' {
				i++
			}
			continue
		}
		if ch == '/' && i+1 < len(src) && src[i+1] == '*' {
			depth := 1
			i += 2
			for i < len(src) && depth > 0 {
				if src[i] == '/' && i+1 < len(src) && src[i+1] == '*' {
					depth++
					i += 2
				} else if src[i] == '*' && i+1 < len(src) && src[i+1] == '/' {
					depth--
					i += 2
				} else {
					i++
				}
			}
			b.WriteByte(' ')
			continue
		}
		if ch == '\'' {
			b.WriteString("''")
			i++
			for i < len(src) {
				if src[i] == '\'' {
					if i+1 < len(src) && src[i+1] == '\'' {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
			continue
		}
		b.WriteByte(ch)
		i++
	}
	return b.String()
}

func matchedMoneyOwnershipRules(cleanedSQL string) []string {
	var rules []string
	for i, re := range reOwnedMoneyTbls {
		if re.MatchString(cleanedSQL) {
			rules = append(rules, ownedMoneyRuleNames[i])
		}
	}
	if hasQuantityUnitPriceProduct(cleanedSQL) {
		rules = append(rules, "quantity * unit_price_vnd")
	}
	return rules
}

func hasQuantityUnitPriceProduct(cleanedSQL string) bool {
	for i := 0; i < len(cleanedSQL); i++ {
		if cleanedSQL[i] != '*' {
			continue
		}
		left := extractOperandBefore(cleanedSQL, i)
		right := extractOperandAfter(cleanedSQL, i)
		lQty, lPrice := classifyOperand(left)
		rQty, rPrice := classifyOperand(right)
		if (lQty && rPrice) || (lPrice && rQty) {
			return true
		}
	}
	return false
}

func extractOperandBefore(s string, starIdx int) string {
	end := starIdx
	for end > 0 && isSpaceByte(s[end-1]) {
		end--
	}
	trimmed := s[:end]
	if loc := reCastSuffix.FindStringIndex(trimmed); loc != nil {
		end = loc[0]
		for end > 0 && isSpaceByte(s[end-1]) {
			end--
		}
	}
	if end == 0 {
		return ""
	}
	if s[end-1] == ')' {
		start := findMatchingOpenParen(s, end-1)
		if start < 0 {
			return ""
		}
		fnEnd := start
		for fnEnd > 0 && isSpaceByte(s[fnEnd-1]) {
			fnEnd--
		}
		fnStart := fnEnd
		for fnStart > 0 && isIdentByte(s[fnStart-1]) {
			fnStart--
		}
		fn := strings.ToUpper(s[fnStart:fnEnd])
		if fn == "CAST" || fn == "COALESCE" {
			return s[fnStart:end]
		}
		return s[start:end]
	}
	start := end
	for start > 0 && isIdentByte(s[start-1]) {
		start--
	}
	return s[start:end]
}

func extractOperandAfter(s string, starIdx int) string {
	start := starIdx + 1
	for start < len(s) && isSpaceByte(s[start]) {
		start++
	}
	if start >= len(s) {
		return ""
	}
	if s[start] == '(' {
		end := findMatchingCloseParen(s, start)
		if end < 0 {
			return ""
		}
		return s[start : end+1]
	}
	end := start
	for end < len(s) && isIdentByte(s[end]) {
		end++
	}
	ident := s[start:end]
	after := end
	for after < len(s) && isSpaceByte(s[after]) {
		after++
	}
	if after < len(s) && s[after] == '(' && (strings.EqualFold(ident, "CAST") || strings.EqualFold(ident, "COALESCE")) {
		closeIdx := findMatchingCloseParen(s, after)
		if closeIdx >= 0 {
			return s[start : closeIdx+1]
		}
	}
	return ident
}

func classifyOperand(expr string) (isQty, isPrice bool) {
	cur := strings.TrimSpace(expr)
	for cur != "" {
		if loc := reCastSuffix.FindStringIndex(cur); loc != nil {
			cur = strings.TrimSpace(cur[:loc[0]])
			continue
		}
		if m := reCastFunc.FindStringSubmatch(cur); m != nil {
			cur = strings.TrimSpace(m[1])
			continue
		}
		if m := reCoalesceFunc.FindStringSubmatch(cur); m != nil {
			for _, arg := range splitTopLevelArgs(m[1]) {
				q, p := classifyOperand(arg)
				isQty = isQty || q
				isPrice = isPrice || p
			}
			return isQty, isPrice
		}
		if strings.HasPrefix(cur, "(") && strings.HasSuffix(cur, ")") && findMatchingCloseParen(cur, 0) == len(cur)-1 {
			cur = strings.TrimSpace(cur[1 : len(cur)-1])
			continue
		}
		break
	}
	return reQtyIdent.MatchString(cur), reUnitPriceIdent.MatchString(cur)
}

func splitTopLevelArgs(s string) []string {
	var args []string
	depth := 0
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				args = append(args, s[start:i])
				start = i + 1
			}
		}
	}
	args = append(args, s[start:])
	return args
}

func findMatchingOpenParen(s string, closeIdx int) int {
	depth := 0
	for i := closeIdx; i >= 0; i-- {
		switch s[i] {
		case ')':
			depth++
		case '(':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func findMatchingCloseParen(s string, openIdx int) int {
	depth := 0
	for i := openIdx; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func isSpaceByte(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r'
}

func isIdentByte(b byte) bool {
	return (b >= 'a' && b <= 'z') ||
		(b >= 'A' && b <= 'Z') ||
		(b >= '0' && b <= '9') ||
		b == '_' || b == '.' || b == '"'
}

func TestCheckMoneyViewOwnership(t *testing.T) {
	t.Run("catches_payment_voids_phrasings", func(t *testing.T) {
		phrasings := []struct {
			name string
			sql  string
		}{
			{"not_exists_select_1", `SELECT * FROM payments p WHERE NOT EXISTS (SELECT 1 FROM payment_voids pv WHERE pv.payment_id = p.id)`},
			{"not_exists_select_star", `SELECT * FROM payments p WHERE NOT EXISTS (SELECT * FROM payment_voids pv WHERE pv.payment_id = p.id)`},
			{"not_exists_select_col", `SELECT * FROM payments p WHERE NOT EXISTS (SELECT pv.id FROM payment_voids pv WHERE pv.payment_id = p.id)`},
			{"left_join_is_null", `SELECT p.* FROM payments p LEFT JOIN payment_voids pv ON pv.payment_id = p.id WHERE pv.id IS NULL`},
			{"not_in", `SELECT * FROM payments p WHERE p.id NOT IN (SELECT payment_id FROM payment_voids)`},
			{"comma_join", `SELECT * FROM payments p, payment_voids pv WHERE pv.payment_id = p.id`},
			{"block_comment", `SELECT * FROM /* hidden */ payment_voids`},
			{"schema_and_quoted", `SELECT * FROM public."payment_voids"`},
		}
		for _, tc := range phrasings {
			t.Run(tc.name, func(t *testing.T) {
				v := checkMoneyViewOwnership([]namedSQLQuery{{File: "test.sql", Name: "Q", SQL: tc.sql}}, nil)
				require.Len(t, v, 1)
				assert.Contains(t, v[0], "payment_voids")
			})
		}
	})

	t.Run("catches_refund_completions_phrasings", func(t *testing.T) {
		phrasings := []struct {
			name string
			sql  string
		}{
			{"inner_join", `SELECT * FROM refunds r JOIN refund_completions rc ON rc.refund_id = r.id`},
			{"left_join", `SELECT * FROM refunds r LEFT JOIN refund_completions rc ON rc.refund_id = r.id`},
			{"exists", `SELECT * FROM refunds r WHERE EXISTS (SELECT 1 FROM refund_completions rc WHERE rc.refund_id = r.id)`},
			{"in", `SELECT * FROM refunds r WHERE r.id IN (SELECT refund_id FROM refund_completions)`},
			{"comma_join", `SELECT * FROM refunds r, refund_completions rc WHERE rc.refund_id = r.id`},
			{"nested_block_comment", `SELECT * FROM /* outer /* inner */ still outer */ refund_completions`},
		}
		for _, tc := range phrasings {
			t.Run(tc.name, func(t *testing.T) {
				v := checkMoneyViewOwnership([]namedSQLQuery{{File: "test.sql", Name: "Q", SQL: tc.sql}}, nil)
				require.Len(t, v, 1)
				assert.Contains(t, v[0], "refund_completions")
			})
		}
	})

	t.Run("catches_preparation_cancellations_phrasings", func(t *testing.T) {
		phrasings := []struct {
			name string
			sql  string
		}{
			{"not_exists_select_1", `SELECT * FROM preparation_units pu WHERE NOT EXISTS (SELECT 1 FROM preparation_cancellations pc WHERE pc.preparation_unit_id = pu.id)`},
			{"not_exists_select_col", `SELECT * FROM preparation_units pu WHERE NOT EXISTS (SELECT pc.id FROM preparation_cancellations pc WHERE pc.preparation_unit_id = pu.id)`},
			{"left_join_is_null", `SELECT pu.* FROM preparation_units pu LEFT JOIN preparation_cancellations pc ON pc.preparation_unit_id = pu.id WHERE pc.id IS NULL`},
			{"not_in", `SELECT * FROM preparation_units pu WHERE pu.id NOT IN (SELECT preparation_unit_id FROM preparation_cancellations)`},
			{"comma_join", `SELECT * FROM preparation_units pu, preparation_cancellations pc WHERE pc.preparation_unit_id = pu.id`},
		}
		for _, tc := range phrasings {
			t.Run(tc.name, func(t *testing.T) {
				v := checkMoneyViewOwnership([]namedSQLQuery{{File: "test.sql", Name: "Q", SQL: tc.sql}}, nil)
				require.Len(t, v, 1)
				assert.Contains(t, v[0], "preparation_cancellations")
			})
		}
	})

	t.Run("catches_quantity_unit_price_multiplications", func(t *testing.T) {
		phrasings := []struct {
			name string
			sql  string
		}{
			{"plain", `SELECT SUM(ca.quantity * ci.unit_price_vnd) FROM charge_allocations ca`},
			{"reversed", `SELECT SUM(ci.unit_price_vnd * ca.quantity) FROM charge_allocations ca`},
			{"pg_cast_left", `SELECT SUM(ca.quantity::BIGINT * ci.unit_price_vnd) FROM charge_allocations ca`},
			{"pg_cast_both", `SELECT SUM(ci.unit_price_vnd::BIGINT * ca.quantity::numeric(10,0)) FROM charge_allocations ca`},
			{"sql_cast", `SELECT SUM(CAST(ca.quantity AS BIGINT) * CAST(ci.unit_price_vnd AS BIGINT)) FROM charge_allocations ca`},
			{"sql_cast_reversed", `SELECT SUM(CAST(ci.unit_price_vnd AS BIGINT) * CAST(ca.quantity AS BIGINT)) FROM charge_allocations ca`},
			{"parens_and_comments", `SELECT (ca.quantity /* a */) /* b */ * /* c */ (ci.unit_price_vnd)`},
			{"coalesce", `SELECT COALESCE(ca.quantity, 0) * ci.unit_price_vnd`},
			{"qty_alias", `SELECT qty * unit_price_vnd`},
		}
		for _, tc := range phrasings {
			t.Run(tc.name, func(t *testing.T) {
				v := checkMoneyViewOwnership([]namedSQLQuery{{File: "test.sql", Name: "Q", SQL: tc.sql}}, nil)
				require.Len(t, v, 1)
				assert.Contains(t, v[0], "quantity * unit_price_vnd")
			})
		}
	})

	t.Run("allows_views_comments_strings_and_column_aliases", func(t *testing.T) {
		queries := []namedSQLQuery{
			{File: "a.sql", Name: "UseViews", SQL: `SELECT * FROM valid_payments vp JOIN completed_refunds cr ON cr.check_id = vp.check_id JOIN check_financials cf ON cf.check_id = vp.check_id JOIN billable_preparation_units bpu ON true`},
			{File: "a.sql", Name: "CountAndCols", SQL: `SELECT COUNT(*), ca.quantity, ci.unit_price_vnd FROM charge_allocations ca JOIN committed_items ci ON ci.id = ca.committed_item_id`},
			{File: "a.sql", Name: "CommentedOut", SQL: `-- payment_voids\n/* refund_completions /* preparation_cancellations */ quantity * unit_price_vnd */ SELECT 1`},
			{File: "a.sql", Name: "StringLiteral", SQL: `SELECT 'payment_voids' AS kind, 'refund_completions -- not comment' AS note`},
			{File: "a.sql", Name: "AliasOnly", SQL: `SELECT 0::bigint AS payment_voids_count`},
			{File: "a.sql", Name: "AllowedException", SQL: `INSERT INTO payment_voids (payment_id) VALUES ($1)`},
		}
		allowlist := map[string]string{
			"AllowedException": "inserts a payment_voids fact row",
		}
		assert.Empty(t, checkMoneyViewOwnership(queries, allowlist))
	})

	t.Run("rejects_stale_unnecessary_blank_and_duplicate_allowlist_entries", func(t *testing.T) {
		queries := []namedSQLQuery{
			{File: "a.sql", Name: "CleanQuery", SQL: `SELECT * FROM valid_payments`},
			{File: "a.sql", Name: "BlankReason", SQL: `SELECT * FROM payment_voids`},
			{File: "a.sql", Name: "DupQuery", SQL: `SELECT 1`},
			{File: "b.sql", Name: "DupQuery", SQL: `SELECT 2`},
		}
		allowlist := map[string]string{
			"CleanQuery":  "no longer touches raw table",
			"BlankReason": "   ",
			"MissingOne":  "query was deleted",
		}
		v := checkMoneyViewOwnership(queries, allowlist)
		joined := strings.Join(v, "\n")
		assert.Contains(t, joined, "CleanQuery")
		assert.Contains(t, joined, "no longer needed")
		assert.Contains(t, joined, "BlankReason")
		assert.Contains(t, joined, "non-empty reason")
		assert.Contains(t, joined, "MissingOne")
		assert.Contains(t, joined, "no longer exists")
		assert.Contains(t, joined, "duplicate query name")
	})

	t.Run("parses_named_queries_without_stripping_name_headers", func(t *testing.T) {
		src := "-- header comment\n-- name: First :one\nSELECT * FROM valid_payments;\n-- name: Second :many\nSELECT * FROM payment_voids;\n"
		qs := splitNamedSQLQueries("x.sql", src)
		require.Len(t, qs, 2)
		assert.Equal(t, "First", qs[0].Name)
		assert.Equal(t, "Second", qs[1].Name)
	})
}
