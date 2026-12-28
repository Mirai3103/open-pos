package sales

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Mirai3103/open-pos/apps/server/internal/checkledger"
	"github.com/Mirai3103/open-pos/apps/server/internal/discount"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

// ValidateManualDiscount validates and trims a manual discount request shared
// by draft and Check commands.
func ValidateManualDiscount(kind string, value int64, reason string) (checkledger.ManualInput, error) {
	trimmed := strings.TrimSpace(reason)
	if trimmed == "" {
		return checkledger.ManualInput{}, ErrDiscountReasonRequired
	}
	if utf8.RuneCountInString(trimmed) > MaxManualDiscountReasonLength {
		return checkledger.ManualInput{}, fmt.Errorf("%w: reason exceeds %d characters",
			ErrInvalidManualDiscount, MaxManualDiscountReasonLength)
	}
	switch kind {
	case string(discount.KindPercent):
		if value < 1 || value > 100 {
			return checkledger.ManualInput{}, fmt.Errorf("%w: percent value must be between 1 and 100",
				ErrInvalidManualDiscount)
		}
	case string(discount.KindFixed):
		if value <= 0 {
			return checkledger.ManualInput{}, fmt.Errorf("%w: fixed value must be positive",
				ErrInvalidManualDiscount)
		}
	default:
		return checkledger.ManualInput{}, fmt.Errorf("%w: kind must be PERCENT or FIXED",
			ErrInvalidManualDiscount)
	}
	return checkledger.ManualInput{
		Kind:   kind,
		Value:  value,
		Reason: trimmed,
	}, nil
}

type manualDiscountSnapshot struct {
	Kind   string `json:"kind"`
	Value  int64  `json:"value"`
	Reason string `json:"reason"`
}

type manualDiscountAudit struct {
	ServiceSessionID uuid.UUID               `json:"service_session_id"`
	Scope            string                  `json:"scope"`
	TargetID         uuid.UUID               `json:"target_id"`
	Kind             string                  `json:"kind"`
	Value            int64                   `json:"value"`
	Reason           string                  `json:"reason"`
	Previous         *manualDiscountSnapshot `json:"previous"`
}

type setDraftItemDiscountFingerprint struct {
	ServiceSessionID uuid.UUID `json:"service_session_id"`
	DraftItemID      uuid.UUID `json:"draft_item_id"`
	Kind             string    `json:"kind"`
	Value            int64     `json:"value"`
	Reason           string    `json:"reason"`
}

type removeDraftItemDiscountFingerprint struct {
	ServiceSessionID uuid.UUID `json:"service_session_id"`
	DraftItemID      uuid.UUID `json:"draft_item_id"`
}

type setDraftBillDiscountFingerprint struct {
	ServiceSessionID uuid.UUID `json:"service_session_id"`
	Kind             string    `json:"kind"`
	Value            int64     `json:"value"`
	Reason           string    `json:"reason"`
}

type removeDraftBillDiscountFingerprint struct {
	ServiceSessionID uuid.UUID `json:"service_session_id"`
}

// SetDraftItemDiscountHandler sets or replaces a manual discount on one draft item.
type SetDraftItemDiscountHandler struct{ runner *Runner }

// NewSetDraftItemDiscountHandler creates a new SetDraftItemDiscountHandler.
func NewSetDraftItemDiscountHandler(runner *Runner) *SetDraftItemDiscountHandler {
	return &SetDraftItemDiscountHandler{runner: runner}
}

// Handle attaches or replaces a manual line discount and isolates the line
// from composition merges via discount_key = item.id::text.
func (h *SetDraftItemDiscountHandler) Handle(ctx context.Context, actor Actor,
	cmd SetDraftItemDiscountCommand,
) (int, ServiceSessionResponse, error) {
	input, err := ValidateManualDiscount(cmd.Kind, cmd.Value, cmd.Reason)
	if err != nil {
		return 0, ServiceSessionResponse{}, err
	}

	spec := MutationSpec{
		RequestID: cmd.RequestID,
		Operation: OpSetDraftItemDiscount,
		Fingerprint: setDraftItemDiscountFingerprint{
			ServiceSessionID: cmd.ServiceSessionID,
			DraftItemID:      cmd.DraftItemID,
			Kind:             input.Kind,
			Value:            input.Value,
			Reason:           input.Reason,
		},
		Required: []string{CapSalesOperate},
	}

	return ExecuteMutation(ctx, h.runner, actor, spec,
		func(mc MutationContext) (int, ServiceSessionResponse, AuditRecord, error) {
			var zero ServiceSessionResponse
			q := mc.Queries

			draft, err := lockEditableDraft(ctx, q, cmd.ServiceSessionID)
			if err != nil {
				return 0, zero, AuditRecord{}, err
			}
			item, err := lockDraftItem(ctx, q, draft.OrderDraftID, cmd.DraftItemID)
			if err != nil {
				return 0, zero, AuditRecord{}, err
			}

			var previous *manualDiscountSnapshot
			if existing, err := q.GetDraftItemManualDiscount(ctx, item.ID); err == nil {
				previous = &manualDiscountSnapshot{
					Kind:   existing.Kind,
					Value:  existing.Value,
					Reason: existing.Reason,
				}
			} else if !errors.Is(err, sql.ErrNoRows) {
				return 0, zero, AuditRecord{}, fmt.Errorf("load draft item manual discount: %w", err)
			}

			if err := q.SetDraftItemDiscountKey(ctx, sqlc.SetDraftItemDiscountKeyParams{
				ID:          item.ID,
				DiscountKey: item.ID.String(),
			}); err != nil {
				return 0, zero, AuditRecord{}, fmt.Errorf("set draft item discount key: %w", err)
			}
			if err := q.UpsertDraftItemManualDiscount(ctx, sqlc.UpsertDraftItemManualDiscountParams{
				DraftItemID:          item.ID,
				Kind:                 input.Kind,
				Value:                input.Value,
				Reason:               input.Reason,
				StaffIdentityID:      actor.StaffID,
				StaffAccessSessionID: actor.SessionID,
				CreatedAt:            time.Now(),
			}); err != nil {
				return 0, zero, AuditRecord{}, fmt.Errorf("upsert draft item manual discount: %w", err)
			}

			result, err := LoadServiceSession(ctx, q, cmd.ServiceSessionID)
			if err != nil {
				return 0, zero, AuditRecord{}, err
			}
			return 200, result, AuditRecord{
				EventType: EventManualDiscountSet,
				Details: manualDiscountAudit{
					ServiceSessionID: cmd.ServiceSessionID,
					Scope:            string(discount.ScopeItem),
					TargetID:         item.ID,
					Kind:             input.Kind,
					Value:            input.Value,
					Reason:           input.Reason,
					Previous:         previous,
				},
			}, nil
		})
}

// RemoveDraftItemDiscountHandler removes the manual discount from a draft item,
// merging it into an identical undiscounted twin if one exists.
type RemoveDraftItemDiscountHandler struct{ runner *Runner }

// NewRemoveDraftItemDiscountHandler creates a new RemoveDraftItemDiscountHandler.
func NewRemoveDraftItemDiscountHandler(runner *Runner) *RemoveDraftItemDiscountHandler {
	return &RemoveDraftItemDiscountHandler{runner: runner}
}

// Handle clears a draft line's manual discount and discount_key, merging into
// an identical undiscounted line when one exists.
func (h *RemoveDraftItemDiscountHandler) Handle(ctx context.Context, actor Actor,
	cmd RemoveDraftItemDiscountCommand,
) (int, ServiceSessionResponse, error) {
	spec := MutationSpec{
		RequestID: cmd.RequestID,
		Operation: OpRemoveDraftItemDiscount,
		Fingerprint: removeDraftItemDiscountFingerprint{
			ServiceSessionID: cmd.ServiceSessionID,
			DraftItemID:      cmd.DraftItemID,
		},
		Required: []string{CapSalesOperate},
	}

	return ExecuteMutation(ctx, h.runner, actor, spec,
		func(mc MutationContext) (int, ServiceSessionResponse, AuditRecord, error) {
			var zero ServiceSessionResponse
			q := mc.Queries

			draft, err := lockEditableDraft(ctx, q, cmd.ServiceSessionID)
			if err != nil {
				return 0, zero, AuditRecord{}, err
			}
			item, err := lockDraftItem(ctx, q, draft.OrderDraftID, cmd.DraftItemID)
			if err != nil {
				return 0, zero, AuditRecord{}, err
			}

			existing, err := q.GetDraftItemManualDiscount(ctx, item.ID)
			if errors.Is(err, sql.ErrNoRows) {
				result, err := LoadServiceSession(ctx, q, cmd.ServiceSessionID)
				if err != nil {
					return 0, zero, AuditRecord{}, err
				}
				return 200, result, AuditRecord{}, nil
			}
			if err != nil {
				return 0, zero, AuditRecord{}, fmt.Errorf("load draft item manual discount: %w", err)
			}

			if err := q.DeleteDraftItemManualDiscount(ctx, item.ID); err != nil {
				return 0, zero, AuditRecord{}, fmt.Errorf("delete draft item manual discount: %w", err)
			}

			comp := composition{
				SizeID:      item.SizeID,
				Note:        item.PreparationNote,
				ModifierKey: item.ModifierKey,
			}
			twin, err := findDraftItemByCompositionExcluding(ctx, q, draft.OrderDraftID,
				item.MenuItemID, comp, item.ID)
			if err != nil {
				return 0, zero, AuditRecord{}, err
			}
			if twin != nil {
				total := twin.Quantity + item.Quantity
				if err := ValidateQuantity(total); err != nil {
					return 0, zero, AuditRecord{}, err
				}
				if _, err := q.SetDraftItemQuantity(ctx, sqlc.SetDraftItemQuantityParams{
					ID: twin.ID, Quantity: total,
				}); err != nil {
					return 0, zero, AuditRecord{}, fmt.Errorf("merge draft item quantity: %w", err)
				}
				if err := q.DeleteDraftItem(ctx, item.ID); err != nil {
					return 0, zero, AuditRecord{}, fmt.Errorf("delete absorbed draft item: %w", err)
				}
				if err := writeMergeAudit(ctx, q, actor, cmd.ServiceSessionID, draft.OrderDraftID,
					mergeOutcome{
						SurvivingItemID: twin.ID,
						Quantity:        total,
						Merged:          true,
						AbsorbedItemID:  item.ID,
						AbsorbedQty:     item.Quantity,
					}); err != nil {
					return 0, zero, AuditRecord{}, err
				}
			} else if err := q.SetDraftItemDiscountKey(ctx, sqlc.SetDraftItemDiscountKeyParams{
				ID:          item.ID,
				DiscountKey: "",
			}); err != nil {
				return 0, zero, AuditRecord{}, fmt.Errorf("clear draft item discount key: %w", err)
			}

			result, err := LoadServiceSession(ctx, q, cmd.ServiceSessionID)
			if err != nil {
				return 0, zero, AuditRecord{}, err
			}
			return 200, result, AuditRecord{
				EventType: EventManualDiscountRemoved,
				Details: manualDiscountAudit{
					ServiceSessionID: cmd.ServiceSessionID,
					Scope:            string(discount.ScopeItem),
					TargetID:         item.ID,
					Previous: &manualDiscountSnapshot{
						Kind:   existing.Kind,
						Value:  existing.Value,
						Reason: existing.Reason,
					},
				},
			}, nil
		})
}

// SetDraftBillDiscountHandler sets or replaces a bill-level manual discount on
// the editable Order Draft.
type SetDraftBillDiscountHandler struct{ runner *Runner }

// NewSetDraftBillDiscountHandler creates a new SetDraftBillDiscountHandler.
func NewSetDraftBillDiscountHandler(runner *Runner) *SetDraftBillDiscountHandler {
	return &SetDraftBillDiscountHandler{runner: runner}
}

// Handle sets the draft bill discount when the draft has items and does not
// target an existing Check.
func (h *SetDraftBillDiscountHandler) Handle(ctx context.Context, actor Actor,
	cmd SetDraftBillDiscountCommand,
) (int, ServiceSessionResponse, error) {
	input, err := ValidateManualDiscount(cmd.Kind, cmd.Value, cmd.Reason)
	if err != nil {
		return 0, ServiceSessionResponse{}, err
	}

	spec := MutationSpec{
		RequestID: cmd.RequestID,
		Operation: OpSetDraftBillDiscount,
		Fingerprint: setDraftBillDiscountFingerprint{
			ServiceSessionID: cmd.ServiceSessionID,
			Kind:             input.Kind,
			Value:            input.Value,
			Reason:           input.Reason,
		},
		Required: []string{CapSalesOperate},
	}

	return ExecuteMutation(ctx, h.runner, actor, spec,
		func(mc MutationContext) (int, ServiceSessionResponse, AuditRecord, error) {
			var zero ServiceSessionResponse
			q := mc.Queries

			draft, err := lockEditableDraft(ctx, q, cmd.ServiceSessionID)
			if err != nil {
				return 0, zero, AuditRecord{}, err
			}
			hasItems, err := q.HasDraftItems(ctx, draft.OrderDraftID)
			if err != nil {
				return 0, zero, AuditRecord{}, fmt.Errorf("check draft items: %w", err)
			}
			if !hasItems {
				return 0, zero, AuditRecord{}, fmt.Errorf("%w: draft %s", ErrEmptyDraft, draft.OrderDraftID)
			}

			if err := checkDraftBillDiscountTarget(ctx, q, cmd.ServiceSessionID, draft.OrderDraftID, false); err != nil {
				return 0, zero, AuditRecord{}, err
			}

			var previous *manualDiscountSnapshot
			if existing, err := q.GetDraftBillManualDiscount(ctx, draft.OrderDraftID); err == nil {
				previous = &manualDiscountSnapshot{
					Kind:   existing.Kind,
					Value:  existing.Value,
					Reason: existing.Reason,
				}
			} else if !errors.Is(err, sql.ErrNoRows) {
				return 0, zero, AuditRecord{}, fmt.Errorf("load draft bill manual discount: %w", err)
			}

			if err := q.UpsertDraftBillManualDiscount(ctx, sqlc.UpsertDraftBillManualDiscountParams{
				OrderDraftID:         draft.OrderDraftID,
				Kind:                 input.Kind,
				Value:                input.Value,
				Reason:               input.Reason,
				StaffIdentityID:      actor.StaffID,
				StaffAccessSessionID: actor.SessionID,
				CreatedAt:            time.Now(),
			}); err != nil {
				return 0, zero, AuditRecord{}, fmt.Errorf("upsert draft bill manual discount: %w", err)
			}

			result, err := LoadServiceSession(ctx, q, cmd.ServiceSessionID)
			if err != nil {
				return 0, zero, AuditRecord{}, err
			}
			return 200, result, AuditRecord{
				EventType: EventManualDiscountSet,
				Details: manualDiscountAudit{
					ServiceSessionID: cmd.ServiceSessionID,
					Scope:            string(discount.ScopeBill),
					TargetID:         draft.OrderDraftID,
					Kind:             input.Kind,
					Value:            input.Value,
					Reason:           input.Reason,
					Previous:         previous,
				},
			}, nil
		})
}

// RemoveDraftBillDiscountHandler removes the bill-level manual discount from
// the editable Order Draft.
type RemoveDraftBillDiscountHandler struct{ runner *Runner }

// NewRemoveDraftBillDiscountHandler creates a new RemoveDraftBillDiscountHandler.
func NewRemoveDraftBillDiscountHandler(runner *Runner) *RemoveDraftBillDiscountHandler {
	return &RemoveDraftBillDiscountHandler{runner: runner}
}

// Handle deletes the draft bill discount when the draft does not target a
// locked Check.
func (h *RemoveDraftBillDiscountHandler) Handle(ctx context.Context, actor Actor,
	cmd RemoveDraftBillDiscountCommand,
) (int, ServiceSessionResponse, error) {
	spec := MutationSpec{
		RequestID: cmd.RequestID,
		Operation: OpRemoveDraftBillDiscount,
		Fingerprint: removeDraftBillDiscountFingerprint{
			ServiceSessionID: cmd.ServiceSessionID,
		},
		Required: []string{CapSalesOperate},
	}

	return ExecuteMutation(ctx, h.runner, actor, spec,
		func(mc MutationContext) (int, ServiceSessionResponse, AuditRecord, error) {
			var zero ServiceSessionResponse
			q := mc.Queries

			draft, err := lockEditableDraft(ctx, q, cmd.ServiceSessionID)
			if err != nil {
				return 0, zero, AuditRecord{}, err
			}

			if err := checkDraftBillDiscountTarget(ctx, q, cmd.ServiceSessionID, draft.OrderDraftID, true); err != nil {
				return 0, zero, AuditRecord{}, err
			}

			existing, err := q.GetDraftBillManualDiscount(ctx, draft.OrderDraftID)
			if errors.Is(err, sql.ErrNoRows) {
				result, err := LoadServiceSession(ctx, q, cmd.ServiceSessionID)
				if err != nil {
					return 0, zero, AuditRecord{}, err
				}
				return 200, result, AuditRecord{}, nil
			}
			if err != nil {
				return 0, zero, AuditRecord{}, fmt.Errorf("load draft bill manual discount: %w", err)
			}

			if err := q.DeleteDraftBillManualDiscount(ctx, draft.OrderDraftID); err != nil {
				return 0, zero, AuditRecord{}, fmt.Errorf("delete draft bill manual discount: %w", err)
			}

			result, err := LoadServiceSession(ctx, q, cmd.ServiceSessionID)
			if err != nil {
				return 0, zero, AuditRecord{}, err
			}
			return 200, result, AuditRecord{
				EventType: EventManualDiscountRemoved,
				Details: manualDiscountAudit{
					ServiceSessionID: cmd.ServiceSessionID,
					Scope:            string(discount.ScopeBill),
					TargetID:         draft.OrderDraftID,
					Previous: &manualDiscountSnapshot{
						Kind:   existing.Kind,
						Value:  existing.Value,
						Reason: existing.Reason,
					},
				},
			}, nil
		})
}

// checkDraftBillDiscountTarget refuses bill discount mutations when the draft
// targets an existing Check. For clearing, only a locked target is refused.
func checkDraftBillDiscountTarget(ctx context.Context, q *sqlc.Queries,
	sessionID, draftID uuid.UUID, allowUnlocked bool,
) error {
	target, err := q.GetOrderDraftCheckTarget(ctx, draftID)
	if err != nil {
		return fmt.Errorf("load draft check target: %w", err)
	}
	if target != CheckTargetCurrentUnpaid {
		return nil
	}
	existing, err := q.LockCurrentOpenCheck(ctx, sessionID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("lock current open check: %w", err)
	}
	state, err := q.GetCheckDiscountState(ctx, existing.ID)
	if err != nil {
		return fmt.Errorf("read discount state of check %s: %w", existing.ID, err)
	}
	if state.DiscountsLockedAt.Valid {
		return fmt.Errorf("%w: check %s", ErrCheckDiscountsLocked, existing.ID)
	}
	if !allowUnlocked {
		return fmt.Errorf("%w: check %s", ErrDraftDiscountTargetsCheck, existing.ID)
	}
	return nil
}
