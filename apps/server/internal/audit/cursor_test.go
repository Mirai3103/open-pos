package audit

import (
	"encoding/base64"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	cursorTestFrom = time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	cursorTestTo   = time.Date(2026, 9, 2, 0, 0, 0, 0, time.UTC)
	cursorTestAt   = time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)
	cursorTestID   = uuid.MustParse("8f14e45f-ea3c-4c3e-9f1a-2b6d5c7e9a01")
)

// cursorTestQuery is one normalized filter set. The hash it produces must not
// depend on the cursor or the page size: those change between pages of the
// same walk.
func cursorTestQuery() ListAuditEventsQuery {
	from, to := cursorTestFrom, cursorTestTo
	actor := uuid.MustParse("3f1c2b4a-5d6e-4f70-8a91-b2c3d4e5f601")
	session := uuid.MustParse("c0ffee00-1111-4222-8333-444455556666")
	return ListAuditEventsQuery{
		OccurredFrom:     &from,
		OccurredTo:       &to,
		ActorID:          &actor,
		Areas:            []Area{AreaShift, AreaSales},
		EventType:        "CASH_PAYMENT_RECORDED",
		ServiceSessionID: &session,
	}
}

// TestAuditCursorRoundTrip pins the opaque cursor contract: the payload
// carries the version, the last row's (occurred_at, id), and the filter hash,
// and decoding returns exactly what was encoded.
func TestAuditCursorRoundTrip(t *testing.T) {
	query := cursorTestQuery()
	hash := auditFilterHash(query)

	token, err := encodeAuditCursor(auditCursor{
		Version:    auditCursorVersion,
		OccurredAt: cursorTestAt,
		ID:         cursorTestID,
		FilterHash: hash,
	})
	require.NoError(t, err)
	require.NotEmpty(t, token)

	decoded, err := decodeAuditCursor(token, hash)
	require.NoError(t, err)
	assert.Equal(t, auditCursorVersion, decoded.Version)
	assert.True(t, decoded.OccurredAt.Equal(cursorTestAt))
	assert.Equal(t, cursorTestID, decoded.ID)
	assert.Equal(t, hash, decoded.FilterHash)
}

// TestAuditCursorRejectsTamperedToken pins that a mutated token is invalid
// input, not a silent repositioning.
func TestAuditCursorRejectsTamperedToken(t *testing.T) {
	hash := auditFilterHash(cursorTestQuery())
	token, err := encodeAuditCursor(auditCursor{
		Version:    auditCursorVersion,
		OccurredAt: cursorTestAt,
		ID:         cursorTestID,
		FilterHash: hash,
	})
	require.NoError(t, err)

	payload, err := base64.RawURLEncoding.DecodeString(token)
	require.NoError(t, err)
	payload[len(payload)-1] ^= 0xff
	tampered := base64.RawURLEncoding.EncodeToString(payload)

	_, err = decodeAuditCursor(tampered, hash)
	assert.ErrorIs(t, err, response.ErrInvalid)
}

// TestAuditCursorBoundToFilters pins Review Focus 5 at the codec: a cursor
// minted for one filter set cannot be spliced into another.
func TestAuditCursorBoundToFilters(t *testing.T) {
	hash := auditFilterHash(cursorTestQuery())
	token, err := encodeAuditCursor(auditCursor{
		Version:    auditCursorVersion,
		OccurredAt: cursorTestAt,
		ID:         cursorTestID,
		FilterHash: hash,
	})
	require.NoError(t, err)

	_, err = decodeAuditCursor(token, "0000000000000000000000000000000000000000000000000000000000000000")
	assert.ErrorIs(t, err, response.ErrInvalid)
}

// TestAuditFilterHashIgnoresCursorAndLimit pins that paging through one walk
// reuses one hash: only the filters, never the page position or size, feed it.
func TestAuditFilterHashIgnoresCursorAndLimit(t *testing.T) {
	base := cursorTestQuery()
	paged := base
	paged.Cursor = "some-opaque-token"
	paged.Limit = 1

	assert.Equal(t, auditFilterHash(base), auditFilterHash(paged))
}

// TestAuditFilterHashNormalizesAreas pins that repeating or reordering the
// area filter is the same filter, so a cursor survives it.
func TestAuditFilterHashNormalizesAreas(t *testing.T) {
	first := cursorTestQuery()
	first.Areas = []Area{AreaSales, AreaShift, AreaSales}

	second := cursorTestQuery()
	second.Areas = []Area{AreaShift, AreaSales}

	assert.Equal(t, auditFilterHash(first), auditFilterHash(second))
}
