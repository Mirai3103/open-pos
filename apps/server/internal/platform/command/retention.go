package command

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
)

const (
	// RequestRetention is how long a stored request can still be replayed.
	// Clients retry within minutes; a request sent again after this runs as a
	// new one (ADR-082).
	RequestRetention = 30 * 24 * time.Hour

	purgeBatchSize = 1000
	// The first purge waits until the server has settled. It still runs daily
	// on a cafe machine that is switched off every night.
	purgeInitialDelay = time.Minute
	purgeInterval     = 24 * time.Hour
)

// PurgeStoredRequests deletes the stored requests of every slice that are older
// than RequestRetention at now, and returns how many it deleted.
func PurgeStoredRequests(ctx context.Context, q *sqlc.Queries, now time.Time) (int64, error) {
	cutoff := now.Add(-RequestRetention)

	keys, err := purgeInBatches(func() (int64, error) {
		return q.DeleteIdempotencyKeysBefore(ctx, sqlc.DeleteIdempotencyKeysBeforeParams{
			Cutoff: cutoff, BatchSize: purgeBatchSize,
		})
	})
	if err != nil {
		return keys, fmt.Errorf("purge idempotency keys: %w", err)
	}
	catalog, err := purgeInBatches(func() (int64, error) {
		return q.DeleteCatalogMutationRequestsBefore(ctx, sqlc.DeleteCatalogMutationRequestsBeforeParams{
			Cutoff: cutoff, BatchSize: purgeBatchSize,
		})
	})
	if err != nil {
		return keys + catalog, fmt.Errorf("purge catalog requests: %w", err)
	}
	return keys + catalog, nil
}

func purgeInBatches(deleteBatch func() (int64, error)) (total int64, err error) {
	for {
		n, err := deleteBatch()
		total += n
		if err != nil || n < purgeBatchSize {
			return total, err
		}
	}
}

// StartRequestCleanup purges expired stored requests in the background, daily.
// The returned function cancels a running purge and waits for it to end; call
// it once, before closing the database.
func StartRequestCleanup(q *sqlc.Queries) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		timer := time.NewTimer(purgeInitialDelay)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			}
			removed, err := PurgeStoredRequests(ctx, q, time.Now())
			switch {
			case ctx.Err() != nil:
				return
			case err != nil:
				slog.Error("stored request cleanup failed", "removed", removed, "error", err)
			case removed > 0:
				slog.Info("removed expired stored requests", "count", removed)
			}
			timer.Reset(purgeInterval)
		}
	}()
	return func() {
		cancel()
		<-done
	}
}
