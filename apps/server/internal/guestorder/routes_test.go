package guestorder_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/guestorder"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGuestReadsAreRateLimited(t *testing.T) {
	slices := guestorder.NewSlices(nil, nil, nil, nil)
	t.Cleanup(slices.Close)
	e := echo.New()
	slices.RegisterRoutes(e.Group("/api/v1"), auth.NewMiddleware(nil))

	const ip = "192.0.2.1" // httptest.NewRequest's remote address
	// A full cafe behind one address must get through: 100 phones, each polling
	// every 6 s for a minute and also opening the page once.
	for i := range 100 * (10 + 2) {
		require.True(t, slices.ReadLimiter.Allow(ip), "read %d", i+1)
	}
	for slices.ReadLimiter.Allow(ip) {
	}

	for _, path := range []string{"/api/v1/guest/t/tok/menu", "/api/v1/guest/t/tok/status"} {
		rec := httptest.NewRecorder()

		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))

		require.Equal(t, http.StatusTooManyRequests, rec.Code, path)
		assert.Contains(t, rec.Body.String(), `"code":"RATE_LIMITED"`, path)
	}
	assert.True(t, slices.ReadLimiter.Allow("192.0.2.2"), "other addresses are unaffected")
	assert.True(t, slices.WriteLimiter.Allow(ip), "reads must not use up the write allowance")
}

func TestSlicesCloseIsRepeatable(t *testing.T) {
	slices := guestorder.NewSlices(nil, nil, nil, nil)

	slices.Close()
	assert.NotPanics(t, slices.Close)
}
