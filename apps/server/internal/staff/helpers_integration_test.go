//go:build integration

package staff_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// seedStaff creates an enabled identity whose PIN is pin, holding roles, with
// an active session. It returns the actor and the identity id.
func seedStaff(t *testing.T, q *sqlc.Queries, pin string, roles ...string) (command.Actor, uuid.UUID) {
	t.Helper()
	ctx := context.Background()

	hash, err := auth.HashPin(pin)
	require.NoError(t, err)

	// login_code is VARCHAR(24); identities are never deleted between runs.
	code := "T" + strings.ReplaceAll(uuid.NewString(), "-", "")[:20]
	row, err := q.CreateStaffIdentity(ctx, sqlc.CreateStaffIdentityParams{
		DisplayName: "Staff Test " + code, Btrim: code, PinHash: hash, Enabled: true,
	})
	require.NoError(t, err)
	for _, role := range roles {
		require.NoError(t, q.AddStaffRole(ctx, sqlc.AddStaffRoleParams{StaffIdentityID: row.ID, Role: role}))
	}
	session, err := q.CreateStaffSession(ctx, sqlc.CreateStaffSessionParams{
		TokenHash: "tok_" + uuid.NewString()[:16], StaffIdentityID: row.ID,
		State: auth.SessionStateActive, LastAuthenticatedAt: time.Now(),
		LastHumanActivityAt: time.Now(), ExpiresAt: time.Now().Add(8 * time.Hour),
	})
	require.NoError(t, err)
	return command.Actor{StaffID: row.ID, SessionID: session.ID}, row.ID
}

func countEvents(t *testing.T, eventType string, actorID uuid.UUID) int {
	t.Helper()
	var n int
	require.NoError(t, staffTestDB.QueryRow(
		`SELECT count(*) FROM audit_events WHERE event_type = $1 AND actor_id = $2`,
		eventType, actorID).Scan(&n))
	return n
}

func lastEventDetails(t *testing.T, eventType string, actorID uuid.UUID) map[string]any {
	t.Helper()
	var raw []byte
	require.NoError(t, staffTestDB.QueryRow(
		`SELECT details FROM audit_events WHERE event_type = $1 AND actor_id = $2
		 ORDER BY occurred_at DESC, id DESC LIMIT 1`, eventType, actorID).Scan(&raw))
	var details map[string]any
	require.NoError(t, json.Unmarshal(raw, &details))
	return details
}

// assertNoPinStored fails if pin appears in any audit details, idempotency
// request hash, or stored idempotent response. Use distinctive 8-digit PINs: a
// 4-digit one can appear by chance inside a hex hash.
func assertNoPinStored(t *testing.T, pin string) {
	t.Helper()
	var audits, keys int
	require.NoError(t, staffTestDB.QueryRow(
		`SELECT count(*) FROM audit_events WHERE details::text LIKE '%' || $1 || '%'`, pin).Scan(&audits))
	require.NoError(t, staffTestDB.QueryRow(
		`SELECT count(*) FROM idempotency_keys
		 WHERE (request_hash || response_body::text) LIKE '%' || $1 || '%'`, pin).Scan(&keys))
	require.Zero(t, audits, "PIN %q reached audit_events.details", pin)
	require.Zero(t, keys, "PIN %q reached idempotency_keys", pin)
}

// onlyEnabledManager disables every other enabled Manager in the shared test
// database, so a test can exercise the last-enabled-Manager invariant. Tests
// seed their own actors, so disabling leftovers from earlier tests is safe.
func onlyEnabledManager(t *testing.T, managerID uuid.UUID) {
	t.Helper()
	_, err := staffTestDB.Exec(`UPDATE staff_identities SET enabled = false
		WHERE id <> $1 AND id IN (
			SELECT staff_identity_id FROM staff_operational_roles WHERE role = 'MANAGER')`, managerID)
	require.NoError(t, err)
}
