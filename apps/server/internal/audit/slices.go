package audit

import (
	"database/sql"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
)

// Slices aggregates the Audit handlers.
type Slices struct {
	Runner *Runner
	List   *ListAuditEventsHandler
	Actors *ListAuditActorsHandler
}

// NewSlices wires every Audit handler onto one Runner.
func NewSlices(db *sql.DB, queries *sqlc.Queries) *Slices {
	runner := NewRunner(db, queries)
	return &Slices{
		Runner: runner,
		List:   NewListAuditEventsHandler(runner),
		Actors: NewListAuditActorsHandler(runner),
	}
}
