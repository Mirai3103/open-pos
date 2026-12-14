package guestorder

import (
	"regexp"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestGenerateToken(t *testing.T) {
	pattern := regexp.MustCompile(`^[0-9A-Za-z]{16}$`)
	seen := make(map[string]struct{}, 100)

	for i := 0; i < 100; i++ {
		tok, err := GenerateToken()
		require.NoError(t, err)
		require.Regexp(t, pattern, tok)
		_, dup := seen[tok]
		require.False(t, dup, "duplicate token generated: %s", tok)
		seen[tok] = struct{}{}
	}
	require.Len(t, seen, 100)
}

func TestWriteRateLimiter(t *testing.T) {
	t.Run("allows 20 writes in 1 minute, rejects 21st, refills after window expires", func(t *testing.T) {
		now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
		rl := newWriteRateLimiterWithClock(20, time.Minute, 20, func() time.Time { return now })

		ip := "192.168.1.10"
		for i := 0; i < 20; i++ {
			require.True(t, rl.Allow(ip), "request %d should be allowed", i+1)
		}
		require.False(t, rl.Allow(ip), "21st request in same window must be rejected")

		// Another IP has its own independent bucket.
		require.True(t, rl.Allow("192.168.1.11"))

		// Advance clock past window -> full refill.
		now = now.Add(time.Minute)
		require.True(t, rl.Allow(ip), "request after window expiry must be allowed")
	})

	t.Run("burst 5 rejects 6th immediate call and refills steadily at limit/window", func(t *testing.T) {
		now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
		// 20 writes/min = 1 token every 3s, capped at burst 5.
		rl := newWriteRateLimiterWithClock(20, time.Minute, 5, func() time.Time { return now })

		ip := "192.168.1.20"
		for i := 0; i < 5; i++ {
			require.True(t, rl.Allow(ip), "burst request %d should be allowed", i+1)
		}
		require.False(t, rl.Allow(ip), "6th immediate request must be rejected under burst 5")

		// After 2s (< 3s), still less than 1 token refilled.
		now = now.Add(2 * time.Second)
		require.False(t, rl.Allow(ip))

		// After another 1s (3s total -> 1 token), 1 call succeeds and next fails.
		now = now.Add(1 * time.Second)
		require.True(t, rl.Allow(ip))
		require.False(t, rl.Allow(ip))

		// After a full minute, bucket refills up to burst cap (5), not limit (20).
		now = now.Add(time.Minute)
		for i := 0; i < 5; i++ {
			require.True(t, rl.Allow(ip), "post-refill burst request %d should be allowed", i+1)
		}
		require.False(t, rl.Allow(ip), "refill must be capped at burst 5")
	})

	t.Run("lazy eviction removes stale buckets", func(t *testing.T) {
		now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
		rl := newWriteRateLimiterWithClock(20, time.Minute, 5, func() time.Time { return now })

		require.True(t, rl.Allow("10.10.0.1"))
		require.Contains(t, rl.buckets, "10.10.0.1")

		// Advance past stale threshold (2 * window) and trigger lazy eviction.
		now = now.Add(2 * time.Minute)
		for i := 0; i < rateLimiterEvictInterval; i++ {
			rl.Allow("10.10.0.2")
		}

		require.NotContains(t, rl.buckets, "10.10.0.1", "stale IP bucket must be lazily evicted")
		require.Contains(t, rl.buckets, "10.10.0.2", "active IP bucket must remain")
	})

	t.Run("public constructors work with real clock", func(t *testing.T) {
		rl := NewWriteRateLimiter(2, 30*time.Millisecond)
		require.True(t, rl.Allow("10.0.0.1"))
		require.True(t, rl.Allow("10.0.0.1"))
		require.False(t, rl.Allow("10.0.0.1"))

		time.Sleep(40 * time.Millisecond)
		require.True(t, rl.Allow("10.0.0.1"))

		rlBurst := NewWriteRateLimiterWithBurst(20, time.Minute, 5)
		for i := 0; i < 5; i++ {
			require.True(t, rlBurst.Allow("10.0.0.2"))
		}
		require.False(t, rlBurst.Allow("10.0.0.2"))
	})
}

func TestMapUnitStateToGuestLabel(t *testing.T) {
	tests := []struct {
		state  string
		want   string
		wantOK bool
	}{
		{state: "QUEUED", want: "QUEUED", wantOK: true},
		{state: "IN_PREPARATION", want: "IN_PREPARATION", wantOK: true},
		{state: "READY", want: "READY", wantOK: true},
		{state: "FULFILLED", want: "FULFILLED", wantOK: true},
		{state: "CANCELLED", want: "", wantOK: false},
		{state: "WASTED", want: "", wantOK: false},
		{state: "UNKNOWN", want: "", wantOK: false},
	}

	for _, tc := range tests {
		t.Run(tc.state, func(t *testing.T) {
			got, ok := MapUnitStateToGuestLabel(tc.state)
			require.Equal(t, tc.wantOK, ok)
			require.Equal(t, tc.want, got)
		})
	}
}

func TestTableAdvisoryLockKeyDeterministic(t *testing.T) {
	id1 := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	id2 := uuid.MustParse("22222222-2222-2222-2222-222222222222")

	require.Equal(t, TableAdvisoryLockKey(id1), TableAdvisoryLockKey(id1))
	require.NotEqual(t, TableAdvisoryLockKey(id1), TableAdvisoryLockKey(id2))
}

func TestNewUUIDv7(t *testing.T) {
	id, err := newUUIDv7()
	require.NoError(t, err)
	require.Equal(t, uuid.Version(7), id.Version())
	require.Equal(t, uuid.RFC4122, id.Variant())
}
