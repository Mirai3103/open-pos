//go:build integration

package checkledger_test

import (
	"context"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/checkledger"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOpen_RefusesDriftAndTerminalStates(t *testing.T) {
	w := newWorld(t)
	check, _, _ := w.specCheck()
	other := w.check()
	w.exec(`UPDATE checks SET charge_vnd = charge_vnd + 1 WHERE id = $1`, check.ID())
	_, err := checkledger.Open(context.Background(), w.q, check.ID())
	require.ErrorIs(t, err, checkledger.ErrInvariant)

	w.exec(`UPDATE checks SET state = 'MERGED', merged_into_check_id = $2 WHERE id = $1`, other, check.ID())
	_, err = checkledger.Open(context.Background(), w.q, other)
	require.ErrorIs(t, err, checkledger.ErrInvariant)
}

func TestAddLines(t *testing.T) {
	for _, tc := range []struct {
		name         string
		locked       bool
		wantCharge   int64
		wantNewShare int64 // of the added coffee
	}{
		// 150.000 coffee -20% + 100.000 cake = 220.000, then -10%.
		{"unlocked recalculates every line", false, 198_000, 14_000},
		// 162.000 stays; the new coffee gets its ITEM discount only.
		{"locked judges only the new line", true, 202_000, 10_000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t)
			check, _, _ := w.specCheck()
			if tc.locked {
				w.pay(check, 1_000)
			}
			before := w.rows(check.ID())
			added := w.line(check.ID(), w.coffee, w.coffeeCategory, 1, 50_000)
			w.add(check, added)

			assert.Equal(t, tc.wantCharge, check.Financials().ChargeVND)
			assert.Equal(t, tc.wantNewShare, w.discounts(check.ID())[added.allocationID])
			if tc.locked {
				assert.Subset(t, w.rows(check.ID()), before, "a locked discount never changes")
			}
		})
	}
}

// TestCorrections runs each correction before and after the discounts lock.
func TestCorrections(t *testing.T) {
	type correction func(w *world, check *checkledger.Check, coffee line) (checkledger.Adjustment, error)
	ctx := context.Background()
	cancel := func(w *world, check *checkledger.Check, coffee line) (checkledger.Adjustment, error) {
		return check.CancelUnit(ctx, w.units(coffee.committedID, 2)[0], coffee.allocationID, w.by())
	}
	comp := func(w *world, check *checkledger.Check, coffee line) (checkledger.Adjustment, error) {
		unit := w.units(coffee.committedID, 2)[0]
		return check.CompUnit(ctx, w.waste(unit, coffee.allocationID), w.by())
	}
	withdraw := func(w *world, check *checkledger.Check, coffee line) (checkledger.Adjustment, error) {
		return check.Withdraw(ctx, coffee.allocationID, w.by())
	}
	for _, tc := range []struct {
		name                                string
		locked                              bool
		correct                             correction
		wantAmount, wantAfter, wantReleased int64
	}{
		// Unlocked: menu price is adjusted and what stays is discounted again.
		{"unlocked cancel", false, cancel, 50_000, 126_000, 0},
		{"unlocked comp", false, comp, 50_000, 126_000, 0},
		{"unlocked withdraw", false, withdraw, 100_000, 90_000, 0},
		// Locked: each coffee nets 50.000 - 10.000 - 4.000.
		{"locked cancel", true, cancel, 36_000, 126_000, 14_000},
		{"locked comp", true, comp, 36_000, 126_000, 14_000},
		{"locked withdraw", true, withdraw, 72_000, 90_000, 28_000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t)
			check, coffee, _ := w.specCheck()
			if tc.locked {
				w.pay(check, 1_000)
			}
			rows := w.rows(check.ID())

			got, err := tc.correct(w, check, coffee)
			require.NoError(t, err)

			assert.Equal(t, checkledger.Adjustment{ID: got.ID, AmountVND: tc.wantAmount,
				ChargeBeforeVND: 162_000, ChargeAfterVND: tc.wantAfter}, got)
			assert.Equal(t, tc.wantReleased, w.int(`SELECT COALESCE(sum(amount_vnd), 0)::bigint
				FROM discount_releases WHERE charge_adjustment_id = $1`, got.ID))
			w.requireStored(check)
			w.open(check.ID()) // the stored charge still satisfies the equation
			if tc.locked {
				assert.Equal(t, rows, w.rows(check.ID()))
			}
		})
	}
}

func TestCancelUnit_CanRaiseAnUnlockedCharge(t *testing.T) {
	w := newWorld(t)
	w.promotion(w.campaign(), "-50000 from 150000", "BILL", "FIXED", 50_000)
	w.exec(`UPDATE promotions SET min_bill_vnd = 150000`)
	check := w.open(w.check())
	small := w.line(check.ID(), w.coffee, w.coffeeCategory, 1, 10_000)
	w.add(check, small, w.line(check.ID(), w.cake, w.cakeCategory, 1, 140_000))

	got, err := check.CancelUnit(context.Background(), w.units(small.committedID, 1)[0], small.allocationID, w.by())
	require.NoError(t, err)
	assert.Equal(t, int64(100_000), got.ChargeBeforeVND)
	assert.Equal(t, int64(140_000), got.ChargeAfterVND)
}

func TestCancelUnit_LockedReleasesSumToTheDiscount(t *testing.T) {
	w := newWorld(t)
	w.promotion(w.campaign(), "-10000", "BILL", "FIXED", 10_000)
	check := w.open(w.check())
	l := w.line(check.ID(), w.coffee, w.coffeeCategory, 3, 50_000)
	w.add(check, l)
	w.pay(check, 1_000)
	units := w.units(l.committedID, 3)

	for i, released := range []int64{3_333, 3_333, 3_334} {
		got, err := check.CancelUnit(context.Background(), units[i], l.allocationID, w.by())
		require.NoError(t, err)
		assert.Equal(t, 50_000-released, got.AmountVND)
	}
	assert.Zero(t, check.Financials().ChargeVND)
	_, err := check.CancelUnit(context.Background(), units[0], l.allocationID, w.by())
	require.ErrorIs(t, err, checkledger.ErrInvariant, "no unit is left to correct")
}

func TestCorrection_Refusals(t *testing.T) {
	ctx := context.Background()
	t.Run("the same unit twice", func(t *testing.T) {
		w := newWorld(t)
		check, coffee, _ := w.specCheck()
		unit := w.units(coffee.committedID, 2)[0]
		_, err := check.CancelUnit(ctx, unit, coffee.allocationID, w.by())
		require.NoError(t, err)
		_, err = check.CancelUnit(ctx, unit, coffee.allocationID, w.by())
		require.ErrorIs(t, err, checkledger.ErrAlreadyCorrected)
	})
	t.Run("an allocation of another Check", func(t *testing.T) {
		w := newWorld(t)
		_, coffee, _ := w.specCheck()
		_, err := w.open(w.check()).Withdraw(ctx, coffee.allocationID, w.by())
		require.ErrorIs(t, err, checkledger.ErrInvariant)
	})
}

func TestSettleIfCovered(t *testing.T) {
	ctx := context.Background()
	id := func(v uuid.UUID) string { return v.String() }

	t.Run("by payment", func(t *testing.T) {
		w := newWorld(t)
		check, _, _ := w.specCheck()
		payment := w.pay(check, 162_000)
		require.NoError(t, check.SettleIfCovered(ctx, w.by()))
		require.NoError(t, check.SettleIfCovered(ctx, w.by()), "a settled Check is left alone")
		assert.Equal(t, []map[string]any{{
			"check_id": id(check.ID()), "sales_shift_id": id(w.shiftID), "payment_id": id(payment),
			"charge_before_vnd": 162_000.0, "charge_after_vnd": 162_000.0,
		}}, w.settledDetails(check.ID()))
		assert.Equal(t, int64(1), w.int(`SELECT count(*) FROM checks WHERE id = $1 AND state = 'SETTLED'
			AND settled_by_staff_identity_id = $2 AND settled_staff_access_session_id = $3
			AND settled_during_sales_shift_id = $4 AND settled_at = $5 AND discounts_locked_at = $5`,
			check.ID(), w.actor.StaffID, w.actor.SessionID, w.shiftID, w.by().At))
		assert.Equal(t, w.sessionID, w.id(`SELECT service_session_id FROM audit_events
			WHERE event_type = $1`, checkledger.EventSettled), "the event links to its Session")
	})
	t.Run("by corrections", func(t *testing.T) {
		w := newWorld(t)
		check, coffee, _ := w.specCheck()
		w.pay(check, 90_000)
		check = w.open(check.ID())
		got, err := check.Withdraw(ctx, coffee.allocationID, w.by())
		require.NoError(t, err)
		require.NoError(t, check.SettleIfCovered(ctx, w.by()))
		assert.Equal(t, []map[string]any{{
			"check_id": id(check.ID()), "sales_shift_id": id(w.shiftID),
			"charge_before_vnd": 162_000.0, "charge_after_vnd": 90_000.0,
			"charge_adjustment_ids": []any{id(got.ID)},
		}}, w.settledDetails(check.ID()))
	})
	t.Run("not while a balance remains", func(t *testing.T) {
		w := newWorld(t)
		check, _, _ := w.specCheck()
		w.pay(check, 161_999)
		require.False(t, check.Covered())
		require.NoError(t, check.SettleIfCovered(ctx, w.by()))
		assert.Empty(t, w.settledDetails(check.ID()))
	})
	t.Run("a free Check needs a shift", func(t *testing.T) {
		w := newWorld(t)
		w.promotion(w.campaign(), "free", "ITEM", "PERCENT", 100)
		check := w.open(w.check())
		w.add(check, w.line(check.ID(), w.coffee, w.coffeeCategory, 1, 50_000))
		require.True(t, check.Covered())
		by := w.by()
		by.ShiftID = uuid.Nil
		require.Error(t, check.SettleIfCovered(ctx, by))
		require.NoError(t, check.SettleIfCovered(ctx, w.by()))
		require.True(t, check.DiscountsLocked())
	})
}

func TestDiscountsLockedAt_KeepsFirstTime(t *testing.T) {
	ctx := context.Background()
	insertPayment := func(w *world, checkID uuid.UUID, amount int64) uuid.UUID {
		return w.id(`INSERT INTO payments (check_id, sales_shift_id, actor_staff_identity_id,
			staff_access_session_id, applied_amount_vnd, method, cash_tendered_vnd, change_due_vnd)
			VALUES ($1, $2, $3, $4, $5, 'CASH', $5, 0) RETURNING id`,
			checkID, w.shiftID, w.actor.StaffID, w.actor.SessionID, amount)
	}
	lockedAt := func(w *world, checkID uuid.UUID) time.Time {
		var at time.Time
		require.NoError(t, w.db.QueryRow(`SELECT discounts_locked_at FROM checks WHERE id = $1`, checkID).Scan(&at))
		return at
	}

	t.Run("LockCheckDiscounts", func(t *testing.T) {
		w := newWorld(t)
		check, _, _ := w.specCheck()
		first := w.by().At
		later := first.Add(time.Hour)

		require.NoError(t, check.PaymentRecorded(ctx, insertPayment(w, check.ID(), 1_000), first))
		require.NoError(t, check.PaymentRecorded(ctx, insertPayment(w, check.ID(), 1_000), later))

		assert.True(t, check.DiscountsLocked())
		assert.True(t, first.Equal(lockedAt(w, check.ID())), "locking again keeps the first moment")
	})

	t.Run("SettleCheck", func(t *testing.T) {
		w := newWorld(t)
		check, _, _ := w.specCheck()
		first := w.by().At
		later := first.Add(time.Hour)

		require.NoError(t, check.PaymentRecorded(ctx, insertPayment(w, check.ID(), 162_000), first))
		by := w.by()
		by.At = later
		require.NoError(t, check.SettleIfCovered(ctx, by))

		assert.True(t, check.DiscountsLocked())
		assert.True(t, first.Equal(lockedAt(w, check.ID())), "settling keeps the first lock moment")
		var settledAt time.Time
		require.NoError(t, w.db.QueryRow(`SELECT settled_at FROM checks WHERE id = $1`, check.ID()).Scan(&settledAt))
		assert.True(t, later.Equal(settledAt))
	})
}

func TestPaymentVoided(t *testing.T) {
	w := newWorld(t)
	check, _, _ := w.specCheck()
	payment := w.pay(check, 162_000)
	require.NoError(t, check.SettleIfCovered(context.Background(), w.by()))

	reopened, err := check.PaymentVoided(context.Background())
	require.NoError(t, err)
	assert.False(t, reopened, "nothing was voided")

	w.exec(`INSERT INTO payment_voids (payment_id, sales_shift_id, amount_vnd, reason,
		actor_staff_identity_id, staff_access_session_id, approved_by_staff_identity_id)
		VALUES ($1, $2, 162000, 'WRONG_AMOUNT', $3, $4, $3)`,
		payment, w.shiftID, w.actor.StaffID, w.actor.SessionID)
	reopened, err = check.PaymentVoided(context.Background())
	require.NoError(t, err)
	assert.True(t, reopened)
	assert.Equal(t, int64(162_000), check.Financials().BalanceVND)
	assert.True(t, w.open(check.ID()).DiscountsLocked(), "a void never unlocks")

	w.exec(`UPDATE payment_voids SET amount_vnd = 1`)
	_, err = checkledger.Open(context.Background(), w.q, check.ID())
	require.ErrorIs(t, err, checkledger.ErrInvariant, "a partial void is a defect")
}

func TestRearrange(t *testing.T) {
	ctx := context.Background()
	move := func(w *world, l line, to *checkledger.Check) {
		w.exec(`UPDATE charge_allocations SET check_id = $2 WHERE id = $1`, l.allocationID, to.ID())
	}
	t.Run("unlocked Checks are priced again", func(t *testing.T) {
		w := newWorld(t)
		check, coffee, _ := w.specCheck()
		other := w.open(w.check())
		require.NoError(t, check.Unprice(ctx))
		require.ErrorIs(t, check.SettleIfCovered(ctx, w.by()), checkledger.ErrInvariant)
		move(w, coffee, other)
		require.NoError(t, check.Reprice(ctx))
		require.NoError(t, other.Reprice(ctx))
		assert.Equal(t, int64(90_000), check.Financials().ChargeVND)
		assert.Equal(t, int64(72_000), other.Financials().ChargeVND)
	})
	t.Run("a locked Check refuses", func(t *testing.T) {
		w := newWorld(t)
		check, _, _ := w.specCheck()
		w.pay(check, 1_000)
		rows := w.rows(check.ID())
		require.ErrorIs(t, check.Unprice(ctx), checkledger.ErrDiscountsLocked)
		assert.Equal(t, rows, w.rows(check.ID()))
	})
	t.Run("locked discounts move unchanged", func(t *testing.T) {
		w := newWorld(t)
		from, coffee, cake := w.specCheck()
		target := w.open(w.check())
		w.add(target, w.line(target.ID(), w.cake, w.cakeCategory, 1, 100_000))
		require.Equal(t, int64(90_000), target.Financials().ChargeVND)
		rows := append(w.rows(target.ID()), w.rows(from.ID())...)
		move(w, coffee, target)
		move(w, cake, target)
		require.NoError(t, target.TakeDiscounts(ctx, from, w.by().At))
		require.NoError(t, target.Reprice(ctx))
		assert.True(t, target.DiscountsLocked())
		assert.Equal(t, int64(252_000), target.Financials().ChargeVND)
		assert.ElementsMatch(t, rows, w.rows(target.ID()))
	})
}

// unitDiscountSQL reads one unit's share through preparation_unit_discounts.
const unitDiscountSQL = `SELECT d.amount_vnd
	FROM preparation_units AS pu
	JOIN order_items AS oi ON oi.id = pu.order_item_id
	CROSS JOIN LATERAL preparation_unit_discounts(ARRAY[oi.committed_item_id]) AS d
	WHERE pu.id = $1 AND d.preparation_unit_id = pu.id`

func TestUnitDiscountView_SumsToAllocations(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t)
	w.promotion(w.campaign(), "-10000", "BILL", "FIXED", 10_000)
	first, second := w.open(w.check()), w.open(w.check())
	l := w.line(first.ID(), w.coffee, w.coffeeCategory, 5, 50_000)
	w.exec(`UPDATE charge_allocations SET quantity = 3 WHERE id = $1`, l.allocationID)
	moved := w.allocate(l.committedID, second.ID(), 2)
	units := w.units(l.committedID, 5)
	require.NoError(t, first.Reprice(ctx))
	require.NoError(t, second.Reprice(ctx))
	w.requireStored(first)
	w.requireStored(second)

	unitDiscounts := func() []int64 {
		result := make([]int64, len(units))
		for i, unit := range units {
			result[i] = w.int(unitDiscountSQL, unit)
		}
		return result
	}
	assert.Equal(t, []int64{3_333, 3_333, 3_334, 5_000, 5_000}, unitDiscounts())

	// A corrected unit keeps what it released; the rest share what remains.
	w.pay(first, 1_000)
	_, err := first.CancelUnit(ctx, units[1], l.allocationID, w.by())
	require.NoError(t, err)
	assert.Equal(t, []int64{3_333, 3_333, 3_334, 5_000, 5_000}, unitDiscounts())
	assert.Equal(t, int64(10_000), w.discounts(second.ID())[moved])

	// A unit corrected before locking released nothing.
	_, err = second.CancelUnit(ctx, units[3], moved, w.by())
	require.NoError(t, err)
	assert.Equal(t, []int64{3_333, 3_333, 3_334, 0, 10_000}, unitDiscounts())
}

func TestUnitDiscountView_MatchesSuccessivePlanUnit(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t)
	w.promotion(w.campaign(), "-11", "BILL", "FIXED", 11)
	check := w.open(w.check())
	l := w.line(check.ID(), w.coffee, w.coffeeCategory, 4, 50_000)
	units := w.units(l.committedID, 4)
	require.NoError(t, check.Reprice(ctx))
	w.pay(check, 1_000)

	unitDiscount := func(unit uuid.UUID) int64 {
		return w.int(unitDiscountSQL, unit)
	}
	var before []int64
	for _, unit := range units {
		before = append(before, unitDiscount(unit))
	}
	assert.Equal(t, []int64{2, 3, 3, 3}, before)

	for i, unit := range units {
		got, err := check.CancelUnit(ctx, unit, l.allocationID, w.by())
		require.NoError(t, err)
		assert.Equal(t, int64(1), w.int(
			`SELECT count(*) FROM discount_releases WHERE charge_adjustment_id = $1`, got.ID))
		assert.Equal(t, before[i], w.int(
			`SELECT COALESCE(sum(amount_vnd), 0)::bigint FROM discount_releases WHERE charge_adjustment_id = $1`,
			got.ID), "unit %d", i+1)
		for j, other := range units {
			assert.Equal(t, before[j], unitDiscount(other), "unit %d after correcting %d", j+1, i+1)
		}
	}
}

func TestEffectiveDiscountView_KeepsCompReleases(t *testing.T) {
	ctx := context.Background()
	w := newWorld(t)
	w.promotion(w.campaign(), "-10000", "BILL", "FIXED", 10_000)
	check := w.open(w.check())
	l := w.line(check.ID(), w.coffee, w.coffeeCategory, 3, 50_000)
	units := w.units(l.committedID, 3)
	require.NoError(t, check.Reprice(ctx))
	w.pay(check, 1_000)

	effective := func() int64 {
		return w.int(`SELECT amount_vnd FROM effective_check_discounts
			WHERE check_id = $1 AND charge_allocation_id = $2 AND committed_item_id = $3`,
			check.ID(), l.allocationID, l.committedID)
	}
	_, err := check.CompUnit(ctx, w.waste(units[0], l.allocationID), w.by())
	require.NoError(t, err)
	assert.Equal(t, int64(10_000), effective(), "comped units stay counted as discount")
	_, err = check.CancelUnit(ctx, units[1], l.allocationID, w.by())
	require.NoError(t, err)
	assert.Equal(t, int64(6_667), effective(), "a cancellation gives its share back")
}
