package sales

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

// maxTransferReferenceAttempts bounds the redraws when the column default
// produces a Transfer Reference another Check already holds (BA-2 spec §4.2).
const maxTransferReferenceAttempts = 5

// ErrTransferReferenceExhausted means every attempt collided. At the code
// space's size this indicates a defect, not bad luck.
var ErrTransferReferenceExhausted = errors.New("could not draw a unique transfer reference")

// insertCheckWithReference creates a Check. The database draws its Transfer
// Reference; a collision returns no row and is retried. ON CONFLICT DO
// NOTHING leaves the transaction usable, so no savepoint is needed.
func insertCheckWithReference(ctx context.Context, q *sqlc.Queries, sessionID uuid.UUID,
	at, evaluatedAt time.Time,
) (sqlc.InsertCheckRow, error) {
	return retryTransferReference(func() (sqlc.InsertCheckRow, error) {
		return q.InsertCheck(ctx, sqlc.InsertCheckParams{
			ServiceSessionID: sessionID, CreatedAt: at, DiscountEvaluatedAt: evaluatedAt,
		})
	})
}

func retryTransferReference(insert func() (sqlc.InsertCheckRow, error)) (sqlc.InsertCheckRow, error) {
	for range maxTransferReferenceAttempts {
		row, err := insert()
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		return row, err
	}
	return sqlc.InsertCheckRow{}, ErrTransferReferenceExhausted
}
