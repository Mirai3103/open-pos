//go:build integration

package sales_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/preparation"
	"github.com/Mirai3103/open-pos/apps/server/internal/sales"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// seedSpecPromotions seeds the spec's example: 20% off coffee, then 10% off the
// bill. Two coffees and a cake charge 162,000: each coffee nets 36,000 and the
// cake 90,000.
func seedSpecPromotions(t *testing.T, env *salesEnv) discountMenu {
	t.Helper()
	menu := seedDiscountMenu(t, env)
	env.seedPromotion(t, promoSeed{Scope: "ITEM", Kind: "PERCENT", Value: 20,
		ItemIDs: []uuid.UUID{menu.coffee}})
	env.seedPromotion(t, promoSeed{Scope: "BILL", Kind: "PERCENT", Value: 10})
	return menu
}

// round commits and submits one round and returns its sole Check: a takeaway
// paid in full before Submit when pay is set, otherwise an unpaid dine-in on
// the env's Table.
func (e *refundEnv) round(t *testing.T, pay bool, items ...uuid.UUID) (sales.ServiceSessionResponse, uuid.UUID) {
	t.Helper()
	if !pay {
		session := e.dineIn(t, e.TableID, items...)
		return session, e.soleCheckID(t, session.ID)
	}
	session := e.StartTakeaway(t)
	check := e.commitRound(t, session.ID, items...).Checks[0]
	_, _, err := e.payCash(t, check.ID, check.ChargeVND, check.ChargeVND)
	require.NoError(t, err)
	return e.Submit(t, session.ID), check.ID
}

// unitNamed returns the first Preparation Unit of the named item.
func unitNamed(t *testing.T, session sales.ServiceSessionResponse, name string) uuid.UUID {
	t.Helper()
	for _, unit := range session.PreparationUnits {
		if unit.ItemName == name {
			return unit.ID
		}
	}
	require.FailNow(t, "no unit of "+name)
	return uuid.Nil
}

func (e *refundEnv) compUnit(t *testing.T, unitID uuid.UUID) sales.CompResult {
	t.Helper()
	return e.compOK(t, e.compCommand(t, e.wasteUnitAfterAdvance(t, unitID), sales.CompReasonCafeError, nil))
}

// releasedBy sums what one Charge Adjustment handed back.
func (e *salesEnv) releasedBy(t *testing.T, adjustmentID uuid.UUID) int64 {
	t.Helper()
	var total int64
	require.NoError(t, e.DB.QueryRow(`SELECT COALESCE(sum(amount_vnd), 0) FROM discount_releases
		WHERE charge_adjustment_id = $1`, adjustmentID).Scan(&total))
	return total
}

// requireAdjustedAudit checks the money of one adjustment's
// CHECK_CHARGE_ADJUSTED audit.
func (e *salesEnv) requireAdjustedAudit(t *testing.T, adjustmentID uuid.UUID, amount, before, after int64) {
	t.Helper()
	var gotAmount, gotBefore, gotAfter int64
	require.NoError(t, e.DB.QueryRow(`
		SELECT (details->>'amount_vnd')::bigint, (details->>'charge_before_vnd')::bigint,
		       (details->>'charge_after_vnd')::bigint
		FROM audit_events
		WHERE event_type = $1 AND details->>'charge_adjustment_id' = $2`,
		sales.EventCheckChargeAdjusted, adjustmentID.String()).Scan(&gotAmount, &gotBefore, &gotAfter))
	assert.Equal(t, [3]int64{amount, before, after}, [3]int64{gotAmount, gotBefore, gotAfter},
		"audit amount, charge before, charge after")
}

func TestComp_BeforePaymentKeepsThreshold(t *testing.T) {
	env := newRefundEnv(t)
	menu := seedDiscountMenu(t, env.salesEnv)
	env.seedPromotion(t, promoSeed{Scope: "BILL", Kind: "FIXED", Value: 50_000, MinBill: ptr(150_000)})
	session, checkID := env.round(t, false, menu.coffee, menu.cake)

	result := env.compUnit(t, unitNamed(t, session, "Latte"))

	// The comped coffee still counts toward the 150,000 minimum.
	assert.EqualValues(t, 50_000, result.Comp.AmountVND)
	check := env.findCheck(t, *result.ServiceSession, checkID)
	env.requireDiscounted(t, check, 50_000)
	assert.Equal(t, sales.CheckStateOpen, check.State)
	env.requireAdjustedAudit(t, result.Comp.ChargeAdjustmentID, 50_000, 100_000, 50_000)
}

func TestComp_AfterPaymentUsesNet(t *testing.T) {
	env := newRefundEnv(t)
	menu := seedSpecPromotions(t, env.salesEnv)
	session, checkID := env.round(t, true, menu.coffee, menu.coffee, menu.cake)

	result := env.compUnit(t, unitNamed(t, session, "Latte"))

	assert.EqualValues(t, 36_000, result.Comp.AmountVND)
	assert.EqualValues(t, 14_000, env.releasedBy(t, result.Comp.ChargeAdjustmentID))
	check := env.findCheck(t, *result.ServiceSession, checkID)
	env.requireDiscounted(t, check, 126_000)
	assert.EqualValues(t, 36_000, check.PendingRefundVND)
	env.requireAdjustedAudit(t, result.Comp.ChargeAdjustmentID, 36_000, 162_000, 126_000)
}

func TestComp_PostSaleUsesNetAndCapsRefund(t *testing.T) {
	env := newRefundEnv(t)
	menu := seedSpecPromotions(t, env.salesEnv)
	session, checkID := env.round(t, true, menu.coffee, menu.coffee, menu.cake)
	cake := unitNamed(t, session, "Bánh kem")
	// One coffee is served and the other wasted with the cake.
	var coffees []uuid.UUID
	for _, unit := range session.PreparationUnits {
		if unit.ID != cake {
			coffees = append(coffees, unit.ID)
		}
	}
	require.Len(t, coffees, 2)
	env.prep.fulfillPrepUnit(t, coffees[0])
	wasteID := env.wasteUnitAfterAdvance(t, cake)
	coffeeWasteID := env.wasteUnitAfterAdvance(t, coffees[1])
	env.Close(t, session.ID)

	result := env.compOK(t, env.compCommand(t, wasteID, sales.CompReasonCafeError, nil))

	assert.Equal(t, sales.CompScopePostSale, result.Scope)
	assert.EqualValues(t, 90_000, result.Comp.AmountVND)
	require.NotNil(t, result.OutstandingPostSaleRefundVND)
	assert.EqualValues(t, 90_000, *result.OutstandingPostSaleRefundVND)
	assert.EqualValues(t, 10_000, env.releasedBy(t, result.Comp.ChargeAdjustmentID))
	assert.EqualValues(t, 162_000, env.checkCharge(t, checkID), "the closed Check is not rewritten")

	// A second correction, so that the sale owes more than the cake's adjustment
	// holds and the adjustment's own capacity is what refuses.
	env.compOK(t, env.compCommand(t, coffeeWasteID, sales.CompReasonCafeError, nil))
	paymentID := env.solePaymentIDForCheck(t, checkID)
	_, _, err := env.refund(t, env.refundCommand(checkID, sales.PaymentMethodCash, paymentID,
		result.Comp.ChargeAdjustmentID, 100_000))
	require.ErrorIs(t, err, sales.ErrRefundExceedsAdjustmentCapacity, "the menu price is not refundable")
	env.refundOK(t, env.refundCommand(checkID, sales.PaymentMethodCash, paymentID,
		result.Comp.ChargeAdjustmentID, 90_000))
}

// requireAlreadyComped comps a Waste that already has one, under a new request
// id, and checks that nothing more is written.
func (e *refundEnv) requireAlreadyComped(t *testing.T, wasteID uuid.UUID) {
	t.Helper()
	_, _, err := e.comp(t, e.compCommand(t, wasteID, sales.CompReasonCafeError, nil))
	require.ErrorIs(t, err, sales.ErrWasteAlreadyComped)
	assert.Equal(t, 1, e.adjustmentCountForWaste(t, wasteID))
	assert.Equal(t, 1, e.compCount(t, wasteID))
}

func TestComp_PostSaleDuplicateRejects(t *testing.T) {
	env := newRefundEnv(t)
	menu := seedSpecPromotions(t, env.salesEnv)
	session, _ := env.round(t, true, menu.cake)
	wasteID := env.wasteUnitAfterAdvance(t, unitNamed(t, session, "Bánh kem"))
	env.Close(t, session.ID)
	env.compOK(t, env.compCommand(t, wasteID, sales.CompReasonCafeError, nil))

	env.requireAlreadyComped(t, wasteID)
}

func TestComp_PostSaleOfUnitCompedLiveRejects(t *testing.T) {
	env := newRefundEnv(t)
	menu := seedDiscountMenu(t, env.salesEnv)
	session, checkID := env.round(t, false, menu.coffee, menu.cake)
	env.prep.fulfillPrepUnit(t, unitNamed(t, session, "Bánh kem"))
	wasteID := env.wasteUnitAfterAdvance(t, unitNamed(t, session, "Latte"))
	env.compOK(t, env.compCommand(t, wasteID, sales.CompReasonCafeError, nil))
	_, _, err := env.payCash(t, checkID, 100_000, 100_000)
	require.NoError(t, err)
	env.Close(t, session.ID)

	env.requireAlreadyComped(t, wasteID)
}

// One line corrected before the lock at menu price and after it at net price:
// the Comp takes 50,000, the discount is recalculated on the two units left,
// and their Cancellations release it exactly.
func TestComp_SameLineBeforeAndAfterLock(t *testing.T) {
	env := newRefundEnv(t)
	menu := seedDiscountMenu(t, env.salesEnv)
	env.seedPromotion(t, promoSeed{Scope: "BILL", Kind: "FIXED", Value: 9_999})
	session, checkID := env.round(t, false, menu.coffee, menu.coffee, menu.coffee)
	require.Len(t, session.PreparationUnits, 3)

	comped := env.compUnit(t, session.PreparationUnits[0].ID)
	assert.EqualValues(t, 50_000, comped.Comp.AmountVND)
	env.requireDiscounted(t, env.findCheck(t, *comped.ServiceSession, checkID), 90_001)

	_, _, err := env.payCash(t, checkID, 90_001, 90_001)
	require.NoError(t, err)
	_, _, err = preparation.NewCancelUnitsHandler(preparation.NewRunner(env.DB, env.Queries)).
		Handle(context.Background(), prepActor(env.Actor), preparation.CancelUnitsCommand{
			RequestID: uuid.New(),
			PreparationUnitIDs: []uuid.UUID{
				session.PreparationUnits[1].ID, session.PreparationUnits[2].ID},
			Kind:   preparation.CancelKindCancellation,
			Reason: preparation.ReasonCustomerRequest,
		})
	require.NoError(t, err)

	check := env.findCheck(t, env.GetSessionOK(t, session.ID), checkID)
	env.requireDiscounted(t, check, 0)
	assert.EqualValues(t, 90_001, check.PendingRefundVND)
	var cancelled []sales.ChargeAdjustmentResponse
	for _, adjustment := range check.ChargeAdjustments {
		if adjustment.Kind == "CANCELLATION" {
			cancelled = append(cancelled, adjustment)
		}
	}
	require.Len(t, cancelled, 2)
	assert.ElementsMatch(t, []int64{45_001, 45_000},
		[]int64{cancelled[0].AmountVND, cancelled[1].AmountVND})

	paymentID := env.solePaymentIDForCheck(t, checkID)
	// While both are owed, one adjustment's own capacity is what refuses.
	_, _, err = env.refund(t, env.refundCommand(checkID, sales.PaymentMethodCash, paymentID,
		cancelled[0].ID, cancelled[0].AmountVND+1))
	require.ErrorIs(t, err, sales.ErrRefundExceedsAdjustmentCapacity)
	for _, adjustment := range cancelled {
		env.refundOK(t, env.refundCommand(checkID, sales.PaymentMethodCash, paymentID,
			adjustment.ID, adjustment.AmountVND))
	}
	after := env.findCheck(t, env.GetSessionOK(t, session.ID), checkID)
	assert.Zero(t, after.PendingRefundVND)
}

func TestComp_FreeUnitRecordsZeroAdjustment(t *testing.T) {
	env := newRefundEnv(t)
	menu := seedDiscountMenu(t, env.salesEnv)
	env.seedPromotion(t, promoSeed{Scope: "ITEM", Kind: "FIXED", Value: 50_000,
		ItemIDs: []uuid.UUID{menu.coffee}})
	session, checkID := env.round(t, true, menu.coffee, menu.cake)

	result := env.compUnit(t, unitNamed(t, session, "Latte"))

	assert.Zero(t, result.Comp.AmountVND)
	check := env.findCheck(t, *result.ServiceSession, checkID)
	env.requireDiscounted(t, check, 100_000)
	assert.Zero(t, check.PendingRefundVND)
	require.Len(t, check.ChargeAdjustments, 1)
	assert.Zero(t, check.ChargeAdjustments[0].AmountVND)
	env.requireAdjustedAudit(t, result.Comp.ChargeAdjustmentID, 0, 100_000, 100_000)
}

// A comped unit moved by a Session merge still counts toward the minimum, takes
// no discount, and is priced at net once the merged Check is paid.
func TestComp_DiscountedAcrossSessionMerge(t *testing.T) {
	env := newRefundEnv(t)
	menu := seedDiscountMenu(t, env.salesEnv)
	env.seedPromotion(t, promoSeed{Scope: "BILL", Kind: "PERCENT", Value: 10, MinBill: ptr(250_000)})
	b := env.dineIn(t, env.TableID, menu.cake)
	a := env.dineIn(t, seedTable(t, env.DB, "Bàn 2"), menu.coffee, menu.cake)
	survivorID := env.soleCheckID(t, b.ID)
	env.compUnit(t, unitNamed(t, a, "Latte"))

	merged, _, err := env.mergeSessions(t, a.ID, b.ID)
	require.NoError(t, err)

	// 250,000 subtotal with the comped coffee; 10% of the two cakes.
	env.requireDiscounted(t, env.findCheck(t, merged, survivorID), 180_000)

	_, _, err = env.payCash(t, survivorID, 180_000, 180_000)
	require.NoError(t, err)
	var cakeUnit uuid.UUID
	for _, unit := range env.GetSessionOK(t, b.ID).PreparationUnits {
		if unit.ItemName == "Bánh kem" {
			cakeUnit = unit.ID
			break
		}
	}
	result := env.compUnit(t, cakeUnit)
	assert.EqualValues(t, 90_000, result.Comp.AmountVND)
	env.requireDiscounted(t, env.findCheck(t, *result.ServiceSession, survivorID), 90_000)
}

// discountedStuckRound is stuckRound under one BILL Promotion.
func discountedStuckRound(t *testing.T, p promoSeed) (*recoveryEnv, sales.ServiceSessionResponse, uuid.UUID) {
	t.Helper()
	env := newRecoveryEnv(t)
	env.seedPromotion(t, p)
	session, checkID := env.stuckRound(t)
	return env, session, checkID
}

func TestWithdrawal_PaidRoundRefundsNet(t *testing.T) {
	env, session, checkID := discountedStuckRound(t, promoSeed{Scope: "BILL", Kind: "PERCENT", Value: 10})
	_, _, err := env.payCash(t, checkID, 63_000, 63_000)
	require.NoError(t, err)

	got, _, err := env.withdrawRound(t, session.ID, uuid.New())
	require.NoError(t, err)

	check := env.findCheck(t, got, checkID)
	env.requireDiscounted(t, check, 45_000)
	require.Len(t, check.ChargeAdjustments, 1)
	assert.EqualValues(t, 18_000, check.ChargeAdjustments[0].AmountVND)
	assert.EqualValues(t, 2_000, env.releasedBy(t, check.ChargeAdjustments[0].ID))
	assert.EqualValues(t, 18_000, check.PendingRefundVND)
}

func TestWithdrawal_UnpaidRoundRecalculates(t *testing.T) {
	env, session, checkID := discountedStuckRound(t,
		promoSeed{Scope: "BILL", Kind: "FIXED", Value: 60_000, MinBill: ptr(70_000)})
	require.EqualValues(t, 10_000, env.findCheck(t, session, checkID).ChargeVND)

	got, _, err := env.withdrawRound(t, session.ID, uuid.New())
	require.NoError(t, err)

	// The bill loses its minimum, so the charge rises by more than was stored.
	check := env.findCheck(t, got, checkID)
	env.requireDiscounted(t, check, 50_000)
	assert.Equal(t, sales.CheckStateOpen, check.State)
	assert.Empty(t, check.Discounts)
	require.Len(t, check.ChargeAdjustments, 1)
	assert.EqualValues(t, 20_000, check.ChargeAdjustments[0].AmountVND)
}

func TestRefund_CannotExceedNetAdjustment(t *testing.T) {
	env := newRefundEnv(t)
	menu := seedSpecPromotions(t, env.salesEnv)
	session, checkID := env.round(t, true, menu.coffee, menu.coffee, menu.cake)
	env.cancelUnit(t, session.ID, menu.cake)
	check := env.findCheck(t, env.GetSessionOK(t, session.ID), checkID)
	require.Len(t, check.ChargeAdjustments, 1)
	adjustmentID := check.ChargeAdjustments[0].ID
	// A second correction, so that the Check owes more than the cake's
	// adjustment holds and the adjustment's own capacity is what refuses.
	env.compUnit(t, unitNamed(t, session, "Latte"))
	paymentID := env.solePaymentIDForCheck(t, checkID)

	_, _, err := env.refund(t, env.refundCommand(checkID, sales.PaymentMethodCash, paymentID,
		adjustmentID, 100_000))
	require.ErrorIs(t, err, sales.ErrRefundExceedsAdjustmentCapacity, "the menu price is not refundable")

	status, _, err := env.refund(t, env.refundCommand(checkID, sales.PaymentMethodCash, paymentID,
		adjustmentID, 90_000))
	require.NoError(t, err)
	assert.Equal(t, http.StatusCreated, status)
}

// Both Shift pending-refund calculations subtract discounts from the corrected
// charge: without that term this Check would owe 52,000, not 90,000.
func TestRefund_ShiftPendingSubtractsDiscounts(t *testing.T) {
	env := newRefundEnv(t)
	menu := seedSpecPromotions(t, env.salesEnv)
	session, _ := env.round(t, true, menu.coffee, menu.coffee, menu.cake)
	env.cancelUnit(t, session.ID, menu.cake)

	ctx := context.Background()
	totals, err := env.Queries.GetShiftReconciliationTotals(ctx, env.ShiftID)
	require.NoError(t, err)
	assert.EqualValues(t, 90_000, totals.PendingRefundVnd)
	blockers, err := env.Queries.GetGlobalShiftClosureBlockers(ctx)
	require.NoError(t, err)
	assert.EqualValues(t, 90_000, blockers.UnresolvedCorrectionVnd)
}
