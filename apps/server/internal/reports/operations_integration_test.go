//go:build integration

package reports_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/reports"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOperationsReportDirectFulfilledUnits(t *testing.T) {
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

	base := time.Now().UTC().Truncate(time.Second).Add(-2 * time.Hour)
	from := base.Add(-1 * time.Hour)
	to := base.Add(1 * time.Hour)

	manager := newStaffSeed(t, q, "Quản lý Minh", "MGR01", auth.RoleManager, auth.WorkspaceManager)
	cashierA := newStaffSeed(t, q, "Thu ngân An", "CSHA1", auth.RoleCashier, auth.WorkspaceCashier)
	baristaB := newStaffSeed(t, q, "Pha chế Bình", "BAR02", auth.RoleBarista, auth.WorkspacePreparation)

	catID := mustInsertUUID(t, db, `
		INSERT INTO menu_categories (name, normalized_name, display_order)
		VALUES ('Cà phê', 'ca phe', 1) RETURNING id`)
	itemID := mustInsertUUID(t, db, `
		INSERT INTO menu_items (category_id, name, normalized_name, price_vnd, available)
		VALUES ($1, 'Cà phê sữa', 'ca phe sua', 30000, true) RETURNING id`, catID)

	shiftID := mustInsertUUID(t, db, `
		INSERT INTO sales_shifts (state, opened_by_staff_identity_id, opening_float_vnd, opened_at)
		VALUES ('OPEN', $1, 500000, $2) RETURNING id`, cashierA.actor.StaffID, base.Add(-30*time.Minute))

	sessionID := mustInsertUUID(t, db, `
		INSERT INTO service_sessions (service_number, service_mode, state, created_by_staff_identity_id, sales_shift_id, sequence, created_at)
		VALUES ('D00001', 'TAKEAWAY', 'ACTIVE', $1, $2, 1, $3) RETURNING id`,
		cashierA.actor.StaffID, shiftID, base)
	draftID := mustInsertUUID(t, db, `
		INSERT INTO order_drafts (service_session_id, state, created_at)
		VALUES ($1, 'COMMITTED', $2) RETURNING id`, sessionID, base)
	orderID := mustInsertUUID(t, db, `
		INSERT INTO orders (service_session_id, order_draft_id, submitted_by_staff_identity_id, submitted_staff_access_session_id, submitted_at)
		VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		sessionID, draftID, cashierA.actor.StaffID, cashierA.actor.SessionID, base)

	seedOrderItem := func(note string) uuid.UUID {
		diID := mustInsertUUID(t, db, `
			INSERT INTO order_draft_items (order_draft_id, menu_item_id, quantity, preparation_note, created_at)
			VALUES ($1, $2, 1, $3, $4) RETURNING id`, draftID, itemID, note, base)
		ciID := mustInsertUUID(t, db, `
			INSERT INTO committed_items (
				order_draft_id, source_draft_item_id, menu_item_id, category_name,
				item_name, quantity, unit_price_vnd, total_vnd, committed_at
			) VALUES ($1, $2, $3, 'Cà phê', 'Cà phê sữa', 1, 30000, 30000, $4) RETURNING id`,
			draftID, diID, itemID, base)
		return mustInsertUUID(t, db, `
			INSERT INTO order_items (order_id, committed_item_id)
			VALUES ($1, $2) RETURNING id`, orderID, ciID)
	}

	f := &reportsFixture{
		db:       db,
		app:      app,
		from:     from,
		to:       to,
		tzOffset: 420,
		manager:  manager,
	}

	fetchOperations := func(t *testing.T) reports.OperationsReportResponse {
		t.Helper()
		v := url.Values{}
		v.Set("from", from.Format(time.RFC3339))
		v.Set("to", to.Format(time.RFC3339))
		v.Set("tz_offset_minutes", "420")
		rec := f.get("/api/v1/reports/operations?"+v.Encode(), manager.token)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

		env := decodeEnvelope(t, rec)
		require.True(t, env.Success)
		var out reports.OperationsReportResponse
		require.NoError(t, json.Unmarshal(env.Data, &out))
		return out
	}

	staffCount := func(rows []reports.StaffActivityRow, staffID uuid.UUID) int64 {
		for _, row := range rows {
			if row.StaffID == staffID {
				return row.UnitsPreparedCount
			}
		}
		return 0
	}

	// Scenario A (KDS OFF, direct fulfill):
	// Unit 1: QUEUED -> FULFILLED (+120s) by Cashier A.
	oi1ID := seedOrderItem("unit-1-direct-queued")
	unit1ID := mustInsertUUID(t, db, `
		INSERT INTO preparation_units (order_item_id, unit_number, state, service_number, category_name, item_name, queued_at)
		VALUES ($1, 1, 'FULFILLED', 'D00001', 'Cà phê', 'Cà phê sữa', $2) RETURNING id`,
		oi1ID, base)
	mustExec(t, db, `
		INSERT INTO preparation_unit_transitions (
			preparation_unit_id, prior_state, resulting_state,
			actor_staff_identity_id, staff_access_session_id, occurred_at
		) VALUES ($1, 'QUEUED', 'FULFILLED', $2, $3, $4)`,
		unit1ID, cashierA.actor.StaffID, cashierA.actor.SessionID, base.Add(120*time.Second))

	// Unit 2: QUEUED -> IN_PREPARATION (+30s) -> FULFILLED (+90s) by Cashier A.
	oi2ID := seedOrderItem("unit-2-direct-in-prep")
	unit2ID := mustInsertUUID(t, db, `
		INSERT INTO preparation_units (order_item_id, unit_number, state, service_number, category_name, item_name, queued_at, in_preparation_at)
		VALUES ($1, 1, 'FULFILLED', 'D00001', 'Cà phê', 'Cà phê sữa', $2, $3) RETURNING id`,
		oi2ID, base, base.Add(30*time.Second))
	mustExec(t, db, `
		INSERT INTO preparation_unit_transitions (
			preparation_unit_id, prior_state, resulting_state,
			actor_staff_identity_id, staff_access_session_id, occurred_at
		) VALUES
		($1, 'QUEUED', 'IN_PREPARATION', $2, $3, $4),
		($1, 'IN_PREPARATION', 'FULFILLED', $2, $3, $5)`,
		unit2ID, cashierA.actor.StaffID, cashierA.actor.SessionID,
		base.Add(30*time.Second), base.Add(90*time.Second))

	t.Run("scenario A direct fulfill uses fulfilled_at and credits cashier A without fabricating stage timings", func(t *testing.T) {
		out := fetchOperations(t)

		assert.Equal(t, int64(2), out.KDS.TotalUnits)
		assert.Equal(t, int64(2), out.KDS.FulfilledUnits)

		require.NotNil(t, out.KDS.AvgTotalSeconds)
		assert.Equal(t, 105.0, *out.KDS.AvgTotalSeconds)
		require.NotNil(t, out.KDS.P90TotalSeconds)
		assert.Equal(t, 117.0, *out.KDS.P90TotalSeconds)

		assert.Nil(t, out.KDS.AvgPrepSeconds)
		assert.Nil(t, out.KDS.AvgHandoffSeconds)

		assert.Equal(t, int64(2), staffCount(out.Staff, cashierA.actor.StaffID))
	})

	// Scenario B (KDS ON, normal flow):
	// Unit 3: QUEUED -> IN_PREPARATION (+10s) -> READY (+40s) -> FULFILLED (+60s) by Barista B.
	oi3ID := seedOrderItem("unit-3-kds-normal")
	unit3ID := mustInsertUUID(t, db, `
		INSERT INTO preparation_units (order_item_id, unit_number, state, service_number, category_name, item_name, queued_at, in_preparation_at)
		VALUES ($1, 1, 'FULFILLED', 'D00001', 'Cà phê', 'Cà phê sữa', $2, $3) RETURNING id`,
		oi3ID, base, base.Add(10*time.Second))
	mustExec(t, db, `
		INSERT INTO preparation_unit_transitions (
			preparation_unit_id, prior_state, resulting_state,
			actor_staff_identity_id, staff_access_session_id, occurred_at
		) VALUES
		($1, 'QUEUED', 'IN_PREPARATION', $2, $3, $4),
		($1, 'IN_PREPARATION', 'READY', $2, $3, $5),
		($1, 'READY', 'FULFILLED', $2, $3, $6)`,
		unit3ID, baristaB.actor.StaffID, baristaB.actor.SessionID,
		base.Add(10*time.Second), base.Add(40*time.Second), base.Add(60*time.Second))

	t.Run("scenario B KDS unit uses ready_at minus queued_at and does not double-count READY to FULFILLED", func(t *testing.T) {
		out := fetchOperations(t)

		assert.Equal(t, int64(3), out.KDS.TotalUnits)
		assert.Equal(t, int64(3), out.KDS.FulfilledUnits)

		// Total times: 120s (unit 1), 90s (unit 2), 40s (unit 3 — ready_at, not 60s fulfilled_at).
		// Average = 250 / 3 = 83.33 -> 83.3. P90 of [40, 90, 120] = 90 + 0.8 * (120 - 90) = 114.0.
		require.NotNil(t, out.KDS.AvgTotalSeconds)
		assert.Equal(t, 83.3, *out.KDS.AvgTotalSeconds)
		require.NotNil(t, out.KDS.P90TotalSeconds)
		assert.Equal(t, 114.0, *out.KDS.P90TotalSeconds)

		// Stage timings only include units that actually traversed those stages.
		require.NotNil(t, out.KDS.AvgWaitSeconds)
		assert.Equal(t, 20.0, *out.KDS.AvgWaitSeconds)
		require.NotNil(t, out.KDS.AvgPrepSeconds)
		assert.Equal(t, 30.0, *out.KDS.AvgPrepSeconds)
		require.NotNil(t, out.KDS.AvgHandoffSeconds)
		assert.Equal(t, 20.0, *out.KDS.AvgHandoffSeconds)

		assert.Equal(t, int64(2), staffCount(out.Staff, cashierA.actor.StaffID))
		assert.Equal(t, int64(1), staffCount(out.Staff, baristaB.actor.StaffID))
	})
}
