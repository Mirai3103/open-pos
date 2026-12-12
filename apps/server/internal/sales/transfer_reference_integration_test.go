//go:build integration

package sales_test

import (
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/sales"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const crockford = `[0-9A-HJKMNP-TV-Z]{6}$`

func TestCommitGivesTheCheckATransferReference(t *testing.T) {
	env := newSalesEnv(t)
	session := env.StartTakeaway(t)
	env.AddDraftItem(t, session.ID, env.CoffeeID, nil)

	got := env.Commit(t, session.ID)
	require.Len(t, got.Checks, 1)
	assert.Regexp(t, `^MAY`+crockford, got.Checks[0].TransferReference)
}

func TestSplitGivesTheNewCheckItsOwnReference(t *testing.T) {
	env := newSalesEnv(t)
	session := env.commitTakeawayDraft(t, 2)
	sourceID := env.soleCheckID(t, session.ID)
	allocations := env.checkAllocations(t, session.ID, sourceID)

	split, status, err := env.splitToNewCheck(t, sourceID, []sales.SplitItem{
		{CommittedItemID: allocations[0].CommittedItemID, Quantity: 1},
	})
	require.NoError(t, err)
	require.Equal(t, 200, status)

	source := env.findCheck(t, split, sourceID)
	destination := env.findCheck(t, split, env.otherCheckID(t, split, sourceID))
	assert.Regexp(t, `^MAY`+crockford, destination.TransferReference)
	assert.NotEqual(t, source.TransferReference, destination.TransferReference)
}

func TestTransferReferenceFollowsPrefix(t *testing.T) {
	env := newSalesEnv(t)
	first := env.commitOneItemSession(t)
	before := first.Checks[0].TransferReference

	_, err := env.DB.Exec(`UPDATE store_profile SET transfer_prefix = 'QM' WHERE id = 1`)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := env.DB.Exec(`UPDATE store_profile SET transfer_prefix = 'MAY' WHERE id = 1`)
		require.NoError(t, err)
	})

	second := env.commitOneItemSession(t)
	assert.Regexp(t, `^QM`+crockford, second.Checks[0].TransferReference)

	reread := env.GetSessionOK(t, first.ID)
	assert.Equal(t, before, reread.Checks[0].TransferReference, "an existing Check keeps its reference")
}
