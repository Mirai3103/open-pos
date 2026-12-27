package discount

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

var cafe = time.FixedZone("UTC+7", 7*60*60)

func january() Promotion {
	to := Date{2027, time.January, 31}
	return Promotion{From: Date{2027, time.January, 1}, To: &to}
}

func TestActiveAt(t *testing.T) {
	at := func(day, hour, minute int) time.Time {
		return time.Date(2027, time.January, day, hour, minute, 0, 0, cafe)
	}
	utc := func(value string) time.Time {
		parsed, err := time.Parse(time.RFC3339, value)
		if err != nil {
			t.Fatal(err)
		}
		return parsed
	}
	lunch := []Window{{Weekday: 3, StartMinute: 660, EndMinute: 900}}
	night := []Window{{Weekday: 3, StartMinute: 0, EndMinute: 120}}
	wholeDay := []Window{{Weekday: 3, StartMinute: 0, EndMinute: 1440}}

	cases := []struct {
		name    string
		windows []Window
		at      time.Time
		want    bool
	}{
		{"before window", lunch, at(6, 10, 59), false},
		{"window start", lunch, at(6, 11, 0), true},
		{"last minute", lunch, at(6, 14, 59), true},
		{"window end", lunch, at(6, 15, 0), false},
		{"other weekday", lunch, at(7, 12, 0), false},
		{"UTC input on the previous day", night, utc("2027-01-05T18:30:00Z"), true},
		{"end of day", wholeDay, at(6, 23, 59), true},
		{"sunday is ISO day 7", []Window{{Weekday: 7, StartMinute: 0, EndMinute: 1440}}, at(10, 12, 0), true},
		{"second window matches", append(append([]Window{}, night...), lunch...), at(6, 12, 0), true},
		{"last date", nil, utc("2027-01-31T16:59:59Z"), true},
		{"after last date", nil, utc("2027-01-31T17:00:00Z"), false},
		{"first date", nil, utc("2026-12-31T17:00:00Z"), true},
		{"before first date", nil, utc("2026-12-31T16:59:59Z"), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := january()
			p.Windows = c.windows
			assert.Equal(t, c.want, p.ActiveAt(c.at))
		})
	}
}

func TestActiveAtWithoutEndDate(t *testing.T) {
	p := january()
	p.To = nil
	assert.True(t, p.ActiveAt(time.Date(2030, time.June, 1, 12, 0, 0, 0, cafe)))
}
