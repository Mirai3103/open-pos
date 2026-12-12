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

func rolesReq(roles ...string) staff.ReplaceStaffRolesRequest {
	return staff.ReplaceStaffRolesRequest{RequestID: uuid.New(), Roles: roles, ManagerPin: managerPIN}
}

func TestReplaceRolesAudits(t *testing.T) {
	q := sqlc.New(staffTestDB)
	s := staff.NewSlices(staffTestDB, q)
	manager, _ := seedStaff(t, q, managerPIN, auth.RoleManager)
	_, targetID := seedStaff(t, q, "1234", auth.RoleBarista)

	status, got, err := s.ReplaceRoles.Handle(context.Background(), manager, targetID, rolesReq(auth.RoleCashier))
	require.NoError(t, err)
	assert.Equal(t, 200, status)
	assert.Equal(t, []string{"CASHIER"}, got.Roles)

	assert.Equal(t, 1, countEvents(t, staff.EventRolesReplaced, manager.StaffID))
	details := lastEventDetails(t, staff.EventRolesReplaced, manager.StaffID)
	assert.Equal(t, targetID.String(), details["staff_identity_id"])
	assert.Equal(t, []any{"BARISTA"}, details["before_roles"])
	assert.Equal(t, []any{"CASHIER"}, details["after_roles"])
	assertNoPinStored(t, managerPIN)
}

// Review Focus 3: unsorted or duplicated roles are stored sorted and
// de-duplicated, and the same set in another order is a no-op.
func TestReplaceRolesNormalizesAndNoOps(t *testing.T) {
	q := sqlc.New(staffTestDB)
	s := staff.NewSlices(staffTestDB, q)
	manager, _ := seedStaff(t, q, managerPIN, auth.RoleManager)
	_, targetID := seedStaff(t, q, "1234", auth.RoleManager)

	_, got, err := s.ReplaceRoles.Handle(context.Background(), manager, targetID,
		rolesReq(auth.RoleCashier, auth.RoleBarista, auth.RoleCashier))
	require.NoError(t, err)
	assert.Equal(t, []string{"BARISTA", "CASHIER"}, got.Roles)
	stored, err := q.GetStaffRoles(context.Background(), targetID)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"BARISTA", "CASHIER"}, stored)
	assert.Equal(t, []any{"BARISTA", "CASHIER"},
		lastEventDetails(t, staff.EventRolesReplaced, manager.StaffID)["after_roles"])
	assert.Equal(t, 1, countEvents(t, staff.EventRolesReplaced, manager.StaffID))

	status, again, err := s.ReplaceRoles.Handle(context.Background(), manager, targetID,
		rolesReq(auth.RoleBarista, auth.RoleCashier))
	require.NoError(t, err)
	assert.Equal(t, 200, status)
	assert.Equal(t, []string{"BARISTA", "CASHIER"}, again.Roles)
	assert.Equal(t, 1, countEvents(t, staff.EventRolesReplaced, manager.StaffID))
}

func TestReplaceRolesLastManager(t *testing.T) {
	q := sqlc.New(staffTestDB)
	s := staff.NewSlices(staffTestDB, q)
	manager, managerID := seedStaff(t, q, managerPIN, auth.RoleManager)
	onlyEnabledManager(t, managerID)

	_, _, err := s.ReplaceRoles.Handle(context.Background(), manager, managerID, rolesReq(auth.RoleCashier))
	require.Error(t, err)
	assert.True(t, errors.Is(err, response.ErrManagerInvariant), "got %v", err)
	assert.Equal(t, 0, countEvents(t, staff.EventRolesReplaced, manager.StaffID))
	roles, err := q.GetStaffRoles(context.Background(), managerID)
	require.NoError(t, err)
	assert.Equal(t, []string{"MANAGER"}, roles)
}

func TestReplaceRolesUnknownTargetAndWrongPin(t *testing.T) {
	q := sqlc.New(staffTestDB)
	s := staff.NewSlices(staffTestDB, q)
	manager, _ := seedStaff(t, q, managerPIN, auth.RoleManager)

	_, _, err := s.ReplaceRoles.Handle(context.Background(), manager, uuid.New(), rolesReq(auth.RoleCashier))
	require.Error(t, err)
	assert.True(t, errors.Is(err, response.ErrNotFound), "got %v", err)

	_, targetID := seedStaff(t, q, "1234", auth.RoleBarista)
	bad := rolesReq(auth.RoleCashier)
	bad.ManagerPin = "9999"
	_, _, err = s.ReplaceRoles.Handle(context.Background(), manager, targetID, bad)
	require.Error(t, err)
	assert.True(t, errors.Is(err, staff.ErrInvalidManagerPIN), "got %v", err)
	assert.Equal(t, staff.OpReplaceRoles, lastEventDetails(t, staff.EventAuthorizationDenied, manager.StaffID)["operation"])
	assert.Equal(t, 0, countEvents(t, staff.EventRolesReplaced, manager.StaffID))
	roles, err := q.GetStaffRoles(context.Background(), targetID)
	require.NoError(t, err)
	assert.Equal(t, []string{"BARISTA"}, roles)
}
