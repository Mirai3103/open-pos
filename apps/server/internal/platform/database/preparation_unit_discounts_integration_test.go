//go:build integration

package database_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPreparationUnitDiscountsForcesCustomPlan(t *testing.T) {
	ctx := context.Background()

	t.Run("proconfig_sets_force_custom_plan", func(t *testing.T) {
		var proconfig []string
		err := databaseTestDB.QueryRowContext(ctx, `
			SELECT COALESCE(proconfig, '{}')
			FROM pg_proc
			WHERE oid = 'preparation_unit_discounts(uuid[])'::regprocedure`,
		).Scan(pq.Array(&proconfig))
		require.NoError(t, err)
		assert.Contains(t, proconfig, "plan_cache_mode=force_custom_plan")
	})

	t.Run("repeated_prepared_calls_keep_custom_buffer_count", func(t *testing.T) {
		conn, err := databaseTestDB.Conn(ctx)
		require.NoError(t, err)
		defer conn.Close()

		tx, err := conn.BeginTx(ctx, nil)
		require.NoError(t, err)
		defer func() {
			assert.NoError(t, tx.Rollback())
		}()

		// Seed enough committed items with ITEM and BILL discounts that a
		// generic plan underestimates ANY($1) and falls into a nested loop
		// over ranges x check_discount_allocations.
		const itemCount = 250
		_, err = tx.ExecContext(ctx, `
			WITH actor AS (
				INSERT INTO staff_identities (display_name, login_code, pin_hash, enabled)
				VALUES ('PUD Plan Test', 'PUDPLAN1', 'hash', true)
				RETURNING id AS staff_id
			),
			access AS (
				INSERT INTO staff_access_sessions (token_hash, staff_identity_id, active_workspace, expires_at)
				SELECT repeat('p', 64), staff_id, 'manager', now() + interval '1 day' FROM actor
				RETURNING id AS session_id, staff_identity_id AS staff_id
			),
			shift AS (
				INSERT INTO sales_shifts (state, opened_by_staff_identity_id, opening_float_vnd)
				SELECT 'CLOSED', staff_id, 0 FROM access
				RETURNING id AS shift_id
			),
			cat AS (
				INSERT INTO menu_categories (name, normalized_name)
				VALUES ('PUD Cat', 'pud cat')
				RETURNING id AS category_id
			),
			camp AS (
				INSERT INTO promotion_campaigns (name, starts_on)
				VALUES ('PUD Camp', current_date)
				RETURNING id AS camp_id
			),
			promo AS (
				INSERT INTO promotions (campaign_id, name, scope, kind, value, whole_menu)
				SELECT camp_id, 'PUD Item 10%', 'ITEM', 'PERCENT', 10, true FROM camp
				RETURNING id AS promo_id, campaign_id AS camp_id
			),
			svc AS (
				INSERT INTO service_sessions (service_number, service_mode, state, created_by_staff_identity_id, sales_shift_id, sequence)
				SELECT 'PUD001', 'TAKEAWAY', 'CLOSED', a.staff_id, sh.shift_id, 1 FROM access a CROSS JOIN shift sh
				RETURNING id AS service_session_id
			),
			dr AS (
				INSERT INTO order_drafts (service_session_id, state)
				SELECT service_session_id, 'COMMITTED' FROM svc
				RETURNING id AS draft_id, service_session_id
			),
			chk AS (
				INSERT INTO checks (service_session_id, state, charge_vnd, transfer_reference, discount_evaluated_at)
				SELECT service_session_id, 'OPEN', 0, 'PUDTEST1', now() FROM dr
				RETURNING id AS check_id
			),
			ord AS (
				INSERT INTO orders (service_session_id, order_draft_id, submitted_by_staff_identity_id, submitted_staff_access_session_id)
				SELECT dr.service_session_id, dr.draft_id, a.staff_id, a.session_id FROM dr CROSS JOIN access a
				RETURNING id AS order_id
			),
			cd AS (
				INSERT INTO check_discounts (check_id, promotion_id, campaign_id, campaign_name, promotion_name, scope, kind, value)
				SELECT chk.check_id, p.promo_id, p.camp_id, 'PUD Camp', 'PUD Item 10%', 'ITEM', 'PERCENT', 10
				FROM chk CROSS JOIN promo p
				RETURNING id AS cd_id
			),
			gen AS (
				SELECT g, uuidv7() AS item_id, uuidv7() AS di_id, uuidv7() AS ci_id, uuidv7() AS oi_id, uuidv7() AS ca_id, uuidv7() AS pu_id
				FROM generate_series(1, $1::int) g
			),
			ins_items AS (
				INSERT INTO menu_items (id, category_id, name, normalized_name, price_vnd)
				SELECT g.item_id, cat.category_id, 'PUD Item ' || g.g, 'pud item ' || g.g, 30000
				FROM gen g CROSS JOIN cat
			),
			ins_di AS (
				INSERT INTO order_draft_items (id, order_draft_id, menu_item_id, quantity)
				SELECT g.di_id, dr.draft_id, g.item_id, 1 FROM gen g CROSS JOIN dr
			),
			ins_ci AS (
				INSERT INTO committed_items (id, order_draft_id, source_draft_item_id, menu_item_id, category_name, item_name, quantity, unit_price_vnd, total_vnd)
				SELECT g.ci_id, dr.draft_id, g.di_id, g.item_id, 'PUD Cat', 'PUD Item', 1, 30000, 30000
				FROM gen g CROSS JOIN dr
			),
			ins_oi AS (
				INSERT INTO order_items (id, order_id, committed_item_id)
				SELECT g.oi_id, ord.order_id, g.ci_id FROM gen g CROSS JOIN ord
			),
			ins_ca AS (
				INSERT INTO charge_allocations (id, committed_item_id, check_id, quantity)
				SELECT g.ca_id, g.ci_id, chk.check_id, 1 FROM gen g CROSS JOIN chk
			),
			ins_cda AS (
				INSERT INTO check_discount_allocations (check_discount_id, charge_allocation_id, amount_vnd)
				SELECT cd.cd_id, g.ca_id, 3000 FROM gen g CROSS JOIN cd
			)
			INSERT INTO preparation_units (id, order_item_id, unit_number, state, service_number, category_name, item_name, priority)
			SELECT g.pu_id, g.oi_id, 1, 'FULFILLED', 'PUD001', 'PUD Cat', 'PUD Item', 'STANDARD'
			FROM gen g`, itemCount)
		require.NoError(t, err)

		for _, tbl := range []string{
			"committed_items", "charge_allocations", "order_items",
			"preparation_units", "check_discount_allocations",
		} {
			_, err = tx.ExecContext(ctx, "ANALYZE "+tbl)
			require.NoError(t, err)
		}

		var ids []string
		rows, err := tx.QueryContext(ctx, `SELECT id::text FROM committed_items WHERE item_name = 'PUD Item'`)
		require.NoError(t, err)
		for rows.Next() {
			var id string
			require.NoError(t, rows.Scan(&id))
			ids = append(ids, id)
		}
		require.NoError(t, rows.Err())
		require.NoError(t, rows.Close())
		require.Len(t, ids, itemCount)

		// Prepare explicitly on this single connection, then run 8 calls so
		// PostgreSQL's auto mode would switch to a generic plan on call 6.
		_, err = tx.ExecContext(ctx, `PREPARE pud_reg(uuid[]) AS SELECT * FROM preparation_unit_discounts($1::uuid[])`)
		require.NoError(t, err)

		var lits []string
		for _, id := range ids {
			lits = append(lits, "'"+id+"'::uuid")
		}
		arrLit := "ARRAY[" + strings.Join(lits, ",") + "]"

		hitBlocks := func() int64 {
			var raw string
			err := tx.QueryRowContext(ctx, fmt.Sprintf(`EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON) EXECUTE pud_reg(%s)`, arrLit)).Scan(&raw)
			require.NoError(t, err)
			var parsed []struct {
				Plan struct {
					SharedHitBlocks int64 `json:"Shared Hit Blocks"`
				} `json:"Plan"`
			}
			require.NoError(t, json.Unmarshal([]byte(raw), &parsed))
			require.Len(t, parsed, 1)
			return parsed[0].Plan.SharedHitBlocks
		}

		// Call 1 may incur one-time hint-bit/catalog work on freshly inserted
		// rows, so compare call 2 (still custom) against call 8 (past the
		// 5-execution generic-plan threshold).
		var hits [8]int64
		for i := range hits {
			hits[i] = hitBlocks()
		}
		t.Logf("shared hit blocks across calls 1..8: %v", hits)

		// The generic plan more than doubles the buffers. A small allowance keeps
		// a stray catalog cache reload from failing the test.
		assert.LessOrEqual(t, hits[7], hits[1]*5/4,
			"the 8th execution on one connection must not read more than the 2nd (custom) one")
	})
}

func TestPreparationUnitDiscountsMigrationRerunnable(t *testing.T) {
	ctx := context.Background()
	sqlText, err := os.ReadFile("migrations/000037_force_custom_plan_preparation_unit_discounts.sql")
	require.NoError(t, err)

	_, err = databaseTestDB.ExecContext(ctx, string(sqlText))
	require.NoError(t, err)
}
