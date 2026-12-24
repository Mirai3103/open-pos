//go:build integration

package database_test

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A change signal makes every terminal refetch at once. The connections that
// burst opens must stay pooled for the next one.
func TestOpenKeepsBurstConnectionsIdle(t *testing.T) {
	ctx := context.Background()
	var name string
	require.NoError(t, databaseTestDB.QueryRowContext(ctx, "SELECT current_database()").Scan(&name))
	dsn, err := url.Parse(os.Getenv("TEST_DATABASE_URL"))
	require.NoError(t, err)
	dsn.Path = "/" + name

	db, err := database.Open(ctx, dsn.String())
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, db.Close()) })

	const burst = 12
	conns := make([]*sql.Conn, burst)
	for i := range conns {
		conns[i], err = db.Conn(ctx)
		require.NoError(t, err)
	}
	for _, conn := range conns {
		require.NoError(t, conn.Close())
	}

	assert.Equal(t, burst, db.Stats().Idle)
	assert.Zero(t, db.Stats().MaxIdleClosed, "connections closed only to be reopened")
}
