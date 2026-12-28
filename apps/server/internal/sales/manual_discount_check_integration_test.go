//go:build integration

package sales_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/discount"
	"github.com/Mirai3103/open-pos/apps/server/internal/sales"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func (e *salesEnv) setCheckDiscountWithRequestID(t *testing.T, requestID, checkID uuid.UUID,
	kind string, value int64, reason string, confirmZero bool,
) (sales.ServiceSessionResponse, error) {
	t.Helper()
	_, resp, err := sales.NewSetCheckDiscountHandler(e.Runner).Handle(
		context.Background(), e.Actor, sales.SetCheckDiscountCommand{
			RequestID:   requestID,
			CheckID:     checkID,
			Kind:        kind,
			Value:       value,
			Reason:      reason,
			ConfirmZero: confirmZero,
		})
	return resp, err
}

func (e *salesEnv) removeCheckDiscount(t *testing.T, checkID uuid.UUID,
) (sales.ServiceSessionResponse, error) {
	t.Helper()
	_, resp, err := sales.NewRemoveCheckDiscountHandler(e.Runner).Handle(
		context.Background(), e.Actor, sales.RemoveCheckDiscountCommand{
			RequestID: uuid.New(),
			CheckID:   checkID,
		})
	return resp, err
}

func (e *salesEnv) setCommittedItemDiscount(t *testing.T, sessionID, committedItemID uuid.UUID,
	kind string, value int64, reason string, confirmZero bool,
) (sales.ServiceSessionResponse, error) {
	t.Helper()
	_, resp, err := sales.NewSetCommittedItemDiscountHandler(e.Runner).Handle(
		context.Background(), e.Actor, sales.SetCommittedItemDiscountCommand{
			RequestID:        uuid.New(),
			ServiceSessionID: sessionID,
			CommittedItemID:  committedItemID,
			Kind:             kind,
			Value:            value,
			Reason:           reason,
			ConfirmZero:      confirmZero,
		})
	return resp, err
}

func (e *salesEnv) removeCommittedItemDiscount(t *testing.T, sessionID, committedItemID uuid.UUID,
) (sales.ServiceSessionResponse, error) {
	t.Helper()
	_, resp, err := sales.NewRemoveCommittedItemDiscountHandler(e.Runner).Handle(
		context.Background(), e.Actor, sales.RemoveCommittedItemDiscountCommand{
			RequestID:        uuid.New(),
			ServiceSessionID: sessionID,
			CommittedItemID:  committedItemID,
		})
	return resp, err
}

func findCheck(t *testing.T, session sales.ServiceSessionResponse, checkID uuid.UUID) sales.CheckResponse {
	t.Helper()
	for _, c := range session.Checks {
		if c.ID == checkID {
			return c
		}
	}
	t.Fatalf("check %s not found in session %s", checkID, session.ID)
	return sales.CheckResponse{}
}

func TestCheckDiscountAfterSend(t *testing.T) {
	env := newSalesEnv(t)
	committed := env.commitDineInDraftWithQuantity(t, 2) // 2 x 25,000 = 50,000
	session := env.Submit(t, committed.ID)
	require.Len(t, session.Checks, 1)
	check := session.Checks[0]
	require.Equal(t, int64(50_000), check.ChargeVND)

	// PUT PERCENT 20 -> 40,000.
	updated, err := env.setCheckDiscountWithRequestID(t, uuid.New(), check.ID, "PERCENT", 20, "  Khách quen  ", false)
	require.NoError(t, err)
	got := findCheck(t, updated, check.ID)
	assert.Equal(t, int64(40_000), got.ChargeVND)
	assert.Equal(t, int64(10_000), got.DiscountVND)
	require.Equal(t, &sales.ManualDiscountResponse{
		Kind:   "PERCENT",
		Value:  20,
		Reason: "Khách quen",
	}, got.ManualDiscount)
	require.Len(t, got.Discounts, 1)
	assert.Equal(t, "MANUAL", got.Discounts[0].Source)
	assert.Equal(t, discount.ManualBillName, got.Discounts[0].PromotionName)
	assert.Equal(t, "BILL", got.Discounts[0].Scope)
	assert.Equal(t, int64(10_000), got.Discounts[0].AmountVND)

	// Audit row written for SET.
	var setDetailsRaw []byte
	require.NoError(t, env.DB.QueryRow(
		`SELECT details FROM audit_events WHERE event_type = $1`,
		sales.EventManualDiscountSet,
	).Scan(&setDetailsRaw))
	var setDetails struct {
		ServiceSessionID uuid.UUID `json:"service_session_id"`
		Scope            string    `json:"scope"`
		TargetID         uuid.UUID `json:"target_id"`
		Kind             string    `json:"kind"`
		Value            int64     `json:"value"`
		Reason           string    `json:"reason"`
		Previous         any       `json:"previous"`
	}
	require.NoError(t, json.Unmarshal(setDetailsRaw, &setDetails))
	assert.Equal(t, session.ID, setDetails.ServiceSessionID)
	assert.Equal(t, "BILL", setDetails.Scope)
	assert.Equal(t, check.ID, setDetails.TargetID)
	assert.Equal(t, "PERCENT", setDetails.Kind)
	assert.Equal(t, int64(20), setDetails.Value)
	assert.Equal(t, "Khách quen", setDetails.Reason)
	assert.Nil(t, setDetails.Previous)

	// DELETE removes it and restores charge.
	afterDel, err := env.removeCheckDiscount(t, check.ID)
	require.NoError(t, err)
	restored := findCheck(t, afterDel, check.ID)
	assert.Equal(t, int64(50_000), restored.ChargeVND)
	assert.Zero(t, restored.DiscountVND)
	assert.Nil(t, restored.ManualDiscount)
	assert.Empty(t, restored.Discounts)

	// Audit row written for REMOVED.
	var remDetailsRaw []byte
	require.NoError(t, env.DB.QueryRow(
		`SELECT details FROM audit_events WHERE event_type = $1`,
		sales.EventManualDiscountRemoved,
	).Scan(&remDetailsRaw))
	var remDetails struct {
		ServiceSessionID uuid.UUID `json:"service_session_id"`
		Scope            string    `json:"scope"`
		TargetID         uuid.UUID `json:"target_id"`
		Previous         struct {
			Kind   string `json:"kind"`
			Value  int64  `json:"value"`
			Reason string `json:"reason"`
		} `json:"previous"`
	}
	require.NoError(t, json.Unmarshal(remDetailsRaw, &remDetails))
	assert.Equal(t, session.ID, remDetails.ServiceSessionID)
	assert.Equal(t, "BILL", remDetails.Scope)
	assert.Equal(t, check.ID, remDetails.TargetID)
	assert.Equal(t, "PERCENT", remDetails.Previous.Kind)
	assert.Equal(t, int64(20), remDetails.Previous.Value)
	assert.Equal(t, "Khách quen", remDetails.Previous.Reason)
}

func TestCheckDiscountReplayIsIdempotent(t *testing.T) {
	env := newSalesEnv(t)
	session := env.commitDineInDraftWithQuantity(t, 2) // 50,000
	check := session.Checks[0]

	reqID := uuid.New()
	first, err := env.setCheckDiscountWithRequestID(t, reqID, check.ID, "FIXED", 10_000, "Tri ân", false)
	require.NoError(t, err)
	second, err := env.setCheckDiscountWithRequestID(t, reqID, check.ID, "FIXED", 10_000, "Tri ân", false)
	require.NoError(t, err)

	// As JSON: a replay is decoded from storage, so its times carry another
	// *Location than the live ones when the server runs in UTC.
	firstJSON, err := json.Marshal(first)
	require.NoError(t, err)
	secondJSON, err := json.Marshal(second)
	require.NoError(t, err)
	assert.JSONEq(t, string(firstJSON), string(secondJSON))
	assert.Equal(t, int64(40_000), findCheck(t, second, check.ID).ChargeVND)

	var rowCount int
	require.NoError(t, env.DB.QueryRow(
		`SELECT count(*) FROM manual_discounts WHERE check_id = $1`, check.ID,
	).Scan(&rowCount))
	assert.Equal(t, 1, rowCount)
	assert.Equal(t, 1, env.countAuditEvents(t, sales.EventManualDiscountSet))
}

func TestCheckDiscountAfterPaymentRefused(t *testing.T) {
	env := newSalesEnv(t)
	session := env.commitDineInDraftWithQuantity(t, 2) // 50,000
	check := session.Checks[0]

	// Apply a discount first so DELETE is also meaningful after payment locks it.
	_, err := env.setCheckDiscountWithRequestID(t, uuid.New(), check.ID, "FIXED", 5_000, "Ban đầu", false)
	require.NoError(t, err)

	// Partial cash payment of 10,000 locks the Check.
	_, _, err = env.payCash(t, check.ID, 10_000, 10_000)
	require.NoError(t, err)

	// PUT refused.
	_, err = env.setCheckDiscountWithRequestID(t, uuid.New(), check.ID, "PERCENT", 20, "Muộn", false)
	requireCoded(t, err, http.StatusConflict, "CHECK_DISCOUNTS_LOCKED")

	// DELETE refused.
	_, err = env.removeCheckDiscount(t, check.ID)
	requireCoded(t, err, http.StatusConflict, "CHECK_DISCOUNTS_LOCKED")

	after := env.GetSessionOK(t, session.ID)
	got := findCheck(t, after, check.ID)
	assert.Equal(t, int64(45_000), got.ChargeVND)
	assert.Equal(t, int64(10_000), got.EffectiveReceivedVND)
	assert.Equal(t, int64(35_000), got.BalanceVND)
	require.Equal(t, &sales.ManualDiscountResponse{
		Kind:   "FIXED",
		Value:  5_000,
		Reason: "Ban đầu",
	}, got.ManualDiscount)
}

func TestLineDiscountAcrossSplitWithPaidCheck(t *testing.T) {
	t.Run("unlocked split reprices both checks", func(t *testing.T) {
		env := newSalesEnv(t)
		session := env.commitDineInDraftWithQuantity(t, 2) // 2 x 25,000 = 50,000
		sourceCheck := session.Checks[0]
		committedItemID := sourceCheck.Allocations[0].CommittedItemID

		// Split 1 unit to a new Check -> 25,000 on each Check.
		splitResp, _, err := env.splitToNewCheck(t, sourceCheck.ID, []sales.SplitItem{
			{CommittedItemID: committedItemID, Quantity: 1},
		})
		require.NoError(t, err)
		require.Len(t, splitResp.Checks, 2)
		checkA := splitResp.Checks[0].ID
		checkB := splitResp.Checks[1].ID

		// PUT line discount 20% -> 20,000 on each Check (5,000 off each unit).
		updated, err := env.setCommittedItemDiscount(t, session.ID, committedItemID, "PERCENT", 20, "  Món lỗi  ", false)
		require.NoError(t, err)
		gotA := findCheck(t, updated, checkA)
		gotB := findCheck(t, updated, checkB)
		assert.Equal(t, int64(20_000), gotA.ChargeVND)
		assert.Equal(t, int64(20_000), gotB.ChargeVND)
		wantManual := &sales.ManualDiscountResponse{Kind: "PERCENT", Value: 20, Reason: "Món lỗi"}
		assert.Equal(t, wantManual, gotA.Allocations[0].ManualDiscount)
		assert.Equal(t, wantManual, gotB.Allocations[0].ManualDiscount)

		// DELETE line discount restores both Checks to 25,000.
		afterDel, err := env.removeCommittedItemDiscount(t, session.ID, committedItemID)
		require.NoError(t, err)
		delA := findCheck(t, afterDel, checkA)
		delB := findCheck(t, afterDel, checkB)
		assert.Equal(t, int64(25_000), delA.ChargeVND)
		assert.Equal(t, int64(25_000), delB.ChargeVND)
		assert.Nil(t, delA.Allocations[0].ManualDiscount)
		assert.Nil(t, delB.Allocations[0].ManualDiscount)
	})

	t.Run("one check paid refuses whole command with nothing half-applied", func(t *testing.T) {
		env := newSalesEnv(t)
		session := env.commitDineInDraftWithQuantity(t, 2) // 2 x 25,000 = 50,000
		sourceCheck := session.Checks[0]
		committedItemID := sourceCheck.Allocations[0].CommittedItemID

		splitResp, _, err := env.splitToNewCheck(t, sourceCheck.ID, []sales.SplitItem{
			{CommittedItemID: committedItemID, Quantity: 1},
		})
		require.NoError(t, err)
		require.Len(t, splitResp.Checks, 2)
		checkA := splitResp.Checks[0].ID
		checkB := splitResp.Checks[1].ID

		// Set an initial discount before paying Check B so DELETE is also tested.
		_, err = env.setCommittedItemDiscount(t, session.ID, committedItemID, "FIXED", 5_000, "Trước thanh toán", false)
		require.NoError(t, err)

		// Pay Check B in full (SETTLED & locked). Check A remains OPEN & unlocked.
		_, _, err = env.payCash(t, checkB, 20_000, 20_000)
		require.NoError(t, err)

		// PUT refused for the whole item.
		_, err = env.setCommittedItemDiscount(t, session.ID, committedItemID, "PERCENT", 50, "Không hợp lệ", false)
		requireCoded(t, err, http.StatusConflict, "CHECK_DISCOUNTS_LOCKED")

		// DELETE refused for the whole item.
		_, err = env.removeCommittedItemDiscount(t, session.ID, committedItemID)
		requireCoded(t, err, http.StatusConflict, "CHECK_DISCOUNTS_LOCKED")

		after := env.GetSessionOK(t, session.ID)
		gotA := findCheck(t, after, checkA)
		gotB := findCheck(t, after, checkB)
		assert.Equal(t, int64(20_000), gotA.ChargeVND)
		assert.Equal(t, int64(20_000), gotB.ChargeVND)
		assert.Equal(t, sales.CheckStateOpen, gotA.State)
		assert.Equal(t, sales.CheckStateSettled, gotB.State)
		wantManual := &sales.ManualDiscountResponse{Kind: "FIXED", Value: 5_000, Reason: "Trước thanh toán"}
		assert.Equal(t, wantManual, gotA.Allocations[0].ManualDiscount)
		assert.Equal(t, wantManual, gotB.Allocations[0].ManualDiscount)
	})

	t.Run("one check partially paid refuses whole command", func(t *testing.T) {
		env := newSalesEnv(t)
		session := env.commitDineInDraftWithQuantity(t, 2) // 2 x 25,000 = 50,000
		sourceCheck := session.Checks[0]
		committedItemID := sourceCheck.Allocations[0].CommittedItemID

		splitResp, _, err := env.splitToNewCheck(t, sourceCheck.ID, []sales.SplitItem{
			{CommittedItemID: committedItemID, Quantity: 1},
		})
		require.NoError(t, err)
		checkA := splitResp.Checks[0].ID
		checkB := splitResp.Checks[1].ID

		// Partially pay Check A (OPEN but locked). Check B remains OPEN & unlocked.
		_, _, err = env.payCash(t, checkA, 5_000, 5_000)
		require.NoError(t, err)

		_, err = env.setCommittedItemDiscount(t, session.ID, committedItemID, "PERCENT", 20, "Không hợp lệ", false)
		requireCoded(t, err, http.StatusConflict, "CHECK_DISCOUNTS_LOCKED")

		after := env.GetSessionOK(t, session.ID)
		gotA := findCheck(t, after, checkA)
		gotB := findCheck(t, after, checkB)
		assert.Equal(t, int64(25_000), gotA.ChargeVND)
		assert.Equal(t, int64(25_000), gotB.ChargeVND)
		assert.Nil(t, gotA.Allocations[0].ManualDiscount)
		assert.Nil(t, gotB.Allocations[0].ManualDiscount)
	})
}

func TestZeroNeedsConfirmation(t *testing.T) {
	env := newSalesEnv(t)
	session := env.commitDineInDraftWithQuantity(t, 2) // 50,000
	check := session.Checks[0]

	// Without confirm_zero: refused, nothing written.
	_, err := env.setCheckDiscountWithRequestID(t, uuid.New(), check.ID, "PERCENT", 100, "Tặng khách", false)
	requireCoded(t, err, http.StatusConflict, "DISCOUNT_ZERO_UNCONFIRMED")

	stillOpen := findCheck(t, env.GetSessionOK(t, session.ID), check.ID)
	assert.Equal(t, sales.CheckStateOpen, stillOpen.State)
	assert.Equal(t, int64(50_000), stillOpen.ChargeVND)
	assert.Nil(t, stillOpen.ManualDiscount)
	var manualCount int
	require.NoError(t, env.DB.QueryRow(
		`SELECT count(*) FROM manual_discounts WHERE check_id = $1`, check.ID,
	).Scan(&manualCount))
	assert.Zero(t, manualCount)

	// With confirm_zero: true (new request_id): settles at 0 and locks.
	settled, err := env.setCheckDiscountWithRequestID(t, uuid.New(), check.ID, "PERCENT", 100, "Tặng khách", true)
	require.NoError(t, err)
	got := findCheck(t, settled, check.ID)
	assert.Equal(t, sales.CheckStateSettled, got.State)
	assert.Zero(t, got.ChargeVND)
	assert.Equal(t, int64(50_000), got.DiscountVND)
	assert.True(t, isLocked(t, env, check.ID))
	assert.Equal(t, 1, env.countAuditEventsForCheck(t, sales.EventCheckSettled, check.ID))

	// Settled 0 Check cannot be reopened or changed.
	_, err = env.removeCheckDiscount(t, check.ID)
	requireCoded(t, err, http.StatusConflict, "CHECK_DISCOUNTS_LOCKED")
}

func TestDiscountCannotCloseBillWithPendingDraft(t *testing.T) {
	env := newSalesEnv(t)
	item100 := seedMenuItem(t, env.DB, "Cà phê đặc biệt", 100_000)
	item60 := seedMenuItem(t, env.DB, "Bánh ngọt", 60_000)

	session := env.StartDineIn(t, env.TableID)
	env.AddDraftItem(t, session.ID, item100, nil)
	committed := env.Commit(t, session.ID)
	env.Submit(t, session.ID)
	check := committed.Checks[0]
	require.Equal(t, int64(100_000), check.ChargeVND)

	// Open a new editable draft targeting this Check (default CURRENT_UNPAID) with 60,000 item.
	env.SeedEditableDraftWithDefaultTarget(t, session.ID)
	env.AddDraftItem(t, session.ID, item60, nil)

	// FIXED 120,000 with confirm_zero: false -> refused.
	_, err := env.setCheckDiscountWithRequestID(t, uuid.New(), check.ID, "FIXED", 120_000, "Giảm lớn", false)
	requireCoded(t, err, http.StatusConflict, "DISCOUNT_WOULD_CLOSE_PENDING_BILL")

	// FIXED 120,000 with confirm_zero: true -> STILL refused!
	_, err = env.setCheckDiscountWithRequestID(t, uuid.New(), check.ID, "FIXED", 120_000, "Giảm lớn", true)
	requireCoded(t, err, http.StatusConflict, "DISCOUNT_WOULD_CLOSE_PENDING_BILL")

	// Check remains unchanged.
	after := findCheck(t, env.GetSessionOK(t, session.ID), check.ID)
	assert.Equal(t, sales.CheckStateOpen, after.State)
	assert.Equal(t, int64(100_000), after.ChargeVND)
	assert.Zero(t, after.DiscountVND)
	assert.Nil(t, after.ManualDiscount)

	// If the draft switches to NEW_CHECK, it no longer targets this Check, so confirm_zero: true succeeds.
	env.SetCheckTarget(t, session.ID, sales.CheckTargetNewCheck)
	settled, err := env.setCheckDiscountWithRequestID(t, uuid.New(), check.ID, "FIXED", 120_000, "Giảm lớn", true)
	require.NoError(t, err)
	got := findCheck(t, settled, check.ID)
	assert.Equal(t, sales.CheckStateSettled, got.State)
	assert.Zero(t, got.ChargeVND)
}

func TestLineDiscountReachingZeroNeedsConfirmation(t *testing.T) {
	env := newSalesEnv(t)
	session := env.commitDineInDraftWithQuantity(t, 2) // 50,000
	checkID := session.Checks[0].ID
	itemID := session.Checks[0].Allocations[0].CommittedItemID

	_, err := env.setCommittedItemDiscount(t, session.ID, itemID, "PERCENT", 100, "Tặng khách", false)
	requireCoded(t, err, http.StatusConflict, "DISCOUNT_ZERO_UNCONFIRMED")

	settled, err := env.setCommittedItemDiscount(t, session.ID, itemID, "PERCENT", 100, "Tặng khách", true)
	require.NoError(t, err)
	assert.Equal(t, sales.CheckStateSettled, findCheck(t, settled, checkID).State)
}

// The pending draft refuses the discount outright, so it is reported before the
// cashier is asked to confirm a Check that would reach zero.
func TestSplitLineDiscountReportsPendingDraftBeforeConfirm(t *testing.T) {
	env := newSalesEnv(t)
	menu := seedDiscountMenu(t, env)
	session := env.dineIn(t, env.TableID, menu.coffee, menu.coffee)
	source := env.findCheck(t, session, env.soleCheckID(t, session.ID))
	_, _, err := env.splitToNewCheck(t, source.ID, splitOff(t, source, menu.coffee, 1))
	require.NoError(t, err)
	env.SeedEditableDraftWithDefaultTarget(t, session.ID) // targets the newer Check
	env.AddDraftItem(t, session.ID, menu.cake, nil)

	_, err = env.setCommittedItemDiscount(t, session.ID,
		source.Allocations[0].CommittedItemID, "PERCENT", 100, "Tặng khách", false)
	requireCoded(t, err, http.StatusConflict, "DISCOUNT_WOULD_CLOSE_PENDING_BILL")
}

func TestMergedBillDiscountRowsReadAsOneAmount(t *testing.T) {
	env := newSalesEnv(t)
	menu := seedDiscountMenu(t, env)
	source := env.takeaway(t, menu.coffee, menu.cake)
	split, _, err := env.splitToNewCheck(t, source.ID, splitOff(t, source, menu.coffee, 1))
	require.NoError(t, err)
	otherID := env.otherCheckID(t, split, source.ID)
	env.setCheckDiscountAs(t, env.Actor, source.ID, "FIXED", 10_000, "Lý do A")
	env.setCheckDiscountAs(t, env.Actor, otherID, "FIXED", 5_000, "Lý do B")

	got, _, err := env.mergeChecks(t, source.ID, otherID)
	require.NoError(t, err)

	assert.Equal(t, &sales.ManualDiscountResponse{Kind: "FIXED", Value: 15_000, Reason: "Lý do A"},
		env.findCheck(t, got, source.ID).ManualDiscount)
}
