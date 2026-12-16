package store_test

import (
	"context"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/store"
	"github.com/stretchr/testify/require"
)

func TestSyncDefaultProfileSkipsBlankInputs(t *testing.T) {
	ctx := context.Background()

	require.NoError(t, store.SyncDefaultProfile(ctx, nil, "", "MAY"))
	require.NoError(t, store.SyncDefaultProfile(ctx, nil, "   ", "MAY"))
	require.NoError(t, store.SyncDefaultProfile(ctx, nil, "The MAY Coffee", ""))
	require.NoError(t, store.SyncDefaultProfile(ctx, nil, "The MAY Coffee", "   "))
}
