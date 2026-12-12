//go:build integration

package staff_test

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
	"github.com/Mirai3103/open-pos/apps/server/internal/staff"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const truncateStaffTablesQuery = "TRUNCATE TABLE audit_events, staff_access_sessions, idempotency_keys, staff_operational_roles, staff_identities RESTART IDENTITY CASCADE;"

// setupTestApp registers both the auth and the staff slices, the way
// cmd/api/main.go does, on a clean set of auth tables.
func setupTestApp(t *testing.T) (*echo.Echo, func()) {
	t.Helper()

	db := staffTestDB
	require.NotNil(t, db)
	_, err := db.ExecContext(context.Background(), truncateStaffTablesQuery)
	require.NoError(t, err)

	queries := sqlc.New(db)
	authSlices := auth.NewSlices(db, queries)
	staffSlices := staff.NewSlices(db, queries)

	e := echo.New()
	e.Validator = httpvalidator.New()
	v1 := e.Group("/api/v1")
	authSlices.RegisterRoutes(v1)
	staffSlices.RegisterRoutes(v1, authSlices.Middleware)

	cleanup := func() {
		authSlices.Close()
		_, cleanErr := db.ExecContext(context.Background(), truncateStaffTablesQuery)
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

func doJSONRequest(e *echo.Echo, method, path string, body any, headers map[string]string) *httptest.ResponseRecorder {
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
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func TestStaffAdministrationAndIdempotency(t *testing.T) {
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

	// Sign in as manager
	signInReq := auth.SignInRequest{
		LoginCode: "QL01",
		Pin:       "1234",
	}
	signInRec := doJSONRequest(e, http.MethodPost, "/api/v1/auth/sign-in", signInReq, nil)
	require.Equal(t, http.StatusOK, signInRec.Code)
	mgrToken := parseResponse[auth.SignInResponse](t, signInRec).Data.Token
	mgrHeaders := map[string]string{"Authorization": "Bearer " + mgrToken}

	// 1. Manager creates staff with request_id
	createReqID := uuid.New()
	createStaffPayload := staff.CreateStaffRequest{
		RequestID:   createReqID,
		DisplayName: "Thu Ngân 01",
		LoginCode:   "TN01",
		Enabled:     true,
		Roles:       []string{auth.RoleCashier},
		Pin:         "5678",
		ManagerPin:  "1234",
	}
	recCreate := doJSONRequest(e, http.MethodPost, "/api/v1/staff", createStaffPayload, mgrHeaders)
	assert.Equal(t, http.StatusCreated, recCreate.Code)
	createdStaffRes := parseResponse[staff.StaffDetailResponse](t, recCreate)
	assert.True(t, createdStaffRes.Success)
	staff1ID := createdStaffRes.Data.ID
	assert.NotEqual(t, uuid.Nil, staff1ID)
	assert.Equal(t, "TN01", createdStaffRes.Data.LoginCode)
	assert.True(t, createdStaffRes.Data.Enabled)
	assert.Equal(t, []string{auth.RoleCashier}, createdStaffRes.Data.Roles)

	// 2. Duplicate call with same request_id and payload returns cached response
	recDup := doJSONRequest(e, http.MethodPost, "/api/v1/staff", createStaffPayload, mgrHeaders)
	assert.Equal(t, http.StatusCreated, recDup.Code)
	dupRes := parseResponse[staff.StaffDetailResponse](t, recDup)
	assert.True(t, dupRes.Success)
	assert.Equal(t, staff1ID, dupRes.Data.ID)
	assert.Equal(t, "TN01", dupRes.Data.LoginCode)

	// 3. Duplicate call with same request_id but different payload returns 409 Conflict
	differentPayload := createStaffPayload
	differentPayload.DisplayName = "Thu Ngân Sửa Tên"
	recConflict := doJSONRequest(e, http.MethodPost, "/api/v1/staff", differentPayload, mgrHeaders)
	assert.Equal(t, http.StatusConflict, recConflict.Code)
	conflictRes := parseResponse[any](t, recConflict)
	assert.False(t, conflictRes.Success)
	require.NotNil(t, conflictRes.Error)
	assert.Equal(t, "REQUEST_CONFLICT", conflictRes.Error.Code)

	// 4. Duplicate login code with different request_id returns 409 Conflict
	dupLoginCodePayload := staff.CreateStaffRequest{
		RequestID:   uuid.New(),
		DisplayName: "Thu Ngân Trùng Code",
		LoginCode:   "TN01",
		Enabled:     true,
		Roles:       []string{auth.RoleCashier},
		Pin:         "9999",
		ManagerPin:  "1234",
	}
	recDupLogin := doJSONRequest(e, http.MethodPost, "/api/v1/staff", dupLoginCodePayload, mgrHeaders)
	assert.Equal(t, http.StatusConflict, recDupLogin.Code)

	// 5. Non-manager caller gets 403 Forbidden
	// Sign in as created cashier TN01
	cashierSignIn := auth.SignInRequest{
		LoginCode: "TN01",
		Pin:       "5678",
	}
	cashierSignInRec := doJSONRequest(e, http.MethodPost, "/api/v1/auth/sign-in", cashierSignIn, nil)
	require.Equal(t, http.StatusOK, cashierSignInRec.Code)
	cashierToken := parseResponse[auth.SignInResponse](t, cashierSignInRec).Data.Token
	cashierHeaders := map[string]string{"Authorization": "Bearer " + cashierToken}

	// Non-manager tries staff routes
	recNonMgrMe := doJSONRequest(e, http.MethodGet, "/api/v1/staff/me", nil, cashierHeaders)
	assert.Equal(t, http.StatusForbidden, recNonMgrMe.Code)

	recNonMgrList := doJSONRequest(e, http.MethodGet, "/api/v1/staff", nil, cashierHeaders)
	assert.Equal(t, http.StatusForbidden, recNonMgrList.Code)

	recNonMgrCreate := doJSONRequest(e, http.MethodPost, "/api/v1/staff", createStaffPayload, cashierHeaders)
	assert.Equal(t, http.StatusForbidden, recNonMgrCreate.Code)

	recNonMgrRoles := doJSONRequest(e, http.MethodPut, "/api/v1/staff/"+staff1ID.String()+"/roles", staff.ReplaceStaffRolesRequest{
		RequestID:  uuid.New(),
		Roles:      []string{auth.RoleBarista},
		ManagerPin: "1234",
	}, cashierHeaders)
	assert.Equal(t, http.StatusForbidden, recNonMgrRoles.Code)

	recNonMgrReset := doJSONRequest(e, http.MethodPost, "/api/v1/staff/"+staff1ID.String()+"/reset-pin", staff.ResetStaffPinRequest{
		RequestID:  uuid.New(),
		Pin:        "8888",
		ManagerPin: "1234",
	}, cashierHeaders)
	assert.Equal(t, http.StatusForbidden, recNonMgrReset.Code)

	// 6. Manager calls GET /api/v1/staff/me
	recMgrMe := doJSONRequest(e, http.MethodGet, "/api/v1/staff/me", nil, mgrHeaders)
	assert.Equal(t, http.StatusOK, recMgrMe.Code)
	mgrMeRes := parseResponse[auth.StaffProfileResponse](t, recMgrMe)
	assert.True(t, mgrMeRes.Success)
	assert.Equal(t, "QL01", mgrMeRes.Data.LoginCode)
	assert.Contains(t, mgrMeRes.Data.Roles, auth.RoleManager)

	// 7. Manager calls GET /api/v1/staff
	recMgrList := doJSONRequest(e, http.MethodGet, "/api/v1/staff", nil, mgrHeaders)
	assert.Equal(t, http.StatusOK, recMgrList.Code)
	mgrListRes := parseResponse[[]staff.StaffDetailResponse](t, recMgrList)
	assert.True(t, mgrListRes.Success)
	assert.GreaterOrEqual(t, len(mgrListRes.Data), 2)

	// 8. Manager calls PUT /api/v1/staff/:id/roles
	replaceRolesPayload := staff.ReplaceStaffRolesRequest{
		RequestID:  uuid.New(),
		Roles:      []string{auth.RoleCashier, auth.RoleBarista},
		ManagerPin: "1234",
	}
	recReplace := doJSONRequest(e, http.MethodPut, "/api/v1/staff/"+staff1ID.String()+"/roles", replaceRolesPayload, mgrHeaders)
	assert.Equal(t, http.StatusOK, recReplace.Code)
	replaceRes := parseResponse[staff.StaffDetailResponse](t, recReplace)
	assert.True(t, replaceRes.Success)
	assert.ElementsMatch(t, []string{auth.RoleCashier, auth.RoleBarista}, replaceRes.Data.Roles)

	// 9. Manager calls POST /api/v1/staff/:id/reset-pin
	resetPinPayload := staff.ResetStaffPinRequest{
		RequestID:  uuid.New(),
		Pin:        "8888",
		ManagerPin: "1234",
	}
	recReset := doJSONRequest(e, http.MethodPost, "/api/v1/staff/"+staff1ID.String()+"/reset-pin", resetPinPayload, mgrHeaders)
	assert.Equal(t, http.StatusOK, recReset.Code)
	resetRes := parseResponse[map[string]string](t, recReset)
	assert.True(t, resetRes.Success)

	// Verify TN01 can sign in with new PIN 8888
	recNewPinSignIn := doJSONRequest(e, http.MethodPost, "/api/v1/auth/sign-in", auth.SignInRequest{
		LoginCode: "TN01",
		Pin:       "8888",
	}, nil)
	assert.Equal(t, http.StatusOK, recNewPinSignIn.Code)

	// Verify TN01 cannot sign in with old PIN 5678
	recOldPinSignIn := doJSONRequest(e, http.MethodPost, "/api/v1/auth/sign-in", auth.SignInRequest{
		LoginCode: "TN01",
		Pin:       "5678",
	}, nil)
	assert.Equal(t, http.StatusUnauthorized, recOldPinSignIn.Code)
}

func TestManagerInvariant(t *testing.T) {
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

	// Sign in as manager
	signInReq := auth.SignInRequest{
		LoginCode: "QL01",
		Pin:       "1234",
	}
	signInRec := doJSONRequest(e, http.MethodPost, "/api/v1/auth/sign-in", signInReq, nil)
	require.Equal(t, http.StatusOK, signInRec.Code)
	mgrToken := parseResponse[auth.SignInResponse](t, signInRec).Data.Token
	mgrHeaders := map[string]string{"Authorization": "Bearer " + mgrToken}

	// Get manager ID via /staff/me
	meRec := doJSONRequest(e, http.MethodGet, "/api/v1/staff/me", nil, mgrHeaders)
	require.Equal(t, http.StatusOK, meRec.Code)
	mgr1ID := parseResponse[auth.StaffProfileResponse](t, meRec).Data.ID
	require.NotEqual(t, uuid.Nil, mgr1ID)

	// 1. Attempting to deactivate the only active manager returns 409 Conflict
	deactReq := staff.SetStaffEnabledRequest{
		RequestID:       uuid.New(),
		ExpectedEnabled: true,
		Enabled:         false,
		ManagerPin:      "1234",
	}
	recDeact := doJSONRequest(e, http.MethodPatch, "/api/v1/staff/"+mgr1ID.String()+"/enabled", deactReq, mgrHeaders)
	assert.Equal(t, http.StatusConflict, recDeact.Code)
	deactRes := parseResponse[any](t, recDeact)
	assert.False(t, deactRes.Success)
	require.NotNil(t, deactRes.Error)
	assert.Equal(t, "FINAL_ENABLED_MANAGER_REQUIRED", deactRes.Error.Code)

	// 2. Removing MANAGER role from the only active manager returns 409 Conflict
	removeMgrRoleReq := staff.ReplaceStaffRolesRequest{
		RequestID:  uuid.New(),
		Roles:      []string{auth.RoleCashier},
		ManagerPin: "1234",
	}
	recRemoveRole := doJSONRequest(e, http.MethodPut, "/api/v1/staff/"+mgr1ID.String()+"/roles", removeMgrRoleReq, mgrHeaders)
	assert.Equal(t, http.StatusConflict, recRemoveRole.Code)
	removeRoleRes := parseResponse[any](t, recRemoveRole)
	assert.False(t, removeRoleRes.Success)
	require.NotNil(t, removeRoleRes.Error)
	assert.Equal(t, "FINAL_ENABLED_MANAGER_REQUIRED", removeRoleRes.Error.Code)

	// 3. Adding a second manager allows deactivating the first
	createMgr2Req := staff.CreateStaffRequest{
		RequestID:   uuid.New(),
		DisplayName: "Quản Lý 02",
		LoginCode:   "QL02",
		Enabled:     true,
		Roles:       []string{auth.RoleManager},
		Pin:         "2222",
		ManagerPin:  "1234",
	}
	recCreateMgr2 := doJSONRequest(e, http.MethodPost, "/api/v1/staff", createMgr2Req, mgrHeaders)
	require.Equal(t, http.StatusCreated, recCreateMgr2.Code)

	// Now deactivating the first manager succeeds
	deactFirstMgrReq := staff.SetStaffEnabledRequest{
		RequestID:       uuid.New(),
		ExpectedEnabled: true,
		Enabled:         false,
		ManagerPin:      "1234",
	}
	recDeactSuccess := doJSONRequest(e, http.MethodPatch, "/api/v1/staff/"+mgr1ID.String()+"/enabled", deactFirstMgrReq, mgrHeaders)
	assert.Equal(t, http.StatusOK, recDeactSuccess.Code)
	deactSuccessRes := parseResponse[staff.StaffDetailResponse](t, recDeactSuccess)
	assert.True(t, deactSuccessRes.Success)
	assert.False(t, deactSuccessRes.Data.Enabled)
}

func TestSessionRevocationOnDeactivation(t *testing.T) {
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

	// Sign in as manager
	signInReq := auth.SignInRequest{
		LoginCode: "QL01",
		Pin:       "1234",
	}
	signInRec := doJSONRequest(e, http.MethodPost, "/api/v1/auth/sign-in", signInReq, nil)
	require.Equal(t, http.StatusOK, signInRec.Code)
	mgrToken := parseResponse[auth.SignInResponse](t, signInRec).Data.Token
	mgrHeaders := map[string]string{"Authorization": "Bearer " + mgrToken}

	// Create cashier staff
	createStaffPayload := staff.CreateStaffRequest{
		RequestID:   uuid.New(),
		DisplayName: "Thu Ngân Viên",
		LoginCode:   "TN99",
		Enabled:     true,
		Roles:       []string{auth.RoleCashier},
		Pin:         "1111",
		ManagerPin:  "1234",
	}
	recCreate := doJSONRequest(e, http.MethodPost, "/api/v1/staff", createStaffPayload, mgrHeaders)
	require.Equal(t, http.StatusCreated, recCreate.Code)
	cashierID := parseResponse[staff.StaffDetailResponse](t, recCreate).Data.ID

	// Cashier signs in to get active session
	cashierSignInRec := doJSONRequest(e, http.MethodPost, "/api/v1/auth/sign-in", auth.SignInRequest{
		LoginCode: "TN99",
		Pin:       "1111",
	}, nil)
	require.Equal(t, http.StatusOK, cashierSignInRec.Code)
	cashierToken := parseResponse[auth.SignInResponse](t, cashierSignInRec).Data.Token
	cashierHeaders := map[string]string{"Authorization": "Bearer " + cashierToken}

	// Verify cashier session is active
	recSessBefore := doJSONRequest(e, http.MethodGet, "/api/v1/auth/session", nil, cashierHeaders)
	assert.Equal(t, http.StatusOK, recSessBefore.Code)
	sessBeforeRes := parseResponse[auth.SessionStateResponse](t, recSessBefore)
	assert.True(t, sessBeforeRes.Success)
	assert.Equal(t, auth.SessionStateAuthenticated, sessBeforeRes.Data.State)

	// Manager deactivates cashier
	deactReq := staff.SetStaffEnabledRequest{
		RequestID:       uuid.New(),
		ExpectedEnabled: true,
		Enabled:         false,
		ManagerPin:      "1234",
	}
	recDeact := doJSONRequest(e, http.MethodPatch, "/api/v1/staff/"+cashierID.String()+"/enabled", deactReq, mgrHeaders)
	assert.Equal(t, http.StatusOK, recDeact.Code)
	deactRes := parseResponse[staff.StaffDetailResponse](t, recDeact)
	assert.True(t, deactRes.Success)
	assert.False(t, deactRes.Data.Enabled)

	// Verify cashier session is immediately revoked (GetSession returns signed_out)
	recSessAfter := doJSONRequest(e, http.MethodGet, "/api/v1/auth/session", nil, cashierHeaders)
	assert.Equal(t, http.StatusOK, recSessAfter.Code)
	sessAfterRes := parseResponse[auth.SessionStateResponse](t, recSessAfter)
	assert.True(t, sessAfterRes.Success)
	assert.Equal(t, "signed_out", sessAfterRes.Data.State)

	// Verify protected endpoint immediately rejects cashier token with 401 Unauthorized
	recProtected := doJSONRequest(e, http.MethodPost, "/api/v1/auth/activity", nil, cashierHeaders)
	assert.Equal(t, http.StatusUnauthorized, recProtected.Code)

	// Verify cashier cannot sign in while deactivated (403 Forbidden)
	recDeactivatedSignIn := doJSONRequest(e, http.MethodPost, "/api/v1/auth/sign-in", auth.SignInRequest{
		LoginCode: "TN99",
		Pin:       "1111",
	}, nil)
	assert.Equal(t, http.StatusForbidden, recDeactivatedSignIn.Code)
}

// updateFixture bootstraps manager QL01/1234, signs in, and creates barista BA01/5555.
func updateFixture(t *testing.T, e *echo.Echo) (map[string]string, uuid.UUID, uuid.UUID) {
	t.Helper()
	boot := doJSONRequest(e, http.MethodPost, "/api/v1/auth/bootstrap", auth.BootstrapManagerRequest{
		DisplayName: "Quản Lý", LoginCode: "QL01", Pin: "1234",
	}, nil)
	require.Equal(t, http.StatusCreated, boot.Code)

	signIn := doJSONRequest(e, http.MethodPost, "/api/v1/auth/sign-in", auth.SignInRequest{LoginCode: "QL01", Pin: "1234"}, nil)
	require.Equal(t, http.StatusOK, signIn.Code)
	headers := map[string]string{"Authorization": "Bearer " + parseResponse[auth.SignInResponse](t, signIn).Data.Token}

	me := doJSONRequest(e, http.MethodGet, "/api/v1/staff/me", nil, headers)
	require.Equal(t, http.StatusOK, me.Code)
	managerID := parseResponse[auth.StaffProfileResponse](t, me).Data.ID

	created := doJSONRequest(e, http.MethodPost, "/api/v1/staff", staff.CreateStaffRequest{
		RequestID: uuid.New(), DisplayName: "Pha Chế", LoginCode: "BA01", Enabled: true,
		Roles: []string{auth.RoleBarista}, Pin: "5555", ManagerPin: "1234",
	}, headers)
	require.Equal(t, http.StatusCreated, created.Code)
	baristaID := parseResponse[staff.StaffDetailResponse](t, created).Data.ID

	return headers, managerID, baristaID
}

func updateBody(name, code string, roles []string, pin string) staff.UpdateStaffRequest {
	return staff.UpdateStaffRequest{RequestID: uuid.New(), DisplayName: name, LoginCode: code, Roles: roles, ManagerPin: pin}
}

func TestStaffUpdate(t *testing.T) {
	t.Run("updates name, upper-cased code, and roles; new code signs in", func(t *testing.T) {
		e, cleanup := setupTestApp(t)
		defer cleanup()
		headers, _, baristaID := updateFixture(t, e)

		rec := doJSONRequest(e, http.MethodPatch, "/api/v1/staff/"+baristaID.String(),
			updateBody("  Minh Mới ", " minh ", []string{auth.RoleCashier, auth.RoleBarista}, "1234"), headers)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		got := parseResponse[staff.StaffDetailResponse](t, rec).Data
		assert.Equal(t, "Minh Mới", got.DisplayName)
		assert.Equal(t, "MINH", got.LoginCode)
		assert.ElementsMatch(t, []string{auth.RoleCashier, auth.RoleBarista}, got.Roles)

		list := parseResponse[[]staff.StaffDetailResponse](t, doJSONRequest(e, http.MethodGet, "/api/v1/staff", nil, headers)).Data
		for _, s := range list {
			if s.ID == baristaID {
				assert.ElementsMatch(t, []string{auth.RoleBarista, auth.RoleCashier}, s.Roles)
			}
		}

		signIn := doJSONRequest(e, http.MethodPost, "/api/v1/auth/sign-in", auth.SignInRequest{LoginCode: "MINH", Pin: "5555"}, nil)
		assert.Equal(t, http.StatusOK, signIn.Code)
	})

	t.Run("duplicate login code is a conflict", func(t *testing.T) {
		e, cleanup := setupTestApp(t)
		defer cleanup()
		headers, _, baristaID := updateFixture(t, e)

		rec := doJSONRequest(e, http.MethodPatch, "/api/v1/staff/"+baristaID.String(),
			updateBody("Pha Chế", "ql01", []string{auth.RoleBarista}, "1234"), headers)
		assert.Equal(t, http.StatusConflict, rec.Code)
		assert.Equal(t, "CONFLICT", parseResponse[any](t, rec).Error.Code)
	})

	t.Run("removing MANAGER from the last enabled manager is refused", func(t *testing.T) {
		e, cleanup := setupTestApp(t)
		defer cleanup()
		headers, managerID, _ := updateFixture(t, e)

		rec := doJSONRequest(e, http.MethodPatch, "/api/v1/staff/"+managerID.String(),
			updateBody("Quản Lý", "QL01", []string{auth.RoleCashier}, "1234"), headers)
		assert.Equal(t, http.StatusConflict, rec.Code)
		assert.Equal(t, "FINAL_ENABLED_MANAGER_REQUIRED", parseResponse[any](t, rec).Error.Code)
	})

	t.Run("wrong manager PIN is forbidden", func(t *testing.T) {
		e, cleanup := setupTestApp(t)
		defer cleanup()
		headers, _, baristaID := updateFixture(t, e)

		rec := doJSONRequest(e, http.MethodPatch, "/api/v1/staff/"+baristaID.String(),
			updateBody("Pha Chế", "BA01", []string{auth.RoleBarista}, "9999"), headers)
		assert.Equal(t, http.StatusForbidden, rec.Code)
	})

	t.Run("unknown staff is not found", func(t *testing.T) {
		e, cleanup := setupTestApp(t)
		defer cleanup()
		headers, _, _ := updateFixture(t, e)

		rec := doJSONRequest(e, http.MethodPatch, "/api/v1/staff/"+uuid.New().String(),
			updateBody("Ai Đó", "AIDO", []string{auth.RoleBarista}, "1234"), headers)
		assert.Equal(t, http.StatusNotFound, rec.Code)
	})

	t.Run("same request_id replays the first result", func(t *testing.T) {
		e, cleanup := setupTestApp(t)
		defer cleanup()
		headers, _, baristaID := updateFixture(t, e)

		body := updateBody("Pha Chế 2", "BA02", []string{auth.RoleBarista}, "1234")
		first := doJSONRequest(e, http.MethodPatch, "/api/v1/staff/"+baristaID.String(), body, headers)
		second := doJSONRequest(e, http.MethodPatch, "/api/v1/staff/"+baristaID.String(), body, headers)
		require.Equal(t, http.StatusOK, first.Code)
		assert.Equal(t, http.StatusOK, second.Code)
		assert.JSONEq(t, first.Body.String(), second.Body.String())
	})
}

func TestHTTPWrongManagerPin(t *testing.T) {
	e, cleanup := setupTestApp(t)
	defer cleanup()
	headers, _, _ := updateFixture(t, e)

	rec := doJSONRequest(e, http.MethodPost, "/api/v1/staff", staff.CreateStaffRequest{
		RequestID: uuid.New(), DisplayName: "Thu Ngân", LoginCode: "TN77", Enabled: true,
		Roles: []string{auth.RoleCashier}, Pin: "4321", ManagerPin: "9999",
	}, headers)
	assert.Equal(t, http.StatusForbidden, rec.Code)
	res := parseResponse[any](t, rec)
	require.NotNil(t, res.Error)
	assert.Equal(t, "FORBIDDEN", res.Error.Code)
	assert.Equal(t, "PIN Quản lý không đúng", res.Error.Message)
}

func TestHTTPNonManagerForbidden(t *testing.T) {
	e, cleanup := setupTestApp(t)
	defer cleanup()
	headers, _, _ := updateFixture(t, e)

	// updateFixture's barista signs in with PIN 5555.
	signIn := doJSONRequest(e, http.MethodPost, "/api/v1/auth/sign-in", auth.SignInRequest{LoginCode: "BA01", Pin: "5555"}, nil)
	require.Equal(t, http.StatusOK, signIn.Code)
	baristaHeaders := map[string]string{"Authorization": "Bearer " + parseResponse[auth.SignInResponse](t, signIn).Data.Token}
	_ = headers

	rec := doJSONRequest(e, http.MethodGet, "/api/v1/staff", nil, baristaHeaders)
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Equal(t, "FORBIDDEN", parseResponse[any](t, rec).Error.Code)
}

// The staff commands used to hash PINs into idempotency_keys.request_hash. A
// create and a PIN reset through HTTP must leave no PIN in storage.
func TestHTTPNoPinReachesStorage(t *testing.T) {
	e, cleanup := setupTestApp(t)
	defer cleanup()
	headers, _, baristaID := updateFixture(t, e)

	reset := doJSONRequest(e, http.MethodPost, "/api/v1/staff/"+baristaID.String()+"/reset-pin", staff.ResetStaffPinRequest{
		RequestID: uuid.New(), Pin: "24681357", ManagerPin: "1234",
	}, headers)
	require.Equal(t, http.StatusOK, reset.Code, reset.Body.String())

	assertNoPinStored(t, "24681357")
}

// A body that does not bind (request_id is not a UUID) is a 400 BAD_REQUEST.
func TestStaffInvalidBodyIsBadRequest(t *testing.T) {
	e, cleanup := setupTestApp(t)
	defer cleanup()

	bootRec := doJSONRequest(e, http.MethodPost, "/api/v1/auth/bootstrap",
		auth.BootstrapManagerRequest{DisplayName: "Quản Lý Cửa Hàng", LoginCode: "QL01", Pin: "1234"}, nil)
	require.Equal(t, http.StatusCreated, bootRec.Code)
	signInRec := doJSONRequest(e, http.MethodPost, "/api/v1/auth/sign-in",
		auth.SignInRequest{LoginCode: "QL01", Pin: "1234"}, nil)
	require.Equal(t, http.StatusOK, signInRec.Code)
	headers := map[string]string{"Authorization": "Bearer " + parseResponse[auth.SignInResponse](t, signInRec).Data.Token}

	rec := doJSONRequest(e, http.MethodPost, "/api/v1/staff", map[string]any{"request_id": 1}, headers)
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	res := parseResponse[any](t, rec)
	require.NotNil(t, res.Error)
	assert.Equal(t, "BAD_REQUEST", res.Error.Code)
}

// The staff endpoints answer their own wording for a malformed request, and
// detect faults in the order: actor, path id, body.
func TestStaffMalformedRequestMessages(t *testing.T) {
	e, cleanup := setupTestApp(t)
	defer cleanup()

	bootRec := doJSONRequest(e, http.MethodPost, "/api/v1/auth/bootstrap",
		auth.BootstrapManagerRequest{DisplayName: "Quản Lý Cửa Hàng", LoginCode: "QL01", Pin: "1234"}, nil)
	require.Equal(t, http.StatusCreated, bootRec.Code)
	signInRec := doJSONRequest(e, http.MethodPost, "/api/v1/auth/sign-in",
		auth.SignInRequest{LoginCode: "QL01", Pin: "1234"}, nil)
	require.Equal(t, http.StatusOK, signInRec.Code)
	token := parseResponse[auth.SignInResponse](t, signInRec).Data.Token

	send := func(method, path, raw string) genericResponse[any] {
		req := httptest.NewRequest(method, path, bytes.NewReader([]byte(raw)))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
		res := parseResponse[any](t, rec)
		require.NotNil(t, res.Error)
		assert.Equal(t, "BAD_REQUEST", res.Error.Code)
		return res
	}

	t.Run("bad JSON body", func(t *testing.T) {
		res := send(http.MethodPost, "/api/v1/staff", "{")
		assert.Equal(t, "invalid input data: invalid payload", res.Error.Message)
	})
	t.Run("bad path id", func(t *testing.T) {
		res := send(http.MethodPatch, "/api/v1/staff/not-a-uuid", "{")
		assert.Equal(t, "invalid input data: invalid staff id", res.Error.Message)
	})
	t.Run("missing request_id", func(t *testing.T) {
		res := send(http.MethodPost, "/api/v1/staff", `{"display_name":"A","login_code":"B1","roles":["CASHIER"],"pin":"1234","manager_pin":"1234"}`)
		assert.Equal(t, "invalid input data: field 'request_id' is required", res.Error.Message)
	})
}
