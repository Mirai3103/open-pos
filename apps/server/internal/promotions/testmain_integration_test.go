//go:build integration

package promotions_test

import (
	"database/sql"
	"os"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/testdb"
)

var promotionsTestDB *sql.DB

func TestMain(m *testing.M) {
	os.Exit(testdb.Run(m, "promotions", func(db *sql.DB) { promotionsTestDB = db }))
}
