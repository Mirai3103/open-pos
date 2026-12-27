//go:build integration

package inventory_test

import (
	"context"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/inventory"
	"github.com/Mirai3103/open-pos/apps/server/internal/testdb/fixtures"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func seedStockHistory(b *testing.B, days int) {
	b.Helper()
	raw, err := os.ReadFile("testdata/stock_history.sql")
	require.NoError(b, err)
	script := strings.ReplaceAll(string(raw), ":days", strconv.Itoa(days))
	_, err = invTestDB.Exec(script)
	require.NoError(b, err)
	_, err = invTestDB.Exec(`VACUUM ANALYZE`)
	require.NoError(b, err)
}

func measureMedian(b *testing.B, fn func()) {
	b.Helper()
	for range 10 {
		fn()
	}
	durations := make([]time.Duration, 0, b.N)
	b.ResetTimer()
	for range b.N {
		start := time.Now()
		fn()
		durations = append(durations, time.Since(start))
	}
	b.StopTimer()
	slices.Sort(durations)
	median := durations[len(durations)/2]
	b.ReportMetric(float64(median)/float64(time.Millisecond), "ms/median")
}

func BenchmarkStockHistory(b *testing.B) {
	ctx := context.Background()
	loc := time.FixedZone("UTC+7", 7*60*60)

	for _, days := range []int{90, 365} {
		b.Run("days="+strconv.Itoa(days), func(b *testing.B) {
			b.StopTimer()
			seedStockHistory(b, days)
			actor := fixtures.Actor(b, queries(), "MANAGER")
			reads := newReads()
			ids := allIngredientIDsTB(b)
			now := time.Now()

			_, err := inventory.RefreshStockSnapshots(ctx, invTestDB, now)
			require.NoError(b, err)
			_, err = invTestDB.Exec(`ANALYZE inventory_stock_snapshots`)
			require.NoError(b, err)

			// Verify correctness outside the timed section.
			y, m, d := now.In(loc).Date()
			today := time.Date(y, m, d, 0, 0, 0, 0, loc)
			for _, at := range []time.Time{
				now,
				today.Add(-24 * time.Hour),
				today.Add(-30 * 24 * time.Hour),
				today.Add(-60 * 24 * time.Hour),
			} {
				requireStockMatchesFullHistory(b, ids, at)
			}

			yesterdayFrom := today.Add(-24 * time.Hour)
			yesterdayTo := today
			oldDayFrom := today.Add(-60 * 24 * time.Hour)
			oldDayTo := oldDayFrom.Add(24 * time.Hour)

			b.Run("before/stock", func(b *testing.B) {
				measureMedian(b, func() {
					_ = fullHistoryStock(b, ids, time.Now().Add(time.Second))
				})
			})
			b.Run("after/stock", func(b *testing.B) {
				measureMedian(b, func() {
					_, err := inventory.LoadStock(ctx, queries(), ids, time.Now().Add(time.Second))
					require.NoError(b, err)
				})
			})
			b.Run("after/endpoint-stock", func(b *testing.B) {
				measureMedian(b, func() {
					_, err := reads.Stock(ctx, actor)
					require.NoError(b, err)
				})
			})
			b.Run("after/endpoint-movement-1day-yesterday", func(b *testing.B) {
				measureMedian(b, func() {
					_, err := reads.StockMovement(ctx, actor, inventory.ReportPeriodQuery{
						From: yesterdayFrom, To: yesterdayTo,
					})
					require.NoError(b, err)
				})
			})
			b.Run("after/endpoint-movement-1day-60d-ago", func(b *testing.B) {
				measureMedian(b, func() {
					_, err := reads.StockMovement(ctx, actor, inventory.ReportPeriodQuery{
						From: oldDayFrom, To: oldDayTo,
					})
					require.NoError(b, err)
				})
			})
		})
	}
}

func allIngredientIDsTB(t testing.TB) []uuid.UUID {
	t.Helper()
	ings, err := queries().InventoryListIngredients(context.Background())
	require.NoError(t, err)
	ids := make([]uuid.UUID, len(ings))
	for i, ing := range ings {
		ids[i] = ing.ID
	}
	return ids
}
