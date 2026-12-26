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

func TestBuildOperationsResponse(t *testing.T) {
	period := PeriodQuery{
		From:            time.Date(2026, 12, 25, 17, 0, 0, 0, time.UTC),
		To:              time.Date(2026, 12, 26, 17, 0, 0, 0, time.UTC),
		TZOffsetMinutes: 420,
	}

	sid1 := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	sid2 := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	staff1 := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	t0 := time.Date(2026, 12, 26, 4, 0, 0, 0, time.UTC)

	lossRows := []sqlc.ReportsGetLossesByKindAndReasonRow{
		{Kind: "CANCELLATION", Reason: "CUSTOMER_CHANGED_MIND", Count: 2, AmountVnd: 80_000},
		{Kind: "CANCELLATION", Reason: "OUT_OF_STOCK", Count: 1, AmountVnd: 45_000},
		{Kind: "WASTE", Reason: "SPILLED", Count: 1, AmountVnd: 50_000},
		{Kind: "REMAKE", Reason: "QUALITY_ISSUE", Count: 2, AmountVnd: 90_000},
		{Kind: "COMP", Reason: "VIP_GUEST", Count: 1, AmountVnd: 55_000},
		{Kind: "REFUND", Reason: "OVERCHARGE", Count: 1, AmountVnd: 20_000},
		{Kind: "PAYMENT_VOID", Reason: "WRONG_METHOD", Count: 1, AmountVnd: 75_000},
	}

	incidentRows := []sqlc.ReportsListRecentIncidentsRow{
		{
			OccurredAt:       t0,
			Kind:             "WASTE",
			ItemOrLabel:      "Iced Latte",
			AmountVnd:        50_000,
			Reason:           "SPILLED",
			Note:             sql.NullString{String: "Đổ tại quầy", Valid: true},
			ActorName:        "An",
			ApproverName:     sql.NullString{Valid: false},
			ServiceSessionID: sid1,
		},
		{
			OccurredAt:       t0.Add(time.Minute),
			Kind:             "REFUND",
			ItemOrLabel:      "A001 - CASH",
			AmountVnd:        20_000,
			Reason:           "OVERCHARGE",
			Note:             sql.NullString{Valid: false},
			ActorName:        "Minh",
			ApproverName:     sql.NullString{String: "Hùng", Valid: true},
			ServiceSessionID: sid2,
		},
	}

	kdsRow := sqlc.ReportsGetKDSSpeedRow{
		TotalUnits:        25,
		FulfilledUnits:    18,
		CancelledUnits:    5,
		WastedUnits:       2,
		RemakeUnits:       3,
		AvgWaitSeconds:    sql.NullFloat64{Float64: 18.46, Valid: true},
		AvgPrepSeconds:    sql.NullFloat64{Float64: 95.12, Valid: true},
		AvgTotalSeconds:   sql.NullFloat64{Float64: 113.58, Valid: true},
		P90TotalSeconds:   sql.NullFloat64{Float64: 180.04, Valid: true},
		AvgHandoffSeconds: sql.NullFloat64{Float64: 24.75, Valid: true},
	}

	staffRows := []sqlc.ReportsGetStaffActivityRow{
		{
			StaffID:              staff1,
			DisplayName:          "Minh",
			LoginCode:            "MINH",
			Roles:                []string{"CASHIER", "MANAGER"},
			CompletedSalesCount:  15,
			PaymentsCollectedVnd: 950_000,
			PaymentsCount:        16,
			UnitsPreparedCount:   4,
			CancellationsCount:   1,
			WastesCount:          0,
			RefundsCount:         1,
			PaymentVoidsCount:    1,
		},
	}

	resp := buildOperationsResponse(period, lossRows, incidentRows, kdsRow, staffRows)

	assert.Equal(t, LossCategoryFigure{Count: 3, AmountVND: 125_000}, resp.Losses.Cancellations)
	assert.Equal(t, LossCategoryFigure{Count: 1, AmountVND: 50_000}, resp.Losses.Wastes)
	assert.Equal(t, LossCategoryFigure{Count: 2, AmountVND: 90_000}, resp.Losses.Remakes)
	assert.Equal(t, LossCategoryFigure{Count: 1, AmountVND: 55_000}, resp.Losses.Comps)
	assert.Equal(t, LossCategoryFigure{Count: 1, AmountVND: 20_000}, resp.Losses.Refunds)
	assert.Equal(t, LossCategoryFigure{Count: 1, AmountVND: 75_000}, resp.Losses.PaymentVoids)
	require.Len(t, resp.ByReason, 7)

	// Verify ServiceSessionID pointers do not alias the loop variable.
	require.Len(t, resp.RecentIncidents, 2)
	require.NotNil(t, resp.RecentIncidents[0].ServiceSessionID)
	require.NotNil(t, resp.RecentIncidents[1].ServiceSessionID)
	assert.Equal(t, sid1, *resp.RecentIncidents[0].ServiceSessionID)
	assert.Equal(t, sid2, *resp.RecentIncidents[1].ServiceSessionID)
	assert.NotSame(t, resp.RecentIncidents[0].ServiceSessionID, resp.RecentIncidents[1].ServiceSessionID)
	require.NotNil(t, resp.RecentIncidents[0].Note)
	assert.Equal(t, "Đổ tại quầy", *resp.RecentIncidents[0].Note)
	assert.Nil(t, resp.RecentIncidents[0].ApproverName)
	assert.Nil(t, resp.RecentIncidents[1].Note)
	require.NotNil(t, resp.RecentIncidents[1].ApproverName)
	assert.Equal(t, "Hùng", *resp.RecentIncidents[1].ApproverName)

	// Waste rate = wasted / (total - cancelled) = 2 / 20 = 10.0%.
	require.NotNil(t, resp.KDS.WasteRatePct)
	assert.Equal(t, 10.0, *resp.KDS.WasteRatePct)
	require.NotNil(t, resp.KDS.AvgWaitSeconds)
	assert.Equal(t, 18.5, *resp.KDS.AvgWaitSeconds)
	require.NotNil(t, resp.KDS.AvgPrepSeconds)
	assert.Equal(t, 95.1, *resp.KDS.AvgPrepSeconds)
	require.NotNil(t, resp.KDS.AvgTotalSeconds)
	assert.Equal(t, 113.6, *resp.KDS.AvgTotalSeconds)
	require.NotNil(t, resp.KDS.P90TotalSeconds)
	assert.Equal(t, 180.0, *resp.KDS.P90TotalSeconds)
	require.NotNil(t, resp.KDS.AvgHandoffSeconds)
	assert.Equal(t, 24.8, *resp.KDS.AvgHandoffSeconds)

	require.Len(t, resp.Staff, 1)
	assert.Equal(t, []string{"CASHIER", "MANAGER"}, resp.Staff[0].Roles)
	assert.Equal(t, int64(950_000), resp.Staff[0].PaymentsCollectedVND)
}

func TestBuildOperationsResponseEmptyAndZeroDenominator(t *testing.T) {
	period := PeriodQuery{
		From:            time.Date(2026, 12, 25, 17, 0, 0, 0, time.UTC),
		To:              time.Date(2026, 12, 26, 17, 0, 0, 0, time.UTC),
		TZOffsetMinutes: 420,
	}

	resp := buildOperationsResponse(period, nil, nil, sqlc.ReportsGetKDSSpeedRow{
		TotalUnits:     3,
		CancelledUnits: 3,
		WastedUnits:    0,
	}, []sqlc.ReportsGetStaffActivityRow{
		{StaffID: uuid.MustParse("99999999-9999-9999-9999-999999999999"), DisplayName: "A", LoginCode: "A", Roles: nil},
	})

	assert.Nil(t, resp.KDS.WasteRatePct)
	assert.Nil(t, resp.KDS.AvgWaitSeconds)
	assert.Nil(t, resp.KDS.AvgPrepSeconds)
	assert.Nil(t, resp.KDS.AvgTotalSeconds)
	assert.Nil(t, resp.KDS.P90TotalSeconds)
	assert.Nil(t, resp.KDS.AvgHandoffSeconds)
	require.NotNil(t, resp.ByReason)
	require.NotNil(t, resp.RecentIncidents)
	require.Len(t, resp.Staff, 1)
	require.NotNil(t, resp.Staff[0].Roles)
	assert.Empty(t, resp.Staff[0].Roles)

	raw, err := json.Marshal(resp)
	require.NoError(t, err)
	var decoded map[string]any
	require.NoError(t, json.Unmarshal(raw, &decoded))
	for _, key := range []string{"by_reason", "recent_incidents", "staff"} {
		_, isSlice := decoded[key].([]any)
		assert.True(t, isSlice, "expected %s to serialize as JSON array", key)
	}
}
