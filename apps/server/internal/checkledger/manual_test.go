package checkledger

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestShareAmount(t *testing.T) {
	for name, tc := range map[string]struct{ amount, moved, total, want int64 }{
		"rounds down":        {50_000, 10_000, 110_000, 4_545},
		"everything moves":   {50_000, 110_000, 110_000, 50_000},
		"nothing moves":      {50_000, 0, 110_000, 0},
		"nothing to share":   {0, 10_000, 110_000, 0},
		"no base":            {50_000, 0, 0, 0},
		"product over int64": {math.MaxInt64, math.MaxInt64 - 1, math.MaxInt64, math.MaxInt64 - 1},
	} {
		assert.Equal(t, tc.want, shareAmount(tc.amount, tc.moved, tc.total), name)
	}
}
