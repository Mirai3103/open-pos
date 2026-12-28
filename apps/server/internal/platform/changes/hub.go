// Package changes tells signed-in clients that something committed, so they
// can refetch (ADR-079). Signals carry topic names only, never business data,
// and live in memory: one server process, nothing to persist.
package changes

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Topic names a family of data that changed.
type Topic string

const (
	TopicSales       Topic = "sales"
	TopicPreparation Topic = "preparation"
	TopicGuestOrders Topic = "guest_orders"
	TopicTables      Topic = "tables"
	TopicShift       Topic = "shift"
	TopicCatalog     Topic = "catalog"
	TopicFeatures    Topic = "features"
)

// SignalResponse lists what changed since the client's cursor. Reset means the
// cursor was unusable, so the client must refresh everything it shows.
type SignalResponse struct {
	Cursor string  `json:"cursor"`
	Topics []Topic `json:"topics"`
	Reset  bool    `json:"reset"`
}

// Hub records which topics changed and wakes waiters. There are no per-client
// queues, so a slow client holds nobody up.
type Hub struct {
	mu     sync.Mutex
	bootID string
	seq    uint64
	last   map[Topic]uint64
	wake   chan struct{}
	closed bool
}

// NewHub returns a hub whose cursors no earlier process can have issued.
func NewHub() *Hub {
	boot := make([]byte, 8)
	_, _ = rand.Read(boot) // crypto/rand.Read never fails
	return &Hub{
		bootID: hex.EncodeToString(boot),
		last:   make(map[Topic]uint64),
		wake:   make(chan struct{}),
	}
}

// Publish marks topics as changed. It does no I/O and never blocks, so a
// signal can never fail or delay a command. A nil hub does nothing.
func (h *Hub) Publish(topics ...Topic) {
	if h == nil || len(topics) == 0 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()

	h.seq++
	for _, topic := range topics {
		h.last[topic] = h.seq
	}
	h.wakeAll()
}

// Close releases every waiter; later calls to Wait do not block.
func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	h.closed = true
	h.wakeAll()
}

// wakeAll releases the current waiters. The caller holds h.mu.
func (h *Hub) wakeAll() {
	close(h.wake)
	h.wake = make(chan struct{})
}

// Wait returns as soon as a topic has changed since cursor, and otherwise
// after hold, when ctx ends or when the hub closes.
func (h *Hub) Wait(ctx context.Context, cursor string, hold time.Duration) SignalResponse {
	timer := time.NewTimer(hold)
	defer timer.Stop()

	for {
		resp, wake := h.check(cursor)
		if wake == nil {
			return resp
		}
		select {
		case <-wake:
		case <-timer.C:
			return resp
		case <-ctx.Done():
			return resp
		}
	}
}

// check reads the state and captures the wake channel under one lock, so no
// publish can fall between them. A nil channel means resp is ready now; a
// non-nil one comes with the empty response to send if the wait gives up.
func (h *Hub) check(cursor string) (SignalResponse, <-chan struct{}) {
	h.mu.Lock()
	defer h.mu.Unlock()

	resp := SignalResponse{Cursor: h.bootID + "." + strconv.FormatUint(h.seq, 10), Topics: []Topic{}}

	boot, number, _ := strings.Cut(cursor, ".")
	since, err := strconv.ParseUint(number, 10, 64)
	if err != nil || boot != h.bootID || since > h.seq {
		resp.Reset = true
		return resp, nil
	}

	for topic, seq := range h.last {
		if seq > since {
			resp.Topics = append(resp.Topics, topic)
		}
	}
	if len(resp.Topics) > 0 || h.closed {
		slices.Sort(resp.Topics)
		return resp, nil
	}
	return resp, h.wake
}
