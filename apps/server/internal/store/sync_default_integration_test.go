//go:build integration

package store_test

import (
	"context"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/store"
	"github.com/stretchr/testify/require"
)

func TestSyncDefaultProfile(t *testing.T) {
	ctx := context.Background()

	restorePristineProfile := func() {
		_, err := storeTestDB.ExecContext(ctx,
			`UPDATE store_profile
			 SET store_name = 'The MAY Coffee',
			     transfer_prefix = 'MAY',
			     updated_by_staff_identity_id = NULL
			 WHERE id = 1`)
		require.NoError(t, err)
	}

	restorePristineProfile()
	t.Cleanup(restorePristineProfile)

	// Fresh migrated row has updated_by_staff_identity_id = NULL -> updated.
	err := store.SyncDefaultProfile(ctx, storeTestDB, "Sun Coffee", "SUN")
	require.NoError(t, err)

	var name, prefix string
	err = storeTestDB.QueryRowContext(ctx,
		`SELECT store_name, transfer_prefix FROM store_profile WHERE id = 1`).
		Scan(&name, &prefix)
	require.NoError(t, err)
	require.Equal(t, "Sun Coffee", name)
	require.Equal(t, "SUN", prefix)

	// Once a staff member updates store_profile, startup sync must NOT overwrite it.
	manager := seedActor(t, sqlc.New(storeTestDB), auth.RoleManager)
	_, err = storeTestDB.ExecContext(ctx,
		`UPDATE store_profile
		 SET store_name = 'Custom Cafe',
		     transfer_prefix = 'CST',
		     updated_by_staff_identity_id = $1
		 WHERE id = 1`,
		manager.StaffID)
	require.NoError(t, err)

	err = store.SyncDefaultProfile(ctx, storeTestDB, "Another Brand", "OTH")
	require.NoError(t, err)

	err = storeTestDB.QueryRowContext(ctx,
		`SELECT store_name, transfer_prefix FROM store_profile WHERE id = 1`).
		Scan(&name, &prefix)
	require.NoError(t, err)
	require.Equal(t, "Custom Cafe", name)
	require.Equal(t, "CST", prefix)
}
