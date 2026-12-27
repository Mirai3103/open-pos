//go:build integration

package guestorder_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/guestorder"
	"github.com/Mirai3103/open-pos/apps/server/internal/testdb/fixtures"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// discountedTable submits two units of the 35,000 item against a table while a
// 5,000-per-unit Promotion runs.
type discountedTable struct {
	h            *staffTestHarness
	cashierToken string
	token        string
	requestID    uuid.UUID
}

func newDiscountedTable(t *testing.T) discountedTable {
	t.Helper()
	h := newStaffTestHarness(t)
	ctx := context.Background()
	cashierToken, cashierID := h.signIn(t, []string{auth.RoleCashier})
	setGuestFeature(t, true)
	shiftID := fixtures.OpenShift(t, h.q, cashierID)
	cleanupShiftAndSessions(t, shiftID)
	cat := seedTestCatalog(t, h.q)
	_, tok := createTableWithToken(t, h.q, "Discount "+uuid.NewString()[:6])

	var campaignID, promotionID uuid.UUID
	require.NoError(t, guestorderTestDB.QueryRowContext(ctx, `INSERT INTO promotion_campaigns
		(name, starts_on) VALUES ('Opening', '2020-01-01') RETURNING id`).Scan(&campaignID))
	// Other tests share this database, so the Campaign is switched off again.
	t.Cleanup(func() {
		_, _ = guestorderTestDB.ExecContext(context.Background(),
			`UPDATE promotion_campaigns SET enabled = FALSE WHERE id = $1`, campaignID)
	})
	require.NoError(t, guestorderTestDB.QueryRowContext(ctx, `INSERT INTO promotions
		(campaign_id, name, scope, kind, value) VALUES ($1, 'Opening 5k', 'ITEM', 'FIXED', 5000)
		RETURNING id`, campaignID).Scan(&promotionID))
	_, err := guestorderTestDB.ExecContext(ctx, `INSERT INTO promotion_target_items
		(promotion_id, item_id) VALUES ($1, $2)`, promotionID, cat.directItemID)
	require.NoError(t, err)

	rec := h.doRequest(t, http.MethodPost, "/api/v1/guest/t/"+tok+"/orders", "", "10.0.9.2:1234",
		guestorder.SubmitGuestOrderInput{
			ClientRequestID: "discount-status-1",
			Items: []guestorder.SubmitGuestOrderItemInput{
				{MenuItemID: cat.directItemID, Quantity: 2},
			},
		})
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	_, submitted := decodeEnvelope[guestorder.GuestOrderRequestResponse](t, rec)
	return discountedTable{h: h, cashierToken: cashierToken, token: tok, requestID: submitted.ID}
}

func (d discountedTable) status(t *testing.T) guestorder.GuestTableStatusResponse {
	t.Helper()
	status, err := guestorder.NewGuestService(guestorderTestDB, d.h.q, nil).
		GetGuestTableStatus(context.Background(), d.token)
	require.NoError(t, err)
	return status
}

func TestGuestStatus_ShowsDiscountedTotalAndLines(t *testing.T) {
	d := newDiscountedTable(t)
	rec := d.h.doRequest(t, http.MethodPost, "/api/v1/guest-orders/"+d.requestID.String()+"/confirm",
		d.cashierToken, "", guestorder.ConfirmGuestOrderCommand{RequestID: uuid.New()})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	status := d.status(t)

	require.Equal(t, int64(60_000), status.Totals.ConfirmedTotalVND)
	require.Equal(t, int64(10_000), status.Totals.DiscountVND)
	require.Len(t, status.ActiveSessions, 1)
	require.Equal(t, []guestorder.GuestDiscountResponse{{PromotionName: "Opening 5k", AmountVND: 10_000}},
		status.ActiveSessions[0].Discounts)
}

func TestGuestStatus_PendingStaysAtMenuPrice(t *testing.T) {
	status := newDiscountedTable(t).status(t)

	require.Equal(t, int64(70_000), status.Totals.PendingTotalVND)
	require.Zero(t, status.Totals.DiscountVND)
	require.Len(t, status.PendingRequests, 1)
	require.Equal(t, int64(70_000), status.PendingRequests[0].EstimatedTotalVND)
}
