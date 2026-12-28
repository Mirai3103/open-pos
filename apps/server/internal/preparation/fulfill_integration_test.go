//go:build integration

package preparation_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/features"
	"github.com/Mirai3103/open-pos/apps/server/internal/preparation"
	"github.com/Mirai3103/open-pos/apps/server/internal/sales"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fulfillHTTPEnv struct {
	*prepEnv
	app          *echo.Echo
	managerToken string
	baristaToken string
	cashierToken string
}

type apiEnvelope[T any] struct {
	Success bool `json:"success"`
	Data    T    `json:"data"`
	Error   *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func newFulfillHTTPEnv(t *testing.T) *fulfillHTTPEnv {
	t.Helper()
	env := newPrepEnv(t)
	setKDSFeature(t, env.DB, true)

	managerToken := attachBearerToken(t, env.DB, env.manager.SessionID)
	baristaToken := attachBearerToken(t, env.DB, env.barista.SessionID)
	cashierToken := attachBearerToken(t, env.DB, env.cashier.SessionID)

	app := echo.New()
	slices := preparation.NewSlices(env.DB, env.Queries)
	slices.RegisterRoutes(app.Group("/api/v1"), auth.NewMiddleware(env.Queries))

	return &fulfillHTTPEnv{
		prepEnv:      env,
		app:          app,
		managerToken: managerToken,
		baristaToken: baristaToken,
		cashierToken: cashierToken,
	}
}

func attachBearerToken(t *testing.T, db *sql.DB, sessionID uuid.UUID) string {
	t.Helper()
	token := "prep-fulfill-token-" + uuid.NewString()
	_, err := db.Exec(
		`UPDATE staff_access_sessions SET token_hash = $1 WHERE id = $2`,
		auth.HashToken(token), sessionID,
	)
	require.NoError(t, err)
	return token
}

func setKDSFeature(t *testing.T, db *sql.DB, enabled bool) {
	t.Helper()
	_, err := db.Exec(
		`INSERT INTO store_features (key, enabled) VALUES ($1, $2)
		 ON CONFLICT (key) DO UPDATE SET enabled = EXCLUDED.enabled`,
		features.KeyKDS, enabled,
	)
	require.NoError(t, err)
	if !enabled {
		t.Cleanup(func() {
			_, _ = db.Exec(
				`UPDATE store_features SET enabled = TRUE WHERE key = $1`,
				features.KeyKDS,
			)
		})
	}
}

func (e *fulfillHTTPEnv) doJSON(t *testing.T, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		require.NoError(t, json.NewEncoder(&buf).Encode(body))
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	if token != "" {
		req.Header.Set(echo.HeaderAuthorization, "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	e.app.ServeHTTP(rec, req)
	return rec
}

func decodeFulfillEnvelope[T any](t *testing.T, rec *httptest.ResponseRecorder) apiEnvelope[T] {
	t.Helper()
	var env apiEnvelope[T]
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env), "raw body: %s", rec.Body.String())
	return env
}

func TestFulfillUnitsRejectedWhenKDSOn(t *testing.T) {
	env := newFulfillHTTPEnv(t)
	units := env.SubmittedTakeawayUnits(t, 1)

	rec := env.doJSON(t, http.MethodPost, "/api/v1/preparation/units/fulfill", env.cashierToken,
		preparation.FulfillUnitsCommand{
			RequestID:          uuid.New(),
			PreparationUnitIDs: []uuid.UUID{units[0].ID},
		})

	require.Equal(t, http.StatusConflict, rec.Code, "body: %s", rec.Body.String())
	body := decodeFulfillEnvelope[any](t, rec)
	require.False(t, body.Success)
	require.NotNil(t, body.Error)
	assert.Equal(t, "KDS_MODE_ACTIVE", body.Error.Code)
	assert.Equal(t, preparation.StateQueued, env.UnitState(t, units[0].ID))
	assert.Equal(t, 0, env.CountTransitions(t, units[0].ID))
}

func TestKDSRoutesGatedWhenKDSOff(t *testing.T) {
	env := newFulfillHTTPEnv(t)
	units := env.SubmittedTakeawayUnits(t, 1)
	unitID := units[0].ID
	alertID := uuid.New()
	wasteID := uuid.New()

	setKDSFeature(t, env.DB, false)

	kdsRoutes := []struct {
		name   string
		method string
		path   string
		token  string
		body   any
	}{
		{
			name:   "queue",
			method: http.MethodGet,
			path:   "/api/v1/preparation/queue",
			token:  env.baristaToken,
		},
		{
			name:   "advance",
			method: http.MethodPost,
			path:   "/api/v1/preparation/units/" + unitID.String() + "/advance",
			token:  env.baristaToken,
			body: preparation.AdvanceUnitCommand{
				RequestID:   uuid.New(),
				TargetState: preparation.StateInPreparation,
			},
		},
		{
			name:   "advance-many",
			method: http.MethodPost,
			path:   "/api/v1/preparation/units/advance-many",
			token:  env.baristaToken,
			body: preparation.BulkAdvanceCommand{
				RequestID:          uuid.New(),
				PreparationUnitIDs: []uuid.UUID{unitID},
				TargetState:        preparation.StateInPreparation,
			},
		},
		{
			name:   "acknowledge",
			method: http.MethodPost,
			path:   "/api/v1/preparation/alerts/" + alertID.String() + "/acknowledge",
			token:  env.baristaToken,
			body: preparation.AcknowledgeAlertCommand{
				RequestID: uuid.New(),
			},
		},
		{
			name:   "waste",
			method: http.MethodPost,
			path:   "/api/v1/preparation/units/" + unitID.String() + "/waste",
			token:  env.baristaToken,
			body: preparation.WasteUnitCommand{
				RequestID: uuid.New(),
				Reason:    preparation.ReasonPreparationError,
			},
		},
		{
			name:   "remake",
			method: http.MethodPost,
			path:   "/api/v1/preparation/wastes/" + wasteID.String() + "/remake",
			token:  env.baristaToken,
			body: preparation.RemakeUnitCommand{
				RequestID: uuid.New(),
				Reason:    preparation.ReasonPreparationError,
			},
		},
		{
			name:   "correct-state",
			method: http.MethodPost,
			path:   "/api/v1/preparation/units/correct-state",
			token:  env.managerToken,
			body: preparation.CorrectStateCommand{
				RequestID:          uuid.New(),
				PreparationUnitIDs: []uuid.UUID{unitID},
				TargetState:        preparation.StateQueued,
				Reason:             preparation.ReasonStateRecordedInError,
				ManagerPIN:         env.PINOf(env.ManagerActor()),
			},
		},
	}

	for _, tc := range kdsRoutes {
		t.Run(tc.name, func(t *testing.T) {
			rec := env.doJSON(t, tc.method, tc.path, tc.token, tc.body)
			require.Equal(t, http.StatusForbidden, rec.Code, "body: %s", rec.Body.String())
			body := decodeFulfillEnvelope[any](t, rec)
			require.False(t, body.Success)
			require.NotNil(t, body.Error)
			assert.Equal(t, "FEATURE_DISABLED", body.Error.Code)
		})
	}

	// POST /preparation/units/cancel must remain ungated for Cashier on a QUEUED unit.
	cancelRec := env.doJSON(t, http.MethodPost, "/api/v1/preparation/units/cancel", env.cashierToken,
		preparation.CancelUnitsCommand{
			RequestID:          uuid.New(),
			PreparationUnitIDs: []uuid.UUID{unitID},
			Kind:               preparation.CancelKindCancellation,
			Reason:             preparation.ReasonCustomerRequest,
		})
	require.Equal(t, http.StatusOK, cancelRec.Code, "body: %s", cancelRec.Body.String())
	assert.Equal(t, preparation.StateCancelled, env.UnitState(t, unitID))
}

func TestFulfillUnitsDirectFromAllActiveStates(t *testing.T) {
	env := newFulfillHTTPEnv(t)
	units := env.SubmittedTakeawayUnits(t, 3)
	queuedID := units[0].ID
	inPrepID := units[1].ID
	readyID := units[2].ID
	sessionID := env.SessionIDForUnit(t, queuedID)

	// Advance two units while KDS is still ON to simulate mid-shift toggle OFF.
	_, status, err := env.Advance(t, inPrepID, preparation.StateInPreparation)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status)

	_, status, err = env.Advance(t, readyID, preparation.StateInPreparation)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status)
	_, status, err = env.Advance(t, readyID, preparation.StateReady)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, status)

	setKDSFeature(t, env.DB, false)

	rec := env.doJSON(t, http.MethodPost, "/api/v1/preparation/units/fulfill", env.cashierToken,
		preparation.FulfillUnitsCommand{
			RequestID:          uuid.New(),
			PreparationUnitIDs: []uuid.UUID{queuedID, inPrepID, readyID},
		})
	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())

	got := decodeFulfillEnvelope[preparation.FulfillUnitsResponse](t, rec)
	require.True(t, got.Success)
	require.Len(t, got.Data.Outcomes, 3)

	expectedIDs := []uuid.UUID{queuedID, inPrepID, readyID}
	for i, outcome := range got.Data.Outcomes {
		assert.Equal(t, expectedIDs[i], outcome.PreparationUnitID)
		assert.Equal(t, preparation.FulfillStatusFulfilled, outcome.Status)
		assert.Empty(t, outcome.Code)
		require.NotNil(t, outcome.Unit)
		assert.Equal(t, preparation.StateFulfilled, outcome.Unit.State)
	}
	assert.Nil(t, got.Data.Outcomes[0].Unit.InPreparationAt,
		"direct fulfillment from QUEUED must not fabricate in_preparation_at")
	assert.NotNil(t, got.Data.Outcomes[1].Unit.InPreparationAt)
	assert.NotNil(t, got.Data.Outcomes[2].Unit.InPreparationAt)

	// Verify truthful transition rows (no synthetic intermediate rows).
	type transRow struct {
		prior     string
		resulting string
	}
	readTransitions := func(unitID uuid.UUID) []transRow {
		rows, err := env.DB.Query(`
			SELECT prior_state, resulting_state
			FROM preparation_unit_transitions
			WHERE preparation_unit_id = $1
			ORDER BY occurred_at, id`, unitID)
		require.NoError(t, err)
		defer rows.Close()
		var out []transRow
		for rows.Next() {
			var r transRow
			require.NoError(t, rows.Scan(&r.prior, &r.resulting))
			out = append(out, r)
		}
		require.NoError(t, rows.Err())
		return out
	}

	assert.Equal(t, []transRow{
		{prior: preparation.StateQueued, resulting: preparation.StateFulfilled},
	}, readTransitions(queuedID))
	assert.Equal(t, []transRow{
		{prior: preparation.StateQueued, resulting: preparation.StateInPreparation},
		{prior: preparation.StateInPreparation, resulting: preparation.StateFulfilled},
	}, readTransitions(inPrepID))
	assert.Equal(t, []transRow{
		{prior: preparation.StateQueued, resulting: preparation.StateInPreparation},
		{prior: preparation.StateInPreparation, resulting: preparation.StateReady},
		{prior: preparation.StateReady, resulting: preparation.StateFulfilled},
	}, readTransitions(readyID))

	var queuedInPrepAt sql.NullTime
	require.NoError(t, env.DB.QueryRow(
		`SELECT in_preparation_at FROM preparation_units WHERE id = $1`, queuedID,
	).Scan(&queuedInPrepAt))
	assert.False(t, queuedInPrepAt.Valid, "in_preparation_at in DB must remain NULL for QUEUED -> FULFILLED")

	// Verify audit events.
	assert.Equal(t, 3, env.CountAuditEvents(t, preparation.EventPreparationUnitFulfilled))
	expectedPriors := map[uuid.UUID]string{
		queuedID: preparation.StateQueued,
		inPrepID: preparation.StateInPreparation,
		readyID:  preparation.StateReady,
	}
	for unitID, wantPrior := range expectedPriors {
		var prior, resulting string
		require.NoError(t, env.DB.QueryRow(`
			SELECT details->>'prior_state', details->>'resulting_state'
			FROM audit_events
			WHERE event_type = $1 AND details->>'preparation_unit_id' = $2`,
			preparation.EventPreparationUnitFulfilled, unitID.String(),
		).Scan(&prior, &resulting))
		assert.Equal(t, wantPrior, prior)
		assert.Equal(t, preparation.StateFulfilled, resulting)
	}

	// Verify CloseServiceSession immediately succeeds into a CompletedSale.
	closeStatus, completed, err := sales.NewCloseServiceSessionHandler(env.SalesRunner).
		Handle(context.Background(), sales.Actor{
			StaffID:   env.CashierActor().StaffID,
			SessionID: env.CashierActor().SessionID,
		}, sales.CloseServiceSessionCommand{
			RequestID:        uuid.New(),
			ServiceSessionID: sessionID,
		})
	require.NoError(t, err)
	assert.Equal(t, http.StatusCreated, closeStatus)
	assert.NotEqual(t, uuid.Nil, completed.ID)
	assert.Equal(t, sessionID, completed.ServiceSessionID)
}

func TestFulfillUnitsAuthorizationAndSavepoints(t *testing.T) {
	env := newFulfillHTTPEnv(t)
	units := env.SubmittedTakeawayUnits(t, 3)
	validQueuedID := units[0].ID
	alreadyFulfilledID := units[1].ID
	managerUnitID := units[2].ID
	unknownID := uuid.New()

	// Fulfill one unit through normal KDS before toggling OFF.
	for _, target := range []string{
		preparation.StateInPreparation,
		preparation.StateReady,
		preparation.StateFulfilled,
	} {
		_, _, err := env.Advance(t, alreadyFulfilledID, target)
		require.NoError(t, err)
	}

	setKDSFeature(t, env.DB, false)

	// Barista-only (preparation.operate without sales.operate) gets 403.
	baristaRec := env.doJSON(t, http.MethodPost, "/api/v1/preparation/units/fulfill", env.baristaToken,
		preparation.FulfillUnitsCommand{
			RequestID:          uuid.New(),
			PreparationUnitIDs: []uuid.UUID{validQueuedID},
		})
	require.Equal(t, http.StatusForbidden, baristaRec.Code, "body: %s", baristaRec.Body.String())
	assert.Equal(t, preparation.StateQueued, env.UnitState(t, validQueuedID))

	// Manager (sales.operate) succeeds.
	mgrRec := env.doJSON(t, http.MethodPost, "/api/v1/preparation/units/fulfill", env.managerToken,
		preparation.FulfillUnitsCommand{
			RequestID:          uuid.New(),
			PreparationUnitIDs: []uuid.UUID{managerUnitID},
		})
	require.Equal(t, http.StatusOK, mgrRec.Code, "body: %s", mgrRec.Body.String())
	mgrGot := decodeFulfillEnvelope[preparation.FulfillUnitsResponse](t, mgrRec)
	require.Len(t, mgrGot.Data.Outcomes, 1)
	assert.Equal(t, preparation.FulfillStatusFulfilled, mgrGot.Data.Outcomes[0].Status)
	assert.Equal(t, preparation.StateFulfilled, env.UnitState(t, managerUnitID))

	// Mixed batch with savepoints preserves caller order.
	replayReqID := uuid.New()
	batchCmd := preparation.FulfillUnitsCommand{
		RequestID:          replayReqID,
		PreparationUnitIDs: []uuid.UUID{validQueuedID, alreadyFulfilledID, unknownID},
	}
	firstRec := env.doJSON(t, http.MethodPost, "/api/v1/preparation/units/fulfill", env.cashierToken, batchCmd)
	require.Equal(t, http.StatusOK, firstRec.Code, "body: %s", firstRec.Body.String())
	first := decodeFulfillEnvelope[preparation.FulfillUnitsResponse](t, firstRec)
	require.True(t, first.Success)
	require.Len(t, first.Data.Outcomes, 3)

	assert.Equal(t, validQueuedID, first.Data.Outcomes[0].PreparationUnitID)
	assert.Equal(t, preparation.FulfillStatusFulfilled, first.Data.Outcomes[0].Status)
	assert.Empty(t, first.Data.Outcomes[0].Code)
	require.NotNil(t, first.Data.Outcomes[0].Unit)
	assert.Equal(t, preparation.StateFulfilled, first.Data.Outcomes[0].Unit.State)

	assert.Equal(t, alreadyFulfilledID, first.Data.Outcomes[1].PreparationUnitID)
	assert.Equal(t, preparation.FulfillStatusFailed, first.Data.Outcomes[1].Status)
	assert.Equal(t, preparation.BulkCodeInvalidTransition, first.Data.Outcomes[1].Code)
	assert.Nil(t, first.Data.Outcomes[1].Unit)

	assert.Equal(t, unknownID, first.Data.Outcomes[2].PreparationUnitID)
	assert.Equal(t, preparation.FulfillStatusFailed, first.Data.Outcomes[2].Status)
	assert.Equal(t, preparation.BulkCodeUnitNotFound, first.Data.Outcomes[2].Code)
	assert.Nil(t, first.Data.Outcomes[2].Unit)

	transitionsBeforeReplay := env.CountTransitions(t, validQueuedID)
	auditsBeforeReplay := env.CountAuditEvents(t, preparation.EventPreparationUnitFulfilled)

	// Replaying the same request_id returns identical cached 200 without duplicating rows.
	replayRec := env.doJSON(t, http.MethodPost, "/api/v1/preparation/units/fulfill", env.cashierToken, batchCmd)
	require.Equal(t, http.StatusOK, replayRec.Code, "body: %s", replayRec.Body.String())
	assert.JSONEq(t, firstRec.Body.String(), replayRec.Body.String())
	assert.Equal(t, transitionsBeforeReplay, env.CountTransitions(t, validQueuedID))
	assert.Equal(t, auditsBeforeReplay, env.CountAuditEvents(t, preparation.EventPreparationUnitFulfilled))

	// Boundary validation: 0 IDs, 51 IDs, or zero UUID returns 400 INVALID_INPUT.
	fiftyOne := make([]uuid.UUID, 51)
	for i := range fiftyOne {
		fiftyOne[i] = uuid.New()
	}
	invalidCases := []struct {
		name string
		ids  []uuid.UUID
	}{
		{name: "empty", ids: []uuid.UUID{}},
		{name: "too many", ids: fiftyOne},
		{name: "zero uuid", ids: []uuid.UUID{uuid.Nil}},
	}
	for _, tc := range invalidCases {
		t.Run("boundary_"+tc.name, func(t *testing.T) {
			rec := env.doJSON(t, http.MethodPost, "/api/v1/preparation/units/fulfill", env.cashierToken,
				preparation.FulfillUnitsCommand{
					RequestID:          uuid.New(),
					PreparationUnitIDs: tc.ids,
				})
			require.Equal(t, http.StatusBadRequest, rec.Code, "body: %s", rec.Body.String())
			body := decodeFulfillEnvelope[any](t, rec)
			require.False(t, body.Success)
			require.NotNil(t, body.Error)
			assert.Equal(t, "INVALID_INPUT", body.Error.Code)
		})
	}
}

