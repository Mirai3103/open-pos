package main

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/guestui"
	"github.com/Mirai3103/open-pos/apps/server/internal/webui"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	bigText   = strings.Repeat("const drink = 'cà phê sữa đá';\n", 200)
	smallText = "const ok = true;\n"
	builtAt   = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
)

func spaFS() fstest.MapFS {
	file := func(data string) *fstest.MapFile {
		return &fstest.MapFile{Data: []byte(data), ModTime: builtAt}
	}
	return fstest.MapFS{
		"index.html":         file("<!doctype html><!--" + bigText + "-->"),
		"assets/app.js":      file(bigText),
		"assets/app.css":     file(bigText),
		"assets/tiny.js":     file(smallText),
		"assets/font.woff":   file(bigText),
		"assets/font.woff2":  file(bigText),
		"assets/picture.png": file(bigText),
	}
}

// newCompressionServer serves both SPAs and a few API shapes behind the
// production compression middleware.
func newCompressionServer(t *testing.T) *httptest.Server {
	t.Helper()
	e := echo.New()
	configureGzip(e)

	json := func(c echo.Context) error {
		c.Response().Header().Set(echo.HeaderCacheControl, "no-store")
		return c.JSON(http.StatusOK, map[string]string{"data": bigText})
	}
	e.GET("/api/v1/big", json)
	e.GET("/api/v1/changes", json)
	e.GET("/api/v1/small", func(c echo.Context) error { return c.JSON(http.StatusOK, map[string]bool{"ok": true}) })
	e.GET("/api/v1/empty", func(c echo.Context) error { return c.NoContent(http.StatusNoContent) })
	e.GET("/media/catalog/drink.webp", func(c echo.Context) error {
		return c.Blob(http.StatusOK, "image/webp", []byte(bigText))
	})
	require.NoError(t, guestui.RegisterFS(e, spaFS()))
	require.NoError(t, webui.RegisterFS(e, spaFS()))

	srv := httptest.NewServer(e)
	t.Cleanup(srv.Close)
	return srv
}

// fetch performs a request without the client's transparent decompression, so
// the test sees what went over the wire.
func fetch(t *testing.T, srv *httptest.Server, method, path string, header map[string]string) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, srv.URL+path, nil)
	require.NoError(t, err)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	client := &http.Client{
		Transport:     &http.Transport{DisableCompression: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	res, err := client.Do(req)
	require.NoError(t, err)
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	require.NoError(t, err, "a stale Content-Length truncates or breaks the body")
	return res, body
}

func gunzip(t *testing.T, body []byte) string {
	t.Helper()
	r, err := gzip.NewReader(bytes.NewReader(body))
	require.NoError(t, err)
	out, err := io.ReadAll(r)
	require.NoError(t, err)
	return string(out)
}

func TestGzipCompressesLargeResponses(t *testing.T) {
	srv := newCompressionServer(t)

	const noCache = "no-cache, no-store, must-revalidate"
	const immutable = "public, max-age=31536000, immutable"
	index := "<!doctype html><!--" + bigText + "-->"

	for path, want := range map[string]struct{ body, cacheControl string }{
		"/assets/app.js":        {bigText, immutable},
		"/assets/app.css":       {bigText, immutable},
		"/guest/assets/app.js":  {bigText, immutable},
		"/guest/assets/app.css": {bigText, immutable},
		"/":                     {index, noCache},
		"/tables":               {index, noCache},
		"/guest/t/abc123":       {index, noCache},
		"/api/v1/big":           {"", "no-store"},
	} {
		t.Run(path, func(t *testing.T) {
			res, body := fetch(t, srv, http.MethodGet, path, map[string]string{"Accept-Encoding": "gzip, deflate"})

			require.Equal(t, http.StatusOK, res.StatusCode)
			assert.Equal(t, "gzip", res.Header.Get("Content-Encoding"))
			assert.Contains(t, res.Header.Values("Vary"), "Accept-Encoding")
			assert.Equal(t, want.cacheControl, res.Header.Get("Cache-Control"))
			if res.ContentLength >= 0 {
				assert.Equal(t, int64(len(body)), res.ContentLength)
			}
			plain := gunzip(t, body)
			assert.Less(t, len(body), len(plain))
			if want.body != "" {
				assert.Equal(t, want.body, plain)
			} else {
				assert.Contains(t, plain, `"data":`)
			}
		})
	}
}

func TestGzipLeavesResponsesIdentity(t *testing.T) {
	srv := newCompressionServer(t)
	gz := map[string]string{"Accept-Encoding": "gzip"}

	t.Run("client without Accept-Encoding", func(t *testing.T) {
		res, body := fetch(t, srv, http.MethodGet, "/assets/app.js", nil)

		assert.Empty(t, res.Header.Get("Content-Encoding"))
		assert.Contains(t, res.Header.Values("Vary"), "Accept-Encoding", "a shared cache must still key on it")
		assert.Equal(t, bigText, string(body))
		assert.Equal(t, int64(len(bigText)), res.ContentLength)
	})

	for name, tc := range map[string]struct {
		path, body string
	}{
		"small static file": {"/assets/tiny.js", smallText},
		"small JSON":        {"/api/v1/small", "{\"ok\":true}\n"},
		"woff":              {"/assets/font.woff", bigText},
		"woff2":             {"/assets/font.woff2", bigText},
		"png from guest":    {"/guest/assets/picture.png", bigText},
		"media":             {"/media/catalog/drink.webp", bigText},
	} {
		t.Run(name, func(t *testing.T) {
			res, body := fetch(t, srv, http.MethodGet, tc.path, gz)

			require.Equal(t, http.StatusOK, res.StatusCode)
			assert.Empty(t, res.Header.Get("Content-Encoding"))
			assert.Equal(t, tc.body, string(body))
		})
	}

	t.Run("long poll", func(t *testing.T) {
		res, _ := fetch(t, srv, http.MethodGet, "/api/v1/changes", gz)

		assert.Empty(t, res.Header.Get("Content-Encoding"))
	})

	t.Run("range request", func(t *testing.T) {
		res, body := fetch(t, srv, http.MethodGet, "/assets/app.js",
			map[string]string{"Accept-Encoding": "gzip", "Range": "bytes=0-1999"})

		require.Equal(t, http.StatusPartialContent, res.StatusCode)
		assert.Empty(t, res.Header.Get("Content-Encoding"))
		assert.Equal(t, bigText[:2000], string(body))
	})

	for _, path := range []string{"/assets/app.js", "/guest/assets/app.js", "/guest/t/abc123", "/tables"} {
		t.Run("HEAD "+path, func(t *testing.T) {
			res, body := fetch(t, srv, http.MethodHead, path, gz)

			require.Equal(t, http.StatusOK, res.StatusCode)
			assert.Empty(t, res.Header.Get("Content-Encoding"))
			assert.Empty(t, body)
		})
	}

	t.Run("304 not modified", func(t *testing.T) {
		res, body := fetch(t, srv, http.MethodGet, "/assets/app.js", map[string]string{
			"Accept-Encoding": "gzip", "If-Modified-Since": builtAt.Format(http.TimeFormat),
		})

		require.Equal(t, http.StatusNotModified, res.StatusCode)
		assert.Empty(t, res.Header.Get("Content-Encoding"))
		assert.Empty(t, body)
	})

	t.Run("204 no content", func(t *testing.T) {
		res, body := fetch(t, srv, http.MethodGet, "/api/v1/empty", gz)

		require.Equal(t, http.StatusNoContent, res.StatusCode)
		assert.Empty(t, res.Header.Get("Content-Encoding"))
		assert.Empty(t, body)
	})

	t.Run("not found", func(t *testing.T) {
		res, body := fetch(t, srv, http.MethodGet, "/assets/missing.js", gz)

		require.Equal(t, http.StatusNotFound, res.StatusCode)
		assert.Empty(t, res.Header.Get("Content-Encoding"))
		assert.JSONEq(t, `{"message":"Not Found"}`, string(body))
	})
}
