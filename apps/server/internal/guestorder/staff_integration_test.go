//go:build integration

package guestorder_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/guestorder"
	"github.com/Mirai3103/open-pos/apps/server/internal/httpvalidator"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/hooks"
	"github.com/Mirai3103/open-pos/apps/server/internal/sales"
	"github.com/Mirai3103/open-pos/apps/server/internal/tables"
	"github.com/Mirai3103/open-pos/apps/server/internal/testdb/fixtures"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/require"
)

type apiEnvelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Error   *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

type testSalesRoundAdapter struct {
	s *sales.Slices
}

func (a testSalesRoundAdapter) AcceptGuestOrderRound(
	ctx context.Context,
	q *sqlc.Queries,
	actor guestorder.Actor,
	in guestorder.AcceptRoundInput,
) (guestorder.AcceptRoundResult, error) {
	items := make([]sales.GuestRoundItemInput, len(in.Items))
	for i, it := range in.Items {
		items[i] = sales.GuestRoundItemInput{
			MenuItemID:        it.MenuItemID,
			SizeID:            it.SizeID,
			ModifierOptionIDs: it.ModifierOptionIDs,
			Quantity:          it.Quantity,
			PreparationNote:   it.PreparationNote,
		}
	}
	res, err := a.s.AcceptGuestOrderRound(ctx, q, actor, sales.AcceptGuestRoundInput{
		TableID:                in.TableID,
		TargetServiceSessionID: in.TargetServiceSessionID,
		CreateNewSession:       in.CreateNewSession,
		Items:                  items,
		SubmittedAt:            in.SubmittedAt,
	})
	if err != nil {
		switch {
		case errors.Is(err, sales.ErrAmbiguousTableSession):
			return guestorder.AcceptRoundResult{}, guestorder.ErrAmbiguousTableSession
		case errors.Is(err, sales.ErrOpenShiftRequired):
			return guestorder.AcceptRoundResult{}, guestorder.ErrShiftClosed
		case errors.Is(err, sales.ErrTableUnavailable):
			return guestorder.AcceptRoundResult{}, guestorder.ErrTableUnavailable
		case errors.Is(err, sales.ErrTableNotFound):
			return guestorder.AcceptRoundResult{}, guestorder.ErrTableNotFound
		default:
			return guestorder.AcceptRoundResult{}, sales.MapHTTPError(err)
		}
	}
	return guestorder.AcceptRoundResult{
		ServiceSessionID: res.ServiceSessionID,
		OrderID:          res.OrderID,
		CheckID:          res.CheckID,
		CreatedSession:   res.CreatedSession,
	}, nil
}

type staffTestHarness struct {
	e                *echo.Echo
	q                *sqlc.Queries
	salesSlices      *sales.Slices
	guestOrderSlices *guestorder.Slices
}

func newStaffTestHarness(t *testing.T) *staffTestHarness {
	t.Helper()
	q := sqlc.New(guestorderTestDB)

	e := echo.New()
	e.Validator = httpvalidator.New()
	v1 := e.Group("/api/v1")

	authSlices := auth.NewSlices(guestorderTestDB, q)
	t.Cleanup(authSlices.Close)
	authSlices.RegisterRoutes(v1)

	tablesSlices := tables.NewSlices(guestorderTestDB, q)
	tablesSlices.RegisterRoutes(v1, authSlices.Middleware)

	salesSlices := sales.NewSlices(guestorderTestDB, q)
	salesSlices.RegisterRoutes(v1, authSlices.Middleware)

	bus := hooks.New()
	salesSlices.Runner.SetHooks(bus)

	guestOrderSlices := guestorder.NewSlices(guestorderTestDB, q, testSalesRoundAdapter{s: salesSlices}, nil)
	guestOrderSlices.RegisterRoutes(v1, authSlices.Middleware)
	guestorder.Subscribe(bus)

	return &staffTestHarness{
		e:                e,
		q:                q,
		salesSlices:      salesSlices,
		guestOrderSlices: guestOrderSlices,
	}
}

func (h *staffTestHarness) signIn(t *testing.T, roles []string) (string, uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	loginCode := "G" + strings.ToUpper(strings.ReplaceAll(uuid.NewString(), "-", ""))[:7]
	pin := "2468"
	hash, err := auth.HashPin(pin)
	require.NoError(t, err)

	row, err := h.q.CreateStaffIdentity(ctx, sqlc.CreateStaffIdentityParams{
		DisplayName: "Staff " + loginCode,
		Btrim:       loginCode,
		PinHash:     hash,
		Enabled:     true,
	})
	require.NoError(t, err)
	for _, role := range roles {
		require.NoError(t, h.q.AddStaffRole(ctx, sqlc.AddStaffRoleParams{
			StaffIdentityID: row.ID,
			Role:            role,
		}))
	}

	body, err := json.Marshal(map[string]string{"login_code": loginCode, "pin": pin})
	require.NoError(t, err)
	rec := h.doRequest(t, http.MethodPost, "/api/v1/auth/sign-in", "", "", body)
	require.Equal(t, http.StatusOK, rec.Code, "sign-in failed: %s", rec.Body.String())

	var env apiEnvelope
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env))
	var payload struct {
		Token string `json:"token"`
	}
	require.NoError(t, json.Unmarshal(env.Data, &payload))
	require.NotEmpty(t, payload.Token)
	return payload.Token, row.ID
}

func (h *staffTestHarness) doRequest(
	t *testing.T,
	method, path, bearer, remoteAddr string,
	body any,
) *httptest.ResponseRecorder {
	t.Helper()
	var buf []byte
	if body != nil {
		switch v := body.(type) {
		case []byte:
			buf = v
		default:
			var err error
			buf, err = json.Marshal(v)
			require.NoError(t, err)
		}
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(buf))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	if remoteAddr != "" {
		req.RemoteAddr = remoteAddr
	}
	rec := httptest.NewRecorder()
	h.e.ServeHTTP(rec, req)
	return rec
}

func decodeEnvelope[T any](t *testing.T, rec *httptest.ResponseRecorder) (apiEnvelope, T) {
	t.Helper()
	var env apiEnvelope
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env), "raw body: %s", rec.Body.String())
	var data T
	if len(env.Data) > 0 && string(env.Data) != "null" {
		require.NoError(t, json.Unmarshal(env.Data, &data), "raw data: %s", string(env.Data))
	}
	return env, data
}

func cleanupShiftAndSessions(t *testing.T, shiftID uuid.UUID) {
	t.Helper()
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = guestorderTestDB.ExecContext(ctx, `
			UPDATE guest_order_requests SET service_session_id = NULL, order_id = NULL
			WHERE service_session_id IN (SELECT id FROM service_sessions WHERE sales_shift_id = $1)`, shiftID)
		_, _ = guestorderTestDB.ExecContext(ctx, `
			UPDATE service_sessions SET state = 'CLOSED' WHERE sales_shift_id = $1`, shiftID)
		_, _ = guestorderTestDB.ExecContext(ctx, `
			UPDATE sales_shifts SET state = 'CLOSED' WHERE id = $1`, shiftID)
	})
}

func TestStaffInboxAuthAndContents(t *testing.T) {
	h := newStaffTestHarness(t)
	ctx := context.Background()

	baristaToken, _ := h.signIn(t, []string{auth.RoleBarista})
	cashierToken, cashierID := h.signIn(t, []string{auth.RoleCashier})

	// 1. Unauthenticated -> 401.
	rec := h.doRequest(t, http.MethodGet, "/api/v1/guest-orders/inbox", "", "", nil)
	require.Equal(t, http.StatusUnauthorized, rec.Code)

	// 2. Barista lacks sales.operate -> 403.
	rec = h.doRequest(t, http.MethodGet, "/api/v1/guest-orders/inbox", baristaToken, "", nil)
	require.Equal(t, http.StatusForbidden, rec.Code)

	// Seed feature, shift, catalog, table, pending order, and open bill request.
	setGuestFeature(t, true)
	shiftID := fixtures.OpenShift(t, h.q, cashierID)
	cleanupShiftAndSessions(t, shiftID)
	cat := seedTestCatalog(t, h.q)
	tbl, tok := createTableWithToken(t, h.q, "Inbox Table "+uuid.NewString()[:6])

	// Guest submits an order and a bill call over HTTP.
	submitRec := h.doRequest(t, http.MethodPost, "/api/v1/guest/t/"+tok+"/orders", "", "10.0.1.1:1234",
		guestorder.SubmitGuestOrderInput{
			ClientRequestID: "inbox-round-1",
			Items: []guestorder.SubmitGuestOrderItemInput{
				{
					MenuItemID:      cat.directItemID,
					Quantity:        2,
					PreparationNote: "it da",
				},
			},
		})
	require.Equal(t, http.StatusCreated, submitRec.Code, submitRec.Body.String())
	_, submitted := decodeEnvelope[guestorder.GuestOrderRequestResponse](t, submitRec)

	billRec := h.doRequest(t, http.MethodPost, "/api/v1/guest/t/"+tok+"/bill-request", "", "10.0.1.1:1234", nil)
	require.Equal(t, http.StatusOK, billRec.Code, billRec.Body.String())
	_, billResp := decodeEnvelope[guestorder.GuestBillRequestResponse](t, billRec)

	// Create an open session with an unsettled check on this table to check unpaid_balance_vnd & active_session_id.
	var sessID uuid.UUID
	require.NoError(t, guestorderTestDB.QueryRowContext(ctx, `
		INSERT INTO service_sessions (service_number, sequence, service_mode, state, created_by_staff_identity_id, sales_shift_id)
		VALUES ('IB0001', 901, 'DINE_IN', 'ACTIVE', $1, $2) RETURNING id`, cashierID, shiftID).Scan(&sessID))
	_, err := guestorderTestDB.ExecContext(ctx, `
		INSERT INTO table_assignments (table_id, service_session_id, assigned_by_staff_identity_id, sequence)
		VALUES ($1, $2, $3, 1)`, tbl.ID, sessID, cashierID)
	require.NoError(t, err)
	_, err = guestorderTestDB.ExecContext(ctx, `
		INSERT INTO checks (service_session_id, state, charge_vnd) VALUES ($1, 'OPEN', 65000)`, sessID)
	require.NoError(t, err)

	// 3. Cashier reads inbox -> sees both pending order and open bill request.
	rec = h.doRequest(t, http.MethodGet, "/api/v1/guest-orders/inbox", cashierToken, "", nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	env, inbox := decodeEnvelope[guestorder.StaffInboxResponse](t, rec)
	require.True(t, env.Success)

	var foundOrder *guestorder.StaffInboxOrderResponse
	for i := range inbox.PendingOrders {
		if inbox.PendingOrders[i].ID == submitted.ID {
			foundOrder = &inbox.PendingOrders[i]
			break
		}
	}
	require.NotNil(t, foundOrder, "pending order must appear in inbox")
	require.Equal(t, tbl.ID, foundOrder.TableID)
	require.Equal(t, tbl.Name, foundOrder.TableName)
	require.Len(t, foundOrder.Items, 1)
	require.Len(t, foundOrder.ActiveSessions, 1)
	require.Equal(t, sessID, foundOrder.ActiveSessions[0].ID)

	var foundBill *guestorder.StaffInboxBillRequestResponse
	for i := range inbox.BillRequests {
		if inbox.BillRequests[i].ID == billResp.ID {
			foundBill = &inbox.BillRequests[i]
			break
		}
	}
	require.NotNil(t, foundBill, "open bill request must appear in inbox")
	require.Equal(t, tbl.ID, foundBill.TableID)
	require.Equal(t, tbl.Name, foundBill.TableName)
	require.Equal(t, int64(65000), foundBill.UnpaidBalanceVND)
	require.NotNil(t, foundBill.ActiveSessionID)
	require.Equal(t, sessID, *foundBill.ActiveSessionID)
}

func TestStaffConfirmEmptyTableOpensSessionAndSubmitsKDS(t *testing.T) {
	h := newStaffTestHarness(t)
	ctx := context.Background()

	cashierToken, cashierID := h.signIn(t, []string{auth.RoleCashier})
	setGuestFeature(t, true)
	shiftID := fixtures.OpenShift(t, h.q, cashierID)
	cleanupShiftAndSessions(t, shiftID)
	cat := seedTestCatalog(t, h.q)
	tbl, tok := createTableWithToken(t, h.q, "Confirm Empty "+uuid.NewString()[:6])

	submitRec := h.doRequest(t, http.MethodPost, "/api/v1/guest/t/"+tok+"/orders", "", "10.0.2.1:1234",
		guestorder.SubmitGuestOrderInput{
			ClientRequestID: "empty-table-round-1",
			Items: []guestorder.SubmitGuestOrderItemInput{
				{
					MenuItemID: cat.directItemID,
					Quantity:   2,
				},
			},
		})
	require.Equal(t, http.StatusCreated, submitRec.Code, submitRec.Body.String())
	_, reqResp := decodeEnvelope[guestorder.GuestOrderRequestResponse](t, submitRec)

	// Mutual exclusivity check: both create_new_session=true and target_service_session_id set -> 400.
	dummySessID := uuid.New()
	badRec := h.doRequest(t, http.MethodPost, "/api/v1/guest-orders/"+reqResp.ID.String()+"/confirm",
		cashierToken, "", guestorder.ConfirmGuestOrderCommand{
			RequestID:              uuid.New(),
			TargetServiceSessionID: &dummySessID,
			CreateNewSession:       true,
		})
	require.Equal(t, http.StatusBadRequest, badRec.Code, badRec.Body.String())

	// Valid confirm on empty table.
	confirmRec := h.doRequest(t, http.MethodPost, "/api/v1/guest-orders/"+reqResp.ID.String()+"/confirm",
		cashierToken, "", guestorder.ConfirmGuestOrderCommand{
			RequestID: uuid.New(),
		})
	require.Equal(t, http.StatusOK, confirmRec.Code, confirmRec.Body.String())
	env, confirmed := decodeEnvelope[guestorder.ConfirmGuestOrderResponse](t, confirmRec)
	require.True(t, env.Success)
	require.NotEqual(t, uuid.Nil, confirmed.ServiceSessionID)
	require.NotEqual(t, uuid.Nil, confirmed.OrderID)
	require.Equal(t, guestorder.StateConfirmed, confirmed.GuestOrderRequest.State)
	require.NotNil(t, confirmed.GuestOrderRequest.ServiceSessionID)
	require.Equal(t, confirmed.ServiceSessionID, *confirmed.GuestOrderRequest.ServiceSessionID)
	require.NotNil(t, confirmed.GuestOrderRequest.OrderID)
	require.Equal(t, confirmed.OrderID, *confirmed.GuestOrderRequest.OrderID)

	// Verify active dine-in session on table, Check committed, KDS units created.
	openSessions, err := h.q.ListOpenServiceSessionIDsForTable(ctx, tbl.ID)
	require.NoError(t, err)
	require.Len(t, openSessions, 1)
	require.Equal(t, confirmed.ServiceSessionID, openSessions[0].ID)

	var checkCharge int64
	require.NoError(t, guestorderTestDB.QueryRowContext(ctx,
		`SELECT charge_vnd FROM checks WHERE service_session_id = $1`, confirmed.ServiceSessionID).Scan(&checkCharge))
	require.Equal(t, reqResp.EstimatedTotalVND, checkCharge)

	var unitCount int
	require.NoError(t, guestorderTestDB.QueryRowContext(ctx, `
		SELECT count(*) FROM preparation_units pu
		JOIN order_items oi ON oi.id = pu.order_item_id
		WHERE oi.order_id = $1`, confirmed.OrderID).Scan(&unitCount))
	require.Equal(t, 2, unitCount)

	// Verify guest_order.confirmed Audit Event was written and linked to service_session_id.
	var auditCount int
	var auditSessionID uuid.NullUUID
	require.NoError(t, guestorderTestDB.QueryRowContext(ctx, `
		SELECT count(*), MAX(service_session_id::text)::uuid
		FROM audit_events
		WHERE event_type = $1 AND details->>'guest_order_request_id' = $2`,
		guestorder.EventGuestOrderConfirmed, reqResp.ID.String()).Scan(&auditCount, &auditSessionID))
	require.Equal(t, 1, auditCount)
	require.True(t, auditSessionID.Valid)
	require.Equal(t, confirmed.ServiceSessionID, auditSessionID.UUID)
}

func TestStaffConfirmSecondRoundWithItemEditsAndAudit(t *testing.T) {
	h := newStaffTestHarness(t)
	ctx := context.Background()

	cashierToken, cashierID := h.signIn(t, []string{auth.RoleCashier})
	setGuestFeature(t, true)
	shiftID := fixtures.OpenShift(t, h.q, cashierID)
	cleanupShiftAndSessions(t, shiftID)
	cat := seedTestCatalog(t, h.q)
	_, tok := createTableWithToken(t, h.q, "Confirm Edits "+uuid.NewString()[:6])

	// Round 1 -> confirm to open session.
	r1Rec := h.doRequest(t, http.MethodPost, "/api/v1/guest/t/"+tok+"/orders", "", "10.0.3.1:1234",
		guestorder.SubmitGuestOrderInput{
			ClientRequestID: "edit-round-1",
			Items: []guestorder.SubmitGuestOrderItemInput{
				{
					MenuItemID: cat.directItemID,
					Quantity:   1,
				},
			},
		})
	require.Equal(t, http.StatusCreated, r1Rec.Code, r1Rec.Body.String())
	_, r1 := decodeEnvelope[guestorder.GuestOrderRequestResponse](t, r1Rec)

	c1Rec := h.doRequest(t, http.MethodPost, "/api/v1/guest-orders/"+r1.ID.String()+"/confirm",
		cashierToken, "", guestorder.ConfirmGuestOrderCommand{RequestID: uuid.New()})
	require.Equal(t, http.StatusOK, c1Rec.Code, c1Rec.Body.String())
	_, c1 := decodeEnvelope[guestorder.ConfirmGuestOrderResponse](t, c1Rec)

	// Round 2 -> 2 items: directItem (qty 2) and sizedItem (qty 1).
	r2Rec := h.doRequest(t, http.MethodPost, "/api/v1/guest/t/"+tok+"/orders", "", "10.0.3.1:1234",
		guestorder.SubmitGuestOrderInput{
			ClientRequestID: "edit-round-2",
			Items: []guestorder.SubmitGuestOrderItemInput{
				{
					MenuItemID: cat.directItemID,
					Quantity:   2,
				},
				{
					MenuItemID:        cat.sizedItemID,
					SizeID:            &cat.sizeMID,
					ModifierOptionIDs: []uuid.UUID{cat.reqOptNormalID},
					Quantity:          1,
				},
			},
		})
	require.Equal(t, http.StatusCreated, r2Rec.Code, r2Rec.Body.String())
	_, r2 := decodeEnvelope[guestorder.GuestOrderRequestResponse](t, r2Rec)
	require.Len(t, r2.Items, 2)
	itemA := r2.Items[0]
	itemB := r2.Items[1]

	// Validation errors: empty non-nil items, unknown item_id, duplicate item_id, bad qty.
	emptyRec := h.doRequest(t, http.MethodPost, "/api/v1/guest-orders/"+r2.ID.String()+"/confirm",
		cashierToken, "", guestorder.ConfirmGuestOrderCommand{
			RequestID: uuid.New(),
			Items:     []guestorder.ConfirmGuestOrderItemAdjustment{},
		})
	require.Equal(t, http.StatusBadRequest, emptyRec.Code)

	unknownRec := h.doRequest(t, http.MethodPost, "/api/v1/guest-orders/"+r2.ID.String()+"/confirm",
		cashierToken, "", guestorder.ConfirmGuestOrderCommand{
			RequestID: uuid.New(),
			Items:     []guestorder.ConfirmGuestOrderItemAdjustment{{ItemID: uuid.New(), Quantity: 1}},
		})
	require.Equal(t, http.StatusBadRequest, unknownRec.Code)

	dupRec := h.doRequest(t, http.MethodPost, "/api/v1/guest-orders/"+r2.ID.String()+"/confirm",
		cashierToken, "", guestorder.ConfirmGuestOrderCommand{
			RequestID: uuid.New(),
			Items: []guestorder.ConfirmGuestOrderItemAdjustment{
				{ItemID: itemA.ID, Quantity: 1},
				{ItemID: itemA.ID, Quantity: 1},
			},
		})
	require.Equal(t, http.StatusBadRequest, dupRec.Code)

	badQtyRec := h.doRequest(t, http.MethodPost, "/api/v1/guest-orders/"+r2.ID.String()+"/confirm",
		cashierToken, "", guestorder.ConfirmGuestOrderCommand{
			RequestID: uuid.New(),
			Items:     []guestorder.ConfirmGuestOrderItemAdjustment{{ItemID: itemA.ID, Quantity: 0}},
		})
	require.Equal(t, http.StatusBadRequest, badQtyRec.Code)

	// Staff lowers itemA quantity 2 -> 1 and removes itemB.
	c2Rec := h.doRequest(t, http.MethodPost, "/api/v1/guest-orders/"+r2.ID.String()+"/confirm",
		cashierToken, "", guestorder.ConfirmGuestOrderCommand{
			RequestID: uuid.New(),
			Items: []guestorder.ConfirmGuestOrderItemAdjustment{
				{ItemID: itemA.ID, Quantity: 1},
			},
		})
	require.Equal(t, http.StatusOK, c2Rec.Code, c2Rec.Body.String())
	_, c2 := decodeEnvelope[guestorder.ConfirmGuestOrderResponse](t, c2Rec)

	// Appends a NEW order to the SAME Service Session.
	require.Equal(t, c1.ServiceSessionID, c2.ServiceSessionID)
	require.NotEqual(t, c1.OrderID, c2.OrderID)

	// Round 2 order has only 1 preparation unit (qty 1 of itemA, itemB omitted).
	var r2UnitCount int
	require.NoError(t, guestorderTestDB.QueryRowContext(ctx, `
		SELECT count(*) FROM preparation_units pu
		JOIN order_items oi ON oi.id = pu.order_item_id
		WHERE oi.order_id = $1`, c2.OrderID).Scan(&r2UnitCount))
	require.Equal(t, 1, r2UnitCount)

	// Audit event records staff edits vs original guest quantities.
	var detailsRaw []byte
	require.NoError(t, guestorderTestDB.QueryRowContext(ctx, `
		SELECT details FROM audit_events
		WHERE event_type = $1 AND details->>'guest_order_request_id' = $2`,
		guestorder.EventGuestOrderConfirmed, r2.ID.String()).Scan(&detailsRaw))

	var details struct {
		StaffEdits []struct {
			ItemID            uuid.UUID `json:"item_id"`
			OriginalQuantity  int32     `json:"original_quantity"`
			ConfirmedQuantity int32     `json:"confirmed_quantity"`
			Action            string    `json:"action"`
		} `json:"staff_edits"`
	}
	require.NoError(t, json.Unmarshal(detailsRaw, &details), string(detailsRaw))
	require.Len(t, details.StaffEdits, 2)
	require.Equal(t, itemA.ID, details.StaffEdits[0].ItemID)
	require.Equal(t, int32(2), details.StaffEdits[0].OriginalQuantity)
	require.Equal(t, int32(1), details.StaffEdits[0].ConfirmedQuantity)
	require.Equal(t, "adjusted", details.StaffEdits[0].Action)
	require.Equal(t, itemB.ID, details.StaffEdits[1].ItemID)
	require.Equal(t, int32(1), details.StaffEdits[1].OriginalQuantity)
	require.Equal(t, int32(0), details.StaffEdits[1].ConfirmedQuantity)
	require.Equal(t, "removed", details.StaffEdits[1].Action)
}

func TestStaffConfirmAmbiguousTableSession(t *testing.T) {
	h := newStaffTestHarness(t)
	ctx := context.Background()

	cashierToken, cashierID := h.signIn(t, []string{auth.RoleCashier})
	setGuestFeature(t, true)
	shiftID := fixtures.OpenShift(t, h.q, cashierID)
	cleanupShiftAndSessions(t, shiftID)
	cat := seedTestCatalog(t, h.q)
	tbl, tok := createTableWithToken(t, h.q, "Ambiguous Table "+uuid.NewString()[:6])

	// Open 2 active sessions on the same table.
	var sess1, sess2 uuid.UUID
	require.NoError(t, guestorderTestDB.QueryRowContext(ctx, `
		INSERT INTO service_sessions (service_number, sequence, service_mode, state, created_by_staff_identity_id, sales_shift_id)
		VALUES ('AM0001', 911, 'DINE_IN', 'ACTIVE', $1, $2) RETURNING id`, cashierID, shiftID).Scan(&sess1))
	require.NoError(t, guestorderTestDB.QueryRowContext(ctx, `
		INSERT INTO service_sessions (service_number, sequence, service_mode, state, created_by_staff_identity_id, sales_shift_id)
		VALUES ('AM0002', 912, 'DINE_IN', 'ACTIVE', $1, $2) RETURNING id`, cashierID, shiftID).Scan(&sess2))
	_, err := guestorderTestDB.ExecContext(ctx, `
		INSERT INTO table_assignments (table_id, service_session_id, assigned_by_staff_identity_id, sequence)
		VALUES ($1, $2, $3, 1), ($1, $4, $3, 2)`, tbl.ID, sess1, cashierID, sess2)
	require.NoError(t, err)

	submitRec := h.doRequest(t, http.MethodPost, "/api/v1/guest/t/"+tok+"/orders", "", "10.0.4.1:1234",
		guestorder.SubmitGuestOrderInput{
			ClientRequestID: "ambig-round-1",
			Items: []guestorder.SubmitGuestOrderItemInput{
				{
					MenuItemID: cat.directItemID,
					Quantity:   1,
				},
			},
		})
	require.Equal(t, http.StatusCreated, submitRec.Code, submitRec.Body.String())
	_, reqResp := decodeEnvelope[guestorder.GuestOrderRequestResponse](t, submitRec)

	// Confirm without target_service_session_id -> 409 AMBIGUOUS_TABLE_SESSION.
	ambigRec := h.doRequest(t, http.MethodPost, "/api/v1/guest-orders/"+reqResp.ID.String()+"/confirm",
		cashierToken, "", guestorder.ConfirmGuestOrderCommand{
			RequestID: uuid.New(),
		})
	require.Equal(t, http.StatusConflict, ambigRec.Code, ambigRec.Body.String())
	env, _ := decodeEnvelope[any](t, ambigRec)
	require.NotNil(t, env.Error)
	require.Equal(t, "AMBIGUOUS_TABLE_SESSION", env.Error.Code)

	// Supplying target_service_session_id -> 200 and attaches to sess2.
	okRec := h.doRequest(t, http.MethodPost, "/api/v1/guest-orders/"+reqResp.ID.String()+"/confirm",
		cashierToken, "", guestorder.ConfirmGuestOrderCommand{
			RequestID:              uuid.New(),
			TargetServiceSessionID: &sess2,
		})
	require.Equal(t, http.StatusOK, okRec.Code, okRec.Body.String())
	_, confirmed := decodeEnvelope[guestorder.ConfirmGuestOrderResponse](t, okRec)
	require.Equal(t, sess2, confirmed.ServiceSessionID)
}

func TestStaffConfirmIdempotencyAndConflict(t *testing.T) {
	h := newStaffTestHarness(t)

	cashierToken, cashierID := h.signIn(t, []string{auth.RoleCashier})
	setGuestFeature(t, true)
	shiftID := fixtures.OpenShift(t, h.q, cashierID)
	cleanupShiftAndSessions(t, shiftID)
	cat := seedTestCatalog(t, h.q)
	_, tok := createTableWithToken(t, h.q, "Idem Confirm "+uuid.NewString()[:6])

	submitRec := h.doRequest(t, http.MethodPost, "/api/v1/guest/t/"+tok+"/orders", "", "10.0.5.1:1234",
		guestorder.SubmitGuestOrderInput{
			ClientRequestID: "idem-round-1",
			Items: []guestorder.SubmitGuestOrderItemInput{
				{
					MenuItemID: cat.directItemID,
					Quantity:   1,
				},
			},
		})
	require.Equal(t, http.StatusCreated, submitRec.Code)
	_, reqResp := decodeEnvelope[guestorder.GuestOrderRequestResponse](t, submitRec)

	reqID := uuid.New()
	cmd := guestorder.ConfirmGuestOrderCommand{RequestID: reqID}

	// First confirm succeeds.
	rec1 := h.doRequest(t, http.MethodPost, "/api/v1/guest-orders/"+reqResp.ID.String()+"/confirm", cashierToken, "", cmd)
	require.Equal(t, http.StatusOK, rec1.Code, rec1.Body.String())
	_, c1 := decodeEnvelope[guestorder.ConfirmGuestOrderResponse](t, rec1)

	// Replay with same request_id + same body -> 200 idempotent replay.
	rec2 := h.doRequest(t, http.MethodPost, "/api/v1/guest-orders/"+reqResp.ID.String()+"/confirm", cashierToken, "", cmd)
	require.Equal(t, http.StatusOK, rec2.Code, rec2.Body.String())
	_, c2 := decodeEnvelope[guestorder.ConfirmGuestOrderResponse](t, rec2)
	require.Equal(t, c1.ServiceSessionID, c2.ServiceSessionID)
	require.Equal(t, c1.OrderID, c2.OrderID)

	// Replay with same request_id + different body -> 409 REQUEST_CONFLICT.
	diffRec := h.doRequest(t, http.MethodPost, "/api/v1/guest-orders/"+reqResp.ID.String()+"/confirm",
		cashierToken, "", guestorder.ConfirmGuestOrderCommand{
			RequestID:        reqID,
			CreateNewSession: true,
		})
	require.Equal(t, http.StatusConflict, diffRec.Code)
	diffEnv, _ := decodeEnvelope[any](t, diffRec)
	require.NotNil(t, diffEnv.Error)
	require.Equal(t, "REQUEST_CONFLICT", diffEnv.Error.Code)

	// Confirming again with a NEW request_id -> 409 GUEST_ORDER_ALREADY_RESOLVED.
	rec3 := h.doRequest(t, http.MethodPost, "/api/v1/guest-orders/"+reqResp.ID.String()+"/confirm",
		cashierToken, "", guestorder.ConfirmGuestOrderCommand{RequestID: uuid.New()})
	require.Equal(t, http.StatusConflict, rec3.Code, rec3.Body.String())
	env3, _ := decodeEnvelope[any](t, rec3)
	require.NotNil(t, env3.Error)
	require.Equal(t, "GUEST_ORDER_ALREADY_RESOLVED", env3.Error.Code)
}

func TestStaffRejectGuestOrderAndGuestStatusProjection(t *testing.T) {
	h := newStaffTestHarness(t)
	ctx := context.Background()

	cashierToken, cashierID := h.signIn(t, []string{auth.RoleCashier})
	setGuestFeature(t, true)
	shiftID := fixtures.OpenShift(t, h.q, cashierID)
	cleanupShiftAndSessions(t, shiftID)
	cat := seedTestCatalog(t, h.q)
	_, tok := createTableWithToken(t, h.q, "Reject Table "+uuid.NewString()[:6])

	submitRec := h.doRequest(t, http.MethodPost, "/api/v1/guest/t/"+tok+"/orders", "", "10.0.6.1:1234",
		guestorder.SubmitGuestOrderInput{
			ClientRequestID: "reject-round-1",
			Items: []guestorder.SubmitGuestOrderItemInput{
				{
					MenuItemID: cat.directItemID,
					Quantity:   1,
				},
			},
		})
	require.Equal(t, http.StatusCreated, submitRec.Code)
	_, reqResp := decodeEnvelope[guestorder.GuestOrderRequestResponse](t, submitRec)

	// OTHER with empty note -> 400.
	badRec := h.doRequest(t, http.MethodPost, "/api/v1/guest-orders/"+reqResp.ID.String()+"/reject",
		cashierToken, "", guestorder.RejectGuestOrderCommand{
			RequestID:  uuid.New(),
			ReasonCode: guestorder.RejectionReasonOther,
			Note:       "   ",
		})
	require.Equal(t, http.StatusBadRequest, badRec.Code, badRec.Body.String())

	// Valid rejection -> 200 REJECTED + Audit Event + guest /status projection.
	rejRec := h.doRequest(t, http.MethodPost, "/api/v1/guest-orders/"+reqResp.ID.String()+"/reject",
		cashierToken, "", guestorder.RejectGuestOrderCommand{
			RequestID:  uuid.New(),
			ReasonCode: guestorder.RejectionReasonItemUnavailable,
			Note:       "Hết đá xay",
		})
	require.Equal(t, http.StatusOK, rejRec.Code, rejRec.Body.String())
	_, rejected := decodeEnvelope[guestorder.GuestOrderRequestResponse](t, rejRec)
	require.Equal(t, guestorder.StateRejected, rejected.State)
	require.NotNil(t, rejected.RejectionReasonCode)
	require.Equal(t, guestorder.RejectionReasonItemUnavailable, *rejected.RejectionReasonCode)
	require.NotNil(t, rejected.RejectionNote)
	require.Equal(t, "Hết đá xay", *rejected.RejectionNote)

	var auditCount int
	require.NoError(t, guestorderTestDB.QueryRowContext(ctx, `
		SELECT count(*) FROM audit_events
		WHERE event_type = $1 AND details->>'guest_order_request_id' = $2`,
		guestorder.EventGuestOrderRejected, reqResp.ID.String()).Scan(&auditCount))
	require.Equal(t, 1, auditCount)

	// Guest /status surfaces it in recent_rejected_requests.
	statusRec := h.doRequest(t, http.MethodGet, "/api/v1/guest/t/"+tok+"/status", "", "", nil)
	require.Equal(t, http.StatusOK, statusRec.Code, statusRec.Body.String())
	_, status := decodeEnvelope[guestorder.GuestTableStatusResponse](t, statusRec)
	require.Empty(t, status.PendingRequests)
	require.Len(t, status.RecentRejectedRequests, 1)
	require.Equal(t, reqResp.ID, status.RecentRejectedRequests[0].ID)
	require.Equal(t, "Hết đá xay", *status.RecentRejectedRequests[0].RejectionNote)

	// Second rejection with new request_id -> 409 GUEST_ORDER_ALREADY_RESOLVED.
	againRec := h.doRequest(t, http.MethodPost, "/api/v1/guest-orders/"+reqResp.ID.String()+"/reject",
		cashierToken, "", guestorder.RejectGuestOrderCommand{
			RequestID:  uuid.New(),
			ReasonCode: guestorder.RejectionReasonWrongTable,
		})
	require.Equal(t, http.StatusConflict, againRec.Code)
	againEnv, _ := decodeEnvelope[any](t, againRec)
	require.NotNil(t, againEnv.Error)
	require.Equal(t, "GUEST_ORDER_ALREADY_RESOLVED", againEnv.Error.Code)
}

func TestStaffBillRequestAcknowledgeAndSessionCloseAutoAck(t *testing.T) {
	h := newStaffTestHarness(t)
	ctx := context.Background()

	cashierToken, cashierID := h.signIn(t, []string{auth.RoleCashier})
	setGuestFeature(t, true)
	shiftID := fixtures.OpenShift(t, h.q, cashierID)
	cleanupShiftAndSessions(t, shiftID)
	cat := seedTestCatalog(t, h.q)
	tbl, tok := createTableWithToken(t, h.q, "Bill Ack Table "+uuid.NewString()[:6])

	// Part 1: Explicit staff acknowledge writes ACKNOWLEDGED + Audit Event.
	billRec := h.doRequest(t, http.MethodPost, "/api/v1/guest/t/"+tok+"/bill-request", "", "10.0.7.1:1234", nil)
	require.Equal(t, http.StatusOK, billRec.Code)
	_, bill1 := decodeEnvelope[guestorder.GuestBillRequestResponse](t, billRec)
	require.Equal(t, guestorder.BillStateOpen, bill1.State)

	ackRec := h.doRequest(t, http.MethodPost, "/api/v1/guest-orders/bill-requests/"+bill1.ID.String()+"/acknowledge",
		cashierToken, "", guestorder.AcknowledgeBillRequestCommand{RequestID: uuid.New()})
	require.Equal(t, http.StatusOK, ackRec.Code, ackRec.Body.String())
	_, acked := decodeEnvelope[guestorder.GuestBillRequestResponse](t, ackRec)
	require.Equal(t, guestorder.BillStateAcknowledged, acked.State)

	var auditCount int
	require.NoError(t, guestorderTestDB.QueryRowContext(ctx, `
		SELECT count(*) FROM audit_events
		WHERE event_type = $1 AND details->>'bill_request_id' = $2`,
		guestorder.EventGuestBillAcknowledged, bill1.ID.String()).Scan(&auditCount))
	require.Equal(t, 1, auditCount)

	// Part 2: Confirm a guest order, open a new bill call, settle + fulfill + close the table's last active session -> auto-acknowledges bill call via hooks.Bus.
	subRec := h.doRequest(t, http.MethodPost, "/api/v1/guest/t/"+tok+"/orders", "", "10.0.7.2:1234",
		guestorder.SubmitGuestOrderInput{
			ClientRequestID: "bill-autoack-round",
			Items: []guestorder.SubmitGuestOrderItemInput{
				{
					MenuItemID: cat.directItemID,
					Quantity:   1,
				},
			},
		})
	require.Equal(t, http.StatusCreated, subRec.Code)
	_, reqResp := decodeEnvelope[guestorder.GuestOrderRequestResponse](t, subRec)

	confRec := h.doRequest(t, http.MethodPost, "/api/v1/guest-orders/"+reqResp.ID.String()+"/confirm",
		cashierToken, "", guestorder.ConfirmGuestOrderCommand{RequestID: uuid.New()})
	require.Equal(t, http.StatusOK, confRec.Code, confRec.Body.String())
	_, conf := decodeEnvelope[guestorder.ConfirmGuestOrderResponse](t, confRec)

	bill2Rec := h.doRequest(t, http.MethodPost, "/api/v1/guest/t/"+tok+"/bill-request", "", "10.0.7.2:1234", nil)
	require.Equal(t, http.StatusOK, bill2Rec.Code)
	_, bill2 := decodeEnvelope[guestorder.GuestBillRequestResponse](t, bill2Rec)
	require.Equal(t, guestorder.BillStateOpen, bill2.State)

	// Settle the check via cash payment and mark preparation units FULFILLED so sales CloseSession succeeds.
	var checkID uuid.UUID
	var chargeVND int64
	require.NoError(t, guestorderTestDB.QueryRowContext(ctx,
		`SELECT id, charge_vnd FROM checks WHERE service_session_id = $1`, conf.ServiceSessionID).Scan(&checkID, &chargeVND))

	payRec := h.doRequest(t, http.MethodPost, "/api/v1/sales/checks/"+checkID.String()+"/payments/cash",
		cashierToken, "", map[string]any{
			"request_id":         uuid.New(),
			"applied_amount_vnd": chargeVND,
			"cash_tendered_vnd":  chargeVND,
		})
	require.Equal(t, http.StatusOK, payRec.Code, payRec.Body.String())

	_, err := guestorderTestDB.ExecContext(ctx, `
		UPDATE preparation_units pu
		SET state = 'FULFILLED'
		FROM order_items oi
		WHERE oi.id = pu.order_item_id AND oi.order_id = $1`, conf.OrderID)
	require.NoError(t, err)

	closeRec := h.doRequest(t, http.MethodPost, "/api/v1/sales/service-sessions/"+conf.ServiceSessionID.String()+"/close",
		cashierToken, "", map[string]any{"request_id": uuid.New()})
	require.Equal(t, http.StatusCreated, closeRec.Code, closeRec.Body.String())

	// Verify bill2 was auto-acknowledged via hooks.Bus!
	_, err = h.q.GetOpenGuestBillRequestForTable(ctx, tbl.ID)
	require.ErrorIs(t, err, sql.ErrNoRows)

	var bill2State string
	require.NoError(t, guestorderTestDB.QueryRowContext(ctx,
		`SELECT state FROM guest_bill_requests WHERE id = $1`, bill2.ID).Scan(&bill2State))
	require.Equal(t, guestorder.BillStateAcknowledged, bill2State)
}

func TestStaffTableQRAdminAndRotation(t *testing.T) {
	h := newStaffTestHarness(t)
	ctx := context.Background()

	cashierToken, _ := h.signIn(t, []string{auth.RoleCashier})
	managerToken, _ := h.signIn(t, []string{auth.RoleManager})
	setGuestFeature(t, true)

	// Create a table directly without a pre-existing table_qr_tokens row to test lazy auto-provisioning.
	tblSuffix := uuid.NewString()[:6]
	tbl, err := h.q.CreateTable(ctx, sqlc.CreateTableParams{
		Name:           "QR Rotate Table " + tblSuffix,
		NormalizedName: "qr rotate table " + tblSuffix,
	})
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = guestorderTestDB.ExecContext(ctx, `DELETE FROM tables WHERE id = $1`, tbl.ID)
	})

	// 1. GET /api/v1/tables/:id/qr auto-provisions and returns stable token.
	qrRec1 := h.doRequest(t, http.MethodGet, "/api/v1/tables/"+tbl.ID.String()+"/qr", cashierToken, "", nil)
	require.Equal(t, http.StatusOK, qrRec1.Code, qrRec1.Body.String())
	_, qr1 := decodeEnvelope[guestorder.TableQRResponse](t, qrRec1)
	require.Equal(t, tbl.ID, qr1.TableID)
	require.Equal(t, tbl.Name, qr1.TableName)
	require.Len(t, qr1.Token, guestorder.TokenLength)
	require.Equal(t, "/guest/t/"+qr1.Token, qr1.RelativePath)

	qrRec2 := h.doRequest(t, http.MethodGet, "/api/v1/tables/"+tbl.ID.String()+"/qr", cashierToken, "", nil)
	require.Equal(t, http.StatusOK, qrRec2.Code)
	_, qr2 := decodeEnvelope[guestorder.TableQRResponse](t, qrRec2)
	require.Equal(t, qr1.Token, qr2.Token, "QR token must remain stable across reads")

	// 2. GET /api/v1/tables/qr-codes lists all tables including our table (no route collision with /tables/:id/qr).
	listRec := h.doRequest(t, http.MethodGet, "/api/v1/tables/qr-codes", cashierToken, "", nil)
	require.Equal(t, http.StatusOK, listRec.Code, listRec.Body.String())
	_, allQRs := decodeEnvelope[[]guestorder.TableQRResponse](t, listRec)
	var foundInList bool
	for _, item := range allQRs {
		if item.TableID == tbl.ID {
			require.Equal(t, qr1.Token, item.Token)
			foundInList = true
		}
	}
	require.True(t, foundInList, "table must appear in bulk QR list")

	// 3. Cashier lacks tables.administer -> 403 on rotate.
	forbidRec := h.doRequest(t, http.MethodPost, "/api/v1/tables/"+tbl.ID.String()+"/qr/rotate",
		cashierToken, "", guestorder.RotateTableQRCommand{RequestID: uuid.New()})
	require.Equal(t, http.StatusForbidden, forbidRec.Code)

	// 4. Manager rotates QR token -> 200 with new token + Audit Event.
	rotReqID := uuid.New()
	rotRec := h.doRequest(t, http.MethodPost, "/api/v1/tables/"+tbl.ID.String()+"/qr/rotate",
		managerToken, "", guestorder.RotateTableQRCommand{RequestID: rotReqID})
	require.Equal(t, http.StatusOK, rotRec.Code, rotRec.Body.String())
	_, rotated := decodeEnvelope[guestorder.TableQRResponse](t, rotRec)
	require.NotEqual(t, qr1.Token, rotated.Token)
	require.Len(t, rotated.Token, guestorder.TokenLength)
	require.Equal(t, "/guest/t/"+rotated.Token, rotated.RelativePath)

	// Idempotent replay of rotate returns same rotated token.
	rotReplayRec := h.doRequest(t, http.MethodPost, "/api/v1/tables/"+tbl.ID.String()+"/qr/rotate",
		managerToken, "", guestorder.RotateTableQRCommand{RequestID: rotReqID})
	require.Equal(t, http.StatusOK, rotReplayRec.Code)
	_, replayed := decodeEnvelope[guestorder.TableQRResponse](t, rotReplayRec)
	require.Equal(t, rotated.Token, replayed.Token)

	// Audit event table_qr.rotated recorded.
	var auditCount int
	require.NoError(t, guestorderTestDB.QueryRowContext(ctx, `
		SELECT count(*) FROM audit_events
		WHERE event_type = $1 AND details->>'table_id' = $2`,
		guestorder.EventTableQRRotated, tbl.ID.String()).Scan(&auditCount))
	require.Equal(t, 1, auditCount)

	// 5. Old token returns 404 GUEST_TABLE_NOT_FOUND; new token returns 200.
	oldMenuRec := h.doRequest(t, http.MethodGet, "/api/v1/guest/t/"+qr1.Token+"/menu", "", "", nil)
	require.Equal(t, http.StatusNotFound, oldMenuRec.Code, oldMenuRec.Body.String())
	oldEnv, _ := decodeEnvelope[any](t, oldMenuRec)
	require.NotNil(t, oldEnv.Error)
	require.Equal(t, "GUEST_TABLE_NOT_FOUND", oldEnv.Error.Code)

	newMenuRec := h.doRequest(t, http.MethodGet, "/api/v1/guest/t/"+rotated.Token+"/menu", "", "", nil)
	require.Equal(t, http.StatusOK, newMenuRec.Code, newMenuRec.Body.String())
}

func TestGuestPublicWriteRateLimiterReturns429(t *testing.T) {
	h := newStaffTestHarness(t)
	setGuestFeature(t, true)
	_, tok := createTableWithToken(t, h.q, "RateLimit Table "+uuid.NewString()[:6])

	// Burst is 5 per IP -> first 5 succeed (200), 6th returns 429 RATE_LIMITED.
	for i := range 5 {
		rec := h.doRequest(t, http.MethodPost, "/api/v1/guest/t/"+tok+"/bill-request", "", "192.168.99.10:5000", nil)
		require.Equal(t, http.StatusOK, rec.Code, "attempt %d should succeed: %s", i+1, rec.Body.String())
	}

	limitedRec := h.doRequest(t, http.MethodPost, "/api/v1/guest/t/"+tok+"/bill-request", "", "192.168.99.10:5000", nil)
	require.Equal(t, http.StatusTooManyRequests, limitedRec.Code, limitedRec.Body.String())
	env, _ := decodeEnvelope[any](t, limitedRec)
	require.NotNil(t, env.Error)
	require.Equal(t, "RATE_LIMITED", env.Error.Code)

	// Different IP is unaffected.
	otherIPRec := h.doRequest(t, http.MethodPost, "/api/v1/guest/t/"+tok+"/bill-request", "", "192.168.99.11:5000", nil)
	require.Equal(t, http.StatusOK, otherIPRec.Code, otherIPRec.Body.String())
}

func TestStaffConfirmConcurrentEmptyTableOpensSingleSession(t *testing.T) {
	h := newStaffTestHarness(t)
	ctx := context.Background()

	cashier1Token, cashier1ID := h.signIn(t, []string{auth.RoleCashier})
	cashier2Token, _ := h.signIn(t, []string{auth.RoleCashier})
	setGuestFeature(t, true)
	shiftID := fixtures.OpenShift(t, h.q, cashier1ID)
	cleanupShiftAndSessions(t, shiftID)
	cat := seedTestCatalog(t, h.q)
	tbl, tok := createTableWithToken(t, h.q, "Concurrent Confirm "+uuid.NewString()[:6])

	// Guest submits two PENDING rounds on an empty table.
	sub1Rec := h.doRequest(t, http.MethodPost, "/api/v1/guest/t/"+tok+"/orders", "", "10.0.8.1:1234",
		guestorder.SubmitGuestOrderInput{
			ClientRequestID: "concurrent-round-1",
			Items: []guestorder.SubmitGuestOrderItemInput{
				{MenuItemID: cat.directItemID, Quantity: 1},
			},
		})
	require.Equal(t, http.StatusCreated, sub1Rec.Code, sub1Rec.Body.String())
	_, round1 := decodeEnvelope[guestorder.GuestOrderRequestResponse](t, sub1Rec)

	sub2Rec := h.doRequest(t, http.MethodPost, "/api/v1/guest/t/"+tok+"/orders", "", "10.0.8.2:1234",
		guestorder.SubmitGuestOrderInput{
			ClientRequestID: "concurrent-round-2",
			Items: []guestorder.SubmitGuestOrderItemInput{
				{
					MenuItemID:        cat.sizedItemID,
					SizeID:            &cat.sizeMID,
					ModifierOptionIDs: []uuid.UUID{cat.reqOptNormalID},
					Quantity:          1,
				},
			},
		})
	require.Equal(t, http.StatusCreated, sub2Rec.Code, sub2Rec.Body.String())
	_, round2 := decodeEnvelope[guestorder.GuestOrderRequestResponse](t, sub2Rec)

	body1, err := json.Marshal(guestorder.ConfirmGuestOrderCommand{RequestID: uuid.New()})
	require.NoError(t, err)
	body2, err := json.Marshal(guestorder.ConfirmGuestOrderCommand{RequestID: uuid.New()})
	require.NoError(t, err)

	type confirmAttempt struct {
		path  string
		token string
		body  []byte
		rec   *httptest.ResponseRecorder
	}
	attempts := []confirmAttempt{
		{path: "/api/v1/guest-orders/" + round1.ID.String() + "/confirm", token: cashier1Token, body: body1},
		{path: "/api/v1/guest-orders/" + round2.ID.String() + "/confirm", token: cashier2Token, body: body2},
	}

	// Barrier releases both concurrent confirmations simultaneously.
	start := make(chan struct{})
	var ready sync.WaitGroup
	var done sync.WaitGroup
	ready.Add(len(attempts))
	done.Add(len(attempts))

	for i := range attempts {
		go func(idx int) {
			defer done.Done()
			req := httptest.NewRequest(http.MethodPost, attempts[idx].path, bytes.NewReader(attempts[idx].body))
			req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
			req.Header.Set("Authorization", "Bearer "+attempts[idx].token)
			rec := httptest.NewRecorder()

			ready.Done()
			<-start
			h.e.ServeHTTP(rec, req)
			attempts[idx].rec = rec
		}(i)
	}

	ready.Wait()
	close(start)
	done.Wait()

	require.Equal(t, http.StatusOK, attempts[0].rec.Code, attempts[0].rec.Body.String())
	require.Equal(t, http.StatusOK, attempts[1].rec.Code, attempts[1].rec.Body.String())

	_, res1 := decodeEnvelope[guestorder.ConfirmGuestOrderResponse](t, attempts[0].rec)
	_, res2 := decodeEnvelope[guestorder.ConfirmGuestOrderResponse](t, attempts[1].rec)

	require.NotEqual(t, uuid.Nil, res1.ServiceSessionID)
	require.Equal(t, res1.ServiceSessionID, res2.ServiceSessionID,
		"concurrent confirms on an empty table must attach to the same single Service Session")
	require.NotEqual(t, res1.OrderID, res2.OrderID,
		"each confirmed round must produce its own distinct Order")

	openSessions, err := h.q.ListOpenServiceSessionIDsForTable(ctx, tbl.ID)
	require.NoError(t, err)
	require.Len(t, openSessions, 1)
	require.Equal(t, res1.ServiceSessionID, openSessions[0].ID)

	var orderCount int
	require.NoError(t, guestorderTestDB.QueryRowContext(ctx,
		`SELECT count(*) FROM orders WHERE service_session_id = $1`, res1.ServiceSessionID).Scan(&orderCount))
	require.Equal(t, 2, orderCount)
}
