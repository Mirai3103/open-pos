//go:build integration

package command_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/changes"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/period"
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	probeDenialEvent = "probe.authorization_denied"
	probeEvent       = "PROBE_DONE"
	capAdminister    = "tables.administer"
	testManagerPIN   = "4826"
)

var errProbeWrongPIN = errors.New("probe wrong pin")

// strictPolicy mirrors how the Tables and Catalog slices audit denials.
var strictPolicy = command.Policy{
	DenialEventType:      probeDenialEvent,
	LogScope:             "probe",
	Attribution:          command.AttributeActorIfConfirmed,
	OnDenialAuditFailure: command.ReturnAuditError,
}

// lenientPolicy mirrors how the Sales, Shift, and Preparation slices audit
// denials.
var lenientPolicy = command.Policy{
	DenialEventType:  probeDenialEvent,
	LogScope:         "probe",
	AuditReadDenials: true,
	SecurityDenials:  []error{errProbeWrongPIN},
}

type probeResult struct {
	Value string `json:"value"`
}

type identity struct {
	command.Actor
	LoginCode string
}

func newRunner(t *testing.T, policy command.Policy) (*command.Runner, *sqlc.Queries) {
	t.Helper()
	require.NotNil(t, commandTestDB)
	q := sqlc.New(commandTestDB)
	return command.NewRunner(commandTestDB, q, policy), q
}

// newIdentity creates an enabled identity with a live session. Identities are
// never deleted between runs, so login codes carry enough entropy not to
// collide with earlier runs.
func newIdentity(t *testing.T, q *sqlc.Queries, roles ...string) identity {
	t.Helper()
	ctx := context.Background()

	pinHash, err := auth.HashPin(testManagerPIN)
	require.NoError(t, err)
	loginCode := "C" + strings.ToUpper(strings.ReplaceAll(uuid.NewString(), "-", "")[:20])
	row, err := q.CreateStaffIdentity(ctx, sqlc.CreateStaffIdentityParams{
		DisplayName: "Command Test " + loginCode,
		Btrim:       loginCode,
		PinHash:     pinHash,
		Enabled:     true,
	})
	require.NoError(t, err)
	for _, role := range roles {
		require.NoError(t, q.AddStaffRole(ctx, sqlc.AddStaffRoleParams{StaffIdentityID: row.ID, Role: role}))
	}
	session, err := q.CreateStaffSession(ctx, sqlc.CreateStaffSessionParams{
		TokenHash:           "tok_" + uuid.NewString(),
		StaffIdentityID:     row.ID,
		State:               auth.SessionStateActive,
		LastHumanActivityAt: time.Now(),
		ExpiresAt:           time.Now().Add(8 * time.Hour),
	})
	require.NoError(t, err)
	return identity{Actor: command.Actor{StaffID: row.ID, SessionID: session.ID}, LoginCode: loginCode}
}

// newOperation returns an operation name unique to one test, so audit rows
// can be found by it. idempotency_keys.action is VARCHAR(50).
func newOperation() string {
	return "probe." + uuid.NewString()[:8]
}

type auditRow struct {
	EventType string
	ActorID   uuid.NullUUID
	SessionID uuid.NullUUID
	Reason    string
}

func auditRows(t *testing.T, operation string) []auditRow {
	t.Helper()
	rows, err := commandTestDB.Query(`
		SELECT event_type, actor_id, session_id, coalesce(details->>'reason', '')
		FROM audit_events
		WHERE details->>'operation' = $1 OR details->>'probe_operation' = $1
		ORDER BY occurred_at, id`, operation)
	require.NoError(t, err)
	defer rows.Close()
	var out []auditRow
	for rows.Next() {
		var r auditRow
		require.NoError(t, rows.Scan(&r.EventType, &r.ActorID, &r.SessionID, &r.Reason))
		out = append(out, r)
	}
	require.NoError(t, rows.Err())
	return out
}

func mustNotRun[T any](t *testing.T) func(command.MutationContext) (int, T, command.AuditRecord, error) {
	return func(command.MutationContext) (int, T, command.AuditRecord, error) {
		t.Error("mutation body must not run")
		var zero T
		return 0, zero, command.AuditRecord{}, nil
	}
}

func okBody(value string) func(command.MutationContext) (int, probeResult, command.AuditRecord, error) {
	return func(command.MutationContext) (int, probeResult, command.AuditRecord, error) {
		return 201, probeResult{Value: value}, command.AuditRecord{}, nil
	}
}

func TestMutationDenialAttributionFollowsPolicy(t *testing.T) {
	ctx := context.Background()

	for _, tc := range []struct {
		name      string
		policy    command.Policy
		wantActor bool
	}{
		{"attribute only when confirmed", strictPolicy, false},
		{"attribute always", lenientPolicy, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runner, q := newRunner(t, tc.policy)
			manager := newIdentity(t, q, auth.RoleManager)
			unknownSession := command.Actor{StaffID: manager.StaffID, SessionID: uuid.New()}
			op := newOperation()

			_, _, err := command.ExecuteMutation(ctx, runner, unknownSession, command.MutationSpec{
				RequestID: uuid.New(), Operation: op, Fingerprint: op, Required: []string{capAdminister},
			}, mustNotRun[probeResult](t))
			require.ErrorIs(t, err, command.ErrUnauthorized)
			assert.EqualError(t, err, "unauthorized: session not found or identity mismatch")

			rows := auditRows(t, op)
			require.Len(t, rows, 1, "the denial evidence must be committed")
			assert.Equal(t, probeDenialEvent, rows[0].EventType)
			assert.Equal(t, tc.wantActor, rows[0].ActorID.Valid)
			assert.False(t, rows[0].SessionID.Valid, "an unknown session is never attributed")
		})
	}

	t.Run("capability denial names actor and session", func(t *testing.T) {
		runner, q := newRunner(t, strictPolicy)
		barista := newIdentity(t, q, auth.RoleBarista)
		op := newOperation()

		_, _, err := command.ExecuteMutation(ctx, runner, barista.Actor, command.MutationSpec{
			RequestID: uuid.New(), Operation: op, Fingerprint: op, Required: []string{capAdminister},
		}, mustNotRun[probeResult](t))
		require.ErrorIs(t, err, command.ErrForbidden)

		rows := auditRows(t, op)
		require.Len(t, rows, 1)
		assert.Equal(t, uuid.NullUUID{UUID: barista.StaffID, Valid: true}, rows[0].ActorID)
		assert.Equal(t, uuid.NullUUID{UUID: barista.SessionID, Valid: true}, rows[0].SessionID)
		assert.Equal(t, `forbidden: missing capability "tables.administer"`, rows[0].Reason)
	})
}

func TestMutationDenialAuditFailureFollowsPolicy(t *testing.T) {
	ctx := context.Background()
	// An identity that does not exist fails the audit row's actor foreign key
	// whenever the policy attributes the actor unconditionally.
	ghost := command.Actor{StaffID: uuid.New(), SessionID: uuid.New()}
	spec := func(op string) command.MutationSpec {
		return command.MutationSpec{RequestID: uuid.New(), Operation: op, Fingerprint: op}
	}

	t.Run("return the denial", func(t *testing.T) {
		runner, _ := newRunner(t, lenientPolicy)
		op := newOperation()
		_, _, err := command.ExecuteMutation(ctx, runner, ghost, spec(op), mustNotRun[probeResult](t))
		require.ErrorIs(t, err, command.ErrUnauthorized)
		assert.Empty(t, auditRows(t, op))
	})

	t.Run("return the audit error", func(t *testing.T) {
		policy := strictPolicy
		policy.Attribution = command.AttributeActorAlways
		runner, _ := newRunner(t, policy)
		op := newOperation()
		_, _, err := command.ExecuteMutation(ctx, runner, ghost, spec(op), mustNotRun[probeResult](t))
		require.ErrorContains(t, err, "insert denial audit event")
		assert.NotErrorIs(t, err, command.ErrUnauthorized)
		assert.Empty(t, auditRows(t, op))
	})
}

func TestReadDenialAuditFollowsPolicy(t *testing.T) {
	ctx := context.Background()

	for _, tc := range []struct {
		name     string
		policy   command.Policy
		wantRows int
	}{
		{"audited", lenientPolicy, 1},
		{"not audited", strictPolicy, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runner, q := newRunner(t, tc.policy)
			barista := newIdentity(t, q, auth.RoleBarista)
			op := newOperation()

			_, err := command.ExecuteRead(ctx, runner, barista.Actor,
				command.ReadSpec{Operation: op, Required: []string{capAdminister}},
				func(command.ReadContext) (int, error) {
					t.Fatal("read body must not run")
					return 0, nil
				})
			require.ErrorIs(t, err, command.ErrForbidden)
			rows := auditRows(t, op)
			require.Len(t, rows, tc.wantRows)
			if tc.wantRows > 0 {
				assert.Equal(t, probeDenialEvent, rows[0].EventType)
				assert.Equal(t, barista.SessionID, rows[0].SessionID.UUID)
			}
		})
	}

	t.Run("body sees current capabilities", func(t *testing.T) {
		runner, q := newRunner(t, strictPolicy)
		cashier := newIdentity(t, q, auth.RoleCashier)
		caps, err := command.ExecuteRead(ctx, runner, cashier.Actor,
			command.ReadSpec{Required: []string{"sales.operate"}},
			func(rc command.ReadContext) ([]string, error) {
				assert.Equal(t, cashier.Actor, rc.Actor)
				return rc.Capabilities, nil
			})
		require.NoError(t, err)
		assert.Equal(t, auth.DeriveCapabilities([]string{auth.RoleCashier}), caps)
	})
}

func TestReadBodyDenialIsAuditedOnce(t *testing.T) {
	ctx := context.Background()

	for _, tc := range []struct {
		name     string
		policy   command.Policy
		denial   error
		wantRows int
	}{
		{"bare forbidden", lenientPolicy, command.ErrForbidden, 1},
		{"wrapped unauthorized", lenientPolicy, fmt.Errorf("%w: not the owner", command.ErrUnauthorized), 1},
		{"slice security denial", lenientPolicy, errProbeWrongPIN, 1},
		{"policy does not audit reads", strictPolicy, command.ErrForbidden, 0},
		{"ordinary error", lenientPolicy, errors.New("boom"), 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runner, q := newRunner(t, tc.policy)
			cashier := newIdentity(t, q, auth.RoleCashier)
			op := newOperation()

			got, err := command.ExecuteRead(ctx, runner, cashier.Actor, command.ReadSpec{Operation: op},
				func(command.ReadContext) (string, error) { return "partial", tc.denial })
			require.Equal(t, tc.denial, err, "the body's own error is returned unchanged")
			assert.Empty(t, got, "a denied read returns no data")

			rows := auditRows(t, op)
			require.Len(t, rows, tc.wantRows)
			if tc.wantRows > 0 {
				assert.Equal(t, auditRow{
					EventType: probeDenialEvent,
					ActorID:   uuid.NullUUID{UUID: cashier.StaffID, Valid: true},
					SessionID: uuid.NullUUID{UUID: cashier.SessionID, Valid: true},
					Reason:    tc.denial.Error(),
				}, rows[0])
			}
		})
	}

	t.Run("a reload denial never reaches the body", func(t *testing.T) {
		runner, q := newRunner(t, lenientPolicy)
		cashier := newIdentity(t, q, auth.RoleCashier)
		op := newOperation()
		_, err := command.ExecuteRead(ctx, runner,
			command.Actor{StaffID: cashier.StaffID, SessionID: uuid.New()}, command.ReadSpec{Operation: op},
			func(command.ReadContext) (int, error) {
				t.Error("read body must not run")
				return 0, command.ErrForbidden
			})
		require.ErrorIs(t, err, command.ErrUnauthorized)
		assert.Len(t, auditRows(t, op), 1)
	})
}

// TestPeriodReadAuthorizesBeforeParsing is the one place the ordering of
// ADR-097 is decided: authority, capability, then the period, then the body.
func TestPeriodReadAuthorizesBeforeParsing(t *testing.T) {
	ctx := context.Background()
	runner, q := newRunner(t, lenientPolicy)
	valid := period.Raw{From: "2026-12-01T00:00:00Z", To: "2026-12-02T00:00:00Z", TZOffsetMinutes: "420"}
	malformed := period.Raw{From: "nope", To: "nope"}
	reversed := period.Raw{From: valid.To, To: valid.From}

	read := func(actor command.Actor, op string, raw period.Raw) (ran bool, err error) {
		_, err = period.ExecuteRead(ctx, runner, actor,
			command.ReadSpec{Operation: op, Required: []string{capAdminister}}, raw,
			func(rc command.ReadContext, p period.Period) (int, error) {
				ran = true
				assert.NotNil(t, rc.Queries)
				assert.Equal(t, 24*time.Hour, p.To.Sub(p.From))
				assert.Equal(t, 420, p.TZOffsetMinutes)
				return 1, nil
			})
		return ran, err
	}

	manager := newIdentity(t, q, auth.RoleManager)
	barista := newIdentity(t, q, auth.RoleBarista)
	unknownSession := command.Actor{StaffID: manager.StaffID, SessionID: uuid.New()}

	for _, tc := range []struct {
		name     string
		actor    command.Actor
		raw      period.Raw
		wantErr  error
		wantRows int
	}{
		{"no session, malformed", unknownSession, malformed, command.ErrUnauthorized, 1},
		{"no capability, malformed", barista.Actor, malformed, command.ErrForbidden, 1},
		{"no capability, out of bounds", barista.Actor, reversed, command.ErrForbidden, 1},
		{"no capability, valid", barista.Actor, valid, command.ErrForbidden, 1},
		{"authorized, malformed", manager.Actor, malformed, period.ErrInvalid, 0},
		{"authorized, out of bounds", manager.Actor, reversed, period.ErrInvalid, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			op := newOperation()
			ran, err := read(tc.actor, op, tc.raw)
			require.ErrorIs(t, err, tc.wantErr)
			assert.False(t, ran, "the body must not run")
			assert.Len(t, auditRows(t, op), tc.wantRows)
		})
	}

	t.Run("authorized, valid", func(t *testing.T) {
		op := newOperation()
		ran, err := read(manager.Actor, op, valid)
		require.NoError(t, err)
		assert.True(t, ran)
		assert.Empty(t, auditRows(t, op))
	})
}

func TestMutationGate(t *testing.T) {
	ctx := context.Background()
	runner, q := newRunner(t, lenientPolicy)
	manager := newIdentity(t, q, auth.RoleManager)

	t.Run("security denial is recorded and committed", func(t *testing.T) {
		op := newOperation()
		_, _, err := command.ExecuteMutation(ctx, runner, manager.Actor, command.MutationSpec{
			RequestID: uuid.New(), Operation: op, Fingerprint: op,
			Gate: func(context.Context, command.GateContext) error {
				return fmt.Errorf("%w: pin rejected", errProbeWrongPIN)
			},
		}, mustNotRun[probeResult](t))
		require.ErrorIs(t, err, errProbeWrongPIN)
		rows := auditRows(t, op)
		require.Len(t, rows, 1)
		assert.Equal(t, "probe wrong pin: pin rejected", rows[0].Reason)
	})

	t.Run("other errors abort without evidence", func(t *testing.T) {
		op := newOperation()
		boom := errors.New("lock staff identity: boom")
		_, _, err := command.ExecuteMutation(ctx, runner, manager.Actor, command.MutationSpec{
			RequestID: uuid.New(), Operation: op, Fingerprint: op,
			Gate: func(context.Context, command.GateContext) error { return boom },
		}, mustNotRun[probeResult](t))
		require.ErrorIs(t, err, boom)
		assert.Empty(t, auditRows(t, op))
	})

	t.Run("gate sees the reloaded authority", func(t *testing.T) {
		op := newOperation()
		_, _, err := command.ExecuteMutation(ctx, runner, manager.Actor, command.MutationSpec{
			RequestID: uuid.New(), Operation: op, Fingerprint: op, Required: []string{capAdminister},
			Gate: func(_ context.Context, gc command.GateContext) error {
				assert.NotNil(t, gc.Queries)
				assert.Equal(t, manager.Actor, gc.Actor)
				assert.Equal(t, manager.StaffID, gc.Authority.StaffIdentityID)
				assert.Equal(t, manager.LoginCode, gc.Authority.LoginCode)
				assert.Contains(t, gc.Capabilities, capAdminister)
				assert.Equal(t, []string{capAdminister}, gc.Required)
				return nil
			},
		}, okBody("gated"))
		require.NoError(t, err)
	})

	t.Run("a failing gate denies an exact replay", func(t *testing.T) {
		op := newOperation()
		spec := command.MutationSpec{RequestID: uuid.New(), Operation: op, Fingerprint: op}
		_, _, err := command.ExecuteMutation(ctx, runner, manager.Actor, spec, okBody("first"))
		require.NoError(t, err)

		spec.Gate = func(context.Context, command.GateContext) error {
			return fmt.Errorf("%w: rotated", errProbeWrongPIN)
		}
		_, _, err = command.ExecuteMutation(ctx, runner, manager.Actor, spec, mustNotRun[probeResult](t))
		require.ErrorIs(t, err, errProbeWrongPIN)
	})
}

// auditDetails returns the raw details of every audit row recorded for one
// operation, with the operation name itself removed so a random hex run in it
// cannot be mistaken for leaked content.
func auditDetails(t *testing.T, operation string) []string {
	t.Helper()
	rows, err := commandTestDB.Query(`
		SELECT details::text FROM audit_events
		WHERE details->>'operation' = $1 OR details->>'probe_operation' = $1`, operation)
	require.NoError(t, err)
	defer rows.Close()
	var out []string
	for rows.Next() {
		var details string
		require.NoError(t, rows.Scan(&details))
		out = append(out, strings.ReplaceAll(details, operation, ""))
	}
	require.NoError(t, rows.Err())
	return out
}

func TestManagerPINGate(t *testing.T) {
	ctx := context.Background()
	runner, q := newRunner(t, strictPolicy)

	gatedSpec := func(op, pin string) command.MutationSpec {
		return command.MutationSpec{
			RequestID: uuid.New(), Operation: op, Fingerprint: op,
			Gate: command.ManagerPINGate(pin, capAdminister),
		}
	}

	t.Run("right PIN runs the body", func(t *testing.T) {
		manager := newIdentity(t, q, auth.RoleManager)
		op := newOperation()
		status, res, err := command.ExecuteMutation(ctx, runner, manager.Actor,
			gatedSpec(op, testManagerPIN), okBody("ran"))
		require.NoError(t, err)
		assert.Equal(t, 201, status)
		assert.Equal(t, "ran", res.Value)
		for _, row := range auditRows(t, op) {
			assert.NotEqual(t, probeDenialEvent, row.EventType, "no denial row on success")
		}
	})

	t.Run("wrong PIN is a recorded denial without the PIN", func(t *testing.T) {
		manager := newIdentity(t, q, auth.RoleManager)
		op := newOperation()
		_, _, err := command.ExecuteMutation(ctx, runner, manager.Actor,
			gatedSpec(op, "0000"), mustNotRun[probeResult](t))
		require.ErrorIs(t, err, command.ErrInvalidManagerPIN)
		assert.NotContains(t, err.Error(), "0000")
		assert.NotContains(t, err.Error(), testManagerPIN)

		rows := auditRows(t, op)
		require.Len(t, rows, 1)
		assert.Equal(t, probeDenialEvent, rows[0].EventType)
		assert.Equal(t, "invalid manager pin: pin rejected", rows[0].Reason)
		for _, details := range auditDetails(t, op) {
			assert.NotContains(t, details, "0000")
			assert.NotContains(t, details, testManagerPIN)
		}
	})

	t.Run("non-manager with the capability is denied", func(t *testing.T) {
		// The role mix is irrelevant to the pipeline here (Required is nil);
		// the gate itself must insist on the Manager role.
		barista := newIdentity(t, q, auth.RoleBarista)
		op := newOperation()
		spec := gatedSpec(op, testManagerPIN)
		spec.Required = nil
		_, _, err := command.ExecuteMutation(ctx, runner, barista.Actor, spec, mustNotRun[probeResult](t))
		require.ErrorIs(t, err, command.ErrForbidden)
		assert.NotErrorIs(t, err, command.ErrInvalidManagerPIN)

		rows := auditRows(t, op)
		require.Len(t, rows, 1)
		assert.Contains(t, rows[0].Reason, "manager role required")
	})

	t.Run("disabled identity is denied", func(t *testing.T) {
		manager := newIdentity(t, q, auth.RoleManager)
		_, err := commandTestDB.Exec(`UPDATE staff_identities SET enabled = false WHERE id = $1`, manager.StaffID)
		require.NoError(t, err)
		op := newOperation()
		_, _, err = command.ExecuteMutation(ctx, runner, manager.Actor,
			gatedSpec(op, testManagerPIN), mustNotRun[probeResult](t))
		require.ErrorIs(t, err, command.ErrForbidden)
	})

	t.Run("rotated PIN denies an exact replay", func(t *testing.T) {
		manager := newIdentity(t, q, auth.RoleManager)
		op := newOperation()
		spec := gatedSpec(op, testManagerPIN)
		_, _, err := command.ExecuteMutation(ctx, runner, manager.Actor, spec, okBody("first"))
		require.NoError(t, err)

		rotated, err := auth.HashPin("9999")
		require.NoError(t, err)
		_, err = commandTestDB.Exec(`UPDATE staff_identities SET pin_hash = $1 WHERE id = $2`, rotated, manager.StaffID)
		require.NoError(t, err)

		_, _, err = command.ExecuteMutation(ctx, runner, manager.Actor, spec, mustNotRun[probeResult](t))
		require.ErrorIs(t, err, command.ErrInvalidManagerPIN)
	})

	t.Run("identity and role rows stay locked", func(t *testing.T) {
		manager := newIdentity(t, q, auth.RoleManager)
		op := newOperation()
		lockUnavailable := func(query string) {
			t.Helper()
			var one uuid.UUID
			err := commandTestDB.QueryRow(query, manager.StaffID).Scan(&one)
			require.Error(t, err, "the mutation transaction must hold this lock")
			var pgErr *pgconn.PgError
			require.ErrorAs(t, err, &pgErr)
			assert.Equal(t, "55P03", pgErr.Code)
		}
		_, _, err := command.ExecuteMutation(ctx, runner, manager.Actor, gatedSpec(op, testManagerPIN),
			func(command.MutationContext) (int, probeResult, command.AuditRecord, error) {
				lockUnavailable(`SELECT id FROM staff_identities WHERE id = $1 FOR UPDATE NOWAIT`)
				lockUnavailable(`SELECT staff_identity_id FROM staff_operational_roles WHERE staff_identity_id = $1 FOR UPDATE NOWAIT`)
				return 200, probeResult{Value: "locked"}, command.AuditRecord{}, nil
			})
		require.NoError(t, err)
	})
}

func TestMutationApproval(t *testing.T) {
	ctx := context.Background()
	errUnavailable := errors.New("manager approval unavailable")
	policy := lenientPolicy
	policy.ApprovalDenied = errUnavailable
	runner, q := newRunner(t, policy)
	cashier := newIdentity(t, q, auth.RoleCashier)
	approver := newIdentity(t, q, auth.RoleManager)

	t.Run("rejected approval maps to the policy sentinel", func(t *testing.T) {
		op := newOperation()
		_, _, err := command.ExecuteMutation(ctx, runner, cashier.Actor, command.MutationSpec{
			RequestID: uuid.New(), Operation: op, Fingerprint: op,
			Approval: &command.Approval{
				ApproverLoginCode: approver.LoginCode, ManagerPIN: "0000", RequiredCapability: capAdminister,
			},
		}, mustNotRun[probeResult](t))
		require.ErrorIs(t, err, errUnavailable)
		assert.NotErrorIs(t, err, auth.ErrManagerApprovalDenied, "only the slice's sentinel is mapped")
		assert.EqualError(t, err, "manager approval unavailable: manager approval denied: "+auth.ApprovalDenialInvalidPin)

		rows := auditRows(t, op)
		require.Len(t, rows, 1)
		assert.Equal(t, cashier.StaffID, rows[0].ActorID.UUID, "the initiator, not the approver, is attributed")
	})

	t.Run("default sentinel is ErrForbidden", func(t *testing.T) {
		runner, _ := newRunner(t, lenientPolicy)
		op := newOperation()
		_, _, err := command.ExecuteMutation(ctx, runner, cashier.Actor, command.MutationSpec{
			RequestID: uuid.New(), Operation: op, Fingerprint: op,
			Approval: &command.Approval{ApproverLoginCode: approver.LoginCode, ManagerPIN: "0000"},
		}, mustNotRun[probeResult](t))
		require.ErrorIs(t, err, command.ErrForbidden)
	})

	t.Run("approved body receives the approver", func(t *testing.T) {
		op := newOperation()
		_, res, err := command.ExecuteMutation(ctx, runner, cashier.Actor, command.MutationSpec{
			RequestID: uuid.New(), Operation: op, Fingerprint: op,
			Approval: &command.Approval{
				ApproverLoginCode: strings.ToLower(approver.LoginCode), ManagerPIN: testManagerPIN,
				RequiredCapability: capAdminister,
			},
		}, func(mc command.MutationContext) (int, probeResult, command.AuditRecord, error) {
			require.NotNil(t, mc.Approver)
			return 200, probeResult{Value: mc.Approver.ID.String()}, command.AuditRecord{}, nil
		})
		require.NoError(t, err)
		assert.Equal(t, approver.StaffID.String(), res.Value)
	})
}

func TestMutationBodyContextAndAudit(t *testing.T) {
	ctx := context.Background()
	runner, q := newRunner(t, strictPolicy)
	manager := newIdentity(t, q, auth.RoleManager)
	op := newOperation()

	code, res, err := command.ExecuteMutation(ctx, runner, manager.Actor, command.MutationSpec{
		RequestID: uuid.New(), Operation: op, Fingerprint: op,
	}, func(mc command.MutationContext) (int, probeResult, command.AuditRecord, error) {
		assert.Equal(t, manager.Actor, mc.Actor)
		assert.Nil(t, mc.Approver)
		// The transaction is usable for statements outside the generated
		// queries, such as savepoints.
		if _, err := mc.Tx.ExecContext(ctx, "SAVEPOINT probe_unit"); err != nil {
			return 0, probeResult{}, command.AuditRecord{}, err
		}
		if _, err := mc.Tx.ExecContext(ctx, "RELEASE SAVEPOINT probe_unit"); err != nil {
			return 0, probeResult{}, command.AuditRecord{}, err
		}
		return 201, probeResult{Value: "done"}, command.AuditRecord{
			EventType: probeEvent,
			Details:   map[string]string{"probe_operation": op},
		}, nil
	})
	require.NoError(t, err)
	assert.Equal(t, 201, code)
	assert.Equal(t, "done", res.Value)

	rows := auditRows(t, op)
	require.Len(t, rows, 1)
	assert.Equal(t, probeEvent, rows[0].EventType)
	assert.Equal(t, uuid.NullUUID{UUID: manager.StaffID, Valid: true}, rows[0].ActorID)
	assert.Equal(t, uuid.NullUUID{UUID: manager.SessionID, Valid: true}, rows[0].SessionID)
}

func TestMutationIdempotency(t *testing.T) {
	ctx := context.Background()
	runner, q := newRunner(t, strictPolicy)
	manager := newIdentity(t, q, auth.RoleManager)

	t.Run("replay returns the stored result once", func(t *testing.T) {
		op := newOperation()
		spec := command.MutationSpec{RequestID: uuid.New(), Operation: op, Fingerprint: op}
		var runs atomic.Int32
		body := func(command.MutationContext) (int, probeResult, command.AuditRecord, error) {
			runs.Add(1)
			return 201, probeResult{Value: "first"}, command.AuditRecord{}, nil
		}

		var wg sync.WaitGroup
		for range 4 {
			wg.Go(func() {
				code, res, err := command.ExecuteMutation(ctx, runner, manager.Actor, spec, body)
				assert.NoError(t, err)
				assert.Equal(t, 201, code)
				assert.Equal(t, "first", res.Value)
			})
		}
		wg.Wait()
		assert.Equal(t, int32(1), runs.Load())
	})

	t.Run("reuse for a different change conflicts", func(t *testing.T) {
		op := newOperation()
		requestID := uuid.New()
		_, _, err := command.ExecuteMutation(ctx, runner, manager.Actor, command.MutationSpec{
			RequestID: requestID, Operation: op, Fingerprint: "a",
		}, okBody("a"))
		require.NoError(t, err)

		_, _, err = command.ExecuteMutation(ctx, runner, manager.Actor, command.MutationSpec{
			RequestID: requestID, Operation: op, Fingerprint: "b",
		}, mustNotRun[probeResult](t))
		require.ErrorIs(t, err, command.ErrRequestConflict)
		assert.EqualError(t, err, "request conflict: request_id reused for a different change")
	})

	t.Run("corrupted stored result", func(t *testing.T) {
		op := newOperation()
		spec := command.MutationSpec{RequestID: uuid.New(), Operation: op, Fingerprint: op}
		_, _, err := command.ExecuteMutation(ctx, runner, manager.Actor, spec, okBody("x"))
		require.NoError(t, err)
		_, err = commandTestDB.Exec(`UPDATE idempotency_keys SET response_body = '"not an object"' WHERE actor_id = $1 AND key = $2`,
			manager.StaffID, spec.RequestID)
		require.NoError(t, err)

		_, _, err = command.ExecuteMutation(ctx, runner, manager.Actor, spec, mustNotRun[probeResult](t))
		require.ErrorIs(t, err, command.ErrInvalidStoredResult)
	})
}

// memoryStore is an IdempotencyStore outside the database, proving the
// pipeline depends only on the interface.
type memoryStore struct {
	mu   sync.Mutex
	recs map[[2]uuid.UUID]command.StoredRequest
}

func (s *memoryStore) Find(_ context.Context, _ *sqlc.Queries, actorID, requestID uuid.UUID) (command.StoredRequest, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.recs[[2]uuid.UUID{actorID, requestID}]
	return rec, ok, nil
}

func (s *memoryStore) Claim(_ context.Context, _ *sqlc.Queries, actorID, requestID uuid.UUID,
	operation, requestHash string,
) (command.StoredRequest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := [2]uuid.UUID{actorID, requestID}
	if rec, ok := s.recs[key]; ok {
		return rec, nil
	}
	rec := command.StoredRequest{Operation: operation, RequestHash: requestHash, ResponseBody: json.RawMessage("null")}
	s.recs[key] = rec
	return rec, nil
}

func (s *memoryStore) Complete(_ context.Context, _ *sqlc.Queries, actorID, requestID uuid.UUID,
	responseCode int, responseBody []byte,
) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := [2]uuid.UUID{actorID, requestID}
	rec := s.recs[key]
	rec.ResponseCode, rec.ResponseBody = responseCode, responseBody
	s.recs[key] = rec
	return nil
}

func (s *memoryStore) DescribeConflict(stored command.StoredRequest, _, requestHash string) string {
	return fmt.Sprintf("operation %q hash mismatch (stored: %s, current: %s)", stored.Operation, stored.RequestHash, requestHash)
}

func TestMutationUsesPolicyIdempotencyStore(t *testing.T) {
	ctx := context.Background()
	store := &memoryStore{recs: map[[2]uuid.UUID]command.StoredRequest{}}
	policy := strictPolicy
	policy.Idempotency = store
	runner, q := newRunner(t, policy)
	manager := newIdentity(t, q, auth.RoleManager)
	op := newOperation()
	requestID := uuid.New()

	code, _, err := command.ExecuteMutation(ctx, runner, manager.Actor, command.MutationSpec{
		RequestID: requestID, Operation: op, Fingerprint: "a",
	}, okBody("stored"))
	require.NoError(t, err)
	assert.Equal(t, 201, code)

	var inTable int
	require.NoError(t, commandTestDB.QueryRow(
		`SELECT count(*) FROM idempotency_keys WHERE actor_id = $1 AND key = $2`,
		manager.StaffID, requestID).Scan(&inTable))
	assert.Zero(t, inTable, "a custom store replaces idempotency_keys")

	code, res, err := command.ExecuteMutation(ctx, runner, manager.Actor, command.MutationSpec{
		RequestID: requestID, Operation: op, Fingerprint: "a",
	}, mustNotRun[probeResult](t))
	require.NoError(t, err)
	assert.Equal(t, 201, code)
	assert.Equal(t, "stored", res.Value)

	_, _, err = command.ExecuteMutation(ctx, runner, manager.Actor, command.MutationSpec{
		RequestID: requestID, Operation: op, Fingerprint: "b",
	}, mustNotRun[probeResult](t))
	require.ErrorIs(t, err, command.ErrRequestConflict)
	hashA, _ := command.FingerprintHash("a")
	hashB, _ := command.FingerprintHash("b")
	assert.EqualError(t, err, fmt.Sprintf("request conflict: operation %q hash mismatch (stored: %s, current: %s)", op, hashA, hashB))
}

func TestAdvisoryLockSerializesTransactions(t *testing.T) {
	ctx := context.Background()
	runner, q := newRunner(t, strictPolicy)
	key := command.IDToLockKey(uuid.New())

	first, err := commandTestDB.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer first.Rollback() //nolint:errcheck
	require.NoError(t, runner.AdvisoryLock(ctx, q.WithTx(first), key))

	second, err := commandTestDB.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer second.Rollback() //nolint:errcheck
	var acquired bool
	require.NoError(t, second.QueryRowContext(ctx, `SELECT pg_try_advisory_xact_lock($1)`, key).Scan(&acquired))
	assert.False(t, acquired, "the lock is held until the first transaction ends")

	require.NoError(t, first.Rollback())
	require.NoError(t, second.QueryRowContext(ctx, `SELECT pg_try_advisory_xact_lock($1)`, key).Scan(&acquired))
	assert.True(t, acquired)
}

// publishingRunner is a runner that publishes the tables topic on a new hub.
func publishingRunner(t *testing.T) (*command.Runner, *sqlc.Queries, *changes.Hub) {
	t.Helper()
	runner, q := newRunner(t, strictPolicy)
	hub := changes.NewHub()
	runner.SetChanges(hub, changes.TopicTables)
	return runner, q, hub
}

func changeCursor(hub *changes.Hub) string {
	return hub.Wait(context.Background(), "", time.Second).Cursor
}

func assertNothingPublished(t *testing.T, hub *changes.Hub, cursor string) {
	t.Helper()
	assert.Empty(t, hub.Wait(context.Background(), cursor, 50*time.Millisecond).Topics)
}

func TestMutationPublishesAfterCommit(t *testing.T) {
	ctx := context.Background()
	runner, q, hub := publishingRunner(t)
	manager := newIdentity(t, q, auth.RoleManager)
	name := "Signal " + uuid.NewString()[:8]
	cursor := changeCursor(hub)

	type seen struct {
		topics []changes.Topic
		rows   int
		err    error
	}
	woken := make(chan seen, 1)
	go func() {
		signal := hub.Wait(ctx, cursor, 5*time.Second)
		s := seen{topics: signal.Topics}
		// Outside the mutation transaction: only committed rows are visible.
		s.err = commandTestDB.QueryRow(`SELECT count(*) FROM tables WHERE name = $1`, name).Scan(&s.rows)
		woken <- s
	}()

	_, _, err := command.ExecuteMutation(ctx, runner, manager.Actor, command.MutationSpec{
		RequestID: uuid.New(), Operation: newOperation(), Fingerprint: name,
	}, func(mc command.MutationContext) (int, probeResult, command.AuditRecord, error) {
		_, err := mc.Queries.CreateTable(ctx, sqlc.CreateTableParams{
			Name: name, NormalizedName: strings.ToLower(name),
		})
		// Give a publish that ran too early the chance to be observed.
		time.Sleep(20 * time.Millisecond)
		return 201, probeResult{}, command.AuditRecord{}, err
	})
	require.NoError(t, err)

	got := <-woken
	require.NoError(t, got.err)
	assert.Equal(t, []changes.Topic{changes.TopicTables}, got.topics)
	assert.Equal(t, 1, got.rows, "a woken client must read the committed row")
}

func TestMutationDoesNotPublishWithoutCommit(t *testing.T) {
	ctx := context.Background()

	t.Run("replay", func(t *testing.T) {
		runner, q, hub := publishingRunner(t)
		manager := newIdentity(t, q, auth.RoleManager)
		op := newOperation()
		spec := command.MutationSpec{RequestID: uuid.New(), Operation: op, Fingerprint: op}
		_, _, err := command.ExecuteMutation(ctx, runner, manager.Actor, spec, okBody("first"))
		require.NoError(t, err)
		cursor := changeCursor(hub)

		_, result, err := command.ExecuteMutation(ctx, runner, manager.Actor, spec, mustNotRun[probeResult](t))

		require.NoError(t, err)
		assert.Equal(t, "first", result.Value)
		assertNothingPublished(t, hub, cursor)
	})

	t.Run("denied", func(t *testing.T) {
		runner, q, hub := publishingRunner(t)
		barista := newIdentity(t, q, auth.RoleBarista)
		op := newOperation()
		cursor := changeCursor(hub)

		_, _, err := command.ExecuteMutation(ctx, runner, barista.Actor, command.MutationSpec{
			RequestID: uuid.New(), Operation: op, Fingerprint: op, Required: []string{capAdminister},
		}, mustNotRun[probeResult](t))

		require.ErrorIs(t, err, command.ErrForbidden)
		assertNothingPublished(t, hub, cursor)
	})

	t.Run("body error", func(t *testing.T) {
		runner, q, hub := publishingRunner(t)
		manager := newIdentity(t, q, auth.RoleManager)
		op := newOperation()
		cursor := changeCursor(hub)
		bodyErr := errors.New("probe body failed")

		_, _, err := command.ExecuteMutation(ctx, runner, manager.Actor, command.MutationSpec{
			RequestID: uuid.New(), Operation: op, Fingerprint: op,
		}, func(command.MutationContext) (int, probeResult, command.AuditRecord, error) {
			return 0, probeResult{}, command.AuditRecord{}, bodyErr
		})

		require.ErrorIs(t, err, bodyErr)
		assertNothingPublished(t, hub, cursor)
	})
}

// Requests from the Internet carry PIN limiters in their context; both PIN
// gates must obey them, or a stolen session could guess a Manager's PIN.
func TestPINGates_ObeyContextLimiters(t *testing.T) {
	runner, q := newRunner(t, strictPolicy)
	for name, spec := range map[string]func(manager identity, pin string) command.MutationSpec{
		"own PIN": func(_ identity, pin string) command.MutationSpec {
			return command.MutationSpec{Gate: command.ManagerPINGate(pin, capAdminister)}
		},
		"approval": func(m identity, pin string) command.MutationSpec {
			return command.MutationSpec{Approval: &command.Approval{
				ApproverLoginCode: m.LoginCode, ManagerPIN: pin, RequiredCapability: capAdminister,
			}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			manager := newIdentity(t, q, auth.RoleManager)
			ctx := auth.WithPINLimiters(context.Background(), auth.NewRateLimiter(2, time.Hour))
			try := func(ctx context.Context, pin string) error {
				s := spec(manager, pin)
				op := newOperation()
				s.RequestID, s.Operation, s.Fingerprint = uuid.New(), op, op
				_, _, err := command.ExecuteMutation(ctx, runner, manager.Actor, s, okBody("ran"))
				return err
			}
			for range 2 {
				err := try(ctx, "0000")
				require.Error(t, err)
				require.NotErrorIs(t, err, response.ErrTooManyRequests)
			}
			require.ErrorIs(t, try(ctx, testManagerPIN), response.ErrTooManyRequests)
			require.NoError(t, try(context.Background(), testManagerPIN), "LAN requests are not limited")
		})
	}
}
