package staff

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"github.com/Mirai3103/open-pos/internal/auth"
	"github.com/Mirai3103/open-pos/internal/platform/command"
	"github.com/Mirai3103/open-pos/internal/platform/database/sqlc"
)

// managerPINGate re-authenticates the initiator as a current Manager with
// their own PIN. The pipeline runs it after capability verification and before
// the fingerprint and the replay, so a rotated PIN or a lost Manager role
// denies even an exact replay of an earlier success.
func managerPINGate(pin string) command.Gate {
	return func(ctx context.Context, gc command.GateContext) error {
		return verifyCurrentManagerPIN(ctx, gc.Queries, gc.Actor, pin, CapAdminister)
	}
}

// verifyCurrentManagerPIN locks the actor's identity and role rows, spends the
// bcrypt comparison first so a denied attempt costs the same whichever
// condition failed, then requires an enabled Manager holding the capability
// and the right PIN. Failures wrap command.ErrForbidden or ErrInvalidManagerPIN;
// the attempted PIN is never part of an error.
func verifyCurrentManagerPIN(ctx context.Context, q *sqlc.Queries, actor command.Actor,
	pin, requiredCapability string,
) error {
	identity, err := q.GetStaffByIDForUpdate(ctx, actor.StaffID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: staff identity not found", command.ErrForbidden)
		}
		return fmt.Errorf("lock staff identity: %w", err)
	}
	roles, err := q.GetStaffRolesForUpdate(ctx, actor.StaffID)
	if err != nil {
		return fmt.Errorf("lock staff roles: %w", err)
	}

	pinOK := auth.VerifyPin(identity.PinHash, pin)

	if !identity.Enabled {
		return fmt.Errorf("%w: identity disabled", command.ErrForbidden)
	}
	if !slices.Contains(roles, auth.RoleManager) {
		return fmt.Errorf("%w: manager role required", command.ErrForbidden)
	}
	if requiredCapability != "" &&
		!slices.Contains(auth.DeriveCapabilities(roles), requiredCapability) {
		return fmt.Errorf("%w: missing capability %q", command.ErrForbidden, requiredCapability)
	}
	if !pinOK {
		return fmt.Errorf("%w: pin rejected", ErrInvalidManagerPIN)
	}
	return nil
}
