package staff

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

// UpdateHandler changes a staff member's display name, login code and roles in
// one command (ADR-063).
type UpdateHandler struct {
	runner *command.Runner
}

// updateFingerprint is the normalized business input of staff.update plus the
// target. It never carries manager_pin.
type updateFingerprint struct {
	TargetID    uuid.UUID `json:"target_id"`
	DisplayName string    `json:"display_name"`
	LoginCode   string    `json:"login_code"`
	Roles       []string  `json:"roles"`
}

type profileSnapshot struct {
	DisplayName string   `json:"display_name"`
	LoginCode   string   `json:"login_code"`
	Roles       []string `json:"roles"`
}

type updatedDetails struct {
	StaffIdentityID uuid.UUID       `json:"staff_identity_id"`
	Before          profileSnapshot `json:"before"`
	After           profileSnapshot `json:"after"`
}

// Handle applies the update after re-verifying the acting Manager inside the
// transaction. A request that changes nothing returns 200 with the current
// detail and writes no event.
func (h *UpdateHandler) Handle(ctx context.Context, actor command.Actor, targetID uuid.UUID, req UpdateStaffRequest) (int, StaffDetailResponse, error) {
	displayName := strings.TrimSpace(req.DisplayName)
	loginCode := strings.ToUpper(strings.TrimSpace(req.LoginCode))
	if displayName == "" || loginCode == "" {
		return 0, StaffDetailResponse{}, fmt.Errorf("%w: tên và mã đăng nhập không được để trống", response.ErrInvalid)
	}
	nextRoles := sortedRoles(req.Roles)

	return command.ExecuteMutation(ctx, h.runner, actor, command.MutationSpec{
		RequestID: req.RequestID,
		Operation: OpUpdate,
		Fingerprint: updateFingerprint{
			TargetID: targetID, DisplayName: displayName, LoginCode: loginCode, Roles: nextRoles,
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
		storedRoles, err := q.GetStaffRoles(ctx, targetID)
		if err != nil {
			return fail(fmt.Errorf("get target roles: %w", err))
		}
		currentRoles := sortedRoles(storedRoles)

		if target.DisplayName == displayName && target.LoginCode == loginCode &&
			slices.Equal(currentRoles, nextRoles) {
			return http.StatusOK, detail(target.ID, target.DisplayName, target.LoginCode,
				target.Enabled, currentRoles, target.CreatedAt), command.AuditRecord{}, nil
		}

		if err := ensureManagerRemains(ctx, q, target.Enabled, currentRoles, nextRoles); err != nil {
			return fail(err)
		}

		updated, err := q.UpdateStaffProfile(ctx, sqlc.UpdateStaffProfileParams{
			ID: targetID, DisplayName: displayName, LoginCode: loginCode,
		})
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return fail(fmt.Errorf("%w: mã đăng nhập đã được sử dụng", response.ErrConflict))
			}
			return fail(fmt.Errorf("update staff: %w", err))
		}
		if err := replaceRoleRows(ctx, q, targetID, nextRoles); err != nil {
			return fail(err)
		}

		return http.StatusOK,
			detail(updated.ID, updated.DisplayName, updated.LoginCode, updated.Enabled, nextRoles, updated.CreatedAt),
			command.AuditRecord{
				EventType: EventUpdated,
				Details: updatedDetails{
					StaffIdentityID: targetID,
					Before: profileSnapshot{
						DisplayName: target.DisplayName, LoginCode: target.LoginCode, Roles: currentRoles,
					},
					After: profileSnapshot{
						DisplayName: updated.DisplayName, LoginCode: updated.LoginCode, Roles: nextRoles,
					},
				},
			}, nil
	})
}
