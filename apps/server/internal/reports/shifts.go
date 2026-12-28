package reports

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/period"
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/google/uuid"
)

// ErrShiftNotReadyForHandover is returned when a Manager requests a handover
// slip for a shift that is still OPEN (no reconciliation started yet).
var ErrShiftNotReadyForHandover = errors.New("shift is not reconciling or closed")

// Shifts returns immutable closed-shift summaries, period aggregates, and the
// currently active shift banner (if any) for the requested period.
func (r *Reads) Shifts(ctx context.Context, actor Actor, raw period.Raw) (ShiftsReportResponse, error) {
	return executePeriodRead(ctx, r.runner, actor, OpShifts, raw, func(queries *sqlc.Queries, q PeriodQuery) (ShiftsReportResponse, error) {
		return loadShifts(ctx, queries, q)
	})
}

func loadShifts(ctx context.Context, q *sqlc.Queries, period PeriodQuery) (ShiftsReportResponse, error) {
	closedRows, err := q.ReportsListClosedShifts(ctx, sqlc.ReportsListClosedShiftsParams{
		FromAt: period.From,
		ToAt:   period.To,
	})
	if err != nil {
		return ShiftsReportResponse{}, fmt.Errorf("shifts list closed: %w", err)
	}

	var activeShift *ActiveShiftBanner
	activeRow, err := q.ReportsGetActiveShift(ctx)
	switch {
	case err == nil:
		activeShift = &ActiveShiftBanner{
			ID:       activeRow.ID,
			State:    activeRow.State,
			OpenedAt: activeRow.OpenedAt,
			Opener: StaffRef{
				ID:          activeRow.OpenerID,
				DisplayName: activeRow.OpenerDisplayName,
				LoginCode:   activeRow.OpenerLoginCode,
			},
			OpeningFloatVND: activeRow.OpeningFloatVnd,
		}
	case errors.Is(err, sql.ErrNoRows):
		activeShift = nil
	default:
		return ShiftsReportResponse{}, fmt.Errorf("shifts get active: %w", err)
	}

	return buildShiftsResponse(period, closedRows, activeShift), nil
}

func buildShiftsResponse(
	period PeriodQuery,
	closedRows []sqlc.ReportsListClosedShiftsRow,
	activeShift *ActiveShiftBanner,
) ShiftsReportResponse {
	shifts := make([]ClosedShiftReportRow, 0, len(closedRows))
	for _, row := range closedRows {
		shifts = append(shifts, ClosedShiftReportRow{
			ShiftID:   row.SalesShiftID,
			ClosureID: row.ClosureID,
			OpenedAt:  row.OpenedAt,
			ClosedAt:  row.ClosedAt,
			Opener: StaffRef{
				ID:          row.OpenerID,
				DisplayName: row.OpenerDisplayName,
				LoginCode:   row.OpenerLoginCode,
			},
			Closer: StaffRef{
				ID:          row.CloserID,
				DisplayName: row.CloserDisplayName,
				LoginCode:   row.CloserLoginCode,
			},
			CompletedSalesCount:           row.CompletedSalesCount,
			OpeningFloatVND:               row.OpeningFloatVnd,
			PayInVND:                      row.PayInVnd,
			PayOutVND:                     row.PayOutVnd,
			CashPaymentVND:                row.CashPaymentVnd,
			CashPaymentVoidVND:            row.CashPaymentVoidVnd,
			CashRefundVND:                 row.CashRefundVnd,
			ExpectedCashVND:               row.ExpectedCashVnd,
			ObservedCashVND:               row.ObservedCashVnd,
			CashDifferenceVND:             row.CashDifferenceVnd,
			ManualQRPaymentVND:            row.ManualQrPaymentVnd,
			ManualQRPaymentVoidVND:        row.ManualQrPaymentVoidVnd,
			ExpectedManualQRReceivedVND:   row.ExpectedManualQrReceivedVnd,
			ObservedManualQRReceivedVND:   row.ObservedManualQrReceivedVnd,
			ManualQRReceivedDifferenceVND: row.ManualQrReceivedDifferenceVnd,
			ManualQRRefundVND:             row.ManualQrRefundVnd,
			ObservedManualQRRefundedVND:   row.ObservedManualQrRefundedVnd,
			ManualQRRefundedDifferenceVND: row.ManualQrRefundedDifferenceVnd,
			HasDiscrepancy:                row.HasDiscrepancy,
		})
	}

	return ShiftsReportResponse{
		From:            period.From,
		To:              period.To,
		TZOffsetMinutes: period.TZOffsetMinutes,
		Summary:         aggregateShiftsSummary(closedRows),
		ActiveShift:     activeShift,
		Shifts:          shifts,
	}
}

func aggregateShiftsSummary(rows []sqlc.ReportsListClosedShiftsRow) ShiftsPeriodSummary {
	summary := ShiftsPeriodSummary{
		ClosedShiftsCount: int64(len(rows)),
	}
	for _, row := range rows {
		if row.HasDiscrepancy {
			summary.DiscrepancyShiftsCount++
		}
		summary.TotalNetCashSalesVND += row.CashPaymentVnd - row.CashPaymentVoidVnd - row.CashRefundVnd
		summary.TotalNetQRSalesVND += row.ExpectedManualQrReceivedVnd - row.ManualQrRefundVnd
		summary.TotalPayInVND += row.PayInVnd
		summary.TotalPayOutVND += row.PayOutVnd
		summary.TotalCashDifferenceVND += row.CashDifferenceVnd
		summary.TotalQRReceivedDifferenceVND += row.ManualQrReceivedDifferenceVnd
		summary.TotalQRRefundedDifferenceVND += row.ManualQrRefundedDifferenceVnd
	}
	return summary
}

// ShiftHandover returns all data required to print a shift handover slip.
// Managers (reports.view) may view any CLOSING or CLOSED shift. Cashiers
// (sales_shift.operate) may view only a CLOSING or CLOSED shift they opened,
// started reconciling, or closed; non-existent shift IDs return ErrForbidden
// for non-Managers so shift existence is never disclosed. The shift ID arrives
// unparsed so a malformed one is reported only to a caller holding either
// capability (ADR-097).
func (r *Reads) ShiftHandover(ctx context.Context, actor Actor, rawShiftID string) (ShiftHandoverResponse, error) {
	return command.ExecuteRead(ctx, r.runner, actor, command.ReadSpec{Operation: OpShiftHandover}, func(rc command.ReadContext) (ShiftHandoverResponse, error) {
		isManager := hasCapability(rc.Capabilities, CapReportsView)
		canOperateShift := hasCapability(rc.Capabilities, CapSalesShiftOperate)
		if !isManager && !canOperateShift {
			return ShiftHandoverResponse{}, ErrForbidden
		}
		shiftID, err := uuid.Parse(rawShiftID)
		if err != nil {
			return ShiftHandoverResponse{}, fmt.Errorf("%w: invalid shiftId UUID: %s", response.ErrInvalid, rawShiftID)
		}

		row, err := rc.Queries.ReportsGetShiftForHandover(ctx, shiftID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				if isManager {
					return ShiftHandoverResponse{}, response.ErrNotFound
				}
				return ShiftHandoverResponse{}, ErrForbidden
			}
			return ShiftHandoverResponse{}, fmt.Errorf("handover load shift: %w", err)
		}

		if !canViewHandover(isManager, canOperateShift, actor.StaffID, row) {
			return ShiftHandoverResponse{}, ErrForbidden
		}
		if row.State != "CLOSING" && row.State != "CLOSED" {
			return ShiftHandoverResponse{}, ErrShiftNotReadyForHandover
		}

		store, err := rc.Queries.ReportsGetStoreProfileForHandover(ctx)
		if err != nil {
			return ShiftHandoverResponse{}, fmt.Errorf("handover load store profile: %w", err)
		}

		sales, err := rc.Queries.ReportsGetShiftSalesSummary(ctx, shiftID)
		if err != nil {
			return ShiftHandoverResponse{}, fmt.Errorf("handover load sales summary: %w", err)
		}

		movements, err := rc.Queries.ReportsListShiftCashMovements(ctx, shiftID)
		if err != nil {
			return ShiftHandoverResponse{}, fmt.Errorf("handover load cash movements: %w", err)
		}

		var evidence sqlc.ReportsGetLatestShiftEvidenceRow
		var discrepancies []sqlc.ReportsListShiftDiscrepanciesRow
		if row.State == "CLOSED" {
			if !row.ClosureID.Valid {
				return ShiftHandoverResponse{}, fmt.Errorf("handover shift %s closed without closure record", shiftID)
			}
			discrepancies, err = rc.Queries.ReportsListShiftDiscrepancies(ctx, row.ClosureID.UUID)
			if err != nil {
				return ShiftHandoverResponse{}, fmt.Errorf("handover load discrepancies: %w", err)
			}
		} else {
			if !row.ReconciliationID.Valid {
				return ShiftHandoverResponse{}, fmt.Errorf("handover shift %s closing without reconciliation record", shiftID)
			}
			evidence, err = rc.Queries.ReportsGetLatestShiftEvidence(ctx, row.ReconciliationID.UUID)
			if err != nil {
				return ShiftHandoverResponse{}, fmt.Errorf("handover load latest evidence: %w", err)
			}
		}

		breakdowns, err := loadShiftBreakdowns(ctx, rc.Queries, shiftID)
		if err != nil {
			return ShiftHandoverResponse{}, fmt.Errorf("handover load breakdowns: %w", err)
		}

		resp := buildHandoverResponse(row, store, sales, movements, evidence, discrepancies)
		resp.PaymentMethods = breakdowns.PaymentMethods
		resp.ServiceModes = breakdowns.ServiceModes
		resp.Categories = breakdowns.Categories
		resp.Promotions = breakdowns.Promotions
		return resp, nil
	})
}

func hasCapability(caps []string, want string) bool {
	return slices.Contains(caps, want)
}

func canViewHandover(isManager, canOperateShift bool, actorID uuid.UUID, row sqlc.ReportsGetShiftForHandoverRow) bool {
	if isManager {
		return true
	}
	if !canOperateShift {
		return false
	}
	if row.State != "CLOSING" && row.State != "CLOSED" {
		return false
	}
	if actorID == row.OpenedByStaffIdentityID {
		return true
	}
	if row.StartedByStaffIdentityID.Valid && actorID == row.StartedByStaffIdentityID.UUID {
		return true
	}
	if row.CloserStaffIdentityID.Valid && actorID == row.CloserStaffIdentityID.UUID {
		return true
	}
	return false
}

func buildShiftInfo(row sqlc.ReportsGetShiftForHandoverRow) HandoverShiftInfo {
	shiftInfo := HandoverShiftInfo{
		ID:       row.ID,
		State:    row.State,
		OpenedAt: row.OpenedAt,
		Opener: StaffRef{
			ID:          row.OpenedByStaffIdentityID,
			DisplayName: row.OpenerDisplayName,
			LoginCode:   row.OpenerLoginCode,
		},
	}
	if row.ClosedAt.Valid {
		closedAt := row.ClosedAt.Time
		shiftInfo.ClosedAt = &closedAt
	}
	if row.CloserStaffIdentityID.Valid {
		shiftInfo.Closer = &StaffRef{
			ID:          row.CloserStaffIdentityID.UUID,
			DisplayName: row.CloserDisplayName.String,
			LoginCode:   row.CloserLoginCode.String,
		}
	}
	if row.ApprovedByStaffIdentityID.Valid {
		shiftInfo.Approver = &StaffRef{
			ID:          row.ApprovedByStaffIdentityID.UUID,
			DisplayName: row.ApproverDisplayName.String,
			LoginCode:   row.ApproverLoginCode.String,
		}
	}
	return shiftInfo
}

func buildSalesSummary(sales sqlc.ReportsGetShiftSalesSummaryRow) HandoverSalesSummary {
	netRevenue := sales.GrossSalesVnd - sales.DiscountVnd - sales.CompVnd
	return HandoverSalesSummary{
		CompletedSalesCount:  sales.CompletedSalesCount,
		UnitsSold:            sales.UnitsSold,
		GrossSalesVND:        sales.GrossSalesVnd,
		DiscountVND:          sales.DiscountVnd,
		CompVND:              sales.CompVnd,
		PriorShiftCompVND:    sales.PriorShiftCompVnd,
		CancelledVND:         sales.CancelledVnd,
		RefundedVND:          sales.RefundedVnd,
		NetRevenueVND:        netRevenue,
		AverageOrderValueVND: roundedAverageOrderValue(netRevenue, sales.CompletedSalesCount),
		CancelledUnits:       sales.CancelledUnits,
		WastedUnits:          sales.WastedUnits,
		RemakeUnits:          sales.RemakeUnits,
	}
}

func buildReconciliation(
	row sqlc.ReportsGetShiftForHandoverRow,
	evidence sqlc.ReportsGetLatestShiftEvidenceRow,
) HandoverReconciliation {
	var rec HandoverReconciliation
	rec.OpeningFloatVND = row.OpeningFloatVnd
	if row.State == "CLOSED" {
		rec.PayInVND = row.ClosePayInVnd.Int64
		rec.PayOutVND = row.ClosePayOutVnd.Int64
		rec.CashPaymentVND = row.CloseCashPaymentVnd.Int64
		rec.CashPaymentVoidVND = row.CloseCashPaymentVoidVnd.Int64
		rec.CashRefundVND = row.CloseCashRefundVnd.Int64
		rec.ExpectedCashVND = row.CloseExpectedCashVnd.Int64
		rec.ObservedCashVND = nullInt64Ptr(row.CloseObservedCashVnd)
		rec.CashDifferenceVND = nullInt64Ptr(row.CloseCashDifferenceVnd)
		rec.ManualQRPaymentVND = row.CloseManualQrPaymentVnd.Int64
		rec.ManualQRPaymentVoidVND = row.CloseManualQrPaymentVoidVnd.Int64
		rec.ExpectedManualQRReceivedVND = row.CloseExpectedManualQrReceivedVnd.Int64
		rec.ObservedManualQRReceivedVND = nullInt64Ptr(row.CloseObservedManualQrReceivedVnd)
		rec.ManualQRReceivedDifferenceVND = nullInt64Ptr(row.CloseManualQrReceivedDifferenceVnd)
		rec.ManualQRRefundVND = row.CloseManualQrRefundVnd.Int64
		rec.ObservedManualQRRefundedVND = nullInt64Ptr(row.CloseObservedManualQrRefundedVnd)
		rec.ManualQRRefundedDifferenceVND = nullInt64Ptr(row.CloseManualQrRefundedDifferenceVnd)
	} else {
		rec.PayInVND = row.RecPayInVnd.Int64
		rec.PayOutVND = row.RecPayOutVnd.Int64
		rec.CashPaymentVND = row.RecCashPaymentVnd.Int64
		rec.CashPaymentVoidVND = row.RecCashPaymentVoidVnd.Int64
		rec.CashRefundVND = row.RecCashRefundVnd.Int64
		rec.ExpectedCashVND = row.RecExpectedCashVnd.Int64
		rec.ObservedCashVND, rec.CashDifferenceVND = observedWithDiff(evidence.CountedCashVnd, rec.ExpectedCashVND)
		rec.ManualQRPaymentVND = row.RecManualQrPaymentVnd.Int64
		rec.ManualQRPaymentVoidVND = row.RecManualQrPaymentVoidVnd.Int64
		rec.ExpectedManualQRReceivedVND = row.RecExpectedManualQrReceivedVnd.Int64
		rec.ObservedManualQRReceivedVND, rec.ManualQRReceivedDifferenceVND = observedWithDiff(evidence.ObservedReceivedVnd, rec.ExpectedManualQRReceivedVND)
		rec.ManualQRRefundVND = row.RecManualQrRefundVnd.Int64
		rec.ObservedManualQRRefundedVND, rec.ManualQRRefundedDifferenceVND = observedWithDiff(evidence.ObservedRefundedVnd, rec.ManualQRRefundVND)
	}
	return rec
}

func buildCashMovements(movements []sqlc.ReportsListShiftCashMovementsRow) []HandoverCashMovement {
	outMovements := make([]HandoverCashMovement, 0, len(movements))
	for _, m := range movements {
		outMovements = append(outMovements, HandoverCashMovement{
			ID:         m.ID,
			OccurredAt: m.OccurredAt,
			Method:     m.Method,
			AmountVND:  m.AmountVnd,
			Reason:     m.Reason,
			Note:       nullStringPtr(m.Note),
			InitiatedBy: StaffRef{
				ID:          m.InitiatorID,
				DisplayName: m.InitiatorDisplayName,
				LoginCode:   m.InitiatorLoginCode,
			},
			ApprovedBy: StaffRef{
				ID:          m.ApproverID,
				DisplayName: m.ApproverDisplayName,
				LoginCode:   m.ApproverLoginCode,
			},
		})
	}
	return outMovements
}

func buildHandoverResponse(
	row sqlc.ReportsGetShiftForHandoverRow,
	store sqlc.ReportsGetStoreProfileForHandoverRow,
	sales sqlc.ReportsGetShiftSalesSummaryRow,
	movements []sqlc.ReportsListShiftCashMovementsRow,
	evidence sqlc.ReportsGetLatestShiftEvidenceRow,
	discrepancies []sqlc.ReportsListShiftDiscrepanciesRow,
) ShiftHandoverResponse {
	outDiscrepancies := make([]HandoverDiscrepancy, 0, len(discrepancies))
	for _, d := range discrepancies {
		outDiscrepancies = append(outDiscrepancies, HandoverDiscrepancy{
			Dimension:     d.Dimension,
			ExpectedVND:   d.ExpectedVnd,
			ObservedVND:   d.ObservedVnd,
			DifferenceVND: d.DifferenceVnd,
			Reason:        d.Reason,
			Note:          nullStringPtr(d.Note),
		})
	}

	return ShiftHandoverResponse{
		Store: HandoverStoreInfo{
			StoreName: store.StoreName,
			Address:   store.Address,
			Hotline:   store.Hotline,
		},
		Shift:          buildShiftInfo(row),
		SalesSummary:   buildSalesSummary(sales),
		Reconciliation: buildReconciliation(row, evidence),
		CashMovements:  buildCashMovements(movements),
		Discrepancies:  outDiscrepancies,
		PaymentMethods: []PaymentMethodBreakdown{},
		ServiceModes:   []ServiceModeBreakdown{},
		Categories:     []ShiftCategoryBreakdown{},
		Promotions:     ShiftPromotionsSummary{Promotions: []ShiftPromotionRow{}},
	}
}

func observedWithDiff(observed sql.NullInt64, expected int64) (*int64, *int64) {
	if !observed.Valid {
		return nil, nil
	}
	obs := observed.Int64
	diff := obs - expected
	return &obs, &diff
}

func nullInt64Ptr(v sql.NullInt64) *int64 {
	if !v.Valid {
		return nil
	}
	n := v.Int64
	return &n
}

func nullStringPtr(v sql.NullString) *string {
	if !v.Valid {
		return nil
	}
	s := v.String
	return &s
}
