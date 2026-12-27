//go:build integration

package guestorder_test

import (
	"context"
	"database/sql"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/guestorder"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/changes"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/hooks"
	"github.com/Mirai3103/open-pos/apps/server/internal/testdb/fixtures"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func setGuestFeature(t *testing.T, enabled bool) {
	t.Helper()
	_, err := guestorderTestDB.ExecContext(context.Background(),
		`UPDATE store_features SET enabled = $1 WHERE key = $2`, enabled, guestorder.FeatureKey)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = guestorderTestDB.ExecContext(context.Background(),
			`UPDATE store_features SET enabled = FALSE WHERE key = $1`, guestorder.FeatureKey)
	})
}

func createTableWithToken(t *testing.T, q *sqlc.Queries, name string) (sqlc.Table, string) {
	t.Helper()
	ctx := context.Background()
	tbl, err := q.CreateTable(ctx, sqlc.CreateTableParams{
		Name:           name,
		NormalizedName: strings.ToLower(name),
	})
	require.NoError(t, err)
	tok, err := guestorder.GenerateToken()
	require.NoError(t, err)
	_, err = q.EnsureTableQRToken(ctx, sqlc.EnsureTableQRTokenParams{
		TableID: tbl.ID,
		Token:   tok,
	})
	require.NoError(t, err)

	t.Cleanup(func() {
		_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM guest_bill_requests WHERE table_id = $1`, tbl.ID)
		_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM guest_order_requests WHERE table_id = $1`, tbl.ID)
		_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM table_assignments WHERE table_id = $1`, tbl.ID)
		_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM tables WHERE id = $1`, tbl.ID)
	})
	return tbl, tok
}

type seededCatalog struct {
	catID            uuid.UUID
	directItemID     uuid.UUID
	unavailItemID    uuid.UUID
	retiredItemID    uuid.UUID
	sizedItemID      uuid.UUID
	sizeMID          uuid.UUID
	sizeLIDUnavail   uuid.UUID
	reqGroupID       uuid.UUID
	reqOptLessIceID  uuid.UUID
	reqOptNormalID   uuid.UUID
	reqOptUnavailID  uuid.UUID
	optGroupID       uuid.UUID
	optToppingID     uuid.UUID
	excludedGroupID  uuid.UUID
	excludedOptionID uuid.UUID
}

func seedTestCatalog(t *testing.T, q *sqlc.Queries) seededCatalog {
	t.Helper()
	ctx := context.Background()
	suffix := uuid.NewString()[:8]

	cat, err := q.CreateMenuCategory(ctx, sqlc.CreateMenuCategoryParams{
		Name:           "Coffee " + suffix,
		NormalizedName: "coffee " + suffix,
	})
	require.NoError(t, err)

	reqGroup, err := q.CreateModifierGroup(ctx, sqlc.CreateModifierGroupParams{
		Name:           "Ice Level " + suffix,
		NormalizedName: "ice level " + suffix,
		MinSelections:  1,
		MaxSelections:  1,
	})
	require.NoError(t, err)

	reqOptLess, err := q.CreateModifierOption(ctx, sqlc.CreateModifierOptionParams{
		ModifierGroupID: reqGroup.ID,
		Name:            "Less Ice",
		NormalizedName:  "less ice " + suffix,
		SurchargeVnd:    0,
		Available:       true,
	})
	require.NoError(t, err)

	reqOptNormal, err := q.CreateModifierOption(ctx, sqlc.CreateModifierOptionParams{
		ModifierGroupID: reqGroup.ID,
		Name:            "Normal Ice",
		NormalizedName:  "normal ice " + suffix,
		SurchargeVnd:    0,
		Available:       true,
	})
	require.NoError(t, err)

	reqOptUnavail, err := q.CreateModifierOption(ctx, sqlc.CreateModifierOptionParams{
		ModifierGroupID: reqGroup.ID,
		Name:            "Crushed Ice",
		NormalizedName:  "crushed ice " + suffix,
		SurchargeVnd:    0,
		Available:       false,
	})
	require.NoError(t, err)

	require.NoError(t, q.CreateModifierGroupDefaultOption(ctx, sqlc.CreateModifierGroupDefaultOptionParams{
		ModifierGroupID:  reqGroup.ID,
		ModifierOptionID: reqOptNormal.ID,
	}))
	// Also set unavailable option as default to verify projection filters non-orderable defaults.
	require.NoError(t, q.CreateModifierGroupDefaultOption(ctx, sqlc.CreateModifierGroupDefaultOptionParams{
		ModifierGroupID:  reqGroup.ID,
		ModifierOptionID: reqOptUnavail.ID,
	}))

	optGroup, err := q.CreateModifierGroup(ctx, sqlc.CreateModifierGroupParams{
		Name:           "Topping " + suffix,
		NormalizedName: "topping " + suffix,
		MinSelections:  0,
		MaxSelections:  2,
	})
	require.NoError(t, err)

	optTopping, err := q.CreateModifierOption(ctx, sqlc.CreateModifierOptionParams{
		ModifierGroupID: optGroup.ID,
		Name:            "Salted Cream",
		NormalizedName:  "salted cream " + suffix,
		SurchargeVnd:    10000,
		Available:       true,
	})
	require.NoError(t, err)

	exclGroup, err := q.CreateModifierGroup(ctx, sqlc.CreateModifierGroupParams{
		Name:           "Sugar " + suffix,
		NormalizedName: "sugar " + suffix,
		MinSelections:  0,
		MaxSelections:  1,
	})
	require.NoError(t, err)

	exclOpt, err := q.CreateModifierOption(ctx, sqlc.CreateModifierOptionParams{
		ModifierGroupID: exclGroup.ID,
		Name:            "50% Sugar",
		NormalizedName:  "50 sugar " + suffix,
		SurchargeVnd:    0,
		Available:       true,
	})
	require.NoError(t, err)

	// Attach excluded group at category level, then exclude on directItem.
	require.NoError(t, q.CreateCategoryModifierGroup(ctx, sqlc.CreateCategoryModifierGroupParams{
		MenuCategoryID:  cat.ID,
		ModifierGroupID: exclGroup.ID,
	}))

	directItem, err := q.CreateMenuItem(ctx, sqlc.CreateMenuItemParams{
		CategoryID:     cat.ID,
		Name:           "Espresso " + suffix,
		NormalizedName: "espresso " + suffix,
		PriceVnd:       sql.NullInt64{Int64: 35000, Valid: true},
		Available:      true,
	})
	require.NoError(t, err)
	_, err = q.SetMenuItemImageKey(ctx, sqlc.SetMenuItemImageKeyParams{
		ID:       directItem.ID,
		ImageKey: sql.NullString{String: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.jpg", Valid: true},
	})
	require.NoError(t, err)
	_, err = q.UpdateMenuItemDetails(ctx, sqlc.UpdateMenuItemDetailsParams{
		ID:          directItem.ID,
		Badge:       sql.NullString{String: "SIGNATURE", Valid: true},
		Description: sql.NullString{String: "Rich single origin espresso", Valid: true},
	})
	require.NoError(t, err)
	require.NoError(t, q.CreateItemModifierGroupExclusion(ctx, sqlc.CreateItemModifierGroupExclusionParams{
		MenuItemID:      directItem.ID,
		ModifierGroupID: exclGroup.ID,
	}))

	unavailItem, err := q.CreateMenuItem(ctx, sqlc.CreateMenuItemParams{
		CategoryID:     cat.ID,
		Name:           "Cold Brew " + suffix,
		NormalizedName: "cold brew " + suffix,
		PriceVnd:       sql.NullInt64{Int64: 45000, Valid: true},
		Available:      false,
	})
	require.NoError(t, err)

	retiredItem, err := q.CreateMenuItem(ctx, sqlc.CreateMenuItemParams{
		CategoryID:     cat.ID,
		Name:           "Old Blend " + suffix,
		NormalizedName: "old blend " + suffix,
		PriceVnd:       sql.NullInt64{Int64: 30000, Valid: true},
		Available:      true,
	})
	require.NoError(t, err)
	_, err = q.RetireMenuItem(ctx, sqlc.RetireMenuItemParams{
		ID:               retiredItem.ID,
		RetiredAt:        sql.NullTime{Time: time.Now(), Valid: true},
		RetirementReason: sql.NullString{String: "NO_LONGER_OFFERED", Valid: true},
	})
	require.NoError(t, err)

	sizedItem, err := q.CreateMenuItem(ctx, sqlc.CreateMenuItemParams{
		CategoryID:     cat.ID,
		Name:           "Ca Phe Muoi " + suffix,
		NormalizedName: "ca phe muoi " + suffix,
		PriceVnd:       sql.NullInt64{Valid: false},
		Available:      true,
	})
	require.NoError(t, err)

	sizeM, err := q.CreateMenuItemSize(ctx, sqlc.CreateMenuItemSizeParams{
		MenuItemID:     sizedItem.ID,
		Name:           "Size M",
		NormalizedName: "size m " + suffix,
		PriceVnd:       42000,
		Available:      true,
	})
	require.NoError(t, err)

	sizeL, err := q.CreateMenuItemSize(ctx, sqlc.CreateMenuItemSizeParams{
		MenuItemID:     sizedItem.ID,
		Name:           "Size L",
		NormalizedName: "size l " + suffix,
		PriceVnd:       52000,
		Available:      false,
	})
	require.NoError(t, err)

	require.NoError(t, q.CreateItemModifierGroup(ctx, sqlc.CreateItemModifierGroupParams{
		MenuItemID:      sizedItem.ID,
		ModifierGroupID: reqGroup.ID,
	}))
	require.NoError(t, q.CreateItemModifierGroup(ctx, sqlc.CreateItemModifierGroupParams{
		MenuItemID:      sizedItem.ID,
		ModifierGroupID: optGroup.ID,
	}))

	t.Cleanup(func() {
		_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM item_modifier_group_exclusions WHERE menu_item_id IN ($1, $2, $3, $4)`,
			directItem.ID, unavailItem.ID, retiredItem.ID, sizedItem.ID)
		_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM item_modifier_groups WHERE menu_item_id IN ($1, $2, $3, $4)`,
			directItem.ID, unavailItem.ID, retiredItem.ID, sizedItem.ID)
		_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM category_modifier_groups WHERE menu_category_id = $1`, cat.ID)
		_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM modifier_group_default_options WHERE modifier_group_id IN ($1, $2, $3)`,
			reqGroup.ID, optGroup.ID, exclGroup.ID)
		_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM modifier_options WHERE modifier_group_id IN ($1, $2, $3)`,
			reqGroup.ID, optGroup.ID, exclGroup.ID)
		_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM modifier_groups WHERE id IN ($1, $2, $3)`,
			reqGroup.ID, optGroup.ID, exclGroup.ID)
		_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM menu_item_sizes WHERE menu_item_id = $1`, sizedItem.ID)
		_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM menu_items WHERE category_id = $1`, cat.ID)
		_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM menu_categories WHERE id = $1`, cat.ID)
	})

	return seededCatalog{
		catID:            cat.ID,
		directItemID:     directItem.ID,
		unavailItemID:    unavailItem.ID,
		retiredItemID:    retiredItem.ID,
		sizedItemID:      sizedItem.ID,
		sizeMID:          sizeM.ID,
		sizeLIDUnavail:   sizeL.ID,
		reqGroupID:       reqGroup.ID,
		reqOptLessIceID:  reqOptLess.ID,
		reqOptNormalID:   reqOptNormal.ID,
		reqOptUnavailID:  reqOptUnavail.ID,
		optGroupID:       optGroup.ID,
		optToppingID:     optTopping.ID,
		excludedGroupID:  exclGroup.ID,
		excludedOptionID: exclOpt.ID,
	}
}

func TestGuestMenuReads(t *testing.T) {
	ctx := context.Background()
	q := sqlc.New(guestorderTestDB)
	svc := guestorder.NewGuestService(guestorderTestDB, q, nil)

	actor := fixtures.Actor(t, q, auth.RoleManager)
	tbl, tok := createTableWithToken(t, q, "Menu Table "+uuid.NewString()[:6])
	cat := seedTestCatalog(t, q)

	t.Run("unknown token returns ErrTableNotFound", func(t *testing.T) {
		_, err := svc.GetGuestMenu(ctx, "unknownToken1234")
		require.ErrorIs(t, err, guestorder.ErrTableNotFound)
	})

	t.Run("feature disabled returns feature_enabled false and empty categories", func(t *testing.T) {
		setGuestFeature(t, false)
		menu, err := svc.GetGuestMenu(ctx, tok)
		require.NoError(t, err)
		require.False(t, menu.FeatureEnabled)
		require.False(t, menu.AcceptingOrders)
		require.NotNil(t, menu.UnavailableReason)
		require.Equal(t, guestorder.UnavailableReasonFeatureDisabled, *menu.UnavailableReason)
		require.Equal(t, tbl.Name, menu.TableName)
		require.NotEmpty(t, menu.StoreName)
		require.Empty(t, menu.Categories)
	})

	t.Run("feature enabled with shift closed returns categories and SHIFT_CLOSED", func(t *testing.T) {
		setGuestFeature(t, true)
		menu, err := svc.GetGuestMenu(ctx, tok)
		require.NoError(t, err)
		require.True(t, menu.FeatureEnabled)
		require.False(t, menu.AcceptingOrders)
		require.NotNil(t, menu.UnavailableReason)
		require.Equal(t, guestorder.UnavailableReasonShiftClosed, *menu.UnavailableReason)

		var foundCat *guestorder.GuestMenuCategoryResponse
		for i := range menu.Categories {
			if menu.Categories[i].ID == cat.catID {
				foundCat = &menu.Categories[i]
				break
			}
		}
		require.NotNil(t, foundCat, "seeded category must be present")

		itemsByID := make(map[uuid.UUID]guestorder.GuestMenuItemResponse, len(foundCat.Items))
		for _, it := range foundCat.Items {
			itemsByID[it.ID] = it
		}
		require.NotContains(t, itemsByID, cat.retiredItemID, "retired item must be excluded")

		direct := itemsByID[cat.directItemID]
		require.True(t, direct.Available)
		require.NotNil(t, direct.DirectPriceVND)
		require.Equal(t, int64(35000), *direct.DirectPriceVND)
		require.NotNil(t, direct.ImageURL)
		require.True(t, strings.HasPrefix(*direct.ImageURL, "/media/catalog/"))
		require.NotNil(t, direct.Badge)
		require.Equal(t, "SIGNATURE", *direct.Badge)
		require.Empty(t, direct.ModifierGroups, "excluded inherited group must not appear")

		unavail := itemsByID[cat.unavailItemID]
		require.False(t, unavail.Available, "unavailable item must still appear with available: false")

		sized := itemsByID[cat.sizedItemID]
		require.True(t, sized.Available)
		require.Nil(t, sized.DirectPriceVND)
		require.Len(t, sized.Sizes, 2)
		// Should have inherited exclGroup + direct reqGroup + direct optGroup = 3 groups.
		require.Len(t, sized.ModifierGroups, 3)

		var reqGrp *guestorder.GuestMenuModifierGroupResponse
		for i := range sized.ModifierGroups {
			if sized.ModifierGroups[i].ID == cat.reqGroupID {
				reqGrp = &sized.ModifierGroups[i]
				break
			}
		}
		require.NotNil(t, reqGrp)
		require.Equal(t, []uuid.UUID{cat.reqOptNormalID}, reqGrp.DefaultOptionIDs, "unavailable default must be filtered out")
	})

	t.Run("feature enabled with open shift and available vs unavailable table", func(t *testing.T) {
		setGuestFeature(t, true)
		shiftID := fixtures.OpenShift(t, q, actor.StaffID)
		t.Cleanup(func() {
			_, _ = guestorderTestDB.ExecContext(ctx, `UPDATE sales_shifts SET state = 'CLOSED' WHERE id = $1`, shiftID)
		})

		menu, err := svc.GetGuestMenu(ctx, tok)
		require.NoError(t, err)
		require.True(t, menu.AcceptingOrders)
		require.Nil(t, menu.UnavailableReason)

		_, err = guestorderTestDB.ExecContext(ctx, `UPDATE tables SET available = FALSE WHERE id = $1`, tbl.ID)
		require.NoError(t, err)
		t.Cleanup(func() {
			_, _ = guestorderTestDB.ExecContext(ctx, `UPDATE tables SET available = TRUE WHERE id = $1`, tbl.ID)
		})

		menu, err = svc.GetGuestMenu(ctx, tok)
		require.NoError(t, err)
		require.False(t, menu.AcceptingOrders)
		require.NotNil(t, menu.UnavailableReason)
		require.Equal(t, guestorder.UnavailableReasonTableUnavailable, *menu.UnavailableReason)
	})
}

func TestSubmitGuestOrderMultiRoundAndValidation(t *testing.T) {
	ctx := context.Background()
	q := sqlc.New(guestorderTestDB)
	svc := guestorder.NewGuestService(guestorderTestDB, q, nil)

	actor := fixtures.Actor(t, q, auth.RoleCashier)
	tbl, tok := createTableWithToken(t, q, "Order Table "+uuid.NewString()[:6])
	cat := seedTestCatalog(t, q)

	t.Run("rejects when feature disabled or shift closed", func(t *testing.T) {
		setGuestFeature(t, false)
		_, _, err := svc.SubmitGuestOrder(ctx, tok, guestorder.SubmitGuestOrderInput{
			ClientRequestID: "pre-1",
			Items: []guestorder.SubmitGuestOrderItemInput{
				{MenuItemID: cat.directItemID, Quantity: 1},
			},
		})
		require.ErrorIs(t, err, guestorder.ErrFeatureDisabled)

		setGuestFeature(t, true)
		_, _, err = svc.SubmitGuestOrder(ctx, tok, guestorder.SubmitGuestOrderInput{
			ClientRequestID: "pre-2",
			Items: []guestorder.SubmitGuestOrderItemInput{
				{MenuItemID: cat.directItemID, Quantity: 1},
			},
		})
		require.ErrorIs(t, err, guestorder.ErrShiftClosed)
	})

	setGuestFeature(t, true)
	shiftID := fixtures.OpenShift(t, q, actor.StaffID)
	t.Cleanup(func() {
		_, _ = guestorderTestDB.ExecContext(ctx, `UPDATE sales_shifts SET state = 'CLOSED' WHERE id = $1`, shiftID)
	})

	t.Run("validation errors", func(t *testing.T) {
		// Empty items.
		_, _, err := svc.SubmitGuestOrder(ctx, tok, guestorder.SubmitGuestOrderInput{
			ClientRequestID: "val-empty",
			Items:           nil,
		})
		require.ErrorIs(t, err, guestorder.ErrEmptyItems)

		// > 30 units.
		_, _, err = svc.SubmitGuestOrder(ctx, tok, guestorder.SubmitGuestOrderInput{
			ClientRequestID: "val-many",
			Items: []guestorder.SubmitGuestOrderItemInput{
				{MenuItemID: cat.directItemID, Quantity: 20},
				{MenuItemID: cat.directItemID, Quantity: 11},
			},
		})
		require.ErrorIs(t, err, guestorder.ErrTooManyItems)

		// Unavailable item.
		_, _, err = svc.SubmitGuestOrder(ctx, tok, guestorder.SubmitGuestOrderInput{
			ClientRequestID: "val-unavail",
			Items: []guestorder.SubmitGuestOrderItemInput{
				{MenuItemID: cat.unavailItemID, Quantity: 1},
			},
		})
		require.ErrorIs(t, err, guestorder.ErrItemUnavailable)

		sizedItem, err := q.GetMenuItemByID(ctx, cat.sizedItemID)
		require.NoError(t, err)
		directItem, err := q.GetMenuItemByID(ctx, cat.directItemID)
		require.NoError(t, err)
		reqGrp, err := q.GetModifierGroupByID(ctx, cat.reqGroupID)
		require.NoError(t, err)

		// Missing required Size on sized item.
		_, _, err = svc.SubmitGuestOrder(ctx, tok, guestorder.SubmitGuestOrderInput{
			ClientRequestID: "val-no-size",
			Items: []guestorder.SubmitGuestOrderItemInput{
				{
					MenuItemID:        cat.sizedItemID,
					ModifierOptionIDs: []uuid.UUID{cat.reqOptLessIceID},
					Quantity:          1,
				},
			},
		})
		require.ErrorIs(t, err, guestorder.ErrInvalidSelection)
		require.EqualError(t, err, guestorder.ErrInvalidSelection.Error()+": "+sizedItem.Name+" requires a size")

		// Unavailable Size.
		_, _, err = svc.SubmitGuestOrder(ctx, tok, guestorder.SubmitGuestOrderInput{
			ClientRequestID: "val-unavail-size",
			Items: []guestorder.SubmitGuestOrderItemInput{
				{
					MenuItemID:        cat.sizedItemID,
					SizeID:            &cat.sizeLIDUnavail,
					ModifierOptionIDs: []uuid.UUID{cat.reqOptLessIceID},
					Quantity:          1,
				},
			},
		})
		require.ErrorIs(t, err, guestorder.ErrItemUnavailable)

		// Direct-priced item supplied with a Size.
		_, _, err = svc.SubmitGuestOrder(ctx, tok, guestorder.SubmitGuestOrderInput{
			ClientRequestID: "val-direct-size",
			Items: []guestorder.SubmitGuestOrderItemInput{
				{MenuItemID: cat.directItemID, SizeID: &cat.sizeMID, Quantity: 1},
			},
		})
		require.ErrorIs(t, err, guestorder.ErrInvalidSelection)

		// Direct-priced item supplied with an unknown Size id.
		unknownSizeID := uuid.New()
		_, _, err = svc.SubmitGuestOrder(ctx, tok, guestorder.SubmitGuestOrderInput{
			ClientRequestID: "val-direct-unknown-size",
			Items: []guestorder.SubmitGuestOrderItemInput{
				{MenuItemID: cat.directItemID, SizeID: &unknownSizeID, Quantity: 1},
			},
		})
		require.ErrorIs(t, err, guestorder.ErrInvalidSelection)
		require.EqualError(t, err, guestorder.ErrInvalidSelection.Error()+": "+directItem.Name+" does not accept a size")

		// Missing required Modifier Group.
		_, _, err = svc.SubmitGuestOrder(ctx, tok, guestorder.SubmitGuestOrderInput{
			ClientRequestID: "val-no-req-mod",
			Items: []guestorder.SubmitGuestOrderItemInput{
				{MenuItemID: cat.sizedItemID, SizeID: &cat.sizeMID, Quantity: 1},
			},
		})
		require.ErrorIs(t, err, guestorder.ErrInvalidSelection)

		// Exceeding max selections (max 1 on reqGroup).
		_, _, err = svc.SubmitGuestOrder(ctx, tok, guestorder.SubmitGuestOrderInput{
			ClientRequestID: "val-max-mod",
			Items: []guestorder.SubmitGuestOrderItemInput{
				{
					MenuItemID:        cat.sizedItemID,
					SizeID:            &cat.sizeMID,
					ModifierOptionIDs: []uuid.UUID{cat.reqOptLessIceID, cat.reqOptNormalID},
					Quantity:          1,
				},
			},
		})
		require.ErrorIs(t, err, guestorder.ErrInvalidSelection)
		require.EqualError(t, err, guestorder.ErrInvalidSelection.Error()+": modifier group "+reqGrp.Name+" requires 1..1 selections on "+sizedItem.Name+" (got 2)")

		// Excluded modifier option on directItem.
		_, _, err = svc.SubmitGuestOrder(ctx, tok, guestorder.SubmitGuestOrderInput{
			ClientRequestID: "val-excl-mod",
			Items: []guestorder.SubmitGuestOrderItemInput{
				{
					MenuItemID:        cat.directItemID,
					ModifierOptionIDs: []uuid.UUID{cat.excludedOptionID},
					Quantity:          1,
				},
			},
		})
		require.ErrorIs(t, err, guestorder.ErrInvalidSelection)

		// Unavailable modifier option.
		_, _, err = svc.SubmitGuestOrder(ctx, tok, guestorder.SubmitGuestOrderInput{
			ClientRequestID: "val-unavail-mod",
			Items: []guestorder.SubmitGuestOrderItemInput{
				{
					MenuItemID:        cat.sizedItemID,
					SizeID:            &cat.sizeMID,
					ModifierOptionIDs: []uuid.UUID{cat.reqOptUnavailID},
					Quantity:          1,
				},
			},
		})
		require.ErrorIs(t, err, guestorder.ErrItemUnavailable)
	})

	t.Run("multi-round submit, idempotent replay, and 5-pending cap", func(t *testing.T) {
		// Round 1: sized item (42,000) + Salted Cream (+10,000) x 2 = 104,000 VND.
		status1, req1, err := svc.SubmitGuestOrder(ctx, tok, guestorder.SubmitGuestOrderInput{
			ClientRequestID: "round-1",
			Items: []guestorder.SubmitGuestOrderItemInput{
				{
					MenuItemID:        cat.sizedItemID,
					SizeID:            &cat.sizeMID,
					ModifierOptionIDs: []uuid.UUID{cat.reqOptLessIceID, cat.optToppingID},
					Quantity:          2,
					PreparationNote:   "  it da  ",
				},
			},
		})
		require.NoError(t, err)
		require.Equal(t, http.StatusCreated, status1)
		require.Equal(t, tbl.ID, req1.TableID)
		require.Equal(t, guestorder.StatePending, req1.State)
		require.Equal(t, int64(104000), req1.EstimatedTotalVND)
		require.Len(t, req1.Items, 1)
		require.Equal(t, int64(52000), req1.Items[0].UnitPriceVND)
		require.Equal(t, int64(104000), req1.Items[0].LineTotalVND)
		require.Equal(t, "it da", req1.Items[0].PreparationNote)
		require.Len(t, req1.Items[0].Modifiers, 2)

		// Idempotent replay of Round 1 returns 200 without duplicating.
		statusReplay, replay, err := svc.SubmitGuestOrder(ctx, tok, guestorder.SubmitGuestOrderInput{
			ClientRequestID: "round-1",
			Items: []guestorder.SubmitGuestOrderItemInput{
				{MenuItemID: cat.directItemID, Quantity: 1},
			},
		})
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, statusReplay)
		require.Equal(t, req1.ID, replay.ID)
		require.Equal(t, int64(104000), replay.EstimatedTotalVND)

		// Rounds 2..5 succeed concurrently/consecutively.
		for round := 2; round <= 5; round++ {
			st, r, err := svc.SubmitGuestOrder(ctx, tok, guestorder.SubmitGuestOrderInput{
				ClientRequestID: "round-" + string(rune('0'+round)),
				Items: []guestorder.SubmitGuestOrderItemInput{
					{MenuItemID: cat.directItemID, Quantity: 1},
				},
			})
			require.NoError(t, err)
			require.Equal(t, http.StatusCreated, st)
			require.Equal(t, int64(35000), r.EstimatedTotalVND)
		}

		// Replaying Round 5 at cap still returns 200.
		stReplay5, _, err := svc.SubmitGuestOrder(ctx, tok, guestorder.SubmitGuestOrderInput{
			ClientRequestID: "round-5",
			Items: []guestorder.SubmitGuestOrderItemInput{
				{MenuItemID: cat.directItemID, Quantity: 1},
			},
		})
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, stReplay5)

		// 6th distinct PENDING round hits cap.
		_, _, err = svc.SubmitGuestOrder(ctx, tok, guestorder.SubmitGuestOrderInput{
			ClientRequestID: "round-6",
			Items: []guestorder.SubmitGuestOrderItemInput{
				{MenuItemID: cat.directItemID, Quantity: 1},
			},
		})
		require.ErrorIs(t, err, guestorder.ErrTooManyPendingRequests)
	})
}

func TestRequestGuestBillAndSessionClosedHook(t *testing.T) {
	ctx := context.Background()
	q := sqlc.New(guestorderTestDB)
	svc := guestorder.NewGuestService(guestorderTestDB, q, nil)

	actor := fixtures.Actor(t, q, auth.RoleCashier)
	tbl, tok := createTableWithToken(t, q, "Bill Table "+uuid.NewString()[:6])

	setGuestFeature(t, false)
	_, err := svc.RequestGuestBill(ctx, tok)
	require.ErrorIs(t, err, guestorder.ErrFeatureDisabled)

	setGuestFeature(t, true)
	bill1, err := svc.RequestGuestBill(ctx, tok)
	require.NoError(t, err)
	require.Equal(t, guestorder.BillStateOpen, bill1.State)

	// Idempotent repeat returns the same OPEN bill request.
	bill2, err := svc.RequestGuestBill(ctx, tok)
	require.NoError(t, err)
	require.Equal(t, bill1.ID, bill2.ID)
	require.Equal(t, bill1.CreatedAt, bill2.CreatedAt)

	// Test Subscribe(bus): closing one of two active sessions keeps bill OPEN;
	// closing the last active session acknowledges it automatically.
	shiftID := fixtures.OpenShift(t, q, actor.StaffID)
	t.Cleanup(func() {
		_, _ = guestorderTestDB.ExecContext(ctx, `UPDATE sales_shifts SET state = 'CLOSED' WHERE id = $1`, shiftID)
	})

	var sess1ID, sess2ID uuid.UUID
	require.NoError(t, guestorderTestDB.QueryRowContext(ctx, `
		INSERT INTO service_sessions (service_number, sequence, service_mode, state, created_by_staff_identity_id, sales_shift_id)
		VALUES ('GB0001', 1, 'DINE_IN', 'ACTIVE', $1, $2) RETURNING id`, actor.StaffID, shiftID).Scan(&sess1ID))
	require.NoError(t, guestorderTestDB.QueryRowContext(ctx, `
		INSERT INTO service_sessions (service_number, sequence, service_mode, state, created_by_staff_identity_id, sales_shift_id)
		VALUES ('GB0002', 2, 'DINE_IN', 'ACTIVE', $1, $2) RETURNING id`, actor.StaffID, shiftID).Scan(&sess2ID))
	t.Cleanup(func() {
		_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM table_assignments WHERE service_session_id IN ($1, $2)`, sess1ID, sess2ID)
		_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM service_sessions WHERE id IN ($1, $2)`, sess1ID, sess2ID)
	})

	_, err = guestorderTestDB.ExecContext(ctx, `
		INSERT INTO table_assignments (table_id, service_session_id, assigned_by_staff_identity_id, sequence)
		VALUES ($1, $2, $3, 1), ($1, $4, $3, 2)`, tbl.ID, sess1ID, actor.StaffID, sess2ID)
	require.NoError(t, err)

	bus := hooks.New()
	guestorder.Subscribe(bus)

	// Close sess1 while sess2 remains ACTIVE.
	_, err = guestorderTestDB.ExecContext(ctx, `
		UPDATE table_assignments SET released_at = now(), released_by_staff_identity_id = $2 WHERE service_session_id = $1`,
		sess1ID, actor.StaffID)
	require.NoError(t, err)
	_, err = guestorderTestDB.ExecContext(ctx, `UPDATE service_sessions SET state = 'CLOSED' WHERE id = $1`, sess1ID)
	require.NoError(t, err)
	require.NoError(t, bus.PublishServiceSessionClosed(ctx, q, hooks.ServiceSessionClosed{
		ServiceSessionID: sess1ID,
		TableIDs:         []uuid.UUID{tbl.ID},
	}))

	stillOpen, err := q.GetOpenGuestBillRequestForTable(ctx, tbl.ID)
	require.NoError(t, err)
	require.Equal(t, bill1.ID, stillOpen.ID, "bill request must stay OPEN while another active session remains")

	// Close sess2 (last active session on table) -> bill request auto-acknowledged.
	_, err = guestorderTestDB.ExecContext(ctx, `
		UPDATE table_assignments SET released_at = now(), released_by_staff_identity_id = $2 WHERE service_session_id = $1`,
		sess2ID, actor.StaffID)
	require.NoError(t, err)
	_, err = guestorderTestDB.ExecContext(ctx, `UPDATE service_sessions SET state = 'CLOSED' WHERE id = $1`, sess2ID)
	require.NoError(t, err)
	require.NoError(t, bus.PublishServiceSessionClosed(ctx, q, hooks.ServiceSessionClosed{
		ServiceSessionID: sess2ID,
		TableIDs:         []uuid.UUID{tbl.ID},
	}))

	_, err = q.GetOpenGuestBillRequestForTable(ctx, tbl.ID)
	require.ErrorIs(t, err, sql.ErrNoRows, "bill request must be ACKNOWLEDGED once last active session closes")
}

func TestRequestGuestBillConcurrentAcknowledgeNoError(t *testing.T) {
	ctx := context.Background()
	q := sqlc.New(guestorderTestDB)
	svc := guestorder.NewGuestService(guestorderTestDB, q, nil)

	tbl, tok := createTableWithToken(t, q, "Concurrent Bill "+uuid.NewString()[:6])
	setGuestFeature(t, true)

	// Seed an initial OPEN bill request so callers immediately collide with
	// ON CONFLICT DO NOTHING while staff concurrently acknowledges it.
	_, err := svc.RequestGuestBill(ctx, tok)
	require.NoError(t, err)

	const (
		guestWorkers = 4
		guestCalls   = 15
		ackWorkers   = 2
		ackCalls     = 30
	)

	start := make(chan struct{})
	var ready sync.WaitGroup
	var done sync.WaitGroup
	errCh := make(chan error, guestWorkers*guestCalls+ackWorkers*ackCalls)

	ready.Add(guestWorkers + ackWorkers)
	done.Add(guestWorkers + ackWorkers)

	for range guestWorkers {
		go func() {
			defer done.Done()
			ready.Done()
			<-start
			for range guestCalls {
				resp, callErr := svc.RequestGuestBill(ctx, tok)
				if callErr != nil {
					errCh <- callErr
					return
				}
				if resp.ID == uuid.Nil || resp.State != guestorder.BillStateOpen {
					errCh <- sql.ErrNoRows
					return
				}
			}
		}()
	}

	for range ackWorkers {
		go func() {
			defer done.Done()
			ready.Done()
			<-start
			for range ackCalls {
				if ackErr := q.AcknowledgeOpenBillRequestsForTable(ctx, tbl.ID); ackErr != nil {
					errCh <- ackErr
					return
				}
			}
		}()
	}

	ready.Wait()
	close(start)
	done.Wait()
	close(errCh)

	for workerErr := range errCh {
		require.NoError(t, workerErr, "RequestGuestBill must not fail under concurrent conflict + acknowledge")
	}

	// Follow-up bill request still succeeds cleanly after concurrency churn.
	finalBill, err := svc.RequestGuestBill(ctx, tok)
	require.NoError(t, err)
	require.Equal(t, guestorder.BillStateOpen, finalBill.State)
}

func TestGuestTableStatusPrivacyAndVietQR(t *testing.T) {
	ctx := context.Background()
	q := sqlc.New(guestorderTestDB)
	svc := guestorder.NewGuestService(guestorderTestDB, q, func(bin string) string {
		if bin == "970416" {
			return "ACB"
		}
		return ""
	})

	actor := fixtures.Actor(t, q, auth.RoleCashier)
	tbl, tok := createTableWithToken(t, q, "Status Table "+uuid.NewString()[:6])
	cat := seedTestCatalog(t, q)

	setGuestFeature(t, true)
	shiftID := fixtures.OpenShift(t, q, actor.StaffID)
	t.Cleanup(func() {
		_, _ = guestorderTestDB.ExecContext(ctx, `UPDATE sales_shifts SET state = 'CLOSED' WHERE id = $1`, shiftID)
		_, _ = guestorderTestDB.ExecContext(ctx, `
			UPDATE store_profile
			SET vietqr_bank_bin = NULL, vietqr_account_number = NULL, vietqr_account_name = NULL
			WHERE id = 1`)
	})

	// 1. Seed a CLOSED session on this table (previous customer) to verify ZERO leakage.
	var closedSessID uuid.UUID
	require.NoError(t, guestorderTestDB.QueryRowContext(ctx, `
		INSERT INTO service_sessions (service_number, sequence, service_mode, state, created_by_staff_identity_id, sales_shift_id, created_at)
		VALUES ('CL0001', 10, 'DINE_IN', 'CLOSED', $1, $2, now() - interval '20 minutes') RETURNING id`,
		actor.StaffID, shiftID).Scan(&closedSessID))
	_, err := guestorderTestDB.ExecContext(ctx, `
		INSERT INTO table_assignments (table_id, service_session_id, assigned_by_staff_identity_id, sequence, released_at, released_by_staff_identity_id)
		VALUES ($1, $2, $3, 1, now() - interval '15 minutes', $3)`, tbl.ID, closedSessID, actor.StaffID)
	require.NoError(t, err)
	var closedCheckID uuid.UUID
	require.NoError(t, guestorderTestDB.QueryRowContext(ctx, `
		INSERT INTO checks (service_session_id, state, charge_vnd) VALUES ($1, 'OPEN', 99000) RETURNING id`,
		closedSessID).Scan(&closedCheckID))

	// 2. Seed an ACTIVE session with 1 submitted Order, 1 committed item (qty 2), 4 units (QUEUED, READY, CANCELLED, WASTED), and 1 OPEN Check.
	var activeSessID uuid.UUID
	require.NoError(t, guestorderTestDB.QueryRowContext(ctx, `
		INSERT INTO service_sessions (service_number, sequence, service_mode, state, created_by_staff_identity_id, sales_shift_id, created_at)
		VALUES ('AC0002', 11, 'DINE_IN', 'ACTIVE', $1, $2, now() - interval '5 minutes') RETURNING id`,
		actor.StaffID, shiftID).Scan(&activeSessID))
	_, err = guestorderTestDB.ExecContext(ctx, `
		INSERT INTO table_assignments (table_id, service_session_id, assigned_by_staff_identity_id, sequence)
		VALUES ($1, $2, $3, 1)`, tbl.ID, activeSessID, actor.StaffID)
	require.NoError(t, err)

	var draftID, draftItemID, committedItemID, orderID, orderItemID, activeCheckID uuid.UUID
	var transferRef string
	require.NoError(t, guestorderTestDB.QueryRowContext(ctx, `
		INSERT INTO order_drafts (service_session_id, state) VALUES ($1, 'COMMITTED') RETURNING id`, activeSessID).Scan(&draftID))
	require.NoError(t, guestorderTestDB.QueryRowContext(ctx, `
		INSERT INTO order_draft_items (order_draft_id, menu_item_id, quantity, modifier_key)
		VALUES ($1, $2, 2, '') RETURNING id`, draftID, cat.directItemID).Scan(&draftItemID))
	require.NoError(t, guestorderTestDB.QueryRowContext(ctx, `
		INSERT INTO committed_items (order_draft_id, source_draft_item_id, menu_item_id, category_name, item_name, quantity, unit_price_vnd, total_vnd, preparation_note)
		VALUES ($1, $2, $3, 'Coffee', 'Espresso', 2, 35000, 70000, 'no sugar') RETURNING id`,
		draftID, draftItemID, cat.directItemID).Scan(&committedItemID))
	require.NoError(t, guestorderTestDB.QueryRowContext(ctx, `
		INSERT INTO checks (service_session_id, state, charge_vnd) VALUES ($1, 'OPEN', 70000) RETURNING id, transfer_reference`,
		activeSessID).Scan(&activeCheckID, &transferRef))
	_, err = guestorderTestDB.ExecContext(ctx, `
		INSERT INTO charge_allocations (committed_item_id, check_id, quantity) VALUES ($1, $2, 2)`,
		committedItemID, activeCheckID)
	require.NoError(t, err)
	require.NoError(t, guestorderTestDB.QueryRowContext(ctx, `
		INSERT INTO orders (service_session_id, order_draft_id, submitted_by_staff_identity_id, submitted_staff_access_session_id)
		VALUES ($1, $2, $3, $4) RETURNING id`,
		activeSessID, draftID, actor.StaffID, actor.SessionID).Scan(&orderID))
	require.NoError(t, guestorderTestDB.QueryRowContext(ctx, `
		INSERT INTO order_items (order_id, committed_item_id) VALUES ($1, $2) RETURNING id`,
		orderID, committedItemID).Scan(&orderItemID))

	// Insert 4 preparation units: QUEUED, READY, CANCELLED, WASTED.
	_, err = guestorderTestDB.ExecContext(ctx, `
		INSERT INTO preparation_units (order_item_id, unit_number, state, service_number, category_name, item_name)
		VALUES
		  ($1, 1, 'QUEUED', 'AC0002', 'Coffee', 'Espresso'),
		  ($1, 2, 'READY', 'AC0002', 'Coffee', 'Espresso'),
		  ($1, 3, 'CANCELLED', 'AC0002', 'Coffee', 'Espresso'),
		  ($1, 4, 'WASTED', 'AC0002', 'Coffee', 'Espresso')`, orderItemID)
	require.NoError(t, err)

	// Record a partial payment of 20,000 VND + a voided payment of 15,000 VND (should not reduce unpaid balance).
	var paidID, voidedPayID uuid.UUID
	require.NoError(t, guestorderTestDB.QueryRowContext(ctx, `
		INSERT INTO payments (check_id, sales_shift_id, actor_staff_identity_id, staff_access_session_id, applied_amount_vnd, method, cash_tendered_vnd, change_due_vnd)
		VALUES ($1, $2, $3, $4, 20000, 'CASH', 20000, 0) RETURNING id`,
		activeCheckID, shiftID, actor.StaffID, actor.SessionID).Scan(&paidID))
	require.NoError(t, guestorderTestDB.QueryRowContext(ctx, `
		INSERT INTO payments (check_id, sales_shift_id, actor_staff_identity_id, staff_access_session_id, applied_amount_vnd, method, cash_tendered_vnd, change_due_vnd)
		VALUES ($1, $2, $3, $4, 15000, 'CASH', 15000, 0) RETURNING id`,
		activeCheckID, shiftID, actor.StaffID, actor.SessionID).Scan(&voidedPayID))
	_, err = guestorderTestDB.ExecContext(ctx, `
		INSERT INTO payment_voids (payment_id, sales_shift_id, amount_vnd, reason, actor_staff_identity_id, staff_access_session_id, approved_by_staff_identity_id)
		VALUES ($1, $2, 15000, 'WRONG_AMOUNT', $3, $4, $3)`,
		voidedPayID, shiftID, actor.StaffID, actor.SessionID)
	require.NoError(t, err)

	t.Cleanup(func() {
		_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM payment_voids WHERE payment_id IN ($1, $2)`, paidID, voidedPayID)
		_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM payments WHERE check_id = $1`, activeCheckID)
		_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM preparation_units WHERE order_item_id = $1`, orderItemID)
		_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM order_items WHERE order_id = $1`, orderID)
		_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM orders WHERE id = $1`, orderID)
		_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM charge_allocations WHERE check_id = $1`, activeCheckID)
		_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM committed_items WHERE id = $1`, committedItemID)
		_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM order_draft_items WHERE id = $1`, draftItemID)
		_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM order_drafts WHERE id = $1`, draftID)
		_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM checks WHERE service_session_id IN ($1, $2)`, activeSessID, closedSessID)
		_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM table_assignments WHERE service_session_id IN ($1, $2)`, activeSessID, closedSessID)
		_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM service_sessions WHERE id IN ($1, $2)`, activeSessID, closedSessID)
	})

	// 3. Submit 2 PENDING rounds + 1 recent REJECTED round + 1 pre-session REJECTED round + 1 OPEN bill request.
	_, _, err = svc.SubmitGuestOrder(ctx, tok, guestorder.SubmitGuestOrderInput{
		ClientRequestID: "st-r1",
		Items:           []guestorder.SubmitGuestOrderItemInput{{MenuItemID: cat.directItemID, Quantity: 1}},
	})
	require.NoError(t, err)
	_, _, err = svc.SubmitGuestOrder(ctx, tok, guestorder.SubmitGuestOrderInput{
		ClientRequestID: "st-r2",
		Items:           []guestorder.SubmitGuestOrderItemInput{{MenuItemID: cat.directItemID, Quantity: 1}},
	})
	require.NoError(t, err)

	recentRejID := uuid.New()
	_, err = guestorderTestDB.ExecContext(ctx, `
		INSERT INTO guest_order_requests (id, table_id, client_request_id, state, estimated_total_vnd, resolved_at, resolved_by_staff_id, rejection_reason_code, rejection_note)
		VALUES ($1, $2, 'rej-recent', 'REJECTED', 35000, now() - interval '1 minute', $3, 'ITEM_UNAVAILABLE', 'Het sua')`,
		recentRejID, tbl.ID, actor.StaffID)
	require.NoError(t, err)

	// Rejected before activeSessID opened (10 min ago vs session 5 min ago) -> must NOT bleed in.
	_, err = guestorderTestDB.ExecContext(ctx, `
		INSERT INTO guest_order_requests (id, table_id, client_request_id, state, estimated_total_vnd, resolved_at, resolved_by_staff_id, rejection_reason_code)
		VALUES ($1, $2, 'rej-prev-group', 'REJECTED', 35000, now() - interval '10 minutes', $3, 'GUEST_CHANGED_MIND')`,
		uuid.New(), tbl.ID, actor.StaffID)
	require.NoError(t, err)

	_, err = svc.RequestGuestBill(ctx, tok)
	require.NoError(t, err)

	// 4. Before VietQR is configured on store_profile: vietqr must be nil.
	status, err := svc.GetGuestTableStatus(ctx, tok)
	require.NoError(t, err)
	require.Equal(t, tbl.Name, status.TableName)
	require.True(t, status.FeatureEnabled)
	require.Len(t, status.PendingRequests, 2)
	require.Len(t, status.RecentRejectedRequests, 1)
	require.Equal(t, recentRejID, status.RecentRejectedRequests[0].ID)
	require.NotNil(t, status.RecentRejectedRequests[0].RejectionReasonCode)
	require.Equal(t, "ITEM_UNAVAILABLE", *status.RecentRejectedRequests[0].RejectionReasonCode)
	require.True(t, status.BillRequest.Open)
	require.NotNil(t, status.BillRequest.CreatedAt)

	// Strictly ACTIVE session only (closed session CL0001 completely omitted).
	require.Len(t, status.ActiveSessions, 1)
	require.Equal(t, activeSessID, status.ActiveSessions[0].ID)
	require.Equal(t, "AC0002", status.ActiveSessions[0].ServiceNumber)
	require.Len(t, status.ActiveSessions[0].Orders, 1)
	require.Len(t, status.ActiveSessions[0].Orders[0].Items, 1)
	item := status.ActiveSessions[0].Orders[0].Items[0]
	require.Equal(t, "Espresso", item.ItemName)
	require.Len(t, item.Units, 2, "CANCELLED and WASTED units must be excluded")
	require.Equal(t, "QUEUED", item.Units[0].Status)
	require.Equal(t, "READY", item.Units[1].Status)

	// Totals: confirmed 70,000, pending 70,000 (2 x 35,000), paid 20,000 (voided 15,000 excluded), unpaid 50,000.
	require.Equal(t, int64(70000), status.Totals.ConfirmedTotalVND)
	require.Equal(t, int64(70000), status.Totals.PendingTotalVND)
	require.Equal(t, int64(20000), status.Totals.PaidVND)
	require.Equal(t, int64(50000), status.Totals.UnpaidBalanceVND)
	require.Nil(t, status.VietQR, "vietqr must be nil when store_profile has no beneficiary")

	// 5. Configure VietQR beneficiary -> vietqr populated with single unsettled check's ref and 50,000 unpaid balance.
	_, err = guestorderTestDB.ExecContext(ctx, `
		UPDATE store_profile
		SET vietqr_bank_bin = '970416',
		    vietqr_account_number = '123456789',
		    vietqr_account_name = 'THE MAY COFFEE'
		WHERE id = 1`)
	require.NoError(t, err)

	statusWithQR, err := svc.GetGuestTableStatus(ctx, tok)
	require.NoError(t, err)
	require.NotNil(t, statusWithQR.VietQR)
	require.Equal(t, "970416", statusWithQR.VietQR.BankBIN)
	require.Equal(t, "ACB", statusWithQR.VietQR.BankShortName)
	require.Equal(t, "123456789", statusWithQR.VietQR.AccountNumber)
	require.Equal(t, "THE MAY COFFEE", statusWithQR.VietQR.AccountName)
	require.Equal(t, transferRef, statusWithQR.VietQR.TransferReference)
	require.Equal(t, int64(50000), statusWithQR.VietQR.AmountVND)

	// 6. Adding a second unsettled OPEN check makes VietQR ambiguous -> must be nil.
	var secondCheckID uuid.UUID
	require.NoError(t, guestorderTestDB.QueryRowContext(ctx, `
		INSERT INTO checks (service_session_id, state, charge_vnd) VALUES ($1, 'OPEN', 30000) RETURNING id`,
		activeSessID).Scan(&secondCheckID))
	statusAmbiguousQR, err := svc.GetGuestTableStatus(ctx, tok)
	require.NoError(t, err)
	require.Nil(t, statusAmbiguousQR.VietQR, "vietqr must be nil when multiple unsettled checks exist")
}

func TestRetiredRequiredModifierGroupMarksItemUnavailable(t *testing.T) {
	ctx := context.Background()
	q := sqlc.New(guestorderTestDB)
	svc := guestorder.NewGuestService(guestorderTestDB, q, nil)

	actor := fixtures.Actor(t, q, auth.RoleManager)
	_, tok := createTableWithToken(t, q, "Retired Group Table "+uuid.NewString()[:6])
	setGuestFeature(t, true)
	shiftID := fixtures.OpenShift(t, q, actor.StaffID)
	t.Cleanup(func() {
		_, _ = guestorderTestDB.ExecContext(ctx, `UPDATE sales_shifts SET state = 'CLOSED' WHERE id = $1`, shiftID)
	})

	suffix := uuid.NewString()[:8]
	cat, err := q.CreateMenuCategory(ctx, sqlc.CreateMenuCategoryParams{
		Name:           "Tea " + suffix,
		NormalizedName: "tea " + suffix,
	})
	require.NoError(t, err)

	reqGrp, err := q.CreateModifierGroup(ctx, sqlc.CreateModifierGroupParams{
		Name:           "Milk Base " + suffix,
		NormalizedName: "milk base " + suffix,
		MinSelections:  1,
		MaxSelections:  1,
	})
	require.NoError(t, err)

	reqOpt, err := q.CreateModifierOption(ctx, sqlc.CreateModifierOptionParams{
		ModifierGroupID: reqGrp.ID,
		Name:            "Oat Milk",
		NormalizedName:  "oat milk " + suffix,
		SurchargeVnd:    5000,
		Available:       true,
	})
	require.NoError(t, err)

	item, err := q.CreateMenuItem(ctx, sqlc.CreateMenuItemParams{
		CategoryID:     cat.ID,
		Name:           "Matcha Latte " + suffix,
		NormalizedName: "matcha latte " + suffix,
		PriceVnd:       sql.NullInt64{Int64: 48000, Valid: true},
		Available:      true,
	})
	require.NoError(t, err)

	require.NoError(t, q.CreateItemModifierGroup(ctx, sqlc.CreateItemModifierGroupParams{
		MenuItemID:      item.ID,
		ModifierGroupID: reqGrp.ID,
	}))

	// Retire the required modifier group.
	_, err = q.RetireModifierGroup(ctx, sqlc.RetireModifierGroupParams{
		ID:               reqGrp.ID,
		RetiredAt:        sql.NullTime{Time: time.Now(), Valid: true},
		RetirementReason: sql.NullString{String: "NO_LONGER_OFFERED", Valid: true},
	})
	require.NoError(t, err)

	t.Cleanup(func() {
		_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM item_modifier_groups WHERE menu_item_id = $1`, item.ID)
		_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM modifier_options WHERE id = $1`, reqOpt.ID)
		_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM modifier_groups WHERE id = $1`, reqGrp.ID)
		_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM menu_items WHERE id = $1`, item.ID)
		_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM menu_categories WHERE id = $1`, cat.ID)
	})

	// Menu must mark the item available: false and omit the retired group.
	menu, err := svc.GetGuestMenu(ctx, tok)
	require.NoError(t, err)

	var found *guestorder.GuestMenuItemResponse
	for i := range menu.Categories {
		if menu.Categories[i].ID == cat.ID {
			for j := range menu.Categories[i].Items {
				if menu.Categories[i].Items[j].ID == item.ID {
					found = &menu.Categories[i].Items[j]
					break
				}
			}
		}
	}
	require.NotNil(t, found, "item with retired required group must still be listed")
	require.False(t, found.Available, "item with retired required modifier group must be marked available: false")
	require.Empty(t, found.ModifierGroups, "retired modifier group must not be projected")

	// Submitting the item must fail with ErrItemUnavailable consistently.
	_, _, err = svc.SubmitGuestOrder(ctx, tok, guestorder.SubmitGuestOrderInput{
		ClientRequestID: "retired-req-group-submit",
		Items: []guestorder.SubmitGuestOrderItemInput{
			{MenuItemID: item.ID, Quantity: 1},
		},
	})
	require.ErrorIs(t, err, guestorder.ErrItemUnavailable)
}

func TestGuestMenuListsSoldOutButOmitsUnsellableItems(t *testing.T) {
	ctx := context.Background()
	q := sqlc.New(guestorderTestDB)
	svc := guestorder.NewGuestService(guestorderTestDB, q, nil)

	_, tok := createTableWithToken(t, q, "Guest Menu Filter Table "+uuid.NewString()[:6])
	setGuestFeature(t, true)

	suffix := uuid.NewString()[:8]
	activeCat, err := q.CreateMenuCategory(ctx, sqlc.CreateMenuCategoryParams{
		Name:           "Active Cat " + suffix,
		NormalizedName: "active cat " + suffix,
	})
	require.NoError(t, err)

	retiredCat, err := q.CreateMenuCategory(ctx, sqlc.CreateMenuCategoryParams{
		Name:           "Retired Cat " + suffix,
		NormalizedName: "retired cat " + suffix,
	})
	require.NoError(t, err)
	_, err = q.RetireMenuCategory(ctx, sqlc.RetireMenuCategoryParams{
		ID:               retiredCat.ID,
		RetiredAt:        sql.NullTime{Time: time.Now(), Valid: true},
		RetirementReason: sql.NullString{String: "NO_LONGER_OFFERED", Valid: true},
	})
	require.NoError(t, err)

	soldOutSizedItem, err := q.CreateMenuItem(ctx, sqlc.CreateMenuItemParams{
		CategoryID:     activeCat.ID,
		Name:           "Sold Out Sized " + suffix,
		NormalizedName: "sold out sized " + suffix,
		Available:      true,
	})
	require.NoError(t, err)
	unavailSize, err := q.CreateMenuItemSize(ctx, sqlc.CreateMenuItemSizeParams{
		MenuItemID:     soldOutSizedItem.ID,
		Name:           "M",
		NormalizedName: "m " + suffix,
		PriceVnd:       30000,
		Available:      false,
	})
	require.NoError(t, err)

	retiredSizeItem, err := q.CreateMenuItem(ctx, sqlc.CreateMenuItemParams{
		CategoryID:     activeCat.ID,
		Name:           "Retired Size Only " + suffix,
		NormalizedName: "retired size only " + suffix,
		Available:      true,
	})
	require.NoError(t, err)
	retiredSize, err := q.CreateMenuItemSize(ctx, sqlc.CreateMenuItemSizeParams{
		MenuItemID:     retiredSizeItem.ID,
		Name:           "L",
		NormalizedName: "l " + suffix,
		PriceVnd:       35000,
		Available:      true,
	})
	require.NoError(t, err)
	_, err = q.RetireMenuItemSize(ctx, sqlc.RetireMenuItemSizeParams{
		ID:               retiredSize.ID,
		RetiredAt:        sql.NullTime{Time: time.Now(), Valid: true},
		RetirementReason: sql.NullString{String: "NO_LONGER_OFFERED", Valid: true},
	})
	require.NoError(t, err)

	retiredCatItem, err := q.CreateMenuItem(ctx, sqlc.CreateMenuItemParams{
		CategoryID:     retiredCat.ID,
		Name:           "In Retired Cat " + suffix,
		NormalizedName: "in retired cat " + suffix,
		PriceVnd:       sql.NullInt64{Int64: 25000, Valid: true},
		Available:      true,
	})
	require.NoError(t, err)

	t.Cleanup(func() {
		_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM menu_item_sizes WHERE id = ANY($1)`, []uuid.UUID{unavailSize.ID, retiredSize.ID})
		_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM menu_items WHERE id = ANY($1)`, []uuid.UUID{soldOutSizedItem.ID, retiredSizeItem.ID, retiredCatItem.ID})
		_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM menu_categories WHERE id = ANY($1)`, []uuid.UUID{activeCat.ID, retiredCat.ID})
	})

	menu, err := svc.GetGuestMenu(ctx, tok)
	require.NoError(t, err)

	foundItems := make(map[uuid.UUID]guestorder.GuestMenuItemResponse)
	for _, cat := range menu.Categories {
		for _, item := range cat.Items {
			foundItems[item.ID] = item
		}
	}

	soldOut, ok := foundItems[soldOutSizedItem.ID]
	require.True(t, ok, "sized item whose only size is unavailable must still be listed")
	require.False(t, soldOut.Available, "sized item with no available size must be marked unavailable")
	require.Len(t, soldOut.Sizes, 1)
	require.Equal(t, unavailSize.ID, soldOut.Sizes[0].ID)
	require.False(t, soldOut.Sizes[0].Available, "unavailable size must be shown with Available == false")

	_, ok = foundItems[retiredSizeItem.ID]
	require.False(t, ok, "sized item whose only size is retired must be absent")

	_, ok = foundItems[retiredCatItem.ID]
	require.False(t, ok, "item in a retired category must be absent")
}

func TestGuestWritesPublishChanges(t *testing.T) {
	ctx := context.Background()
	q := sqlc.New(guestorderTestDB)
	slices := guestorder.NewSlices(guestorderTestDB, q, nil, nil)
	hub := changes.NewHub()
	slices.SetChanges(hub)

	actor := fixtures.Actor(t, q, auth.RoleCashier)
	_, tok := createTableWithToken(t, q, "Signal Table "+uuid.NewString()[:6])
	cat := seedTestCatalog(t, q)
	shiftID := fixtures.OpenShift(t, q, actor.StaffID)
	t.Cleanup(func() {
		_, _ = guestorderTestDB.ExecContext(ctx, `UPDATE sales_shifts SET state = 'CLOSED' WHERE id = $1`, shiftID)
	})

	published := func(cursor string) []changes.Topic {
		return hub.Wait(ctx, cursor, 50*time.Millisecond).Topics
	}
	cursor := func() string { return hub.Wait(ctx, "", time.Second).Cursor }
	order := guestorder.SubmitGuestOrderInput{
		ClientRequestID: "signal-1",
		Items:           []guestorder.SubmitGuestOrderItemInput{{MenuItemID: cat.directItemID, Quantity: 1}},
	}

	setGuestFeature(t, false)
	before := cursor()
	_, _, err := slices.Guest.SubmitGuestOrder(ctx, tok, order)
	require.ErrorIs(t, err, guestorder.ErrFeatureDisabled)
	require.Empty(t, published(before), "a rejected order publishes nothing")

	setGuestFeature(t, true)
	before = cursor()
	status, created, err := slices.Guest.SubmitGuestOrder(ctx, tok, order)
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, status)
	require.Equal(t, []changes.Topic{changes.TopicGuestOrders}, published(before))

	before = cursor()
	status, _, err = slices.Guest.SubmitGuestOrder(ctx, tok, order)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status)
	require.Empty(t, published(before), "an idempotent replay publishes nothing")

	before = cursor()
	_, err = slices.Guest.RequestGuestBill(ctx, tok)
	require.NoError(t, err)
	require.Equal(t, []changes.Topic{changes.TopicGuestOrders}, published(before))

	before = cursor()
	_, err = slices.Guest.RequestGuestBill(ctx, tok)
	require.NoError(t, err)
	require.Empty(t, published(before), "a repeated bill request publishes nothing")

	// Staff commands run through the slice's runner.
	before = cursor()
	_, _, err = slices.StaffActions.Reject(ctx, actor, created.ID, guestorder.RejectGuestOrderCommand{
		RequestID:  uuid.New(),
		ReasonCode: guestorder.RejectionReasonGuestChangedMind,
	})
	require.NoError(t, err)
	require.Equal(t,
		[]changes.Topic{changes.TopicGuestOrders, changes.TopicPreparation, changes.TopicSales},
		published(before))
}
