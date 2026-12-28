package discount

import (
	"context"
	"database/sql"
	"encoding/json"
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
			CategoryIDs:    idSet(row.CategoryIds),
			MenuItemIDs:    idSet(row.ItemIds),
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
		var windows []struct {
			Weekday     int `json:"weekday"`
			StartMinute int `json:"start_minute"`
			EndMinute   int `json:"end_minute"`
		}
		if err := json.Unmarshal(row.Windows, &windows); err != nil {
			return nil, fmt.Errorf("decode windows of promotion %s: %w", row.ID, err)
		}
		for _, w := range windows {
			p.Windows = append(p.Windows, Window{
				Weekday: w.Weekday, StartMinute: w.StartMinute, EndMinute: w.EndMinute,
			})
		}
	}
	return promotions, nil
}

func idSet(ids []uuid.UUID) map[uuid.UUID]struct{} {
	set := make(map[uuid.UUID]struct{}, len(ids))
	for _, id := range ids {
		set[id] = struct{}{}
	}
	return set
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
		if row.ManualKind.Valid {
			lines[i].Manual = &Manual{
				Kind:      Kind(row.ManualKind.String),
				Value:     row.ManualValue.Int64,
				StaffID:   row.ManualStaffIdentityID.UUID,
				Reason:    row.ManualReason.String,
				EnteredAt: row.ManualCreatedAt.Time,
			}
		}
	}
	return lines, nil
}

// CheckManual returns the Check's bill-level manual discounts in deterministic
// (created_at, id) order. The caller holds the Check lock.
func CheckManual(ctx context.Context, q *sqlc.Queries, checkID uuid.UUID) ([]Manual, error) {
	rows, err := q.ListCheckManualDiscounts(ctx, checkID)
	if err != nil {
		return nil, fmt.Errorf("list manual discounts of check %s: %w", checkID, err)
	}
	out := make([]Manual, len(rows))
	for i, row := range rows {
		out[i] = Manual{
			Kind:      Kind(row.Kind),
			Value:     row.Value,
			StaffID:   row.StaffIdentityID,
			Reason:    row.Reason,
			EnteredAt: row.CreatedAt,
		}
	}
	return out, nil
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
