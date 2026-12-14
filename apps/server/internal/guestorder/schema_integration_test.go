//go:build integration

package guestorder_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/features"
	"github.com/Mirai3103/open-pos/apps/server/internal/testdb"
	"github.com/Mirai3103/open-pos/apps/server/internal/testdb/fixtures"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

var guestorderTestDB *sql.DB

func TestMain(m *testing.M) {
	os.Exit(testdb.Run(m, "guestorder", func(db *sql.DB) {
		guestorderTestDB = db
	}))
}

func TestGuestOrderMigrationSeedsFeatureAndConstraints(t *testing.T) {
	require.NotNil(t, guestorderTestDB)
	q := sqlc.New(guestorderTestDB)
	ctx := context.Background()

	on, err := features.Enabled(ctx, q, "guest_qr_order")
	require.NoError(t, err)
	require.False(t, on, "guest_qr_order must default to disabled")

	var tableCount int
	err = guestorderTestDB.QueryRowContext(ctx, `
		SELECT count(*) FROM information_schema.tables
		WHERE table_schema = 'public'
		  AND table_name IN ('table_qr_tokens', 'guest_order_requests', 'guest_order_request_items', 'guest_bill_requests')
	`).Scan(&tableCount)
	require.NoError(t, err)
	require.Equal(t, 4, tableCount)
}

func TestGuestOrderSchemaConstraintsAndQueries(t *testing.T) {
	require.NotNil(t, guestorderTestDB)
	q := sqlc.New(guestorderTestDB)
	ctx := context.Background()

	actor := fixtures.Actor(t, q, auth.RoleCashier)

	tbl, err := q.CreateTable(ctx, sqlc.CreateTableParams{
		Name:           "QR Table 1",
		NormalizedName: "qr table 1",
	})
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM guest_bill_requests WHERE table_id = $1`, tbl.ID)
		_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM guest_order_requests WHERE table_id = $1`, tbl.ID)
		_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM table_assignments WHERE table_id = $1`, tbl.ID)
		_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM tables WHERE id = $1`, tbl.ID)
	})

	t.Run("table_qr_tokens CRUD and uniqueness", func(t *testing.T) {
		tokRow, err := q.EnsureTableQRToken(ctx, sqlc.EnsureTableQRTokenParams{
			TableID: tbl.ID,
			Token:   "tok_initial_1234",
		})
		require.NoError(t, err)
		require.Equal(t, tbl.ID, tokRow.TableID)
		require.Equal(t, "tok_initial_1234", tokRow.Token)

		// Second EnsureTableQRToken hits ON CONFLICT DO NOTHING -> sql.ErrNoRows.
		_, err = q.EnsureTableQRToken(ctx, sqlc.EnsureTableQRTokenParams{
			TableID: tbl.ID,
			Token:   "tok_ignored_5678",
		})
		require.ErrorIs(t, err, sql.ErrNoRows)

		byTok, err := q.GetTableByQRToken(ctx, "tok_initial_1234")
		require.NoError(t, err)
		require.Equal(t, tbl.ID, byTok.ID)
		require.Equal(t, "QR Table 1", byTok.Name)

		rotated, err := q.UpsertTableQRToken(ctx, sqlc.UpsertTableQRTokenParams{
			TableID:          tbl.ID,
			Token:            "tok_rotated_5678",
			RotatedByStaffID: uuid.NullUUID{UUID: actor.StaffID, Valid: true},
		})
		require.NoError(t, err)
		require.Equal(t, "tok_rotated_5678", rotated.Token)

		got, err := q.GetTableQRToken(ctx, tbl.ID)
		require.NoError(t, err)
		require.True(t, got.Token.Valid)
		require.Equal(t, "tok_rotated_5678", got.Token.String)

		all, err := q.ListAllTableQRTokens(ctx)
		require.NoError(t, err)
		require.NotEmpty(t, all)
	})

	t.Run("guest_order_requests and items constraints and queries", func(t *testing.T) {
		reqID := uuid.New()
		reqRow, err := q.InsertGuestOrderRequest(ctx, sqlc.InsertGuestOrderRequestParams{
			ID:                reqID,
			TableID:           tbl.ID,
			ClientRequestID:   "client-req-1",
			EstimatedTotalVnd: 45000,
		})
		require.NoError(t, err)
		require.Equal(t, "PENDING", reqRow.State)

		// Duplicate (table_id, client_request_id) violates uq_guest_order_table_client_req.
		_, err = q.InsertGuestOrderRequest(ctx, sqlc.InsertGuestOrderRequestParams{
			ID:                uuid.New(),
			TableID:           tbl.ID,
			ClientRequestID:   "client-req-1",
			EstimatedTotalVnd: 45000,
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "uq_guest_order_table_client_req")

		// Invalid state and negative total are rejected.
		_, err = guestorderTestDB.ExecContext(ctx, `
			INSERT INTO guest_order_requests (id, table_id, client_request_id, state, estimated_total_vnd)
			VALUES ($1, $2, 'bad-state', 'INVALID', 1000)`, uuid.New(), tbl.ID)
		require.Error(t, err)

		_, err = guestorderTestDB.ExecContext(ctx, `
			INSERT INTO guest_order_requests (id, table_id, client_request_id, state, estimated_total_vnd)
			VALUES ($1, $2, 'neg-total', 'PENDING', -1)`, uuid.New(), tbl.ID)
		require.Error(t, err)

		// Item quantity bounds (1..20) and positive prices are enforced.
		_, err = q.InsertGuestOrderRequestItem(ctx, sqlc.InsertGuestOrderRequestItemParams{
			ID:                      uuid.New(),
			GuestOrderRequestID:     reqID,
			Position:                0,
			MenuItemID:              uuid.New(),
			ItemNameSnapshot:        "Ca Phe Sua Da",
			ModifierOptionIds:       []uuid.UUID{},
			ModifierSummarySnapshot: json.RawMessage(`[]`),
			Quantity:                21,
			UnitPriceVnd:            45000,
			LineTotalVnd:            945000,
			PreparationNote:         "",
		})
		require.Error(t, err, "quantity > 20 must be rejected")

		_, err = q.InsertGuestOrderRequestItem(ctx, sqlc.InsertGuestOrderRequestItemParams{
			ID:                      uuid.New(),
			GuestOrderRequestID:     reqID,
			Position:                0,
			MenuItemID:              uuid.New(),
			ItemNameSnapshot:        "Ca Phe Sua Da",
			ModifierOptionIds:       []uuid.UUID{},
			ModifierSummarySnapshot: json.RawMessage(`[]`),
			Quantity:                1,
			UnitPriceVnd:            0,
			LineTotalVnd:            45000,
			PreparationNote:         "",
		})
		require.Error(t, err, "unit_price_vnd <= 0 must be rejected")

		item, err := q.InsertGuestOrderRequestItem(ctx, sqlc.InsertGuestOrderRequestItemParams{
			ID:                      uuid.New(),
			GuestOrderRequestID:     reqID,
			Position:                0,
			MenuItemID:              uuid.New(),
			ItemNameSnapshot:        "Ca Phe Sua Da",
			ModifierOptionIds:       []uuid.UUID{},
			ModifierSummarySnapshot: json.RawMessage(`[]`),
			Quantity:                1,
			UnitPriceVnd:            45000,
			LineTotalVnd:            45000,
			PreparationNote:         "it da",
		})
		require.NoError(t, err)
		require.Equal(t, "Ca Phe Sua Da", item.ItemNameSnapshot)

		items, err := q.ListGuestOrderRequestItems(ctx, reqID)
		require.NoError(t, err)
		require.Len(t, items, 1)

		batchItems, err := q.ListGuestOrderRequestItemsByRequestIDs(ctx, []uuid.UUID{reqID})
		require.NoError(t, err)
		require.Len(t, batchItems, 1)

		cnt, err := q.CountPendingGuestOrderRequestsForTable(ctx, tbl.ID)
		require.NoError(t, err)
		require.Equal(t, int64(1), cnt)

		pending, err := q.ListAllPendingGuestOrderRequests(ctx)
		require.NoError(t, err)
		require.NotEmpty(t, pending)

		fetched, err := q.GetGuestOrderRequestByClientRequestID(ctx, sqlc.GetGuestOrderRequestByClientRequestIDParams{
			TableID:         tbl.ID,
			ClientRequestID: "client-req-1",
		})
		require.NoError(t, err)
		require.Equal(t, reqID, fetched.ID)

		rejected, err := q.MarkGuestOrderRequestRejected(ctx, sqlc.MarkGuestOrderRequestRejectedParams{
			ID:                  reqID,
			ResolvedByStaffID:   uuid.NullUUID{UUID: actor.StaffID, Valid: true},
			RejectionReasonCode: sql.NullString{String: "ITEM_UNAVAILABLE", Valid: true},
			RejectionNote:       sql.NullString{String: "Out of milk", Valid: true},
		})
		require.NoError(t, err)
		require.Equal(t, "REJECTED", rejected.State)

		recentRej, err := q.ListRecentRejectedGuestOrderRequestsForTable(ctx, sqlc.ListRecentRejectedGuestOrderRequestsForTableParams{
			TableID:    tbl.ID,
			ResolvedAt: sql.NullTime{Time: time.Now().Add(-time.Minute), Valid: true},
		})
		require.NoError(t, err)
		require.Len(t, recentRej, 1)
	})

	t.Run("guest_bill_requests single OPEN per table", func(t *testing.T) {
		billID := uuid.New()
		bill, err := q.InsertOpenGuestBillRequest(ctx, sqlc.InsertOpenGuestBillRequestParams{
			ID:      billID,
			TableID: tbl.ID,
		})
		require.NoError(t, err)
		require.Equal(t, "OPEN", bill.State)

		// Second OPEN bill request on same table hits partial unique index DO NOTHING -> sql.ErrNoRows.
		_, err = q.InsertOpenGuestBillRequest(ctx, sqlc.InsertOpenGuestBillRequestParams{
			ID:      uuid.New(),
			TableID: tbl.ID,
		})
		require.ErrorIs(t, err, sql.ErrNoRows)

		openBill, err := q.GetOpenGuestBillRequestForTable(ctx, tbl.ID)
		require.NoError(t, err)
		require.Equal(t, billID, openBill.ID)

		allOpen, err := q.ListAllOpenGuestBillRequests(ctx)
		require.NoError(t, err)
		require.NotEmpty(t, allOpen)

		acked, err := q.AcknowledgeGuestBillRequest(ctx, sqlc.AcknowledgeGuestBillRequestParams{
			ID:                    billID,
			AcknowledgedByStaffID: uuid.NullUUID{UUID: actor.StaffID, Valid: true},
		})
		require.NoError(t, err)
		require.Equal(t, "ACKNOWLEDGED", acked.State)

		// Now a new OPEN bill request succeeds.
		bill2ID := uuid.New()
		bill2, err := q.InsertOpenGuestBillRequest(ctx, sqlc.InsertOpenGuestBillRequestParams{
			ID:      bill2ID,
			TableID: tbl.ID,
		})
		require.NoError(t, err)
		require.Equal(t, bill2ID, bill2.ID)

		require.NoError(t, q.AcknowledgeOpenBillRequestsForTable(ctx, tbl.ID))
		_, err = q.GetOpenGuestBillRequestForTable(ctx, tbl.ID)
		require.ErrorIs(t, err, sql.ErrNoRows)
	})

	t.Run("HasOpenSalesShift and ListOpenServiceSessionIDsForTable", func(t *testing.T) {
		hasShift, err := q.HasOpenSalesShift(ctx)
		require.NoError(t, err)
		require.False(t, hasShift)

		shiftID := fixtures.OpenShift(t, q, actor.StaffID)
		t.Cleanup(func() {
			_, _ = guestorderTestDB.ExecContext(ctx, `UPDATE sales_shifts SET state = 'CLOSED' WHERE id = $1`, shiftID)
		})

		hasShift, err = q.HasOpenSalesShift(ctx)
		require.NoError(t, err)
		require.True(t, hasShift)

		var sessionID uuid.UUID
		err = guestorderTestDB.QueryRowContext(ctx, `
			INSERT INTO service_sessions (service_number, sequence, service_mode, state, created_by_staff_identity_id, sales_shift_id)
			VALUES ('QR0001', 1, 'DINE_IN', 'ACTIVE', $1, $2)
			RETURNING id`, actor.StaffID, shiftID).Scan(&sessionID)
		require.NoError(t, err)
		t.Cleanup(func() {
			_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM table_assignments WHERE service_session_id = $1`, sessionID)
			_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM service_sessions WHERE id = $1`, sessionID)
		})

		_, err = guestorderTestDB.ExecContext(ctx, `
			INSERT INTO table_assignments (table_id, service_session_id, assigned_by_staff_identity_id, sequence)
			VALUES ($1, $2, $3, 1)`, tbl.ID, sessionID, actor.StaffID)
		require.NoError(t, err)

		openSessions, err := q.ListOpenServiceSessionIDsForTable(ctx, tbl.ID)
		require.NoError(t, err)
		require.Len(t, openSessions, 1)
		require.Equal(t, sessionID, openSessions[0].ID)
		require.Equal(t, "QR0001", openSessions[0].ServiceNumber)
	})
}
