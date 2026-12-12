//go:build integration

package database_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Before BA-6 the staff commands hashed their whole request body, Manager PIN
// included, into idempotency_keys.request_hash. An unsalted SHA-256 over a 4 to
// 8 digit PIN is brute-forceable, so migration 000022 overwrites those legacy
// hashes. Other slices' rows are credential-free and must stay.
func TestMigration000022ScrubsLegacyStaffRequestHashes(t *testing.T) {
	db := databaseTestDB
	ctx := context.Background()

	sqlText, err := os.ReadFile("migrations/000022_scrub_legacy_staff_request_hashes.sql")
	require.NoError(t, err)

	var actorID uuid.UUID
	code := "M" + strings.ReplaceAll(uuid.NewString(), "-", "")[:20]
	require.NoError(t, db.QueryRowContext(ctx,
		`INSERT INTO staff_identities (display_name, login_code, pin_hash, enabled)
		 VALUES ('Scrub Test', $1, '', true) RETURNING id`, code).Scan(&actorID))
	t.Cleanup(func() {
		_, _ = db.ExecContext(ctx, `DELETE FROM staff_identities WHERE id = $1`, actorID)
	})

	legacy := strings.Repeat("ab", 32)
	actions := []string{
		"staff.create", "staff.update", "staff.set_enabled", "staff.replace_roles", "staff.reset_pin", "shift.open",
	}
	keys := map[string]uuid.UUID{}
	for _, action := range actions {
		key := uuid.New()
		keys[action] = key
		_, err := db.ExecContext(ctx,
			`INSERT INTO idempotency_keys (key, actor_id, action, request_hash, response_code, response_body)
			 VALUES ($1, $2, $3, $4, 200, '{}')`, key, actorID, action, legacy)
		require.NoError(t, err)
	}

	_, err = db.ExecContext(ctx, string(sqlText))
	require.NoError(t, err)

	for _, action := range actions {
		var hash string
		require.NoError(t, db.QueryRowContext(ctx,
			`SELECT request_hash FROM idempotency_keys WHERE actor_id = $1 AND key = $2`,
			actorID, keys[action]).Scan(&hash))
		if action == "shift.open" {
			assert.Equal(t, legacy, hash, "non-staff rows must be left alone")
		} else {
			assert.NotEqual(t, legacy, hash, "%s must lose its legacy hash", action)
			assert.Len(t, hash, len("scrubbed-ba6"))
		}
	}
}
