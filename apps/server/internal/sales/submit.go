package sales

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/hooks"
	"github.com/google/uuid"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

// SubmitOrderHandler crosses the preparation boundary: it turns a committed
// Order Draft's Committed Items into an Order, its Order Items, and the
// Preparation Units the bar works from, repricing nothing.
type SubmitOrderHandler struct{ runner *Runner }

// NewSubmitOrderHandler creates a SubmitOrderHandler.
func NewSubmitOrderHandler(runner *Runner) *SubmitOrderHandler {
	return &SubmitOrderHandler{runner: runner}
}

// Handle executes Submit.
//
// Submit deliberately does not require an open Sales Shift. Only starting a
// new Order Draft does: a Shift can end while drinks are still being prepared,
// and staff must be able to finish what is already in flight. What the Shift
// rule blocks is opening new work.
func (h *SubmitOrderHandler) Handle(ctx context.Context, actor Actor,
	cmd SubmitOrderCommand,
) (int, ServiceSessionResponse, error) {
	spec := MutationSpec{
		RequestID:   cmd.RequestID,
		Operation:   OpSubmitOrder,
		Fingerprint: sessionScopedFingerprint{ServiceSessionID: cmd.ServiceSessionID},
		Required:    []string{CapSalesOperate},
	}

	return ExecuteMutation(ctx, h.runner, actor, spec,
		func(mc MutationContext) (int, ServiceSessionResponse, AuditRecord, error) {
			result, audit, err := applySubmitOrder(ctx, mc.Queries, mc.Hooks, actor, cmd)
			if err != nil {
				return 0, ServiceSessionResponse{}, AuditRecord{}, err
			}
			return http.StatusOK, result, audit, nil
		})
}

type submitOrderResult struct {
	orderID              uuid.UUID
	orderDraftID         uuid.UUID
	checkIDs             []uuid.UUID
	orderItemCount       int
	preparationUnitCount int
	occurredAt           time.Time
}

func (r submitOrderResult) auditDetails(sessionID uuid.UUID) map[string]any {
	return map[string]any{
		"service_session_id":     sessionID,
		"order_draft_id":         r.orderDraftID,
		"order_id":               r.orderID,
		"check_ids":              r.checkIDs,
		"order_item_count":       r.orderItemCount,
		"preparation_unit_count": r.preparationUnitCount,
	}
}

// applySubmitOrder is the Submit mutation body: it locks the source, appends
// the Order, and fans each Committed Item out into its Preparation Units.
func applySubmitOrder(ctx context.Context, q *sqlc.Queries, bus *hooks.Bus, actor Actor, cmd SubmitOrderCommand) (
	ServiceSessionResponse, AuditRecord, error,
) {
	sub, err := submitOrderCore(ctx, q, bus, actor, cmd.ServiceSessionID)
	if err != nil {
		return ServiceSessionResponse{}, AuditRecord{}, err
	}

	out, err := LoadServiceSession(ctx, q, cmd.ServiceSessionID)
	if err != nil {
		return ServiceSessionResponse{}, AuditRecord{}, err
	}

	return out, AuditRecord{
		EventType: EventOrderSubmitted,
		Details:   sub.auditDetails(cmd.ServiceSessionID),
	}, nil
}

// submitOrderCore locks the submission source, creates the Order, Order Items,
// and Preparation Units, and publishes PreparationUnitsCreated on bus. Both
// SubmitOrderHandler and AcceptGuestOrderRound use it so KDS queuing and
// inventory consumption hooks fire identically.
func submitOrderCore(ctx context.Context, q *sqlc.Queries, bus *hooks.Bus, actor Actor,
	sessionID uuid.UUID,
) (submitOrderResult, error) {
	var zero submitOrderResult
	source, draftID, checks, err := lockSubmissionSource(ctx, q, sessionID)
	if err != nil {
		return zero, err
	}

	occurredAt, err := q.GetSalesOccurredAt(ctx)
	if err != nil {
		return zero, fmt.Errorf("read submission occurrence time: %w", err)
	}
	orderID, err := q.InsertOrder(ctx, sqlc.InsertOrderParams{
		ServiceSessionID:              sessionID,
		OrderDraftID:                  draftID,
		SubmittedByStaffIdentityID:    actor.StaffID,
		SubmittedStaffAccessSessionID: actor.SessionID,
		SubmittedAt:                   occurredAt,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			// ON CONFLICT DO NOTHING returned no row: another transaction
			// submitted this draft first. The row lock makes this
			// unreachable; the branch is the backstop.
			return zero, fmt.Errorf("%w: %s", ErrNothingToSubmit, draftID)
		}
		return zero, fmt.Errorf("insert order: %w", err)
	}

	items, err := q.ListCommittedItemsForSubmission(ctx, draftID)
	if err != nil {
		return zero, fmt.Errorf("list committed items: %w", err)
	}
	created, err := insertOrderItems(ctx, q, orderID, source.ServiceNumber, items, occurredAt)
	if err != nil {
		return zero, err
	}
	if err := bus.PublishCreatedUnits(ctx, q, hooks.OriginSubmit, created, occurredAt); err != nil {
		return zero, err
	}

	checkIDs := make([]uuid.UUID, 0, len(checks))
	for _, check := range checks {
		checkIDs = append(checkIDs, check.ID)
	}
	return submitOrderResult{
		orderID:              orderID,
		orderDraftID:         draftID,
		checkIDs:             checkIDs,
		orderItemCount:       len(items),
		preparationUnitCount: len(created),
		occurredAt:           occurredAt,
	}, nil
}

// lockSubmissionSource locks the Service Session, then its submittable draft,
// then the draft's Checks, and refuses a Takeaway submission whose Checks are
// not all settled.
//
// The Session is locked before the Checks: a missing or closed source is told
// apart from "nothing to submit" here, while the draft lock stays the sole
// arbiter of whether any committed work awaits submission. Submit's lock
// order is Session+Draft then Checks; the AB-BA window that leaves against
// Payment's Check-then-Session order is ADR-031's.
func lockSubmissionSource(ctx context.Context, q *sqlc.Queries, sessionID uuid.UUID) (
	sqlc.LockServiceSessionForSubmissionRow, uuid.UUID, []sqlc.LockChecksForSubmissionRow, error,
) {
	var zero sqlc.LockServiceSessionForSubmissionRow
	source, err := q.LockServiceSessionForSubmission(ctx, sessionID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return zero, uuid.Nil, nil, fmt.Errorf("%w: %s", ErrServiceSessionNotFound, sessionID)
		}
		return zero, uuid.Nil, nil, fmt.Errorf("lock service session: %w", err)
	}
	if source.State != StateActive {
		return zero, uuid.Nil, nil, fmt.Errorf("%w: %s", ErrServiceSessionClosed, sessionID)
	}

	draftID, err := q.LockSubmittableDraft(ctx, sessionID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return zero, uuid.Nil, nil, fmt.Errorf("%w: %s", ErrNothingToSubmit, sessionID)
		}
		return zero, uuid.Nil, nil, fmt.Errorf("lock submittable draft: %w", err)
	}

	checks, err := q.LockChecksForSubmission(ctx, draftID)
	if err != nil {
		return zero, uuid.Nil, nil, fmt.Errorf("lock checks for submission: %w", err)
	}
	if len(checks) == 0 {
		return zero, uuid.Nil, nil, fmt.Errorf("%w: committed draft has no charge", ErrNothingToSubmit)
	}
	if ModeRequiresSettlementBeforeSubmit(source.ServiceMode) {
		for _, check := range checks {
			if check.State != CheckStateSettled {
				return zero, uuid.Nil, nil, fmt.Errorf(
					"%w: check %s is %s", ErrCheckNotSettledForSubmission,
					check.ID, check.State)
			}
		}
	}
	return source, draftID, checks, nil
}

// insertOrderItems appends one Order Item per Committed Item and one
// Preparation Unit per unit of its quantity, and returns every new unit.
func insertOrderItems(ctx context.Context, q *sqlc.Queries, orderID uuid.UUID, serviceNumber string,
	items []sqlc.ListCommittedItemsForSubmissionRow, queuedAt time.Time,
) ([]hooks.UnitRef, error) {
	itemIDs := make([]uuid.UUID, 0, len(items))
	for _, item := range items {
		itemIDs = append(itemIDs, item.ID)
	}
	modifiers, err := loadUnitModifiers(ctx, q, itemIDs)
	if err != nil {
		return nil, err
	}

	created := make([]hooks.UnitRef, 0, len(items))
	for _, item := range items {
		orderItemID, err := q.InsertOrderItem(ctx, sqlc.InsertOrderItemParams{
			OrderID:         orderID,
			CommittedItemID: item.ID,
		})
		if err != nil {
			return nil, fmt.Errorf("insert order item: %w", err)
		}
		mods := modifiers[item.ID]
		if mods == nil {
			mods = make([]UnitModifierResponse, 0)
		}
		encoded, err := json.Marshal(mods)
		if err != nil {
			return nil, fmt.Errorf("encode unit modifiers: %w", err)
		}
		// One unit per unit of ordered quantity: a Committed Item of quantity
		// three is three separately prepared drinks.
		for n := int32(1); n <= item.Quantity; n++ {
			unitID, err := q.InsertPreparationUnit(ctx, sqlc.InsertPreparationUnitParams{
				OrderItemID:       orderItemID,
				UnitNumber:        n,
				ServiceNumber:     serviceNumber,
				CategoryName:      item.CategoryName,
				ItemName:          item.ItemName,
				SizeName:          item.SizeName,
				Modifiers:         encoded,
				PreparationNote:   item.PreparationNote,
				QueuedAt:          queuedAt,
				StationName:       item.StationName,
				SkipKitchenTicket: item.SkipKitchenTicket,
				PrintLabel:        item.PrintLabel,
			})
			if err != nil {
				return nil, fmt.Errorf("insert preparation unit: %w", err)
			}
			created = append(created, hooks.UnitRef{PreparationUnitID: unitID, OrderItemID: orderItemID})
		}
	}
	return created, nil
}

// loadUnitModifiers returns each Committed Item's Modifier Options in the
// order the bar display shows them.
//
// Sorting is by group name then option name under the vi-VN collation, so two
// units of the same configuration are byte-identical on the display and a
// barista comparing two tickets is comparing the same text.
func loadUnitModifiers(ctx context.Context, q *sqlc.Queries, itemIDs []uuid.UUID) (
	map[uuid.UUID][]UnitModifierResponse, error,
) {
	out := make(map[uuid.UUID][]UnitModifierResponse)
	if len(itemIDs) == 0 {
		return out, nil
	}
	rows, err := q.ListCommittedItemModifiers(ctx, itemIDs)
	if err != nil {
		return nil, fmt.Errorf("load committed item modifiers: %w", err)
	}
	for _, row := range rows {
		out[row.CommittedItemID] = append(out[row.CommittedItemID], UnitModifierResponse{
			GroupName:  row.ModifierGroupName,
			OptionName: row.ModifierOptionName,
		})
	}
	c := collate.New(language.Vietnamese)
	for id, mods := range out {
		sort.SliceStable(mods, func(i, j int) bool {
			if g := c.CompareString(mods[i].GroupName, mods[j].GroupName); g != 0 {
				return g < 0
			}
			return c.CompareString(mods[i].OptionName, mods[j].OptionName) < 0
		})
		out[id] = mods
	}
	return out, nil
}
