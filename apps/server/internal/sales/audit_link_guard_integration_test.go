//go:build integration

package sales_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/sales"
	"github.com/Mirai3103/open-pos/apps/server/internal/testdb/fixtures"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// sessionAuditExclusion is the one place the guard's scope is written: every
// event type since the test started is session-bearing except the Shift,
// Cash Movement, Catalog, Table lifecycle, Staff, Inventory and Store families,
// and authorization denials (which record a refusal, not a Session action).
const sessionAuditExclusion = `^(SALES_SHIFT_|SHIFT_|CASH_MOVEMENT_|catalog\.|` +
	`TABLE_(CREATED|RENAMED|AVAILABILITY_CHANGED)$|STAFF_|INVENTORY_|STORE_)`

// auditLinkRow is one audit_events row the guard inspects.
type auditLinkRow struct {
	EventType string
	SessionID uuid.NullUUID
	Details   string
	Occurred  time.Time
}

// TestEverySessionEventLinksToItsSession is the 09a §5.2 guard: a full dine-in
// sale and a Session Merge must leave every sales and preparation Audit Event
// linked to the Service Session that produced it, with no silent gap. The fix
// for a failure is a recognised key (service_session_id, check_id, …) in that
// event's details struct, never a resolver special case.
//
// The same test also runs the §6.3 secrets scan: no audit details since the
// test started may carry a seeded identity's PIN or login code, even though the
// Comp, Refund and Payment Void in Flow A were Manager-approved.
func TestEverySessionEventLinksToItsSession(t *testing.T) {
	env := newVoidEnv(t)
	ctx := context.Background()
	start := time.Now()

	// ---------- Flow A: one dine-in sale, start to close ----------
	sessionA := env.StartDineIn(t, env.TableID)
	env.AddDraftItem(t, sessionA.ID, env.CoffeeID, nil)
	env.AddDraftItem(t, sessionA.ID, env.TeaID, nil)
	env.AddDraftItem(t, sessionA.ID, env.SizedItemID, &env.LargeSizeID)
	sessionA = env.Commit(t, sessionA.ID)

	sourceCheck := env.soleCheckID(t, sessionA.ID)
	allocations := env.checkAllocations(t, sessionA.ID, sourceCheck)
	require.NotEmpty(t, allocations)
	sessionA, status, err := env.splitToNewCheck(t, sourceCheck, []sales.SplitItem{{
		CommittedItemID: allocations[0].CommittedItemID,
		Quantity:        allocations[0].AllocatedQuantity,
	}})
	require.NoError(t, err)
	require.Equal(t, 200, status)
	destinationCheck := env.otherCheckID(t, sessionA, sourceCheck)

	sourceCharge := env.checkCharge(t, sourceCheck)
	destinationCharge := env.checkCharge(t, destinationCheck)
	_, status, err = env.payCash(t, sourceCheck, sourceCharge, sourceCharge)
	require.NoError(t, err)
	require.Equal(t, 200, status)
	_, status, err = env.payManualQR(t, destinationCheck, destinationCharge, true, nil)
	require.NoError(t, err)
	require.Equal(t, 200, status)

	voidedPayment := env.solePaymentIDForCheck(t, sourceCheck)
	env.voidOK(t, env.voidCommand(voidedPayment, sales.VoidReasonWrongAmount, nil))
	_, status, err = env.payCash(t, sourceCheck, sourceCharge, sourceCharge)
	require.NoError(t, err)
	require.Equal(t, 200, status)

	sessionA = env.Submit(t, sessionA.ID)
	require.Len(t, sessionA.PreparationUnits, 3)

	// Comp a unit of an item the split left on the cash-paid source Check:
	// Submit queues all three units at one timestamp, so the projection's order
	// falls through to random ids. Pinning the unit to the source Check keeps
	// the comp adjustment on the cash-paid Check, and the refund method then
	// comes from that Check's own payment.
	sourceAllocation := env.checkAllocations(t, sessionA.ID, sourceCheck)[0]
	var compUnitID uuid.UUID
	require.NoError(t, env.DB.QueryRowContext(ctx, `
		SELECT pu.id
		FROM preparation_units pu
		JOIN order_items oi ON oi.id = pu.order_item_id
		WHERE oi.committed_item_id = $1`,
		sourceAllocation.CommittedItemID).Scan(&compUnitID))
	var compUnit sales.PreparationUnitResponse
	for _, unit := range sessionA.PreparationUnits {
		if unit.ID != compUnitID {
			// FULFILLED units cannot be wasted, so only the comped unit stays at
			// READY; the same preparation handlers FulfillAll drives advance the
			// rest.
			env.prep.fulfillPrepUnit(t, unit.ID)
			continue
		}
		compUnit = unit
	}
	require.NotEqual(t, uuid.Nil, compUnit.ID, "the cash Check must carry a Preparation Unit")
	env.advanceToReady(t, compUnit.ID)
	wasteID := env.wasteUnit(t, compUnit.ID)
	env.compOK(t, env.compCommand(t, wasteID, sales.CompReasonCafeError, nil))

	adjustment := env.adjustmentForWaste(t, wasteID)
	require.Equal(t, sourceCheck, adjustment.CheckID,
		"the comp must adjust the cash-paid Check")
	// The source Check keeps the voided cash Payment's row, so the refundable
	// payment is the one with no Payment Void against it. Its method is the
	// refund method the command must name.
	var compPayment uuid.UUID
	var compPaymentMethod string
	require.NoError(t, env.DB.QueryRowContext(ctx, `
		SELECT p.id, p.method FROM payments p
		WHERE p.check_id = $1
		  AND NOT EXISTS (SELECT 1 FROM payment_voids v WHERE v.payment_id = p.id)`,
		adjustment.CheckID).Scan(&compPayment, &compPaymentMethod))
	// A cash Refund completes immediately; a Manual QR Refund would leave a
	// pending confirmation that blocks Close, and the source Check is cash.
	require.Equal(t, sales.PaymentMethodCash, compPaymentMethod)
	env.refundOK(t, env.refundCommand(adjustment.CheckID, compPaymentMethod, compPayment,
		adjustment.ID, adjustment.AmountVND))

	env.Close(t, sessionA.ID)

	// ---------- Flow B: two Sessions, then a merge into the survivor ----------
	flowBStart := time.Now()
	tableB := seedTable(t, env.DB, "Bàn 2")
	survivor := env.orderedDineIn(t, env.TableID, env.CoffeeID)
	absorbed := env.orderedDineIn(t, tableB, env.TeaID)
	require.NotEqual(t, survivor.ID, absorbed.ID)

	merged, status, err := env.mergeSessions(t, absorbed.ID, survivor.ID)
	require.NoError(t, err)
	require.Equal(t, 200, status)
	require.Equal(t, survivor.ID, merged.ID)

	var mergeAt time.Time
	require.NoError(t, env.DB.QueryRowContext(ctx, `
		SELECT occurred_at FROM audit_events
		WHERE event_type = $1
		ORDER BY occurred_at DESC, id DESC LIMIT 1`,
		sales.EventServiceSessionMerged).Scan(&mergeAt))

	// ---------- Every session-bearing row since start links to its Session ----------
	rows := readAuditLinkRows(t, ctx, env, start)
	require.NotEmpty(t, rows, "the two flows must produce audit events")

	type offender struct {
		EventType string
		Details   string
		SessionID string
		Want      string
	}
	var offenders []offender
	absorbedRows := 0
	for _, row := range rows {
		got := "NULL"
		if row.SessionID.Valid {
			got = row.SessionID.UUID.String()
		}

		switch {
		case row.Occurred.Before(flowBStart):
			if !row.SessionID.Valid || row.SessionID.UUID != sessionA.ID {
				offenders = append(offenders, offender{row.EventType, row.Details, got, "Flow A " + sessionA.ID.String()})
			}
		case row.Occurred.Before(mergeAt):
			if row.SessionID.Valid && row.SessionID.UUID == absorbed.ID {
				absorbedRows++
				continue
			}
			if !row.SessionID.Valid || row.SessionID.UUID != survivor.ID {
				offenders = append(offenders, offender{row.EventType, row.Details, got,
					"Flow B survivor or absorbed " + survivor.ID.String() + " / " + absorbed.ID.String()})
				continue
			}
			// The survivor's own pre-merge rows must attribute to the survivor.
			if strings.Contains(row.Details, absorbed.ID.String()) {
				offenders = append(offenders, offender{row.EventType, row.Details, got,
					"absorbed " + absorbed.ID.String()})
			}
		default:
			if !row.SessionID.Valid || row.SessionID.UUID != survivor.ID {
				offenders = append(offenders, offender{row.EventType, row.Details, got,
					"Flow B survivor " + survivor.ID.String()})
			}
		}

		// A pre-merge row that names a Session in its details must link to it.
		if row.Occurred.Before(mergeAt) {
			if strings.Contains(row.Details, absorbed.ID.String()) &&
				(!row.SessionID.Valid || row.SessionID.UUID != absorbed.ID) {
				offenders = append(offenders, offender{row.EventType, row.Details, got,
					"absorbed " + absorbed.ID.String() + " (named in details)"})
			}
			if strings.Contains(row.Details, survivor.ID.String()) &&
				(!row.SessionID.Valid || row.SessionID.UUID != survivor.ID) {
				offenders = append(offenders, offender{row.EventType, row.Details, got,
					"survivor " + survivor.ID.String() + " (named in details)"})
			}
		}
	}

	var report strings.Builder
	for _, o := range offenders {
		fmt.Fprintf(&report, "\n  %s: service_session_id=%s want=%s details=%s",
			o.EventType, o.SessionID, o.Want, o.Details)
	}
	require.Empty(t, offenders,
		"audit events since the test started whose service_session_id does not match their flow:%s",
		report.String())
	require.Positive(t, absorbedRows, "the absorbed Session's pre-merge events must link to it")

	// ---------- §6.3 secrets scan: no PIN or login code in any details ----------
	var loginCodes []string
	codeRows, err := env.DB.QueryContext(ctx,
		`SELECT login_code FROM staff_identities ORDER BY login_code`)
	require.NoError(t, err)
	defer codeRows.Close()
	for codeRows.Next() {
		var code string
		require.NoError(t, codeRows.Scan(&code))
		loginCodes = append(loginCodes, code)
	}
	require.NoError(t, codeRows.Err())
	require.GreaterOrEqual(t, len(loginCodes), 2, "the env seeds a manager and a barista")

	secretRows, err := env.DB.QueryContext(ctx,
		`SELECT event_type, details::text FROM audit_events WHERE occurred_at >= $1`, start)
	require.NoError(t, err)
	defer secretRows.Close()
	scanned := 0
	for secretRows.Next() {
		scanned++
		var eventType, details string
		require.NoError(t, secretRows.Scan(&eventType, &details))
		// The PIN is only ever supplied as a JSON string, so its quoted form is
		// the value: a bare "1234" search would collide with hex ids.
		require.NotContains(t, details, `"`+fixtures.PIN+`"`,
			"%s details must not carry a manager PIN", eventType)
		for _, code := range loginCodes {
			require.NotContains(t, details, code,
				"%s details must not carry the login code %q", eventType, code)
		}
	}
	require.NoError(t, secretRows.Err())
	require.Positive(t, scanned, "the flows must produce audit details to scan")
}

// readAuditLinkRows returns every audit_events row since start whose type is
// session-bearing under sessionAuditExclusion.
func readAuditLinkRows(t *testing.T, ctx context.Context, env *voidEnv, start time.Time) []auditLinkRow {
	t.Helper()
	rows, err := env.DB.QueryContext(ctx, `
		SELECT event_type, service_session_id, details::text, occurred_at
		FROM audit_events
		WHERE occurred_at >= $1
		  AND event_type !~ $2
		  AND event_type !~ '\.authorization_denied$'
		ORDER BY occurred_at ASC, event_type ASC`,
		start, sessionAuditExclusion)
	require.NoError(t, err)
	defer rows.Close()

	var out []auditLinkRow
	for rows.Next() {
		var row auditLinkRow
		require.NoError(t, rows.Scan(&row.EventType, &row.SessionID, &row.Details, &row.Occurred))
		out = append(out, row)
	}
	require.NoError(t, rows.Err())
	return out
}
