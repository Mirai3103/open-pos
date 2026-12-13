package sales

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// sessionLockClause matches a row-lock clause that blocks FOR KEY SHARE:
// FOR UPDATE (with or without OF). FOR NO KEY UPDATE and the SHARE modes do
// not match.
var sessionLockClause = regexp.MustCompile(`(?i)\bFOR\s+UPDATE\b`)

// TestNoQueryLocksServiceSessionsForUpdate keeps ADR-073's lock rule: a
// Service Session row is locked FOR NO KEY UPDATE, never FOR UPDATE. Every
// Audit Event insert takes FOR KEY SHARE on the Session it resolves to (the
// audit_events.service_session_id reference), and so do inserts of checks,
// orders, drafts and table assignments; FOR UPDATE on the Session would block
// them behind the command holding it and can deadlock against KDS and audit
// writes.
//
// The check is per named sqlc statement: one that reads service_sessions and
// carries a FOR UPDATE clause fails, unless the clause is scoped with OF to
// aliases that are not the Session's.
func TestNoQueryLocksServiceSessionsForUpdate(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", "sql", "queries", "*.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no query files found under sql/queries")
	}
	sessionRef := regexp.MustCompile(`(?i)\b(?:FROM|JOIN)\s+service_sessions(?:\s+(?:AS\s+)?(\w+))?`)
	lockOf := regexp.MustCompile(`(?i)\bFOR\s+UPDATE\s+OF\s+([\w\s,]+)`)
	anyLock := regexp.MustCompile(`(?i)\bFOR\s+(?:NO\s+KEY\s+)?UPDATE\b`)
	sessionLocks := 0
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, stmt := range strings.Split(string(raw), "-- name: ")[1:] {
			name := strings.Fields(stmt)[0]
			code := stripSQLComments(stmt)
			refs := sessionRef.FindAllStringSubmatch(code, -1)
			if len(refs) == 0 || !anyLock.MatchString(code) {
				continue
			}
			sessionLocks++
			if !sessionLockClause.MatchString(code) {
				continue
			}
			sessionAliases := map[string]bool{"service_sessions": true}
			for _, ref := range refs {
				if alias := strings.ToLower(ref[1]); alias != "" && !isSQLKeyword(alias) {
					sessionAliases[alias] = true
				}
			}
			scoped := lockOf.FindAllStringSubmatch(code, -1)
			if len(scoped) == 0 {
				t.Errorf("%s %s: locks service_sessions FOR UPDATE; use FOR NO KEY UPDATE (ADR-073)", filepath.Base(file), name)
				continue
			}
			for _, of := range scoped {
				for _, alias := range strings.Split(of[1], ",") {
					if sessionAliases[strings.ToLower(strings.TrimSpace(alias))] {
						t.Errorf("%s %s: locks service_sessions FOR UPDATE OF %s; use FOR NO KEY UPDATE (ADR-073)",
							filepath.Base(file), name, strings.TrimSpace(alias))
					}
				}
			}
		}
	}
	// The Session lock queries (LockServiceSessionForUpdate and its siblings)
	// must be seen, or the parsing above has stopped finding them.
	if sessionLocks < 5 {
		t.Fatalf("found %d statements that lock service_sessions, want at least 5", sessionLocks)
	}
}

func stripSQLComments(stmt string) string {
	lines := strings.Split(stmt, "\n")[1:] // drop the "-- name:" line
	kept := lines[:0]
	for _, line := range lines {
		if i := strings.Index(line, "--"); i >= 0 {
			line = line[:i]
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}

func isSQLKeyword(word string) bool {
	switch word {
	case "where", "join", "left", "inner", "on", "for", "order", "group", "limit", "using", "set", "returning":
		return true
	}
	return false
}
