package inventory

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/httpx"
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/labstack/echo/v4"
)

const (
	xlsxContentType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

	opReportGrossProfit   = "inventory.report.gross_profit"
	opReportStockMovement = "inventory.report.stock_movement"
	opReportPurchasing    = "inventory.report.purchasing"
	opReportShrinkage     = "inventory.report.shrinkage"
	opReportExportXLSX    = "inventory.report.export_xlsx"
)

func reportPeriodFromQuery(c echo.Context) (ReportPeriodQuery, error) {
	from, errFrom := time.Parse(time.RFC3339, c.QueryParam("from"))
	to, errTo := time.Parse(time.RFC3339, c.QueryParam("to"))
	if errFrom != nil || errTo != nil {
		return ReportPeriodQuery{}, fmt.Errorf("%w: from and to must be RFC 3339", ErrInvalidPeriod)
	}
	offset := 0
	if raw := c.QueryParam("tz_offset_minutes"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			return ReportPeriodQuery{}, fmt.Errorf("%w: tz_offset_minutes must be an integer", ErrInvalidPeriod)
		}
		offset = parsed
	}
	return ReportPeriodQuery{
		From:            from,
		To:              to,
		TZOffsetMinutes: offset,
	}, nil
}

// handleStockMovementReport returns the stock movement report for [from, to).
//
//	@Summary		Stock movement report
//	@Description	Opening stock, period movements (receipts, production, sales, adjustments), closing stock, and current-cost valuation for all ingredients in [from, to). Requires inventory.view_costs.
//	@Tags			inventory
//	@Produce		json
//	@Security		BearerAuth
//	@Param			from				query		string	true	"RFC 3339 start (inclusive)"
//	@Param			to					query		string	true	"RFC 3339 end (exclusive)"
//	@Param			tz_offset_minutes	query		int		false	"Client UTC offset in minutes for local day buckets (-720..840)"
//	@Success		200					{object}	response.APIResponse{data=StockMovementReportResponse}
//	@Failure		400					{object}	response.APIResponse
//	@Failure		401					{object}	response.APIResponse
//	@Failure		403					{object}	response.APIResponse
//	@Router			/inventory/reports/stock-movement [get]
func (s *Slices) handleStockMovementReport(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	q, err := reportPeriodFromQuery(c)
	if err != nil {
		if authErr := s.Reads.CheckReportAccess(c.Request().Context(), actor, opReportStockMovement); authErr != nil {
			return sendError(c, authErr)
		}
		return sendError(c, err)
	}
	out, err := s.Reads.StockMovement(c.Request().Context(), actor, q)
	if err != nil {
		return sendError(c, err)
	}
	return response.OK(c, out)
}

// handlePurchasingReport returns the purchasing spend and unit-cost movement report for [from, to).
//
//	@Summary		Purchasing report
//	@Description	Ingredient purchasing spend, voided receipt totals, daily spend, and unit-cost movement vs prior receipt cost in [from, to). Requires inventory.view_costs.
//	@Tags			inventory
//	@Produce		json
//	@Security		BearerAuth
//	@Param			from				query		string	true	"RFC 3339 start (inclusive)"
//	@Param			to					query		string	true	"RFC 3339 end (exclusive)"
//	@Param			tz_offset_minutes	query		int		false	"Client UTC offset in minutes for local day buckets (-720..840)"
//	@Success		200					{object}	response.APIResponse{data=PurchasingReportResponse}
//	@Failure		400					{object}	response.APIResponse
//	@Failure		401					{object}	response.APIResponse
//	@Failure		403					{object}	response.APIResponse
//	@Router			/inventory/reports/purchasing [get]
func (s *Slices) handlePurchasingReport(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	q, err := reportPeriodFromQuery(c)
	if err != nil {
		if authErr := s.Reads.CheckReportAccess(c.Request().Context(), actor, opReportPurchasing); authErr != nil {
			return sendError(c, authErr)
		}
		return sendError(c, err)
	}
	out, err := s.Reads.Purchasing(c.Request().Context(), actor, q)
	if err != nil {
		return sendError(c, err)
	}
	return response.OK(c, out)
}

// handleShrinkageReport returns unified brew waste and stock adjustment loss analytics for [from, to).
//
//	@Summary		Shrinkage & stocktake report
//	@Description	Exact brew waste cost and estimated non-opening stock adjustment losses/gains by reason, ingredient, and audit log (up to 200 entries) in [from, to). Requires inventory.view_costs.
//	@Tags			inventory
//	@Produce		json
//	@Security		BearerAuth
//	@Param			from				query		string	true	"RFC 3339 start (inclusive)"
//	@Param			to					query		string	true	"RFC 3339 end (exclusive)"
//	@Param			tz_offset_minutes	query		int		false	"Client UTC offset in minutes for local day buckets (-720..840)"
//	@Success		200					{object}	response.APIResponse{data=ShrinkageReportResponse}
//	@Failure		400					{object}	response.APIResponse
//	@Failure		401					{object}	response.APIResponse
//	@Failure		403					{object}	response.APIResponse
//	@Router			/inventory/reports/shrinkage [get]
func (s *Slices) handleShrinkageReport(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	q, err := reportPeriodFromQuery(c)
	if err != nil {
		if authErr := s.Reads.CheckReportAccess(c.Request().Context(), actor, opReportShrinkage); authErr != nil {
			return sendError(c, authErr)
		}
		return sendError(c, err)
	}
	out, err := s.Reads.Shrinkage(c.Request().Context(), actor, q)
	if err != nil {
		return sendError(c, err)
	}
	return response.OK(c, out)
}

// handleExportInventoryReportsXLSX streams a formatted .xlsx workbook for the requested period and section.
//
//	@Summary		Export inventory reports workbook (.xlsx)
//	@Description	Generates a formatted Excel workbook (.xlsx) from one repeatable-read snapshot for [from, to). Defaults to all 5 sheets when section is omitted. Requires inventory.view_costs.
//	@Tags			inventory
//	@Produce		application/vnd.openxmlformats-officedocument.spreadsheetml.sheet
//	@Security		BearerAuth
//	@Param			from				query		string	true	"RFC 3339 start (inclusive)"
//	@Param			to					query		string	true	"RFC 3339 end (exclusive)"
//	@Param			tz_offset_minutes	query		int		false	"Client UTC offset in minutes for local day buckets (-720..840)"
//	@Param			section				query		string	false	"Workbook section to export"	Enums(all, stock_movement, gross_profit, purchasing, shrinkage)
//	@Success		200					{file}		file
//	@Failure		400					{object}	response.APIResponse
//	@Failure		401					{object}	response.APIResponse
//	@Failure		403					{object}	response.APIResponse
//	@Router			/inventory/reports/export.xlsx [get]
func (s *Slices) handleExportInventoryReportsXLSX(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	q, err := reportPeriodFromQuery(c)
	if err != nil {
		if authErr := s.Reads.CheckReportAccess(c.Request().Context(), actor, opReportExportXLSX); authErr != nil {
			return sendError(c, authErr)
		}
		return sendError(c, err)
	}
	section, err := ParseExportSection(c.QueryParam("section"))
	if err != nil {
		if authErr := s.Reads.CheckReportAccess(c.Request().Context(), actor, opReportExportXLSX); authErr != nil {
			return sendError(c, authErr)
		}
		return sendError(c, err)
	}
	filename, data, err := s.Reads.ExportXLSX(c.Request().Context(), actor, q, section)
	if err != nil {
		return sendError(c, err)
	}
	c.Response().Header().Set(echo.HeaderContentDisposition, fmt.Sprintf(`attachment; filename="%s"`, filename))
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.Blob(http.StatusOK, xlsxContentType, data)
}
