//go:build integration

package discount_test

import (
	"database/sql"
	"os"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/testdb"
)

var discountTestDB *sql.DB

func TestMain(m *testing.M) {
	os.Exit(testdb.Run(m, "discount", func(db *sql.DB) {
		discountTestDB = db
	}))
}
