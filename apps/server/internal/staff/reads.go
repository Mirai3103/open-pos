package staff

import (
	"context"
	"fmt"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/google/uuid"
)

// ListHandler lists every staff member with their roles.
type ListHandler struct {
	runner *command.Runner
}

// Handle returns all staff inside one authorized read snapshot.
func (h *ListHandler) Handle(ctx context.Context, actor command.Actor) ([]StaffDetailResponse, error) {
	return command.ExecuteRead(ctx, h.runner, actor,
		command.ReadSpec{Operation: "staff.list", Required: []string{CapAdminister}},
		func(rc command.ReadContext) ([]StaffDetailResponse, error) {
			staffRows, err := rc.Queries.ListAllStaff(ctx)
			if err != nil {
				return nil, fmt.Errorf("list all staff: %w", err)
			}
			roleRows, err := rc.Queries.ListAllStaffRoles(ctx)
			if err != nil {
				return nil, fmt.Errorf("list all staff roles: %w", err)
			}

			rolesMap := make(map[uuid.UUID][]string)
			for _, r := range roleRows {
				rolesMap[r.StaffIdentityID] = append(rolesMap[r.StaffIdentityID], r.Role)
			}

			res := make([]StaffDetailResponse, len(staffRows))
			for i, s := range staffRows {
				roles := rolesMap[s.ID]
				if roles == nil {
					roles = []string{}
				}
				res[i] = StaffDetailResponse{
					ID:          s.ID,
					DisplayName: s.DisplayName,
					LoginCode:   s.LoginCode,
					Enabled:     s.Enabled,
					Roles:       roles,
					CreatedAt:   s.CreatedAt,
				}
			}
			return res, nil
		})
}

// MeHandler returns the calling Manager's own profile and capabilities.
type MeHandler struct {
	runner *command.Runner
}

// Handle reads the caller's profile from the reloaded authority.
func (h *MeHandler) Handle(ctx context.Context, actor command.Actor) (auth.StaffProfileResponse, error) {
	return command.ExecuteRead(ctx, h.runner, actor,
		command.ReadSpec{Operation: "staff.me", Required: []string{CapAdminister}},
		func(rc command.ReadContext) (auth.StaffProfileResponse, error) {
			row, err := rc.Queries.GetStaffByID(ctx, actor.StaffID)
			if err != nil {
				return auth.StaffProfileResponse{}, fmt.Errorf("lookup staff: %w", err)
			}
			roles, err := rc.Queries.GetStaffRoles(ctx, actor.StaffID)
			if err != nil {
				return auth.StaffProfileResponse{}, fmt.Errorf("lookup roles: %w", err)
			}
			if roles == nil {
				roles = []string{}
			}
			caps := rc.Capabilities
			if caps == nil {
				caps = []string{}
			}
			return auth.StaffProfileResponse{
				ID:           row.ID,
				DisplayName:  row.DisplayName,
				LoginCode:    row.LoginCode,
				Enabled:      row.Enabled,
				Roles:        roles,
				Capabilities: caps,
			}, nil
		})
}
