package reports

import (
	"database/sql"
	"encoding/json"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCanViewHandover(t *testing.T) {
	openerID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	starterID := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	closerID := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	otherID := uuid.MustParse("44444444-4444-4444-4444-444444444444")

	baseRow := func(state string) sqlc.ReportsGetShiftForHandoverRow {
		return sqlc.ReportsGetShiftForHandoverRow{
			ID:                       uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"),
			State:                    state,
			OpenedByStaffIdentityID:  openerID,
			StartedByStaffIdentityID: uuid.NullUUID{UUID: starterID, Valid: true},
			CloserStaffIdentityID:    uuid.NullUUID{UUID: closerID, Valid: true},
		}
	}

	tests := []struct {
		name            string
		isManager       bool
		canOperateShift bool
		actorID         uuid.UUID
		row             sqlc.ReportsGetShiftForHandoverRow
		want            bool
	}{
		{
			name:            "manager can view closed shift of another staff member",
			isManager:       true,
			canOperateShift: false,
			actorID:         otherID,
			row:             baseRow("CLOSED"),
			want:            true,
		},
		{
			name:            "manager can view closing shift of another staff member",
			isManager:       true,
			canOperateShift: false,
			actorID:         otherID,
			row:             baseRow("CLOSING"),
			want:            true,
		},
		{
			name:            "manager passes auth check for open shift so caller returns readiness conflict",
			isManager:       true,
			canOperateShift: false,
			actorID:         otherID,
			row:             baseRow("OPEN"),
			want:            true,
		},
		{
			name:            "cashier opener can view closing shift",
			isManager:       false,
			canOperateShift: true,
			actorID:         openerID,
			row:             baseRow("CLOSING"),
			want:            true,
		},
		{
			name:            "cashier reconciliation starter can view closing shift",
			isManager:       false,
			canOperateShift: true,
			actorID:         starterID,
			row:             baseRow("CLOSING"),
			want:            true,
		},
		{
			name:            "cashier closer can view closed shift",
			isManager:       false,
			canOperateShift: true,
			actorID:         closerID,
			row:             baseRow("CLOSED"),
			want:            true,
		},
		{
			name:            "cashier opener cannot view open shift",
			isManager:       false,
			canOperateShift: true,
			actorID:         openerID,
			row:             baseRow("OPEN"),
			want:            false,
		},
		{
			name:            "unrelated cashier cannot view closed shift",
			isManager:       false,
			canOperateShift: true,
			actorID:         otherID,
			row:             baseRow("CLOSED"),
			want:            false,
		},
		{
			name:            "barista without either capability cannot view own-id shift",
			isManager:       false,
			canOperateShift: false,
			actorID:         openerID,
			row:             baseRow("CLOSED"),
			want:            false,
		},
		{
			name:            "null starter and closer ids do not match uuid.Nil actor",
			isManager:       false,
			canOperateShift: true,
			actorID:         uuid.Nil,
			row: sqlc.ReportsGetShiftForHandoverRow{
				State:                    "CLOSED",
				OpenedByStaffIdentityID:  openerID,
				StartedByStaffIdentityID: uuid.NullUUID{Valid: false},
				CloserStaffIdentityID:    uuid.NullUUID{Valid: false},
			},
			want: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, canViewHandover(tc.isManager, tc.canOperateShift, tc.actorID, tc.row))
		})
	}
}

func TestAggregateShiftsSummaryAndBuildResponse(t *testing.T) {
	period := PeriodQuery{
		From:            time.Date(2026, 12, 25, 17, 0, 0, 0, time.UTC),
		To:              time.Date(2026, 12, 27, 17, 0, 0, 0, time.UTC),
		TZOffsetMinutes: 420,
	}

	shift1 := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	shift2 := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	closure1 := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")
	closure2 := uuid.MustParse("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb")
	openerID := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	closerID := uuid.MustParse("44444444-4444-4444-4444-444444444444")

	rows := []sqlc.ReportsListClosedShiftsRow{
		{
			SalesShiftID:                  shift1,
			ClosureID:                     closure1,
			OpenedAt:                      time.Date(2026, 12, 26, 1, 0, 0, 0, time.UTC),
			ClosedAt:                      time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC),
			OpenerID:                      openerID,
			OpenerDisplayName:             "Lan",
			OpenerLoginCode:               "LAN",
			CloserID:                      closerID,
			CloserDisplayName:             "Minh",
			CloserLoginCode:               "MINH",
			CompletedSalesCount:           12,
			OpeningFloatVnd:               500_000,
			PayInVnd:                      200_000,
			PayOutVnd:                     50_000,
			CashPaymentVnd:                600_000,
			CashPaymentVoidVnd:            50_000,
			CashRefundVnd:                 30_000,
			ExpectedCashVnd:               1_170_000,
			ObservedCashVnd:               1_160_000,
			CashDifferenceVnd:             -10_000,
			ManualQrPaymentVnd:            400_000,
			ManualQrPaymentVoidVnd:        20_000,
			ExpectedManualQrReceivedVnd:   380_000,
			ObservedManualQrReceivedVnd:   380_000,
			ManualQrReceivedDifferenceVnd: 0,
			ManualQrRefundVnd:             10_000,
			ObservedManualQrRefundedVnd:   5_000,
			ManualQrRefundedDifferenceVnd: -5_000,
			HasDiscrepancy:                true,
		},
		{
			SalesShiftID:                  shift2,
			ClosureID:                     closure2,
			OpenedAt:                      time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC),
			ClosedAt:                      time.Date(2026, 12, 26, 16, 0, 0, 0, time.UTC),
			OpenerID:                      openerID,
			OpenerDisplayName:             "Lan",
			OpenerLoginCode:               "LAN",
			CloserID:                      openerID,
			CloserDisplayName:             "Lan",
			CloserLoginCode:               "LAN",
			CompletedSalesCount:           8,
			OpeningFloatVnd:               500_000,
			PayInVnd:                      0,
			PayOutVnd:                     100_000,
			CashPaymentVnd:                300_000,
			CashPaymentVoidVnd:            0,
			CashRefundVnd:                 0,
			ExpectedCashVnd:               700_000,
			ObservedCashVnd:               700_000,
			CashDifferenceVnd:             0,
			ManualQrPaymentVnd:            250_000,
			ManualQrPaymentVoidVnd:        0,
			ExpectedManualQrReceivedVnd:   250_000,
			ObservedManualQrReceivedVnd:   270_000,
			ManualQrReceivedDifferenceVnd: 20_000,
			ManualQrRefundVnd:             0,
			ObservedManualQrRefundedVnd:   0,
			ManualQrRefundedDifferenceVnd: 0,
			HasDiscrepancy:                false,
		},
	}

	banner := &ActiveShiftBanner{
		ID:              uuid.MustParse("55555555-5555-5555-5555-555555555555"),
		State:           "OPEN",
		OpenedAt:        time.Date(2026, 12, 27, 1, 0, 0, 0, time.UTC),
		Opener:          StaffRef{ID: openerID, DisplayName: "Lan", LoginCode: "LAN"},
		OpeningFloatVND: 500_000,
	}

	resp := buildShiftsResponse(period, rows, banner)
	assert.Equal(t, int64(2), resp.Summary.ClosedShiftsCount)
	assert.Equal(t, int64(1), resp.Summary.DiscrepancyShiftsCount)
	// Cash net: (600k - 50k - 30k) + (300k - 0 - 0) = 520k + 300k = 820k.
	assert.Equal(t, int64(820_000), resp.Summary.TotalNetCashSalesVND)
	// QR net: (380k - 10k) + (250k - 0) = 370k + 250k = 620k.
	assert.Equal(t, int64(620_000), resp.Summary.TotalNetQRSalesVND)
	assert.Equal(t, int64(200_000), resp.Summary.TotalPayInVND)
	assert.Equal(t, int64(150_000), resp.Summary.TotalPayOutVND)
	assert.Equal(t, int64(-10_000), resp.Summary.TotalCashDifferenceVND)
	assert.Equal(t, int64(20_000), resp.Summary.TotalQRReceivedDifferenceVND)
	assert.Equal(t, int64(-5_000), resp.Summary.TotalQRRefundedDifferenceVND)
	require.NotNil(t, resp.ActiveShift)
	assert.Equal(t, banner.ID, resp.ActiveShift.ID)
	require.Len(t, resp.Shifts, 2)
	assert.Equal(t, shift1, resp.Shifts[0].ShiftID)
	assert.Equal(t, "Minh", resp.Shifts[0].Closer.DisplayName)
	assert.True(t, resp.Shifts[0].HasDiscrepancy)

	t.Run("empty dataset serializes shifts as empty array and active_shift as null", func(t *testing.T) {
		empty := buildShiftsResponse(period, nil, nil)
		require.NotNil(t, empty.Shifts)
		assert.Empty(t, empty.Shifts)
		assert.Nil(t, empty.ActiveShift)

		raw, err := json.Marshal(empty)
		require.NoError(t, err)
		var decoded map[string]any
		require.NoError(t, json.Unmarshal(raw, &decoded))
		_, isSlice := decoded["shifts"].([]any)
		assert.True(t, isSlice)
		assert.Nil(t, decoded["active_shift"])
	})
}

func TestBuildHandoverResponseClosingAndClosed(t *testing.T) {
	shiftID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	recID := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	closureID := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	openerID := uuid.MustParse("44444444-4444-4444-4444-444444444444")
	closerID := uuid.MustParse("55555555-5555-5555-5555-555555555555")
	approverID := uuid.MustParse("66666666-6666-6666-6666-666666666666")
	moveID := uuid.MustParse("77777777-7777-7777-7777-777777777777")
	openedAt := time.Date(2026, 12, 26, 1, 0, 0, 0, time.UTC)
	closedAt := time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC)

	store := sqlc.ReportsGetStoreProfileForHandoverRow{
		StoreName: "Cafe Phố",
		Address:   "12 Nguyễn Huệ",
		Hotline:   "0909123456",
	}
	sales := sqlc.ReportsGetShiftSalesSummaryRow{
		CompletedSalesCount: 10,
		UnitsSold:           18,
		GrossSalesVnd:       700_000,
		CompVnd:             50_000,
		CancelledVnd:        25_000,
		RefundedVnd:         40_000,
		CancelledUnits:      1,
		WastedUnits:         2,
		RemakeUnits:         1,
	}
	movements := []sqlc.ReportsListShiftCashMovementsRow{
		{
			ID:                   moveID,
			OccurredAt:           openedAt.Add(time.Hour),
			Method:               "PAY_IN",
			AmountVnd:            100_000,
			Reason:               "CHANGE_FUND",
			Note:                 sql.NullString{String: "Bổ sung tiền lẻ", Valid: true},
			InitiatorID:          openerID,
			InitiatorDisplayName: "Lan",
			InitiatorLoginCode:   "LAN",
			ApproverID:           approverID,
			ApproverDisplayName:  "Hùng",
			ApproverLoginCode:    "HUNG",
		},
	}

	t.Run("closing shift uses latest evidence and leaves missing observations nil", func(t *testing.T) {
		row := sqlc.ReportsGetShiftForHandoverRow{
			ID:                             shiftID,
			State:                          "CLOSING",
			OpenedAt:                       openedAt,
			OpenedByStaffIdentityID:        openerID,
			OpenerDisplayName:              "Lan",
			OpenerLoginCode:                "LAN",
			OpeningFloatVnd:                500_000,
			ReconciliationID:               uuid.NullUUID{UUID: recID, Valid: true},
			RecPayInVnd:                    sql.NullInt64{Int64: 100_000, Valid: true},
			RecPayOutVnd:                   sql.NullInt64{Int64: 50_000, Valid: true},
			RecCashPaymentVnd:              sql.NullInt64{Int64: 400_000, Valid: true},
			RecCashPaymentVoidVnd:          sql.NullInt64{Int64: 20_000, Valid: true},
			RecCashRefundVnd:               sql.NullInt64{Int64: 10_000, Valid: true},
			RecExpectedCashVnd:             sql.NullInt64{Int64: 920_000, Valid: true},
			RecManualQrPaymentVnd:          sql.NullInt64{Int64: 300_000, Valid: true},
			RecManualQrPaymentVoidVnd:      sql.NullInt64{Int64: 0, Valid: true},
			RecExpectedManualQrReceivedVnd: sql.NullInt64{Int64: 300_000, Valid: true},
			RecManualQrRefundVnd:           sql.NullInt64{Int64: 30_000, Valid: true},
		}
		evidence := sqlc.ReportsGetLatestShiftEvidenceRow{
			CountedCashVnd:      sql.NullInt64{Int64: 910_000, Valid: true},
			ObservedReceivedVnd: sql.NullInt64{Valid: false},
			ObservedRefundedVnd: sql.NullInt64{Int64: 30_000, Valid: true},
		}

		resp := buildHandoverResponse(row, store, sales, movements, evidence, nil)
		assert.Equal(t, "Cafe Phố", resp.Store.StoreName)
		assert.Nil(t, resp.Shift.ClosedAt)
		assert.Nil(t, resp.Shift.Closer)
		assert.Nil(t, resp.Shift.Approver)
		assert.Equal(t, int64(650_000), resp.SalesSummary.NetRevenueVND, "gross - comp, never minus refund")

		require.NotNil(t, resp.Reconciliation.ObservedCashVND)
		assert.Equal(t, int64(910_000), *resp.Reconciliation.ObservedCashVND)
		require.NotNil(t, resp.Reconciliation.CashDifferenceVND)
		assert.Equal(t, int64(-10_000), *resp.Reconciliation.CashDifferenceVND)
		assert.Nil(t, resp.Reconciliation.ObservedManualQRReceivedVND)
		assert.Nil(t, resp.Reconciliation.ManualQRReceivedDifferenceVND)
		require.NotNil(t, resp.Reconciliation.ObservedManualQRRefundedVND)
		assert.Equal(t, int64(30_000), *resp.Reconciliation.ObservedManualQRRefundedVND)
		require.NotNil(t, resp.Reconciliation.ManualQRRefundedDifferenceVND)
		assert.Equal(t, int64(0), *resp.Reconciliation.ManualQRRefundedDifferenceVND)
		require.NotNil(t, resp.Discrepancies)
		assert.Empty(t, resp.Discrepancies)
		require.Len(t, resp.CashMovements, 1)
		require.NotNil(t, resp.CashMovements[0].Note)
		assert.Equal(t, "Bổ sung tiền lẻ", *resp.CashMovements[0].Note)
	})

	t.Run("closed shift uses immutable closure fields and discrepancy rows", func(t *testing.T) {
		row := sqlc.ReportsGetShiftForHandoverRow{
			ID:                                 shiftID,
			State:                              "CLOSED",
			OpenedAt:                           openedAt,
			OpenedByStaffIdentityID:            openerID,
			OpenerDisplayName:                  "Lan",
			OpenerLoginCode:                    "LAN",
			OpeningFloatVnd:                    500_000,
			ClosureID:                          uuid.NullUUID{UUID: closureID, Valid: true},
			ClosedAt:                           sql.NullTime{Time: closedAt, Valid: true},
			CloserStaffIdentityID:              uuid.NullUUID{UUID: closerID, Valid: true},
			CloserDisplayName:                  sql.NullString{String: "Minh", Valid: true},
			CloserLoginCode:                    sql.NullString{String: "MINH", Valid: true},
			ApprovedByStaffIdentityID:          uuid.NullUUID{UUID: approverID, Valid: true},
			ApproverDisplayName:                sql.NullString{String: "Hùng", Valid: true},
			ApproverLoginCode:                  sql.NullString{String: "HUNG", Valid: true},
			ClosePayInVnd:                      sql.NullInt64{Int64: 100_000, Valid: true},
			ClosePayOutVnd:                     sql.NullInt64{Int64: 50_000, Valid: true},
			CloseCashPaymentVnd:                sql.NullInt64{Int64: 400_000, Valid: true},
			CloseCashPaymentVoidVnd:            sql.NullInt64{Int64: 20_000, Valid: true},
			CloseCashRefundVnd:                 sql.NullInt64{Int64: 10_000, Valid: true},
			CloseExpectedCashVnd:               sql.NullInt64{Int64: 920_000, Valid: true},
			CloseObservedCashVnd:               sql.NullInt64{Int64: 900_000, Valid: true},
			CloseCashDifferenceVnd:             sql.NullInt64{Int64: -20_000, Valid: true},
			CloseManualQrPaymentVnd:            sql.NullInt64{Int64: 300_000, Valid: true},
			CloseManualQrPaymentVoidVnd:        sql.NullInt64{Int64: 0, Valid: true},
			CloseExpectedManualQrReceivedVnd:   sql.NullInt64{Int64: 300_000, Valid: true},
			CloseObservedManualQrReceivedVnd:   sql.NullInt64{Int64: 300_000, Valid: true},
			CloseManualQrReceivedDifferenceVnd: sql.NullInt64{Int64: 0, Valid: true},
			CloseManualQrRefundVnd:             sql.NullInt64{Int64: 30_000, Valid: true},
			CloseObservedManualQrRefundedVnd:   sql.NullInt64{Int64: 30_000, Valid: true},
			CloseManualQrRefundedDifferenceVnd: sql.NullInt64{Int64: 0, Valid: true},
		}
		discs := []sqlc.ReportsListShiftDiscrepanciesRow{
			{
				Dimension:     "CASH",
				ExpectedVnd:   920_000,
				ObservedVnd:   900_000,
				DifferenceVnd: -20_000,
				Reason:        "COUNT_SHORT",
				Note:          sql.NullString{String: "Thiếu 20k", Valid: true},
			},
		}

		resp := buildHandoverResponse(row, store, sales, nil, sqlc.ReportsGetLatestShiftEvidenceRow{}, discs)
		require.NotNil(t, resp.Shift.ClosedAt)
		assert.Equal(t, closedAt, *resp.Shift.ClosedAt)
		require.NotNil(t, resp.Shift.Closer)
		assert.Equal(t, "Minh", resp.Shift.Closer.DisplayName)
		require.NotNil(t, resp.Shift.Approver)
		assert.Equal(t, "Hùng", resp.Shift.Approver.DisplayName)
		require.NotNil(t, resp.Reconciliation.ObservedCashVND)
		assert.Equal(t, int64(900_000), *resp.Reconciliation.ObservedCashVND)
		require.NotNil(t, resp.Reconciliation.CashDifferenceVND)
		assert.Equal(t, int64(-20_000), *resp.Reconciliation.CashDifferenceVND)
		require.NotNil(t, resp.CashMovements)
		assert.Empty(t, resp.CashMovements)
		require.Len(t, resp.Discrepancies, 1)
		assert.Equal(t, "CASH", resp.Discrepancies[0].Dimension)
		require.NotNil(t, resp.Discrepancies[0].Note)
		assert.Equal(t, "Thiếu 20k", *resp.Discrepancies[0].Note)
	})
}
