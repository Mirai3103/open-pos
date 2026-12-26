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
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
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

// pinFixture serves an authenticated route that checks another person's PIN,
// as refunds and cash movements do for the approving manager.
func newPINFixture(t *testing.T) (try func(pin string, tunnel bool) int, s *auth.Slices) {
	t.Helper()
	pinHash, err := auth.HashPin("1234")
	require.NoError(t, err)
	f := newTunnelFixture(t, func(created *auth.Slices) {
		s = created
		s.Middleware = auth.NewMiddleware(&mockMiddlewareStore{
			getSessionByTokenHashFunc: func(context.Context, string) (sqlc.GetSessionByTokenHashRow, error) {
				return sqlc.GetSessionByTokenHashRow{
					SessionID: uuid.New(), StaffIdentityID: uuid.New(), IdentityEnabled: true,
					SessionState: auth.SessionStateActive, LastHumanActivityAt: time.Now().UTC(), ExpiresAt: time.Now().UTC().Add(time.Hour),
				}, nil
			},
			getStaffRolesFunc: func(context.Context, uuid.UUID) ([]string, error) { return []string{auth.RoleCashier}, nil },
		}, s.TunnelSignInLimiter, s.TunnelSignInDailyLimiter)
	})
	f.e.POST("/api/v1/auth/approve", func(c echo.Context) error {
		ok, err := auth.CheckPIN(c.Request().Context(), "ql01 ", pinHash, c.QueryParam("pin"))
		if err != nil {
			return response.Error(c, err)
		}
		if !ok {
			return c.NoContent(http.StatusForbidden)
		}
		return c.NoContent(http.StatusOK)
	}, s.Middleware.RequireAuth())
	return func(pin string, tunnel bool) int {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/approve?pin="+pin, nil)
		req.Header.Set(echo.HeaderAuthorization, "Bearer t")
		if tunnel {
			req.Header.Set(auth.TunnelHeader, "1")
		}
		rec := httptest.NewRecorder()
		f.e.ServeHTTP(rec, req)
		return rec.Code
	}, s
}

func TestTunnelPINCheck_IsLimitedAndSharedWithSignIn(t *testing.T) {
	try, s := newPINFixture(t)
	for range 5 {
		require.Equal(t, http.StatusForbidden, try("9999", true))
	}
	assert.Equal(t, http.StatusTooManyRequests, try("1234", true), "even the right PIN must wait")
	assert.False(t, s.TunnelSignInLimiter.Allow("sign-in:QL01"), "guesses must count against sign-in too")
	assert.Equal(t, http.StatusOK, try("1234", false), "the shop itself is unaffected")
}

func TestLANPINCheck_IsNotLimited(t *testing.T) {
	try, _ := newPINFixture(t)
	for range 30 {
		require.Equal(t, http.StatusForbidden, try("9999", false))
	}
	assert.Equal(t, http.StatusOK, try("1234", true))
}

func TestTunnelPINCheck_SuccessResets(t *testing.T) {
	try, _ := newPINFixture(t)
	for range 3 {
		for range 4 {
			require.Equal(t, http.StatusForbidden, try("9999", true))
		}
		require.Equal(t, http.StatusOK, try("1234", true))
	}
}

func TestTunnelSignIn_RejectsOverlongCode(t *testing.T) {
	f := newTunnelFixture(t, nil)
	assert.Equal(t, http.StatusBadRequest, f.signIn(`{"login_code":"`+strings.Repeat("A", 25)+`","pin":"1234"}`, true))
}

func TestRateLimiter_MaxKeys(t *testing.T) {
	r := auth.NewRateLimiter(5, time.Hour).WithMaxKeys(2)
	assert.True(t, r.Allow("a"))
	assert.True(t, r.Allow("b"))
	assert.False(t, r.Allow("c"), "a flood of new codes must not grow memory")
	assert.True(t, r.Allow("a"))
	r.Reset("b")
	assert.True(t, r.Allow("c"))
}
