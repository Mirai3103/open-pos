package reports

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/features"
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/google/uuid"
)

// ShiftDetail returns the full sales, drawer, breakdown, order, and (for OPEN
// shifts) unpaid-check snapshot for one shift. Managers (reports.view) may view
// any OPEN, CLOSING, or CLOSED shift regardless of blind_shift_count. Cashiers
// (sales_shift.operate) may view an OPEN shift only when blind_shift_count is
// disabled, and may view a CLOSING or CLOSED shift only if they opened, started
// reconciling, or closed it. Non-existent shift IDs return ErrForbidden for
// non-Managers so shift existence is never disclosed (ADR-097).
func (r *Reads) ShiftDetail(ctx context.Context, actor Actor, rawShiftID string) (ShiftDetailResponse, error) {
	return command.ExecuteRead(ctx, r.runner, actor, command.ReadSpec{Operation: OpShiftDetail}, func(rc command.ReadContext) (ShiftDetailResponse, error) {
		isManager := hasCapability(rc.Capabilities, CapReportsView)
		canOperateShift := hasCapability(rc.Capabilities, CapSalesShiftOperate)
		if !isManager && !canOperateShift {
			return ShiftDetailResponse{}, ErrForbidden
		}
		shiftID, err := uuid.Parse(rawShiftID)
		if err != nil {
			return ShiftDetailResponse{}, fmt.Errorf("%w: invalid shiftId UUID: %s", response.ErrInvalid, rawShiftID)
		}

		row, err := rc.Queries.ReportsGetShiftForHandover(ctx, shiftID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				if isManager {
					return ShiftDetailResponse{}, response.ErrNotFound
				}
				return ShiftDetailResponse{}, ErrForbidden
			}
			return ShiftDetailResponse{}, fmt.Errorf("shift detail load shift: %w", err)
		}

		if !isManager {
			if row.State == "OPEN" {
				blindOn, err := features.EnabledOrDefault(ctx, rc.Queries, features.KeyBlindShiftCount, true)
				if err != nil {
					return ShiftDetailResponse{}, fmt.Errorf("shift detail read blind_shift_count: %w", err)
				}
				if blindOn {
					return ShiftDetailResponse{}, ErrForbidden
				}
			} else if !canViewHandover(false, true, actor.StaffID, row) {
				return ShiftDetailResponse{}, ErrForbidden
			}
		}

		sales, err := rc.Queries.ReportsGetShiftSalesSummary(ctx, shiftID)
		if err != nil {
			return ShiftDetailResponse{}, fmt.Errorf("shift detail load sales summary: %w", err)
		}

		movements, err := rc.Queries.ReportsListShiftCashMovements(ctx, shiftID)
		if err != nil {
			return ShiftDetailResponse{}, fmt.Errorf("shift detail load cash movements: %w", err)
		}

		breakdowns, err := loadShiftBreakdowns(ctx, rc.Queries, shiftID)
		if err != nil {
			return ShiftDetailResponse{}, fmt.Errorf("shift detail load breakdowns: %w", err)
		}

		manualRows, err := rc.Queries.ReportsGetShiftManualDiscounts(ctx, shiftID)
		if err != nil {
			return ShiftDetailResponse{}, fmt.Errorf("shift detail load manual discounts: %w", err)
		}

		orders, err := rc.Queries.ReportsListShiftOrders(ctx, shiftID)
		if err != nil {
			return ShiftDetailResponse{}, fmt.Errorf("shift detail load orders: %w", err)
		}

		var drawer HandoverReconciliation
		unpaid := ShiftUnpaidSummary{Sessions: []ShiftUnpaidSessionRow{}}

		switch row.State {
		case "CLOSED":
			if !row.ClosureID.Valid {
				return ShiftDetailResponse{}, fmt.Errorf("shift detail %s closed without closure record", shiftID)
			}
			drawer = buildReconciliation(row, sqlc.ReportsGetLatestShiftEvidenceRow{})
		case "CLOSING":
			if !row.ReconciliationID.Valid {
				return ShiftDetailResponse{}, fmt.Errorf("shift detail %s closing without reconciliation record", shiftID)
			}
			evidence, err := rc.Queries.ReportsGetLatestShiftEvidence(ctx, row.ReconciliationID.UUID)
			if err != nil {
				return ShiftDetailResponse{}, fmt.Errorf("shift detail load latest evidence: %w", err)
			}
			drawer = buildReconciliation(row, evidence)
		default: // OPEN
			liveTotals, err := rc.Queries.ReportsGetShiftLiveDrawerTotals(ctx, shiftID)
			if err != nil {
				return ShiftDetailResponse{}, fmt.Errorf("shift detail load live drawer totals: %w", err)
			}
			drawer = buildOpenDrawerReconciliation(row.OpeningFloatVnd, liveTotals)

			unpaidSessions, err := rc.Queries.ReportsListShiftUnpaidSessions(ctx)
			if err != nil {
				return ShiftDetailResponse{}, fmt.Errorf("shift detail load unpaid sessions: %w", err)
			}
			unpaidItems, err := rc.Queries.ReportsListShiftUnpaidItems(ctx)
			if err != nil {
				return ShiftDetailResponse{}, fmt.Errorf("shift detail load unpaid items: %w", err)
			}
			unpaid = buildShiftUnpaid(unpaidSessions, unpaidItems)
		}

		return ShiftDetailResponse{
			Shift:           buildShiftInfo(row),
			SalesSummary:    ShiftDetailSalesSummary{HandoverSalesSummary: buildSalesSummary(sales)},
			Drawer:          drawer,
			PaymentMethods:  breakdowns.PaymentMethods,
			ServiceModes:    breakdowns.ServiceModes,
			Categories:      breakdowns.Categories,
			Promotions:      breakdowns.Promotions,
			ManualDiscounts: buildShiftManualDiscounts(manualRows),
			CashMovements:   buildCashMovements(movements),
			Orders:          buildShiftOrders(orders),
			Unpaid:          unpaid,
		}, nil
	})
}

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
		adaptedPM = append(adaptedPM, sqlc.ReportsGetPaymentMethodTotalsRow(row))
	}

	adaptedSM := make([]sqlc.ReportsGetServiceModeTotalsRow, 0, len(smRows))
	for _, row := range smRows {
		adaptedSM = append(adaptedSM, sqlc.ReportsGetServiceModeTotalsRow(row))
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

func buildShiftManualDiscounts(rows []sqlc.ReportsGetShiftManualDiscountsRow) []ManualDiscountStaffRow {
	out := make([]ManualDiscountStaffRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, ManualDiscountStaffRow{
			StaffIdentityID: row.StaffIdentityID,
			DisplayName:     row.DisplayName,
			BillCount:       row.BillCount,
			DiscountVND:     row.DiscountVnd,
		})
	}
	return out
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
