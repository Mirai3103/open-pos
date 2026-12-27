package inventory

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
)

// Stock Snapshots (ADR-094) store Current Stock at each local midnight, so a
// stock read sums only the movements since the latest one. They are a cache:
// every committed state of the database satisfies "each snapshot equals the
// full-history computation at its as_of". Two rules keep that true:
//
//   - a transaction that adds, voids or changes a movement calls
//     InvalidateStockSnapshots with the movement's time before it commits;
//   - the snapshot writer works only while no such transaction is in progress.

// StockSnapshotLockID is the advisory lock that separates movement writers
// (shared, until their transaction ends) from the snapshot writer (exclusive).
const StockSnapshotLockID int64 = 739202

const (
	// The first pass waits until the server has settled.
	snapshotInitialDelay = time.Minute
	// A pass with nothing to do is one indexed lookup. The interval bounds how
	// long reads stay slower after a midnight or an invalidation.
	snapshotInterval = 10 * time.Minute
	// snapshotRetryDelay follows a pass that met a movement writer.
	snapshotRetryDelay = 10 * time.Second
)

// ErrStockSnapshotsBusy means a movement writer was in progress; try again later.
var ErrStockSnapshotsBusy = errors.New("stock movements are being written")

// snapshotZone is the store's fixed UTC+7 (ADR-092). It only decides where the
// boundaries fall, never a result: reports aligned to local days start on one.
var snapshotZone = time.FixedZone("UTC+7", 7*60*60)

// nextSnapshotAt is the first local midnight strictly after t.
func nextSnapshotAt(t time.Time) time.Time {
	y, m, d := t.In(snapshotZone).Date()
	return time.Date(y, m, d+1, 0, 0, 0, 0, snapshotZone)
}

// InvalidateStockSnapshots deletes the snapshots that cover a movement at
// changedAt. Every transaction that writes a stock movement must call it, after
// the write or before, with the movement's own time (for a void, the time of
// the movement being voided). q must be bound to that READ COMMITTED
// transaction: the delete has to see what committed while it waited for the lock.
//
// It waits at most for one snapshot step (milliseconds), and normally deletes
// nothing, because a movement recorded now is after every snapshot.
func InvalidateStockSnapshots(ctx context.Context, q *sqlc.Queries, changedAt time.Time) error {
	if err := q.InventoryShareStockSnapshotLock(ctx, StockSnapshotLockID); err != nil {
		return fmt.Errorf("lock stock snapshots: %w", err)
	}
	if err := q.InventoryDeleteStockSnapshotsAfter(ctx, changedAt); err != nil {
		return fmt.Errorf("invalidate stock snapshots: %w", err)
	}
	return nil
}

// RefreshStockSnapshots writes every missing snapshot up to now, oldest first,
// each in its own short transaction, and returns how many boundaries it wrote.
// Invalidation deletes every row after an instant, so the stored boundaries
// never have a hole and the latest one says where to continue. It stops early
// with ErrStockSnapshotsBusy when a movement writer is in progress.
func RefreshStockSnapshots(ctx context.Context, db *sql.DB, now time.Time) (written int, err error) {
	for {
		more, err := writeNextSnapshot(ctx, db, now)
		if err != nil || !more {
			return written, err
		}
		written++
	}
}

func writeNextSnapshot(ctx context.Context, db *sql.DB, now time.Time) (bool, error) {
	// READ COMMITTED, so each statement after the lock sees every writer that
	// committed before the lock was granted.
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return false, fmt.Errorf("begin stock snapshot: %w", err)
	}
	defer tx.Rollback() //nolint:errcheck
	q := sqlc.New(tx)

	locked, err := q.InventoryTryStockSnapshotLock(ctx, StockSnapshotLockID)
	if err != nil {
		return false, fmt.Errorf("lock stock snapshots: %w", err)
	}
	if !locked {
		return false, ErrStockSnapshotsBusy
	}
	last, err := q.InventoryLatestStockSnapshotAt(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		last, err = q.InventoryFirstMovementAt(ctx)
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil // no movement yet
		}
	}
	if err != nil {
		return false, fmt.Errorf("find next stock snapshot: %w", err)
	}
	asOf := nextSnapshotAt(last)
	if asOf.After(now) {
		return false, nil
	}
	rows, err := q.InventoryInsertStockSnapshots(ctx, asOf)
	if err != nil {
		return false, fmt.Errorf("write stock snapshot %s: %w", asOf, err)
	}
	if rows == 0 {
		// asOf is after a non-voided movement, so it covers an Ingredient.
		return false, fmt.Errorf("stock snapshot %s covers no movement", asOf)
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("commit stock snapshot: %w", err)
	}
	return true, nil
}

// StartStockSnapshots keeps the snapshots up to date in the background. The
// returned function cancels a running pass and waits for it to end; call it
// once, before closing the database.
func StartStockSnapshots(db *sql.DB) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		timer := time.NewTimer(snapshotInitialDelay)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			}
			next := snapshotInterval
			written, err := RefreshStockSnapshots(ctx, db, time.Now())
			switch {
			case ctx.Err() != nil:
				return
			case errors.Is(err, ErrStockSnapshotsBusy):
				next = snapshotRetryDelay
			case err != nil:
				slog.Error("stock snapshots failed", "written", written, "error", err)
			case written > 0:
				slog.Info("wrote stock snapshots", "count", written)
			}
			timer.Reset(next)
		}
	}()
	return func() {
		cancel()
		<-done
	}
}
