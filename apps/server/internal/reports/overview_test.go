package reports

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildOverviewTotals(t *testing.T) {
	t.Run("no double deduction when wasted sale is comped and refunded", func(t *testing.T) {
		got := buildOverviewTotals(sqlc.ReportsGetOverviewTotalsRow{
			CompletedSalesCount:  1,
			UnitsSold:            1,
			GrossSalesVnd:        50_000,
			CompVnd:              50_000,
			CancelledVnd:         0,
			RefundedVnd:          50_000,
			TotalNetCollectedVnd: 0, // 50,000 payment - 50,000 refund
		})

		assert.Equal(t, int64(1), got.CompletedSalesCount)
		assert.Equal(t, int64(1), got.UnitsSold)
		assert.Equal(t, int64(50_000), got.GrossSalesVND)
		assert.Equal(t, int64(50_000), got.CompVND)
		assert.Equal(t, int64(0), got.CancelledVND)
		assert.Equal(t, int64(50_000), got.RefundedVND)
		assert.Equal(t, int64(0), got.NetRevenueVND, "refunded_vnd must NEVER be subtracted from net_revenue_vnd")
		assert.Equal(t, int64(50_000), got.DeductionsVND)
		assert.Equal(t, int64(0), got.TotalNetCollectedVND)
		require.NotNil(t, got.AverageOrderValueVND)
		assert.Equal(t, int64(0), *got.AverageOrderValueVND)
	})

	t.Run("quiet day with post-sale comp and zero completed sales", func(t *testing.T) {
		got := buildOverviewTotals(sqlc.ReportsGetOverviewTotalsRow{
			CompletedSalesCount:  0,
			UnitsSold:            0,
			GrossSalesVnd:        0,
			CompVnd:              35_000,
			CancelledVnd:         15_000,
			RefundedVnd:          35_000,
			TotalNetCollectedVnd: -35_000,
		})

		assert.Equal(t, int64(-35_000), got.NetRevenueVND)
		assert.Equal(t, int64(50_000), got.DeductionsVND)
		assert.Equal(t, int64(-35_000), got.TotalNetCollectedVND)
		assert.Nil(t, got.AverageOrderValueVND, "AOV must be nil when completed_sales_count == 0")
	})

	t.Run("average order value rounds to nearest VND", func(t *testing.T) {
		got := buildOverviewTotals(sqlc.ReportsGetOverviewTotalsRow{
			CompletedSalesCount: 3,
			UnitsSold:           5,
			GrossSalesVnd:       220_000,
			CompVnd:             20_000,
		})

		assert.Equal(t, int64(200_000), got.NetRevenueVND)
		require.NotNil(t, got.AverageOrderValueVND)
		assert.Equal(t, int64(66_667), *got.AverageOrderValueVND)
	})
}

func TestBuildPaymentMethods(t *testing.T) {
	t.Run("computes shares across positive methods and sorts deterministically", func(t *testing.T) {
		got := buildPaymentMethods([]sqlc.ReportsGetPaymentMethodTotalsRow{
			{
				Method:          "MANUAL_QR",
				ReceivedVnd:     70_000,
				ReceivedCount:   2,
				RefundedVnd:     20_000,
				RefundedCount:   1,
				NetCollectedVnd: 50_000,
			},
			{
				Method:          "CASH",
				ReceivedVnd:     150_000,
				ReceivedCount:   3,
				RefundedVnd:     0,
				RefundedCount:   0,
				NetCollectedVnd: 150_000,
			},
		})

		require.Len(t, got, 2)
		assert.Equal(t, "CASH", got[0].Method)
		assert.Equal(t, int64(150_000), got[0].NetCollectedVND)
		require.NotNil(t, got[0].SharePct)
		assert.Equal(t, 75.0, *got[0].SharePct)

		assert.Equal(t, "MANUAL_QR", got[1].Method)
		assert.Equal(t, int64(50_000), got[1].NetCollectedVND)
		require.NotNil(t, got[1].SharePct)
		assert.Equal(t, 25.0, *got[1].SharePct)
	})

	t.Run("non-positive method gets nil share while positive method gets 100 pct", func(t *testing.T) {
		got := buildPaymentMethods([]sqlc.ReportsGetPaymentMethodTotalsRow{
			{Method: "CASH", ReceivedVnd: 100_000, ReceivedCount: 2, NetCollectedVnd: 100_000},
			{Method: "MANUAL_QR", ReceivedVnd: 0, RefundedVnd: 20_000, RefundedCount: 1, NetCollectedVnd: -20_000},
		})

		require.Len(t, got, 2)
		require.NotNil(t, got[0].SharePct)
		assert.Equal(t, 100.0, *got[0].SharePct)
		assert.Nil(t, got[1].SharePct)
	})

	t.Run("zero total positive net collected yields nil shares", func(t *testing.T) {
		got := buildPaymentMethods([]sqlc.ReportsGetPaymentMethodTotalsRow{
			{Method: "CASH", NetCollectedVnd: 0},
			{Method: "MANUAL_QR", NetCollectedVnd: -10_000},
		})

		require.Len(t, got, 2)
		assert.Nil(t, got[0].SharePct)
		assert.Nil(t, got[1].SharePct)
	})

	t.Run("empty input returns non-nil slice", func(t *testing.T) {
		got := buildPaymentMethods(nil)
		require.NotNil(t, got)
		assert.Empty(t, got)
	})
}

func TestBuildServiceModes(t *testing.T) {
	t.Run("computes net revenue, rounded AOV, and share percentages", func(t *testing.T) {
		got := buildServiceModes([]sqlc.ReportsGetServiceModeTotalsRow{
			{ServiceMode: "TAKEAWAY", SalesCount: 1, UnitsSold: 1, GrossSalesVnd: 45_000, CompVnd: 5_000},
			{ServiceMode: "DINE_IN", SalesCount: 3, UnitsSold: 5, GrossSalesVnd: 170_000, CompVnd: 10_000},
		})

		require.Len(t, got, 2)
		assert.Equal(t, "DINE_IN", got[0].ServiceMode)
		assert.Equal(t, int64(160_000), got[0].NetRevenueVND)
		require.NotNil(t, got[0].AverageOrderValueVND)
		assert.Equal(t, int64(53_333), *got[0].AverageOrderValueVND)
		require.NotNil(t, got[0].SharePct)
		assert.Equal(t, 80.0, *got[0].SharePct)

		assert.Equal(t, "TAKEAWAY", got[1].ServiceMode)
		assert.Equal(t, int64(40_000), got[1].NetRevenueVND)
		require.NotNil(t, got[1].AverageOrderValueVND)
		assert.Equal(t, int64(40_000), *got[1].AverageOrderValueVND)
		require.NotNil(t, got[1].SharePct)
		assert.Equal(t, 20.0, *got[1].SharePct)
	})

	t.Run("zero sales count yields nil AOV and zero denominator yields nil share", func(t *testing.T) {
		got := buildServiceModes([]sqlc.ReportsGetServiceModeTotalsRow{
			{ServiceMode: "DINE_IN", SalesCount: 0, UnitsSold: 0, GrossSalesVnd: 0, CompVnd: 0},
			{ServiceMode: "TAKEAWAY", SalesCount: 0, UnitsSold: 0, GrossSalesVnd: 0, CompVnd: 0},
		})

		require.Len(t, got, 2)
		for _, mode := range got {
			assert.Nil(t, mode.AverageOrderValueVND)
			assert.Nil(t, mode.SharePct)
		}
	})

	t.Run("zero revenue mode alongside positive mode gets 0.0 share while negative mode gets nil share", func(t *testing.T) {
		got := buildServiceModes([]sqlc.ReportsGetServiceModeTotalsRow{
			{ServiceMode: "DINE_IN", SalesCount: 2, UnitsSold: 2, GrossSalesVnd: 100_000, CompVnd: 0},
			{ServiceMode: "TAKEAWAY", SalesCount: 0, UnitsSold: 0, GrossSalesVnd: 0, CompVnd: 0},
		})
		require.Len(t, got, 2)
		require.NotNil(t, got[0].SharePct)
		assert.Equal(t, 100.0, *got[0].SharePct)
		require.NotNil(t, got[1].SharePct)
		assert.Equal(t, 0.0, *got[1].SharePct)

		gotNeg := buildServiceModes([]sqlc.ReportsGetServiceModeTotalsRow{
			{ServiceMode: "DINE_IN", SalesCount: 2, UnitsSold: 2, GrossSalesVnd: 100_000, CompVnd: 0},
			{ServiceMode: "TAKEAWAY", SalesCount: 1, UnitsSold: 1, GrossSalesVnd: 10_000, CompVnd: 20_000},
		})
		require.Len(t, gotNeg, 2)
		require.NotNil(t, gotNeg[0].SharePct)
		assert.Equal(t, 100.0, *gotNeg[0].SharePct)
		assert.Nil(t, gotNeg[1].SharePct)
	})
}

func TestBuildDailyRows(t *testing.T) {
	period := PeriodQuery{
		From:            time.Date(2026, 12, 25, 17, 0, 0, 0, time.UTC), // 2026-12-26 00:00 UTC+7
		To:              time.Date(2026, 12, 28, 17, 0, 0, 0, time.UTC), // 2026-12-29 00:00 UTC+7
		TZOffsetMinutes: 420,
	}

	got := buildDailyRows(period, []sqlc.ReportsGetOverviewDailyRow{
		{
			Day:            time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC),
			SalesCount:     4,
			UnitsSold:      7,
			GrossSalesVnd:  250_000,
			CompVnd:        25_000,
			CashNetVnd:     125_000,
			ManualQrNetVnd: 100_000,
			RefundedVnd:    15_000,
		},
		{
			Day:           time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC),
			SalesCount:    0,
			UnitsSold:     0,
			GrossSalesVnd: 0,
			CompVnd:       20_000,
		},
	})

	require.Len(t, got, 3)

	assert.Equal(t, DailyOverviewRow{Date: "2026-12-26"}, got[0])
	assert.Equal(t, DailyOverviewRow{
		Date:           "2026-12-27",
		SalesCount:     4,
		UnitsSold:      7,
		CashNetVND:     125_000,
		ManualQRNetVND: 100_000,
		RefundedVND:    15_000,
		CompVND:        25_000,
		NetRevenueVND:  225_000,
	}, got[1])
	assert.Equal(t, DailyOverviewRow{
		Date:          "2026-12-28",
		CompVND:       20_000,
		NetRevenueVND: -20_000,
	}, got[2])
}

func TestBuildHourlyRows(t *testing.T) {
	got := buildHourlyRows([]sqlc.ReportsGetOverviewHourlyRow{
		{Hour: 8, SalesCount: 3, UnitsSold: 5, GrossSalesVnd: 180_000, CompVnd: 10_000},
		{Hour: 21, SalesCount: 1, UnitsSold: 1, GrossSalesVnd: 45_000, CompVnd: 0},
	})

	require.Len(t, got, 24)
	for h := 0; h < 24; h++ {
		assert.Equal(t, h, got[h].Hour)
		switch h {
		case 8:
			assert.Equal(t, int64(3), got[h].SalesCount)
			assert.Equal(t, int64(5), got[h].UnitsSold)
			assert.Equal(t, int64(170_000), got[h].NetRevenueVND)
		case 21:
			assert.Equal(t, int64(1), got[h].SalesCount)
			assert.Equal(t, int64(1), got[h].UnitsSold)
			assert.Equal(t, int64(45_000), got[h].NetRevenueVND)
		default:
			assert.Equal(t, int64(0), got[h].SalesCount)
			assert.Equal(t, int64(0), got[h].UnitsSold)
			assert.Equal(t, int64(0), got[h].NetRevenueVND)
		}
	}
}

func TestOverviewJSONNoNullSlices(t *testing.T) {
	period := PeriodQuery{
		From:            time.Date(2026, 12, 25, 17, 0, 0, 0, time.UTC),
		To:              time.Date(2026, 12, 26, 17, 0, 0, 0, time.UTC),
		TZOffsetMinutes: 420,
	}
	resp := OverviewReportResponse{
		From:            period.From,
		To:              period.To,
		TZOffsetMinutes: period.TZOffsetMinutes,
		Totals:          buildOverviewTotals(sqlc.ReportsGetOverviewTotalsRow{}),
		PreviousTotals:  buildOverviewTotals(sqlc.ReportsGetOverviewTotalsRow{}),
		PaymentMethods:  buildPaymentMethods(nil),
		ServiceModes:    buildServiceModes(nil),
		Days:            buildDailyRows(period, nil),
		Hours:           buildHourlyRows(nil),
	}

	raw, err := json.Marshal(resp)
	require.NoError(t, err)

	var decoded map[string]any
	require.NoError(t, json.Unmarshal(raw, &decoded))

	for _, key := range []string{"payment_methods", "service_modes", "days", "hours"} {
		val, ok := decoded[key]
		require.True(t, ok, "missing key %s", key)
		_, isSlice := val.([]any)
		assert.True(t, isSlice, "expected %s to serialize as JSON array, got %T", key, val)
	}
	assert.Nil(t, decoded["live_active"])
}
