//go:build integration

package sales_test

import (
	"context"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/sales"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func startDineIn(t *testing.T, runner *sales.Runner, actor sales.Actor,
	requestID uuid.UUID, tableIDs ...uuid.UUID,
) (int, sales.ServiceSessionResponse, error) {
	t.Helper()
	return sales.NewStartDineInSessionHandler(runner).Handle(
		context.Background(), actor,
		sales.StartDineInSessionCommand{RequestID: requestID, TableIDs: tableIDs})
}

func TestStartDineInAssignsTablesInSelectionOrder(t *testing.T) {
	db, q := openSalesTestDB(t)
	truncateSalesTables(t, db)
	runner := sales.NewRunner(db, q)

	actor := seedActor(t, q, []string{"CASHIER"})
	seedOpenShift(t, q, actor.StaffID)
	t1 := seedTable(t, db, "Bàn 1")
	t2 := seedTable(t, db, "Bàn 2")

	// Pass the Tables in reverse id order to prove selection order, not id
	// order, drives the assignment sequence.
	status, resp, err := startDineIn(t, runner, actor, uuid.New(), t2, t1)
	require.NoError(t, err)
	assert.Equal(t, 201, status)
	assert.Equal(t, sales.ModeDineIn, resp.ServiceMode)
	require.Len(t, resp.Tables, 2)
	assert.Equal(t, t2, resp.Tables[0].ID, "tables are projected in assignment sequence")
	assert.Equal(t, t1, resp.Tables[1].ID)

	assertAuditEvent(t, db, sales.EventDineInServiceSessionStarted, 1)
	assertAuditEvent(t, db, sales.EventTableAssignmentCreated, 2)
}

func TestStartDineInRejectsBadSelections(t *testing.T) {
	db, q := openSalesTestDB(t)
	truncateSalesTables(t, db)
	runner := sales.NewRunner(db, q)

	actor := seedActor(t, q, []string{"CASHIER"})
	seedOpenShift(t, q, actor.StaffID)
	t1 := seedTable(t, db, "Bàn 1")

	t.Run("duplicate id", func(t *testing.T) {
		_, _, err := startDineIn(t, runner, actor, uuid.New(), t1, t1)
		require.ErrorIs(t, err, sales.ErrTableSelectionDuplicate)
	})

	t.Run("unknown table", func(t *testing.T) {
		_, _, err := startDineIn(t, runner, actor, uuid.New(), uuid.New())
		require.ErrorIs(t, err, sales.ErrTableNotFound)
	})

	t.Run("unavailable table", func(t *testing.T) {
		unavailable := seedTable(t, db, "Bàn hỏng")
		_, err := db.Exec(`UPDATE tables SET available = false WHERE id = $1`, unavailable)
		require.NoError(t, err)

		_, _, err = startDineIn(t, runner, actor, uuid.New(), unavailable)
		require.ErrorIs(t, err, sales.ErrTableUnavailable)
	})

	var sessions int
	require.NoError(t, db.QueryRow(`SELECT count(*) FROM service_sessions`).Scan(&sessions))
	assert.Equal(t, 0, sessions, "every rejected open must create nothing")
}

// CONTEXT.md: a Table "may be associated with one or more active Service
// Sessions". Exclusive occupancy is not a rule of this system.
func TestTwoActiveSessionsMayShareATable(t *testing.T) {
	db, q := openSalesTestDB(t)
	truncateSalesTables(t, db)
	runner := sales.NewRunner(db, q)

	actor := seedActor(t, q, []string{"CASHIER"})
	seedOpenShift(t, q, actor.StaffID)
	t1 := seedTable(t, db, "Bàn 1")

	_, first, err := startDineIn(t, runner, actor, uuid.New(), t1)
	require.NoError(t, err)

	_, second, err := startDineIn(t, runner, actor, uuid.New(), t1)
	require.NoError(t, err, "a second Session may occupy the same Table")
	assert.NotEqual(t, first.ID, second.ID)
}

// Table id order must not change the idempotency fingerprint: selection order
// is presentation, not a different request.
func TestDineInFingerprintIgnoresTableOrder(t *testing.T) {
	db, q := openSalesTestDB(t)
	truncateSalesTables(t, db)
	runner := sales.NewRunner(db, q)

	actor := seedActor(t, q, []string{"CASHIER"})
	seedOpenShift(t, q, actor.StaffID)
	t1 := seedTable(t, db, "Bàn 1")
	t2 := seedTable(t, db, "Bàn 2")

	requestID := uuid.New()
	_, first, err := startDineIn(t, runner, actor, requestID, t1, t2)
	require.NoError(t, err)

	_, replay, err := startDineIn(t, runner, actor, requestID, t2, t1)
	require.NoError(t, err, "the same Table set in a different order is the same request")
	assert.Equal(t, first.ID, replay.ID)
}

func TestStartDineInWithoutTables(t *testing.T) {
	db, q := openSalesTestDB(t)
	truncateSalesTables(t, db)
	runner := sales.NewRunner(db, q)

	actor := seedActor(t, q, []string{"CASHIER"})
	seedOpenShift(t, q, actor.StaffID)

	requestID := uuid.New()
	status, resp, err := startDineIn(t, runner, actor, requestID)
	require.NoError(t, err)
	assert.Equal(t, 201, status)
	assert.Equal(t, sales.ModeDineIn, resp.ServiceMode)
	require.NotNil(t, resp.Tables)
	assert.Empty(t, resp.Tables)
	assertAuditEvent(t, db, sales.EventDineInServiceSessionStarted, 1)
	assertAuditEvent(t, db, sales.EventTableAssignmentCreated, 0)

	// nil and [] are the same request
	_, replay, err := sales.NewStartDineInSessionHandler(runner).Handle(context.Background(), actor,
		sales.StartDineInSessionCommand{RequestID: requestID, TableIDs: []uuid.UUID{}})
	require.NoError(t, err)
	assert.Equal(t, resp.ID, replay.ID)

	var tableIDs string
	require.NoError(t, db.QueryRow(`SELECT details->>'table_ids' FROM audit_events WHERE event_type = $1`,
		sales.EventDineInServiceSessionStarted).Scan(&tableIDs))
	assert.Equal(t, "[]", tableIDs)
}

func TestDineInWithoutTableFullService(t *testing.T) {
	t.Run("starts without a table, assigns one after submit, adds second round, and closes", func(t *testing.T) {
		env := newSalesEnv(t)

		status, session, err := startDineIn(t, env.Runner, env.Actor, uuid.New())
		require.NoError(t, err)
		require.Equal(t, 201, status)
		assert.Equal(t, sales.ModeDineIn, session.ServiceMode)
		assert.Empty(t, session.Tables)

		env.AddDraftItem(t, session.ID, env.CoffeeID, nil)
		env.Commit(t, session.ID)
		submitted := env.Submit(t, session.ID)
		assert.Len(t, submitted.Orders, 1)

		assigned, err := setTables(t, env.Runner, env.Actor, session.ID, uuid.New(), env.TableID)
		require.NoError(t, err)
		require.Len(t, assigned.Tables, 1)
		assert.Equal(t, env.TableID, assigned.Tables[0].ID)

		_, err = env.TryStartNewDraft(t, session.ID)
		require.NoError(t, err)
		env.AddDraftItem(t, session.ID, env.TeaID, nil)
		env.Commit(t, session.ID)
		env.Submit(t, session.ID)

		checkID := env.soleCheckID(t, session.ID)
		charge := env.checkCharge(t, checkID)
		_, _, err = env.payCash(t, checkID, charge, charge)
		require.NoError(t, err)

		env.FulfillAll(t, session.ID)
		sale := env.Close(t, session.ID)
		assert.Equal(t, sales.CompletedSaleStateCompleted, sale.State)
		assert.Len(t, sale.Orders, 2)
	})

	t.Run("completes full service without ever assigning a table", func(t *testing.T) {
		env := newSalesEnv(t)

		status, session, err := startDineIn(t, env.Runner, env.Actor, uuid.New())
		require.NoError(t, err)
		require.Equal(t, 201, status)
		assert.Empty(t, session.Tables)

		env.AddDraftItem(t, session.ID, env.CoffeeID, nil)
		env.Commit(t, session.ID)
		env.Submit(t, session.ID)

		checkID := env.soleCheckID(t, session.ID)
		charge := env.checkCharge(t, checkID)
		_, _, err = env.payCash(t, checkID, charge, charge)
		require.NoError(t, err)

		env.FulfillAll(t, session.ID)
		sale := env.Close(t, session.ID)
		assert.Equal(t, sales.CompletedSaleStateCompleted, sale.State)
		require.NotNil(t, sale.TableNames)
		assert.Empty(t, sale.TableNames)
	})
}
