package reports

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
)

// Overview returns finalized sales revenue, actual cashflow, previous-period
// comparison, optional live active session summary, and contiguous daily and
// hourly series for the requested period.
func (r *Reads) Overview(ctx context.Context, actor Actor, q PeriodQuery) (OverviewReportResponse, error) {
	return ExecuteRead(ctx, r.runner, actor, OpOverview, CapReportsView, func(queries *sqlc.Queries) (OverviewReportResponse, error) {
		if err := ValidatePeriod(q); err != nil {
			return OverviewReportResponse{}, err
		}
		return loadOverview(ctx, queries, q, time.Now().UTC())
	})
}

func loadOverview(ctx context.Context, q *sqlc.Queries, period PeriodQuery, now time.Time) (OverviewReportResponse, error) {
	totalsRow, err := q.ReportsGetOverviewTotals(ctx, sqlc.ReportsGetOverviewTotalsParams{
		FromAt: period.From,
		ToAt:   period.To,
	})
	if err != nil {
		return OverviewReportResponse{}, fmt.Errorf("overview totals: %w", err)
	}

	prevPeriod, prevPartial := period.PreviousComparable(now)
	prevTotalsRow, err := q.ReportsGetOverviewTotals(ctx, sqlc.ReportsGetOverviewTotalsParams{
		FromAt: prevPeriod.From,
		ToAt:   prevPeriod.To,
	})
	if err != nil {
		return OverviewReportResponse{}, fmt.Errorf("overview previous totals: %w", err)
	}

	var liveActive *LiveActiveSummary
	if period.IncludesNow(now) {
		liveRow, err := q.ReportsGetLiveActiveSummary(ctx)
		if err != nil {
			return OverviewReportResponse{}, fmt.Errorf("overview live active: %w", err)
		}
		liveActive = &LiveActiveSummary{
			ActiveSessionsCount: liveRow.ActiveSessionsCount,
			OpenChecksChargeVND: liveRow.OpenChecksChargeVnd,
			PaymentsReceivedVND: liveRow.PaymentsReceivedVnd,
		}
	}

	pmRows, err := q.ReportsGetPaymentMethodTotals(ctx, sqlc.ReportsGetPaymentMethodTotalsParams{
		FromAt: period.From,
		ToAt:   period.To,
	})
	if err != nil {
		return OverviewReportResponse{}, fmt.Errorf("overview payment methods: %w", err)
	}

	smRows, err := q.ReportsGetServiceModeTotals(ctx, sqlc.ReportsGetServiceModeTotalsParams{
		FromAt: period.From,
		ToAt:   period.To,
	})
	if err != nil {
		return OverviewReportResponse{}, fmt.Errorf("overview service modes: %w", err)
	}

	// ValidatePeriod bounds TZOffsetMinutes to [-720, 840], so int32 conversion is lossless.
	tzOffset := int32(period.TZOffsetMinutes) //nolint:gosec
	dailyRows, err := q.ReportsGetOverviewDaily(ctx, sqlc.ReportsGetOverviewDailyParams{
		TzOffsetMinutes: tzOffset,
		FromAt:          period.From,
		ToAt:            period.To,
	})
	if err != nil {
		return OverviewReportResponse{}, fmt.Errorf("overview daily series: %w", err)
	}

	hourlyRows, err := q.ReportsGetOverviewHourly(ctx, sqlc.ReportsGetOverviewHourlyParams{
		TzOffsetMinutes: tzOffset,
		FromAt:          period.From,
		ToAt:            period.To,
	})
	if err != nil {
		return OverviewReportResponse{}, fmt.Errorf("overview hourly series: %w", err)
	}

	return OverviewReportResponse{
		From:                  period.From,
		To:                    period.To,
		TZOffsetMinutes:       period.TZOffsetMinutes,
		Totals:                buildOverviewTotals(totalsRow),
		PreviousTotals:        buildOverviewTotals(prevTotalsRow),
		PreviousPeriodPartial: prevPartial,
		LiveActive:            liveActive,
		PaymentMethods:        buildPaymentMethods(pmRows),
		ServiceModes:          buildServiceModes(smRows),
		Days:                  buildDailyRows(period, dailyRows),
		Hours:                 buildHourlyRows(hourlyRows),
	}, nil
}

func roundedAverageOrderValue(netRevenueVND, salesCount int64) *int64 {
	if salesCount <= 0 {
		return nil
	}
	v := int64(math.Round(float64(netRevenueVND) / float64(salesCount)))
	return &v
}

func buildOverviewTotals(row sqlc.ReportsGetOverviewTotalsRow) OverviewTotals {
	netRevenue := row.GrossSalesVnd - row.DiscountVnd - row.CompVnd
	return OverviewTotals{
		CompletedSalesCount:  row.CompletedSalesCount,
		UnitsSold:            row.UnitsSold,
		GrossSalesVND:        row.GrossSalesVnd,
		DiscountVND:          row.DiscountVnd,
		CompVND:              row.CompVnd,
		CancelledVND:         row.CancelledVnd,
		RefundedVND:          row.RefundedVnd,
		NetRevenueVND:        netRevenue,
		DeductionsVND:        row.CompVnd + row.CancelledVnd,
		TotalNetCollectedVND: row.TotalNetCollectedVnd,
		AverageOrderValueVND: roundedAverageOrderValue(netRevenue, row.CompletedSalesCount),
	}
}

func buildPaymentMethods(rows []sqlc.ReportsGetPaymentMethodTotalsRow) []PaymentMethodBreakdown {
	out := make([]PaymentMethodBreakdown, 0, len(rows))
	var totalPositive int64
	for _, row := range rows {
		if row.NetCollectedVnd > 0 {
			totalPositive += row.NetCollectedVnd
		}
	}

	for _, row := range rows {
		var share *float64
		if totalPositive > 0 && row.NetCollectedVnd > 0 {
			share = SafePct(row.NetCollectedVnd, totalPositive)
		}
		out = append(out, PaymentMethodBreakdown{
			Method:          row.Method,
			ReceivedVND:     row.ReceivedVnd,
			ReceivedCount:   row.ReceivedCount,
			RefundedVND:     row.RefundedVnd,
			RefundedCount:   row.RefundedCount,
			NetCollectedVND: row.NetCollectedVnd,
			SharePct:        share,
		})
	}

	slices.SortFunc(out, func(a, b PaymentMethodBreakdown) int {
		return cmp.Compare(a.Method, b.Method)
	})
	return out
}

func buildServiceModes(rows []sqlc.ReportsGetServiceModeTotalsRow) []ServiceModeBreakdown {
	out := make([]ServiceModeBreakdown, 0, len(rows))
	var totalPositive int64
	for _, row := range rows {
		if netRev := row.GrossSalesVnd - row.DiscountVnd - row.CompVnd; netRev > 0 {
			totalPositive += netRev
		}
	}

	for _, row := range rows {
		netRev := row.GrossSalesVnd - row.DiscountVnd - row.CompVnd
		var share *float64
		if totalPositive > 0 && netRev >= 0 {
			share = SafePct(netRev, totalPositive)
		}
		out = append(out, ServiceModeBreakdown{
			ServiceMode:          row.ServiceMode,
			SalesCount:           row.SalesCount,
			UnitsSold:            row.UnitsSold,
			NetRevenueVND:        netRev,
			AverageOrderValueVND: roundedAverageOrderValue(netRev, row.SalesCount),
			SharePct:             share,
		})
	}

	slices.SortFunc(out, func(a, b ServiceModeBreakdown) int {
		return cmp.Compare(a.ServiceMode, b.ServiceMode)
	})
	return out
}

func buildDailyRows(period PeriodQuery, rows []sqlc.ReportsGetOverviewDailyRow) []DailyOverviewRow {
	dayKeys := period.DayKeys()
	out := make([]DailyOverviewRow, 0, len(dayKeys))

	byDate := make(map[string]sqlc.ReportsGetOverviewDailyRow, len(rows))
	for _, row := range rows {
		byDate[row.Day.Format("2006-01-02")] = row
	}

	for _, key := range dayKeys {
		item := DailyOverviewRow{Date: key}
		if row, ok := byDate[key]; ok {
			item.SalesCount = row.SalesCount
			item.UnitsSold = row.UnitsSold
			item.CashNetVND = row.CashNetVnd
			item.ManualQRNetVND = row.ManualQrNetVnd
			item.RefundedVND = row.RefundedVnd
			item.DiscountVND = row.DiscountVnd
			item.CompVND = row.CompVnd
			item.NetRevenueVND = row.GrossSalesVnd - row.DiscountVnd - row.CompVnd
		}
		out = append(out, item)
	}
	return out
}

func buildHourlyRows(rows []sqlc.ReportsGetOverviewHourlyRow) []HourlyOverviewRow {
	const hoursPerDay = 24
	out := make([]HourlyOverviewRow, 0, hoursPerDay)

	byHour := make(map[int]sqlc.ReportsGetOverviewHourlyRow, len(rows))
	for _, row := range rows {
		h := int(row.Hour)
		if h >= 0 && h < hoursPerDay {
			byHour[h] = row
		}
	}

	for h := 0; h < hoursPerDay; h++ {
		item := HourlyOverviewRow{Hour: h}
		if row, ok := byHour[h]; ok {
			item.SalesCount = row.SalesCount
			item.UnitsSold = row.UnitsSold
			item.NetRevenueVND = row.GrossSalesVnd - row.DiscountVnd - row.CompVnd
		}
		out = append(out, item)
	}
	return out
}
