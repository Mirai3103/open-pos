package sales

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/google/uuid"
)

type setServiceModeFingerprint struct {
	ServiceSessionID uuid.UUID `json:"service_session_id"`
	ServiceMode      string    `json:"service_mode"`
}

type serviceModeChangedAudit struct {
	ServiceSessionID uuid.UUID `json:"service_session_id"`
	ServiceNumber    string    `json:"service_number"`
	FromMode         string    `json:"from_mode"`
	ToMode           string    `json:"to_mode"`
}

// SetServiceModeHandler switches an active, uncommitted Service Session between
// dine-in and takeaway.
type SetServiceModeHandler struct{ runner *Runner }

// NewSetServiceModeHandler creates a new SetServiceModeHandler.
func NewSetServiceModeHandler(runner *Runner) *SetServiceModeHandler {
	return &SetServiceModeHandler{runner: runner}
}

// Handle changes the Session's service mode while it has no Check and no Order.
// Setting takeaway releases any current Table assignments.
func (h *SetServiceModeHandler) Handle(ctx context.Context, actor Actor,
	cmd SetServiceModeCommand,
) (int, ServiceSessionResponse, error) {
	if cmd.ServiceMode != ModeDineIn && cmd.ServiceMode != ModeTakeaway {
		return 0, ServiceSessionResponse{}, fmt.Errorf("%w: invalid service_mode", response.ErrInvalid)
	}

	spec := MutationSpec{
		RequestID: cmd.RequestID,
		Operation: OpSetServiceMode,
		Fingerprint: setServiceModeFingerprint{
			ServiceSessionID: cmd.ServiceSessionID,
			ServiceMode:      cmd.ServiceMode,
		},
		Required: []string{CapSalesOperate},
	}

	return ExecuteMutation(ctx, h.runner, actor, spec,
		func(mc MutationContext) (int, ServiceSessionResponse, AuditRecord, error) {
			var zero ServiceSessionResponse

			session, err := mc.Queries.LockServiceSessionForUpdate(ctx, cmd.ServiceSessionID)
			if err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					return 0, zero, AuditRecord{}, fmt.Errorf("%w: %s", ErrServiceSessionNotFound, cmd.ServiceSessionID)
				}
				return 0, zero, AuditRecord{}, fmt.Errorf("lock service session: %w", err)
			}
			if session.State != StateActive {
				return 0, zero, AuditRecord{}, ErrServiceSessionClosed
			}

			shiftState, err := mc.Queries.GetSalesShiftStateByID(ctx, session.SalesShiftID)
			if err != nil {
				return 0, zero, AuditRecord{}, fmt.Errorf("load sales shift state: %w", err)
			}
			if shiftState != "OPEN" {
				return 0, zero, AuditRecord{}, ErrOpenShiftRequired
			}

			if session.ServiceMode == cmd.ServiceMode {
				result, err := LoadServiceSession(ctx, mc.Queries, cmd.ServiceSessionID)
				if err != nil {
					return 0, zero, AuditRecord{}, err
				}
				return 200, result, AuditRecord{}, nil
			}

			hasCheck, err := mc.Queries.SessionHasCheck(ctx, cmd.ServiceSessionID)
			if err != nil {
				return 0, zero, AuditRecord{}, fmt.Errorf("check session checks: %w", err)
			}
			if hasCheck {
				return 0, zero, AuditRecord{}, ErrServiceModeLocked
			}

			hasOrder, err := mc.Queries.SessionHasOrder(ctx, cmd.ServiceSessionID)
			if err != nil {
				return 0, zero, AuditRecord{}, fmt.Errorf("check session orders: %w", err)
			}
			if hasOrder {
				return 0, zero, AuditRecord{}, ErrServiceModeLocked
			}

			if err := mc.Queries.UpdateServiceSessionMode(ctx, sqlc.UpdateServiceSessionModeParams{
				ID:          cmd.ServiceSessionID,
				ServiceMode: cmd.ServiceMode,
			}); err != nil {
				return 0, zero, AuditRecord{}, fmt.Errorf("update service mode: %w", err)
			}

			if cmd.ServiceMode == ModeTakeaway {
				current, err := mc.Queries.LockCurrentTableAssignments(ctx, cmd.ServiceSessionID)
				if err != nil {
					return 0, zero, AuditRecord{}, fmt.Errorf("lock current assignments: %w", err)
				}
				if err := releaseTableAssignments(ctx, mc.Queries, actor, cmd.ServiceSessionID, current); err != nil {
					return 0, zero, AuditRecord{}, err
				}
			}

			result, err := LoadServiceSession(ctx, mc.Queries, cmd.ServiceSessionID)
			if err != nil {
				return 0, zero, AuditRecord{}, err
			}

			return 200, result, AuditRecord{
				EventType: EventServiceModeChanged,
				Details: serviceModeChangedAudit{
					ServiceSessionID: cmd.ServiceSessionID,
					ServiceNumber:    result.ServiceNumber,
					FromMode:         session.ServiceMode,
					ToMode:           cmd.ServiceMode,
				},
			}, nil
		})
}
