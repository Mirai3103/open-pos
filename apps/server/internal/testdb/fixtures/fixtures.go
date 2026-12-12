//go:build integration

// Package fixtures holds the integration-test seeders every slice's tests share:
// a Staff Identity with an active Staff Access Session, and an open Sales Shift.
// It reads and writes through sqlc.Queries only and imports no slice package
// (ADR-012); only the shared auth primitives and platform packages.
package fixtures

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// PIN is the plaintext PIN every identity created by Actor can authenticate
// with. Tests that need to supply it (for example a Manager self-PIN gate)
// register it themselves; it never travels on the returned Actor.
const PIN = "1234"

// OpeningFloatVND is the opening float OpenShift opens a Sales Shift with.
const OpeningFloatVND = 100000

// pinHash hashes PIN once per process: bcrypt is deliberately slow and every
// Actor call can share one hash.
var (
	pinHashOnce sync.Once
	pinHash     string
)

// loginCode generates a high-entropy unique login code. staff_identities.login_code
// is VARCHAR(24) and identities are never deleted between runs, so it cannot be
// a per-process counter.
func loginCode() string {
	return "T" + strings.ReplaceAll(uuid.NewString(), "-", "")[:20]
}

// Actor creates an enabled Staff Identity holding roles and an active Staff
// Access Session, and returns the Actor a command executor expects.
func Actor(t testing.TB, q *sqlc.Queries, roles ...string) command.Actor {
	t.Helper()
	ctx := context.Background()

	pinHashOnce.Do(func() {
		var err error
		pinHash, err = auth.HashPin(PIN)
		require.NoError(t, err)
	})

	code := loginCode()
	identity, err := q.CreateStaffIdentity(ctx, sqlc.CreateStaffIdentityParams{
		DisplayName: "Actor " + code,
		Btrim:       code,
		PinHash:     pinHash,
		Enabled:     true,
	})
	require.NoError(t, err)

	for _, role := range roles {
		require.NoError(t, q.AddStaffRole(ctx, sqlc.AddStaffRoleParams{
			StaffIdentityID: identity.ID,
			Role:            role,
		}))
	}

	now := time.Now()
	session, err := q.CreateStaffSession(ctx, sqlc.CreateStaffSessionParams{
		TokenHash:           "tok_" + uuid.NewString()[:16],
		StaffIdentityID:     identity.ID,
		State:               auth.SessionStateActive,
		LastAuthenticatedAt: now,
		LastHumanActivityAt: now,
		ExpiresAt:           now.Add(8 * time.Hour),
	})
	require.NoError(t, err)

	return command.Actor{StaffID: identity.ID, SessionID: session.ID}
}

// OpenShift opens a Sales Shift for openedBy with a 100,000 VND opening float
// and returns its id.
func OpenShift(t testing.TB, q *sqlc.Queries, openedBy uuid.UUID) uuid.UUID {
	t.Helper()
	shift, err := q.OpenSalesShift(context.Background(), sqlc.OpenSalesShiftParams{
		OpenedByStaffIdentityID: openedBy,
		OpeningFloatVnd:         OpeningFloatVND,
	})
	require.NoError(t, err)
	return shift.ID
}
