//go:build integration

package reports_test

import (
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/sales"
	"github.com/Mirai3103/open-pos/apps/server/internal/testdb/fixtures"
	"github.com/Mirai3103/open-pos/apps/server/internal/testworld"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWorldProducesPaidClosedAndRefundedSales(t *testing.T) {
	db := reportsTestDB
	q := sqlc.New(db)
	truncateReports(t, db)
	mustExec(t, db, `
		INSERT INTO store_profile (id, store_name, address, hotline, transfer_prefix)
		VALUES (1, 'The MAY Coffee', '123 Lê Lợi', '0909000111', 'MAY')
		ON CONFLICT (id) DO NOTHING`)

	manager := newStaffSeed(t, q, "Quản lý Minh", "MGR01", auth.RoleManager, auth.WorkspaceManager)
	pin, err := auth.HashPin(fixtures.PIN)
	require.NoError(t, err)
	mustExec(t, db, `UPDATE staff_identities SET pin_hash = $1 WHERE id = $2`, pin, manager.actor.StaffID)

	w := testworld.New(db, q, manager.actor, testworld.Approver{LoginCode: "MGR01", PIN: fixtures.PIN})
	shiftResp := w.OpenShift(t, 500_000)
	cat := w.AddCategory(t, "Coffee")
	espresso := w.AddItem(t, cat, "Espresso", 40_000)
	cake := w.AddItem(t, cat, "Cake", 60_000)

	paid := w.PaidSale(t, testworld.Line{Item: espresso, Quantity: 1})
	require.NotEqual(t, uuid.Nil, paid.SessionID)
	require.NotEqual(t, uuid.Nil, paid.CheckID)
	require.NotEqual(t, uuid.Nil, paid.PaymentID)
	assert.Equal(t, uuid.Nil, paid.CompletedSaleID)
	paidCheck := w.Check(t, paid.SessionID, paid.CheckID)
	assert.Equal(t, sales.CheckStateSettled, paidCheck.State)
	assert.EqualValues(t, 40_000, paidCheck.EffectiveReceivedVND)

	closed := w.ClosedSale(t, testworld.Line{Item: espresso, Quantity: 2})
	require.NotEqual(t, uuid.Nil, closed.CompletedSaleID)
	require.NotEqual(t, uuid.Nil, closed.PaymentID)

	refunded := w.RefundedSale(t, cake, testworld.Line{Item: espresso, Quantity: 1})
	require.NotEqual(t, uuid.Nil, refunded.CompletedSaleID)
	require.NotEqual(t, uuid.Nil, refunded.AdjustmentID)
	require.NotEqual(t, uuid.Nil, refunded.RefundID)

	// After closing the active paid session, reconciliation starts cleanly:
	// Expected Cash = 500k + 40k (paid) + 80k (closed) + 100k (refunded) - 60k (refund) = 660k.
	w.FulfillAll(t, paid.SessionID)
	w.CloseSession(t, paid.SessionID)
	closing := w.StartReconciliation(t, shiftResp.ID, 660_000)
	assert.EqualValues(t, 660_000, closing.Reconciliation.ExpectedCashVND)
	assert.EqualValues(t, 60_000, closing.Reconciliation.CashRefundVND)
	assert.EqualValues(t, 0, closing.Reconciliation.PendingRefundVND)
	assert.EqualValues(t, 0, closing.Reconciliation.UnresolvedPostSaleAdjustmentVND)
}
