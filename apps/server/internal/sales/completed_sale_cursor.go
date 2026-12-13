package sales

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/google/uuid"
)

// completedSaleCursorVersion versions the cursor payload: a cursor minted by
// another format generation is rejected rather than misread.
const completedSaleCursorVersion = 1

// completedSaleCursor is the opaque keyset cursor of the Completed Sales list
// (spec 09a §4.1, §4.3): the last row's (completed_at, id) plus the SHA-256 of
// the normalized filter set it was minted for. Binding the filter hash makes a
// cursor spliced into a different request a 400 instead of a silently wrong
// page, matching the closed-Shift and audit cursors.
type completedSaleCursor struct {
	Version     int       `json:"v"`
	CompletedAt time.Time `json:"completed_at"`
	ID          uuid.UUID `json:"id"`
	FilterHash  string    `json:"filter_hash"`
}

// encodeCompletedSaleCursor serializes one cursor to its opaque base64url form.
func encodeCompletedSaleCursor(c completedSaleCursor) (string, error) {
	payload, err := json.Marshal(c)
	if err != nil {
		return "", fmt.Errorf("encode completed sale cursor: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(payload), nil
}

// decodeCompletedSaleCursor parses and validates one opaque cursor against the
// request's normalized filter hash. A decode failure, a version mismatch, a
// missing position, or a filter mismatch is INVALID_INPUT.
func decodeCompletedSaleCursor(token, filterHash string) (completedSaleCursor, error) {
	var cursor completedSaleCursor

	payload, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return cursor, fmt.Errorf("%w: cursor is not valid base64url", response.ErrInvalid)
	}
	if err := json.Unmarshal(payload, &cursor); err != nil {
		return cursor, fmt.Errorf("%w: cursor payload is not a valid cursor", response.ErrInvalid)
	}
	if cursor.Version != completedSaleCursorVersion {
		return cursor, fmt.Errorf("%w: cursor version %d is not supported",
			response.ErrInvalid, cursor.Version)
	}
	if cursor.CompletedAt.IsZero() || cursor.ID == uuid.Nil {
		return cursor, fmt.Errorf("%w: cursor carries no page position", response.ErrInvalid)
	}
	if cursor.FilterHash != filterHash {
		return cursor, fmt.Errorf("%w: cursor does not match the request filters", response.ErrInvalid)
	}
	return cursor, nil
}

// completedSaleFilterHash hashes the normalized filter set of one list query
// without the cursor and the page size, so paging through one walk reuses one
// hash. Scope is part of the identity: a cursor minted for the whole history
// must not silently become a current-Shift walk.
func completedSaleFilterHash(query ListCompletedSalesQuery, scope, normalizedQuery string) string {
	var b strings.Builder

	b.WriteString("scope=")
	b.WriteString(scope)
	b.WriteString(";completed_from=")
	writeCompletedSaleCursorTime(&b, query.CompletedFrom)
	b.WriteString(";completed_to=")
	writeCompletedSaleCursorTime(&b, query.CompletedTo)
	b.WriteString(";query=")
	b.WriteString(normalizedQuery)
	b.WriteString(";method=")
	b.WriteString(query.Method)
	b.WriteString(";completed_by=")
	writeCompletedSaleCursorUUID(&b, query.CompletedBy)

	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

// writeCompletedSaleCursorTime normalizes an optional instant to UTC RFC 3339
// with nanoseconds, so equal instants written in different offsets hash alike.
func writeCompletedSaleCursorTime(b *strings.Builder, value *time.Time) {
	if value == nil {
		b.WriteByte('-')
		return
	}
	b.WriteString(value.UTC().Format(time.RFC3339Nano))
}

func writeCompletedSaleCursorUUID(b *strings.Builder, value *uuid.UUID) {
	if value == nil {
		b.WriteByte('-')
		return
	}
	b.WriteString(value.String())
}
