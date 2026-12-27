package discount

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

// LoadPromotions returns every enabled, unarchived Promotion of an enabled,
// unarchived Campaign, with its dates narrowed to the Campaign's. It takes no
// locks: definitions are outside the Check lock order.
func LoadPromotions(ctx context.Context, q *sqlc.Queries) ([]Promotion, error) {
	rows, err := q.ListEffectivePromotions(ctx)
	if err != nil {
		return nil, fmt.Errorf("list effective promotions: %w", err)
	}
	promotions := make([]Promotion, len(rows))
	ids := make([]uuid.UUID, len(rows))
	byID := make(map[uuid.UUID]*Promotion, len(rows))
	for i, row := range rows {
		p := &promotions[i]
		*p = Promotion{
			ID: row.ID, CampaignID: row.CampaignID,
			CampaignName: row.CampaignName, Name: row.Name,
			Scope: Scope(row.Scope), Kind: Kind(row.Kind), Value: row.Value,
			MaxDiscountVND: amountPointer(row.MaxDiscountVnd),
			MinBillVND:     amountPointer(row.MinBillVnd),
			MaxBillVND:     amountPointer(row.MaxBillVnd),
			WholeMenu:      row.WholeMenu,
			CategoryIDs:    map[uuid.UUID]struct{}{},
			MenuItemIDs:    map[uuid.UUID]struct{}{},
			From:           dateOf(row.CampaignStartsOn),
			CreatedAt:      row.CreatedAt,
		}
		if row.StartsOn.Valid {
			if from := dateOf(row.StartsOn.Time); p.From.before(from) {
				p.From = from
			}
		}
		for _, end := range []sql.NullTime{row.CampaignEndsOn, row.EndsOn} {
			if !end.Valid {
				continue
			}
			if to := dateOf(end.Time); p.To == nil || to.before(*p.To) {
				p.To = &to
			}
		}
		ids[i], byID[row.ID] = row.ID, p
	}

	categories, err := q.ListPromotionTargetCategories(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list promotion target categories: %w", err)
	}
	for _, row := range categories {
		byID[row.PromotionID].CategoryIDs[row.CategoryID] = struct{}{}
	}
	items, err := q.ListPromotionTargetItems(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list promotion target items: %w", err)
	}
	for _, row := range items {
		byID[row.PromotionID].MenuItemIDs[row.ItemID] = struct{}{}
	}
	windows, err := q.ListPromotionWindows(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list promotion windows: %w", err)
	}
	for _, row := range windows {
		p := byID[row.PromotionID]
		p.Windows = append(p.Windows, Window{
			Weekday:     int(row.Weekday),
			StartMinute: int(row.StartMinute),
			EndMinute:   int(row.EndMinute),
		})
	}
	return promotions, nil
}

// CheckLines returns the Check's Charge Allocations as engine lines. Cancelled,
// comped and withdrawn units are no longer discountable; comped units still
// count toward the Subtotal. The caller holds the Check lock.
func CheckLines(ctx context.Context, q *sqlc.Queries, checkID uuid.UUID) ([]Line, error) {
	rows, err := q.ListDiscountLines(ctx, checkID)
	if err != nil {
		return nil, fmt.Errorf("list discount lines of check %s: %w", checkID, err)
	}
	lines := make([]Line, len(rows))
	for i, row := range rows {
		quantity := row.Quantity - row.CorrectedUnits
		if row.Withdrawn {
			quantity = 0
		}
		lines[i] = Line{
			AllocationID:   row.AllocationID,
			MenuItemID:     row.MenuItemID,
			CategoryID:     row.MenuCategoryID,
			UnitPriceVND:   row.UnitPriceVnd,
			Quantity:       quantity,
			CompedQuantity: row.CompedUnits,
			EligibleAt:     row.PromotionEligibleAt,
		}
	}
	return lines, nil
}

// dateOf reads a DATE column, which the driver returns as midnight UTC.
func dateOf(t time.Time) Date {
	year, month, day := t.Date()
	return Date{year, month, day}
}

func amountPointer(value sql.NullInt64) *int64 {
	if !value.Valid {
		return nil
	}
	return &value.Int64
}
