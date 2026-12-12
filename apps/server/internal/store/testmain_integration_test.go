//go:build integration

package store_test

import (
	"database/sql"
	"os"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/testdb"
)

var storeTestDB *sql.DB

func TestMain(m *testing.M) {
	os.Exit(testdb.Run(m, "store", func(db *sql.DB) { storeTestDB = db }))
}
