//go:build integration

package command_test

import (
	"context"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPurgeStoredRequestsRemovesOnlyExpiredOnes(t *testing.T) {
	_, q := newRunner(t, strictPolicy)
	actor := newIdentity(t, q)
	now := time.Now()

	// More expired rows than one batch deletes, so the purge has to repeat.
	const expired = 1200
	seed := func(insert string) (recent uuid.UUID) {
		t.Helper()
		recent = uuid.New()
		_, err := commandTestDB.Exec(insert+` SELECT $1, gen_random_uuid(), 'probe', 'hash', 200, '{}', $2
			FROM generate_series(1, $3::int)`, actor.StaffID, now.Add(-command.RequestRetention-time.Hour), expired)
		require.NoError(t, err)
		_, err = commandTestDB.Exec(insert+` VALUES ($1, $2, 'probe', 'hash', 200, '{}', $3)`,
			actor.StaffID, recent, now.Add(-command.RequestRetention+time.Hour))
		require.NoError(t, err)
		return recent
	}
	recentKey := seed(`INSERT INTO idempotency_keys
		(actor_id, key, action, request_hash, response_code, response_body, created_at)`)
	recentCatalog := seed(`INSERT INTO catalog_mutation_requests
		(actor_id, request_id, operation, request_hash, response_code, response_body, created_at)`)

	removed, err := command.PurgeStoredRequests(context.Background(), q, now)
	require.NoError(t, err)
	assert.EqualValues(t, 2*expired, removed)

	left := func(query string) (ids []uuid.UUID) {
		t.Helper()
		rows, err := commandTestDB.Query(query, actor.StaffID)
		require.NoError(t, err)
		defer rows.Close()
		for rows.Next() {
			var id uuid.UUID
			require.NoError(t, rows.Scan(&id))
			ids = append(ids, id)
		}
		require.NoError(t, rows.Err())
		return ids
	}
	assert.Equal(t, []uuid.UUID{recentKey}, left(`SELECT key FROM idempotency_keys WHERE actor_id = $1`))
	assert.Equal(t, []uuid.UUID{recentCatalog},
		left(`SELECT request_id FROM catalog_mutation_requests WHERE actor_id = $1`))
}

func TestStartRequestCleanupStops(t *testing.T) {
	_, q := newRunner(t, strictPolicy)
	stop := command.StartRequestCleanup(q)

	stopped := make(chan struct{})
	go func() { stop(); close(stopped) }()
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("the cleanup goroutine did not stop")
	}
}
