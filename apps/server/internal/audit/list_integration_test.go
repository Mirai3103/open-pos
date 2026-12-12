//go:build integration

package audit_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/audit"
	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Audit history fixtures. The list is a read over audit_events, so every test
// seeds rows with direct SQL to control occurred_at and the Service Session
// link exactly (the precedent internal/shift/history_integration_test.go set
// for a keyset walk that needs synthetic ties).

var (
	auditWindowFrom = time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	auditWindowTo   = time.Date(2026, 9, 2, 0, 0, 0, 0, time.UTC)
)

// auditFixture is one test's isolated state: staff with bearer tokens, an open
// Sales Shift for the Service Session fixtures, the wired slice, and the HTTP
// app both the handler and route tests exercise.
type auditFixture struct {
	db           *sql.DB
	slices       *audit.Slices
	app          *echo.Echo
	manager      command.Actor
	cashier      command.Actor
	barista      command.Actor
	managerToken string
	cashierToken string
	baristaToken string
	shiftID      uuid.UUID
}

func newAuditFixture(t *testing.T) *auditFixture {
	t.Helper()
	require.NotNil(t, auditTestDB, "TestMain binds the package pool")
	q := sqlc.New(auditTestDB)

	// The clone is shared by the package's tests, so each fixture starts from
	// an empty history. Staff identities stay: they carry no audit rows once
	// audit_events is truncated.
	_, err := auditTestDB.Exec(`
		TRUNCATE audit_events, session_merges, service_sessions, sales_shifts CASCADE`)
	require.NoError(t, err)

	manager, managerToken := newHTTPIdentity(t, q, auth.RoleManager, auth.WorkspaceManager)
	cashier, cashierToken := newHTTPIdentity(t, q, auth.RoleCashier, "")
	barista, baristaToken := newHTTPIdentity(t, q, auth.RoleBarista, "")

	var shiftID uuid.UUID
	require.NoError(t, auditTestDB.QueryRow(`
		INSERT INTO sales_shifts (state, opened_by_staff_identity_id,
		                          opening_float_vnd, opened_at)
		VALUES ('OPEN', $1, 100000, now())
		RETURNING id`, manager.StaffID).Scan(&shiftID))

	slices := audit.NewSlices(auditTestDB, q)
	app := echo.New()
	slices.RegisterRoutes(app.Group("/api/v1"), auth.NewMiddleware(q))

	return &auditFixture{
		db:           auditTestDB,
		slices:       slices,
		app:          app,
		manager:      manager,
		cashier:      cashier,
		barista:      barista,
		managerToken: managerToken,
		cashierToken: cashierToken,
		baristaToken: baristaToken,
		shiftID:      shiftID,
	}
}

// newHTTPIdentity creates an enabled identity with one role, an active session
// with a known bearer token, and the workspace the auth middleware reads its
// inactivity policy from.
func newHTTPIdentity(t *testing.T, q *sqlc.Queries, role, workspace string) (command.Actor, string) {
	t.Helper()
	ctx := context.Background()

	loginCode := "T" + strings.ReplaceAll(uuid.NewString(), "-", "")[:20]
	row, err := q.CreateStaffIdentity(ctx, sqlc.CreateStaffIdentityParams{
		DisplayName: "Audit " + loginCode,
		Btrim:       loginCode,
		PinHash:     "",
		Enabled:     true,
	})
	require.NoError(t, err)
	require.NoError(t, q.AddStaffRole(ctx, sqlc.AddStaffRoleParams{
		StaffIdentityID: row.ID,
		Role:            role,
	}))

	token := "audit-token-" + uuid.NewString()
	now := time.Now()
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

	return command.Actor{StaffID: row.ID, SessionID: session.ID}, token
}

// event inserts one Audit Event row with a controlled instant. A nil session
// leaves service_session_id NULL (the trigger fills nothing from '{}').
func (f *auditFixture) event(t *testing.T, eventType string, actorID uuid.UUID,
	at time.Time, serviceSessionID *uuid.UUID,
) uuid.UUID {
	t.Helper()

	var actor any
	if actorID != uuid.Nil {
		actor = actorID
	}
	var session any
	if serviceSessionID != nil {
		session = *serviceSessionID
	}

	var id uuid.UUID
	require.NoError(t, f.db.QueryRow(`
		INSERT INTO audit_events (event_type, actor_id, details, occurred_at,
		                          service_session_id)
		VALUES ($1, $2, '{}'::jsonb, $3, $4)
		RETURNING id`, eventType, actor, at, session).Scan(&id))
	return id
}

// serviceSession inserts one Service Session. A MERGED session names its
// survivor, as session_merge_link_valid requires.
func (f *auditFixture) serviceSession(t *testing.T, number string, sequence int,
	state string, mergedInto *uuid.UUID,
) uuid.UUID {
	t.Helper()

	var merged any
	if mergedInto != nil {
		merged = *mergedInto
	}
	var id uuid.UUID
	require.NoError(t, f.db.QueryRow(`
		INSERT INTO service_sessions (service_number, service_mode, state,
		    created_by_staff_identity_id, sales_shift_id, sequence,
		    merged_into_service_session_id)
		VALUES ($1, 'TAKEAWAY', $2, $3, $4, $5, $6)
		RETURNING id`, number, state, f.manager.StaffID, f.shiftID, sequence,
		merged).Scan(&id))
	return id
}

// list runs one successful Manager read and fails the test on error.
func (f *auditFixture) list(t *testing.T, q audit.ListAuditEventsQuery) audit.AuditEventPageResponse {
	t.Helper()
	res, err := f.slices.List.Handle(context.Background(), f.manager, q)
	require.NoError(t, err)
	return res
}

func eventIDs(res audit.AuditEventPageResponse) []uuid.UUID {
	ids := make([]uuid.UUID, len(res.Items))
	for i, item := range res.Items {
		ids[i] = item.ID
	}
	return ids
}

func auditWindowQuery() audit.ListAuditEventsQuery {
	from, to := auditWindowFrom, auditWindowTo
	return audit.ListAuditEventsQuery{OccurredFrom: &from, OccurredTo: &to}
}

// TestListAuditEventsRequiresAuditInspect pins the Manager-only projection:
// Cashier and Barista are refused inside the transaction, and each refusal is
// audited under the slice's policy.
func TestListAuditEventsRequiresAuditInspect(t *testing.T) {
	f := newAuditFixture(t)

	for _, denied := range []struct {
		name  string
		actor command.Actor
	}{
		{"cashier", f.cashier},
		{"barista", f.barista},
	} {
		t.Run(denied.name, func(t *testing.T) {
			_, err := f.slices.List.Handle(context.Background(), denied.actor, auditWindowQuery())
			require.ErrorIs(t, err, audit.ErrForbidden)

			var count int
			require.NoError(t, f.db.QueryRow(`
				SELECT count(*) FROM audit_events
				WHERE event_type = 'audit.authorization_denied' AND actor_id = $1`,
				denied.actor.StaffID).Scan(&count))
			assert.Equal(t, 1, count, "a refused audit read is audited once")
		})
	}
}

// TestListAuditEventsWindow pins the half-open window rules: required unless a
// Service Session is given, at most 31 days, and exclusive at the upper bound.
func TestListAuditEventsWindow(t *testing.T) {
	f := newAuditFixture(t)

	beforeID := f.event(t, "SALES_SHIFT_OPENED", f.manager.StaffID,
		auditWindowFrom.Add(-time.Hour), nil)
	atFromID := f.event(t, "SALES_SHIFT_OPENED", f.manager.StaffID,
		auditWindowFrom, nil)
	atToID := f.event(t, "SALES_SHIFT_OPENED", f.manager.StaffID,
		auditWindowTo, nil)

	t.Run("window is required", func(t *testing.T) {
		_, err := f.slices.List.Handle(context.Background(), f.manager,
			audit.ListAuditEventsQuery{})
		assert.ErrorIs(t, err, response.ErrInvalid)
	})

	t.Run("one-sided window is invalid", func(t *testing.T) {
		from := auditWindowFrom
		_, err := f.slices.List.Handle(context.Background(), f.manager,
			audit.ListAuditEventsQuery{OccurredFrom: &from})
		assert.ErrorIs(t, err, response.ErrInvalid)
	})

	t.Run("more than 31 days is invalid", func(t *testing.T) {
		from := auditWindowFrom
		to := auditWindowFrom.Add(32 * 24 * time.Hour)
		_, err := f.slices.List.Handle(context.Background(), f.manager,
			audit.ListAuditEventsQuery{OccurredFrom: &from, OccurredTo: &to})
		assert.ErrorIs(t, err, response.ErrInvalid)
	})

	t.Run("bounds are half open", func(t *testing.T) {
		res := f.list(t, auditWindowQuery())
		assert.Equal(t, []uuid.UUID{atFromID}, eventIDs(res),
			"rows at from are included, rows at to and before from are not")
		assert.Empty(t, res.NextCursor)
		_ = beforeID
		_ = atToID
	})

	t.Run("service session needs no window", func(t *testing.T) {
		session := f.serviceSession(t, "AW0001", 1, "ACTIVE", nil)
		lateID := f.event(t, "CASH_PAYMENT_RECORDED", f.manager.StaffID,
			auditWindowTo.Add(48*time.Hour), &session)

		res := f.list(t, audit.ListAuditEventsQuery{ServiceSessionID: &session})
		require.Len(t, res.Items, 1)
		assert.Equal(t, lateID, res.Items[0].ID)
	})
}

// TestListAuditEventsFilters pins the actor, area (repeatable) and exact type
// filters, each inside the window.
func TestListAuditEventsFilters(t *testing.T) {
	f := newAuditFixture(t)
	at := auditWindowFrom.Add(time.Hour)

	salesID := f.event(t, "CASH_PAYMENT_RECORDED", f.manager.StaffID, at, nil)
	shiftID := f.event(t, "SALES_SHIFT_OPENED", f.cashier.StaffID, at.Add(time.Minute), nil)
	catalogID := f.event(t, "catalog.item.repriced", f.manager.StaffID, at.Add(2*time.Minute), nil)

	t.Run("by actor", func(t *testing.T) {
		q := auditWindowQuery()
		actor := f.manager.StaffID
		q.ActorID = &actor
		assert.Equal(t, []uuid.UUID{catalogID, salesID}, eventIDs(f.list(t, q)))
	})

	t.Run("by repeated area", func(t *testing.T) {
		q := auditWindowQuery()
		q.Areas = []audit.Area{audit.AreaSales, audit.AreaShift}
		assert.Equal(t, []uuid.UUID{shiftID, salesID}, eventIDs(f.list(t, q)))
	})

	t.Run("by exact event type", func(t *testing.T) {
		q := auditWindowQuery()
		q.EventType = "catalog.item.repriced"
		assert.Equal(t, []uuid.UUID{catalogID}, eventIDs(f.list(t, q)))
	})
}

// TestListAuditEventsBySessionIncludesMerged pins the recursive Session link:
// filtering by a survivor returns its own events and the absorbed Session's,
// with no window, and never another Session's.
func TestListAuditEventsBySessionIncludesMerged(t *testing.T) {
	f := newAuditFixture(t)
	at := auditWindowFrom.Add(time.Hour)

	sessionA := f.serviceSession(t, "AM0001", 1, "ACTIVE", nil)
	sessionB := f.serviceSession(t, "AM0002", 2, "MERGED", &sessionA)
	sessionC := f.serviceSession(t, "AM0003", 3, "ACTIVE", nil)

	_, err := f.db.Exec(`
		INSERT INTO session_merges (absorbed_service_session_id,
		    surviving_service_session_id, absorbed_service_number, sales_shift_id,
		    actor_staff_identity_id, staff_access_session_id, occurred_at,
		    moved_order_draft_ids, moved_order_ids, moved_check_ids,
		    folded_check_ids)
		VALUES ($1, $2, 'AM0002', $3, $4, $5, $6, '{}', '{}', '{}', '{}')`,
		sessionB, sessionA, f.shiftID, f.manager.StaffID, f.manager.SessionID, at)
	require.NoError(t, err)

	rowA := f.event(t, "SERVICE_SESSION_STARTED", f.manager.StaffID, at, &sessionA)
	rowB := f.event(t, "CASH_PAYMENT_RECORDED", f.cashier.StaffID, at, &sessionB)
	rowC := f.event(t, "SERVICE_SESSION_STARTED", f.manager.StaffID, at, &sessionC)

	res := f.list(t, audit.ListAuditEventsQuery{ServiceSessionID: &sessionA})
	assert.ElementsMatch(t, []uuid.UUID{rowA, rowB}, eventIDs(res))
	assert.NotContains(t, eventIDs(res), rowC)
}

// TestListAuditEventsCursorTie walks three rows sharing one occurred_at
// through limit=2 pages: the (occurred_at, id) tuple must return each exactly
// once.
func TestListAuditEventsCursorTie(t *testing.T) {
	f := newAuditFixture(t)
	at := auditWindowFrom.Add(time.Hour)

	want := map[uuid.UUID]bool{
		f.event(t, "CASH_PAYMENT_RECORDED", f.manager.StaffID, at, nil): true,
		f.event(t, "CASH_PAYMENT_RECORDED", f.manager.StaffID, at, nil): true,
		f.event(t, "CASH_PAYMENT_RECORDED", f.manager.StaffID, at, nil): true,
	}

	q := auditWindowQuery()
	q.Limit = 2

	seen := make(map[uuid.UUID]int)
	first := f.list(t, q)
	require.Len(t, first.Items, 2)
	require.NotEmpty(t, first.NextCursor)
	for _, id := range eventIDs(first) {
		seen[id]++
	}

	q.Cursor = first.NextCursor
	second := f.list(t, q)
	require.Len(t, second.Items, 1)
	assert.Empty(t, second.NextCursor)
	for _, id := range eventIDs(second) {
		seen[id]++
	}

	assert.Equal(t, want, map[uuid.UUID]bool{
		eventIDs(first)[0]:  true,
		eventIDs(first)[1]:  true,
		eventIDs(second)[0]: true,
	}, "both pages hold only seeded rows")
	for id, count := range seen {
		assert.Equal(t, 1, count, "row %s appears exactly once", id)
	}
	assert.Len(t, seen, 3)
}

// TestListAuditEventsCursorBoundToFilters pins Review Focus 5 end to end: a
// cursor minted under area=sales is invalid when replayed under area=shift.
func TestListAuditEventsCursorBoundToFilters(t *testing.T) {
	f := newAuditFixture(t)
	at := auditWindowFrom.Add(time.Hour)

	f.event(t, "CASH_PAYMENT_RECORDED", f.manager.StaffID, at, nil)
	f.event(t, "MANUAL_QR_PAYMENT_RECORDED", f.manager.StaffID, at.Add(time.Minute), nil)
	f.event(t, "SALES_SHIFT_OPENED", f.manager.StaffID, at.Add(2*time.Minute), nil)

	q := auditWindowQuery()
	q.Areas = []audit.Area{audit.AreaSales}
	q.Limit = 1
	first := f.list(t, q)
	require.NotEmpty(t, first.NextCursor)

	q.Areas = []audit.Area{audit.AreaShift}
	q.Cursor = first.NextCursor
	_, err := f.slices.List.Handle(context.Background(), f.manager, q)
	assert.ErrorIs(t, err, response.ErrInvalid)
}

// apiEnvelope is the response.APIResponse slice the HTTP assertions read.
type apiEnvelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Error   *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func (f *auditFixture) get(t *testing.T, path, token string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if token != "" {
		req.Header.Set(echo.HeaderAuthorization, "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	f.app.ServeHTTP(rec, req)
	return rec
}

func decodeEnvelope(t *testing.T, rec *httptest.ResponseRecorder) apiEnvelope {
	t.Helper()
	var env apiEnvelope
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env), rec.Body.String())
	return env
}

// TestAuditHTTP pins the generated HTTP contract: Manager 200 with the row
// shape, Cashier 403, the missing-window and rejected-area 400s, and the actors
// facet.
func TestAuditHTTP(t *testing.T) {
	f := newAuditFixture(t)
	at := auditWindowFrom.Add(time.Hour)
	session := f.serviceSession(t, "AH0001", 1, "ACTIVE", nil)
	rowID := f.event(t, "CASH_PAYMENT_RECORDED", f.manager.StaffID, at, &session)

	window := "occurred_from=" + url.QueryEscape(auditWindowFrom.Format(time.RFC3339)) +
		"&occurred_to=" + url.QueryEscape(auditWindowTo.Format(time.RFC3339))

	t.Run("actors facet lists seeded actors", func(t *testing.T) {
		rec := f.get(t, "/api/v1/audit-events/actors", f.managerToken)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

		env := decodeEnvelope(t, rec)
		require.True(t, env.Success)
		var actors []audit.ActorRef
		require.NoError(t, json.Unmarshal(env.Data, &actors))
		require.NotEmpty(t, actors)

		found := false
		for _, actor := range actors {
			assert.NotEmpty(t, actor.DisplayName)
			if actor.ID == f.manager.StaffID {
				found = true
			}
		}
		assert.True(t, found, "the seeded Manager appears as an actor")
	})

	t.Run("manager lists the window", func(t *testing.T) {
		rec := f.get(t, "/api/v1/audit-events?"+window, f.managerToken)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

		env := decodeEnvelope(t, rec)
		require.True(t, env.Success)
		var page audit.AuditEventPageResponse
		require.NoError(t, json.Unmarshal(env.Data, &page))
		require.Len(t, page.Items, 1)

		item := page.Items[0]
		assert.Equal(t, rowID, item.ID)
		assert.Equal(t, "CASH_PAYMENT_RECORDED", item.EventType)
		assert.Equal(t, audit.AreaSales, item.Area)
		assert.False(t, item.OccurredAt.IsZero())
		require.NotNil(t, item.Actor)
		assert.Equal(t, f.manager.StaffID, item.Actor.ID)
		assert.NotEmpty(t, item.Actor.DisplayName)
		require.NotNil(t, item.ServiceSessionID)
		assert.Equal(t, session, *item.ServiceSessionID)
		require.NotNil(t, item.ServiceNumber)
		assert.Equal(t, "AH0001", *item.ServiceNumber)
		assert.JSONEq(t, `{}`, string(item.Details))
		assert.Empty(t, page.NextCursor)
	})

	t.Run("repeated area filters", func(t *testing.T) {
		rec := f.get(t, "/api/v1/audit-events?"+window+"&area=sales&area=shift", f.managerToken)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		env := decodeEnvelope(t, rec)
		require.True(t, env.Success)
		var page audit.AuditEventPageResponse
		require.NoError(t, json.Unmarshal(env.Data, &page))
		assert.Len(t, page.Items, 1)
	})

	t.Run("area=other is rejected", func(t *testing.T) {
		rec := f.get(t, "/api/v1/audit-events?"+window+"&area=other", f.managerToken)
		assert.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
		assert.Equal(t, "BAD_REQUEST", decodeEnvelope(t, rec).Error.Code)
	})

	t.Run("missing window is rejected", func(t *testing.T) {
		rec := f.get(t, "/api/v1/audit-events", f.managerToken)
		assert.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	})

	t.Run("unauthenticated is rejected", func(t *testing.T) {
		rec := f.get(t, "/api/v1/audit-events?"+window, "")
		assert.Equal(t, http.StatusUnauthorized, rec.Code, rec.Body.String())
	})

	t.Run("cashier is forbidden", func(t *testing.T) {
		rec := f.get(t, "/api/v1/audit-events?"+window, f.cashierToken)
		require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
		assert.Equal(t, "FORBIDDEN", decodeEnvelope(t, rec).Error.Code)
	})
}
