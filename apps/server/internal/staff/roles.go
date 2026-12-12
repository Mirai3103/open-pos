package staff

import (
	"context"
	"fmt"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

// replaceRoleRows swaps a staff member's role rows for roles.
func replaceRoleRows(ctx context.Context, q *sqlc.Queries, staffID uuid.UUID, roles []string) error {
	if err := q.ClearStaffRoles(ctx, staffID); err != nil {
		return fmt.Errorf("clear roles: %w", err)
	}
	for _, role := range roles {
		if err := q.AddStaffRole(ctx, sqlc.AddStaffRoleParams{StaffIdentityID: staffID, Role: role}); err != nil {
			return fmt.Errorf("add role: %w", err)
		}
	}
	return nil
}
