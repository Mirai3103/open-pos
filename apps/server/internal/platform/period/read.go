package period

import (
	"context"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
)

// ExecuteRead is command.ExecuteRead for a read over a period: raw is parsed
// inside the read, after the authority reload and spec.Required, so an
// unauthorized caller is denied and audited whatever the period holds. fn runs
// only with a valid Period.
func ExecuteRead[T any](ctx context.Context, r *command.Runner, actor command.Actor,
	spec command.ReadSpec, raw Raw,
	fn func(command.ReadContext, Period) (T, error),
) (T, error) {
	return command.ExecuteRead(ctx, r, actor, spec, func(rc command.ReadContext) (T, error) {
		p, err := raw.Parse()
		if err != nil {
			var zero T
			return zero, err
		}
		return fn(rc, p)
	})
}
