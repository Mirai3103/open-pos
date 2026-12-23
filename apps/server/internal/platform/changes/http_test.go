package changes

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHoldFor(t *testing.T) {
	assert.Equal(t, 10*time.Second, HoldFor(15*time.Second))
	assert.Equal(t, 10*time.Second, HoldFor(60*time.Second))
	assert.Equal(t, 3*time.Second, HoldFor(8*time.Second))
	assert.Equal(t, time.Second, HoldFor(2*time.Second))
}

func TestChangesHandler(t *testing.T) {
	h := &handler{hub: NewHub(), hold: time.Minute}
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/changes", nil), rec)

	require.NoError(t, h.handle(c))

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "no-store", rec.Header().Get(echo.HeaderCacheControl))

	var body struct {
		Success bool                       `json:"success"`
		Data    map[string]json.RawMessage `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.True(t, body.Success)
	assert.NotEmpty(t, body.Data["cursor"])
	assert.JSONEq(t, `[]`, string(body.Data["topics"]))
	assert.JSONEq(t, `true`, string(body.Data["reset"]))
}

func TestChangesHandlerReleasedByClose(t *testing.T) {
	hub := NewHub()
	h := &handler{hub: hub, hold: time.Minute}
	cursor := hub.Wait(context.Background(), "", time.Minute).Cursor
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/changes?since="+cursor, nil), rec)

	done := make(chan error, 1)
	go func() { done <- h.handle(c) }()

	select {
	case <-done:
		t.Fatal("handler returned before the hub closed")
	case <-time.After(50 * time.Millisecond):
	}
	hub.Close()

	select {
	case err := <-done:
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
	case <-time.After(time.Second):
		t.Fatal("handler was not released by Close")
	}
}

// lockedSessionStore answers the middleware with a locked session.
type lockedSessionStore struct{ sqlc.Querier }

func (lockedSessionStore) GetSessionByTokenHash(context.Context, string) (sqlc.GetSessionByTokenHashRow, error) {
	now := time.Now().UTC()
	return sqlc.GetSessionByTokenHashRow{
		SessionID:           uuid.New(),
		StaffIdentityID:     uuid.New(),
		SessionState:        auth.SessionStateLocked,
		LastHumanActivityAt: now,
		ExpiresAt:           now.Add(time.Hour),
		IdentityEnabled:     true,
	}, nil
}

func TestChangesRequiresAuth(t *testing.T) {
	serve := func(authn *auth.Middleware, token string) int {
		e := echo.New()
		RegisterRoutes(e.Group("/api/v1"), authn, NewHub(), time.Second)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/changes", nil)
		if token != "" {
			req.Header.Set(echo.HeaderAuthorization, "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		return rec.Code
	}

	t.Run("signed out", func(t *testing.T) {
		assert.Equal(t, http.StatusUnauthorized, serve(auth.NewMiddleware(nil), ""))
	})
	t.Run("locked", func(t *testing.T) {
		assert.Equal(t, http.StatusForbidden, serve(auth.NewMiddleware(lockedSessionStore{}), "token"))
	})
}
