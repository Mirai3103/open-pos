//go:build integration

package staff_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/Mirai3103/open-pos/apps/server/internal/staff"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func updateReq(name, code string, roles ...string) staff.UpdateStaffRequest {
	return staff.UpdateStaffRequest{
		RequestID: uuid.New(), DisplayName: name, LoginCode: code, Roles: roles, ManagerPin: managerPIN,
	}
}

func TestUpdateWritesBeforeAndAfter(t *testing.T) {
	q := sqlc.New(staffTestDB)
	s := staff.NewSlices(staffTestDB, q)
	manager, _ := seedStaff(t, q, managerPIN, auth.RoleManager)
	_, targetID := seedStaff(t, q, "1234", auth.RoleBarista)
	before, err := q.GetStaffByID(context.Background(), targetID)
	require.NoError(t, err)

	code := uniqueCode("MI")
	status, got, err := s.Update.Handle(context.Background(), manager, targetID,
		updateReq("Minh", strings.ToLower(code), auth.RoleCashier, auth.RoleBarista))
	require.NoError(t, err)
	assert.Equal(t, 200, status)
	assert.Equal(t, code, got.LoginCode)
	assert.Equal(t, []string{"BARISTA", "CASHIER"}, got.Roles)

	assert.Equal(t, 1, countEvents(t, staff.EventUpdated, manager.StaffID))
	details := lastEventDetails(t, staff.EventUpdated, manager.StaffID)
	assert.Equal(t, targetID.String(), details["staff_identity_id"])
	b := details["before"].(map[string]any)
	a := details["after"].(map[string]any)
	assert.Equal(t, before.LoginCode, b["login_code"])
	assert.Equal(t, before.DisplayName, b["display_name"])
	assert.Equal(t, []any{"BARISTA"}, b["roles"])
	assert.Equal(t, code, a["login_code"])
	assert.Equal(t, "Minh", a["display_name"])
	assert.Equal(t, []any{"BARISTA", "CASHIER"}, a["roles"])
	assertNoPinStored(t, managerPIN)
}

func TestUpdateNoChangeWritesNoEvent(t *testing.T) {
	q := sqlc.New(staffTestDB)
	s := staff.NewSlices(staffTestDB, q)
	manager, _ := seedStaff(t, q, managerPIN, auth.RoleManager)
	_, targetID := seedStaff(t, q, "1234", auth.RoleBarista)
	current, err := q.GetStaffByID(context.Background(), targetID)
	require.NoError(t, err)

	status, got, err := s.Update.Handle(context.Background(), manager, targetID,
		updateReq(current.DisplayName, current.LoginCode, auth.RoleBarista))
	require.NoError(t, err)
	assert.Equal(t, 200, status)
	assert.Equal(t, current.DisplayName, got.DisplayName)
	assert.Equal(t, []string{"BARISTA"}, got.Roles)
	assert.Equal(t, 0, countEvents(t, staff.EventUpdated, manager.StaffID))
}

// Review Focus 1: a Manager edits their own account.
func TestUpdateSelf(t *testing.T) {
	q := sqlc.New(staffTestDB)
	s := staff.NewSlices(staffTestDB, q)
	manager, managerID := seedStaff(t, q, managerPIN, auth.RoleManager)
	current, err := q.GetStaffByID(context.Background(), managerID)
	require.NoError(t, err)

	_, got, err := s.Update.Handle(context.Background(), manager, managerID,
		updateReq("Quản lý mới", current.LoginCode, auth.RoleManager))
	require.NoError(t, err)
	assert.Equal(t, "Quản lý mới", got.DisplayName)

	assert.Equal(t, 1, countEvents(t, staff.EventUpdated, manager.StaffID))
	details := lastEventDetails(t, staff.EventUpdated, manager.StaffID)
	assert.Equal(t, managerID.String(), details["staff_identity_id"])
}

// Review Focus 1: the last enabled Manager cannot drop their own role.
func TestUpdateLastManagerCannotDropRole(t *testing.T) {
	q := sqlc.New(staffTestDB)
	s := staff.NewSlices(staffTestDB, q)
	manager, managerID := seedStaff(t, q, managerPIN, auth.RoleManager)
	onlyEnabledManager(t, managerID)
	current, err := q.GetStaffByID(context.Background(), managerID)
	require.NoError(t, err)

	_, _, err = s.Update.Handle(context.Background(), manager, managerID,
		updateReq(current.DisplayName, current.LoginCode, auth.RoleCashier))
	require.Error(t, err)
	assert.True(t, errors.Is(err, response.ErrManagerInvariant), "got %v", err)
	assert.Equal(t, 0, countEvents(t, staff.EventUpdated, manager.StaffID))

	roles, err := q.GetStaffRoles(context.Background(), managerID)
	require.NoError(t, err)
	assert.Equal(t, []string{"MANAGER"}, roles)
}

// Review Focus 5: an unknown target is a 404 and writes no event.
func TestUpdateUnknownTarget(t *testing.T) {
	q := sqlc.New(staffTestDB)
	s := staff.NewSlices(staffTestDB, q)
	manager, _ := seedStaff(t, q, managerPIN, auth.RoleManager)

	_, _, err := s.Update.Handle(context.Background(), manager, uuid.New(),
		updateReq("Ai Đó", uniqueCode("XX"), auth.RoleCashier))
	require.Error(t, err)
	assert.True(t, errors.Is(err, response.ErrNotFound), "got %v", err)
	assert.Equal(t, 0, countEvents(t, staff.EventUpdated, manager.StaffID))
}

func TestUpdateWrongPinCommitsDenial(t *testing.T) {
	q := sqlc.New(staffTestDB)
	s := staff.NewSlices(staffTestDB, q)
	manager, _ := seedStaff(t, q, managerPIN, auth.RoleManager)
	_, targetID := seedStaff(t, q, "1234", auth.RoleBarista)
	before, err := q.GetStaffByID(context.Background(), targetID)
	require.NoError(t, err)

	req := updateReq("Đổi Tên", uniqueCode("MI"), auth.RoleCashier)
	req.ManagerPin = "9999"
	_, _, err = s.Update.Handle(context.Background(), manager, targetID, req)
	require.Error(t, err)
	assert.True(t, errors.Is(err, staff.ErrInvalidManagerPIN), "got %v", err)

	assert.Equal(t, 1, countEvents(t, staff.EventAuthorizationDenied, manager.StaffID))
	assert.Equal(t, staff.OpUpdate, lastEventDetails(t, staff.EventAuthorizationDenied, manager.StaffID)["operation"])
	after, err := q.GetStaffByID(context.Background(), targetID)
	require.NoError(t, err)
	assert.Equal(t, before.DisplayName, after.DisplayName)
	assert.Equal(t, before.LoginCode, after.LoginCode)
}

func TestUpdateDuplicateLoginCode(t *testing.T) {
	q := sqlc.New(staffTestDB)
	s := staff.NewSlices(staffTestDB, q)
	manager, _ := seedStaff(t, q, managerPIN, auth.RoleManager)
	_, targetID := seedStaff(t, q, "1234", auth.RoleBarista)
	_, otherID := seedStaff(t, q, "1234", auth.RoleCashier)
	other, err := q.GetStaffByID(context.Background(), otherID)
	require.NoError(t, err)

	_, _, err = s.Update.Handle(context.Background(), manager, targetID,
		updateReq("Trùng Mã", other.LoginCode, auth.RoleBarista))
	require.Error(t, err)
	assert.True(t, errors.Is(err, response.ErrConflict), "got %v", err)
	assert.Equal(t, 0, countEvents(t, staff.EventUpdated, manager.StaffID))
}
