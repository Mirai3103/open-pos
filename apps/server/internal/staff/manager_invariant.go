package staff

import (
	"context"
	"fmt"
	"slices"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
)

// ensureManagerRemains returns ErrManagerInvariant when an enabled Manager would
// stop being one and no other enabled Manager exists. The caller must hold
// EnabledManagerInvariantLockID for the rest of its transaction.
func ensureManagerRemains(ctx context.Context, q *sqlc.Queries, targetEnabled bool, currentRoles, nextRoles []string) error {
	if !targetEnabled || !slices.Contains(currentRoles, auth.RoleManager) || slices.Contains(nextRoles, auth.RoleManager) {
		return nil
	}
	activeManagers, err := q.CountActiveManagers(ctx)
	if err != nil {
		return fmt.Errorf("count active managers: %w", err)
	}
	if activeManagers <= 1 {
		return fmt.Errorf("%w: phải còn ít nhất một Quản lý đang hoạt động", response.ErrManagerInvariant)
	}
	return nil
}
