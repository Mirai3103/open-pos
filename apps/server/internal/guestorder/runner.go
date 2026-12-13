package guestorder

import (
	"context"
	"database/sql"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

// Actor identifies the authenticated staff member executing a staff command or read.
type Actor = command.Actor

// Runner executes authenticated guestorder staff commands and reads.
type Runner = command.Runner

// Shared command pipeline types.
type (
	MutationContext = command.MutationContext
	AuditRecord     = command.AuditRecord
	ReadContext     = command.ReadContext
)

var policy = command.Policy{
	DenialEventType:      EventAuthorizationDenied,
	LogScope:             "guestorder",
	Attribution:          command.AttributeActorIfConfirmed,
	OnDenialAuditFailure: command.ReturnAuditError,
}

// NewRunner creates a command.Runner bound to the guestorder policy.
func NewRunner(db *sql.DB, queries *sqlc.Queries) *Runner {
	return command.NewRunner(db, queries, policy)
}

// ExecuteMutation runs an authenticated guestorder staff mutation requiring
// the given capability.
func ExecuteMutation[T any](ctx context.Context, r *Runner, actor Actor, requestID uuid.UUID,
	required, op string, fingerprint any, fn func(MutationContext) (int, T, AuditRecord, error),
) (int, T, error) {
	return command.ExecuteMutation(ctx, r, actor, command.MutationSpec{
		RequestID:   requestID,
		Operation:   op,
		Fingerprint: fingerprint,
		Required:    []string{required},
	}, fn)
}

// ExecuteRead runs an authenticated guestorder staff read requiring the given
// capability.
func ExecuteRead[T any](ctx context.Context, r *Runner, actor Actor, required string,
	fn func(ReadContext) (T, error),
) (T, error) {
	return command.ExecuteRead(ctx, r, actor, command.ReadSpec{
		Required: []string{required},
	}, fn)
}
