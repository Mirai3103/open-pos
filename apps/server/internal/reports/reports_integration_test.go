//go:build integration

package reports_test

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/reports"
	"github.com/Mirai3103/open-pos/apps/server/internal/testdb"
	"github.com/Mirai3103/open-pos/apps/server/internal/testworld"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var reportsTestDB *sql.DB

func TestMain(m *testing.M) {
	os.Exit(testdb.Run(m, "reports", func(db *sql.DB) {
		reportsTestDB = db
	}))
}

type apiEnvelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Error   *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

type staffSeed struct {
	actor       command.Actor
	token       string
	displayName string
}

type reportsFixture struct {
	db  *sql.DB
	app *echo.Echo

	from     time.Time
	to       time.Time
	tzOffset int

	manager  staffSeed
	cashierA staffSeed
	cashierB staffSeed
	barista  staffSeed

	closedShiftID uuid.UUID
	activeShiftID uuid.UUID
	espressoID    uuid.UUID
	coffeeID      uuid.UUID
	teaID         uuid.UUID
}

func (f *reportsFixture) periodQuery() string {
	v := url.Values{}
	v.Set("from", f.from.Format(time.RFC3339))
	v.Set("to", f.to.Format(time.RFC3339))
	v.Set("tz_offset_minutes", fmt.Sprintf("%d", f.tzOffset))
	return v.Encode()
}

func (f *reportsFixture) get(path, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if token != "" {
		req.Header.Set(echo.HeaderAuthorization, "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	f.app.ServeHTTP(rec, req)
	return rec
}

func (f *reportsFixture) auditDenialCount(t *testing.T, staffID uuid.UUID) int {
	t.Helper()
	var count int
	require.NoError(t, f.db.QueryRow(`
		SELECT count(*)
		FROM audit_events
		WHERE event_type = $1 AND actor_id = $2`,
		reports.EventAuthorizationDenied, staffID,
	).Scan(&count))
	return count
}

func decodeEnvelope(t *testing.T, rec *httptest.ResponseRecorder) apiEnvelope {
	t.Helper()
	var env apiEnvelope
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env), rec.Body.String())
	return env
}

func newStaffSeed(t *testing.T, q *sqlc.Queries, displayName, loginCode, role, workspace string) staffSeed {
	t.Helper()
	ctx := context.Background()
	row, err := q.CreateStaffIdentity(ctx, sqlc.CreateStaffIdentityParams{
		DisplayName: displayName,
		Btrim:       loginCode,
		PinHash:     "",
		Enabled:     true,
	})
	require.NoError(t, err)
	require.NoError(t, q.AddStaffRole(ctx, sqlc.AddStaffRoleParams{
		StaffIdentityID: row.ID,
		Role:            role,
	}))

	token := "reports-token-" + uuid.NewString()
	now := time.Now().UTC()
	session, err := q.CreateStaffSession(ctx, sqlc.CreateStaffSessionParams{
		TokenHash:           auth.HashToken(token),
		StaffIdentityID:     row.ID,
		State:               auth.SessionStateActive,
		ActiveWorkspace:     sql.NullString{String: workspace, Valid: workspace != ""},
		LastAuthenticatedAt: now,
		LastHumanActivityAt: now,
		ExpiresAt:           now.Add(12 * time.Hour),
	})
	require.NoError(t, err)

	return staffSeed{
		actor:       command.Actor{StaffID: row.ID, SessionID: session.ID},
		token:       token,
		displayName: displayName,
	}
}

func mustInsertUUID(t *testing.T, db *sql.DB, query string, args ...any) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	require.NoError(t, db.QueryRow(query, args...).Scan(&id))
	return id
}

func mustExec(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	_, err := db.Exec(query, args...)
	require.NoError(t, err)
}

// truncateReports empties the operational, catalog, promotion, and staff
// tables while preserving store_profile.
func truncateReports(t *testing.T, db *sql.DB) {
	t.Helper()
	mustExec(t, db, `
		TRUNCATE
			promotions,
			promotion_campaigns,
			audit_events,
			shift_discrepancies,
			shift_closures,
			shift_qr_observations,
			shift_cash_counts,
			shift_reconciliations,
			cash_movements,
			refund_completions,
			refund_adjustment_allocations,
			refund_payment_allocations,
			refunds,
			payment_voids,
			sales_comps,
			preparation_cancellations,
			charge_adjustments,
			preparation_state_corrections,
			preparation_remakes,
			preparation_wastes,
			preparation_alerts,
			preparation_unit_transitions,
			preparation_units,
			order_items,
			orders,
			completed_sales,
			charge_allocations,
			payments,
			committed_item_modifier_options,
			committed_items,
			order_draft_item_modifier_options,
			order_draft_items,
			order_drafts,
			checks,
			table_assignments,
			service_sessions,
			tables,
			sales_shifts,
			modifier_group_default_options,
			item_modifier_group_exclusions,
			category_modifier_groups,
			item_modifier_groups,
			modifier_options,
			modifier_groups,
			menu_item_sizes,
			menu_items,
			menu_categories,
			staff_access_sessions,
			staff_operational_roles,
			staff_identities
		CASCADE`)
}

// newReportsFixture keeps direct SQL seeding because TestReportsEndpointsAndAccountingInvariants
// asserts exact KDS wait/prep/total/P90/handoff durations and closed-shift history
// timestamps that real commands (stamping now()) cannot produce without backdating.
func newReportsFixture(t *testing.T) *reportsFixture {
	t.Helper()
	require.NotNil(t, reportsTestDB, "TestMain binds the package pool")

	db := reportsTestDB
	q := sqlc.New(db)

	truncateReports(t, db)
	mustExec(t, db, `
		INSERT INTO store_profile (id, store_name, address, hotline, transfer_prefix)
		VALUES (1, 'The MAY Coffee', '123 Lê Lợi', '0909000111', 'MAY')
		ON CONFLICT (id) DO NOTHING`)

	slices := reports.NewSlices(db, q)
	app := echo.New()
	slices.RegisterRoutes(app.Group("/api/v1"), auth.NewMiddleware(q).RequireAuth())

	now := time.Now().UTC().Truncate(time.Second)
	f := &reportsFixture{
		db:       db,
		app:      app,
		from:     now.Add(-24 * time.Hour),
		to:       now.Add(24 * time.Hour),
		tzOffset: 420,
		manager:  newStaffSeed(t, q, "Quản lý Minh", "MGR01", auth.RoleManager, auth.WorkspaceManager),
		cashierA: newStaffSeed(t, q, "Thu ngân An", "CSHA1", auth.RoleCashier, ""),
		cashierB: newStaffSeed(t, q, "Thu ngân Bình", "CSHB2", auth.RoleCashier, ""),
		barista:  newStaffSeed(t, q, "Pha chế Chi", "BAR01", auth.RoleBarista, ""),
	}

	// Catalog: 2 categories, 3 active menu items (2 sold + 1 zero-mover), 1 modifier group/option.
	catCoffeeID := mustInsertUUID(t, db, `
		INSERT INTO menu_categories (name, normalized_name, display_order)
		VALUES ('Cà phê', 'ca phe', 1) RETURNING id`)
	catTeaID := mustInsertUUID(t, db, `
		INSERT INTO menu_categories (name, normalized_name, display_order)
		VALUES ('Trà', 'tra', 2) RETURNING id`)

	f.coffeeID = mustInsertUUID(t, db, `
		INSERT INTO menu_items (category_id, name, normalized_name, price_vnd, available)
		VALUES ($1, 'Cà phê sữa', 'ca phe sua', NULL, true) RETURNING id`, catCoffeeID)
	sizeMID := mustInsertUUID(t, db, `
		INSERT INTO menu_item_sizes (menu_item_id, name, normalized_name, price_vnd, available)
		VALUES ($1, 'M', 'm', 30000, true) RETURNING id`, f.coffeeID)
	sizeLID := mustInsertUUID(t, db, `
		INSERT INTO menu_item_sizes (menu_item_id, name, normalized_name, price_vnd, available)
		VALUES ($1, 'L', 'l', 40000, true) RETURNING id`, f.coffeeID)

	f.espressoID = mustInsertUUID(t, db, `
		INSERT INTO menu_items (category_id, name, normalized_name, price_vnd, available)
		VALUES ($1, 'Espresso', 'espresso', 25000, true) RETURNING id`, catCoffeeID)

	f.teaID = mustInsertUUID(t, db, `
		INSERT INTO menu_items (category_id, name, normalized_name, price_vnd, available)
		VALUES ($1, 'Trà đào', 'tra dao', 35000, true) RETURNING id`, catTeaID)

	modGroupID := mustInsertUUID(t, db, `
		INSERT INTO modifier_groups (name, normalized_name, min_selections, max_selections)
		VALUES ('Topping', 'topping', 0, 2) RETURNING id`)
	modOptionID := mustInsertUUID(t, db, `
		INSERT INTO modifier_options (modifier_group_id, name, normalized_name, surcharge_vnd, available)
		VALUES ($1, 'Trân châu', 'tran chau', 10000, true) RETURNING id`, modGroupID)

	// Closed shift opened & closed by Cashier A with Pay In, Pay Out, and -10,000 VND cash discrepancy.
	closedOpenAt := now.Add(-6 * time.Hour)
	closedCloseAt := now.Add(-3 * time.Hour)
	sale1At := now.Add(-5 * time.Hour)
	sale2At := now.Add(-4 * time.Hour)

	f.closedShiftID = mustInsertUUID(t, db, `
		INSERT INTO sales_shifts (state, opened_by_staff_identity_id, opening_float_vnd, opened_at)
		VALUES ('CLOSED', $1, 500000, $2) RETURNING id`, f.cashierA.actor.StaffID, closedOpenAt)

	mustExec(t, db, `
		INSERT INTO cash_movements (
			sales_shift_id, method, amount_vnd, reason, note,
			initiated_by_staff_identity_id, initiated_staff_access_session_id,
			approved_by_staff_identity_id, occurred_at
		) VALUES
		($1, 'PAY_IN', 100000, 'ADD_CHANGE_FUND', 'Bổ sung tiền lẻ', $2, $3, $4, $5),
		($1, 'PAY_OUT', 50000, 'SAFE_DROP', 'Nộp két giữa ca', $2, $3, $4, $6)`,
		f.closedShiftID,
		f.cashierA.actor.StaffID, f.cashierA.actor.SessionID,
		f.manager.actor.StaffID,
		closedOpenAt.Add(10*time.Minute),
		closedOpenAt.Add(20*time.Minute),
	)

	// --- Sale 1: DINE_IN completed sale (Cà phê sữa M + Trân châu = 40,000 VND, Cash) ---
	session1ID := mustInsertUUID(t, db, `
		INSERT INTO service_sessions (service_number, service_mode, state, created_by_staff_identity_id, sales_shift_id, sequence, created_at)
		VALUES ('R00001', 'DINE_IN', 'CLOSED', $1, $2, 1, $3) RETURNING id`,
		f.cashierA.actor.StaffID, f.closedShiftID, sale1At)
	draft1ID := mustInsertUUID(t, db, `
		INSERT INTO order_drafts (service_session_id, state, created_at)
		VALUES ($1, 'COMMITTED', $2) RETURNING id`, session1ID, sale1At)
	draftItem1ID := mustInsertUUID(t, db, `
		INSERT INTO order_draft_items (order_draft_id, menu_item_id, size_id, quantity, modifier_key, created_at)
		VALUES ($1, $2, $3, 1, $4, $5) RETURNING id`,
		draft1ID, f.coffeeID, sizeMID, modOptionID.String(), sale1At)
	committedItem1ID := mustInsertUUID(t, db, `
		INSERT INTO committed_items (
			order_draft_id, source_draft_item_id, menu_item_id, category_name,
			item_name, size_name, quantity, unit_price_vnd, total_vnd, committed_at
		) VALUES ($1, $2, $3, 'Cà phê', 'Cà phê sữa', 'M', 1, 40000, 40000, $4) RETURNING id`,
		draft1ID, draftItem1ID, f.coffeeID, sale1At)
	mustExec(t, db, `
		INSERT INTO committed_item_modifier_options (
			committed_item_id, modifier_group_id, modifier_group_name,
			modifier_option_id, modifier_option_name, surcharge_vnd
		) VALUES ($1, $2, 'Topping', $3, 'Trân châu', 10000)`,
		committedItem1ID, modGroupID, modOptionID)
	check1ID := mustInsertUUID(t, db, `
		INSERT INTO checks (
			service_session_id, state, charge_vnd, created_at,
			settled_at, settled_by_staff_identity_id, settled_during_sales_shift_id, settled_staff_access_session_id
		) VALUES ($1, 'SETTLED', 40000, $2, $3, $4, $5, $6) RETURNING id`,
		session1ID, sale1At, sale1At.Add(time.Minute),
		f.cashierA.actor.StaffID, f.closedShiftID, f.cashierA.actor.SessionID)
	mustExec(t, db, `
		INSERT INTO charge_allocations (committed_item_id, check_id, quantity, created_at)
		VALUES ($1, $2, 1, $3)`, committedItem1ID, check1ID, sale1At)
	mustExec(t, db, `
		INSERT INTO payments (
			check_id, sales_shift_id, actor_staff_identity_id, staff_access_session_id,
			applied_amount_vnd, method, cash_tendered_vnd, change_due_vnd, received_at
		) VALUES ($1, $2, $3, $4, 40000, 'CASH', 50000, 10000, $5)`,
		check1ID, f.closedShiftID, f.cashierA.actor.StaffID, f.cashierA.actor.SessionID, sale1At.Add(time.Minute))
	order1ID := mustInsertUUID(t, db, `
		INSERT INTO orders (service_session_id, order_draft_id, submitted_by_staff_identity_id, submitted_staff_access_session_id, submitted_at)
		VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		session1ID, draft1ID, f.cashierA.actor.StaffID, f.cashierA.actor.SessionID, sale1At)
	orderItem1ID := mustInsertUUID(t, db, `
		INSERT INTO order_items (order_id, committed_item_id) VALUES ($1, $2) RETURNING id`, order1ID, committedItem1ID)
	unit1ID := mustInsertUUID(t, db, `
		INSERT INTO preparation_units (
			order_item_id, unit_number, state, service_number, category_name,
			item_name, size_name, queued_at, in_preparation_at
		) VALUES ($1, 1, 'FULFILLED', 'R00001', 'Cà phê', 'Cà phê sữa', 'M', $2, $3) RETURNING id`,
		orderItem1ID, sale1At, sale1At.Add(30*time.Second))
	mustExec(t, db, `
		INSERT INTO preparation_unit_transitions (
			preparation_unit_id, prior_state, resulting_state,
			actor_staff_identity_id, staff_access_session_id, occurred_at
		) VALUES
		($1, 'QUEUED', 'IN_PREPARATION', $2, $3, $4),
		($1, 'IN_PREPARATION', 'READY', $2, $3, $5),
		($1, 'READY', 'FULFILLED', $6, $7, $8)`,
		unit1ID, f.barista.actor.StaffID, f.barista.actor.SessionID,
		sale1At.Add(30*time.Second), sale1At.Add(120*time.Second),
		f.cashierA.actor.StaffID, f.cashierA.actor.SessionID, sale1At.Add(150*time.Second),
	)
	mustExec(t, db, `
		INSERT INTO completed_sales (service_session_id, completed_by_staff_identity_id, completed_staff_access_session_id, completed_at)
		VALUES ($1, $2, $3, $4)`,
		session1ID, f.cashierA.actor.StaffID, f.cashierA.actor.SessionID, sale1At.Add(3*time.Minute))

	// --- Sale 2: TAKEAWAY completed sale with cancel, waste+remake, waste+comp+cash refund, voided QR, valid QR ---
	session2ID := mustInsertUUID(t, db, `
		INSERT INTO service_sessions (service_number, service_mode, state, created_by_staff_identity_id, sales_shift_id, sequence, created_at)
		VALUES ('R00002', 'TAKEAWAY', 'CLOSED', $1, $2, 2, $3) RETURNING id`,
		f.cashierA.actor.StaffID, f.closedShiftID, sale2At)
	draft2ID := mustInsertUUID(t, db, `
		INSERT INTO order_drafts (service_session_id, state, created_at)
		VALUES ($1, 'COMMITTED', $2) RETURNING id`, session2ID, sale2At)

	draftItem2aID := mustInsertUUID(t, db, `
		INSERT INTO order_draft_items (order_draft_id, menu_item_id, quantity, preparation_note, created_at)
		VALUES ($1, $2, 1, 'ít đá', $3) RETURNING id`, draft2ID, f.teaID, sale2At)
	draftItem2bID := mustInsertUUID(t, db, `
		INSERT INTO order_draft_items (order_draft_id, menu_item_id, quantity, preparation_note, created_at)
		VALUES ($1, $2, 1, 'hủy trước pha', $3) RETURNING id`, draft2ID, f.teaID, sale2At)
	draftItem2cID := mustInsertUUID(t, db, `
		INSERT INTO order_draft_items (order_draft_id, menu_item_id, size_id, quantity, created_at)
		VALUES ($1, $2, $3, 1, $4) RETURNING id`, draft2ID, f.coffeeID, sizeLID, sale2At)
	draftItem2dID := mustInsertUUID(t, db, `
		INSERT INTO order_draft_items (order_draft_id, menu_item_id, quantity, preparation_note, created_at)
		VALUES ($1, $2, 1, 'không đường', $3) RETURNING id`, draft2ID, f.teaID, sale2At)

	ci2aID := mustInsertUUID(t, db, `
		INSERT INTO committed_items (order_draft_id, source_draft_item_id, menu_item_id, category_name, item_name, quantity, unit_price_vnd, total_vnd, committed_at)
		VALUES ($1, $2, $3, 'Trà', 'Trà đào', 1, 35000, 35000, $4) RETURNING id`, draft2ID, draftItem2aID, f.teaID, sale2At)
	ci2bID := mustInsertUUID(t, db, `
		INSERT INTO committed_items (order_draft_id, source_draft_item_id, menu_item_id, category_name, item_name, quantity, unit_price_vnd, total_vnd, committed_at)
		VALUES ($1, $2, $3, 'Trà', 'Trà đào', 1, 35000, 35000, $4) RETURNING id`, draft2ID, draftItem2bID, f.teaID, sale2At)
	ci2cID := mustInsertUUID(t, db, `
		INSERT INTO committed_items (order_draft_id, source_draft_item_id, menu_item_id, category_name, item_name, size_name, quantity, unit_price_vnd, total_vnd, committed_at)
		VALUES ($1, $2, $3, 'Cà phê', 'Cà phê sữa', 'L', 1, 40000, 40000, $4) RETURNING id`, draft2ID, draftItem2cID, f.coffeeID, sale2At)
	ci2dID := mustInsertUUID(t, db, `
		INSERT INTO committed_items (order_draft_id, source_draft_item_id, menu_item_id, category_name, item_name, quantity, unit_price_vnd, total_vnd, committed_at)
		VALUES ($1, $2, $3, 'Trà', 'Trà đào', 1, 35000, 35000, $4) RETURNING id`, draft2ID, draftItem2dID, f.teaID, sale2At)

	check2ID := mustInsertUUID(t, db, `
		INSERT INTO checks (
			service_session_id, state, charge_vnd, created_at,
			settled_at, settled_by_staff_identity_id, settled_during_sales_shift_id, settled_staff_access_session_id
		) VALUES ($1, 'SETTLED', 75000, $2, $3, $4, $5, $6) RETURNING id`,
		session2ID, sale2At, sale2At.Add(5*time.Minute),
		f.cashierA.actor.StaffID, f.closedShiftID, f.cashierA.actor.SessionID)

	mustExec(t, db, `
		INSERT INTO charge_allocations (committed_item_id, check_id, quantity, created_at)
		VALUES ($1, $3, 1, $4), ($2, $3, 1, $4)`,
		ci2aID, ci2cID, check2ID, sale2At)
	alloc2bID := mustInsertUUID(t, db, `
		INSERT INTO charge_allocations (committed_item_id, check_id, quantity, created_at)
		VALUES ($1, $2, 1, $3) RETURNING id`, ci2bID, check2ID, sale2At)
	alloc2dID := mustInsertUUID(t, db, `
		INSERT INTO charge_allocations (committed_item_id, check_id, quantity, created_at)
		VALUES ($1, $2, 1, $3) RETURNING id`, ci2dID, check2ID, sale2At)

	order2ID := mustInsertUUID(t, db, `
		INSERT INTO orders (service_session_id, order_draft_id, submitted_by_staff_identity_id, submitted_staff_access_session_id, submitted_at)
		VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		session2ID, draft2ID, f.cashierA.actor.StaffID, f.cashierA.actor.SessionID, sale2At)
	oi2aID := mustInsertUUID(t, db, `INSERT INTO order_items (order_id, committed_item_id) VALUES ($1, $2) RETURNING id`, order2ID, ci2aID)
	oi2bID := mustInsertUUID(t, db, `INSERT INTO order_items (order_id, committed_item_id) VALUES ($1, $2) RETURNING id`, order2ID, ci2bID)
	oi2cID := mustInsertUUID(t, db, `INSERT INTO order_items (order_id, committed_item_id) VALUES ($1, $2) RETURNING id`, order2ID, ci2cID)
	oi2dID := mustInsertUUID(t, db, `INSERT INTO order_items (order_id, committed_item_id) VALUES ($1, $2) RETURNING id`, order2ID, ci2dID)

	// Unit 2a: fulfilled Trà đào (wait 60s, prep 120s, total 180s, handoff 60s)
	unit2aID := mustInsertUUID(t, db, `
		INSERT INTO preparation_units (order_item_id, unit_number, state, service_number, category_name, item_name, queued_at, in_preparation_at)
		VALUES ($1, 1, 'FULFILLED', 'R00002', 'Trà', 'Trà đào', $2, $3) RETURNING id`,
		oi2aID, sale2At, sale2At.Add(60*time.Second))
	mustExec(t, db, `
		INSERT INTO preparation_unit_transitions (preparation_unit_id, prior_state, resulting_state, actor_staff_identity_id, staff_access_session_id, occurred_at) VALUES
		($1, 'QUEUED', 'IN_PREPARATION', $2, $3, $4),
		($1, 'IN_PREPARATION', 'READY', $2, $3, $5),
		($1, 'READY', 'FULFILLED', $6, $7, $8)`,
		unit2aID, f.barista.actor.StaffID, f.barista.actor.SessionID,
		sale2At.Add(60*time.Second), sale2At.Add(180*time.Second),
		f.cashierA.actor.StaffID, f.cashierA.actor.SessionID, sale2At.Add(240*time.Second),
	)

	// Unit 2b: pre-prep cancellation (excluded from units_sold & gross_sales_vnd)
	unit2bID := mustInsertUUID(t, db, `
		INSERT INTO preparation_units (order_item_id, unit_number, state, service_number, category_name, item_name, queued_at)
		VALUES ($1, 1, 'CANCELLED', 'R00002', 'Trà', 'Trà đào', $2) RETURNING id`, oi2bID, sale2At)
	mustExec(t, db, `
		INSERT INTO preparation_unit_transitions (preparation_unit_id, prior_state, resulting_state, actor_staff_identity_id, staff_access_session_id, occurred_at)
		VALUES ($1, 'QUEUED', 'CANCELLED', $2, $3, $4)`,
		unit2bID, f.cashierA.actor.StaffID, f.cashierA.actor.SessionID, sale2At.Add(15*time.Second))
	adjCancelID := mustInsertUUID(t, db, `
		INSERT INTO charge_adjustments (kind, scope, preparation_unit_id, charge_allocation_id, check_id, sales_shift_id, amount_vnd, created_at)
		VALUES ('CANCELLATION', 'LIVE_CHECK', $1, $2, $3, $4, 35000, $5) RETURNING id`,
		unit2bID, alloc2bID, check2ID, f.closedShiftID, sale2At.Add(15*time.Second))
	mustExec(t, db, `
		INSERT INTO preparation_cancellations (preparation_unit_id, kind, charge_adjustment_id, reason, actor_staff_identity_id, staff_access_session_id, occurred_at)
		VALUES ($1, 'CANCELLATION', $2, 'CUSTOMER_REQUEST', $3, $4, $5)`,
		unit2bID, adjCancelID, f.cashierA.actor.StaffID, f.cashierA.actor.SessionID, sale2At.Add(15*time.Second))

	// Unit 2c: wasted + remake (Unit 2c stays billable; remake excluded from units_sold & gross_sales_vnd)
	unit2cID := mustInsertUUID(t, db, `
		INSERT INTO preparation_units (order_item_id, unit_number, state, service_number, category_name, item_name, size_name, queued_at, in_preparation_at)
		VALUES ($1, 1, 'WASTED', 'R00002', 'Cà phê', 'Cà phê sữa', 'L', $2, $3) RETURNING id`,
		oi2cID, sale2At, sale2At.Add(30*time.Second))
	mustExec(t, db, `
		INSERT INTO preparation_unit_transitions (preparation_unit_id, prior_state, resulting_state, actor_staff_identity_id, staff_access_session_id, occurred_at) VALUES
		($1, 'QUEUED', 'IN_PREPARATION', $2, $3, $4),
		($1, 'IN_PREPARATION', 'WASTED', $2, $3, $5)`,
		unit2cID, f.barista.actor.StaffID, f.barista.actor.SessionID,
		sale2At.Add(30*time.Second), sale2At.Add(90*time.Second))
	waste2cID := mustInsertUUID(t, db, `
		INSERT INTO preparation_wastes (preparation_unit_id, prior_state, reason, actor_staff_identity_id, staff_access_session_id, occurred_at)
		VALUES ($1, 'IN_PREPARATION', 'PREPARATION_ERROR', $2, $3, $4) RETURNING id`,
		unit2cID, f.barista.actor.StaffID, f.barista.actor.SessionID, sale2At.Add(90*time.Second))
	unit2cRemakeID := mustInsertUUID(t, db, `
		INSERT INTO preparation_units (
			order_item_id, unit_number, state, service_number, category_name, item_name, size_name,
			priority, remake_of_preparation_unit_id, queued_at, in_preparation_at
		) VALUES ($1, 2, 'FULFILLED', 'R00002', 'Cà phê', 'Cà phê sữa', 'L', 'REMAKE', $2, $3, $4) RETURNING id`,
		oi2cID, unit2cID, sale2At.Add(90*time.Second), sale2At.Add(120*time.Second))
	mustExec(t, db, `
		INSERT INTO preparation_unit_transitions (preparation_unit_id, prior_state, resulting_state, actor_staff_identity_id, staff_access_session_id, occurred_at) VALUES
		($1, 'QUEUED', 'IN_PREPARATION', $2, $3, $4),
		($1, 'IN_PREPARATION', 'READY', $2, $3, $5),
		($1, 'READY', 'FULFILLED', $6, $7, $8)`,
		unit2cRemakeID, f.barista.actor.StaffID, f.barista.actor.SessionID,
		sale2At.Add(120*time.Second), sale2At.Add(210*time.Second),
		f.cashierA.actor.StaffID, f.cashierA.actor.SessionID, sale2At.Add(240*time.Second))
	mustExec(t, db, `
		INSERT INTO preparation_remakes (waste_id, preparation_unit_id, reason, actor_staff_identity_id, staff_access_session_id, created_at)
		VALUES ($1, $2, 'PREPARATION_ERROR', $3, $4, $5)`,
		waste2cID, unit2cRemakeID, f.barista.actor.StaffID, f.barista.actor.SessionID, sale2At.Add(90*time.Second))

	// Unit 2d: wasted + comped + completed cash refund (verifies no double-deduction)
	unit2dID := mustInsertUUID(t, db, `
		INSERT INTO preparation_units (order_item_id, unit_number, state, service_number, category_name, item_name, queued_at, in_preparation_at)
		VALUES ($1, 1, 'WASTED', 'R00002', 'Trà', 'Trà đào', $2, $3) RETURNING id`,
		oi2dID, sale2At, sale2At.Add(30*time.Second))
	mustExec(t, db, `
		INSERT INTO preparation_unit_transitions (preparation_unit_id, prior_state, resulting_state, actor_staff_identity_id, staff_access_session_id, occurred_at) VALUES
		($1, 'QUEUED', 'IN_PREPARATION', $2, $3, $4),
		($1, 'IN_PREPARATION', 'WASTED', $2, $3, $5)`,
		unit2dID, f.barista.actor.StaffID, f.barista.actor.SessionID,
		sale2At.Add(30*time.Second), sale2At.Add(60*time.Second))
	waste2dID := mustInsertUUID(t, db, `
		INSERT INTO preparation_wastes (preparation_unit_id, prior_state, reason, actor_staff_identity_id, staff_access_session_id, occurred_at)
		VALUES ($1, 'IN_PREPARATION', 'QUALITY_FAILURE', $2, $3, $4) RETURNING id`,
		unit2dID, f.barista.actor.StaffID, f.barista.actor.SessionID, sale2At.Add(60*time.Second))
	adjComp2dID := mustInsertUUID(t, db, `
		INSERT INTO charge_adjustments (kind, scope, preparation_unit_id, preparation_waste_id, charge_allocation_id, check_id, sales_shift_id, amount_vnd, created_at)
		VALUES ('COMP', 'LIVE_CHECK', $1, $2, $3, $4, $5, 35000, $6) RETURNING id`,
		unit2dID, waste2dID, alloc2dID, check2ID, f.closedShiftID, sale2At.Add(65*time.Second))
	mustExec(t, db, `
		INSERT INTO sales_comps (preparation_waste_id, charge_adjustment_id, reason, actor_staff_identity_id, staff_access_session_id, approved_by_staff_identity_id, occurred_at)
		VALUES ($1, $2, 'QUALITY_FAILURE', $3, $4, $5, $6)`,
		waste2dID, adjComp2dID, f.cashierA.actor.StaffID, f.cashierA.actor.SessionID, f.manager.actor.StaffID, sale2At.Add(65*time.Second))

	// Voided Manual QR payment (excluded from valid payments & net revenue)
	voidedPaymentID := mustInsertUUID(t, db, `
		INSERT INTO payments (check_id, sales_shift_id, actor_staff_identity_id, staff_access_session_id, applied_amount_vnd, method, transaction_reference, received_at)
		VALUES ($1, $2, $3, $4, 75000, 'MANUAL_QR', 'TXN-VOID-1', $5) RETURNING id`,
		check2ID, f.closedShiftID, f.cashierA.actor.StaffID, f.cashierA.actor.SessionID, sale2At.Add(time.Minute))
	mustExec(t, db, `
		INSERT INTO payment_voids (payment_id, sales_shift_id, amount_vnd, reason, actor_staff_identity_id, staff_access_session_id, approved_by_staff_identity_id, occurred_at)
		VALUES ($1, $2, 75000, 'DUPLICATE_PAYMENT', $3, $4, $5, $6)`,
		voidedPaymentID, f.closedShiftID, f.cashierA.actor.StaffID, f.cashierA.actor.SessionID, f.manager.actor.StaffID, sale2At.Add(2*time.Minute))

	// Valid Manual QR payment (110,000 VND) + completed Cash refund (35,000 VND) -> net check 75,000 VND
	validQRPaymentID := mustInsertUUID(t, db, `
		INSERT INTO payments (check_id, sales_shift_id, actor_staff_identity_id, staff_access_session_id, applied_amount_vnd, method, transaction_reference, received_at)
		VALUES ($1, $2, $3, $4, 110000, 'MANUAL_QR', 'TXN-OK-1', $5) RETURNING id`,
		check2ID, f.closedShiftID, f.cashierA.actor.StaffID, f.cashierA.actor.SessionID, sale2At.Add(3*time.Minute))
	refundID := mustInsertUUID(t, db, `
		INSERT INTO refunds (check_id, sales_shift_id, method, amount_vnd, reason, actor_staff_identity_id, staff_access_session_id, approved_by_staff_identity_id, created_at)
		VALUES ($1, $2, 'CASH', 35000, 'CAFE_ERROR', $3, $4, $5, $6) RETURNING id`,
		check2ID, f.closedShiftID, f.cashierA.actor.StaffID, f.cashierA.actor.SessionID, f.manager.actor.StaffID, sale2At.Add(4*time.Minute))
	mustExec(t, db, `
		INSERT INTO refund_payment_allocations (refund_id, payment_id, amount_vnd) VALUES ($1, $2, 35000)`,
		refundID, validQRPaymentID)
	mustExec(t, db, `
		INSERT INTO refund_adjustment_allocations (refund_id, charge_adjustment_id, amount_vnd) VALUES ($1, $2, 35000)`,
		refundID, adjComp2dID)
	mustExec(t, db, `
		INSERT INTO refund_completions (refund_id, completed_by_staff_identity_id, staff_access_session_id, completed_at)
		VALUES ($1, $2, $3, $4)`,
		refundID, f.cashierA.actor.StaffID, f.cashierA.actor.SessionID, sale2At.Add(5*time.Minute))

	mustExec(t, db, `
		INSERT INTO completed_sales (service_session_id, completed_by_staff_identity_id, completed_staff_access_session_id, completed_at)
		VALUES ($1, $2, $3, $4)`,
		session2ID, f.cashierA.actor.StaffID, f.cashierA.actor.SessionID, sale2At.Add(6*time.Minute))

	// Close the shift with a -10,000 VND cash shortage (expected 555,000, observed 545,000).
	recID := mustInsertUUID(t, db, `
		INSERT INTO shift_reconciliations (
			sales_shift_id, started_by_staff_identity_id, started_staff_access_session_id, started_at,
			opening_float_vnd, pay_in_vnd, pay_out_vnd,
			cash_payment_vnd, cash_payment_void_vnd, cash_refund_vnd, expected_cash_vnd,
			manual_qr_payment_vnd, manual_qr_payment_void_vnd, expected_manual_qr_received_vnd, manual_qr_refund_vnd
		) VALUES (
			$1, $2, $3, $4,
			500000, 100000, 50000,
			40000, 0, 35000, 555000,
			185000, 75000, 110000, 0
		) RETURNING id`,
		f.closedShiftID, f.cashierA.actor.StaffID, f.cashierA.actor.SessionID, closedCloseAt.Add(-5*time.Minute))
	cashCountID := mustInsertUUID(t, db, `
		INSERT INTO shift_cash_counts (reconciliation_id, sequence, counted_cash_vnd, counted_by_staff_identity_id, counted_staff_access_session_id, counted_at)
		VALUES ($1, 1, 545000, $2, $3, $4) RETURNING id`,
		recID, f.cashierA.actor.StaffID, f.cashierA.actor.SessionID, closedCloseAt.Add(-3*time.Minute))
	qrObsID := mustInsertUUID(t, db, `
		INSERT INTO shift_qr_observations (reconciliation_id, sequence, observed_received_vnd, observed_refunded_vnd, observed_by_staff_identity_id, observed_staff_access_session_id, observed_at)
		VALUES ($1, 1, 110000, 0, $2, $3, $4) RETURNING id`,
		recID, f.cashierA.actor.StaffID, f.cashierA.actor.SessionID, closedCloseAt.Add(-2*time.Minute))
	closureID := mustInsertUUID(t, db, `
		INSERT INTO shift_closures (
			sales_shift_id, reconciliation_id, initial_cash_count_id, final_cash_count_id, final_qr_observation_id,
			opener_staff_identity_id, closer_staff_identity_id, closer_staff_access_session_id, approved_by_staff_identity_id,
			opened_at, closed_at,
			opening_float_vnd, pay_in_vnd, pay_out_vnd,
			cash_payment_vnd, cash_payment_void_vnd, cash_refund_vnd, expected_cash_vnd,
			manual_qr_payment_vnd, manual_qr_payment_void_vnd, expected_manual_qr_received_vnd, manual_qr_refund_vnd,
			observed_cash_vnd, observed_manual_qr_received_vnd, observed_manual_qr_refunded_vnd,
			cash_difference_vnd, manual_qr_received_difference_vnd, manual_qr_refunded_difference_vnd
		) VALUES (
			$1, $2, $3, $3, $4,
			$5, $5, $6, $7,
			$8, $9,
			500000, 100000, 50000,
			40000, 0, 35000, 555000,
			185000, 75000, 110000, 0,
			545000, 110000, 0,
			-10000, 0, 0
		) RETURNING id`,
		f.closedShiftID, recID, cashCountID, qrObsID,
		f.cashierA.actor.StaffID, f.cashierA.actor.SessionID, f.manager.actor.StaffID,
		closedOpenAt, closedCloseAt)
	mustExec(t, db, `
		INSERT INTO shift_discrepancies (shift_closure_id, dimension, expected_vnd, observed_vnd, difference_vnd, reason, note)
		VALUES ($1, 'CASH', 555000, 545000, -10000, 'CASH_COUNT_DIFFERENCE', NULL)`, closureID)

	// --- Active OPEN shift with an active dine-in session ---
	activeOpenAt := now.Add(-1 * time.Hour)
	f.activeShiftID = mustInsertUUID(t, db, `
		INSERT INTO sales_shifts (state, opened_by_staff_identity_id, opening_float_vnd, opened_at)
		VALUES ('OPEN', $1, 200000, $2) RETURNING id`, f.cashierB.actor.StaffID, activeOpenAt)
	activeSessionID := mustInsertUUID(t, db, `
		INSERT INTO service_sessions (service_number, service_mode, state, created_by_staff_identity_id, sales_shift_id, sequence, created_at)
		VALUES ('R00003', 'DINE_IN', 'ACTIVE', $1, $2, 1, $3) RETURNING id`,
		f.cashierB.actor.StaffID, f.activeShiftID, now.Add(-30*time.Minute))
	activeCheckID := mustInsertUUID(t, db, `
		INSERT INTO checks (service_session_id, state, charge_vnd, created_at)
		VALUES ($1, 'OPEN', 25000, $2) RETURNING id`, activeSessionID, now.Add(-25*time.Minute))
	mustExec(t, db, `
		INSERT INTO payments (
			check_id, sales_shift_id, actor_staff_identity_id, staff_access_session_id,
			applied_amount_vnd, method, cash_tendered_vnd, change_due_vnd, received_at
		) VALUES ($1, $2, $3, $4, 10000, 'CASH', 10000, 0, $5)`,
		activeCheckID, f.activeShiftID, f.cashierB.actor.StaffID, f.cashierB.actor.SessionID, now.Add(-20*time.Minute))

	return f
}

func readXLSXSheets(t *testing.T, data []byte) ([]string, map[string]string) {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	require.NoError(t, err)

	files := make(map[string]string, len(zr.File))
	for _, zf := range zr.File {
		rc, err := zf.Open()
		require.NoError(t, err)
		b, err := io.ReadAll(rc)
		require.NoError(t, rc.Close())
		require.NoError(t, err)
		files[zf.Name] = string(b)
	}

	wbXML, ok := files["xl/workbook.xml"]
	require.True(t, ok, "missing xl/workbook.xml")

	var wb struct {
		Sheets []struct {
			Name string `xml:"name,attr"`
		} `xml:"sheets>sheet"`
	}
	require.NoError(t, xml.Unmarshal([]byte(wbXML), &wb))

	names := make([]string, 0, len(wb.Sheets))
	for _, s := range wb.Sheets {
		names = append(names, s.Name)
	}
	return names, files
}

func TestReportsEndpointsAndAccountingInvariants(t *testing.T) {
	f := newReportsFixture(t)
	qs := f.periodQuery()

	t.Run("overview enforces no double-deduction, excludes remake/cancel/void, and includes live active", func(t *testing.T) {
		rec := f.get("/api/v1/reports/overview?"+qs, f.manager.token)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

		env := decodeEnvelope(t, rec)
		require.True(t, env.Success)
		var out reports.OverviewReportResponse
		require.NoError(t, json.Unmarshal(env.Data, &out))

		assert.Equal(t, int64(2), out.Totals.CompletedSalesCount)
		assert.Equal(t, int64(4), out.Totals.UnitsSold)
		assert.Equal(t, int64(150000), out.Totals.GrossSalesVND)
		assert.Equal(t, int64(35000), out.Totals.CompVND)
		assert.Equal(t, int64(35000), out.Totals.CancelledVND)
		assert.Equal(t, int64(70000), out.Totals.DeductionsVND)
		assert.Equal(t, int64(35000), out.Totals.RefundedVND)
		assert.Equal(t, int64(115000), out.Totals.NetRevenueVND, "net_revenue_vnd = gross_sales_vnd - comp_vnd (never subtract refund)")
		assert.Equal(t, int64(125000), out.Totals.TotalNetCollectedVND, "50k cash - 35k cash refund + 110k valid QR")
		require.NotNil(t, out.Totals.AverageOrderValueVND)
		assert.Equal(t, int64(57500), *out.Totals.AverageOrderValueVND)

		assert.Equal(t, int64(0), out.PreviousTotals.CompletedSalesCount)

		require.NotNil(t, out.LiveActive)
		assert.Equal(t, int64(1), out.LiveActive.ActiveSessionsCount)
		assert.Equal(t, int64(25000), out.LiveActive.OpenChecksChargeVND)
		assert.Equal(t, int64(10000), out.LiveActive.PaymentsReceivedVND)

		require.Len(t, out.PaymentMethods, 2)
		assert.Equal(t, "CASH", out.PaymentMethods[0].Method)
		assert.Equal(t, int64(50000), out.PaymentMethods[0].ReceivedVND)
		assert.Equal(t, int64(2), out.PaymentMethods[0].ReceivedCount)
		assert.Equal(t, int64(35000), out.PaymentMethods[0].RefundedVND)
		assert.Equal(t, int64(1), out.PaymentMethods[0].RefundedCount)
		assert.Equal(t, int64(15000), out.PaymentMethods[0].NetCollectedVND)
		require.NotNil(t, out.PaymentMethods[0].SharePct)
		assert.Equal(t, 12.0, *out.PaymentMethods[0].SharePct)

		assert.Equal(t, "MANUAL_QR", out.PaymentMethods[1].Method)
		assert.Equal(t, int64(110000), out.PaymentMethods[1].ReceivedVND)
		assert.Equal(t, int64(1), out.PaymentMethods[1].ReceivedCount)
		assert.Equal(t, int64(0), out.PaymentMethods[1].RefundedVND)
		assert.Equal(t, int64(110000), out.PaymentMethods[1].NetCollectedVND)
		require.NotNil(t, out.PaymentMethods[1].SharePct)
		assert.Equal(t, 88.0, *out.PaymentMethods[1].SharePct)

		require.Len(t, out.ServiceModes, 2)
		assert.Equal(t, "DINE_IN", out.ServiceModes[0].ServiceMode)
		assert.Equal(t, int64(40000), out.ServiceModes[0].NetRevenueVND)
		require.NotNil(t, out.ServiceModes[0].SharePct)
		assert.Equal(t, 34.8, *out.ServiceModes[0].SharePct)

		assert.Equal(t, "TAKEAWAY", out.ServiceModes[1].ServiceMode)
		assert.Equal(t, int64(75000), out.ServiceModes[1].NetRevenueVND)
		require.NotNil(t, out.ServiceModes[1].SharePct)
		assert.Equal(t, 65.2, *out.ServiceModes[1].SharePct)

		assert.NotEmpty(t, out.Days)
		assert.Len(t, out.Hours, 24)
	})

	t.Run("products includes categories, sizes, modifiers, and active zero-mover", func(t *testing.T) {
		rec := f.get("/api/v1/reports/products?"+qs, f.manager.token)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

		env := decodeEnvelope(t, rec)
		require.True(t, env.Success)
		var out reports.ProductsReportResponse
		require.NoError(t, json.Unmarshal(env.Data, &out))

		assert.Equal(t, int64(4), out.TotalUnitsSold)
		assert.Equal(t, int64(115000), out.TotalNetRevenueVND)

		require.Len(t, out.Categories, 2)
		assert.Equal(t, "Cà phê", out.Categories[0].CategoryName)
		assert.Equal(t, int64(80000), out.Categories[0].NetRevenueVND)
		require.NotNil(t, out.Categories[0].SharePct)
		assert.Equal(t, 69.6, *out.Categories[0].SharePct)

		assert.Equal(t, "Trà", out.Categories[1].CategoryName)
		assert.Equal(t, int64(70000), out.Categories[1].GrossRevenueVND)
		assert.Equal(t, int64(35000), out.Categories[1].CompVND)
		assert.Equal(t, int64(35000), out.Categories[1].NetRevenueVND)
		require.NotNil(t, out.Categories[1].SharePct)
		assert.Equal(t, 30.4, *out.Categories[1].SharePct)

		require.Len(t, out.Items, 3)
		assert.Equal(t, "Cà phê sữa", out.Items[0].ItemName)
		assert.Len(t, out.Items[0].Sizes, 2)
		assert.Equal(t, "Trà đào", out.Items[1].ItemName)
		assert.Equal(t, int64(35000), out.Items[1].NetRevenueVND)
		assert.Equal(t, f.espressoID, out.Items[2].MenuItemID)
		assert.Equal(t, "Espresso", out.Items[2].ItemName)
		assert.Equal(t, int64(0), out.Items[2].UnitsSold)
		assert.Equal(t, int64(0), out.Items[2].NetRevenueVND)
		require.NotNil(t, out.Items[2].SharePct)
		assert.Equal(t, 0.0, *out.Items[2].SharePct)

		require.Len(t, out.Modifiers, 1)
		assert.Equal(t, "Topping", out.Modifiers[0].GroupName)
		assert.Equal(t, "Trân châu", out.Modifiers[0].OptionName)
		assert.Equal(t, int64(1), out.Modifiers[0].SelectionCount)
		assert.Equal(t, int64(10000), out.Modifiers[0].SurchargeTotalVND)
	})

	t.Run("shifts returns closed shift with discrepancy and active shift banner", func(t *testing.T) {
		rec := f.get("/api/v1/reports/shifts?"+qs, f.manager.token)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

		env := decodeEnvelope(t, rec)
		require.True(t, env.Success)
		var out reports.ShiftsReportResponse
		require.NoError(t, json.Unmarshal(env.Data, &out))

		assert.Equal(t, int64(1), out.Summary.ClosedShiftsCount)
		assert.Equal(t, int64(1), out.Summary.DiscrepancyShiftsCount)
		assert.Equal(t, int64(100000), out.Summary.TotalPayInVND)
		assert.Equal(t, int64(50000), out.Summary.TotalPayOutVND)
		assert.Equal(t, int64(-10000), out.Summary.TotalCashDifferenceVND)
		assert.Equal(t, int64(5000), out.Summary.TotalNetCashSalesVND)
		assert.Equal(t, int64(110000), out.Summary.TotalNetQRSalesVND)

		require.NotNil(t, out.ActiveShift)
		assert.Equal(t, f.activeShiftID, out.ActiveShift.ID)
		assert.Equal(t, "OPEN", out.ActiveShift.State)
		assert.Equal(t, f.cashierB.actor.StaffID, out.ActiveShift.Opener.ID)

		require.Len(t, out.Shifts, 1)
		sh := out.Shifts[0]
		assert.Equal(t, f.closedShiftID, sh.ShiftID)
		assert.Equal(t, int64(2), sh.CompletedSalesCount)
		assert.Equal(t, int64(555000), sh.ExpectedCashVND)
		assert.Equal(t, int64(545000), sh.ObservedCashVND)
		assert.Equal(t, int64(-10000), sh.CashDifferenceVND)
		assert.True(t, sh.HasDiscrepancy)
	})

	t.Run("shift handover returns store, sales, reconciliation, cash movements, and discrepancy", func(t *testing.T) {
		rec := f.get("/api/v1/reports/shifts/"+f.closedShiftID.String()+"/handover", f.manager.token)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

		env := decodeEnvelope(t, rec)
		require.True(t, env.Success)
		var out reports.ShiftHandoverResponse
		require.NoError(t, json.Unmarshal(env.Data, &out))

		assert.NotEmpty(t, out.Store.StoreName)
		assert.Equal(t, f.closedShiftID, out.Shift.ID)
		assert.Equal(t, "CLOSED", out.Shift.State)
		require.NotNil(t, out.Shift.Closer)
		assert.Equal(t, f.cashierA.actor.StaffID, out.Shift.Closer.ID)
		require.NotNil(t, out.Shift.Approver)
		assert.Equal(t, f.manager.actor.StaffID, out.Shift.Approver.ID)

		assert.Equal(t, int64(2), out.SalesSummary.CompletedSalesCount)
		assert.Equal(t, int64(4), out.SalesSummary.UnitsSold)
		assert.Equal(t, int64(150000), out.SalesSummary.GrossSalesVND)
		assert.Equal(t, int64(35000), out.SalesSummary.CompVND)
		assert.Equal(t, int64(115000), out.SalesSummary.NetRevenueVND)
		assert.Equal(t, int64(35000), out.SalesSummary.CancelledVND)
		assert.Equal(t, int64(35000), out.SalesSummary.RefundedVND)
		assert.Equal(t, int64(1), out.SalesSummary.CancelledUnits)
		assert.Equal(t, int64(2), out.SalesSummary.WastedUnits)
		assert.Equal(t, int64(1), out.SalesSummary.RemakeUnits)

		assert.Equal(t, int64(555000), out.Reconciliation.ExpectedCashVND)
		require.NotNil(t, out.Reconciliation.ObservedCashVND)
		assert.Equal(t, int64(545000), *out.Reconciliation.ObservedCashVND)
		require.NotNil(t, out.Reconciliation.CashDifferenceVND)
		assert.Equal(t, int64(-10000), *out.Reconciliation.CashDifferenceVND)

		require.Len(t, out.CashMovements, 2)
		assert.Equal(t, "PAY_IN", out.CashMovements[0].Method)
		assert.Equal(t, "PAY_OUT", out.CashMovements[1].Method)

		require.Len(t, out.Discrepancies, 1)
		assert.Equal(t, "CASH", out.Discrepancies[0].Dimension)
		assert.Equal(t, int64(-10000), out.Discrepancies[0].DifferenceVND)
	})

	t.Run("operations returns losses, incidents, KDS durations with P90, and staff activity", func(t *testing.T) {
		rec := f.get("/api/v1/reports/operations?"+qs, f.manager.token)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

		env := decodeEnvelope(t, rec)
		require.True(t, env.Success)
		var out reports.OperationsReportResponse
		require.NoError(t, json.Unmarshal(env.Data, &out))

		assert.Equal(t, reports.LossCategoryFigure{Count: 1, AmountVND: 35000}, out.Losses.Cancellations)
		assert.Equal(t, reports.LossCategoryFigure{Count: 2, AmountVND: 75000}, out.Losses.Wastes)
		assert.Equal(t, reports.LossCategoryFigure{Count: 1, AmountVND: 40000}, out.Losses.Remakes)
		assert.Equal(t, reports.LossCategoryFigure{Count: 1, AmountVND: 35000}, out.Losses.Comps)
		assert.Equal(t, reports.LossCategoryFigure{Count: 1, AmountVND: 35000}, out.Losses.Refunds)
		assert.Equal(t, reports.LossCategoryFigure{Count: 1, AmountVND: 75000}, out.Losses.PaymentVoids)
		assert.Len(t, out.RecentIncidents, 7)

		assert.Equal(t, int64(6), out.KDS.TotalUnits)
		assert.Equal(t, int64(3), out.KDS.FulfilledUnits)
		assert.Equal(t, int64(1), out.KDS.CancelledUnits)
		assert.Equal(t, int64(2), out.KDS.WastedUnits)
		assert.Equal(t, int64(1), out.KDS.RemakeUnits)
		require.NotNil(t, out.KDS.WasteRatePct)
		assert.Equal(t, 40.0, *out.KDS.WasteRatePct)
		require.NotNil(t, out.KDS.AvgWaitSeconds)
		assert.Equal(t, 36.0, *out.KDS.AvgWaitSeconds)
		require.NotNil(t, out.KDS.AvgPrepSeconds)
		assert.Equal(t, 100.0, *out.KDS.AvgPrepSeconds)
		require.NotNil(t, out.KDS.AvgTotalSeconds)
		assert.Equal(t, 140.0, *out.KDS.AvgTotalSeconds)
		require.NotNil(t, out.KDS.P90TotalSeconds)
		assert.Equal(t, 168.0, *out.KDS.P90TotalSeconds)
		require.NotNil(t, out.KDS.AvgHandoffSeconds)
		assert.Equal(t, 40.0, *out.KDS.AvgHandoffSeconds)

		staffByID := make(map[uuid.UUID]reports.StaffActivityRow, len(out.Staff))
		for _, row := range out.Staff {
			staffByID[row.StaffID] = row
		}
		require.Contains(t, staffByID, f.cashierA.actor.StaffID)
		assert.Equal(t, int64(2), staffByID[f.cashierA.actor.StaffID].CompletedSalesCount)
		assert.Equal(t, int64(150000), staffByID[f.cashierA.actor.StaffID].PaymentsCollectedVND)
		assert.Equal(t, int64(2), staffByID[f.cashierA.actor.StaffID].PaymentsCount)
		assert.Equal(t, int64(1), staffByID[f.cashierA.actor.StaffID].CancellationsCount)
		assert.Equal(t, int64(1), staffByID[f.cashierA.actor.StaffID].RefundsCount)
		assert.Equal(t, int64(1), staffByID[f.cashierA.actor.StaffID].PaymentVoidsCount)

		require.Contains(t, staffByID, f.cashierB.actor.StaffID)
		assert.Equal(t, int64(10000), staffByID[f.cashierB.actor.StaffID].PaymentsCollectedVND)
		assert.Equal(t, int64(1), staffByID[f.cashierB.actor.StaffID].PaymentsCount)

		require.Contains(t, staffByID, f.barista.actor.StaffID)
		assert.Equal(t, int64(3), staffByID[f.barista.actor.StaffID].UnitsPreparedCount)
		assert.Equal(t, int64(2), staffByID[f.barista.actor.StaffID].WastesCount)
	})

	t.Run("export.xlsx streams valid 6-sheet workbook with manager display name and supports section filter", func(t *testing.T) {
		rec := f.get("/api/v1/reports/export.xlsx?"+qs, f.manager.token)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Equal(t, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", rec.Header().Get(echo.HeaderContentType))
		assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
		cd := rec.Header().Get(echo.HeaderContentDisposition)
		assert.True(t, strings.HasPrefix(cd, `attachment; filename="bao-cao-kinh-doanh-`), cd)
		assert.True(t, strings.HasSuffix(cd, `.xlsx"`), cd)

		sheets, files := readXLSXSheets(t, rec.Body.Bytes())
		assert.Equal(t, []string{
			"Tong quan",
			"Theo ngay",
			"Theo gio",
			"Mon ban & Topping",
			"Ca lam viec",
			"Van hanh & Nhan vien",
			"Khuyến mãi",
		}, sheets)
		assert.Contains(t, files["xl/worksheets/sheet1.xml"], f.manager.displayName)
		assert.Contains(t, files["xl/worksheets/sheet1.xml"], "115000")
		assert.Contains(t, files["xl/worksheets/sheet4.xml"], "Espresso")
		assert.Contains(t, files["xl/worksheets/sheet5.xml"], "555000")

		sectionRec := f.get("/api/v1/reports/export.xlsx?"+qs+"&section=overview", f.manager.token)
		require.Equal(t, http.StatusOK, sectionRec.Code, sectionRec.Body.String())
		sectionSheets, _ := readXLSXSheets(t, sectionRec.Body.Bytes())
		assert.Equal(t, []string{"Tong quan", "Theo ngay", "Theo gio"}, sectionSheets)

		badSectionRec := f.get("/api/v1/reports/export.xlsx?"+qs+"&section=bogus", f.manager.token)
		assert.Equal(t, http.StatusBadRequest, badSectionRec.Code)
		assert.Equal(t, "INVALID_INPUT", decodeEnvelope(t, badSectionRec).Error.Code)
	})

	t.Run("bad period query returns 400 INVALID_PERIOD", func(t *testing.T) {
		rec := f.get("/api/v1/reports/overview?from=not-a-time&to=also-bad", f.manager.token)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Equal(t, "INVALID_PERIOD", decodeEnvelope(t, rec).Error.Code)
	})
}

// newReportsAuthFixture builds the minimal valid world the authorization matrix
// needs (one closed shift owned by cashierA with one completed sale, and one
// open shift owned by cashierB) using real commands via testworld.
func newReportsAuthFixture(t *testing.T) *reportsFixture {
	t.Helper()
	require.NotNil(t, reportsTestDB, "TestMain binds the package pool")

	db := reportsTestDB
	q := sqlc.New(db)
	truncateReports(t, db)
	mustExec(t, db, `
		INSERT INTO store_profile (id, store_name, address, hotline, transfer_prefix)
		VALUES (1, 'The MAY Coffee', '123 Lê Lợi', '0909000111', 'MAY')
		ON CONFLICT (id) DO NOTHING`)

	app := echo.New()
	reports.NewSlices(db, q).RegisterRoutes(app.Group("/api/v1"), auth.NewMiddleware(q).RequireAuth())

	now := time.Now().UTC().Truncate(time.Second)
	f := &reportsFixture{
		db:       db,
		app:      app,
		from:     now.Add(-24 * time.Hour),
		to:       now.Add(24 * time.Hour),
		tzOffset: 420,
		manager:  newStaffSeed(t, q, "Quản lý Minh", "MGR01", auth.RoleManager, auth.WorkspaceManager),
		cashierA: newStaffSeed(t, q, "Thu ngân An", "CSHA1", auth.RoleCashier, ""),
		cashierB: newStaffSeed(t, q, "Thu ngân Bình", "CSHB2", auth.RoleCashier, ""),
		barista:  newStaffSeed(t, q, "Pha chế Chi", "BAR01", auth.RoleBarista, ""),
	}

	worldA := testworld.New(db, q, f.cashierA.actor, testworld.Approver{})
	closed := worldA.OpenShift(t, 500_000)
	f.closedShiftID = closed.ID
	closing := worldA.StartReconciliation(t, closed.ID, 500_000)
	qrObs := worldA.RecordQRObservation(t, closed.ID, 0, 0)
	worldA.CloseShift(t, closed.ID, closing.Reconciliation.CashCounts[0].ID, qrObs.ID, nil)

	worldB := testworld.New(db, q, f.cashierB.actor, testworld.Approver{})
	f.activeShiftID = worldB.OpenShift(t, 200_000).ID

	return f
}

func TestReportsAuthorizationMatrix(t *testing.T) {
	f := newReportsAuthFixture(t)
	qs := f.periodQuery()
	unknownShiftID := uuid.New().String()

	allManagerEndpoints := []string{
		"/api/v1/reports/overview?" + qs,
		"/api/v1/reports/products?" + qs,
		"/api/v1/reports/shifts?" + qs,
		"/api/v1/reports/operations?" + qs,
		"/api/v1/reports/export.xlsx?" + qs,
	}

	t.Run("unauthenticated rejected with 401 on all 6 endpoints", func(t *testing.T) {
		paths := append(append([]string{}, allManagerEndpoints...),
			"/api/v1/reports/shifts/"+f.closedShiftID.String()+"/handover")
		for _, p := range paths {
			rec := f.get(p, "")
			assert.Equal(t, http.StatusUnauthorized, rec.Code, p)
		}
	})

	t.Run("manager handover edge cases return 409 on OPEN shift and 404 on unknown UUID", func(t *testing.T) {
		openRec := f.get("/api/v1/reports/shifts/"+f.activeShiftID.String()+"/handover", f.manager.token)
		require.Equal(t, http.StatusConflict, openRec.Code, openRec.Body.String())
		assert.Equal(t, "SHIFT_NOT_RECONCILING_OR_CLOSED", decodeEnvelope(t, openRec).Error.Code)

		notFoundRec := f.get("/api/v1/reports/shifts/"+unknownShiftID+"/handover", f.manager.token)
		require.Equal(t, http.StatusNotFound, notFoundRec.Code, notFoundRec.Body.String())
		assert.Equal(t, "NOT_FOUND", decodeEnvelope(t, notFoundRec).Error.Code)
	})

	t.Run("cashier A denied on manager endpoints with audit rows, allowed on own closed shift handover", func(t *testing.T) {
		before := f.auditDenialCount(t, f.cashierA.actor.StaffID)
		for _, p := range allManagerEndpoints {
			rec := f.get(p, f.cashierA.token)
			require.Equal(t, http.StatusForbidden, rec.Code, "%s: %s", p, rec.Body.String())
			assert.Equal(t, "FORBIDDEN", decodeEnvelope(t, rec).Error.Code)
		}
		assert.Equal(t, before+len(allManagerEndpoints), f.auditDenialCount(t, f.cashierA.actor.StaffID))

		ownRec := f.get("/api/v1/reports/shifts/"+f.closedShiftID.String()+"/handover", f.cashierA.token)
		require.Equal(t, http.StatusOK, ownRec.Code, ownRec.Body.String())
		assert.True(t, decodeEnvelope(t, ownRec).Success)
	})

	t.Run("cashier B denied on cashier A handover and unknown UUID with audit rows (no existence leak)", func(t *testing.T) {
		before := f.auditDenialCount(t, f.cashierB.actor.StaffID)

		otherRec := f.get("/api/v1/reports/shifts/"+f.closedShiftID.String()+"/handover", f.cashierB.token)
		require.Equal(t, http.StatusForbidden, otherRec.Code, otherRec.Body.String())
		assert.Equal(t, "FORBIDDEN", decodeEnvelope(t, otherRec).Error.Code)

		unknownRec := f.get("/api/v1/reports/shifts/"+unknownShiftID+"/handover", f.cashierB.token)
		require.Equal(t, http.StatusForbidden, unknownRec.Code, unknownRec.Body.String())
		assert.Equal(t, "FORBIDDEN", decodeEnvelope(t, unknownRec).Error.Code)

		assert.Equal(t, before+2, f.auditDenialCount(t, f.cashierB.actor.StaffID))
	})

	t.Run("barista denied with 403 and audit rows on all 6 endpoints", func(t *testing.T) {
		before := f.auditDenialCount(t, f.barista.actor.StaffID)
		paths := append(append([]string{}, allManagerEndpoints...),
			"/api/v1/reports/shifts/"+f.closedShiftID.String()+"/handover")
		for _, p := range paths {
			rec := f.get(p, f.barista.token)
			require.Equal(t, http.StatusForbidden, rec.Code, "%s: %s", p, rec.Body.String())
			assert.Equal(t, "FORBIDDEN", decodeEnvelope(t, rec).Error.Code)
		}
		assert.Equal(t, before+len(paths), f.auditDenialCount(t, f.barista.actor.StaffID))
	})

	t.Run("unauthorized caller with malformed period still gets 403 and audit row", func(t *testing.T) {
		before := f.auditDenialCount(t, f.cashierA.actor.StaffID)
		rec := f.get("/api/v1/reports/overview?from=not-a-time&to=bad", f.cashierA.token)
		require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
		assert.Equal(t, "FORBIDDEN", decodeEnvelope(t, rec).Error.Code)
		assert.Equal(t, before+1, f.auditDenialCount(t, f.cashierA.actor.StaffID))
	})
}

// TestReportsPostSaleCompCrossDayConsistency keeps direct SQL seeding because it
// requires a Completed Sale stamped on Day 1 and a POST_SALE Comp stamped on Day 2;
// real commands stamp now() and cannot place those events on separate past days.
func TestReportsPostSaleCompCrossDayConsistency(t *testing.T) {
	f := newReportsFixture(t)
	db := f.db

	// Create a completed sale on Day 1 (4 days ago) and a POST_SALE comp on Day 2 (3 days ago).
	day1Start := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -4)
	day1SaleAt := day1Start.Add(4 * time.Hour) // 11:00 UTC+7
	day2Start := day1Start.Add(24 * time.Hour)
	day2CompAt := day2Start.Add(5 * time.Hour) // 12:00 UTC+7
	day3Start := day2Start.Add(24 * time.Hour)

	catID := mustInsertUUID(t, db, `INSERT INTO menu_categories (name, normalized_name, display_order) VALUES ('CrossDayCat', 'crossdaycat', 99) RETURNING id`)
	itemID := mustInsertUUID(t, db, `INSERT INTO menu_items (category_id, name, normalized_name, price_vnd, available) VALUES ($1, 'CrossDayLatte', 'crossdaylatte', 60000, true) RETURNING id`, catID)

	sessID := mustInsertUUID(t, db, `
		INSERT INTO service_sessions (service_number, service_mode, state, created_by_staff_identity_id, sales_shift_id, sequence, created_at)
		VALUES ('R90001', 'TAKEAWAY', 'CLOSED', $1, $2, 99, $3) RETURNING id`,
		f.cashierA.actor.StaffID, f.closedShiftID, day1SaleAt.Add(-5*time.Minute))
	draftID := mustInsertUUID(t, db, `
		INSERT INTO order_drafts (service_session_id, state, created_at)
		VALUES ($1, 'COMMITTED', $2) RETURNING id`, sessID, day1SaleAt.Add(-4*time.Minute))
	draftItemID := mustInsertUUID(t, db, `
		INSERT INTO order_draft_items (order_draft_id, menu_item_id, quantity, created_at)
		VALUES ($1, $2, 1, $3) RETURNING id`, draftID, itemID, day1SaleAt.Add(-4*time.Minute))
	committedID := mustInsertUUID(t, db, `
		INSERT INTO committed_items (order_draft_id, source_draft_item_id, menu_item_id, category_name, item_name, quantity, unit_price_vnd, total_vnd, committed_at)
		VALUES ($1, $2, $3, 'CrossDayCat', 'CrossDayLatte', 1, 60000, 60000, $4) RETURNING id`,
		draftID, draftItemID, itemID, day1SaleAt.Add(-3*time.Minute))
	checkID := mustInsertUUID(t, db, `
		INSERT INTO checks (
			service_session_id, state, charge_vnd, created_at,
			settled_at, settled_by_staff_identity_id, settled_during_sales_shift_id, settled_staff_access_session_id
		) VALUES ($1, 'SETTLED', 60000, $2, $3, $4, $5, $6) RETURNING id`,
		sessID, day1SaleAt.Add(-4*time.Minute), day1SaleAt.Add(-1*time.Minute),
		f.cashierA.actor.StaffID, f.closedShiftID, f.cashierA.actor.SessionID)
	allocID := mustInsertUUID(t, db, `
		INSERT INTO charge_allocations (committed_item_id, check_id, quantity, created_at)
		VALUES ($1, $2, 1, $3) RETURNING id`, committedID, checkID, day1SaleAt.Add(-3*time.Minute))
	orderID := mustInsertUUID(t, db, `
		INSERT INTO orders (service_session_id, order_draft_id, submitted_by_staff_identity_id, submitted_staff_access_session_id, submitted_at)
		VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		sessID, draftID, f.cashierA.actor.StaffID, f.cashierA.actor.SessionID, day1SaleAt.Add(-3*time.Minute))
	orderItemID := mustInsertUUID(t, db, `
		INSERT INTO order_items (order_id, committed_item_id)
		VALUES ($1, $2) RETURNING id`, orderID, committedID)
	puID := mustInsertUUID(t, db, `
		INSERT INTO preparation_units (order_item_id, unit_number, state, service_number, category_name, item_name, queued_at, in_preparation_at)
		VALUES ($1, 1, 'WASTED', 'R90001', 'CrossDayCat', 'CrossDayLatte', $2, $3) RETURNING id`,
		orderItemID, day1SaleAt.Add(-2*time.Minute), day1SaleAt.Add(-90*time.Second))
	saleID := mustInsertUUID(t, db, `
		INSERT INTO completed_sales (service_session_id, completed_by_staff_identity_id, completed_staff_access_session_id, completed_at)
		VALUES ($1, $2, $3, $4) RETURNING id`,
		sessID, f.cashierA.actor.StaffID, f.cashierA.actor.SessionID, day1SaleAt)

	wasteID := mustInsertUUID(t, db, `
		INSERT INTO preparation_wastes (preparation_unit_id, prior_state, reason, actor_staff_identity_id, staff_access_session_id, occurred_at)
		VALUES ($1, 'IN_PREPARATION', 'QUALITY_FAILURE', $2, $3, $4) RETURNING id`,
		puID, f.barista.actor.StaffID, f.barista.actor.SessionID, day2CompAt)
	adjID := mustInsertUUID(t, db, `
		INSERT INTO charge_adjustments (
			kind, scope, preparation_unit_id, preparation_waste_id, charge_allocation_id,
			check_id, completed_sale_id, sales_shift_id, amount_vnd, created_at
		) VALUES ('COMP', 'POST_SALE', $1, $2, $3, $4, $5, $6, 60000, $7) RETURNING id`,
		puID, wasteID, allocID, checkID, saleID, f.activeShiftID, day2CompAt)
	mustExec(t, db, `
		INSERT INTO sales_comps (
			preparation_waste_id, charge_adjustment_id, reason, actor_staff_identity_id,
			staff_access_session_id, approved_by_staff_identity_id, occurred_at
		) VALUES ($1, $2, 'QUALITY_FAILURE', $3, $4, $5, $6)`,
		wasteID, adjID, f.cashierB.actor.StaffID, f.cashierB.actor.SessionID, f.manager.actor.StaffID, day2CompAt)

	assertAllViewsMatch := func(t *testing.T, from, to time.Time, wantNet int64) {
		t.Helper()
		qs := fmt.Sprintf("from=%s&to=%s&tz_offset_minutes=0",
			url.QueryEscape(from.Format(time.RFC3339)),
			url.QueryEscape(to.Format(time.RFC3339)))

		ovRec := f.get("/api/v1/reports/overview?"+qs, f.manager.token)
		require.Equal(t, http.StatusOK, ovRec.Code, ovRec.Body.String())
		var ov reports.OverviewReportResponse
		require.NoError(t, json.Unmarshal(decodeEnvelope(t, ovRec).Data, &ov))
		assert.Equal(t, wantNet, ov.Totals.NetRevenueVND, "overview totals")

		var dailyNet, hourlyNet, modeNet int64
		for _, d := range ov.Days {
			dailyNet += d.NetRevenueVND
		}
		for _, h := range ov.Hours {
			hourlyNet += h.NetRevenueVND
		}
		for _, m := range ov.ServiceModes {
			modeNet += m.NetRevenueVND
		}
		assert.Equal(t, wantNet, dailyNet, "daily sum")
		assert.Equal(t, wantNet, hourlyNet, "hourly sum")
		assert.Equal(t, wantNet, modeNet, "service mode sum")

		prRec := f.get("/api/v1/reports/products?"+qs, f.manager.token)
		require.Equal(t, http.StatusOK, prRec.Code, prRec.Body.String())
		var pr reports.ProductsReportResponse
		require.NoError(t, json.Unmarshal(decodeEnvelope(t, prRec).Data, &pr))
		assert.Equal(t, wantNet, pr.TotalNetRevenueVND, "products total")
	}

	// Day 1 stays stable at +60,000 VND despite Day 2 POST_SALE comp.
	assertAllViewsMatch(t, day1Start, day2Start, 60000)
	// Day 2 deducts the POST_SALE comp (-60,000 VND) consistently across all 5 breakdowns.
	assertAllViewsMatch(t, day2Start, day3Start, -60000)
	// Combined Day 1..Day 2 nets to 0 across all 5 breakdowns.
	assertAllViewsMatch(t, day1Start, day3Start, 0)
}
