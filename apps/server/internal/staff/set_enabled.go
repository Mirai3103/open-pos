package staff

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/google/uuid"
)

// SetEnabledHandler enables or disables a staff account.
type SetEnabledHandler struct {
	runner *command.Runner
}

// setEnabledFingerprint is the normalized business input of staff.set_enabled
// plus the target. It never carries manager_pin.
type setEnabledFingerprint struct {
	TargetID        uuid.UUID `json:"target_id"`
	ExpectedEnabled bool      `json:"expected_enabled"`
	Enabled         bool      `json:"enabled"`
}

type enabledDetails struct {
	StaffIdentityID uuid.UUID `json:"staff_identity_id"`
}

// Handle flips the account after re-verifying the acting Manager inside the
// transaction. Disabling revokes the target's sessions in the same
// transaction.
func (h *SetEnabledHandler) Handle(ctx context.Context, actor command.Actor, targetID uuid.UUID, req SetStaffEnabledRequest) (int, StaffDetailResponse, error) {
	if req.Enabled == req.ExpectedEnabled {
		return 0, StaffDetailResponse{}, fmt.Errorf("%w: trạng thái mới phải khác trạng thái hiện tại", response.ErrInvalid)
	}

	return command.ExecuteMutation(ctx, h.runner, actor, command.MutationSpec{
		RequestID: req.RequestID,
		Operation: OpSetEnabled,
		Fingerprint: setEnabledFingerprint{
			TargetID: targetID, ExpectedEnabled: req.ExpectedEnabled, Enabled: req.Enabled,
		},
		Required: []string{CapAdminister},
		Gate:     managerPINGate(req.ManagerPin),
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
		if target.Enabled != req.ExpectedEnabled {
			return fail(fmt.Errorf("%w: trạng thái nhân viên đã thay đổi, vui lòng tải lại", response.ErrConflict))
		}
		storedRoles, err := q.GetStaffRoles(ctx, targetID)
		if err != nil {
			return fail(fmt.Errorf("get target roles: %w", err))
		}
		roles := sortedRoles(storedRoles)

		// Disabling a Manager needs another enabled Manager to remain.
		if !req.Enabled && slices.Contains(roles, auth.RoleManager) {
			activeManagers, err := q.CountActiveManagers(ctx)
			if err != nil {
				return fail(fmt.Errorf("count active managers: %w", err))
			}
			if activeManagers <= 1 {
				return fail(fmt.Errorf("%w: phải còn ít nhất một Quản lý đang hoạt động", response.ErrManagerInvariant))
			}
		}

		updated, err := q.SetStaffEnabled(ctx, sqlc.SetStaffEnabledParams{ID: targetID, Enabled: req.Enabled})
		if err != nil {
			return fail(fmt.Errorf("update enabled: %w", err))
		}
		eventType := EventEnabled
		if !req.Enabled {
			if err := q.RevokeAllStaffSessions(ctx, targetID); err != nil {
				return fail(fmt.Errorf("revoke sessions: %w", err))
			}
			eventType = EventDisabled
		}

		return http.StatusOK,
			detail(updated.ID, updated.DisplayName, updated.LoginCode, updated.Enabled, roles, target.CreatedAt),
			command.AuditRecord{EventType: eventType, Details: enabledDetails{StaffIdentityID: targetID}}, nil
	})
}
