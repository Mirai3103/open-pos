package sales

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/checkledger"
	"github.com/Mirai3103/open-pos/apps/server/internal/orderability"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

// newServiceSessionResponse returns a response with every collection
// initialized, so the JSON contract never emits null for an array.
func newServiceSessionResponse() ServiceSessionResponse {
	return ServiceSessionResponse{
		Tables:           make([]SessionTableResponse, 0),
		Checks:           make([]CheckResponse, 0),
		Orders:           make([]OrderResponse, 0),
		PreparationUnits: make([]PreparationUnitResponse, 0),

		AwaitingSubmissionCommittedItemIDs: make([]uuid.UUID, 0),
	}
}

// newDraftItemResponse returns a draft item with its collection initialized,
// so the JSON contract never emits null for selected_modifier_options.
func newDraftItemResponse() DraftItemResponse {
	return DraftItemResponse{
		SelectedModifierOptions: make([]SelectedModifierOptionResponse, 0),
	}
}

// LoadServiceSession assembles the full projection for one Service Session.
//
// Every mutation returns this, so a client never needs a follow-up read and a
// composition merge that changed an id the client was holding is immediately
// visible. Callers must run it inside the same transaction as their mutation.
func LoadServiceSession(ctx context.Context, q *sqlc.Queries, sessionID uuid.UUID) (
	ServiceSessionResponse, error,
) {
	session, err := q.GetServiceSession(ctx, sessionID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return newServiceSessionResponse(),
				fmt.Errorf("%w: %s", ErrServiceSessionNotFound, sessionID)
		}
		return newServiceSessionResponse(), fmt.Errorf("load service session: %w", err)
	}

	facts, err := loadSessionFacts(ctx, q, []uuid.UUID{sessionID})
	if err != nil {
		return newServiceSessionResponse(), err
	}
	out, err := facts.response(session)
	if err != nil {
		return out, err
	}
	if out.Draft != nil && len(out.Draft.Items) > 0 {
		out.Draft.Estimate, err = estimateDraft(ctx, q, *out.Draft, out.Checks, time.Now())
		if err != nil {
			return out, fmt.Errorf("estimate draft %s: %w", out.Draft.ID, err)
		}
	}
	return out, nil
}

// sessionFacts holds the persisted rows the projections of a set of Service
// Sessions are assembled from, grouped by owner. Loading is separate from
// assembly so that round trips do not grow with the number of Sessions, while a
// defect in one Session's data surfaces only when that Session is assembled.
type sessionFacts struct {
	tables    map[uuid.UUID][]SessionTableResponse
	checks    checkFacts
	orders    map[uuid.UUID][]OrderResponse
	units     map[uuid.UUID][]sqlc.ListPreparationUnitsBySessionIDsRow
	abandoned map[uuid.UUID]*AbandonedCheckoutResponse
	drafts    map[uuid.UUID]*OrderDraftResponse
}

// loadSessionFacts reads everything the given Sessions' projections need in a
// fixed number of set-based queries.
func loadSessionFacts(ctx context.Context, q *sqlc.Queries, sessionIDs []uuid.UUID) (
	sessionFacts, error,
) {
	var (
		facts sessionFacts
		err   error
	)
	if len(sessionIDs) == 0 {
		return facts, nil
	}

	if facts.tables, err = loadSessionTables(ctx, q, sessionIDs); err != nil {
		return sessionFacts{}, err
	}
	if facts.checks, err = loadCheckFacts(ctx, q, sessionIDs); err != nil {
		return sessionFacts{}, err
	}
	if facts.orders, err = loadOrdersBySession(ctx, q, sessionIDs); err != nil {
		return sessionFacts{}, err
	}
	if facts.units, err = loadPreparationUnitRows(ctx, q, sessionIDs); err != nil {
		return sessionFacts{}, err
	}
	if facts.abandoned, err = loadAbandonedCheckouts(ctx, q, sessionIDs); err != nil {
		return sessionFacts{}, err
	}
	if facts.drafts, err = loadEditableDrafts(ctx, q, sessionIDs); err != nil {
		return sessionFacts{}, err
	}
	return facts, nil
}

// response assembles one Session's projection from the loaded facts, verifying
// its Checks' financial invariants.
func (f sessionFacts) response(session sqlc.GetServiceSessionRow) (
	ServiceSessionResponse, error,
) {
	out := newServiceSessionResponse()
	out.ID = session.ID
	out.ServiceNumber = session.ServiceNumber
	out.ServiceMode = session.ServiceMode
	out.State = session.State
	out.SalesShiftID = session.SalesShiftID
	out.OrderNote = nullStringPtr(session.OrderNote)
	out.CreatedAt = session.CreatedAt
	out.MergedIntoServiceSessionID = nullUUIDPtr(session.MergedIntoServiceSessionID)
	out.Tables = append(out.Tables, f.tables[session.ID]...)

	// A Session that has committed its only draft has Checks but no EDITABLE
	// draft, so Checks are independent of the draft below.
	checks, err := f.checks.sessionChecks(session.ID, SnapshotLive)
	if err != nil {
		return out, err
	}
	out.Checks = checks
	out.AwaitingSubmissionCommittedItemIDs = DeriveAwaitingSubmission(checks)
	out.AwaitingSubmission = len(out.AwaitingSubmissionCommittedItemIDs) > 0

	out.Orders = append(out.Orders, f.orders[session.ID]...)

	units, err := preparationUnitResponses(f.units[session.ID])
	if err != nil {
		return out, err
	}
	out.PreparationUnits = units

	out.AbandonedCheckout = f.abandoned[session.ID]
	// Opening always creates a draft with its Session, so a nil Draft is only
	// reachable once a draft is committed without a successor.
	out.Draft = f.drafts[session.ID]
	return out, nil
}

// loadSessionTables groups the current Table assignments by Session, in
// assignment order.
func loadSessionTables(ctx context.Context, q *sqlc.Queries, sessionIDs []uuid.UUID) (
	map[uuid.UUID][]SessionTableResponse, error,
) {
	rows, err := q.ListServiceSessionTablesBySessionIDs(ctx, sessionIDs)
	if err != nil {
		return nil, fmt.Errorf("load session tables: %w", err)
	}
	out := make(map[uuid.UUID][]SessionTableResponse, len(sessionIDs))
	for _, row := range rows {
		out[row.ServiceSessionID] = append(out[row.ServiceSessionID],
			SessionTableResponse{ID: row.ID, Name: row.Name})
	}
	return out, nil
}

// loadAbandonedCheckouts keys each Abandoned Checkout record by its Session.
func loadAbandonedCheckouts(ctx context.Context, q *sqlc.Queries, sessionIDs []uuid.UUID) (
	map[uuid.UUID]*AbandonedCheckoutResponse, error,
) {
	rows, err := q.ListAbandonedCheckoutsBySessionIDs(ctx, sessionIDs)
	if err != nil {
		return nil, fmt.Errorf("load abandoned checkout: %w", err)
	}
	out := make(map[uuid.UUID]*AbandonedCheckoutResponse, len(rows))
	for _, row := range rows {
		out[row.ServiceSessionID] = &AbandonedCheckoutResponse{
			ID:                   row.ID,
			Reason:               row.Reason,
			Note:                 nullStringPtr(row.Note),
			ActorStaffIdentityID: row.ActorStaffIdentityID,
			OccurredAt:           row.OccurredAt,
		}
	}
	return out, nil
}

// loadEditableDrafts keys each Session's EDITABLE draft, with its items, by the
// Session.
func loadEditableDrafts(ctx context.Context, q *sqlc.Queries, sessionIDs []uuid.UUID) (
	map[uuid.UUID]*OrderDraftResponse, error,
) {
	rows, err := q.ListEditableDraftsBySessionIDs(ctx, sessionIDs)
	if err != nil {
		return nil, fmt.Errorf("load editable draft: %w", err)
	}
	out := make(map[uuid.UUID]*OrderDraftResponse, len(rows))
	if len(rows) == 0 {
		return out, nil
	}

	draftIDs := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		draftIDs = append(draftIDs, row.ID)
	}
	items, err := loadDraftItems(ctx, q, draftIDs)
	if err != nil {
		return nil, err
	}
	billRows, err := q.ListDraftBillManualDiscountsByDraftIDs(ctx, draftIDs)
	if err != nil {
		return nil, fmt.Errorf("load draft bill manual discounts: %w", err)
	}
	billByDraft := make(map[uuid.UUID]*ManualDiscountResponse, len(billRows))
	for _, b := range billRows {
		billByDraft[b.OrderDraftID.UUID] = &ManualDiscountResponse{
			Kind:   b.Kind,
			Value:  b.Value,
			Reason: b.Reason,
		}
	}

	for _, row := range rows {
		draftItems := items[row.ID]
		if draftItems == nil {
			draftItems = make([]DraftItemResponse, 0)
		}
		out[row.ServiceSessionID] = &OrderDraftResponse{
			ID:             row.ID,
			State:          row.State,
			CheckTarget:    row.CheckTarget,
			Items:          draftItems,
			ManualDiscount: billByDraft[row.ID],
		}
	}
	return out, nil
}

// loadDraftItems reads the drafts' items, selected options, and live
// effective-group orderability facts in a fixed number of batched queries
// (never per line or per session), grouped by draft.
func loadDraftItems(ctx context.Context, q *sqlc.Queries, draftIDs []uuid.UUID) (
	map[uuid.UUID][]DraftItemResponse, error,
) {
	itemRows, err := q.ListDraftItemsByDraftIDs(ctx, draftIDs)
	if err != nil {
		return nil, fmt.Errorf("load draft items: %w", err)
	}
	out := make(map[uuid.UUID][]DraftItemResponse, len(draftIDs))
	if len(itemRows) == 0 {
		return out, nil
	}

	optionRows, err := q.ListDraftItemModifierOptionsByDraftIDs(ctx, draftIDs)
	if err != nil {
		return nil, fmt.Errorf("load draft item modifier options: %w", err)
	}
	manualRows, err := q.ListDraftItemManualDiscountsByDraftIDs(ctx, draftIDs)
	if err != nil {
		return nil, fmt.Errorf("load draft item manual discounts: %w", err)
	}
	manualByItem := make(map[uuid.UUID]*ManualDiscountResponse, len(manualRows))
	for _, m := range manualRows {
		manualByItem[m.DraftItemID.UUID] = &ManualDiscountResponse{
			Kind:   m.Kind,
			Value:  m.Value,
			Reason: m.Reason,
		}
	}

	// The query already orders by group name then option name, so appending in
	// scan order preserves the projection's ordering per item.
	byItem := make(map[uuid.UUID][]SelectedModifierOptionResponse, len(itemRows))
	selectedByItem := make(map[uuid.UUID][]orderability.Option, len(itemRows))
	for _, row := range optionRows {
		optionRetired, err := sqlBool(row.OptionRetired, "draft modifier option retirement")
		if err != nil {
			return nil, err
		}
		groupRetired, err := sqlBool(row.GroupRetired, "draft modifier group retirement")
		if err != nil {
			return nil, err
		}
		byItem[row.OrderDraftItemID] = append(byItem[row.OrderDraftItemID],
			SelectedModifierOptionResponse{
				ID:           row.OptionID,
				GroupID:      row.GroupID,
				GroupName:    row.GroupName,
				Name:         row.OptionName,
				SurchargeVND: row.SurchargeVnd,

				TemporarilyUnavailable: !optionRetired && !groupRetired && !row.OptionAvailable,
			})
		selectedByItem[row.OrderDraftItemID] = append(selectedByItem[row.OrderDraftItemID],
			orderability.Option{
				ID:        row.OptionID,
				GroupID:   row.GroupID,
				Available: row.OptionAvailable,
				Retired:   optionRetired || groupRetired,
			})
	}

	groupsByMenuItem, optionsByGroup, err := loadDraftOrderabilityGroups(ctx, q, itemRows)
	if err != nil {
		return nil, err
	}

	for _, row := range itemRows {
		options := byItem[row.ID]
		if options == nil {
			options = make([]SelectedModifierOptionResponse, 0)
		}

		itemRetired, err := sqlBool(row.ItemRetired, "draft menu item retirement")
		if err != nil {
			return nil, err
		}
		var chosenSize *orderability.Size
		if row.SizeID.Valid {
			sizeRetired, err := sqlBool(row.SizeRetired, "draft size retirement")
			if err != nil {
				return nil, err
			}
			chosenSize = &orderability.Size{
				ID:        row.SizeID.UUID,
				ItemID:    row.MenuItemID,
				Available: row.SizeAvailable.Bool,
				Retired:   sizeRetired,
			}
		}

		reason := orderability.CheckDraftLine(orderability.DraftLine{
			Item: orderability.Item{
				ID: row.MenuItemID,
				// Items of a retired Category keep ADR-096's no-blocking rule.
				CategoryRetired: false,
				Retired:         itemRetired,
				Available:       row.ItemAvailable,
			},
			Size:         chosenSize,
			Selected:     selectedByItem[row.ID],
			Groups:       groupsByMenuItem[row.MenuItemID],
			GroupOptions: optionsByGroup,
		})
		wireReason, err := draftLineUnavailableReason(reason)
		if err != nil {
			return nil, fmt.Errorf("draft item %s: %w", row.ID, err)
		}

		item := DraftItemResponse{
			ID:                      row.ID,
			MenuItemID:              row.MenuItemID,
			Name:                    row.MenuItemName,
			categoryID:              row.CategoryID,
			Quantity:                row.Quantity,
			Available:               reason == orderability.OK,
			UnavailableReason:       wireReason,
			SelectedModifierOptions: options,
			ManualDiscount:          manualByItem[row.ID],

			SizeTemporarilyUnavailable: chosenSize != nil && !chosenSize.Retired && !chosenSize.Available,
		}
		if row.PriceVnd.Valid {
			v := row.PriceVnd.Int64
			item.PriceVND = &v
		}
		if row.SizeID.Valid {
			id := row.SizeID.UUID
			item.SizeID = &id
		}
		if row.SizeName.Valid {
			name := row.SizeName.String
			item.SizeName = &name
		}
		if row.PreparationNote.Valid {
			note := row.PreparationNote.String
			item.PreparationNote = &note
		}
		out[row.OrderDraftID] = append(out[row.OrderDraftID], item)
	}
	return out, nil
}

// loadDraftOrderabilityGroups loads effective Modifier Groups for all distinct
// Menu Items across itemRows, plus raw options for any active required group.
func loadDraftOrderabilityGroups(ctx context.Context, q *sqlc.Queries,
	itemRows []sqlc.ListDraftItemsByDraftIDsRow,
) (map[uuid.UUID][]orderability.Group, map[uuid.UUID][]orderability.Option, error) {
	seenItems := make(map[uuid.UUID]struct{}, len(itemRows))
	menuItemIDs := make([]uuid.UUID, 0, len(itemRows))
	for _, row := range itemRows {
		if _, ok := seenItems[row.MenuItemID]; ok {
			continue
		}
		seenItems[row.MenuItemID] = struct{}{}
		menuItemIDs = append(menuItemIDs, row.MenuItemID)
	}

	effRows, err := q.ListEffectiveModifierGroupsForCommit(ctx, menuItemIDs)
	if err != nil {
		return nil, nil, fmt.Errorf("load effective modifier groups for draft items: %w", err)
	}

	groupsByMenuItem := make(map[uuid.UUID][]orderability.Group, len(menuItemIDs))
	seenReqGroups := make(map[uuid.UUID]struct{})
	var activeRequiredGroupIDs []uuid.UUID
	for _, row := range effRows {
		groupRetired, err := sqlBool(row.GroupRetired, "draft effective modifier group retirement")
		if err != nil {
			return nil, nil, err
		}
		g := orderability.Group{
			ID:            row.ModifierGroupID,
			MinSelections: row.MinSelections,
			MaxSelections: row.MaxSelections,
			Retired:       groupRetired,
		}
		groupsByMenuItem[row.MenuItemID] = append(groupsByMenuItem[row.MenuItemID], g)
		if !groupRetired && row.MinSelections > 0 {
			if _, ok := seenReqGroups[row.ModifierGroupID]; !ok {
				seenReqGroups[row.ModifierGroupID] = struct{}{}
				activeRequiredGroupIDs = append(activeRequiredGroupIDs, row.ModifierGroupID)
			}
		}
	}

	optionsByGroup, err := loadModifierOptionsByGroup(ctx, q, activeRequiredGroupIDs)
	if err != nil {
		return nil, nil, err
	}
	return groupsByMenuItem, optionsByGroup, nil
}

// draftLineUnavailableReason translates an orderability.Reason into Sales' wire
// code, returning an error for any reason CheckDraftLine is not expected to
// emit for a draft line (ADR-096, ADR-098).
func draftLineUnavailableReason(reason orderability.Reason) (*string, error) {
	var code string
	switch reason {
	case orderability.OK:
		return nil, nil
	case orderability.ReasonItemRetired:
		code = DraftItemUnavailableMenuItemRetired
	case orderability.ReasonItemUnavailable:
		code = DraftItemUnavailableMenuItemUnavailable
	case orderability.ReasonSizeRetired:
		code = DraftItemUnavailableSizeRetired
	case orderability.ReasonSizeUnavailable:
		code = DraftItemUnavailableSizeUnavailable
	case orderability.ReasonGroupRetired:
		code = DraftItemUnavailableModifierGroupRetired
	case orderability.ReasonGroupUnsatisfiable:
		code = DraftItemUnavailableModifierGroupUnavailable
	case orderability.ReasonOptionNotOffered:
		code = DraftItemUnavailableModifierOptionInvalid
	case orderability.ReasonOptionRetired:
		code = DraftItemUnavailableModifierOptionRetired
	case orderability.ReasonOptionUnavailable:
		code = DraftItemUnavailableModifierOptionUnavailable
	default:
		return nil, fmt.Errorf("unmapped draft line orderability reason %q", reason)
	}
	return &code, nil
}

// loadChecksForSnapshot assembles every Check of a Service Session with its
// Charge Allocations, Charge Adjustments, Payments, and Refunds. The live
// projection passes SnapshotLive; callers that must serve the immutable
// Completed Sale core pass SnapshotCompletedSaleCore instead.
func loadChecksForSnapshot(ctx context.Context, q *sqlc.Queries, sessionID uuid.UUID,
	mode SnapshotMode,
) ([]CheckResponse, error) {
	facts, err := loadCheckFacts(ctx, q, []uuid.UUID{sessionID})
	if err != nil {
		return nil, err
	}
	return facts.sessionChecks(sessionID, mode)
}

// checkFacts holds the persisted rows behind the Checks of a set of Service
// Sessions. Each map is keyed by the owner named beside it.
type checkFacts struct {
	checks                map[uuid.UUID][]sqlc.ListChecksBySessionIDsRow                     // Service Session
	allocations           map[uuid.UUID][]sqlc.ListCheckAllocationsByCheckIDsRow             // Check
	discounts             map[uuid.UUID][]sqlc.ListCheckDiscountsByCheckIDsRow               // Check
	manualBillDiscounts   map[uuid.UUID][]sqlc.ListCheckManualDiscountsByCheckIDsRow         // Check
	manualLineDiscounts   map[uuid.UUID]*ManualDiscountResponse                              // Committed Item
	modifiers             map[uuid.UUID][]CommittedModifierResponse                          // Committed Item
	submitted             map[uuid.UUID]struct{}                                             // Committed Item
	adjustments           map[uuid.UUID][]sqlc.ListCheckChargeAdjustmentsByCheckIDsRow       // Check
	adjustmentAllocations map[uuid.UUID][]sourceAllocation                                   // Charge Adjustment
	payments              map[uuid.UUID][]sqlc.ListCheckPaymentsRow                          // Check
	paymentAllocations    map[uuid.UUID][]sourceAllocation                                   // Payment
	refunds               map[uuid.UUID][]sqlc.ListCheckRefundsRow                           // Check
	refundPayments        map[uuid.UUID][]sqlc.ListRefundPaymentAllocationsByRefundIDsRow    // Refund
	refundAdjustments     map[uuid.UUID][]sqlc.ListRefundAdjustmentAllocationsByRefundIDsRow // Refund
}

// loadCheckFacts reads every Check of the given Sessions and everything derived
// from them in a fixed number of queries.
func loadCheckFacts(ctx context.Context, q *sqlc.Queries, sessionIDs []uuid.UUID) (
	checkFacts, error,
) {
	rows, err := q.ListChecksBySessionIDs(ctx, sessionIDs)
	if err != nil {
		return checkFacts{}, fmt.Errorf("load session checks: %w", err)
	}

	facts := checkFacts{checks: make(map[uuid.UUID][]sqlc.ListChecksBySessionIDsRow, len(sessionIDs))}
	if len(rows) == 0 {
		return facts, nil
	}
	checkIDs := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		facts.checks[row.ServiceSessionID] = append(facts.checks[row.ServiceSessionID], row)
		checkIDs = append(checkIDs, row.ID)
	}

	if err := facts.loadAllocations(ctx, q, checkIDs); err != nil {
		return checkFacts{}, err
	}
	if err := facts.loadDiscounts(ctx, q, checkIDs); err != nil {
		return checkFacts{}, err
	}
	if err := facts.loadManualBillDiscounts(ctx, q, checkIDs); err != nil {
		return checkFacts{}, err
	}
	if err := facts.loadAdjustments(ctx, q, checkIDs); err != nil {
		return checkFacts{}, err
	}
	if err := facts.loadPayments(ctx, q, checkIDs); err != nil {
		return checkFacts{}, err
	}
	if err := facts.loadRefunds(ctx, q, checkIDs); err != nil {
		return checkFacts{}, err
	}
	return facts, nil
}

func (f *checkFacts) loadAllocations(ctx context.Context, q *sqlc.Queries, checkIDs []uuid.UUID) error {
	rows, err := q.ListCheckAllocationsByCheckIDs(ctx, checkIDs)
	if err != nil {
		return fmt.Errorf("load check allocations: %w", err)
	}

	f.allocations = make(map[uuid.UUID][]sqlc.ListCheckAllocationsByCheckIDsRow, len(checkIDs))
	itemIDs := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		f.allocations[row.CheckID] = append(f.allocations[row.CheckID], row)
		itemIDs = append(itemIDs, row.CommittedItemID)
	}

	if f.modifiers, err = loadCommittedModifiers(ctx, q, itemIDs); err != nil {
		return err
	}
	if f.manualLineDiscounts, err = loadLineManualDiscounts(ctx, q, itemIDs); err != nil {
		return err
	}
	f.submitted, err = loadSubmittedItems(ctx, q, itemIDs)
	return err
}

func (f *checkFacts) loadDiscounts(ctx context.Context, q *sqlc.Queries, checkIDs []uuid.UUID) error {
	rows, err := q.ListCheckDiscountsByCheckIDs(ctx, checkIDs)
	if err != nil {
		return fmt.Errorf("load check discounts: %w", err)
	}
	f.discounts = make(map[uuid.UUID][]sqlc.ListCheckDiscountsByCheckIDsRow, len(checkIDs))
	for _, row := range rows {
		f.discounts[row.CheckID] = append(f.discounts[row.CheckID], row)
	}
	return nil
}

func (f *checkFacts) loadManualBillDiscounts(ctx context.Context, q *sqlc.Queries, checkIDs []uuid.UUID) error {
	rows, err := q.ListCheckManualDiscountsByCheckIDs(ctx, checkIDs)
	if err != nil {
		return fmt.Errorf("load check manual discounts: %w", err)
	}
	f.manualBillDiscounts = make(map[uuid.UUID][]sqlc.ListCheckManualDiscountsByCheckIDsRow, len(checkIDs))
	for _, row := range rows {
		f.manualBillDiscounts[row.CheckID.UUID] = append(f.manualBillDiscounts[row.CheckID.UUID], row)
	}
	return nil
}

// loadAdjustments reads the live Charge Adjustments and the Refund allocations
// against them. The query excludes POST_SALE adjustments structurally, so a
// closed sale's later history never rewrites this projection.
func (f *checkFacts) loadAdjustments(ctx context.Context, q *sqlc.Queries, checkIDs []uuid.UUID) error {
	rows, err := q.ListCheckChargeAdjustmentsByCheckIDs(ctx, checkIDs)
	if err != nil {
		return fmt.Errorf("load check charge adjustments: %w", err)
	}

	f.adjustments = make(map[uuid.UUID][]sqlc.ListCheckChargeAdjustmentsByCheckIDsRow, len(checkIDs))
	adjustmentIDs := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		f.adjustments[row.CheckID] = append(f.adjustments[row.CheckID], row)
		adjustmentIDs = append(adjustmentIDs, row.ID)
	}

	f.adjustmentAllocations, err = loadAdjustmentRefundAllocations(ctx, q, adjustmentIDs)
	return err
}

func (f *checkFacts) loadPayments(ctx context.Context, q *sqlc.Queries, checkIDs []uuid.UUID) error {
	rows, err := q.ListCheckPaymentsByCheckIDs(ctx, checkIDs)
	if err != nil {
		return fmt.Errorf("load check payments: %w", err)
	}

	f.payments = make(map[uuid.UUID][]sqlc.ListCheckPaymentsRow, len(checkIDs))
	paymentIDs := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		f.payments[row.CheckID] = append(f.payments[row.CheckID], sqlc.ListCheckPaymentsRow(row))
		paymentIDs = append(paymentIDs, row.ID)
	}

	f.paymentAllocations, err = loadPaymentRefundAllocations(ctx, q, paymentIDs)
	return err
}

// loadRefunds reads the live Refunds and their allocations. The query excludes
// post-sale Refunds structurally.
func (f *checkFacts) loadRefunds(ctx context.Context, q *sqlc.Queries, checkIDs []uuid.UUID) error {
	rows, err := q.ListCheckRefundsByCheckIDs(ctx, checkIDs)
	if err != nil {
		return fmt.Errorf("load check refunds: %w", err)
	}

	f.refunds = make(map[uuid.UUID][]sqlc.ListCheckRefundsRow, len(checkIDs))
	refundIDs := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		f.refunds[row.CheckID] = append(f.refunds[row.CheckID], sqlc.ListCheckRefundsRow(row))
		refundIDs = append(refundIDs, row.ID)
	}

	f.refundPayments, f.refundAdjustments, err = loadRefundAllocationsByRefundIDs(ctx, q, refundIDs)
	return err
}

// sessionChecks assembles one Session's Checks.
func (f checkFacts) sessionChecks(sessionID uuid.UUID, mode SnapshotMode) (
	[]CheckResponse, error,
) {
	rows := f.checks[sessionID]
	out := make([]CheckResponse, 0, len(rows))
	for _, row := range rows {
		check, err := f.check(row, mode)
		if err != nil {
			return nil, err
		}
		out = append(out, check)
	}
	return out, nil
}

// check derives one Check's projection from its append-only facts and verifies
// the invariants the database cannot express: the stored charge equals base
// allocations less discounts and live adjustments, and the Check's state matches its balance.
// A MERGED Check is exempt from the settlement half only: its charge and
// allocations moved to the survivor, and check_settlement_evidence_valid already
// requires it to point at one.
//
// The Check's stored charge_vnd is a denormalization of base allocations less
// discounts and live adjustments, in the same spirit as a draft item's modifier_key:
// derived, never authoritative. Every read recomputes the full live financial
// equation and compares the resulting charge, and a mismatch fails the read
// rather than serving a wrong total.
func (f checkFacts) check(row sqlc.ListChecksBySessionIDsRow, mode SnapshotMode) (
	CheckResponse, error,
) {
	allocations, baseChargeVND, err := allocationResponses(
		f.allocations[row.ID], f.modifiers, f.submitted, f.manualLineDiscounts)
	if err != nil {
		return CheckResponse{}, err
	}

	discounts, discountVND, err := checkDiscountResponses(f.discounts[row.ID])
	if err != nil {
		return CheckResponse{}, fmt.Errorf("check %s: %w", row.ID, err)
	}

	adjustments, liveAdjustmentVND, err := adjustmentResponses(
		row.ID, f.adjustments[row.ID], f.adjustmentAllocations, mode)
	if err != nil {
		return CheckResponse{}, err
	}

	withdrawn := make(map[uuid.UUID]bool)
	for _, adjustment := range adjustments {
		if adjustment.Kind == ChargeAdjustmentKindWithdrawal {
			withdrawn[adjustment.ChargeAllocationID] = true
		}
	}
	for i := range allocations {
		allocations[i].Withdrawn = withdrawn[allocations[i].ID]
	}

	payments, originalPaymentVND, voidedPaymentVND, err := paymentResponses(
		row.ID, f.payments[row.ID], f.paymentAllocations, mode)
	if err != nil {
		return CheckResponse{}, err
	}

	refunds, completedRefundVND, err := refundResponses(
		row.ID, f.refunds[row.ID], f.refundPayments, f.refundAdjustments)
	if err != nil {
		return CheckResponse{}, err
	}

	financials, err := checkledger.Compute(checkledger.Terms{
		BaseChargeVND:      baseChargeVND,
		DiscountVND:        discountVND,
		LiveAdjustmentVND:  liveAdjustmentVND,
		OriginalPaymentVND: originalPaymentVND,
		VoidedPaymentVND:   voidedPaymentVND,
		CompletedRefundVND: completedRefundVND,
	})
	if err != nil {
		// %v, not %w: the open-tabs list leaves out a Session whose charge has
		// drifted, but impossible facts must still fail it.
		return CheckResponse{}, fmt.Errorf("%w: check %s: %v", ErrFinancialInvariantViolated, row.ID, err)
	}

	if financials.ChargeVND != row.ChargeVnd {
		slog.Error("check charge does not match its allocations and adjustments",
			"check_id", row.ID,
			"stored_charge_vnd", row.ChargeVnd,
			"computed_charge_vnd", financials.ChargeVND,
			"base_charge_vnd", baseChargeVND,
			"discount_vnd", discountVND,
			"live_adjustment_vnd", liveAdjustmentVND)
		return CheckResponse{}, fmt.Errorf("%w: check %s stored %d, computed %d",
			ErrChargeInvariantViolated, row.ID, row.ChargeVnd, financials.ChargeVND)
	}

	// The read-path half of the settlement guard. The database constraint
	// guarantees that a SETTLED Check carries complete evidence; this
	// guarantees that its state matches the money. A SETTLED Check carrying a
	// pending Refund still has a zero balance, so it stays settled.
	if row.State != CheckStateMerged && row.State != CheckStateAbandoned &&
		(row.State == CheckStateSettled) != financials.Covered() {
		slog.Error("check state does not match its balance",
			"check_id", row.ID, "state", row.State, "balance_vnd", financials.BalanceVND)
		return CheckResponse{}, fmt.Errorf("%w: check %s", ErrSettlementInvariantViolated, row.ID)
	}

	check := CheckResponse{
		ID:                   row.ID,
		TransferReference:    row.TransferReference,
		State:                row.State,
		BaseChargeVND:        baseChargeVND,
		DiscountVND:          discountVND,
		DiscountsLocked:      row.DiscountsLocked,
		ManualDiscount:       manualBillDiscountResponse(f.manualBillDiscounts[row.ID]),
		Discounts:            discounts,
		ChargeVND:            financials.ChargeVND,
		TotalAppliedVND:      originalPaymentVND,
		TotalVoidedVND:       voidedPaymentVND,
		TotalRefundedVND:     completedRefundVND,
		EffectiveReceivedVND: financials.EffectiveReceivedVND,
		BalanceVND:           financials.BalanceVND,
		PendingRefundVND:     financials.PendingRefundVND,
		CreatedAt:            row.CreatedAt,
		Payments:             payments,
		Allocations:          allocations,
		ChargeAdjustments:    adjustments,
		Refunds:              refunds,
	}
	if row.MergedIntoCheckID.Valid {
		into := row.MergedIntoCheckID.UUID
		check.MergedIntoCheckID = &into
	}
	return check, nil
}

// paymentResponses returns one Check's Payments, their summed original applied
// amount, and their summed voided amount, in the order of rows: (received_at,
// id). Void evidence rides along so a client can present a reversed Payment
// without a second read. A Payment carrying Void evidence reports zero remaining
// refundable capacity: the reversal leaves the applied amount immutable, but no
// Refund may allocate against it.
func paymentResponses(checkID uuid.UUID, rows []sqlc.ListCheckPaymentsRow,
	allocated map[uuid.UUID][]sourceAllocation, mode SnapshotMode,
) ([]PaymentResponse, int64, int64, error) {
	originalVND, voidedVND, err := sumPaymentAmounts(rows)
	if err != nil {
		return nil, 0, 0, fmt.Errorf("check %s: %w", checkID, err)
	}

	out := make([]PaymentResponse, 0, len(rows))
	for _, row := range rows {
		remainingVND, err := remainingRefundableVND(row.AppliedAmountVnd, allocated[row.ID], mode)
		if err != nil {
			return nil, 0, 0, fmt.Errorf("payment %s: %w", row.ID, err)
		}
		// A voided Payment can never source a Refund — Record Refund refuses
		// an allocation against one — so it advertises zero remaining capacity
		// even though its applied amount stays part of the immutable receipt.
		if row.VoidID.Valid {
			remainingVND = 0
		}
		payment := PaymentResponse{
			ID:                     row.ID,
			Method:                 row.Method,
			AppliedAmountVND:       row.AppliedAmountVnd,
			SalesShiftID:           row.SalesShiftID,
			ReceivedAt:             row.ReceivedAt,
			RemainingRefundableVND: remainingVND,
		}
		if row.CashTenderedVnd.Valid {
			v := row.CashTenderedVnd.Int64
			payment.CashTenderedVND = &v
		}
		if row.ChangeDueVnd.Valid {
			v := row.ChangeDueVnd.Int64
			payment.ChangeDueVND = &v
		}
		if row.TransactionReference.Valid {
			v := row.TransactionReference.String
			payment.TransactionReference = &v
		}
		if row.VoidID.Valid {
			payment.Void = &PaymentVoidResponse{
				ID:                        row.VoidID.UUID,
				AmountVND:                 row.VoidAmountVnd.Int64,
				Reason:                    row.VoidReason.String,
				Note:                      nullStringPtr(row.VoidNote),
				ActorStaffIdentityID:      row.VoidActorStaffIdentityID.UUID,
				ApprovedByStaffIdentityID: row.VoidApprovedByStaffIdentityID.UUID,
				OccurredAt:                row.VoidOccurredAt.Time,
			}
		}
		out = append(out, payment)
	}
	return out, originalVND, voidedVND, nil
}

// sumPaymentAmounts totals one Check's Payments and their Voids, enforcing the
// whole-Void rule on the persisted facts.
func sumPaymentAmounts(rows []sqlc.ListCheckPaymentsRow) (int64, int64, error) {
	var originalVND, voidedVND int64
	for _, row := range rows {
		next, err := AddCharge(originalVND, row.AppliedAmountVnd)
		if err != nil {
			return 0, 0, fmt.Errorf("%w: payment amounts: %v",
				ErrFinancialInvariantViolated, err)
		}
		originalVND = next
		if !row.VoidID.Valid {
			continue
		}
		if row.VoidAmountVnd.Int64 != row.AppliedAmountVnd {
			return 0, 0, fmt.Errorf(
				"%w: payment %s void amount %d differs from applied %d",
				ErrFinancialInvariantViolated, row.ID,
				row.VoidAmountVnd.Int64, row.AppliedAmountVnd)
		}
		voidedVND, err = AddCharge(voidedVND, row.VoidAmountVnd.Int64)
		if err != nil {
			return 0, 0, fmt.Errorf("%w: void amounts: %v",
				ErrFinancialInvariantViolated, err)
		}
	}
	return originalVND, voidedVND, nil
}

// adjustmentResponses returns one Check's live Charge Adjustments and their
// summed amount, in the order of rows.
func adjustmentResponses(checkID uuid.UUID,
	rows []sqlc.ListCheckChargeAdjustmentsByCheckIDsRow,
	allocated map[uuid.UUID][]sourceAllocation, mode SnapshotMode,
) ([]ChargeAdjustmentResponse, int64, error) {
	out := make([]ChargeAdjustmentResponse, 0, len(rows))
	var totalVND int64
	var err error
	for _, row := range rows {
		totalVND, err = AddCharge(totalVND, row.AmountVnd)
		if err != nil {
			return nil, 0, fmt.Errorf("%w: check %s adjustments: %v",
				ErrFinancialInvariantViolated, checkID, err)
		}
		remainingVND, err := remainingRefundableVND(row.AmountVnd, allocated[row.ID], mode)
		if err != nil {
			return nil, 0, fmt.Errorf("adjustment %s: %w", row.ID, err)
		}
		out = append(out, ChargeAdjustmentResponse{
			ID:                     row.ID,
			Kind:                   row.Kind,
			Scope:                  row.Scope,
			PreparationUnitID:      nullUUIDPtr(row.PreparationUnitID),
			PreparationWasteID:     nullUUIDPtr(row.PreparationWasteID),
			ChargeAllocationID:     row.ChargeAllocationID,
			CompletedSaleID:        nullUUIDPtr(row.CompletedSaleID),
			SalesShiftID:           row.SalesShiftID,
			AmountVND:              row.AmountVnd,
			RemainingRefundableVND: remainingVND,
			CreatedAt:              row.CreatedAt,
		})
	}
	return out, totalVND, nil
}

// refundResponses returns one Check's live Refunds with their derived state and
// both allocation collections, and the summed amount money has actually left.
// Every Refund's amount must equal each of its allocation sums.
func refundResponses(checkID uuid.UUID, rows []sqlc.ListCheckRefundsRow,
	paymentsByRefund map[uuid.UUID][]sqlc.ListRefundPaymentAllocationsByRefundIDsRow,
	adjustmentsByRefund map[uuid.UUID][]sqlc.ListRefundAdjustmentAllocationsByRefundIDsRow,
) ([]RefundResponse, int64, error) {
	completedVND, err := sumCompletedRefundsVND(rows)
	if err != nil {
		return nil, 0, fmt.Errorf("check %s: %w", checkID, err)
	}

	out := make([]RefundResponse, 0, len(rows))
	for _, row := range rows {
		paymentRows := paymentsByRefund[row.ID]
		adjustmentRows := adjustmentsByRefund[row.ID]
		if err := assertRefundAllocationSums(row, paymentRows, adjustmentRows); err != nil {
			return nil, 0, err
		}

		refund := RefundResponse{
			ID:                        row.ID,
			CheckID:                   row.CheckID,
			CompletedSaleID:           nullUUIDPtr(row.CompletedSaleID),
			SalesShiftID:              row.SalesShiftID,
			Method:                    row.Method,
			AmountVND:                 row.AmountVnd,
			State:                     RefundStatePending,
			Reason:                    row.Reason,
			Note:                      nullStringPtr(row.Note),
			ActorStaffIdentityID:      row.ActorStaffIdentityID,
			ApprovedByStaffIdentityID: row.ApprovedByStaffIdentityID,
			CreatedAt:                 row.CreatedAt,
			PaymentAllocations:        make([]RefundAllocationResponse, 0, len(paymentRows)),
			AdjustmentAllocations:     make([]RefundAllocationResponse, 0, len(adjustmentRows)),
		}
		for _, allocation := range paymentRows {
			refund.PaymentAllocations = append(refund.PaymentAllocations,
				RefundAllocationResponse{ID: allocation.PaymentID, AmountVND: allocation.AmountVnd})
		}
		for _, allocation := range adjustmentRows {
			refund.AdjustmentAllocations = append(refund.AdjustmentAllocations,
				RefundAllocationResponse{
					ID:        allocation.ChargeAdjustmentID,
					AmountVND: allocation.AmountVnd,
				})
		}
		if row.CompletionID.Valid {
			refund.State = RefundStateCompleted
			refund.Completion = &RefundCompletionResponse{
				ID:                            row.CompletionID.UUID,
				TransactionReference:          nullStringPtr(row.TransactionReference),
				CompletedByStaffIdentityID:    row.CompletedByStaffIdentityID.UUID,
				CompletedStaffAccessSessionID: row.CompletedStaffAccessSessionID.UUID,
				CompletedAt:                   row.CompletedAt.Time,
			}
		}
		out = append(out, refund)
	}
	return out, completedVND, nil
}

// sumCompletedRefundsVND totals the Refunds whose money has actually left.
// Pending Manual QR intents contribute nothing until their completion exists.
func sumCompletedRefundsVND(rows []sqlc.ListCheckRefundsRow) (int64, error) {
	var completedVND int64
	for _, row := range rows {
		if !row.CompletionID.Valid {
			continue
		}
		next, err := AddCharge(completedVND, row.AmountVnd)
		if err != nil {
			return 0, fmt.Errorf("%w: completed refunds: %v",
				ErrFinancialInvariantViolated, err)
		}
		completedVND = next
	}
	return completedVND, nil
}

// loadRefundAllocationsByRefundIDs batch-loads the Payment and Charge
// Adjustment allocations of several Refunds in two round trips, grouped by
// Refund id, replacing the two per-Refund round trips a loop would otherwise
// make for each of the given ids.
func loadRefundAllocationsByRefundIDs(ctx context.Context, q *sqlc.Queries,
	refundIDs []uuid.UUID,
) (
	map[uuid.UUID][]sqlc.ListRefundPaymentAllocationsByRefundIDsRow,
	map[uuid.UUID][]sqlc.ListRefundAdjustmentAllocationsByRefundIDsRow,
	error,
) {
	paymentsByRefund := make(map[uuid.UUID][]sqlc.ListRefundPaymentAllocationsByRefundIDsRow, len(refundIDs))
	adjustmentsByRefund := make(map[uuid.UUID][]sqlc.ListRefundAdjustmentAllocationsByRefundIDsRow, len(refundIDs))
	if len(refundIDs) == 0 {
		return paymentsByRefund, adjustmentsByRefund, nil
	}

	paymentRows, err := q.ListRefundPaymentAllocationsByRefundIDs(ctx, refundIDs)
	if err != nil {
		return nil, nil, fmt.Errorf("load refund payment allocations: %w", err)
	}
	for _, row := range paymentRows {
		paymentsByRefund[row.RefundID] = append(paymentsByRefund[row.RefundID], row)
	}

	adjustmentRows, err := q.ListRefundAdjustmentAllocationsByRefundIDs(ctx, refundIDs)
	if err != nil {
		return nil, nil, fmt.Errorf("load refund adjustment allocations: %w", err)
	}
	for _, row := range adjustmentRows {
		adjustmentsByRefund[row.RefundID] = append(adjustmentsByRefund[row.RefundID], row)
	}

	return paymentsByRefund, adjustmentsByRefund, nil
}

// assertRefundAllocationSums enforces refund.amount_vnd = sum(payment
// allocations) = sum(adjustment allocations) on the persisted facts.
func assertRefundAllocationSums(row sqlc.ListCheckRefundsRow,
	paymentRows []sqlc.ListRefundPaymentAllocationsByRefundIDsRow,
	adjustmentRows []sqlc.ListRefundAdjustmentAllocationsByRefundIDsRow,
) error {
	var paymentVND, adjustmentVND int64
	var err error
	for _, allocation := range paymentRows {
		paymentVND, err = AddCharge(paymentVND, allocation.AmountVnd)
		if err != nil {
			return fmt.Errorf("%w: refund %s payment allocations: %v",
				ErrFinancialInvariantViolated, row.ID, err)
		}
	}
	for _, allocation := range adjustmentRows {
		adjustmentVND, err = AddCharge(adjustmentVND, allocation.AmountVnd)
		if err != nil {
			return fmt.Errorf("%w: refund %s adjustment allocations: %v",
				ErrFinancialInvariantViolated, row.ID, err)
		}
	}
	if paymentVND != row.AmountVnd || adjustmentVND != row.AmountVnd {
		return fmt.Errorf(
			"%w: refund %s amount %d, payment allocations %d, adjustment allocations %d",
			ErrFinancialInvariantViolated, row.ID, row.AmountVnd, paymentVND, adjustmentVND)
	}
	return nil
}

// loadPaymentRefundAllocations groups every Refund allocation against the given
// Payments by Payment, including pending Manual QR intents: they reserve
// capacity before money moves. The caller applies the structural snapshot rule
// through the SnapshotMode.
func loadPaymentRefundAllocations(ctx context.Context, q *sqlc.Queries, paymentIDs []uuid.UUID) (
	map[uuid.UUID][]sourceAllocation, error,
) {
	byID := make(map[uuid.UUID][]sourceAllocation, len(paymentIDs))
	if len(paymentIDs) == 0 {
		return byID, nil
	}
	rows, err := q.ListPaymentRefundAllocations(ctx, paymentIDs)
	if err != nil {
		return nil, fmt.Errorf("load payment refund allocations: %w", err)
	}
	for _, row := range rows {
		byID[row.PaymentID] = append(byID[row.PaymentID], sourceAllocation{
			AmountVND:             row.AmountVnd,
			RefundCompletedSaleID: row.RefundCompletedSaleID,
		})
	}
	return byID, nil
}

// loadAdjustmentRefundAllocations groups every Refund allocation against the
// given Charge Adjustments by Adjustment, with the same capacity-reservation
// rule as Payments.
func loadAdjustmentRefundAllocations(ctx context.Context, q *sqlc.Queries,
	adjustmentIDs []uuid.UUID,
) (map[uuid.UUID][]sourceAllocation, error) {
	byID := make(map[uuid.UUID][]sourceAllocation, len(adjustmentIDs))
	if len(adjustmentIDs) == 0 {
		return byID, nil
	}
	rows, err := q.ListAdjustmentRefundAllocations(ctx, adjustmentIDs)
	if err != nil {
		return nil, fmt.Errorf("load adjustment refund allocations: %w", err)
	}
	for _, row := range rows {
		byID[row.ChargeAdjustmentID] = append(byID[row.ChargeAdjustmentID], sourceAllocation{
			AmountVND:             row.AmountVnd,
			RefundCompletedSaleID: row.RefundCompletedSaleID,
		})
	}
	return byID, nil
}

// allocationResponses returns one Check's allocations, in the order of rows,
// and their summed amount.
func allocationResponses(rows []sqlc.ListCheckAllocationsByCheckIDsRow,
	modifiers map[uuid.UUID][]CommittedModifierResponse,
	submitted map[uuid.UUID]struct{},
	manualLineDiscounts map[uuid.UUID]*ManualDiscountResponse,
) ([]ChargeAllocationResponse, int64, error) {
	out := make([]ChargeAllocationResponse, 0, len(rows))
	var totalVND int64
	for _, row := range rows {
		amountVND, err := LineTotal(row.AllocatedQuantity, row.UnitPriceVnd)
		if err != nil {
			return nil, 0, err
		}
		totalVND, err = AddCharge(totalVND, amountVND)
		if err != nil {
			return nil, 0, err
		}

		mods := modifiers[row.CommittedItemID]
		if mods == nil {
			mods = make([]CommittedModifierResponse, 0)
		}
		_, isSubmitted := submitted[row.CommittedItemID]
		out = append(out, ChargeAllocationResponse{
			ID:                row.ID,
			CommittedItemID:   row.CommittedItemID,
			MenuItemID:        row.MenuItemID,
			CategoryName:      row.CategoryName,
			Name:              row.ItemName,
			SizeName:          nullStringPtr(row.SizeName),
			PreparationNote:   nullStringPtr(row.PreparationNote),
			Modifiers:         mods,
			CommittedQuantity: row.CommittedQuantity,
			CommittedTotalVND: row.CommittedTotalVnd,
			AllocatedQuantity: row.AllocatedQuantity,
			AmountVND:         amountVND,
			CreatedAt:         row.CreatedAt,
			Submitted:         isSubmitted,
			ManualDiscount:    manualLineDiscounts[row.CommittedItemID],
		})
	}
	return out, totalVND, nil
}

// loadCommittedModifiers groups frozen modifier snapshots by Committed Item.
// The query orders by (group name, option name), so presentation order comes
// from the read rather than from insert order — the table carries no ordering
// column, exactly as a draft item's selected options do not.
func loadCommittedModifiers(ctx context.Context, q *sqlc.Queries, itemIDs []uuid.UUID) (
	map[uuid.UUID][]CommittedModifierResponse, error,
) {
	out := make(map[uuid.UUID][]CommittedModifierResponse, len(itemIDs))
	if len(itemIDs) == 0 {
		return out, nil
	}
	rows, err := q.ListCommittedItemModifiers(ctx, itemIDs)
	if err != nil {
		return nil, fmt.Errorf("load committed item modifiers: %w", err)
	}
	for _, row := range rows {
		out[row.CommittedItemID] = append(out[row.CommittedItemID], CommittedModifierResponse{
			GroupID:      row.ModifierGroupID,
			GroupName:    row.ModifierGroupName,
			OptionID:     row.ModifierOptionID,
			OptionName:   row.ModifierOptionName,
			SurchargeVND: row.SurchargeVnd,
		})
	}
	return out, nil
}

// loadOrders assembles the Session's Orders with their items. It is never nil.
func loadOrders(ctx context.Context, q *sqlc.Queries, sessionID uuid.UUID) (
	[]OrderResponse, error,
) {
	bySession, err := loadOrdersBySession(ctx, q, []uuid.UUID{sessionID})
	if err != nil {
		return nil, err
	}
	return append(make([]OrderResponse, 0, len(bySession[sessionID])), bySession[sessionID]...), nil
}

// loadOrdersBySession assembles the Orders of several Sessions with their items,
// grouped by Session in submission order.
func loadOrdersBySession(ctx context.Context, q *sqlc.Queries, sessionIDs []uuid.UUID) (
	map[uuid.UUID][]OrderResponse, error,
) {
	rows, err := q.ListOrdersBySessionIDs(ctx, sessionIDs)
	if err != nil {
		return nil, fmt.Errorf("load session orders: %w", err)
	}
	out := make(map[uuid.UUID][]OrderResponse, len(sessionIDs))
	if len(rows) == 0 {
		return out, nil
	}

	orderIDs := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		orderIDs = append(orderIDs, row.ID)
	}
	itemRows, err := q.ListOrderItems(ctx, orderIDs)
	if err != nil {
		return nil, fmt.Errorf("load order items: %w", err)
	}
	itemsByOrder := make(map[uuid.UUID][]OrderItemResponse, len(rows))
	for _, item := range itemRows {
		itemsByOrder[item.OrderID] = append(itemsByOrder[item.OrderID], OrderItemResponse{
			ID:              item.ID,
			CommittedItemID: item.CommittedItemID,
		})
	}

	for _, row := range rows {
		items := itemsByOrder[row.ID]
		if items == nil {
			items = make([]OrderItemResponse, 0)
		}
		out[row.ServiceSessionID] = append(out[row.ServiceSessionID], OrderResponse{
			ID:                 row.ID,
			OrderDraftID:       row.OrderDraftID,
			SubmittedByStaffID: row.SubmittedByStaffIdentityID,
			SubmittedSessionID: row.SubmittedStaffAccessSessionID,
			SubmittedAt:        row.SubmittedAt,
			Items:              items,
		})
	}
	return out, nil
}

// loadPreparationUnits assembles the Session's Preparation Units.
func loadPreparationUnits(ctx context.Context, q *sqlc.Queries, sessionID uuid.UUID) (
	[]PreparationUnitResponse, error,
) {
	bySession, err := loadPreparationUnitRows(ctx, q, []uuid.UUID{sessionID})
	if err != nil {
		return nil, err
	}
	return preparationUnitResponses(bySession[sessionID])
}

// loadPreparationUnitRows reads the Preparation Units of several Sessions,
// grouped by Session in queue order.
//
// internal/sales reads unit state here and creates units at Submit; every
// state transition belongs to internal/preparation (ADR-024). The read is the
// one query feeding both the live Service Session and the Completed Sale unit
// projections.
func loadPreparationUnitRows(ctx context.Context, q *sqlc.Queries, sessionIDs []uuid.UUID) (
	map[uuid.UUID][]sqlc.ListPreparationUnitsBySessionIDsRow, error,
) {
	rows, err := q.ListPreparationUnitsBySessionIDs(ctx, sessionIDs)
	if err != nil {
		return nil, fmt.Errorf("load preparation units: %w", err)
	}
	out := make(map[uuid.UUID][]sqlc.ListPreparationUnitsBySessionIDsRow, len(sessionIDs))
	for _, row := range rows {
		out[row.ServiceSessionID] = append(out[row.ServiceSessionID], row)
	}
	return out, nil
}

// preparationUnitResponses maps one Session's unit rows. The Remake metadata
// maps once for both projections: originals are STANDARD with a null link, a
// linked replacement is REMAKE pointing at its wasted source.
func preparationUnitResponses(rows []sqlc.ListPreparationUnitsBySessionIDsRow) (
	[]PreparationUnitResponse, error,
) {
	out := make([]PreparationUnitResponse, 0, len(rows))
	for _, row := range rows {
		mods := make([]UnitModifierResponse, 0)
		if len(row.Modifiers) > 0 {
			if err := json.Unmarshal(row.Modifiers, &mods); err != nil {
				return nil, fmt.Errorf("decode preparation unit modifiers: %w", err)
			}
			// A literal JSON null in the column unmarshals to nil; restore the
			// non-nil empty slice the projection contract promises.
			if mods == nil {
				mods = make([]UnitModifierResponse, 0)
			}
		}
		out = append(out, PreparationUnitResponse{
			ID:                        row.ID,
			OrderItemID:               row.OrderItemID,
			UnitNumber:                row.UnitNumber,
			State:                     row.State,
			ServiceNumber:             row.ServiceNumber,
			CategoryName:              row.CategoryName,
			ItemName:                  row.ItemName,
			SizeName:                  nullStringPtr(row.SizeName),
			Modifiers:                 mods,
			PreparationNote:           nullStringPtr(row.PreparationNote),
			QueuedAt:                  row.QueuedAt,
			Priority:                  row.Priority,
			RemakeOfPreparationUnitID: nullUUIDPtr(row.RemakeOfPreparationUnitID),
			StationName:               nullStringPtr(row.StationName),
			SkipKitchenTicket:         row.SkipKitchenTicket,
			PrintLabel:                row.PrintLabel,
		})
	}
	return out, nil
}

// nullUUIDPtr converts a nullable UUID column to an optional id pointer.
func nullUUIDPtr(v uuid.NullUUID) *uuid.UUID {
	if !v.Valid {
		return nil
	}
	id := v.UUID
	return &id
}

// loadSubmittedItems returns the set of Committed Items that have entered an
// Order, which is what a Charge Allocation's `submitted` flag reports.
func loadSubmittedItems(ctx context.Context, q *sqlc.Queries, itemIDs []uuid.UUID) (
	map[uuid.UUID]struct{}, error,
) {
	out := make(map[uuid.UUID]struct{})
	if len(itemIDs) == 0 {
		return out, nil
	}
	rows, err := q.ListSubmittedCommittedItems(ctx, itemIDs)
	if err != nil {
		return nil, fmt.Errorf("load submitted committed items: %w", err)
	}
	for _, id := range rows {
		out[id] = struct{}{}
	}
	return out, nil
}

func loadLineManualDiscounts(ctx context.Context, q *sqlc.Queries, itemIDs []uuid.UUID) (
	map[uuid.UUID]*ManualDiscountResponse, error,
) {
	out := make(map[uuid.UUID]*ManualDiscountResponse, len(itemIDs))
	if len(itemIDs) == 0 {
		return out, nil
	}
	rows, err := q.ListLineManualDiscountsByCommittedItemIDs(ctx, itemIDs)
	if err != nil {
		return nil, fmt.Errorf("load committed item manual discounts: %w", err)
	}
	for _, row := range rows {
		out[row.CommittedItemID.UUID] = &ManualDiscountResponse{
			Kind:   row.Kind,
			Value:  row.Value,
			Reason: row.Reason,
		}
	}
	return out, nil
}
