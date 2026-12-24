package guestorder

import (
	"database/sql"
	"net/http"
	"sync"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/changes"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/httpx"
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/labstack/echo/v4"
)

const (
	defaultWriteRateLimitPerMinute = 20
	defaultWriteRateLimitBurst     = 5
	// The read limit only has to stop a runaway client and must never block a
	// real one. The whole cafe can share one IP behind NAT or a proxy, and each
	// phone polls status every 6 s (10 a minute) on top of page loads and
	// returning to the tab. 100 phones make about 1,200 reads a minute, so 3,000
	// leaves more than twice that.
	defaultReadRateLimitPerMinute = 3000
	rateLimitedVietnameseMessage  = "Bạn gửi yêu cầu quá nhanh, vui lòng chờ giây lát rồi thử lại."
)

// Slices aggregates all public guest and authenticated staff handlers for the
// Guest QR Table Ordering vertical slice.
type Slices struct {
	Runner       *Runner
	Guest        *GuestService
	StaffInbox   *StaffInboxHandler
	StaffActions *StaffActionsHandler
	QRAdmin      *QRAdminHandler
	WriteLimiter *WriteRateLimiter
	ReadLimiter  *auth.RateLimiter

	stopCleanup func()
	closeOnce   sync.Once
}

// NewSlices wires every Guest Order handler onto one Runner and GuestService.
func NewSlices(
	db *sql.DB,
	queries *sqlc.Queries,
	roundAcceptor RoundAcceptor,
	bankShortName BankShortNameLookup,
) *Slices {
	runner := NewRunner(db, queries)
	readLimiter := auth.NewRateLimiter(defaultReadRateLimitPerMinute, time.Minute)
	return &Slices{
		ReadLimiter:  readLimiter,
		stopCleanup:  readLimiter.StartCleanup(),
		Runner:       runner,
		Guest:        NewGuestService(db, queries, bankShortName),
		StaffInbox:   NewStaffInboxHandler(runner),
		StaffActions: NewStaffActionsHandler(runner, roundAcceptor),
		QRAdmin:      NewQRAdminHandler(runner),
		WriteLimiter: NewWriteRateLimiterWithBurst(defaultWriteRateLimitPerMinute, time.Minute, defaultWriteRateLimitBurst),
	}
}

// Close stops the read limiter's background cleanup goroutine started by
// NewSlices. It is safe to call more than once.
func (s *Slices) Close() {
	s.closeOnce.Do(s.stopCleanup)
}

// SetChanges publishes change signals for staff commands and guest writes.
// Confirming a guest order writes Sales and Preparation data too. Call it
// during wiring, before serving.
func (s *Slices) SetChanges(hub *changes.Hub) {
	s.Runner.SetChanges(hub, changes.TopicGuestOrders, changes.TopicSales, changes.TopicPreparation)
	s.Guest.changes = hub
}

// RegisterRoutes mounts public guest routes (/guest/t/:token/*) and
// authenticated staff routes (/guest-orders/*, /tables/qr-codes, /tables/:id/qr*)
// directly on v1. Static segments are registered before parameterized segments.
func (s *Slices) RegisterRoutes(v1 *echo.Group, authn *auth.Middleware) {
	// Public guest routes (no staff authentication).
	v1.GET("/guest/t/:token/menu", s.handleGetGuestMenu, s.rateLimitGuestRead())
	v1.GET("/guest/t/:token/status", s.handleGetGuestStatus, s.rateLimitGuestRead())
	v1.POST("/guest/t/:token/orders", s.handleSubmitGuestOrder, s.rateLimitGuestWrite())
	v1.POST("/guest/t/:token/bill-request", s.handleRequestGuestBill, s.rateLimitGuestWrite())

	// Staff POS inbox & resolution routes.
	v1.GET("/guest-orders/inbox", s.handleGetStaffInbox,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.POST("/guest-orders/:id/confirm", s.handleConfirmGuestOrder,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.POST("/guest-orders/:id/reject", s.handleRejectGuestOrder,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.POST("/guest-orders/bill-requests/:id/acknowledge", s.handleAcknowledgeBillRequest,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))

	// Staff Table QR routes (static /tables/qr-codes before /tables/:id/qr).
	v1.GET("/tables/qr-codes", s.handleListTableQRCodes,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.GET("/tables/:id/qr", s.handleGetTableQR,
		authn.RequireAuth(), authn.RequireCapability(CapSalesOperate))
	v1.POST("/tables/:id/qr/rotate", s.handleRotateTableQR,
		authn.RequireAuth(), authn.RequireCapability(CapTablesAdminister))
}

var httpErrors = response.ErrorMapper{
	{Target: ErrTableNotFound, Spec: response.ErrorSpec{
		Status: http.StatusNotFound, Code: "GUEST_TABLE_NOT_FOUND", Message: ErrTableNotFound.Error(),
	}},
	{Target: ErrStaffTableNotFound, Spec: response.ErrorSpec{
		Status: http.StatusNotFound, Code: "TABLE_NOT_FOUND", Message: ErrStaffTableNotFound.Error(),
	}},
	{Target: ErrFeatureDisabled, Spec: response.ErrorSpec{
		Status: http.StatusForbidden, Code: "GUEST_ORDER_DISABLED", Message: ErrFeatureDisabled.Error(),
	}},
	{Target: ErrTableUnavailable, Spec: response.ErrorSpec{
		Status: http.StatusConflict, Code: "TABLE_UNAVAILABLE", Message: ErrTableUnavailable.Error(),
	}},
	{Target: ErrShiftClosed, Spec: response.ErrorSpec{
		Status: http.StatusConflict, Code: "SHIFT_NOT_OPEN", Message: ErrShiftClosed.Error(),
	}},
	{Target: ErrTooManyPendingRequests, Spec: response.ErrorSpec{
		Status: http.StatusTooManyRequests, Code: "TOO_MANY_PENDING_REQUESTS", Message: ErrTooManyPendingRequests.Error(),
	}},
	{Target: ErrRateLimited, Spec: response.ErrorSpec{
		Status: http.StatusTooManyRequests, Code: "RATE_LIMITED", Message: rateLimitedVietnameseMessage,
	}},
	{Target: ErrTooManyItems, Spec: response.ErrorSpec{
		Status: http.StatusBadRequest, Code: "TOO_MANY_ITEMS",
	}},
	{Target: ErrEmptyItems, Spec: response.ErrorSpec{
		Status: http.StatusBadRequest, Code: "EMPTY_ITEMS", Message: ErrEmptyItems.Error(),
	}},
	{Target: ErrInvalidSelection, Spec: response.ErrorSpec{
		Status: http.StatusBadRequest, Code: "INVALID_SELECTION",
	}},
	{Target: ErrItemUnavailable, Spec: response.ErrorSpec{
		Status: http.StatusConflict, Code: "ITEM_UNAVAILABLE",
	}},
	{Target: ErrRequestNotFound, Spec: response.ErrorSpec{
		Status: http.StatusNotFound, Code: "GUEST_ORDER_NOT_FOUND", Message: ErrRequestNotFound.Error(),
	}},
	{Target: ErrBillRequestNotFound, Spec: response.ErrorSpec{
		Status: http.StatusNotFound, Code: "GUEST_BILL_REQUEST_NOT_FOUND", Message: ErrBillRequestNotFound.Error(),
	}},
	{Target: ErrRequestAlreadyResolved, Spec: response.ErrorSpec{
		Status: http.StatusConflict, Code: "GUEST_ORDER_ALREADY_RESOLVED", Message: ErrRequestAlreadyResolved.Error(),
	}},
	{Target: ErrAmbiguousTableSession, Spec: response.ErrorSpec{
		Status: http.StatusConflict, Code: "AMBIGUOUS_TABLE_SESSION", Message: ErrAmbiguousTableSession.Error(),
	}},
	{Target: ErrReasonRequired, Spec: response.ErrorSpec{
		Status: http.StatusBadRequest, Code: "INVALID_REJECTION_REASON",
	}},
	{Target: response.ErrInvalid, Spec: response.ErrorSpec{
		Status: http.StatusBadRequest, Code: "INVALID_INPUT",
	}},
}

// MapHTTPError maps guestorder domain errors and validation errors to
// *response.CodedError.
func MapHTTPError(err error) error {
	return httpx.PipelineErrors.Map(httpErrors.Map(err))
}

func sendError(c echo.Context, err error) error {
	return httpx.SendError(c, err, MapHTTPError)
}

func (s *Slices) rateLimitGuestWrite() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			if s.WriteLimiter != nil && !s.WriteLimiter.Allow(c.RealIP()) {
				return sendError(c, ErrRateLimited)
			}
			return next(c)
		}
	}
}

func (s *Slices) rateLimitGuestRead() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			if !s.ReadLimiter.Allow(c.RealIP()) {
				return sendError(c, ErrRateLimited)
			}
			return next(c)
		}
	}
}

// handleGetGuestMenu loads the store, table, and live menu for a table QR token.
//
//	@Summary		Get guest table menu
//	@Description	Loads store name, table name, ordering availability, and live menu for a table QR token
//	@Tags			guest
//	@Produce		json
//	@Param			token	path		string	true	"Table QR token"
//	@Success		200		{object}	response.APIResponse{data=GuestMenuResponse}
//	@Failure		404		{object}	response.APIResponse
//	@Failure		429		{object}	response.APIResponse
//	@Router			/guest/t/{token}/menu [get]
func (s *Slices) handleGetGuestMenu(c echo.Context) error {
	res, err := s.Guest.GetGuestMenu(c.Request().Context(), c.Param("token"))
	if err != nil {
		return sendError(c, err)
	}
	return response.OK(c, res)
}

// handleGetGuestStatus loads the table's pending/rejected rounds, active sessions, totals, and VietQR details.
//
//	@Summary		Get guest table status
//	@Description	Polls pending and recently rejected guest rounds, active confirmed orders, preparation states, totals, bill call state, and optional VietQR
//	@Tags			guest
//	@Produce		json
//	@Param			token	path		string	true	"Table QR token"
//	@Success		200		{object}	response.APIResponse{data=GuestTableStatusResponse}
//	@Failure		404		{object}	response.APIResponse
//	@Failure		429		{object}	response.APIResponse
//	@Router			/guest/t/{token}/status [get]
func (s *Slices) handleGetGuestStatus(c echo.Context) error {
	res, err := s.Guest.GetGuestTableStatus(c.Request().Context(), c.Param("token"))
	if err != nil {
		return sendError(c, err)
	}
	return response.OK(c, res)
}

// handleSubmitGuestOrder submits a new unconfirmed guest ordering round for a table.
//
//	@Summary		Submit guest order round
//	@Description	Validates and submits a new pending guest ordering round idempotent on (table_id, client_request_id)
//	@Tags			guest
//	@Accept			json
//	@Produce		json
//	@Param			token	path		string					true	"Table QR token"
//	@Param			request	body		SubmitGuestOrderInput	true	"Guest order round"
//	@Success		200		{object}	response.APIResponse{data=GuestOrderRequestResponse}
//	@Success		201		{object}	response.APIResponse{data=GuestOrderRequestResponse}
//	@Failure		400		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Failure		404		{object}	response.APIResponse
//	@Failure		409		{object}	response.APIResponse
//	@Failure		429		{object}	response.APIResponse
//	@Router			/guest/t/{token}/orders [post]
func (s *Slices) handleSubmitGuestOrder(c echo.Context) error {
	in, err := httpx.BindBody[SubmitGuestOrderInput](c)
	if err != nil {
		return sendError(c, err)
	}
	status, res, err := s.Guest.SubmitGuestOrder(c.Request().Context(), c.Param("token"), in)
	if err != nil {
		return sendError(c, err)
	}
	return httpx.SendResult(c, status, res)
}

// handleRequestGuestBill signals staff that the table wants to pay.
//
//	@Summary		Request bill at table
//	@Description	Idempotently opens a guest bill call for the table
//	@Tags			guest
//	@Produce		json
//	@Param			token	path		string	true	"Table QR token"
//	@Success		200		{object}	response.APIResponse{data=GuestBillRequestResponse}
//	@Failure		403		{object}	response.APIResponse
//	@Failure		404		{object}	response.APIResponse
//	@Failure		409		{object}	response.APIResponse
//	@Failure		429		{object}	response.APIResponse
//	@Router			/guest/t/{token}/bill-request [post]
func (s *Slices) handleRequestGuestBill(c echo.Context) error {
	res, err := s.Guest.RequestGuestBill(c.Request().Context(), c.Param("token"))
	if err != nil {
		return sendError(c, err)
	}
	return response.OK(c, res)
}

// handleGetStaffInbox lists all pending guest order requests and open bill calls.
//
//	@Summary		Get staff guest-order inbox
//	@Description	Lists all pending guest order requests (oldest first) and open guest bill calls
//	@Tags			guest-orders
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	response.APIResponse{data=StaffInboxResponse}
//	@Failure		401	{object}	response.APIResponse
//	@Failure		403	{object}	response.APIResponse
//	@Router			/guest-orders/inbox [get]
func (s *Slices) handleGetStaffInbox(c echo.Context) error {
	return httpx.SendRead(c, MapHTTPError, s.StaffInbox.Handle)
}

// handleConfirmGuestOrder confirms a pending guest order request into Sales and KDS.
//
//	@Summary		Confirm guest order request
//	@Description	Confirms a pending guest order round into a dine-in Service Session, Check, Order, and KDS Preparation Units
//	@Tags			guest-orders
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string						true	"Guest Order Request ID"
//	@Param			request	body		ConfirmGuestOrderCommand	true	"Confirm options and optional item adjustments"
//	@Success		200		{object}	response.APIResponse{data=ConfirmGuestOrderResponse}
//	@Failure		400		{object}	response.APIResponse
//	@Failure		401		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Failure		404		{object}	response.APIResponse
//	@Failure		409		{object}	response.APIResponse
//	@Router			/guest-orders/{id}/confirm [post]
func (s *Slices) handleConfirmGuestOrder(c echo.Context) error {
	actor, ids, cmd, err := httpx.BindCommand[ConfirmGuestOrderCommand](c, "id")
	if err != nil {
		return sendError(c, err)
	}
	status, res, err := s.StaffActions.Confirm(c.Request().Context(), actor, ids[0], cmd)
	if err != nil {
		return sendError(c, err)
	}
	return httpx.SendResult(c, status, res)
}

// handleRejectGuestOrder rejects a pending guest order request with a reason.
//
//	@Summary		Reject guest order request
//	@Description	Marks a pending guest order request as REJECTED with a reason code and optional note
//	@Tags			guest-orders
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string					true	"Guest Order Request ID"
//	@Param			request	body		RejectGuestOrderCommand	true	"Rejection reason"
//	@Success		200		{object}	response.APIResponse{data=GuestOrderRequestResponse}
//	@Failure		400		{object}	response.APIResponse
//	@Failure		401		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Failure		404		{object}	response.APIResponse
//	@Failure		409		{object}	response.APIResponse
//	@Router			/guest-orders/{id}/reject [post]
func (s *Slices) handleRejectGuestOrder(c echo.Context) error {
	actor, ids, cmd, err := httpx.BindCommand[RejectGuestOrderCommand](c, "id")
	if err != nil {
		return sendError(c, err)
	}
	status, res, err := s.StaffActions.Reject(c.Request().Context(), actor, ids[0], cmd)
	if err != nil {
		return sendError(c, err)
	}
	return httpx.SendResult(c, status, res)
}

// handleAcknowledgeBillRequest acknowledges an open guest bill call.
//
//	@Summary		Acknowledge guest bill request
//	@Description	Marks an open guest bill request as ACKNOWLEDGED
//	@Tags			guest-orders
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string							true	"Guest Bill Request ID"
//	@Param			request	body		AcknowledgeBillRequestCommand	true	"Acknowledge command"
//	@Success		200		{object}	response.APIResponse{data=GuestBillRequestResponse}
//	@Failure		400		{object}	response.APIResponse
//	@Failure		401		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Failure		404		{object}	response.APIResponse
//	@Failure		409		{object}	response.APIResponse
//	@Router			/guest-orders/bill-requests/{id}/acknowledge [post]
func (s *Slices) handleAcknowledgeBillRequest(c echo.Context) error {
	actor, ids, cmd, err := httpx.BindCommand[AcknowledgeBillRequestCommand](c, "id")
	if err != nil {
		return sendError(c, err)
	}
	status, res, err := s.StaffActions.AcknowledgeBill(c.Request().Context(), actor, ids[0], cmd)
	if err != nil {
		return sendError(c, err)
	}
	return httpx.SendResult(c, status, res)
}

// handleListTableQRCodes lists QR tokens for every Table for batch printing.
//
//	@Summary		List all table QR codes
//	@Description	Returns every Table's stable QR token and relative guest path for batch printing
//	@Tags			tables
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	response.APIResponse{data=[]TableQRResponse}
//	@Failure		401	{object}	response.APIResponse
//	@Failure		403	{object}	response.APIResponse
//	@Router			/tables/qr-codes [get]
func (s *Slices) handleListTableQRCodes(c echo.Context) error {
	return httpx.SendRead(c, MapHTTPError, s.QRAdmin.ListTableQRCodes)
}

// handleGetTableQR returns the stable QR token for a single Table.
//
//	@Summary		Get table QR code
//	@Description	Returns the Table's stable QR token and relative guest path, provisioning one if absent
//	@Tags			tables
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		string	true	"Table ID"
//	@Success		200	{object}	response.APIResponse{data=TableQRResponse}
//	@Failure		400	{object}	response.APIResponse
//	@Failure		401	{object}	response.APIResponse
//	@Failure		403	{object}	response.APIResponse
//	@Failure		404	{object}	response.APIResponse
//	@Router			/tables/{id}/qr [get]
func (s *Slices) handleGetTableQR(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	tableID, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return sendError(c, err)
	}
	res, err := s.QRAdmin.GetTableQR(c.Request().Context(), actor, tableID)
	if err != nil {
		return sendError(c, err)
	}
	return response.OK(c, res)
}

// handleRotateTableQR replaces a Table's QR token atomically.
//
//	@Summary		Rotate table QR code
//	@Description	Replaces a Table's QR token atomically, immediately invalidating the previous QR code
//	@Tags			tables
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string					true	"Table ID"
//	@Param			request	body		RotateTableQRCommand	true	"Rotate command"
//	@Success		200		{object}	response.APIResponse{data=TableQRResponse}
//	@Failure		400		{object}	response.APIResponse
//	@Failure		401		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Failure		404		{object}	response.APIResponse
//	@Failure		409		{object}	response.APIResponse
//	@Router			/tables/{id}/qr/rotate [post]
func (s *Slices) handleRotateTableQR(c echo.Context) error {
	actor, ids, cmd, err := httpx.BindCommand[RotateTableQRCommand](c, "id")
	if err != nil {
		return sendError(c, err)
	}
	status, res, err := s.QRAdmin.RotateTableQR(c.Request().Context(), actor, ids[0], cmd)
	if err != nil {
		return sendError(c, err)
	}
	return httpx.SendResult(c, status, res)
}
