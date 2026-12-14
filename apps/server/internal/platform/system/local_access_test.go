package system_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/system"
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockAuthQuerier struct {
	sqlc.Querier
	roles []string
}

func (m *mockAuthQuerier) GetSessionByTokenHash(_ context.Context, tokenHash string) (sqlc.GetSessionByTokenHashRow, error) {
	if tokenHash != auth.HashToken("valid-staff-token") {
		return sqlc.GetSessionByTokenHashRow{}, sql.ErrNoRows
	}
	return sqlc.GetSessionByTokenHashRow{
		SessionID:           uuid.New(),
		TokenHash:           tokenHash,
		StaffIdentityID:     uuid.New(),
		SessionState:        auth.SessionStateActive,
		LastAuthenticatedAt: time.Now().UTC().Add(-5 * time.Minute),
		LastHumanActivityAt: time.Now().UTC().Add(-1 * time.Minute),
		ExpiresAt:           time.Now().UTC().Add(12 * time.Hour),
		DisplayName:         "Staff Member",
		LoginCode:           "STAFF01",
		IdentityEnabled:     true,
	}, nil
}

func (m *mockAuthQuerier) GetStaffRoles(_ context.Context, _ uuid.UUID) ([]string, error) {
	return m.roles, nil
}

func TestLocalAccessHandler(t *testing.T) {
	t.Run("returns configured true with URL when set", func(t *testing.T) {
		e := echo.New()
		h := system.NewLocalAccessHandler("http://192.168.1.50:8080")
		e.GET("/api/v1/system/local-access", h.HandleHTTP)

		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/system/local-access", nil))

		require.Equal(t, http.StatusOK, rec.Code)
		var resp system.LocalAccessResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.True(t, resp.Configured)
		assert.Equal(t, "http://192.168.1.50:8080", resp.URL)
	})

	t.Run("returns configured false with empty URL when unset", func(t *testing.T) {
		e := echo.New()
		h := system.NewLocalAccessHandler("")
		e.GET("/api/v1/system/local-access", h.HandleHTTP)

		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/system/local-access", nil))

		require.Equal(t, http.StatusOK, rec.Code)
		var resp system.LocalAccessResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.False(t, resp.Configured)
		assert.Empty(t, resp.URL)
	})
}

func TestRegisterRoutesAuth(t *testing.T) {
	t.Run("rejects anonymous request with 401", func(t *testing.T) {
		e := echo.New()
		v1 := e.Group("/api/v1")
		mw := auth.NewMiddleware(&mockAuthQuerier{})
		system.RegisterRoutes(v1, mw, "http://192.168.1.50:8080")

		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/system/local-access", nil))

		require.Equal(t, http.StatusUnauthorized, rec.Code)
		var resp response.APIResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.False(t, resp.Success)
		require.NotNil(t, resp.Error)
		assert.Equal(t, "UNAUTHORIZED", resp.Error.Code)
	})

	for _, role := range []string{auth.RoleManager, auth.RoleCashier, auth.RoleBarista} {
		t.Run("allows authenticated "+role, func(t *testing.T) {
			e := echo.New()
			v1 := e.Group("/api/v1")
			mw := auth.NewMiddleware(&mockAuthQuerier{roles: []string{role}})
			system.RegisterRoutes(v1, mw, "http://192.168.1.50:8080")

			req := httptest.NewRequest(http.MethodGet, "/api/v1/system/local-access", nil)
			req.Header.Set(echo.HeaderAuthorization, "Bearer valid-staff-token")
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			require.Equal(t, http.StatusOK, rec.Code)
			var resp system.LocalAccessResponse
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
			assert.True(t, resp.Configured)
			assert.Equal(t, "http://192.168.1.50:8080", resp.URL)
		})
	}
}
