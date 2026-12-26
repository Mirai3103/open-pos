package inventory

import (
	"context"
	"fmt"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/features"
	"github.com/google/uuid"
)

// StockMovementTotals summarizes valuation and coverage across all ingredients
// in a stock movement report period.
type StockMovementTotals struct {
	OpeningValueVND          float64 `json:"opening_value_vnd"`
	ReceiptInValueVND        int64   `json:"receipt_in_value_vnd"`
	SaleOutValueVND          float64 `json:"sale_out_value_vnd"`
	ClosingValueVND          float64 `json:"closing_value_vnd"`
	TrackedIngredientCount   int64   `json:"tracked_ingredient_count"`
	NegativeStockCount       int64   `json:"negative_stock_count"`
	UncostedIngredientCount  int64   `json:"uncosted_ingredient_count"`
	UncostedSaleLines        int64   `json:"uncosted_sale_lines"`
	ReconciliationDeltaCount int64   `json:"reconciliation_delta_count"`
}

// StockMovementRow is one ingredient's opening, period movements, closing stock,
// and current-cost valuation.
type StockMovementRow struct {
	IngredientID           uuid.UUID `json:"ingredient_id"`
	Name                   string    `json:"name"`
	Kind                   string    `json:"kind"`
	StockUnit              string    `json:"stock_unit"`
	Retired                bool      `json:"retired"`
	OpeningQty             *float64  `json:"opening_qty"`
	ReceiptInQty           float64   `json:"receipt_in_qty"`
	ReceiptInValueVND      int64     `json:"receipt_in_value_vnd"`
	ProductionInQty        float64   `json:"production_in_qty"`
	SaleOutQty             float64   `json:"sale_out_qty"`
	SaleOutValueVND        float64   `json:"sale_out_value_vnd"`
	ProductionOutQty       float64   `json:"production_out_qty"`
	AdjustmentNetQty       float64   `json:"adjustment_net_qty"`
	ReconciliationDeltaQty float64   `json:"reconciliation_delta_qty"`
	BaselineResetCount     int64     `json:"baseline_reset_count"`
	ClosingQty             *float64  `json:"closing_qty"`
	ClosingNegative        bool      `json:"closing_negative"`
	UnitCostVND            *float64  `json:"unit_cost_vnd"`
	OpeningValueVND        *float64  `json:"opening_value_vnd"`
	ClosingValueVND        *float64  `json:"closing_value_vnd"`
	HasActivity            bool      `json:"has_activity"`
	FeatureGap             bool      `json:"feature_gap"`
}

// StockMovementReportResponse is the payload for GET /inventory/reports/stock-movement.
type StockMovementReportResponse struct {
	From              time.Time           `json:"from"`
	To                time.Time           `json:"to"`
	Totals            StockMovementTotals `json:"totals"`
	Rows              []StockMovementRow  `json:"rows"`
	DisabledIntervals []features.Interval `json:"disabled_intervals"`
}

type stockMovementInput struct {
	From              time.Time
	To                time.Time
	Ingredients       []sqlc.InventoryIngredient
	OpeningLevels     map[uuid.UUID]StockLevel
	ClosingLevels     map[uuid.UUID]StockLevel
	Gaps              map[uuid.UUID]bool
	Book              *Book
	Receipts          []sqlc.InventoryReportReceiptMovementsRow
	ProdIn            []sqlc.InventoryReportProductionInMovementsRow
	ProdOut           []sqlc.InventoryReportProductionOutMovementsRow
	Sales             []sqlc.InventoryReportSaleMovementsRow
	Adjustments       []sqlc.InventoryReportAdjustmentMovementsRow
	DisabledIntervals []features.Interval
}

func buildStockMovement(in stockMovementInput) StockMovementReportResponse {
	receiptByID := make(map[uuid.UUID]sqlc.InventoryReportReceiptMovementsRow, len(in.Receipts))
	for _, r := range in.Receipts {
		receiptByID[r.IngredientID] = r
	}
	prodInByID := make(map[uuid.UUID]float64, len(in.ProdIn))
	for _, p := range in.ProdIn {
		prodInByID[p.IngredientID] = p.StockQty
	}
	prodOutByID := make(map[uuid.UUID]float64, len(in.ProdOut))
	for _, p := range in.ProdOut {
		prodOutByID[p.IngredientID] = p.StockQty
	}
	saleByID := make(map[uuid.UUID]sqlc.InventoryReportSaleMovementsRow, len(in.Sales))
	var totalUncostedSaleLines int64
	for _, s := range in.Sales {
		saleByID[s.IngredientID] = s
		totalUncostedSaleLines += s.UncostedLines
	}
	adjByID := make(map[uuid.UUID]sqlc.InventoryReportAdjustmentMovementsRow, len(in.Adjustments))
	for _, a := range in.Adjustments {
		adjByID[a.IngredientID] = a
	}

	rows := make([]StockMovementRow, 0, len(in.Ingredients))
	var (
		totals       StockMovementTotals
		openingTotal float64
		saleOutTotal float64
		closingTotal float64
	)
	totals.UncostedSaleLines = totalUncostedSaleLines

	for _, ing := range in.Ingredients {
		rec := receiptByID[ing.ID]
		sale := saleByID[ing.ID]
		adj := adjByID[ing.ID]

		receiptInQty := cleanZero(Round3(rec.StockQty))
		prodInQty := cleanZero(Round3(prodInByID[ing.ID]))
		prodOutQty := cleanZero(Round3(prodOutByID[ing.ID]))
		saleOutQty := cleanZero(Round3(sale.StockQty))
		saleOutVal := cleanZero(Round2(sale.CostVnd))
		adjNetQty := cleanZero(Round3(adj.NetQty))
		baselineResetCount := adj.SetCount

		hasActivity := receiptInQty != 0 ||
			prodInQty != 0 ||
			saleOutQty != 0 ||
			prodOutQty != 0 ||
			adjNetQty != 0 ||
			baselineResetCount > 0

		row := StockMovementRow{
			IngredientID:       ing.ID,
			Name:               ing.Name,
			Kind:               ing.Kind,
			StockUnit:          ing.StockUnitCode,
			Retired:            ing.RetiredAt.Valid,
			ReceiptInQty:       receiptInQty,
			ReceiptInValueVND:  rec.AmountVnd,
			ProductionInQty:    prodInQty,
			SaleOutQty:         saleOutQty,
			SaleOutValueVND:    saleOutVal,
			ProductionOutQty:   prodOutQty,
			AdjustmentNetQty:   adjNetQty,
			BaselineResetCount: baselineResetCount,
			HasActivity:        hasActivity,
			FeatureGap:         in.Gaps[ing.ID],
		}

		if lvl := in.OpeningLevels[ing.ID]; lvl.Quantity != nil {
			q := cleanZero(Round3(*lvl.Quantity))
			row.OpeningQty = &q
		}
		if lvl := in.ClosingLevels[ing.ID]; lvl.Quantity != nil {
			q := cleanZero(Round3(*lvl.Quantity))
			row.ClosingQty = &q
			row.ClosingNegative = q < 0

			opening := 0.0
			if row.OpeningQty != nil {
				opening = *row.OpeningQty
			}
			expectedClosing := opening + row.ReceiptInQty + row.ProductionInQty - row.SaleOutQty - row.ProductionOutQty + row.AdjustmentNetQty
			reconcileDelta := cleanZero(Round3(q - expectedClosing))
			row.ReconciliationDeltaQty = reconcileDelta
			if reconcileDelta != 0 {
				totals.ReconciliationDeltaCount++
				row.HasActivity = true
			}
		}

		if in.Book != nil {
			if c, ok := in.Book.UnitCost(ing.ID); ok {
				uc := cleanZero(Round4(c))
				row.UnitCostVND = &uc
			}
		}

		if row.OpeningQty != nil && *row.OpeningQty > 0 && row.UnitCostVND != nil {
			v := cleanZero(Round2(*row.OpeningQty * *row.UnitCostVND))
			row.OpeningValueVND = &v
			openingTotal += v
		}
		if row.ClosingQty != nil && *row.ClosingQty > 0 && row.UnitCostVND != nil {
			v := cleanZero(Round2(*row.ClosingQty * *row.UnitCostVND))
			row.ClosingValueVND = &v
			closingTotal += v
		}

		totals.ReceiptInValueVND += row.ReceiptInValueVND
		saleOutTotal += row.SaleOutValueVND
		if row.OpeningQty != nil || row.ClosingQty != nil {
			totals.TrackedIngredientCount++
		}
		if row.ClosingNegative {
			totals.NegativeStockCount++
		}
		if row.UnitCostVND == nil &&
			((row.OpeningQty != nil && *row.OpeningQty > 0) ||
				(row.ClosingQty != nil && *row.ClosingQty > 0) ||
				row.HasActivity) {
			totals.UncostedIngredientCount++
		}

		rows = append(rows, row)
	}

	totals.OpeningValueVND = cleanZero(Round2(openingTotal))
	totals.SaleOutValueVND = cleanZero(Round2(saleOutTotal))
	totals.ClosingValueVND = cleanZero(Round2(closingTotal))

	return StockMovementReportResponse{
		From:              in.From,
		To:                in.To,
		Totals:            totals,
		Rows:              rows,
		DisabledIntervals: nonNilIntervals(in.DisabledIntervals),
	}
}

func loadStockMovement(ctx context.Context, q *sqlc.Queries, query ReportPeriodQuery, now time.Time) (StockMovementReportResponse, error) {
	ings, err := q.InventoryListIngredients(ctx)
	if err != nil {
		return StockMovementReportResponse{}, fmt.Errorf("list ingredients: %w", err)
	}
	ids := make([]uuid.UUID, len(ings))
	for i, ing := range ings {
		ids[i] = ing.ID
	}
	openingLevels, err := LoadStock(ctx, q, ids, query.From)
	if err != nil {
		return StockMovementReportResponse{}, err
	}
	closingLevels, err := LoadStock(ctx, q, ids, query.To)
	if err != nil {
		return StockMovementReportResponse{}, err
	}
	gapUntil := query.To
	if now.Before(gapUntil) {
		gapUntil = now
	}
	gaps, err := featureGaps(ctx, q, closingLevels, gapUntil)
	if err != nil {
		return StockMovementReportResponse{}, err
	}
	book, err := LoadBook(ctx, q)
	if err != nil {
		return StockMovementReportResponse{}, err
	}
	receipts, err := q.InventoryReportReceiptMovements(ctx, sqlc.InventoryReportReceiptMovementsParams{
		FromAt: query.From, ToAt: query.To,
	})
	if err != nil {
		return StockMovementReportResponse{}, fmt.Errorf("receipt movements: %w", err)
	}
	prodIn, err := q.InventoryReportProductionInMovements(ctx, sqlc.InventoryReportProductionInMovementsParams{
		FromAt: query.From, ToAt: query.To,
	})
	if err != nil {
		return StockMovementReportResponse{}, fmt.Errorf("production in movements: %w", err)
	}
	prodOut, err := q.InventoryReportProductionOutMovements(ctx, sqlc.InventoryReportProductionOutMovementsParams{
		FromAt: query.From, ToAt: query.To,
	})
	if err != nil {
		return StockMovementReportResponse{}, fmt.Errorf("production out movements: %w", err)
	}
	sales, err := q.InventoryReportSaleMovements(ctx, sqlc.InventoryReportSaleMovementsParams{
		FromAt: query.From, ToAt: query.To,
	})
	if err != nil {
		return StockMovementReportResponse{}, fmt.Errorf("sale movements: %w", err)
	}
	adjustments, err := q.InventoryReportAdjustmentMovements(ctx, sqlc.InventoryReportAdjustmentMovementsParams{
		FromAt: query.From, ToAt: query.To,
	})
	if err != nil {
		return StockMovementReportResponse{}, fmt.Errorf("adjustment movements: %w", err)
	}
	off, err := features.OffIntervals(ctx, q, FeatureKey, query.From, query.To)
	if err != nil {
		return StockMovementReportResponse{}, err
	}
	return buildStockMovement(stockMovementInput{
		From:              query.From,
		To:                query.To,
		Ingredients:       ings,
		OpeningLevels:     openingLevels,
		ClosingLevels:     closingLevels,
		Gaps:              gaps,
		Book:              book,
		Receipts:          receipts,
		ProdIn:            prodIn,
		ProdOut:           prodOut,
		Sales:             sales,
		Adjustments:       adjustments,
		DisabledIntervals: off,
	}), nil
}

// StockMovement returns opening, period movements, closing stock, and
// current-cost valuation for all ingredients over [From, To).
func (r *Reads) StockMovement(ctx context.Context, actor Actor, query ReportPeriodQuery) (StockMovementReportResponse, error) {
	return executeReadOp(ctx, r.runner, actor, opReportStockMovement, CapViewCosts, func(rc ReadContext) (StockMovementReportResponse, error) {
		if err := ValidateReportPeriodQuery(query); err != nil {
			return StockMovementReportResponse{}, err
		}
		return loadStockMovement(ctx, rc.Queries, query, time.Now())
	})
}
