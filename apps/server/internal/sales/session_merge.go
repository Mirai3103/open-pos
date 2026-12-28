package sales

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/checkledger"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

// mergeSessionsFingerprint is the idempotency input of Merge Service Sessions:
// the two Session ids, which is everything the command says.
type mergeSessionsFingerprint struct {
	AbsorbedServiceSessionID  uuid.UUID `json:"absorbed_service_session_id"`
	SurvivingServiceSessionID uuid.UUID `json:"surviving_service_session_id"`
}

// sessionMergedAudit is the SERVICE_SESSION_MERGED event's details.
type sessionMergedAudit struct {
	AbsorbedServiceSessionID    uuid.UUID   `json:"absorbed_service_session_id"`
	SurvivingServiceSessionID   uuid.UUID   `json:"surviving_service_session_id"`
	SessionMergeID              uuid.UUID   `json:"session_merge_id"`
	MovedCheckIDs               []uuid.UUID `json:"moved_check_ids"`
	FoldedCheckIDs              []uuid.UUID `json:"folded_check_ids"`
	MovedOrderIDs               []uuid.UUID `json:"moved_order_ids"`
	SurvivingOpenCheckID        *uuid.UUID  `json:"surviving_open_check_id"`
	SurvivingOpenCheckChargeVND int64       `json:"surviving_open_check_charge_vnd"`
}

// MergeServiceSessionsHandler merges two dine-in Service Sessions into one
// bill ("Gộp bàn", ADR-071). The Session in the path is absorbed; the one the
// command names survives.
type MergeServiceSessionsHandler struct{ runner *Runner }

// NewMergeServiceSessionsHandler creates a MergeServiceSessionsHandler.
func NewMergeServiceSessionsHandler(runner *Runner) *MergeServiceSessionsHandler {
	return &MergeServiceSessionsHandler{runner: runner}
}

// Handle executes Merge Service Sessions and returns the surviving Session's
// projection.
func (h *MergeServiceSessionsHandler) Handle(ctx context.Context, actor Actor,
	cmd MergeServiceSessionsCommand,
) (int, ServiceSessionResponse, error) {
	if cmd.ServiceSessionID == cmd.IntoServiceSessionID {
		return 0, ServiceSessionResponse{}, fmt.Errorf(
			"%w: %s", ErrSessionMergeSameSession, cmd.ServiceSessionID)
	}

	spec := MutationSpec{
		RequestID: cmd.RequestID,
		Operation: OpMergeServiceSessions,
		Fingerprint: mergeSessionsFingerprint{
			AbsorbedServiceSessionID:  cmd.ServiceSessionID,
			SurvivingServiceSessionID: cmd.IntoServiceSessionID,
		},
		Required: []string{CapSalesOperate},
	}

	return ExecuteMutation(ctx, h.runner, actor, spec,
		func(mc MutationContext) (int, ServiceSessionResponse, AuditRecord, error) {
			out, audit, err := applySessionMerge(ctx, mc.Queries, actor, cmd)
			if err != nil {
				return 0, ServiceSessionResponse{}, AuditRecord{}, err
			}
			return http.StatusOK, out, audit, nil
		})
}

// applySessionMerge is the Merge Service Sessions mutation body. The order of
// its steps is its lock order (spec §4.5): the open Shift, both Sessions in
// sorted id order, the drafts, then the Checks. Everything that can refuse
// runs before the first write, so a refusal changes nothing.
func applySessionMerge(ctx context.Context, q *sqlc.Queries, actor Actor,
	cmd MergeServiceSessionsCommand,
) (ServiceSessionResponse, AuditRecord, error) {
	var zero ServiceSessionResponse
	absorbedID, survivingID := cmd.ServiceSessionID, cmd.IntoServiceSessionID

	plan, err := lockSessionMerge(ctx, q, absorbedID, survivingID)
	if err != nil {
		return zero, AuditRecord{}, err
	}

	occurredAt, err := q.GetSalesOccurredAt(ctx)
	if err != nil {
		return zero, AuditRecord{}, fmt.Errorf("read occurrence time: %w", err)
	}

	moved, err := reparentSessionWork(ctx, q, plan)
	if err != nil {
		return zero, AuditRecord{}, err
	}
	fold, err := foldOpenChecks(ctx, q, actor, plan, occurredAt)
	if err != nil {
		return zero, AuditRecord{}, err
	}
	if err := moveSessionTables(ctx, q, actor, absorbedID, survivingID); err != nil {
		return zero, AuditRecord{}, err
	}

	mergedNote := MergeOrderNotes(plan.survivor.OrderNote, plan.absorbed.OrderNote)
	if mergedNote != plan.survivor.OrderNote {
		if err := q.UpdateServiceSessionOrderNote(ctx, sqlc.UpdateServiceSessionOrderNoteParams{
			ID:        survivingID,
			OrderNote: mergedNote,
		}); err != nil {
			return zero, AuditRecord{}, fmt.Errorf("update surviving service session order note: %w", err)
		}
		if err := writeOrderNoteAudit(ctx, q, actor, orderNoteSetAudit{
			ServiceSessionID: survivingID,
			Note:             nullStringPtr(mergedNote),
			Previous:         nullStringPtr(plan.survivor.OrderNote),
		}, occurredAt); err != nil {
			return zero, AuditRecord{}, err
		}
	}

	if err := q.MarkServiceSessionMerged(ctx, sqlc.MarkServiceSessionMergedParams{
		ID:            absorbedID,
		IntoSessionID: uuid.NullUUID{UUID: survivingID, Valid: true},
	}); err != nil {
		return zero, AuditRecord{}, fmt.Errorf("mark service session merged: %w", err)
	}
	mergeID, err := q.InsertSessionMerge(ctx, sqlc.InsertSessionMergeParams{
		AbsorbedServiceSessionID:  absorbedID,
		SurvivingServiceSessionID: survivingID,
		AbsorbedServiceNumber:     plan.absorbed.ServiceNumber,
		SalesShiftID:              plan.shiftID,
		ActorStaffIdentityID:      actor.StaffID,
		StaffAccessSessionID:      actor.SessionID,
		OccurredAt:                occurredAt,
		MovedOrderDraftIds:        moved.draftIDs,
		MovedOrderIds:             moved.orderIDs,
		MovedCheckIds:             moved.checkIDs,
		FoldedCheckIds:            fold.foldedIDs,
	})
	if err != nil {
		return zero, AuditRecord{}, fmt.Errorf("insert session merge: %w", err)
	}

	out, err := LoadServiceSession(ctx, q, survivingID)
	if err != nil {
		return zero, AuditRecord{}, err
	}
	return out, AuditRecord{
		EventType: EventServiceSessionMerged,
		Details: sessionMergedAudit{
			AbsorbedServiceSessionID:    absorbedID,
			SurvivingServiceSessionID:   survivingID,
			SessionMergeID:              mergeID,
			MovedCheckIDs:               moved.checkIDs,
			FoldedCheckIDs:              fold.foldedIDs,
			MovedOrderIDs:               moved.orderIDs,
			SurvivingOpenCheckID:        fold.targetID,
			SurvivingOpenCheckChargeVND: fold.targetChargeVND,
		},
	}, nil
}

// sessionMergePlan is what the merge holds locked once every precondition has
// passed.
type sessionMergePlan struct {
	shiftID  uuid.UUID
	absorbed sqlc.LockServiceSessionsForMergeRow
	survivor sqlc.LockServiceSessionsForMergeRow

	// emptyDraftID is the absorbed Session's empty editable draft, if any.
	emptyDraftID uuid.NullUUID
	// absorbedChecks are the absorbed Session's Checks, locked, in ascending
	// (created_at, id) order. Taken before anything moves, so they are the
	// absorbed Session's own.
	absorbedChecks []sqlc.LockSessionChecksForRecoveryRow
	// survivingOpen is the survivor's current open Check, taken before the
	// absorbed Checks join it so that it is the survivor's own. Nil when the
	// survivor's bill is already settled.
	survivingOpen *sqlc.LockCurrentOpenCheckRow
}

// lockSessionMerge takes the locks in spec §4.5's order and applies every
// precondition of spec §4.2 in its order of reporting.
func lockSessionMerge(ctx context.Context, q *sqlc.Queries, absorbedID, survivingID uuid.UUID) (
	sessionMergePlan, error,
) {
	shiftID, err := lockOpenShiftForRecovery(ctx, q)
	if err != nil {
		return sessionMergePlan{}, err
	}
	rows, err := q.LockServiceSessionsForMerge(ctx, []uuid.UUID{absorbedID, survivingID})
	if err != nil {
		return sessionMergePlan{}, fmt.Errorf("lock service sessions: %w", err)
	}
	absorbed, survivor, err := checkMergeSessions(rows, absorbedID, survivingID, shiftID)
	if err != nil {
		return sessionMergePlan{}, err
	}
	plan := sessionMergePlan{shiftID: shiftID, absorbed: absorbed, survivor: survivor}

	// Both Sessions' draft rows are covered by the Session locks above: every
	// draft mutation locks the Session first.
	absorbedDrafts, err := q.ListSessionDraftFacts(ctx, absorbedID)
	if err != nil {
		return sessionMergePlan{}, fmt.Errorf("list absorbed drafts: %w", err)
	}
	plan.emptyDraftID, err = checkAbsorbedDrafts(absorbedDrafts, absorbedID)
	if err != nil {
		return sessionMergePlan{}, err
	}
	survivingDrafts, err := q.ListSessionDraftFacts(ctx, survivingID)
	if err != nil {
		return sessionMergePlan{}, fmt.Errorf("list surviving drafts: %w", err)
	}

	if err := lockAndCheckMergeChecks(ctx, q, &plan, absorbedDrafts, survivingDrafts); err != nil {
		return sessionMergePlan{}, err
	}
	return plan, nil
}

// checkMergeSessions applies, in order, both Sessions exist, both are ACTIVE,
// both are dine-in, and both belong to the open Shift.
func checkMergeSessions(rows []sqlc.LockServiceSessionsForMergeRow,
	absorbedID, survivingID, shiftID uuid.UUID,
) (absorbed, survivor sqlc.LockServiceSessionsForMergeRow, err error) {
	byID := make(map[uuid.UUID]sqlc.LockServiceSessionsForMergeRow, len(rows))
	for _, row := range rows {
		byID[row.ID] = row
	}
	for _, id := range []uuid.UUID{absorbedID, survivingID} {
		if _, ok := byID[id]; !ok {
			return absorbed, survivor, fmt.Errorf("%w: %s", ErrServiceSessionNotFound, id)
		}
	}
	absorbed, survivor = byID[absorbedID], byID[survivingID]
	both := []sqlc.LockServiceSessionsForMergeRow{absorbed, survivor}
	for _, session := range both {
		if session.State != StateActive {
			return absorbed, survivor, fmt.Errorf("%w: %s", ErrServiceSessionClosed, session.ID)
		}
	}
	for _, session := range both {
		if session.ServiceMode != ModeDineIn {
			return absorbed, survivor, fmt.Errorf("%w: %s", ErrSessionMergeDineInOnly, session.ID)
		}
	}
	for _, session := range both {
		if session.SalesShiftID != shiftID {
			return absorbed, survivor, fmt.Errorf(
				"%w: session %s belongs to another shift", ErrOpenShiftRequired, session.ID)
		}
	}
	return absorbed, survivor, nil
}

// checkAbsorbedDrafts refuses an absorbed Session whose editable draft holds
// items, or that holds a committed round without an Order. It returns the
// editable draft when it is empty, so the merge can delete it.
func checkAbsorbedDrafts(drafts []sqlc.ListSessionDraftFactsRow, sessionID uuid.UUID) (
	uuid.NullUUID, error,
) {
	var empty uuid.NullUUID
	for _, draft := range drafts {
		if draft.State != DraftStateEditable {
			continue
		}
		if draft.ItemCount > 0 {
			return uuid.NullUUID{}, fmt.Errorf("%w: %s", ErrSessionMergeDraftPending, sessionID)
		}
		empty = uuid.NullUUID{UUID: draft.ID, Valid: true}
	}
	for _, draft := range drafts {
		if draft.State == DraftStateCommitted && !draft.HasOrder {
			return uuid.NullUUID{}, fmt.Errorf("%w: %s", ErrSessionMergeRoundUnsubmitted, sessionID)
		}
	}
	return empty, nil
}

// lockAndCheckMergeChecks locks the absorbed Session's Checks, then the
// survivor's, and refuses a Session in Phase 08 recovery or an open Check that
// carries a Payment. The Check locks make the Payment count final: a Payment
// that commits first is counted, and one that comes later waits and then finds
// its Check under a merged Session.
func lockAndCheckMergeChecks(ctx context.Context, q *sqlc.Queries, plan *sessionMergePlan,
	absorbedDrafts, survivingDrafts []sqlc.ListSessionDraftFactsRow,
) error {
	absorbedChecks, err := q.LockSessionChecksForRecovery(ctx, plan.absorbed.ID)
	if err != nil {
		return fmt.Errorf("lock absorbed checks: %w", err)
	}
	survivingChecks, err := q.LockSessionChecksForRecovery(ctx, plan.survivor.ID)
	if err != nil {
		return fmt.Errorf("lock surviving checks: %w", err)
	}
	plan.absorbedChecks = absorbedChecks

	sides := []struct {
		session sqlc.LockServiceSessionsForMergeRow
		drafts  []sqlc.ListSessionDraftFactsRow
	}{
		{plan.absorbed, absorbedDrafts},
		{plan.survivor, survivingDrafts},
	}
	for _, side := range sides {
		loaded, err := LoadServiceSession(ctx, q, side.session.ID)
		if err != nil {
			return err
		}
		if inCheckoutRecovery(loaded, side.drafts) {
			return fmt.Errorf("%w: %s", ErrSessionMergeRecoveryPending, side.session.ID)
		}
	}

	var openIDs []uuid.UUID
	for _, check := range slices.Concat(absorbedChecks, survivingChecks) {
		if check.State == CheckStateOpen {
			openIDs = append(openIDs, check.ID)
		}
	}
	if len(openIDs) > 0 {
		payments, err := q.CountValidPaymentsForChecks(ctx, openIDs)
		if err != nil {
			return fmt.Errorf("count payments of open checks: %w", err)
		}
		if payments > 0 {
			return fmt.Errorf("%w: %s into %s", ErrSessionMergeOpenCheckPaid,
				plan.absorbed.ID, plan.survivor.ID)
		}
	}

	open, err := q.LockCurrentOpenCheck(ctx, plan.survivor.ID)
	switch {
	case err == nil:
		plan.survivingOpen = &open
	case !errors.Is(err, sql.ErrNoRows):
		return fmt.Errorf("lock surviving open check: %w", err)
	}
	return nil
}

// inCheckoutRecovery reports Phase 08 recovery: no Order, and either paid
// work awaiting submission or a CANCELLED draft. A CANCELLED draft beside an
// Order is a withdrawn round and blocks nothing (ADR-072).
func inCheckoutRecovery(session ServiceSessionResponse, drafts []sqlc.ListSessionDraftFactsRow) bool {
	if len(session.Orders) > 0 {
		return false
	}
	if session.AwaitingSubmission {
		return true
	}
	return slices.ContainsFunc(drafts, func(d sqlc.ListSessionDraftFactsRow) bool {
		return d.State == DraftStateCancelled
	})
}

// movedSessionWork is what changed Session: the ids the Session Merge record
// keeps.
type movedSessionWork struct {
	draftIDs []uuid.UUID
	orderIDs []uuid.UUID
	checkIDs []uuid.UUID
}

// reparentSessionWork deletes the absorbed Session's empty editable draft,
// then repoints its drafts, Orders and Checks at the survivor. Nothing but
// service_session_id is rewritten.
func reparentSessionWork(ctx context.Context, q *sqlc.Queries, plan sessionMergePlan) (
	movedSessionWork, error,
) {
	if plan.emptyDraftID.Valid {
		if err := q.DeleteEmptyOrderDraft(ctx, plan.emptyDraftID.UUID); err != nil {
			return movedSessionWork{}, fmt.Errorf("delete empty order draft: %w", err)
		}
	}
	from, to := plan.absorbed.ID, plan.survivor.ID

	draftIDs, err := q.ReparentSessionDrafts(ctx, sqlc.ReparentSessionDraftsParams{
		FromSessionID: from, ToSessionID: to})
	if err != nil {
		return movedSessionWork{}, fmt.Errorf("reparent order drafts: %w", err)
	}
	orderIDs, err := q.ReparentSessionOrders(ctx, sqlc.ReparentSessionOrdersParams{
		FromSessionID: from, ToSessionID: to})
	if err != nil {
		return movedSessionWork{}, fmt.Errorf("reparent orders: %w", err)
	}
	checkIDs, err := q.ReparentSessionChecks(ctx, sqlc.ReparentSessionChecksParams{
		FromSessionID: from, ToSessionID: to})
	if err != nil {
		return movedSessionWork{}, fmt.Errorf("reparent checks: %w", err)
	}
	return movedSessionWork{
		draftIDs: SortedUUIDs(draftIDs),
		orderIDs: SortedUUIDs(orderIDs),
		checkIDs: SortedUUIDs(checkIDs),
	}, nil
}

// checkFold is the outcome of folding the absorbed open Checks: the Check that
// stays open, its charge, and the Checks that were folded into it.
type checkFold struct {
	targetID        *uuid.UUID
	targetChargeVND int64
	foldedIDs       []uuid.UUID
}

// foldOpenChecks folds every absorbed OPEN Check into one open Check. The
// target is the survivor's own open Check; a survivor whose bill is settled
// has none, so the absorbed Session's most recent open Check stays open
// instead. Each folded Check hands over its Charge Allocations and live Charge
// Adjustments and its stored (net) charge, and becomes MERGED, exactly as 5C's
// Check merge leaves one. If any of these Checks has locked discounts, all of
// them move unchanged and the target is locked; otherwise the target is
// recalculated.
func foldOpenChecks(ctx context.Context, q *sqlc.Queries, actor Actor, plan sessionMergePlan,
	at time.Time,
) (checkFold, error) {
	fold := checkFold{foldedIDs: make([]uuid.UUID, 0)}
	var absorbedOpen []sqlc.LockSessionChecksForRecoveryRow
	for _, check := range plan.absorbedChecks {
		if check.State == CheckStateOpen {
			absorbedOpen = append(absorbedOpen, check)
		}
	}

	switch {
	case plan.survivingOpen != nil:
		id := plan.survivingOpen.ID
		fold.targetID, fold.targetChargeVND = &id, plan.survivingOpen.ChargeVnd
	case len(absorbedOpen) > 0:
		last := absorbedOpen[len(absorbedOpen)-1]
		fold.targetID, fold.targetChargeVND = &last.ID, last.ChargeVnd
		absorbedOpen = absorbedOpen[:len(absorbedOpen)-1]
	default:
		return fold, nil
	}

	if len(absorbedOpen) == 0 {
		return fold, nil
	}

	target, err := checkledger.Open(ctx, q, *fold.targetID)
	if err != nil {
		return checkFold{}, err
	}
	sources := make([]*checkledger.Check, len(absorbedOpen))
	involved := make([]uuid.UUID, 0, len(absorbedOpen)+1)
	involved = append(involved, *fold.targetID)
	for i, check := range absorbedOpen {
		sources[i], err = checkledger.Open(ctx, q, check.ID)
		if err != nil {
			return checkFold{}, err
		}
		involved = append(involved, check.ID)
	}

	locked := target.DiscountsLocked() ||
		slices.ContainsFunc(sources, (*checkledger.Check).DiscountsLocked)
	if !locked {
		if err := target.AbsorbBillDiscounts(ctx, sources...); err != nil {
			return checkFold{}, err
		}
		for _, check := range append([]*checkledger.Check{target}, sources...) {
			if err := check.Unprice(ctx); err != nil {
				return checkFold{}, err
			}
		}
	}
	if err := q.TakeEarliestDiscountEvaluatedAt(ctx, sqlc.TakeEarliestDiscountEvaluatedAtParams{
		ID: *fold.targetID, SourceIds: involved,
	}); err != nil {
		return checkFold{}, fmt.Errorf("take earliest opening time: %w", err)
	}

	for _, source := range sources {
		if err := foldCheck(ctx, q, source.ID(), *fold.targetID); err != nil {
			return checkFold{}, err
		}
		if locked {
			if err := target.TakeDiscounts(ctx, source, at); err != nil {
				return checkFold{}, err
			}
		}
		fold.foldedIDs = append(fold.foldedIDs, source.ID())
	}
	if err := target.Reprice(ctx); err != nil {
		return checkFold{}, err
	}
	if err := target.SettleIfCovered(ctx, ledgerEvidence(actor, plan.shiftID, at)); err != nil {
		return checkFold{}, err
	}
	fold.targetChargeVND = target.Financials().ChargeVND
	fold.foldedIDs = SortedUUIDs(fold.foldedIDs)
	return fold, nil
}

// foldCheck moves one absorbed Check's allocations and live adjustments onto
// the target and marks it MERGED. The Sessions' Committed Items are disjoint,
// so no allocation combines with another.
func foldCheck(ctx context.Context, q *sqlc.Queries, checkID, targetID uuid.UUID) error {
	allocations, err := q.ListCheckAllocationQuantities(ctx, checkID)
	if err != nil {
		return fmt.Errorf("list allocations of check %s: %w", checkID, err)
	}
	if len(allocations) > 0 {
		ids := make([]uuid.UUID, len(allocations))
		for i, allocation := range allocations {
			ids[i] = allocation.ID
		}
		if err := q.MoveAllocationsToCheck(ctx, sqlc.MoveAllocationsToCheckParams{
			CheckID: targetID, Ids: ids,
		}); err != nil {
			return fmt.Errorf("move allocations of check %s: %w", checkID, err)
		}
	}
	if err := q.RepointLiveChargeAdjustments(ctx, sqlc.RepointLiveChargeAdjustmentsParams{
		FromCheckID: checkID, ToCheckID: targetID,
	}); err != nil {
		return fmt.Errorf("repoint charge adjustments of check %s: %w", checkID, err)
	}
	if err := q.MarkCheckMerged(ctx, sqlc.MarkCheckMergedParams{
		ID:                checkID,
		MergedIntoCheckID: uuid.NullUUID{UUID: targetID, Valid: true},
	}); err != nil {
		return fmt.Errorf("mark check %s merged: %w", checkID, err)
	}
	return nil
}

// moveSessionTables releases every Table the absorbed Session holds and
// assigns to the survivor those it does not already hold, with sequences
// continuing. A Table may carry several Sessions, so the two may share one.
// Availability is not rechecked: the Tables are already occupied by this
// party.
func moveSessionTables(ctx context.Context, q *sqlc.Queries, actor Actor,
	absorbedID, survivingID uuid.UUID,
) error {
	absorbedHeld, err := q.LockCurrentTableAssignments(ctx, absorbedID)
	if err != nil {
		return fmt.Errorf("lock absorbed table assignments: %w", err)
	}
	survivingHeld, err := q.LockCurrentTableAssignments(ctx, survivingID)
	if err != nil {
		return fmt.Errorf("lock surviving table assignments: %w", err)
	}

	held := make(map[uuid.UUID]struct{}, len(survivingHeld))
	for _, row := range survivingHeld {
		held[row.TableID] = struct{}{}
	}
	var toAdd []uuid.UUID
	for _, row := range absorbedHeld {
		if _, ok := held[row.TableID]; !ok {
			toAdd = append(toAdd, row.TableID)
		}
	}

	if err := releaseTableAssignments(ctx, q, actor, absorbedID, absorbedHeld); err != nil {
		return err
	}
	if len(toAdd) == 0 {
		return nil
	}
	startSequence, err := nextAssignmentSequence(ctx, q, survivingID)
	if err != nil {
		return err
	}
	added, err := assignTables(ctx, q, actor, survivingID, toAdd, startSequence)
	if err != nil {
		return err
	}
	return writeAssignmentAudits(ctx, q, actor, EventTableAssignmentCreated, added)
}
