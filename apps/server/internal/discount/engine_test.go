package discount

import (
	"math"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var now = time.Date(2027, time.January, 6, 12, 0, 0, 0, cafe)

func id(n byte) uuid.UUID { return uuid.UUID{15: n} }

func vnd(v int64) *int64 { return &v }

func line(n byte, price int64, quantity int32) Line {
	return Line{AllocationID: id(n), MenuItemID: id(n + 100), UnitPriceVND: price, Quantity: quantity, EligibleAt: now}
}

func promo(n byte, scope Scope, kind Kind, value int64) Promotion {
	p := january()
	p.ID, p.Scope, p.Kind, p.Value = id(n), scope, kind, value
	p.WholeMenu = scope == ScopeItem
	return p
}

func evaluate(t *testing.T, lines []Line, promotions ...Promotion) Result {
	t.Helper()
	got, err := Evaluate(lines, promotions, now, nil)
	require.NoError(t, err)
	return got
}

func TestEvaluate_SpecExample(t *testing.T) {
	coffee, cake := id(1), id(2)
	item := promo(10, ScopeItem, KindPercent, 20)
	item.WholeMenu = false
	item.MenuItemIDs = map[uuid.UUID]struct{}{id(101): {}}
	bill := promo(11, ScopeBill, KindPercent, 10)
	bill.MinBillVND, bill.MaxBillVND = vnd(150_000), vnd(500_000)

	got := evaluate(t, []Line{line(1, 50_000, 2), line(2, 100_000, 1)}, item, bill)

	require.Equal(t, int64(200_000), got.SubtotalVND)
	require.Equal(t, int64(38_000), got.DiscountVND)
	require.Len(t, got.Applied, 2)
	require.Equal(t, item.ID, got.Applied[0].Promotion.ID)
	require.Equal(t, int64(20_000), got.Applied[0].AmountVND)
	require.Equal(t, []Share{{coffee, 20_000}}, got.Applied[0].Shares)
	require.Equal(t, bill.ID, got.Applied[1].Promotion.ID)
	require.Equal(t, int64(18_000), got.Applied[1].AmountVND)
	require.Equal(t, []Share{{coffee, 8_000}, {cake, 10_000}}, got.Applied[1].Shares)
}

func TestPercentRoundsUpPerUnit(t *testing.T) {
	got := evaluate(t, []Line{line(1, 29_000, 2)}, promo(10, ScopeItem, KindPercent, 15))
	assert.Equal(t, int64(10_000), got.DiscountVND)
}

func TestPercentNeverExceedsPrice(t *testing.T) {
	got := evaluate(t, []Line{line(1, 500, 1)}, promo(10, ScopeItem, KindPercent, 50))
	assert.Equal(t, int64(500), got.DiscountVND)

	got = evaluate(t, []Line{line(1, 500, 1)}, promo(10, ScopeBill, KindPercent, 50))
	assert.Equal(t, int64(500), got.DiscountVND)
}

func TestBillPercentCapAfterRounding(t *testing.T) {
	bill := promo(10, ScopeBill, KindPercent, 10)
	bill.MaxDiscountVND = vnd(33_500)
	got := evaluate(t, []Line{line(1, 333_000, 1)}, bill)
	assert.Equal(t, int64(33_500), got.DiscountVND)
}

func TestFixedItemAppliesPerUnitAndClamps(t *testing.T) {
	got := evaluate(t, []Line{line(1, 10_000, 3)}, promo(10, ScopeItem, KindFixed, 15_000))
	assert.Equal(t, int64(30_000), got.DiscountVND)

	got = evaluate(t, []Line{line(1, 10_000, 3)}, promo(10, ScopeItem, KindFixed, 2_500))
	assert.Equal(t, int64(7_500), got.DiscountVND, "fixed amounts are not rounded")
}

func TestBestPromotionWinsThenOldestThenLowestID(t *testing.T) {
	for _, scope := range []Scope{ScopeItem, ScopeBill} {
		t.Run(string(scope), func(t *testing.T) {
			winner := func(promotions ...Promotion) uuid.UUID {
				got := evaluate(t, []Line{line(1, 100_000, 1)}, promotions...)
				require.Len(t, got.Applied, 1)
				return got.Applied[0].Promotion.ID
			}
			small := promo(1, scope, KindFixed, 5_000)
			big := promo(2, scope, KindPercent, 10)
			assert.Equal(t, big.ID, winner(small, big))

			older := promo(4, scope, KindFixed, 10_000)
			older.CreatedAt = now.Add(-time.Hour)
			newer := promo(3, scope, KindFixed, 10_000)
			newer.CreatedAt = now
			assert.Equal(t, older.ID, winner(newer, older))
			assert.Equal(t, older.ID, winner(older, newer))

			low, high := promo(5, scope, KindFixed, 10_000), promo(6, scope, KindFixed, 10_000)
			assert.Equal(t, low.ID, winner(high, low))
			assert.Equal(t, low.ID, winner(low, high))
		})
	}
}

func TestBillBoundsAreInclusiveOnSubtotal(t *testing.T) {
	bill := promo(10, ScopeBill, KindFixed, 1_000)
	bill.MinBillVND, bill.MaxBillVND = vnd(150_000), vnd(500_000)
	for price, want := range map[int64]int64{149_999: 0, 150_000: 1_000, 500_000: 1_000, 500_001: 0} {
		got := evaluate(t, []Line{line(1, price, 1)}, bill)
		assert.Equal(t, want, got.DiscountVND, "subtotal %d", price)
	}

	// Item discounts do not move the Subtotal the bounds test.
	got := evaluate(t, []Line{line(1, 150_000, 1)}, bill, promo(11, ScopeItem, KindPercent, 50))
	assert.Equal(t, int64(76_000), got.DiscountVND)
}

func TestItemPromotionHonoursBillBounds(t *testing.T) {
	item := promo(10, ScopeItem, KindFixed, 1_000)
	item.MinBillVND = vnd(100_000)
	lines := []Line{line(1, 50_000, 1)}
	assert.Zero(t, evaluate(t, lines, item).DiscountVND)

	applied, err := EvaluateItems(lines, []Promotion{item, promo(11, ScopeBill, KindFixed, 9_000)}, 100_000)
	require.NoError(t, err)
	require.Len(t, applied, 1)
	assert.Equal(t, []Share{{id(1), 1_000}}, applied[0].Shares)
}

func TestCompedUnitsCountTowardSubtotalOnly(t *testing.T) {
	bill := promo(10, ScopeBill, KindPercent, 10)
	bill.MinBillVND = vnd(150_000)
	comped := line(1, 50_000, 1)
	comped.CompedQuantity = 2
	allComped := line(2, 20_000, 0)
	allComped.CompedQuantity = 1

	got := evaluate(t, []Line{comped, allComped}, bill, promo(11, ScopeItem, KindFixed, 10_000))

	assert.Equal(t, int64(170_000), got.SubtotalVND)
	assert.Equal(t, int64(14_000), got.DiscountVND) // 10_000 item + 10% of 40_000
	for _, applied := range got.Applied {
		require.Len(t, applied.Shares, 1)
		assert.Equal(t, id(1), applied.Shares[0].AllocationID)
	}
}

func TestLargestRemainderSharesSumExactly(t *testing.T) {
	lines := []Line{line(1, 10_000, 1), line(2, 10_000, 1), line(3, 10_000, 1)}
	got := evaluate(t, lines, promo(10, ScopeBill, KindFixed, 10_000))
	require.Len(t, got.Applied, 1)
	assert.Equal(t, []Share{{id(1), 3_334}, {id(2), 3_333}, {id(3), 3_333}}, got.Applied[0].Shares)

	// The leftover goes to the largest remainder, not the first line.
	got = evaluate(t, []Line{line(1, 1, 1), line(2, 2, 1)}, promo(10, ScopeBill, KindFixed, 2))
	assert.Equal(t, []Share{{id(1), 1}, {id(2), 1}}, got.Applied[0].Shares)

	// Amount times net exceeds int64.
	huge := int64(math.MaxInt64 / 2)
	got = evaluate(t, []Line{line(1, huge, 1), line(2, huge, 1)}, promo(10, ScopeBill, KindFixed, huge))
	assert.Equal(t, []Share{{id(1), huge/2 + 1}, {id(2), huge / 2}}, got.Applied[0].Shares)
}

func TestCategoryItemAndWholeMenuTargets(t *testing.T) {
	drinks := id(50)
	inCategory := line(1, 10_000, 1)
	inCategory.CategoryID = uuid.NullUUID{UUID: drinks, Valid: true}
	byItem, neither := line(2, 10_000, 1), line(3, 10_000, 1)

	targeted := promo(10, ScopeItem, KindFixed, 1_000)
	targeted.WholeMenu = false
	targeted.CategoryIDs = map[uuid.UUID]struct{}{drinks: {}}
	targeted.MenuItemIDs = map[uuid.UUID]struct{}{byItem.MenuItemID: {}}
	lines := []Line{inCategory, byItem, neither}

	got := evaluate(t, lines, targeted)
	require.Len(t, got.Applied, 1)
	assert.Equal(t, []Share{{id(1), 1_000}, {id(2), 1_000}}, got.Applied[0].Shares)

	got = evaluate(t, lines, targeted, promo(11, ScopeItem, KindFixed, 500))
	require.Len(t, got.Applied, 2)
	assert.Equal(t, []Share{{id(3), 500}}, got.Applied[1].Shares)
}

func TestItemsUseEligibleAtAndBillUsesBillAt(t *testing.T) {
	window := []Window{{Weekday: 3, StartMinute: 660, EndMinute: 900}}
	item, bill := promo(10, ScopeItem, KindFixed, 1_000), promo(11, ScopeBill, KindFixed, 2_000)
	item.Windows, bill.Windows = window, window
	outside := now.Add(4 * time.Hour)
	late := line(2, 10_000, 1)
	late.EligibleAt = outside

	got := evaluate(t, []Line{line(1, 10_000, 1), late}, item, bill)
	assert.Equal(t, int64(3_000), got.DiscountVND)

	got, err := Evaluate([]Line{line(1, 10_000, 1)}, []Promotion{item, bill}, outside, nil)
	require.NoError(t, err)
	assert.Equal(t, int64(1_000), got.DiscountVND)
}

func TestEvaluateRejectsOverflow(t *testing.T) {
	comped := line(1, 1, math.MaxInt32)
	comped.CompedQuantity = math.MaxInt32
	comped.UnitPriceVND = math.MaxInt64 / math.MaxInt32
	cases := map[string][]Line{
		"line":            {line(1, math.MaxInt64, 2)},
		"sum":             {line(1, math.MaxInt64, 1), line(2, 1, 1)},
		"comped":          {comped},
		"negative price":  {line(1, -1, 1)},
		"negative amount": {line(1, 1, -1)},
	}
	for name, lines := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Evaluate(lines, nil, now, nil)
			assert.ErrorIs(t, err, ErrInvalidAmount)
			_, err = EvaluateItems(lines, nil, 0)
			assert.ErrorIs(t, err, ErrInvalidAmount)
		})
	}

	got := evaluate(t, []Line{line(1, math.MaxInt64, 1)}, promo(10, ScopeBill, KindPercent, 100))
	assert.Equal(t, int64(math.MaxInt64), got.DiscountVND)
}

func TestEmptyLinesGiveZeroResult(t *testing.T) {
	got := evaluate(t, nil, promo(10, ScopeBill, KindFixed, 1_000), promo(11, ScopeItem, KindFixed, 1_000))
	assert.Equal(t, Result{}, got)
}

func TestSplitUnitShare(t *testing.T) {
	remaining := int64(10_000)
	var released []int64
	for units := int32(3); units > 0; units-- {
		share := SplitUnitShare(remaining, units)
		released = append(released, share)
		remaining -= share
	}
	assert.Equal(t, []int64{3_333, 3_333, 3_334}, released)
}

func TestManualStacksOnPromotions(t *testing.T) {
	staffID := id(90)
	billManual := Manual{Kind: KindPercent, Value: 20, StaffID: staffID, Reason: "VIP"}
	itemPromo := promo(10, ScopeItem, KindPercent, 10)

	got, err := Evaluate([]Line{line(1, 35_000, 2)}, []Promotion{itemPromo}, now, []Manual{billManual})
	require.NoError(t, err)

	require.Equal(t, int64(70_000), got.SubtotalVND)
	require.Equal(t, int64(21_000), got.DiscountVND)
	require.Len(t, got.Applied, 2)

	assert.Equal(t, itemPromo.ID, got.Applied[0].Promotion.ID)
	assert.Nil(t, got.Applied[0].Manual)
	assert.Equal(t, int64(8_000), got.Applied[0].AmountVND)
	assert.Equal(t, []Share{{id(1), 8_000}}, got.Applied[0].Shares)

	assert.Equal(t, Promotion{Scope: ScopeBill, Kind: KindPercent, Value: 20, Name: ManualBillName}, got.Applied[1].Promotion)
	require.NotNil(t, got.Applied[1].Manual)
	assert.Equal(t, billManual, *got.Applied[1].Manual)
	assert.Equal(t, int64(13_000), got.Applied[1].AmountVND)
	assert.Equal(t, []Share{{id(1), 13_000}}, got.Applied[1].Shares)
}

func TestManualLinePercentRoundsPerUnit(t *testing.T) {
	t.Run("standalone", func(t *testing.T) {
		l := line(1, 35_000, 2)
		m := Manual{Kind: KindPercent, Value: 10, StaffID: id(91), Reason: "Staff"}
		l.Manual = &m

		got, err := Evaluate([]Line{l}, nil, now, nil)
		require.NoError(t, err)
		require.Len(t, got.Applied, 1)
		assert.Equal(t, int64(8_000), got.DiscountVND)
		assert.Equal(t, Promotion{Scope: ScopeItem, Kind: KindPercent, Value: 10, Name: ManualItemName}, got.Applied[0].Promotion)
		require.NotNil(t, got.Applied[0].Manual)
		assert.Equal(t, m, *got.Applied[0].Manual)
		assert.Equal(t, []Share{{id(1), 8_000}}, got.Applied[0].Shares)
	})

	t.Run("stacks on percent item promotion remainder per unit", func(t *testing.T) {
		l := line(1, 35_000, 2)
		m := Manual{Kind: KindPercent, Value: 10, StaffID: id(91), Reason: "Stack"}
		l.Manual = &m
		itemPromo := promo(10, ScopeItem, KindPercent, 10) // 4_000/unit, remaining 31_000/unit

		got, err := Evaluate([]Line{l}, []Promotion{itemPromo}, now, nil)
		require.NoError(t, err)
		require.Len(t, got.Applied, 2)
		assert.Equal(t, int64(8_000), got.Applied[0].AmountVND)
		assert.Equal(t, int64(8_000), got.Applied[1].AmountVND) // roundUp1000(3_100) * 2
		assert.Equal(t, int64(16_000), got.DiscountVND)
	})

	t.Run("stacks on fixed item promotion remainder per unit", func(t *testing.T) {
		l := line(1, 35_000, 1)
		m := Manual{Kind: KindPercent, Value: 10, StaffID: id(91), Reason: "Stack fixed"}
		l.Manual = &m
		itemPromo := promo(10, ScopeItem, KindFixed, 15_000) // remaining 20_000/unit

		got, err := Evaluate([]Line{l}, []Promotion{itemPromo}, now, nil)
		require.NoError(t, err)
		require.Len(t, got.Applied, 2)
		assert.Equal(t, int64(15_000), got.Applied[0].AmountVND)
		assert.Equal(t, int64(2_000), got.Applied[1].AmountVND) // 10% of 20_000, not 35_000
		assert.Equal(t, int64(17_000), got.DiscountVND)
	})
}

func TestManualLineFixedIsPerUnit(t *testing.T) {
	l := line(1, 35_000, 2)
	m := Manual{Kind: KindFixed, Value: 5_000, StaffID: id(92), Reason: "Damage"}
	l.Manual = &m

	got, err := Evaluate([]Line{l}, nil, now, nil)
	require.NoError(t, err)
	require.Len(t, got.Applied, 1)
	assert.Equal(t, int64(10_000), got.DiscountVND)
	assert.Equal(t, int64(10_000), got.Applied[0].AmountVND)
	assert.Equal(t, []Share{{id(1), 10_000}}, got.Applied[0].Shares)
}

func TestManualNeverExceedsRemainder(t *testing.T) {
	t.Run("line fixed capped after item promotion", func(t *testing.T) {
		l := line(1, 35_000, 1)
		m := Manual{Kind: KindFixed, Value: 50_000, StaffID: id(93), Reason: "Comp"}
		l.Manual = &m
		itemPromo := promo(10, ScopeItem, KindPercent, 10) // 4_000 off, 31_000 left

		got, err := Evaluate([]Line{l}, []Promotion{itemPromo}, now, nil)
		require.NoError(t, err)
		require.Len(t, got.Applied, 2)
		assert.Equal(t, int64(4_000), got.Applied[0].AmountVND)
		assert.Equal(t, int64(31_000), got.Applied[1].AmountVND)
		assert.Equal(t, int64(35_000), got.DiscountVND)
	})

	t.Run("bill fixed capped at remaining net and shares sum to it", func(t *testing.T) {
		l1, l2 := line(1, 20_000, 1), line(2, 30_000, 1)
		itemPromo := promo(10, ScopeItem, KindFixed, 5_000)
		itemPromo.WholeMenu = false
		itemPromo.MenuItemIDs = map[uuid.UUID]struct{}{l1.MenuItemID: {}}
		billManual := Manual{Kind: KindFixed, Value: 999_999, StaffID: id(93), Reason: "Huge"}

		got, err := Evaluate([]Line{l1, l2}, []Promotion{itemPromo}, now, []Manual{billManual})
		require.NoError(t, err)
		require.Len(t, got.Applied, 2)
		assert.Equal(t, int64(5_000), got.Applied[0].AmountVND)
		assert.Equal(t, int64(45_000), got.Applied[1].AmountVND)
		assert.Equal(t, int64(50_000), got.DiscountVND)
		var shareSum int64
		for _, s := range got.Applied[1].Shares {
			shareSum += s.AmountVND
		}
		assert.Equal(t, int64(45_000), shareSum)
		assert.Equal(t, []Share{{id(1), 15_000}, {id(2), 30_000}}, got.Applied[1].Shares)
	})
}

func TestManualKeepsBillPromotionThreshold(t *testing.T) {
	l := line(1, 35_000, 2)
	m := Manual{Kind: KindFixed, Value: 10_000, StaffID: id(94), Reason: "Goodwill"}
	l.Manual = &m
	billPromo := promo(10, ScopeBill, KindFixed, 5_000)
	billPromo.MinBillVND = vnd(70_000)

	got, err := Evaluate([]Line{l}, []Promotion{billPromo}, now, nil)
	require.NoError(t, err)
	require.Equal(t, int64(70_000), got.SubtotalVND)
	require.Len(t, got.Applied, 2)
	assert.Equal(t, ManualItemName, got.Applied[0].Promotion.Name)
	assert.Equal(t, int64(20_000), got.Applied[0].AmountVND)
	assert.Equal(t, billPromo.ID, got.Applied[1].Promotion.ID)
	assert.Equal(t, int64(5_000), got.Applied[1].AmountVND)
	assert.Equal(t, int64(25_000), got.DiscountVND)
}

func TestSeveralManualBillsApplyInOrder(t *testing.T) {
	b1 := Manual{Kind: KindFixed, Value: 10_000, StaffID: id(95), Reason: "First"}
	b2 := Manual{Kind: KindFixed, Value: 50_000, StaffID: id(96), Reason: "Second"}

	got, err := Evaluate([]Line{line(1, 40_000, 1)}, nil, now, []Manual{b1, b2})
	require.NoError(t, err)
	require.Len(t, got.Applied, 2)
	assert.Equal(t, int64(10_000), got.Applied[0].AmountVND)
	require.NotNil(t, got.Applied[0].Manual)
	assert.Equal(t, b1, *got.Applied[0].Manual)
	assert.Equal(t, int64(30_000), got.Applied[1].AmountVND)
	require.NotNil(t, got.Applied[1].Manual)
	assert.Equal(t, b2, *got.Applied[1].Manual)
	assert.Equal(t, int64(40_000), got.DiscountVND)

	t.Run("subsequent bill allocates over updated remaining nets", func(t *testing.T) {
		l1, l2, l3 := line(1, 10_000, 1), line(2, 10_000, 1), line(3, 10_000, 1)
		first := Manual{Kind: KindFixed, Value: 2, StaffID: id(95), Reason: "First"}
		rest := Manual{Kind: KindFixed, Value: 999_999, StaffID: id(96), Reason: "Rest"}
		got, err := Evaluate([]Line{l1, l2, l3}, nil, now, []Manual{first, rest})
		require.NoError(t, err)
		require.Len(t, got.Applied, 2)
		assert.Equal(t, []Share{{id(1), 1}, {id(2), 1}}, got.Applied[0].Shares)
		assert.Equal(t, []Share{{id(1), 9_999}, {id(2), 9_999}, {id(3), 10_000}}, got.Applied[1].Shares)
	})
}

func TestManualZeroRemainderIsOmitted(t *testing.T) {
	fullyDiscounted := line(1, 35_000, 1)
	m := Manual{Kind: KindPercent, Value: 10, StaffID: id(97), Reason: "Zero"}
	fullyDiscounted.Manual = &m

	allComped := line(2, 20_000, 0)
	allComped.CompedQuantity = 1
	allComped.Manual = &m

	active := line(3, 10_000, 1)
	activeManual := Manual{Kind: KindFixed, Value: 2_000, StaffID: id(97), Reason: "Active"}
	active.Manual = &activeManual

	itemPromo := promo(10, ScopeItem, KindFixed, 35_000)
	itemPromo.WholeMenu = false
	itemPromo.MenuItemIDs = map[uuid.UUID]struct{}{fullyDiscounted.MenuItemID: {}}

	billManual1 := Manual{Kind: KindFixed, Value: 8_000, StaffID: id(98), Reason: "Uses rest"}
	billManual2 := Manual{Kind: KindFixed, Value: 5_000, StaffID: id(98), Reason: "No remainder"}

	got, err := Evaluate([]Line{fullyDiscounted, allComped, active}, []Promotion{itemPromo}, now, []Manual{billManual1, billManual2})
	require.NoError(t, err)
	require.Len(t, got.Applied, 3)

	assert.Equal(t, itemPromo.ID, got.Applied[0].Promotion.ID)
	assert.Equal(t, []Share{{id(1), 35_000}}, got.Applied[0].Shares)

	assert.Equal(t, ManualItemName, got.Applied[1].Promotion.Name)
	assert.Equal(t, []Share{{id(3), 2_000}}, got.Applied[1].Shares)

	assert.Equal(t, ManualBillName, got.Applied[2].Promotion.Name)
	assert.Equal(t, []Share{{id(3), 8_000}}, got.Applied[2].Shares)

	applied, err := EvaluateItems([]Line{fullyDiscounted, allComped, active}, []Promotion{itemPromo}, 65_000)
	require.NoError(t, err)
	require.Len(t, applied, 2)
	assert.Equal(t, itemPromo.ID, applied[0].Promotion.ID)
	assert.Equal(t, ManualItemName, applied[1].Promotion.Name)
	assert.Equal(t, []Share{{id(3), 2_000}}, applied[1].Shares)
}

func TestManualAllFourStages(t *testing.T) {
	l := line(1, 35_000, 2)
	l.Manual = &Manual{Kind: KindFixed, Value: 1_000, StaffID: id(90), Reason: "Line"}

	got, err := Evaluate([]Line{l},
		[]Promotion{promo(10, ScopeItem, KindPercent, 10), promo(11, ScopeBill, KindPercent, 10)},
		now, []Manual{{Kind: KindPercent, Value: 20, StaffID: id(90), Reason: "Bill"}})
	require.NoError(t, err)

	amounts := make([]int64, len(got.Applied))
	for i, a := range got.Applied {
		amounts[i] = a.AmountVND
	}
	// 70,000 - 8,000 - 2,000 = 60,000; 10% = 6,000; 20% of 54,000 rounds to 11,000.
	assert.Equal(t, []int64{8_000, 2_000, 6_000, 11_000}, amounts)
}

func TestManualBillOnNothingIsOmitted(t *testing.T) {
	bills := []Manual{{Kind: KindFixed, Value: 5_000, StaffID: id(90), Reason: "Bill"}}
	for name, lines := range map[string][]Line{"empty": nil, "all cancelled": {line(1, 35_000, 0)}} {
		got, err := Evaluate(lines, nil, now, bills)
		require.NoError(t, err, name)
		assert.Empty(t, got.Applied, name)
		assert.Zero(t, got.DiscountVND, name)
	}
}
