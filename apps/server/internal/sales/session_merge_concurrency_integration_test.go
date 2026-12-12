//go:build integration

package sales_test

import (
	"context"
	"sync"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/preparation"
	"github.com/Mirai3103/open-pos/apps/server/internal/sales"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// These tests pin spec §4.5 and ADR-071: a Payment, Commit or Cancellation
// racing a Session Merge, on either Session, ends in a whole merge, a clean
// refusal, or PostgreSQL's 40P01 with the transaction rolled back, never half
// a merge.
//
// The interleavings are forced, not left to the scheduler. A test-owned
// transaction holds one Session row FOR UPDATE; the two handlers are started
// in a chosen order, and the test waits until PostgreSQL reports both parked
// on that lock before releasing it. Lock waiters are served in arrival order,
// so the handler started first gets the Session first, and each ordering
// exercises a different branch deterministically.

// sessionMergeRace is a merge and one competing command in flight.
type sessionMergeRace struct {
	env       *salesEnv
	wg        sync.WaitGroup
	mergeErr  error
	otherErr  error
	absorbed  uuid.UUID
	surviving uuid.UUID
}

func (r *sessionMergeRace) startMerge() {
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		_, _, r.mergeErr = sales.NewMergeServiceSessionsHandler(r.env.Runner).
			Handle(context.Background(), r.env.Actor, sales.MergeServiceSessionsCommand{
				RequestID:            uuid.New(),
				ServiceSessionID:     r.absorbed,
				IntoServiceSessionID: r.surviving,
			})
	}()
}

func (r *sessionMergeRace) startOther(other func() error) {
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		r.otherErr = other()
	}()
}

// raceMergeUnderSessionLock holds the Session row, starts the merge and the
// other command in the given order, waits until both are parked on the held
// row, releases it, and returns each side's raw error.
func (e *salesEnv) raceMergeUnderSessionLock(t *testing.T, heldSessionID, absorbedID, intoID uuid.UUID,
	mergeFirst bool, other func() error,
) (mergeErr, otherErr error) {
	t.Helper()
	holder := holdRowLock(t, e.DB,
		`SELECT id::text FROM service_sessions WHERE id = $1 FOR UPDATE`, heldSessionID)
	r := &sessionMergeRace{env: e, absorbed: absorbedID, surviving: intoID}
	if mergeFirst {
		r.startMerge()
		waitForLockWaiters(t, e.DB, 1)
		r.startOther(other)
	} else {
		r.startOther(other)
		waitForLockWaiters(t, e.DB, 1)
		r.startMerge()
	}
	waitForLockWaiters(t, e.DB, 2)
	holder.release(t)
	requireCorrectionRaceResolved(t, &r.wg)
	t.Logf("outcome (mergeFirst=%v): merge=%v | other=%v", mergeFirst, r.mergeErr, r.otherErr)
	return r.mergeErr, r.otherErr
}

// requireRaceLoser accepts exactly the failures a lost race may produce: the
// retryable 40P01 or a domain conflict (HTTP 409).
func requireRaceLoser(t *testing.T, side string, err error) {
	t.Helper()
	if err == nil || correctionRaceDeadlock(err) {
		return
	}
	status, mapped := mapErrorStatus(err)
	require.Equal(t, 409, status, "%s failed outside the race window: %v", side, mapped)
}

// sumOfLiveCharges is the charge of both Sessions' non-MERGED Checks.
func (e *salesEnv) sumOfLiveCharges(t *testing.T, sessionIDs ...uuid.UUID) int64 {
	t.Helper()
	var sum int64
	require.NoError(t, e.DB.QueryRow(`
		SELECT COALESCE(SUM(charge_vnd), 0) FROM checks
		WHERE state <> 'MERGED' AND service_session_id = ANY($1)`, sessionIDs).Scan(&sum))
	return sum
}

func (e *salesEnv) openChecksOf(t *testing.T, sessionIDs ...uuid.UUID) int {
	t.Helper()
	return e.countRows(t, `
		SELECT count(*) FROM checks WHERE state = 'OPEN' AND service_session_id = ANY($1)`, sessionIDs)
}

// requireMergeWholeOrNot checks what must hold however a race resolved, for an
// absorbed Session that has one Check: the merge either landed whole (A
// MERGED, every Check under B, exactly one open Check) or changed nothing
// (A ACTIVE with its Check, wantOpenIfRefused open Checks across both).
func (e *salesEnv) requireMergeWholeOrNot(t *testing.T, absorbedID, intoID uuid.UUID,
	mergeErr error, wantOpenIfRefused int,
) {
	t.Helper()
	merges := e.countRows(t, `SELECT count(*) FROM session_merges`)
	require.Contains(t, []int{0, 1}, merges)
	require.Equal(t, merges == 1, mergeErr == nil, "a merge row exists exactly when the merge reported success")
	require.Equal(t, merges, e.countAuditEvents(t, sales.EventServiceSessionMerged))

	absorbed := e.GetSessionOK(t, absorbedID)
	checksUnderA := e.countRows(t, `SELECT count(*) FROM checks WHERE service_session_id = $1`, absorbedID)
	if merges == 1 {
		require.Equal(t, 0, checksUnderA, "a landed merge leaves no Check under the absorbed Session")
		require.Equal(t, sales.StateMerged, absorbed.State)
		require.Equal(t, 1, e.openChecksOf(t, absorbedID, intoID), "a landed merge leaves exactly one open Check")
	} else {
		require.Equal(t, 1, checksUnderA, "a refused merge leaves A's Check under A")
		require.Equal(t, sales.StateActive, absorbed.State)
		require.Nil(t, absorbed.MergedIntoServiceSessionID)
		require.Equal(t, wantOpenIfRefused, e.openChecksOf(t, absorbedID, intoID))
	}
	require.Equal(t, 0, e.countRows(t, `
		SELECT count(*) FROM charge_adjustments ca JOIN checks c ON c.id = ca.check_id
		WHERE c.state = 'MERGED' AND ca.scope = 'LIVE_CHECK'`),
		"no live adjustment points at a MERGED Check")
	require.Equal(t, 0, e.countRows(t, `
		SELECT count(*) FROM payments p JOIN checks c ON c.id = p.check_id WHERE c.state = 'MERGED'`),
		"a Check that carries a Payment is never folded")
}

// requireOpenChargeEqualsAllocations checks every OPEN Check of the Sessions
// charges exactly its live allocations less its live adjustments.
func (e *salesEnv) requireOpenChargeEqualsAllocations(t *testing.T, sessionIDs ...uuid.UUID) {
	t.Helper()
	for _, sessionID := range sessionIDs {
		rows, err := e.DB.Query(`SELECT id, charge_vnd FROM checks
			WHERE service_session_id = $1 AND state = 'OPEN'`, sessionID)
		require.NoError(t, err)
		type open struct {
			id     uuid.UUID
			charge int64
		}
		var checks []open
		for rows.Next() {
			var c open
			require.NoError(t, rows.Scan(&c.id, &c.charge))
			checks = append(checks, c)
		}
		require.NoError(t, rows.Err())
		require.NoError(t, rows.Close())
		for _, c := range checks {
			var allocated, adjusted int64
			require.NoError(t, e.DB.QueryRow(`
				SELECT COALESCE(SUM(ca.quantity * ci.unit_price_vnd), 0)
				FROM charge_allocations ca JOIN committed_items ci ON ci.id = ca.committed_item_id
				WHERE ca.check_id = $1`, c.id).Scan(&allocated))
			require.NoError(t, e.DB.QueryRow(`
				SELECT COALESCE(SUM(amount_vnd), 0) FROM charge_adjustments
				WHERE check_id = $1 AND scope = 'LIVE_CHECK'`, c.id).Scan(&adjusted))
			require.Equal(t, allocated-adjusted, c.charge, "open Check %s charges its live allocations", c.id)
		}
	}
}

func (e *salesEnv) payCashRaw(checkID uuid.UUID, applied int64) func() error {
	return func() error {
		_, _, err := sales.NewPayCashHandler(e.Runner).
			Handle(context.Background(), e.Actor, sales.PayCashCommand{
				RequestID: uuid.New(), CheckID: checkID,
				AppliedAmountVND: applied, CashTenderedVND: applied,
			})
		return err
	}
}

// TestSessionMergeAgainstConcurrentPayment races the merge with a full
// Payment on the survivor's open Check.
func TestSessionMergeAgainstConcurrentPayment(t *testing.T) {
	for _, mergeFirst := range []bool{true, false} {
		name := "payment first"
		if mergeFirst {
			name = "merge first"
		}
		t.Run(name, func(t *testing.T) {
			env := newSalesEnv(t)
			tableA := seedTable(t, env.DB, "Bàn 2")
			b := env.orderedDineIn(t, env.TableID, env.CoffeeID)
			a := env.orderedDineIn(t, tableA, env.TeaID)
			bCheckID := env.soleCheckID(t, b.ID)

			mergeErr, payErr := env.raceMergeUnderSessionLock(t, b.ID, a.ID, b.ID, mergeFirst,
				env.payCashRaw(bCheckID, 25000))

			// Payment locks Check then Session, the merge Session then Checks:
			// PostgreSQL may abort either side with 40P01 (ADR-071).
			requireRaceLoser(t, "merge", mergeErr)
			requireRaceLoser(t, "payment", payErr)
			require.True(t, mergeErr == nil || payErr == nil,
				"a deadlock aborts one side only: merge=%v pay=%v", mergeErr, payErr)

			env.requireMergeWholeOrNot(t, a.ID, b.ID, mergeErr, 1)
			require.Equal(t, int64(45000), env.sumOfLiveCharges(t, a.ID, b.ID),
				"the two bills still add up to the last dong")
			if payErr == nil {
				require.Equal(t, 1, env.countPayments(t, bCheckID), "the Payment landed once, on B's Check")
			} else {
				require.Equal(t, 0, env.countPayments(t, bCheckID))
			}
		})
	}
}

// TestSessionMergeAgainstConcurrentPartialPayment races the merge with a
// partial Payment on the absorbed Session's own open Check. Whichever side
// takes the Session first, no Check that carries a Payment may be folded.
func TestSessionMergeAgainstConcurrentPartialPayment(t *testing.T) {
	setup := func(t *testing.T) (env *salesEnv, a, b sales.ServiceSessionResponse, aCheckID uuid.UUID) {
		env = newSalesEnv(t)
		tableA := seedTable(t, env.DB, "Bàn 2")
		b = env.orderedDineIn(t, env.TableID, env.CoffeeID)
		a = env.orderedDineIn(t, tableA, env.TeaID)
		return env, a, b, env.soleCheckID(t, a.ID)
	}

	t.Run("payment first is refused as paid", func(t *testing.T) {
		env, a, b, aCheckID := setup(t)

		mergeErr, payErr := env.raceMergeUnderSessionLock(t, a.ID, a.ID, b.ID, false,
			env.payCashRaw(aCheckID, 5000))

		require.NoError(t, payErr)
		require.ErrorIs(t, mergeErr, sales.ErrSessionMergeOpenCheckPaid)
		env.requireMergeWholeOrNot(t, a.ID, b.ID, mergeErr, 2)
		require.Equal(t, 1, env.countPayments(t, aCheckID))
		require.Equal(t, int64(45000), env.sumOfLiveCharges(t, a.ID, b.ID))
	})

	t.Run("merge first deadlocks and one side retries", func(t *testing.T) {
		env, a, b, aCheckID := setup(t)

		mergeErr, payErr := env.raceMergeUnderSessionLock(t, a.ID, a.ID, b.ID, true,
			env.payCashRaw(aCheckID, 5000))

		// The merge holds the Session and wants the Check; the Payment holds
		// the Check and wants the Session: a deadlock, with one victim.
		require.True(t, correctionRaceDeadlock(mergeErr) != correctionRaceDeadlock(payErr),
			"exactly one side is the 40P01 victim: merge=%v pay=%v", mergeErr, payErr)
		env.requireMergeWholeOrNot(t, a.ID, b.ID, mergeErr, 2)
		require.Equal(t, int64(45000), env.sumOfLiveCharges(t, a.ID, b.ID))
		if mergeErr == nil {
			require.Equal(t, 0, env.countPayments(t, aCheckID), "the Payment rolled back, so the folded Check has none")
		} else {
			require.Equal(t, 1, env.countPayments(t, aCheckID), "the Payment landed on A's Check, still under A")
		}
	})
}

// TestSessionMergeRefusesAPaymentOnTheFoldedCheck pins what a retry after a
// landed merge meets: the absorbed Check is gone, the survivor's Check takes
// the Payment.
func TestSessionMergeRefusesAPaymentOnTheFoldedCheck(t *testing.T) {
	env := newSalesEnv(t)
	tableA := seedTable(t, env.DB, "Bàn 2")
	b := env.orderedDineIn(t, env.TableID, env.CoffeeID)
	a := env.orderedDineIn(t, tableA, env.TeaID)
	aCheckID, bCheckID := env.soleCheckID(t, a.ID), env.soleCheckID(t, b.ID)
	_, _, err := env.mergeSessions(t, a.ID, b.ID)
	require.NoError(t, err)

	_, status, err := env.payCash(t, aCheckID, 20000, 20000)
	require.Equal(t, 409, status, "the absorbed Check is refused: %v", err)
	require.Equal(t, 0, env.countPayments(t, aCheckID))

	_, _, err = env.payCash(t, bCheckID, 45000, 45000)
	require.NoError(t, err, "the survivor's Check takes the whole bill")
}

// TestSessionMergeAgainstConcurrentCommit races the merge with a Commit on
// the absorbed Session (A holds a round of items) and on the survivor.
func TestSessionMergeAgainstConcurrentCommit(t *testing.T) {
	commit := func(env *salesEnv, sessionID uuid.UUID) func() error {
		return func() error {
			_, err := env.TryCommit(t, sessionID)
			return err
		}
	}

	t.Run("on the absorbed Session, commit first", func(t *testing.T) {
		env := newSalesEnv(t)
		tableA := seedTable(t, env.DB, "Bàn 2")
		b := env.orderedDineIn(t, env.TableID, env.CoffeeID)
		a := env.StartDineIn(t, tableA)
		env.AddDraftItem(t, a.ID, env.TeaID, nil)

		mergeErr, commitErr := env.raceMergeUnderSessionLock(t, a.ID, a.ID, b.ID, false, commit(env, a.ID))

		// The Commit took the Session first: the round is committed and the
		// kitchen has not received it.
		require.NoError(t, commitErr)
		require.ErrorIs(t, mergeErr, sales.ErrSessionMergeRoundUnsubmitted)
		env.requireAbsorbedUntouched(t, a.ID, b.ID, 1)
		require.Equal(t, 1, env.countRows(t, `
			SELECT count(*) FROM order_drafts WHERE service_session_id = $1 AND state = 'COMMITTED'`, a.ID))
		require.Equal(t, int64(25000+20000), env.sumOfLiveCharges(t, a.ID, b.ID))
	})

	t.Run("on the absorbed Session, merge first", func(t *testing.T) {
		env := newSalesEnv(t)
		tableA := seedTable(t, env.DB, "Bàn 2")
		b := env.orderedDineIn(t, env.TableID, env.CoffeeID)
		a := env.StartDineIn(t, tableA)
		env.AddDraftItem(t, a.ID, env.TeaID, nil)

		mergeErr, commitErr := env.raceMergeUnderSessionLock(t, a.ID, a.ID, b.ID, true, commit(env, a.ID))

		// The merge took the Session first and saw the item: it refuses, and
		// the Commit then lands under A.
		require.NoError(t, commitErr)
		require.ErrorIs(t, mergeErr, sales.ErrSessionMergeDraftPending)
		env.requireAbsorbedUntouched(t, a.ID, b.ID, 1)
		require.Equal(t, int64(25000+20000), env.sumOfLiveCharges(t, a.ID, b.ID))
	})

	for _, mergeFirst := range []bool{true, false} {
		name := "on the survivor, commit first"
		if mergeFirst {
			name = "on the survivor, merge first"
		}
		t.Run(name, func(t *testing.T) {
			env := newSalesEnv(t)
			tableA := seedTable(t, env.DB, "Bàn 2")
			b := env.orderedDineIn(t, env.TableID, env.CoffeeID)
			a := env.orderedDineIn(t, tableA, env.TeaID)
			_, err := env.TryStartNewDraft(t, b.ID)
			require.NoError(t, err)
			env.AddDraftItem(t, b.ID, env.CoffeeID, nil)
			var roundID uuid.UUID
			require.NoError(t, env.DB.QueryRow(`
				SELECT id FROM order_drafts WHERE service_session_id = $1 AND state = 'EDITABLE'`, b.ID).Scan(&roundID))

			mergeErr, commitErr := env.raceMergeUnderSessionLock(t, b.ID, a.ID, b.ID, mergeFirst, commit(env, b.ID))

			// Neither side holds what the other needs in the opposite order:
			// both land, in either order, onto one open Check.
			require.NoError(t, commitErr)
			require.NoError(t, mergeErr)
			open := env.countRows(t, `
				SELECT count(*) FROM checks WHERE state = 'OPEN' AND service_session_id = $1`, b.ID)
			require.Equal(t, 1, open)
			require.Equal(t, 0, env.countRows(t, `SELECT count(*) FROM checks WHERE service_session_id = $1`, a.ID))
			const want = 25000 + 20000 + 25000
			require.Equal(t, int64(want), env.sumOfLiveCharges(t, a.ID, b.ID))
			require.Equal(t, 1, env.countRows(t, `
				SELECT count(*) FROM checks c
				WHERE c.state = 'OPEN' AND c.charge_vnd = $2 AND c.service_session_id = $1
				  AND EXISTS (SELECT 1 FROM charge_allocations ca
				              JOIN committed_items ci ON ci.id = ca.committed_item_id
				              WHERE ca.check_id = c.id AND ci.order_draft_id = $3)`, b.ID, int64(want), roundID),
				"the Commit's allocations sit on the one open Check, which charges the whole bill")
			env.requireOpenChargeEqualsAllocations(t, b.ID)
			require.Equal(t, 1, env.countRows(t, `SELECT count(*) FROM session_merges`))
		})
	}
}

// requireAbsorbedUntouched checks a refused merge changed nothing for an
// absorbed Session: still ACTIVE, no merge record, its draft(s) still its own.
func (e *salesEnv) requireAbsorbedUntouched(t *testing.T, absorbedID, intoID uuid.UUID, wantDrafts int) {
	t.Helper()
	require.Equal(t, 0, e.countRows(t, `SELECT count(*) FROM session_merges`))
	require.Equal(t, 0, e.countAuditEvents(t, sales.EventServiceSessionMerged))
	require.Equal(t, sales.StateActive, e.GetSessionOK(t, absorbedID).State)
	require.Equal(t, wantDrafts, e.countRows(t,
		`SELECT count(*) FROM order_drafts WHERE service_session_id = $1`, absorbedID))
	require.Equal(t, 1, e.countRows(t, `SELECT count(*) FROM checks WHERE service_session_id = $1`, intoID))
}

// TestSessionMergeAgainstConcurrentCancellation races the merge with a
// Cancellation of one of the absorbed Session's queued units.
func TestSessionMergeAgainstConcurrentCancellation(t *testing.T) {
	for _, mergeFirst := range []bool{true, false} {
		name := "cancellation first"
		if mergeFirst {
			name = "merge first"
		}
		t.Run(name, func(t *testing.T) {
			env := newSalesEnv(t)
			tableA := seedTable(t, env.DB, "Bàn 2")
			b := env.orderedDineIn(t, env.TableID, env.CoffeeID)
			a := env.StartDineIn(t, tableA)
			env.AddDraftItem(t, a.ID, env.TeaID, nil)
			env.AddDraftItem(t, a.ID, env.TeaID, nil)
			env.Commit(t, a.ID)
			a = env.Submit(t, a.ID)
			require.Len(t, a.PreparationUnits, 2)
			unitID := a.PreparationUnits[0].ID

			mergeErr, cancelErr := env.raceMergeUnderSessionLock(t, a.ID, a.ID, b.ID, mergeFirst, func() error {
				_, _, err := preparation.NewCancelUnitsHandler(preparation.NewRunner(env.DB, env.Queries)).
					Handle(context.Background(), prepActor(env.Actor), preparation.CancelUnitsCommand{
						RequestID:          uuid.New(),
						PreparationUnitIDs: []uuid.UUID{unitID},
						Kind:               preparation.CancelKindCancellation,
						Reason:             preparation.ReasonCustomerRequest,
					})
				return err
			})

			if cancelErr != nil && !correctionRaceDeadlock(cancelErr) {
				status, _ := preparation.ErrorResponse(cancelErr)
				require.Equal(t, 409, status, "cancellation failed outside the race window: %v", cancelErr)
			}
			if mergeFirst {
				// The merge holds the Session and wants A's Check; the
				// Cancellation holds A's Check and wants the Session. The
				// reverse lock order makes this a deadlock, with one victim.
				require.True(t, correctionRaceDeadlock(mergeErr) != correctionRaceDeadlock(cancelErr),
					"exactly one side is the 40P01 victim: merge=%v cancel=%v", mergeErr, cancelErr)
			} else {
				require.NoError(t, cancelErr)
				require.NoError(t, mergeErr, "the Cancellation finished first; the merge folds its adjustment")
			}
			require.True(t, mergeErr == nil || cancelErr == nil,
				"a deadlock aborts one side only: merge=%v cancel=%v", mergeErr, cancelErr)

			env.requireMergeWholeOrNot(t, a.ID, b.ID, mergeErr, 2)
			env.requireOpenChargeEqualsAllocations(t, a.ID, b.ID)
			if mergeErr != nil {
				require.Equal(t, 1, env.openChecksOf(t, a.ID), "a refused merge leaves A its own open Check")
				require.Equal(t, 1, env.openChecksOf(t, b.ID), "and B its own")
			}

			cancelled, adjustments := 0, 0
			if cancelErr == nil {
				cancelled, adjustments = 20000, 1
			}
			require.Equal(t, int64(25000+40000-cancelled), env.sumOfLiveCharges(t, a.ID, b.ID),
				"the cancelled unit's price leaves the bill exactly once")
			require.Equal(t, adjustments, env.countRows(t,
				`SELECT count(*) FROM charge_adjustments WHERE kind = 'CANCELLATION'`))
		})
	}
}
