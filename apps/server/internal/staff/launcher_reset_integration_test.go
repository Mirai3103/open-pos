//go:build integration

package staff_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/staff"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	launcherOldPIN = "736154"
	launcherNewPIN = "482915"
)

// launcherResetEvents returns the details of the reset events about id, and
// fails if one of them names an actor or a session.
func launcherResetEvents(t *testing.T, id uuid.UUID) []string {
	t.Helper()
	rows, err := staffTestDB.Query(
		`SELECT actor_id, session_id, details FROM audit_events
		 WHERE event_type = $1 AND details->>'staff_identity_id' = $2`,
		staff.EventPinReset, id.String())
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()

	var events []string
	for rows.Next() {
		var actor, session uuid.NullUUID
		var details []byte
		require.NoError(t, rows.Scan(&actor, &session, &details))
		assert.False(t, actor.Valid, "a launcher reset has no actor")
		assert.False(t, session.Valid, "a launcher reset has no session")
		events = append(events, string(details))
	}
	require.NoError(t, rows.Err())
	return events
}

func TestResetManagerPIN(t *testing.T) {
	ctx := context.Background()
	q := sqlc.New(staffTestDB)
	manager, managerID := seedStaff(t, q, launcherOldPIN, auth.RoleManager)
	bystander, _ := seedStaff(t, q, "1234", auth.RoleManager)

	require.NoError(t, staff.ResetManagerPIN(ctx, staffTestDB, managerID, launcherNewPIN))

	row, err := q.GetStaffByID(ctx, managerID)
	require.NoError(t, err)
	assert.True(t, auth.VerifyPin(row.PinHash, launcherNewPIN))
	assert.False(t, auth.VerifyPin(row.PinHash, launcherOldPIN))
	assert.True(t, sessionRevoked(t, manager.SessionID))
	assert.False(t, sessionRevoked(t, bystander.SessionID))

	events := launcherResetEvents(t, managerID)
	require.Len(t, events, 1)
	var details map[string]any
	require.NoError(t, json.Unmarshal([]byte(events[0]), &details))
	assert.Equal(t, map[string]any{"staff_identity_id": managerID.String(), "source": "launcher"}, details)
	assert.NotContains(t, events[0], launcherNewPIN)
}

func TestResetManagerPINRejects(t *testing.T) {
	ctx := context.Background()
	q := sqlc.New(staffTestDB)
	_, cashierID := seedStaff(t, q, launcherOldPIN, auth.RoleCashier)
	_, disabledID := seedStaff(t, q, launcherOldPIN, auth.RoleManager)
	require.NoError(t, q.DisableIdentity(ctx, sqlc.DisableIdentityParams{ID: disabledID, Enabled: false}))
	manager, managerID := seedStaff(t, q, launcherOldPIN, auth.RoleManager)

	unchanged := func(t *testing.T, id uuid.UUID) {
		t.Helper()
		row, err := q.GetStaffByID(ctx, id)
		require.NoError(t, err)
		assert.True(t, auth.VerifyPin(row.PinHash, launcherOldPIN))
		assert.Empty(t, launcherResetEvents(t, id))
	}

	for name, id := range map[string]uuid.UUID{"cashier": cashierID, "disabled manager": disabledID} {
		t.Run(name, func(t *testing.T) {
			err := staff.ResetManagerPIN(ctx, staffTestDB, id, launcherNewPIN)
			require.ErrorIs(t, err, staff.ErrNotEnabledManager)
			unchanged(t, id)
		})
	}
	t.Run("unknown id", func(t *testing.T) {
		unknown := uuid.New()
		require.ErrorIs(t, staff.ResetManagerPIN(ctx, staffTestDB, unknown, launcherNewPIN), staff.ErrNotEnabledManager)
		assert.Empty(t, launcherResetEvents(t, unknown))
	})
	t.Run("malformed PIN", func(t *testing.T) {
		require.Error(t, staff.ResetManagerPIN(ctx, staffTestDB, managerID, "12a4"))
		unchanged(t, managerID)
		assert.False(t, sessionRevoked(t, manager.SessionID))
	})
}

func TestListManagers(t *testing.T) {
	ctx := context.Background()
	q := sqlc.New(staffTestDB)
	_, firstID := seedStaff(t, q, "1234", auth.RoleManager)
	_, secondID := seedStaff(t, q, "1234", auth.RoleManager, auth.RoleCashier)
	_, cashierID := seedStaff(t, q, "1234", auth.RoleCashier)
	_, disabledID := seedStaff(t, q, "1234", auth.RoleManager)
	require.NoError(t, q.DisableIdentity(ctx, sqlc.DisableIdentityParams{ID: disabledID, Enabled: false}))
	// "!" sorts before every "Staff Test ..." name, so the order is known.
	_, err := staffTestDB.Exec(`UPDATE staff_identities SET display_name = '!B' WHERE id = $1`, firstID)
	require.NoError(t, err)
	_, err = staffTestDB.Exec(`UPDATE staff_identities SET display_name = '!A' WHERE id = $1`, secondID)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = staffTestDB.Exec(`UPDATE staff_identities SET display_name = 'Staff Test ' || login_code
			WHERE id IN ($1, $2)`, firstID, secondID)
	})

	managers, err := staff.ListManagers(ctx, staffTestDB)
	require.NoError(t, err)

	require.GreaterOrEqual(t, len(managers), 2)
	assert.Equal(t, secondID, managers[0].ID)
	assert.Equal(t, "!A", managers[0].DisplayName)
	assert.NotEmpty(t, managers[0].LoginCode)
	assert.Equal(t, firstID, managers[1].ID)
	for _, m := range managers {
		assert.NotEqual(t, cashierID, m.ID)
		assert.NotEqual(t, disabledID, m.ID)
	}
}
