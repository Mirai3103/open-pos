package preparation

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/features"
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/google/uuid"
)

type fulfillUnitsFingerprint struct {
	PreparationUnitIDs []uuid.UUID `json:"preparation_unit_ids"`
}

func validateFulfillUnits(cmd FulfillUnitsCommand) error {
	if cmd.RequestID == uuid.Nil {
		return fmt.Errorf("%w: request_id is required", response.ErrInvalid)
	}
	if len(cmd.PreparationUnitIDs) < 1 || len(cmd.PreparationUnitIDs) > 50 {
		return fmt.Errorf("%w: preparation_unit_ids must contain 1 through 50 ids", response.ErrInvalid)
	}
	for _, id := range cmd.PreparationUnitIDs {
		if id == uuid.Nil {
			return fmt.Errorf("%w: preparation_unit_ids must not contain a zero UUID", response.ErrInvalid)
		}
	}
	return nil
}

// FulfillUnitsHandler directly transitions active Preparation Units (QUEUED,
// IN_PREPARATION, READY) to FULFILLED in one step when Store Feature kds is
// OFF. Authority and idempotency are handled once by the pipeline; each unit's
// own transition runs inside a savepoint so a UNIT_NOT_FOUND or
// INVALID_TRANSITION fails only that unit.
type FulfillUnitsHandler struct{ runner *Runner }

// NewFulfillUnitsHandler creates a FulfillUnitsHandler.
func NewFulfillUnitsHandler(runner *Runner) *FulfillUnitsHandler {
	return &FulfillUnitsHandler{runner: runner}
}

// Handle executes direct counter fulfillment.
//
// Units lock in UUID byte order (sortedBulkSelection) so overlapping requests
// cannot deadlock, while outcomes preserve the deduplicated caller order.
func (h *FulfillUnitsHandler) Handle(ctx context.Context, actor Actor,
	cmd FulfillUnitsCommand,
) (int, FulfillUnitsResponse, error) {
	if err := validateFulfillUnits(cmd); err != nil {
		return 0, FulfillUnitsResponse{}, err
	}
	selected := normalizeBulkSelection(cmd.PreparationUnitIDs)
	fingerprintIDs := append([]uuid.UUID(nil), selected...)
	lockOrder := sortedBulkSelection(selected)

	spec := MutationSpec{
		RequestID: cmd.RequestID,
		Operation: OpFulfillUnits,
		Fingerprint: fulfillUnitsFingerprint{
			PreparationUnitIDs: fingerprintIDs,
		},
		Required: []string{CapSalesOperate},
	}

	return ExecuteMutation(ctx, h.runner, actor, spec,
		func(mc MutationContext) (int, FulfillUnitsResponse, AuditRecord, error) {
			kdsOn, err := features.EnabledOrDefault(ctx, mc.Queries, features.KeyKDS, true)
			if err != nil {
				return 0, FulfillUnitsResponse{}, AuditRecord{}, err
			}
			if kdsOn {
				return 0, FulfillUnitsResponse{}, AuditRecord{}, ErrKDSModeActive
			}

			byID := make(map[uuid.UUID]FulfillUnitOutcome, len(selected))
			audits := make([]AuditRecord, 0, len(selected))
			for _, unitID := range lockOrder {
				var transition transitionOutcome
				err := withUnitSavepoint(ctx, mc, func(q *sqlc.Queries) error {
					var err error
					transition, err = applyDirectFulfill(ctx, q, actor, unitID)
					return err
				})
				if err == nil {
					unit := transition.Unit
					byID[unitID] = FulfillUnitOutcome{
						PreparationUnitID: unitID,
						Status:            FulfillStatusFulfilled,
						Unit:              &unit,
					}
					audits = append(audits, transition.Audit)
					continue
				}
				switch {
				case errors.Is(err, ErrUnitNotFound):
					byID[unitID] = failedFulfillOutcome(unitID, BulkCodeUnitNotFound)
				case errors.Is(err, ErrInvalidTransition):
					byID[unitID] = failedFulfillOutcome(unitID, BulkCodeInvalidTransition)
				default:
					return 0, FulfillUnitsResponse{}, AuditRecord{}, err
				}
			}

			if err := writeFulfillAudits(ctx, mc.Queries, actor, audits); err != nil {
				return 0, FulfillUnitsResponse{}, AuditRecord{}, err
			}
			outcomes := make([]FulfillUnitOutcome, 0, len(selected))
			for _, id := range selected {
				outcomes = append(outcomes, byID[id])
			}
			return http.StatusOK, FulfillUnitsResponse{
				Outcomes: outcomes,
			}, AuditRecord{}, nil
		})
}

func applyDirectFulfill(ctx context.Context, q *sqlc.Queries, actor Actor,
	unitID uuid.UUID,
) (transitionOutcome, error) {
	var zero transitionOutcome
	unit, err := q.LockPreparationUnit(ctx, unitID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return zero, fmt.Errorf("%w: %s", ErrUnitNotFound, unitID)
		}
		return zero, fmt.Errorf("lock preparation unit: %w", err)
	}
	if !IsDirectFulfillSource(unit.State) {
		return zero, fmt.Errorf("%w: %s cannot fulfill directly", ErrInvalidTransition, unit.State)
	}

	occurredAt, err := q.GetPreparationCurrentTime(ctx)
	if err != nil {
		return zero, fmt.Errorf("read preparation occurrence time: %w", err)
	}
	if err := q.SetPreparationUnitState(ctx, sqlc.SetPreparationUnitStateParams{
		ID: unit.ID, State: StateFulfilled, OccurredAt: occurredAt,
	}); err != nil {
		return zero, fmt.Errorf("set preparation unit state: %w", err)
	}
	if err := q.InsertPreparationUnitTransition(ctx, sqlc.InsertPreparationUnitTransitionParams{
		PreparationUnitID:    unit.ID,
		PriorState:           unit.State,
		ResultingState:       StateFulfilled,
		ActorStaffIdentityID: actor.StaffID,
		StaffAccessSessionID: actor.SessionID,
		OccurredAt:           occurredAt,
	}); err != nil {
		return zero, fmt.Errorf("insert preparation unit transition: %w", err)
	}

	out, err := loadUnit(ctx, q, unit.ID)
	if err != nil {
		return zero, err
	}
	return transitionOutcome{
		Unit: out,
		Audit: AuditRecord{
			EventType: EventPreparationUnitFulfilled,
			Details: map[string]any{
				"preparation_unit_id": unit.ID,
				"prior_state":         unit.State,
				"resulting_state":     StateFulfilled,
			},
		},
	}, nil
}

func failedFulfillOutcome(unitID uuid.UUID, code string) FulfillUnitOutcome {
	return FulfillUnitOutcome{
		PreparationUnitID: unitID,
		Status:            FulfillStatusFailed,
		Code:              code,
	}
}

func writeFulfillAudits(ctx context.Context, q *sqlc.Queries, actor Actor,
	audits []AuditRecord,
) error {
	if len(audits) == 0 {
		return nil
	}
	detailsBatch := make([]string, len(audits))
	for i, audit := range audits {
		if audit.EventType != EventPreparationUnitFulfilled {
			return fmt.Errorf("unexpected fulfill audit type %q", audit.EventType)
		}
		details, err := json.Marshal(audit.Details)
		if err != nil {
			return fmt.Errorf("marshal preparation fulfill audit: %w", err)
		}
		detailsBatch[i] = string(details)
	}
	if err := q.InsertAuditEventsBatch(ctx, sqlc.InsertAuditEventsBatchParams{
		EventType:    EventPreparationUnitFulfilled,
		ActorID:      actor.StaffID,
		SessionID:    actor.SessionID,
		OccurredAt:   time.Now(),
		DetailsBatch: detailsBatch,
	}); err != nil {
		return fmt.Errorf("insert preparation fulfill audits: %w", err)
	}
	return nil
}
