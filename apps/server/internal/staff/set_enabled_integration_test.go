//go:build integration

package staff_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/Mirai3103/open-pos/apps/server/internal/staff"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func enabledReq(expected, enabled bool) staff.SetStaffEnabledRequest {
	return staff.SetStaffEnabledRequest{
		RequestID: uuid.New(), ExpectedEnabled: expected, Enabled: enabled, ManagerPin: managerPIN,
	}
}

func sessionRevoked(t *testing.T, sessionID uuid.UUID) bool {
	t.Helper()
	var revoked bool
	require.NoError(t, staffTestDB.QueryRow(
		`SELECT revoked_at IS NOT NULL FROM staff_access_sessions WHERE id = $1`, sessionID).Scan(&revoked))
	return revoked
}

func TestDisableRevokesSessionsAndAudits(t *testing.T) {
	q := sqlc.New(staffTestDB)
	s := staff.NewSlices(staffTestDB, q)
	manager, _ := seedStaff(t, q, managerPIN, auth.RoleManager)
	barista, baristaID := seedStaff(t, q, "1234", auth.RoleBarista)
	require.False(t, sessionRevoked(t, barista.SessionID))

	status, got, err := s.SetEnabled.Handle(context.Background(), manager, baristaID, enabledReq(true, false))
	require.NoError(t, err)
	assert.Equal(t, 200, status)
	assert.False(t, got.Enabled)

	assert.Equal(t, 1, countEvents(t, staff.EventDisabled, manager.StaffID))
	assert.Equal(t, baristaID.String(), lastEventDetails(t, staff.EventDisabled, manager.StaffID)["staff_identity_id"])
	assert.True(t, sessionRevoked(t, barista.SessionID))
	assertNoPinStored(t, managerPIN)
}

func TestEnableAudits(t *testing.T) {
	q := sqlc.New(staffTestDB)
	s := staff.NewSlices(staffTestDB, q)
	manager, _ := seedStaff(t, q, managerPIN, auth.RoleManager)
	_, baristaID := seedStaff(t, q, "1234", auth.RoleBarista)

	_, _, err := s.SetEnabled.Handle(context.Background(), manager, baristaID, enabledReq(true, false))
	require.NoError(t, err)
	_, got, err := s.SetEnabled.Handle(context.Background(), manager, baristaID, enabledReq(false, true))
	require.NoError(t, err)
	assert.True(t, got.Enabled)

	assert.Equal(t, 1, countEvents(t, staff.EventEnabled, manager.StaffID))
	assert.Equal(t, 1, countEvents(t, staff.EventDisabled, manager.StaffID))
}

// Review Focus 4: a stale screen disabling an already-disabled account.
func TestDisableWithStaleExpected(t *testing.T) {
	q := sqlc.New(staffTestDB)
	s := staff.NewSlices(staffTestDB, q)
	manager, _ := seedStaff(t, q, managerPIN, auth.RoleManager)
	_, baristaID := seedStaff(t, q, "1234", auth.RoleBarista)
	_, err := staffTestDB.Exec(`UPDATE staff_identities SET enabled = false WHERE id = $1`, baristaID)
	require.NoError(t, err)

	_, _, err = s.SetEnabled.Handle(context.Background(), manager, baristaID, enabledReq(true, false))
	require.Error(t, err)
	assert.True(t, errors.Is(err, response.ErrConflict), "got %v", err)
	assert.Equal(t, 0, countEvents(t, staff.EventDisabled, manager.StaffID))
}

func TestDisableLastManager(t *testing.T) {
	q := sqlc.New(staffTestDB)
	s := staff.NewSlices(staffTestDB, q)
	manager, managerID := seedStaff(t, q, managerPIN, auth.RoleManager)
	onlyEnabledManager(t, managerID)

	_, _, err := s.SetEnabled.Handle(context.Background(), manager, managerID, enabledReq(true, false))
	require.Error(t, err)
	assert.True(t, errors.Is(err, response.ErrManagerInvariant), "got %v", err)
	assert.Equal(t, 0, countEvents(t, staff.EventDisabled, manager.StaffID))
	assert.False(t, sessionRevoked(t, manager.SessionID))
}

func TestSetEnabledSameStateRejected(t *testing.T) {
	q := sqlc.New(staffTestDB)
	s := staff.NewSlices(staffTestDB, q)
	manager, _ := seedStaff(t, q, managerPIN, auth.RoleManager)
	_, baristaID := seedStaff(t, q, "1234", auth.RoleBarista)

	_, _, err := s.SetEnabled.Handle(context.Background(), manager, baristaID, enabledReq(true, true))
	require.Error(t, err)
	assert.True(t, errors.Is(err, response.ErrInvalid), "got %v", err)
	assert.Equal(t, 0, countEvents(t, staff.EventEnabled, manager.StaffID))
	assert.Equal(t, 0, countEvents(t, staff.EventDisabled, manager.StaffID))
	assert.Equal(t, 0, countEvents(t, staff.EventAuthorizationDenied, manager.StaffID))
}

func TestSetEnabledWrongPinAndUnknownTarget(t *testing.T) {
	q := sqlc.New(staffTestDB)
	s := staff.NewSlices(staffTestDB, q)
	manager, _ := seedStaff(t, q, managerPIN, auth.RoleManager)
	_, baristaID := seedStaff(t, q, "1234", auth.RoleBarista)

	bad := enabledReq(true, false)
	bad.ManagerPin = "9999"
	_, _, err := s.SetEnabled.Handle(context.Background(), manager, baristaID, bad)
	require.Error(t, err)
	assert.True(t, errors.Is(err, staff.ErrInvalidManagerPIN), "got %v", err)
	assert.Equal(t, staff.OpSetEnabled, lastEventDetails(t, staff.EventAuthorizationDenied, manager.StaffID)["operation"])
	row, err := q.GetStaffByID(context.Background(), baristaID)
	require.NoError(t, err)
	assert.True(t, row.Enabled)

	_, _, err = s.SetEnabled.Handle(context.Background(), manager, uuid.New(), enabledReq(true, false))
	require.Error(t, err)
	assert.True(t, errors.Is(err, response.ErrNotFound), "got %v", err)
	assert.Equal(t, 0, countEvents(t, staff.EventDisabled, manager.StaffID))
}
