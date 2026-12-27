package reports

import (
	"context"
	"fmt"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

// Promotions returns what each Campaign and Promotion discounted on the Sales
// completed in the requested period.
func (r *Reads) Promotions(ctx context.Context, actor Actor, q PeriodQuery) (PromotionsReportResponse, error) {
	return ExecuteRead(ctx, r.runner, actor, OpPromotions, CapReportsView, func(queries *sqlc.Queries) (PromotionsReportResponse, error) {
		if err := ValidatePeriod(q); err != nil {
			return PromotionsReportResponse{}, err
		}
		return loadPromotions(ctx, queries, q)
	})
}

func loadPromotions(ctx context.Context, q *sqlc.Queries, period PeriodQuery) (PromotionsReportResponse, error) {
	totals, err := q.ReportsGetPromotionPeriodTotals(ctx, sqlc.ReportsGetPromotionPeriodTotalsParams{
		FromAt: period.From,
		ToAt:   period.To,
	})
	if err != nil {
		return PromotionsReportResponse{}, fmt.Errorf("promotions period totals: %w", err)
	}
	campaigns, err := q.ReportsGetCampaignDiscountTotals(ctx, sqlc.ReportsGetCampaignDiscountTotalsParams{
		FromAt: period.From,
		ToAt:   period.To,
	})
	if err != nil {
		return PromotionsReportResponse{}, fmt.Errorf("promotions campaign totals: %w", err)
	}
	promotions, err := q.ReportsGetPromotionDiscountTotals(ctx, sqlc.ReportsGetPromotionDiscountTotalsParams{
		FromAt: period.From,
		ToAt:   period.To,
	})
	if err != nil {
		return PromotionsReportResponse{}, fmt.Errorf("promotions totals: %w", err)
	}
	return PromotionsReportResponse{
		From:             period.From,
		To:               period.To,
		TotalDiscountVND: totals.DiscountVnd,
		BillCount:        totals.BillCount,
		Campaigns:        buildCampaignTotals(campaigns, promotions),
	}, nil
}

// buildCampaignTotals nests each Promotion under its Campaign, keeping the
// queries' order at both levels.
func buildCampaignTotals(
	campaigns []sqlc.ReportsGetCampaignDiscountTotalsRow,
	promotions []sqlc.ReportsGetPromotionDiscountTotalsRow,
) []CampaignTotalRow {
	out := make([]CampaignTotalRow, 0, len(campaigns))
	index := make(map[uuid.UUID]int, len(campaigns))
	for _, row := range campaigns {
		index[row.CampaignID] = len(out)
		out = append(out, CampaignTotalRow{
			CampaignID:   row.CampaignID,
			CampaignName: row.CampaignName,
			BillCount:    row.BillCount,
			DiscountVND:  row.DiscountVnd,
			Promotions:   []PromotionTotalRow{},
		})
	}
	for _, row := range promotions {
		campaign := &out[index[row.CampaignID]]
		campaign.Promotions = append(campaign.Promotions, PromotionTotalRow{
			PromotionID:   row.PromotionID,
			PromotionName: row.PromotionName,
			BillCount:     row.BillCount,
			DiscountVND:   row.DiscountVnd,
		})
	}
	return out
}
