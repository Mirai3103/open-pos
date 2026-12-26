//go:build integration

package catalog_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/catalog"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/features"
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func cleanStationTestTables(t *testing.T, db *sql.DB) {
	t.Helper()
	cleanCategoryTestTables(t, db)
	_, err := db.ExecContext(context.Background(), `TRUNCATE TABLE preparation_stations CASCADE`)
	require.NoError(t, err)
	setPreparationStationsFeature(t, db, false)
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(),
			`INSERT INTO store_features (key, enabled) VALUES ($1, FALSE)
			 ON CONFLICT (key) DO UPDATE SET enabled = FALSE`,
			catalog.FeaturePreparationStations)
	})
}

func setPreparationStationsFeature(t *testing.T, db *sql.DB, enabled bool) {
	t.Helper()
	_, err := db.ExecContext(context.Background(),
		`INSERT INTO store_features (key, enabled) VALUES ($2, $1)
		 ON CONFLICT (key) DO UPDATE SET enabled = EXCLUDED.enabled`,
		enabled, catalog.FeaturePreparationStations)
	require.NoError(t, err)
}

func TestStationCRUDAndFeatureGate(t *testing.T) {
	db, q := openExecutorTestDB(t)
	runner := catalog.NewRunner(db, q)
	createHandler := catalog.NewCreateStationHandler(runner)
	updateHandler := catalog.NewUpdateStationHandler(runner)
	retireHandler := catalog.NewRetireStationHandler(runner)
	listHandler := catalog.NewListStationsHandler(runner)
	ctx := context.Background()

	t.Run("create station returns ErrFeatureDisabled when preparation_stations is OFF", func(t *testing.T) {
		cleanStationTestTables(t, db)
		manager := managerActor(t, db, q)

		_, _, err := createHandler.Handle(ctx, manager, catalog.CreateStationCommand{
			RequestID:    uuid.New(),
			Name:         "Quầy Cà phê",
			DisplayOrder: 10,
		})
		require.Error(t, err)
		assert.True(t, errors.Is(err, features.ErrFeatureDisabled), "expected ErrFeatureDisabled, got %v", err)

		mapped := catalog.MapHTTPError(err)
		var coded *response.CodedError
		require.True(t, errors.As(mapped, &coded))
		assert.Equal(t, http.StatusConflict, coded.Status)
		assert.Equal(t, "FEATURE_DISABLED", coded.Code)

		// List stations still works when feature is OFF, even for a barista.
		baristaIdent := createCatalogTestIdentity(t, db, q, []string{auth.RoleBarista}, true, "")
		barista := catalog.Actor{StaffID: baristaIdent.StaffID, SessionID: baristaIdent.SessionID}
		listRes, err := listHandler.Handle(ctx, barista, false)
		require.NoError(t, err)
		assert.Empty(t, listRes.Stations)
	})

	t.Run("create, idempotent replay, case-insensitive conflict, cashier forbidden, update", func(t *testing.T) {
		cleanStationTestTables(t, db)
		setPreparationStationsFeature(t, db, true)
		manager := managerActor(t, db, q)
		cashier := cashierActor(t, db, q)

		// Create succeeds
		createReqID := uuid.New()
		createCmd := catalog.CreateStationCommand{
			RequestID:    createReqID,
			Name:         "  Quầy Cà phê  ",
			DisplayOrder: 10,
		}
		status, created, err := createHandler.Handle(ctx, manager, createCmd)
		require.NoError(t, err)
		assert.Equal(t, http.StatusCreated, status)
		assert.NotEqual(t, uuid.Nil, created.ID)
		assert.Equal(t, "Quầy Cà phê", created.Name)
		assert.Equal(t, int32(10), created.DisplayOrder)
		assert.False(t, created.Retired)
		assert.Equal(t, 1, auditCount(t, db, catalog.EventStationCreated))

		// Idempotent replay returns stored result without writing another audit event
		replayStatus, replayed, err := createHandler.Handle(ctx, manager, createCmd)
		require.NoError(t, err)
		assert.Equal(t, http.StatusCreated, replayStatus)
		assert.Equal(t, created, replayed)
		assert.Equal(t, 1, auditCount(t, db, catalog.EventStationCreated))

		// Duplicate case-insensitive name returns ErrNameConflict
		_, _, err = createHandler.Handle(ctx, manager, catalog.CreateStationCommand{
			RequestID:    uuid.New(),
			Name:         "quầy cà phê",
			DisplayOrder: 20,
		})
		require.Error(t, err)
		assert.True(t, errors.Is(err, catalog.ErrNameConflict), "expected ErrNameConflict, got %v", err)

		// Cashier without catalog.administer_structure gets ErrForbidden
		_, _, err = createHandler.Handle(ctx, cashier, catalog.CreateStationCommand{
			RequestID:    uuid.New(),
			Name:         "Quầy Bánh",
			DisplayOrder: 30,
		})
		require.Error(t, err)
		assert.True(t, errors.Is(err, catalog.ErrForbidden), "expected ErrForbidden, got %v", err)

		// Invalid inputs return response.ErrInvalid
		_, _, err = createHandler.Handle(ctx, manager, catalog.CreateStationCommand{
			RequestID:    uuid.New(),
			Name:         "   ",
			DisplayOrder: 0,
		})
		assert.True(t, errors.Is(err, response.ErrInvalid))

		_, _, err = createHandler.Handle(ctx, manager, catalog.CreateStationCommand{
			RequestID:    uuid.New(),
			Name:         strings.Repeat("a", 61),
			DisplayOrder: 0,
		})
		assert.True(t, errors.Is(err, response.ErrInvalid))

		_, _, err = createHandler.Handle(ctx, manager, catalog.CreateStationCommand{
			RequestID:    uuid.New(),
			Name:         "Quầy Trà",
			DisplayOrder: 10000,
		})
		assert.True(t, errors.Is(err, response.ErrInvalid))

		// Update station name & display_order succeeds and writes catalog.station.updated
		updateStatus, updated, err := updateHandler.Handle(ctx, manager, catalog.UpdateStationCommand{
			RequestID:    uuid.New(),
			StationID:    created.ID,
			Name:         "Quầy Espresso",
			DisplayOrder: 5,
		})
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, updateStatus)
		assert.Equal(t, created.ID, updated.ID)
		assert.Equal(t, "Quầy Espresso", updated.Name)
		assert.Equal(t, int32(5), updated.DisplayOrder)
		assert.Equal(t, 1, auditCount(t, db, catalog.EventStationUpdated))

		// Turn feature OFF: update and retire are blocked with ErrFeatureDisabled
		setPreparationStationsFeature(t, db, false)
		_, _, err = updateHandler.Handle(ctx, manager, catalog.UpdateStationCommand{
			RequestID:    uuid.New(),
			StationID:    created.ID,
			Name:         "Blocked Update",
			DisplayOrder: 6,
		})
		assert.True(t, errors.Is(err, features.ErrFeatureDisabled))

		_, _, err = retireHandler.Handle(ctx, manager, catalog.RetireStationCommand{
			RequestID: uuid.New(),
			StationID: created.ID,
			Reason:    "MENU_RESTRUCTURE",
		})
		assert.True(t, errors.Is(err, features.ErrFeatureDisabled))
	})
}

func TestRetireStationClearsAssignedCategories(t *testing.T) {
	db, q := openExecutorTestDB(t)
	runner := catalog.NewRunner(db, q)
	createHandler := catalog.NewCreateStationHandler(runner)
	updateHandler := catalog.NewUpdateStationHandler(runner)
	retireHandler := catalog.NewRetireStationHandler(runner)
	listHandler := catalog.NewListStationsHandler(runner)
	routingHandler := catalog.NewSetCategoryRoutingHandler(runner)
	ctx := context.Background()

	cleanStationTestTables(t, db)
	setPreparationStationsFeature(t, db, true)
	manager := managerActor(t, db, q)

	_, station, err := createHandler.Handle(ctx, manager, catalog.CreateStationCommand{
		RequestID:    uuid.New(),
		Name:         "Quầy Pha chế",
		DisplayOrder: 10,
	})
	require.NoError(t, err)

	catID := createTestCategoryDirect(t, db, "Cà phê")

	// Assign category to the station
	routeStatus, routeRes, err := routingHandler.Handle(ctx, manager, catalog.SetCategoryRoutingCommand{
		RequestID:            uuid.New(),
		CategoryID:           catID,
		PreparationStationID: &station.ID,
		SkipKitchenTicket:    false,
		PrintLabel:           true,
	})
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, routeStatus)
	require.NotNil(t, routeRes.PreparationStationID)
	assert.Equal(t, station.ID, *routeRes.PreparationStationID)
	require.NotNil(t, routeRes.StationName)
	assert.Equal(t, "Quầy Pha chế", *routeRes.StationName)
	assert.False(t, routeRes.SkipKitchenTicket)
	assert.True(t, routeRes.PrintLabel)

	// Retire station with MENU_RESTRUCTURE
	retireStatus, retired, err := retireHandler.Handle(ctx, manager, catalog.RetireStationCommand{
		RequestID: uuid.New(),
		StationID: station.ID,
		Reason:    "MENU_RESTRUCTURE",
	})
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, retireStatus)
	assert.Equal(t, station.ID, retired.ID)
	assert.True(t, retired.Retired)
	require.NotNil(t, retired.RetiredAt)
	require.NotNil(t, retired.RetirementReason)
	assert.Equal(t, "MENU_RESTRUCTURE", *retired.RetirementReason)

	// menu_categories.preparation_station_id must be cleared to NULL
	var dbStationID uuid.NullUUID
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT preparation_station_id FROM menu_categories WHERE id = $1`, catID).Scan(&dbStationID))
	assert.False(t, dbStationID.Valid, "retiring station must clear category preparation_station_id")

	// catalog.station.retired audit event recorded with cleared_category_ids
	assert.Equal(t, 1, auditCount(t, db, catalog.EventStationRetired))
	var detailsRaw []byte
	require.NoError(t, db.QueryRowContext(ctx,
		`SELECT details FROM audit_events WHERE event_type = $1`, catalog.EventStationRetired).Scan(&detailsRaw))
	var details struct {
		StationID          uuid.UUID   `json:"station_id"`
		Reason             string      `json:"reason"`
		ClearedCategoryIDs []uuid.UUID `json:"cleared_category_ids"`
	}
	require.NoError(t, json.Unmarshal(detailsRaw, &details))
	assert.Equal(t, station.ID, details.StationID)
	assert.Equal(t, "MENU_RESTRUCTURE", details.Reason)
	assert.Equal(t, []uuid.UUID{catID}, details.ClearedCategoryIDs)

	// Active list excludes retired station; include_retired includes it
	activeList, err := listHandler.Handle(ctx, manager, false)
	require.NoError(t, err)
	assert.Empty(t, activeList.Stations)

	allList, err := listHandler.Handle(ctx, manager, true)
	require.NoError(t, err)
	require.Len(t, allList.Stations, 1)
	assert.True(t, allList.Stations[0].Retired)

	// Creating a new active station with the retired station's name succeeds
	newStatus, recreated, err := createHandler.Handle(ctx, manager, catalog.CreateStationCommand{
		RequestID:    uuid.New(),
		Name:         "Quầy Pha chế",
		DisplayOrder: 15,
	})
	require.NoError(t, err)
	assert.Equal(t, http.StatusCreated, newStatus)
	assert.NotEqual(t, station.ID, recreated.ID)

	// Updating the retired station fails with ErrEntityRetired
	_, _, err = updateHandler.Handle(ctx, manager, catalog.UpdateStationCommand{
		RequestID:    uuid.New(),
		StationID:    station.ID,
		Name:         "Renamed Retired",
		DisplayOrder: 1,
	})
	require.Error(t, err)
	assert.True(t, errors.Is(err, catalog.ErrEntityRetired), "expected ErrEntityRetired, got %v", err)

	// Retiring an already-retired station fails with ErrEntityRetired
	_, _, err = retireHandler.Handle(ctx, manager, catalog.RetireStationCommand{
		RequestID: uuid.New(),
		StationID: station.ID,
		Reason:    "NO_LONGER_OFFERED",
	})
	assert.True(t, errors.Is(err, catalog.ErrEntityRetired))
}

func TestSetCategoryRoutingValidationAndProjection(t *testing.T) {
	db, q := openExecutorTestDB(t)
	runner := catalog.NewRunner(db, q)
	createHandler := catalog.NewCreateStationHandler(runner)
	retireHandler := catalog.NewRetireStationHandler(runner)
	routingHandler := catalog.NewSetCategoryRoutingHandler(runner)
	manageHandler := catalog.NewManagementMenuHandler(runner)
	ctx := context.Background()

	cleanStationTestTables(t, db)
	setPreparationStationsFeature(t, db, true)
	manager := managerActor(t, db, q)

	_, activeStation, err := createHandler.Handle(ctx, manager, catalog.CreateStationCommand{
		RequestID:    uuid.New(),
		Name:         "Quầy Trà",
		DisplayOrder: 10,
	})
	require.NoError(t, err)

	_, retiredStation, err := createHandler.Handle(ctx, manager, catalog.CreateStationCommand{
		RequestID:    uuid.New(),
		Name:         "Quầy Cũ",
		DisplayOrder: 20,
	})
	require.NoError(t, err)
	_, _, err = retireHandler.Handle(ctx, manager, catalog.RetireStationCommand{
		RequestID: uuid.New(),
		StationID: retiredStation.ID,
		Reason:    "NO_LONGER_OFFERED",
	})
	require.NoError(t, err)

	catID := createTestCategoryDirect(t, db, "Trà Sữa")

	// Unknown station returns ErrNotFound
	unknownID := uuid.New()
	_, _, err = routingHandler.Handle(ctx, manager, catalog.SetCategoryRoutingCommand{
		RequestID:            uuid.New(),
		CategoryID:           catID,
		PreparationStationID: &unknownID,
		SkipKitchenTicket:    false,
		PrintLabel:           true,
	})
	require.Error(t, err)
	assert.True(t, errors.Is(err, catalog.ErrNotFound), "expected ErrNotFound, got %v", err)

	// Retired station returns ErrEntityRetired
	_, _, err = routingHandler.Handle(ctx, manager, catalog.SetCategoryRoutingCommand{
		RequestID:            uuid.New(),
		CategoryID:           catID,
		PreparationStationID: &retiredStation.ID,
		SkipKitchenTicket:    false,
		PrintLabel:           true,
	})
	require.Error(t, err)
	assert.True(t, errors.Is(err, catalog.ErrEntityRetired), "expected ErrEntityRetired, got %v", err)

	// Assigning active station reflects in ManagementMenuHandler
	_, _, err = routingHandler.Handle(ctx, manager, catalog.SetCategoryRoutingCommand{
		RequestID:            uuid.New(),
		CategoryID:           catID,
		PreparationStationID: &activeStation.ID,
		SkipKitchenTicket:    false,
		PrintLabel:           true,
	})
	require.NoError(t, err)

	menu, err := manageHandler.Handle(ctx, manager)
	require.NoError(t, err)
	require.Len(t, menu.Categories, 1)
	require.NotNil(t, menu.Categories[0].PreparationStationID)
	assert.Equal(t, activeStation.ID, *menu.Categories[0].PreparationStationID)
	require.NotNil(t, menu.Categories[0].StationName)
	assert.Equal(t, "Quầy Trà", *menu.Categories[0].StationName)
	assert.False(t, menu.Categories[0].SkipKitchenTicket)
	assert.True(t, menu.Categories[0].PrintLabel)

	// Turn preparation_stations OFF: updating skip_kitchen_ticket / print_label / nil station still succeeds
	setPreparationStationsFeature(t, db, false)
	status, updated, err := routingHandler.Handle(ctx, manager, catalog.SetCategoryRoutingCommand{
		RequestID:            uuid.New(),
		CategoryID:           catID,
		PreparationStationID: nil,
		SkipKitchenTicket:    true,
		PrintLabel:           false,
	})
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, status)
	assert.Nil(t, updated.PreparationStationID)
	assert.Nil(t, updated.StationName)
	assert.True(t, updated.SkipKitchenTicket)
	assert.False(t, updated.PrintLabel)
	assert.Equal(t, 2, auditCount(t, db, catalog.EventCategoryRoutingChanged))

	// Reflects in ManagementMenuHandler
	menuAfter, err := manageHandler.Handle(ctx, manager)
	require.NoError(t, err)
	require.Len(t, menuAfter.Categories, 1)
	assert.Nil(t, menuAfter.Categories[0].PreparationStationID)
	assert.Nil(t, menuAfter.Categories[0].StationName)
	assert.True(t, menuAfter.Categories[0].SkipKitchenTicket)
	assert.False(t, menuAfter.Categories[0].PrintLabel)
}

func TestStationsAndRoutingHTTP(t *testing.T) {
	tc := setupHTTPTest(t)
	cleanStationTestTables(t, tc.db)
	catID := createTestCategoryDirect(t, tc.db, "Bánh ngọt")

	t.Run("POST /catalog/stations returns 409 FEATURE_DISABLED when OFF", func(t *testing.T) {
		rec := doJSONRequest(t, tc.e, http.MethodPost, "/api/v1/catalog/stations", tc.managerToken, catalog.CreateStationRequest{
			RequestID:    uuid.New(),
			Name:         "Quầy Bánh",
			DisplayOrder: 10,
		})
		assert.Equal(t, http.StatusConflict, rec.Code)
		var res response.APIResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &res))
		require.NotNil(t, res.Error)
		assert.Equal(t, "FEATURE_DISABLED", res.Error.Code)
	})

	t.Run("GET /catalog/stations succeeds for barista even when OFF", func(t *testing.T) {
		rec := doJSONRequest(t, tc.e, http.MethodGet, "/api/v1/catalog/stations", tc.baristaToken, nil)
		assert.Equal(t, http.StatusOK, rec.Code)
		apiRes, data := parseAPIResponse[catalog.StationsListResponse](t, rec)
		assert.True(t, apiRes.Success)
		assert.Empty(t, data.Stations)
	})

	setPreparationStationsFeature(t, tc.db, true)

	var stationID uuid.UUID
	t.Run("POST /catalog/stations creates station (201)", func(t *testing.T) {
		rec := doJSONRequest(t, tc.e, http.MethodPost, "/api/v1/catalog/stations", tc.managerToken, catalog.CreateStationRequest{
			RequestID:    uuid.New(),
			Name:         "Quầy Bếp",
			DisplayOrder: 20,
		})
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
		_, data := parseAPIResponse[catalog.StationResponse](t, rec)
		assert.Equal(t, "Quầy Bếp", data.Name)
		assert.Equal(t, int32(20), data.DisplayOrder)
		stationID = data.ID
	})

	t.Run("PATCH /catalog/stations/:station_id updates station (200)", func(t *testing.T) {
		rec := doJSONRequest(t, tc.e, http.MethodPatch, fmt.Sprintf("/api/v1/catalog/stations/%s", stationID), tc.managerToken, catalog.UpdateStationRequest{
			RequestID:    uuid.New(),
			Name:         "Quầy Bếp Nóng",
			DisplayOrder: 5,
		})
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		_, data := parseAPIResponse[catalog.StationResponse](t, rec)
		assert.Equal(t, "Quầy Bếp Nóng", data.Name)
		assert.Equal(t, int32(5), data.DisplayOrder)
	})

	t.Run("PATCH /catalog/categories/:category_id/routing sets station and flags (200)", func(t *testing.T) {
		rec := doJSONRequest(t, tc.e, http.MethodPatch, fmt.Sprintf("/api/v1/catalog/categories/%s/routing", catID), tc.managerToken, catalog.SetCategoryRoutingRequest{
			RequestID:            uuid.New(),
			PreparationStationID: &stationID,
			SkipKitchenTicket:    true,
			PrintLabel:           false,
		})
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		_, data := parseAPIResponse[catalog.CategoryRoutingResponse](t, rec)
		require.NotNil(t, data.PreparationStationID)
		assert.Equal(t, stationID, *data.PreparationStationID)
		require.NotNil(t, data.StationName)
		assert.Equal(t, "Quầy Bếp Nóng", *data.StationName)
		assert.True(t, data.SkipKitchenTicket)
		assert.False(t, data.PrintLabel)
	})

	t.Run("POST /catalog/stations/:station_id/retirement retires station and include_retired shows it", func(t *testing.T) {
		rec := doJSONRequest(t, tc.e, http.MethodPost, fmt.Sprintf("/api/v1/catalog/stations/%s/retirement", stationID), tc.managerToken, catalog.RetireRequest{
			RequestID: uuid.New(),
			Reason:    "MENU_RESTRUCTURE",
		})
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		_, data := parseAPIResponse[catalog.StationResponse](t, rec)
		assert.True(t, data.Retired)

		activeRec := doJSONRequest(t, tc.e, http.MethodGet, "/api/v1/catalog/stations", tc.managerToken, nil)
		require.Equal(t, http.StatusOK, activeRec.Code)
		_, activeData := parseAPIResponse[catalog.StationsListResponse](t, activeRec)
		assert.Empty(t, activeData.Stations)

		allRec := doJSONRequest(t, tc.e, http.MethodGet, "/api/v1/catalog/stations?include_retired=true", tc.managerToken, nil)
		require.Equal(t, http.StatusOK, allRec.Code)
		_, allData := parseAPIResponse[catalog.StationsListResponse](t, allRec)
		require.Len(t, allData.Stations, 1)
		assert.True(t, allData.Stations[0].Retired)
	})
}
