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
		rl := newWriteRateLimiterWithClock(20, time.Minute, func() time.Time { return now })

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

	t.Run("public constructor works with real clock", func(t *testing.T) {
		rl := NewWriteRateLimiter(2, 30*time.Millisecond)
		require.True(t, rl.Allow("10.0.0.1"))
		require.True(t, rl.Allow("10.0.0.1"))
		require.False(t, rl.Allow("10.0.0.1"))

		time.Sleep(40 * time.Millisecond)
		require.True(t, rl.Allow("10.0.0.1"))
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
