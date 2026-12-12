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

const resetTargetPIN = "13572468"

func resetReq(pin string) staff.ResetStaffPinRequest {
	return staff.ResetStaffPinRequest{RequestID: uuid.New(), Pin: pin, ManagerPin: managerPIN}
}

func TestResetPinAuditsWithoutPin(t *testing.T) {
	q := sqlc.New(staffTestDB)
	s := staff.NewSlices(staffTestDB, q)
	manager, _ := seedStaff(t, q, managerPIN, auth.RoleManager)
	barista, baristaID := seedStaff(t, q, "1234", auth.RoleBarista)

	status, got, err := s.ResetPin.Handle(context.Background(), manager, baristaID, resetReq(resetTargetPIN))
	require.NoError(t, err)
	assert.Equal(t, 200, status)
	assert.Equal(t, "đổi mã PIN thành công", got["message"])

	assert.Equal(t, 1, countEvents(t, staff.EventPinReset, manager.StaffID))
	assert.Equal(t, baristaID.String(), lastEventDetails(t, staff.EventPinReset, manager.StaffID)["staff_identity_id"])
	assert.True(t, sessionRevoked(t, barista.SessionID))

	row, err := q.GetStaffByID(context.Background(), baristaID)
	require.NoError(t, err)
	assert.True(t, auth.VerifyPin(row.PinHash, resetTargetPIN))

	assertNoPinStored(t, resetTargetPIN)
	assertNoPinStored(t, managerPIN)
}

// Review Focus 1: a Manager resets their own PIN and loses their own session.
func TestResetOwnPin(t *testing.T) {
	q := sqlc.New(staffTestDB)
	s := staff.NewSlices(staffTestDB, q)
	manager, managerID := seedStaff(t, q, managerPIN, auth.RoleManager)

	_, _, err := s.ResetPin.Handle(context.Background(), manager, managerID, resetReq(resetTargetPIN))
	require.NoError(t, err)

	assert.True(t, sessionRevoked(t, manager.SessionID))
	assert.Equal(t, 1, countEvents(t, staff.EventPinReset, manager.StaffID))
}

// Review Focus 5.
func TestResetPinUnknownTarget(t *testing.T) {
	q := sqlc.New(staffTestDB)
	s := staff.NewSlices(staffTestDB, q)
	manager, _ := seedStaff(t, q, managerPIN, auth.RoleManager)

	_, _, err := s.ResetPin.Handle(context.Background(), manager, uuid.New(), resetReq(resetTargetPIN))
	require.Error(t, err)
	assert.True(t, errors.Is(err, response.ErrNotFound), "got %v", err)
	assert.Equal(t, 0, countEvents(t, staff.EventPinReset, manager.StaffID))
}

func TestResetPinWrongManagerPin(t *testing.T) {
	q := sqlc.New(staffTestDB)
	s := staff.NewSlices(staffTestDB, q)
	manager, _ := seedStaff(t, q, managerPIN, auth.RoleManager)
	barista, baristaID := seedStaff(t, q, "1234", auth.RoleBarista)
	before, err := q.GetStaffByID(context.Background(), baristaID)
	require.NoError(t, err)

	req := resetReq(resetTargetPIN)
	req.ManagerPin = "9999"
	_, _, err = s.ResetPin.Handle(context.Background(), manager, baristaID, req)
	require.Error(t, err)
	assert.True(t, errors.Is(err, staff.ErrInvalidManagerPIN), "got %v", err)

	assert.Equal(t, 1, countEvents(t, staff.EventAuthorizationDenied, manager.StaffID))
	assert.Equal(t, staff.OpResetPin, lastEventDetails(t, staff.EventAuthorizationDenied, manager.StaffID)["operation"])
	assert.Equal(t, 0, countEvents(t, staff.EventPinReset, manager.StaffID))
	after, err := q.GetStaffByID(context.Background(), baristaID)
	require.NoError(t, err)
	assert.Equal(t, before.PinHash, after.PinHash)
	assert.False(t, sessionRevoked(t, barista.SessionID))
}

// The fingerprint holds the target only (spec §4.3): the same request id with a
// different new PIN replays the first result instead of resetting again.
func TestResetPinReplayWritesNoSecondEvent(t *testing.T) {
	q := sqlc.New(staffTestDB)
	s := staff.NewSlices(staffTestDB, q)
	manager, _ := seedStaff(t, q, managerPIN, auth.RoleManager)
	_, baristaID := seedStaff(t, q, "1234", auth.RoleBarista)

	req := resetReq(resetTargetPIN)
	_, _, err := s.ResetPin.Handle(context.Background(), manager, baristaID, req)
	require.NoError(t, err)
	_, _, err = s.ResetPin.Handle(context.Background(), manager, baristaID, req)
	require.NoError(t, err)
	assert.Equal(t, 1, countEvents(t, staff.EventPinReset, manager.StaffID))
}
