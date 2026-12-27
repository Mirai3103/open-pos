package reports

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

// shiftBreakdowns holds the four shift-scoped breakdown sections shared by
// ShiftHandover and ShiftDetail.
type shiftBreakdowns struct {
	PaymentMethods []PaymentMethodBreakdown
	ServiceModes   []ServiceModeBreakdown
	Categories     []ShiftCategoryBreakdown
	Promotions     ShiftPromotionsSummary
}

func loadShiftBreakdowns(ctx context.Context, q *sqlc.Queries, shiftID uuid.UUID) (shiftBreakdowns, error) {
	pmRows, err := q.ReportsGetShiftPaymentMethods(ctx, shiftID)
	if err != nil {
		return shiftBreakdowns{}, fmt.Errorf("shift breakdowns payment methods: %w", err)
	}

	smRows, err := q.ReportsGetShiftServiceModes(ctx, shiftID)
	if err != nil {
		return shiftBreakdowns{}, fmt.Errorf("shift breakdowns service modes: %w", err)
	}

	catRows, err := q.ReportsGetShiftCategoryItems(ctx, shiftID)
	if err != nil {
		return shiftBreakdowns{}, fmt.Errorf("shift breakdowns categories: %w", err)
	}

	promoRows, err := q.ReportsGetShiftPromotions(ctx, shiftID)
	if err != nil {
		return shiftBreakdowns{}, fmt.Errorf("shift breakdowns promotions: %w", err)
	}

	noPromo, err := q.ReportsGetShiftNoPromotionSummary(ctx, shiftID)
	if err != nil {
		return shiftBreakdowns{}, fmt.Errorf("shift breakdowns no-promotion summary: %w", err)
	}

	adaptedPM := make([]sqlc.ReportsGetPaymentMethodTotalsRow, 0, len(pmRows))
	for _, row := range pmRows {
		adaptedPM = append(adaptedPM, sqlc.ReportsGetPaymentMethodTotalsRow{
			Method:          row.Method,
			ReceivedVnd:     row.ReceivedVnd,
			ReceivedCount:   row.ReceivedCount,
			RefundedVnd:     row.RefundedVnd,
			RefundedCount:   row.RefundedCount,
			NetCollectedVnd: row.NetCollectedVnd,
		})
	}

	adaptedSM := make([]sqlc.ReportsGetServiceModeTotalsRow, 0, len(smRows))
	for _, row := range smRows {
		adaptedSM = append(adaptedSM, sqlc.ReportsGetServiceModeTotalsRow{
			ServiceMode:   row.ServiceMode,
			SalesCount:    row.SalesCount,
			UnitsSold:     row.UnitsSold,
			GrossSalesVnd: row.GrossSalesVnd,
			DiscountVnd:   row.DiscountVnd,
			CompVnd:       row.CompVnd,
		})
	}

	return shiftBreakdowns{
		PaymentMethods: buildPaymentMethods(adaptedPM),
		ServiceModes:   buildServiceModes(adaptedSM),
		Categories:     buildShiftCategories(catRows),
		Promotions:     buildShiftPromotions(promoRows, noPromo),
	}, nil
}

func buildShiftCategories(rows []sqlc.ReportsGetShiftCategoryItemsRow) []ShiftCategoryBreakdown {
	byCat := make(map[string]*ShiftCategoryBreakdown)
	for _, row := range rows {
		cat, ok := byCat[row.CategoryName]
		if !ok {
			cat = &ShiftCategoryBreakdown{
				CategoryName: row.CategoryName,
				Items:        []ShiftCategoryItemRow{},
			}
			byCat[row.CategoryName] = cat
		}

		netRev := row.GrossRevenueVnd - row.DiscountVnd - row.CompVnd
		cat.UnitsSold += row.UnitsSold
		cat.GrossRevenueVND += row.GrossRevenueVnd
		cat.DiscountVND += row.DiscountVnd
		cat.CompVND += row.CompVnd
		cat.NetRevenueVND += netRev
		cat.Items = append(cat.Items, ShiftCategoryItemRow{
			ItemName:        row.ItemName,
			UnitsSold:       row.UnitsSold,
			GrossRevenueVND: row.GrossRevenueVnd,
			DiscountVND:     row.DiscountVnd,
			CompVND:         row.CompVnd,
			NetRevenueVND:   netRev,
		})
	}

	var totalPositive int64
	for _, cat := range byCat {
		if cat.NetRevenueVND > 0 {
			totalPositive += cat.NetRevenueVND
		}
	}

	out := make([]ShiftCategoryBreakdown, 0, len(byCat))
	for _, cat := range byCat {
		slices.SortFunc(cat.Items, func(a, b ShiftCategoryItemRow) int {
			return cmp.Or(
				cmp.Compare(b.NetRevenueVND, a.NetRevenueVND),
				cmp.Compare(b.UnitsSold, a.UnitsSold),
				cmp.Compare(a.ItemName, b.ItemName),
			)
		})
		entry := *cat
		entry.SharePct = positiveSharePct(entry.NetRevenueVND, totalPositive)
		out = append(out, entry)
	}

	slices.SortFunc(out, func(a, b ShiftCategoryBreakdown) int {
		return cmp.Or(
			cmp.Compare(b.NetRevenueVND, a.NetRevenueVND),
			cmp.Compare(b.UnitsSold, a.UnitsSold),
			cmp.Compare(a.CategoryName, b.CategoryName),
		)
	})
	return out
}

func buildShiftPromotions(
	rows []sqlc.ReportsGetShiftPromotionsRow,
	noPromo sqlc.ReportsGetShiftNoPromotionSummaryRow,
) ShiftPromotionsSummary {
	out := make([]ShiftPromotionRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, ShiftPromotionRow{
			PromotionID:   row.PromotionID,
			PromotionName: row.PromotionName,
			BillCount:     row.BillCount,
			DiscountVND:   row.DiscountVnd,
		})
	}
	return ShiftPromotionsSummary{
		Promotions:               out,
		NoPromotionSalesCount:    noPromo.SalesCount,
		NoPromotionNetRevenueVND: noPromo.NetRevenueVnd,
	}
}

func buildShiftOrders(rows []sqlc.ReportsListShiftOrdersRow) []ShiftOrderRow {
	out := make([]ShiftOrderRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, ShiftOrderRow{
			CompletedSaleID:  row.CompletedSaleID,
			ServiceSessionID: row.ServiceSessionID,
			ServiceNumber:    row.ServiceNumber,
			ServiceMode:      row.ServiceMode,
			TableNames:       nonNilStrings(row.TableNames),
			NetTotalVND:      row.NetTotalVnd,
			PostSaleCompVND:  row.PostSaleCompVnd,
			PaymentMethods:   nonNilStrings(row.PaymentMethods),
			CompletedAt:      row.CompletedAt,
		})
	}
	return out
}

func buildShiftUnpaid(
	sessions []sqlc.ReportsListShiftUnpaidSessionsRow,
	items []sqlc.ReportsListShiftUnpaidItemsRow,
) ShiftUnpaidSummary {
	itemsBySession := make(map[uuid.UUID][]ShiftUnpaidItemRow)
	for _, row := range items {
		itemsBySession[row.ServiceSessionID] = append(itemsBySession[row.ServiceSessionID], ShiftUnpaidItemRow{
			ItemName:     row.ItemName,
			SizeName:     nullStringPtr(row.SizeName),
			Quantity:     row.Quantity,
			LineTotalVND: row.LineTotalVnd,
		})
	}

	outSessions := make([]ShiftUnpaidSessionRow, 0, len(sessions))
	var totalItems int64
	var totalUnpaid int64
	for _, sess := range sessions {
		sessItems := itemsBySession[sess.ServiceSessionID]
		if sess.UnpaidTotalVnd == 0 && len(sessItems) == 0 {
			continue
		}
		if sessItems == nil {
			sessItems = []ShiftUnpaidItemRow{}
		}
		var sessItemsCount int64
		for _, item := range sessItems {
			sessItemsCount += item.Quantity
		}
		totalItems += sessItemsCount
		totalUnpaid += sess.UnpaidTotalVnd
		outSessions = append(outSessions, ShiftUnpaidSessionRow{
			ServiceSessionID: sess.ServiceSessionID,
			ServiceNumber:    sess.ServiceNumber,
			ServiceMode:      sess.ServiceMode,
			TableNames:       nonNilStrings(sess.TableNames),
			OpenedAt:         sess.OpenedAt,
			UnpaidTotalVND:   sess.UnpaidTotalVnd,
			ItemsCount:       sessItemsCount,
			Items:            sessItems,
		})
	}

	return ShiftUnpaidSummary{
		SessionsCount:  int64(len(outSessions)),
		ItemsCount:     totalItems,
		UnpaidTotalVND: totalUnpaid,
		Sessions:       outSessions,
	}
}

func buildOpenDrawerReconciliation(
	openingFloatVND int64,
	totals sqlc.ReportsGetShiftLiveDrawerTotalsRow,
) HandoverReconciliation {
	expectedCash := openingFloatVND + totals.PayInVnd - totals.PayOutVnd +
		totals.CashPaymentVnd - totals.CashPaymentVoidVnd - totals.CashRefundVnd
	expectedQR := totals.ManualQrPaymentVnd - totals.ManualQrPaymentVoidVnd

	return HandoverReconciliation{
		OpeningFloatVND:             openingFloatVND,
		PayInVND:                    totals.PayInVnd,
		PayOutVND:                   totals.PayOutVnd,
		CashPaymentVND:              totals.CashPaymentVnd,
		CashPaymentVoidVND:          totals.CashPaymentVoidVnd,
		CashRefundVND:               totals.CashRefundVnd,
		ExpectedCashVND:             expectedCash,
		ManualQRPaymentVND:          totals.ManualQrPaymentVnd,
		ManualQRPaymentVoidVND:      totals.ManualQrPaymentVoidVnd,
		ExpectedManualQRReceivedVND: expectedQR,
		ManualQRRefundVND:           totals.ManualQrRefundVnd,
	}
}

func nonNilStrings(in []string) []string {
	if len(in) == 0 {
		return []string{}
	}
	return slices.Clone(in)
}
