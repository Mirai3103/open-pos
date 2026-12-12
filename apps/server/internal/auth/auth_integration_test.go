//go:build integration

package auth_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/httpvalidator"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const truncateAuthTablesQuery = "TRUNCATE TABLE staff_access_sessions, idempotency_keys, staff_operational_roles, staff_identities RESTART IDENTITY CASCADE;"

func setupTestApp(t *testing.T) (*echo.Echo, func()) {
	t.Helper()

	db := authTestDB
	require.NotNil(t, db)
	ctx := context.Background()

	// Clean tables before test suite
	_, err := db.ExecContext(ctx, truncateAuthTablesQuery)
	require.NoError(t, err)

	queries := sqlc.New(db)
	slices := auth.NewSlices(db, queries)

	e := echo.New()
	e.Validator = httpvalidator.New()

	v1 := e.Group("/api/v1")
	slices.RegisterRoutes(v1)

	cleanup := func() {
		_, cleanErr := db.ExecContext(context.Background(), truncateAuthTablesQuery)
		assert.NoError(t, cleanErr)
	}

	return e, cleanup
}

type genericResponse[T any] struct {
	Success bool               `json:"success"`
	Data    T                  `json:"data"`
	Error   *response.APIError `json:"error"`
}

func parseResponse[T any](t *testing.T, rec *httptest.ResponseRecorder) genericResponse[T] {
	t.Helper()
	var res genericResponse[T]
	err := json.Unmarshal(rec.Body.Bytes(), &res)
	require.NoError(t, err, "failed to unmarshal JSON response (status=%d): %s", rec.Code, rec.Body.String())
	return res
}

func doJSONRequest(e *echo.Echo, method, path string, body any, headers map[string]string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	var bodyReader io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		bodyReader = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, bodyReader)
	if body != nil {
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func getCookieByName(rec *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func TestBootstrapManager(t *testing.T) {
	e, cleanup := setupTestApp(t)
	defer cleanup()

	// 1. First call creates manager (201 Created)
	reqBody := auth.BootstrapManagerRequest{
		DisplayName: "Quản Lý Cửa Hàng",
		LoginCode:   "QL01",
		Pin:         "1234",
	}
	rec := doJSONRequest(e, http.MethodPost, "/api/v1/auth/bootstrap", reqBody, nil)
	assert.Equal(t, http.StatusCreated, rec.Code)

	res := parseResponse[auth.StaffProfileResponse](t, rec)
	assert.True(t, res.Success)
	assert.Equal(t, "Quản Lý Cửa Hàng", res.Data.DisplayName)
	assert.Equal(t, "QL01", res.Data.LoginCode)
	assert.True(t, res.Data.Enabled)
	assert.Contains(t, res.Data.Roles, auth.RoleManager)
	assert.Contains(t, res.Data.Capabilities, "staff.administer")
	assert.NotEqual(t, uuid.Nil, res.Data.ID)

	// 2. Second call returns 409 Conflict
	secondReq := auth.BootstrapManagerRequest{
		DisplayName: "Quản Lý Thứ Hai",
		LoginCode:   "QL02",
		Pin:         "5678",
	}
	rec2 := doJSONRequest(e, http.MethodPost, "/api/v1/auth/bootstrap", secondReq, nil)
	assert.Equal(t, http.StatusConflict, rec2.Code)

	res2 := parseResponse[any](t, rec2)
	assert.False(t, res2.Success)
	require.NotNil(t, res2.Error)
	assert.Equal(t, "CONFLICT", res2.Error.Code)
}

func TestSignInAndSession(t *testing.T) {
	e, cleanup := setupTestApp(t)
	defer cleanup()

	// Setup: bootstrap manager
	bootReq := auth.BootstrapManagerRequest{
		DisplayName: "Quản Lý Cửa Hàng",
		LoginCode:   "QL01",
		Pin:         "1234",
	}
	bootRec := doJSONRequest(e, http.MethodPost, "/api/v1/auth/bootstrap", bootReq, nil)
	require.Equal(t, http.StatusCreated, bootRec.Code)

	// 1. Incorrect PIN returns 401 Unauthorized
	badSignIn := auth.SignInRequest{
		LoginCode: "QL01",
		Pin:       "9999",
	}
	recBad := doJSONRequest(e, http.MethodPost, "/api/v1/auth/sign-in", badSignIn, nil)
	assert.Equal(t, http.StatusUnauthorized, recBad.Code)
	badRes := parseResponse[any](t, recBad)
	assert.False(t, badRes.Success)
	require.NotNil(t, badRes.Error)
	assert.Equal(t, "UNAUTHORIZED", badRes.Error.Code)

	// 2. Correct PIN returns 200 with token and staff_session_token cookie
	goodSignIn := auth.SignInRequest{
		LoginCode: "QL01",
		Pin:       "1234",
	}
	recGood := doJSONRequest(e, http.MethodPost, "/api/v1/auth/sign-in", goodSignIn, nil)
	assert.Equal(t, http.StatusOK, recGood.Code)

	goodRes := parseResponse[auth.SignInResponse](t, recGood)
	assert.True(t, goodRes.Success)
	token := goodRes.Data.Token
	assert.NotEmpty(t, token)
	assert.Equal(t, "QL01", goodRes.Data.Staff.LoginCode)

	// Verify cookie
	sessionCookie := getCookieByName(recGood, auth.SessionCookieName)
	require.NotNil(t, sessionCookie, "staff_session_token cookie must be present")
	assert.Equal(t, token, sessionCookie.Value)
	assert.True(t, sessionCookie.HttpOnly)

	// 3. GET /api/v1/auth/session with Bearer token
	recBearer := doJSONRequest(e, http.MethodGet, "/api/v1/auth/session", nil, map[string]string{
		"Authorization": "Bearer " + token,
	})
	assert.Equal(t, http.StatusOK, recBearer.Code)
	sessBearerRes := parseResponse[auth.SessionStateResponse](t, recBearer)
	assert.True(t, sessBearerRes.Success)
	assert.Equal(t, auth.SessionStateAuthenticated, sessBearerRes.Data.State)
	assert.Equal(t, "QL01", sessBearerRes.Data.LoginCode)

	// 4. GET /api/v1/auth/session with cookie
	recCookie := doJSONRequest(e, http.MethodGet, "/api/v1/auth/session", nil, nil, sessionCookie)
	assert.Equal(t, http.StatusOK, recCookie.Code)
	sessCookieRes := parseResponse[auth.SessionStateResponse](t, recCookie)
	assert.True(t, sessCookieRes.Success)
	assert.Equal(t, auth.SessionStateAuthenticated, sessCookieRes.Data.State)
	assert.Equal(t, "QL01", sessCookieRes.Data.LoginCode)

	// 5. GET /api/v1/auth/session without token (returns signed_out)
	recNone := doJSONRequest(e, http.MethodGet, "/api/v1/auth/session", nil, nil)
	assert.Equal(t, http.StatusOK, recNone.Code)
	sessNoneRes := parseResponse[auth.SessionStateResponse](t, recNone)
	assert.True(t, sessNoneRes.Success)
	assert.Equal(t, "signed_out", sessNoneRes.Data.State)

	// 6. GET /api/v1/auth/identities
	recIdentities := doJSONRequest(e, http.MethodGet, "/api/v1/auth/identities", nil, nil)
	assert.Equal(t, http.StatusOK, recIdentities.Code)
	identitiesRes := parseResponse[[]auth.IdentitySummaryResponse](t, recIdentities)
	assert.True(t, identitiesRes.Success)
	require.NotEmpty(t, identitiesRes.Data)
	assert.Equal(t, "QL01", identitiesRes.Data[0].LoginCode)
	assert.Equal(t, "Quản Lý Cửa Hàng", identitiesRes.Data[0].DisplayName)
}

func TestSessionLockAndUnlock(t *testing.T) {
	e, cleanup := setupTestApp(t)
	defer cleanup()

	// Bootstrap & sign in
	bootReq := auth.BootstrapManagerRequest{
		DisplayName: "Quản Lý Cửa Hàng",
		LoginCode:   "QL01",
		Pin:         "1234",
	}
	bootRec := doJSONRequest(e, http.MethodPost, "/api/v1/auth/bootstrap", bootReq, nil)
	require.Equal(t, http.StatusCreated, bootRec.Code)

	signInReq := auth.SignInRequest{
		LoginCode: "QL01",
		Pin:       "1234",
	}
	signInRec := doJSONRequest(e, http.MethodPost, "/api/v1/auth/sign-in", signInReq, nil)
	require.Equal(t, http.StatusOK, signInRec.Code)
	signInRes := parseResponse[auth.SignInResponse](t, signInRec)
	token := signInRes.Data.Token
	sessionCookie := getCookieByName(signInRec, auth.SessionCookieName)
	authHeaders := map[string]string{"Authorization": "Bearer " + token}

	// 1. POST /api/v1/auth/lock
	recLock := doJSONRequest(e, http.MethodPost, "/api/v1/auth/lock", nil, authHeaders)
	assert.Equal(t, http.StatusOK, recLock.Code)
	lockRes := parseResponse[map[string]string](t, recLock)
	assert.True(t, lockRes.Success)
	assert.Equal(t, auth.SessionStateLocked, lockRes.Data["state"])

	// 2. Verify locked state on session
	recSessionLocked := doJSONRequest(e, http.MethodGet, "/api/v1/auth/session", nil, authHeaders)
	assert.Equal(t, http.StatusOK, recSessionLocked.Code)
	sessLockedRes := parseResponse[auth.SessionStateResponse](t, recSessionLocked)
	assert.True(t, sessLockedRes.Success)
	assert.Equal(t, auth.SessionStateLocked, sessLockedRes.Data.State)

	// 3. Protected endpoints reject with 403 Forbidden while session is locked
	recActivityLocked := doJSONRequest(e, http.MethodPost, "/api/v1/auth/activity", nil, authHeaders)
	assert.Equal(t, http.StatusForbidden, recActivityLocked.Code)

	recWorkspaceLocked := doJSONRequest(e, http.MethodPost, "/api/v1/auth/workspace", auth.DeclareWorkspaceRequest{
		Workspace: auth.WorkspaceManager,
	}, authHeaders)
	assert.Equal(t, http.StatusForbidden, recWorkspaceLocked.Code)

	// 4. Unlock with wrong PIN returns 401 Unauthorized
	recUnlockBad := doJSONRequest(e, http.MethodPost, "/api/v1/auth/unlock", auth.UnlockRequest{
		Pin: "9999",
	}, authHeaders)
	assert.Equal(t, http.StatusUnauthorized, recUnlockBad.Code)

	// 5. Unlock with correct PIN succeeds and reactivates session
	recUnlockGood := doJSONRequest(e, http.MethodPost, "/api/v1/auth/unlock", auth.UnlockRequest{
		Pin: "1234",
	}, authHeaders)
	assert.Equal(t, http.StatusOK, recUnlockGood.Code)
	unlockRes := parseResponse[auth.SignInResponse](t, recUnlockGood)
	assert.True(t, unlockRes.Success)
	assert.Equal(t, token, unlockRes.Data.Token)

	recSessionUnlocked := doJSONRequest(e, http.MethodGet, "/api/v1/auth/session", nil, authHeaders)
	assert.Equal(t, http.StatusOK, recSessionUnlocked.Code)
	sessUnlockedRes := parseResponse[auth.SessionStateResponse](t, recSessionUnlocked)
	assert.True(t, sessUnlockedRes.Success)
	assert.Equal(t, auth.SessionStateAuthenticated, sessUnlockedRes.Data.State)

	// 6. Workspace declaration
	recWorkspace := doJSONRequest(e, http.MethodPost, "/api/v1/auth/workspace", auth.DeclareWorkspaceRequest{
		Workspace: auth.WorkspaceManager,
	}, authHeaders)
	assert.Equal(t, http.StatusOK, recWorkspace.Code)
	wsRes := parseResponse[map[string]string](t, recWorkspace)
	assert.True(t, wsRes.Success)
	assert.Equal(t, auth.WorkspaceManager, wsRes.Data["workspace"])

	recSessionWS := doJSONRequest(e, http.MethodGet, "/api/v1/auth/session", nil, authHeaders)
	sessWSRes := parseResponse[auth.SessionStateResponse](t, recSessionWS)
	assert.True(t, sessWSRes.Success)
	require.NotNil(t, sessWSRes.Data.Workspace)
	assert.Equal(t, auth.WorkspaceManager, *sessWSRes.Data.Workspace)

	// 7. Activity recording
	recActivity := doJSONRequest(e, http.MethodPost, "/api/v1/auth/activity", nil, authHeaders)
	assert.Equal(t, http.StatusOK, recActivity.Code)
	actRes := parseResponse[map[string]bool](t, recActivity)
	assert.True(t, actRes.Success)
	assert.True(t, actRes.Data["recorded"])

	// 8. Sign-out clears session and cookie
	recSignOut := doJSONRequest(e, http.MethodPost, "/api/v1/auth/sign-out", nil, authHeaders, sessionCookie)
	assert.Equal(t, http.StatusOK, recSignOut.Code)
	signOutRes := parseResponse[map[string]string](t, recSignOut)
	assert.True(t, signOutRes.Success)
	assert.Equal(t, "signed_out", signOutRes.Data["state"])

	clearedCookie := getCookieByName(recSignOut, auth.SessionCookieName)
	require.NotNil(t, clearedCookie)
	assert.Equal(t, "", clearedCookie.Value)
	assert.True(t, clearedCookie.MaxAge < 0)

	// Verify session is now signed out
	recSessionSignedOut := doJSONRequest(e, http.MethodGet, "/api/v1/auth/session", nil, authHeaders)
	assert.Equal(t, http.StatusOK, recSessionSignedOut.Code)
	sessSignedOutRes := parseResponse[auth.SessionStateResponse](t, recSessionSignedOut)
	assert.True(t, sessSignedOutRes.Success)
	assert.Equal(t, "signed_out", sessSignedOutRes.Data.State)

	// Verify protected endpoint rejects revoked session with 401 Unauthorized
	recActivityAfterSignOut := doJSONRequest(e, http.MethodPost, "/api/v1/auth/activity", nil, authHeaders)
	assert.Equal(t, http.StatusUnauthorized, recActivityAfterSignOut.Code)
}
