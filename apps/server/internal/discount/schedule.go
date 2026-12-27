package discount

import "time"

// Window is one weekly time window. Weekday is the ISO weekday (1 is Monday,
// 7 is Sunday). It includes StartMinute and excludes EndMinute, both counted
// from midnight; EndMinute may be 1440.
type Window struct{ Weekday, StartMinute, EndMinute int }

// Date is a calendar date in the cafe's timezone.
type Date struct {
	Year  int
	Month time.Month
	Day   int
}

// cafeZone is the fixed timezone of every date and window.
var cafeZone = time.FixedZone("UTC+7", 7*60*60)

// CafeDate is the cafe's calendar date at the instant, as YYYY-MM-DD.
func CafeDate(at time.Time) string { return at.In(cafeZone).Format(time.DateOnly) }

func (d Date) before(other Date) bool {
	if d.Year != other.Year {
		return d.Year < other.Year
	}
	if d.Month != other.Month {
		return d.Month < other.Month
	}
	return d.Day < other.Day
}

// ActiveAt reports whether the Promotion's dates and weekly windows cover the
// instant, read in the cafe's timezone. No windows means all day, every day.
func (p Promotion) ActiveAt(at time.Time) bool {
	local := at.In(cafeZone)
	year, month, day := local.Date()
	date := Date{year, month, day}
	if date.before(p.From) || (p.To != nil && p.To.before(date)) {
		return false
	}
	if len(p.Windows) == 0 {
		return true
	}
	weekday := int(local.Weekday())
	if weekday == 0 {
		weekday = 7
	}
	minute := local.Hour()*60 + local.Minute()
	for _, window := range p.Windows {
		if window.Weekday == weekday && window.StartMinute <= minute && minute < window.EndMinute {
			return true
		}
	}
	return false
}
