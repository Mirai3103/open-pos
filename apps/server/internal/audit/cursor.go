package audit

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/google/uuid"
)

// auditCursorVersion versions the cursor payload: a cursor minted by another
// format generation is rejected rather than misread.
const auditCursorVersion = 1

// auditCursor is the opaque keyset cursor (spec 09a §6.1): the last row's
// (occurred_at, id) plus the SHA-256 of the normalized filter set it was
// minted for. Binding the filter hash makes a cursor spliced into a different
// request a 400 instead of a silently wrong page (Review Focus 5).
type auditCursor struct {
	Version    int       `json:"v"`
	OccurredAt time.Time `json:"occurred_at"`
	ID         uuid.UUID `json:"id"`
	FilterHash string    `json:"filter_hash"`
}

// encodeAuditCursor serializes one cursor to its opaque base64url form.
func encodeAuditCursor(c auditCursor) (string, error) {
	payload, err := json.Marshal(c)
	if err != nil {
		return "", fmt.Errorf("encode audit cursor: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(payload), nil
}

// decodeAuditCursor parses and validates one opaque cursor against the
// request's normalized filter hash. A decode failure, a version mismatch, a
// missing position, or a filter mismatch is INVALID_INPUT.
func decodeAuditCursor(token, filterHash string) (auditCursor, error) {
	var cursor auditCursor

	payload, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return cursor, fmt.Errorf("%w: cursor is not valid base64url", response.ErrInvalid)
	}
	if err := json.Unmarshal(payload, &cursor); err != nil {
		return cursor, fmt.Errorf("%w: cursor payload is not a valid cursor", response.ErrInvalid)
	}
	if cursor.Version != auditCursorVersion {
		return cursor, fmt.Errorf("%w: cursor version %d is not supported", response.ErrInvalid, cursor.Version)
	}
	if cursor.OccurredAt.IsZero() || cursor.ID == uuid.Nil {
		return cursor, fmt.Errorf("%w: cursor carries no page position", response.ErrInvalid)
	}
	if cursor.FilterHash != filterHash {
		return cursor, fmt.Errorf("%w: cursor does not match the request filters", response.ErrInvalid)
	}
	return cursor, nil
}

// auditFilterHash hashes the normalized filter set of one list query without
// the cursor and the page size: paging through one walk reuses one hash.
// Areas are sorted and deduplicated so request order and repetition do not
// change the identity of the filter.
func auditFilterHash(q ListAuditEventsQuery) string {
	var b strings.Builder

	b.WriteString("occurred_from=")
	writeCursorTime(&b, q.OccurredFrom)
	b.WriteString(";occurred_to=")
	writeCursorTime(&b, q.OccurredTo)
	b.WriteString(";actor_id=")
	writeCursorUUID(&b, q.ActorID)
	b.WriteString(";event_type=")
	b.WriteString(q.EventType)
	b.WriteString(";service_session_id=")
	writeCursorUUID(&b, q.ServiceSessionID)
	b.WriteString(";areas=")

	areas := make([]string, 0, len(q.Areas))
	for _, area := range q.Areas {
		areas = append(areas, string(area))
	}
	sort.Strings(areas)
	written := 0
	for _, area := range areas {
		if written > 0 && area == areas[written-1] {
			continue
		}
		areas[written] = area
		written++
	}
	for i, area := range areas[:written] {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(area)
	}

	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

// writeCursorTime normalizes an optional instant to UTC RFC 3339 with
// nanoseconds, so equal instants written in different offsets hash alike.
func writeCursorTime(b *strings.Builder, value *time.Time) {
	if value == nil {
		b.WriteByte('-')
		return
	}
	b.WriteString(value.UTC().Format(time.RFC3339Nano))
}

func writeCursorUUID(b *strings.Builder, value *uuid.UUID) {
	if value == nil {
		b.WriteByte('-')
		return
	}
	b.WriteString(value.String())
}
