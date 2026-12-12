//go:build integration

package staff_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/staff"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListReturnsStaffForManager(t *testing.T) {
	q := sqlc.New(staffTestDB)
	s := staff.NewSlices(staffTestDB, q)
	manager, managerID := seedStaff(t, q, "1234", auth.RoleManager)

	list, err := s.List.Handle(context.Background(), manager)
	require.NoError(t, err)

	var found bool
	for _, row := range list {
		if row.ID == managerID {
			found = true
			assert.Equal(t, []string{"MANAGER"}, row.Roles)
			assert.True(t, row.Enabled)
		}
	}
	assert.True(t, found, "the Manager must appear in the list")
}

func TestReadsDenyNonManager(t *testing.T) {
	q := sqlc.New(staffTestDB)
	s := staff.NewSlices(staffTestDB, q)
	cashier, _ := seedStaff(t, q, "1234", auth.RoleCashier)

	_, err := s.List.Handle(context.Background(), cashier)
	require.Error(t, err)
	assert.True(t, errors.Is(err, command.ErrForbidden), "got %v", err)

	_, err = s.Me.Handle(context.Background(), cashier)
	require.Error(t, err)
	assert.True(t, errors.Is(err, command.ErrForbidden), "got %v", err)

	// Read denials are not audited.
	assert.Equal(t, 0, countEvents(t, staff.EventAuthorizationDenied, cashier.StaffID))
}

func TestMeReturnsCallerProfile(t *testing.T) {
	q := sqlc.New(staffTestDB)
	s := staff.NewSlices(staffTestDB, q)
	manager, managerID := seedStaff(t, q, "1234", auth.RoleManager)

	me, err := s.Me.Handle(context.Background(), manager)
	require.NoError(t, err)
	assert.Equal(t, managerID, me.ID)
	assert.NotEmpty(t, me.DisplayName)
	assert.True(t, me.Enabled)
	assert.Equal(t, []string{"MANAGER"}, me.Roles)
	assert.Contains(t, me.Capabilities, "staff.administer")
}
