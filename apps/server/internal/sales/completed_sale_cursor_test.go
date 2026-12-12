//go:build integration

package sales_test

import (
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/Mirai3103/open-pos/apps/server/internal/sales"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestListCompletedSalesCursor pages three sales that share one completed_at
// instant: the keyset cursor returns each exactly once, and a cursor reused
// under a different filter is rejected.
func TestListCompletedSalesCursor(t *testing.T) {
	env := newSalesEnv(t)
	first := completedCashSale(t, env)
	second := completedCashSale(t, env)
	third := completedCashSale(t, env)

	tied := time.Now().UTC().Add(-time.Minute)
	_, err := env.DB.Exec(`
		UPDATE completed_sales SET completed_at = $1
		WHERE id = ANY($2::uuid[])`, tied, []uuid.UUID{first.ID, second.ID, third.ID})
	require.NoError(t, err)

	now := time.Now().UTC()
	window := listWindow(now.Add(-time.Hour), now.Add(time.Hour))
	window.Limit = 2

	page, err := listCompletedSales(env, env.Actor, window)
	require.NoError(t, err)
	assert.Equal(t, "ALL", page.Scope)
	require.Len(t, page.Items, 2, "a full page")
	require.NotEmpty(t, page.NextCursor, "a full page carries a cursor")

	next := window
	next.Cursor = page.NextCursor
	page2, err := listCompletedSales(env, env.Actor, next)
	require.NoError(t, err)
	require.Len(t, page2.Items, 1, "the tie spills exactly one row to the next page")
	assert.Empty(t, page2.NextCursor)

	seen := make(map[uuid.UUID]int)
	for _, id := range completedSaleIDs(page) {
		seen[id]++
	}
	for _, id := range completedSaleIDs(page2) {
		seen[id]++
	}
	assert.Len(t, seen, 3, "all three tied sales are returned")
	for id, count := range seen {
		assert.Equal(t, 1, count, "sale %s appears exactly once", id)
	}

	tiedAgain := window
	tiedAgain.Method = sales.PaymentMethodManualQR
	tiedAgain.Cursor = page.NextCursor
	_, err = listCompletedSales(env, env.Actor, tiedAgain)
	require.ErrorIs(t, err, response.ErrInvalid,
		"a cursor minted for other filters must not be reused")

	windowChanged := window
	windowChanged.CompletedTo = new(now.Add(2 * time.Hour))
	windowChanged.Cursor = page.NextCursor
	_, err = listCompletedSales(env, env.Actor, windowChanged)
	require.ErrorIs(t, err, response.ErrInvalid,
		"a cursor is bound to the window it was minted for")
}
