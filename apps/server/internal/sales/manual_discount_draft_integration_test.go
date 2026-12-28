//go:build integration

package sales_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/checkledger"
	"github.com/Mirai3103/open-pos/apps/server/internal/discount"
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/Mirai3103/open-pos/apps/server/internal/sales"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func (e *salesEnv) setDraftItemDiscount(t *testing.T, sessionID, itemID uuid.UUID,
	kind string, value int64, reason string,
) (sales.ServiceSessionResponse, error) {
	t.Helper()
	_, resp, err := sales.NewSetDraftItemDiscountHandler(e.Runner).Handle(
		context.Background(), e.Actor, sales.SetDraftItemDiscountCommand{
			RequestID:        uuid.New(),
			ServiceSessionID: sessionID,
			DraftItemID:      itemID,
			Kind:             kind,
			Value:            value,
			Reason:           reason,
		})
	return resp, err
}

func (e *salesEnv) removeDraftItemDiscount(t *testing.T, sessionID, itemID uuid.UUID,
) (sales.ServiceSessionResponse, error) {
	t.Helper()
	_, resp, err := sales.NewRemoveDraftItemDiscountHandler(e.Runner).Handle(
		context.Background(), e.Actor, sales.RemoveDraftItemDiscountCommand{
			RequestID:        uuid.New(),
			ServiceSessionID: sessionID,
			DraftItemID:      itemID,
		})
	return resp, err
}

func (e *salesEnv) setDraftBillDiscount(t *testing.T, sessionID uuid.UUID,
	kind string, value int64, reason string,
) (sales.ServiceSessionResponse, error) {
	t.Helper()
	_, resp, err := sales.NewSetDraftBillDiscountHandler(e.Runner).Handle(
		context.Background(), e.Actor, sales.SetDraftBillDiscountCommand{
			RequestID:        uuid.New(),
			ServiceSessionID: sessionID,
			Kind:             kind,
			Value:            value,
			Reason:           reason,
		})
	return resp, err
}

func (e *salesEnv) removeDraftBillDiscount(t *testing.T, sessionID uuid.UUID,
) (sales.ServiceSessionResponse, error) {
	t.Helper()
	_, resp, err := sales.NewRemoveDraftBillDiscountHandler(e.Runner).Handle(
		context.Background(), e.Actor, sales.RemoveDraftBillDiscountCommand{
			RequestID:        uuid.New(),
			ServiceSessionID: sessionID,
		})
	return resp, err
}

func (e *salesEnv) tryCommitWithConfirm(t *testing.T, sessionID uuid.UUID, confirmZero bool,
) (sales.ServiceSessionResponse, error) {
	t.Helper()
	_, resp, err := sales.NewCommitOrderDraftHandler(e.Runner).Handle(
		context.Background(), e.Actor, sales.CommitOrderDraftCommand{
			RequestID:        uuid.New(),
			ServiceSessionID: sessionID,
			ConfirmZero:      confirmZero,
		})
	return resp, err
}

func requireCoded(t *testing.T, err error, status int, code string) {
	t.Helper()
	require.Error(t, err)
	var coded *response.CodedError
	require.ErrorAs(t, sales.MapHTTPError(err), &coded, "err = %v", err)
	assert.Equal(t, status, coded.Status)
	assert.Equal(t, code, coded.Code)
}

func TestDraftLineDiscountEstimateMatchesCommit(t *testing.T) {
	t.Run("spec 3.2 example", func(t *testing.T) {
		env := newSalesEnv(t)
		itemID := seedMenuItem(t, env.DB, "Trà ô long", 35_000)
		env.seedPromotion(t, promoSeed{Scope: "ITEM", Kind: "PERCENT", Value: 10,
			ItemIDs: []uuid.UUID{itemID}})

		session := env.StartTakeaway(t)
		env.AddDraftItem(t, session.ID, itemID, nil)
		env.AddDraftItem(t, session.ID, itemID, nil)

		resp, err := env.setDraftBillDiscount(t, session.ID, "PERCENT", 20, "Khách quen")
		require.NoError(t, err)
		require.NotNil(t, resp.Draft)
		require.NotNil(t, resp.Draft.ManualDiscount)
		assert.Equal(t, &sales.ManualDiscountResponse{
			Kind: "PERCENT", Value: 20, Reason: "Khách quen",
		}, resp.Draft.ManualDiscount)

		estimate := estimateOf(t, env, session.ID)
		assert.Equal(t, int64(70_000), estimate.DraftSubtotalVND)
		assert.Equal(t, []sales.DraftEstimateDiscount{
			{Source: "PROMOTION", PromotionName: "ITEM PERCENT", Scope: "ITEM", AmountVND: 8_000},
			{Source: "MANUAL", PromotionName: discount.ManualBillName, Scope: "BILL", AmountVND: 13_000},
		}, estimate.Discounts)
		assert.Equal(t, int64(49_000), estimate.CheckChargeVND)
		assert.Equal(t, int64(49_000), estimate.AddedChargeVND)

		committed := env.Commit(t, session.ID).Checks[0]
		assert.Equal(t, estimate.CheckChargeVND, committed.ChargeVND)
		assert.Equal(t, int64(21_000), committed.DiscountVND)
	})

	t.Run("line manual discount stacked with item promo and bill manual", func(t *testing.T) {
		env := newSalesEnv(t)
		itemID := seedMenuItem(t, env.DB, "Cà phê đặc biệt", 50_000)
		env.seedPromotion(t, promoSeed{Scope: "ITEM", Kind: "PERCENT", Value: 10,
			ItemIDs: []uuid.UUID{itemID}})

		session := env.StartTakeaway(t)
		added := env.AddDraftItem(t, session.ID, itemID, nil)
		lineID := added.Draft.Items[0].ID

		// 50k - 5k (10% promo) = 45k - 5k (fixed manual) = 40k
		resp, err := env.setDraftItemDiscount(t, session.ID, lineID, "FIXED", 5_000, "Đổ nhẹ")
		require.NoError(t, err)
		require.NotNil(t, resp.Draft.Items[0].ManualDiscount)
		assert.Equal(t, &sales.ManualDiscountResponse{
			Kind: "FIXED", Value: 5_000, Reason: "Đổ nhẹ",
		}, resp.Draft.Items[0].ManualDiscount)

		// 40k - 4k (10% bill manual) = 36k
		_, err = env.setDraftBillDiscount(t, session.ID, "PERCENT", 10, "Ưu đãi")
		require.NoError(t, err)

		estimate := estimateOf(t, env, session.ID)
		assert.Equal(t, []sales.DraftEstimateItem{
			{
				DraftItemID:       lineID,
				DiscountVND:       5_000,
				ManualDiscountVND: 5_000,
				NetVND:            40_000,
			},
		}, estimate.Items)
		assert.Equal(t, []sales.DraftEstimateDiscount{
			{Source: "PROMOTION", PromotionName: "ITEM PERCENT", Scope: "ITEM", AmountVND: 5_000},
			{Source: "MANUAL", PromotionName: discount.ManualItemName, Scope: "ITEM", AmountVND: 5_000},
			{Source: "MANUAL", PromotionName: discount.ManualBillName, Scope: "BILL", AmountVND: 4_000},
		}, estimate.Discounts)
		assert.Equal(t, int64(36_000), estimate.CheckChargeVND)
		assert.Equal(t, int64(36_000), estimate.AddedChargeVND)

		committed := env.Commit(t, session.ID).Checks[0]
		assert.Equal(t, estimate.CheckChargeVND, committed.ChargeVND)
		assert.Equal(t, int64(14_000), committed.DiscountVND)
	})

	t.Run("line manual discount on locked check new line", func(t *testing.T) {
		env := newSalesEnv(t)
		session := env.StartTakeaway(t)
		first := env.commitRound(t, session.ID, env.TeaID).Checks[0] // 20,000
		_, _, err := env.payCash(t, first.ID, 5_000, 5_000)
		require.NoError(t, err)

		env.SeedEditableDraftWithDefaultTarget(t, session.ID)
		added := env.AddDraftItem(t, session.ID, env.CoffeeID, nil) // 25,000
		lineID := added.Draft.Items[0].ID

		_, err = env.setDraftItemDiscount(t, session.ID, lineID, "FIXED", 5_000, "Khách quen")
		require.NoError(t, err)

		estimate := estimateOf(t, env, session.ID)
		assert.Equal(t, int64(40_000), estimate.CheckChargeVND)
		assert.Equal(t, int64(20_000), estimate.AddedChargeVND)

		committed := env.Commit(t, session.ID).Checks[0]
		assert.Equal(t, estimate.CheckChargeVND, committed.ChargeVND)
		assert.Equal(t, int64(5_000), committed.DiscountVND)
	})
}

func TestDiscountedLineDoesNotMerge(t *testing.T) {
	env := newSalesEnv(t)
	session := env.StartTakeaway(t)
	added := env.AddDraftItem(t, session.ID, env.CoffeeID, nil)
	firstID := added.Draft.Items[0].ID

	_, err := env.setDraftItemDiscount(t, session.ID, firstID, "FIXED", 5_000, "Giảm riêng")
	require.NoError(t, err)

	afterSecond := env.AddDraftItem(t, session.ID, env.CoffeeID, nil)
	require.Len(t, afterSecond.Draft.Items, 2, "discounted line must not merge with newly added item")

	var secondID uuid.UUID
	for _, it := range afterSecond.Draft.Items {
		if it.ID != firstID {
			secondID = it.ID
		}
	}
	require.NotEqual(t, uuid.Nil, secondID)

	note := "ít đá"
	_, _, err = sales.NewSetDraftItemNoteHandler(env.Runner).Handle(
		context.Background(), env.Actor, sales.SetDraftItemNoteCommand{
			RequestID:        uuid.New(),
			ServiceSessionID: session.ID,
			DraftItemID:      secondID,
			PreparationNote:  &note,
		})
	require.NoError(t, err)

	_, afterClearNote, err := sales.NewSetDraftItemNoteHandler(env.Runner).Handle(
		context.Background(), env.Actor, sales.SetDraftItemNoteCommand{
			RequestID:        uuid.New(),
			ServiceSessionID: session.ID,
			DraftItemID:      secondID,
			PreparationNote:  nil,
		})
	require.NoError(t, err)
	require.Len(t, afterClearNote.Draft.Items, 2, "editing undiscounted line note back must not merge into discounted line")

	// Also edit the discounted line's note to and from: no unique-index error.
	_, _, err = sales.NewSetDraftItemNoteHandler(env.Runner).Handle(
		context.Background(), env.Actor, sales.SetDraftItemNoteCommand{
			RequestID:        uuid.New(),
			ServiceSessionID: session.ID,
			DraftItemID:      firstID,
			PreparationNote:  &note,
		})
	require.NoError(t, err)

	_, afterFirstClear, err := sales.NewSetDraftItemNoteHandler(env.Runner).Handle(
		context.Background(), env.Actor, sales.SetDraftItemNoteCommand{
			RequestID:        uuid.New(),
			ServiceSessionID: session.ID,
			DraftItemID:      firstID,
			PreparationNote:  nil,
		})
	require.NoError(t, err)
	require.Len(t, afterFirstClear.Draft.Items, 2)
}

func TestDraftBillDiscountMovesToCheck(t *testing.T) {
	env := newSalesEnv(t)
	session := env.StartTakeaway(t)
	env.AddDraftItem(t, session.ID, env.CoffeeID, nil) // 25,000
	draftID := env.GetSessionOK(t, session.ID).Draft.ID

	_, err := env.setDraftBillDiscount(t, session.ID, "FIXED", 5_000, "  Tri ân  ")
	require.NoError(t, err)

	committed := env.Commit(t, session.ID)
	require.Len(t, committed.Checks, 1)
	check := committed.Checks[0]
	assert.Equal(t, int64(20_000), check.ChargeVND)
	assert.Equal(t, int64(5_000), check.DiscountVND)
	require.Len(t, check.Discounts, 1)
	assert.Equal(t, "MANUAL", check.Discounts[0].Source)
	assert.Equal(t, discount.ManualBillName, check.Discounts[0].PromotionName)
	assert.Equal(t, "BILL", check.Discounts[0].Scope)
	assert.Equal(t, int64(5_000), check.Discounts[0].AmountVND)

	var draftCount, checkCount int
	var storedReason string
	var storedStaff uuid.UUID
	require.NoError(t, env.DB.QueryRow(
		`SELECT count(*) FROM manual_discounts WHERE order_draft_id = $1`, draftID).Scan(&draftCount))
	require.NoError(t, env.DB.QueryRow(
		`SELECT count(*) FROM manual_discounts WHERE check_id = $1`, check.ID).Scan(&checkCount))
	require.NoError(t, env.DB.QueryRow(
		`SELECT reason, staff_identity_id FROM manual_discounts WHERE check_id = $1`, check.ID).
		Scan(&storedReason, &storedStaff))
	assert.Zero(t, draftCount, "draft bill discount must be removed on commit")
	assert.Equal(t, 1, checkCount, "check must carry moved bill discount")
	assert.Equal(t, "Tri ân", storedReason)
	assert.Equal(t, env.Actor.StaffID, storedStaff)
}

func TestDraftBillDiscountRefusedWithOpenTarget(t *testing.T) {
	env := newSalesEnv(t)
	session := env.StartTakeaway(t)
	check := env.commitRound(t, session.ID, env.CoffeeID).Checks[0]
	env.SeedEditableDraftWithDefaultTarget(t, session.ID)
	env.AddDraftItem(t, session.ID, env.TeaID, nil)

	// Default target is CURRENT_UNPAID pointing at open unlocked Check.
	_, err := env.setDraftBillDiscount(t, session.ID, "PERCENT", 10, "Không hợp lệ")
	requireCoded(t, err, http.StatusConflict, "DRAFT_DISCOUNT_TARGETS_CHECK")

	// Switching to NEW_CHECK allows draft bill discount.
	env.SetCheckTarget(t, session.ID, sales.CheckTargetNewCheck)
	_, err = env.setDraftBillDiscount(t, session.ID, "PERCENT", 10, "Riêng hóa đơn mới")
	require.NoError(t, err)

	// Switching back to CURRENT_UNPAID while draft has a bill discount is refused.
	_, _, err = sales.NewSetCheckTargetHandler(env.Runner).Handle(
		context.Background(), env.Actor, sales.SetCheckTargetCommand{
			RequestID:        uuid.New(),
			ServiceSessionID: session.ID,
			CheckTarget:      sales.CheckTargetCurrentUnpaid,
		})
	requireCoded(t, err, http.StatusConflict, "DRAFT_DISCOUNT_TARGETS_CHECK")

	// Remove draft bill discount, switch back to CURRENT_UNPAID, lock check via partial payment.
	_, err = env.removeDraftBillDiscount(t, session.ID)
	require.NoError(t, err)
	env.SetCheckTarget(t, session.ID, sales.CheckTargetCurrentUnpaid)
	_, _, err = env.payCash(t, check.ID, 5_000, 5_000)
	require.NoError(t, err)

	_, err = env.setDraftBillDiscount(t, session.ID, "PERCENT", 10, "Hóa đơn đã khóa")
	requireCoded(t, err, http.StatusConflict, "CHECK_DISCOUNTS_LOCKED")

}

func TestManualDiscountRequiresReason(t *testing.T) {
	t.Run("ValidateManualDiscount boundaries", func(t *testing.T) {
		_, err := sales.ValidateManualDiscount("PERCENT", 10, "   ")
		requireCoded(t, err, http.StatusBadRequest, "DISCOUNT_REASON_REQUIRED")

		_, err = sales.ValidateManualDiscount("PERCENT", 10, strings.Repeat("ă", 201))
		requireCoded(t, err, http.StatusBadRequest, "INVALID_MANUAL_DISCOUNT")

		_, err = sales.ValidateManualDiscount("PERCENT", 101, "Quá hạn")
		requireCoded(t, err, http.StatusBadRequest, "INVALID_MANUAL_DISCOUNT")

		_, err = sales.ValidateManualDiscount("PERCENT", 0, "Không hợp lệ")
		requireCoded(t, err, http.StatusBadRequest, "INVALID_MANUAL_DISCOUNT")

		_, err = sales.ValidateManualDiscount("FIXED", 0, "Bằng không")
		requireCoded(t, err, http.StatusBadRequest, "INVALID_MANUAL_DISCOUNT")

		_, err = sales.ValidateManualDiscount("FIXED", -1_000, "Âm")
		requireCoded(t, err, http.StatusBadRequest, "INVALID_MANUAL_DISCOUNT")

		_, err = sales.ValidateManualDiscount("BOGUS", 10, "Sai loại")
		requireCoded(t, err, http.StatusBadRequest, "INVALID_MANUAL_DISCOUNT")

		in, err := sales.ValidateManualDiscount("PERCENT", 100, "  "+strings.Repeat("ă", 200)+"  ")
		require.NoError(t, err)
		assert.Equal(t, "PERCENT", in.Kind)
		assert.Equal(t, int64(100), in.Value)
		assert.Equal(t, strings.Repeat("ă", 200), in.Reason)
	})

	t.Run("handlers refuse invalid discounts", func(t *testing.T) {
		env := newSalesEnv(t)
		session := env.StartTakeaway(t)
		added := env.AddDraftItem(t, session.ID, env.CoffeeID, nil)
		itemID := added.Draft.Items[0].ID

		_, err := env.setDraftItemDiscount(t, session.ID, itemID, "PERCENT", 10, "   ")
		requireCoded(t, err, http.StatusBadRequest, "DISCOUNT_REASON_REQUIRED")

		_, err = env.setDraftBillDiscount(t, session.ID, "PERCENT", 101, "Quá 100")
		requireCoded(t, err, http.StatusBadRequest, "INVALID_MANUAL_DISCOUNT")

		_, err = env.setDraftItemDiscount(t, session.ID, itemID, "FIXED", 0, "Bằng 0")
		requireCoded(t, err, http.StatusBadRequest, "INVALID_MANUAL_DISCOUNT")
	})
}

func TestFullDraftLineDiscountNeedsConfirmation(t *testing.T) {
	env := newSalesEnv(t)
	session := env.StartTakeaway(t)
	env.AddDraftItem(t, session.ID, env.CoffeeID, nil)
	itemID := env.GetSessionOK(t, session.ID).Draft.Items[0].ID
	_, err := env.setDraftItemDiscount(t, session.ID, itemID, "PERCENT", 100, "Tặng khách")
	require.NoError(t, err)

	_, err = env.tryCommitWithConfirm(t, session.ID, false)
	requireCoded(t, err, http.StatusConflict, "DISCOUNT_ZERO_UNCONFIRMED")
	committed, err := env.tryCommitWithConfirm(t, session.ID, true)
	require.NoError(t, err)
	assert.Equal(t, sales.CheckStateSettled, committed.Checks[0].State)
}

func TestFullDraftDiscountSettlesAtCommit(t *testing.T) {
	env := newSalesEnv(t)
	session := env.StartTakeaway(t)
	env.AddDraftItem(t, session.ID, env.CoffeeID, nil)

	_, err := env.setDraftBillDiscount(t, session.ID, "PERCENT", 100, "Tặng khách")
	require.NoError(t, err)

	// Without confirm_zero: refused and rolled back.
	_, err = env.tryCommitWithConfirm(t, session.ID, false)
	requireCoded(t, err, http.StatusConflict, "DISCOUNT_ZERO_UNCONFIRMED")

	stillOpen := env.GetSessionOK(t, session.ID)
	assert.Empty(t, stillOpen.Checks, "nothing must be committed on rollback")
	require.NotNil(t, stillOpen.Draft)
	assert.Equal(t, sales.DraftStateEditable, stillOpen.Draft.State)
	require.NotNil(t, stillOpen.Draft.ManualDiscount)

	// With confirm_zero: commits and settles at 0.
	committed, err := env.tryCommitWithConfirm(t, session.ID, true)
	require.NoError(t, err)
	require.Len(t, committed.Checks, 1)
	check := committed.Checks[0]
	assert.Equal(t, sales.CheckStateSettled, check.State)
	assert.Zero(t, check.ChargeVND)
	assert.Equal(t, int64(25_000), check.DiscountVND)
	assert.True(t, isLocked(t, env, check.ID))
	assert.Equal(t, 1, env.countAuditEventsForCheck(t, sales.EventCheckSettled, check.ID))
}

func TestEmptiedDraftDropsBillDiscount(t *testing.T) {
	t.Run("remove last item drops bill discount and guest round gets none", func(t *testing.T) {
		env := newSalesEnv(t)
		slices := sales.NewSlices(env.DB, env.Queries)

		// Open dine-in session on env.TableID.
		_, session, err := slices.StartDineIn.Handle(context.Background(), env.Actor,
			sales.StartDineInSessionCommand{
				RequestID: uuid.New(),
				TableIDs:  []uuid.UUID{env.TableID},
			})
		require.NoError(t, err)

		// Empty draft cannot take a bill discount.
		_, err = env.setDraftBillDiscount(t, session.ID, "PERCENT", 50, "Rỗng")
		requireCoded(t, err, http.StatusConflict, "EMPTY_DRAFT")

		added := env.AddDraftItem(t, session.ID, env.CoffeeID, nil)
		itemID := added.Draft.Items[0].ID
		draftID := added.Draft.ID

		_, err = env.setDraftBillDiscount(t, session.ID, "PERCENT", 50, "Sẽ xóa món")
		require.NoError(t, err)

		_, afterRemove, err := slices.RemoveDraftItem.Handle(context.Background(), env.Actor,
			sales.RemoveDraftItemCommand{
				RequestID:        uuid.New(),
				ServiceSessionID: session.ID,
				DraftItemID:      itemID,
			})
		require.NoError(t, err)
		assert.Nil(t, afterRemove.Draft.ManualDiscount)

		var billRows int
		require.NoError(t, env.DB.QueryRow(
			`SELECT count(*) FROM manual_discounts WHERE order_draft_id = $1`, draftID).Scan(&billRows))
		assert.Zero(t, billRows)

		// Now accept a guest round on the same table session: must have no discount.
		tx, err := env.DB.BeginTx(context.Background(), nil)
		require.NoError(t, err)
		defer func() { _ = tx.Rollback() }()
		qtx := env.Queries.WithTx(tx)
		res, err := slices.AcceptGuestOrderRound(context.Background(), qtx, env.Actor,
			sales.AcceptGuestRoundInput{
				TableID:                env.TableID,
				TargetServiceSessionID: &session.ID,
				Items: []sales.GuestRoundItemInput{
					{MenuItemID: env.TeaID, Quantity: 1},
				},
				SubmittedAt: time.Now(),
			})
		require.NoError(t, err)
		require.NoError(t, tx.Commit())

		got := env.GetSessionOK(t, res.ServiceSessionID)
		require.Len(t, got.Checks, 1)
		assert.Equal(t, int64(20_000), got.Checks[0].ChargeVND)
		assert.Zero(t, got.Checks[0].DiscountVND)
		assert.Empty(t, got.Checks[0].Discounts)
	})

	t.Run("clear draft drops bill discount", func(t *testing.T) {
		env := newSalesEnv(t)
		session := env.StartTakeaway(t)
		added := env.AddDraftItem(t, session.ID, env.CoffeeID, nil)
		draftID := added.Draft.ID

		_, err := env.setDraftBillDiscount(t, session.ID, "FIXED", 5_000, "Sẽ xóa hết")
		require.NoError(t, err)

		_, cleared, err := sales.NewClearOrderDraftHandler(env.Runner).Handle(
			context.Background(), env.Actor, sales.ClearOrderDraftCommand{
				RequestID:        uuid.New(),
				ServiceSessionID: session.ID,
			})
		require.NoError(t, err)
		assert.Nil(t, cleared.Draft.ManualDiscount)

		var billRows int
		require.NoError(t, env.DB.QueryRow(
			`SELECT count(*) FROM manual_discounts WHERE order_draft_id = $1`, draftID).Scan(&billRows))
		assert.Zero(t, billRows)
	})
}

func TestCommitRefusesConflictingBillDiscount(t *testing.T) {
	t.Run("target check gains its own bill discount", func(t *testing.T) {
		env := newSalesEnv(t)
		session := env.StartTakeaway(t)
		env.AddDraftItem(t, session.ID, env.CoffeeID, nil)

		// No open check yet, so draft bill discount is allowed.
		_, err := env.setDraftBillDiscount(t, session.ID, "FIXED", 5_000, "Giảm draft")
		require.NoError(t, err)

		// Simulate an open check appearing on the session with its own bill discount.
		var checkID uuid.UUID
		require.NoError(t, env.DB.QueryRow(`
			INSERT INTO checks (service_session_id, created_at, discount_evaluated_at)
			VALUES ($1, now(), now()) RETURNING id`, session.ID).Scan(&checkID))
		tx, err := env.DB.BeginTx(context.Background(), nil)
		require.NoError(t, err)
		qtx := env.Queries.WithTx(tx)
		check, err := checkledger.Open(context.Background(), qtx, checkID)
		require.NoError(t, err)
		require.NoError(t, check.SetBillDiscount(context.Background(),
			checkledger.ManualInput{Kind: "FIXED", Value: 2_000, Reason: "Giảm hóa đơn"},
			checkledger.Evidence{StaffID: env.Actor.StaffID, AccessSessionID: env.Actor.SessionID, At: time.Now()}))
		require.NoError(t, tx.Commit())

		_, err = env.TryCommit(t, session.ID)
		requireCoded(t, err, http.StatusConflict, "DRAFT_DISCOUNT_CONFLICT")
	})

	t.Run("target check becomes locked after draft was discounted", func(t *testing.T) {
		env := newSalesEnv(t)
		session := env.StartTakeaway(t)
		env.AddDraftItem(t, session.ID, env.CoffeeID, nil)

		_, err := env.setDraftBillDiscount(t, session.ID, "FIXED", 5_000, "Giảm draft")
		require.NoError(t, err)

		// Simulate an open locked check appearing on the session.
		env.exec(t, `
			INSERT INTO checks (service_session_id, created_at, discount_evaluated_at, discounts_locked_at)
			VALUES ($1, now(), now(), now())`, session.ID)

		_, err = env.TryCommit(t, session.ID)
		requireCoded(t, err, http.StatusConflict, "DRAFT_DISCOUNT_CONFLICT")
	})
}

func TestRemovingLineDiscountMergesTwinLine(t *testing.T) {
	env := newSalesEnv(t)
	session := env.StartTakeaway(t)
	added := env.AddDraftItem(t, session.ID, env.CoffeeID, nil)
	firstID := added.Draft.Items[0].ID

	_, err := env.setDraftItemDiscount(t, session.ID, firstID, "FIXED", 5_000, "Tách dòng")
	require.NoError(t, err)

	afterSecond := env.AddDraftItem(t, session.ID, env.CoffeeID, nil)
	require.Len(t, afterSecond.Draft.Items, 2)
	var secondID uuid.UUID
	for _, it := range afterSecond.Draft.Items {
		if it.ID != firstID {
			secondID = it.ID
		}
	}
	qty := int32(2)
	_, _, err = sales.NewSetDraftItemQuantityHandler(env.Runner).Handle(
		context.Background(), env.Actor, sales.SetDraftItemQuantityCommand{
			RequestID:        uuid.New(),
			ServiceSessionID: session.ID,
			DraftItemID:      secondID,
			Quantity:         &qty,
		})
	require.NoError(t, err)

	afterRemove, err := env.removeDraftItemDiscount(t, session.ID, firstID)
	require.NoError(t, err)
	require.Len(t, afterRemove.Draft.Items, 1, "twin undiscounted lines must merge")
	assert.Equal(t, secondID, afterRemove.Draft.Items[0].ID)
	assert.Equal(t, int32(3), afterRemove.Draft.Items[0].Quantity)
	assert.Nil(t, afterRemove.Draft.Items[0].ManualDiscount)

	assert.Equal(t, 1, env.countAuditEvents(t, sales.EventDraftItemsMerged))
	assert.Equal(t, 1, env.countAuditEvents(t, sales.EventManualDiscountRemoved))

	var details []byte
	require.NoError(t, env.DB.QueryRow(`SELECT details FROM audit_events WHERE event_type = $1`,
		sales.EventManualDiscountRemoved).Scan(&details))
	var payload map[string]any
	require.NoError(t, json.Unmarshal(details, &payload))
	assert.Equal(t, "ITEM", payload["scope"])
	assert.Equal(t, firstID.String(), payload["target_id"])
}

// A table merge can bring an open bill under a draft that already carries a
// discount. Sending is refused then, so removing that discount must work.
func TestDraftBillDiscountRemovableAfterTableMerge(t *testing.T) {
	for _, tc := range []struct {
		name, refusal string
		locked        bool
		estimateVND   int64
	}{
		{name: "open bill with its own discount", refusal: "DRAFT_DISCOUNT_CONFLICT", estimateVND: 140_000},
		{name: "locked bill", refusal: "DRAFT_DISCOUNT_CONFLICT", locked: true, estimateVND: 150_000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := newSalesEnv(t)
			menu := seedDiscountMenu(t, env) // coffee 50k, cake 100k
			into := env.StartDineIn(t, env.TableID)
			env.AddDraftItem(t, into.ID, menu.coffee, nil)
			_, err := env.setDraftBillDiscount(t, into.ID, "PERCENT", 20, "Bàn 1")
			require.NoError(t, err)

			other := env.dineIn(t, seedTable(t, env.DB, "Bàn 2"), menu.cake)
			checkID := env.soleCheckID(t, other.ID)
			if tc.locked {
				env.lockCheck(t, checkID)
			} else {
				env.setCheckDiscountAs(t, env.Actor, checkID, "FIXED", 10_000, "Bàn 2")
			}
			_, _, err = env.mergeSessions(t, other.ID, into.ID)
			require.NoError(t, err)

			// The estimate shows what Commit would charge: the bill keeps its own
			// discount and the draft's is not added beside it.
			estimate := env.GetSessionOK(t, into.ID).Draft.Estimate
			require.NotNil(t, estimate)
			assert.Equal(t, tc.estimateVND, estimate.CheckChargeVND)

			_, err = env.tryCommitWithConfirm(t, into.ID, false)
			requireCoded(t, err, http.StatusConflict, tc.refusal)

			after, err := env.removeDraftBillDiscount(t, into.ID)
			require.NoError(t, err)
			assert.Nil(t, after.Draft.ManualDiscount)
			_, err = env.tryCommitWithConfirm(t, into.ID, false)
			require.NoError(t, err)
		})
	}
}
