//go:build integration

package guestorder_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/guestorder"
	"github.com/Mirai3103/open-pos/apps/server/internal/testdb/fixtures"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// A round submitted at 14:55 and accepted outside the window keeps the
// 11:00-15:00 discount. The submission is moved to yesterday, so the moment of
// acceptance can never satisfy the window.
func TestAcceptRound_UsesGuestSubmissionTime(t *testing.T) {
	h := newStaffTestHarness(t)
	ctx := context.Background()
	cashierToken, cashierID := h.signIn(t, []string{auth.RoleCashier})
	setGuestFeature(t, true)
	shiftID := fixtures.OpenShift(t, h.q, cashierID)
	cleanupShiftAndSessions(t, shiftID)
	cat := seedTestCatalog(t, h.q)
	_, tok := createTableWithToken(t, h.q, "Discount "+uuid.NewString()[:6])

	cafe := time.FixedZone("UTC+7", 7*60*60)
	yesterday := time.Now().In(cafe).AddDate(0, 0, -1)
	submittedAt := time.Date(yesterday.Year(), yesterday.Month(), yesterday.Day(), 14, 55, 0, 0, cafe)
	weekday := int(submittedAt.Weekday())
	if weekday == 0 {
		weekday = 7
	}
	var campaignID, promotionID uuid.UUID
	require.NoError(t, guestorderTestDB.QueryRowContext(ctx, `INSERT INTO promotion_campaigns
		(name, starts_on) VALUES ('Lunch', '2020-01-01') RETURNING id`).Scan(&campaignID))
	// Other tests share this database, so the Campaign is switched off again.
	t.Cleanup(func() {
		_, _ = guestorderTestDB.ExecContext(context.Background(),
			`UPDATE promotion_campaigns SET enabled = FALSE WHERE id = $1`, campaignID)
	})
	require.NoError(t, guestorderTestDB.QueryRowContext(ctx, `INSERT INTO promotions
		(campaign_id, name, scope, kind, value) VALUES ($1, 'Lunch', 'ITEM', 'FIXED', 5000)
		RETURNING id`, campaignID).Scan(&promotionID))
	_, err := guestorderTestDB.ExecContext(ctx, `INSERT INTO promotion_target_items
		(promotion_id, item_id) VALUES ($1, $2)`, promotionID, cat.directItemID)
	require.NoError(t, err)
	_, err = guestorderTestDB.ExecContext(ctx, `INSERT INTO promotion_windows
		(promotion_id, weekday, start_minute, end_minute) VALUES ($1, $2, 660, 900)`,
		promotionID, weekday)
	require.NoError(t, err)

	rec := h.doRequest(t, http.MethodPost, "/api/v1/guest/t/"+tok+"/orders", "", "10.0.9.1:1234",
		guestorder.SubmitGuestOrderInput{
			ClientRequestID: "discount-round-1",
			Items: []guestorder.SubmitGuestOrderItemInput{
				{MenuItemID: cat.directItemID, Quantity: 2},
			},
		})
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	_, submitted := decodeEnvelope[guestorder.GuestOrderRequestResponse](t, rec)
	_, err = guestorderTestDB.ExecContext(ctx,
		`UPDATE guest_order_requests SET created_at = $2 WHERE id = $1`, submitted.ID, submittedAt)
	require.NoError(t, err)

	rec = h.doRequest(t, http.MethodPost, "/api/v1/guest-orders/"+submitted.ID.String()+"/confirm",
		cashierToken, "", guestorder.ConfirmGuestOrderCommand{RequestID: uuid.New()})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	_, confirmed := decodeEnvelope[guestorder.ConfirmGuestOrderResponse](t, rec)

	var charge, discountVND int64
	var eligibleAt, evaluatedAt time.Time
	require.NoError(t, guestorderTestDB.QueryRowContext(ctx, `
		SELECT c.charge_vnd, c.discount_evaluated_at,
		       (SELECT COALESCE(sum(a.amount_vnd), 0) FROM check_discounts AS d
		        JOIN check_discount_allocations AS a ON a.check_discount_id = d.id
		        WHERE d.check_id = c.id),
		       (SELECT min(ci.promotion_eligible_at) FROM charge_allocations AS ca
		        JOIN committed_items AS ci ON ci.id = ca.committed_item_id
		        WHERE ca.check_id = c.id)
		FROM checks AS c WHERE c.service_session_id = $1`,
		confirmed.ServiceSessionID).Scan(&charge, &evaluatedAt, &discountVND, &eligibleAt))
	require.Equal(t, int64(10_000), discountVND)
	require.Equal(t, int64(60_000), charge)
	require.WithinDuration(t, submittedAt, eligibleAt, time.Second)
	require.WithinDuration(t, submittedAt, evaluatedAt, time.Second)
}
