package staff

import (
	"context"
	"fmt"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
)

// managerPINGate re-authenticates the initiator as a current Manager with
// their own PIN. The pipeline runs it after capability verification and before
// the fingerprint and the replay, so a rotated PIN or a lost Manager role
// denies even an exact replay of an earlier success.
//
// It takes the staff-administration lock first. Without one common first lock,
// two Managers acting on each other would each hold their own identity rows
// here and then wait for the other's in the command body: a lock cycle that
// PostgreSQL resolves by failing one command with 40P01. Advisory transaction
// locks are re-entrant, so the bodies' own acquisitions of the same lock still
// work, and staff commands are rare enough that serializing them costs nothing.
// The identity and role checks themselves are the shared command.ManagerPINGate.
func managerPINGate(pin string) command.Gate {
	return func(ctx context.Context, gc command.GateContext) error {
		if err := gc.Queries.AdvisoryXactLock(ctx, EnabledManagerInvariantLockID); err != nil {
			return fmt.Errorf("acquire staff administration lock: %w", err)
		}
		return command.ManagerPINGate(pin, CapAdminister)(ctx, gc)
	}
}
