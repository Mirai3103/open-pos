//go:build integration

package main

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/guestorder"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/changes"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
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

	hub := changes.NewHub()
	wireChanges(hub, salesSlices, preparationSlices, shiftSlices, tablesSlices, guestOrderSlices)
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
