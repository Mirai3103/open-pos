package guestorder

import (
	"context"
	"fmt"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

// StaffInboxHandler loads the staff POS inbox of pending guest order requests
// and open guest bill calls.
type StaffInboxHandler struct {
	runner *Runner
}

// NewStaffInboxHandler creates a StaffInboxHandler backed by runner.
func NewStaffInboxHandler(runner *Runner) *StaffInboxHandler {
	return &StaffInboxHandler{runner: runner}
}

// Handle returns all PENDING GuestOrderRequests (oldest first) and all OPEN
// GuestBillRequests (oldest first) inside a single REPEATABLE READ snapshot.
func (h *StaffInboxHandler) Handle(ctx context.Context, actor Actor) (StaffInboxResponse, error) {
	return ExecuteRead(ctx, h.runner, actor, CapSalesOperate,
		func(rc ReadContext) (StaffInboxResponse, error) {
			return loadStaffInbox(ctx, rc.Queries)
		})
}

func loadStaffInbox(ctx context.Context, q *sqlc.Queries) (StaffInboxResponse, error) {
	pendingRows, err := q.ListAllPendingGuestOrderRequests(ctx)
	if err != nil {
		return StaffInboxResponse{}, fmt.Errorf("list pending guest order requests: %w", err)
	}

	billRows, err := q.ListAllOpenGuestBillRequests(ctx)
	if err != nil {
		return StaffInboxResponse{}, fmt.Errorf("list open guest bill requests: %w", err)
	}

	// Load active sessions once per unique table appearing in the inbox.
	sessionsByTable := make(map[uuid.UUID][]sqlc.ListOpenServiceSessionIDsForTableRow)
	loadTableSessions := func(tableID uuid.UUID) ([]sqlc.ListOpenServiceSessionIDsForTableRow, error) {
		if existing, ok := sessionsByTable[tableID]; ok {
			return existing, nil
		}
		rows, err := q.ListOpenServiceSessionIDsForTable(ctx, tableID)
		if err != nil {
			return nil, fmt.Errorf("list open service sessions for table %s: %w", tableID, err)
		}
		sessionsByTable[tableID] = rows
		return rows, nil
	}

	for _, r := range pendingRows {
		if _, err := loadTableSessions(r.TableID); err != nil {
			return StaffInboxResponse{}, err
		}
	}

	billSessionIDSet := make(map[uuid.UUID]struct{})
	billSessionIDs := make([]uuid.UUID, 0)
	for _, b := range billRows {
		sessions, err := loadTableSessions(b.TableID)
		if err != nil {
			return StaffInboxResponse{}, err
		}
		for _, sess := range sessions {
			if _, seen := billSessionIDSet[sess.ID]; !seen {
				billSessionIDSet[sess.ID] = struct{}{}
				billSessionIDs = append(billSessionIDs, sess.ID)
			}
		}
	}

	// Batch load items for all pending guest order requests.
	itemsByReqID := make(map[uuid.UUID][]sqlc.GuestOrderRequestItem, len(pendingRows))
	if len(pendingRows) > 0 {
		reqIDs := make([]uuid.UUID, len(pendingRows))
		for i, r := range pendingRows {
			reqIDs[i] = r.ID
		}
		itemRows, err := q.ListGuestOrderRequestItemsByRequestIDs(ctx, reqIDs)
		if err != nil {
			return StaffInboxResponse{}, fmt.Errorf("list pending guest order request items: %w", err)
		}
		for _, row := range itemRows {
			itemsByReqID[row.GuestOrderRequestID] = append(itemsByReqID[row.GuestOrderRequestID], row)
		}
	}

	// Batch load check balances for active sessions on tables with open bill calls.
	unpaidBySession := make(map[uuid.UUID]int64, len(billSessionIDs))
	if len(billSessionIDs) > 0 {
		checkRows, err := q.ListGuestSessionChecksSummary(ctx, billSessionIDs)
		if err != nil {
			return StaffInboxResponse{}, fmt.Errorf("list checks summary for bill requests: %w", err)
		}
		for _, c := range checkRows {
			unpaid := c.ChargeVnd - c.EffectiveReceivedVnd
			if unpaid > 0 {
				unpaidBySession[c.ServiceSessionID] += unpaid
			}
		}
	}

	pendingOrders := make([]StaffInboxOrderResponse, 0, len(pendingRows))
	for _, r := range pendingRows {
		sessions := sessionsByTable[r.TableID]
		activeRefs := make([]StaffInboxActiveSessionRef, 0, len(sessions))
		for _, sess := range sessions {
			activeRefs = append(activeRefs, StaffInboxActiveSessionRef{
				ID:            sess.ID,
				ServiceNumber: sess.ServiceNumber,
				CreatedAt:     sess.CreatedAt,
			})
		}

		items := toGuestOrderRequestItemResponses(itemsByReqID[r.ID])
		pendingOrders = append(pendingOrders, StaffInboxOrderResponse{
			ID:                r.ID,
			TableID:           r.TableID,
			TableName:         r.TableName,
			State:             r.State,
			EstimatedTotalVND: r.EstimatedTotalVnd,
			CreatedAt:         r.CreatedAt,
			ActiveSessions:    activeRefs,
			Items:             items,
		})
	}

	billRequests := make([]StaffInboxBillRequestResponse, 0, len(billRows))
	for _, b := range billRows {
		sessions := sessionsByTable[b.TableID]
		var unpaidTotal int64
		for _, sess := range sessions {
			unpaidTotal += unpaidBySession[sess.ID]
		}
		var activeSessionID *uuid.UUID
		if len(sessions) > 0 {
			id := sessions[0].ID
			activeSessionID = &id
		}
		billRequests = append(billRequests, StaffInboxBillRequestResponse{
			ID:               b.ID,
			TableID:          b.TableID,
			TableName:        b.TableName,
			State:            b.State,
			CreatedAt:        b.CreatedAt,
			UnpaidBalanceVND: unpaidTotal,
			ActiveSessionID:  activeSessionID,
		})
	}

	return StaffInboxResponse{
		PendingOrders: pendingOrders,
		BillRequests:  billRequests,
	}, nil
}

func toGuestOrderRequestItemResponses(items []sqlc.GuestOrderRequestItem) []GuestOrderRequestItemResponse {
	out := make([]GuestOrderRequestItemResponse, 0, len(items))
	for _, it := range items {
		mods := decodeModifierSnapshots(it.ModifierSummarySnapshot)
		optIDs := it.ModifierOptionIds
		if optIDs == nil {
			optIDs = []uuid.UUID{}
		}
		out = append(out, GuestOrderRequestItemResponse{
			ID:                it.ID,
			MenuItemID:        it.MenuItemID,
			ItemName:          it.ItemNameSnapshot,
			SizeID:            nullUUIDPtr(it.SizeID),
			SizeName:          nullStringPtr(it.SizeNameSnapshot),
			ModifierOptionIDs: optIDs,
			Modifiers:         mods,
			Quantity:          it.Quantity,
			UnitPriceVND:      it.UnitPriceVnd,
			LineTotalVND:      it.LineTotalVnd,
			PreparationNote:   it.PreparationNote,
		})
	}
	return out
}
