package staff

import (
	"fmt"
	"net/http"

	"github.com/Mirai3103/open-pos/internal/platform/command"
	"github.com/Mirai3103/open-pos/internal/platform/httpx"
	"github.com/Mirai3103/open-pos/internal/response"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
)

// httpErrors maps the pipeline's and the slice's sentinels onto the staff
// contract. response.ErrNotFound, ErrConflict, ErrManagerInvariant and
// ErrInvalid fall through to response.Error, which keeps today's codes and
// messages. A denial's audited reason (for example "pin rejected") is never
// part of the message sent to a client.
var httpErrors = response.ErrorMapper{
	{Target: ErrInvalidManagerPIN, Spec: response.ErrorSpec{
		Status: http.StatusForbidden, Code: "FORBIDDEN", Message: "PIN Quản lý không đúng"}},
	{Target: command.ErrRequestConflict, Spec: response.ErrorSpec{
		Status: http.StatusConflict, Code: "REQUEST_CONFLICT", Message: "mã yêu cầu (request_id) đã được dùng cho payload khác"}},
	{Target: command.ErrForbidden, Spec: response.ErrorSpec{
		Status: http.StatusForbidden, Code: "FORBIDDEN", Message: "Bạn không có quyền thực hiện thao tác này"}},
	{Target: command.ErrUnauthorized, Spec: response.ErrorSpec{
		Status: http.StatusUnauthorized, Code: "UNAUTHORIZED", Message: "Phiên đăng nhập đã hết hạn hoặc bị thu hồi"}},
}

func sendError(c echo.Context, err error) error { return httpx.SendError(c, err, httpErrors.Map) }

// targetID parses the {id} path parameter.
func targetID(c echo.Context) (uuid.UUID, error) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return uuid.Nil, fmt.Errorf("%w: invalid staff id", response.ErrInvalid)
	}
	return id, nil
}

// bindAndValidate binds the JSON body into a new T and validates it.
func bindAndValidate[T any](c echo.Context) (T, error) {
	var req T
	if err := c.Bind(&req); err != nil {
		return req, fmt.Errorf("%w: invalid payload", response.ErrInvalid)
	}
	if err := c.Validate(&req); err != nil {
		return req, fmt.Errorf("%w: %s", response.ErrInvalid, err.Error())
	}
	return req, nil
}

// handleMe returns the caller's profile.
//
//	@Summary		Lấy thông tin tài khoản hiện tại
//	@Description	Trả về thông tin hồ sơ và quyền hạn của nhân viên đang đăng nhập
//	@Tags			Staff
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	response.APIResponse{data=auth.StaffProfileResponse}
//	@Failure		401	{object}	response.APIResponse
//	@Failure		403	{object}	response.APIResponse
//	@Router			/staff/me [get]
func (s *Slices) handleMe(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	out, err := s.Me.Handle(c.Request().Context(), actor)
	if err != nil {
		return sendError(c, err)
	}
	return response.OK(c, out)
}

// handleList returns every staff member.
//
//	@Summary		Danh sách tất cả nhân viên
//	@Description	Trả về danh sách tất cả nhân viên kèm vai trò
//	@Tags			Staff
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	response.APIResponse{data=[]StaffDetailResponse}
//	@Failure		401	{object}	response.APIResponse
//	@Failure		403	{object}	response.APIResponse
//	@Failure		500	{object}	response.APIResponse
//	@Router			/staff [get]
func (s *Slices) handleList(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	out, err := s.List.Handle(c.Request().Context(), actor)
	if err != nil {
		return sendError(c, err)
	}
	return response.OK(c, out)
}

// handleCreate creates a staff member.
//
//	@Summary		Tạo tài khoản nhân viên mới
//	@Description	Quản lý tạo nhân viên mới với mã đăng nhập, mã PIN và danh sách vai trò
//	@Tags			Staff
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			request	body		CreateStaffRequest	true	"Thông tin nhân viên mới"
//	@Success		201		{object}	response.APIResponse{data=StaffDetailResponse}
//	@Failure		400		{object}	response.APIResponse
//	@Failure		401		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Failure		409		{object}	response.APIResponse
//	@Failure		500		{object}	response.APIResponse
//	@Router			/staff [post]
func (s *Slices) handleCreate(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	req, err := bindAndValidate[CreateStaffRequest](c)
	if err != nil {
		return sendError(c, err)
	}
	status, out, err := s.Create.Handle(c.Request().Context(), actor, req)
	if err != nil {
		return sendError(c, err)
	}
	return httpx.SendResult(c, status, out)
}

// handleUpdate changes a staff member's profile and roles.
//
//	@Summary		Cập nhật thông tin và vai trò nhân viên
//	@Description	Đổi tên hiển thị, mã đăng nhập và toàn bộ vai trò trong một lệnh (ADR-063). Không có thay đổi thì không ghi sự kiện kiểm toán.
//	@Tags			Staff
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string				true	"Staff ID"
//	@Param			request	body		UpdateStaffRequest	true	"Thông tin mới"
//	@Success		200		{object}	response.APIResponse{data=StaffDetailResponse}
//	@Failure		400		{object}	response.APIResponse
//	@Failure		401		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Failure		404		{object}	response.APIResponse
//	@Failure		409		{object}	response.APIResponse
//	@Failure		500		{object}	response.APIResponse
//	@Router			/staff/{id} [patch]
func (s *Slices) handleUpdate(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	id, err := targetID(c)
	if err != nil {
		return sendError(c, err)
	}
	req, err := bindAndValidate[UpdateStaffRequest](c)
	if err != nil {
		return sendError(c, err)
	}
	status, out, err := s.Update.Handle(c.Request().Context(), actor, id, req)
	if err != nil {
		return sendError(c, err)
	}
	return httpx.SendResult(c, status, out)
}

// handleSetEnabled enables or disables a staff account.
//
//	@Summary		Bật hoặc vô hiệu hóa tài khoản nhân viên
//	@Description	Kích hoạt hoặc ngưng kích hoạt tài khoản nhân viên
//	@Tags			Staff
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string					true	"Staff ID"
//	@Param			request	body		SetStaffEnabledRequest	true	"Thông tin trạng thái"
//	@Success		200		{object}	response.APIResponse{data=StaffDetailResponse}
//	@Failure		400		{object}	response.APIResponse
//	@Failure		401		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Failure		404		{object}	response.APIResponse
//	@Failure		409		{object}	response.APIResponse
//	@Failure		500		{object}	response.APIResponse
//	@Router			/staff/{id}/enabled [patch]
func (s *Slices) handleSetEnabled(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	id, err := targetID(c)
	if err != nil {
		return sendError(c, err)
	}
	req, err := bindAndValidate[SetStaffEnabledRequest](c)
	if err != nil {
		return sendError(c, err)
	}
	status, out, err := s.SetEnabled.Handle(c.Request().Context(), actor, id, req)
	if err != nil {
		return sendError(c, err)
	}
	return httpx.SendResult(c, status, out)
}

// handleReplaceRoles replaces a staff member's roles.
//
//	@Summary		Cập nhật danh sách vai trò nhân viên
//	@Description	Thay thế toàn bộ vai trò của nhân viên bằng danh sách mới. Không có thay đổi thì không ghi sự kiện kiểm toán.
//	@Tags			Staff
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string						true	"Staff ID"
//	@Param			request	body		ReplaceStaffRolesRequest	true	"Danh sách vai trò mới"
//	@Success		200		{object}	response.APIResponse{data=StaffDetailResponse}
//	@Failure		400		{object}	response.APIResponse
//	@Failure		401		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Failure		404		{object}	response.APIResponse
//	@Failure		409		{object}	response.APIResponse
//	@Failure		500		{object}	response.APIResponse
//	@Router			/staff/{id}/roles [put]
func (s *Slices) handleReplaceRoles(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	id, err := targetID(c)
	if err != nil {
		return sendError(c, err)
	}
	req, err := bindAndValidate[ReplaceStaffRolesRequest](c)
	if err != nil {
		return sendError(c, err)
	}
	status, out, err := s.ReplaceRoles.Handle(c.Request().Context(), actor, id, req)
	if err != nil {
		return sendError(c, err)
	}
	return httpx.SendResult(c, status, out)
}

// handleResetPin resets a staff member's PIN.
//
//	@Summary		Đặt lại mã PIN nhân viên
//	@Description	Quản lý đặt lại mã PIN cho nhân viên và thu hồi các phiên đăng nhập hiện tại
//	@Tags			Staff
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string					true	"Staff ID"
//	@Param			request	body		ResetStaffPinRequest	true	"Mã PIN mới"
//	@Success		200		{object}	response.APIResponse{data=map[string]string}
//	@Failure		400		{object}	response.APIResponse
//	@Failure		401		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Failure		404		{object}	response.APIResponse
//	@Failure		500		{object}	response.APIResponse
//	@Router			/staff/{id}/reset-pin [post]
func (s *Slices) handleResetPin(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	id, err := targetID(c)
	if err != nil {
		return sendError(c, err)
	}
	req, err := bindAndValidate[ResetStaffPinRequest](c)
	if err != nil {
		return sendError(c, err)
	}
	status, out, err := s.ResetPin.Handle(c.Request().Context(), actor, id, req)
	if err != nil {
		return sendError(c, err)
	}
	return httpx.SendResult(c, status, out)
}
