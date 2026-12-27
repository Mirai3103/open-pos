//go:build integration

// Package testworld builds valid sales, preparation, and shift histories
// through the real Sales, Preparation, and Shift commands.
//
// It is kept separate from internal/testdb/fixtures, which imports no domain
// module (ADR-012), and is gated behind the integration build tag so no
// production package can depend on it. Tests that need schema-constraint
// checks, deliberately corrupt states, or exact historical timestamps keep
// direct SQL seeding.
package testworld

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/preparation"
	"github.com/Mirai3103/open-pos/apps/server/internal/sales"
	"github.com/Mirai3103/open-pos/apps/server/internal/shift"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// Approver carries the Manager credentials supplied to commands that require
// inline Manager Approval (Void, Comp, Refund, discrepant Shift close).
type Approver struct {
	LoginCode string
	PIN       string
}

// Line is a menu item and unit count to add to an Order Draft.
type Line struct {
	Item     uuid.UUID
	Quantity int
}

// Sale holds the identifiers produced by the high-level history builders.
// Fields not produced by a given builder remain uuid.Nil.
type Sale struct {
	SessionID       uuid.UUID
	CheckID         uuid.UUID
	CompletedSaleID uuid.UUID
	PaymentID       uuid.UUID
	AdjustmentID    uuid.UUID
	RefundID        uuid.UUID
}

// World drives real Sales, Preparation, and Shift command handlers against a
// test database. It reads live session state through sales.GetServiceSessionHandler
// rather than querying checks or service_sessions directly.
type World struct {
	DB       *sql.DB
	Queries  *sqlc.Queries
	Sales    *sales.Runner
	Prep     *preparation.Runner
	Shift    *shift.Runner
	Actor    command.Actor
	Approver Approver
}

// New constructs a World backed by db and q using actor for commands and
// approver for Manager-approved operations.
func New(db *sql.DB, q *sqlc.Queries, actor command.Actor, approver Approver) *World {
	return &World{
		DB:       db,
		Queries:  q,
		Sales:    sales.NewRunner(db, q),
		Prep:     preparation.NewRunner(db, q),
		Shift:    shift.NewRunner(db, q),
		Actor:    actor,
		Approver: approver,
	}
}

func (w *World) managerApproval() sales.ManagerApprovalInput {
	return sales.ManagerApprovalInput{
		ApproverLoginCode: w.Approver.LoginCode,
		ManagerPIN:        w.Approver.PIN,
	}
}

func (w *World) insertUUID(t *testing.T, query string, args ...any) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	require.NoError(t, w.DB.QueryRow(query, args...).Scan(&id))
	return id
}

// AddTable inserts an available table and returns its id.
func (w *World) AddTable(t *testing.T, name string) uuid.UUID {
	t.Helper()
	norm := strings.ToLower(strings.TrimSpace(name))
	return w.insertUUID(t, `INSERT INTO tables (name, normalized_name, available)
		VALUES ($1, $2, true) RETURNING id`, name, norm)
}

// AddCategory inserts a menu category and returns its id.
func (w *World) AddCategory(t *testing.T, name string) uuid.UUID {
	t.Helper()
	norm := strings.ToLower(strings.TrimSpace(name))
	return w.insertUUID(t, `INSERT INTO menu_categories (name, normalized_name)
		VALUES ($1, $2) RETURNING id`, name, norm)
}

// AddItem inserts an available menu item priced at priceVND and returns its id.
func (w *World) AddItem(t *testing.T, categoryID uuid.UUID, name string, priceVND int64) uuid.UUID {
	t.Helper()
	norm := strings.ToLower(strings.TrimSpace(name))
	return w.insertUUID(t, `INSERT INTO menu_items (category_id, name, normalized_name, price_vnd, available)
		VALUES ($1, $2, $3, $4, true) RETURNING id`, categoryID, name, norm, priceVND)
}

// Session loads the live Service Session projection through Sales.
func (w *World) Session(t *testing.T, sessionID uuid.UUID) sales.ServiceSessionResponse {
	t.Helper()
	res, err := sales.NewGetServiceSessionHandler(w.Sales).Handle(
		context.Background(), w.Actor, sessionID)
	require.NoError(t, err)
	return res
}

// Check returns the named Check from the live Service Session projection.
func (w *World) Check(t *testing.T, sessionID, checkID uuid.UUID) sales.CheckResponse {
	t.Helper()
	return findCheck(t, w.Session(t, sessionID), checkID)
}

func findCheck(t *testing.T, sess sales.ServiceSessionResponse, checkID uuid.UUID) sales.CheckResponse {
	t.Helper()
	for _, c := range sess.Checks {
		if c.ID == checkID {
			return c
		}
	}
	t.Fatalf("check %s not found in session %s", checkID, sess.ID)
	return sales.CheckResponse{}
}

// CommittedItem returns the Committed Item id allocated to checkID for menuItemID.
func (w *World) CommittedItem(t *testing.T, sessionID, checkID, menuItemID uuid.UUID) uuid.UUID {
	t.Helper()
	check := w.Check(t, sessionID, checkID)
	for _, alloc := range check.Allocations {
		if alloc.MenuItemID == menuItemID {
			return alloc.CommittedItemID
		}
	}
	t.Fatalf("committed item for menu item %s not found on check %s", menuItemID, checkID)
	return uuid.Nil
}

// QueuedUnit returns the first QUEUED Preparation Unit id for menuItemID in sessionID.
func (w *World) QueuedUnit(t *testing.T, sessionID, menuItemID uuid.UUID) uuid.UUID {
	t.Helper()
	sess := w.Session(t, sessionID)
	committedItems := make(map[uuid.UUID]uuid.UUID)
	for _, check := range sess.Checks {
		for _, alloc := range check.Allocations {
			committedItems[alloc.CommittedItemID] = alloc.MenuItemID
		}
	}
	orderItemMenu := make(map[uuid.UUID]uuid.UUID)
	for _, order := range sess.Orders {
		for _, oi := range order.Items {
			orderItemMenu[oi.ID] = committedItems[oi.CommittedItemID]
		}
	}
	for _, unit := range sess.PreparationUnits {
		if unit.State == preparation.StateQueued && orderItemMenu[unit.OrderItemID] == menuItemID {
			return unit.ID
		}
	}
	t.Fatalf("no QUEUED preparation unit for menu item %s in session %s", menuItemID, sessionID)
	return uuid.Nil
}

// StartTakeaway opens an ACTIVE takeaway Service Session with no items yet.
func (w *World) StartTakeaway(t *testing.T) uuid.UUID {
	t.Helper()
	_, sess, err := sales.NewStartTakeawaySessionHandler(w.Sales).Handle(
		context.Background(), w.Actor,
		sales.StartTakeawaySessionCommand{RequestID: uuid.New()})
	require.NoError(t, err)
	return sess.ID
}

// StartDineIn opens an ACTIVE dine-in Service Session seated at tableID.
func (w *World) StartDineIn(t *testing.T, tableID uuid.UUID) uuid.UUID {
	t.Helper()
	_, sess, err := sales.NewStartDineInSessionHandler(w.Sales).Handle(
		context.Background(), w.Actor,
		sales.StartDineInSessionCommand{RequestID: uuid.New(), TableIDs: []uuid.UUID{tableID}})
	require.NoError(t, err)
	return sess.ID
}

// Commit adds lines to sessionID's active Order Draft and commits it,
// returning the sole Check's id.
func (w *World) Commit(t *testing.T, sessionID uuid.UUID, lines ...Line) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	for _, l := range lines {
		for range l.Quantity {
			_, _, err := sales.NewAddDraftItemHandler(w.Sales).Handle(ctx, w.Actor,
				sales.AddDraftItemCommand{
					RequestID:        uuid.New(),
					ServiceSessionID: sessionID,
					MenuItemID:       l.Item,
				})
			require.NoError(t, err)
		}
	}
	_, committed, err := sales.NewCommitOrderDraftHandler(w.Sales).Handle(ctx, w.Actor,
		sales.CommitOrderDraftCommand{RequestID: uuid.New(), ServiceSessionID: sessionID})
	require.NoError(t, err)
	require.Len(t, committed.Checks, 1)
	return committed.Checks[0].ID
}

// Submit submits sessionID's committed round to preparation.
func (w *World) Submit(t *testing.T, sessionID uuid.UUID) {
	t.Helper()
	_, _, err := sales.NewSubmitOrderHandler(w.Sales).Handle(
		context.Background(), w.Actor,
		sales.SubmitOrderCommand{RequestID: uuid.New(), ServiceSessionID: sessionID})
	require.NoError(t, err)
}

// OpenTakeaway starts a takeaway Session; when lines are provided it commits
// the first round and returns the Check id. Takeaway Checks must be settled
// before Submit is called.
func (w *World) OpenTakeaway(t *testing.T, lines ...Line) (sessionID, checkID uuid.UUID) {
	t.Helper()
	sessionID = w.StartTakeaway(t)
	if len(lines) == 0 {
		return sessionID, uuid.Nil
	}
	checkID = w.Commit(t, sessionID, lines...)
	return sessionID, checkID
}

// OpenDineIn seats a dine-in Session; when lines are provided it commits and
// submits the first round, returning the Check id.
func (w *World) OpenDineIn(t *testing.T, tableID uuid.UUID, lines ...Line) (sessionID, checkID uuid.UUID) {
	t.Helper()
	sessionID = w.StartDineIn(t, tableID)
	if len(lines) == 0 {
		return sessionID, uuid.Nil
	}
	checkID = w.Commit(t, sessionID, lines...)
	w.Submit(t, sessionID)
	return sessionID, checkID
}

// SecondRound starts a new Order Draft on sessionID, commits lines, and leaves
// the round unsubmitted.
func (w *World) SecondRound(t *testing.T, sessionID uuid.UUID, lines ...Line) uuid.UUID {
	t.Helper()
	_, _, err := sales.NewStartNewOrderDraftHandler(w.Sales).Handle(
		context.Background(), w.Actor,
		sales.StartNewOrderDraftCommand{RequestID: uuid.New(), ServiceSessionID: sessionID})
	require.NoError(t, err)
	return w.Commit(t, sessionID, lines...)
}

// WithdrawRound withdraws the unsubmitted committed round on sessionID.
func (w *World) WithdrawRound(t *testing.T, sessionID uuid.UUID) {
	t.Helper()
	_, _, err := sales.NewWithdrawRoundHandler(w.Sales).Handle(
		context.Background(), w.Actor,
		sales.CheckoutRecoveryCommand{
			RequestID:        uuid.New(),
			ServiceSessionID: sessionID,
			Reason:           sales.RecoveryReasonCustomerLeft,
		})
	require.NoError(t, err)
}

// SplitCheck moves quantity units of menuItemID from sourceCheckID onto a new
// Check and returns the resulting Checks on the Session.
func (w *World) SplitCheck(t *testing.T, sessionID, sourceCheckID, menuItemID uuid.UUID, quantity int) []sales.CheckResponse {
	t.Helper()
	committedItemID := w.CommittedItem(t, sessionID, sourceCheckID, menuItemID)
	_, split, err := sales.NewSplitCheckHandler(w.Sales).Handle(
		context.Background(), w.Actor,
		sales.SplitCheckCommand{
			RequestID:     uuid.New(),
			SourceCheckID: sourceCheckID,
			Destination:   sales.SplitDestination{Type: sales.SplitDestinationNewCheck},
			Items:         []sales.SplitItem{{CommittedItemID: committedItemID, Quantity: int32(quantity)}},
		})
	require.NoError(t, err)
	return split.Checks
}

func diffNewPayment(t *testing.T, before, after sales.CheckResponse) sales.PaymentResponse {
	t.Helper()
	seen := make(map[uuid.UUID]bool, len(before.Payments))
	for _, p := range before.Payments {
		seen[p.ID] = true
	}
	for _, p := range after.Payments {
		if !seen[p.ID] {
			return p
		}
	}
	t.Fatalf("no new payment recorded on check %s", after.ID)
	return sales.PaymentResponse{}
}

// PayCash records a Cash Payment on checkID and returns the new Payment.
func (w *World) PayCash(t *testing.T, sessionID, checkID uuid.UUID, appliedVND, tenderedVND int64) sales.PaymentResponse {
	t.Helper()
	before := w.Check(t, sessionID, checkID)
	_, afterSess, err := sales.NewPayCashHandler(w.Sales).Handle(
		context.Background(), w.Actor,
		sales.PayCashCommand{
			RequestID:        uuid.New(),
			CheckID:          checkID,
			AppliedAmountVND: appliedVND,
			CashTenderedVND:  tenderedVND,
		})
	require.NoError(t, err)
	return diffNewPayment(t, before, findCheck(t, afterSess, checkID))
}

// PayManualQR records a confirmed Manual QR Payment on checkID and returns it.
func (w *World) PayManualQR(t *testing.T, sessionID, checkID uuid.UUID, appliedVND int64, ref string) sales.PaymentResponse {
	t.Helper()
	before := w.Check(t, sessionID, checkID)
	var refPtr *string
	if ref != "" {
		refPtr = &ref
	}
	_, afterSess, err := sales.NewPayManualQRHandler(w.Sales).Handle(
		context.Background(), w.Actor,
		sales.PayManualQRCommand{
			RequestID:                uuid.New(),
			CheckID:                  checkID,
			AppliedAmountVND:         appliedVND,
			ReceiptObservedInBankApp: true,
			TransactionReference:     refPtr,
		})
	require.NoError(t, err)
	return diffNewPayment(t, before, findCheck(t, afterSess, checkID))
}

// VoidPayment voids a whole Payment with Manager approval.
func (w *World) VoidPayment(t *testing.T, paymentID uuid.UUID, reason string) {
	t.Helper()
	_, _, err := sales.NewVoidPaymentHandler(w.Sales).Handle(
		context.Background(), w.Actor,
		sales.VoidPaymentCommand{
			RequestID:       uuid.New(),
			PaymentID:       paymentID,
			Reason:          reason,
			ManagerApproval: w.managerApproval(),
		})
	require.NoError(t, err)
}

// AdvanceUnit moves unitID sequentially through each target state.
func (w *World) AdvanceUnit(t *testing.T, unitID uuid.UUID, states ...string) {
	t.Helper()
	ctx := context.Background()
	for _, state := range states {
		_, _, err := preparation.NewAdvanceUnitHandler(w.Prep).Handle(
			ctx, w.Actor,
			preparation.AdvanceUnitCommand{
				RequestID:   uuid.New(),
				UnitID:      unitID,
				TargetState: state,
			})
		require.NoError(t, err)
	}
}

// CancelUnit cancels one queued unit of menuItemID in sessionID and returns
// the cancellation outcomes.
func (w *World) CancelUnit(t *testing.T, sessionID, menuItemID uuid.UUID) preparation.CancelUnitsResponse {
	t.Helper()
	_, res, err := preparation.NewCancelUnitsHandler(w.Prep).Handle(
		context.Background(), w.Actor,
		preparation.CancelUnitsCommand{
			RequestID:          uuid.New(),
			PreparationUnitIDs: []uuid.UUID{w.QueuedUnit(t, sessionID, menuItemID)},
			Kind:               preparation.CancelKindCancellation,
			Reason:             preparation.ReasonCustomerRequest,
		})
	require.NoError(t, err)
	return res
}

// WasteUnit advances one queued unit of menuItemID into preparation, wastes
// it, and returns the Waste id.
func (w *World) WasteUnit(t *testing.T, sessionID, menuItemID uuid.UUID) uuid.UUID {
	t.Helper()
	unitID := w.QueuedUnit(t, sessionID, menuItemID)
	w.AdvanceUnit(t, unitID, preparation.StateInPreparation)
	_, waste, err := preparation.NewWasteUnitHandler(w.Prep).Handle(
		context.Background(), w.Actor,
		preparation.WasteUnitCommand{
			RequestID: uuid.New(),
			UnitID:    unitID,
			Reason:    preparation.ReasonQualityFailure,
		})
	require.NoError(t, err)
	return waste.ID
}

// CompWaste comps a recorded Waste with Manager approval.
func (w *World) CompWaste(t *testing.T, wasteID uuid.UUID) sales.CompResult {
	t.Helper()
	_, res, err := sales.NewCompWasteHandler(w.Sales).Handle(
		context.Background(), w.Actor,
		sales.CompWasteCommand{
			RequestID:       uuid.New(),
			WasteID:         wasteID,
			Reason:          sales.CompReasonCafeError,
			ManagerApproval: w.managerApproval(),
		})
	require.NoError(t, err)
	return res
}

// CompUnit wastes one queued unit of menuItemID and comps it immediately.
func (w *World) CompUnit(t *testing.T, sessionID, menuItemID uuid.UUID) sales.CompResult {
	t.Helper()
	return w.CompWaste(t, w.WasteUnit(t, sessionID, menuItemID))
}

// RecordCashRefund records and completes a Cash Refund against one Payment and
// one Charge Adjustment.
func (w *World) RecordCashRefund(t *testing.T, checkID, paymentID, adjustmentID uuid.UUID, amountVND int64) sales.RefundResult {
	t.Helper()
	_, res, err := sales.NewRecordRefundHandler(w.Sales).Handle(
		context.Background(), w.Actor,
		sales.RecordRefundCommand{
			RequestID:             uuid.New(),
			CheckID:               checkID,
			Method:                sales.RefundMethodCash,
			AdjustmentAllocations: []sales.RefundAdjustmentAllocationInput{{ChargeAdjustmentID: adjustmentID, AmountVND: amountVND}},
			PaymentAllocations:    []sales.RefundPaymentAllocationInput{{PaymentID: paymentID, AmountVND: amountVND}},
			Reason:                sales.RefundReasonCafeError,
			ManagerApproval:       w.managerApproval(),
		})
	require.NoError(t, err)
	return res
}

// RecordManualQRRefund records a PENDING Manual QR Refund intent against one
// Payment and one Charge Adjustment.
func (w *World) RecordManualQRRefund(t *testing.T, checkID, paymentID, adjustmentID uuid.UUID, amountVND int64) sales.RefundResult {
	t.Helper()
	_, res, err := sales.NewRecordRefundHandler(w.Sales).Handle(
		context.Background(), w.Actor,
		sales.RecordRefundCommand{
			RequestID:             uuid.New(),
			CheckID:               checkID,
			Method:                sales.RefundMethodManualQR,
			AdjustmentAllocations: []sales.RefundAdjustmentAllocationInput{{ChargeAdjustmentID: adjustmentID, AmountVND: amountVND}},
			PaymentAllocations:    []sales.RefundPaymentAllocationInput{{PaymentID: paymentID, AmountVND: amountVND}},
			Reason:                sales.RefundReasonCafeError,
			ManagerApproval:       w.managerApproval(),
		})
	require.NoError(t, err)
	return res
}

// ConfirmManualQRRefund completes a pending Manual QR Refund intent.
func (w *World) ConfirmManualQRRefund(t *testing.T, refundID uuid.UUID, ref string) sales.RefundResult {
	t.Helper()
	var refPtr *string
	if ref != "" {
		refPtr = &ref
	}
	_, res, err := sales.NewConfirmManualQRRefundHandler(w.Sales).Handle(
		context.Background(), w.Actor,
		sales.ConfirmManualQRRefundCommand{
			RequestID:            uuid.New(),
			RefundID:             refundID,
			TransactionReference: refPtr,
		})
	require.NoError(t, err)
	return res
}

// FulfillAll advances every non-terminal Preparation Unit on sessionID to FULFILLED.
func (w *World) FulfillAll(t *testing.T, sessionID uuid.UUID) {
	t.Helper()
	sess := w.Session(t, sessionID)
	for _, unit := range sess.PreparationUnits {
		switch unit.State {
		case preparation.StateQueued:
			w.AdvanceUnit(t, unit.ID, preparation.StateInPreparation, preparation.StateReady, preparation.StateFulfilled)
		case preparation.StateInPreparation:
			w.AdvanceUnit(t, unit.ID, preparation.StateReady, preparation.StateFulfilled)
		case preparation.StateReady:
			w.AdvanceUnit(t, unit.ID, preparation.StateFulfilled)
		}
	}
}

// CloseSession closes sessionID into an immutable Completed Sale.
func (w *World) CloseSession(t *testing.T, sessionID uuid.UUID) sales.CompletedSaleResponse {
	t.Helper()
	_, sale, err := sales.NewCloseServiceSessionHandler(w.Sales).Handle(
		context.Background(), w.Actor,
		sales.CloseServiceSessionCommand{RequestID: uuid.New(), ServiceSessionID: sessionID})
	require.NoError(t, err)
	return sale
}

// FinishSale pays any remaining balance on checkID in cash, fulfills every
// live Preparation Unit, and closes sessionID into a Completed Sale.
func (w *World) FinishSale(t *testing.T, sessionID, checkID uuid.UUID) sales.CompletedSaleResponse {
	t.Helper()
	check := w.Check(t, sessionID, checkID)
	if check.BalanceVND > 0 {
		w.PayCash(t, sessionID, checkID, check.BalanceVND, check.BalanceVND)
	}
	w.FulfillAll(t, sessionID)
	return w.CloseSession(t, sessionID)
}

// PaidSale opens a takeaway Session for lines, settles the Check in full with
// Cash, and submits the order while leaving preparation and closure open.
func (w *World) PaidSale(t *testing.T, lines ...Line) Sale {
	t.Helper()
	sessionID, checkID := w.OpenTakeaway(t, lines...)
	balance := w.Check(t, sessionID, checkID).BalanceVND
	var paymentID uuid.UUID
	if balance > 0 {
		paymentID = w.PayCash(t, sessionID, checkID, balance, balance).ID
	}
	w.Submit(t, sessionID)
	return Sale{SessionID: sessionID, CheckID: checkID, PaymentID: paymentID}
}

// ClosedSale opens a takeaway Session for lines, pays the Check in full with
// Cash, submits, fulfills every unit, and closes the Session into a Completed Sale.
func (w *World) ClosedSale(t *testing.T, lines ...Line) Sale {
	t.Helper()
	s := w.PaidSale(t, lines...)
	w.FulfillAll(t, s.SessionID)
	s.CompletedSaleID = w.CloseSession(t, s.SessionID).ID
	return s
}

// RefundedSale produces a valid Completed Sale with a completed post-sale Cash
// Refund covering one unit of refundItem. The Check is paid in full before
// submission, the unit is wasted before closure, the Session closes, the Waste
// is comped POST_SALE, and a Cash Refund settles the adjustment.
func (w *World) RefundedSale(t *testing.T, refundItem uuid.UUID, extra ...Line) Sale {
	t.Helper()
	lines := append([]Line{{Item: refundItem, Quantity: 1}}, extra...)
	s := w.PaidSale(t, lines...)
	wasteID := w.WasteUnit(t, s.SessionID, refundItem)
	w.FulfillAll(t, s.SessionID)
	completed := w.CloseSession(t, s.SessionID)
	comp := w.CompWaste(t, wasteID)
	refund := w.RecordCashRefund(t, s.CheckID, s.PaymentID, comp.Comp.ChargeAdjustmentID, comp.Comp.AmountVND)
	return Sale{
		SessionID:       s.SessionID,
		CheckID:         s.CheckID,
		CompletedSaleID: completed.ID,
		PaymentID:       s.PaymentID,
		AdjustmentID:    comp.Comp.ChargeAdjustmentID,
		RefundID:        refund.Refund.ID,
	}
}

// OpenShift opens a Sales Shift through the real shift command.
func (w *World) OpenShift(t *testing.T, openingFloatVND int64) shift.SalesShiftResponse {
	t.Helper()
	_, res, err := shift.NewOpenShiftHandler(w.Shift).Handle(
		context.Background(), w.Actor,
		shift.OpenShiftCommand{RequestID: uuid.New(), OpeningFloatVND: &openingFloatVND})
	require.NoError(t, err)
	return res
}

// StartReconciliation transitions shiftID to CLOSING with countedCashVND.
func (w *World) StartReconciliation(t *testing.T, shiftID uuid.UUID, countedCashVND int64) shift.ClosingShiftResponse {
	t.Helper()
	_, res, err := shift.NewStartReconciliationHandler(w.Shift).Handle(
		context.Background(), w.Actor,
		shift.StartReconciliationCommand{
			RequestID:      uuid.New(),
			ShiftID:        shiftID,
			CountedCashVND: &countedCashVND,
		})
	require.NoError(t, err)
	return res
}

// RecordQRObservation appends a Manual QR observation attempt to shiftID.
func (w *World) RecordQRObservation(t *testing.T, shiftID uuid.UUID, receivedVND, refundedVND int64) shift.QRObservationResponse {
	t.Helper()
	_, res, err := shift.NewRecordQRObservationHandler(w.Shift).Handle(
		context.Background(), w.Actor,
		shift.RecordQRObservationCommand{
			RequestID:           uuid.New(),
			ShiftID:             shiftID,
			ObservedReceivedVND: &receivedVND,
			ObservedRefundedVND: &refundedVND,
		})
	require.NoError(t, err)
	return res.QRObservation
}

// CloseShift closes a CLOSING Shift. When discrepancies are non-empty, the
// World's Approver credentials authorize the closure.
func (w *World) CloseShift(t *testing.T, shiftID, cashCountID, qrObsID uuid.UUID, discrepancies []shift.CloseDiscrepancyInput) shift.ClosedShiftDetailResponse {
	t.Helper()
	cmd := shift.CloseShiftCommand{
		RequestID:            uuid.New(),
		ShiftID:              shiftID,
		FinalCashCountID:     cashCountID,
		FinalQRObservationID: qrObsID,
		Discrepancies:        discrepancies,
	}
	if len(discrepancies) > 0 {
		cmd.ApproverLoginCode = w.Approver.LoginCode
		cmd.ManagerPIN = w.Approver.PIN
	}
	_, res, err := shift.NewCloseShiftHandler(w.Shift).Handle(
		context.Background(), w.Actor, cmd)
	require.NoError(t, err)
	return res
}
