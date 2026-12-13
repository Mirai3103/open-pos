//go:build integration

package sales_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/Mirai3103/open-pos/apps/server/internal/sales"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// listCompletedSales runs the Completed Sales list handler and returns its
// result untouched, so tests can assert on the page and the error.
func listCompletedSales(env *salesEnv, actor sales.Actor,
	query sales.ListCompletedSalesQuery,
) (sales.CompletedSaleListResponse, error) {
	return sales.NewListCompletedSalesHandler(env.Runner).
		Handle(context.Background(), actor, query)
}

// requireCompletedSaleList runs the list and fails the test on error.
func requireCompletedSaleList(t *testing.T, env *salesEnv, actor sales.Actor,
	query sales.ListCompletedSalesQuery,
) sales.CompletedSaleListResponse {
	t.Helper()
	res, err := listCompletedSales(env, actor, query)
	require.NoError(t, err)
	return res
}

// completedSaleIDs projects the page's sale ids in the order returned.
func completedSaleIDs(page sales.CompletedSaleListResponse) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(page.Items))
	for _, item := range page.Items {
		ids = append(ids, item.ID)
	}
	return ids
}

// listWindow builds a half-open [from, to) list query.
func listWindow(from, to time.Time) sales.ListCompletedSalesQuery {
	return sales.ListCompletedSalesQuery{CompletedFrom: &from, CompletedTo: &to}
}

// preparationUnitByNumber returns the submitted unit with the given
// unit_number. The projection orders units by (queued_at, id), so a test that
// needs one allocation's unit must select it by number, not by position.
func preparationUnitByNumber(t *testing.T, session sales.ServiceSessionResponse,
	number int32,
) sales.PreparationUnitResponse {
	t.Helper()
	for _, unit := range session.PreparationUnits {
		if unit.UnitNumber == number {
			return unit
		}
	}
	t.Fatalf("session %s has no preparation unit %d", session.ID, number)
	return sales.PreparationUnitResponse{}
}

// completedCashSale opens a Takeaway Session with one Coffee, pays it in full,
// submits and fulfils it, and closes it into a Completed Sale.
func completedCashSale(t *testing.T, env *salesEnv) sales.CompletedSaleResponse {
	t.Helper()
	session := env.StartTakeaway(t)
	env.AddDraftItem(t, session.ID, env.CoffeeID, nil)
	session = env.Commit(t, session.ID)
	checkID := env.soleCheckID(t, session.ID)
	_, status, err := env.payCash(t, checkID, 25000, 25000)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status)
	session = env.Submit(t, session.ID)
	env.FulfillAll(t, session.ID)
	return env.Close(t, session.ID)
}

// setCompletedAt rewrites one Completed Sale's completed_at directly, so a
// test can place it in or out of a window and force ties without waiting.
func setCompletedAt(t *testing.T, env *salesEnv, saleID uuid.UUID, at time.Time) {
	t.Helper()
	_, err := env.DB.Exec(
		`UPDATE completed_sales SET completed_at = $2 WHERE id = $1`, saleID, at)
	require.NoError(t, err)
}

// TestListCompletedSalesManagerWindow lists two sales inside a window and
// excludes one outside it, and rejects a Manager request with no window or a
// window longer than 31 days.
func TestListCompletedSalesManagerWindow(t *testing.T) {
	env := newSalesEnv(t)
	older := completedCashSale(t, env)
	newer := completedCashSale(t, env)
	outside := completedCashSale(t, env)

	now := time.Now().UTC()
	setCompletedAt(t, env, older.ID, now.Add(-3*time.Hour))
	setCompletedAt(t, env, newer.ID, now.Add(-2*time.Hour))
	setCompletedAt(t, env, outside.ID, now.Add(-40*24*time.Hour))

	from := now.Add(-24 * time.Hour)
	to := now.Add(time.Hour)
	page := requireCompletedSaleList(t, env, env.Actor, listWindow(from, to))

	assert.Equal(t, "ALL", page.Scope)
	require.Len(t, page.Items, 2)
	assert.Equal(t, []uuid.UUID{newer.ID, older.ID}, completedSaleIDs(page),
		"rows are ordered by (completed_at DESC, id DESC)")
	assert.Empty(t, page.NextCursor)

	assert.Equal(t, sales.ModeTakeaway, page.Items[0].ServiceMode)
	assert.Equal(t, newer.ServiceNumber, page.Items[0].ServiceNumber)

	_, err := listCompletedSales(env, env.Actor, sales.ListCompletedSalesQuery{})
	require.ErrorIs(t, err, response.ErrInvalid, "a Manager must supply a window")

	wideFrom := now.Add(-32 * 24 * time.Hour)
	_, err = listCompletedSales(env, env.Actor, listWindow(wideFrom, now))
	require.ErrorIs(t, err, response.ErrInvalid, "a window may span at most 31 days")
}

// TestListCompletedSalesCashierScope proves the Cashier is restricted to the
// active Shift in SQL, keeps that scope while the Shift is CLOSING, sees no
// older Shift's sales once a new Shift opens, and gets an empty non-error page
// when no Shift is active. A Manager sees the ALL scope.
func TestListCompletedSalesCashierScope(t *testing.T) {
	env := newSalesEnv(t)
	cashier := env.newCashierActor(t)

	first := completedCashSale(t, env)
	second := completedCashSale(t, env)

	page, err := listCompletedSales(env, cashier, sales.ListCompletedSalesQuery{})
	require.NoError(t, err)
	assert.Equal(t, "CURRENT_SHIFT", page.Scope)
	assert.ElementsMatch(t, []uuid.UUID{first.ID, second.ID}, completedSaleIDs(page),
		"the Cashier sees the active Shift's sales without a window")

	_, err = env.DB.Exec(`UPDATE sales_shifts SET state = 'CLOSING' WHERE id = $1`, env.ShiftID)
	require.NoError(t, err)
	page, err = listCompletedSales(env, cashier, sales.ListCompletedSalesQuery{})
	require.NoError(t, err)
	assert.Equal(t, "CURRENT_SHIFT", page.Scope)
	assert.ElementsMatch(t, []uuid.UUID{first.ID, second.ID}, completedSaleIDs(page),
		"a CLOSING Shift is still the active Shift")

	_, err = env.DB.Exec(`UPDATE sales_shifts SET state = 'CLOSED' WHERE id = $1`, env.ShiftID)
	require.NoError(t, err)
	var newShiftID uuid.UUID
	require.NoError(t, env.DB.QueryRow(`
		INSERT INTO sales_shifts (opened_by_staff_identity_id, opening_float_vnd)
		VALUES ($1, 0) RETURNING id`, env.Actor.StaffID).Scan(&newShiftID))

	page, err = listCompletedSales(env, cashier, sales.ListCompletedSalesQuery{})
	require.NoError(t, err)
	assert.Equal(t, "CURRENT_SHIFT", page.Scope)
	assert.Empty(t, page.Items, "a closed Shift's sales are not in the current Shift")
	assert.NotNil(t, page.Items, "an empty page still carries an empty array")

	now := time.Now().UTC()
	from := now.Add(-time.Hour)
	to := now.Add(time.Hour)
	managerPage := requireCompletedSaleList(t, env, env.Actor, listWindow(from, to))
	assert.Equal(t, "ALL", managerPage.Scope)
	assert.ElementsMatch(t, []uuid.UUID{first.ID, second.ID}, completedSaleIDs(managerPage))
	require.NotEmpty(t, newShiftID)

	_, err = env.DB.Exec(`UPDATE sales_shifts SET state = 'CLOSED' WHERE state IN ('OPEN', 'CLOSING')`)
	require.NoError(t, err)
	page, err = listCompletedSales(env, cashier, sales.ListCompletedSalesQuery{})
	require.NoError(t, err, "no active Shift is an empty page, not an error")
	assert.Equal(t, "CURRENT_SHIFT", page.Scope)
	assert.Empty(t, page.Items)
}

// TestListCompletedSalesMoneyMatchesDetail lists a sale carrying a split, a
// voided-then-repaid cash payment, a QR payment, a live comp and a completed
// refund, and asserts each money term equals the sum over the sale's Checks.
func TestListCompletedSalesMoneyMatchesDetail(t *testing.T) {
	env := newVoidEnv(t)

	session := env.commitDineInDraftWithQuantity(t, 2)
	sourceCheckID := env.soleCheckID(t, session.ID)
	projection := env.GetSessionOK(t, session.ID)
	committedItemID := projection.Checks[0].Allocations[0].CommittedItemID

	_, status, err := env.splitToNewCheck(t, sourceCheckID, []sales.SplitItem{
		{CommittedItemID: committedItemID, Quantity: 1},
	})
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status)

	session = env.Submit(t, session.ID)
	require.Len(t, session.PreparationUnits, 2)
	destinationCheckID := env.otherCheckID(t, session, sourceCheckID)

	_, status, err = env.payCash(t, sourceCheckID, 25000, 25000)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status)

	voidedPaymentID := env.paymentIDsForCheck(t, sourceCheckID)[0]
	env.voidOK(t, env.voidCommand(voidedPaymentID,
		sales.VoidReasonPaymentRecordedInError, nil))

	_, status, err = env.payCash(t, sourceCheckID, 25000, 25000)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status)

	// The original allocation (created at commit) stays on the source Check and
	// carries unit 1; the split's later allocation covers unit 2. Comping unit
	// 1 reduces the source Check's charge.
	sourceUnit := preparationUnitByNumber(t, session, 1)
	env.advanceToReady(t, sourceUnit.ID)
	wasteID := env.wasteUnit(t, sourceUnit.ID)
	comp := env.compOK(t, env.compCommand(t, wasteID, sales.CompReasonCafeError, nil))

	repaymentID := env.paymentIDsForCheck(t, sourceCheckID)[1]
	env.refundOK(t, env.refundCommand(sourceCheckID, sales.RefundMethodCash,
		repaymentID, comp.Comp.ChargeAdjustmentID, 25000))

	_, status, err = env.payManualQR(t, destinationCheckID, 25000, true, nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status)

	env.prep.fulfillPrepUnit(t, preparationUnitByNumber(t, session, 2).ID)
	sale := env.Close(t, session.ID)

	now := time.Now().UTC()
	from := now.Add(-time.Hour)
	to := now.Add(time.Hour)
	page := requireCompletedSaleList(t, env.salesEnv, env.Actor, listWindow(from, to))
	require.Len(t, page.Items, 1)
	row := page.Items[0]
	assert.Equal(t, sale.ID, row.ID)

	detail, status, err := env.GetCompletedSale(t, sale.ID)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status)
	require.NotEmpty(t, detail.Checks)

	var chargeVND, paidVND, refundedVND int64
	for _, check := range detail.Checks {
		chargeVND += check.ChargeVND
		paidVND += check.TotalAppliedVND - check.TotalVoidedVND
		refundedVND += check.TotalRefundedVND
	}
	assert.EqualValues(t, chargeVND, row.ChargeVND)
	assert.EqualValues(t, paidVND, row.PaidVND)
	assert.EqualValues(t, refundedVND, row.RefundedVND)
	assert.EqualValues(t, int64(25000), row.ChargeVND)
	assert.EqualValues(t, int64(50000), row.PaidVND)
	assert.EqualValues(t, int64(25000), row.RefundedVND)
	assert.Equal(t, []string{"CASH", "MANUAL_QR"}, row.Methods)
	assert.True(t, row.HasCorrections)
	assert.EqualValues(t, int64(2), row.ItemCount)
	assert.Equal(t, []string{"Bàn 1"}, row.TableNames)
	assert.Equal(t, detail.CompletedByStaffID, row.CompletedBy.ID)
	assert.Equal(t, detail.CompletedByName, row.CompletedBy.DisplayName)
	assert.Equal(t, env.ShiftID, row.SalesShiftID)
}

// TestListCompletedSalesNoPayment lists a sale whose only unit was comped to
// zero before any money arrived: it appears with paid_vnd 0 and no methods.
func TestListCompletedSalesNoPayment(t *testing.T) {
	env := newCompEnv(t)
	session, _, wasteID := env.liveWastedUnit(t)
	env.compOK(t, env.compCommand(t, wasteID, sales.CompReasonCafeError, nil))
	sale := env.Close(t, session.ID)

	now := time.Now().UTC()
	from := now.Add(-time.Hour)
	to := now.Add(time.Hour)
	page := requireCompletedSaleList(t, env.salesEnv, env.Actor, listWindow(from, to))
	require.Len(t, page.Items, 1)
	row := page.Items[0]
	assert.Equal(t, sale.ID, row.ID)
	assert.Zero(t, row.PaidVND)
	assert.Empty(t, row.Methods)
	assert.NotNil(t, row.Methods)
	assert.Zero(t, row.ChargeVND)
	assert.True(t, row.HasCorrections, "a Comp is a correction")
}

// TestListCompletedSalesSearch filters by the Service Number prefix, a Table
// name, the Payment method, and the completing identity.
func TestListCompletedSalesSearch(t *testing.T) {
	env := newSalesEnv(t)
	cashier := env.newCashierActor(t)

	takeaway := completedCashSale(t, env)

	tableID := seedTable(t, env.DB, "Bàn 2")
	dineInSession := env.StartDineIn(t, tableID)
	env.AddDraftItem(t, dineInSession.ID, env.CoffeeID, nil)
	dineInSession = env.Commit(t, dineInSession.ID)
	dineInCheckID := env.soleCheckID(t, dineInSession.ID)
	_, status, err := env.payCash(t, dineInCheckID, 25000, 25000)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status)
	dineInSession = env.Submit(t, dineInSession.ID)
	env.FulfillAll(t, dineInSession.ID)
	dineIn := env.Close(t, dineInSession.ID)

	qrSession := env.StartTakeaway(t)
	env.AddDraftItem(t, qrSession.ID, env.CoffeeID, nil)
	qrSession = env.Commit(t, qrSession.ID)
	qrCheckID := env.soleCheckID(t, qrSession.ID)
	_, status, err = env.payManualQR(t, qrCheckID, 25000, true, nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status)
	qrSession = env.Submit(t, qrSession.ID)
	env.FulfillAll(t, qrSession.ID)
	qrSale, status, err := env.CloseAs(t, cashier, qrSession.ID)
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, status)

	now := time.Now().UTC()
	window := listWindow(now.Add(-time.Hour), now.Add(time.Hour))

	byNumber := window
	byNumber.Query = strings.ToLower(takeaway.ServiceNumber)
	page := requireCompletedSaleList(t, env, env.Actor, byNumber)
	require.Len(t, page.Items, 1)
	assert.Equal(t, takeaway.ID, page.Items[0].ID)

	byUnaccentedTable := window
	byUnaccentedTable.Query = "ban 2"
	page = requireCompletedSaleList(t, env, env.Actor, byUnaccentedTable)
	require.Len(t, page.Items, 1)
	assert.Equal(t, dineIn.ID, page.Items[0].ID,
		"diacritics are folded on both the query and the stored Table name")
	assert.Equal(t, []string{"Bàn 2"}, page.Items[0].TableNames)

	for _, wildcard := range []string{"%", "_", takeaway.ServiceNumber[:1] + "%"} {
		byWildcard := window
		byWildcard.Query = wildcard
		page = requireCompletedSaleList(t, env, env.Actor, byWildcard)
		assert.Empty(t, page.Items, "%q is a literal, not a LIKE wildcard", wildcard)
	}

	byAccentedTable := window
	byAccentedTable.Query = "Bàn 2"
	page = requireCompletedSaleList(t, env, env.Actor, byAccentedTable)
	require.Len(t, page.Items, 1)
	assert.Equal(t, dineIn.ID, page.Items[0].ID)

	byMethod := window
	byMethod.Method = sales.PaymentMethodManualQR
	page = requireCompletedSaleList(t, env, env.Actor, byMethod)
	require.Len(t, page.Items, 1)
	assert.Equal(t, qrSale.ID, page.Items[0].ID)

	byCompleter := window
	byCompleter.CompletedBy = &cashier.StaffID
	page = requireCompletedSaleList(t, env, env.Actor, byCompleter)
	require.Len(t, page.Items, 1)
	assert.Equal(t, qrSale.ID, page.Items[0].ID)

	unknown := uuid.New()
	byUnknown := window
	byUnknown.CompletedBy = &unknown
	page = requireCompletedSaleList(t, env, env.Actor, byUnknown)
	assert.Empty(t, page.Items)
}

// TestListCompletedSalesPostSaleCompKeepsCharge closes a sale, comps a unit
// afterwards, and asserts the list's charge still equals the sum over the
// sale's Checks: a POST_SALE correction never rewrites a closed Check.
func TestListCompletedSalesPostSaleCompKeepsCharge(t *testing.T) {
	env := newCompEnv(t)
	session, _, wasteID := env.liveWastedUnit(t)
	checkID := env.soleCheckID(t, session.ID)
	_, status, err := env.payCash(t, checkID, 25000, 25000)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status)
	sale := env.Close(t, session.ID)

	comp := env.compOK(t, env.compCommand(t, wasteID, sales.CompReasonCafeError, nil))
	require.Equal(t, sales.CompScopePostSale, comp.Scope)

	now := time.Now().UTC()
	page := requireCompletedSaleList(t, env.salesEnv, env.Actor,
		listWindow(now.Add(-time.Hour), now.Add(time.Hour)))
	require.Len(t, page.Items, 1)
	row := page.Items[0]
	require.Equal(t, sale.ID, row.ID)

	detail, status, err := env.GetCompletedSale(t, sale.ID)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status)
	var chargeVND int64
	for _, check := range detail.Checks {
		chargeVND += check.ChargeVND
	}
	assert.EqualValues(t, chargeVND, row.ChargeVND,
		"the list's charge must agree with LoadCompletedSale's Checks")
	assert.EqualValues(t, int64(25000), row.ChargeVND)
	assert.EqualValues(t, int64(25000), row.PaidVND)
	assert.Zero(t, row.RefundedVND)
	assert.True(t, row.HasCorrections, "a post-sale Comp is a correction")
}

// TestListCompletedSalesPostSaleRefundCounts refunds a post-sale Comp after
// closure. The detail keeps that Refund out of the per-Check totals and lists
// it under post_sale_corrections; the list's refunded_vnd must count both, so
// the row equals per-Check refunds plus post-sale refunds (spec §4.3).
func TestListCompletedSalesPostSaleRefundCounts(t *testing.T) {
	env := newRefundEnv(t)
	session, _, wasteID := env.liveWastedUnit(t)
	checkID := env.soleCheckID(t, session.ID)
	_, status, err := env.payCash(t, checkID, 25000, 25000)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status)
	sale := env.Close(t, session.ID)

	comp := env.compOK(t, env.compCommand(t, wasteID, sales.CompReasonCafeError, nil))
	require.Equal(t, sales.CompScopePostSale, comp.Scope)
	paymentID := env.paymentIDsForCheck(t, checkID)[0]
	refund := env.refundOK(t, env.refundCommand(checkID, sales.RefundMethodCash,
		paymentID, comp.Comp.ChargeAdjustmentID, 25000))
	require.Equal(t, sales.CompScopePostSale, refund.Scope)

	now := time.Now().UTC()
	page := requireCompletedSaleList(t, env.salesEnv, env.Actor,
		listWindow(now.Add(-time.Hour), now.Add(time.Hour)))
	require.Len(t, page.Items, 1)
	row := page.Items[0]
	require.Equal(t, sale.ID, row.ID)

	detail, status, err := env.GetCompletedSale(t, sale.ID)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status)
	var perCheckRefunded, postSaleRefunded int64
	for _, check := range detail.Checks {
		perCheckRefunded += check.TotalRefundedVND
	}
	for _, correction := range detail.PostSaleCorrections {
		for _, r := range correction.Refunds {
			if r.State == sales.RefundStateCompleted {
				postSaleRefunded += r.AmountVND
			}
		}
	}
	assert.Zero(t, perCheckRefunded, "a post-sale Refund stays out of the frozen Checks")
	assert.EqualValues(t, int64(25000), postSaleRefunded)
	assert.EqualValues(t, perCheckRefunded+postSaleRefunded, row.RefundedVND)
	assert.EqualValues(t, int64(25000), row.PaidVND)
	assert.True(t, row.HasCorrections)
}

// TestListCompletedSalesItemCountExcludesCancelledRound lists a sale whose
// middle round was committed and then withdrawn, and asserts item_count counts
// only the rounds the customer actually received.
func TestListCompletedSalesItemCountExcludesCancelledRound(t *testing.T) {
	env := newRecoveryEnv(t)

	// Round 1: two Coffee units, submitted.
	session := env.commitDineInDraft(t, 1)
	env.Submit(t, session.ID)

	// Round 2: one Tea, committed then withdrawn, leaving a CANCELLED draft.
	_, err := env.TryStartNewDraft(t, session.ID)
	require.NoError(t, err)
	env.AddDraftItem(t, session.ID, env.TeaID, nil)
	env.Commit(t, session.ID)
	_, _, err = env.withdrawRound(t, session.ID, uuid.New())
	require.NoError(t, err)
	env.RequireDraftState(t, session.ID, sales.DraftStateCancelled)

	// Round 3: one more Tea, committed and submitted.
	_, err = env.TryStartNewDraft(t, session.ID)
	require.NoError(t, err)
	env.AddDraftItem(t, session.ID, env.TeaID, nil)
	env.Commit(t, session.ID)
	env.Submit(t, session.ID)

	checkID := env.soleCheckID(t, session.ID)
	_, status, err := env.payCash(t, checkID, 70000, 70000)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status)
	env.FulfillAll(t, session.ID)
	sale := env.Close(t, session.ID)

	now := time.Now().UTC()
	page := requireCompletedSaleList(t, env.salesEnv, env.Actor,
		listWindow(now.Add(-time.Hour), now.Add(time.Hour)))
	require.Len(t, page.Items, 1)
	row := page.Items[0]
	require.Equal(t, sale.ID, row.ID)

	assert.EqualValues(t, int64(3), row.ItemCount,
		"two submitted Coffee units plus one submitted Tea unit; the withdrawn Tea is excluded")

	detail, status, err := env.GetCompletedSale(t, sale.ID)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status)
	require.Len(t, detail.Orders, 2, "the withdrawn round produced no Order")
	var chargeVND int64
	for _, check := range detail.Checks {
		chargeVND += check.ChargeVND
	}
	assert.EqualValues(t, chargeVND, row.ChargeVND)
	assert.EqualValues(t, int64(70000), row.ChargeVND)
	assert.EqualValues(t, int64(70000), row.PaidVND)
}

// TestListCompletedSalesBaristaDenied proves the list needs sales.operate:
// a Barista is refused before any query runs.
func TestListCompletedSalesBaristaDenied(t *testing.T) {
	env := newSalesEnv(t)
	completedCashSale(t, env)

	now := time.Now().UTC()
	_, err := listCompletedSales(env, env.barista,
		listWindow(now.Add(-time.Hour), now.Add(time.Hour)))
	require.Error(t, err)
	assert.True(t, errors.Is(err, sales.ErrForbidden), "a Barista holds no sales.operate")
}
