//go:build integration

package inventory_test

import (
	"context"
	"database/sql"
	"errors"
	"math/rand/v2"
	"sync"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/inventory"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// clearSnapshots empties the cache now and after the test: other tests insert
// movements with raw SQL, which does not invalidate it.
func clearSnapshots(t *testing.T) {
	t.Helper()
	clean := func() {
		_, err := invTestDB.Exec(`DELETE FROM inventory_stock_snapshots`)
		require.NoError(t, err)
	}
	clean()
	t.Cleanup(clean)
}

func refreshSnapshots(t *testing.T, now time.Time) int {
	t.Helper()
	n, err := inventory.RefreshStockSnapshots(context.Background(), invTestDB, now)
	require.NoError(t, err)
	return n
}

func snapshotTimes(t *testing.T) []time.Time {
	t.Helper()
	rows, err := invTestDB.Query(`SELECT DISTINCT as_of FROM inventory_stock_snapshots ORDER BY as_of`)
	require.NoError(t, err)
	defer rows.Close()
	var out []time.Time
	for rows.Next() {
		var at time.Time
		require.NoError(t, rows.Scan(&at))
		out = append(out, at)
	}
	require.NoError(t, rows.Err())
	return out
}

func allIngredientIDs(t *testing.T) []uuid.UUID {
	t.Helper()
	ings, err := queries().InventoryListIngredients(context.Background())
	require.NoError(t, err)
	ids := make([]uuid.UUID, len(ings))
	for i, ing := range ings {
		ids[i] = ing.ID
	}
	return ids
}

// requireSnapshotsMatchFullHistory checks the invariant itself: at every
// stored boundary, reading the snapshot gives the full-history result. The
// boundaries must also be consecutive local days.
func requireSnapshotsMatchFullHistory(t *testing.T) {
	t.Helper()
	ids := allIngredientIDs(t)
	times := snapshotTimes(t)
	for i, at := range times {
		requireStockMatchesFullHistory(t, ids, at)
		if i > 0 {
			require.Equal(t, 24*time.Hour, at.Sub(times[i-1]), "no hole before %s", at)
		}
	}
}

// ledgerTx runs fn in a transaction with foreign keys off, so a Consumption
// Record needs no Order, then invalidates from the instant fn returns.
func ledgerTx(t *testing.T, fn func(tx *sql.Tx) time.Time) {
	t.Helper()
	ctx := context.Background()
	tx, err := invTestDB.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = tx.Exec(`SET LOCAL session_replication_role = replica`)
	require.NoError(t, err)
	changedAt := fn(tx)
	require.NoError(t, inventory.InvalidateStockSnapshots(ctx, sqlc.New(tx), changedAt))
	require.NoError(t, tx.Commit())
}

func txExec(t *testing.T, tx *sql.Tx, query string, args ...any) {
	t.Helper()
	_, err := tx.Exec(query, args...)
	require.NoError(t, err)
}

type ledgerRef struct {
	id uuid.UUID
	at time.Time
}

// randomLedger writes random movements of a fixed set of Ingredients.
type randomLedger struct {
	t           *testing.T
	rng         *rand.Rand
	actor       command.Actor
	start       time.Time
	days        int
	set         []uuid.UUID // may get every kind of movement, SETs included
	neverSet    []uuid.UUID // every kind except a SET
	salesOnly   []uuid.UUID // sales only: never a baseline
	receipts    []ledgerRef
	productions []ledgerRef
	sales       []ledgerRef
}

func (l *randomLedger) pick(sets ...[]uuid.UUID) uuid.UUID {
	var all []uuid.UUID
	for _, s := range sets {
		all = append(all, s...)
	}
	return all[l.rng.IntN(len(all))]
}

// at is a random instant: often exactly a local midnight, or on a coarse grid
// so that movements share instants with each other and with SETs.
func (l *randomLedger) at() time.Time {
	day := l.start.AddDate(0, 0, l.rng.IntN(l.days))
	switch l.rng.IntN(6) {
	case 0:
		return day
	case 1:
		return day.Add(-time.Microsecond)
	default:
		return day.Add(time.Duration(l.rng.IntN(8)) * 3 * time.Hour)
	}
}

func (l *randomLedger) qty() float64 { return float64(1+l.rng.IntN(5_000_000)) / 1000 }

func (l *randomLedger) step() {
	t, manual := l.t, [][]uuid.UUID{l.set, l.neverSet}
	id, at, qty := uuid.New(), l.at(), l.qty()
	switch op := l.rng.IntN(10); op {
	case 0, 1:
		ing := l.pick(manual...)
		ledgerTx(t, func(tx *sql.Tx) time.Time {
			txExec(t, tx, `INSERT INTO inventory_stock_receipts (id, occurred_at, actor_staff_identity_id)
				VALUES ($1, $2, $3)`, id, at, l.actor.StaffID)
			txExec(t, tx, `INSERT INTO inventory_stock_receipt_lines
				(receipt_id, ingredient_id, quantity, unit_code, stock_quantity, amount_vnd, position)
				VALUES ($1, $2, $3, 'g', $3, 1000, 0)`, id, ing, qty)
			return at
		})
		l.receipts = append(l.receipts, ledgerRef{id, at})
	case 2:
		out, in := l.pick(manual...), l.pick(manual...)
		ledgerTx(t, func(tx *sql.Tx) time.Time {
			txExec(t, tx, `INSERT INTO inventory_batch_productions
				(id, ingredient_id, batches, yield_stock_quantity, actor_staff_identity_id, recorded_at)
				VALUES ($1, $2, 1, $3, $4, $5)`, id, in, qty, l.actor.StaffID, at)
			txExec(t, tx, `INSERT INTO inventory_batch_production_lines
				(production_id, ingredient_id, ingredient_name, stock_quantity) VALUES ($1, $2, 'x', $3)`, id, out, l.qty())
			return at
		})
		l.productions = append(l.productions, ledgerRef{id, at})
	case 3:
		mode, ing := inventory.ModeSet, l.pick(l.set)
		if l.rng.IntN(3) == 0 {
			mode, ing = inventory.ModeDelta, l.pick(manual...)
		}
		ledgerTx(t, func(tx *sql.Tx) time.Time {
			txExec(t, tx, `INSERT INTO inventory_stock_adjustments
				(ingredient_id, mode, quantity, unit_code, stock_delta, target_stock_quantity, reason,
				 actor_staff_identity_id, recorded_at)
				VALUES ($1, $2, $3, 'g', CASE WHEN $2 = 'DELTA' THEN -$3::numeric END,
				        CASE WHEN $2 = 'SET' THEN $3::numeric END, 'OPENING', $4, $5)`,
				ing, mode, qty, l.actor.StaffID, at)
			return at
		})
	case 4, 5, 6, 7:
		ledgerTx(t, func(tx *sql.Tx) time.Time {
			txExec(t, tx, `INSERT INTO inventory_consumptions
				(id, preparation_unit_id, menu_item_id, cost_status, cost_total_vnd, recorded_at)
				VALUES ($1, $2, $3, 'NONE', 0, $4)`, id, uuid.New(), uuid.New(), at)
			for _, ing := range []uuid.UUID{l.pick(l.set), l.pick(l.neverSet), l.pick(l.salesOnly)} {
				txExec(t, tx, `INSERT INTO inventory_consumption_lines
					(consumption_id, ingredient_id, ingredient_name, ingredient_kind, stock_unit_code, quantity)
					VALUES ($1, $2, 'x', 'RAW', 'g', $3)`, id, ing, l.qty())
			}
			return at
		})
		l.sales = append(l.sales, ledgerRef{id, at})
	default:
		l.void()
	}
}

func (l *randomLedger) void() {
	take := func(refs *[]ledgerRef) (ledgerRef, bool) {
		if len(*refs) == 0 {
			return ledgerRef{}, false
		}
		i := l.rng.IntN(len(*refs))
		ref := (*refs)[i]
		*refs = append((*refs)[:i], (*refs)[i+1:]...)
		return ref, true
	}
	const voidDocument = ` SET voided_at = now(), voided_by_staff_identity_id = $2, void_reason = 'x' WHERE id = $1`
	switch l.rng.IntN(3) {
	case 0:
		if ref, ok := take(&l.receipts); ok {
			ledgerTx(l.t, func(tx *sql.Tx) time.Time {
				txExec(l.t, tx, `UPDATE inventory_stock_receipts`+voidDocument, ref.id, l.actor.StaffID)
				return ref.at
			})
		}
	case 1:
		if ref, ok := take(&l.productions); ok {
			ledgerTx(l.t, func(tx *sql.Tx) time.Time {
				txExec(l.t, tx, `UPDATE inventory_batch_productions`+voidDocument, ref.id, l.actor.StaffID)
				return ref.at
			})
		}
	default:
		if ref, ok := take(&l.sales); ok {
			ledgerTx(l.t, func(tx *sql.Tx) time.Time {
				txExec(l.t, tx, `UPDATE inventory_consumptions SET status = 'VOIDED', voided_at = now() WHERE id = $1`, ref.id)
				return ref.at
			})
		}
	}
}

// TestSnapshotsMatchFullHistory writes random histories in random time order,
// with voids, SETs, never-counted and sales-only Ingredients, refreshes the
// snapshots at random moments, and compares every read with the full-history
// computation.
func TestSnapshotsMatchFullHistory(t *testing.T) {
	for _, seed := range []uint64{1, 2, 3, 4, 5} {
		t.Run("", func(t *testing.T) {
			t.Logf("seed %d", seed)
			clearSnapshots(t)
			c, actor := newCommands(), seedActor(t, "MANAGER")
			raw := func(n int) []uuid.UUID {
				ids := make([]uuid.UUID, n)
				for i := range ids {
					ids[i] = createIngredient(t, c, actor, uniqueName("Ngẫu nhiên"), inventory.KindRaw, "g").ID
				}
				return ids
			}
			l := &randomLedger{
				t: t, rng: rand.New(rand.NewPCG(seed, 60)), actor: actor,
				start: time.Date(2026, time.March, 1, 0, 0, 0, 0, pinLoc), days: 15,
				set: raw(3), neverSet: raw(2), salesOnly: raw(1),
			}
			untouched := raw(1)
			ids := append(append(append(untouched, l.set...), l.neverSet...), l.salesOnly...)
			usedSnapshot := 0
			for i := range 250 {
				l.step()
				if i%7 == 0 {
					refreshSnapshots(t, l.at().Add(time.Hour))
				}
				if i%5 == 0 {
					until := l.at().Add(time.Duration(l.rng.IntN(3)-1) * time.Microsecond)
					if times := snapshotTimes(t); len(times) > 0 && !times[0].After(until) {
						usedSnapshot++
					}
					requireStockMatchesFullHistory(t, ids, until)
				}
			}
			assert.Greater(t, usedSnapshot, 10, "the reads must exercise snapshots")
			refreshSnapshots(t, l.start.AddDate(0, 0, l.days+2))
			requireSnapshotsMatchFullHistory(t)
			requireStockMatchesFullHistory(t, ids, time.Now())
		})
	}
}

// TestEveryStockWriteInvalidatesSnapshots writes snapshots for days that have
// not started yet, so that each real command records or voids a movement that
// existing snapshots cover, and checks that none of them survives.
func TestEveryStockWriteInvalidatesSnapshots(t *testing.T) {
	ctx := context.Background()
	clearSnapshots(t)
	env := newInvEnv(t)
	env.SetFeature(t, true)
	defer env.SetFeature(t, false)
	c, m, powder := env.Commands, env.Manager, env.Ing.Powder.ID

	var receipt inventory.ReceiptResponse
	var production inventory.ProductionResponse
	var unit uuid.UUID
	// Seed a movement older than twoDaysAgo so the first write ("set") already
	// has covering snapshots, and snapshots exist between twoDaysAgo and now
	// (catching invalidation that mistakenly uses RecordedAt instead of OccurredAt).
	pinReceipt(t, m, powder, time.Now().Add(-96*time.Hour), 1000, false)
	twoDaysAgo := time.Now().Add(-48 * time.Hour)
	adjust := func(mode string, qty float64) error {
		_, _, err := c.RecordAdjustment(ctx, m, inventory.RecordAdjustmentCommand{
			RequestID: uuid.New(), IngredientID: powder, Mode: mode, Quantity: qty, Unit: code("g"),
			Reason: inventory.ReasonOpening,
		})
		return err
	}
	writes := []struct {
		name string
		do   func() error
		at   func() time.Time // the movement's time; nil: now
	}{
		{"set", func() error { return adjust(inventory.ModeSet, 5000) }, nil},
		{"delta", func() error { return adjust(inventory.ModeDelta, -20) }, nil},
		{"backdated receipt", func() (err error) {
			_, receipt, err = c.RecordReceipt(ctx, m, inventory.RecordReceiptCommand{
				RequestID: uuid.New(), OccurredAt: &twoDaysAgo,
				Lines: []inventory.ReceiptLineInput{{IngredientID: powder, Quantity: 1, Unit: code("kg"), AmountVND: 250000}},
			})
			return err
		}, func() time.Time { return twoDaysAgo }},
		{"void receipt", func() error {
			_, _, err := c.VoidReceipt(ctx, m, inventory.VoidCommand{RequestID: uuid.New(), ID: receipt.ID, Reason: "Nhập nhầm"})
			return err
		}, func() time.Time { return twoDaysAgo }},
		{"production", func() (err error) {
			_, production, err = c.RecordProduction(ctx, m, inventory.RecordProductionCommand{
				RequestID: uuid.New(), IngredientID: env.Ing.Base.ID, Batches: 1,
			})
			return err
		}, nil},
		{"void production", func() error {
			_, _, err := c.VoidProduction(ctx, m, inventory.VoidCommand{RequestID: uuid.New(), ID: production.ID, Reason: "Làm hỏng"})
			return err
		}, nil},
		{"sale", func() error { unit = env.Submit(t, env.Menu.CoffeeID, nil, nil, 1)[0].ID; return nil }, nil},
		{"cancelled sale", func() error { env.Cancel(t, unit); return nil }, nil},
	}
	for _, w := range writes {
		t.Run(w.name, func(t *testing.T) {
			future := time.Now().Add(72 * time.Hour)
			refreshSnapshots(t, future)
			times := snapshotTimes(t)
			require.NotEmpty(t, times)
			require.True(t, times[len(times)-1].After(time.Now()), "a snapshot must cover the write")
			require.NoError(t, w.do())
			at := time.Now()
			if w.at != nil {
				at = w.at()
			}
			for _, asOf := range snapshotTimes(t) {
				assert.False(t, asOf.After(at), "snapshot %s covers a movement at %s", asOf, at)
			}
			refreshSnapshots(t, future)
			requireSnapshotsMatchFullHistory(t)
			requireStockMatchesFullHistory(t, allIngredientIDs(t), future)
		})
	}
}

// insertDelta records a DELTA at an explicit instant inside tx.
func insertDelta(ctx context.Context, tx *sql.Tx, actor command.Actor, ing uuid.UUID, at time.Time) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO inventory_stock_adjustments
		(ingredient_id, mode, quantity, unit_code, stock_delta, reason, actor_staff_identity_id, recorded_at)
		VALUES ($1, 'DELTA', 7, 'g', 7, 'OPENING', $2, $3)`, ing, actor.StaffID, at)
	return err
}

// TestSnapshotWriterStepsAsideForAMovementWriter: while a transaction holding an
// uncommitted movement is open, no snapshot that would miss it can be written.
func TestSnapshotWriterStepsAsideForAMovementWriter(t *testing.T) {
	ctx := context.Background()
	clearSnapshots(t)
	actor := seedActor(t, "MANAGER")
	ing := createIngredient(t, newCommands(), actor, uniqueName("Đua"), inventory.KindRaw, "g").ID
	old := time.Date(2026, time.May, 1, 9, 0, 0, 0, pinLoc)
	pinAdjustment(t, actor, ing, inventory.ModeDelta, old, 1)

	tx, err := invTestDB.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	require.NoError(t, insertDelta(ctx, tx, actor, ing, old.Add(time.Hour)))
	require.NoError(t, inventory.InvalidateStockSnapshots(ctx, sqlc.New(tx), old.Add(time.Hour)))

	written, err := inventory.RefreshStockSnapshots(ctx, invTestDB, time.Now())
	require.ErrorIs(t, err, inventory.ErrStockSnapshotsBusy)
	assert.Zero(t, written)

	require.NoError(t, tx.Commit())
	assert.Positive(t, refreshSnapshots(t, time.Now()))
	requireStockMatchesFullHistory(t, []uuid.UUID{ing}, time.Now())
}

// TestMovementWriterSeesASnapshotCommittedWhileItWaited: a writer that inserted
// its movement before the snapshot was computed waits for the snapshot
// writer, then deletes the snapshot that missed it.
func TestMovementWriterSeesASnapshotCommittedWhileItWaited(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	clearSnapshots(t)
	actor := seedActor(t, "MANAGER")
	ing := createIngredient(t, newCommands(), actor, uniqueName("Đua"), inventory.KindRaw, "g").ID
	old := time.Date(2026, time.May, 1, 9, 0, 0, 0, pinLoc)
	asOf := time.Date(2026, time.May, 2, 0, 0, 0, 0, pinLoc)
	pinAdjustment(t, actor, ing, inventory.ModeDelta, old, 1)

	writer, err := invTestDB.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = writer.Rollback() }()
	var writerPID int
	require.NoError(t, writer.QueryRowContext(ctx, `SELECT pg_backend_pid()`).Scan(&writerPID))
	require.NoError(t, insertDelta(ctx, writer, actor, ing, old.Add(time.Hour)))

	snapshots, err := invTestDB.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = snapshots.Rollback() }()
	sq := sqlc.New(snapshots)
	locked, err := sq.InventoryTryStockSnapshotLock(ctx, inventory.StockSnapshotLockID)
	require.NoError(t, err)
	require.True(t, locked)
	rows, err := sq.InventoryInsertStockSnapshots(ctx, asOf)
	require.NoError(t, err)
	require.Positive(t, rows)

	invalidated := make(chan error, 1)
	go func() { invalidated <- inventory.InvalidateStockSnapshots(ctx, sqlc.New(writer), old.Add(time.Hour)) }()
	require.Eventually(t, func() bool {
		var waiting bool
		err := invTestDB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM pg_locks
			WHERE pid = $1 AND locktype = 'advisory' AND NOT granted)`, writerPID).Scan(&waiting)
		return err == nil && waiting
	}, 10*time.Second, 10*time.Millisecond, "the movement writer waits for the snapshot writer")

	require.NoError(t, snapshots.Commit())
	require.NoError(t, <-invalidated)
	require.NoError(t, writer.Commit())
	assert.Empty(t, snapshotTimes(t), "the snapshot that missed the movement is gone")
	requireStockMatchesFullHistory(t, []uuid.UUID{ing}, time.Now())
}

// TestConcurrentWritesKeepSnapshotsCorrect runs overlapping writers against a
// busy snapshot writer. Every invalidation deletes the same rows, so it also
// shows that two of them do not deadlock.
func TestConcurrentWritesKeepSnapshotsCorrect(t *testing.T) {
	ctx := context.Background()
	clearSnapshots(t)
	actor := seedActor(t, "MANAGER")
	ing := createIngredient(t, newCommands(), actor, uniqueName("Đua"), inventory.KindRaw, "g").ID
	start := time.Date(2026, time.May, 1, 0, 0, 0, 0, pinLoc)
	end := start.AddDate(0, 0, 12)
	pinAdjustment(t, actor, ing, inventory.ModeDelta, start, 1)

	const writers, writes = 4, 40
	errs := make(chan error, writers+1)
	var wg sync.WaitGroup
	for w := range writers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rng := rand.New(rand.NewPCG(uint64(w), 60))
			for range writes {
				at := start.Add(time.Duration(rng.IntN(12*24)) * time.Hour)
				err := func() error {
					tx, err := invTestDB.BeginTx(ctx, nil)
					if err != nil {
						return err
					}
					defer func() { _ = tx.Rollback() }()
					if err := insertDelta(ctx, tx, actor, ing, at); err != nil {
						return err
					}
					if err := inventory.InvalidateStockSnapshots(ctx, sqlc.New(tx), at); err != nil {
						return err
					}
					return tx.Commit()
				}()
				if err != nil {
					errs <- err
					return
				}
			}
		}()
	}
	writing := make(chan struct{})
	refreshed := make(chan int, 1)
	go func() {
		total := 0
		defer func() { refreshed <- total }()
		for {
			n, err := inventory.RefreshStockSnapshots(ctx, invTestDB, end)
			total += n
			if err != nil && !errors.Is(err, inventory.ErrStockSnapshotsBusy) {
				errs <- err
				return
			}
			select {
			case <-writing:
				return
			default:
			}
		}
	}()
	wg.Wait()
	close(writing)
	t.Logf("%d snapshots written while movements were", <-refreshed)
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
	refreshSnapshots(t, end)
	require.NotEmpty(t, snapshotTimes(t))
	requireSnapshotsMatchFullHistory(t)
}

func TestStartStockSnapshotsStops(t *testing.T) {
	stop := inventory.StartStockSnapshots(invTestDB)

	stopped := make(chan struct{})
	go func() { stop(); close(stopped) }()
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("the stock snapshot goroutine did not stop")
	}
}
