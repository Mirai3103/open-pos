package reports

import (
	"context"
	"database/sql"
	"fmt"
	"slices"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
)

const recentIncidentsLimit int32 = 50

// Operations returns losses and adjustments by kind/reason, the newest 50
// incidents, KDS preparation speed metrics, and active staff activity.
func (r *Reads) Operations(ctx context.Context, actor Actor, q PeriodQuery) (OperationsReportResponse, error) {
	return ExecuteRead(ctx, r.runner, actor, OpOperations, CapReportsView, func(queries *sqlc.Queries) (OperationsReportResponse, error) {
		if err := ValidatePeriod(q); err != nil {
			return OperationsReportResponse{}, err
		}
		return loadOperations(ctx, queries, q)
	})
}

func loadOperations(ctx context.Context, q *sqlc.Queries, period PeriodQuery) (OperationsReportResponse, error) {
	lossRows, err := q.ReportsGetLossesByKindAndReason(ctx, sqlc.ReportsGetLossesByKindAndReasonParams{
		FromAt: period.From,
		ToAt:   period.To,
	})
	if err != nil {
		return OperationsReportResponse{}, fmt.Errorf("operations losses by reason: %w", err)
	}

	incidentRows, err := q.ReportsListRecentIncidents(ctx, sqlc.ReportsListRecentIncidentsParams{
		RowLimit: recentIncidentsLimit,
		FromAt:   period.From,
		ToAt:     period.To,
	})
	if err != nil {
		return OperationsReportResponse{}, fmt.Errorf("operations recent incidents: %w", err)
	}

	kdsRow, err := q.ReportsGetKDSSpeed(ctx, sqlc.ReportsGetKDSSpeedParams{
		FromAt: period.From,
		ToAt:   period.To,
	})
	if err != nil {
		return OperationsReportResponse{}, fmt.Errorf("operations kds speed: %w", err)
	}

	staffRows, err := q.ReportsGetStaffActivity(ctx, sqlc.ReportsGetStaffActivityParams{
		FromAt: period.From,
		ToAt:   period.To,
	})
	if err != nil {
		return OperationsReportResponse{}, fmt.Errorf("operations staff activity: %w", err)
	}

	return buildOperationsResponse(period, lossRows, incidentRows, kdsRow, staffRows), nil
}

func buildOperationsResponse(
	period PeriodQuery,
	lossRows []sqlc.ReportsGetLossesByKindAndReasonRow,
	incidentRows []sqlc.ReportsListRecentIncidentsRow,
	kdsRow sqlc.ReportsGetKDSSpeedRow,
	staffRows []sqlc.ReportsGetStaffActivityRow,
) OperationsReportResponse {
	var losses LossesSummary
	byReason := make([]LossReasonRow, 0, len(lossRows))
	for _, row := range lossRows {
		byReason = append(byReason, LossReasonRow{
			Kind:      row.Kind,
			Reason:    row.Reason,
			Count:     row.Count,
			AmountVND: row.AmountVnd,
		})
		switch row.Kind {
		case "CANCELLATION":
			losses.Cancellations.Count += row.Count
			losses.Cancellations.AmountVND += row.AmountVnd
		case "WASTE":
			losses.Wastes.Count += row.Count
			losses.Wastes.AmountVND += row.AmountVnd
		case "REMAKE":
			losses.Remakes.Count += row.Count
			losses.Remakes.AmountVND += row.AmountVnd
		case "COMP":
			losses.Comps.Count += row.Count
			losses.Comps.AmountVND += row.AmountVnd
		case "REFUND":
			losses.Refunds.Count += row.Count
			losses.Refunds.AmountVND += row.AmountVnd
		case "PAYMENT_VOID":
			losses.PaymentVoids.Count += row.Count
			losses.PaymentVoids.AmountVND += row.AmountVnd
		}
	}

	incidents := make([]RecentIncidentRow, 0, len(incidentRows))
	for _, row := range incidentRows {
		sid := row.ServiceSessionID
		incidents = append(incidents, RecentIncidentRow{
			OccurredAt:       row.OccurredAt,
			Kind:             row.Kind,
			ItemOrLabel:      row.ItemOrLabel,
			AmountVND:        row.AmountVnd,
			Reason:           row.Reason,
			Note:             nullStringPtr(row.Note),
			ActorName:        row.ActorName,
			ApproverName:     nullStringPtr(row.ApproverName),
			ServiceSessionID: &sid,
		})
	}

	kds := KDSSpeedSummary{
		TotalUnits:        kdsRow.TotalUnits,
		FulfilledUnits:    kdsRow.FulfilledUnits,
		CancelledUnits:    kdsRow.CancelledUnits,
		WastedUnits:       kdsRow.WastedUnits,
		RemakeUnits:       kdsRow.RemakeUnits,
		WasteRatePct:      SafePct(kdsRow.WastedUnits, kdsRow.TotalUnits-kdsRow.CancelledUnits),
		AvgWaitSeconds:    nullFloat64Round1Ptr(kdsRow.AvgWaitSeconds),
		AvgPrepSeconds:    nullFloat64Round1Ptr(kdsRow.AvgPrepSeconds),
		AvgTotalSeconds:   nullFloat64Round1Ptr(kdsRow.AvgTotalSeconds),
		P90TotalSeconds:   nullFloat64Round1Ptr(kdsRow.P90TotalSeconds),
		AvgHandoffSeconds: nullFloat64Round1Ptr(kdsRow.AvgHandoffSeconds),
	}

	staff := make([]StaffActivityRow, 0, len(staffRows))
	for _, row := range staffRows {
		roles := []string{}
		if len(row.Roles) > 0 {
			roles = slices.Clone(row.Roles)
		}
		staff = append(staff, StaffActivityRow{
			StaffID:              row.StaffID,
			DisplayName:          row.DisplayName,
			LoginCode:            row.LoginCode,
			Roles:                roles,
			CompletedSalesCount:  row.CompletedSalesCount,
			PaymentsCollectedVND: row.PaymentsCollectedVnd,
			PaymentsCount:        row.PaymentsCount,
			UnitsPreparedCount:   row.UnitsPreparedCount,
			CancellationsCount:   row.CancellationsCount,
			WastesCount:          row.WastesCount,
			RefundsCount:         row.RefundsCount,
			PaymentVoidsCount:    row.PaymentVoidsCount,
		})
	}

	return OperationsReportResponse{
		From:            period.From,
		To:              period.To,
		TZOffsetMinutes: period.TZOffsetMinutes,
		Losses:          losses,
		ByReason:        byReason,
		RecentIncidents: incidents,
		KDS:             kds,
		Staff:           staff,
	}
}

func nullFloat64Round1Ptr(v sql.NullFloat64) *float64 {
	if !v.Valid {
		return nil
	}
	r := Round1(v.Float64)
	return &r
}
