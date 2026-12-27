//go:build integration

package preparation_test

import (
	"context"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/preparation"
	"github.com/Mirai3103/open-pos/apps/server/internal/sales"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// seedDiscount inserts one Promotion of its own always-running Campaign. An
// ITEM Promotion targets itemID; a zero minBillVND means no minimum.
func (e *cancelEnv) seedDiscount(t *testing.T, scope, kind string, value, minBillVND int64,
	itemID uuid.UUID,
) {
	t.Helper()
	var campaignID, id uuid.UUID
	require.NoError(t, e.DB.QueryRow(`INSERT INTO promotion_campaigns (name, starts_on)
		VALUES ('Khai trương', '2020-01-01') RETURNING id`).Scan(&campaignID))
	require.NoError(t, e.DB.QueryRow(`
		INSERT INTO promotions (campaign_id, name, scope, kind, value, whole_menu, min_bill_vnd)
		VALUES ($1, $2 || ' ' || $3, $2, $3, $4, false, NULLIF($5::bigint, 0)) RETURNING id`,
		campaignID, scope, kind, value, minBillVND).Scan(&id))
	if itemID != uuid.Nil {
		_, err := e.DB.Exec(`INSERT INTO promotion_target_items (promotion_id, item_id)
			VALUES ($1, $2)`, id, itemID)
		require.NoError(t, err)
	}
}

func (e *cancelEnv) menuItem(t *testing.T, name string, priceVND int64) uuid.UUID {
	t.Helper()
	return seedMenuItemInCategory(t, e.DB, seedMenuCategory(t, e.DB, "Cat "+name), name, priceVND)
}

type roundLine struct {
	item     uuid.UUID
	quantity int32
}

// discountedRound is one submitted round and its sole Check.
type discountedRound struct {
	sessionID, checkID uuid.UUID
	units              []sales.PreparationUnitResponse
}

func (r discountedRound) unitsOf(name string) []uuid.UUID {
	var ids []uuid.UUID
	for _, unit := range r.units {
		if unit.ItemName == name {
			ids = append(ids, unit.ID)
		}
	}
	return ids
}

// submitRound commits and submits the lines: a paid takeaway when pay is set,
// an unpaid dine-in otherwise.
func (e *cancelEnv) submitRound(t *testing.T, pay bool, lines ...roundLine) discountedRound {
	t.Helper()
	ctx := context.Background()
	actor := e.salesActor(e.manager)

	var session sales.ServiceSessionResponse
	var err error
	if pay {
		_, session, err = sales.NewStartTakeawaySessionHandler(e.SalesRunner).Handle(ctx, actor,
			sales.StartTakeawaySessionCommand{RequestID: uuid.New()})
	} else {
		_, session, err = sales.NewStartDineInSessionHandler(e.SalesRunner).Handle(ctx, actor,
			sales.StartDineInSessionCommand{RequestID: uuid.New(), TableIDs: []uuid.UUID{e.TableID}})
	}
	require.NoError(t, err)

	for _, line := range lines {
		_, resp, err := sales.NewAddDraftItemHandler(e.SalesRunner).Handle(ctx, actor,
			sales.AddDraftItemCommand{RequestID: uuid.New(), ServiceSessionID: session.ID,
				MenuItemID: line.item})
		require.NoError(t, err)
		for _, item := range resp.Draft.Items {
			if item.MenuItemID != line.item {
				continue
			}
			_, _, err = sales.NewSetDraftItemQuantityHandler(e.SalesRunner).Handle(ctx, actor,
				sales.SetDraftItemQuantityCommand{RequestID: uuid.New(),
					ServiceSessionID: session.ID, DraftItemID: item.ID, Quantity: &line.quantity})
			require.NoError(t, err)
		}
	}
	_, committed, err := sales.NewCommitOrderDraftHandler(e.SalesRunner).Handle(ctx, actor,
		sales.CommitOrderDraftCommand{RequestID: uuid.New(), ServiceSessionID: session.ID})
	require.NoError(t, err)
	require.Len(t, committed.Checks, 1)
	check := committed.Checks[0]
	if pay {
		e.PayCheck(t, check.ID, check.ChargeVND)
	}
	_, submitted, err := sales.NewSubmitOrderHandler(e.SalesRunner).Handle(ctx, actor,
		sales.SubmitOrderCommand{RequestID: uuid.New(), ServiceSessionID: session.ID})
	require.NoError(t, err)
	return discountedRound{sessionID: session.ID, checkID: check.ID, units: submitted.PreparationUnits}
}

func (e *cancelEnv) cancelOK(t *testing.T, ids ...uuid.UUID) preparation.CancelUnitsResponse {
	t.Helper()
	resp, _, err := e.Cancel(t, cancelCommand(ids,
		preparation.CancelKindCancellation, preparation.ReasonCustomerRequest))
	require.NoError(t, err)
	return resp
}

// requireCharge checks the stored charge against the Check equation.
func (e *cancelEnv) requireCharge(t *testing.T, r discountedRound, chargeVND int64) sales.CheckResponse {
	t.Helper()
	var base, discounted, adjusted int64
	require.NoError(t, e.DB.QueryRow(`
		SELECT (SELECT COALESCE(sum(ca.quantity * ci.unit_price_vnd), 0)
		        FROM charge_allocations AS ca
		        JOIN committed_items AS ci ON ci.id = ca.committed_item_id
		        WHERE ca.check_id = $1),
		       (SELECT COALESCE(sum(a.amount_vnd), 0)
		        FROM check_discounts AS d
		        JOIN check_discount_allocations AS a ON a.check_discount_id = d.id
		        WHERE d.check_id = $1),
		       (SELECT COALESCE(sum(amount_vnd), 0) FROM charge_adjustments
		        WHERE check_id = $1 AND scope = 'LIVE_CHECK')`, r.checkID).
		Scan(&base, &discounted, &adjusted))
	check := e.ProjectedCheck(t, r.sessionID, r.checkID)
	assert.Equal(t, chargeVND, check.ChargeVND, "charge")
	assert.Equal(t, base-discounted-adjusted, check.ChargeVND, "base - discounts - adjustments")
	return check
}

// requireAudit checks the money of one unit's CHECK_CHARGE_ADJUSTED audit.
func (e *cancelEnv) requireAudit(t *testing.T, unitID uuid.UUID, amount, before, after int64) {
	t.Helper()
	var gotAmount, gotBefore, gotAfter int64
	require.NoError(t, e.DB.QueryRow(`
		SELECT (details->>'amount_vnd')::bigint, (details->>'charge_before_vnd')::bigint,
		       (details->>'charge_after_vnd')::bigint
		FROM audit_events
		WHERE event_type = $1 AND details->>'preparation_unit_id' = $2`,
		preparation.EventCheckChargeAdjusted, unitID.String()).Scan(&gotAmount, &gotBefore, &gotAfter))
	assert.Equal(t, [3]int64{amount, before, after}, [3]int64{gotAmount, gotBefore, gotAfter},
		"audit amount, charge before, charge after")
}

// releases lists what each of the units' adjustments handed back, in order.
func (e *cancelEnv) releases(t *testing.T, ids []uuid.UUID) []int64 {
	t.Helper()
	out := make([]int64, len(ids))
	for i, id := range ids {
		require.NoError(t, e.DB.QueryRow(`
			SELECT COALESCE(sum(r.amount_vnd), 0)
			FROM charge_adjustments AS adj
			JOIN discount_releases AS r ON r.charge_adjustment_id = adj.id
			WHERE adj.preparation_unit_id = $1`, id).Scan(&out[i]))
	}
	return out
}

func (e *cancelEnv) discountsLocked(t *testing.T, checkID uuid.UUID) bool {
	t.Helper()
	var locked bool
	require.NoError(t, e.DB.QueryRow(
		`SELECT discounts_locked_at IS NOT NULL FROM checks WHERE id = $1`, checkID).Scan(&locked))
	return locked
}

func TestCancel_AfterPaymentRefundsNetPrice(t *testing.T) {
	env := newCancelEnv(t)
	coffee, cake := env.menuItem(t, "Latte", 50_000), env.menuItem(t, "Bánh kem", 100_000)
	env.seedDiscount(t, "ITEM", "PERCENT", 20, 0, coffee)
	env.seedDiscount(t, "BILL", "PERCENT", 10, 0, uuid.Nil)
	round := env.submitRound(t, true, roundLine{coffee, 2}, roundLine{cake, 1})
	env.requireCharge(t, round, 162_000)
	unit := round.unitsOf("Bánh kem")[0]

	resp := env.cancelOK(t, unit)

	assert.EqualValues(t, 90_000, resp.Outcomes[0].ChargeRemovedVND)
	assert.EqualValues(t, 90_000, env.UnitAdjustment(t, unit).AmountVND)
	check := env.requireCharge(t, round, 72_000)
	assert.EqualValues(t, 90_000, check.PendingRefundVND)
	env.requireAudit(t, unit, 90_000, 162_000, 72_000)
}

func TestCancel_LosingThresholdCanRaiseCharge(t *testing.T) {
	env := newCancelEnv(t)
	large, small := env.menuItem(t, "Tiệc", 140_000), env.menuItem(t, "Kẹo", 10_000)
	env.seedDiscount(t, "BILL", "FIXED", 50_000, 150_000, uuid.Nil)
	round := env.submitRound(t, false, roundLine{large, 1}, roundLine{small, 1})
	env.requireCharge(t, round, 100_000)
	unit := round.unitsOf("Kẹo")[0]

	resp := env.cancelOK(t, unit)

	assert.EqualValues(t, 10_000, resp.Outcomes[0].ChargeRemovedVND)
	check := env.requireCharge(t, round, 140_000)
	assert.Equal(t, sales.CheckStateOpen, check.State)
	assert.Empty(t, check.Discounts)
	env.requireAudit(t, unit, 10_000, 100_000, 140_000)
}

// unevenRound is a paid line of 3 units of 30,000 carrying a 10,000 discount.
func unevenRound(t *testing.T) (*cancelEnv, discountedRound, []uuid.UUID) {
	t.Helper()
	env := newCancelEnv(t)
	item := env.menuItem(t, "Trà", 30_000)
	env.seedDiscount(t, "BILL", "FIXED", 10_000, 0, uuid.Nil)
	round := env.submitRound(t, true, roundLine{item, 3})
	env.requireCharge(t, round, 80_000)
	return env, round, round.unitsOf("Trà")
}

func TestCancel_AfterPaymentUnevenUnitsReleaseExactly(t *testing.T) {
	env, round, units := unevenRound(t)

	for _, id := range units {
		env.cancelOK(t, id)
	}

	assert.Equal(t, []int64{3_333, 3_333, 3_334}, env.releases(t, units))
	check := env.requireCharge(t, round, 0)
	assert.EqualValues(t, 80_000, check.PendingRefundVND)
	env.requireAudit(t, units[2], 26_666, 26_666, 0)
}

func TestCancel_BatchOfSameLineReleasesExactly(t *testing.T) {
	env, round, units := unevenRound(t)

	resp := env.cancelOK(t, units...)

	assert.Equal(t, []int64{3_333, 3_333, 3_334}, env.releases(t, units))
	removed := []int64{}
	for _, outcome := range resp.Outcomes {
		removed = append(removed, outcome.ChargeRemovedVND)
	}
	assert.Equal(t, []int64{26_667, 26_667, 26_666}, removed)
	env.requireCharge(t, round, 0)
	env.requireAudit(t, units[0], 26_667, 80_000, 53_333)
}

// A Cancellation that leaves an unpaid Check with nothing to pay settles it,
// and settlement fixes its discounts.
func TestCancel_SettlingUnpaidCheckLocksDiscounts(t *testing.T) {
	env := newCancelEnv(t)
	coffee, cake := env.menuItem(t, "Latte", 50_000), env.menuItem(t, "Bánh kem", 100_000)
	env.seedDiscount(t, "BILL", "FIXED", 60_000, 0, uuid.Nil)
	round := env.submitRound(t, false, roundLine{coffee, 1}, roundLine{cake, 1})
	require.False(t, env.discountsLocked(t, round.checkID))

	env.cancelOK(t, round.unitsOf("Bánh kem")[0])

	check := env.requireCharge(t, round, 0)
	assert.Equal(t, sales.CheckStateSettled, check.State)
	assert.True(t, env.discountsLocked(t, round.checkID))
}

// A free unit of a paid line is corrected at zero.
func TestCancel_FreeUnitRecordsZeroAdjustment(t *testing.T) {
	env := newCancelEnv(t)
	coffee, cake := env.menuItem(t, "Latte", 50_000), env.menuItem(t, "Bánh kem", 100_000)
	env.seedDiscount(t, "ITEM", "FIXED", 50_000, 0, coffee)
	round := env.submitRound(t, true, roundLine{coffee, 1}, roundLine{cake, 1})
	unit := round.unitsOf("Latte")[0]

	resp := env.cancelOK(t, unit)

	assert.Zero(t, resp.Outcomes[0].ChargeRemovedVND)
	require.NotNil(t, resp.Outcomes[0].ChargeAdjustmentID)
	assert.Zero(t, env.UnitAdjustment(t, unit).AmountVND)
	env.requireCharge(t, round, 100_000)
}
