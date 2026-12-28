//go:build integration

package sales_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/preparation"
	"github.com/Mirai3103/open-pos/apps/server/internal/sales"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// requireDiscounted requires the Check's charge, and that its discounts and
// live adjustments make up exactly the difference between the menu price of its
// allocations and it.
func (e *salesEnv) requireDiscounted(t *testing.T, check sales.CheckResponse, chargeVND int64) {
	t.Helper()
	var baseVND, discountVND, adjustedVND, foreign int64
	require.NoError(t, e.DB.QueryRow(`
		SELECT COALESCE(sum(ca.quantity * ci.unit_price_vnd), 0)
		FROM charge_allocations AS ca
		JOIN committed_items AS ci ON ci.id = ca.committed_item_id
		WHERE ca.check_id = $1`, check.ID).Scan(&baseVND))
	require.NoError(t, e.DB.QueryRow(`
		SELECT COALESCE(sum(a.amount_vnd), 0),
		       count(*) FILTER (WHERE ca.check_id <> d.check_id)
		FROM check_discounts AS d
		JOIN check_discount_allocations AS a ON a.check_discount_id = d.id
		JOIN charge_allocations AS ca ON ca.id = a.charge_allocation_id
		WHERE d.check_id = $1`, check.ID).Scan(&discountVND, &foreign))
	require.NoError(t, e.DB.QueryRow(`
		SELECT COALESCE(sum(amount_vnd), 0) FROM charge_adjustments
		WHERE check_id = $1 AND scope = 'LIVE_CHECK'`, check.ID).Scan(&adjustedVND))
	assert.Equal(t, chargeVND, check.ChargeVND, "charge")
	assert.Equal(t, baseVND-adjustedVND-check.ChargeVND, discountVND,
		"sum(discounts) == base - adjustments - charge")
	assert.Zero(t, foreign, "every discount sits with its allocation's Check")
}

func (e *salesEnv) evaluatedAt(t *testing.T, checkID uuid.UUID) time.Time {
	t.Helper()
	var at time.Time
	require.NoError(t, e.DB.QueryRow(
		`SELECT discount_evaluated_at FROM checks WHERE id = $1`, checkID).Scan(&at))
	return at
}

// openedAt moves a Check's opening time.
func (e *salesEnv) openedAt(t *testing.T, checkID uuid.UUID, at time.Time) {
	t.Helper()
	e.exec(t, `UPDATE checks SET discount_evaluated_at = $2 WHERE id = $1`, checkID, at)
}

// takeaway commits one round of the items on a new takeaway Session and returns
// its sole Check.
func (e *salesEnv) takeaway(t *testing.T, items ...uuid.UUID) sales.CheckResponse {
	t.Helper()
	session := e.StartTakeaway(t)
	return e.commitRound(t, session.ID, items...).Checks[0]
}

// dineIn commits and submits one round of the items on a new dine-in Session.
func (e *salesEnv) dineIn(t *testing.T, tableID uuid.UUID, items ...uuid.UUID) sales.ServiceSessionResponse {
	t.Helper()
	session := e.StartDineIn(t, tableID)
	e.commitRound(t, session.ID, items...)
	return e.Submit(t, session.ID)
}

func splitOff(t *testing.T, check sales.CheckResponse, menuItemID uuid.UUID, quantity int32,
) []sales.SplitItem {
	t.Helper()
	for _, a := range check.Allocations {
		if a.MenuItemID == menuItemID {
			return []sales.SplitItem{{CommittedItemID: a.CommittedItemID, Quantity: quantity}}
		}
	}
	require.FailNow(t, "no allocation of the item")
	return nil
}

func TestSplit_RecalculatesBothChecks(t *testing.T) {
	env := newSalesEnv(t)
	menu := seedDiscountMenu(t, env)
	env.seedPromotion(t, promoSeed{Scope: "BILL", Kind: "PERCENT", Value: 10, MinBill: ptr(150_000)})
	source := env.takeaway(t, menu.coffee, menu.cake)
	require.Equal(t, int64(135_000), source.ChargeVND)

	got, _, err := env.splitToNewCheck(t, source.ID, splitOff(t, source, menu.coffee, 1))
	require.NoError(t, err)

	destinationID := env.otherCheckID(t, got, source.ID)
	env.requireDiscounted(t, env.findCheck(t, got, source.ID), 100_000)
	env.requireDiscounted(t, env.findCheck(t, got, destinationID), 50_000)
}

func TestSplit_NewCheckKeepsOpeningTime(t *testing.T) {
	env := newSalesEnv(t)
	menu := seedDiscountMenu(t, env)
	yesterday := time.Now().Add(-24 * time.Hour).Truncate(time.Microsecond)
	env.seedPromotion(t, promoSeed{Scope: "BILL", Kind: "PERCENT", Value: 10,
		Windows: cafeDay(yesterday)})
	source := env.takeaway(t, menu.coffee, menu.cake)
	env.openedAt(t, source.ID, yesterday)

	got, _, err := env.splitToNewCheck(t, source.ID, splitOff(t, source, menu.coffee, 1))
	require.NoError(t, err)

	destinationID := env.otherCheckID(t, got, source.ID)
	assert.True(t, yesterday.Equal(env.evaluatedAt(t, destinationID)))
	env.requireDiscounted(t, env.findCheck(t, got, source.ID), 90_000)
	env.requireDiscounted(t, env.findCheck(t, got, destinationID), 45_000)
}

func TestSplit_PartialQuantityOfDiscountedLine(t *testing.T) {
	env := newSalesEnv(t)
	menu := seedDiscountMenu(t, env)
	env.seedPromotion(t, promoSeed{Scope: "ITEM", Kind: "PERCENT", Value: 50,
		ItemIDs: []uuid.UUID{menu.coffee}})
	source := env.takeaway(t, menu.coffee, menu.coffee)
	require.Equal(t, int64(50_000), source.ChargeVND)

	// The moved unit's menu price equals the whole discounted charge.
	got, _, err := env.splitToNewCheck(t, source.ID, splitOff(t, source, menu.coffee, 1))
	require.NoError(t, err)
	destinationID := env.otherCheckID(t, got, source.ID)
	env.requireDiscounted(t, env.findCheck(t, got, source.ID), 25_000)
	env.requireDiscounted(t, env.findCheck(t, got, destinationID), 25_000)

	_, _, err = env.splitToExistingCheck(t, source.ID, destinationID,
		splitOff(t, source, menu.coffee, 1))
	require.ErrorIs(t, err, sales.ErrSplitSourceWouldBeEmpty)
}

func TestSplit_CheckDiscountedToZeroSettles(t *testing.T) {
	env := newSalesEnv(t)
	menu := seedDiscountMenu(t, env)
	env.seedPromotion(t, promoSeed{Scope: "BILL", Kind: "FIXED", Value: 50_000, MaxBill: ptr(60_000)})
	source := env.takeaway(t, menu.coffee, menu.cake)

	got, _, err := env.splitToNewCheck(t, source.ID, splitOff(t, source, menu.coffee, 1))
	require.NoError(t, err)

	destination := env.findCheck(t, got, env.otherCheckID(t, got, source.ID))
	env.requireDiscounted(t, destination, 0)
	assert.Equal(t, sales.CheckStateSettled, destination.State)
	assert.True(t, isLocked(t, env, destination.ID))
	env.requireDiscounted(t, env.findCheck(t, got, source.ID), 100_000)
}

func TestMergeChecks_UsesEarliestTimeAndRecalculates(t *testing.T) {
	env := newSalesEnv(t)
	menu := seedDiscountMenu(t, env)
	yesterday := time.Now().Add(-24 * time.Hour).Truncate(time.Microsecond)
	env.seedPromotion(t, promoSeed{Scope: "ITEM", Kind: "PERCENT", Value: 20,
		ItemIDs: []uuid.UUID{menu.coffee}})
	env.seedPromotion(t, promoSeed{Scope: "BILL", Kind: "PERCENT", Value: 10,
		Windows: cafeDay(yesterday)})
	source := env.takeaway(t, menu.coffee, menu.coffee, menu.cake)
	got, _, err := env.splitToNewCheck(t, source.ID, splitOff(t, source, menu.coffee, 1))
	require.NoError(t, err)
	other := env.otherCheckID(t, got, source.ID)
	env.openedAt(t, source.ID, yesterday)

	// The later Check survives, so the earlier time must travel to it, and the
	// shared coffee line combines into one allocation.
	got, _, err = env.mergeChecks(t, other, source.ID)
	require.NoError(t, err)

	survivor := env.findCheck(t, got, other)
	assert.True(t, yesterday.Equal(env.evaluatedAt(t, other)))
	env.requireDiscounted(t, survivor, 162_000)
	env.requireDiscounted(t, env.findCheck(t, got, source.ID), 0)
}

func TestSessionMerge_UnlockedRecalculates(t *testing.T) {
	env := newSalesEnv(t)
	menu := seedDiscountMenu(t, env)
	env.seedPromotion(t, promoSeed{Scope: "ITEM", Kind: "PERCENT", Value: 20,
		ItemIDs: []uuid.UUID{menu.coffee}})
	env.seedPromotion(t, promoSeed{Scope: "BILL", Kind: "PERCENT", Value: 10, MinBill: ptr(150_000)})
	b := env.dineIn(t, env.TableID, menu.cake)
	a := env.dineIn(t, seedTable(t, env.DB, "Bàn 2"), menu.coffee, menu.cake)
	survivorID := env.soleCheckID(t, b.ID)
	absorbedID := env.soleCheckID(t, a.ID)
	earlier := time.Now().Add(-time.Hour).Truncate(time.Microsecond)
	env.openedAt(t, absorbedID, earlier)

	got, _, err := env.mergeSessions(t, a.ID, b.ID)
	require.NoError(t, err)

	// 250,000 menu price, 10,000 off the coffee, then 10% of 240,000.
	env.requireDiscounted(t, env.findCheck(t, got, survivorID), 216_000)
	env.requireDiscounted(t, env.findCheck(t, got, absorbedID), 0)
	assert.True(t, earlier.Equal(env.evaluatedAt(t, survivorID)))
	assert.False(t, isLocked(t, env, survivorID))
}

func TestSessionMerge_DiscountedToZeroSettles(t *testing.T) {
	env := newSalesEnv(t)
	menu := seedDiscountMenu(t, env)
	env.seedPromotion(t, promoSeed{Scope: "BILL", Kind: "FIXED", Value: 200_000, MinBill: ptr(200_000)})
	b := env.dineIn(t, env.TableID, menu.cake)
	a := env.dineIn(t, seedTable(t, env.DB, "Bàn 2"), menu.cake)
	survivorID := env.soleCheckID(t, b.ID)

	got, _, err := env.mergeSessions(t, a.ID, b.ID)
	require.NoError(t, err)

	survivor := env.findCheck(t, got, survivorID)
	env.requireDiscounted(t, survivor, 0)
	assert.Equal(t, sales.CheckStateSettled, survivor.State)
}

// lockCheck fixes a Check's discounts, as a since-voided Payment leaves it.
func (e *salesEnv) lockCheck(t *testing.T, checkID uuid.UUID) {
	t.Helper()
	require.NoError(t, e.Queries.LockCheckDiscounts(context.Background(), sqlc.LockCheckDiscountsParams{
		ID: checkID, LockedAt: time.Now(),
	}))
}

func TestSessionMerge_LockedCheckMovesDiscountsUnchanged(t *testing.T) {
	env := newSalesEnv(t)
	menu := seedDiscountMenu(t, env)
	env.seedPromotion(t, promoSeed{Scope: "ITEM", Kind: "PERCENT", Value: 20,
		ItemIDs: []uuid.UUID{menu.coffee}})
	env.seedPromotion(t, promoSeed{Scope: "BILL", Kind: "PERCENT", Value: 10, MinBill: ptr(150_000)})
	b := env.dineIn(t, env.TableID, menu.cake)
	a := env.dineIn(t, seedTable(t, env.DB, "Bàn 2"), menu.coffee)
	survivorID := env.soleCheckID(t, b.ID)
	absorbedID := env.soleCheckID(t, a.ID)
	env.lockCheck(t, absorbedID)

	got, _, err := env.mergeSessions(t, a.ID, b.ID)
	require.NoError(t, err)

	// The combined bill would pass the minimum, but nothing is recalculated.
	survivor := env.findCheck(t, got, survivorID)
	env.requireDiscounted(t, survivor, 140_000)
	require.Len(t, survivor.Discounts, 1)
	assert.Equal(t, int64(10_000), discountOf(t, survivor, "ITEM").AmountVND)
	env.requireDiscounted(t, env.findCheck(t, got, absorbedID), 0)
	assert.True(t, survivor.DiscountsLocked, "a lock with no Payment of its own reaches the client")
	assert.True(t, isLocked(t, env, survivorID))
}

func TestSessionMerge_UnlockedIntoLockedKeepsBothDiscounts(t *testing.T) {
	env := newSalesEnv(t)
	menu := seedDiscountMenu(t, env)
	env.seedPromotion(t, promoSeed{Scope: "BILL", Kind: "PERCENT", Value: 10})
	b := env.dineIn(t, env.TableID, menu.cake)
	a := env.dineIn(t, seedTable(t, env.DB, "Bàn 2"), menu.coffee)
	survivorID := env.soleCheckID(t, b.ID)
	env.lockCheck(t, survivorID)

	got, _, err := env.mergeSessions(t, a.ID, b.ID)
	require.NoError(t, err)

	survivor := env.findCheck(t, got, survivorID)
	env.requireDiscounted(t, survivor, 135_000)
	require.Len(t, survivor.Discounts, 2)
	assert.ElementsMatch(t, []int64{10_000, 5_000},
		[]int64{survivor.Discounts[0].AmountVND, survivor.Discounts[1].AmountVND})
	assert.True(t, isLocked(t, env, survivorID))
}

// cancelUnit cancels the Session's Preparation Unit of the item.
func (e *salesEnv) cancelUnit(t *testing.T, sessionID, menuItemID uuid.UUID) {
	t.Helper()
	var unitID uuid.UUID
	require.NoError(t, e.DB.QueryRow(`
		SELECT pu.id FROM preparation_units AS pu
		JOIN order_items AS oi ON oi.id = pu.order_item_id
		JOIN orders AS o ON o.id = oi.order_id
		JOIN committed_items AS ci ON ci.id = oi.committed_item_id
		WHERE o.service_session_id = $1 AND ci.menu_item_id = $2`,
		sessionID, menuItemID).Scan(&unitID))
	_, _, err := preparation.NewCancelUnitsHandler(preparation.NewRunner(e.DB, e.Queries)).
		Handle(context.Background(), prepActor(e.Actor), preparation.CancelUnitsCommand{
			RequestID:          uuid.New(),
			PreparationUnitIDs: []uuid.UUID{unitID},
			Kind:               preparation.CancelKindCancellation,
			Reason:             preparation.ReasonCustomerRequest,
		})
	require.NoError(t, err)
}

func TestSessionMerge_UnlockedRecalculatesAroundACancellation(t *testing.T) {
	env := newSalesEnv(t)
	menu := seedDiscountMenu(t, env)
	env.seedPromotion(t, promoSeed{Scope: "BILL", Kind: "PERCENT", Value: 10})
	b := env.dineIn(t, env.TableID, menu.cake)
	a := env.dineIn(t, seedTable(t, env.DB, "Bàn 2"), menu.coffee, menu.cake)
	survivorID := env.soleCheckID(t, b.ID)
	env.cancelUnit(t, a.ID, menu.coffee)

	got, _, err := env.mergeSessions(t, a.ID, b.ID)
	require.NoError(t, err)

	// 250,000 menu price, 50,000 cancelled, 10% of the 200,000 left.
	env.requireDiscounted(t, env.findCheck(t, got, survivorID), 180_000)
}

func TestSessionMerge_LockedMovesDiscountsBesideACancellation(t *testing.T) {
	env := newSalesEnv(t)
	menu := seedDiscountMenu(t, env)
	env.seedPromotion(t, promoSeed{Scope: "ITEM", Kind: "PERCENT", Value: 20,
		ItemIDs: []uuid.UUID{menu.coffee}})
	b := env.dineIn(t, env.TableID, menu.cake)
	a := env.dineIn(t, seedTable(t, env.DB, "Bàn 2"), menu.coffee, menu.cake)
	survivorID := env.soleCheckID(t, b.ID)
	// The cancelled cake carries no discount of its own.
	env.cancelUnit(t, a.ID, menu.cake)
	env.lockCheck(t, env.soleCheckID(t, a.ID))

	got, _, err := env.mergeSessions(t, a.ID, b.ID)
	require.NoError(t, err)

	survivor := env.findCheck(t, got, survivorID)
	env.requireDiscounted(t, survivor, 140_000)
	assert.Equal(t, int64(10_000), discountOf(t, survivor, "ITEM").AmountVND)
	assert.True(t, isLocked(t, env, survivorID))
}

func TestSessionMerge_VoidedPaymentForbidsSplitAndCheckMerge(t *testing.T) {
	env := newVoidEnv(t)
	menu := seedDiscountMenu(t, env.salesEnv)
	env.seedPromotion(t, promoSeed{Scope: "BILL", Kind: "PERCENT", Value: 10})
	b := env.dineIn(t, env.TableID, menu.coffee, menu.cake)
	first := env.soleCheckID(t, b.ID)
	// B gets a second open Check, its most recent and so the merge's target.
	split, _, err := env.splitToNewCheck(t, first,
		splitOff(t, env.findCheck(t, b, first), menu.coffee, 1))
	require.NoError(t, err)
	targetID := env.otherCheckID(t, split, first)
	a := env.dineIn(t, seedTable(t, env.DB, "Bàn 2"), menu.coffee, menu.cake)
	absorbedID := env.soleCheckID(t, a.ID)
	_, _, err = env.payCash(t, absorbedID, 1_000, 1_000)
	require.NoError(t, err)
	env.voidOK(t, env.voidCommand(env.solePaymentIDForCheck(t, absorbedID),
		sales.VoidReasonWrongAmount, nil))

	got, _, err := env.mergeSessions(t, a.ID, b.ID)
	require.NoError(t, err)
	target := env.findCheck(t, got, targetID)

	_, status, err := env.splitToNewCheck(t, targetID, splitOff(t, target, menu.cake, 1))
	require.ErrorIs(t, err, sales.ErrCheckHasPayment)
	assert.Equal(t, http.StatusConflict, status)
	for _, pair := range [][2]uuid.UUID{{targetID, first}, {first, targetID}} {
		_, status, err = env.mergeChecks(t, pair[0], pair[1])
		require.ErrorIs(t, err, sales.ErrCheckHasPayment)
		assert.Equal(t, http.StatusConflict, status)
	}
}

type manualBillRow struct {
	kind                 string
	value                int64
	reason               string
	staffIdentityID      uuid.UUID
	staffAccessSessionID uuid.UUID
	createdAt            time.Time
}

type appliedManualBillRow struct {
	kind            string
	value           int64
	reason          string
	staffIdentityID uuid.UUID
	amountVND       int64
}

func (e *salesEnv) setCheckDiscountAs(t *testing.T, actor sales.Actor, checkID uuid.UUID,
	kind string, value int64, reason string,
) sales.ServiceSessionResponse {
	t.Helper()
	_, resp, err := sales.NewSetCheckDiscountHandler(e.Runner).Handle(
		context.Background(), actor, sales.SetCheckDiscountCommand{
			RequestID: uuid.New(),
			CheckID:   checkID,
			Kind:      kind,
			Value:     value,
			Reason:    reason,
		})
	require.NoError(t, err)
	return resp
}

func (e *salesEnv) readManualBillRows(t *testing.T, checkID uuid.UUID) []manualBillRow {
	t.Helper()
	rows, err := e.DB.Query(`
		SELECT kind, value, reason, staff_identity_id, staff_access_session_id, created_at
		FROM manual_discounts
		WHERE check_id = $1
		ORDER BY created_at, id`, checkID)
	require.NoError(t, err)
	defer rows.Close()
	var out []manualBillRow
	for rows.Next() {
		var r manualBillRow
		require.NoError(t, rows.Scan(&r.kind, &r.value, &r.reason,
			&r.staffIdentityID, &r.staffAccessSessionID, &r.createdAt))
		out = append(out, r)
	}
	require.NoError(t, rows.Err())
	return out
}

func (e *salesEnv) readAppliedManualBillRows(t *testing.T, checkID uuid.UUID) []appliedManualBillRow {
	t.Helper()
	rows, err := e.DB.Query(`
		SELECT d.kind, d.value, d.reason, d.staff_identity_id, COALESCE(sum(a.amount_vnd), 0)::bigint
		FROM check_discounts AS d
		LEFT JOIN check_discount_allocations AS a ON a.check_discount_id = d.id
		WHERE d.check_id = $1 AND d.source = 'MANUAL' AND d.scope = 'BILL'
		GROUP BY d.id
		ORDER BY d.entered_at, d.id`, checkID)
	require.NoError(t, err)
	defer rows.Close()
	var out []appliedManualBillRow
	for rows.Next() {
		var r appliedManualBillRow
		require.NoError(t, rows.Scan(&r.kind, &r.value, &r.reason, &r.staffIdentityID, &r.amountVND))
		out = append(out, r)
	}
	require.NoError(t, rows.Err())
	return out
}

func TestSplitCopiesPercentBillDiscount(t *testing.T) {
	env := newSalesEnv(t)
	menu := seedDiscountMenu(t, env) // coffee 50k, cake 100k
	source := env.takeaway(t, menu.coffee, menu.cake)
	env.setCheckDiscountAs(t, env.Actor, source.ID, "PERCENT", 20, "Khách quen")
	beforeRows := env.readManualBillRows(t, source.ID)
	require.Len(t, beforeRows, 1)

	got, _, err := env.splitToNewCheck(t, source.ID, splitOff(t, source, menu.coffee, 1))
	require.NoError(t, err)

	destID := env.otherCheckID(t, got, source.ID)
	env.requireDiscounted(t, env.findCheck(t, got, source.ID), 80_000)
	env.requireDiscounted(t, env.findCheck(t, got, destID), 40_000)

	for _, checkID := range []uuid.UUID{source.ID, destID} {
		rows := env.readManualBillRows(t, checkID)
		require.Len(t, rows, 1)
		assert.Equal(t, "PERCENT", rows[0].kind)
		assert.Equal(t, int64(20), rows[0].value)
		assert.Equal(t, "Khách quen", rows[0].reason)
		assert.Equal(t, beforeRows[0].staffIdentityID, rows[0].staffIdentityID)
		assert.Equal(t, beforeRows[0].staffAccessSessionID, rows[0].staffAccessSessionID)
		assert.True(t, beforeRows[0].createdAt.Equal(rows[0].createdAt))
	}
}

func TestSplitSharesFixedBillDiscount(t *testing.T) {
	env := newSalesEnv(t)
	small := seedMenuItem(t, env.DB, "Trà nhỏ", 40_000)
	large := seedMenuItem(t, env.DB, "Set bánh", 160_000)
	source := env.takeaway(t, small, large)
	env.setCheckDiscountAs(t, env.Actor, source.ID, "FIXED", 50_000, "Chia giảm đơn")

	got, _, err := env.splitToNewCheck(t, source.ID, splitOff(t, source, large, 1))
	require.NoError(t, err)

	destID := env.otherCheckID(t, got, source.ID)
	srcAfter := env.findCheck(t, got, source.ID)
	destAfter := env.findCheck(t, got, destID)
	env.requireDiscounted(t, srcAfter, 30_000)
	env.requireDiscounted(t, destAfter, 120_000)
	assert.Equal(t, int64(10_000), srcAfter.DiscountVND)
	assert.Equal(t, int64(40_000), destAfter.DiscountVND)
	assert.Equal(t, int64(150_000), srcAfter.ChargeVND+destAfter.ChargeVND)

	srcRows := env.readManualBillRows(t, source.ID)
	require.Len(t, srcRows, 1)
	assert.Equal(t, "FIXED", srcRows[0].kind)
	assert.Equal(t, int64(10_000), srcRows[0].value)

	destRows := env.readManualBillRows(t, destID)
	require.Len(t, destRows, 1)
	assert.Equal(t, "FIXED", destRows[0].kind)
	assert.Equal(t, int64(40_000), destRows[0].value)
}

func TestSplitIntoDiscountedCheckKeepsTotal(t *testing.T) {
	t.Run("both source and destination carry percent bill discounts", func(t *testing.T) {
		env := newSalesEnv(t)
		item := seedMenuItem(t, env.DB, "Combo", 100_000)
		cashier := env.newCashierActor(t)

		initial := env.takeaway(t, item, item, item)
		splitResp, _, err := env.splitToNewCheck(t, initial.ID, splitOff(t, initial, item, 1))
		require.NoError(t, err)
		checkA := initial.ID                             // 200,000
		checkB := env.otherCheckID(t, splitResp, checkA) // 100,000

		env.setCheckDiscountAs(t, env.Actor, checkA, "PERCENT", 20, "Giảm A")                // 40,000 off -> 160,000
		sessionBefore := env.setCheckDiscountAs(t, cashier, checkB, "PERCENT", 10, "Giảm B") // 10,000 off -> 90,000
		totalBefore := env.findCheck(t, sessionBefore, checkA).ChargeVND +
			env.findCheck(t, sessionBefore, checkB).ChargeVND
		require.Equal(t, int64(250_000), totalBefore)

		got, _, err := env.splitToExistingCheck(t, checkA, checkB,
			splitOff(t, env.findCheck(t, sessionBefore, checkA), item, 1))
		require.NoError(t, err)

		afterA := env.findCheck(t, got, checkA)
		afterB := env.findCheck(t, got, checkB)
		env.requireDiscounted(t, afterA, 80_000)  // 100k - 20k
		env.requireDiscounted(t, afterB, 170_000) // 200k - 10k - 20k
		assert.Equal(t, totalBefore, afterA.ChargeVND+afterB.ChargeVND)
		assert.Equal(t, int64(50_000), afterA.DiscountVND+afterB.DiscountVND)

		rowsA := env.readManualBillRows(t, checkA)
		require.Len(t, rowsA, 1)
		assert.Equal(t, "FIXED", rowsA[0].kind)
		assert.Equal(t, int64(20_000), rowsA[0].value)

		rowsB := env.readManualBillRows(t, checkB)
		require.Len(t, rowsB, 2)
		assert.ElementsMatch(t, []appliedManualBillRow{
			{kind: "FIXED", value: 10_000, reason: "Giảm B", staffIdentityID: cashier.StaffID, amountVND: 10_000},
			{kind: "FIXED", value: 20_000, reason: "Giảm A", staffIdentityID: env.Actor.StaffID, amountVND: 20_000},
		}, env.readAppliedManualBillRows(t, checkB))
	})

	t.Run("undiscounted source into percent-discounted destination freezes destination", func(t *testing.T) {
		env := newSalesEnv(t)
		item := seedMenuItem(t, env.DB, "Combo", 100_000)

		initial := env.takeaway(t, item, item, item)
		splitResp, _, err := env.splitToNewCheck(t, initial.ID, splitOff(t, initial, item, 1))
		require.NoError(t, err)
		checkA := initial.ID                             // 200,000 (no discount)
		checkB := env.otherCheckID(t, splitResp, checkA) // 100,000

		sessionBefore := env.setCheckDiscountAs(t, env.Actor, checkB, "PERCENT", 20, "Giảm B") // 20,000 off -> 80,000
		totalBefore := env.findCheck(t, sessionBefore, checkA).ChargeVND +
			env.findCheck(t, sessionBefore, checkB).ChargeVND
		require.Equal(t, int64(280_000), totalBefore)

		got, _, err := env.splitToExistingCheck(t, checkA, checkB,
			splitOff(t, env.findCheck(t, sessionBefore, checkA), item, 1))
		require.NoError(t, err)

		afterA := env.findCheck(t, got, checkA)
		afterB := env.findCheck(t, got, checkB)
		env.requireDiscounted(t, afterA, 100_000)
		env.requireDiscounted(t, afterB, 180_000)
		assert.Equal(t, totalBefore, afterA.ChargeVND+afterB.ChargeVND)
		rowsB := env.readManualBillRows(t, checkB)
		require.Len(t, rowsB, 1)
		assert.Equal(t, "FIXED", rowsB[0].kind)
		assert.Equal(t, int64(20_000), rowsB[0].value)
	})
}

func TestMergeKeepsAmounts(t *testing.T) {
	t.Run("500k undiscounted plus 100k at 50 percent becomes 550k", func(t *testing.T) {
		env := newSalesEnv(t)
		big := seedMenuItem(t, env.DB, "Set lớn", 500_000)
		small := seedMenuItem(t, env.DB, "Món nhỏ", 100_000)

		initial := env.takeaway(t, big, small)
		splitResp, _, err := env.splitToNewCheck(t, initial.ID, splitOff(t, initial, small, 1))
		require.NoError(t, err)
		survivorID := initial.ID                                 // 500k
		absorbedID := env.otherCheckID(t, splitResp, survivorID) // 100k

		env.setCheckDiscountAs(t, env.Actor, absorbedID, "PERCENT", 50, "Ưu đãi nửa giá")

		got, _, err := env.mergeChecks(t, survivorID, absorbedID)
		require.NoError(t, err)

		env.requireDiscounted(t, env.findCheck(t, got, survivorID), 550_000)
		assert.Empty(t, env.readManualBillRows(t, absorbedID))
		rows := env.readManualBillRows(t, survivorID)
		require.Len(t, rows, 1)
		assert.Equal(t, "FIXED", rows[0].kind)
		assert.Equal(t, int64(50_000), rows[0].value)
		assert.Equal(t, "Ưu đãi nửa giá", rows[0].reason)
		assert.Equal(t, env.Actor.StaffID, rows[0].staffIdentityID)
	})

	t.Run("100k at 10 percent plus 200k less 50k keeps both rows and metadata", func(t *testing.T) {
		env := newSalesEnv(t)
		item100 := seedMenuItem(t, env.DB, "Món 100k", 100_000)
		item200 := seedMenuItem(t, env.DB, "Món 200k", 200_000)
		cashier := env.newCashierActor(t)

		initial := env.takeaway(t, item100, item200)
		splitResp, _, err := env.splitToNewCheck(t, initial.ID, splitOff(t, initial, item200, 1))
		require.NoError(t, err)
		check100 := initial.ID
		check200 := env.otherCheckID(t, splitResp, check100)

		env.setCheckDiscountAs(t, env.Actor, check100, "PERCENT", 10, "Lý do A")
		env.setCheckDiscountAs(t, cashier, check200, "FIXED", 50_000, "Lý do B")

		got, _, err := env.mergeChecks(t, check100, check200)
		require.NoError(t, err)

		env.requireDiscounted(t, env.findCheck(t, got, check100), 240_000)
		assert.Empty(t, env.readManualBillRows(t, check200))

		manualRows := env.readManualBillRows(t, check100)
		require.Len(t, manualRows, 2)
		assert.Equal(t, "FIXED", manualRows[0].kind)
		assert.Equal(t, int64(10_000), manualRows[0].value)
		assert.Equal(t, "Lý do A", manualRows[0].reason)
		assert.Equal(t, env.Actor.StaffID, manualRows[0].staffIdentityID)
		assert.Equal(t, "FIXED", manualRows[1].kind)
		assert.Equal(t, int64(50_000), manualRows[1].value)
		assert.Equal(t, "Lý do B", manualRows[1].reason)
		assert.Equal(t, cashier.StaffID, manualRows[1].staffIdentityID)

		appliedRows := env.readAppliedManualBillRows(t, check100)
		assert.Equal(t, []appliedManualBillRow{
			{kind: "FIXED", value: 10_000, reason: "Lý do A", staffIdentityID: env.Actor.StaffID, amountVND: 10_000},
			{kind: "FIXED", value: 50_000, reason: "Lý do B", staffIdentityID: cashier.StaffID, amountVND: 50_000},
		}, appliedRows)
	})
}

func TestSessionMergeFoldsBillDiscounts(t *testing.T) {
	t.Run("unlocked session merge folds survivor and two absorbed checks preserving totals", func(t *testing.T) {
		env := newSalesEnv(t)
		item100A := seedMenuItem(t, env.DB, "Món 100k A", 100_000)
		item100B := seedMenuItem(t, env.DB, "Món 100k B", 100_000)
		cashier := env.newCashierActor(t)

		survivorSession := env.dineIn(t, env.TableID, item100A, item100B) // 200k
		survivorID := env.soleCheckID(t, survivorSession.ID)
		env.setCheckDiscountAs(t, env.Actor, survivorID, "PERCENT", 10, "Giảm bàn B") // 20k off -> 180k

		absorbedSession := env.dineIn(t, seedTable(t, env.DB, "Bàn 2"), item100A, item100B)
		absorbedCheck1 := env.soleCheckID(t, absorbedSession.ID)
		splitResp, _, err := env.splitToNewCheck(t, absorbedCheck1,
			splitOff(t, env.findCheck(t, absorbedSession, absorbedCheck1), item100B, 1))
		require.NoError(t, err)
		absorbedCheck2 := env.otherCheckID(t, splitResp, absorbedCheck1)

		env.setCheckDiscountAs(t, cashier, absorbedCheck1, "PERCENT", 50, "Giảm A1")     // 50k off -> 50k
		env.setCheckDiscountAs(t, env.Actor, absorbedCheck2, "FIXED", 15_000, "Giảm A2") // 15k off -> 85k

		got, _, err := env.mergeSessions(t, absorbedSession.ID, survivorSession.ID)
		require.NoError(t, err)

		survivor := env.findCheck(t, got, survivorID)
		env.requireDiscounted(t, survivor, 315_000)
		assert.Equal(t, int64(85_000), survivor.DiscountVND)
		assert.Empty(t, env.readManualBillRows(t, absorbedCheck1))
		assert.Empty(t, env.readManualBillRows(t, absorbedCheck2))

		applied := env.readAppliedManualBillRows(t, survivorID)
		assert.Equal(t, []appliedManualBillRow{
			{kind: "FIXED", value: 20_000, reason: "Giảm bàn B", staffIdentityID: env.Actor.StaffID, amountVND: 20_000},
			{kind: "FIXED", value: 50_000, reason: "Giảm A1", staffIdentityID: cashier.StaffID, amountVND: 50_000},
			{kind: "FIXED", value: 15_000, reason: "Giảm A2", staffIdentityID: env.Actor.StaffID, amountVND: 15_000},
		}, applied)
	})

	t.Run("locked fold moves applied check_discounts and manual_discounts intent rows unchanged", func(t *testing.T) {
		env := newSalesEnv(t)
		item100 := seedMenuItem(t, env.DB, "Món 100k", 100_000)
		item200 := seedMenuItem(t, env.DB, "Món 200k", 200_000)
		cashier := env.newCashierActor(t)

		b := env.dineIn(t, env.TableID, item100)
		survivorID := env.soleCheckID(t, b.ID)
		env.setCheckDiscountAs(t, env.Actor, survivorID, "PERCENT", 10, "Giảm B") // 10k off -> 90k

		a := env.dineIn(t, seedTable(t, env.DB, "Bàn 2"), item200)
		absorbedID := env.soleCheckID(t, a.ID)
		env.setCheckDiscountAs(t, cashier, absorbedID, "FIXED", 50_000, "Giảm A") // 50k off -> 150k
		env.lockCheck(t, absorbedID)

		got, _, err := env.mergeSessions(t, a.ID, b.ID)
		require.NoError(t, err)

		survivor := env.findCheck(t, got, survivorID)
		env.requireDiscounted(t, survivor, 240_000)
		assert.True(t, isLocked(t, env, survivorID))
		assert.Empty(t, env.readManualBillRows(t, absorbedID))

		intentRows := env.readManualBillRows(t, survivorID)
		require.Len(t, intentRows, 2)
		assert.Equal(t, "PERCENT", intentRows[0].kind)
		assert.Equal(t, int64(10), intentRows[0].value)
		assert.Equal(t, "Giảm B", intentRows[0].reason)
		assert.Equal(t, env.Actor.StaffID, intentRows[0].staffIdentityID)
		assert.Equal(t, "FIXED", intentRows[1].kind)
		assert.Equal(t, int64(50_000), intentRows[1].value)
		assert.Equal(t, "Giảm A", intentRows[1].reason)
		assert.Equal(t, cashier.StaffID, intentRows[1].staffIdentityID)

		applied := env.readAppliedManualBillRows(t, survivorID)
		assert.Equal(t, []appliedManualBillRow{
			{kind: "PERCENT", value: 10, reason: "Giảm B", staffIdentityID: env.Actor.StaffID, amountVND: 10_000},
			{kind: "FIXED", value: 50_000, reason: "Giảm A", staffIdentityID: cashier.StaffID, amountVND: 50_000},
		}, applied)
	})
}

func TestLineDiscountFollowsSplitAllocation(t *testing.T) {
	env := newSalesEnv(t)
	menu := seedDiscountMenu(t, env) // coffee 50k
	session := env.StartTakeaway(t)
	committed := env.commitRound(t, session.ID, menu.coffee, menu.coffee)
	source := committed.Checks[0]
	committedItemID := source.Allocations[0].CommittedItemID
	_, err := env.setCommittedItemDiscount(t, session.ID, committedItemID, "PERCENT", 20, "Giảm món", false)
	require.NoError(t, err)

	got, _, err := env.splitToNewCheck(t, source.ID, splitOff(t, source, menu.coffee, 1))
	require.NoError(t, err)

	destID := env.otherCheckID(t, got, source.ID)
	srcAfter := env.findCheck(t, got, source.ID)
	destAfter := env.findCheck(t, got, destID)
	env.requireDiscounted(t, srcAfter, 40_000)
	env.requireDiscounted(t, destAfter, 40_000)
	want := &sales.ManualDiscountResponse{Kind: "PERCENT", Value: 20, Reason: "Giảm món"}
	assert.Equal(t, want, srcAfter.Allocations[0].ManualDiscount)
	assert.Equal(t, want, destAfter.Allocations[0].ManualDiscount)
}

// A bill discount applies to what line discounts leave, so a Split must share it
// by that value, not by menu price.
func TestSplitSharesBillDiscountByNetValue(t *testing.T) {
	// cheap is 100k with 90% off its line (10k left), full is 100k, 50k off the
	// bill: 60k due in all.
	setup := func(t *testing.T, units int) (*salesEnv, uuid.UUID, uuid.UUID, uuid.UUID, sales.ServiceSessionResponse) {
		env := newSalesEnv(t)
		cheap := seedMenuItem(t, env.DB, "Món giảm sâu", 100_000)
		full := seedMenuItem(t, env.DB, "Món nguyên giá", 100_000)
		items := []uuid.UUID{cheap}
		for range units {
			items = append(items, full)
		}
		session := env.StartTakeaway(t)
		source := env.commitRound(t, session.ID, items...).Checks[0]
		line := splitOff(t, source, cheap, 1)[0].CommittedItemID
		_, err := env.setCommittedItemDiscount(t, session.ID, line, "PERCENT", 90, "Giảm sâu", false)
		require.NoError(t, err)
		session = env.setCheckDiscountAs(t, env.Actor, source.ID, "FIXED", 50_000, "Giảm đơn")
		return env, cheap, full, source.ID, session
	}

	t.Run("discounted line to a new Check", func(t *testing.T) {
		env, cheap, _, sourceID, session := setup(t, 1)
		source := env.findCheck(t, session, sourceID)
		require.Equal(t, int64(60_000), source.ChargeVND)

		got, _, err := env.splitToNewCheck(t, sourceID, splitOff(t, source, cheap, 1))
		require.NoError(t, err)

		destination := env.findCheck(t, got, env.otherCheckID(t, got, sourceID))
		env.requireDiscounted(t, destination, 5_455)
		env.requireDiscounted(t, env.findCheck(t, got, sourceID), 54_545)
		assert.Equal(t, sales.CheckStateOpen, destination.State)
	})

	t.Run("full price line to a new Check", func(t *testing.T) {
		env, _, full, sourceID, session := setup(t, 1)
		source := env.findCheck(t, session, sourceID)

		got, _, err := env.splitToNewCheck(t, sourceID, splitOff(t, source, full, 1))
		require.NoError(t, err)

		env.requireDiscounted(t, env.findCheck(t, got, env.otherCheckID(t, got, sourceID)), 54_546)
		env.requireDiscounted(t, env.findCheck(t, got, sourceID), 5_454)
	})

	t.Run("into an existing Check", func(t *testing.T) {
		env, cheap, full, sourceID, session := setup(t, 2) // 160k due
		source := env.findCheck(t, session, sourceID)
		split, _, err := env.splitToNewCheck(t, sourceID, splitOff(t, source, full, 1))
		require.NoError(t, err)
		destinationID := env.otherCheckID(t, split, sourceID)

		got, _, err := env.splitToExistingCheck(t, sourceID, destinationID,
			splitOff(t, env.findCheck(t, split, sourceID), cheap, 1))
		require.NoError(t, err)

		assert.Equal(t, int64(160_000),
			env.findCheck(t, got, sourceID).ChargeVND+env.findCheck(t, got, destinationID).ChargeVND)
	})
}

func TestSplitDropsAZeroShare(t *testing.T) {
	env := newSalesEnv(t)
	menu := seedDiscountMenu(t, env)
	source := env.takeaway(t, menu.coffee, menu.coffee)
	env.setCheckDiscountAs(t, env.Actor, source.ID, "FIXED", 1, "Một đồng")

	got, _, err := env.splitToNewCheck(t, source.ID, splitOff(t, source, menu.coffee, 1))
	require.NoError(t, err)

	destinationID := env.otherCheckID(t, got, source.ID)
	assert.Empty(t, env.readManualBillRows(t, destinationID))
	env.requireDiscounted(t, env.findCheck(t, got, destinationID), 50_000)
	env.requireDiscounted(t, env.findCheck(t, got, source.ID), 49_999)
}
