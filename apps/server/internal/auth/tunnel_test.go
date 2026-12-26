package auth_test

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	jsonType   = "application/json"
	goodSignIn = `{"login_code":"QL01","pin":"1234"}`
	badSignIn  = `{"login_code":"QL01","pin":"9999"}`
)

type tunnelFixture struct {
	e       *echo.Echo
	lookups int
	lists   int
}

func newTunnelFixture(t *testing.T, adjust func(*auth.Slices)) *tunnelFixture {
	t.Helper()
	pinHash, err := auth.HashPin("1234")
	require.NoError(t, err)

	f := &tunnelFixture{e: setupEcho()}
	q := &mockAuthQuerier{
		getStaffByLoginCodeFunc: func(_ context.Context, code string) (sqlc.StaffIdentity, error) {
			f.lookups++
			if code != "QL01" {
				return sqlc.StaffIdentity{}, sql.ErrNoRows
			}
			return sqlc.StaffIdentity{ID: uuid.New(), LoginCode: "QL01", PinHash: pinHash, Enabled: true}, nil
		},
		listActiveIdentitiesFunc: func(context.Context) ([]sqlc.ListActiveIdentitiesRow, error) {
			f.lists++
			return []sqlc.ListActiveIdentitiesRow{{DisplayName: "Quản lý", LoginCode: "QL01"}}, nil
		},
	}
	s := auth.NewSlices(nil, nil)
	t.Cleanup(s.Close)
	if adjust != nil {
		adjust(s)
	}
	s.SignIn = auth.NewSignInHandler(q, s.SignInLimiter, s.TunnelSignInLimiter, s.TunnelSignInDailyLimiter)
	s.ListIdentities = auth.NewListIdentitiesHandler(q)
	s.RegisterRoutes(f.e.Group("/api/v1"))
	return f
}

func (f *tunnelFixture) do(method, path, contentType, body string, tunnel bool) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/api/v1/auth"+path, strings.NewReader(body))
	if contentType != "" {
		req.Header.Set(echo.HeaderContentType, contentType)
	}
	if tunnel {
		req.Header.Set(auth.TunnelHeader, "1")
	}
	rec := httptest.NewRecorder()
	f.e.ServeHTTP(rec, req)
	return rec
}

func (f *tunnelFixture) signIn(body string, tunnel bool) int {
	return f.do(http.MethodPost, "/sign-in", jsonType, body, tunnel).Code
}

func TestTunnelSignIn_DoesNotLockLAN(t *testing.T) {
	f := newTunnelFixture(t, nil)
	for range 5 {
		require.Equal(t, http.StatusUnauthorized, f.signIn(badSignIn, true))
	}
	assert.Equal(t, http.StatusTooManyRequests, f.signIn(badSignIn, true))
	assert.Equal(t, http.StatusOK, f.signIn(goodSignIn, false))
}

func TestTunnelSignIn_NotLockedByLAN(t *testing.T) {
	f := newTunnelFixture(t, nil)
	for range 5 {
		require.Equal(t, http.StatusUnauthorized, f.signIn(badSignIn, false))
	}
	assert.Equal(t, http.StatusTooManyRequests, f.signIn(badSignIn, false))
	assert.Equal(t, http.StatusOK, f.signIn(goodSignIn, true))
}

func TestTunnelSignIn_DailyCap(t *testing.T) {
	f := newTunnelFixture(t, func(s *auth.Slices) {
		s.TunnelSignInLimiter = auth.NewRateLimiter(1000, time.Minute)
	})
	for range 20 {
		require.Equal(t, http.StatusUnauthorized, f.signIn(badSignIn, true))
	}
	assert.Equal(t, http.StatusTooManyRequests, f.signIn(goodSignIn, true))
}

func TestTunnelSignIn_SuccessResetsOnlyTunnelCounters(t *testing.T) {
	f := newTunnelFixture(t, nil)
	for range 4 {
		require.Equal(t, http.StatusUnauthorized, f.signIn(badSignIn, false))
		require.Equal(t, http.StatusUnauthorized, f.signIn(badSignIn, true))
	}
	require.Equal(t, http.StatusOK, f.signIn(goodSignIn, true))
	assert.Equal(t, http.StatusUnauthorized, f.signIn(badSignIn, true), "tunnel counter was reset")

	assert.Equal(t, http.StatusUnauthorized, f.signIn(badSignIn, false))
	assert.Equal(t, http.StatusTooManyRequests, f.signIn(badSignIn, false), "LAN counter must be untouched")
}

func TestTunnelSignIn_RejectsUncountableBodies(t *testing.T) {
	xml := `<SignInRequest><LoginCode>QL01</LoginCode><Pin>1234</Pin></SignInRequest>`
	cases := map[string]struct{ contentType, body string }{
		"xml":                {"application/xml", xml},
		"json body as xml":   {"text/xml", goodSignIn},
		"no content type":    {"", goodSignIn},
		"missing login code": {jsonType, `{"pin":"1234"}`},
		"malformed":          {jsonType, `{"login_code":`},
		"oversized":          {jsonType, `{"login_code":"QL01","pin":"1234","x":"` + strings.Repeat("a", 8192) + `"}`},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := newTunnelFixture(t, nil)
			rec := f.do(http.MethodPost, "/sign-in", tc.contentType, tc.body, true)
			assert.Equal(t, http.StatusBadRequest, rec.Code)
			assert.Zero(t, f.lookups, "no PIN attempt may happen")
		})
	}
}

func TestTunnelIdentities_Empty(t *testing.T) {
	f := newTunnelFixture(t, nil)
	rec := f.do(http.MethodGet, "/identities", "", "", true)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"data":[]`)
	assert.Zero(t, f.lists)

	rec = f.do(http.MethodGet, "/identities", "", "", false)
	assert.Contains(t, rec.Body.String(), "QL01")
}
