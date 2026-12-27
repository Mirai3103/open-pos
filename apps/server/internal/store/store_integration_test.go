//go:build integration

package store_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/httpvalidator"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/store"
	"github.com/Mirai3103/open-pos/apps/server/internal/testdb/fixtures"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func seedActor(t *testing.T, q *sqlc.Queries, roles ...string) command.Actor {
	t.Helper()
	return fixtures.Actor(t, q, roles...)
}

func countProfileAudits(t *testing.T, actor command.Actor) int {
	t.Helper()
	var n int
	require.NoError(t, storeTestDB.QueryRow(`SELECT count(*) FROM audit_events
		WHERE event_type = $1 AND actor_id = $2`, store.EventProfileUpdated, actor.StaffID).Scan(&n))
	return n
}

func fullCommand() store.UpdateProfileCommand {
	return store.UpdateProfileCommand{
		RequestID:      uuid.New(),
		StoreName:      "  Quán Mây  ",
		Address:        "12 Lý Tự Trọng",
		Hotline:        "0987 654 321",
		TransferPrefix: "qm",
		VietQR: &store.VietQRInput{
			BankBIN: "970422", AccountNumber: "0987 654 321", AccountName: "Nguyễn Thu Ngân",
		},
	}
}

func resetProfile(t *testing.T, s *store.Slices, manager command.Actor) {
	t.Helper()
	_, _, err := s.Update.Handle(context.Background(), manager, store.UpdateProfileCommand{
		RequestID: uuid.New(), StoreName: "The MAY Coffee", TransferPrefix: "MAY",
	})
	require.NoError(t, err)
}

func TestSeededProfileIsReadable(t *testing.T) {
	q := sqlc.New(storeTestDB)
	s := store.NewSlices(storeTestDB, q)
	resetProfile(t, s, seedActor(t, q, auth.RoleManager))

	got, err := s.Get.Handle(context.Background(), seedActor(t, q, auth.RoleCashier))
	require.NoError(t, err)
	assert.Equal(t, "The MAY Coffee", got.StoreName)
	assert.Equal(t, "MAY", got.TransferPrefix)
	assert.Nil(t, got.VietQR)

	public, err := s.PublicProfile(context.Background())
	require.NoError(t, err)
	assert.Equal(t, store.PublicProfileResponse{StoreName: "The MAY Coffee"}, public)
}

func TestUpdateProfileNormalizesAndAudits(t *testing.T) {
	q := sqlc.New(storeTestDB)
	s := store.NewSlices(storeTestDB, q)
	manager := seedActor(t, q, auth.RoleManager)
	t.Cleanup(func() { resetProfile(t, s, manager) })

	cmd := fullCommand()
	status, got, err := s.Update.Handle(context.Background(), manager, cmd)
	require.NoError(t, err)
	assert.Equal(t, 200, status)
	assert.Equal(t, "Quán Mây", got.StoreName)
	assert.Equal(t, "QM", got.TransferPrefix)
	require.NotNil(t, got.VietQR)
	assert.Equal(t, store.VietQRBeneficiary{
		BankBIN: "970422", BankShortName: "MBBank",
		AccountNumber: "0987654321", AccountName: "NGUYEN THU NGAN",
	}, *got.VietQR)
	assert.Equal(t, 1, countProfileAudits(t, manager))

	// An exact replay returns the stored result and writes nothing.
	_, replay, err := s.Update.Handle(context.Background(), manager, cmd)
	require.NoError(t, err)
	assert.Equal(t, got.StoreName, replay.StoreName)
	assert.Equal(t, 1, countProfileAudits(t, manager))

	// The same values under a new request id change nothing.
	same := fullCommand()
	_, _, err = s.Update.Handle(context.Background(), manager, same)
	require.NoError(t, err)
	assert.Equal(t, 1, countProfileAudits(t, manager))

	// Removing the beneficiary is a change.
	removed := fullCommand()
	removed.VietQR = nil
	_, cleared, err := s.Update.Handle(context.Background(), manager, removed)
	require.NoError(t, err)
	assert.Nil(t, cleared.VietQR)
	assert.Equal(t, 2, countProfileAudits(t, manager))

	var details string
	require.NoError(t, storeTestDB.QueryRow(`SELECT details::text FROM audit_events
		WHERE event_type = $1 AND actor_id = $2 ORDER BY occurred_at DESC LIMIT 1`,
		store.EventProfileUpdated, manager.StaffID).Scan(&details))
	assert.Contains(t, details, `"before"`)
	assert.Contains(t, details, `"after"`)
	assert.Contains(t, details, "NGUYEN THU NGAN")
}

func TestUpdateProfileRefusals(t *testing.T) {
	q := sqlc.New(storeTestDB)
	s := store.NewSlices(storeTestDB, q)

	// A valid command from a Cashier reaches the pipeline and is refused by the
	// capability check, so nothing is written.
	cashier := seedActor(t, q, auth.RoleCashier)
	_, _, err := s.Update.Handle(context.Background(), cashier, fullCommand())
	require.ErrorIs(t, err, command.ErrForbidden)
	assert.Equal(t, 0, countProfileAudits(t, cashier))
	stored, err := s.Get.Handle(context.Background(), cashier)
	require.NoError(t, err)
	assert.Equal(t, "The MAY Coffee", stored.StoreName)
	assert.Nil(t, stored.VietQR)

	manager := seedActor(t, q, auth.RoleManager)
	unknown := fullCommand()
	unknown.VietQR.BankBIN = "000000"
	_, _, err = s.Update.Handle(context.Background(), manager, unknown)
	require.ErrorIs(t, err, store.ErrBankUnknown)

	badName := fullCommand()
	badName.VietQR.AccountName = "Ngân 2"
	_, _, err = s.Update.Handle(context.Background(), manager, badName)
	require.ErrorIs(t, err, store.ErrAccountNameInvalid)

	assert.Equal(t, 0, countProfileAudits(t, manager))
}

func newStoreHTTPToken(t *testing.T, q *sqlc.Queries, role, workspace string) (command.Actor, string) {
	t.Helper()
	ctx := context.Background()
	code := "T" + strings.ReplaceAll(uuid.NewString(), "-", "")[:20]
	row, err := q.CreateStaffIdentity(ctx, sqlc.CreateStaffIdentityParams{
		DisplayName: "Store " + code,
		Btrim:       code,
		PinHash:     "",
		Enabled:     true,
	})
	require.NoError(t, err)
	require.NoError(t, q.AddStaffRole(ctx, sqlc.AddStaffRoleParams{
		StaffIdentityID: row.ID,
		Role:            role,
	}))
	token := "store-token-" + uuid.NewString()
	now := time.Now()
	session, err := q.CreateStaffSession(ctx, sqlc.CreateStaffSessionParams{
		TokenHash:           auth.HashToken(token),
		StaffIdentityID:     row.ID,
		State:               auth.SessionStateActive,
		ActiveWorkspace:     sql.NullString{String: workspace, Valid: workspace != ""},
		LastAuthenticatedAt: now,
		LastHumanActivityAt: now,
		ExpiresAt:           now.Add(12 * time.Hour),
	})
	require.NoError(t, err)
	return command.Actor{StaffID: row.ID, SessionID: session.ID}, token
}

func doStoreHTTP(t *testing.T, app *echo.Echo, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reqBody *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		require.NoError(t, err)
		reqBody = bytes.NewReader(raw)
	} else {
		reqBody = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reqBody)
	if body != nil {
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	}
	if token != "" {
		req.Header.Set(echo.HeaderAuthorization, "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	app.ServeHTTP(rec, req)
	return rec
}

func TestStoreProfileReceiptFieldsAndPublicIsolation(t *testing.T) {
	q := sqlc.New(storeTestDB)
	s := store.NewSlices(storeTestDB, q)
	manager, managerToken := newStoreHTTPToken(t, q, auth.RoleManager, auth.WorkspaceManager)
	resetProfile(t, s, manager)
	t.Cleanup(func() { resetProfile(t, s, manager) })

	app := echo.New()
	app.Validator = httpvalidator.New()
	s.RegisterRoutes(app.Group("/api/v1"), auth.NewMiddleware(q))

	type apiError struct {
		Code string `json:"code"`
	}
	type envelope struct {
		Success bool            `json:"success"`
		Data    json.RawMessage `json:"data"`
		Error   *apiError       `json:"error"`
	}
	decode := func(rec *httptest.ResponseRecorder) envelope {
		t.Helper()
		var env envelope
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env), rec.Body.String())
		return env
	}

	// 1. PUT persists wifi_info and receipt_footer and GET returns them.
	putRec := doStoreHTTP(t, app, http.MethodPut, "/api/v1/store/profile", managerToken, store.UpdateProfileCommand{
		RequestID:      uuid.New(),
		StoreName:      "The MAY Coffee",
		Address:        "12 Lý Tự Trọng",
		Hotline:        "0987 654 321",
		TransferPrefix: "MAY",
		WifiInfo:       "  The MAY · MK: 12345678  ",
		ReceiptFooter:  "  Cảm ơn quý khách!\r\nHẹn gặp lại\r\n  ",
	})
	require.Equal(t, http.StatusOK, putRec.Code, putRec.Body.String())
	putEnv := decode(putRec)
	require.True(t, putEnv.Success)
	var putResp store.ProfileResponse
	require.NoError(t, json.Unmarshal(putEnv.Data, &putResp))
	assert.Equal(t, "The MAY · MK: 12345678", putResp.WifiInfo)
	assert.Equal(t, "Cảm ơn quý khách!\nHẹn gặp lại", putResp.ReceiptFooter)

	getRec := doStoreHTTP(t, app, http.MethodGet, "/api/v1/store/profile", managerToken, nil)
	require.Equal(t, http.StatusOK, getRec.Code, getRec.Body.String())
	var getResp store.ProfileResponse
	require.NoError(t, json.Unmarshal(decode(getRec).Data, &getResp))
	assert.Equal(t, "The MAY · MK: 12345678", getResp.WifiInfo)
	assert.Equal(t, "Cảm ơn quý khách!\nHẹn gặp lại", getResp.ReceiptFooter)

	// 2. Audit event records before and after including wifi_info and receipt_footer.
	var auditRaw string
	require.NoError(t, storeTestDB.QueryRow(`SELECT details::text FROM audit_events
		WHERE event_type = $1 AND actor_id = $2 ORDER BY occurred_at DESC LIMIT 1`,
		store.EventProfileUpdated, manager.StaffID).Scan(&auditRaw))
	var auditDetails struct {
		Before map[string]any `json:"before"`
		After  map[string]any `json:"after"`
	}
	require.NoError(t, json.Unmarshal([]byte(auditRaw), &auditDetails))
	assert.Contains(t, auditDetails.Before, "wifi_info")
	assert.Contains(t, auditDetails.Before, "receipt_footer")
	assert.Equal(t, "The MAY · MK: 12345678", auditDetails.After["wifi_info"])
	assert.Equal(t, "Cảm ơn quý khách!\nHẹn gặp lại", auditDetails.After["receipt_footer"])

	// 3. Invalid wifi_info (>120 chars) returns 400 with STORE_WIFI_INFO_INVALID.
	badWifiRec := doStoreHTTP(t, app, http.MethodPut, "/api/v1/store/profile", managerToken, store.UpdateProfileCommand{
		RequestID:      uuid.New(),
		StoreName:      "The MAY Coffee",
		TransferPrefix: "MAY",
		WifiInfo:       strings.Repeat("á", 121),
	})
	require.Equal(t, http.StatusBadRequest, badWifiRec.Code, badWifiRec.Body.String())
	badWifiEnv := decode(badWifiRec)
	require.NotNil(t, badWifiEnv.Error)
	assert.Equal(t, "STORE_WIFI_INFO_INVALID", badWifiEnv.Error.Code)

	// 4. Invalid receipt_footer (>3 lines) returns 400 with STORE_RECEIPT_FOOTER_INVALID.
	badFooterRec := doStoreHTTP(t, app, http.MethodPut, "/api/v1/store/profile", managerToken, store.UpdateProfileCommand{
		RequestID:      uuid.New(),
		StoreName:      "The MAY Coffee",
		TransferPrefix: "MAY",
		ReceiptFooter:  "1\n2\n3\n4",
	})
	require.Equal(t, http.StatusBadRequest, badFooterRec.Code, badFooterRec.Body.String())
	badFooterEnv := decode(badFooterRec)
	require.NotNil(t, badFooterEnv.Error)
	assert.Equal(t, "STORE_RECEIPT_FOOTER_INVALID", badFooterEnv.Error.Code)

	// 5. Public profile returns store_name and does NOT contain wifi_info or receipt_footer.
	pubRec := doStoreHTTP(t, app, http.MethodGet, "/api/v1/store/public-profile", "", nil)
	require.Equal(t, http.StatusOK, pubRec.Code, pubRec.Body.String())
	var pubData map[string]any
	require.NoError(t, json.Unmarshal(decode(pubRec).Data, &pubData))
	assert.Equal(t, "The MAY Coffee", pubData["store_name"])
	assert.NotContains(t, pubData, "wifi_info")
	assert.NotContains(t, pubData, "receipt_footer")
}
