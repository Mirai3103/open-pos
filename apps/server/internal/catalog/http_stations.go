package catalog

import (
	"fmt"
	"strconv"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/httpx"
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/labstack/echo/v4"
)

// handleListStations godoc
//
//	@Summary		Danh sách quầy pha chế / bếp
//	@Description	Trả về danh sách các quầy pha chế đang hoạt động (hoặc cả quầy đã ngừng sử dụng khi include_retired=true). Yêu cầu đăng nhập nhân viên.
//	@Tags			Catalog
//	@Produce		json
//	@Security		BearerAuth
//	@Param			include_retired	query		bool	false	"Bao gồm cả quầy đã ngừng sử dụng"
//	@Success		200				{object}	response.APIResponse{data=StationsListResponse}
//	@Failure		400				{object}	response.APIResponse
//	@Failure		401				{object}	response.APIResponse
//	@Failure		403				{object}	response.APIResponse
//	@Failure		500				{object}	response.APIResponse
//	@Router			/catalog/stations [get]
func (s *Slices) handleListStations(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	includeRetired := false
	if raw := c.QueryParam("include_retired"); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			return sendError(c, fmt.Errorf("%w: invalid include_retired value %q", response.ErrInvalid, raw))
		}
		includeRetired = parsed
	}
	res, err := s.ListStations.Handle(c.Request().Context(), actor, includeRetired)
	if err != nil {
		return sendError(c, err)
	}
	return response.OK(c, res)
}

// handleCreateStation godoc
//
//	@Summary		Tạo quầy pha chế / bếp
//	@Description	Tạo một quầy pha chế mới khi tính năng preparation_stations đang bật. Yêu cầu quyền catalog.administer_structure.
//	@Tags			Catalog
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			request	body		CreateStationRequest	true	"Thông tin tạo quầy pha chế"
//	@Success		201		{object}	response.APIResponse{data=StationResponse}
//	@Failure		400		{object}	response.APIResponse
//	@Failure		401		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Failure		409		{object}	response.APIResponse
//	@Failure		500		{object}	response.APIResponse
//	@Router			/catalog/stations [post]
func (s *Slices) handleCreateStation(c echo.Context) error {
	actor, _, req, err := httpx.BindCommand[CreateStationRequest](c)
	if err != nil {
		return sendError(c, err)
	}
	return httpx.SendCommand(c, MapHTTPError, actor, s.CreateStation.Handle, CreateStationCommand(req))
}

// handleUpdateStation godoc
//
//	@Summary		Cập nhật quầy pha chế / bếp
//	@Description	Cập nhật tên và thứ tự hiển thị của quầy pha chế khi tính năng preparation_stations đang bật. Yêu cầu quyền catalog.administer_structure.
//	@Tags			Catalog
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			station_id	path		string					true	"Station ID (UUID)"
//	@Param			request		body		UpdateStationRequest	true	"Thông tin cập nhật quầy pha chế"
//	@Success		200			{object}	response.APIResponse{data=StationResponse}
//	@Failure		400			{object}	response.APIResponse
//	@Failure		401			{object}	response.APIResponse
//	@Failure		403			{object}	response.APIResponse
//	@Failure		404			{object}	response.APIResponse
//	@Failure		409			{object}	response.APIResponse
//	@Failure		500			{object}	response.APIResponse
//	@Router			/catalog/stations/{station_id} [patch]
func (s *Slices) handleUpdateStation(c echo.Context) error {
	actor, ids, req, err := httpx.BindCommand[UpdateStationRequest](c, "station_id")
	if err != nil {
		return sendError(c, err)
	}
	return httpx.SendCommand(c, MapHTTPError, actor, s.UpdateStation.Handle, UpdateStationCommand{
		RequestID:    req.RequestID,
		StationID:    ids[0],
		Name:         req.Name,
		DisplayOrder: req.DisplayOrder,
	})
}

// handleRetireStation godoc
//
//	@Summary		Ngừng sử dụng quầy pha chế / bếp
//	@Description	Đánh dấu ngừng sử dụng vĩnh viễn quầy pha chế và gỡ phân bổ quầy khỏi các danh mục liên quan khi tính năng preparation_stations đang bật. Yêu cầu quyền catalog.administer_structure.
//	@Tags			Catalog
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			station_id	path		string			true	"Station ID (UUID)"
//	@Param			request		body		RetireRequest	true	"Lý do và ghi chú ngừng sử dụng"
//	@Success		200			{object}	response.APIResponse{data=StationResponse}
//	@Failure		400			{object}	response.APIResponse
//	@Failure		401			{object}	response.APIResponse
//	@Failure		403			{object}	response.APIResponse
//	@Failure		404			{object}	response.APIResponse
//	@Failure		409			{object}	response.APIResponse
//	@Failure		500			{object}	response.APIResponse
//	@Router			/catalog/stations/{station_id}/retirement [post]
func (s *Slices) handleRetireStation(c echo.Context) error {
	actor, ids, req, err := httpx.BindCommand[RetireRequest](c, "station_id")
	if err != nil {
		return sendError(c, err)
	}
	return httpx.SendCommand(c, MapHTTPError, actor, s.RetireStation.Handle, RetireStationCommand{
		RequestID: req.RequestID,
		StationID: ids[0],
		Reason:    req.Reason,
		Note:      req.Note,
	})
}
