package reports

import (
	"errors"
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidatePeriod(t *testing.T) {
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name    string
		query   PeriodQuery
		wantErr bool
	}{
		{
			name: "valid single day UTC+7",
			query: PeriodQuery{
				From:            base,
				To:              base.Add(24 * time.Hour),
				TZOffsetMinutes: 420,
			},
		},
		{
			name: "valid exact max 366 days",
			query: PeriodQuery{
				From:            base,
				To:              base.Add(MaxReportDays * 24 * time.Hour),
				TZOffsetMinutes: 0,
			},
		},
		{
			name: "valid min tz offset -720",
			query: PeriodQuery{
				From:            base,
				To:              base.Add(time.Hour),
				TZOffsetMinutes: -720,
			},
		},
		{
			name: "valid max tz offset 840",
			query: PeriodQuery{
				From:            base,
				To:              base.Add(time.Hour),
				TZOffsetMinutes: 840,
			},
		},
		{
			name: "invalid zero from",
			query: PeriodQuery{
				To:              base,
				TZOffsetMinutes: 420,
			},
			wantErr: true,
		},
		{
			name: "invalid zero to",
			query: PeriodQuery{
				From:            base,
				TZOffsetMinutes: 420,
			},
			wantErr: true,
		},
		{
			name: "invalid from equals to",
			query: PeriodQuery{
				From:            base,
				To:              base,
				TZOffsetMinutes: 420,
			},
			wantErr: true,
		},
		{
			name: "invalid from after to",
			query: PeriodQuery{
				From:            base.Add(time.Hour),
				To:              base,
				TZOffsetMinutes: 420,
			},
			wantErr: true,
		},
		{
			name: "invalid exceeds max 366 days",
			query: PeriodQuery{
				From:            base,
				To:              base.Add(MaxReportDays*24*time.Hour + time.Nanosecond),
				TZOffsetMinutes: 420,
			},
			wantErr: true,
		},
		{
			name: "invalid tz offset below -720",
			query: PeriodQuery{
				From:            base,
				To:              base.Add(time.Hour),
				TZOffsetMinutes: -721,
			},
			wantErr: true,
		},
		{
			name: "invalid tz offset above 840",
			query: PeriodQuery{
				From:            base,
				To:              base.Add(time.Hour),
				TZOffsetMinutes: 841,
			},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidatePeriod(tc.query)
			if tc.wantErr {
				require.Error(t, err)
				assert.True(t, errors.Is(err, ErrInvalidPeriod), "expected ErrInvalidPeriod, got %v", err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestPeriodQueryLocation(t *testing.T) {
	q := PeriodQuery{TZOffsetMinutes: 420}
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

func TestPeriodQueryDayKeys(t *testing.T) {
	t.Run("exact single local day UTC+7 across UTC midnight", func(t *testing.T) {
		q := PeriodQuery{
			From:            time.Date(2026, 12, 25, 17, 0, 0, 0, time.UTC),
			To:              time.Date(2026, 12, 26, 17, 0, 0, 0, time.UTC),
			TZOffsetMinutes: 420,
		}
		assert.Equal(t, []string{"2026-12-26"}, q.DayKeys())
	})

	t.Run("straddling UTC+7 midnight by 1 second each side", func(t *testing.T) {
		q := PeriodQuery{
			From:            time.Date(2026, 12, 25, 16, 59, 59, 0, time.UTC),
			To:              time.Date(2026, 12, 25, 17, 0, 1, 0, time.UTC),
			TZOffsetMinutes: 420,
		}
		assert.Equal(t, []string{"2026-12-25", "2026-12-26"}, q.DayKeys())
	})

	t.Run("multiple contiguous days UTC+7 across year boundary", func(t *testing.T) {
		q := PeriodQuery{
			From:            time.Date(2026, 12, 30, 17, 0, 0, 0, time.UTC),
			To:              time.Date(2027, 1, 2, 17, 0, 0, 0, time.UTC),
			TZOffsetMinutes: 420,
		}
		assert.Equal(t, []string{"2026-12-31", "2027-01-01", "2027-01-02"}, q.DayKeys())
	})

	t.Run("leap year 366 days", func(t *testing.T) {
		q := PeriodQuery{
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
		q := PeriodQuery{
			From:            time.Date(2026, 12, 26, 5, 0, 0, 0, time.UTC),
			To:              time.Date(2026, 12, 27, 5, 0, 0, 0, time.UTC),
			TZOffsetMinutes: -300,
		}
		assert.Equal(t, []string{"2026-12-26"}, q.DayKeys())
	})

	t.Run("empty when from not before to", func(t *testing.T) {
		now := time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC)
		assert.Empty(t, (PeriodQuery{From: now, To: now, TZOffsetMinutes: 420}).DayKeys())
		assert.Empty(t, (PeriodQuery{From: now.Add(time.Hour), To: now, TZOffsetMinutes: 420}).DayKeys())
	})
}

func TestPeriodQueryPrevious(t *testing.T) {
	q := PeriodQuery{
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

func TestPeriodQueryIncludesNow(t *testing.T) {
	from := time.Date(2026, 12, 25, 17, 0, 0, 0, time.UTC)
	to := time.Date(2026, 12, 26, 17, 0, 0, 0, time.UTC)
	q := PeriodQuery{From: from, To: to, TZOffsetMinutes: 420}

	assert.False(t, q.IncludesNow(from.Add(-time.Nanosecond)))
	assert.True(t, q.IncludesNow(from))
	assert.True(t, q.IncludesNow(from.Add(12*time.Hour)))
	assert.False(t, q.IncludesNow(to))
	assert.False(t, q.IncludesNow(to.Add(time.Second)))
}

func TestPeriodQueryPreviousComparable(t *testing.T) {
	from := time.Date(2026, 12, 25, 17, 0, 0, 0, time.UTC) // 2026-12-26 00:00 UTC+7
	to := time.Date(2026, 12, 26, 17, 0, 0, 0, time.UTC)   // 2026-12-27 00:00 UTC+7
	q := PeriodQuery{From: from, To: to, TZOffsetMinutes: 420}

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

func TestRound1(t *testing.T) {
	assert.Equal(t, 12.3, Round1(12.34))
	assert.Equal(t, 12.4, Round1(12.35))
	assert.Equal(t, -12.4, Round1(-12.35))
	assert.Equal(t, 0.0, Round1(0))
	assert.False(t, math.Signbit(Round1(-0.01)), "negative zero must normalize to +0")
}

func TestSafePct(t *testing.T) {
	assert.Nil(t, SafePct(10, 0))
	assert.Nil(t, SafePct(0, 0))
	assert.Nil(t, SafePct(10, -5))

	got := SafePct(1, 3)
	require.NotNil(t, got)
	assert.Equal(t, 33.3, *got)

	got = SafePct(2, 3)
	require.NotNil(t, got)
	assert.Equal(t, 66.7, *got)

	got = SafePct(0, 10)
	require.NotNil(t, got)
	assert.Equal(t, 0.0, *got)

	got = SafePct(5, 4)
	require.NotNil(t, got)
	assert.Equal(t, 125.0, *got)
}
