package period

import (
	"errors"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPeriodValidate(t *testing.T) {
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name    string
		query   Period
		wantErr bool
	}{
		{
			name: "valid single day UTC+7",
			query: Period{
				From:            base,
				To:              base.Add(24 * time.Hour),
				TZOffsetMinutes: 420,
			},
		},
		{
			name: "valid exact max 366 days",
			query: Period{
				From:            base,
				To:              base.Add(MaxDays * 24 * time.Hour),
				TZOffsetMinutes: 0,
			},
		},
		{
			name: "valid min tz offset -720",
			query: Period{
				From:            base,
				To:              base.Add(time.Hour),
				TZOffsetMinutes: -720,
			},
		},
		{
			name: "valid max tz offset 840",
			query: Period{
				From:            base,
				To:              base.Add(time.Hour),
				TZOffsetMinutes: 840,
			},
		},
		{
			name: "invalid zero from",
			query: Period{
				To:              base,
				TZOffsetMinutes: 420,
			},
			wantErr: true,
		},
		{
			name: "invalid zero to",
			query: Period{
				From:            base,
				TZOffsetMinutes: 420,
			},
			wantErr: true,
		},
		{
			name: "invalid from equals to",
			query: Period{
				From:            base,
				To:              base,
				TZOffsetMinutes: 420,
			},
			wantErr: true,
		},
		{
			name: "invalid from after to",
			query: Period{
				From:            base.Add(time.Hour),
				To:              base,
				TZOffsetMinutes: 420,
			},
			wantErr: true,
		},
		{
			name: "invalid exceeds max 366 days",
			query: Period{
				From:            base,
				To:              base.Add(MaxDays*24*time.Hour + time.Nanosecond),
				TZOffsetMinutes: 420,
			},
			wantErr: true,
		},
		{
			name: "invalid tz offset below -720",
			query: Period{
				From:            base,
				To:              base.Add(time.Hour),
				TZOffsetMinutes: -721,
			},
			wantErr: true,
		},
		{
			name: "invalid tz offset above 840",
			query: Period{
				From:            base,
				To:              base.Add(time.Hour),
				TZOffsetMinutes: 841,
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.query.Validate()
			if tc.wantErr {
				require.Error(t, err)
				assert.True(t, errors.Is(err, ErrInvalid), "expected ErrInvalid, got %v", err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestRawParse(t *testing.T) {
	const (
		from = "2026-12-01T00:00:00+07:00"
		to   = "2026-12-02T00:00:00.5+07:00"
	)
	for _, tc := range []struct {
		name string
		raw  Raw
		want string
	}{
		{"missing", Raw{}, "from and to must be RFC 3339"},
		{"date only", Raw{From: "2026-12-01", To: to}, "from and to must be RFC 3339"},
		{"bad to", Raw{From: from, To: "nope"}, "from and to must be RFC 3339"},
		{"instants are checked before the offset", Raw{From: "nope", To: to, TZOffsetMinutes: "x"}, "from and to must be RFC 3339"},
		{"offset not an integer", Raw{From: from, To: to, TZOffsetMinutes: "7.5"}, "tz_offset_minutes must be an integer"},
		{"offset is checked before the order", Raw{From: to, To: from, TZOffsetMinutes: "x"}, "tz_offset_minutes must be an integer"},
		{"zero instant", Raw{From: "0001-01-01T00:00:00Z", To: "0001-01-02T00:00:00Z"}, "from and to are required"},
		{"reversed", Raw{From: to, To: from}, "from must be before to"},
		{"too long", Raw{From: "2025-01-01T00:00:00Z", To: to}, "period must not exceed 366 days"},
		{"offset out of range", Raw{From: from, To: to, TZOffsetMinutes: "-721"}, "tz_offset_minutes must be between -720 and 840"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.raw.Parse()
			require.ErrorIs(t, err, ErrInvalid)
			assert.EqualError(t, err, "invalid report period: "+tc.want)
			assert.Zero(t, got)
		})
	}

	got, err := Raw{From: from, To: to, TZOffsetMinutes: "420"}.Parse()
	require.NoError(t, err)
	assert.True(t, got.From.Equal(time.Date(2026, 11, 30, 17, 0, 0, 0, time.UTC)))
	assert.Equal(t, 24*time.Hour+500*time.Millisecond, got.To.Sub(got.From))
	assert.Equal(t, 420, got.TZOffsetMinutes)

	got, err = Raw{From: from, To: to}.Parse()
	require.NoError(t, err)
	assert.Zero(t, got.TZOffsetMinutes, "an absent offset means UTC")
}

func TestFromValues(t *testing.T) {
	v := url.Values{"from": {"a", "ignored"}, "to": {"b"}, "tz_offset_minutes": {"c"}}
	assert.Equal(t, Raw{From: "a", To: "b", TZOffsetMinutes: "c"}, FromValues(v))
	assert.Equal(t, Raw{}, FromValues(nil))
}

func TestPeriodLocation(t *testing.T) {
	q := Period{TZOffsetMinutes: 420}
	loc := q.Location()
	require.NotNil(t, loc)

	instant := time.Date(2026, 12, 25, 17, 0, 0, 0, time.UTC)
	local := instant.In(loc)
	assert.Equal(t, 2026, local.Year())
	assert.Equal(t, time.December, local.Month())
	assert.Equal(t, 26, local.Day())
	assert.Equal(t, 0, local.Hour())

	_, offsetSec := local.Zone()
	assert.Equal(t, 420*60, offsetSec)
}

func TestPeriodDayKeys(t *testing.T) {
	t.Run("exact single local day UTC+7 across UTC midnight", func(t *testing.T) {
		q := Period{
			From:            time.Date(2026, 12, 25, 17, 0, 0, 0, time.UTC),
			To:              time.Date(2026, 12, 26, 17, 0, 0, 0, time.UTC),
			TZOffsetMinutes: 420,
		}
		assert.Equal(t, []string{"2026-12-26"}, q.DayKeys())
	})

	t.Run("straddling UTC+7 midnight by 1 second each side", func(t *testing.T) {
		q := Period{
			From:            time.Date(2026, 12, 25, 16, 59, 59, 0, time.UTC),
			To:              time.Date(2026, 12, 25, 17, 0, 1, 0, time.UTC),
			TZOffsetMinutes: 420,
		}
		assert.Equal(t, []string{"2026-12-25", "2026-12-26"}, q.DayKeys())
	})

	t.Run("multiple contiguous days UTC+7 across year boundary", func(t *testing.T) {
		q := Period{
			From:            time.Date(2026, 12, 30, 17, 0, 0, 0, time.UTC),
			To:              time.Date(2027, 1, 2, 17, 0, 0, 0, time.UTC),
			TZOffsetMinutes: 420,
		}
		assert.Equal(t, []string{"2026-12-31", "2027-01-01", "2027-01-02"}, q.DayKeys())
	})

	t.Run("leap year 366 days", func(t *testing.T) {
		q := Period{
			From:            time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
			To:              time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
			TZOffsetMinutes: 0,
		}
		keys := q.DayKeys()
		require.Len(t, keys, 366)
		assert.Equal(t, "2024-01-01", keys[0])
		assert.Equal(t, "2024-02-29", keys[59])
		assert.Equal(t, "2024-12-31", keys[365])
	})

	t.Run("negative tz offset", func(t *testing.T) {
		q := Period{
			From:            time.Date(2026, 12, 26, 5, 0, 0, 0, time.UTC),
			To:              time.Date(2026, 12, 27, 5, 0, 0, 0, time.UTC),
			TZOffsetMinutes: -300,
		}
		assert.Equal(t, []string{"2026-12-26"}, q.DayKeys())
	})

	t.Run("empty when from not before to", func(t *testing.T) {
		now := time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC)
		assert.Empty(t, (Period{From: now, To: now, TZOffsetMinutes: 420}).DayKeys())
		assert.Empty(t, (Period{From: now.Add(time.Hour), To: now, TZOffsetMinutes: 420}).DayKeys())
	})
}

func TestPeriodPrevious(t *testing.T) {
	q := Period{
		From:            time.Date(2026, 12, 10, 17, 0, 0, 0, time.UTC),
		To:              time.Date(2026, 12, 17, 17, 0, 0, 0, time.UTC),
		TZOffsetMinutes: 420,
	}
	prev := q.Previous()
	assert.Equal(t, time.Date(2026, 12, 3, 17, 0, 0, 0, time.UTC), prev.From)
	assert.Equal(t, q.From, prev.To)
	assert.Equal(t, 420, prev.TZOffsetMinutes)
	assert.Equal(t, q.To.Sub(q.From), prev.To.Sub(prev.From))
}

func TestPeriodIncludesNow(t *testing.T) {
	from := time.Date(2026, 12, 25, 17, 0, 0, 0, time.UTC)
	to := time.Date(2026, 12, 26, 17, 0, 0, 0, time.UTC)
	q := Period{From: from, To: to, TZOffsetMinutes: 420}

	assert.False(t, q.IncludesNow(from.Add(-time.Nanosecond)))
	assert.True(t, q.IncludesNow(from))
	assert.True(t, q.IncludesNow(from.Add(12*time.Hour)))
	assert.False(t, q.IncludesNow(to))
	assert.False(t, q.IncludesNow(to.Add(time.Second)))
}

func TestPeriodPreviousComparable(t *testing.T) {
	from := time.Date(2026, 12, 25, 17, 0, 0, 0, time.UTC) // 2026-12-26 00:00 UTC+7
	to := time.Date(2026, 12, 26, 17, 0, 0, 0, time.UTC)   // 2026-12-27 00:00 UTC+7
	q := Period{From: from, To: to, TZOffsetMinutes: 420}

	// Ongoing period at 10:30 local -> compares against yesterday 00:00..10:30
	nowMid := from.Add(10*time.Hour + 30*time.Minute)
	prev, partial := q.PreviousComparable(nowMid)
	assert.True(t, partial)
	assert.Equal(t, from.Add(-24*time.Hour), prev.From)
	assert.Equal(t, from.Add(-24*time.Hour).Add(10*time.Hour+30*time.Minute), prev.To)

	// Completed period -> compares against full prior day
	prevDone, partialDone := q.PreviousComparable(to.Add(time.Hour))
	assert.False(t, partialDone)
	assert.Equal(t, q.Previous(), prevDone)
}
