//go:build integration

package staff_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/staff"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// runConcurrently starts every fn at once and returns their errors in order.
func runConcurrently(fns ...func() error) []error {
	errs := make([]error, len(fns))
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i, fn := range fns {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs[i] = fn()
		}()
	}
	close(start)
	wg.Wait()
	return errs
}

// Two Managers acting on each other at the same moment must serialize, not
// deadlock: the gate locks the actor's own rows and the body then writes the
// target's, which would be a lock cycle without a common first lock. A command
// that loses the race may be refused (the winner revoked or disabled the
// other Manager) but must never fail with a database deadlock.
func TestManagersActingOnEachOtherDoNotDeadlock(t *testing.T) {
	q := sqlc.New(staffTestDB)
	s := staff.NewSlices(staffTestDB, q)
	ctx := context.Background()

	// The winner may have disabled the loser, revoked their session, or reset
	// the PIN the loser then typed: each is a legitimate refusal.
	acceptable := func(err error) bool {
		return err == nil || errors.Is(err, command.ErrForbidden) ||
			errors.Is(err, command.ErrUnauthorized) || errors.Is(err, staff.ErrInvalidManagerPIN)
	}
	assertNoDeadlock := func(t *testing.T, errs []error) {
		t.Helper()
		for _, err := range errs {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) {
				require.NotEqual(t, "40P01", pgErr.Code, "deadlock between staff commands: %v", err)
			}
			assert.True(t, acceptable(err), "unexpected error: %v", err)
		}
	}

	t.Run("mutual disable", func(t *testing.T) {
		for range 8 {
			// A third enabled Manager keeps the last-Manager invariant out of the way.
			_, _ = seedStaff(t, q, managerPIN, auth.RoleManager)
			a, aID := seedStaff(t, q, managerPIN, auth.RoleManager)
			b, bID := seedStaff(t, q, managerPIN, auth.RoleManager)
			errs := runConcurrently(
				func() error { _, _, err := s.SetEnabled.Handle(ctx, a, bID, enabledReq(true, false)); return err },
				func() error { _, _, err := s.SetEnabled.Handle(ctx, b, aID, enabledReq(true, false)); return err },
			)
			assertNoDeadlock(t, errs)
		}
	})

	t.Run("mutual PIN reset", func(t *testing.T) {
		for range 8 {
			a, aID := seedStaff(t, q, managerPIN, auth.RoleManager)
			b, bID := seedStaff(t, q, managerPIN, auth.RoleManager)
			errs := runConcurrently(
				func() error { _, _, err := s.ResetPin.Handle(ctx, a, bID, resetReq(resetTargetPIN)); return err },
				func() error { _, _, err := s.ResetPin.Handle(ctx, b, aID, resetReq(resetTargetPIN)); return err },
			)
			assertNoDeadlock(t, errs)
		}
	})

	t.Run("reset against role replacement", func(t *testing.T) {
		for range 8 {
			a, aID := seedStaff(t, q, managerPIN, auth.RoleManager)
			b, bID := seedStaff(t, q, managerPIN, auth.RoleManager)
			errs := runConcurrently(
				func() error { _, _, err := s.ResetPin.Handle(ctx, a, bID, resetReq(resetTargetPIN)); return err },
				func() error {
					_, _, err := s.ReplaceRoles.Handle(ctx, b, aID,
						staff.ReplaceStaffRolesRequest{RequestID: uuid.New(), Roles: []string{auth.RoleManager, auth.RoleCashier}, ManagerPin: managerPIN})
					return err
				},
			)
			assertNoDeadlock(t, errs)
		}
	})
}
