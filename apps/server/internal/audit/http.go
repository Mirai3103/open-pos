package audit

import (
	"fmt"
	"strconv"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/httpx"
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
)

// handleListAuditEvents pages through Manager-visible Audit Events.
//
//	@Summary		Danh sách nhật ký kiểm toán (Audit Events)
//	@Description	Trả về một trang sự kiện audit, mới nhất trước, sắp theo (occurred_at DESC, id DESC). Khoảng thời gian nửa mở [occurred_from, occurred_to) tối đa 31 ngày và bắt buộc, trừ khi có service_session_id; khi đó trả cả các phiên đã gộp vào phiên đó, không giới hạn thời gian. Phân trang bằng next_cursor opaque gắn với đúng bộ lọc đã tạo ra nó. Yêu cầu quyền audit.inspect.
//	@Tags			Audit
//	@Produce		json
//	@Security		BearerAuth
//	@Param			occurred_from		query		string		false	"Cận dưới (bao gồm), RFC 3339; bắt buộc khi không có service_session_id"
//	@Param			occurred_to			query		string		false	"Cận trên (không bao gồm), RFC 3339; tối đa 31 ngày"
//	@Param			actor_id			query		string		false	"ID nhân viên thực hiện sự kiện"
//	@Param			area				query		[]string	false	"Khu vực nghiệp vụ; lặp lại tham số để chọn nhiều"	Enums(sales, shift, preparation, catalog, staff, inventory, tables, store, promotions)	collectionFormat(multi)
//	@Param			event_type			query		string		false	"Loại sự kiện chính xác"
//	@Param			service_session_id	query		string		false	"ID phiên phục vụ; trả cả các phiên đã gộp vào nó, không cần khoảng thời gian"
//	@Param			limit				query		int			false	"Kích thước trang, mặc định 50, tối đa 100"
//	@Param			cursor				query		string		false	"next_cursor opaque của trang trước"
//	@Success		200					{object}	response.APIResponse{data=AuditEventPageResponse}
//	@Failure		400					{object}	response.APIResponse	"Khoảng thời gian thiếu hoặc quá 31 ngày, area/service_session_id/limit không hợp lệ, hoặc cursor lệch bộ lọc"
//	@Failure		401					{object}	response.APIResponse
//	@Failure		403					{object}	response.APIResponse	"Yêu cầu quyền audit.inspect"
//	@Router			/audit-events [get]
func (s *Slices) handleListAuditEvents(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return httpx.SendError(c, err, nil)
	}
	query, err := parseListAuditEventsQuery(c)
	if err != nil {
		return httpx.SendError(c, err, nil)
	}

	res, err := s.List.Handle(c.Request().Context(), actor, query)
	if err != nil {
		return httpx.SendError(c, err, nil)
	}
	return response.OK(c, res)
}

// handleListAuditActors lists the Staff Identities that appear as Audit Event
// actors.
//
//	@Summary		Nhân viên có trong nhật ký kiểm toán
//	@Description	Trả về danh sách nhân viên từng là tác nhân của ít nhất một sự kiện audit, sắp theo tên hiển thị, để bộ lọc nhật ký gợi ý tên. Yêu cầu quyền audit.inspect.
//	@Tags			Audit
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	response.APIResponse{data=[]ActorRef}
//	@Failure		401	{object}	response.APIResponse
//	@Failure		403	{object}	response.APIResponse	"Yêu cầu quyền audit.inspect"
//	@Router			/audit-events/actors [get]
func (s *Slices) handleListAuditActors(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return httpx.SendError(c, err, nil)
	}

	res, err := s.Actors.Handle(c.Request().Context(), actor)
	if err != nil {
		return httpx.SendError(c, err, nil)
	}
	return response.OK(c, res)
}

// parseListAuditEventsQuery parses the filter set at the HTTP boundary. Window
// presence, the 31-day cap and the area values are validated here so a
// malformed request never opens a read transaction; the handler re-checks the
// window because a direct caller can reach it without this parser.
func parseListAuditEventsQuery(c echo.Context) (ListAuditEventsQuery, error) {
	var query ListAuditEventsQuery

	occurredFrom, err := parseOptionalInstant(c.QueryParam("occurred_from"), "occurred_from")
	if err != nil {
		return query, err
	}
	occurredTo, err := parseOptionalInstant(c.QueryParam("occurred_to"), "occurred_to")
	if err != nil {
		return query, err
	}
	query.OccurredFrom = occurredFrom
	query.OccurredTo = occurredTo

	query.ActorID, err = parseOptionalUUID(c.QueryParam("actor_id"), "actor_id")
	if err != nil {
		return query, err
	}
	query.ServiceSessionID, err = parseOptionalUUID(c.QueryParam("service_session_id"), "service_session_id")
	if err != nil {
		return query, err
	}

	for _, raw := range c.QueryParams()["area"] {
		area, ok := ParseArea(raw)
		if !ok {
			return query, fmt.Errorf("%w: area %q is not a requestable business area",
				response.ErrInvalid, raw)
		}
		query.Areas = append(query.Areas, area)
	}

	query.EventType = c.QueryParam("event_type")

	if raw := c.QueryParam("limit"); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil || limit < 1 {
			return query, fmt.Errorf("%w: limit must be an integer of at least 1", response.ErrInvalid)
		}
		query.Limit = limit
	}
	query.Cursor = c.QueryParam("cursor")
	return query, nil
}

// parseOptionalInstant parses an optional RFC 3339 query instant.
func parseOptionalInstant(raw, name string) (*time.Time, error) {
	if raw == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return nil, fmt.Errorf("%w: %s must be an RFC 3339 instant", response.ErrInvalid, name)
	}
	return &parsed, nil
}

// parseOptionalUUID parses an optional UUID query parameter.
func parseOptionalUUID(raw, name string) (*uuid.UUID, error) {
	if raw == "" {
		return nil, nil
	}
	parsed, err := uuid.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: %s must be a UUID", response.ErrInvalid, name)
	}
	return &parsed, nil
}
