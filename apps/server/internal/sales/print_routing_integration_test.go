//go:build integration

package sales_test

import (
	"context"
	"database/sql"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/sales"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func seedPreparationStation(t *testing.T, db *sql.DB, name string, displayOrder int32) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	require.NoError(t, db.QueryRow(`
		INSERT INTO preparation_stations (name, display_order)
		VALUES ($1, $2) RETURNING id`, name, displayOrder).Scan(&id))
	return id
}

func seedMenuCategoryWithRouting(
	t *testing.T,
	db *sql.DB,
	name string,
	stationID *uuid.UUID,
	skipKitchenTicket bool,
	printLabel bool,
) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	require.NoError(t, db.QueryRow(`
		INSERT INTO menu_categories (
			name, normalized_name, preparation_station_id, skip_kitchen_ticket, print_label
		) VALUES ($1, lower($1), $2, $3, $4) RETURNING id`,
		name, stationID, skipKitchenTicket, printLabel).Scan(&id))
	return id
}

func TestCommitAndSubmitSnapshotStationAndPrintRouting(t *testing.T) {
	env := newSalesEnv(t)

	// Seed 3 preparation stations.
	coffeeStationID := seedPreparationStation(t, env.DB, "Quầy Cà phê", 1)
	juiceStationID := seedPreparationStation(t, env.DB, "Quầy Nước ép", 2)
	foodStationID := seedPreparationStation(t, env.DB, "Bếp đồ ăn", 3)

	// Seed 4 categories covering station routing and print flag combinations.
	coffeeCatID := seedMenuCategoryWithRouting(t, env.DB, "Cà phê đặc biệt", &coffeeStationID, false, true)
	juiceCatID := seedMenuCategoryWithRouting(t, env.DB, "Nước ép", &juiceStationID, false, true)
	banhMiCatID := seedMenuCategoryWithRouting(t, env.DB, "Bánh mì", &foodStationID, false, false)
	bottledCatID := seedMenuCategoryWithRouting(t, env.DB, "Nước đóng chai", nil, true, false)

	coffeeItemID := seedMenuItemInCategory(t, env.DB, coffeeCatID, "Espresso", 35000)
	juiceItemID := seedMenuItemInCategory(t, env.DB, juiceCatID, "Nước cam ép", 40000)
	banhMiItemID := seedMenuItemInCategory(t, env.DB, banhMiCatID, "Bánh mì pate", 30000)
	bottledItemID := seedMenuItemInCategory(t, env.DB, bottledCatID, "Nước suối", 15000)

	// Start a dine-in session, add one item from each category, commit, and submit.
	session := env.StartDineIn(t, env.TableID)
	env.AddDraftItem(t, session.ID, coffeeItemID, nil)
	env.AddDraftItem(t, session.ID, juiceItemID, nil)
	env.AddDraftItem(t, session.ID, banhMiItemID, nil)
	env.AddDraftItem(t, session.ID, bottledItemID, nil)

	env.Commit(t, session.ID)
	submitted := env.Submit(t, session.ID)

	require.Len(t, submitted.PreparationUnits, 4)

	assertRoutingSnapshots := func(units []sales.PreparationUnitResponse) {
		t.Helper()
		byItem := make(map[string]sales.PreparationUnitResponse, len(units))
		for _, u := range units {
			byItem[u.ItemName] = u
		}

		coffee := byItem["Espresso"]
		require.NotNil(t, coffee.StationName)
		require.Equal(t, "Quầy Cà phê", *coffee.StationName)
		require.False(t, coffee.SkipKitchenTicket)
		require.True(t, coffee.PrintLabel)

		juice := byItem["Nước cam ép"]
		require.NotNil(t, juice.StationName)
		require.Equal(t, "Quầy Nước ép", *juice.StationName)
		require.False(t, juice.SkipKitchenTicket)
		require.True(t, juice.PrintLabel)

		banhMi := byItem["Bánh mì pate"]
		require.NotNil(t, banhMi.StationName)
		require.Equal(t, "Bếp đồ ăn", *banhMi.StationName)
		require.False(t, banhMi.SkipKitchenTicket)
		require.False(t, banhMi.PrintLabel)

		bottled := byItem["Nước suối"]
		require.Nil(t, bottled.StationName)
		require.True(t, bottled.SkipKitchenTicket)
		require.False(t, bottled.PrintLabel)
	}

	assertRoutingSnapshots(submitted.PreparationUnits)

	// Rename and retire Quầy Cà phê, and flip print_label / skip_kitchen_ticket on Cà phê category.
	_, err := env.DB.Exec(`
		UPDATE preparation_stations
		SET name = 'Quầy Cà phê đã đổi tên',
		    retired_at = now(),
		    retirement_reason = 'CONSOLIDATED'
		WHERE id = $1`, coffeeStationID)
	require.NoError(t, err)

	_, err = env.DB.Exec(`
		UPDATE menu_categories
		SET print_label = false, skip_kitchen_ticket = true
		WHERE id = $1`, coffeeCatID)
	require.NoError(t, err)

	// Re-read the previously submitted session: snapshots MUST NOT change.
	reloaded, err := sales.LoadServiceSession(context.Background(), env.Queries, session.ID)
	require.NoError(t, err)
	require.Len(t, reloaded.PreparationUnits, 4)
	assertRoutingSnapshots(reloaded.PreparationUnits)

	// A new session committing the same coffee item now sees the retired station
	// as nil and the updated category routing flags.
	table2 := seedTable(t, env.DB, "Bàn 2")
	nextSession := env.StartDineIn(t, table2)
	env.AddDraftItem(t, nextSession.ID, coffeeItemID, nil)
	env.Commit(t, nextSession.ID)
	nextSubmitted := env.Submit(t, nextSession.ID)
	require.Len(t, nextSubmitted.PreparationUnits, 1)
	require.Nil(t, nextSubmitted.PreparationUnits[0].StationName)
	require.True(t, nextSubmitted.PreparationUnits[0].SkipKitchenTicket)
	require.False(t, nextSubmitted.PreparationUnits[0].PrintLabel)
}
