//go:build integration

package checkledger_test

import (
	"database/sql"
	"os"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/testdb"
)

var ledgerTestDB *sql.DB

func TestMain(m *testing.M) {
	os.Exit(testdb.Run(m, "checkledger", func(db *sql.DB) {
		ledgerTestDB = db
	}))
}
