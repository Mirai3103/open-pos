//go:build integration

package guestorder_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/guestorder"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/testdb"
	"github.com/Mirai3103/open-pos/apps/server/internal/testdb/fixtures"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// inboxSeeder builds inbox rows with direct SQL so session creation instants,
// and therefore the expected per-table order, are fixed by the test.
type inboxSeeder struct {
	q        *sqlc.Queries
	staffID  uuid.UUID
	shiftID  uuid.UUID
	sequence int
}

func (s *inboxSeeder) session(t *testing.T, tableID uuid.UUID, createdAt time.Time,
	state string, released bool, chargeVND int64,
) guestorder.StaffInboxActiveSessionRef {
	t.Helper()
	ctx := context.Background()
	s.sequence++
	number := strings.ToUpper(strings.ReplaceAll(uuid.NewString(), "-", ""))[:6]

	var id uuid.UUID
	require.NoError(t, guestorderTestDB.QueryRowContext(ctx, `
		INSERT INTO service_sessions (service_number, sequence, service_mode, state,
		    created_by_staff_identity_id, sales_shift_id, created_at)
		VALUES ($1, $2, 'DINE_IN', $3, $4, $5, $6) RETURNING id`,
		number, s.sequence, state, s.staffID, s.shiftID, createdAt).Scan(&id))
	_, err := guestorderTestDB.ExecContext(ctx, `
		INSERT INTO table_assignments (table_id, service_session_id, assigned_by_staff_identity_id,
		    sequence, released_at, released_by_staff_identity_id)
		VALUES ($1, $2, $3, 1,
		    CASE WHEN $4::boolean THEN now() END,
		    CASE WHEN $4::boolean THEN $3::uuid END)`,
		tableID, id, s.staffID, released)
	require.NoError(t, err)
	_, err = guestorderTestDB.ExecContext(ctx, `
		INSERT INTO checks (service_session_id, state, charge_vnd) VALUES ($1, 'OPEN', $2)`,
		id, chargeVND)
	require.NoError(t, err)

	return guestorder.StaffInboxActiveSessionRef{ID: id, ServiceNumber: number, CreatedAt: createdAt}
}

func (s *inboxSeeder) pendingOrder(t *testing.T, tableID uuid.UUID) uuid.UUID {
	t.Helper()
	row, err := s.q.InsertGuestOrderRequest(context.Background(), sqlc.InsertGuestOrderRequestParams{
		ID:                uuid.New(),
		TableID:           tableID,
		ClientRequestID:   uuid.NewString(),
		EstimatedTotalVnd: 1000,
	})
	require.NoError(t, err)
	return row.ID
}

func (s *inboxSeeder) billRequest(t *testing.T, tableID uuid.UUID) uuid.UUID {
	t.Helper()
	row, err := s.q.InsertOpenGuestBillRequest(context.Background(), sqlc.InsertOpenGuestBillRequestParams{
		ID:      uuid.New(),
		TableID: tableID,
	})
	require.NoError(t, err)
	return row.ID
}

// TestStaffInboxBatchesTableSessionLookups pins the inbox response across
// several tables and asserts its query count does not grow with them.
func TestStaffInboxBatchesTableSessionLookups(t *testing.T) {
	h := newStaffTestHarness(t)
	ctx := context.Background()
	_, cashierID := h.signIn(t, []string{auth.RoleCashier})
	session, err := h.q.CreateStaffSession(ctx, sqlc.CreateStaffSessionParams{
		TokenHash:           "tok_" + uuid.NewString()[:16],
		StaffIdentityID:     cashierID,
		State:               auth.SessionStateActive,
		LastHumanActivityAt: time.Now(),
		ExpiresAt:           time.Now().Add(time.Hour),
	})
	require.NoError(t, err)
	actor := guestorder.Actor{StaffID: cashierID, SessionID: session.ID}

	shiftID := fixtures.OpenShift(t, h.q, cashierID)
	cleanupShiftAndSessions(t, shiftID)
	seed := &inboxSeeder{q: h.q, staffID: cashierID, shiftID: shiftID}
	base := time.Date(2026, 9, 1, 8, 0, 0, 0, time.UTC)

	counted, counter := testdb.OpenCounted(t, guestorderTestDB)
	handler := guestorder.NewStaffInboxHandler(guestorder.NewRunner(counted, sqlc.New(counted)))
	read := func() (guestorder.StaffInboxResponse, int64) {
		var res guestorder.StaffInboxResponse
		n := counter.During(func() {
			var err error
			res, err = handler.Handle(ctx, actor)
			require.NoError(t, err)
		})
		return res, n
	}

	// Table A: two active sessions inserted newest first, plus a released
	// assignment and a closed session that must both stay out.
	tableA, _ := createTableWithToken(t, h.q, "Batch A "+uuid.NewString()[:6])
	a2 := seed.session(t, tableA.ID, base.Add(2*time.Minute), "ACTIVE", false, 20000)
	a1 := seed.session(t, tableA.ID, base.Add(time.Minute), "ACTIVE", false, 10000)
	seed.session(t, tableA.ID, base, "ACTIVE", true, 900000)
	seed.session(t, tableA.ID, base, "CLOSED", false, 900000)
	orderA1 := seed.pendingOrder(t, tableA.ID)
	billA := seed.billRequest(t, tableA.ID)

	_, oneTable := read()
	require.Positive(t, oneTable, "the counter must observe the handler's queries")

	// Table B has one session and only a bill call; table C has no session.
	tableB, _ := createTableWithToken(t, h.q, "Batch B "+uuid.NewString()[:6])
	b1 := seed.session(t, tableB.ID, base.Add(3*time.Minute), "ACTIVE", false, 5000)
	billB := seed.billRequest(t, tableB.ID)
	tableC, _ := createTableWithToken(t, h.q, "Batch C "+uuid.NewString()[:6])
	orderC := seed.pendingOrder(t, tableC.ID)
	billC := seed.billRequest(t, tableC.ID)
	orderA2 := seed.pendingOrder(t, tableA.ID)

	res, threeTables := read()
	assert.Equal(t, oneTable, threeTables, "inbox queries must not grow with tables")

	sessionsByOrder := map[uuid.UUID][]guestorder.StaffInboxActiveSessionRef{}
	var orderIDs []uuid.UUID
	for _, o := range res.PendingOrders {
		if o.TableID != tableA.ID && o.TableID != tableC.ID {
			continue
		}
		for i := range o.ActiveSessions {
			o.ActiveSessions[i].CreatedAt = o.ActiveSessions[i].CreatedAt.UTC()
		}
		orderIDs = append(orderIDs, o.ID)
		sessionsByOrder[o.ID] = o.ActiveSessions
	}
	assert.Equal(t, []uuid.UUID{orderA1, orderC, orderA2}, orderIDs, "oldest first")
	wantA := []guestorder.StaffInboxActiveSessionRef{a1, a2}
	assert.Equal(t, wantA, sessionsByOrder[orderA1])
	assert.Equal(t, wantA, sessionsByOrder[orderA2])
	assert.Equal(t, []guestorder.StaffInboxActiveSessionRef{}, sessionsByOrder[orderC])

	type bill struct {
		id            uuid.UUID
		unpaid        int64
		activeSession *uuid.UUID
	}
	var bills []bill
	for _, b := range res.BillRequests {
		if b.TableID != tableA.ID && b.TableID != tableB.ID && b.TableID != tableC.ID {
			continue
		}
		bills = append(bills, bill{b.ID, b.UnpaidBalanceVND, b.ActiveSessionID})
	}
	assert.Equal(t, []bill{
		{billA, 30000, &a1.ID},
		{billB, 5000, &b1.ID},
		{billC, 0, nil},
	}, bills)
}
