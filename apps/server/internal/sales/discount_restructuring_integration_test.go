//go:build integration

package sales_test

import (
	"context"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/discount"
	"github.com/Mirai3103/open-pos/apps/server/internal/sales"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// requireDiscounted requires the Check's charge, and that its discounts make up
// exactly the difference between the menu price of its allocations and it.
func (e *salesEnv) requireDiscounted(t *testing.T, check sales.CheckResponse, chargeVND int64) {
	t.Helper()
	var baseVND, discountVND, foreign int64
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
	assert.Equal(t, chargeVND, check.ChargeVND, "charge")
	assert.Equal(t, baseVND-check.ChargeVND, discountVND, "sum(discounts) == base - charge")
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
	require.NoError(t, discount.Lock(context.Background(), e.Queries, checkID, time.Now()))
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
