package staff

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/google/uuid"
)

// ResetPinHandler replaces a staff member's PIN and revokes their sessions.
type ResetPinHandler struct {
	runner *command.Runner
}

// resetPinFingerprint is the target only (spec §4.3): keeping any derivative of
// the new PIN in a fingerprint is what ADR-048 forbids. The web sends a fresh
// request_id per attempt, so a reused id with another PIN replays the first
// result.
type resetPinFingerprint struct {
	TargetID uuid.UUID `json:"target_id"`
}

type pinResetDetails struct {
	StaffIdentityID uuid.UUID `json:"staff_identity_id"`
}

// Handle resets the PIN after re-verifying the acting Manager inside the
// transaction. The new PIN is hashed first, so a hashing error is a 400 that
// writes nothing. The PIN reaches no audit row, fingerprint or stored result.
func (h *ResetPinHandler) Handle(ctx context.Context, actor command.Actor, targetID uuid.UUID, req ResetStaffPinRequest) (int, map[string]string, error) {
	pinHash, err := auth.HashPin(req.Pin)
	if err != nil {
		return 0, nil, fmt.Errorf("%w: %s", response.ErrInvalid, err.Error())
	}

	return command.ExecuteMutation(ctx, h.runner, actor, command.MutationSpec{
		RequestID:   req.RequestID,
		Operation:   OpResetPin,
		Fingerprint: resetPinFingerprint{TargetID: targetID},
		Required:    []string{CapAdminister},
		Gate:        managerPINGate(req.ManagerPin),
	}, func(mc command.MutationContext) (int, map[string]string, command.AuditRecord, error) {
		fail := func(err error) (int, map[string]string, command.AuditRecord, error) {
			return 0, nil, command.AuditRecord{}, err
		}
		q := mc.Queries

		target, err := q.GetStaffByID(ctx, targetID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return fail(fmt.Errorf("%w: không tìm thấy nhân viên", response.ErrNotFound))
			}
			return fail(fmt.Errorf("get target: %w", err))
		}
		if err := q.UpdateStaffPin(ctx, sqlc.UpdateStaffPinParams{ID: target.ID, PinHash: pinHash}); err != nil {
			return fail(fmt.Errorf("update pin: %w", err))
		}
		if err := q.RevokeAllStaffSessions(ctx, targetID); err != nil {
			return fail(fmt.Errorf("revoke sessions: %w", err))
		}

		return http.StatusOK, map[string]string{"message": "đổi mã PIN thành công"},
			command.AuditRecord{EventType: EventPinReset, Details: pinResetDetails{StaffIdentityID: targetID}}, nil
	})
}
