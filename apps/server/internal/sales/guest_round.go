package sales

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

// GuestRoundItemInput is one configured line item from a confirmed guest
// table-order round.
type GuestRoundItemInput struct {
	MenuItemID        uuid.UUID
	SizeID            *uuid.UUID
	ModifierOptionIDs []uuid.UUID
	Quantity          int
	PreparationNote   string
}

// AcceptGuestRoundInput specifies how a guest order round attaches to a Table's
// dine-in Service Session.
type AcceptGuestRoundInput struct {
	TableID                uuid.UUID
	TargetServiceSessionID *uuid.UUID
	CreateNewSession       bool
	Items                  []GuestRoundItemInput
	// SubmittedAt is when the guest sent the round. Promotions judge it, not the
	// moment staff accept it.
	SubmittedAt time.Time
}

// AcceptGuestRoundResult reports the Sales records produced by accepting one
// guest order round.
type AcceptGuestRoundResult struct {
	ServiceSessionID uuid.UUID
	OrderID          uuid.UUID
	CheckID          uuid.UUID
	CreatedSession   bool
}

// ErrAmbiguousTableSession is returned when a Table carries two or more active
// Service Sessions and the caller neither selected a target Session nor asked
// to open a new one.
var ErrAmbiguousTableSession = errors.New("table has multiple open service sessions")

// AcceptGuestOrderRound executes a confirmed guest order round inside the
// caller-provided transaction q: it opens or attaches to a dine-in Service
// Session on in.TableID, validates and adds every item through the live catalog
// rules, commits the draft into a Check, submits an Order and Preparation Units
// to KDS, and publishes PreparationUnitsCreated on s.Runner.Hooks() so
// downstream extensions (such as inventory consumption) fire identically to POS
// orders.
func (s *Slices) AcceptGuestOrderRound(ctx context.Context, q *sqlc.Queries, actor Actor,
	in AcceptGuestRoundInput,
) (AcceptGuestRoundResult, error) {
	var zero AcceptGuestRoundResult
	if len(in.Items) == 0 {
		return zero, ErrEmptyDraft
	}

	shiftID, err := lockOpenSalesShiftForStart(ctx, q)
	if err != nil {
		return zero, err
	}

	openSessions, err := q.ListOpenServiceSessionIDsForTable(ctx, in.TableID)
	if err != nil {
		return zero, fmt.Errorf("list open service sessions for table: %w", err)
	}

	sessionID, createdSession, err := resolveGuestRoundSession(ctx, s.Runner, q, shiftID, actor,
		in, openSessions)
	if err != nil {
		return zero, err
	}

	draftID, err := ensureEmptyEditableDraft(ctx, q, shiftID, actor, sessionID)
	if err != nil {
		return zero, err
	}

	for _, item := range in.Items {
		if err := addGuestRoundItem(ctx, q, draftID, item); err != nil {
			return zero, err
		}
	}

	var eligibleAt *time.Time
	if !in.SubmittedAt.IsZero() {
		eligibleAt = &in.SubmittedAt
	}
	commitDetails, err := commitOrderDraftCore(ctx, q, actor, sessionID, eligibleAt, false)
	if err != nil {
		return zero, err
	}
	if err := writeSalesAudit(ctx, q, actor, time.Now(),
		EventOrderDraftCommitted, commitDetails); err != nil {
		return zero, err
	}

	sub, err := submitOrderCore(ctx, q, s.Runner.Hooks(), actor, sessionID)
	if err != nil {
		return zero, err
	}
	if err := writeSalesAudit(ctx, q, actor, sub.occurredAt,
		EventOrderSubmitted, sub.auditDetails(sessionID)); err != nil {
		return zero, err
	}

	return AcceptGuestRoundResult{
		ServiceSessionID: sessionID,
		OrderID:          sub.orderID,
		CheckID:          commitDetails.CheckID,
		CreatedSession:   createdSession,
	}, nil
}

// resolveGuestRoundSession picks the target dine-in Service Session on
// in.TableID or opens a new one following StartDineInSessionHandler's exact
// validation, service-number allocation, assignment, and audit rules.
func resolveGuestRoundSession(ctx context.Context, r *Runner, q *sqlc.Queries, shiftID uuid.UUID,
	actor Actor, in AcceptGuestRoundInput, openSessions []sqlc.ListOpenServiceSessionIDsForTableRow,
) (uuid.UUID, bool, error) {
	switch {
	case in.CreateNewSession:
		id, err := startDineInSessionForGuestRound(ctx, r, q, shiftID, actor, in.TableID)
		return id, err == nil, err
	case in.TargetServiceSessionID != nil:
		for _, open := range openSessions {
			if open.ID == *in.TargetServiceSessionID {
				return open.ID, false, nil
			}
		}
		return uuid.Nil, false, fmt.Errorf("%w: %s", ErrServiceSessionNotFound, *in.TargetServiceSessionID)
	case len(openSessions) == 0:
		id, err := startDineInSessionForGuestRound(ctx, r, q, shiftID, actor, in.TableID)
		return id, err == nil, err
	case len(openSessions) == 1:
		return openSessions[0].ID, false, nil
	default:
		return uuid.Nil, false, ErrAmbiguousTableSession
	}
}

func startDineInSessionForGuestRound(ctx context.Context, r *Runner, q *sqlc.Queries,
	shiftID uuid.UUID, actor Actor, tableID uuid.UUID,
) (uuid.UUID, error) {
	tableIDs := []uuid.UUID{tableID}
	if err := lockAndValidateTables(ctx, q, tableIDs); err != nil {
		return uuid.Nil, err
	}

	sequence, number, err := allocateServiceNumber(ctx, r, q, shiftID)
	if err != nil {
		return uuid.Nil, err
	}

	sessionID, err := insertSessionWithDraft(ctx, q, actor, ModeDineIn, shiftID, sequence, number)
	if err != nil {
		return uuid.Nil, err
	}

	assignments, err := assignTables(ctx, q, actor, sessionID, tableIDs, 0)
	if err != nil {
		return uuid.Nil, err
	}
	if err := writeAssignmentAudits(ctx, q, actor, EventTableAssignmentCreated, assignments); err != nil {
		return uuid.Nil, err
	}

	if err := writeSalesAudit(ctx, q, actor, time.Now(), EventDineInServiceSessionStarted,
		dineInSessionStartedAudit{
			serviceSessionStartedAudit: serviceSessionStartedAudit{
				ServiceSessionID: sessionID,
				ServiceNumber:    number,
				ServiceMode:      ModeDineIn,
				SalesShiftID:     shiftID,
			},
			TableIDs: tableIDs,
		}); err != nil {
		return uuid.Nil, err
	}
	return sessionID, nil
}

// ensureEmptyEditableDraft returns an empty EDITABLE draft on sessionID,
// reusing an existing empty draft or opening a fresh one when no blocking draft
// stands in the way. A non-empty editable draft is refused so a cashier's
// in-progress POS draft is never silently committed alongside a guest round.
func ensureEmptyEditableDraft(ctx context.Context, q *sqlc.Queries, shiftID uuid.UUID,
	actor Actor, sessionID uuid.UUID,
) (uuid.UUID, error) {
	session, err := q.LockServiceSessionForUpdate(ctx, sessionID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return uuid.Nil, fmt.Errorf("%w: %s", ErrServiceSessionNotFound, sessionID)
		}
		return uuid.Nil, fmt.Errorf("lock service session: %w", err)
	}
	if session.State != StateActive {
		return uuid.Nil, fmt.Errorf("%w: %s", ErrServiceSessionClosed, sessionID)
	}
	if session.SalesShiftID != shiftID {
		return uuid.Nil, fmt.Errorf("%w: session belongs to another shift", ErrOpenShiftRequired)
	}

	editable, err := q.LockEditableDraft(ctx, sessionID)
	switch {
	case err == nil:
		hasItems, err := q.HasDraftItems(ctx, editable.OrderDraftID)
		if err != nil {
			return uuid.Nil, fmt.Errorf("check draft items: %w", err)
		}
		if hasItems {
			return uuid.Nil, fmt.Errorf("%w: editable draft already has items", ErrNewOrderDraftNotAvailable)
		}
		return editable.OrderDraftID, nil
	case !errors.Is(err, sql.ErrNoRows):
		return uuid.Nil, fmt.Errorf("lock editable draft: %w", err)
	}

	if _, err := q.FindBlockingDraft(ctx, sessionID); err == nil {
		return uuid.Nil, fmt.Errorf("%w: %s", ErrNewOrderDraftNotAvailable, sessionID)
	} else if !errors.Is(err, sql.ErrNoRows) {
		return uuid.Nil, fmt.Errorf("find blocking draft: %w", err)
	}

	createdAt := time.Now()
	draft, err := q.InsertOrderDraftForSession(ctx, sqlc.InsertOrderDraftForSessionParams{
		ServiceSessionID: sessionID,
		CreatedAt:        createdAt,
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("insert order draft: %w", err)
	}
	if err := writeSalesAudit(ctx, q, actor, createdAt, EventOrderDraftStarted, orderDraftStartedAudit{
		ServiceSessionID: sessionID,
		OrderDraftID:     draft.ID,
	}); err != nil {
		return uuid.Nil, err
	}
	return draft.ID, nil
}

// addGuestRoundItem validates one guest item against the live catalog and
// writes it into draftID with its explicit modifier selection and quantity.
func addGuestRoundItem(ctx context.Context, q *sqlc.Queries, draftID uuid.UUID,
	item GuestRoundItemInput,
) error {
	if item.Quantity < int(MinQuantity) || item.Quantity > int(MaxQuantity) {
		return fmt.Errorf("%w: quantity must be between %d and %d",
			ErrInvalidQuantity, MinQuantity, MaxQuantity)
	}
	qty := int32(item.Quantity)

	menuItem, err := requireSellableMenuItem(ctx, q, item.MenuItemID)
	if err != nil {
		return err
	}
	if item.SizeID != nil {
		if err := requireSizeForItem(ctx, q, menuItem.ID, *item.SizeID); err != nil {
			return err
		}
	}

	groupIDs, err := loadAndRequireOrderableGroups(ctx, q, menuItem.ID, menuItem.Name)
	if err != nil {
		return err
	}

	optionIDs := item.ModifierOptionIDs
	if optionIDs == nil {
		optionIDs = []uuid.UUID{}
	}
	if err := validateModifierOptionsForGroups(ctx, q, groupIDs, optionIDs); err != nil {
		return err
	}

	var notePtr *string
	if item.PreparationNote != "" {
		noteCopy := item.PreparationNote
		notePtr = &noteCopy
	}
	note, err := NormalizePreparationNote(notePtr)
	if err != nil {
		return err
	}

	modifierKey := ModifierKeyFor(optionIDs)
	if _, _, err := upsertDraftItemQuantity(ctx, q, draftID, item.MenuItemID,
		item.SizeID, note, modifierKey, optionIDs, qty); err != nil {
		return err
	}
	return nil
}
