//go:build integration

package sales_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/sales"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// stuckRound builds a dine-in Session whose first round (Coffee x2, 50,000 VND)
// is submitted and whose second round (Tea, 20,000 VND) is committed but not
// sent to the kitchen. The Check charge is 70,000.
func (e *recoveryEnv) stuckRound(t *testing.T) (sales.ServiceSessionResponse, uuid.UUID) {
	t.Helper()
	session := e.commitDineInDraft(t, 1)
	e.Submit(t, session.ID)
	_, err := e.TryStartNewDraft(t, session.ID)
	require.NoError(t, err)
	e.AddDraftItem(t, session.ID, e.TeaID, nil)
	e.Commit(t, session.ID)
	checkID := e.soleCheckID(t, session.ID)
	return e.GetSessionOK(t, session.ID), checkID
}

// withdrawRound runs Withdraw Round under a caller-chosen request id.
func (e *recoveryEnv) withdrawRound(t *testing.T, sessionID, requestID uuid.UUID) (
	sales.ServiceSessionResponse, int, error,
) {
	t.Helper()
	status, resp, err := sales.NewWithdrawRoundHandler(e.Runner).
		Handle(context.Background(), e.Actor, sales.CheckoutRecoveryCommand{
			RequestID: requestID, ServiceSessionID: sessionID,
			Reason: sales.RecoveryReasonCustomerLeft,
		})
	if err != nil {
		status, err = mapErrorStatus(err)
	}
	return resp, status, err
}

func TestWithdrawRoundUnpaid(t *testing.T) {
	env := newRecoveryEnv(t)
	session, checkID := env.stuckRound(t)
	require.Equal(t, int64(70000), env.findCheck(t, session, checkID).ChargeVND)

	got, status, err := env.withdrawRound(t, session.ID, uuid.New())
	require.NoError(t, err)
	require.Equal(t, 200, status)

	check := env.findCheck(t, got, checkID)
	require.Equal(t, sales.CheckStateOpen, check.State)
	require.Equal(t, int64(50000), check.ChargeVND)
	require.Len(t, check.ChargeAdjustments, 1)
	require.Equal(t, sales.ChargeAdjustmentKindWithdrawal, check.ChargeAdjustments[0].Kind)

	withdrawn := 0
	for _, allocation := range check.Allocations {
		if allocation.MenuItemID == env.TeaID {
			require.True(t, allocation.Withdrawn, "the Tea allocation is withdrawn")
			withdrawn++
		} else {
			require.False(t, allocation.Withdrawn)
		}
	}
	require.Equal(t, 1, withdrawn)
	env.RequireDraftState(t, session.ID, sales.DraftStateCancelled)
	require.Equal(t, 1, env.countAuditEvents(t, sales.EventRoundWithdrawn))

	// The Session can carry on: a new round opens, and the first round is
	// paid, fulfilled and closed without the withdrawn Tea blocking closure.
	_, err = env.TryStartNewDraft(t, session.ID)
	require.NoError(t, err, "a withdrawn round does not block a new one once an Order exists")
	_, _, err = env.payCash(t, checkID, 50000, 50000)
	require.NoError(t, err)
	env.FulfillAll(t, session.ID)
	env.Close(t, session.ID)
}

func TestWithdrawRoundPaid(t *testing.T) {
	env := newRecoveryEnv(t)
	session, checkID := env.stuckRound(t)
	_, _, err := env.payCash(t, checkID, 70000, 70000)
	require.NoError(t, err)

	got, _, err := env.withdrawRound(t, session.ID, uuid.New())
	require.NoError(t, err)

	check := env.findCheck(t, got, checkID)
	require.Equal(t, sales.CheckStateSettled, check.State)
	require.Equal(t, int64(50000), check.ChargeVND)
	require.Equal(t, int64(20000), check.PendingRefundVND)
}

func TestWithdrawRoundRefusals(t *testing.T) {
	env := newRecoveryEnv(t)

	orderless := env.commitDineInDraft(t, 1)
	_, _, err := env.withdrawRound(t, orderless.ID, uuid.New())
	require.ErrorIs(t, err, sales.ErrNothingToWithdraw, "a Session with no Order uses Phase 08's commands")

	submitted := env.commitDineInDraft(t, 1)
	env.Submit(t, submitted.ID)
	_, _, err = env.withdrawRound(t, submitted.ID, uuid.New())
	require.ErrorIs(t, err, sales.ErrNothingToWithdraw, "nothing unsent")

	closed := env.commitDineInDraft(t, 1)
	env.Submit(t, closed.ID)
	_, _, err = env.payCash(t, env.soleCheckID(t, closed.ID), 50000, 50000)
	require.NoError(t, err)
	env.FulfillAll(t, closed.ID)
	env.Close(t, closed.ID)
	_, _, err = env.withdrawRound(t, closed.ID, uuid.New())
	require.ErrorIs(t, err, sales.ErrServiceSessionClosed)
}

func TestWithdrawRoundReplayAndSecondRequest(t *testing.T) {
	env := newRecoveryEnv(t)
	session, checkID := env.stuckRound(t)

	requestID := uuid.New()
	first, _, err := env.withdrawRound(t, session.ID, requestID)
	require.NoError(t, err)
	replay, _, err := env.withdrawRound(t, session.ID, requestID)
	require.NoError(t, err)
	require.Equal(t, env.findCheck(t, first, checkID).ChargeAdjustments[0].ID,
		env.findCheck(t, replay, checkID).ChargeAdjustments[0].ID)

	_, _, err = env.withdrawRound(t, session.ID, uuid.New())
	require.ErrorIs(t, err, sales.ErrNothingToWithdraw)
	require.Equal(t, 1, env.countAuditEvents(t, sales.EventRoundWithdrawn))
}

// A stored charge that disagrees with its facts is a defect: Withdraw Round
// must report it, not recalculate over it.
func TestWithdrawRound_RefusesDriftedCharge(t *testing.T) {
	env := newRecoveryEnv(t)
	session, checkID := env.stuckRound(t)
	_, err := env.DB.Exec(`UPDATE checks SET charge_vnd = charge_vnd + 1000 WHERE id = $1`, checkID)
	require.NoError(t, err)

	_, status, err := env.withdrawRound(t, session.ID, uuid.New())

	require.Equal(t, http.StatusInternalServerError, status)
	require.ErrorIs(t, err, sales.ErrChargeInvariantViolated)
	var chargeVND int64
	require.NoError(t, env.DB.QueryRow(
		`SELECT charge_vnd FROM checks WHERE id = $1`, checkID).Scan(&chargeVND))
	require.Equal(t, int64(71_000), chargeVND, "the drift is left for someone to look at")
}
