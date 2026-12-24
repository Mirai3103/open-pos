package main

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
)

func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return &buf
}

func TestRequestLogger(t *testing.T) {
	const token = "s3cretTableTok12"

	newServer := func() *echo.Echo {
		e := echo.New()
		configureRequestLogger(e)
		answer := func(c echo.Context) error {
			if c.QueryParam("fail") != "" {
				return c.NoContent(http.StatusNotFound)
			}
			return c.NoContent(http.StatusOK)
		}
		e.GET("/api/v1/guest/t/:token/menu", answer)
		e.GET("/api/v1/guest/t/:token/status", answer)
		e.GET("/api/v1/changes", answer)
		e.GET("/guest/*", answer)
		e.GET("/api/v1/guest/t/:token/boom", func(c echo.Context) error {
			return echo.NewHTTPError(http.StatusTeapot, "failed on "+c.Request().RequestURI)
		})
		return e
	}

	for name, tc := range map[string]struct {
		target string
		logged string // the uri the log carries; empty means nothing is logged
	}{
		"guest menu":            {"/api/v1/guest/t/" + token + "/menu", "/api/v1/guest/t/:token/menu"},
		"guest SPA page":        {"/guest/t/" + token, "/guest/t/:token"},
		"SPA page, query":       {"/guest/t/" + token + "/?utm=qr", "/guest/t/:token/?utm=qr"},
		"doubled slashes":       {"/guest//t//" + token, "/guest//t//:token"},
		"wrong letter case":     {"/Guest/T/" + token, "/Guest/T/:token"},
		"unmatched guest path":  {"/api/v1/guest/t/" + token + "/nope", "/api/v1/guest/t/:token/nope"},
		"token inside query":    {"/api/v1/changes?fail=1&from=/guest/t/" + token, "/api/v1/changes?fail=1&from=/guest/t/:token"},
		"error branch":          {"/api/v1/guest/t/" + token + "/boom", "/api/v1/guest/t/:token/boom"},
		"encoded letter":        {"/guest/%74/" + token, "/guest/t/:token"},
		"encoded slashes":       {"/guest%2Ft%2F" + token, "/guest/t/:token"},
		"encoded twice":         {"/guest%252Ft%252F" + token, "/guest/t/:token"},
		"dot segment":           {"/guest/t/./" + token, "/guest/t/:token"},
		"parent segment":        {"/guest/t/a/../" + token, "/guest/t/:token"},
		"parent before token":   {"/guest/x/../t/" + token, "/guest/t/:token"},
		"encoded dot segment":   {"/guest/%74/%2E/" + token, "/guest/t/:token"},
		"encoded url in query":  {"/guest?next=%2Fguest%2Ft%2F" + token, "/guest?next=/guest/t/:token"},
		"other encoded path":    {"/guest/x%20y?fail=1", "/guest/x%20y?fail=1"},
		"status poll success":   {"/api/v1/guest/t/" + token + "/status", ""},
		"status poll failure":   {"/api/v1/guest/t/" + token + "/status?fail=1", "/api/v1/guest/t/:token/status?fail=1"},
		"change signal success": {"/api/v1/changes", ""},
		"change signal failure": {"/api/v1/changes?fail=1", "/api/v1/changes?fail=1"},
	} {
		t.Run(name, func(t *testing.T) {
			log := captureLog(t)

			newServer().ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, tc.target, nil))

			assert.NotContains(t, log.String(), token)
			if tc.logged == "" {
				assert.Empty(t, log.String())
				return
			}
			assert.Contains(t, log.String(), `"uri":"`+tc.logged+`"`)
		})
	}
}
