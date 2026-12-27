package sales

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

// checkLocks are the rows every single-Check money command holds. shiftID is
// uuid.Nil when no Sales Shift is open; each command decides what that means.
type checkLocks struct {
	check   sqlc.LockCheckForPaymentRow
	session sqlc.LockServiceSessionForUpdateRow
	shiftID uuid.UUID
}

// lockCheckSessionShift locks one Check, then its Service Session, then the
// open Sales Shift, in separate statements (ADR-030). It evaluates no
// precondition.
//
// The two locks are separate statements, in that order: SQL does not guarantee
// that one statement's FOR UPDATE OF c, s acquires the two relations' tuple
// locks in OF-list order, and the protocol's no-deadlock argument (ADR-030)
// depends on every command taking Check before Session. This is the same order
// lockChecks uses for restructurings; the Shift lock follows the Session lock
// in both.
//
// The Session lock is exclusive rather than FOR SHARE because the command does
// not stop at reading the Session to evaluate a precondition: inside the same
// READ COMMITTED transaction it rebuilds the whole Service Session read model
// through LoadServiceSession, which reads a Check's header and its payments in
// several statements. A sibling Check's commit landing between them is observed
// half-applied and trips the settlement invariant, rolling back a valid
// Payment. See ADR-030.
func lockCheckSessionShift(ctx context.Context, q *sqlc.Queries, checkID uuid.UUID) (
	checkLocks, error,
) {
	check, err := q.LockCheckForPayment(ctx, checkID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return checkLocks{}, fmt.Errorf("%w: check %s", ErrCheckNotFound, checkID)
		}
		return checkLocks{}, fmt.Errorf("lock check: %w", err)
	}
	session, shiftID, err := lockSessionThenShift(ctx, q, check.ServiceSessionID)
	if err != nil {
		return checkLocks{}, err
	}
	return checkLocks{check: check, session: session, shiftID: shiftID}, nil
}

// lockSessionThenShift finishes the sequence for a caller that already holds
// its Check locks.
//
// The not-found branch is defensive: a Session row cannot disappear while its
// Check is locked by the same transaction, because there is no session-delete
// path.
func lockSessionThenShift(ctx context.Context, q *sqlc.Queries, sessionID uuid.UUID) (
	sqlc.LockServiceSessionForUpdateRow, uuid.UUID, error,
) {
	session, err := q.LockServiceSessionForUpdate(ctx, sessionID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return session, uuid.Nil, fmt.Errorf("%w: session %s", ErrServiceSessionNotFound, sessionID)
		}
		return session, uuid.Nil, fmt.Errorf("lock service session: %w", err)
	}
	shiftID, err := lockOpenSalesShift(ctx, q)
	return session, shiftID, err
}
