//go:build integration

package staff_test

import (
	"context"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/staff"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// call runs one staff command as actor with the Manager PIN pin.
type call func(actor command.Actor, requestID uuid.UUID, pin string) error

// cmdCase is one of the five staff commands, with a fresh target prepared by
// setup. The body of each call is a pure function of requestID, so repeating a
// requestID is an exact replay.
type cmdCase struct {
	name  string
	op    string
	event string
	setup func(t *testing.T, q *sqlc.Queries, s *staff.Slices) call
}

func seedBaristaTarget(t *testing.T, q *sqlc.Queries) (uuid.UUID, sqlc.StaffIdentity) {
	t.Helper()
	_, id := seedStaff(t, q, "1234", auth.RoleBarista)
	row, err := q.GetStaffByID(context.Background(), id)
	require.NoError(t, err)
	return id, row
}

func commandCases() []cmdCase {
	ctx := context.Background()
	return []cmdCase{
		{name: "create", op: staff.OpCreate, event: staff.EventCreated,
			setup: func(t *testing.T, q *sqlc.Queries, s *staff.Slices) call {
				return func(actor command.Actor, requestID uuid.UUID, pin string) error {
					code := strings.ToUpper("MX" + hex.EncodeToString(requestID[:6]))
					req := createReq(code, auth.RoleBarista)
					req.RequestID, req.ManagerPin = requestID, pin
					_, _, err := s.Create.Handle(ctx, actor, req)
					return err
				}
			}},
		{name: "update", op: staff.OpUpdate, event: staff.EventUpdated,
			setup: func(t *testing.T, q *sqlc.Queries, s *staff.Slices) call {
				id, row := seedBaristaTarget(t, q)
				return func(actor command.Actor, requestID uuid.UUID, pin string) error {
					req := updateReq("Tên "+requestID.String()[:8], row.LoginCode, auth.RoleBarista)
					req.RequestID, req.ManagerPin = requestID, pin
					_, _, err := s.Update.Handle(ctx, actor, id, req)
					return err
				}
			}},
		{name: "replace_roles", op: staff.OpReplaceRoles, event: staff.EventRolesReplaced,
			setup: func(t *testing.T, q *sqlc.Queries, s *staff.Slices) call {
				id, _ := seedBaristaTarget(t, q)
				return func(actor command.Actor, requestID uuid.UUID, pin string) error {
					req := rolesReq(auth.RoleCashier)
					req.RequestID, req.ManagerPin = requestID, pin
					_, _, err := s.ReplaceRoles.Handle(ctx, actor, id, req)
					return err
				}
			}},
		{name: "set_enabled", op: staff.OpSetEnabled, event: staff.EventDisabled,
			setup: func(t *testing.T, q *sqlc.Queries, s *staff.Slices) call {
				id, _ := seedBaristaTarget(t, q)
				return func(actor command.Actor, requestID uuid.UUID, pin string) error {
					req := enabledReq(true, false)
					req.RequestID, req.ManagerPin = requestID, pin
					_, _, err := s.SetEnabled.Handle(ctx, actor, id, req)
					return err
				}
			}},
		{name: "reset_pin", op: staff.OpResetPin, event: staff.EventPinReset,
			setup: func(t *testing.T, q *sqlc.Queries, s *staff.Slices) call {
				id, _ := seedBaristaTarget(t, q)
				return func(actor command.Actor, requestID uuid.UUID, pin string) error {
					req := resetReq(resetTargetPIN)
					req.RequestID, req.ManagerPin = requestID, pin
					_, _, err := s.ResetPin.Handle(ctx, actor, id, req)
					return err
				}
			}},
	}
}

func forEachCommand(t *testing.T, fn func(t *testing.T, c cmdCase, q *sqlc.Queries, s *staff.Slices)) {
	t.Helper()
	for _, c := range commandCases() {
		t.Run(c.name, func(t *testing.T) {
			q := sqlc.New(staffTestDB)
			fn(t, c, q, staff.NewSlices(staffTestDB, q))
		})
	}
}

// Spec §8.1: success writes one event naming the actor and the session.
func TestEveryCommandAuditsActorAndSession(t *testing.T) {
	forEachCommand(t, func(t *testing.T, c cmdCase, q *sqlc.Queries, s *staff.Slices) {
		manager, _ := seedStaff(t, q, managerPIN, auth.RoleManager)
		require.NoError(t, c.setup(t, q, s)(manager, uuid.New(), managerPIN))

		assert.Equal(t, 1, countEvents(t, c.event, manager.StaffID))
		var sessionID uuid.UUID
		require.NoError(t, staffTestDB.QueryRow(
			`SELECT session_id FROM audit_events WHERE event_type = $1 AND actor_id = $2`,
			c.event, manager.StaffID).Scan(&sessionID))
		assert.Equal(t, manager.SessionID, sessionID)
	})
}

// Spec §8.2: a wrong Manager PIN is a committed denial and changes nothing else.
func TestEveryCommandWrongPinCommitsDenialAndNothingElse(t *testing.T) {
	forEachCommand(t, func(t *testing.T, c cmdCase, q *sqlc.Queries, s *staff.Slices) {
		manager, _ := seedStaff(t, q, managerPIN, auth.RoleManager)
		requestID := uuid.New()
		err := c.setup(t, q, s)(manager, requestID, "9999")

		require.Error(t, err)
		assert.True(t, errors.Is(err, staff.ErrInvalidManagerPIN), "got %v", err)
		assert.Equal(t, 1, countEvents(t, staff.EventAuthorizationDenied, manager.StaffID))
		assert.Equal(t, c.op, lastEventDetails(t, staff.EventAuthorizationDenied, manager.StaffID)["operation"])
		assert.Equal(t, 0, countEvents(t, c.event, manager.StaffID))
		assert.Equal(t, 0, countIdempotencyRows(t, requestID))
	})
}

// Spec §8.3: an actor demoted after the session was created is denied inside
// the transaction, and the denial is committed.
func TestEveryCommandDeniedAfterDemotion(t *testing.T) {
	forEachCommand(t, func(t *testing.T, c cmdCase, q *sqlc.Queries, s *staff.Slices) {
		manager, managerID := seedStaff(t, q, managerPIN, auth.RoleManager)
		run := c.setup(t, q, s)
		_, err := staffTestDB.Exec(`DELETE FROM staff_operational_roles WHERE staff_identity_id = $1`, managerID)
		require.NoError(t, err)

		requestID := uuid.New()
		err = run(manager, requestID, managerPIN)
		require.Error(t, err)
		assert.True(t, errors.Is(err, command.ErrForbidden), "got %v", err)
		assert.Equal(t, 1, countEvents(t, staff.EventAuthorizationDenied, manager.StaffID))
		assert.Equal(t, c.op, lastEventDetails(t, staff.EventAuthorizationDenied, manager.StaffID)["operation"])
		assert.Equal(t, 0, countEvents(t, c.event, manager.StaffID))
		assert.Equal(t, 0, countIdempotencyRows(t, requestID))
	})
}

// Spec §8.4: an actor disabled after the session was created is denied, and
// the denial is committed.
func TestEveryCommandDeniedWhenActorDisabled(t *testing.T) {
	forEachCommand(t, func(t *testing.T, c cmdCase, q *sqlc.Queries, s *staff.Slices) {
		manager, managerID := seedStaff(t, q, managerPIN, auth.RoleManager)
		run := c.setup(t, q, s)
		_, err := staffTestDB.Exec(`UPDATE staff_identities SET enabled = false WHERE id = $1`, managerID)
		require.NoError(t, err)

		requestID := uuid.New()
		err = run(manager, requestID, managerPIN)
		require.Error(t, err)
		assert.True(t, errors.Is(err, command.ErrForbidden), "got %v", err)
		assert.Equal(t, 1, countEvents(t, staff.EventAuthorizationDenied, manager.StaffID))
		assert.Equal(t, 0, countEvents(t, c.event, manager.StaffID))
		assert.Equal(t, 0, countIdempotencyRows(t, requestID))
	})
}

// Spec §8.5: an exact replay returns the stored result and writes no second
// event. For set_enabled the replay would otherwise fail on the stale
// expected_enabled, so this pins the replay-before-body ordering.
func TestEveryCommandExactReplayWritesNoSecondEvent(t *testing.T) {
	forEachCommand(t, func(t *testing.T, c cmdCase, q *sqlc.Queries, s *staff.Slices) {
		manager, _ := seedStaff(t, q, managerPIN, auth.RoleManager)
		run := c.setup(t, q, s)
		requestID := uuid.New()

		require.NoError(t, run(manager, requestID, managerPIN))
		require.NoError(t, run(manager, requestID, managerPIN))
		assert.Equal(t, 1, countEvents(t, c.event, manager.StaffID))
		assert.Equal(t, 1, countIdempotencyRows(t, requestID))
	})
}

func storedRequestHash(t *testing.T, requestID uuid.UUID) string {
	t.Helper()
	var hash string
	require.NoError(t, staffTestDB.QueryRow(
		`SELECT request_hash FROM idempotency_keys WHERE key = $1`, requestID).Scan(&hash))
	return hash
}

// Spec §8.7: the stored request hash is the hash of the credential-free
// fingerprint, so it differs from a hash that includes the PINs. The expected
// structs mirror the production fingerprints' field order and tags.
func TestStoredRequestHashIsCredentialFree(t *testing.T) {
	q := sqlc.New(staffTestDB)
	s := staff.NewSlices(staffTestDB, q)
	manager, _ := seedStaff(t, q, managerPIN, auth.RoleManager)

	t.Run("create", func(t *testing.T) {
		code := uniqueCode("HA")
		req := createReq(code, auth.RoleBarista)
		_, _, err := s.Create.Handle(context.Background(), manager, req)
		require.NoError(t, err)

		type fingerprint struct {
			DisplayName string   `json:"display_name"`
			LoginCode   string   `json:"login_code"`
			Roles       []string `json:"roles"`
			Enabled     bool     `json:"enabled"`
		}
		want, err := command.FingerprintHash(fingerprint{"Pha Chế", code, []string{auth.RoleBarista}, true})
		require.NoError(t, err)
		withPins, err := command.FingerprintHash(struct {
			fingerprint
			Pin        string `json:"pin"`
			ManagerPin string `json:"manager_pin"`
		}{fingerprint{"Pha Chế", code, []string{auth.RoleBarista}, true}, newStaffPIN, managerPIN})
		require.NoError(t, err)

		got := storedRequestHash(t, req.RequestID)
		assert.Equal(t, want, got)
		assert.NotEqual(t, withPins, got)
	})

	t.Run("reset_pin", func(t *testing.T) {
		_, targetID := seedStaff(t, q, "1234", auth.RoleBarista)
		req := resetReq(resetTargetPIN)
		_, _, err := s.ResetPin.Handle(context.Background(), manager, targetID, req)
		require.NoError(t, err)

		want, err := command.FingerprintHash(struct {
			TargetID uuid.UUID `json:"target_id"`
		}{targetID})
		require.NoError(t, err)
		withPins, err := command.FingerprintHash(struct {
			TargetID   uuid.UUID `json:"target_id"`
			Pin        string    `json:"pin"`
			ManagerPin string    `json:"manager_pin"`
		}{targetID, resetTargetPIN, managerPIN})
		require.NoError(t, err)

		got := storedRequestHash(t, req.RequestID)
		assert.Equal(t, want, got)
		assert.NotEqual(t, withPins, got)
	})
}
