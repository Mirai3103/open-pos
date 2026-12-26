package command

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
)

// ErrInvalidManagerPIN is returned, wrapped with the reason, when the
// initiator's own Manager PIN is rejected. Policy.IsSecurityDenial counts it
// as a security denial, so its evidence is recorded and committed.
var ErrInvalidManagerPIN = errors.New("invalid manager pin")

// ManagerPINGate re-authenticates the initiator as a current Manager with
// their own PIN. The pipeline runs it after capability verification and before
// the fingerprint and the replay, so a rotated PIN or a lost Manager role
// denies even an exact replay of an earlier success.
//
// It locks the actor's identity and role rows, spends the bcrypt comparison
// first so a denied attempt costs the same whichever condition failed, then
// requires an enabled Manager holding requiredCapability and the right PIN.
// Failures wrap ErrForbidden or ErrInvalidManagerPIN; the attempted PIN is
// never part of an error.
func ManagerPINGate(pin, requiredCapability string) Gate {
	return func(ctx context.Context, gc GateContext) error {
		q, actor := gc.Queries, gc.Actor
		identity, err := q.GetStaffByIDForUpdate(ctx, actor.StaffID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("%w: staff identity not found", ErrForbidden)
			}
			return fmt.Errorf("lock staff identity: %w", err)
		}
		roles, err := q.GetStaffRolesForUpdate(ctx, actor.StaffID)
		if err != nil {
			return fmt.Errorf("lock staff roles: %w", err)
		}

		pinOK, err := auth.CheckPIN(ctx, identity.LoginCode, identity.PinHash, pin)
		if err != nil {
			return err
		}

		if !identity.Enabled {
			return fmt.Errorf("%w: identity disabled", ErrForbidden)
		}
		if !slices.Contains(roles, auth.RoleManager) {
			return fmt.Errorf("%w: manager role required", ErrForbidden)
		}
		if requiredCapability != "" &&
			!slices.Contains(auth.DeriveCapabilities(roles), requiredCapability) {
			return fmt.Errorf("%w: missing capability %q", ErrForbidden, requiredCapability)
		}
		if !pinOK {
			return fmt.Errorf("%w: pin rejected", ErrInvalidManagerPIN)
		}
		return nil
	}
}
