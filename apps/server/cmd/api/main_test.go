package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/buildinfo"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHealthHandler(t *testing.T) {
	t.Run("returns 200 healthy with database up and build version", func(t *testing.T) {
		e := echo.New()
		e.GET("/health", healthHandler(func(_ context.Context) error { return nil }))

		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

		require.Equal(t, http.StatusOK, rec.Code)
		var body map[string]string
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.Equal(t, "healthy", body["status"])
		assert.Equal(t, "up", body["database"])
		assert.Equal(t, buildinfo.Version, body["version"])
		_, err := time.Parse(time.RFC3339, body["time"])
		assert.NoError(t, err)
	})

	t.Run("returns 503 unhealthy with database down and never leaks DB error or DSN", func(t *testing.T) {
		e := echo.New()
		e.GET("/health", healthHandler(func(_ context.Context) error {
			return errors.New("dial tcp 10.0.0.5:5432: postgres://cafe_pos:supersecret@db-internal/cafe_pos: connection refused")
		}))

		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

		require.Equal(t, http.StatusServiceUnavailable, rec.Code)
		raw := rec.Body.String()
		assert.NotContains(t, raw, "supersecret")
		assert.NotContains(t, raw, "db-internal")
		assert.NotContains(t, raw, "postgres://")
		assert.NotContains(t, raw, "connection refused")

		var body map[string]string
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.Equal(t, "unhealthy", body["status"])
		assert.Equal(t, "down", body["database"])
		assert.Equal(t, buildinfo.Version, body["version"])
		_, err := time.Parse(time.RFC3339, body["time"])
		assert.NoError(t, err)
	})
}

func TestConfigureCORS(t *testing.T) {
	t.Run("does not mount CORS middleware when origins list is empty", func(t *testing.T) {
		e := echo.New()
		configureCORS(e, nil)
		e.GET("/ping", func(c echo.Context) error { return c.String(http.StatusOK, "ok") })

		req := httptest.NewRequest(http.MethodGet, "/ping", nil)
		req.Header.Set(echo.HeaderOrigin, "https://evil.example.com")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Empty(t, rec.Header().Get(echo.HeaderAccessControlAllowOrigin))
	})

	t.Run("mounts CORS middleware when origins are configured", func(t *testing.T) {
		e := echo.New()
		configureCORS(e, []string{"http://localhost:5173"})
		e.GET("/ping", func(c echo.Context) error { return c.String(http.StatusOK, "ok") })

		req := httptest.NewRequest(http.MethodGet, "/ping", nil)
		req.Header.Set(echo.HeaderOrigin, "http://localhost:5173")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "http://localhost:5173", rec.Header().Get(echo.HeaderAccessControlAllowOrigin))
	})
}

func TestRegisterSwagger(t *testing.T) {
	t.Run("does not mount swagger in production", func(t *testing.T) {
		e := echo.New()
		registerSwagger(e, "production")

		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/swagger/index.html", nil))

		assert.Equal(t, http.StatusNotFound, rec.Code)
	})

	t.Run("mounts swagger outside production", func(t *testing.T) {
		e := echo.New()
		registerSwagger(e, "development")

		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/swagger/index.html", nil))

		assert.NotEqual(t, http.StatusNotFound, rec.Code)
	})
}
