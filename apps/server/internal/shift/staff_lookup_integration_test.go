//go:build integration

package shift_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/shift"
	"github.com/Mirai3103/open-pos/apps/server/internal/testdb"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// wantSummaries is the expected ledger actor list, in attempt order.
func wantSummaries(actors ...testActor) []shift.StaffSummary {
	out := make([]shift.StaffSummary, len(actors))
	for i, a := range actors {
		out[i] = shift.StaffSummary{
			ID:          a.StaffID,
			DisplayName: "Shift Test " + a.LoginCode,
			LoginCode:   strings.ToUpper(a.LoginCode),
		}
	}
	return out
}

func countedBy(rows []shift.CashCountResponse) []shift.StaffSummary {
	out := make([]shift.StaffSummary, len(rows))
	for i, r := range rows {
		out[i] = r.CountedBy
	}
	return out
}

func observedBy(rows []shift.QRObservationResponse) []shift.StaffSummary {
	out := make([]shift.StaffSummary, len(rows))
	for i, r := range rows {
		out[i] = r.ObservedBy
	}
	return out
}

// TestCurrentClosingShiftBatchesStaffLookups covers the frozen reconciliation
// loader: actors stay in sequence order and more attempts by more staff cost no
// extra queries.
func TestCurrentClosingShiftBatchesStaffLookups(t *testing.T) {
	ctx := context.Background()
	f := newShiftFixture(t)
	startReconciliationExact(t, f)
	observations := shift.NewRecordQRObservationHandler(f.Runner)
	counts := shift.NewRecordCashCountHandler(f.Runner)
	_, _, err := observations.Handle(ctx, f.Cashier.actor(), f.qrObservationCommand(0, 0, uuid.New()))
	require.NoError(t, err)

	counted, counter := testdb.OpenCounted(t, f.DB)
	handler := shift.NewCurrentShiftHandler(shift.NewRunner(counted, sqlc.New(counted)))
	read := func() (shift.ClosingShiftResponse, int64) {
		var res *shift.CurrentShiftResponse
		n := counter.During(func() {
			var err error
			res, err = handler.Handle(ctx, f.Cashier.actor())
			require.NoError(t, err)
		})
		// The response is a tagged union with no accessor, so read it the way a
		// client does.
		body, err := json.Marshal(res)
		require.NoError(t, err)
		var closing shift.ClosingShiftResponse
		require.NoError(t, json.Unmarshal(body, &closing))
		require.Equal(t, shift.StateClosing, closing.State)
		return closing, n
	}

	_, onePerLedger := read()
	require.Positive(t, onePerLedger, "the counter must observe the handler's queries")

	second := newTestActor(t, f.Queries, []string{"CASHIER"}, true)
	third := newTestActor(t, f.Queries, []string{"CASHIER"}, true)
	for _, a := range []testActor{second, third, f.Cashier} {
		_, _, err = counts.Handle(ctx, a.actor(), f.cashCountCommand(500_000, uuid.New()))
		require.NoError(t, err)
		_, _, err = observations.Handle(ctx, a.actor(), f.qrObservationCommand(0, 0, uuid.New()))
		require.NoError(t, err)
	}

	res, fourPerLedger := read()
	assert.Equal(t, onePerLedger, fourPerLedger, "queries must not grow with attempts")
	want := wantSummaries(f.Cashier, second, third, f.Cashier)
	assert.Equal(t, want, countedBy(res.Reconciliation.CashCounts))
	assert.Equal(t, want, observedBy(res.Reconciliation.QRObservations))
	assert.Equal(t, wantSummaries(f.Cashier)[0], res.Reconciliation.Starter)
}

func appendLedgerRows(t *testing.T, db *sql.DB, shiftID uuid.UUID, sequence int, a testActor) {
	t.Helper()
	_, err := db.Exec(`
		INSERT INTO shift_cash_counts (reconciliation_id, sequence, counted_cash_vnd,
		    counted_by_staff_identity_id, counted_staff_access_session_id, counted_at)
		SELECT id, $2, 500000, $3, $4, now() FROM shift_reconciliations WHERE sales_shift_id = $1`,
		shiftID, sequence, a.StaffID, a.SessionID)
	require.NoError(t, err)
	_, err = db.Exec(`
		INSERT INTO shift_qr_observations (reconciliation_id, sequence, observed_received_vnd,
		    observed_refunded_vnd, observed_by_staff_identity_id,
		    observed_staff_access_session_id, observed_at)
		SELECT id, $2, 0, 0, $3, $4, now() FROM shift_reconciliations WHERE sales_shift_id = $1`,
		shiftID, sequence, a.StaffID, a.SessionID)
	require.NoError(t, err)
}

// TestClosedShiftDetailBatchesStaffLookups is the same guarantee for the closed
// history detail, which loads its ledgers separately.
func TestClosedShiftDetailBatchesStaffLookups(t *testing.T) {
	ctx := context.Background()
	f := newShiftFixture(t)
	shiftID, _ := seedClosedShift(t, f.DB, f.Cashier, f.Manager, closedShiftSeed{
		OpenedAt:     tieClosedAt,
		ClosedAt:     soloClosedAt,
		ObservedCash: 500000,
	})

	counted, counter := testdb.OpenCounted(t, f.DB)
	handler := shift.NewGetClosedShiftHandler(shift.NewRunner(counted, sqlc.New(counted)))
	read := func() (shift.ClosedShiftDetailResponse, int64) {
		var res shift.ClosedShiftDetailResponse
		n := counter.During(func() {
			var err error
			res, err = handler.Handle(ctx, f.Manager.actor(), shiftID)
			require.NoError(t, err)
		})
		return res, n
	}

	_, onePerLedger := read()
	require.Positive(t, onePerLedger, "the counter must observe the handler's queries")

	second := newTestActor(t, f.Queries, []string{"CASHIER"}, true)
	third := newTestActor(t, f.Queries, []string{"CASHIER"}, true)
	appendLedgerRows(t, f.DB, shiftID, 2, second)
	appendLedgerRows(t, f.DB, shiftID, 3, third)
	appendLedgerRows(t, f.DB, shiftID, 4, f.Cashier)

	res, fourPerLedger := read()
	assert.Equal(t, onePerLedger, fourPerLedger, "queries must not grow with attempts")
	want := wantSummaries(f.Cashier, second, third, f.Cashier)
	assert.Equal(t, want, countedBy(res.CashCounts))
	assert.Equal(t, want, observedBy(res.QRObservations))
}

// TestStaffSummaryLookupFailsOnMissingStaff keeps the one-row lookup's failure:
// a ledger actor without an identity is an error, never a blank summary.
func TestStaffSummaryLookupFailsOnMissingStaff(t *testing.T) {
	db, q := openShiftTestDB(t)
	known := newTestActor(t, q, []string{"CASHIER"}, true)

	got, err := shift.StaffSummariesByID(context.Background(), sqlc.New(db),
		[]uuid.UUID{known.StaffID, uuid.New()})

	require.ErrorIs(t, err, sql.ErrNoRows)
	assert.Nil(t, got)
}
