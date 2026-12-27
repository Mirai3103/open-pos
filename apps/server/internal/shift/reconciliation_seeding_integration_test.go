//go:build integration

package shift_test

import (
	"database/sql"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// Seeding infrastructure for the reconciliation tests, recovered from the
// deleted internal/shift/expected_cash_integration_test.go (commit 4c28d04)
// and adapted. internal/sales owns service_sessions, checks, payments, and
// refunds; seeding rows another slice owns with raw SQL follows the precedent
// Phase 3's tests set when they seeded service_sessions before internal/sales
// owned them. No money assertions live here — Task 1's redaction of this
// file's Expected Cash assertions is intentional.

// testServiceNumber draws a service_number matching ^[A-Z0-9]{6}$ from a fresh
// UUID. Uniqueness is only required among one Shift's Sessions (ADR-011), and
// every env seeds one Session against a fresh Shift, but a random value keeps
// the fixture independent of that invariant.
func testServiceNumber() string {
	return strings.ToUpper(strings.ReplaceAll(uuid.NewString(), "-", ""))[:6]
}

// seedSettledCheck inserts one CLOSED Service Session carrying one SETTLED
// Check (with the four settlement-evidence columns the
// check_settlement_evidence_valid constraint demands) and returns the Check's
// id. Payments and Refunds need a Check to attach to, and a settled Check on a
// closed Session trips no closure blocker: the unsettled-Check blocker reads
// only OPEN Checks and the active-Session blocker only ACTIVE Sessions.
func seedSettledCheck(t *testing.T, db *sql.DB, shiftID, actorID, sessionID uuid.UUID) uuid.UUID {
	t.Helper()

	var createdSession uuid.UUID
	require.NoError(t, db.QueryRow(
		`INSERT INTO service_sessions (service_number, sequence, state, sales_shift_id, created_by_staff_identity_id)
		 VALUES ($1,
		         (SELECT COALESCE(MAX(sequence), 0) + 1
		          FROM service_sessions WHERE sales_shift_id = $2),
		         'CLOSED', $2, $3)
		 RETURNING id`,
		testServiceNumber(), shiftID, actorID).Scan(&createdSession))

	var checkID uuid.UUID
	require.NoError(t, db.QueryRow(`
		INSERT INTO checks (service_session_id, state, settled_at,
		                    settled_by_staff_identity_id, settled_during_sales_shift_id,
		                    settled_staff_access_session_id)
		VALUES ($1, 'SETTLED', now(), $2, $3, $4) RETURNING id`,
		createdSession, actorID, shiftID, sessionID).Scan(&checkID))
	return checkID
}

// seedPayment inserts one Payment against the named Check and Shift and
// returns its id.
func seedPayment(t *testing.T, db *sql.DB, checkID, shiftID, actorID, sessionID uuid.UUID,
	method string, appliedVND, tenderedVND int64,
) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	switch method {
	case "CASH":
		// payment_method_facts_valid: tendered >= applied and change =
		// tendered - applied.
		require.NoError(t, db.QueryRow(`
			INSERT INTO payments (check_id, sales_shift_id, actor_staff_identity_id,
			                      staff_access_session_id, applied_amount_vnd, method,
			                      cash_tendered_vnd, change_due_vnd)
			VALUES ($1, $2, $3, $4, $5, 'CASH', $6, $7) RETURNING id`,
			checkID, shiftID, actorID, sessionID,
			appliedVND, tenderedVND, tenderedVND-appliedVND).Scan(&id))
	case "MANUAL_QR":
		require.NoError(t, db.QueryRow(`
			INSERT INTO payments (check_id, sales_shift_id, actor_staff_identity_id,
			                      staff_access_session_id, applied_amount_vnd, method)
			VALUES ($1, $2, $3, $4, $5, 'MANUAL_QR') RETURNING id`,
			checkID, shiftID, actorID, sessionID, appliedVND).Scan(&id))
	default:
		t.Fatalf("unsupported payment method %q", method)
	}
	return id
}
