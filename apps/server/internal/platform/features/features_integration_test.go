//go:build integration

package features_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/features"
	"github.com/Mirai3103/open-pos/apps/server/internal/testdb/fixtures"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func seedActor(t *testing.T, q *sqlc.Queries, roles ...string) command.Actor {
	t.Helper()
	return fixtures.Actor(t, q, roles...)
}

func boolPtr(b bool) *bool { return &b }

func setInventory(t *testing.T, s *features.Slices, actor command.Actor, on bool) error {
	t.Helper()
	_, _, err := s.Set.Handle(context.Background(), actor, features.SetFeatureCommand{
		RequestID: uuid.New(), Key: "inventory", Enabled: boolPtr(on),
	})
	return err
}

func TestInventoryFeatureIsSeededOff(t *testing.T) {
	q := sqlc.New(featuresTestDB)
	on, err := features.Enabled(context.Background(), q, "inventory")
	require.NoError(t, err)
	assert.False(t, on)

	unknown, err := features.Enabled(context.Background(), q, "no_such_feature")
	require.NoError(t, err)
	assert.False(t, unknown)
}

func TestPreparationAndPrintingFeaturesSeededOff(t *testing.T) {
	q := sqlc.New(featuresTestDB)
	ctx := context.Background()
	for _, key := range []string{"preparation_stations", "kitchen_ticket_printing", "cup_label_printing"} {
		on, err := features.Enabled(ctx, q, key)
		require.NoError(t, err)
		assert.False(t, on, "feature %s should be seeded off", key)
	}
}

func TestSetFeatureRecordsChangeAndAudit(t *testing.T) {
	q := sqlc.New(featuresTestDB)
	s := features.NewSlices(featuresTestDB, q)
	manager := seedActor(t, q, auth.RoleManager)

	require.NoError(t, setInventory(t, s, manager, true))
	on, err := features.Enabled(context.Background(), q, "inventory")
	require.NoError(t, err)
	assert.True(t, on)

	var changes, audits int
	require.NoError(t, featuresTestDB.QueryRow(`SELECT count(*) FROM store_feature_changes
		WHERE key = 'inventory' AND actor_staff_identity_id = $1`, manager.StaffID).Scan(&changes))
	require.NoError(t, featuresTestDB.QueryRow(`SELECT count(*) FROM audit_events
		WHERE event_type = $1 AND actor_id = $2`, features.EventFeatureEnabled, manager.StaffID).Scan(&audits))
	assert.Equal(t, 1, changes)
	assert.Equal(t, 1, audits)

	// The same value again is a no-op.
	require.NoError(t, setInventory(t, s, manager, true))
	require.NoError(t, featuresTestDB.QueryRow(`SELECT count(*) FROM store_feature_changes
		WHERE key = 'inventory' AND actor_staff_identity_id = $1`, manager.StaffID).Scan(&changes))
	assert.Equal(t, 1, changes)

	require.NoError(t, setInventory(t, s, manager, false))
}

func TestSetFeatureDeniesCashierAndUnknownKey(t *testing.T) {
	q := sqlc.New(featuresTestDB)
	s := features.NewSlices(featuresTestDB, q)

	err := setInventory(t, s, seedActor(t, q, auth.RoleCashier), true)
	require.ErrorIs(t, err, command.ErrForbidden)

	_, _, err = s.Set.Handle(context.Background(), seedActor(t, q, auth.RoleManager), features.SetFeatureCommand{
		RequestID: uuid.New(), Key: "no_such_feature", Enabled: boolPtr(true),
	})
	require.ErrorIs(t, err, features.ErrUnknownFeature)
}

func TestRequireEnabledMiddleware(t *testing.T) {
	q := sqlc.New(featuresTestDB)
	s := features.NewSlices(featuresTestDB, q)
	manager := seedActor(t, q, auth.RoleManager)

	e := echo.New()
	e.GET("/probe", func(c echo.Context) error { return c.String(http.StatusOK, "ok") },
		features.RequireEnabled(q, "inventory"))

	call := func() *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/probe", nil))
		return rec
	}

	require.NoError(t, setInventory(t, s, manager, false))
	off := call()
	assert.Equal(t, http.StatusForbidden, off.Code)
	assert.Contains(t, off.Body.String(), "FEATURE_DISABLED")

	require.NoError(t, setInventory(t, s, manager, true))
	assert.Equal(t, http.StatusOK, call().Code)
	require.NoError(t, setInventory(t, s, manager, false))
}

func TestOffIntervalsReadsChanges(t *testing.T) {
	q := sqlc.New(featuresTestDB)
	s := features.NewSlices(featuresTestDB, q)
	manager := seedActor(t, q, auth.RoleManager)
	from := time.Now().Add(-time.Minute)

	require.NoError(t, setInventory(t, s, manager, false))
	require.NoError(t, setInventory(t, s, manager, true))
	got, err := features.OffIntervals(context.Background(), q, "inventory", from, time.Now().Add(time.Minute))
	require.NoError(t, err)
	require.NotEmpty(t, got)
	assert.True(t, got[len(got)-1].To.Before(time.Now().Add(time.Second)),
		"the last off interval ends when the feature was turned on")
	require.NoError(t, setInventory(t, s, manager, false))
}

func TestBlindShiftCountSeededAndEnabledOrDefault(t *testing.T) {
	ctx := context.Background()
	q := sqlc.New(featuresTestDB)
	s := features.NewSlices(featuresTestDB, q)
	manager := seedActor(t, q, auth.RoleManager)

	on, err := features.EnabledOrDefault(ctx, q, features.KeyBlindShiftCount, true)
	require.NoError(t, err)
	assert.True(t, on, "blind_shift_count should be seeded on")

	missingTrue, err := features.EnabledOrDefault(ctx, q, "missing_key_xyz", true)
	require.NoError(t, err)
	assert.True(t, missingTrue)

	missingFalse, err := features.EnabledOrDefault(ctx, q, "missing_key_xyz", false)
	require.NoError(t, err)
	assert.False(t, missingFalse)

	t.Cleanup(func() {
		_, _, _ = s.Set.Handle(ctx, manager, features.SetFeatureCommand{
			RequestID: uuid.New(), Key: features.KeyBlindShiftCount, Enabled: boolPtr(true),
		})
	})

	_, _, err = s.Set.Handle(ctx, manager, features.SetFeatureCommand{
		RequestID: uuid.New(), Key: features.KeyBlindShiftCount, Enabled: boolPtr(false),
	})
	require.NoError(t, err)

	on, err = features.EnabledOrDefault(ctx, q, features.KeyBlindShiftCount, true)
	require.NoError(t, err)
	assert.False(t, on)
}

func TestKDSFeatureSeededOn(t *testing.T) {
	q := sqlc.New(featuresTestDB)
	on, err := features.Enabled(context.Background(), q, features.KeyKDS)
	require.NoError(t, err)
	assert.True(t, on, "kds should be seeded on")
}

func TestRequireEnabledOrDefault(t *testing.T) {
	ctx := context.Background()
	q := sqlc.New(featuresTestDB)
	s := features.NewSlices(featuresTestDB, q)
	manager := seedActor(t, q, auth.RoleManager)

	e := echo.New()
	e.GET("/kds", func(c echo.Context) error { return c.String(http.StatusOK, "ok") },
		features.RequireEnabledOrDefault(q, features.KeyKDS, true))
	e.GET("/missing-on", func(c echo.Context) error { return c.String(http.StatusOK, "ok") },
		features.RequireEnabledOrDefault(q, "missing_default_on", true))
	e.GET("/missing-off", func(c echo.Context) error { return c.String(http.StatusOK, "ok") },
		features.RequireEnabledOrDefault(q, "missing_default_on", false))

	call := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}

	t.Cleanup(func() {
		_, _, _ = s.Set.Handle(ctx, manager, features.SetFeatureCommand{
			RequestID: uuid.New(), Key: features.KeyKDS, Enabled: boolPtr(true),
		})
	})

	// Seeded on -> 200
	assert.Equal(t, http.StatusOK, call("/kds").Code)

	// Turned off -> 403 FEATURE_DISABLED
	_, _, err := s.Set.Handle(ctx, manager, features.SetFeatureCommand{
		RequestID: uuid.New(), Key: features.KeyKDS, Enabled: boolPtr(false),
	})
	require.NoError(t, err)
	off := call("/kds")
	assert.Equal(t, http.StatusForbidden, off.Code)
	assert.Contains(t, off.Body.String(), `"FEATURE_DISABLED"`)

	// Unseeded key with defaultVal = true -> 200
	assert.Equal(t, http.StatusOK, call("/missing-on").Code)

	// Unseeded key with defaultVal = false -> 403 FEATURE_DISABLED
	missingOff := call("/missing-off")
	assert.Equal(t, http.StatusForbidden, missingOff.Code)
	assert.Contains(t, missingOff.Body.String(), `"FEATURE_DISABLED"`)
}
