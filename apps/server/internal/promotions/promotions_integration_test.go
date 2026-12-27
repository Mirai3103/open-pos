//go:build integration

package promotions_test

import (
	"context"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/promotions"
	"github.com/Mirai3103/open-pos/apps/server/internal/testdb/fixtures"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type env struct {
	s       *promotions.Slices
	manager command.Actor
}

func newEnv(t *testing.T) env {
	t.Helper()
	q := sqlc.New(promotionsTestDB)
	return env{s: promotions.NewSlices(promotionsTestDB, q), manager: fixtures.Actor(t, q, auth.RoleManager)}
}

func campaignInput() promotions.CampaignInput {
	return promotions.CampaignInput{RequestID: uuid.New(), CampaignFields: promotions.CampaignFields{
		Name: "Mừng khai trương " + uuid.NewString()[:8], StartsOn: "2027-01-01", EndsOn: "2027-01-31", Enabled: true,
	}}
}

func promotionInput(f promotions.PromotionFields) promotions.PromotionInput {
	return promotions.PromotionInput{RequestID: uuid.New(), PromotionFields: f}
}

func archiveInput() promotions.ArchiveInput { return promotions.ArchiveInput{RequestID: uuid.New()} }

func (e env) campaign(t *testing.T, in promotions.CampaignInput) promotions.CampaignResponse {
	t.Helper()
	status, got, err := e.s.CreateCampaign(context.Background(), e.manager, in)
	require.NoError(t, err)
	require.Equal(t, 201, status)
	return got
}

func (e env) promotion(t *testing.T, campaignID uuid.UUID, f promotions.PromotionFields) promotions.PromotionResponse {
	t.Helper()
	status, got, err := e.s.CreatePromotion(context.Background(), e.manager, campaignID, promotionInput(f))
	require.NoError(t, err)
	require.Equal(t, 201, status)
	require.NotEmpty(t, got.Promotions)
	return got.Promotions[len(got.Promotions)-1]
}

func (e env) listed(t *testing.T, id uuid.UUID, includeArchived bool) (promotions.CampaignResponse, bool) {
	t.Helper()
	all, err := e.s.List(context.Background(), e.manager, includeArchived)
	require.NoError(t, err)
	for _, c := range all {
		if c.ID == id {
			return c, true
		}
	}
	return promotions.CampaignResponse{}, false
}

func (e env) audits(t *testing.T, eventType string) int {
	t.Helper()
	var n int
	require.NoError(t, promotionsTestDB.QueryRow(`SELECT count(*) FROM audit_events
		WHERE event_type = $1 AND actor_id = $2`, eventType, e.manager.StaffID).Scan(&n))
	return n
}

func seedMenu(t *testing.T) (category, item uuid.UUID) {
	t.Helper()
	name := uuid.NewString()
	require.NoError(t, promotionsTestDB.QueryRow(`INSERT INTO menu_categories (name, normalized_name)
		VALUES ($1, $1) RETURNING id`, name).Scan(&category))
	require.NoError(t, promotionsTestDB.QueryRow(`INSERT INTO menu_items (category_id, name, normalized_name, price_vnd)
		VALUES ($1, $2, $2, 30000) RETURNING id`, category, name).Scan(&item))
	return category, item
}

func TestCreateCampaignWithPromotionsRoundTrips(t *testing.T) {
	e := newEnv(t)
	category, item := seedMenu(t)

	older := e.campaign(t, campaignInput())
	in := campaignInput()
	created := e.campaign(t, in)
	assert.Equal(t, in.CampaignFields, created.CampaignFields)
	assert.Empty(t, created.Promotions)
	assert.Nil(t, created.ArchivedAt)

	first := itemFields()
	first.WholeMenu = false
	first.CategoryIDs, first.MenuItemIDs = []uuid.UUID{category}, []uuid.UUID{item}
	first.StartsOn, first.EndsOn = "2027-01-02", "2027-01-30"
	first.Windows = []promotions.Window{window(3, 660, 900)}
	gotFirst := e.promotion(t, created.ID, first)
	gotSecond := e.promotion(t, created.ID, billFields())

	want, err := promotions.NormalizePromotion(first)
	require.NoError(t, err)
	assert.Equal(t, want, gotFirst.PromotionFields)

	listed, ok := e.listed(t, created.ID, false)
	require.True(t, ok)
	require.Len(t, listed.Promotions, 2)
	assert.Equal(t, gotFirst, listed.Promotions[0])
	assert.Equal(t, gotSecond, listed.Promotions[1])

	all, err := e.s.List(context.Background(), e.manager, false)
	require.NoError(t, err)
	position := map[uuid.UUID]int{}
	for i, c := range all {
		position[c.ID] = i
	}
	assert.Less(t, position[created.ID], position[older.ID], "newest first")

	assert.Equal(t, 2, e.audits(t, promotions.EventCampaignCreated))
	assert.Equal(t, 2, e.audits(t, promotions.EventPromotionCreated))
}

func TestUnknownTargetsAndIDsAreRejected(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	c := e.campaign(t, campaignInput())

	for _, mutate := range []func(*promotions.PromotionFields){
		func(f *promotions.PromotionFields) { f.CategoryIDs = []uuid.UUID{uuid.New()} },
		func(f *promotions.PromotionFields) { f.MenuItemIDs = []uuid.UUID{uuid.New()} },
	} {
		f := itemFields()
		f.WholeMenu = false
		mutate(&f)
		_, _, err := e.s.CreatePromotion(ctx, e.manager, c.ID, promotionInput(f))
		require.ErrorIs(t, err, promotions.ErrTargetUnknown)
	}

	_, _, err := e.s.UpdateCampaign(ctx, e.manager, uuid.New(), campaignInput())
	require.ErrorIs(t, err, promotions.ErrCampaignNotFound)
	_, _, err = e.s.CreatePromotion(ctx, e.manager, uuid.New(), promotionInput(itemFields()))
	require.ErrorIs(t, err, promotions.ErrCampaignNotFound)
	_, _, err = e.s.UpdatePromotion(ctx, e.manager, uuid.New(), promotionInput(itemFields()))
	require.ErrorIs(t, err, promotions.ErrPromotionNotFound)
}

func TestShrinkingCampaignPastPromotionDatesIsRejected(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	in := campaignInput()
	c := e.campaign(t, in)

	for _, dates := range [][2]string{{"2026-12-31", ""}, {"", "2027-02-01"}, {"2027-02-01", ""}, {"", "2026-12-31"}} {
		f := itemFields()
		f.StartsOn, f.EndsOn = dates[0], dates[1]
		_, _, err := e.s.CreatePromotion(ctx, e.manager, c.ID, promotionInput(f))
		require.ErrorIs(t, err, promotions.ErrDatesOutsideCampaign, "%v", dates)
	}

	f := itemFields()
	f.StartsOn, f.EndsOn = "2027-01-10", "2027-01-20"
	p := e.promotion(t, c.ID, f)

	for _, dates := range [][2]string{{"2027-01-11", "2027-01-31"}, {"2027-01-01", "2027-01-19"}} {
		shrunk := in
		shrunk.RequestID = uuid.New()
		shrunk.StartsOn, shrunk.EndsOn = dates[0], dates[1]
		_, _, err := e.s.UpdateCampaign(ctx, e.manager, c.ID, shrunk)
		require.ErrorIs(t, err, promotions.ErrDatesOutsideCampaign, "%v", dates)
	}

	// An archived Promotion no longer holds the Campaign open.
	_, _, err := e.s.ArchivePromotion(ctx, e.manager, p.ID, archiveInput())
	require.NoError(t, err)
	shrunk := in
	shrunk.RequestID, shrunk.EndsOn = uuid.New(), "2027-01-05"
	_, got, err := e.s.UpdateCampaign(ctx, e.manager, c.ID, shrunk)
	require.NoError(t, err)
	assert.Equal(t, "2027-01-05", got.EndsOn)
}

func TestUpdateReplacesTargetsAndWindows(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	category, item := seedMenu(t)
	in := campaignInput()
	c := e.campaign(t, in)

	f := itemFields()
	f.WholeMenu, f.CategoryIDs = false, []uuid.UUID{category}
	f.Windows = []promotions.Window{window(1, 0, 60), window(2, 0, 60)}
	p := e.promotion(t, c.ID, f)

	next := itemFields()
	next.Kind, next.Value = "FIXED", 5000
	next.WholeMenu, next.MenuItemIDs = false, []uuid.UUID{item}
	next.Windows = []promotions.Window{window(5, 600, 720)}
	status, got, err := e.s.UpdatePromotion(ctx, e.manager, p.ID, promotionInput(next))
	require.NoError(t, err)
	assert.Equal(t, 200, status)
	require.Len(t, got.Promotions, 1)
	assert.Empty(t, got.Promotions[0].CategoryIDs)
	assert.Equal(t, []uuid.UUID{item}, got.Promotions[0].MenuItemIDs)
	assert.Equal(t, next.Windows, got.Promotions[0].Windows)
	listed, _ := e.listed(t, c.ID, false)
	assert.Equal(t, got.Promotions, listed.Promotions)
	assert.Equal(t, 1, e.audits(t, promotions.EventPromotionUpdated))

	var details string
	require.NoError(t, promotionsTestDB.QueryRow(`SELECT details::text FROM audit_events
		WHERE event_type = $1 AND actor_id = $2`, promotions.EventPromotionUpdated, e.manager.StaffID).Scan(&details))
	assert.Contains(t, details, `"before"`)
	assert.Contains(t, details, `"after"`)

	// Unchanged updates write nothing.
	_, _, err = e.s.UpdatePromotion(ctx, e.manager, p.ID, promotionInput(next))
	require.NoError(t, err)
	assert.Equal(t, 1, e.audits(t, promotions.EventPromotionUpdated))

	same := in
	same.RequestID = uuid.New()
	_, _, err = e.s.UpdateCampaign(ctx, e.manager, c.ID, same)
	require.NoError(t, err)
	assert.Equal(t, 0, e.audits(t, promotions.EventCampaignUpdated))
	same.RequestID, same.Enabled = uuid.New(), false
	_, updated, err := e.s.UpdateCampaign(ctx, e.manager, c.ID, same)
	require.NoError(t, err)
	assert.Equal(t, "DISABLED", updated.Status)
	assert.Equal(t, 1, e.audits(t, promotions.EventCampaignUpdated))
}

func TestArchiveHidesFromDefaultList(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	c := e.campaign(t, campaignInput())
	gone := e.promotion(t, c.ID, itemFields())
	kept := e.promotion(t, c.ID, billFields())

	_, after, err := e.s.ArchivePromotion(ctx, e.manager, gone.ID, archiveInput())
	require.NoError(t, err)
	require.Len(t, after.Promotions, 2, "a command returns the whole Campaign")
	assert.NotNil(t, after.Promotions[0].ArchivedAt)

	listed, ok := e.listed(t, c.ID, false)
	require.True(t, ok)
	require.Len(t, listed.Promotions, 1)
	assert.Equal(t, kept.ID, listed.Promotions[0].ID)
	withArchived, _ := e.listed(t, c.ID, true)
	assert.Len(t, withArchived.Promotions, 2)

	_, archived, err := e.s.ArchiveCampaign(ctx, e.manager, c.ID, archiveInput())
	require.NoError(t, err)
	assert.Equal(t, "ARCHIVED", archived.Status)
	assert.NotNil(t, archived.ArchivedAt)
	_, ok = e.listed(t, c.ID, false)
	assert.False(t, ok)
	_, ok = e.listed(t, c.ID, true)
	assert.True(t, ok)
	assert.Equal(t, 1, e.audits(t, promotions.EventPromotionArchived))
	assert.Equal(t, 1, e.audits(t, promotions.EventCampaignArchived))
}

func TestArchivedCannotBeEdited(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	c := e.campaign(t, campaignInput())
	p := e.promotion(t, c.ID, itemFields())

	_, _, err := e.s.ArchivePromotion(ctx, e.manager, p.ID, archiveInput())
	require.NoError(t, err)
	_, _, err = e.s.UpdatePromotion(ctx, e.manager, p.ID, promotionInput(itemFields()))
	require.ErrorIs(t, err, promotions.ErrPromotionArchived)
	_, _, err = e.s.ArchivePromotion(ctx, e.manager, p.ID, archiveInput())
	require.ErrorIs(t, err, promotions.ErrPromotionArchived)

	live := e.promotion(t, c.ID, itemFields())
	_, _, err = e.s.ArchiveCampaign(ctx, e.manager, c.ID, archiveInput())
	require.NoError(t, err)
	_, _, err = e.s.UpdateCampaign(ctx, e.manager, c.ID, campaignInput())
	require.ErrorIs(t, err, promotions.ErrCampaignArchived)
	_, _, err = e.s.ArchiveCampaign(ctx, e.manager, c.ID, archiveInput())
	require.ErrorIs(t, err, promotions.ErrCampaignArchived)
	_, _, err = e.s.CreatePromotion(ctx, e.manager, c.ID, promotionInput(itemFields()))
	require.ErrorIs(t, err, promotions.ErrCampaignArchived)
	_, _, err = e.s.UpdatePromotion(ctx, e.manager, live.ID, promotionInput(itemFields()))
	require.ErrorIs(t, err, promotions.ErrCampaignArchived)
	_, _, err = e.s.ArchivePromotion(ctx, e.manager, live.ID, archiveInput())
	require.ErrorIs(t, err, promotions.ErrCampaignArchived)
}

func TestReplayCreatesOneCampaign(t *testing.T) {
	e := newEnv(t)
	in := campaignInput()
	first := e.campaign(t, in)
	replay := e.campaign(t, in)
	assert.Equal(t, first.ID, replay.ID)
	assert.Equal(t, 1, e.audits(t, promotions.EventCampaignCreated))

	var n int
	require.NoError(t, promotionsTestDB.QueryRow(
		`SELECT count(*) FROM promotion_campaigns WHERE name = $1`, in.Name).Scan(&n))
	assert.Equal(t, 1, n)

	in.Name += " khác"
	_, _, err := e.s.CreateCampaign(context.Background(), e.manager, in)
	require.ErrorIs(t, err, command.ErrRequestConflict)
}

func TestCashierIsDeniedAndAudited(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	cashier := fixtures.Actor(t, sqlc.New(promotionsTestDB), auth.RoleCashier)

	_, _, err := e.s.CreateCampaign(ctx, cashier, campaignInput())
	require.ErrorIs(t, err, command.ErrForbidden)
	_, err = e.s.List(ctx, cashier, false)
	require.ErrorIs(t, err, command.ErrForbidden)

	var n int
	require.NoError(t, promotionsTestDB.QueryRow(`SELECT count(*) FROM audit_events
		WHERE event_type = $1 AND actor_id = $2`,
		promotions.EventAuthorizationDenied, cashier.StaffID).Scan(&n))
	assert.Equal(t, 2, n)
}
