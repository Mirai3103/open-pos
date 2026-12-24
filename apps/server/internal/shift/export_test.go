package shift

import (
	"context"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

// StaffSummariesByID exposes the batched actor lookup. Foreign keys make a
// missing staff row unreachable through any handler, so the test calls it
// directly.
func StaffSummariesByID(ctx context.Context, q *sqlc.Queries, ids []uuid.UUID) ([]StaffSummary, error) {
	return loadStaffSummaries(ctx, q, ids, func(id uuid.UUID) uuid.UUID { return id })
}
