//go:build integration

package database_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMigration000028UsesUUIDv7Defaults(t *testing.T) {
	db := databaseTestDB
	ctx := context.Background()

	rows, err := db.QueryContext(ctx, `
		SELECT c.table_name, COALESCE(c.column_default, '')
		FROM information_schema.columns c
		JOIN information_schema.tables t
		  ON t.table_schema = c.table_schema
		 AND t.table_name = c.table_name
		WHERE c.table_schema = 'public'
		  AND t.table_type = 'BASE TABLE'
		  AND c.column_name = 'id'
		  AND c.data_type = 'uuid'
		ORDER BY c.table_name
	`)
	require.NoError(t, err)
	defer rows.Close()

	checked := 0
	for rows.Next() {
		var tableName, colDefault string
		require.NoError(t, rows.Scan(&tableName, &colDefault))
		checked++
		assert.Contains(t, colDefault, "uuidv7()", "table %s.id should default to uuidv7()", tableName)
	}
	require.NoError(t, rows.Err())
	require.Equal(t, 60, checked, "expected all 60 UUID id tables to be verified")

	var insertedID uuid.UUID
	code := "V7" + strings.ReplaceAll(uuid.NewString(), "-", "")[:20]
	require.NoError(t, db.QueryRowContext(ctx,
		`INSERT INTO staff_identities (display_name, login_code, pin_hash, enabled)
		 VALUES ('UUIDv7 Check', $1, '', true) RETURNING id`, code).Scan(&insertedID))
	t.Cleanup(func() {
		_, _ = db.ExecContext(ctx, `DELETE FROM staff_identities WHERE id = $1`, insertedID)
	})

	assert.Equal(t, uuid.Version(7), insertedID.Version())
	assert.Equal(t, uuid.RFC4122, insertedID.Variant())
}
