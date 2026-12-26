package inventory

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/features"
	"github.com/google/uuid"
)

// PurchasingSummary holds period-level purchasing KPIs and voided receipt totals.
type PurchasingSummary struct {
	TotalSpendVND      int64 `json:"total_spend_vnd"`
	ReceiptCount       int64 `json:"receipt_count"`
	LineCount          int64 `json:"line_count"`
	UniqueIngredients  int64 `json:"unique_ingredients"`
	AvgReceiptVND      int64 `json:"avg_receipt_vnd"`
	VoidedReceiptCount int64 `json:"voided_receipt_count"`
	VoidedAmountVND    int64 `json:"voided_amount_vnd"`
}

// PurchasingDay is one local calendar day's purchasing activity.
type PurchasingDay struct {
	Date         string `json:"date"`
	ReceiptCount int64  `json:"receipt_count"`
	SpendVND     int64  `json:"spend_vnd"`
}

// PurchasingIngredientRow summarizes spend and unit-cost movement for one ingredient.
type PurchasingIngredientRow struct {
	IngredientID      uuid.UUID `json:"ingredient_id"`
	IngredientName    string    `json:"ingredient_name"`
	StockUnit         string    `json:"stock_unit"`
	Retired           bool      `json:"retired"`
	ReceiptCount      int64     `json:"receipt_count"`
	TotalStockQty     float64   `json:"total_stock_qty"`
	TotalSpendVND     int64     `json:"total_spend_vnd"`
	SpendSharePct     *float64  `json:"spend_share_pct"`
	AvgUnitCostVND    float64   `json:"avg_unit_cost_vnd"`
	MinUnitCostVND    float64   `json:"min_unit_cost_vnd"`
	MaxUnitCostVND    float64   `json:"max_unit_cost_vnd"`
	LatestUnitCostVND float64   `json:"latest_unit_cost_vnd"`
	PrevUnitCostVND   *float64  `json:"prev_unit_cost_vnd"`
	PriceChangePct    *float64  `json:"price_change_pct"`
}

// PurchasingReportResponse is the payload for GET /inventory/reports/purchasing.
type PurchasingReportResponse struct {
	From              time.Time                 `json:"from"`
	To                time.Time                 `json:"to"`
	Summary           PurchasingSummary         `json:"summary"`
	Daily             []PurchasingDay           `json:"daily"`
	Ingredients       []PurchasingIngredientRow `json:"ingredients"`
	DisabledIntervals []features.Interval       `json:"disabled_intervals"`
}

type purchasingInput struct {
	From              time.Time
	To                time.Time
	Summary           sqlc.InventoryReportPurchasingSummaryRow
	Voided            sqlc.InventoryReportPurchasingVoidedRow
	Daily             []sqlc.InventoryReportPurchasingDailyRow
	Ingredients       []sqlc.InventoryReportPurchasingByIngredientRow
	PriorCosts        []sqlc.InventoryReportPurchasingPriorCostsRow
	DisabledIntervals []features.Interval
}

func buildPurchasing(in purchasingInput) PurchasingReportResponse {
	var avgReceipt int64
	if in.Summary.ReceiptCount > 0 {
		avgReceipt = int64(math.Round(float64(in.Summary.TotalSpendVnd) / float64(in.Summary.ReceiptCount)))
	}
	summary := PurchasingSummary{
		TotalSpendVND:      in.Summary.TotalSpendVnd,
		ReceiptCount:       in.Summary.ReceiptCount,
		LineCount:          in.Summary.LineCount,
		UniqueIngredients:  in.Summary.UniqueIngredients,
		AvgReceiptVND:      avgReceipt,
		VoidedReceiptCount: in.Voided.VoidedReceiptCount,
		VoidedAmountVND:    in.Voided.VoidedAmountVnd,
	}

	daily := make([]PurchasingDay, 0, len(in.Daily))
	for _, d := range in.Daily {
		daily = append(daily, PurchasingDay{
			Date:         d.Day.Format("2006-01-02"),
			ReceiptCount: d.ReceiptCount,
			SpendVND:     d.SpendVnd,
		})
	}

	priorByID := make(map[uuid.UUID]float64, len(in.PriorCosts))
	for _, p := range in.PriorCosts {
		priorByID[p.IngredientID] = p.PriorUnitCost
	}

	ingredients := make([]PurchasingIngredientRow, 0, len(in.Ingredients))
	for _, r := range in.Ingredients {
		var spendShare *float64
		if summary.TotalSpendVND > 0 {
			pct := round1(float64(r.TotalSpendVnd) / float64(summary.TotalSpendVND) * 100)
			spendShare = &pct
		}
		var avgUnitCost float64
		if r.TotalStockQty > 0 {
			avgUnitCost = cleanZero(Round4(float64(r.TotalSpendVnd) / r.TotalStockQty))
		}
		latestCost := cleanZero(Round4(r.LatestUnitCost))

		var prevCost *float64
		var priceChange *float64
		if p, ok := priorByID[r.IngredientID]; ok {
			pv := cleanZero(Round4(p))
			prevCost = &pv
			if pv > 0 {
				chg := round1((latestCost - pv) / pv * 100)
				priceChange = &chg
			}
		}

		ingredients = append(ingredients, PurchasingIngredientRow{
			IngredientID:      r.IngredientID,
			IngredientName:    r.IngredientName,
			StockUnit:         r.StockUnitCode,
			Retired:           r.Retired,
			ReceiptCount:      r.ReceiptCount,
			TotalStockQty:     cleanZero(Round3(r.TotalStockQty)),
			TotalSpendVND:     r.TotalSpendVnd,
			SpendSharePct:     spendShare,
			AvgUnitCostVND:    avgUnitCost,
			MinUnitCostVND:    cleanZero(Round4(r.MinUnitCost)),
			MaxUnitCostVND:    cleanZero(Round4(r.MaxUnitCost)),
			LatestUnitCostVND: latestCost,
			PrevUnitCostVND:   prevCost,
			PriceChangePct:    priceChange,
		})
	}

	return PurchasingReportResponse{
		From:              in.From,
		To:                in.To,
		Summary:           summary,
		Daily:             daily,
		Ingredients:       ingredients,
		DisabledIntervals: nonNilIntervals(in.DisabledIntervals),
	}
}

func loadPurchasing(ctx context.Context, q *sqlc.Queries, query ReportPeriodQuery) (PurchasingReportResponse, error) {
	sumRow, err := q.InventoryReportPurchasingSummary(ctx, sqlc.InventoryReportPurchasingSummaryParams{
		FromAt: query.From, ToAt: query.To,
	})
	if err != nil {
		return PurchasingReportResponse{}, fmt.Errorf("purchasing summary: %w", err)
	}
	voidRow, err := q.InventoryReportPurchasingVoided(ctx, sqlc.InventoryReportPurchasingVoidedParams{
		FromAt: query.From, ToAt: query.To,
	})
	if err != nil {
		return PurchasingReportResponse{}, fmt.Errorf("purchasing voided: %w", err)
	}
	dailyRows, err := q.InventoryReportPurchasingDaily(ctx, sqlc.InventoryReportPurchasingDailyParams{
		//nolint:gosec // G115: validatePeriod bounds the offset to -720..840 minutes
		TzOffsetMinutes: int32(query.TZOffsetMinutes),
		FromAt:          query.From,
		ToAt:            query.To,
	})
	if err != nil {
		return PurchasingReportResponse{}, fmt.Errorf("purchasing daily: %w", err)
	}
	ingRows, err := q.InventoryReportPurchasingByIngredient(ctx, sqlc.InventoryReportPurchasingByIngredientParams{
		FromAt: query.From, ToAt: query.To,
	})
	if err != nil {
		return PurchasingReportResponse{}, fmt.Errorf("purchasing by ingredient: %w", err)
	}
	var priorRows []sqlc.InventoryReportPurchasingPriorCostsRow
	if len(ingRows) > 0 {
		ids := make([]uuid.UUID, len(ingRows))
		for i, r := range ingRows {
			ids[i] = r.IngredientID
		}
		priorRows, err = q.InventoryReportPurchasingPriorCosts(ctx, sqlc.InventoryReportPurchasingPriorCostsParams{
			BeforeAt:      query.From,
			IngredientIds: ids,
		})
		if err != nil {
			return PurchasingReportResponse{}, fmt.Errorf("purchasing prior costs: %w", err)
		}
	}
	off, err := features.OffIntervals(ctx, q, FeatureKey, query.From, query.To)
	if err != nil {
		return PurchasingReportResponse{}, err
	}
	return buildPurchasing(purchasingInput{
		From:              query.From,
		To:                query.To,
		Summary:           sumRow,
		Voided:            voidRow,
		Daily:             dailyRows,
		Ingredients:       ingRows,
		PriorCosts:        priorRows,
		DisabledIntervals: off,
	}), nil
}

// Purchasing returns ingredient purchasing spend and unit-cost movement over [From, To).
func (r *Reads) Purchasing(ctx context.Context, actor Actor, query ReportPeriodQuery) (PurchasingReportResponse, error) {
	return executeReadOp(ctx, r.runner, actor, opReportPurchasing, CapViewCosts, func(rc ReadContext) (PurchasingReportResponse, error) {
		if err := ValidateReportPeriodQuery(query); err != nil {
			return PurchasingReportResponse{}, err
		}
		return loadPurchasing(ctx, rc.Queries, query)
	})
}
