//go:build integration

package main

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/catalog"
	"github.com/Mirai3103/open-pos/apps/server/internal/guestorder"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/changes"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/features"
	"github.com/Mirai3103/open-pos/apps/server/internal/preparation"
	"github.com/Mirai3103/open-pos/apps/server/internal/sales"
	"github.com/Mirai3103/open-pos/apps/server/internal/shift"
	"github.com/Mirai3103/open-pos/apps/server/internal/tables"
	"github.com/Mirai3103/open-pos/apps/server/internal/testdb"
	"github.com/Mirai3103/open-pos/apps/server/internal/testdb/fixtures"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var apiTestDB *sql.DB

func TestMain(m *testing.M) {
	os.Exit(testdb.Run(m, "cmd_api", func(db *sql.DB) {
		apiTestDB = db
	}))
}

// TestWireChangesPublishesEachSliceTopics pins spec §3.2: which topics a
// committed command of each slice raises.
func TestWireChangesPublishesEachSliceTopics(t *testing.T) {
	ctx := context.Background()
	q := sqlc.New(apiTestDB)

	salesSlices := sales.NewSlices(apiTestDB, q)
	preparationSlices := preparation.NewSlices(apiTestDB, q)
	shiftSlices := shift.NewSlices(apiTestDB, q)
	tablesSlices := tables.NewSlices(apiTestDB, q)
	guestOrderSlices := guestorder.NewSlices(apiTestDB, q, nil, nil)
	catalogSlices := catalog.NewSlices(apiTestDB, q, nil)
	featuresSlices := features.NewSlices(apiTestDB, q)

	hub := changes.NewHub()
	wireChanges(hub, salesSlices, preparationSlices, shiftSlices, tablesSlices, guestOrderSlices, catalogSlices, featuresSlices)
	actor := fixtures.Actor(t, q, auth.RoleManager)

	for _, tc := range []struct {
		slice  string
		runner *command.Runner
		topics []changes.Topic
	}{
		{"sales", salesSlices.Runner, []changes.Topic{changes.TopicPreparation, changes.TopicSales}},
		{"preparation", preparationSlices.Runner, []changes.Topic{changes.TopicPreparation, changes.TopicSales}},
		{"shift", shiftSlices.Runner, []changes.Topic{changes.TopicShift}},
		{"tables", tablesSlices.Runner, []changes.Topic{changes.TopicTables}},
		{"guest orders", guestOrderSlices.Runner, []changes.Topic{
			changes.TopicGuestOrders, changes.TopicPreparation, changes.TopicSales,
		}},
		{"catalog", catalogSlices.Runner, []changes.Topic{changes.TopicCatalog}},
		{"features", featuresSlices.Runner, []changes.Topic{changes.TopicFeatures}},
	} {
		t.Run(tc.slice, func(t *testing.T) {
			cursor := hub.Wait(ctx, "", time.Second).Cursor

			// Any committed command: the runner, not the operation, names the topics.
			_, _, err := command.ExecuteMutation(ctx, tc.runner, actor, command.MutationSpec{
				RequestID: uuid.New(), Operation: "probe.wiring", Fingerprint: tc.slice,
			}, func(command.MutationContext) (int, struct{}, command.AuditRecord, error) {
				return 200, struct{}{}, command.AuditRecord{}, nil
			})
			require.NoError(t, err)

			assert.Equal(t, tc.topics, hub.Wait(ctx, cursor, 50*time.Millisecond).Topics)
		})
	}
}

// TestCatalogCommandSignalsOnlyWhatCommitted runs a real catalog command through
// the wiring: only the first successful run may wake the terminals (ADR-080).
func TestCatalogCommandSignalsOnlyWhatCommitted(t *testing.T) {
	ctx := context.Background()
	q := sqlc.New(apiTestDB)
	catalogSlices := catalog.NewSlices(apiTestDB, q, nil)
	hub := changes.NewHub()
	wireChanges(hub, sales.NewSlices(apiTestDB, q), preparation.NewSlices(apiTestDB, q),
		shift.NewSlices(apiTestDB, q), tables.NewSlices(apiTestDB, q),
		guestorder.NewSlices(apiTestDB, q, nil, nil), catalogSlices, features.NewSlices(apiTestDB, q))
	manager := fixtures.Actor(t, q, auth.RoleManager)
	cashier := fixtures.Actor(t, q, auth.RoleCashier)

	cursor := hub.Wait(ctx, "", time.Second).Cursor
	published := func() []changes.Topic {
		resp := hub.Wait(ctx, cursor, 50*time.Millisecond)
		cursor = resp.Cursor
		return resp.Topics
	}
	create := func(actor command.Actor, cmd catalog.CreateCategoryCommand) error {
		_, _, err := catalogSlices.CreateCategory.Handle(ctx, actor, cmd)
		return err
	}
	cmd := catalog.CreateCategoryCommand{RequestID: uuid.New(), Name: "Signals " + uuid.NewString()}

	require.NoError(t, create(manager, cmd))
	assert.Equal(t, []changes.Topic{changes.TopicCatalog}, published(), "committed")

	require.NoError(t, create(manager, cmd))
	assert.Empty(t, published(), "replayed")

	require.Error(t, create(manager, catalog.CreateCategoryCommand{RequestID: uuid.New(), Name: cmd.Name}))
	assert.Empty(t, published(), "failed on a duplicate name")

	require.Error(t, create(cashier, catalog.CreateCategoryCommand{RequestID: uuid.New(), Name: "Denied"}))
	assert.Empty(t, published(), "denied")
}
