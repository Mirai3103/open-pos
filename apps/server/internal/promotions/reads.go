package promotions

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/discount"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

// Campaign statuses, derived from the cafe's current date.
const (
	StatusUpcoming = "UPCOMING"
	StatusRunning  = "RUNNING"
	StatusEnded    = "ENDED"
	StatusDisabled = "DISABLED"
	StatusArchived = "ARCHIVED"
)

// PromotionResponse is one Promotion.
type PromotionResponse struct {
	ID uuid.UUID `json:"id"`
	PromotionFields
	ArchivedAt *time.Time `json:"archived_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

// CampaignResponse is a Campaign with its Promotions in creation order.
type CampaignResponse struct {
	ID uuid.UUID `json:"id"`
	CampaignFields
	Status     string              `json:"status" enums:"UPCOMING,RUNNING,ENDED,DISABLED,ARCHIVED"`
	ArchivedAt *time.Time          `json:"archived_at,omitempty"`
	CreatedAt  time.Time           `json:"created_at"`
	Promotions []PromotionResponse `json:"promotions"`
}

// CampaignStatus derives a Campaign's status on today (YYYY-MM-DD). Archived
// wins, then disabled, then the dates, both of which are inclusive.
func CampaignStatus(f CampaignFields, archived bool, today string) string {
	switch {
	case archived:
		return StatusArchived
	case !f.Enabled:
		return StatusDisabled
	case today < f.StartsOn:
		return StatusUpcoming
	case f.EndsOn != "" && today > f.EndsOn:
		return StatusEnded
	}
	return StatusRunning
}

// List returns Campaigns newest first. Archived Campaigns and Promotions are
// left out unless includeArchived is set.
func (s *Slices) List(ctx context.Context, actor command.Actor, includeArchived bool) ([]CampaignResponse, error) {
	return command.ExecuteRead(ctx, s.runner, actor,
		command.ReadSpec{Operation: OpList, Required: []string{CapAdminister}},
		func(rc command.ReadContext) ([]CampaignResponse, error) {
			rows, err := rc.Queries.ListPromotionCampaigns(ctx, includeArchived)
			if err != nil {
				return nil, fmt.Errorf("list promotion campaigns: %w", err)
			}
			return assemble(ctx, rc.Queries, rows, includeArchived)
		})
}

// campaignResponse is the Campaign a command returns, archived Promotions
// included, so that an archive shows its own result.
func campaignResponse(ctx context.Context, q *sqlc.Queries, row sqlc.PromotionCampaign) (CampaignResponse, error) {
	out, err := assemble(ctx, q, []sqlc.PromotionCampaign{row}, true)
	if err != nil {
		return CampaignResponse{}, err
	}
	return out[0], nil
}

func assemble(ctx context.Context, q *sqlc.Queries, rows []sqlc.PromotionCampaign, includeArchived bool,
) ([]CampaignResponse, error) {
	campaignIDs := make([]uuid.UUID, len(rows))
	for i, row := range rows {
		campaignIDs[i] = row.ID
	}
	promotionRows, err := q.ListCampaignPromotions(ctx, campaignIDs)
	if err != nil {
		return nil, fmt.Errorf("list campaign promotions: %w", err)
	}
	promotions, err := promotionResponses(ctx, q, promotionRows)
	if err != nil {
		return nil, err
	}
	byCampaign := make(map[uuid.UUID][]PromotionResponse, len(rows))
	for i, p := range promotions {
		if includeArchived || p.ArchivedAt == nil {
			id := promotionRows[i].CampaignID
			byCampaign[id] = append(byCampaign[id], p)
		}
	}

	today := discount.CafeDate(time.Now())
	out := make([]CampaignResponse, len(rows))
	for i, row := range rows {
		fields := campaignFields(row)
		out[i] = CampaignResponse{
			ID:             row.ID,
			CampaignFields: fields,
			Status:         CampaignStatus(fields, row.ArchivedAt.Valid, today),
			ArchivedAt:     timePointer(row.ArchivedAt),
			CreatedAt:      row.CreatedAt,
			Promotions:     append([]PromotionResponse{}, byCampaign[row.ID]...),
		}
	}
	return out, nil
}

// promotionResponses attaches targets and windows, keeping the rows' order.
// The fields come out in NormalizePromotion's canonical form.
func promotionResponses(ctx context.Context, q *sqlc.Queries, rows []sqlc.Promotion) ([]PromotionResponse, error) {
	ids := make([]uuid.UUID, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
	}
	categories, err := q.ListPromotionTargetCategories(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list promotion target categories: %w", err)
	}
	items, err := q.ListPromotionTargetItems(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list promotion target items: %w", err)
	}
	windows, err := q.ListPromotionWindows(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list promotion windows: %w", err)
	}

	categoryIDs := map[uuid.UUID][]uuid.UUID{}
	for _, row := range categories {
		categoryIDs[row.PromotionID] = append(categoryIDs[row.PromotionID], row.CategoryID)
	}
	itemIDs := map[uuid.UUID][]uuid.UUID{}
	for _, row := range items {
		itemIDs[row.PromotionID] = append(itemIDs[row.PromotionID], row.ItemID)
	}
	windowsOf := map[uuid.UUID][]Window{}
	for _, row := range windows {
		windowsOf[row.PromotionID] = append(windowsOf[row.PromotionID], Window{
			Weekday: int(row.Weekday), StartMinute: int(row.StartMinute), EndMinute: int(row.EndMinute),
		})
	}

	out := make([]PromotionResponse, len(rows))
	for i, row := range rows {
		out[i] = PromotionResponse{
			ID: row.ID,
			PromotionFields: PromotionFields{
				Name: row.Name, Enabled: row.Enabled, Scope: row.Scope, Kind: row.Kind, Value: row.Value,
				MaxDiscountVND: amountPointer(row.MaxDiscountVnd),
				WholeMenu:      row.WholeMenu,
				CategoryIDs:    sortedIDs(categoryIDs[row.ID]),
				MenuItemIDs:    sortedIDs(itemIDs[row.ID]),
				MinBillVND:     amountPointer(row.MinBillVnd),
				MaxBillVND:     amountPointer(row.MaxBillVnd),
				StartsOn:       dateString(row.StartsOn),
				EndsOn:         dateString(row.EndsOn),
				Windows:        append([]Window{}, windowsOf[row.ID]...),
			},
			ArchivedAt: timePointer(row.ArchivedAt),
			CreatedAt:  row.CreatedAt,
		}
	}
	return out, nil
}

func campaignFields(row sqlc.PromotionCampaign) CampaignFields {
	return CampaignFields{
		Name:     row.Name,
		StartsOn: row.StartsOn.Format(time.DateOnly),
		EndsOn:   dateString(row.EndsOn),
		Enabled:  row.Enabled,
	}
}

func dateString(value sql.NullTime) string {
	if !value.Valid {
		return ""
	}
	return value.Time.Format(time.DateOnly)
}

func timePointer(value sql.NullTime) *time.Time {
	if !value.Valid {
		return nil
	}
	return &value.Time
}

func amountPointer(value sql.NullInt64) *int64 {
	if !value.Valid {
		return nil
	}
	return &value.Int64
}
