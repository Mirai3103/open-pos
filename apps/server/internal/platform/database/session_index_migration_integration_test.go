//go:build integration

package database_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The UNIQUE constraint already indexes token_hash, so a second index on it
// only adds write cost to every sign-in and session update.
func TestMigration000029LeavesOneSessionTokenIndex(t *testing.T) {
	rows, err := databaseTestDB.QueryContext(context.Background(), `
		SELECT indexname
		FROM pg_indexes
		WHERE schemaname = 'public'
		  AND tablename = 'staff_access_sessions'
		  AND indexdef LIKE '%(token_hash%'
		ORDER BY indexname`)
	require.NoError(t, err)
	defer rows.Close()

	var names []string
	for rows.Next() {
		var name string
		require.NoError(t, rows.Scan(&name))
		names = append(names, name)
	}
	require.NoError(t, rows.Err())
	assert.Equal(t, []string{"staff_access_sessions_token_hash_key"}, names)
}
