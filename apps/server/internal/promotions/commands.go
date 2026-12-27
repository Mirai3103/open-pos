package promotions

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/google/uuid"
)

// Every command below that touches an existing Campaign locks its row first,
// so a Campaign's dates and its Promotions' dates cannot drift apart. Open
// Checks are untouched: an edit applies at their next recalculation.

// CreateCampaign adds a Campaign.
func (s *Slices) CreateCampaign(ctx context.Context, actor command.Actor, in CampaignInput,
) (int, CampaignResponse, error) {
	f, err := NormalizeCampaign(in.CampaignFields)
	if err != nil {
		return 0, CampaignResponse{}, err
	}
	return s.mutate(ctx, actor, in.RequestID, OpCreateCampaign, f,
		func(q *sqlc.Queries) (int, CampaignResponse, command.AuditRecord, error) {
			row, err := q.InsertPromotionCampaign(ctx, sqlc.InsertPromotionCampaignParams{
				Name: f.Name, StartsOn: date(f.StartsOn).Time, EndsOn: date(f.EndsOn), Enabled: f.Enabled,
			})
			if err != nil {
				return fail(fmt.Errorf("insert promotion campaign: %w", err))
			}
			return respond(ctx, q, http.StatusCreated, row, command.AuditRecord{
				EventType: EventCampaignCreated,
				Details:   map[string]any{"campaign_id": row.ID, "after": f},
			})
		})
}

// UpdateCampaign replaces a Campaign. Its dates must still contain those of
// every unarchived Promotion. An unchanged Campaign writes nothing.
func (s *Slices) UpdateCampaign(ctx context.Context, actor command.Actor, id uuid.UUID, in CampaignInput,
) (int, CampaignResponse, error) {
	f, err := NormalizeCampaign(in.CampaignFields)
	if err != nil {
		return 0, CampaignResponse{}, err
	}
	fingerprint := map[string]any{"campaign_id": id, "campaign": f}
	return s.mutate(ctx, actor, in.RequestID, OpUpdateCampaign, fingerprint,
		func(q *sqlc.Queries) (int, CampaignResponse, command.AuditRecord, error) {
			row, err := lockCampaign(ctx, q, id)
			if err != nil {
				return fail(err)
			}
			before := campaignFields(row)
			if before == f {
				return respond(ctx, q, http.StatusOK, row, command.AuditRecord{})
			}
			current, err := campaignResponse(ctx, q, row)
			if err != nil {
				return fail(err)
			}
			for _, p := range current.Promotions {
				if p.ArchivedAt == nil && !withinCampaign(p.PromotionFields, f) {
					return fail(ErrDatesOutsideCampaign)
				}
			}
			row, err = q.UpdatePromotionCampaign(ctx, sqlc.UpdatePromotionCampaignParams{
				ID: id, Name: f.Name, StartsOn: date(f.StartsOn).Time, EndsOn: date(f.EndsOn), Enabled: f.Enabled,
			})
			if err != nil {
				return fail(fmt.Errorf("update promotion campaign: %w", err))
			}
			return respond(ctx, q, http.StatusOK, row, command.AuditRecord{
				EventType: EventCampaignUpdated,
				Details:   map[string]any{"campaign_id": id, "before": before, "after": f},
			})
		})
}

// ArchiveCampaign retires a Campaign and with it every Promotion it holds.
func (s *Slices) ArchiveCampaign(ctx context.Context, actor command.Actor, id uuid.UUID, in ArchiveInput,
) (int, CampaignResponse, error) {
	fingerprint := map[string]any{"campaign_id": id}
	return s.mutate(ctx, actor, in.RequestID, OpArchiveCampaign, fingerprint,
		func(q *sqlc.Queries) (int, CampaignResponse, command.AuditRecord, error) {
			if _, err := lockCampaign(ctx, q, id); err != nil {
				return fail(err)
			}
			row, err := q.ArchivePromotionCampaign(ctx, id)
			if err != nil {
				return fail(fmt.Errorf("archive promotion campaign: %w", err))
			}
			return respond(ctx, q, http.StatusOK, row, command.AuditRecord{
				EventType: EventCampaignArchived,
				Details:   map[string]any{"campaign_id": id, "name": row.Name},
			})
		})
}

// CreatePromotion adds a Promotion to a Campaign.
func (s *Slices) CreatePromotion(ctx context.Context, actor command.Actor, campaignID uuid.UUID, in PromotionInput,
) (int, CampaignResponse, error) {
	f, err := NormalizePromotion(in.PromotionFields)
	if err != nil {
		return 0, CampaignResponse{}, err
	}
	fingerprint := map[string]any{"campaign_id": campaignID, "promotion": f}
	return s.mutate(ctx, actor, in.RequestID, OpCreatePromotion, fingerprint,
		func(q *sqlc.Queries) (int, CampaignResponse, command.AuditRecord, error) {
			campaign, err := lockCampaign(ctx, q, campaignID)
			if err != nil {
				return fail(err)
			}
			if err := checkAgainstCatalog(ctx, q, f, campaign); err != nil {
				return fail(err)
			}
			row, err := q.InsertPromotion(ctx, sqlc.InsertPromotionParams{
				CampaignID: campaignID, Name: f.Name, Enabled: f.Enabled, Scope: f.Scope, Kind: f.Kind,
				Value: f.Value, MaxDiscountVnd: amount(f.MaxDiscountVND), WholeMenu: f.WholeMenu,
				MinBillVnd: amount(f.MinBillVND), MaxBillVnd: amount(f.MaxBillVND),
				StartsOn: date(f.StartsOn), EndsOn: date(f.EndsOn),
			})
			if err != nil {
				return fail(fmt.Errorf("insert promotion: %w", err))
			}
			if err := writeTargetsAndWindows(ctx, q, row.ID, f); err != nil {
				return fail(err)
			}
			return respond(ctx, q, http.StatusCreated, campaign, command.AuditRecord{
				EventType: EventPromotionCreated,
				Details:   map[string]any{"campaign_id": campaignID, "promotion_id": row.ID, "after": f},
			})
		})
}

// UpdatePromotion replaces a Promotion, its targets and its windows. An
// unchanged Promotion writes nothing.
func (s *Slices) UpdatePromotion(ctx context.Context, actor command.Actor, id uuid.UUID, in PromotionInput,
) (int, CampaignResponse, error) {
	f, err := NormalizePromotion(in.PromotionFields)
	if err != nil {
		return 0, CampaignResponse{}, err
	}
	fingerprint := map[string]any{"promotion_id": id, "promotion": f}
	return s.mutate(ctx, actor, in.RequestID, OpUpdatePromotion, fingerprint,
		func(q *sqlc.Queries) (int, CampaignResponse, command.AuditRecord, error) {
			campaign, row, err := lockPromotion(ctx, q, id)
			if err != nil {
				return fail(err)
			}
			current, err := promotionResponses(ctx, q, []sqlc.Promotion{row})
			if err != nil {
				return fail(err)
			}
			before := current[0].PromotionFields
			if reflect.DeepEqual(before, f) {
				return respond(ctx, q, http.StatusOK, campaign, command.AuditRecord{})
			}
			if err := checkAgainstCatalog(ctx, q, f, campaign); err != nil {
				return fail(err)
			}
			if err := q.UpdatePromotion(ctx, sqlc.UpdatePromotionParams{
				ID: id, Name: f.Name, Enabled: f.Enabled, Scope: f.Scope, Kind: f.Kind,
				Value: f.Value, MaxDiscountVnd: amount(f.MaxDiscountVND), WholeMenu: f.WholeMenu,
				MinBillVnd: amount(f.MinBillVND), MaxBillVnd: amount(f.MaxBillVND),
				StartsOn: date(f.StartsOn), EndsOn: date(f.EndsOn),
			}); err != nil {
				return fail(fmt.Errorf("update promotion: %w", err))
			}
			if err := writeTargetsAndWindows(ctx, q, id, f); err != nil {
				return fail(err)
			}
			return respond(ctx, q, http.StatusOK, campaign, command.AuditRecord{
				EventType: EventPromotionUpdated,
				Details: map[string]any{
					"campaign_id": campaign.ID, "promotion_id": id, "before": before, "after": f,
				},
			})
		})
}

// ArchivePromotion retires a Promotion.
func (s *Slices) ArchivePromotion(ctx context.Context, actor command.Actor, id uuid.UUID, in ArchiveInput,
) (int, CampaignResponse, error) {
	fingerprint := map[string]any{"promotion_id": id}
	return s.mutate(ctx, actor, in.RequestID, OpArchivePromotion, fingerprint,
		func(q *sqlc.Queries) (int, CampaignResponse, command.AuditRecord, error) {
			campaign, row, err := lockPromotion(ctx, q, id)
			if err != nil {
				return fail(err)
			}
			if err := q.ArchivePromotion(ctx, id); err != nil {
				return fail(fmt.Errorf("archive promotion: %w", err))
			}
			return respond(ctx, q, http.StatusOK, campaign, command.AuditRecord{
				EventType: EventPromotionArchived,
				Details:   map[string]any{"campaign_id": campaign.ID, "promotion_id": id, "name": row.Name},
			})
		})
}

// SetCampaignEnabled switches a Campaign on or off, leaving the rest of it as
// the row lock finds it. An unchanged switch writes nothing.
func (s *Slices) SetCampaignEnabled(ctx context.Context, actor command.Actor, id uuid.UUID, in SetEnabledInput,
) (int, CampaignResponse, error) {
	if in.Enabled == nil {
		return 0, CampaignResponse{}, fmt.Errorf("%w: enabled is required", response.ErrInvalid)
	}
	enabled := *in.Enabled
	fingerprint := map[string]any{"campaign_id": id, "enabled": enabled}
	return s.mutate(ctx, actor, in.RequestID, OpSetCampaignEnabled, fingerprint,
		func(q *sqlc.Queries) (int, CampaignResponse, command.AuditRecord, error) {
			row, err := lockCampaign(ctx, q, id)
			if err != nil {
				return fail(err)
			}
			before := campaignFields(row)
			if before.Enabled == enabled {
				return respond(ctx, q, http.StatusOK, row, command.AuditRecord{})
			}
			if row, err = q.SetPromotionCampaignEnabled(ctx, sqlc.SetPromotionCampaignEnabledParams{
				ID: id, Enabled: enabled,
			}); err != nil {
				return fail(fmt.Errorf("set promotion campaign enabled: %w", err))
			}
			return respond(ctx, q, http.StatusOK, row, command.AuditRecord{
				EventType: EventCampaignUpdated,
				Details:   map[string]any{"campaign_id": id, "before": before, "after": campaignFields(row)},
			})
		})
}

// SetPromotionEnabled switches a Promotion on or off without touching its
// value, targets or windows. Switching it on passes the same checks as an
// update. An unchanged switch writes nothing.
func (s *Slices) SetPromotionEnabled(ctx context.Context, actor command.Actor, id uuid.UUID, in SetEnabledInput,
) (int, CampaignResponse, error) {
	if in.Enabled == nil {
		return 0, CampaignResponse{}, fmt.Errorf("%w: enabled is required", response.ErrInvalid)
	}
	enabled := *in.Enabled
	fingerprint := map[string]any{"promotion_id": id, "enabled": enabled}
	return s.mutate(ctx, actor, in.RequestID, OpSetPromotionEnabled, fingerprint,
		func(q *sqlc.Queries) (int, CampaignResponse, command.AuditRecord, error) {
			campaign, row, err := lockPromotion(ctx, q, id)
			if err != nil {
				return fail(err)
			}
			current, err := promotionResponses(ctx, q, []sqlc.Promotion{row})
			if err != nil {
				return fail(err)
			}
			before := current[0].PromotionFields
			if before.Enabled == enabled {
				return respond(ctx, q, http.StatusOK, campaign, command.AuditRecord{})
			}
			after := before
			after.Enabled = enabled
			if enabled {
				if _, err := NormalizePromotion(after); err != nil {
					return fail(err)
				}
				if err := checkAgainstCatalog(ctx, q, after, campaign); err != nil {
					return fail(err)
				}
			}
			if err := q.SetPromotionEnabled(ctx, sqlc.SetPromotionEnabledParams{ID: id, Enabled: enabled}); err != nil {
				return fail(fmt.Errorf("set promotion enabled: %w", err))
			}
			return respond(ctx, q, http.StatusOK, campaign, command.AuditRecord{
				EventType: EventPromotionUpdated,
				Details: map[string]any{
					"campaign_id": campaign.ID, "promotion_id": id, "before": before, "after": after,
				},
			})
		})
}

func (s *Slices) mutate(ctx context.Context, actor command.Actor, requestID uuid.UUID, operation string,
	fingerprint any,
	body func(*sqlc.Queries) (int, CampaignResponse, command.AuditRecord, error),
) (int, CampaignResponse, error) {
	spec := command.MutationSpec{
		RequestID:   requestID,
		Operation:   operation,
		Fingerprint: fingerprint,
		Required:    []string{CapAdminister},
	}
	return command.ExecuteMutation(ctx, s.runner, actor, spec,
		func(mc command.MutationContext) (int, CampaignResponse, command.AuditRecord, error) {
			return body(mc.Queries)
		})
}

func fail(err error) (int, CampaignResponse, command.AuditRecord, error) {
	return 0, CampaignResponse{}, command.AuditRecord{}, err
}

func respond(ctx context.Context, q *sqlc.Queries, status int, campaign sqlc.PromotionCampaign,
	audit command.AuditRecord,
) (int, CampaignResponse, command.AuditRecord, error) {
	out, err := campaignResponse(ctx, q, campaign)
	if err != nil {
		return fail(err)
	}
	return status, out, audit, nil
}

// lockCampaign locks an unarchived Campaign.
func lockCampaign(ctx context.Context, q *sqlc.Queries, id uuid.UUID) (sqlc.PromotionCampaign, error) {
	row, err := q.LockPromotionCampaign(ctx, id)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return row, ErrCampaignNotFound
	case err != nil:
		return row, fmt.Errorf("lock promotion campaign: %w", err)
	case row.ArchivedAt.Valid:
		return row, ErrCampaignArchived
	}
	return row, nil
}

// lockPromotion locks the Campaign of an unarchived Promotion, then reads the
// Promotion again, since it may have changed while the lock was awaited.
func lockPromotion(ctx context.Context, q *sqlc.Queries, id uuid.UUID,
) (sqlc.PromotionCampaign, sqlc.Promotion, error) {
	var campaign sqlc.PromotionCampaign
	row, err := q.GetPromotion(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return campaign, row, ErrPromotionNotFound
	}
	if err != nil {
		return campaign, row, fmt.Errorf("read promotion: %w", err)
	}
	if campaign, err = lockCampaign(ctx, q, row.CampaignID); err != nil {
		return campaign, row, err
	}
	if row, err = q.GetPromotion(ctx, id); err != nil {
		return campaign, row, fmt.Errorf("reread promotion: %w", err)
	}
	if row.ArchivedAt.Valid {
		return campaign, row, ErrPromotionArchived
	}
	return campaign, row, nil
}

// checkAgainstCatalog verifies what NormalizePromotion cannot: the dates fit
// the Campaign and every target exists.
func checkAgainstCatalog(ctx context.Context, q *sqlc.Queries, f PromotionFields,
	campaign sqlc.PromotionCampaign,
) error {
	if !withinCampaign(f, campaignFields(campaign)) {
		return ErrDatesOutsideCampaign
	}
	categories, err := q.CountMenuCategories(ctx, f.CategoryIDs)
	if err != nil {
		return fmt.Errorf("count target categories: %w", err)
	}
	items, err := q.CountMenuItems(ctx, f.MenuItemIDs)
	if err != nil {
		return fmt.Errorf("count target menu items: %w", err)
	}
	if categories != int64(len(f.CategoryIDs)) || items != int64(len(f.MenuItemIDs)) {
		return ErrTargetUnknown
	}
	return nil
}

func writeTargetsAndWindows(ctx context.Context, q *sqlc.Queries, id uuid.UUID, f PromotionFields) error {
	if err := q.DeletePromotionTargetCategories(ctx, id); err != nil {
		return fmt.Errorf("delete target categories: %w", err)
	}
	if err := q.DeletePromotionTargetItems(ctx, id); err != nil {
		return fmt.Errorf("delete target menu items: %w", err)
	}
	if err := q.DeletePromotionWindows(ctx, id); err != nil {
		return fmt.Errorf("delete windows: %w", err)
	}
	if err := q.InsertPromotionTargetCategories(ctx, sqlc.InsertPromotionTargetCategoriesParams{
		PromotionID: id, CategoryIds: f.CategoryIDs,
	}); err != nil {
		return fmt.Errorf("insert target categories: %w", err)
	}
	if err := q.InsertPromotionTargetItems(ctx, sqlc.InsertPromotionTargetItemsParams{
		PromotionID: id, ItemIds: f.MenuItemIDs,
	}); err != nil {
		return fmt.Errorf("insert target menu items: %w", err)
	}
	for _, w := range f.Windows {
		//nolint:gosec // G115: NormalizePromotion bounds the weekday and both minutes
		if err := q.InsertPromotionWindow(ctx, sqlc.InsertPromotionWindowParams{
			PromotionID: id, Weekday: int16(w.Weekday),
			StartMinute: int16(w.StartMinute), EndMinute: int16(w.EndMinute),
		}); err != nil {
			return fmt.Errorf("insert window: %w", err)
		}
	}
	return nil
}

// date converts a validated YYYY-MM-DD string; blank is NULL.
func date(value string) sql.NullTime {
	t, err := time.Parse(time.DateOnly, value)
	return sql.NullTime{Time: t, Valid: err == nil}
}

func amount(value *int64) sql.NullInt64 {
	if value == nil {
		return sql.NullInt64{}
	}
	return sql.NullInt64{Int64: *value, Valid: true}
}
