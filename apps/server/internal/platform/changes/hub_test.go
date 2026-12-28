package changes

import (
	"context"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// startCursor returns a cursor at the hub's current position.
func startCursor(h *Hub) string {
	return h.Wait(context.Background(), "", time.Minute).Cursor
}

// waitAsync runs Wait in a goroutine and delivers its result.
func waitAsync(ctx context.Context, h *Hub, cursor string) <-chan SignalResponse {
	out := make(chan SignalResponse, 1)
	go func() { out <- h.Wait(ctx, cursor, time.Minute) }()
	return out
}

// receive fails the test when no response arrives within a second.
func receive(t *testing.T, ch <-chan SignalResponse) SignalResponse {
	t.Helper()
	select {
	case resp := <-ch:
		return resp
	case <-time.After(time.Second):
		t.Fatal("Wait did not return within 1s")
		return SignalResponse{}
	}
}

func TestWaitResetsOnUnusableCursor(t *testing.T) {
	h := NewHub()
	boot, _, found := strings.Cut(startCursor(h), ".")
	require.True(t, found, "cursor must be <bootID>.<seq>")

	cases := map[string]string{
		"missing":    "",
		"malformed":  "junk",
		"other boot": "otherboot.0",
		"future":     boot + ".999",
	}
	for name, cursor := range cases {
		t.Run(name, func(t *testing.T) {
			resp := receive(t, waitAsync(context.Background(), h, cursor))
			assert.True(t, resp.Reset)
			assert.Equal(t, []Topic{}, resp.Topics)

			next := h.Wait(context.Background(), resp.Cursor, 20*time.Millisecond)
			assert.False(t, next.Reset)
			assert.Equal(t, []Topic{}, next.Topics)
		})
	}
}

func TestWaitReturnsMissedPublishImmediately(t *testing.T) {
	h := NewHub()
	start := startCursor(h)
	h.Publish(TopicSales)

	resp := receive(t, waitAsync(context.Background(), h, start))

	assert.Equal(t, []Topic{TopicSales}, resp.Topics)
	assert.False(t, resp.Reset)
	assert.NotEqual(t, start, resp.Cursor)
}

func TestWaitMergesBurst(t *testing.T) {
	h := NewHub()
	start := startCursor(h)
	h.Publish(TopicShift)
	h.Publish(TopicSales)
	h.Publish(TopicShift)

	resp := receive(t, waitAsync(context.Background(), h, start))
	assert.Equal(t, []Topic{TopicSales, TopicShift}, resp.Topics)

	next := h.Wait(context.Background(), resp.Cursor, 20*time.Millisecond)
	assert.Equal(t, []Topic{}, next.Topics)
}

func TestWaitWakesEveryWaiter(t *testing.T) {
	h := NewHub()
	start := startCursor(h)

	waiters := make([]<-chan SignalResponse, 50)
	for i := range waiters {
		waiters[i] = waitAsync(context.Background(), h, start)
	}
	time.Sleep(20 * time.Millisecond)
	h.Publish(TopicTables)

	for _, waiter := range waiters {
		assert.Equal(t, []Topic{TopicTables}, receive(t, waiter).Topics)
	}
}

func TestWaitReturnsEmptyAfterHold(t *testing.T) {
	h := NewHub()
	start := startCursor(h)

	began := time.Now()
	resp := h.Wait(context.Background(), start, 20*time.Millisecond)

	assert.GreaterOrEqual(t, time.Since(began), 20*time.Millisecond)
	assert.Equal(t, []Topic{}, resp.Topics)
	assert.Equal(t, start, resp.Cursor)
	assert.False(t, resp.Reset)
}

func TestWaitStopsOnContextAndClose(t *testing.T) {
	t.Run("cancel", func(t *testing.T) {
		h := NewHub()
		ctx, cancel := context.WithCancel(context.Background())
		waiter := waitAsync(ctx, h, startCursor(h))
		time.Sleep(20 * time.Millisecond)
		cancel()

		assert.Equal(t, []Topic{}, receive(t, waiter).Topics)
	})

	t.Run("close", func(t *testing.T) {
		h := NewHub()
		start := startCursor(h)
		waiter := waitAsync(context.Background(), h, start)
		time.Sleep(20 * time.Millisecond)
		h.Close()

		assert.Equal(t, []Topic{}, receive(t, waiter).Topics)
		assert.NotPanics(t, h.Close)
		assert.NotPanics(t, func() { h.Publish(TopicSales) })
		receive(t, waitAsync(context.Background(), h, startCursor(h)))
	})
}

func TestPublishOnNilHub(t *testing.T) {
	assert.NotPanics(t, func() { (*Hub)(nil).Publish(TopicSales) })
}

func TestHubPublishesFeaturesTopic(t *testing.T) {
	ctx := context.Background()
	hub := NewHub()

	resp := hub.Wait(ctx, "", 0)
	hub.Publish(TopicFeatures)

	next := hub.Wait(ctx, resp.Cursor, time.Second)
	assert.Equal(t, []Topic{TopicFeatures}, next.Topics)
	assert.False(t, next.Reset)
}

// TestWaitMissesNoPublishWhileEntering races one publish against waiters that
// are still entering Wait. It fails if check lets go of the lock between reading
// the cursor and capturing the wake channel: that waiter then sleeps through it.
func TestWaitMissesNoPublishWhileEntering(t *testing.T) {
	const rounds, waiters = 2000, 8
	h := NewHub()
	t.Cleanup(h.Close) // releases any waiter a failure left behind

	for round := range rounds {
		cursor := startCursor(h)
		start := make(chan struct{})
		results := make([]<-chan SignalResponse, waiters)
		for i := range results {
			out := make(chan SignalResponse, 1)
			results[i] = out
			go func() {
				<-start
				out <- h.Wait(context.Background(), cursor, time.Minute)
			}()
		}
		go func() {
			<-start
			// Vary where in the waiters' entry the publish lands.
			for range round % waiters {
				runtime.Gosched()
			}
			h.Publish(TopicSales)
		}()
		close(start)

		for _, result := range results {
			require.Equal(t, []Topic{TopicSales}, receive(t, result).Topics, "round %d", round)
		}
	}
}
