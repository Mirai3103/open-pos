package reports

import (
	"errors"
	"fmt"
	"math"
	"time"
)

// MaxReportDays bounds the span of one report period.
const MaxReportDays = 366

const (
	minTZOffsetMinutes = -720
	maxTZOffsetMinutes = 840
)

// ErrInvalidPeriod is returned when a report period or timezone offset is out of bounds.
var ErrInvalidPeriod = errors.New("invalid report period")

// PeriodQuery defines the half-open report interval [From, To) and the client's
// UTC offset in minutes used for local day and hour bucketing.
type PeriodQuery struct {
	From            time.Time
	To              time.Time
	TZOffsetMinutes int
}

// ValidatePeriod checks that From < To, span <= MaxReportDays, and
// TZOffsetMinutes is within [-720, 840].
func ValidatePeriod(q PeriodQuery) error {
	if q.From.IsZero() || q.To.IsZero() {
		return fmt.Errorf("%w: from and to are required", ErrInvalidPeriod)
	}
	if !q.From.Before(q.To) {
		return fmt.Errorf("%w: from must be before to", ErrInvalidPeriod)
	}
	if q.To.Sub(q.From) > MaxReportDays*24*time.Hour {
		return fmt.Errorf("%w: period must not exceed %d days", ErrInvalidPeriod, MaxReportDays)
	}
	if q.TZOffsetMinutes < minTZOffsetMinutes || q.TZOffsetMinutes > maxTZOffsetMinutes {
		return fmt.Errorf("%w: tz_offset_minutes must be between %d and %d",
			ErrInvalidPeriod, minTZOffsetMinutes, maxTZOffsetMinutes)
	}
	return nil
}

// Location returns a fixed timezone for the client's UTC offset.
func (q PeriodQuery) Location() *time.Location {
	return time.FixedZone("client", q.TZOffsetMinutes*60)
}

// Previous returns the immediately preceding period of equal duration [From-d, From).
func (q PeriodQuery) Previous() PeriodQuery {
	d := q.To.Sub(q.From)
	return PeriodQuery{
		From:            q.From.Add(-d),
		To:              q.From,
		TZOffsetMinutes: q.TZOffsetMinutes,
	}
}

// PreviousComparable returns the comparison window for Overview deltas. For a
// finished period it returns Previous() with partial=false. When [From, To)
// includes now (e.g. "Hôm nay" or "7 ngày"), it compares against the same
// elapsed duration from the start of the preceding period so partial days do
// not compare unfairly against a full prior day.
func (q PeriodQuery) PreviousComparable(now time.Time) (prev PeriodQuery, partial bool) {
	if !q.IncludesNow(now) {
		return q.Previous(), false
	}
	d := q.To.Sub(q.From)
	prevFrom := q.From.Add(-d)
	elapsed := now.Sub(q.From)
	if elapsed < 0 {
		elapsed = 0
	}
	prevTo := prevFrom.Add(elapsed)
	if prevTo.After(q.From) {
		prevTo = q.From
	}
	return PeriodQuery{
		From:            prevFrom,
		To:              prevTo,
		TZOffsetMinutes: q.TZOffsetMinutes,
	}, true
}

// DayKeys returns every contiguous local calendar date (YYYY-MM-DD) overlapped
// by the half-open interval [From, To) in Location().
func (q PeriodQuery) DayKeys() []string {
	if !q.From.Before(q.To) {
		return []string{}
	}
	loc := q.Location()
	start := q.From.In(loc)
	last := q.To.Add(-time.Nanosecond).In(loc)

	cur := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, loc)
	end := time.Date(last.Year(), last.Month(), last.Day(), 0, 0, 0, 0, loc)

	keys := make([]string, 0, int(end.Sub(cur)/(24*time.Hour))+1)
	for !cur.After(end) {
		keys = append(keys, cur.Format("2006-01-02"))
		cur = cur.AddDate(0, 0, 1)
	}
	return keys
}

// IncludesNow reports whether now falls within the half-open interval [From, To).
func (q PeriodQuery) IncludesNow(now time.Time) bool {
	return !now.Before(q.From) && now.Before(q.To)
}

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
