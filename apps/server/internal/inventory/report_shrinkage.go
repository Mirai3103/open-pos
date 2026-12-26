package inventory

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/features"
	"github.com/google/uuid"
)

const (
	maxShrinkageAdjustmentLog = 200
	shrinkageReasonWasted     = "WASTED"
)

var shrinkageReasonOrder = []string{
	shrinkageReasonWasted,
	ReasonDamaged,
	ReasonExpired,
	ReasonCorrection,
	ReasonOther,
}

// ShrinkageSummary summarizes exact brew waste and estimated stock-adjustment
// losses and gains over the report period.
type ShrinkageSummary struct {
	BrewWasteCostVND       float64 `json:"brew_waste_cost_vnd"`
	WastedUnitCount        int64   `json:"wasted_unit_count"`
	DamagedLossValueVND    float64 `json:"damaged_loss_value_vnd"`
	ExpiredLossValueVND    float64 `json:"expired_loss_value_vnd"`
	OtherLossValueVND      float64 `json:"other_loss_value_vnd"`
	AdjustmentGainValueVND float64 `json:"adjustment_gain_value_vnd"`
	TotalLossValueVND      float64 `json:"total_loss_value_vnd"`
	AdjustmentEntryCount   int64   `json:"adjustment_entry_count"`
	UncostedEntriesCount   int64   `json:"uncosted_entries_count"`
}

// ShrinkageReasonRow aggregates counts and VND impact for one shrinkage reason.
type ShrinkageReasonRow struct {
	Reason        string  `json:"reason"`
	EntryCount    int64   `json:"entry_count"`
	NegativeCount int64   `json:"negative_count"`
	PositiveCount int64   `json:"positive_count"`
	LossValueVND  float64 `json:"loss_value_vnd"`
	GainValueVND  float64 `json:"gain_value_vnd"`
	NetValueVND   float64 `json:"net_value_vnd"`
	UncostedCount int64   `json:"uncosted_count"`
}

// ShrinkageIngredientRow aggregates brew waste and stock adjustments for one ingredient.
type ShrinkageIngredientRow struct {
	IngredientID           uuid.UUID `json:"ingredient_id"`
	IngredientName         string    `json:"ingredient_name"`
	StockUnit              string    `json:"stock_unit"`
	Retired                bool      `json:"retired"`
	UnitCostVND            *float64  `json:"unit_cost_vnd"`
	BrewWasteQty           float64   `json:"brew_waste_qty"`
	BrewWasteCostVND       float64   `json:"brew_waste_cost_vnd"`
	DamagedQty             float64   `json:"damaged_qty"`
	ExpiredQty             float64   `json:"expired_qty"`
	OtherLossQty           float64   `json:"other_loss_qty"`
	GainQty                float64   `json:"gain_qty"`
	AdjustmentLossValueVND float64   `json:"adjustment_loss_value_vnd"`
	AdjustmentGainValueVND float64   `json:"adjustment_gain_value_vnd"`
	TotalLossValueVND      float64   `json:"total_loss_value_vnd"`
}

// ShrinkageAdjustmentRow is one non-opening stock adjustment in the audit log.
type ShrinkageAdjustmentRow struct {
	ID                uuid.UUID `json:"id"`
	RecordedAt        time.Time `json:"recorded_at"`
	IngredientID      uuid.UUID `json:"ingredient_id"`
	IngredientName    string    `json:"ingredient_name"`
	StockUnit         string    `json:"stock_unit"`
	Mode              string    `json:"mode"`
	Reason            string    `json:"reason"`
	Note              *string   `json:"note"`
	StockDelta        float64   `json:"stock_delta"`
	EstimatedValueVND *float64  `json:"estimated_value_vnd"`
	ActorName         string    `json:"actor_name"`
}

// ShrinkageReportResponse is the payload for GET /inventory/reports/shrinkage.
type ShrinkageReportResponse struct {
	From                 time.Time                `json:"from"`
	To                   time.Time                `json:"to"`
	Summary              ShrinkageSummary         `json:"summary"`
	ByReason             []ShrinkageReasonRow     `json:"by_reason"`
	ByIngredient         []ShrinkageIngredientRow `json:"by_ingredient"`
	Adjustments          []ShrinkageAdjustmentRow `json:"adjustments"`
	AdjustmentsTruncated bool                     `json:"adjustments_truncated"`
	DisabledIntervals    []features.Interval      `json:"disabled_intervals"`
}

type shrinkageInput struct {
	From              time.Time
	To                time.Time
	Book              *Book
	WastedUnitCount   int64
	BrewWasteRows     []sqlc.InventoryReportBrewWasteByIngredientRow
	Adjustments       []sqlc.InventoryReportShrinkageAdjustmentsRow
	DisabledIntervals []features.Interval
}

func buildShrinkage(in shrinkageInput) ShrinkageReportResponse {
	reasons := make(map[string]*ShrinkageReasonRow, len(shrinkageReasonOrder))
	for _, r := range shrinkageReasonOrder {
		reasons[r] = &ShrinkageReasonRow{Reason: r}
	}

	ingMap := make(map[uuid.UUID]*ShrinkageIngredientRow)
	ensureIng := func(id uuid.UUID, name, unit string, retired bool) *ShrinkageIngredientRow {
		if row, ok := ingMap[id]; ok {
			return row
		}
		row := &ShrinkageIngredientRow{
			IngredientID:   id,
			IngredientName: name,
			StockUnit:      unit,
			Retired:        retired,
		}
		if in.Book != nil {
			if c, ok := in.Book.UnitCost(id); ok {
				uc := cleanZero(Round4(c))
				row.UnitCostVND = &uc
			}
		}
		ingMap[id] = row
		return row
	}

	var (
		totalBrewWasteCost       float64
		totalUncostedWasteLines  int64
		damagedLoss              float64
		expiredLoss              float64
		otherLoss                float64
		adjGain                  float64
		adjustmentEntryCount     int64
		totalUncostedAdjustments int64
	)

	for _, w := range in.BrewWasteRows {
		qty := cleanZero(Round3(w.WastedQty))
		cost := cleanZero(Round2(w.WasteCostVnd))
		totalBrewWasteCost += cost
		totalUncostedWasteLines += w.UncostedLines

		ing := ensureIng(w.IngredientID, w.IngredientName, w.StockUnitCode, w.Retired)
		ing.BrewWasteQty += qty
		ing.BrewWasteCostVND += cost
	}
	totalBrewWasteCost = cleanZero(Round2(totalBrewWasteCost))

	wastedReason := reasons[shrinkageReasonWasted]
	wastedReason.EntryCount = in.WastedUnitCount
	wastedReason.NegativeCount = in.WastedUnitCount
	wastedReason.LossValueVND = totalBrewWasteCost
	wastedReason.UncostedCount = totalUncostedWasteLines

	adjLogCap := min(len(in.Adjustments), maxShrinkageAdjustmentLog)
	adjLog := make([]ShrinkageAdjustmentRow, 0, adjLogCap)

	for _, a := range in.Adjustments {
		if a.Reason == ReasonOpening || a.StockDelta == 0 {
			continue
		}
		adjustmentEntryCount++

		reasonRow, ok := reasons[a.Reason]
		if !ok {
			reasonRow = reasons[ReasonOther]
		}
		reasonRow.EntryCount++

		ing := ensureIng(a.IngredientID, a.IngredientName, a.StockUnitCode, a.Retired)

		var unitCost float64
		var hasCost bool
		if in.Book != nil {
			if c, ok := in.Book.UnitCost(a.IngredientID); ok {
				unitCost = cleanZero(Round4(c))
				hasCost = true
			}
		}

		var est *float64
		if a.StockDelta < 0 {
			mag := cleanZero(Round3(-a.StockDelta))
			reasonRow.NegativeCount++
			switch a.Reason {
			case ReasonDamaged:
				ing.DamagedQty += mag
			case ReasonExpired:
				ing.ExpiredQty += mag
			default:
				ing.OtherLossQty += mag
			}
			if hasCost {
				val := cleanZero(Round2(mag * unitCost))
				reasonRow.LossValueVND += val
				ing.AdjustmentLossValueVND += val
				switch a.Reason {
				case ReasonDamaged:
					damagedLoss += val
				case ReasonExpired:
					expiredLoss += val
				default:
					otherLoss += val
				}
				signed := cleanZero(-val)
				est = &signed
			} else {
				reasonRow.UncostedCount++
				totalUncostedAdjustments++
			}
		} else {
			mag := cleanZero(Round3(a.StockDelta))
			reasonRow.PositiveCount++
			ing.GainQty += mag
			if hasCost {
				val := cleanZero(Round2(mag * unitCost))
				reasonRow.GainValueVND += val
				ing.AdjustmentGainValueVND += val
				adjGain += val
				signed := val
				est = &signed
			} else {
				reasonRow.UncostedCount++
				totalUncostedAdjustments++
			}
		}

		if len(adjLog) < maxShrinkageAdjustmentLog {
			var note *string
			if a.Note.Valid {
				s := a.Note.String
				note = &s
			}
			adjLog = append(adjLog, ShrinkageAdjustmentRow{
				ID:                a.ID,
				RecordedAt:        a.RecordedAt,
				IngredientID:      a.IngredientID,
				IngredientName:    a.IngredientName,
				StockUnit:         a.StockUnitCode,
				Mode:              a.Mode,
				Reason:            a.Reason,
				Note:              note,
				StockDelta:        cleanZero(Round3(a.StockDelta)),
				EstimatedValueVND: est,
				ActorName:         a.ActorName,
			})
		}
	}

	byReason := make([]ShrinkageReasonRow, 0, len(shrinkageReasonOrder))
	for _, key := range shrinkageReasonOrder {
		r := reasons[key]
		r.LossValueVND = cleanZero(Round2(r.LossValueVND))
		r.GainValueVND = cleanZero(Round2(r.GainValueVND))
		r.NetValueVND = cleanZero(Round2(r.GainValueVND - r.LossValueVND))
		byReason = append(byReason, *r)
	}

	byIngredient := make([]ShrinkageIngredientRow, 0, len(ingMap))
	for _, row := range ingMap {
		row.BrewWasteQty = cleanZero(Round3(row.BrewWasteQty))
		row.BrewWasteCostVND = cleanZero(Round2(row.BrewWasteCostVND))
		row.DamagedQty = cleanZero(Round3(row.DamagedQty))
		row.ExpiredQty = cleanZero(Round3(row.ExpiredQty))
		row.OtherLossQty = cleanZero(Round3(row.OtherLossQty))
		row.GainQty = cleanZero(Round3(row.GainQty))
		row.AdjustmentLossValueVND = cleanZero(Round2(row.AdjustmentLossValueVND))
		row.AdjustmentGainValueVND = cleanZero(Round2(row.AdjustmentGainValueVND))
		row.TotalLossValueVND = cleanZero(Round2(row.BrewWasteCostVND + row.AdjustmentLossValueVND))
		byIngredient = append(byIngredient, *row)
	}
	sort.Slice(byIngredient, func(i, j int) bool {
		if byIngredient[i].TotalLossValueVND != byIngredient[j].TotalLossValueVND {
			return byIngredient[i].TotalLossValueVND > byIngredient[j].TotalLossValueVND
		}
		ai, aj := strings.ToLower(byIngredient[i].IngredientName), strings.ToLower(byIngredient[j].IngredientName)
		if ai != aj {
			return ai < aj
		}
		return byIngredient[i].IngredientID.String() < byIngredient[j].IngredientID.String()
	})

	damagedLoss = cleanZero(Round2(damagedLoss))
	expiredLoss = cleanZero(Round2(expiredLoss))
	otherLoss = cleanZero(Round2(otherLoss))
	adjGain = cleanZero(Round2(adjGain))

	summary := ShrinkageSummary{
		BrewWasteCostVND:       totalBrewWasteCost,
		WastedUnitCount:        in.WastedUnitCount,
		DamagedLossValueVND:    damagedLoss,
		ExpiredLossValueVND:    expiredLoss,
		OtherLossValueVND:      otherLoss,
		AdjustmentGainValueVND: adjGain,
		TotalLossValueVND:      cleanZero(Round2(totalBrewWasteCost + damagedLoss + expiredLoss + otherLoss)),
		AdjustmentEntryCount:   adjustmentEntryCount,
		UncostedEntriesCount:   totalUncostedWasteLines + totalUncostedAdjustments,
	}

	return ShrinkageReportResponse{
		From:                 in.From,
		To:                   in.To,
		Summary:              summary,
		ByReason:             byReason,
		ByIngredient:         byIngredient,
		Adjustments:          adjLog,
		AdjustmentsTruncated: adjustmentEntryCount > maxShrinkageAdjustmentLog,
		DisabledIntervals:    nonNilIntervals(in.DisabledIntervals),
	}
}

func loadShrinkage(ctx context.Context, q *sqlc.Queries, query ReportPeriodQuery) (ShrinkageReportResponse, error) {
	book, err := LoadBook(ctx, q)
	if err != nil {
		return ShrinkageReportResponse{}, err
	}
	wastedUnits, err := q.InventoryReportBrewWasteSummary(ctx, sqlc.InventoryReportBrewWasteSummaryParams{
		FromAt: query.From, ToAt: query.To,
	})
	if err != nil {
		return ShrinkageReportResponse{}, fmt.Errorf("brew waste summary: %w", err)
	}
	wasteRows, err := q.InventoryReportBrewWasteByIngredient(ctx, sqlc.InventoryReportBrewWasteByIngredientParams{
		FromAt: query.From, ToAt: query.To,
	})
	if err != nil {
		return ShrinkageReportResponse{}, fmt.Errorf("brew waste by ingredient: %w", err)
	}
	adjRows, err := q.InventoryReportShrinkageAdjustments(ctx, sqlc.InventoryReportShrinkageAdjustmentsParams{
		FromAt: query.From, ToAt: query.To,
	})
	if err != nil {
		return ShrinkageReportResponse{}, fmt.Errorf("shrinkage adjustments: %w", err)
	}
	off, err := features.OffIntervals(ctx, q, FeatureKey, query.From, query.To)
	if err != nil {
		return ShrinkageReportResponse{}, err
	}
	return buildShrinkage(shrinkageInput{
		From:              query.From,
		To:                query.To,
		Book:              book,
		WastedUnitCount:   wastedUnits,
		BrewWasteRows:     wasteRows,
		Adjustments:       adjRows,
		DisabledIntervals: off,
	}), nil
}

// Shrinkage returns unified brew waste and non-opening stock adjustment loss
// analytics over [From, To).
func (r *Reads) Shrinkage(ctx context.Context, actor Actor, query ReportPeriodQuery) (ShrinkageReportResponse, error) {
	return executeReadOp(ctx, r.runner, actor, opReportShrinkage, CapViewCosts, func(rc ReadContext) (ShrinkageReportResponse, error) {
		if err := ValidateReportPeriodQuery(query); err != nil {
			return ShrinkageReportResponse{}, err
		}
		return loadShrinkage(ctx, rc.Queries, query)
	})
}
