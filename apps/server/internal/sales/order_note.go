package sales

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

type setOrderNoteFingerprint struct {
	ServiceSessionID uuid.UUID `json:"service_session_id"`
	Note             *string   `json:"note"`
}

type orderNoteSetAudit struct {
	ServiceSessionID uuid.UUID `json:"service_session_id"`
	Note             *string   `json:"note"`
	Previous         *string   `json:"previous"`
}

// SetOrderNoteHandler sets or clears the single order note of an active Service
// Session.
type SetOrderNoteHandler struct{ runner *Runner }

// NewSetOrderNoteHandler creates a new SetOrderNoteHandler.
func NewSetOrderNoteHandler(runner *Runner) *SetOrderNoteHandler {
	return &SetOrderNoteHandler{runner: runner}
}

// Handle trims and validates cmd.Note, stores it on the Service Session (or
// clears it to NULL when blank), and records ORDER_NOTE_SET when the value
// changes. Allowed on any ACTIVE Session, including after full Payment; refused
// on a closed Session.
func (h *SetOrderNoteHandler) Handle(ctx context.Context, actor Actor,
	cmd SetOrderNoteCommand,
) (int, ServiceSessionResponse, error) {
	normalized, err := NormalizeOrderNote(cmd.Note)
	if err != nil {
		return 0, ServiceSessionResponse{}, err
	}

	spec := MutationSpec{
		RequestID: cmd.RequestID,
		Operation: OpSetOrderNote,
		Fingerprint: setOrderNoteFingerprint{
			ServiceSessionID: cmd.ServiceSessionID,
			Note:             nullStringPtr(normalized),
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

			if session.OrderNote == normalized {
				result, err := LoadServiceSession(ctx, mc.Queries, cmd.ServiceSessionID)
				if err != nil {
					return 0, zero, AuditRecord{}, err
				}
				return http.StatusOK, result, AuditRecord{}, nil
			}

			if err := mc.Queries.UpdateServiceSessionOrderNote(ctx, sqlc.UpdateServiceSessionOrderNoteParams{
				ID:        cmd.ServiceSessionID,
				OrderNote: normalized,
			}); err != nil {
				return 0, zero, AuditRecord{}, fmt.Errorf("update service session order note: %w", err)
			}

			result, err := LoadServiceSession(ctx, mc.Queries, cmd.ServiceSessionID)
			if err != nil {
				return 0, zero, AuditRecord{}, err
			}

			return http.StatusOK, result, AuditRecord{
				EventType: EventOrderNoteSet,
				Details: orderNoteSetAudit{
					ServiceSessionID: cmd.ServiceSessionID,
					Note:             nullStringPtr(normalized),
					Previous:         nullStringPtr(session.OrderNote),
				},
			}, nil
		})
}
