package sales

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/checkledger"
	"github.com/Mirai3103/open-pos/apps/server/internal/discount"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

type setCheckDiscountFingerprint struct {
	CheckID     uuid.UUID `json:"check_id"`
	Kind        string    `json:"kind"`
	Value       int64     `json:"value"`
	Reason      string    `json:"reason"`
	ConfirmZero bool      `json:"confirm_zero,omitempty"`
}

type removeCheckDiscountFingerprint struct {
	CheckID uuid.UUID `json:"check_id"`
}

type setCommittedItemDiscountFingerprint struct {
	ServiceSessionID uuid.UUID `json:"service_session_id"`
	CommittedItemID  uuid.UUID `json:"committed_item_id"`
	Kind             string    `json:"kind"`
	Value            int64     `json:"value"`
	Reason           string    `json:"reason"`
	ConfirmZero      bool      `json:"confirm_zero,omitempty"`
}

type removeCommittedItemDiscountFingerprint struct {
	ServiceSessionID uuid.UUID `json:"service_session_id"`
	CommittedItemID  uuid.UUID `json:"committed_item_id"`
}

// SetCheckDiscountHandler sets or replaces a manual bill discount on an unpaid Check.
type SetCheckDiscountHandler struct{ runner *Runner }

// NewSetCheckDiscountHandler creates a new SetCheckDiscountHandler.
func NewSetCheckDiscountHandler(runner *Runner) *SetCheckDiscountHandler {
	return &SetCheckDiscountHandler{runner: runner}
}

// Handle attaches or replaces the manual bill discount of an unlocked Check,
// enforces pending-draft and confirm_zero guards, and settles the Check if it
// reaches zero.
func (h *SetCheckDiscountHandler) Handle(ctx context.Context, actor Actor,
	cmd SetCheckDiscountCommand,
) (int, ServiceSessionResponse, error) {
	input, err := ValidateManualDiscount(cmd.Kind, cmd.Value, cmd.Reason)
	if err != nil {
		return 0, ServiceSessionResponse{}, err
	}

	spec := MutationSpec{
		RequestID: cmd.RequestID,
		Operation: OpSetCheckDiscount,
		Fingerprint: setCheckDiscountFingerprint{
			CheckID:     cmd.CheckID,
			Kind:        input.Kind,
			Value:       input.Value,
			Reason:      input.Reason,
			ConfirmZero: cmd.ConfirmZero,
		},
		Required: []string{CapSalesOperate},
	}

	return ExecuteMutation(ctx, h.runner, actor, spec,
		func(mc MutationContext) (int, ServiceSessionResponse, AuditRecord, error) {
			var zero ServiceSessionResponse
			q := mc.Queries

			locks, err := lockCheckSessionShift(ctx, q, cmd.CheckID)
			if err != nil {
				return 0, zero, AuditRecord{}, err
			}
			check, err := openUnlockedCheck(ctx, q, locks.check.ID, locks.check.State, locks.session.State, locks.shiftID)
			if err != nil {
				return 0, zero, AuditRecord{}, err
			}

			existing, err := q.ListCheckManualDiscounts(ctx, check.ID())
			if err != nil {
				return 0, zero, AuditRecord{}, fmt.Errorf("load check manual discounts: %w", err)
			}
			previous := manualBillDiscountSnapshot(existing)

			ev := ledgerEvidence(actor, locks.shiftID, time.Now())
			if err := check.SetBillDiscount(ctx, input, ev); err != nil {
				return 0, zero, AuditRecord{}, err
			}
			if err := enforceZeroCheckGuards(ctx, q, locks.session.ID, cmd.ConfirmZero, check); err != nil {
				return 0, zero, AuditRecord{}, err
			}
			if err := check.SettleIfCovered(ctx, ev); err != nil {
				return 0, zero, AuditRecord{}, err
			}

			result, err := LoadServiceSession(ctx, q, locks.session.ID)
			if err != nil {
				return 0, zero, AuditRecord{}, err
			}
			return 200, result, AuditRecord{
				EventType: EventManualDiscountSet,
				Details: manualDiscountAudit{
					ServiceSessionID: locks.session.ID,
					Scope:            string(discount.ScopeBill),
					TargetID:         check.ID(),
					Kind:             input.Kind,
					Value:            input.Value,
					Reason:           input.Reason,
					Previous:         previous,
				},
			}, nil
		})
}

// RemoveCheckDiscountHandler removes the manual bill discount from an unpaid Check.
type RemoveCheckDiscountHandler struct{ runner *Runner }

// NewRemoveCheckDiscountHandler creates a new RemoveCheckDiscountHandler.
func NewRemoveCheckDiscountHandler(runner *Runner) *RemoveCheckDiscountHandler {
	return &RemoveCheckDiscountHandler{runner: runner}
}

// Handle deletes every manual bill discount row on an unlocked Check and reprices it.
func (h *RemoveCheckDiscountHandler) Handle(ctx context.Context, actor Actor,
	cmd RemoveCheckDiscountCommand,
) (int, ServiceSessionResponse, error) {
	spec := MutationSpec{
		RequestID: cmd.RequestID,
		Operation: OpRemoveCheckDiscount,
		Fingerprint: removeCheckDiscountFingerprint{
			CheckID: cmd.CheckID,
		},
		Required: []string{CapSalesOperate},
	}

	return ExecuteMutation(ctx, h.runner, actor, spec,
		func(mc MutationContext) (int, ServiceSessionResponse, AuditRecord, error) {
			var zero ServiceSessionResponse
			q := mc.Queries

			locks, err := lockCheckSessionShift(ctx, q, cmd.CheckID)
			if err != nil {
				return 0, zero, AuditRecord{}, err
			}
			check, err := openUnlockedCheck(ctx, q, locks.check.ID, locks.check.State, locks.session.State, locks.shiftID)
			if err != nil {
				return 0, zero, AuditRecord{}, err
			}

			existing, err := q.ListCheckManualDiscounts(ctx, check.ID())
			if err != nil {
				return 0, zero, AuditRecord{}, fmt.Errorf("load check manual discounts: %w", err)
			}
			if len(existing) == 0 {
				result, err := LoadServiceSession(ctx, q, locks.session.ID)
				if err != nil {
					return 0, zero, AuditRecord{}, err
				}
				return 200, result, AuditRecord{}, nil
			}
			previous := manualBillDiscountSnapshot(existing)

			ev := ledgerEvidence(actor, locks.shiftID, time.Now())
			if err := check.ClearBillDiscount(ctx); err != nil {
				return 0, zero, AuditRecord{}, err
			}
			if err := check.SettleIfCovered(ctx, ev); err != nil {
				return 0, zero, AuditRecord{}, err
			}

			result, err := LoadServiceSession(ctx, q, locks.session.ID)
			if err != nil {
				return 0, zero, AuditRecord{}, err
			}
			return 200, result, AuditRecord{
				EventType: EventManualDiscountRemoved,
				Details: manualDiscountAudit{
					ServiceSessionID: locks.session.ID,
					Scope:            string(discount.ScopeBill),
					TargetID:         check.ID(),
					Previous:         previous,
				},
			}, nil
		})
}

// SetCommittedItemDiscountHandler sets or replaces a manual line discount on a
// Committed Item across every live Check holding an allocation of it.
type SetCommittedItemDiscountHandler struct{ runner *Runner }

// NewSetCommittedItemDiscountHandler creates a new SetCommittedItemDiscountHandler.
func NewSetCommittedItemDiscountHandler(runner *Runner) *SetCommittedItemDiscountHandler {
	return &SetCommittedItemDiscountHandler{runner: runner}
}

// Handle locks all live Checks holding the Committed Item, verifies none are
// locked or settled, updates the shared line discount, and reprices every Check
// atomically in the same transaction.
func (h *SetCommittedItemDiscountHandler) Handle(ctx context.Context, actor Actor,
	cmd SetCommittedItemDiscountCommand,
) (int, ServiceSessionResponse, error) {
	input, err := ValidateManualDiscount(cmd.Kind, cmd.Value, cmd.Reason)
	if err != nil {
		return 0, ServiceSessionResponse{}, err
	}

	spec := MutationSpec{
		RequestID: cmd.RequestID,
		Operation: OpSetCommittedItemDiscount,
		Fingerprint: setCommittedItemDiscountFingerprint{
			ServiceSessionID: cmd.ServiceSessionID,
			CommittedItemID:  cmd.CommittedItemID,
			Kind:             input.Kind,
			Value:            input.Value,
			Reason:           input.Reason,
			ConfirmZero:      cmd.ConfirmZero,
		},
		Required: []string{CapSalesOperate},
	}

	return ExecuteMutation(ctx, h.runner, actor, spec,
		func(mc MutationContext) (int, ServiceSessionResponse, AuditRecord, error) {
			var zero ServiceSessionResponse
			q := mc.Queries

			checks, shiftID, err := lockUnlockedChecksForCommittedItem(ctx, q, cmd.ServiceSessionID, cmd.CommittedItemID)
			if err != nil {
				return 0, zero, AuditRecord{}, err
			}

			existing, err := q.ListLineManualDiscountsByCommittedItemIDs(ctx, []uuid.UUID{cmd.CommittedItemID})
			if err != nil {
				return 0, zero, AuditRecord{}, fmt.Errorf("load committed item manual discount: %w", err)
			}
			var previous *manualDiscountSnapshot
			if len(existing) > 0 {
				previous = &manualDiscountSnapshot{
					Kind:   existing[0].Kind,
					Value:  existing[0].Value,
					Reason: existing[0].Reason,
				}
			}

			ev := ledgerEvidence(actor, shiftID, time.Now())
			if err := checks[0].SetLineDiscount(ctx, cmd.CommittedItemID, input, ev); err != nil {
				return 0, zero, AuditRecord{}, err
			}
			for i := 1; i < len(checks); i++ {
				if err := checks[i].Reprice(ctx); err != nil {
					return 0, zero, AuditRecord{}, err
				}
			}
			if err := enforceZeroCheckGuards(ctx, q, cmd.ServiceSessionID, cmd.ConfirmZero, checks...); err != nil {
				return 0, zero, AuditRecord{}, err
			}
			for _, check := range checks {
				if err := check.SettleIfCovered(ctx, ev); err != nil {
					return 0, zero, AuditRecord{}, err
				}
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
					TargetID:         cmd.CommittedItemID,
					Kind:             input.Kind,
					Value:            input.Value,
					Reason:           input.Reason,
					Previous:         previous,
				},
			}, nil
		})
}

// RemoveCommittedItemDiscountHandler removes the manual line discount from a
// Committed Item across every live Check holding an allocation of it.
type RemoveCommittedItemDiscountHandler struct{ runner *Runner }

// NewRemoveCommittedItemDiscountHandler creates a new RemoveCommittedItemDiscountHandler.
func NewRemoveCommittedItemDiscountHandler(runner *Runner) *RemoveCommittedItemDiscountHandler {
	return &RemoveCommittedItemDiscountHandler{runner: runner}
}

// Handle locks all live Checks holding the Committed Item, verifies none are
// locked or settled, removes the shared line discount, and reprices every Check.
func (h *RemoveCommittedItemDiscountHandler) Handle(ctx context.Context, actor Actor,
	cmd RemoveCommittedItemDiscountCommand,
) (int, ServiceSessionResponse, error) {
	spec := MutationSpec{
		RequestID: cmd.RequestID,
		Operation: OpRemoveCommittedItemDiscount,
		Fingerprint: removeCommittedItemDiscountFingerprint{
			ServiceSessionID: cmd.ServiceSessionID,
			CommittedItemID:  cmd.CommittedItemID,
		},
		Required: []string{CapSalesOperate},
	}

	return ExecuteMutation(ctx, h.runner, actor, spec,
		func(mc MutationContext) (int, ServiceSessionResponse, AuditRecord, error) {
			var zero ServiceSessionResponse
			q := mc.Queries

			checks, shiftID, err := lockUnlockedChecksForCommittedItem(ctx, q, cmd.ServiceSessionID, cmd.CommittedItemID)
			if err != nil {
				return 0, zero, AuditRecord{}, err
			}

			existing, err := q.ListLineManualDiscountsByCommittedItemIDs(ctx, []uuid.UUID{cmd.CommittedItemID})
			if err != nil {
				return 0, zero, AuditRecord{}, fmt.Errorf("load committed item manual discount: %w", err)
			}
			if len(existing) == 0 {
				result, err := LoadServiceSession(ctx, q, cmd.ServiceSessionID)
				if err != nil {
					return 0, zero, AuditRecord{}, err
				}
				return 200, result, AuditRecord{}, nil
			}
			previous := &manualDiscountSnapshot{
				Kind:   existing[0].Kind,
				Value:  existing[0].Value,
				Reason: existing[0].Reason,
			}

			ev := ledgerEvidence(actor, shiftID, time.Now())
			if err := checks[0].ClearLineDiscount(ctx, cmd.CommittedItemID); err != nil {
				return 0, zero, AuditRecord{}, err
			}
			for i := 1; i < len(checks); i++ {
				if err := checks[i].Reprice(ctx); err != nil {
					return 0, zero, AuditRecord{}, err
				}
			}
			for _, check := range checks {
				if err := check.SettleIfCovered(ctx, ev); err != nil {
					return 0, zero, AuditRecord{}, err
				}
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
					TargetID:         cmd.CommittedItemID,
					Previous:         previous,
				},
			}, nil
		})
}

// openUnlockedCheck enforces Session ACTIVE, open Shift, and unlocked OPEN Check
// before returning the opened ledger handle.
func openUnlockedCheck(ctx context.Context, q *sqlc.Queries,
	checkID uuid.UUID, checkState, sessionState string, shiftID uuid.UUID,
) (*checkledger.Check, error) {
	if sessionState != StateActive {
		return nil, fmt.Errorf("%w: check %s", ErrServiceSessionClosed, checkID)
	}
	if shiftID == uuid.Nil {
		return nil, fmt.Errorf("%w: check %s", ErrOpenShiftRequired, checkID)
	}
	if checkState == CheckStateSettled {
		return nil, fmt.Errorf("%w: check %s", ErrCheckDiscountsLocked, checkID)
	}
	if checkState != CheckStateOpen {
		return nil, fmt.Errorf("%w: check %s is %s", ErrCheckNotOpen, checkID, checkState)
	}
	check, err := checkledger.Open(ctx, q, checkID)
	if err != nil {
		return nil, err
	}
	if check.DiscountsLocked() {
		return nil, fmt.Errorf("%w: check %s", ErrCheckDiscountsLocked, checkID)
	}
	return check, nil
}

// lockUnlockedChecksForCommittedItem finds every live Check holding
// committedItemID in sessionID, locks all Checks in deterministic ID order
// followed by Session and open Shift, verifies the set did not change under a
// concurrent split/merge, and opens every Check while refusing the whole
// command if even one is locked or settled.
func lockUnlockedChecksForCommittedItem(ctx context.Context, q *sqlc.Queries,
	sessionID, committedItemID uuid.UUID,
) ([]*checkledger.Check, uuid.UUID, error) {
	checkIDs, err := q.ListLiveCheckIDsByCommittedItem(ctx, sqlc.ListLiveCheckIDsByCommittedItemParams{
		CommittedItemID:  committedItemID,
		ServiceSessionID: sessionID,
	})
	if err != nil {
		return nil, uuid.Nil, fmt.Errorf("list checks for committed item %s: %w", committedItemID, err)
	}
	if len(checkIDs) == 0 {
		return nil, uuid.Nil, fmt.Errorf("%w: committed item %s in session %s",
			ErrCheckNotFound, committedItemID, sessionID)
	}

	rows, err := q.LockChecksForRestructuring(ctx, checkIDs)
	if err != nil {
		return nil, uuid.Nil, fmt.Errorf("lock checks for committed item %s: %w", committedItemID, err)
	}
	byID := make(map[uuid.UUID]sqlc.LockChecksForRestructuringRow, len(rows))
	for _, row := range rows {
		if row.ServiceSessionID != sessionID {
			return nil, uuid.Nil, fmt.Errorf("%w: %s and %s",
				ErrChecksDifferentSession, sessionID, row.ServiceSessionID)
		}
		byID[row.ID] = row
	}
	for _, id := range checkIDs {
		if _, ok := byID[id]; !ok {
			return nil, uuid.Nil, fmt.Errorf("%w: check %s", ErrCheckNotFound, id)
		}
	}

	session, shiftID, err := lockSessionThenShift(ctx, q, sessionID)
	if err != nil {
		return nil, uuid.Nil, err
	}

	currentIDs, err := q.ListLiveCheckIDsByCommittedItem(ctx, sqlc.ListLiveCheckIDsByCommittedItemParams{
		CommittedItemID:  committedItemID,
		ServiceSessionID: sessionID,
	})
	if err != nil {
		return nil, uuid.Nil, fmt.Errorf("re-read checks for committed item %s: %w", committedItemID, err)
	}
	if !slices.Equal(checkIDs, currentIDs) {
		return nil, uuid.Nil, fmt.Errorf("%w: checks holding committed item %s changed concurrently",
			ErrChargeAdjustmentConflict, committedItemID)
	}

	checks := make([]*checkledger.Check, 0, len(rows))
	for _, row := range rows {
		check, err := openUnlockedCheck(ctx, q, row.ID, row.State, session.State, shiftID)
		if err != nil {
			return nil, uuid.Nil, err
		}
		checks = append(checks, check)
	}
	return checks, shiftID, nil
}

// enforceZeroCheckGuards refuses a manual discount that brings a Check to 0
// when an order draft with items targets it (even if confirmZero is true), or
// when confirmZero is false. Every Check is tried against the draft first, so
// that nobody confirms a discount that is then refused.
func enforceZeroCheckGuards(ctx context.Context, q *sqlc.Queries,
	sessionID uuid.UUID, confirmZero bool, checks ...*checkledger.Check,
) error {
	var zeroed []uuid.UUID
	for _, check := range checks {
		if check.Financials().ChargeVND != 0 {
			continue
		}
		targeted, err := draftTargetsCheck(ctx, q, sessionID, check.ID())
		if err != nil {
			return err
		}
		if targeted {
			return fmt.Errorf("%w: check %s", ErrDiscountWouldClosePendingBill, check.ID())
		}
		zeroed = append(zeroed, check.ID())
	}
	if len(zeroed) > 0 && !confirmZero {
		return fmt.Errorf("%w: check %s", ErrDiscountZeroUnconfirmed, zeroed[0])
	}
	return nil
}

// draftTargetsCheck reports whether the Session's editable Order Draft holds at
// least one item and would commit onto checkID (matching LockCurrentOpenCheck).
// The caller holds exclusive locks on the Check and Session.
func draftTargetsCheck(ctx context.Context, q *sqlc.Queries,
	sessionID, checkID uuid.UUID,
) (bool, error) {
	drafts, err := q.ListEditableDraftsBySessionIDs(ctx, []uuid.UUID{sessionID})
	if err != nil {
		return false, fmt.Errorf("load editable draft for session %s: %w", sessionID, err)
	}
	if len(drafts) == 0 {
		return false, nil
	}
	draft := drafts[0]
	if draft.CheckTarget != CheckTargetCurrentUnpaid {
		return false, nil
	}
	hasItems, err := q.HasDraftItems(ctx, draft.ID)
	if err != nil {
		return false, fmt.Errorf("check draft items for draft %s: %w", draft.ID, err)
	}
	if !hasItems {
		return false, nil
	}
	checks, err := q.ListChecksBySessionIDs(ctx, []uuid.UUID{sessionID})
	if err != nil {
		return false, fmt.Errorf("list checks for session %s: %w", sessionID, err)
	}
	// ListChecksBySessionIDs orders created_at ASC, id ASC; the last OPEN Check
	// matches LockCurrentOpenCheck (created_at DESC, id DESC LIMIT 1).
	var defaultOpenCheckID uuid.UUID
	for _, c := range checks {
		if c.State == CheckStateOpen {
			defaultOpenCheckID = c.ID
		}
	}
	return defaultOpenCheckID == checkID, nil
}

func manualBillDiscountResponse(rows []sqlc.ListCheckManualDiscountsByCheckIDsRow) *ManualDiscountResponse {
	entries := make([]manualDiscountSnapshot, len(rows))
	for i, r := range rows {
		entries[i] = manualDiscountSnapshot{Kind: r.Kind, Value: r.Value, Reason: r.Reason}
	}
	combined := combineBillDiscounts(entries)
	if combined == nil {
		return nil
	}
	return &ManualDiscountResponse{Kind: combined.Kind, Value: combined.Value, Reason: combined.Reason}
}

func manualBillDiscountSnapshot(rows []sqlc.ListCheckManualDiscountsRow) *manualDiscountSnapshot {
	entries := make([]manualDiscountSnapshot, len(rows))
	for i, r := range rows {
		entries[i] = manualDiscountSnapshot{Kind: r.Kind, Value: r.Value, Reason: r.Reason}
	}
	return combineBillDiscounts(entries)
}

// combineBillDiscounts presents a Check's bill discount rows as one setting: the
// sum when all are FIXED, else the first. The first row's reason stands for all.
func combineBillDiscounts(rows []manualDiscountSnapshot) *manualDiscountSnapshot {
	if len(rows) == 0 {
		return nil
	}
	combined := rows[0]
	var sum int64
	for _, r := range rows {
		if r.Kind != string(discount.KindFixed) {
			return &combined
		}
		sum += r.Value
	}
	combined.Value = sum
	return &combined
}
