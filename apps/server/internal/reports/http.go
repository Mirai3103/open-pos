package reports

import (
	"fmt"
	"net/http"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/httpx"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/period"
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/labstack/echo/v4"
)

const xlsxContentType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

var httpErrors = response.ErrorMapper{
	{Target: ErrShiftNotReadyForHandover, Spec: response.ErrorSpec{Status: http.StatusConflict, Code: "SHIFT_NOT_RECONCILING_OR_CLOSED", Message: ErrShiftNotReadyForHandover.Error()}},
	{Target: ErrInvalidPeriod, Spec: response.ErrorSpec{Status: http.StatusBadRequest, Code: "INVALID_PERIOD"}},
	{Target: response.ErrInvalid, Spec: response.ErrorSpec{Status: http.StatusBadRequest, Code: "INVALID_INPUT"}},
}

// MapHTTPError maps reports domain errors to *response.CodedError.
func MapHTTPError(err error) error { return httpErrors.Map(err) }

func sendError(c echo.Context, err error) error { return httpx.SendError(c, err, MapHTTPError) }

// handleOverview returns the Core POS overview and revenue report.
//
//	@Summary		Overview & revenue report
//	@Description	Finalized sales revenue, actual cashflow, previous-period comparison, optional live active session summary, and contiguous daily/hourly series in [from, to). Requires reports.view.
//	@Tags			reports
//	@Produce		json
//	@Security		BearerAuth
//	@Param			from				query		string	true	"RFC 3339 start (inclusive)"
//	@Param			to					query		string	true	"RFC 3339 end (exclusive)"
//	@Param			tz_offset_minutes	query		int		false	"Client UTC offset in minutes for local day/hour buckets (-720..840)"
//	@Success		200					{object}	response.APIResponse{data=OverviewReportResponse}
//	@Failure		400					{object}	response.APIResponse
//	@Failure		401					{object}	response.APIResponse
//	@Failure		403					{object}	response.APIResponse
//	@Router			/reports/overview [get]
func (s *Slices) handleOverview(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	out, err := s.Reads.Overview(c.Request().Context(), actor, period.FromValues(c.QueryParams()))
	if err != nil {
		return sendError(c, err)
	}
	return response.OK(c, out)
}

// handleProducts returns the Core POS products, categories, sizes, and modifiers report.
//
//	@Summary		Products & modifiers report
//	@Description	Category totals, menu item and size sales (including active zero-movers), and modifier option selections in [from, to). Requires reports.view.
//	@Tags			reports
//	@Produce		json
//	@Security		BearerAuth
//	@Param			from				query		string	true	"RFC 3339 start (inclusive)"
//	@Param			to					query		string	true	"RFC 3339 end (exclusive)"
//	@Param			tz_offset_minutes	query		int		false	"Client UTC offset in minutes for local day/hour buckets (-720..840)"
//	@Success		200					{object}	response.APIResponse{data=ProductsReportResponse}
//	@Failure		400					{object}	response.APIResponse
//	@Failure		401					{object}	response.APIResponse
//	@Failure		403					{object}	response.APIResponse
//	@Router			/reports/products [get]
func (s *Slices) handleProducts(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	out, err := s.Reads.Products(c.Request().Context(), actor, period.FromValues(c.QueryParams()))
	if err != nil {
		return sendError(c, err)
	}
	return response.OK(c, out)
}

// handleShifts returns closed-shift summaries and the active shift banner.
//
//	@Summary		Shifts & reconciliation report
//	@Description	Immutable closed-shift reconciliation totals, period summary, and currently active OPEN or CLOSING shift banner for [from, to). Requires reports.view.
//	@Tags			reports
//	@Produce		json
//	@Security		BearerAuth
//	@Param			from				query		string	true	"RFC 3339 start (inclusive)"
//	@Param			to					query		string	true	"RFC 3339 end (exclusive)"
//	@Param			tz_offset_minutes	query		int		false	"Client UTC offset in minutes (-720..840)"
//	@Success		200					{object}	response.APIResponse{data=ShiftsReportResponse}
//	@Failure		400					{object}	response.APIResponse
//	@Failure		401					{object}	response.APIResponse
//	@Failure		403					{object}	response.APIResponse
//	@Router			/reports/shifts [get]
func (s *Slices) handleShifts(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	out, err := s.Reads.Shifts(c.Request().Context(), actor, period.FromValues(c.QueryParams()))
	if err != nil {
		return sendError(c, err)
	}
	return response.OK(c, out)
}

// handleShiftHandover returns printable shift handover slip data.
//
//	@Summary		Shift handover slip data
//	@Description	Returns store, shift, sales summary, reconciliation, cash movements, discrepancies, and sales breakdowns (payment methods, service modes, categories, promotions) for a CLOSING or CLOSED shift. Managers may read any shift; Cashiers may read only a CLOSING or CLOSED shift they opened, started reconciling, or closed.
//	@Tags			reports
//	@Produce		json
//	@Security		BearerAuth
//	@Param			shiftId	path		string	true	"Shift ID (UUID)"
//	@Success		200		{object}	response.APIResponse{data=ShiftHandoverResponse}
//	@Failure		400		{object}	response.APIResponse
//	@Failure		401		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Failure		404		{object}	response.APIResponse
//	@Failure		409		{object}	response.APIResponse	"SHIFT_NOT_RECONCILING_OR_CLOSED when the shift is still OPEN"
//	@Router			/reports/shifts/{shiftId}/handover [get]
func (s *Slices) handleShiftHandover(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	out, err := s.Reads.ShiftHandover(c.Request().Context(), actor, c.Param("shiftId"))
	if err != nil {
		return sendError(c, err)
	}
	return response.OK(c, out)
}

// handleShiftDetail returns full live or historical shift detail analytics.
//
//	@Summary		Shift detail report
//	@Description	Returns shift info, sales summary, live or frozen drawer totals, payment methods, service modes, category/item breakdowns, promotions, cash movements, completed orders, and (for OPEN shifts only) unpaid active sessions. Managers may read any shift regardless of blind_shift_count; Cashiers may read an OPEN shift only when blind_shift_count is disabled, and a CLOSING or CLOSED shift only if they participated in it.
//	@Tags			reports
//	@Produce		json
//	@Security		BearerAuth
//	@Param			shiftId	path		string	true	"Shift ID (UUID)"
//	@Success		200		{object}	response.APIResponse{data=ShiftDetailResponse}
//	@Failure		400		{object}	response.APIResponse
//	@Failure		401		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Failure		404		{object}	response.APIResponse
//	@Router			/reports/shifts/{shiftId}/detail [get]
func (s *Slices) handleShiftDetail(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	out, err := s.Reads.ShiftDetail(c.Request().Context(), actor, c.Param("shiftId"))
	if err != nil {
		return sendError(c, err)
	}
	return response.OK(c, out)
}

// handleOperations returns losses, recent incidents, KDS speed, and staff activity.
//
//	@Summary		Operations, KDS & staff report
//	@Description	Loss and adjustment totals by kind and reason, newest 50 incidents, KDS stage speeds and P90, and active staff activity in [from, to). Requires reports.view.
//	@Tags			reports
//	@Produce		json
//	@Security		BearerAuth
//	@Param			from				query		string	true	"RFC 3339 start (inclusive)"
//	@Param			to					query		string	true	"RFC 3339 end (exclusive)"
//	@Param			tz_offset_minutes	query		int		false	"Client UTC offset in minutes (-720..840)"
//	@Success		200					{object}	response.APIResponse{data=OperationsReportResponse}
//	@Failure		400					{object}	response.APIResponse
//	@Failure		401					{object}	response.APIResponse
//	@Failure		403					{object}	response.APIResponse
//	@Router			/reports/operations [get]
func (s *Slices) handleOperations(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	out, err := s.Reads.Operations(c.Request().Context(), actor, period.FromValues(c.QueryParams()))
	if err != nil {
		return sendError(c, err)
	}
	return response.OK(c, out)
}

// handlePromotions returns what each Campaign and Promotion discounted.
//
//	@Summary		Promotion campaign report
//	@Description	Discounts of Sales completed in [from, to), by Campaign and Promotion, largest first. Discounts on cancelled units are excluded. Requires reports.view.
//	@Tags			reports
//	@Produce		json
//	@Security		BearerAuth
//	@Param			from				query		string	true	"RFC 3339 start (inclusive)"
//	@Param			to					query		string	true	"RFC 3339 end (exclusive)"
//	@Param			tz_offset_minutes	query		int		false	"Client UTC offset in minutes (-720..840)"
//	@Success		200					{object}	response.APIResponse{data=PromotionsReportResponse}
//	@Failure		400					{object}	response.APIResponse
//	@Failure		401					{object}	response.APIResponse
//	@Failure		403					{object}	response.APIResponse
//	@Router			/reports/promotions [get]
func (s *Slices) handlePromotions(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	out, err := s.Reads.Promotions(c.Request().Context(), actor, period.FromValues(c.QueryParams()))
	if err != nil {
		return sendError(c, err)
	}
	return response.OK(c, out)
}

// handleExportXLSX streams a formatted .xlsx workbook for the requested period and section.
//
//	@Summary		Export business reports workbook (.xlsx)
//	@Description	Generates a formatted Excel workbook (.xlsx) from one repeatable-read snapshot for [from, to). Defaults to all 7 sheets when section is omitted. Requires reports.view.
//	@Tags			reports
//	@Produce		application/vnd.openxmlformats-officedocument.spreadsheetml.sheet
//	@Security		BearerAuth
//	@Param			from				query		string	true	"RFC 3339 start (inclusive)"
//	@Param			to					query		string	true	"RFC 3339 end (exclusive)"
//	@Param			tz_offset_minutes	query		int		false	"Client UTC offset in minutes (-720..840)"
//	@Param			section				query		string	false	"Workbook section to export"	Enums(all, overview, products, shifts, operations, promotions)
//	@Success		200					{file}		file
//	@Failure		400					{object}	response.APIResponse
//	@Failure		401					{object}	response.APIResponse
//	@Failure		403					{object}	response.APIResponse
//	@Router			/reports/export.xlsx [get]
func (s *Slices) handleExportXLSX(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	filename, data, err := s.Reads.ExportXLSX(c.Request().Context(), actor,
		period.FromValues(c.QueryParams()), c.QueryParam("section"), "")
	if err != nil {
		return sendError(c, err)
	}
	c.Response().Header().Set(echo.HeaderContentDisposition, fmt.Sprintf(`attachment; filename="%s"`, filename))
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.Blob(http.StatusOK, xlsxContentType, data)
}
