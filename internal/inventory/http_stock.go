package inventory

import (
	"fmt"
	"strconv"
	"time"

	"github.com/Mirai3103/open-pos/internal/platform/httpx"
	"github.com/Mirai3103/open-pos/internal/response"
	"github.com/labstack/echo/v4"
)

// periodFromQuery parses the required RFC 3339 from and to query parameters.
func periodFromQuery(c echo.Context) (from, to time.Time, err error) {
	from, errFrom := time.Parse(time.RFC3339, c.QueryParam("from"))
	to, errTo := time.Parse(time.RFC3339, c.QueryParam("to"))
	if errFrom != nil || errTo != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("%w: from and to must be RFC 3339", ErrInvalidPeriod)
	}
	return from, to, nil
}

// handleRecordReceipt records a Stock Receipt.
//
//	@Summary		Record a Stock Receipt
//	@Description	Adds stock for each line and appends the Ingredient's newest cost.
//	@Tags			inventory
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			request	body		RecordReceiptCommand	true	"Receipt"
//	@Success		201		{object}	response.APIResponse{data=ReceiptResponse}
//	@Failure		400		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Failure		404		{object}	response.APIResponse
//	@Failure		409		{object}	response.APIResponse
//	@Router			/inventory/receipts [post]
func (s *Slices) handleRecordReceipt(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	cmd, err := httpx.BindBody[RecordReceiptCommand](c)
	if err != nil {
		return sendError(c, err)
	}
	if err := httpx.RequireRequestID(cmd.RequestID); err != nil {
		return sendError(c, err)
	}
	status, out, err := s.Commands.RecordReceipt(c.Request().Context(), actor, cmd)
	if err != nil {
		return sendError(c, err)
	}
	return httpx.SendResult(c, status, out)
}

// handleVoidReceipt voids a Stock Receipt.
//
//	@Summary		Void a Stock Receipt
//	@Description	Voids the whole receipt once, with a required reason. Its lines stop counting in stock.
//	@Tags			inventory
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			receipt_id	path		string		true	"Receipt ID"
//	@Param			request		body		VoidCommand	true	"Reason"
//	@Success		200			{object}	response.APIResponse{data=ReceiptResponse}
//	@Failure		400			{object}	response.APIResponse
//	@Failure		403			{object}	response.APIResponse
//	@Failure		404			{object}	response.APIResponse
//	@Failure		409			{object}	response.APIResponse
//	@Router			/inventory/receipts/{receipt_id}/void [post]
func (s *Slices) handleVoidReceipt(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	id, err := httpx.UUIDParam(c, "receipt_id")
	if err != nil {
		return sendError(c, err)
	}
	cmd, err := httpx.BindBody[VoidCommand](c)
	if err != nil {
		return sendError(c, err)
	}
	if err := httpx.RequireRequestID(cmd.RequestID); err != nil {
		return sendError(c, err)
	}
	cmd.ID = id
	status, out, err := s.Commands.VoidReceipt(c.Request().Context(), actor, cmd)
	if err != nil {
		return sendError(c, err)
	}
	return httpx.SendResult(c, status, out)
}

// handleListReceipts lists Stock Receipts in a period.
//
//	@Summary	List Stock Receipts
//	@Tags		inventory
//	@Produce	json
//	@Security	BearerAuth
//	@Param		from	query		string	true	"RFC 3339 start (inclusive)"
//	@Param		to		query		string	true	"RFC 3339 end (exclusive)"
//	@Success	200		{object}	response.APIResponse{data=[]ReceiptResponse}
//	@Failure	400		{object}	response.APIResponse
//	@Failure	403		{object}	response.APIResponse
//	@Router		/inventory/receipts [get]
func (s *Slices) handleListReceipts(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	from, to, err := periodFromQuery(c)
	if err != nil {
		return sendError(c, err)
	}
	out, err := s.Reads.ListReceipts(c.Request().Context(), actor, ListQuery{From: from, To: to})
	if err != nil {
		return sendError(c, err)
	}
	return response.OK(c, out)
}

// handleRecordProduction records a Batch Production.
//
//	@Summary		Record a Batch Production
//	@Description	Takes the Batch Recipe inputs out of stock and adds the prepared Ingredient's yield. Allowed for a Barista.
//	@Tags			inventory
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			request	body		RecordProductionCommand	true	"Production"
//	@Success		201		{object}	response.APIResponse{data=ProductionResponse}
//	@Failure		400		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Failure		404		{object}	response.APIResponse
//	@Failure		409		{object}	response.APIResponse
//	@Router			/inventory/batch-productions [post]
func (s *Slices) handleRecordProduction(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	cmd, err := httpx.BindBody[RecordProductionCommand](c)
	if err != nil {
		return sendError(c, err)
	}
	if err := httpx.RequireRequestID(cmd.RequestID); err != nil {
		return sendError(c, err)
	}
	status, out, err := s.Commands.RecordProduction(c.Request().Context(), actor, cmd)
	if err != nil {
		return sendError(c, err)
	}
	return httpx.SendResult(c, status, out)
}

// handleVoidProduction voids a Batch Production.
//
//	@Summary		Void a Batch Production
//	@Description	Voids the whole production once, with a required reason. Its yield and inputs stop counting in stock.
//	@Tags			inventory
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			production_id	path		string		true	"Production ID"
//	@Param			request			body		VoidCommand	true	"Reason"
//	@Success		200				{object}	response.APIResponse{data=ProductionResponse}
//	@Failure		400				{object}	response.APIResponse
//	@Failure		403				{object}	response.APIResponse
//	@Failure		404				{object}	response.APIResponse
//	@Failure		409				{object}	response.APIResponse
//	@Router			/inventory/batch-productions/{production_id}/void [post]
func (s *Slices) handleVoidProduction(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	id, err := httpx.UUIDParam(c, "production_id")
	if err != nil {
		return sendError(c, err)
	}
	cmd, err := httpx.BindBody[VoidCommand](c)
	if err != nil {
		return sendError(c, err)
	}
	if err := httpx.RequireRequestID(cmd.RequestID); err != nil {
		return sendError(c, err)
	}
	cmd.ID = id
	status, out, err := s.Commands.VoidProduction(c.Request().Context(), actor, cmd)
	if err != nil {
		return sendError(c, err)
	}
	return httpx.SendResult(c, status, out)
}

// handleListProductions lists Batch Productions in a period.
//
//	@Summary	List Batch Productions
//	@Tags		inventory
//	@Produce	json
//	@Security	BearerAuth
//	@Param		from	query		string	true	"RFC 3339 start (inclusive)"
//	@Param		to		query		string	true	"RFC 3339 end (exclusive)"
//	@Success	200		{object}	response.APIResponse{data=[]ProductionResponse}
//	@Failure	400		{object}	response.APIResponse
//	@Failure	403		{object}	response.APIResponse
//	@Router		/inventory/batch-productions [get]
func (s *Slices) handleListProductions(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	from, to, err := periodFromQuery(c)
	if err != nil {
		return sendError(c, err)
	}
	out, err := s.Reads.ListProductions(c.Request().Context(), actor, ListQuery{From: from, To: to})
	if err != nil {
		return sendError(c, err)
	}
	return response.OK(c, out)
}

// handleBatchOptions lists the prepared Ingredients a Barista can produce.
//
//	@Summary		List Batch Production options
//	@Description	Prepared Ingredients with a Batch Recipe. Carries no cost or amount.
//	@Tags			inventory
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	response.APIResponse{data=[]BatchOption}
//	@Failure		403	{object}	response.APIResponse
//	@Router			/inventory/batch-options [get]
func (s *Slices) handleBatchOptions(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	out, err := s.Reads.BatchOptions(c.Request().Context(), actor)
	if err != nil {
		return sendError(c, err)
	}
	return response.OK(c, out)
}

// handleRecordAdjustment records a Stock Adjustment.
//
//	@Summary		Record a Stock Adjustment
//	@Description	A DELTA moves stock by a signed amount; a SET states the counted quantity and becomes the new Stock Baseline.
//	@Tags			inventory
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			ingredient_id	path		string					true	"Ingredient ID"
//	@Param			request			body		RecordAdjustmentCommand	true	"Adjustment"
//	@Success		201				{object}	response.APIResponse{data=AdjustmentResponse}
//	@Failure		400				{object}	response.APIResponse
//	@Failure		403				{object}	response.APIResponse
//	@Failure		404				{object}	response.APIResponse
//	@Router			/inventory/ingredients/{ingredient_id}/adjustments [post]
func (s *Slices) handleRecordAdjustment(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	id, err := httpx.UUIDParam(c, "ingredient_id")
	if err != nil {
		return sendError(c, err)
	}
	cmd, err := httpx.BindBody[RecordAdjustmentCommand](c)
	if err != nil {
		return sendError(c, err)
	}
	if err := httpx.RequireRequestID(cmd.RequestID); err != nil {
		return sendError(c, err)
	}
	cmd.IngredientID = id
	status, out, err := s.Commands.RecordAdjustment(c.Request().Context(), actor, cmd)
	if err != nil {
		return sendError(c, err)
	}
	return httpx.SendResult(c, status, out)
}

// handleStock returns Current Stock of every Ingredient.
//
//	@Summary		Current Stock
//	@Description	Every Ingredient's Current Stock; values are present only with inventory.view_costs.
//	@Tags			inventory
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	response.APIResponse{data=StockResponse}
//	@Failure		403	{object}	response.APIResponse
//	@Router			/inventory/stock [get]
func (s *Slices) handleStock(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	out, err := s.Reads.Stock(c.Request().Context(), actor)
	if err != nil {
		return sendError(c, err)
	}
	return response.OK(c, out)
}

// handleStockCard returns one Ingredient's stock card for a period.
//
//	@Summary		Stock card
//	@Description	Opening, entries with running balance and closing stock of one Ingredient in [from, to).
//	@Tags			inventory
//	@Produce		json
//	@Security		BearerAuth
//	@Param			ingredient_id		path		string	true	"Ingredient ID"
//	@Param			from				query		string	true	"RFC 3339 start (inclusive)"
//	@Param			to					query		string	true	"RFC 3339 end (exclusive)"
//	@Param			tz_offset_minutes	query		int		false	"Client UTC offset for sales-day buckets"
//	@Success		200					{object}	response.APIResponse{data=StockCardResponse}
//	@Failure		400					{object}	response.APIResponse
//	@Failure		403					{object}	response.APIResponse
//	@Failure		404					{object}	response.APIResponse
//	@Router			/inventory/ingredients/{ingredient_id}/stock-card [get]
func (s *Slices) handleStockCard(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	id, err := httpx.UUIDParam(c, "ingredient_id")
	if err != nil {
		return sendError(c, err)
	}
	from, to, err := periodFromQuery(c)
	if err != nil {
		return sendError(c, err)
	}
	offset := 0
	if raw := c.QueryParam("tz_offset_minutes"); raw != "" {
		if offset, err = strconv.Atoi(raw); err != nil {
			return sendError(c, fmt.Errorf("%w: tz_offset_minutes must be an integer", ErrInvalidPeriod))
		}
	}
	out, err := s.Reads.StockCard(c.Request().Context(), actor, id, StockCardQuery{From: from, To: to, TZOffsetMinutes: offset})
	if err != nil {
		return sendError(c, err)
	}
	return response.OK(c, out)
}
