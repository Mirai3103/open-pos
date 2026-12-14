package guestui_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/Mirai3103/open-pos/apps/server/internal/guestui"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupTestEcho(t *testing.T, mockFS fstest.MapFS) *echo.Echo {
	t.Helper()
	e := echo.New()

	err := guestui.RegisterFS(e, mockFS)
	require.NoError(t, err)

	return e
}

func TestRegisterFS(t *testing.T) {
	mockFS := fstest.MapFS{
		"index.html": &fstest.MapFile{
			Data: []byte("<!DOCTYPE html><html><body><div id=\"guest-root\"></div></body></html>"),
		},
		"assets/app.js": &fstest.MapFile{
			Data: []byte("console.log('guest-spa');"),
		},
		"assets/style.css": &fstest.MapFile{
			Data: []byte("body { margin: 0; }"),
		},
		"favicon.ico": &fstest.MapFile{
			Data: []byte("guest-icon"),
		},
	}

	e := setupTestEcho(t, mockFS)

	t.Run("serves index.html at /guest and /guest/", func(t *testing.T) {
		for _, path := range []string{"/guest", "/guest/"} {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			assert.Equal(t, http.StatusOK, rec.Code, "path: %s", path)
			assert.Contains(t, rec.Body.String(), "<div id=\"guest-root\"></div>", "path: %s", path)
			assert.Contains(t, rec.Header().Get("Content-Type"), "text/html", "path: %s", path)
			assert.Equal(t, "no-cache, no-store, must-revalidate", rec.Header().Get("Cache-Control"), "path: %s", path)
		}
	})

	t.Run("serves index.html for extensionless guest SPA routes", func(t *testing.T) {
		routes := []string{"/guest/t/abc1234567890123", "/guest/t/xyz/order", "/guest/menu"}
		for _, r := range routes {
			req := httptest.NewRequest(http.MethodGet, r, nil)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			assert.Equal(t, http.StatusOK, rec.Code, "route: %s", r)
			assert.Contains(t, rec.Body.String(), "<div id=\"guest-root\"></div>", "route: %s", r)
			assert.Equal(t, "no-cache, no-store, must-revalidate", rec.Header().Get("Cache-Control"), "route: %s", r)
		}
	})

	t.Run("serves static assets with immutable cache header", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/guest/assets/app.js", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), "console.log('guest-spa');")
		assert.Equal(t, "public, max-age=31536000, immutable", rec.Header().Get("Cache-Control"))
	})

	t.Run("returns 404 for missing static asset instead of falling back to index.html", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/guest/assets/missing.js", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusNotFound, rec.Code)
		assert.NotContains(t, rec.Body.String(), "<div id=\"guest-root\"></div>")
	})

	t.Run("returns 404 for missing file with extension", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/guest/logo.png", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusNotFound, rec.Code)
		assert.NotContains(t, rec.Body.String(), "<div id=\"guest-root\"></div>")
	})

	t.Run("serves existing root-level static asset under /guest", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/guest/favicon.ico", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "guest-icon", rec.Body.String())
	})

	t.Run("supports HEAD requests for guest SPA routes", func(t *testing.T) {
		for _, path := range []string{"/guest", "/guest/t/abc1234567890123"} {
			req := httptest.NewRequest(http.MethodHead, path, nil)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			assert.Equal(t, http.StatusOK, rec.Code, "path: %s", path)
			assert.Empty(t, rec.Body.String(), "path: %s", path)
			assert.Contains(t, rec.Header().Get("Content-Type"), "text/html", "path: %s", path)
			assert.Equal(t, "no-cache, no-store, must-revalidate", rec.Header().Get("Cache-Control"), "path: %s", path)
		}
	})

	t.Run("does not match /guestbook", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/guestbook", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusNotFound, rec.Code)
		assert.NotContains(t, rec.Body.String(), "<div id=\"guest-root\"></div>")
	})
}

func TestRegisterFS_MissingIndexHTML(t *testing.T) {
	emptyFS := fstest.MapFS{
		".gitkeep": &fstest.MapFile{Data: []byte{}},
	}
	e := echo.New()
	err := guestui.RegisterFS(e, emptyFS)
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodGet, "/guest/t/abc1234567890123", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.Contains(t, rec.Body.String(), "guest frontend build not found")
}

func TestRegisterHandlers_EmbeddedDist(t *testing.T) {
	e := echo.New()
	err := guestui.RegisterHandlers(e)
	require.NoError(t, err)

	// Embedded dist contains .gitkeep when apps/guest hasn't been built; server must still start cleanly.
	req := httptest.NewRequest(http.MethodGet, "/guest/t/abc1234567890123", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	assert.Contains(t, []int{http.StatusOK, http.StatusNotFound}, rec.Code)
}
