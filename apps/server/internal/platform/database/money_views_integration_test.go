//go:build integration

package database_test

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type moneyViewFixture struct {
	staffID         uuid.UUID
	accessSessionID uuid.UUID
	shiftID         uuid.UUID
	categoryID      uuid.UUID
	item1ID         uuid.UUID
	item2ID         uuid.UUID
	sessionID       uuid.UUID
	draftID         uuid.UUID
	checkID         uuid.UUID
	committed1ID    uuid.UUID
	committed2ID    uuid.UUID
	alloc1ID        uuid.UUID
	alloc2ID        uuid.UUID
	orderID         uuid.UUID
	orderItem1ID    uuid.UUID
	orderItem2ID    uuid.UUID
	completedSaleID uuid.UUID
	now             time.Time
}

func seedMoneyViewFixture(t *testing.T, db *sql.DB, seq int) moneyViewFixture {
	t.Helper()
	ctx := context.Background()
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")[:8]

	var f moneyViewFixture
	f.now = now

	require.NoError(t, db.QueryRowContext(ctx,
		`INSERT INTO staff_identities (display_name, login_code, pin_hash, enabled)
		 VALUES ('Money View Test', $1, 'hash', true) RETURNING id`,
		"MV"+suffix).Scan(&f.staffID))

	require.NoError(t, db.QueryRowContext(ctx,
		`INSERT INTO staff_access_sessions (token_hash, staff_identity_id, active_workspace, expires_at)
		 VALUES ($1, $2, 'manager', $3) RETURNING id`,
		strings.Repeat("x", 56)+suffix, f.staffID, now.Add(24*time.Hour)).Scan(&f.accessSessionID))

	require.NoError(t, db.QueryRowContext(ctx,
		`INSERT INTO sales_shifts (state, opened_by_staff_identity_id, opening_float_vnd, opened_at)
		 VALUES ('CLOSED', $1, 0, $2) RETURNING id`,
		f.staffID, now).Scan(&f.shiftID))

	require.NoError(t, db.QueryRowContext(ctx,
		`INSERT INTO menu_categories (name, normalized_name) VALUES ($1, $2) RETURNING id`,
		"Cat "+suffix, "cat "+strings.ToLower(suffix)).Scan(&f.categoryID))

	require.NoError(t, db.QueryRowContext(ctx,
		`INSERT INTO menu_items (category_id, name, normalized_name, price_vnd)
		 VALUES ($1, 'Latte', $2, 30000) RETURNING id`,
		f.categoryID, "latte "+strings.ToLower(suffix)).Scan(&f.item1ID))

	require.NoError(t, db.QueryRowContext(ctx,
		`INSERT INTO menu_items (category_id, name, normalized_name, price_vnd)
		 VALUES ($1, 'Tea', $2, 40000) RETURNING id`,
		f.categoryID, "tea "+strings.ToLower(suffix)).Scan(&f.item2ID))

	svcNum := strings.ToUpper(suffix[:6])
	require.NoError(t, db.QueryRowContext(ctx,
		`INSERT INTO service_sessions (service_number, service_mode, state, created_by_staff_identity_id, created_at, sales_shift_id, sequence)
		 VALUES ($1, 'TAKEAWAY', 'ACTIVE', $2, $3, $4, $5) RETURNING id`,
		svcNum, f.staffID, now, f.shiftID, seq).Scan(&f.sessionID))

	require.NoError(t, db.QueryRowContext(ctx,
		`INSERT INTO order_drafts (service_session_id, state, created_at)
		 VALUES ($1, 'COMMITTED', $2) RETURNING id`,
		f.sessionID, now).Scan(&f.draftID))

	var di1, di2 uuid.UUID
	require.NoError(t, db.QueryRowContext(ctx,
		`INSERT INTO order_draft_items (order_draft_id, menu_item_id, quantity, created_at)
		 VALUES ($1, $2, 2, $3) RETURNING id`,
		f.draftID, f.item1ID, now).Scan(&di1))
	require.NoError(t, db.QueryRowContext(ctx,
		`INSERT INTO order_draft_items (order_draft_id, menu_item_id, quantity, created_at)
		 VALUES ($1, $2, 1, $3) RETURNING id`,
		f.draftID, f.item2ID, now).Scan(&di2))

	require.NoError(t, db.QueryRowContext(ctx,
		`INSERT INTO checks (service_session_id, state, charge_vnd, created_at, discount_evaluated_at)
		 VALUES ($1, 'OPEN', 0, $2, $2) RETURNING id`,
		f.sessionID, now).Scan(&f.checkID))

	require.NoError(t, db.QueryRowContext(ctx,
		`INSERT INTO committed_items (order_draft_id, source_draft_item_id, menu_item_id, category_name, item_name, quantity, unit_price_vnd, total_vnd, committed_at)
		 VALUES ($1, $2, $3, 'Cat', 'Latte', 2, 30000, 60000, $4) RETURNING id`,
		f.draftID, di1, f.item1ID, now).Scan(&f.committed1ID))
	require.NoError(t, db.QueryRowContext(ctx,
		`INSERT INTO committed_items (order_draft_id, source_draft_item_id, menu_item_id, category_name, item_name, quantity, unit_price_vnd, total_vnd, committed_at)
		 VALUES ($1, $2, $3, 'Cat', 'Tea', 1, 40000, 40000, $4) RETURNING id`,
		f.draftID, di2, f.item2ID, now).Scan(&f.committed2ID))

	require.NoError(t, db.QueryRowContext(ctx,
		`INSERT INTO charge_allocations (committed_item_id, check_id, quantity, created_at)
		 VALUES ($1, $2, 2, $3) RETURNING id`,
		f.committed1ID, f.checkID, now).Scan(&f.alloc1ID))
	require.NoError(t, db.QueryRowContext(ctx,
		`INSERT INTO charge_allocations (committed_item_id, check_id, quantity, created_at)
		 VALUES ($1, $2, 1, $3) RETURNING id`,
		f.committed2ID, f.checkID, now).Scan(&f.alloc2ID))

	require.NoError(t, db.QueryRowContext(ctx,
		`INSERT INTO orders (service_session_id, order_draft_id, submitted_by_staff_identity_id, submitted_staff_access_session_id, submitted_at)
		 VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		f.sessionID, f.draftID, f.staffID, f.accessSessionID, now).Scan(&f.orderID))

	require.NoError(t, db.QueryRowContext(ctx,
		`INSERT INTO order_items (order_id, committed_item_id) VALUES ($1, $2) RETURNING id`,
		f.orderID, f.committed1ID).Scan(&f.orderItem1ID))
	require.NoError(t, db.QueryRowContext(ctx,
		`INSERT INTO order_items (order_id, committed_item_id) VALUES ($1, $2) RETURNING id`,
		f.orderID, f.committed2ID).Scan(&f.orderItem2ID))

	require.NoError(t, db.QueryRowContext(ctx,
		`INSERT INTO completed_sales (service_session_id, completed_by_staff_identity_id, completed_staff_access_session_id, completed_at)
		 VALUES ($1, $2, $3, $4) RETURNING id`,
		f.sessionID, f.staffID, f.accessSessionID, now).Scan(&f.completedSaleID))

	t.Cleanup(func() {
		// Each test runs in its own isolated records; delete in FK order.
		_, _ = db.ExecContext(ctx, `DELETE FROM discount_releases WHERE check_discount_allocation_id IN (SELECT cda.id FROM check_discount_allocations cda JOIN check_discounts cd ON cd.id = cda.check_discount_id WHERE cd.check_id = $1)`, f.checkID)
		_, _ = db.ExecContext(ctx, `DELETE FROM check_discounts WHERE check_id = $1`, f.checkID)
		_, _ = db.ExecContext(ctx, `DELETE FROM refund_completions WHERE refund_id IN (SELECT id FROM refunds WHERE check_id = $1)`, f.checkID)
		_, _ = db.ExecContext(ctx, `DELETE FROM refund_payment_allocations WHERE refund_id IN (SELECT id FROM refunds WHERE check_id = $1)`, f.checkID)
		_, _ = db.ExecContext(ctx, `DELETE FROM refund_adjustment_allocations WHERE refund_id IN (SELECT id FROM refunds WHERE check_id = $1)`, f.checkID)
		_, _ = db.ExecContext(ctx, `DELETE FROM refunds WHERE check_id = $1`, f.checkID)
		_, _ = db.ExecContext(ctx, `DELETE FROM payment_voids WHERE payment_id IN (SELECT id FROM payments WHERE check_id = $1)`, f.checkID)
		_, _ = db.ExecContext(ctx, `DELETE FROM payments WHERE check_id = $1`, f.checkID)
		_, _ = db.ExecContext(ctx, `DELETE FROM sales_comps WHERE charge_adjustment_id IN (SELECT id FROM charge_adjustments WHERE check_id = $1)`, f.checkID)
		_, _ = db.ExecContext(ctx, `DELETE FROM preparation_cancellations WHERE preparation_unit_id IN (SELECT pu.id FROM preparation_units pu JOIN order_items oi ON oi.id = pu.order_item_id WHERE oi.order_id = $1)`, f.orderID)
		_, _ = db.ExecContext(ctx, `DELETE FROM charge_adjustments WHERE check_id = $1`, f.checkID)
		_, _ = db.ExecContext(ctx, `DELETE FROM preparation_remakes WHERE preparation_unit_id IN (SELECT pu.id FROM preparation_units pu JOIN order_items oi ON oi.id = pu.order_item_id WHERE oi.order_id = $1)`, f.orderID)
		_, _ = db.ExecContext(ctx, `DELETE FROM preparation_wastes WHERE preparation_unit_id IN (SELECT pu.id FROM preparation_units pu JOIN order_items oi ON oi.id = pu.order_item_id WHERE oi.order_id = $1)`, f.orderID)
		_, _ = db.ExecContext(ctx, `DELETE FROM preparation_units WHERE order_item_id IN (SELECT id FROM order_items WHERE order_id = $1)`, f.orderID)
		_, _ = db.ExecContext(ctx, `DELETE FROM order_items WHERE order_id = $1`, f.orderID)
		_, _ = db.ExecContext(ctx, `DELETE FROM orders WHERE id = $1`, f.orderID)
		_, _ = db.ExecContext(ctx, `DELETE FROM completed_sales WHERE id = $1`, f.completedSaleID)
		_, _ = db.ExecContext(ctx, `DELETE FROM charge_allocations WHERE check_id = $1`, f.checkID)
		_, _ = db.ExecContext(ctx, `DELETE FROM committed_items WHERE order_draft_id = $1`, f.draftID)
		_, _ = db.ExecContext(ctx, `DELETE FROM order_draft_items WHERE order_draft_id = $1`, f.draftID)
		_, _ = db.ExecContext(ctx, `DELETE FROM checks WHERE id = $1`, f.checkID)
		_, _ = db.ExecContext(ctx, `DELETE FROM order_drafts WHERE id = $1`, f.draftID)
		_, _ = db.ExecContext(ctx, `DELETE FROM service_sessions WHERE id = $1`, f.sessionID)
		_, _ = db.ExecContext(ctx, `DELETE FROM menu_items WHERE category_id = $1`, f.categoryID)
		_, _ = db.ExecContext(ctx, `DELETE FROM menu_categories WHERE id = $1`, f.categoryID)
		_, _ = db.ExecContext(ctx, `DELETE FROM sales_shifts WHERE id = $1`, f.shiftID)
		_, _ = db.ExecContext(ctx, `DELETE FROM staff_access_sessions WHERE id = $1`, f.accessSessionID)
		_, _ = db.ExecContext(ctx, `DELETE FROM staff_identities WHERE id = $1`, f.staffID)
	})

	return f
}

func TestSharedMoneyViewsMigrationRerunnable(t *testing.T) {
	ctx := context.Background()
	sqlText, err := os.ReadFile("migrations/000036_create_shared_money_views.sql")
	require.NoError(t, err)

	_, err = databaseTestDB.ExecContext(ctx, string(sqlText))
	require.NoError(t, err)
}

func TestValidPaymentsView(t *testing.T) {
	db := databaseTestDB
	ctx := context.Background()
	f := seedMoneyViewFixture(t, db, 1)

	var cashStanding, qrStanding, cashVoided uuid.UUID
	require.NoError(t, db.QueryRowContext(ctx,
		`INSERT INTO payments (check_id, sales_shift_id, actor_staff_identity_id, staff_access_session_id, applied_amount_vnd, method, cash_tendered_vnd, change_due_vnd, received_at)
		 VALUES ($1, $2, $3, $4, 40000, 'CASH', 40000, 0, $5) RETURNING id`,
		f.checkID, f.shiftID, f.staffID, f.accessSessionID, f.now).Scan(&cashStanding))
	require.NoError(t, db.QueryRowContext(ctx,
		`INSERT INTO payments (check_id, sales_shift_id, actor_staff_identity_id, staff_access_session_id, applied_amount_vnd, method, received_at)
		 VALUES ($1, $2, $3, $4, 30000, 'MANUAL_QR', $5) RETURNING id`,
		f.checkID, f.shiftID, f.staffID, f.accessSessionID, f.now).Scan(&qrStanding))
	require.NoError(t, db.QueryRowContext(ctx,
		`INSERT INTO payments (check_id, sales_shift_id, actor_staff_identity_id, staff_access_session_id, applied_amount_vnd, method, cash_tendered_vnd, change_due_vnd, received_at)
		 VALUES ($1, $2, $3, $4, 50000, 'CASH', 50000, 0, $5) RETURNING id`,
		f.checkID, f.shiftID, f.staffID, f.accessSessionID, f.now).Scan(&cashVoided))

	_, err := db.ExecContext(ctx,
		`INSERT INTO payment_voids (payment_id, sales_shift_id, amount_vnd, reason, actor_staff_identity_id, staff_access_session_id, approved_by_staff_identity_id, occurred_at)
		 VALUES ($1, $2, 50000, 'WRONG_AMOUNT', $3, $4, $3, $5)`,
		cashVoided, f.shiftID, f.staffID, f.accessSessionID, f.now)
	require.NoError(t, err)

	// A completed refund allocated against the standing CASH payment must not exclude it.
	var refundID uuid.UUID
	require.NoError(t, db.QueryRowContext(ctx,
		`INSERT INTO refunds (check_id, sales_shift_id, method, amount_vnd, reason, actor_staff_identity_id, staff_access_session_id, approved_by_staff_identity_id, created_at)
		 VALUES ($1, $2, 'CASH', 10000, 'CUSTOMER_REQUEST', $3, $4, $3, $5) RETURNING id`,
		f.checkID, f.shiftID, f.staffID, f.accessSessionID, f.now).Scan(&refundID))
	_, err = db.ExecContext(ctx,
		`INSERT INTO refund_payment_allocations (refund_id, payment_id, amount_vnd) VALUES ($1, $2, 10000)`,
		refundID, cashStanding)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx,
		`INSERT INTO refund_completions (refund_id, completed_by_staff_identity_id, staff_access_session_id, completed_at)
		 VALUES ($1, $2, $3, $4)`,
		refundID, f.staffID, f.accessSessionID, f.now)
	require.NoError(t, err)

	rows, err := db.QueryContext(ctx,
		`SELECT id, applied_amount_vnd FROM valid_payments WHERE check_id = $1 ORDER BY applied_amount_vnd`,
		f.checkID)
	require.NoError(t, err)
	defer rows.Close()

	got := map[uuid.UUID]int64{}
	for rows.Next() {
		var id uuid.UUID
		var amt int64
		require.NoError(t, rows.Scan(&id, &amt))
		got[id] = amt
	}
	require.NoError(t, rows.Err())
	assert.Equal(t, map[uuid.UUID]int64{
		qrStanding:   30000,
		cashStanding: 40000,
	}, got)
}

func TestCompletedRefundsView(t *testing.T) {
	db := databaseTestDB
	ctx := context.Background()
	f := seedMoneyViewFixture(t, db, 2)

	insertRefund := func(method string, amt int64, completedSaleID *uuid.UUID, complete bool) uuid.UUID {
		var id uuid.UUID
		require.NoError(t, db.QueryRowContext(ctx,
			`INSERT INTO refunds (check_id, completed_sale_id, sales_shift_id, method, amount_vnd, reason, actor_staff_identity_id, staff_access_session_id, approved_by_staff_identity_id, created_at)
			 VALUES ($1, $2, $3, $4, $5, 'CUSTOMER_REQUEST', $6, $7, $6, $8) RETURNING id`,
			f.checkID, completedSaleID, f.shiftID, method, amt, f.staffID, f.accessSessionID, f.now).Scan(&id))
		if complete {
			_, err := db.ExecContext(ctx,
				`INSERT INTO refund_completions (refund_id, completed_by_staff_identity_id, staff_access_session_id, completed_at)
				 VALUES ($1, $2, $3, $4)`,
				id, f.staffID, f.accessSessionID, f.now.Add(time.Minute))
			require.NoError(t, err)
		}
		return id
	}

	liveCash := insertRefund("CASH", 10000, nil, true)
	liveQR := insertRefund("MANUAL_QR", 15000, nil, true)
	_ = insertRefund("MANUAL_QR", 20000, nil, false)
	postSaleCash := insertRefund("CASH", 25000, &f.completedSaleID, true)

	rows, err := db.QueryContext(ctx,
		`SELECT id, completion_id, completed_at, completed_sale_id, amount_vnd
		 FROM completed_refunds WHERE check_id = $1 ORDER BY amount_vnd`,
		f.checkID)
	require.NoError(t, err)
	defer rows.Close()

	type row struct {
		id              uuid.UUID
		completionID    uuid.UUID
		completedAt     time.Time
		completedSaleID uuid.NullUUID
		amount          int64
	}
	var got []row
	for rows.Next() {
		var r row
		require.NoError(t, rows.Scan(&r.id, &r.completionID, &r.completedAt, &r.completedSaleID, &r.amount))
		got = append(got, r)
	}
	require.NoError(t, rows.Err())
	require.Len(t, got, 3)

	assert.Equal(t, liveCash, got[0].id)
	assert.False(t, got[0].completedSaleID.Valid)
	assert.NotEqual(t, uuid.Nil, got[0].completionID)

	assert.Equal(t, liveQR, got[1].id)
	assert.False(t, got[1].completedSaleID.Valid)
	assert.NotEqual(t, uuid.Nil, got[1].completionID)

	assert.Equal(t, postSaleCash, got[2].id)
	assert.True(t, got[2].completedSaleID.Valid)
	assert.Equal(t, f.completedSaleID, got[2].completedSaleID.UUID)
	assert.NotEqual(t, uuid.Nil, got[2].completionID)
}

func TestBillablePreparationUnitsView(t *testing.T) {
	db := databaseTestDB
	ctx := context.Background()
	f := seedMoneyViewFixture(t, db, 3)

	insertUnit := func(unitNum int, state, priority string, remakeOf *uuid.UUID) uuid.UUID {
		var id uuid.UUID
		require.NoError(t, db.QueryRowContext(ctx,
			`INSERT INTO preparation_units (order_item_id, unit_number, state, service_number, category_name, item_name, priority, remake_of_preparation_unit_id, queued_at)
			 VALUES ($1, $2, $3, 'MVTEST', 'Cat', 'Latte', $4, $5, $6) RETURNING id`,
			f.orderItem1ID, unitNum, state, priority, remakeOf, f.now).Scan(&id))
		return id
	}

	uQueued := insertUnit(1, "QUEUED", "STANDARD", nil)
	uInPrep := insertUnit(2, "IN_PREPARATION", "STANDARD", nil)
	uReady := insertUnit(3, "READY", "STANDARD", nil)
	uFulfilled := insertUnit(4, "FULFILLED", "STANDARD", nil)
	uWasted := insertUnit(5, "WASTED", "STANDARD", nil)
	uCancelled := insertUnit(6, "CANCELLED", "STANDARD", nil)
	uRemakeFulfilled := insertUnit(7, "FULFILLED", "REMAKE", &uWasted)
	uRemakeCancelled := insertUnit(8, "CANCELLED", "REMAKE", &uWasted)

	// Mark uWasted with a waste + comp adjustment.
	var wasteID, compAdjID uuid.UUID
	require.NoError(t, db.QueryRowContext(ctx,
		`INSERT INTO preparation_wastes (preparation_unit_id, prior_state, reason, actor_staff_identity_id, staff_access_session_id, occurred_at)
		 VALUES ($1, 'READY', 'QUALITY_FAILURE', $2, $3, $4) RETURNING id`,
		uWasted, f.staffID, f.accessSessionID, f.now).Scan(&wasteID))
	require.NoError(t, db.QueryRowContext(ctx,
		`INSERT INTO charge_adjustments (kind, scope, preparation_unit_id, preparation_waste_id, charge_allocation_id, check_id, sales_shift_id, amount_vnd, created_at)
		 VALUES ('COMP', 'LIVE_CHECK', $1, $2, $3, $4, $5, 30000, $6) RETURNING id`,
		uWasted, wasteID, f.alloc1ID, f.checkID, f.shiftID, f.now).Scan(&compAdjID))
	_, err := db.ExecContext(ctx,
		`INSERT INTO sales_comps (preparation_waste_id, charge_adjustment_id, reason, actor_staff_identity_id, staff_access_session_id, approved_by_staff_identity_id, occurred_at)
		 VALUES ($1, $2, 'QUALITY_FAILURE', $3, $4, $3, $5)`,
		wasteID, compAdjID, f.staffID, f.accessSessionID, f.now)
	require.NoError(t, err)

	// Cancel both the STANDARD unit and one REMAKE unit.
	for _, id := range []uuid.UUID{uCancelled, uRemakeCancelled} {
		_, err = db.ExecContext(ctx,
			`INSERT INTO preparation_cancellations (preparation_unit_id, kind, reason, actor_staff_identity_id, staff_access_session_id, occurred_at)
			 VALUES ($1, 'CANCELLATION', 'CUSTOMER_REQUEST', $2, $3, $4)`,
			id, f.staffID, f.accessSessionID, f.now)
		require.NoError(t, err)
	}

	rows, err := db.QueryContext(ctx,
		`SELECT id FROM billable_preparation_units WHERE order_item_id = $1 ORDER BY unit_number`,
		f.orderItem1ID)
	require.NoError(t, err)
	defer rows.Close()

	var got []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		require.NoError(t, rows.Scan(&id))
		got = append(got, id)
	}
	require.NoError(t, rows.Err())
	assert.Equal(t, []uuid.UUID{uQueued, uInPrep, uReady, uFulfilled, uWasted}, got)
	assert.NotContains(t, got, uCancelled)
	assert.NotContains(t, got, uRemakeFulfilled)
	assert.NotContains(t, got, uRemakeCancelled)
}

func TestCheckFinancialsView(t *testing.T) {
	db := databaseTestDB
	ctx := context.Background()

	t.Run("empty_check", func(t *testing.T) {
		f := seedMoneyViewFixture(t, db, 4)
		// Remove seeded allocations to test a truly empty check.
		_, err := db.ExecContext(ctx, `DELETE FROM charge_allocations WHERE check_id = $1`, f.checkID)
		require.NoError(t, err)

		var storedCharge, baseCharge, discount, liveAdj, origPay, voidPay, mismatched, validPay, liveRef int64
		var discountsLocked bool
		err = db.QueryRowContext(ctx,
			`SELECT stored_charge_vnd, discounts_locked, base_charge_vnd, discount_vnd,
			        live_adjustment_vnd, original_payment_vnd, voided_payment_vnd,
			        mismatched_voids, valid_payment_vnd, completed_live_refund_vnd
			 FROM check_financials WHERE check_id = $1`, f.checkID).
			Scan(&storedCharge, &discountsLocked, &baseCharge, &discount,
				&liveAdj, &origPay, &voidPay, &mismatched, &validPay, &liveRef)
		require.NoError(t, err)

		assert.False(t, discountsLocked)
		assert.Zero(t, storedCharge)
		assert.Zero(t, baseCharge)
		assert.Zero(t, discount)
		assert.Zero(t, liveAdj)
		assert.Zero(t, origPay)
		assert.Zero(t, voidPay)
		assert.Zero(t, mismatched)
		assert.Zero(t, validPay)
		assert.Zero(t, liveRef)
	})

	t.Run("full_lifecycle_live_and_post_sale", func(t *testing.T) {
		f := seedMoneyViewFixture(t, db, 5)
		// f has alloc1: 2*30000 = 60000, alloc2: 1*40000 = 40000 => base 100000.

		// Promotions: ITEM 5000 + BILL 10000 => discount 15000.
		var campID, itemPromoID, billPromoID, cd1, cd2 uuid.UUID
		require.NoError(t, db.QueryRowContext(ctx,
			`INSERT INTO promotion_campaigns (name, starts_on) VALUES ('Camp MV', '2026-01-01') RETURNING id`).Scan(&campID))
		require.NoError(t, db.QueryRowContext(ctx,
			`INSERT INTO promotions (campaign_id, name, scope, kind, value, whole_menu)
			 VALUES ($1, 'Item 5k', 'ITEM', 'FIXED', 5000, true) RETURNING id`, campID).Scan(&itemPromoID))
		require.NoError(t, db.QueryRowContext(ctx,
			`INSERT INTO promotions (campaign_id, name, scope, kind, value)
			 VALUES ($1, 'Bill 10k', 'BILL', 'FIXED', 10000) RETURNING id`, campID).Scan(&billPromoID))
		t.Cleanup(func() {
			_, _ = db.ExecContext(ctx, `DELETE FROM promotions WHERE campaign_id = $1`, campID)
			_, _ = db.ExecContext(ctx, `DELETE FROM promotion_campaigns WHERE id = $1`, campID)
		})

		require.NoError(t, db.QueryRowContext(ctx,
			`INSERT INTO check_discounts (check_id, promotion_id, campaign_id, campaign_name, promotion_name, scope, kind, value)
			 VALUES ($1, $2, $3, 'Camp MV', 'Item 5k', 'ITEM', 'FIXED', 5000) RETURNING id`,
			f.checkID, itemPromoID, campID).Scan(&cd1))
		_, err := db.ExecContext(ctx,
			`INSERT INTO check_discount_allocations (check_discount_id, charge_allocation_id, amount_vnd) VALUES ($1, $2, 5000)`,
			cd1, f.alloc1ID)
		require.NoError(t, err)

		require.NoError(t, db.QueryRowContext(ctx,
			`INSERT INTO check_discounts (check_id, promotion_id, campaign_id, campaign_name, promotion_name, scope, kind, value)
			 VALUES ($1, $2, $3, 'Camp MV', 'Bill 10k', 'BILL', 'FIXED', 10000) RETURNING id`,
			f.checkID, billPromoID, campID).Scan(&cd2))
		_, err = db.ExecContext(ctx,
			`INSERT INTO check_discount_allocations (check_discount_id, charge_allocation_id, amount_vnd) VALUES ($1, $2, 10000)`,
			cd2, f.alloc2ID)
		require.NoError(t, err)

		// Units for adjustments.
		var u1, u2, u3, w1, w2 uuid.UUID
		require.NoError(t, db.QueryRowContext(ctx,
			`INSERT INTO preparation_units (order_item_id, unit_number, state, service_number, category_name, item_name, queued_at)
			 VALUES ($1, 1, 'CANCELLED', 'MVTEST', 'Cat', 'Latte', $2) RETURNING id`, f.orderItem1ID, f.now).Scan(&u1))
		require.NoError(t, db.QueryRowContext(ctx,
			`INSERT INTO preparation_units (order_item_id, unit_number, state, service_number, category_name, item_name, queued_at)
			 VALUES ($1, 2, 'WASTED', 'MVTEST', 'Cat', 'Latte', $2) RETURNING id`, f.orderItem1ID, f.now).Scan(&u2))
		require.NoError(t, db.QueryRowContext(ctx,
			`INSERT INTO preparation_units (order_item_id, unit_number, state, service_number, category_name, item_name, queued_at)
			 VALUES ($1, 1, 'WASTED', 'MVTEST', 'Cat', 'Tea', $2) RETURNING id`, f.orderItem2ID, f.now).Scan(&u3))
		require.NoError(t, db.QueryRowContext(ctx,
			`INSERT INTO preparation_wastes (preparation_unit_id, prior_state, reason, actor_staff_identity_id, staff_access_session_id, occurred_at)
			 VALUES ($1, 'READY', 'QUALITY_FAILURE', $2, $3, $4) RETURNING id`, u2, f.staffID, f.accessSessionID, f.now).Scan(&w1))
		require.NoError(t, db.QueryRowContext(ctx,
			`INSERT INTO preparation_wastes (preparation_unit_id, prior_state, reason, actor_staff_identity_id, staff_access_session_id, occurred_at)
			 VALUES ($1, 'READY', 'QUALITY_FAILURE', $2, $3, $4) RETURNING id`, u3, f.staffID, f.accessSessionID, f.now).Scan(&w2))

		// LIVE_CHECK CANCELLATION (25000) + LIVE_CHECK COMP (10000) = 35000; POST_SALE COMP (15000) excluded.
		_, err = db.ExecContext(ctx,
			`INSERT INTO charge_adjustments (kind, scope, preparation_unit_id, charge_allocation_id, check_id, sales_shift_id, amount_vnd, created_at)
			 VALUES ('CANCELLATION', 'LIVE_CHECK', $1, $2, $3, $4, 25000, $5)`,
			u1, f.alloc1ID, f.checkID, f.shiftID, f.now)
		require.NoError(t, err)
		_, err = db.ExecContext(ctx,
			`INSERT INTO charge_adjustments (kind, scope, preparation_unit_id, preparation_waste_id, charge_allocation_id, check_id, sales_shift_id, amount_vnd, created_at)
			 VALUES ('COMP', 'LIVE_CHECK', $1, $2, $3, $4, $5, 10000, $6)`,
			u2, w1, f.alloc1ID, f.checkID, f.shiftID, f.now)
		require.NoError(t, err)
		_, err = db.ExecContext(ctx,
			`INSERT INTO charge_adjustments (kind, scope, preparation_unit_id, preparation_waste_id, charge_allocation_id, check_id, completed_sale_id, sales_shift_id, amount_vnd, created_at)
			 VALUES ('COMP', 'POST_SALE', $1, $2, $3, $4, $5, $6, 15000, $7)`,
			u3, w2, f.alloc2ID, f.checkID, f.completedSaleID, f.shiftID, f.now)
		require.NoError(t, err)

		// Standing payment 60000 + whole-voided payment 50000.
		var voidedPay uuid.UUID
		_, err = db.ExecContext(ctx,
			`INSERT INTO payments (check_id, sales_shift_id, actor_staff_identity_id, staff_access_session_id, applied_amount_vnd, method, cash_tendered_vnd, change_due_vnd, received_at)
			 VALUES ($1, $2, $3, $4, 60000, 'CASH', 60000, 0, $5)`,
			f.checkID, f.shiftID, f.staffID, f.accessSessionID, f.now)
		require.NoError(t, err)
		require.NoError(t, db.QueryRowContext(ctx,
			`INSERT INTO payments (check_id, sales_shift_id, actor_staff_identity_id, staff_access_session_id, applied_amount_vnd, method, cash_tendered_vnd, change_due_vnd, received_at)
			 VALUES ($1, $2, $3, $4, 50000, 'CASH', 50000, 0, $5) RETURNING id`,
			f.checkID, f.shiftID, f.staffID, f.accessSessionID, f.now).Scan(&voidedPay))
		_, err = db.ExecContext(ctx,
			`INSERT INTO payment_voids (payment_id, sales_shift_id, amount_vnd, reason, actor_staff_identity_id, staff_access_session_id, approved_by_staff_identity_id, occurred_at)
			 VALUES ($1, $2, 50000, 'WRONG_AMOUNT', $3, $4, $3, $5)`,
			voidedPay, f.shiftID, f.staffID, f.accessSessionID, f.now)
		require.NoError(t, err)

		// Completed live refund 10000 + pending QR refund 5000 (excl) + completed post-sale refund 15000 (excl).
		var liveRefID, postSaleRefID uuid.UUID
		require.NoError(t, db.QueryRowContext(ctx,
			`INSERT INTO refunds (check_id, sales_shift_id, method, amount_vnd, reason, actor_staff_identity_id, staff_access_session_id, approved_by_staff_identity_id, created_at)
			 VALUES ($1, $2, 'CASH', 10000, 'CUSTOMER_REQUEST', $3, $4, $3, $5) RETURNING id`,
			f.checkID, f.shiftID, f.staffID, f.accessSessionID, f.now).Scan(&liveRefID))
		_, err = db.ExecContext(ctx,
			`INSERT INTO refund_completions (refund_id, completed_by_staff_identity_id, staff_access_session_id, completed_at)
			 VALUES ($1, $2, $3, $4)`, liveRefID, f.staffID, f.accessSessionID, f.now)
		require.NoError(t, err)
		_, err = db.ExecContext(ctx,
			`INSERT INTO refunds (check_id, sales_shift_id, method, amount_vnd, reason, actor_staff_identity_id, staff_access_session_id, approved_by_staff_identity_id, created_at)
			 VALUES ($1, $2, 'MANUAL_QR', 5000, 'CUSTOMER_REQUEST', $3, $4, $3, $5)`,
			f.checkID, f.shiftID, f.staffID, f.accessSessionID, f.now)
		require.NoError(t, err)
		require.NoError(t, db.QueryRowContext(ctx,
			`INSERT INTO refunds (check_id, completed_sale_id, sales_shift_id, method, amount_vnd, reason, actor_staff_identity_id, staff_access_session_id, approved_by_staff_identity_id, created_at)
			 VALUES ($1, $2, $3, 'CASH', 15000, 'CUSTOMER_REQUEST', $4, $5, $4, $6) RETURNING id`,
			f.checkID, f.completedSaleID, f.shiftID, f.staffID, f.accessSessionID, f.now).Scan(&postSaleRefID))
		_, err = db.ExecContext(ctx,
			`INSERT INTO refund_completions (refund_id, completed_by_staff_identity_id, staff_access_session_id, completed_at)
			 VALUES ($1, $2, $3, $4)`, postSaleRefID, f.staffID, f.accessSessionID, f.now)
		require.NoError(t, err)

		var baseCharge, discount, liveAdj, origPay, voidPay, mismatched, validPay, liveRef int64
		err = db.QueryRowContext(ctx,
			`SELECT base_charge_vnd, discount_vnd, live_adjustment_vnd,
			        original_payment_vnd, voided_payment_vnd, mismatched_voids,
			        valid_payment_vnd, completed_live_refund_vnd
			 FROM check_financials WHERE check_id = $1`, f.checkID).
			Scan(&baseCharge, &discount, &liveAdj, &origPay, &voidPay, &mismatched, &validPay, &liveRef)
		require.NoError(t, err)

		assert.Equal(t, int64(100000), baseCharge)
		assert.Equal(t, int64(15000), discount)
		assert.Equal(t, int64(35000), liveAdj)
		assert.Equal(t, int64(110000), origPay)
		assert.Equal(t, int64(50000), voidPay)
		assert.Equal(t, int64(0), mismatched)
		assert.Equal(t, int64(60000), validPay)
		assert.Equal(t, int64(10000), liveRef)
	})

	t.Run("mismatched_partial_void", func(t *testing.T) {
		f := seedMoneyViewFixture(t, db, 6)

		var payID uuid.UUID
		require.NoError(t, db.QueryRowContext(ctx,
			`INSERT INTO payments (check_id, sales_shift_id, actor_staff_identity_id, staff_access_session_id, applied_amount_vnd, method, cash_tendered_vnd, change_due_vnd, received_at)
			 VALUES ($1, $2, $3, $4, 50000, 'CASH', 50000, 0, $5) RETURNING id`,
			f.checkID, f.shiftID, f.staffID, f.accessSessionID, f.now).Scan(&payID))
		// Direct partial void bypassing service guards must raise mismatched_voids = 1.
		_, err := db.ExecContext(ctx,
			`INSERT INTO payment_voids (payment_id, sales_shift_id, amount_vnd, reason, actor_staff_identity_id, staff_access_session_id, approved_by_staff_identity_id, occurred_at)
			 VALUES ($1, $2, 30000, 'WRONG_AMOUNT', $3, $4, $3, $5)`,
			payID, f.shiftID, f.staffID, f.accessSessionID, f.now)
		require.NoError(t, err)

		var origPay, voidPay, mismatched, validPay int64
		err = db.QueryRowContext(ctx,
			`SELECT original_payment_vnd, voided_payment_vnd, mismatched_voids, valid_payment_vnd
			 FROM check_financials WHERE check_id = $1`, f.checkID).
			Scan(&origPay, &voidPay, &mismatched, &validPay)
		require.NoError(t, err)

		assert.Equal(t, int64(50000), origPay)
		assert.Equal(t, int64(30000), voidPay)
		assert.Equal(t, int64(1), mismatched)
		assert.Equal(t, int64(0), validPay)
	})
}
