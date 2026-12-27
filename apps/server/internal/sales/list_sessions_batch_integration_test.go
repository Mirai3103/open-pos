//go:build integration

package sales_test

import (
	"context"
	"database/sql"
	"os"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/sales"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The list assembles every ACTIVE Session from set-based reads, so its risk is
// one Session's rows landing in another's projection. Each entry must equal the
// same Session read on its own. Both reads share their queries, so order is
// covered separately, by TestListActiveSessionsOrdersCollections.
func TestListActiveSessionsMatchesSingleReads(t *testing.T) {
	env := newVoidEnv(t)
	seedVariedSessions(t, env)

	got, err := sales.NewListActiveSessionsHandler(env.Runner).Handle(context.Background(), env.Actor)
	require.NoError(t, err)

	ids := activeSessionIDs(t, env.DB)
	require.Len(t, got, len(ids))
	for i, id := range ids {
		single := env.GetSessionOK(t, id)
		// Only the single read estimates a draft.
		if single.Draft != nil {
			single.Draft.Estimate = nil
		}
		assert.Equal(t, single, got[i])
	}
	requireVariedShapes(t, got)
}

// Each collection must follow its documented key and not the order the rows were
// written in. The keys are reversed after the first read, so a dropped or
// changed ORDER BY leaves a collection in its old order.
func TestListActiveSessionsOrdersCollections(t *testing.T) {
	env := newVoidEnv(t)

	drafting := env.StartTakeaway(t)
	twoOptionItemID, optionA, optionB := seedItemWithTwoOptions(t, env.DB)
	_, _, err := sales.NewAddDraftItemHandler(env.Runner).
		Handle(context.Background(), env.Actor, sales.AddDraftItemCommand{
			RequestID: uuid.New(), ServiceSessionID: drafting.ID, MenuItemID: twoOptionItemID,
			ModifierOptionIDs: &[]uuid.UUID{optionA, optionB}})
	require.NoError(t, err)
	env.AddDraftItem(t, drafting.ID, env.CoffeeID, nil)
	env.AddDraftItem(t, drafting.ID, env.TeaID, nil)

	billed := env.commitTakeawayDraft(t, 3)

	_, ordered, err := sales.NewStartDineInSessionHandler(env.Runner).
		Handle(context.Background(), env.Actor, sales.StartDineInSessionCommand{
			RequestID: uuid.New(), TableIDs: []uuid.UUID{env.TableID}})
	require.NoError(t, err)
	for round := range 2 {
		if round > 0 {
			_, err = env.TryStartNewDraft(t, ordered.ID)
			require.NoError(t, err)
		}
		env.AddDraftItem(t, ordered.ID, env.TeaID, nil)
		env.Commit(t, ordered.ID)
		env.Submit(t, ordered.ID)
	}

	refunded, _, wasteID, checkID := env.paidTakeawayWastedUnitWithMethod(t, sales.PaymentMethodCash)
	comp := env.compOK(t, env.compCommand(t, wasteID, sales.CompReasonCafeError, nil))
	for _, amount := range []int64{10_000, 5_000} {
		env.refundOK(t, env.refundCommand(checkID, sales.RefundMethodCash,
			env.solePaymentIDForCheck(t, checkID), comp.Comp.ChargeAdjustmentID, amount))
	}

	collections := func() map[string][]uuid.UUID {
		t.Helper()
		sessions, err := sales.NewListActiveSessionsHandler(env.Runner).Handle(context.Background(), env.Actor)
		require.NoError(t, err)
		ids := map[string][]uuid.UUID{}
		for _, session := range sessions {
			switch session.ID {
			case drafting.ID:
				for _, item := range session.Draft.Items {
					ids["draft items"] = append(ids["draft items"], item.ID)
					for _, option := range item.SelectedModifierOptions {
						ids["draft options"] = append(ids["draft options"], option.ID)
					}
				}
			case billed.ID:
				for _, allocation := range session.Checks[0].Allocations {
					ids["allocations"] = append(ids["allocations"], allocation.CommittedItemID)
				}
			case ordered.ID:
				for _, order := range session.Orders {
					ids["orders"] = append(ids["orders"], order.ID)
				}
			case refunded.ID:
				for _, refund := range session.Checks[0].Refunds {
					ids["refunds"] = append(ids["refunds"], refund.ID)
				}
			}
		}
		return ids
	}

	before := collections()
	want := map[string][]uuid.UUID{}
	for name, update := range map[string]string{
		"draft items":   `UPDATE order_draft_items SET created_at = now() - make_interval(secs => $2) WHERE id = $1`,
		"draft options": `UPDATE modifier_options SET name = 'Tuỳ chọn ' || (9 - $2::int) WHERE id = $1`,
		"allocations":   `UPDATE committed_items SET committed_at = now() - make_interval(secs => $2) WHERE id = $1`,
		"orders":        `UPDATE orders SET submitted_at = now() - make_interval(secs => $2) WHERE id = $1`,
		"refunds":       `UPDATE refunds SET created_at = now() - make_interval(secs => $2) WHERE id = $1`,
	} {
		require.Greater(t, len(before[name]), 1, "the fixture needs several %s", name)
		for position, id := range before[name] {
			_, err := env.DB.Exec(update, id, position)
			require.NoError(t, err, name)
		}
		want[name] = slices.Clone(before[name])
		slices.Reverse(want[name])
	}

	assert.Equal(t, want, collections())
}

// The list is refetched by every terminal on every change signal, so its round
// trips must not grow with the number of Sessions, Checks, Payments or Refunds.
func TestListActiveSessionsQueryCountIsConstant(t *testing.T) {
	env := newVoidEnv(t)
	countingDB, counter := openCountingDB(t, env.DB)
	handler := sales.NewListActiveSessionsHandler(
		sales.NewRunner(countingDB, sqlc.New(countingDB)))

	count := func() (int, int64) {
		counter.queries.Store(0)
		got, err := handler.Handle(context.Background(), env.Actor)
		require.NoError(t, err)
		return len(got), counter.queries.Load()
	}

	seedVariedSessions(t, env)
	fewSessions, fewQueries := count()

	seedVariedSessions(t, env)
	seedVariedSessions(t, env)
	manySessions, manyQueries := count()

	t.Logf("%d sessions: %d queries; %d sessions: %d queries",
		fewSessions, fewQueries, manySessions, manyQueries)
	require.Greater(t, manySessions, fewSessions)
	assert.Equal(t, fewQueries, manyQueries)
}

// One Session with a corrupt charge is left out; its neighbours are served
// intact.
func TestListActiveSessionsExcludesChargeViolatingSession(t *testing.T) {
	env := newSalesEnv(t)
	first := env.commitTakeawayDraft(t, 2)
	bad := env.commitTakeawayDraft(t, 2)
	last := env.commitTakeawayDraft(t, 2)

	// The bad Session also carries a second defect behind the first: a later
	// Check whose state contradicts its balance, which is not isolated on its
	// own. Assembly stops at the charge violation, so it never surfaces.
	checkID := env.soleCheckID(t, bad.ID)
	allocations := env.checkAllocations(t, bad.ID, checkID)
	split, _, err := env.splitToNewCheck(t, checkID, []sales.SplitItem{
		{CommittedItemID: allocations[0].CommittedItemID, Quantity: 1},
	})
	require.NoError(t, err)
	settleWithoutPayment(t, env, env.otherCheckID(t, split, checkID))
	_, err = env.DB.Exec(`UPDATE checks SET charge_vnd = charge_vnd + 1 WHERE id = $1`, checkID)
	require.NoError(t, err)

	got, err := sales.NewListActiveSessionsHandler(env.Runner).Handle(context.Background(), env.Actor)
	require.NoError(t, err)

	require.Len(t, got, 2)
	byID := map[uuid.UUID]sales.ServiceSessionResponse{got[0].ID: got[0], got[1].ID: got[1]}
	assert.Equal(t, env.GetSessionOK(t, first.ID), byID[first.ID])
	assert.Equal(t, env.GetSessionOK(t, last.ID), byID[last.ID])

	_, err = env.GetSession(t, bad.ID)
	require.ErrorIs(t, err, sales.ErrChargeInvariantViolated)
}

// Only the charge violation is isolated: any other defect still fails the whole
// list, as it fails the single read.
func TestListActiveSessionsFailsOnSettlementViolation(t *testing.T) {
	env := newSalesEnv(t)
	env.commitTakeawayDraft(t, 2)
	bad := env.commitTakeawayDraft(t, 2)
	settleWithoutPayment(t, env, env.soleCheckID(t, bad.ID))

	_, err := sales.NewListActiveSessionsHandler(env.Runner).Handle(context.Background(), env.Actor)
	require.ErrorIs(t, err, sales.ErrSettlementInvariantViolated)
}

// settleWithoutPayment marks an unpaid Check SETTLED with the evidence the
// database requires, leaving the read-path settlement guard to reject it.
func settleWithoutPayment(t *testing.T, env *salesEnv, checkID uuid.UUID) {
	t.Helper()
	_, err := env.DB.Exec(`
		UPDATE checks SET state = 'SETTLED', settled_at = now(),
		  settled_by_staff_identity_id = $2,
		  settled_during_sales_shift_id = $3,
		  settled_staff_access_session_id = $4
		WHERE id = $1`,
		checkID, env.Actor.StaffID, env.ShiftID, env.Actor.SessionID)
	require.NoError(t, err)
}

// activeSessionIDs returns the ids the list must serve, in its order.
func activeSessionIDs(t *testing.T, db *sql.DB) []uuid.UUID {
	t.Helper()
	rows, err := db.Query(
		`SELECT id FROM service_sessions WHERE state = 'ACTIVE' ORDER BY created_at ASC, id ASC`)
	require.NoError(t, err)
	defer rows.Close()

	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		require.NoError(t, rows.Scan(&id))
		ids = append(ids, id)
	}
	require.NoError(t, rows.Err())
	return ids
}

// seedVariedSessions opens one ACTIVE Session of each shape the projection has
// to assemble. Calling it again adds another full set.
func seedVariedSessions(t *testing.T, env *voidEnv) {
	t.Helper()
	newTable := func() uuid.UUID {
		return seedTable(t, env.DB, "Bàn "+uuid.NewString()[:8])
	}
	dineIn := func(tables ...uuid.UUID) sales.ServiceSessionResponse {
		_, session, err := sales.NewStartDineInSessionHandler(env.Runner).
			Handle(context.Background(), env.Actor, sales.StartDineInSessionCommand{
				RequestID: uuid.New(), TableIDs: tables})
		require.NoError(t, err)
		return session
	}

	// Dine-in over several Tables with a draft holding options, a Size, and
	// a fresh item with an active required Modifier Group so the batch read
	// exercises ListModifierOptionsByGroupIDs without mutating shared fixtures.
	drafting := dineIn(newTable(), newTable(), newTable())
	env.AddDraftItem(t, drafting.ID, env.CoffeeID, nil)
	env.AddDraftItemWithOptions(t, drafting.ID, env.CoffeeID, env.ToppingOptionID)
	env.AddDraftItem(t, drafting.ID, env.SizedItemID, &env.LargeSizeID)
	env.AddDraftItem(t, drafting.ID, env.TeaID, nil)
	reqItemID := seedMenuItem(t, env.DB, "BatchReq "+uuid.NewString()[:8], 30_000)
	reqGroupID := seedRequiredModifierGroup(t, env.DB, "BatchReqG "+uuid.NewString()[:8], 1, 1)
	reqOptID := seedModifierOption(t, env.DB, reqGroupID, "BatchReqOpt "+uuid.NewString()[:8])
	attachGroupToItem(t, env.DB, reqItemID, reqGroupID)
	env.AddDraftItemWithOptions(t, drafting.ID, reqItemID, reqOptID)

	// No Checks, no draft items.
	env.StartTakeaway(t)

	// Committed, so no editable draft at all.
	env.commitTakeawayDraft(t, 3)

	// Several Checks, one of them merged away.
	restructured := env.commitTakeawayDraft(t, 3)
	sourceID := env.soleCheckID(t, restructured.ID)
	allocations := env.checkAllocations(t, restructured.ID, sourceID)
	split, _, err := env.splitToNewCheck(t, sourceID, []sales.SplitItem{
		{CommittedItemID: allocations[0].CommittedItemID, Quantity: 1}})
	require.NoError(t, err)
	survivorID := env.otherCheckID(t, split, sourceID)
	split, _, err = env.splitToNewCheck(t, sourceID, []sales.SplitItem{
		{CommittedItemID: allocations[1].CommittedItemID, Quantity: 1}})
	require.NoError(t, err)
	for _, check := range split.Checks {
		if check.ID != sourceID && check.ID != survivorID {
			_, _, err = env.mergeChecks(t, survivorID, check.ID)
			require.NoError(t, err)
		}
	}

	// Two Payments, one of them voided.
	paying := env.commitTakeawayDraft(t, 2)
	payingCheckID := env.soleCheckID(t, paying.ID)
	_, _, err = env.payCash(t, payingCheckID, 10_000, 20_000)
	require.NoError(t, err)
	reference := "FT-IN-1"
	_, _, err = env.payManualQR(t, payingCheckID, 5_000, true, &reference)
	require.NoError(t, err)
	note := "sai số tiền"
	env.voidOK(t, env.voidCommand(env.paymentIDsForCheck(t, payingCheckID)[0],
		sales.VoidReasonWrongAmount, &note))

	// Two Orders with their Preparation Units, on one Table.
	ordered := dineIn(newTable())
	env.AddDraftItem(t, ordered.ID, env.CoffeeID, nil)
	env.AddDraftItemWithOptions(t, ordered.ID, env.CoffeeID, env.ToppingOptionID)
	env.Commit(t, ordered.ID)
	env.Submit(t, ordered.ID)
	_, err = env.TryStartNewDraft(t, ordered.ID)
	require.NoError(t, err)
	env.AddDraftItem(t, ordered.ID, env.TeaID, nil)
	env.Commit(t, ordered.ID)
	env.Submit(t, ordered.ID)

	// An Adjustment whose Refund has completed.
	_, _, wasteID, checkID := env.paidTakeawayWastedUnitWithMethod(t, sales.PaymentMethodCash)
	comp := env.compOK(t, env.compCommand(t, wasteID, sales.CompReasonCafeError, nil))
	env.refundOK(t, env.refundCommand(checkID, sales.RefundMethodCash,
		env.solePaymentIDForCheck(t, checkID), comp.Comp.ChargeAdjustmentID, 10_000))
	env.refundOK(t, env.refundCommand(checkID, sales.RefundMethodCash,
		env.solePaymentIDForCheck(t, checkID), comp.Comp.ChargeAdjustmentID, 5_000))

	// An Adjustment whose Manual QR Refund is still pending.
	env.pendingManualQRRefund(t)
}

// requireVariedShapes guards the fixture: an equivalence check over Sessions
// that lack these collections would prove nothing about them.
func requireVariedShapes(t *testing.T, sessions []sales.ServiceSessionResponse) {
	t.Helper()
	seen := map[string]bool{}
	for _, session := range sessions {
		seen["several tables"] = seen["several tables"] || len(session.Tables) > 1
		seen["no draft"] = seen["no draft"] || session.Draft == nil
		seen["no checks"] = seen["no checks"] || len(session.Checks) == 0
		seen["several checks"] = seen["several checks"] || len(session.Checks) > 2
		seen["several orders"] = seen["several orders"] || len(session.Orders) > 1
		seen["units"] = seen["units"] || len(session.PreparationUnits) > 1
		if session.Draft != nil {
			for _, item := range session.Draft.Items {
				seen["draft options"] = seen["draft options"] || len(item.SelectedModifierOptions) > 0
			}
		}
		for _, check := range session.Checks {
			seen["merged check"] = seen["merged check"] || check.State == sales.CheckStateMerged
			seen["adjustment"] = seen["adjustment"] || len(check.ChargeAdjustments) > 0
			for _, allocation := range check.Allocations {
				seen["committed modifiers"] = seen["committed modifiers"] || len(allocation.Modifiers) > 0
				seen["submitted allocation"] = seen["submitted allocation"] || allocation.Submitted
			}
			for _, payment := range check.Payments {
				seen["void"] = seen["void"] || payment.Void != nil
			}
			for _, refund := range check.Refunds {
				seen["pending refund"] = seen["pending refund"] || refund.State == sales.RefundStatePending
				seen["completed refund"] = seen["completed refund"] || refund.State == sales.RefundStateCompleted
			}
		}
	}
	for _, shape := range []string{
		"several tables", "no draft", "no checks", "several checks", "several orders", "units",
		"draft options", "merged check", "adjustment", "committed modifiers",
		"submitted allocation", "void", "pending refund", "completed refund",
	} {
		assert.True(t, seen[shape], "the fixture must include: %s", shape)
	}
}

// queryCounter counts the statements a pool sends to PostgreSQL, transaction
// control included.
type queryCounter struct{ queries atomic.Int64 }

func (c *queryCounter) TraceQueryStart(ctx context.Context, _ *pgx.Conn,
	_ pgx.TraceQueryStartData,
) context.Context {
	c.queries.Add(1)
	return ctx
}

func (c *queryCounter) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// openCountingDB opens a second, traced pool on the database the shared pool is
// bound to.
func openCountingDB(t *testing.T, db *sql.DB) (*sql.DB, *queryCounter) {
	t.Helper()
	var name string
	require.NoError(t, db.QueryRow(`SELECT current_database()`).Scan(&name))

	config, err := pgx.ParseConfig(os.Getenv("TEST_DATABASE_URL"))
	require.NoError(t, err)
	counter := &queryCounter{}
	config.Database = name
	config.Tracer = counter

	countingDB := stdlib.OpenDB(*config)
	t.Cleanup(func() { assert.NoError(t, countingDB.Close()) })
	return countingDB, counter
}
