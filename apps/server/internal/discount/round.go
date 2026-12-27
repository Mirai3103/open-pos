package discount

import (
	"cmp"
	"math"
	"math/bits"
	"slices"
)

// percentAmount is percent of base, rounded up to the next 1.000đ and never
// more than base. The base is split so that no step overflows.
func percentAmount(base, percent int64) int64 {
	if base <= 0 || percent <= 0 {
		return 0
	}
	if percent >= 100 {
		return base
	}
	const step = 100_000 // 100 percent × 1.000đ
	thousands := base/step*percent + (base%step*percent+step-1)/step
	if thousands > base/1_000 {
		return base
	}
	return thousands * 1_000
}

// allocate divides amount over nets in proportion, by largest remainder with
// ties going to the earlier entry. The result sums to amount. The caller
// ensures 0 < amount <= total, where total is the sum of nets.
func allocate(amount, total int64, nets []int64) []int64 {
	shares := make([]int64, len(nets))
	remainders := make([]uint64, len(nets))
	order := make([]int, len(nets))
	left := amount
	if amount <= 0 || total <= 0 || amount > total {
		return shares
	}
	for i, net := range nets {
		if net < 0 || net > total {
			return shares
		}
		// amount × net can exceed int64, so the product is 128 bits wide.
		high, low := bits.Mul64(uint64(amount), uint64(net))
		quotient, remainder := bits.Div64(high, low, uint64(total))
		if quotient > math.MaxInt64 {
			return shares
		}
		shares[i], remainders[i], order[i] = int64(quotient), remainder, i
		left -= shares[i]
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(remainders[b], remainders[a]) })
	for _, i := range order[:left] {
		shares[i]++
	}
	return shares
}

// SplitUnitShare returns one unit's part of a line's remaining discount,
// rounded down. The last unit takes all that remains.
func SplitUnitShare(remainingVND int64, remainingUnits int32) int64 {
	if remainingUnits <= 1 {
		return remainingVND
	}
	return remainingVND / int64(remainingUnits)
}
