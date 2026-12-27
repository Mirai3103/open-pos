package reports

import (
	"math"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/period"
)

// PeriodQuery is the parsed, validated period a report body receives.
type PeriodQuery = period.Period

// ErrInvalidPeriod is the shared period sentinel, aliased for the HTTP mapping.
var ErrInvalidPeriod = period.ErrInvalid

// Round1 rounds v to 1 decimal place and normalizes -0.0 to +0.0.
func Round1(v float64) float64 {
	r := math.Round(v*10) / 10
	if r == 0 {
		return 0
	}
	return r
}

// SafePct returns part/whole*100 rounded to 1 decimal place, or nil when whole <= 0.
func SafePct(part, whole int64) *float64 {
	if whole <= 0 {
		return nil
	}
	v := Round1(float64(part) * 100 / float64(whole))
	return &v
}
