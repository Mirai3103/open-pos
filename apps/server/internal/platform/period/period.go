// Package period is the report period every business report shares: the
// half-open interval [From, To) with the client's UTC offset, its one parser
// and validator, and the authorized read that parses it.
//
// A report takes a Raw period and runs through ExecuteRead, so a malformed
// period from an unauthorized caller is denied and audited like any other
// request, never answered with what was malformed (ADR-097).
package period

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"time"
)

// MaxDays bounds the span of one period.
const MaxDays = 366

const (
	minTZOffsetMinutes = -720
	maxTZOffsetMinutes = 840
)

// ErrInvalid is returned for a period that cannot be parsed or is out of
// bounds. Slices alias it and map it to 400 INVALID_PERIOD.
var ErrInvalid = errors.New("invalid report period")

// Raw is a period as the request carried it, not yet parsed.
type Raw struct {
	From            string
	To              string
	TZOffsetMinutes string
}

// FromValues reads the from, to and tz_offset_minutes query parameters. It
// cannot fail: ExecuteRead reports what is malformed, after authorization.
func FromValues(v url.Values) Raw {
	return Raw{From: v.Get("from"), To: v.Get("to"), TZOffsetMinutes: v.Get("tz_offset_minutes")}
}

// Parse parses and validates the period. An empty offset means UTC. Reports
// reach it through ExecuteRead; calling it before authorization breaks
// ADR-097.
func (r Raw) Parse() (Period, error) {
	from, errFrom := time.Parse(time.RFC3339, r.From)
	to, errTo := time.Parse(time.RFC3339, r.To)
	if errFrom != nil || errTo != nil {
		return Period{}, fmt.Errorf("%w: from and to must be RFC 3339", ErrInvalid)
	}
	offset := 0
	if r.TZOffsetMinutes != "" {
		parsed, err := strconv.Atoi(r.TZOffsetMinutes)
		if err != nil {
			return Period{}, fmt.Errorf("%w: tz_offset_minutes must be an integer", ErrInvalid)
		}
		offset = parsed
	}
	p := Period{From: from, To: to, TZOffsetMinutes: offset}
	if err := p.Validate(); err != nil {
		return Period{}, err
	}
	return p, nil
}

// Period is the half-open interval [From, To) and the client's UTC offset in
// minutes, used for local day and hour bucketing.
type Period struct {
	From            time.Time
	To              time.Time
	TZOffsetMinutes int
}

// Validate checks that From is before To, the span is at most MaxDays, and
// TZOffsetMinutes is within [-720, 840].
func (p Period) Validate() error {
	if p.From.IsZero() || p.To.IsZero() {
		return fmt.Errorf("%w: from and to are required", ErrInvalid)
	}
	if !p.From.Before(p.To) {
		return fmt.Errorf("%w: from must be before to", ErrInvalid)
	}
	if p.To.Sub(p.From) > MaxDays*24*time.Hour {
		return fmt.Errorf("%w: period must not exceed %d days", ErrInvalid, MaxDays)
	}
	if p.TZOffsetMinutes < minTZOffsetMinutes || p.TZOffsetMinutes > maxTZOffsetMinutes {
		return fmt.Errorf("%w: tz_offset_minutes must be between %d and %d",
			ErrInvalid, minTZOffsetMinutes, maxTZOffsetMinutes)
	}
	return nil
}

// Location returns a fixed timezone for the client's UTC offset.
func (p Period) Location() *time.Location {
	return time.FixedZone("client", p.TZOffsetMinutes*60)
}

// Previous returns the immediately preceding period of equal duration [From-d, From).
func (p Period) Previous() Period {
	d := p.To.Sub(p.From)
	return Period{
		From:            p.From.Add(-d),
		To:              p.From,
		TZOffsetMinutes: p.TZOffsetMinutes,
	}
}

// PreviousComparable returns the comparison window for Overview deltas. For a
// finished period it returns Previous() with partial=false. When [From, To)
// includes now (e.g. "Hôm nay" or "7 ngày"), it compares against the same
// elapsed duration from the start of the preceding period so partial days do
// not compare unfairly against a full prior day.
func (p Period) PreviousComparable(now time.Time) (prev Period, partial bool) {
	if !p.IncludesNow(now) {
		return p.Previous(), false
	}
	d := p.To.Sub(p.From)
	prevFrom := p.From.Add(-d)
	elapsed := now.Sub(p.From)
	if elapsed < 0 {
		elapsed = 0
	}
	prevTo := prevFrom.Add(elapsed)
	if prevTo.After(p.From) {
		prevTo = p.From
	}
	return Period{
		From:            prevFrom,
		To:              prevTo,
		TZOffsetMinutes: p.TZOffsetMinutes,
	}, true
}

// DayKeys returns every contiguous local calendar date (YYYY-MM-DD) overlapped
// by the half-open interval [From, To) in Location().
func (p Period) DayKeys() []string {
	if !p.From.Before(p.To) {
		return []string{}
	}
	loc := p.Location()
	start := p.From.In(loc)
	last := p.To.Add(-time.Nanosecond).In(loc)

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
func (p Period) IncludesNow(now time.Time) bool {
	return !now.Before(p.From) && now.Before(p.To)
}
