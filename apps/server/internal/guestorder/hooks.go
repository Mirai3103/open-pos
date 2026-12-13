package guestorder

import (
	"context"
	"fmt"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/hooks"
)

// Subscribe registers Guest Order's reactions to Core POS lifecycle facts on
// bus. The handler honours the hooks contract: it returns only database errors.
func Subscribe(bus *hooks.Bus) {
	if bus == nil {
		return
	}
	bus.OnServiceSessionClosed(acknowledgeBillRequestsWhenTableClears)
}

// acknowledgeBillRequestsWhenTableClears closes any OPEN guest_bill_requests
// on tables that no longer have an active Service Session after a Session closes.
func acknowledgeBillRequestsWhenTableClears(ctx context.Context, q *sqlc.Queries,
	ev hooks.ServiceSessionClosed,
) error {
	for _, tableID := range ev.TableIDs {
		openSessions, err := q.ListOpenServiceSessionIDsForTable(ctx, tableID)
		if err != nil {
			return fmt.Errorf("list open service sessions for table %s: %w", tableID, err)
		}
		if len(openSessions) == 0 {
			if err := q.AcknowledgeOpenBillRequestsForTable(ctx, tableID); err != nil {
				return fmt.Errorf("acknowledge open bill requests for table %s: %w", tableID, err)
			}
		}
	}
	return nil
}
