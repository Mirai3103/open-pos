//go:build integration

package staff_test

import (
	"database/sql"
	"os"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/testdb"
)

// staffTestDB is the pool every staff integration test shares, bound by
// TestMain to this package's own clone of the migrated test template.
var staffTestDB *sql.DB

func TestMain(m *testing.M) {
	os.Exit(testdb.Run(m, "staff", func(db *sql.DB) { staffTestDB = db }))
}
