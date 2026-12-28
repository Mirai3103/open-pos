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

func TestBuildShiftCategoriesGroupsNestsAndSorts(t *testing.T) {
	rows := []sqlc.ReportsGetShiftCategoryItemsRow{
		{
			CategoryName:    "Trà",
			ItemName:        "Trà đào",
			UnitsSold:       2,
			GrossRevenueVnd: 80_000,
			DiscountVnd:     0,
			CompVnd:         0,
		},
		{
			CategoryName:    "Cà phê",
			ItemName:        "Bạc xỉu",
			UnitsSold:       3,
			GrossRevenueVnd: 120_000,
			DiscountVnd:     20_000,
			CompVnd:         0,
		},
		{
			CategoryName:    "Cà phê",
			ItemName:        "Americano",
			UnitsSold:       1,
			GrossRevenueVnd: 40_000,
			DiscountVnd:     0,
			CompVnd:         0,
		},
		{
			CategoryName:    "Cà phê",
			ItemName:        "Espresso",
			UnitsSold:       2,
			GrossRevenueVnd: 60_000,
			DiscountVnd:     0,
			CompVnd:         20_000,
		},
		{
			CategoryName:    "Bánh",
			ItemName:        "Croissant",
			UnitsSold:       2,
			GrossRevenueVnd: 80_000,
			DiscountVnd:     0,
			CompVnd:         0,
		},
	}

	got := buildShiftCategories(rows)
	require.Len(t, got, 3)

	// Total net revenue: Cà phê (100k + 40k + 40k = 180k) + Bánh (80k) + Trà (80k) = 340k.
	// Cà phê leads by net revenue; Bánh beats Trà on tie-break (same 80k net, same 2 units, Name ASC).
	assert.Equal(t, "Cà phê", got[0].CategoryName)
	assert.Equal(t, int64(6), got[0].UnitsSold)
	assert.Equal(t, int64(220_000), got[0].GrossRevenueVND)
	assert.Equal(t, int64(20_000), got[0].DiscountVND)
	assert.Equal(t, int64(20_000), got[0].CompVND)
	assert.Equal(t, int64(180_000), got[0].NetRevenueVND)
	require.NotNil(t, got[0].SharePct)
	assert.Equal(t, 52.9, *got[0].SharePct)

	require.Len(t, got[0].Items, 3)
	// Item sort: Bạc xỉu (100k) -> Espresso (40k, 2 units) -> Americano (40k, 1 unit).
	assert.Equal(t, "Bạc xỉu", got[0].Items[0].ItemName)
	assert.Equal(t, int64(100_000), got[0].Items[0].NetRevenueVND)
	assert.Equal(t, "Espresso", got[0].Items[1].ItemName)
	assert.Equal(t, int64(40_000), got[0].Items[1].NetRevenueVND)
	assert.Equal(t, int64(2), got[0].Items[1].UnitsSold)
	assert.Equal(t, "Americano", got[0].Items[2].ItemName)
	assert.Equal(t, int64(40_000), got[0].Items[2].NetRevenueVND)
	assert.Equal(t, int64(1), got[0].Items[2].UnitsSold)

	assert.Equal(t, "Bánh", got[1].CategoryName)
	assert.Equal(t, int64(80_000), got[1].NetRevenueVND)
	assert.Equal(t, "Trà", got[2].CategoryName)
	assert.Equal(t, int64(80_000), got[2].NetRevenueVND)

	// Verify nested item sums equal category net revenue.
	for _, cat := range got {
		var sum int64
		for _, item := range cat.Items {
			sum += item.NetRevenueVND
		}
		assert.Equal(t, cat.NetRevenueVND, sum)
	}

	t.Run("empty input returns non-nil empty slice", func(t *testing.T) {
		empty := buildShiftCategories(nil)
		require.NotNil(t, empty)
		assert.Empty(t, empty)

		raw, err := json.Marshal(empty)
		require.NoError(t, err)
		assert.Equal(t, "[]", string(raw))
	})
}

func TestBuildOpenDrawerReconciliationFormula(t *testing.T) {
	totals := sqlc.ReportsGetShiftLiveDrawerTotalsRow{
		CashPaymentVnd:         450_000,
		CashPaymentVoidVnd:     50_000,
		CashRefundVnd:          25_000,
		ManualQrPaymentVnd:     300_000,
		ManualQrPaymentVoidVnd: 20_000,
		ManualQrRefundVnd:      15_000,
		PayInVnd:               100_000,
		PayOutVnd:              40_000,
	}

	rec := buildOpenDrawerReconciliation(500_000, totals)
	assert.Equal(t, int64(500_000), rec.OpeningFloatVND)
	assert.Equal(t, int64(100_000), rec.PayInVND)
	assert.Equal(t, int64(40_000), rec.PayOutVND)
	assert.Equal(t, int64(450_000), rec.CashPaymentVND)
	assert.Equal(t, int64(50_000), rec.CashPaymentVoidVND)
	assert.Equal(t, int64(25_000), rec.CashRefundVND)
	// 500k + 100k - 40k + 450k - 50k - 25k = 935k.
	assert.Equal(t, int64(935_000), rec.ExpectedCashVND)
	assert.Equal(t, int64(300_000), rec.ManualQRPaymentVND)
	assert.Equal(t, int64(20_000), rec.ManualQRPaymentVoidVND)
	// 300k - 20k = 280k.
	assert.Equal(t, int64(280_000), rec.ExpectedManualQRReceivedVND)
	assert.Equal(t, int64(15_000), rec.ManualQRRefundVND)

	assert.Nil(t, rec.ObservedCashVND)
	assert.Nil(t, rec.CashDifferenceVND)
	assert.Nil(t, rec.ObservedManualQRReceivedVND)
	assert.Nil(t, rec.ManualQRReceivedDifferenceVND)
	assert.Nil(t, rec.ObservedManualQRRefundedVND)
	assert.Nil(t, rec.ManualQRRefundedDifferenceVND)
}

func TestBuildShiftUnpaidGroupsItemsAndExcludesZeroBalance(t *testing.T) {
	sessWithBalance := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	sessZeroWithItems := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	sessZeroNoItems := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	t1 := time.Date(2026, 12, 27, 2, 0, 0, 0, time.UTC)

	sessions := []sqlc.ReportsListShiftUnpaidSessionsRow{
		{
			ServiceSessionID: sessWithBalance,
			ServiceNumber:    "ABC123",
			ServiceMode:      "DINE_IN",
			TableNames:       nil,
			OpenedAt:         t1,
			UnpaidTotalVnd:   75_000,
		},
		{
			ServiceSessionID: sessZeroWithItems,
			ServiceNumber:    "DEF456",
			ServiceMode:      "TAKEAWAY",
			TableNames:       []string{},
			OpenedAt:         t1.Add(time.Minute),
			UnpaidTotalVnd:   0,
		},
		{
			ServiceSessionID: sessZeroNoItems,
			ServiceNumber:    "GHI789",
			ServiceMode:      "DINE_IN",
			TableNames:       []string{"Bàn 3"},
			OpenedAt:         t1.Add(2 * time.Minute),
			UnpaidTotalVnd:   0,
		},
	}

	items := []sqlc.ReportsListShiftUnpaidItemsRow{
		{
			ServiceSessionID: sessWithBalance,
			ItemName:         "Cà phê sữa",
			SizeName:         sql.NullString{String: "L", Valid: true},
			Quantity:         2,
			LineTotalVnd:     75_000,
		},
		{
			ServiceSessionID: sessZeroWithItems,
			ItemName:         "Trà đá",
			SizeName:         sql.NullString{Valid: false},
			Quantity:         1,
			LineTotalVnd:     10_000,
		},
	}

	got := buildShiftUnpaid(sessions, items)
	assert.Equal(t, int64(2), got.SessionsCount)
	assert.Equal(t, int64(3), got.ItemsCount)
	assert.Equal(t, int64(75_000), got.UnpaidTotalVND)
	require.Len(t, got.Sessions, 2)

	assert.Equal(t, sessWithBalance, got.Sessions[0].ServiceSessionID)
	require.NotNil(t, got.Sessions[0].TableNames)
	assert.Empty(t, got.Sessions[0].TableNames)
	assert.Equal(t, int64(2), got.Sessions[0].ItemsCount)
	require.Len(t, got.Sessions[0].Items, 1)
	require.NotNil(t, got.Sessions[0].Items[0].SizeName)
	assert.Equal(t, "L", *got.Sessions[0].Items[0].SizeName)

	assert.Equal(t, sessZeroWithItems, got.Sessions[1].ServiceSessionID)
	assert.Equal(t, int64(1), got.Sessions[1].ItemsCount)
	require.Len(t, got.Sessions[1].Items, 1)
	assert.Nil(t, got.Sessions[1].Items[0].SizeName)

	t.Run("empty input returns non-nil sessions slice", func(t *testing.T) {
		empty := buildShiftUnpaid(nil, nil)
		require.NotNil(t, empty.Sessions)
		assert.Empty(t, empty.Sessions)
		assert.Equal(t, int64(0), empty.SessionsCount)
		assert.Equal(t, int64(0), empty.ItemsCount)
		assert.Equal(t, int64(0), empty.UnpaidTotalVND)

		raw, err := json.Marshal(empty)
		require.NoError(t, err)
		var decoded map[string]any
		require.NoError(t, json.Unmarshal(raw, &decoded))
		_, isSlice := decoded["sessions"].([]any)
		assert.True(t, isSlice)
	})
}

func TestBuildShiftOrdersNonNilSlices(t *testing.T) {
	saleID := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")
	sessionID := uuid.MustParse("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb")
	completedAt := time.Date(2026, 12, 27, 4, 30, 0, 0, time.UTC)

	rows := []sqlc.ReportsListShiftOrdersRow{
		{
			CompletedSaleID:  saleID,
			ServiceSessionID: sessionID,
			ServiceNumber:    "ORD001",
			ServiceMode:      "TAKEAWAY",
			TableNames:       nil,
			NetTotalVnd:      90_000,
			PostSaleCompVnd:  15_000,
			PaymentMethods:   nil,
			CompletedAt:      completedAt,
		},
	}

	got := buildShiftOrders(rows)
	require.Len(t, got, 1)
	assert.Equal(t, saleID, got[0].CompletedSaleID)
	assert.Equal(t, sessionID, got[0].ServiceSessionID)
	assert.Equal(t, int64(90_000), got[0].NetTotalVND)
	assert.Equal(t, int64(15_000), got[0].PostSaleCompVND)
	require.NotNil(t, got[0].TableNames)
	assert.Empty(t, got[0].TableNames)
	require.NotNil(t, got[0].PaymentMethods)
	assert.Empty(t, got[0].PaymentMethods)

	raw, err := json.Marshal(got[0])
	require.NoError(t, err)
	var decoded map[string]any
	require.NoError(t, json.Unmarshal(raw, &decoded))
	_, tablesOK := decoded["table_names"].([]any)
	_, methodsOK := decoded["payment_methods"].([]any)
	assert.True(t, tablesOK)
	assert.True(t, methodsOK)

	empty := buildShiftOrders(nil)
	require.NotNil(t, empty)
	assert.Empty(t, empty)
}

func TestBuildShiftPromotionsNonNilSlice(t *testing.T) {
	promoID := uuid.MustParse("cccccccc-cccc-cccc-cccc-cccccccccccc")
	rows := []sqlc.ReportsGetShiftPromotionsRow{
		{
			PromotionID:   promoID,
			PromotionName: "Giảm 10%",
			BillCount:     4,
			DiscountVnd:   40_000,
		},
	}
	noPromo := sqlc.ReportsGetShiftNoPromotionSummaryRow{
		SalesCount:    6,
		NetRevenueVnd: 320_000,
	}

	got := buildShiftPromotions(rows, noPromo)
	require.Len(t, got.Promotions, 1)
	assert.Equal(t, promoID, got.Promotions[0].PromotionID)
	assert.Equal(t, "Giảm 10%", got.Promotions[0].PromotionName)
	assert.Equal(t, int64(4), got.Promotions[0].BillCount)
	assert.Equal(t, int64(40_000), got.Promotions[0].DiscountVND)
	assert.Equal(t, int64(6), got.NoPromotionSalesCount)
	assert.Equal(t, int64(320_000), got.NoPromotionNetRevenueVND)

	empty := buildShiftPromotions(nil, sqlc.ReportsGetShiftNoPromotionSummaryRow{})
	require.NotNil(t, empty.Promotions)
	assert.Empty(t, empty.Promotions)

	raw, err := json.Marshal(empty)
	require.NoError(t, err)
	var decoded map[string]any
	require.NoError(t, json.Unmarshal(raw, &decoded))
	_, isSlice := decoded["promotions"].([]any)
	assert.True(t, isSlice)
}
