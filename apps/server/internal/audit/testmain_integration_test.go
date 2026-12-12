//go:build integration

package audit_test

import (
	"database/sql"
	"os"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/testdb"
)

// auditTestDB is the single pool every Audit integration test shares, bound by
// TestMain before any test runs.
var auditTestDB *sql.DB

// TestMain provisions this package's isolated clone of the migrated test
// template and binds one shared pool for the whole package. The clone is
// already migrated, so tests never run migrations themselves.
func TestMain(m *testing.M) {
	os.Exit(testdb.Run(m, "audit", func(db *sql.DB) {
		auditTestDB = db
	}))
}
