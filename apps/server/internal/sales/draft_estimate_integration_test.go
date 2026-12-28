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

// estimateOf reads the Session and returns its draft's estimate.
func estimateOf(t *testing.T, env *salesEnv, sessionID uuid.UUID) sales.DraftEstimateResponse {
	t.Helper()
	draft := env.GetSessionOK(t, sessionID).Draft
	require.NotNil(t, draft)
	require.NotNil(t, draft.Estimate)
	return *draft.Estimate
}

func TestEstimate_EqualsCommit(t *testing.T) {
	env := newSalesEnv(t)
	menu := seedDiscountMenu(t, env)
	env.seedPromotion(t, promoSeed{Scope: "ITEM", Kind: "PERCENT", Value: 20,
		CategoryIDs: []uuid.UUID{menu.coffeeCategory}})
	env.seedPromotion(t, promoSeed{Scope: "BILL", Kind: "PERCENT", Value: 10})
	session := env.StartTakeaway(t)
	env.AddDraftItem(t, session.ID, menu.coffee, nil)
	env.AddDraftItem(t, session.ID, menu.coffee, nil)
	env.AddDraftItem(t, session.ID, menu.cake, nil)

	estimate := estimateOf(t, env, session.ID)

	assert.Equal(t, int64(200_000), estimate.DraftSubtotalVND)
	assert.Equal(t, []sales.DraftEstimateDiscount{
		{Source: "PROMOTION", PromotionName: "ITEM PERCENT", Scope: "ITEM", AmountVND: 20_000},
		{Source: "PROMOTION", PromotionName: "BILL PERCENT", Scope: "BILL", AmountVND: 18_000},
	}, estimate.Discounts)
	assert.Equal(t, int64(162_000), estimate.CheckChargeVND)
	assert.Equal(t, int64(162_000), estimate.AddedChargeVND)
	draftItems := env.GetSessionOK(t, session.ID).Draft.Items
	require.Len(t, draftItems, 2, "the two coffees share a line")
	assert.Equal(t, []sales.DraftEstimateItem{
		{DraftItemID: draftItems[0].ID, DiscountVND: 20_000, NetVND: 80_000},
	}, estimate.Items, "the bill discount belongs to no line")
	var written int
	require.NoError(t, env.DB.QueryRow(`SELECT (SELECT count(*) FROM checks) +
		(SELECT count(*) FROM check_discounts)`).Scan(&written))
	assert.Zero(t, written, "an estimate writes nothing")

	check := env.Commit(t, session.ID).Checks[0]
	assert.Equal(t, estimate.CheckChargeVND, check.ChargeVND)
}

func TestEstimate_JoinsExistingCheckAndReachesThreshold(t *testing.T) {
	env := newSalesEnv(t)
	menu := seedDiscountMenu(t, env)
	env.seedPromotion(t, promoSeed{Scope: "BILL", Kind: "FIXED", Value: 60_000, MinBill: ptr(150_000)})
	session := env.StartTakeaway(t)
	env.commitRound(t, session.ID, menu.cake)
	env.SeedEditableDraftWithDefaultTarget(t, session.ID)
	env.AddDraftItem(t, session.ID, menu.coffee, nil)

	estimate := estimateOf(t, env, session.ID)

	assert.Equal(t, int64(50_000), estimate.DraftSubtotalVND)
	require.Len(t, estimate.Discounts, 1)
	assert.Equal(t, int64(60_000), estimate.Discounts[0].AmountVND)
	assert.Equal(t, int64(90_000), estimate.CheckChargeVND)
	assert.Equal(t, int64(-10_000), estimate.AddedChargeVND)

	env.SetCheckTarget(t, session.ID, sales.CheckTargetNewCheck)
	separate := estimateOf(t, env, session.ID)
	assert.Empty(t, separate.Discounts)
	assert.NotNil(t, separate.Discounts)
	assert.Empty(t, separate.Items)
	assert.NotNil(t, separate.Items)
	assert.Equal(t, int64(50_000), separate.CheckChargeVND)
	assert.Equal(t, int64(50_000), separate.AddedChargeVND)

	env.SetCheckTarget(t, session.ID, sales.CheckTargetCurrentUnpaid)
	check := env.Commit(t, session.ID).Checks[0]
	assert.Equal(t, estimate.CheckChargeVND, check.ChargeVND)
}

func TestEstimate_LockedCheckKeepsBillDiscount(t *testing.T) {
	env := newSalesEnv(t)
	menu := seedDiscountMenu(t, env)
	env.seedPromotion(t, promoSeed{Scope: "BILL", Kind: "PERCENT", Value: 10})
	session := env.StartTakeaway(t)
	check := env.commitRound(t, session.ID, menu.cake).Checks[0]
	env.payCash(t, check.ID, 10_000, 10_000)
	env.seedPromotion(t, promoSeed{Scope: "ITEM", Kind: "PERCENT", Value: 20,
		ItemIDs: []uuid.UUID{menu.coffee}})
	env.SeedEditableDraftWithDefaultTarget(t, session.ID)
	env.AddDraftItem(t, session.ID, menu.coffee, nil)

	estimate := estimateOf(t, env, session.ID)

	assert.Equal(t, []sales.DraftEstimateDiscount{
		{Source: "PROMOTION", PromotionName: "BILL PERCENT", Scope: "BILL", AmountVND: 10_000},
		{Source: "PROMOTION", PromotionName: "ITEM PERCENT", Scope: "ITEM", AmountVND: 10_000},
	}, estimate.Discounts)
	require.Len(t, estimate.Items, 1, "only draft lines, never committed ones")
	assert.Equal(t, int64(40_000), estimate.Items[0].NetVND)
	assert.Equal(t, int64(130_000), estimate.CheckChargeVND)
	assert.Equal(t, int64(40_000), estimate.AddedChargeVND)

	after := env.Commit(t, session.ID).Checks[0]
	assert.Equal(t, estimate.CheckChargeVND, after.ChargeVND)
}

func TestEstimate_IncompleteDraftItemUsesKnownPrice(t *testing.T) {
	env := newSalesEnv(t)
	session := env.StartTakeaway(t)
	env.AddDraftItem(t, session.ID, env.SizedItemID, nil)
	env.AddDraftItemWithOptions(t, session.ID, env.CoffeeID, env.ToppingOptionID)

	estimate := estimateOf(t, env, session.ID)

	assert.Equal(t, int64(30_000), estimate.DraftSubtotalVND)
	assert.Equal(t, int64(30_000), estimate.CheckChargeVND)
	assert.Equal(t, int64(30_000), estimate.AddedChargeVND)
}

func TestEstimate_NullForEmptyDraftAndList(t *testing.T) {
	env := newSalesEnv(t)
	session := env.StartTakeaway(t)
	draft := env.GetSessionOK(t, session.ID).Draft
	require.NotNil(t, draft)
	assert.Nil(t, draft.Estimate)

	env.AddDraftItem(t, session.ID, env.TeaID, nil)
	listed, err := sales.NewListActiveSessionsHandler(env.Runner).Handle(context.Background(), env.Actor)
	require.NoError(t, err)
	require.Len(t, listed, 1)
	require.NotNil(t, listed[0].Draft)
	assert.Nil(t, listed[0].Draft.Estimate)
}
