//go:build integration

package sales_test

import (
	"context"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/Mirai3103/open-pos/apps/server/internal/sales"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setServiceMode(t *testing.T, runner *sales.Runner, actor sales.Actor,
	sessionID uuid.UUID, mode string,
) (int, sales.ServiceSessionResponse, error) {
	t.Helper()
	return sales.NewSetServiceModeHandler(runner).Handle(
		context.Background(), actor,
		sales.SetServiceModeCommand{
			RequestID:        uuid.New(),
			ServiceSessionID: sessionID,
			ServiceMode:      mode,
		})
}

func TestSetServiceModeKeepsNumberAndItems(t *testing.T) {
	env := newSalesEnv(t)
	ctx := context.Background()

	session := env.StartTakeaway(t)
	added := env.AddDraftItem(t, session.ID, env.CoffeeID, nil)
	itemID := added.Draft.Items[0].ID

	qty := int32(2)
	_, _, err := sales.NewSetDraftItemQuantityHandler(env.Runner).Handle(ctx, env.Actor,
		sales.SetDraftItemQuantityCommand{
			RequestID:        uuid.New(),
			ServiceSessionID: session.ID,
			DraftItemID:      itemID,
			Quantity:         &qty,
		})
	require.NoError(t, err)

	note := "Ít đá"
	_, original, err := sales.NewSetDraftItemNoteHandler(env.Runner).Handle(ctx, env.Actor,
		sales.SetDraftItemNoteCommand{
			RequestID:        uuid.New(),
			ServiceSessionID: session.ID,
			DraftItemID:      itemID,
			PreparationNote:  &note,
		})
	require.NoError(t, err)

	status, dineIn, err := setServiceMode(t, env.Runner, env.Actor, session.ID, sales.ModeDineIn)
	require.NoError(t, err)
	assert.Equal(t, 200, status)
	assert.Equal(t, sales.ModeDineIn, dineIn.ServiceMode)
	assert.Equal(t, original.ID, dineIn.ID)
	assert.Equal(t, original.ServiceNumber, dineIn.ServiceNumber)
	assert.Equal(t, original.Draft, dineIn.Draft)
	require.NotNil(t, dineIn.Tables)
	assert.Empty(t, dineIn.Tables)

	status, back, err := setServiceMode(t, env.Runner, env.Actor, session.ID, sales.ModeTakeaway)
	require.NoError(t, err)
	assert.Equal(t, 200, status)
	assert.Equal(t, sales.ModeTakeaway, back.ServiceMode)
	assert.Equal(t, original.ID, back.ID)
	assert.Equal(t, original.ServiceNumber, back.ServiceNumber)
	assert.Equal(t, original.Draft, back.Draft)

	assertAuditEvent(t, env.DB, sales.EventServiceModeChanged, 2)
}

func TestSetServiceModeToTakeawayReleasesTables(t *testing.T) {
	env := newSalesEnv(t)
	t2 := seedTable(t, env.DB, "Bàn 2")

	_, session, err := startDineIn(t, env.Runner, env.Actor, uuid.New(), env.TableID, t2)
	require.NoError(t, err)
	require.Len(t, session.Tables, 2)

	status, updated, err := setServiceMode(t, env.Runner, env.Actor, session.ID, sales.ModeTakeaway)
	require.NoError(t, err)
	assert.Equal(t, 200, status)
	assert.Equal(t, sales.ModeTakeaway, updated.ServiceMode)
	require.NotNil(t, updated.Tables)
	assert.Empty(t, updated.Tables)

	assertAuditEvent(t, env.DB, sales.EventServiceModeChanged, 1)
	assertAuditEvent(t, env.DB, sales.EventTableAssignmentReleased, 2)
}

func TestSetServiceModeRefusedOnceCommitted(t *testing.T) {
	t.Run("committed and unpaid", func(t *testing.T) {
		env := newSalesEnv(t)
		session := env.commitDineInDraft(t, 1)

		_, _, err := setServiceMode(t, env.Runner, env.Actor, session.ID, sales.ModeTakeaway)
		require.ErrorIs(t, err, sales.ErrServiceModeLocked)

		got := env.GetSessionOK(t, session.ID)
		assert.Equal(t, sales.ModeDineIn, got.ServiceMode)
		assert.Len(t, got.Tables, 1)
	})

	t.Run("paid", func(t *testing.T) {
		env := newSalesEnv(t)
		session := env.commitDineInDraft(t, 1)
		checkID := env.soleCheckID(t, session.ID)
		charge := env.checkCharge(t, checkID)
		_, _, err := env.payCash(t, checkID, charge, charge)
		require.NoError(t, err)

		_, _, err = setServiceMode(t, env.Runner, env.Actor, session.ID, sales.ModeTakeaway)
		require.ErrorIs(t, err, sales.ErrServiceModeLocked)

		got := env.GetSessionOK(t, session.ID)
		assert.Equal(t, sales.ModeDineIn, got.ServiceMode)
		assert.Len(t, got.Tables, 1)
	})

	t.Run("submitted", func(t *testing.T) {
		env := newSalesEnv(t)
		session := env.commitDineInDraft(t, 1)
		env.Submit(t, session.ID)

		_, _, err := setServiceMode(t, env.Runner, env.Actor, session.ID, sales.ModeTakeaway)
		require.ErrorIs(t, err, sales.ErrServiceModeLocked)

		got := env.GetSessionOK(t, session.ID)
		assert.Equal(t, sales.ModeDineIn, got.ServiceMode)
		assert.Len(t, got.Tables, 1)
	})
}

func TestSetServiceModeSameModeIsANoOp(t *testing.T) {
	t.Run("drafting takeaway stays takeaway with no audit event", func(t *testing.T) {
		env := newSalesEnv(t)
		session := env.StartTakeaway(t)

		status, got, err := setServiceMode(t, env.Runner, env.Actor, session.ID, sales.ModeTakeaway)
		require.NoError(t, err)
		assert.Equal(t, 200, status)
		assert.Equal(t, sales.ModeTakeaway, got.ServiceMode)
		assertAuditEvent(t, env.DB, sales.EventServiceModeChanged, 0)
	})

	t.Run("dine-in session with an order still succeeds as no-op", func(t *testing.T) {
		env := newSalesEnv(t)
		session := env.commitDineInDraft(t, 1)
		env.Submit(t, session.ID)

		status, got, err := setServiceMode(t, env.Runner, env.Actor, session.ID, sales.ModeDineIn)
		require.NoError(t, err)
		assert.Equal(t, 200, status)
		assert.Equal(t, sales.ModeDineIn, got.ServiceMode)
		assertAuditEvent(t, env.DB, sales.EventServiceModeChanged, 0)
	})
}

func TestSetServiceModeRefusesEndedSessionAndClosedShift(t *testing.T) {
	t.Run("ended session", func(t *testing.T) {
		env := newSalesEnv(t)
		session := readyToClose(t, env, 1)
		env.Close(t, session.ID)

		_, _, err := setServiceMode(t, env.Runner, env.Actor, session.ID, sales.ModeTakeaway)
		require.ErrorIs(t, err, sales.ErrServiceSessionClosed)
	})

	t.Run("closed shift", func(t *testing.T) {
		env := newSalesEnv(t)
		session := env.StartTakeaway(t)
		env.CloseShift(t)

		_, _, err := setServiceMode(t, env.Runner, env.Actor, session.ID, sales.ModeDineIn)
		require.ErrorIs(t, err, sales.ErrOpenShiftRequired)
	})
}

func TestSetServiceModeRejectsUnknownMode(t *testing.T) {
	env := newSalesEnv(t)
	session := env.StartTakeaway(t)

	for _, bad := range []string{"DELIVERY", ""} {
		_, _, err := setServiceMode(t, env.Runner, env.Actor, session.ID, bad)
		require.ErrorIs(t, err, response.ErrInvalid, "mode %q must be rejected", bad)
	}
}

func TestSwitchedSessionSubmitsUnpaid(t *testing.T) {
	env := newSalesEnv(t)
	session := env.StartTakeaway(t)
	env.AddDraftItem(t, session.ID, env.CoffeeID, nil)

	_, _, err := setServiceMode(t, env.Runner, env.Actor, session.ID, sales.ModeDineIn)
	require.NoError(t, err)

	env.Commit(t, session.ID)
	submitted := env.Submit(t, session.ID)
	assert.Equal(t, sales.ModeDineIn, submitted.ServiceMode)
	assert.Len(t, submitted.Orders, 1)
	assert.Empty(t, submitted.Tables)
}
