//go:build integration

package promotions_test

import (
	"context"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/promotions"
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/Mirai3103/open-pos/apps/server/internal/testdb/fixtures"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setEnabledInput(enabled bool) promotions.SetEnabledInput {
	return promotions.SetEnabledInput{RequestID: uuid.New(), Enabled: &enabled}
}

func TestSetPromotionEnabledKeepsAnInterveningEdit(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	category, item := seedMenu(t)
	c := e.campaign(t, campaignInput())
	p := e.promotion(t, c.ID, itemFields())

	edited := itemFields()
	edited.Value = 10
	edited.WholeMenu = false
	edited.CategoryIDs, edited.MenuItemIDs = []uuid.UUID{category}, []uuid.UUID{item}
	edited.Windows = []promotions.Window{window(3, 660, 900)}
	_, after, err := e.s.UpdatePromotion(ctx, e.manager, p.ID, promotionInput(edited))
	require.NoError(t, err)
	want := after.Promotions[0].PromotionFields

	in := setEnabledInput(false)
	status, got, err := e.s.SetPromotionEnabled(ctx, e.manager, p.ID, in)
	require.NoError(t, err)
	assert.Equal(t, 200, status)
	want.Enabled = false
	assert.Equal(t, want, got.Promotions[0].PromotionFields)
	listed, _ := e.listed(t, c.ID, false)
	assert.Equal(t, got.Promotions, listed.Promotions)
	assert.Equal(t, 2, e.audits(t, promotions.EventPromotionUpdated))

	var before, afterEnabled bool
	require.NoError(t, promotionsTestDB.QueryRow(`SELECT (details->'before'->>'enabled')::boolean,
		(details->'after'->>'enabled')::boolean FROM audit_events
		WHERE event_type = $1 AND actor_id = $2 ORDER BY occurred_at DESC, id DESC LIMIT 1`,
		promotions.EventPromotionUpdated, e.manager.StaffID).Scan(&before, &afterEnabled))
	assert.True(t, before)
	assert.False(t, afterEnabled)

	// A replay of the same request changes and audits nothing more.
	_, replay, err := e.s.SetPromotionEnabled(ctx, e.manager, p.ID, in)
	require.NoError(t, err)
	assert.Equal(t, got.Promotions[0].PromotionFields, replay.Promotions[0].PromotionFields)
	assert.Equal(t, 2, e.audits(t, promotions.EventPromotionUpdated))
	other := !*in.Enabled
	in.Enabled = &other
	_, _, err = e.s.SetPromotionEnabled(ctx, e.manager, p.ID, in)
	require.ErrorIs(t, err, command.ErrRequestConflict)

	// Setting the value it already has writes nothing.
	_, _, err = e.s.SetPromotionEnabled(ctx, e.manager, p.ID, setEnabledInput(false))
	require.NoError(t, err)
	assert.Equal(t, 2, e.audits(t, promotions.EventPromotionUpdated))

	_, got, err = e.s.SetPromotionEnabled(ctx, e.manager, p.ID, setEnabledInput(true))
	require.NoError(t, err)
	want.Enabled = true
	assert.Equal(t, want, got.Promotions[0].PromotionFields)
}

func TestSetCampaignEnabledKeepsAnInterveningEdit(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	in := campaignInput()
	c := e.campaign(t, in)

	edited := in
	edited.RequestID, edited.Name, edited.EndsOn = uuid.New(), in.Name+" mới", "2027-01-20"
	_, _, err := e.s.UpdateCampaign(ctx, e.manager, c.ID, edited)
	require.NoError(t, err)

	toggle := setEnabledInput(false)
	status, got, err := e.s.SetCampaignEnabled(ctx, e.manager, c.ID, toggle)
	require.NoError(t, err)
	assert.Equal(t, 200, status)
	want := edited.CampaignFields
	want.Enabled = false
	assert.Equal(t, want, got.CampaignFields)
	assert.Equal(t, "DISABLED", got.Status)
	_, _, err = e.s.SetCampaignEnabled(ctx, e.manager, c.ID, toggle)
	require.NoError(t, err)
	assert.Equal(t, 2, e.audits(t, promotions.EventCampaignUpdated))
}

func TestSetEnabledRefusals(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	c := e.campaign(t, campaignInput())
	p := e.promotion(t, c.ID, itemFields())
	cashier := fixtures.Actor(t, sqlc.New(promotionsTestDB), auth.RoleCashier)

	_, _, err := e.s.SetCampaignEnabled(ctx, cashier, c.ID, setEnabledInput(false))
	require.ErrorIs(t, err, command.ErrForbidden)
	_, _, err = e.s.SetPromotionEnabled(ctx, cashier, p.ID, setEnabledInput(false))
	require.ErrorIs(t, err, command.ErrForbidden)

	_, _, err = e.s.SetCampaignEnabled(ctx, e.manager, uuid.New(), setEnabledInput(false))
	require.ErrorIs(t, err, promotions.ErrCampaignNotFound)
	_, _, err = e.s.SetPromotionEnabled(ctx, e.manager, uuid.New(), setEnabledInput(false))
	require.ErrorIs(t, err, promotions.ErrPromotionNotFound)

	_, _, err = e.s.SetPromotionEnabled(ctx, e.manager, p.ID, promotions.SetEnabledInput{RequestID: uuid.New()})
	require.ErrorIs(t, err, response.ErrInvalid)

	_, _, err = e.s.ArchivePromotion(ctx, e.manager, p.ID, archiveInput())
	require.NoError(t, err)
	_, _, err = e.s.SetPromotionEnabled(ctx, e.manager, p.ID, setEnabledInput(true))
	require.ErrorIs(t, err, promotions.ErrPromotionArchived)
	_, _, err = e.s.ArchiveCampaign(ctx, e.manager, c.ID, archiveInput())
	require.NoError(t, err)
	_, _, err = e.s.SetCampaignEnabled(ctx, e.manager, c.ID, setEnabledInput(true))
	require.ErrorIs(t, err, promotions.ErrCampaignArchived)
}
