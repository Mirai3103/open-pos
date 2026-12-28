package sales

import (
	"context"
	"fmt"
	"net/http"

	"github.com/google/uuid"
)

type clearOrderDraftFingerprint struct {
	ServiceSessionID uuid.UUID `json:"service_session_id"`
}

// orderDraftClearedAudit records which draft items one Clear Order Draft
// removed.
type orderDraftClearedAudit struct {
	ServiceSessionID    uuid.UUID   `json:"service_session_id"`
	OrderDraftID        uuid.UUID   `json:"order_draft_id"`
	RemovedDraftItemIDs []uuid.UUID `json:"removed_draft_item_ids"`
	RemovedItemCount    int         `json:"removed_item_count"`
}

// ClearOrderDraftHandler empties the Session's editable Order Draft in one
// action ("Xóa các món đang soạn"). The draft itself stays open.
type ClearOrderDraftHandler struct{ runner *Runner }

// NewClearOrderDraftHandler creates a ClearOrderDraftHandler.
func NewClearOrderDraftHandler(runner *Runner) *ClearOrderDraftHandler {
	return &ClearOrderDraftHandler{runner: runner}
}

// Handle executes Clear Order Draft. An already empty draft is a no-op: it
// returns the projection with 200 and writes no audit event, because the
// zero AuditRecord tells ExecuteMutation to skip the audit insert.
func (h *ClearOrderDraftHandler) Handle(ctx context.Context, actor Actor,
	cmd ClearOrderDraftCommand,
) (int, ServiceSessionResponse, error) {
	spec := MutationSpec{
		RequestID:   cmd.RequestID,
		Operation:   OpClearOrderDraft,
		Fingerprint: clearOrderDraftFingerprint{cmd.ServiceSessionID},
		Required:    []string{CapSalesOperate},
	}

	return ExecuteMutation(ctx, h.runner, actor, spec,
		func(mc MutationContext) (int, ServiceSessionResponse, AuditRecord, error) {
			var zero ServiceSessionResponse
			q := mc.Queries

			draft, err := lockEditableDraft(ctx, q, cmd.ServiceSessionID)
			if err != nil {
				return 0, zero, AuditRecord{}, err
			}
			removed, err := q.DeleteOrderDraftItems(ctx, draft.OrderDraftID)
			if err != nil {
				return 0, zero, AuditRecord{}, fmt.Errorf("clear order draft items: %w", err)
			}
			if err := q.DeleteDraftBillManualDiscount(ctx, draft.OrderDraftID); err != nil {
				return 0, zero, AuditRecord{}, fmt.Errorf("delete draft bill manual discount: %w", err)
			}

			result, err := LoadServiceSession(ctx, q, cmd.ServiceSessionID)
			if err != nil {
				return 0, zero, AuditRecord{}, err
			}
			if len(removed) == 0 {
				return http.StatusOK, result, AuditRecord{}, nil
			}
			return http.StatusOK, result, AuditRecord{
				EventType: EventOrderDraftCleared,
				Details: orderDraftClearedAudit{
					ServiceSessionID:    cmd.ServiceSessionID,
					OrderDraftID:        draft.OrderDraftID,
					RemovedDraftItemIDs: SortedUUIDs(removed),
					RemovedItemCount:    len(removed),
				},
			}, nil
		})
}
