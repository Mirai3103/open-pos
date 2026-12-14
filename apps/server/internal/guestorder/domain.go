// Package guestorder implements the Guest QR Table Ordering vertical slice
// (ADR-074 / ADR-075): fixed per-table opaque QR tokens, public guest menu,
// status, multi-round order requests, bill calls, and staff confirmation flows.
package guestorder

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Store Feature key, capabilities, operations, states, and domain bounds.
const (
	FeatureKey = "guest_qr_order"

	CapSalesOperate     = "sales.operate"
	CapTablesAdminister = "tables.administer"

	OpConfirmGuestOrder = "guest_order.confirm"
	OpRejectGuestOrder  = "guest_order.reject"
	OpAcknowledgeBill   = "guest_order.acknowledge_bill"
	OpRotateTableQR     = "guest_order.rotate_table_qr"

	EventAuthorizationDenied   = "guest_order.authorization_denied"
	EventGuestOrderConfirmed   = "guest_order.confirmed"
	EventGuestOrderRejected    = "guest_order.rejected"
	EventGuestBillAcknowledged = "guest_bill.acknowledged"
	EventTableQRRotated        = "table_qr.rotated"

	StatePending   = "PENDING"
	StateConfirmed = "CONFIRMED"
	StateRejected  = "REJECTED"

	BillStateOpen         = "OPEN"
	BillStateAcknowledged = "ACKNOWLEDGED"

	UnavailableReasonFeatureDisabled  = "FEATURE_DISABLED"
	UnavailableReasonShiftClosed      = "SHIFT_CLOSED"
	UnavailableReasonTableUnavailable = "TABLE_UNAVAILABLE"

	RejectionReasonGuestChangedMind = "GUEST_CHANGED_MIND"
	RejectionReasonItemUnavailable  = "ITEM_UNAVAILABLE"
	RejectionReasonWrongTable       = "WRONG_TABLE"
	RejectionReasonOther            = "OTHER"

	MaxPendingRequestsPerTable = 5
	MaxUnitsPerRound           = 30
	MaxItemQuantity            = 20
	MaxPreparationNoteLength   = 200
	MaxClientRequestIDLength   = 128
	MaxRejectionNoteLength     = 500

	TokenLength    = 16
	MediaURLPrefix = "/media/catalog/"

	recentRejectedWindow = 30 * time.Minute
)

// Sentinel errors returned by guestorder domain, read, and write operations.
var (
	ErrTableNotFound          = errors.New("guest table not found")
	ErrFeatureDisabled        = errors.New("guest ordering feature disabled")
	ErrTableUnavailable       = errors.New("table is unavailable")
	ErrShiftClosed            = errors.New("sales shift is closed")
	ErrTooManyPendingRequests = errors.New("too many pending guest order requests for table")
	ErrTooManyItems           = errors.New("guest order exceeds maximum allowed item units")
	ErrInvalidSelection       = errors.New("invalid menu item or modifier selection")
	ErrItemUnavailable        = errors.New("menu item, size, or modifier option is unavailable")
	ErrRequestAlreadyResolved = errors.New("guest order request already resolved")
	ErrAmbiguousTableSession  = errors.New("table has multiple active service sessions")
	ErrEmptyItems             = errors.New("guest order must contain at least one item")
	ErrReasonRequired         = errors.New("rejection reason is required")
	ErrRateLimited            = errors.New("too many requests")
	ErrRequestNotFound        = errors.New("guest order request not found")
	ErrBillRequestNotFound    = errors.New("guest bill request not found")
)

const (
	base62Alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	// 62 * 4 = 248; rejecting bytes >= 248 eliminates modulo bias.
	base62MaxUnbiasedByte = 248
)

// GenerateToken produces a cryptographically random 16-character URL-safe
// base62 string (~95 bits of entropy) using crypto/rand without modulo bias.
func GenerateToken() (string, error) {
	out := make([]byte, 0, TokenLength)
	buf := make([]byte, TokenLength*2)

	for len(out) < TokenLength {
		if _, err := rand.Read(buf); err != nil {
			return "", fmt.Errorf("read random bytes for qr token: %w", err)
		}
		for _, b := range buf {
			if b >= base62MaxUnbiasedByte {
				continue
			}
			out = append(out, base62Alphabet[int(b)%len(base62Alphabet)])
			if len(out) == TokenLength {
				break
			}
		}
	}
	return string(out), nil
}

// TableAdvisoryLockKey returns a deterministic int64 advisory lock key scoped
// to "guestorder:table:<tableID>" for pg_advisory_xact_lock.
func TableAdvisoryLockKey(tableID uuid.UUID) int64 {
	sum := sha256.Sum256([]byte("guestorder:table:" + tableID.String()))
	//nolint:gosec // G115: bit-cast first 8 bytes of SHA-256 hash to int64 for advisory lock key
	return int64(binary.BigEndian.Uint64(sum[:8]))
}

// MapUnitStateToGuestLabel maps a KDS preparation_units.state value to the
// canonical guest status label. CANCELLED and WASTED units are excluded so
// guests only see active or fulfilled items (remakes appear as their own unit).
func MapUnitStateToGuestLabel(state string) (string, bool) {
	switch state {
	case "QUEUED", "IN_PREPARATION", "READY", "FULFILLED":
		return state, true
	default:
		return "", false
	}
}

// ValidateRejectionReason checks that reasonCode is one of the allowed enum
// values and that OTHER carries a non-empty note within bounds.
func ValidateRejectionReason(reasonCode, note string) error {
	switch reasonCode {
	case RejectionReasonGuestChangedMind, RejectionReasonItemUnavailable,
		RejectionReasonWrongTable, RejectionReasonOther:
	default:
		return fmt.Errorf("%w: invalid reason code %q", ErrReasonRequired, reasonCode)
	}
	trimmed := strings.TrimSpace(note)
	if reasonCode == RejectionReasonOther && trimmed == "" {
		return fmt.Errorf("%w: OTHER requires a non-empty note", ErrReasonRequired)
	}
	if utf8.RuneCountInString(trimmed) > MaxRejectionNoteLength {
		return fmt.Errorf("%w: note exceeds %d characters", ErrReasonRequired, MaxRejectionNoteLength)
	}
	return nil
}

// addWholeVND adds two non-negative whole-VND amounts with overflow checking.
func addWholeVND(a, b int64) (int64, error) {
	if a < 0 || b < 0 || a > math.MaxInt64-b {
		return 0, fmt.Errorf("%w: currency sum overflow", ErrInvalidSelection)
	}
	return a + b, nil
}

// multiplyWholeVND multiplies a whole-VND unit price by a positive quantity
// with overflow checking.
func multiplyWholeVND(unitPriceVND int64, quantity int) (int64, error) {
	if unitPriceVND <= 0 || quantity <= 0 {
		return 0, fmt.Errorf("%w: price and quantity must be positive", ErrInvalidSelection)
	}
	q := int64(quantity)
	if unitPriceVND > math.MaxInt64/q {
		return 0, fmt.Errorf("%w: line total overflow", ErrInvalidSelection)
	}
	return unitPriceVND * q, nil
}

type ipBucket struct {
	tokens     float64
	lastRefill time.Time
}

// WriteRateLimiter is a mutex-protected per-IP token bucket with lazy eviction
// of stale entries for public guest write endpoints.
type WriteRateLimiter struct {
	mu         sync.Mutex
	limit      float64
	burst      float64
	window     time.Duration
	buckets    map[string]*ipBucket
	now        func() time.Time
	opsSinceGC int
}

const rateLimiterEvictInterval = 256

// NewWriteRateLimiter creates a per-IP token-bucket rate limiter that permits
// up to limit writes per window with burst equal to limit.
func NewWriteRateLimiter(limit int, window time.Duration) *WriteRateLimiter {
	return NewWriteRateLimiterWithBurst(limit, window, limit)
}

// NewWriteRateLimiterWithBurst creates a per-IP token-bucket rate limiter that
// refills at limit/window up to a maximum bucket capacity of burst.
func NewWriteRateLimiterWithBurst(limit int, window time.Duration, burst int) *WriteRateLimiter {
	return newWriteRateLimiterWithClock(limit, window, burst, time.Now)
}

func newWriteRateLimiterWithClock(limit int, window time.Duration, burst int, nowFn func() time.Time) *WriteRateLimiter {
	return &WriteRateLimiter{
		limit:   float64(limit),
		burst:   float64(burst),
		window:  window,
		buckets: make(map[string]*ipBucket),
		now:     nowFn,
	}
}

// Allow consumes one write token for ip, returning false when the IP has
// exhausted its allowance for the current window.
func (l *WriteRateLimiter) Allow(ip string) bool {
	if l.limit <= 0 || l.burst <= 0 {
		return false
	}
	if l.window <= 0 {
		return true
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	l.opsSinceGC++
	if l.opsSinceGC >= rateLimiterEvictInterval {
		l.evictStaleLocked(now)
		l.opsSinceGC = 0
	}

	b, ok := l.buckets[ip]
	if !ok {
		if l.burst < 1 {
			return false
		}
		l.buckets[ip] = &ipBucket{
			tokens:     l.burst - 1,
			lastRefill: now,
		}
		return true
	}

	elapsed := now.Sub(b.lastRefill)
	if elapsed > 0 {
		refill := (float64(elapsed) / float64(l.window)) * l.limit
		b.tokens = math.Min(l.burst, b.tokens+refill)
		b.lastRefill = now
	}

	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

func (l *WriteRateLimiter) evictStaleLocked(now time.Time) {
	staleAfter := l.window * 2
	for ip, b := range l.buckets {
		if now.Sub(b.lastRefill) >= staleAfter {
			delete(l.buckets, ip)
		}
	}
}
