package sales

import (
	"database/sql"
	"errors"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRetryTransferReference(t *testing.T) {
	t.Run("a collision draws again", func(t *testing.T) {
		calls := 0
		want := sqlc.InsertCheckRow{ID: uuid.New(), TransferReference: "MAY7K3QX9"}
		got, err := retryTransferReference(func() (sqlc.InsertCheckRow, error) {
			calls++
			if calls < 3 {
				return sqlc.InsertCheckRow{}, sql.ErrNoRows
			}
			return want, nil
		})
		require.NoError(t, err)
		assert.Equal(t, want, got)
		assert.Equal(t, 3, calls)
	})

	t.Run("five collisions give up", func(t *testing.T) {
		calls := 0
		_, err := retryTransferReference(func() (sqlc.InsertCheckRow, error) {
			calls++
			return sqlc.InsertCheckRow{}, sql.ErrNoRows
		})
		require.ErrorIs(t, err, ErrTransferReferenceExhausted)
		assert.Equal(t, maxTransferReferenceAttempts, calls)
	})

	t.Run("another error is returned at once", func(t *testing.T) {
		boom := errors.New("boom")
		calls := 0
		_, err := retryTransferReference(func() (sqlc.InsertCheckRow, error) {
			calls++
			return sqlc.InsertCheckRow{}, boom
		})
		require.ErrorIs(t, err, boom)
		assert.Equal(t, 1, calls)
	})
}
