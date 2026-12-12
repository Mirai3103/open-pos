package staff

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/google/uuid"
)

// ReplaceRolesHandler replaces a staff member's whole role set.
type ReplaceRolesHandler struct {
	runner *command.Runner
}

// replaceRolesFingerprint is the normalized business input of
// staff.replace_roles plus the target. It never carries manager_pin.
type replaceRolesFingerprint struct {
	TargetID uuid.UUID `json:"target_id"`
	Roles    []string  `json:"roles"`
}

type rolesReplacedDetails struct {
	StaffIdentityID uuid.UUID `json:"staff_identity_id"`
	BeforeRoles     []string  `json:"before_roles"`
	AfterRoles      []string  `json:"after_roles"`
}

// Handle replaces the roles after re-verifying the acting Manager inside the
// transaction. A set equal to the current one returns 200 with the current
// detail and writes no event.
func (h *ReplaceRolesHandler) Handle(ctx context.Context, actor command.Actor, targetID uuid.UUID, req ReplaceStaffRolesRequest) (int, StaffDetailResponse, error) {
	nextRoles := sortedRoles(req.Roles)

	return command.ExecuteMutation(ctx, h.runner, actor, command.MutationSpec{
		RequestID:   req.RequestID,
		Operation:   OpReplaceRoles,
		Fingerprint: replaceRolesFingerprint{TargetID: targetID, Roles: nextRoles},
		Required:    []string{CapAdminister},
		Gate:        managerPINGate(req.ManagerPin),
	}, func(mc command.MutationContext) (int, StaffDetailResponse, command.AuditRecord, error) {
		fail := func(err error) (int, StaffDetailResponse, command.AuditRecord, error) {
			return 0, StaffDetailResponse{}, command.AuditRecord{}, err
		}
		q := mc.Queries

		if err := q.AdvisoryXactLock(ctx, EnabledManagerInvariantLockID); err != nil {
			return fail(fmt.Errorf("acquire invariant lock: %w", err))
		}
		target, err := q.GetStaffByID(ctx, targetID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return fail(fmt.Errorf("%w: không tìm thấy nhân viên", response.ErrNotFound))
			}
			return fail(fmt.Errorf("get target: %w", err))
		}
		storedRoles, err := q.GetStaffRoles(ctx, targetID)
		if err != nil {
			return fail(fmt.Errorf("get target roles: %w", err))
		}
		currentRoles := sortedRoles(storedRoles)

		if slices.Equal(currentRoles, nextRoles) {
			return http.StatusOK, detail(target.ID, target.DisplayName, target.LoginCode,
				target.Enabled, currentRoles, target.CreatedAt), command.AuditRecord{}, nil
		}

		if err := ensureManagerRemains(ctx, q, target.Enabled, currentRoles, nextRoles); err != nil {
			return fail(err)
		}
		if err := replaceRoleRows(ctx, q, targetID, nextRoles); err != nil {
			return fail(err)
		}

		return http.StatusOK,
			detail(target.ID, target.DisplayName, target.LoginCode, target.Enabled, nextRoles, target.CreatedAt),
			command.AuditRecord{
				EventType: EventRolesReplaced,
				Details: rolesReplacedDetails{
					StaffIdentityID: targetID, BeforeRoles: currentRoles, AfterRoles: nextRoles,
				},
			}, nil
	})
}
