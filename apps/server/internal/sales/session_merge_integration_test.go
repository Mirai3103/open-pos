//go:build integration

package sales_test

import (
	"context"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/preparation"
	"github.com/Mirai3103/open-pos/apps/server/internal/sales"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// orderedDineIn opens a Dine-in Session on the table, adds one unit of the
// item, commits and submits it: a Session with an Order, one OPEN Check and
// the item's price as the charge.
func (e *salesEnv) orderedDineIn(t *testing.T, tableID, itemID uuid.UUID) sales.ServiceSessionResponse {
	t.Helper()
	session := e.StartDineIn(t, tableID)
	e.AddDraftItem(t, session.ID, itemID, nil)
	e.Commit(t, session.ID)
	return e.Submit(t, session.ID)
}

// mergeSessionsWithRequestID merges the absorbed Session into the survivor
// under a caller-chosen request id, returning the projection, HTTP status and
// error untouched.
func (e *salesEnv) mergeSessionsWithRequestID(t *testing.T, absorbedID, intoID, requestID uuid.UUID,
) (sales.ServiceSessionResponse, int, error) {
	t.Helper()
	status, resp, err := sales.NewMergeServiceSessionsHandler(e.Runner).
		Handle(context.Background(), e.Actor, sales.MergeServiceSessionsCommand{
			RequestID:            requestID,
			ServiceSessionID:     absorbedID,
			IntoServiceSessionID: intoID,
		})
	if err != nil {
		status, err = mapErrorStatus(err)
	}
	return resp, status, err
}

// mergeSessions merges the absorbed Session into the survivor with a fresh
// request id, mirroring mergeChecks.
func (e *salesEnv) mergeSessions(t *testing.T, absorbedID, intoID uuid.UUID,
) (sales.ServiceSessionResponse, int, error) {
	t.Helper()
	return e.mergeSessionsWithRequestID(t, absorbedID, intoID, uuid.New())
}

// openChecks returns the projection's OPEN Checks.
func openChecks(session sales.ServiceSessionResponse) []sales.CheckResponse {
	var open []sales.CheckResponse
	for _, check := range session.Checks {
		if check.State == sales.CheckStateOpen {
			open = append(open, check)
		}
	}
	return open
}

func (e *salesEnv) countRows(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	require.NoError(t, e.DB.QueryRow(query, args...).Scan(&n))
	return n
}

// requireShiftClosureBlockers reads the global Shift closure blockers and
// requires exactly the given counts of unsettled Checks and active Service
// Sessions, and no other blocker. A merged Session and a merged Check count as
// terminal, so only the survivor and its one open Check may hold the Shift open.
func (e *salesEnv) requireShiftClosureBlockers(t *testing.T, unsettledChecks, activeSessions int64) {
	t.Helper()
	blockers, err := e.Queries.GetGlobalShiftClosureBlockers(context.Background())
	require.NoError(t, err)
	require.Equal(t, sqlc.GetGlobalShiftClosureBlockersRow{
		UnsettledCheckCount:       unsettledChecks,
		ActiveServiceSessionCount: activeSessions,
	}, blockers)
}

func tableNames(session sales.ServiceSessionResponse) []string {
	names := make([]string, 0, len(session.Tables))
	for _, table := range session.Tables {
		names = append(names, table.Name)
	}
	return names
}

func TestSessionMergeMovesEverything(t *testing.T) {
	env := newSalesEnv(t)
	tableA := seedTable(t, env.DB, "Bàn 2")
	b := env.orderedDineIn(t, env.TableID, env.CoffeeID)
	a := env.orderedDineIn(t, tableA, env.TeaID)
	aCheckID := env.soleCheckID(t, a.ID)
	releasedBefore := env.countAuditEvents(t, sales.EventTableAssignmentReleased)
	createdBefore := env.countAuditEvents(t, sales.EventTableAssignmentCreated)

	got, status, err := env.mergeSessions(t, a.ID, b.ID)
	require.NoError(t, err)
	require.Equal(t, 200, status)

	require.Equal(t, b.ID, got.ID, "the response is the survivor's")
	require.Len(t, got.Checks, 2)
	open := openChecks(got)
	require.Len(t, open, 1)
	require.Equal(t, int64(45000), open[0].ChargeVND)
	require.Len(t, open[0].Allocations, 2)
	folded := env.findCheck(t, got, aCheckID)
	require.Equal(t, sales.CheckStateMerged, folded.State)
	require.Equal(t, int64(0), folded.ChargeVND)
	require.NotNil(t, folded.MergedIntoCheckID)
	require.Equal(t, open[0].ID, *folded.MergedIntoCheckID)
	require.Len(t, got.Orders, 2)
	require.Len(t, got.PreparationUnits, 2)
	require.Equal(t, []string{"Bàn 1", "Bàn 2"}, tableNames(got))

	absorbed := env.GetSessionOK(t, a.ID)
	require.Equal(t, sales.StateMerged, absorbed.State)
	require.NotNil(t, absorbed.MergedIntoServiceSessionID)
	require.Equal(t, b.ID, *absorbed.MergedIntoServiceSessionID)
	require.Empty(t, absorbed.Tables, "the absorbed Session holds no Table any more")
	require.Nil(t, got.MergedIntoServiceSessionID)

	require.Equal(t, 1, env.countRows(t, `SELECT count(*) FROM session_merges`))
	require.Equal(t, 1, env.countAuditEvents(t, sales.EventServiceSessionMerged))
	require.Equal(t, releasedBefore+1, env.countAuditEvents(t, sales.EventTableAssignmentReleased))
	require.Equal(t, createdBefore+1, env.countAuditEvents(t, sales.EventTableAssignmentCreated))

	env.requireShiftClosureBlockers(t, 1, 1) // the survivor and its one open Check; the merged Session is terminal
	_, _, err = env.payCash(t, open[0].ID, 45000, 45000)
	require.NoError(t, err)
	env.FulfillAll(t, b.ID)
	sale := env.Close(t, b.ID)
	require.Equal(t, b.ID, sale.ServiceSessionID)
	require.Equal(t, 1, env.countRows(t, `SELECT count(*) FROM completed_sales`))

	_, _, err = env.TryClose(t, a.ID)
	require.ErrorIs(t, err, sales.ErrServiceSessionClosed)
	env.requireShiftClosureBlockers(t, 0, 0) // a merged Session never blocks the Shift closing
}

func TestSessionMergeRecordsTheMoveAndAuditsIt(t *testing.T) {
	env := newSalesEnv(t)
	tableA := seedTable(t, env.DB, "Bàn 2")
	b := env.orderedDineIn(t, env.TableID, env.CoffeeID)
	a := env.orderedDineIn(t, tableA, env.TeaID)
	aCheckID := env.soleCheckID(t, a.ID)
	aOrderID := a.Orders[0].ID
	var aDraftID uuid.UUID
	require.NoError(t, env.DB.QueryRow(
		`SELECT id FROM order_drafts WHERE service_session_id = $1`, a.ID).Scan(&aDraftID))

	got, _, err := env.mergeSessions(t, a.ID, b.ID)
	require.NoError(t, err)
	open := openChecks(got)
	require.Len(t, open, 1)

	var absorbedNumber string
	var survivor, actorID, accessSessionID, shiftID uuid.UUID
	var movedChecks, foldedChecks, movedOrders, movedDrafts string
	require.NoError(t, env.DB.QueryRow(`
		SELECT surviving_service_session_id, absorbed_service_number,
		       actor_staff_identity_id, staff_access_session_id, sales_shift_id,
		       to_json(moved_check_ids)::text, to_json(folded_check_ids)::text,
		       to_json(moved_order_ids)::text, to_json(moved_order_draft_ids)::text
		FROM session_merges WHERE absorbed_service_session_id = $1`, a.ID).
		Scan(&survivor, &absorbedNumber, &actorID, &accessSessionID, &shiftID,
			&movedChecks, &foldedChecks, &movedOrders, &movedDrafts))
	require.Equal(t, b.ID, survivor)
	require.Equal(t, a.ServiceNumber, absorbedNumber)
	require.Equal(t, env.Actor.StaffID, actorID)
	require.Equal(t, env.Actor.SessionID, accessSessionID)
	require.Equal(t, env.ShiftID, shiftID)
	require.JSONEq(t, `["`+aCheckID.String()+`"]`, movedChecks)
	require.JSONEq(t, `["`+aCheckID.String()+`"]`, foldedChecks)
	require.JSONEq(t, `["`+aOrderID.String()+`"]`, movedOrders)
	require.JSONEq(t, `["`+aDraftID.String()+`"]`, movedDrafts)

	var mergeID uuid.UUID
	require.NoError(t, env.DB.QueryRow(
		`SELECT id FROM session_merges WHERE absorbed_service_session_id = $1`, a.ID).Scan(&mergeID))
	auditField := func(field string) string {
		var value string
		require.NoError(t, env.DB.QueryRow(
			`SELECT details->>$1 FROM audit_events WHERE event_type = $2`,
			field, sales.EventServiceSessionMerged).Scan(&value))
		return value
	}
	require.Equal(t, a.ID.String(), auditField("absorbed_service_session_id"))
	require.Equal(t, b.ID.String(), auditField("surviving_service_session_id"))
	require.Equal(t, mergeID.String(), auditField("session_merge_id"))
	require.Equal(t, "45000", auditField("surviving_open_check_charge_vnd"))
	for _, field := range []string{"moved_check_ids", "folded_check_ids"} {
		require.Equal(t, 1, env.countRows(t, `
			SELECT jsonb_array_length(details->$1) FROM audit_events WHERE event_type = $2`,
			field, sales.EventServiceSessionMerged))
	}
	require.Equal(t, 1, env.countRows(t, `
		SELECT jsonb_array_length(details->'moved_order_ids') FROM audit_events
		WHERE event_type = $1 AND details->'moved_order_ids' ? $2`,
		sales.EventServiceSessionMerged, aOrderID.String()))
}

func TestSessionMergeFoldsACancelledItem(t *testing.T) {
	env := newSalesEnv(t)
	ctx := context.Background()
	tableA := seedTable(t, env.DB, "Bàn 2")
	b := env.orderedDineIn(t, env.TableID, env.CoffeeID)

	a := env.StartDineIn(t, tableA)
	env.AddDraftItem(t, a.ID, env.TeaID, nil)
	env.AddDraftItem(t, a.ID, env.TeaID, nil)
	env.Commit(t, a.ID)
	a = env.Submit(t, a.ID)
	require.Len(t, a.PreparationUnits, 2)

	_, _, err := preparation.NewCancelUnitsHandler(preparation.NewRunner(env.DB, env.Queries)).
		Handle(ctx, prepActor(env.Actor), preparation.CancelUnitsCommand{
			RequestID:          uuid.New(),
			PreparationUnitIDs: []uuid.UUID{a.PreparationUnits[0].ID},
			Kind:               preparation.CancelKindCancellation,
			Reason:             preparation.ReasonCustomerRequest,
		})
	require.NoError(t, err)
	require.Equal(t, int64(20000), env.checkCharge(t, env.soleCheckID(t, a.ID)))

	got, _, err := env.mergeSessions(t, a.ID, b.ID)
	require.NoError(t, err)
	open := openChecks(got)
	require.Len(t, open, 1)
	require.Equal(t, int64(25000+20000), open[0].ChargeVND, "A's net charge joins B's")
	require.Equal(t, int64(25000+20000), env.checkCharge(t, open[0].ID))

	var adjustedCheckID uuid.UUID
	require.NoError(t, env.DB.QueryRow(
		`SELECT check_id FROM charge_adjustments WHERE kind = 'CANCELLATION'`).Scan(&adjustedCheckID))
	require.Equal(t, open[0].ID, adjustedCheckID)
	require.Len(t, open[0].ChargeAdjustments, 1)
	require.Equal(t, 0, env.countRows(t, `
		SELECT count(*) FROM charge_adjustments ca
		JOIN checks c ON c.id = ca.check_id WHERE c.state = 'MERGED'`))
}

func TestSessionMergeKeepsASettledCheck(t *testing.T) {
	env := newSalesEnv(t)
	tableA := seedTable(t, env.DB, "Bàn 2")
	b := env.orderedDineIn(t, env.TableID, env.CoffeeID)
	a := env.orderedDineIn(t, tableA, env.TeaID)
	aCheckID := env.soleCheckID(t, a.ID)
	_, _, err := env.payCash(t, aCheckID, 20000, 20000)
	require.NoError(t, err)
	bCheckID := env.soleCheckID(t, b.ID)

	got, _, err := env.mergeSessions(t, a.ID, b.ID)
	require.NoError(t, err)

	settled := env.findCheck(t, got, aCheckID)
	require.Equal(t, sales.CheckStateSettled, settled.State)
	require.Len(t, settled.Payments, 1)
	require.Equal(t, int64(20000), settled.ChargeVND)
	open := openChecks(got)
	require.Len(t, open, 1)
	require.Equal(t, bCheckID, open[0].ID)
	require.Equal(t, int64(25000), open[0].ChargeVND, "B's open Check is unchanged")
	require.Equal(t, 1, env.countPayments(t, aCheckID))
}

func TestSessionMergeIntoSettledSurvivorKeepsAbsorbedCheckOpen(t *testing.T) {
	env := newSalesEnv(t)
	tableA := seedTable(t, env.DB, "Bàn 2")
	b := env.orderedDineIn(t, env.TableID, env.CoffeeID)
	a := env.orderedDineIn(t, tableA, env.TeaID)
	aCheckID := env.soleCheckID(t, a.ID)
	bCheckID := env.soleCheckID(t, b.ID)
	_, _, err := env.payCash(t, bCheckID, 25000, 25000)
	require.NoError(t, err)

	got, _, err := env.mergeSessions(t, a.ID, b.ID)
	require.NoError(t, err)

	open := openChecks(got)
	require.Len(t, open, 1, "the absorbed Check stays the one open Check")
	require.Equal(t, aCheckID, open[0].ID)
	require.Equal(t, int64(20000), open[0].ChargeVND)
	require.Equal(t, sales.CheckStateSettled, env.findCheck(t, got, bCheckID).State)

	_, _, err = env.payCash(t, aCheckID, 20000, 20000)
	require.NoError(t, err, "collection works on the Check that moved")
	env.FulfillAll(t, b.ID)
	env.Close(t, b.ID)
}

// TestSessionMergeFoldsEveryAbsorbedOpenCheck gives the absorbed Session two
// open Checks (a split bill) and merges it twice over: into a survivor with an
// open Check, and into one whose bill is settled. Either way exactly one open
// Check remains and the charges add up to the last dong.
func TestSessionMergeFoldsEveryAbsorbedOpenCheck(t *testing.T) {
	splitBill := func(t *testing.T, env *salesEnv, tableID uuid.UUID) (sales.ServiceSessionResponse, []uuid.UUID) {
		t.Helper()
		session := env.StartDineIn(t, tableID)
		env.AddDraftItem(t, session.ID, env.TeaID, nil)
		env.AddDraftItem(t, session.ID, env.CoffeeID, nil)
		env.Commit(t, session.ID)
		env.Submit(t, session.ID)
		sourceID := env.soleCheckID(t, session.ID)
		allocations := env.checkAllocations(t, session.ID, sourceID)
		require.Len(t, allocations, 2)
		got, _, err := env.splitToNewCheck(t, sourceID, []sales.SplitItem{
			{CommittedItemID: allocations[0].CommittedItemID, Quantity: allocations[0].AllocatedQuantity},
		})
		require.NoError(t, err)
		require.Len(t, openChecks(got), 2)
		return got, []uuid.UUID{got.Checks[0].ID, got.Checks[1].ID}
	}

	t.Run("survivor has an open check", func(t *testing.T) {
		env := newSalesEnv(t)
		tableA := seedTable(t, env.DB, "Bàn 2")
		b := env.orderedDineIn(t, env.TableID, env.CoffeeID)
		a, aChecks := splitBill(t, env, tableA)
		bCheckID := env.soleCheckID(t, b.ID)

		got, _, err := env.mergeSessions(t, a.ID, b.ID)
		require.NoError(t, err)

		open := openChecks(got)
		require.Len(t, open, 1)
		require.Equal(t, bCheckID, open[0].ID)
		require.Equal(t, int64(25000+20000+25000), open[0].ChargeVND)
		require.Len(t, open[0].Allocations, 3)
		for _, id := range aChecks {
			folded := env.findCheck(t, got, id)
			require.Equal(t, sales.CheckStateMerged, folded.State)
			require.Equal(t, bCheckID, *folded.MergedIntoCheckID)
		}
		require.Equal(t, int64(70000), env.checkCharge(t, bCheckID))
	})

	t.Run("survivor is settled", func(t *testing.T) {
		env := newSalesEnv(t)
		tableA := seedTable(t, env.DB, "Bàn 2")
		b := env.orderedDineIn(t, env.TableID, env.CoffeeID)
		_, _, err := env.payCash(t, env.soleCheckID(t, b.ID), 25000, 25000)
		require.NoError(t, err)
		a, aChecks := splitBill(t, env, tableA)

		got, _, err := env.mergeSessions(t, a.ID, b.ID)
		require.NoError(t, err)

		open := openChecks(got)
		require.Len(t, open, 1)
		require.Contains(t, aChecks, open[0].ID)
		require.Equal(t, int64(20000+25000), open[0].ChargeVND)
		require.Len(t, open[0].Allocations, 2)
		var merged int
		for _, check := range got.Checks {
			if check.State == sales.CheckStateMerged {
				merged++
				require.Equal(t, open[0].ID, *check.MergedIntoCheckID)
			}
		}
		require.Equal(t, 1, merged)
	})
}

func TestSessionMergeSharedTableIsHeldOnce(t *testing.T) {
	env := newSalesEnv(t)
	tableA := seedTable(t, env.DB, "Bàn 2")
	b := env.orderedDineIn(t, env.TableID, env.CoffeeID)
	a := env.orderedDineIn(t, tableA, env.TeaID)
	_, err := setTables(t, env.Runner, env.Actor, a.ID, uuid.New(), env.TableID, tableA)
	require.NoError(t, err)

	got, _, err := env.mergeSessions(t, a.ID, b.ID)
	require.NoError(t, err)

	require.Equal(t, []string{"Bàn 1", "Bàn 2"}, tableNames(got))
	require.Equal(t, 2, env.countRows(t, `
		SELECT count(*) FROM table_assignments
		WHERE service_session_id = $1 AND released_at IS NULL`, b.ID))
	require.Equal(t, 2, env.countRows(t, `
		SELECT count(DISTINCT table_id) FROM table_assignments
		WHERE service_session_id = $1 AND released_at IS NULL`, b.ID))
	require.Equal(t, 0, env.countRows(t, `
		SELECT count(*) FROM table_assignments
		WHERE service_session_id = $1 AND released_at IS NULL`, a.ID))
}

func TestSessionMergeRejections(t *testing.T) {
	type pair struct{ absorbed, into uuid.UUID }
	tests := []struct {
		name  string
		setup func(t *testing.T, env *recoveryEnv, tableB uuid.UUID) pair
		want  error
	}{
		{"same id", func(t *testing.T, env *recoveryEnv, tableB uuid.UUID) pair {
			s := env.orderedDineIn(t, tableB, env.TeaID)
			return pair{s.ID, s.ID}
		}, sales.ErrSessionMergeSameSession},
		{"takeaway absorbed", func(t *testing.T, env *recoveryEnv, tableB uuid.UUID) pair {
			into := env.orderedDineIn(t, tableB, env.TeaID)
			return pair{env.StartTakeaway(t).ID, into.ID}
		}, sales.ErrSessionMergeDineInOnly},
		{"takeaway survivor", func(t *testing.T, env *recoveryEnv, tableB uuid.UUID) pair {
			absorbed := env.orderedDineIn(t, tableB, env.TeaID)
			return pair{absorbed.ID, env.StartTakeaway(t).ID}
		}, sales.ErrSessionMergeDineInOnly},
		{"absorbed draft holds an item", func(t *testing.T, env *recoveryEnv, tableB uuid.UUID) pair {
			absorbed := env.StartDineIn(t, tableB)
			env.AddDraftItem(t, absorbed.ID, env.TeaID, nil)
			return pair{absorbed.ID, env.orderedDineIn(t, env.TableID, env.CoffeeID).ID}
		}, sales.ErrSessionMergeDraftPending},
		{"absorbed round committed but unsent", func(t *testing.T, env *recoveryEnv, tableB uuid.UUID) pair {
			absorbed, _ := env.stuckRound(t)
			return pair{absorbed.ID, env.orderedDineIn(t, tableB, env.CoffeeID).ID}
		}, sales.ErrSessionMergeRoundUnsubmitted},
		{"absorbed orderless and paid", func(t *testing.T, env *recoveryEnv, tableB uuid.UUID) pair {
			absorbed := env.commitDineInDraft(t, 1)
			_, _, err := env.payCash(t, env.soleCheckID(t, absorbed.ID), 50000, 50000)
			require.NoError(t, err)
			return pair{absorbed.ID, env.orderedDineIn(t, tableB, env.CoffeeID).ID}
		}, sales.ErrSessionMergeRoundUnsubmitted},
		{"absorbed in recovery after Cancel Awaiting Submission", func(t *testing.T, env *recoveryEnv, tableB uuid.UUID) pair {
			absorbed := env.commitDineInDraft(t, 1)
			_, _, err := env.payCash(t, env.soleCheckID(t, absorbed.ID), 50000, 50000)
			require.NoError(t, err)
			_, _, err = env.cancel(t, absorbed.ID)
			require.NoError(t, err)
			return pair{absorbed.ID, env.orderedDineIn(t, tableB, env.CoffeeID).ID}
		}, sales.ErrSessionMergeRecoveryPending},
		{"survivor orderless and paid", func(t *testing.T, env *recoveryEnv, tableB uuid.UUID) pair {
			into := env.commitDineInDraft(t, 1)
			_, _, err := env.payCash(t, env.soleCheckID(t, into.ID), 50000, 50000)
			require.NoError(t, err)
			return pair{env.orderedDineIn(t, tableB, env.CoffeeID).ID, into.ID}
		}, sales.ErrSessionMergeRecoveryPending},
		{"absorbed open check has a payment", func(t *testing.T, env *recoveryEnv, tableB uuid.UUID) pair {
			absorbed := env.orderedDineIn(t, tableB, env.TeaID)
			_, _, err := env.payCash(t, env.soleCheckID(t, absorbed.ID), 10000, 10000)
			require.NoError(t, err)
			return pair{absorbed.ID, env.orderedDineIn(t, env.TableID, env.CoffeeID).ID}
		}, sales.ErrSessionMergeOpenCheckPaid},
		{"survivor open check has a payment", func(t *testing.T, env *recoveryEnv, tableB uuid.UUID) pair {
			into := env.orderedDineIn(t, tableB, env.TeaID)
			_, _, err := env.payCash(t, env.soleCheckID(t, into.ID), 10000, 10000)
			require.NoError(t, err)
			return pair{env.orderedDineIn(t, env.TableID, env.CoffeeID).ID, into.ID}
		}, sales.ErrSessionMergeOpenCheckPaid},
		{"absorbed is closed", func(t *testing.T, env *recoveryEnv, tableB uuid.UUID) pair {
			absorbed := env.orderedDineIn(t, tableB, env.TeaID)
			_, _, err := env.payCash(t, env.soleCheckID(t, absorbed.ID), 20000, 20000)
			require.NoError(t, err)
			env.FulfillAll(t, absorbed.ID)
			env.Close(t, absorbed.ID)
			return pair{absorbed.ID, env.orderedDineIn(t, env.TableID, env.CoffeeID).ID}
		}, sales.ErrServiceSessionClosed},
		{"unknown absorbed id", func(t *testing.T, env *recoveryEnv, tableB uuid.UUID) pair {
			return pair{uuid.New(), env.orderedDineIn(t, tableB, env.TeaID).ID}
		}, sales.ErrServiceSessionNotFound},
		{"unknown survivor id", func(t *testing.T, env *recoveryEnv, tableB uuid.UUID) pair {
			return pair{env.orderedDineIn(t, tableB, env.TeaID).ID, uuid.New()}
		}, sales.ErrServiceSessionNotFound},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			env := newRecoveryEnv(t)
			tableB := seedTable(t, env.DB, "Bàn 2")
			ids := tc.setup(t, env, tableB)

			var beforeAbsorbed, beforeInto sales.ServiceSessionResponse
			absorbedExists := env.countRows(t,
				`SELECT count(*) FROM service_sessions WHERE id = $1`, ids.absorbed) == 1
			intoExists := env.countRows(t,
				`SELECT count(*) FROM service_sessions WHERE id = $1`, ids.into) == 1
			if absorbedExists {
				beforeAbsorbed = env.GetSessionOK(t, ids.absorbed)
			}
			if intoExists {
				beforeInto = env.GetSessionOK(t, ids.into)
			}

			_, _, err := env.mergeSessions(t, ids.absorbed, ids.into)
			require.ErrorIs(t, err, tc.want)

			if absorbedExists {
				require.Equal(t, beforeAbsorbed, env.GetSessionOK(t, ids.absorbed))
			}
			if intoExists {
				require.Equal(t, beforeInto, env.GetSessionOK(t, ids.into))
			}
			require.Equal(t, 0, env.countRows(t, `SELECT count(*) FROM session_merges`))
			require.Equal(t, 0, env.countAuditEvents(t, sales.EventServiceSessionMerged))
		})
	}
}

func TestSessionMergeAllowsAWithdrawnRound(t *testing.T) {
	env := newRecoveryEnv(t)
	tableB := seedTable(t, env.DB, "Bàn 2")
	a, _ := env.stuckRound(t)
	_, _, err := env.withdrawRound(t, a.ID, uuid.New())
	require.NoError(t, err)
	b := env.orderedDineIn(t, tableB, env.CoffeeID)

	got, _, err := env.mergeSessions(t, a.ID, b.ID)
	require.NoError(t, err)

	open := openChecks(got)
	require.Len(t, open, 1)
	require.Equal(t, int64(25000+50000), open[0].ChargeVND)
	require.Equal(t, 1, env.countRows(t, `
		SELECT count(*) FROM order_drafts
		WHERE service_session_id = $1 AND state = 'CANCELLED'`, b.ID),
		"the withdrawn draft is now the survivor's")
	require.Equal(t, 0, env.countRows(t,
		`SELECT count(*) FROM order_drafts WHERE service_session_id = $1`, a.ID))

	// The survivor carries on as a normal Session: a new round, payment,
	// kitchen work and closure.
	_, err = env.TryStartNewDraft(t, b.ID)
	require.NoError(t, err)
	env.AddDraftItem(t, b.ID, env.TeaID, nil)
	env.Commit(t, b.ID)
	after := env.Submit(t, b.ID)
	open = openChecks(after)
	require.Len(t, open, 1)
	require.Equal(t, int64(25000+50000+20000), open[0].ChargeVND)
	env.requireShiftClosureBlockers(t, 1, 1)
	_, _, err = env.payCash(t, open[0].ID, open[0].ChargeVND, open[0].ChargeVND)
	require.NoError(t, err)
	env.FulfillAll(t, b.ID)
	sale := env.Close(t, b.ID)
	require.Equal(t, b.ID, sale.ServiceSessionID)
	env.requireShiftClosureBlockers(t, 0, 0)
}

// A voided Payment moved no money: its Check owes the full amount again, so a
// merge must not refuse it as a partly paid Check (SESSION_MERGE_OPEN_CHECK_PAID).
func TestSessionMergeIgnoresAVoidedPayment(t *testing.T) {
	env := newVoidEnv(t)
	tableA := seedTable(t, env.DB, "Bàn 2")
	b := env.orderedDineIn(t, env.TableID, env.CoffeeID)
	a := env.orderedDineIn(t, tableA, env.TeaID)
	aCheckID := env.soleCheckID(t, a.ID)

	_, _, err := env.payCash(t, aCheckID, 10000, 10000)
	require.NoError(t, err)
	_, _, err = env.mergeSessions(t, a.ID, b.ID)
	require.ErrorIs(t, err, sales.ErrSessionMergeOpenCheckPaid, "a standing Payment still blocks")

	// Voiding the Payment leaves the Check open and owing its full charge,
	// with a voided Payment row as its only history.
	env.voidOK(t, env.voidCommand(env.solePaymentIDForCheck(t, aCheckID),
		sales.VoidReasonWrongAmount, nil))
	require.Equal(t, 1, env.countRows(t,
		`SELECT count(*) FROM payments WHERE check_id = $1`, aCheckID))
	require.Equal(t, 1, env.countRows(t,
		`SELECT count(*) FROM payment_voids pv JOIN payments p ON p.id = pv.payment_id
		 WHERE p.check_id = $1`, aCheckID))

	got, _, err := env.mergeSessions(t, a.ID, b.ID)
	require.NoError(t, err)
	open := openChecks(got)
	require.Len(t, open, 1)
	require.Equal(t, int64(45000), open[0].ChargeVND, "the total is exact: 25000 + 20000")
	require.Len(t, open[0].Allocations, 2)
}

func TestSessionMergeReplay(t *testing.T) {
	env := newSalesEnv(t)
	tableA := seedTable(t, env.DB, "Bàn 2")
	b := env.orderedDineIn(t, env.TableID, env.CoffeeID)
	a := env.orderedDineIn(t, tableA, env.TeaID)

	requestID := uuid.New()
	first, _, err := env.mergeSessionsWithRequestID(t, a.ID, b.ID, requestID)
	require.NoError(t, err)
	replay, status, err := env.mergeSessionsWithRequestID(t, a.ID, b.ID, requestID)
	require.NoError(t, err)
	require.Equal(t, 200, status)
	require.Equal(t, first.ID, replay.ID)
	require.Equal(t, first.Checks[0].ID, replay.Checks[0].ID)
	require.Equal(t, len(first.Checks), len(replay.Checks))
	require.Equal(t, 1, env.countRows(t, `SELECT count(*) FROM session_merges`))
	require.Equal(t, 1, env.countAuditEvents(t, sales.EventServiceSessionMerged))

	_, _, err = env.mergeSessions(t, a.ID, b.ID)
	require.ErrorIs(t, err, sales.ErrServiceSessionClosed)
	require.Equal(t, 1, env.countRows(t, `SELECT count(*) FROM session_merges`))
}

// An absorbed Session's empty editable draft is deleted, not moved: the
// survivor may hold its own editable draft, and a Session has at most one.
func TestSessionMergeDeletesAnEmptyAbsorbedDraft(t *testing.T) {
	env := newSalesEnv(t)
	tableA := seedTable(t, env.DB, "Bàn 2")
	b := env.orderedDineIn(t, env.TableID, env.CoffeeID)
	a := env.orderedDineIn(t, tableA, env.TeaID)

	_, err := env.TryStartNewDraft(t, a.ID)
	require.NoError(t, err)
	env.AddDraftItem(t, a.ID, env.TeaID, nil)
	_, _, err = env.clearOrderDraft(t, a.ID, uuid.New())
	require.NoError(t, err)
	var emptyDraftID uuid.UUID
	require.NoError(t, env.DB.QueryRow(`
		SELECT id FROM order_drafts WHERE service_session_id = $1 AND state = 'EDITABLE'`, a.ID).Scan(&emptyDraftID))

	_, err = env.TryStartNewDraft(t, b.ID)
	require.NoError(t, err)
	var survivorDraftID uuid.UUID
	require.NoError(t, env.DB.QueryRow(`
		SELECT id FROM order_drafts WHERE service_session_id = $1 AND state = 'EDITABLE'`, b.ID).Scan(&survivorDraftID))

	_, _, err = env.mergeSessions(t, a.ID, b.ID)
	require.NoError(t, err)

	require.Equal(t, 0, env.countRows(t, `SELECT count(*) FROM order_drafts WHERE id = $1`, emptyDraftID),
		"the absorbed Session's empty draft is gone")
	var editableID uuid.UUID
	require.Equal(t, 1, env.countRows(t, `
		SELECT count(*) FROM order_drafts WHERE service_session_id = $1 AND state = 'EDITABLE'`, b.ID))
	require.NoError(t, env.DB.QueryRow(`
		SELECT id FROM order_drafts WHERE service_session_id = $1 AND state = 'EDITABLE'`, b.ID).Scan(&editableID))
	require.Equal(t, survivorDraftID, editableID, "the survivor's own draft is the one editable draft")
}
