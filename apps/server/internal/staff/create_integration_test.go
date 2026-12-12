//go:build integration

package staff_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/Mirai3103/open-pos/apps/server/internal/staff"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	managerPIN  = "97531864"
	newStaffPIN = "86420357"
)

// uniqueCode returns a login code no other test in this shared database uses.
func uniqueCode(prefix string) string {
	return strings.ToUpper(prefix + strings.ReplaceAll(uuid.NewString(), "-", "")[:12])
}

func createReq(code string, roles ...string) staff.CreateStaffRequest {
	return staff.CreateStaffRequest{
		RequestID: uuid.New(), DisplayName: "Pha Chế", LoginCode: code,
		Enabled: true, Roles: roles, Pin: newStaffPIN, ManagerPin: managerPIN,
	}
}

func countIdempotencyRows(t *testing.T, requestID uuid.UUID) int {
	t.Helper()
	var n int
	require.NoError(t, staffTestDB.QueryRow(
		`SELECT count(*) FROM idempotency_keys WHERE key = $1`, requestID).Scan(&n))
	return n
}

func countIdentitiesWithCode(t *testing.T, code string) int {
	t.Helper()
	var n int
	require.NoError(t, staffTestDB.QueryRow(
		`SELECT count(*) FROM staff_identities WHERE login_code = $1`, code).Scan(&n))
	return n
}

func TestCreateWritesOneEvent(t *testing.T) {
	q := sqlc.New(staffTestDB)
	s := staff.NewSlices(staffTestDB, q)
	manager, _ := seedStaff(t, q, managerPIN, auth.RoleManager)

	code := uniqueCode("ba")
	status, got, err := s.Create.Handle(context.Background(), manager,
		createReq(strings.ToLower(code), auth.RoleBarista))
	require.NoError(t, err)
	assert.Equal(t, 201, status)
	assert.Equal(t, code, got.LoginCode)

	assert.Equal(t, 1, countEvents(t, staff.EventCreated, manager.StaffID))
	details := lastEventDetails(t, staff.EventCreated, manager.StaffID)
	assert.Equal(t, got.ID.String(), details["staff_identity_id"])
	assert.Equal(t, code, details["login_code"])
	assert.Equal(t, []any{"BARISTA"}, details["roles"])
	assert.Equal(t, true, details["enabled"])
	for _, forbidden := range []string{"pin", "manager_pin", "pin_hash"} {
		assert.NotContains(t, details, forbidden)
	}

	var sessionID uuid.UUID
	require.NoError(t, staffTestDB.QueryRow(
		`SELECT session_id FROM audit_events WHERE event_type = $1 AND actor_id = $2`,
		staff.EventCreated, manager.StaffID).Scan(&sessionID))
	assert.Equal(t, manager.SessionID, sessionID)

	assertNoPinStored(t, newStaffPIN)
	assertNoPinStored(t, managerPIN)
}

func TestCreateWrongPinCommitsDenial(t *testing.T) {
	q := sqlc.New(staffTestDB)
	s := staff.NewSlices(staffTestDB, q)
	manager, _ := seedStaff(t, q, managerPIN, auth.RoleManager)

	code := uniqueCode("BA")
	req := createReq(code, auth.RoleBarista)
	req.ManagerPin = "9999"
	_, _, err := s.Create.Handle(context.Background(), manager, req)
	require.Error(t, err)
	assert.True(t, errors.Is(err, staff.ErrInvalidManagerPIN), "got %v", err)

	assert.Equal(t, 1, countEvents(t, staff.EventAuthorizationDenied, manager.StaffID))
	assert.Equal(t, staff.OpCreate, lastEventDetails(t, staff.EventAuthorizationDenied, manager.StaffID)["operation"])
	assert.Equal(t, 0, countEvents(t, staff.EventCreated, manager.StaffID))
	assert.Equal(t, 0, countIdentitiesWithCode(t, code))
	assert.Equal(t, 0, countIdempotencyRows(t, req.RequestID))
}

func TestCreateReplayWritesNoSecondEvent(t *testing.T) {
	q := sqlc.New(staffTestDB)
	s := staff.NewSlices(staffTestDB, q)
	manager, _ := seedStaff(t, q, managerPIN, auth.RoleManager)

	req := createReq(uniqueCode("BA"), auth.RoleBarista)
	_, first, err := s.Create.Handle(context.Background(), manager, req)
	require.NoError(t, err)
	status, second, err := s.Create.Handle(context.Background(), manager, req)
	require.NoError(t, err)

	assert.Equal(t, 201, status)
	assert.Equal(t, first.ID, second.ID)
	assert.Equal(t, 1, countEvents(t, staff.EventCreated, manager.StaffID))
}

// Review Focus 2: a wrong PIN on a replay of an earlier success is denied, not
// answered from the stored result.
func TestCreateReplayWithWrongPinIsDenied(t *testing.T) {
	q := sqlc.New(staffTestDB)
	s := staff.NewSlices(staffTestDB, q)
	manager, _ := seedStaff(t, q, managerPIN, auth.RoleManager)

	req := createReq(uniqueCode("BA"), auth.RoleBarista)
	_, _, err := s.Create.Handle(context.Background(), manager, req)
	require.NoError(t, err)

	req.ManagerPin = "9999"
	_, _, err = s.Create.Handle(context.Background(), manager, req)
	require.Error(t, err)
	assert.True(t, errors.Is(err, staff.ErrInvalidManagerPIN), "got %v", err)
	assert.Equal(t, 1, countEvents(t, staff.EventAuthorizationDenied, manager.StaffID))
	assert.Equal(t, 1, countEvents(t, staff.EventCreated, manager.StaffID))
}

func TestCreateDeniedAfterDemotion(t *testing.T) {
	q := sqlc.New(staffTestDB)
	s := staff.NewSlices(staffTestDB, q)
	manager, managerID := seedStaff(t, q, managerPIN, auth.RoleManager)
	_, err := staffTestDB.Exec(
		`DELETE FROM staff_operational_roles WHERE staff_identity_id = $1 AND role = 'MANAGER'`, managerID)
	require.NoError(t, err)

	code := uniqueCode("BA")
	_, _, err = s.Create.Handle(context.Background(), manager, createReq(code, auth.RoleBarista))
	require.Error(t, err)
	assert.True(t, errors.Is(err, command.ErrForbidden), "got %v", err)
	assert.Equal(t, 1, countEvents(t, staff.EventAuthorizationDenied, manager.StaffID))
	assert.Equal(t, 0, countIdentitiesWithCode(t, code))
}

func TestCreateDeniedWhenActorDisabled(t *testing.T) {
	q := sqlc.New(staffTestDB)
	s := staff.NewSlices(staffTestDB, q)
	manager, managerID := seedStaff(t, q, managerPIN, auth.RoleManager)
	_, err := staffTestDB.Exec(`UPDATE staff_identities SET enabled = false WHERE id = $1`, managerID)
	require.NoError(t, err)

	code := uniqueCode("BA")
	_, _, err = s.Create.Handle(context.Background(), manager, createReq(code, auth.RoleBarista))
	require.Error(t, err)
	assert.True(t, errors.Is(err, command.ErrForbidden), "got %v", err)
	assert.Equal(t, 0, countIdentitiesWithCode(t, code))
}

func TestCreateDuplicateLoginCode(t *testing.T) {
	q := sqlc.New(staffTestDB)
	s := staff.NewSlices(staffTestDB, q)
	manager, _ := seedStaff(t, q, managerPIN, auth.RoleManager)

	code := uniqueCode("BA")
	_, _, err := s.Create.Handle(context.Background(), manager, createReq(code, auth.RoleBarista))
	require.NoError(t, err)

	_, _, err = s.Create.Handle(context.Background(), manager, createReq(strings.ToLower(code), auth.RoleBarista))
	require.Error(t, err)
	assert.True(t, errors.Is(err, response.ErrConflict), "got %v", err)
	assert.Equal(t, 1, countEvents(t, staff.EventCreated, manager.StaffID))
}

// Roles sent unsorted or duplicated are stored as the sorted, de-duplicated
// set.
func TestCreateStoresSortedRoles(t *testing.T) {
	q := sqlc.New(staffTestDB)
	s := staff.NewSlices(staffTestDB, q)
	manager, _ := seedStaff(t, q, managerPIN, auth.RoleManager)

	_, got, err := s.Create.Handle(context.Background(), manager,
		createReq(uniqueCode("BA"), auth.RoleCashier, auth.RoleBarista, auth.RoleCashier))
	require.NoError(t, err)
	assert.Equal(t, []string{"BARISTA", "CASHIER"}, got.Roles)

	stored, err := q.GetStaffRoles(context.Background(), got.ID)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"BARISTA", "CASHIER"}, stored)
	assert.Equal(t, []any{"BARISTA", "CASHIER"}, lastEventDetails(t, staff.EventCreated, manager.StaffID)["roles"])
}
