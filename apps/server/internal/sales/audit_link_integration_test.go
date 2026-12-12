//go:build integration

package sales_test

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// TestAuditServiceSessionResolver pins the database half of the Audit Session
// link (09a §5.2): a BEFORE INSERT trigger fills audit_events.service_session_id
// from whichever id the details carry, first match wins, and leaves it NULL
// when nothing resolves. Unknown ids and malformed text never raise.
func TestAuditServiceSessionResolver(t *testing.T) {
	env := newSalesEnv(t)
	ctx := context.Background()

	// One dine-in Session that has produced a committed draft, a Check, a Cash
	// Payment, an Order with one Preparation Unit, and a Refund, so every id
	// kind the resolver knows about exists.
	session := env.StartDineIn(t, env.TableID)
	env.AddDraftItem(t, session.ID, env.CoffeeID, nil)
	session = env.Commit(t, session.ID)
	checkID := env.soleCheckID(t, session.ID)
	_, status, err := env.payCash(t, checkID, 25000, 25000)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status)
	session = env.Submit(t, session.ID)
	require.Len(t, session.PreparationUnits, 1)
	unitID := session.PreparationUnits[0].ID

	var paymentID uuid.UUID
	require.NoError(t, env.DB.QueryRowContext(ctx,
		`SELECT id FROM payments WHERE check_id = $1`, checkID).Scan(&paymentID))

	var draftID uuid.UUID
	require.NoError(t, env.DB.QueryRowContext(ctx,
		`SELECT order_draft_id FROM orders WHERE service_session_id = $1`,
		session.ID).Scan(&draftID))

	var refundID uuid.UUID
	require.NoError(t, env.DB.QueryRowContext(ctx, `
		INSERT INTO refunds (check_id, sales_shift_id, method, amount_vnd, reason,
		                     actor_staff_identity_id, staff_access_session_id,
		                     approved_by_staff_identity_id)
		VALUES ($1, $2, 'CASH', 1000, 'CAFE_ERROR', $3, $4, $3)
		RETURNING id`,
		checkID, env.ShiftID, env.Actor.StaffID, env.Actor.SessionID).Scan(&refundID))

	insert := func(t *testing.T, details string, explicit *uuid.UUID) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		require.NoError(t, env.DB.QueryRowContext(ctx, `
			INSERT INTO audit_events (event_type, actor_id, session_id, details,
			                          service_session_id)
			VALUES ('TEST_LINK', $1, $2, $3::jsonb, $4)
			RETURNING id`,
			env.Actor.StaffID, env.Actor.SessionID, details, explicit).Scan(&id))
		return id
	}

	linkedSession := func(t *testing.T, id uuid.UUID) sql.NullString {
		t.Helper()
		var got sql.NullString
		require.NoError(t, env.DB.QueryRowContext(ctx,
			`SELECT service_session_id::text FROM audit_events WHERE id = $1`, id).Scan(&got))
		return got
	}

	// Every key the resolver recognises, alone in the details, resolves to the
	// Session that produced it.
	keys := []string{
		"service_session_id",
		"surviving_service_session_id",
		"into_service_session_id",
		"check_id",
		"surviving_check_id",
		"source_check_id",
		"payment_id",
		"refund_id",
		"order_draft_id",
		"preparation_unit_id",
		"unit_id",
	}
	ids := map[string]uuid.UUID{
		"service_session_id":           session.ID,
		"surviving_service_session_id": session.ID,
		"into_service_session_id":      session.ID,
		"check_id":                     checkID,
		"surviving_check_id":           checkID,
		"source_check_id":              checkID,
		"payment_id":                   paymentID,
		"refund_id":                    refundID,
		"order_draft_id":               draftID,
		"preparation_unit_id":          unitID,
		"unit_id":                      unitID,
	}
	for _, key := range keys {
		t.Run(key, func(t *testing.T) {
			details := fmt.Sprintf(`{"%s": %q}`, key, ids[key])
			got := linkedSession(t, insert(t, details, nil))
			require.True(t, got.Valid, "details %s must link the row", details)
			require.Equal(t, session.ID.String(), got.String)
		})
	}

	// Nothing resolves: an unknown Check id, empty details, and an id under a
	// key the resolver does not know stay NULL.
	for _, details := range []string{
		fmt.Sprintf(`{"check_id": %q}`, uuid.New()),
		`{}`,
		fmt.Sprintf(`{"item_id": %q}`, uuid.New()),
		`{"check_id": "not-a-uuid"}`,
	} {
		t.Run("stays NULL: "+details, func(t *testing.T) {
			require.False(t, linkedSession(t, insert(t, details, nil)).Valid,
				"details %s must not link the row", details)
		})
	}

	// A writer that sets the column itself wins: the trigger only fills NULL.
	other := env.StartTakeaway(t)
	details := fmt.Sprintf(`{"check_id": %q}`, checkID)
	got := linkedSession(t, insert(t, details, &other.ID))
	require.True(t, got.Valid)
	require.Equal(t, other.ID.String(), got.String)
}
