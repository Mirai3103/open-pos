package sales

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/httpx"
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
)

// sendError writes err through the Sales error mapping, then the shared
// pipeline rows.
func sendError(c echo.Context, err error) error {
	return httpx.SendError(c, err, httpErrors.Map)
}

// handleGetServiceSession returns one Service Session.
//
//	@Summary		Get a Service Session
//	@Description	Returns one Service Session with its current Tables and Order Draft. checks is filled by Phase 5B, orders and preparation_units by Phase 5D; each is an empty array until then.
//	@Tags			sales
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		string	true	"Service Session ID"
//	@Success		200	{object}	response.APIResponse{data=ServiceSessionResponse}
//	@Failure		401	{object}	response.APIResponse
//	@Failure		403	{object}	response.APIResponse
//	@Failure		404	{object}	response.APIResponse
//	@Router			/sales/service-sessions/{id} [get]
func (s *Slices) handleGetServiceSession(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	sessionID, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return sendError(c, err)
	}
	result, err := s.GetServiceSession.Handle(c.Request().Context(), actor, sessionID)
	if err != nil {
		return sendError(c, err)
	}
	return httpx.SendResult(c, http.StatusOK, result)
}

// handleListActiveSessions returns every ACTIVE Service Session.
//
//	@Summary		List active Service Sessions
//	@Description	Returns every ACTIVE Service Session with its full projection, ordered by creation. This is the cashier's open-tabs view.
//	@Tags			sales
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	response.APIResponse{data=[]ServiceSessionResponse}
//	@Failure		401	{object}	response.APIResponse
//	@Failure		403	{object}	response.APIResponse
//	@Router			/sales/service-sessions [get]
func (s *Slices) handleListActiveSessions(c echo.Context) error {
	return httpx.SendRead(c, httpErrors.Map, s.ListActiveSessions.Handle)
}

// handleStartTakeaway opens a Takeaway Service Session.
//
//	@Summary		Open a Takeaway Service Session
//	@Description	Opens an anonymous Takeaway Service Session with an empty editable Order Draft. Requires an open Sales Shift. The Service Number is sequential within that Shift (ADR-011).
//	@Tags			sales
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			request	body		StartTakeawaySessionCommand	true	"Request"
//	@Success		201		{object}	response.APIResponse{data=ServiceSessionResponse}
//	@Failure		400		{object}	response.APIResponse
//	@Failure		401		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Failure		409		{object}	response.APIResponse
//	@Router			/sales/service-sessions/takeaway [post]
func (s *Slices) handleStartTakeaway(c echo.Context) error {
	actor, _, cmd, err := httpx.BindCommand[StartTakeawaySessionCommand](c)
	if err != nil {
		return sendError(c, err)
	}
	return httpx.SendCommand(c, httpErrors.Map, actor, s.StartTakeaway.Handle, cmd)
}

// handleStartDineIn opens a Dine-in Service Session.
//
//	@Summary		Open a Dine-in Service Session
//	@Description	Opens a Dine-in Service Session assigned to zero or more Tables. A Table may carry more than one active Service Session. Requires an open Sales Shift.
//	@Tags			sales
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			request	body		StartDineInSessionCommand	true	"Request"
//	@Success		201		{object}	response.APIResponse{data=ServiceSessionResponse}
//	@Failure		400		{object}	response.APIResponse
//	@Failure		401		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Failure		404		{object}	response.APIResponse
//	@Failure		409		{object}	response.APIResponse
//	@Router			/sales/service-sessions/dine-in [post]
func (s *Slices) handleStartDineIn(c echo.Context) error {
	actor, _, cmd, err := httpx.BindCommand[StartDineInSessionCommand](c)
	if err != nil {
		return sendError(c, err)
	}
	return httpx.SendCommand(c, httpErrors.Map, actor, s.StartDineIn.Handle, cmd)
}

// handleSetSessionTables sets a Service Session's Tables.
//
//	@Summary		Set a Service Session's Tables
//	@Description	Replaces a Dine-in Session's current Table set. Tables no longer listed are released, preserving history. An empty table_ids releases every Table and is permitted. Rejected for a Takeaway Session.
//	@Tags			sales
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string					true	"Service Session ID"
//	@Param			request	body		SetSessionTablesCommand	true	"Request"
//	@Success		200		{object}	response.APIResponse{data=ServiceSessionResponse}
//	@Failure		400		{object}	response.APIResponse
//	@Failure		401		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Failure		404		{object}	response.APIResponse
//	@Failure		409		{object}	response.APIResponse
//	@Router			/sales/service-sessions/{id}/tables [put]
func (s *Slices) handleSetSessionTables(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	cmd, err := httpx.BindBody[SetSessionTablesCommand](c)
	if err != nil {
		return sendError(c, err)
	}
	if err := httpx.RequireRequestID(cmd.RequestID); err != nil {
		return sendError(c, err)
	}
	// ServiceSessionID is json:"-": it comes from the path, never the body.
	sessionID, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return sendError(c, err)
	}
	cmd.ServiceSessionID = sessionID
	return httpx.SendCommand(c, httpErrors.Map, actor, s.SetSessionTables.Handle, cmd)
}

// handleSetServiceMode switches an active, uncommitted Service Session between dine-in and takeaway.
//
//	@Summary		Set a Service Session's service mode
//	@Description	Changes an active Service Session between DINE_IN and TAKEAWAY before any Check or Order exists. Switching to TAKEAWAY releases any current Table assignments.
//	@Tags			sales
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string					true	"Service Session ID"
//	@Param			request	body		SetServiceModeCommand	true	"Request"
//	@Success		200		{object}	response.APIResponse{data=ServiceSessionResponse}
//	@Failure		400		{object}	response.APIResponse
//	@Failure		401		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Failure		404		{object}	response.APIResponse
//	@Failure		409		{object}	response.APIResponse
//	@Router			/sales/service-sessions/{id}/service-mode [put]
func (s *Slices) handleSetServiceMode(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	cmd, err := httpx.BindBody[SetServiceModeCommand](c)
	if err != nil {
		return sendError(c, err)
	}
	if err := httpx.RequireRequestID(cmd.RequestID); err != nil {
		return sendError(c, err)
	}
	// ServiceSessionID is json:"-": it comes from the path, never the body.
	sessionID, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return sendError(c, err)
	}
	cmd.ServiceSessionID = sessionID
	return httpx.SendCommand(c, httpErrors.Map, actor, s.SetServiceMode.Handle, cmd)
}

// handleSetOrderNote sets or clears the single order note of an active Service Session.
//
//	@Summary		Set a Service Session's order note
//	@Description	Sets or clears the Service Session's single order note. Trimmed and capped at 200 characters; blank clears to null. Editable until the Session is closed, including after full payment. Editing the note does not reprint kitchen tickets.
//	@Tags			sales
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string				true	"Service Session ID"
//	@Param			request	body		SetOrderNoteCommand	true	"Request"
//	@Success		200		{object}	response.APIResponse{data=ServiceSessionResponse}
//	@Failure		400		{object}	response.APIResponse
//	@Failure		401		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Failure		404		{object}	response.APIResponse
//	@Failure		409		{object}	response.APIResponse
//	@Router			/sales/service-sessions/{id}/note [put]
func (s *Slices) handleSetOrderNote(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	cmd, err := httpx.BindBody[SetOrderNoteCommand](c)
	if err != nil {
		return sendError(c, err)
	}
	if err := httpx.RequireRequestID(cmd.RequestID); err != nil {
		return sendError(c, err)
	}
	// ServiceSessionID is json:"-": it comes from the path, never the body.
	sessionID, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return sendError(c, err)
	}
	cmd.ServiceSessionID = sessionID
	return httpx.SendCommand(c, httpErrors.Map, actor, s.SetOrderNote.Handle, cmd)
}

// handleAddDraftItem adds one unit of a configured Menu Item to the draft.
//
//	@Summary		Add an Order Draft item
//	@Description	Adds one unit of a configured Menu Item, merging into an existing line of the same composition. Omit modifier_option_ids to apply the menu's default options; send an empty array to apply none. The draft accepts an incomplete configuration (unfinished selections stay allowed), but returns 409 MODIFIER_GROUP_RETIRED or MODIFIER_GROUP_UNAVAILABLE when a required Modifier Group is retired or has fewer orderable options than required. Completeness is checked at Commit in Phase 5B.
//	@Tags			sales
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string				true	"Service Session ID"
//	@Param			request	body		AddDraftItemCommand	true	"Request"
//	@Success		200		{object}	response.APIResponse{data=ServiceSessionResponse}
//	@Failure		400		{object}	response.APIResponse
//	@Failure		401		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Failure		404		{object}	response.APIResponse
//	@Failure		409		{object}	response.APIResponse
//	@Router			/sales/service-sessions/{id}/draft/items [post]
func (s *Slices) handleAddDraftItem(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	cmd, err := httpx.BindBody[AddDraftItemCommand](c)
	if err != nil {
		return sendError(c, err)
	}
	if err := httpx.RequireRequestID(cmd.RequestID); err != nil {
		return sendError(c, err)
	}
	// ServiceSessionID is json:"-": it comes from the path, never the body.
	sessionID, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return sendError(c, err)
	}
	cmd.ServiceSessionID = sessionID
	return httpx.SendCommand(c, httpErrors.Map, actor, s.AddDraftItem.Handle, cmd)
}

// handleSetDraftItemQuantity sets an absolute quantity on one draft item.
//
//	@Summary		Set a draft item's quantity
//	@Description	Sets an absolute quantity between 1 and 9999 on one Order Draft item. Zero is rejected: removal is its own command. Returns the whole Service Session projection.
//	@Tags			sales
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path	string						true	"Service Session ID"
//	@Param			item_id	path	string						true	"Order Draft Item ID"
//	@Param			request	body	SetDraftItemQuantityCommand	true	"Request"
//	@Success		200		{object}	response.APIResponse{data=ServiceSessionResponse}
//	@Failure		400		{object}	response.APIResponse
//	@Failure		401		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Failure		404		{object}	response.APIResponse
//	@Failure		409		{object}	response.APIResponse
//	@Router			/sales/service-sessions/{id}/draft/items/{item_id}/quantity [patch]
func (s *Slices) handleSetDraftItemQuantity(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	cmd, err := httpx.BindBody[SetDraftItemQuantityCommand](c)
	if err != nil {
		return sendError(c, err)
	}
	if err := httpx.RequireRequestID(cmd.RequestID); err != nil {
		return sendError(c, err)
	}
	// ServiceSessionID and DraftItemID are json:"-": they come from the path,
	// never the body.
	sessionID, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return sendError(c, err)
	}
	itemID, err := httpx.UUIDParam(c, "item_id")
	if err != nil {
		return sendError(c, err)
	}
	cmd.ServiceSessionID = sessionID
	cmd.DraftItemID = itemID
	return httpx.SendCommand(c, httpErrors.Map, actor, s.SetItemQuantity.Handle, cmd)
}

// handleSetDraftItemSize sets or clears one draft item's Size.
//
//	@Summary		Set a draft item's Size
//	@Description	Sets or clears one Order Draft item's Size. A null size_id clears the Size and is accepted: the draft tolerates an incomplete configuration until Commit in Phase 5B. If the edit makes the item identical in composition to another line of the same draft, the two MERGE: the pre-existing line's quantity grows by this one's, this line's id is deleted, and the returned projection reflects the merge. A merged quantity above 9999 is rejected. Returns the whole Service Session projection.
//	@Tags			sales
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path	string					true	"Service Session ID"
//	@Param			item_id	path	string					true	"Order Draft Item ID"
//	@Param			request	body	SetDraftItemSizeCommand	true	"Request"
//	@Success		200		{object}	response.APIResponse{data=ServiceSessionResponse}
//	@Failure		400		{object}	response.APIResponse
//	@Failure		401		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Failure		404		{object}	response.APIResponse
//	@Failure		409		{object}	response.APIResponse
//	@Router			/sales/service-sessions/{id}/draft/items/{item_id}/size [patch]
func (s *Slices) handleSetDraftItemSize(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	cmd, err := httpx.BindBody[SetDraftItemSizeCommand](c)
	if err != nil {
		return sendError(c, err)
	}
	if err := httpx.RequireRequestID(cmd.RequestID); err != nil {
		return sendError(c, err)
	}
	// ServiceSessionID and DraftItemID are json:"-": they come from the path,
	// never the body.
	sessionID, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return sendError(c, err)
	}
	itemID, err := httpx.UUIDParam(c, "item_id")
	if err != nil {
		return sendError(c, err)
	}
	cmd.ServiceSessionID = sessionID
	cmd.DraftItemID = itemID
	return httpx.SendCommand(c, httpErrors.Map, actor, s.SetItemSize.Handle, cmd)
}

// handleSetDraftItemNote sets or clears one draft item's Preparation Note.
//
//	@Summary		Set a draft item's Preparation Note
//	@Description	Sets or clears one Order Draft item's Preparation Note. The note is trimmed and may be at most 200 characters; a null or blank preparation_note clears it. If the edit makes the item identical in composition to another line of the same draft, the two MERGE: the pre-existing line's quantity grows by this one's, this line's id is deleted, and the returned projection reflects the merge. A merged quantity above 9999 is rejected. Returns the whole Service Session projection.
//	@Tags			sales
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path	string					true	"Service Session ID"
//	@Param			item_id	path	string					true	"Order Draft Item ID"
//	@Param			request	body	SetDraftItemNoteCommand	true	"Request"
//	@Success		200		{object}	response.APIResponse{data=ServiceSessionResponse}
//	@Failure		400		{object}	response.APIResponse
//	@Failure		401		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Failure		404		{object}	response.APIResponse
//	@Failure		409		{object}	response.APIResponse
//	@Router			/sales/service-sessions/{id}/draft/items/{item_id}/preparation-note [patch]
func (s *Slices) handleSetDraftItemNote(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	cmd, err := httpx.BindBody[SetDraftItemNoteCommand](c)
	if err != nil {
		return sendError(c, err)
	}
	if err := httpx.RequireRequestID(cmd.RequestID); err != nil {
		return sendError(c, err)
	}
	// ServiceSessionID and DraftItemID are json:"-": they come from the path,
	// never the body.
	sessionID, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return sendError(c, err)
	}
	itemID, err := httpx.UUIDParam(c, "item_id")
	if err != nil {
		return sendError(c, err)
	}
	cmd.ServiceSessionID = sessionID
	cmd.DraftItemID = itemID
	return httpx.SendCommand(c, httpErrors.Map, actor, s.SetItemNote.Handle, cmd)
}

// handleSetDraftItemModifiers replaces one draft item's selected options.
//
//	@Summary		Set a draft item's Modifier Options
//	@Description	Replaces one Order Draft item's selected Modifier Options. Unlike adding an item, the list is taken literally: an empty modifier_option_ids selects no options and no defaults are applied. If the edit makes the item identical in composition to another line of the same draft, the two MERGE: the pre-existing line's quantity grows by this one's, this line's id is deleted, and the returned projection reflects the merge. A merged quantity above 9999 is rejected. Returns the whole Service Session projection.
//	@Tags			sales
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path	string						true	"Service Session ID"
//	@Param			item_id	path	string						true	"Order Draft Item ID"
//	@Param			request	body	SetDraftItemModifiersCommand	true	"Request"
//	@Success		200		{object}	response.APIResponse{data=ServiceSessionResponse}
//	@Failure		400		{object}	response.APIResponse
//	@Failure		401		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Failure		404		{object}	response.APIResponse
//	@Failure		409		{object}	response.APIResponse
//	@Router			/sales/service-sessions/{id}/draft/items/{item_id}/modifiers [patch]
func (s *Slices) handleSetDraftItemModifiers(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	cmd, err := httpx.BindBody[SetDraftItemModifiersCommand](c)
	if err != nil {
		return sendError(c, err)
	}
	if err := httpx.RequireRequestID(cmd.RequestID); err != nil {
		return sendError(c, err)
	}
	// ServiceSessionID and DraftItemID are json:"-": they come from the path,
	// never the body.
	sessionID, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return sendError(c, err)
	}
	itemID, err := httpx.UUIDParam(c, "item_id")
	if err != nil {
		return sendError(c, err)
	}
	cmd.ServiceSessionID = sessionID
	cmd.DraftItemID = itemID
	return httpx.SendCommand(c, httpErrors.Map, actor, s.SetItemModifiers.Handle, cmd)
}

// handleRemoveDraftItem removes one draft item outright.
//
//	@Summary		Remove a draft item
//	@Description	Removes one Order Draft item and its selected options, returning the whole Service Session projection with 200 rather than 204 so a client sees the resulting draft without a follow-up read. request_id may be sent as a query parameter instead of in the body, since some clients and proxies strip a DELETE request's body.
//	@Tags			sales
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id			path	string					true	"Service Session ID"
//	@Param			item_id		path	string					true	"Order Draft Item ID"
//	@Param			request_id	query	string					false	"Idempotency key, if not sent in the body"
//	@Param			request		body	RemoveDraftItemCommand	false	"Request"
//	@Success		200		{object}	response.APIResponse{data=ServiceSessionResponse}
//	@Failure		400		{object}	response.APIResponse
//	@Failure		401		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Failure		404		{object}	response.APIResponse
//	@Failure		409		{object}	response.APIResponse
//	@Router			/sales/service-sessions/{id}/draft/items/{item_id} [delete]
func (s *Slices) handleRemoveDraftItem(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	cmd, err := httpx.BindBody[RemoveDraftItemCommand](c)
	if err != nil {
		return sendError(c, err)
	}
	if err := httpx.RequireRequestID(cmd.RequestID); err != nil {
		return sendError(c, err)
	}
	// ServiceSessionID and DraftItemID are json:"-": they come from the path,
	// never the body.
	sessionID, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return sendError(c, err)
	}
	itemID, err := httpx.UUIDParam(c, "item_id")
	if err != nil {
		return sendError(c, err)
	}
	cmd.ServiceSessionID = sessionID
	cmd.DraftItemID = itemID
	return httpx.SendCommand(c, httpErrors.Map, actor, s.RemoveDraftItem.Handle, cmd)
}

// handleCommitDraft godoc
//
//	@Summary		Commit the Order Draft
//	@Description	Revalidates the draft, freezes prices into immutable Committed Items, and charges a Check. The response's checks[].payments and checks[].total_applied_vnd are filled by Phase 5C; allocations[].submitted is filled by Phase 5D.
//	@Tags			sales
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string					true	"Service Session ID"
//	@Param			body	body		CommitOrderDraftCommand	true	"Commit request"
//	@Success		200		{object}	response.APIResponse{data=ServiceSessionResponse}
//	@Failure		401		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Failure		409		{object}	response.APIResponse
//	@Failure		422		{object}	response.APIResponse
//	@Router			/sales/service-sessions/{id}/draft/commit [post]
func (s *Slices) handleCommitDraft(c echo.Context) error {
	actor, ids, body, err := httpx.BindCommand[CommitOrderDraftCommand](c, "id")
	if err != nil {
		return sendError(c, err)
	}
	body.ServiceSessionID = ids[0]
	return httpx.SendCommand(c, httpErrors.Map, actor, s.CommitDraft.Handle, body)
}

// handleStartNewDraft godoc
//
//	@Summary		Start a new Order Draft
//	@Description	Opens the Service Session's next Order Draft. Rejected while the Session holds an editable draft, or a committed draft with no Order — in Phase 5B the latter blocks every committed draft, because Submit arrives in 5D.
//	@Tags			sales
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string						true	"Service Session ID"
//	@Param			body	body		StartNewOrderDraftCommand	true	"Start request"
//	@Success		200		{object}	response.APIResponse{data=ServiceSessionResponse}
//	@Failure		401		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Failure		404		{object}	response.APIResponse
//	@Failure		409		{object}	response.APIResponse
//	@Router			/sales/service-sessions/{id}/draft [post]
func (s *Slices) handleStartNewDraft(c echo.Context) error {
	actor, ids, body, err := httpx.BindCommand[StartNewOrderDraftCommand](c, "id")
	if err != nil {
		return sendError(c, err)
	}
	body.ServiceSessionID = ids[0]
	return httpx.SendCommand(c, httpErrors.Map, actor, s.StartNewDraft.Handle, body)
}

// handleClearDraft godoc
//
//	@Summary		Clear the Order Draft
//	@Description	Removes every item from the Service Session's editable Order Draft in one action. The draft stays open and no Order, Check or Payment is touched. Clearing an already empty draft is a no-op that returns 200 and writes no audit event.
//	@Tags			sales
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string					true	"Service Session ID"
//	@Param			body	body		ClearOrderDraftCommand	true	"Clear request"
//	@Success		200		{object}	response.APIResponse{data=ServiceSessionResponse}
//	@Failure		400		{object}	response.APIResponse
//	@Failure		401		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Failure		404		{object}	response.APIResponse
//	@Failure		409		{object}	response.APIResponse
//	@Router			/sales/service-sessions/{id}/draft/clear [post]
func (s *Slices) handleClearDraft(c echo.Context) error {
	actor, ids, body, err := httpx.BindCommand[ClearOrderDraftCommand](c, "id")
	if err != nil {
		return sendError(c, err)
	}
	body.ServiceSessionID = ids[0]
	return httpx.SendCommand(c, httpErrors.Map, actor, s.ClearDraft.Handle, body)
}

// handleSetCheckTarget godoc
//
//	@Summary		Set the Order Draft's Check target
//	@Description	Steers where the next Commit's charges land. CURRENT_UNPAID reuses the Session's most recent open Check; NEW_CHECK always opens one. The target belongs to the draft and resets when a new draft opens.
//	@Tags			sales
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string					true	"Service Session ID"
//	@Param			body	body		SetCheckTargetCommand	true	"Check target request"
//	@Success		200		{object}	response.APIResponse{data=ServiceSessionResponse}
//	@Failure		401		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Failure		409		{object}	response.APIResponse
//	@Failure		422		{object}	response.APIResponse
//	@Router			/sales/service-sessions/{id}/draft/check-target [put]
func (s *Slices) handleSetCheckTarget(c echo.Context) error {
	actor, ids, body, err := httpx.BindCommand[SetCheckTargetCommand](c, "id")
	if err != nil {
		return sendError(c, err)
	}
	body.ServiceSessionID = ids[0]
	return httpx.SendCommand(c, httpErrors.Map, actor, s.SetCheckTarget.Handle, body)
}

// handleSubmitOrder godoc
//
//	@Summary		Submit the committed round to the bar
//	@Description	Turns the Service Session's committed Order Draft into an Order, its Order Items, and one Preparation Unit per unit of ordered quantity, repricing nothing. A takeaway Session requires every Check settled first; a dine-in Session does not, because both Commit -> Submit -> Payment and Commit -> Payment -> Submit are valid service.
//	@Tags			sales
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string				true	"Service Session ID"
//	@Param			body	body		SubmitOrderCommand	true	"Submit request"
//	@Success		200		{object}	response.APIResponse{data=ServiceSessionResponse}
//	@Failure		401		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Failure		404		{object}	response.APIResponse
//	@Failure		409		{object}	response.APIResponse
//	@Router			/sales/service-sessions/{id}/submit [post]
func (s *Slices) handleSubmitOrder(c echo.Context) error {
	actor, ids, body, err := httpx.BindCommand[SubmitOrderCommand](c, "id")
	if err != nil {
		return sendError(c, err)
	}
	body.ServiceSessionID = ids[0]
	return httpx.SendCommand(c, httpErrors.Map, actor, s.SubmitOrder.Handle, body)
}

// handleCloseSession godoc
//
//	@Summary		Close the Service Session
//	@Description	Freezes an eligible Service Session into an immutable Completed Sale and releases every held Table Assignment. A Session closes only when, in this order of refusal: every Check is settled, every committed item has been submitted to the bar, the Session carries at least one Order, and every Preparation Unit is terminal. Closing an already-closed Session returns its existing Completed Sale rather than an error.
//	@Tags			sales
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string						true	"Service Session ID"
//	@Param			body	body		CloseServiceSessionCommand	true	"Close request"
//	@Success		201		{object}	response.APIResponse{data=CompletedSaleResponse}
//	@Failure		401		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Failure		404		{object}	response.APIResponse
//	@Failure		409		{object}	response.APIResponse
//	@Router			/sales/service-sessions/{id}/close [post]
func (s *Slices) handleCloseSession(c echo.Context) error {
	actor, ids, body, err := httpx.BindCommand[CloseServiceSessionCommand](c, "id")
	if err != nil {
		return sendError(c, err)
	}
	body.ServiceSessionID = ids[0]
	return httpx.SendCommand(c, httpErrors.Map, actor, s.CloseSession.Handle, body)
}

// handleCancelAwaitingSubmission godoc
//
//	@Summary		Cancel paid work that never reached the bar
//	@Description	Withdraws the charges of a Session's paid, unsubmitted Committed Items so the Refund command can return the money. Allowed only on an ACTIVE Session with no Order that is Awaiting Submission. Requires a reason (CUSTOMER_LEFT, CUSTOMER_REQUEST, SYSTEM_FAILURE, OTHER); OTHER requires a note.
//	@Tags			sales
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string					true	"Service Session ID"
//	@Param			body	body		CheckoutRecoveryCommand	true	"Cancel request"
//	@Success		200		{object}	response.APIResponse{data=ServiceSessionResponse}
//	@Failure		400		{object}	response.APIResponse
//	@Failure		401		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Failure		404		{object}	response.APIResponse
//	@Failure		409		{object}	response.APIResponse
//	@Router			/sales/service-sessions/{id}/cancel-awaiting-submission [post]
func (s *Slices) handleCancelAwaitingSubmission(c echo.Context) error {
	return s.handleCheckoutRecovery(c, s.CancelAwaitingSubmission.Handle)
}

// handleWithdrawRound godoc
//
//	@Summary		Withdraw a committed round the kitchen never received
//	@Description	Withdraws the charges of a committed round that was never sent to the kitchen, from an ACTIVE Session that already has an Order. Paid money becomes a pending Refund. Requires a reason (CUSTOMER_LEFT, CUSTOMER_REQUEST, SYSTEM_FAILURE, OTHER); OTHER requires a note. A Session with no Order uses cancel-awaiting-submission or abandon instead.
//	@Tags			sales
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string					true	"Service Session ID"
//	@Param			body	body		CheckoutRecoveryCommand	true	"Withdraw request"
//	@Success		200		{object}	response.APIResponse{data=ServiceSessionResponse}
//	@Failure		400		{object}	response.APIResponse
//	@Failure		401		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Failure		404		{object}	response.APIResponse
//	@Failure		409		{object}	response.APIResponse
//	@Router			/sales/service-sessions/{id}/withdraw-round [post]
func (s *Slices) handleWithdrawRound(c echo.Context) error {
	return s.handleCheckoutRecovery(c, s.WithdrawRound.Handle)
}

// handleMergeServiceSessions godoc
//
//	@Summary		Merge two dine-in Service Sessions into one bill
//	@Description	Absorbs the Session in the path (Bàn 4) into into_service_session_id (Bàn 3). Drafts, Orders and Checks move to the survivor, the absorbed open Checks fold into the survivor's open Check, and the Tables move across. The absorbed Session ends MERGED and names its survivor. Both must be ACTIVE dine-in Sessions of the open Shift; the absorbed Session's draft must be empty and its rounds submitted; neither may be in checkout recovery or have an open Check with a Payment. Returns the surviving Session.
//	@Tags			sales
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string						true	"Absorbed Service Session ID"
//	@Param			body	body		MergeServiceSessionsCommand	true	"Merge request"
//	@Success		200		{object}	response.APIResponse{data=ServiceSessionResponse}
//	@Failure		400		{object}	response.APIResponse
//	@Failure		401		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Failure		404		{object}	response.APIResponse
//	@Failure		409		{object}	response.APIResponse
//	@Router			/sales/service-sessions/{id}/merge [post]
func (s *Slices) handleMergeServiceSessions(c echo.Context) error {
	actor, ids, body, err := httpx.BindCommand[MergeServiceSessionsCommand](c, "id")
	if err != nil {
		return sendError(c, err)
	}
	body.ServiceSessionID = ids[0]
	return httpx.SendCommand(c, httpErrors.Map, actor, s.MergeSessions.Handle, body)
}

// handleAbandonCheckout godoc
//
//	@Summary		Abandon an unsubmitted checkout
//	@Description	Ends an ACTIVE Session that has no Order and holds no money as an Abandoned Checkout: drafts CANCELLED, live Checks ABANDONED, Tables released, no Completed Sale. Every Payment must first be fully refunded. Requires a reason (CUSTOMER_LEFT, CUSTOMER_REQUEST, SYSTEM_FAILURE, OTHER); OTHER requires a note.
//	@Tags			sales
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string					true	"Service Session ID"
//	@Param			body	body		CheckoutRecoveryCommand	true	"Abandon request"
//	@Success		200		{object}	response.APIResponse{data=ServiceSessionResponse}
//	@Failure		400		{object}	response.APIResponse
//	@Failure		401		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Failure		404		{object}	response.APIResponse
//	@Failure		409		{object}	response.APIResponse
//	@Router			/sales/service-sessions/{id}/abandon [post]
func (s *Slices) handleAbandonCheckout(c echo.Context) error {
	return s.handleCheckoutRecovery(c, s.AbandonCheckout.Handle)
}

// handleCheckoutRecovery is the shared request path of the checkout
// recovery commands and Withdraw Round, which take the same body and return
// the same projection.
func (s *Slices) handleCheckoutRecovery(c echo.Context,
	handle func(context.Context, Actor, CheckoutRecoveryCommand) (int, ServiceSessionResponse, error),
) error {
	actor, ids, body, err := httpx.BindCommand[CheckoutRecoveryCommand](c, "id")
	if err != nil {
		return sendError(c, err)
	}
	body.ServiceSessionID = ids[0]
	return httpx.SendCommand(c, httpErrors.Map, actor, handle, body)
}

// handleListCompletedSales pages through Completed Sales.
//
//	@Summary		Danh sách đơn đã bán (Completed Sales)
//	@Description	Trả về một trang Completed Sale, mới nhất trước, sắp theo (completed_at DESC, id DESC), trong khoảng nửa mở [completed_from, completed_to). Người gọi có quyền audit.inspect (Quản lý) đọc toàn bộ lịch sử và bắt buộc phải có khoảng thời gian tối đa 31 ngày; người không có quyền đó (Thu ngân) chỉ thấy đơn thuộc ca đang mở/đang đối soát, khoảng thời gian là tuỳ chọn và nếu có thì thu hẹp thêm. Response cho biết scope đã dùng. Phân trang bằng next_cursor opaque gắn với đúng bộ lọc đã tạo ra nó.
//	@Tags			sales
//	@Produce		json
//	@Security		BearerAuth
//	@Param			completed_from	query		string	false	"Cận dưới (bao gồm), RFC 3339; bắt buộc với Quản lý"
//	@Param			completed_to	query		string	false	"Cận trên (không bao gồm), RFC 3339; tối đa 31 ngày"
//	@Param			q				query		string	false	"Tiền tố số phục vụ hoặc tên bàn (không phân biệt hoa thường)"
//	@Param			method			query		string	false	"Phương thức thanh toán còn hiệu lực"	Enums(CASH, MANUAL_QR)
//	@Param			completed_by	query		string	false	"ID nhân viên chốt đơn"
//	@Param			limit			query		int		false	"Kích thước trang, mặc định 50, tối đa 100"
//	@Param			cursor			query		string	false	"next_cursor opaque của trang trước"
//	@Success		200				{object}	response.APIResponse{data=CompletedSaleListResponse}
//	@Failure		400				{object}	response.APIResponse	"Khoảng thời gian thiếu hoặc quá 31 ngày, tham số không hợp lệ, hoặc cursor lệch bộ lọc"
//	@Failure		401				{object}	response.APIResponse
//	@Failure		403				{object}	response.APIResponse	"Yêu cầu quyền sales.operate"
//	@Router			/sales/completed-sales [get]
func (s *Slices) handleListCompletedSales(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	query, err := parseListCompletedSalesQuery(c)
	if err != nil {
		return sendError(c, err)
	}

	result, err := s.ListCompletedSales.Handle(c.Request().Context(), actor, query)
	if err != nil {
		return sendError(c, err)
	}
	return httpx.SendResult(c, http.StatusOK, result)
}

// handleGetCompletedSale returns one Completed Sale by id.
//
//	@Summary		Get a Completed Sale
//	@Description	Returns one immutable Completed Sale with its Checks, Orders, Preparation Units, and the recorded preparation history, by Completed Sale id.
//	@Tags			sales
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		string	true	"Completed Sale ID"
//	@Success		200	{object}	response.APIResponse{data=CompletedSaleResponse}
//	@Failure		401	{object}	response.APIResponse
//	@Failure		403	{object}	response.APIResponse
//	@Failure		404	{object}	response.APIResponse
//	@Router			/sales/completed-sales/{id} [get]
func (s *Slices) handleGetCompletedSale(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	saleID, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return sendError(c, err)
	}
	status, result, err := s.GetCompletedSale.Handle(c.Request().Context(), actor, saleID)
	if err != nil {
		return sendError(c, err)
	}
	return httpx.SendResult(c, status, result)
}

// handleGetCompletedSaleBySession returns the Completed Sale of one Service Session.
//
//	@Summary		Get a Service Session's Completed Sale
//	@Description	Returns the immutable Completed Sale of one Service Session with its Checks, Orders, Preparation Units, and the recorded preparation history. A Session that has not closed has no Completed Sale and answers 404.
//	@Tags			sales
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		string	true	"Service Session ID"
//	@Success		200	{object}	response.APIResponse{data=CompletedSaleResponse}
//	@Failure		401	{object}	response.APIResponse
//	@Failure		403	{object}	response.APIResponse
//	@Failure		404	{object}	response.APIResponse
//	@Router			/sales/service-sessions/{id}/completed-sale [get]
func (s *Slices) handleGetCompletedSaleBySession(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	sessionID, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return sendError(c, err)
	}
	status, result, err := s.GetCompletedSaleBySession.Handle(c.Request().Context(), actor, sessionID)
	if err != nil {
		return sendError(c, err)
	}
	return httpx.SendResult(c, status, result)
}

// handlePayCash godoc
//
//	@Summary		Record a Cash Payment
//	@Description	Applies cash to an open Check. The applied amount may not exceed the Check's balance, and the cash tendered may not be below the applied amount. When the Payment brings the balance to zero the Check settles in the same transaction. A replayed response reproduces the original outcome, so it may show a balance that a later Payment has since reduced.
//	@Tags			sales
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			check_id	path		string			true	"Check ID"
//	@Param			body		body		PayCashCommand	true	"Cash payment request"
//	@Success		200			{object}	response.APIResponse{data=ServiceSessionResponse}
//	@Failure		400			{object}	response.APIResponse
//	@Failure		401			{object}	response.APIResponse
//	@Failure		403			{object}	response.APIResponse
//	@Failure		404			{object}	response.APIResponse
//	@Failure		409			{object}	response.APIResponse
//	@Router			/sales/checks/{check_id}/payments/cash [post]
func (s *Slices) handlePayCash(c echo.Context) error {
	actor, ids, body, err := httpx.BindCommand[PayCashCommand](c, "check_id")
	if err != nil {
		return sendError(c, err)
	}
	body.CheckID = ids[0]
	return httpx.SendCommand(c, httpErrors.Map, actor, s.PayCash.Handle, body)
}

// handlePayManualQR godoc
//
//	@Summary		Record a Manual QR Payment
//	@Description	Applies a bank transfer staff have confirmed as received to an open Check. receipt_observed_in_bank_app must be true, because a Manual QR Payment carries no automatic bank or gateway confirmation. The applied amount may not exceed the Check's balance. When the Payment brings the balance to zero the Check settles in the same transaction.
//	@Tags			sales
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			check_id	path		string				true	"Check ID"
//	@Param			body		body		PayManualQRCommand	true	"Manual QR payment request"
//	@Success		200			{object}	response.APIResponse{data=ServiceSessionResponse}
//	@Failure		400			{object}	response.APIResponse
//	@Failure		401			{object}	response.APIResponse
//	@Failure		403			{object}	response.APIResponse
//	@Failure		404			{object}	response.APIResponse
//	@Failure		409			{object}	response.APIResponse
//	@Router			/sales/checks/{check_id}/payments/manual-qr [post]
func (s *Slices) handlePayManualQR(c echo.Context) error {
	actor, ids, body, err := httpx.BindCommand[PayManualQRCommand](c, "check_id")
	if err != nil {
		return sendError(c, err)
	}
	body.CheckID = ids[0]
	return httpx.SendCommand(c, httpErrors.Map, actor, s.PayManualQR.Handle, body)
}

// handleSplitCheck godoc
//
//	@Summary		Split a Check
//	@Description	Moves a quantity of one or more Committed Items from this Check onto another, either a newly created Check or an existing OPEN Check of the same Service Session. Rejected once either Check carries a Payment, because a paid Check is reconciliation evidence rather than a sorting tool. Neither the source nor the destination may be left with nothing charged.
//	@Tags			sales
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			check_id	path		string				true	"Source Check ID"
//	@Param			body		body		SplitCheckCommand	true	"Split request"
//	@Success		200			{object}	response.APIResponse{data=ServiceSessionResponse}
//	@Failure		400			{object}	response.APIResponse
//	@Failure		401			{object}	response.APIResponse
//	@Failure		403			{object}	response.APIResponse
//	@Failure		404			{object}	response.APIResponse
//	@Failure		409			{object}	response.APIResponse
//	@Router			/sales/checks/{check_id}/split [post]
func (s *Slices) handleSplitCheck(c echo.Context) error {
	actor, ids, body, err := httpx.BindCommand[SplitCheckCommand](c, "check_id")
	if err != nil {
		return sendError(c, err)
	}
	body.SourceCheckID = ids[0]
	return httpx.SendCommand(c, httpErrors.Map, actor, s.SplitCheck.Handle, body)
}

// handleMergeChecks godoc
//
//	@Summary		Merge two Checks
//	@Description	Absorbs one Check into another. Both must be OPEN, belong to the same Service Session, and carry no Payment. The absorbed Check keeps no charge and records the Check it merged into. The route is flat rather than nested, because merging acts on two peer Checks.
//	@Tags			sales
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			body	body		MergeChecksCommand	true	"Merge request"
//	@Success		200		{object}	response.APIResponse{data=ServiceSessionResponse}
//	@Failure		400		{object}	response.APIResponse
//	@Failure		401		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Failure		404		{object}	response.APIResponse
//	@Failure		409		{object}	response.APIResponse
//	@Router			/sales/checks/merge [post]
func (s *Slices) handleMergeChecks(c echo.Context) error {
	actor, _, body, err := httpx.BindCommand[MergeChecksCommand](c)
	if err != nil {
		return sendError(c, err)
	}
	return httpx.SendCommand(c, httpErrors.Map, actor, s.MergeChecks.Handle, body)
}

// handleCompWaste godoc
//
//	@Summary		Comp a charged Waste
//	@Description	Waives the charge of one charged Wasted standard unit through one Manager-approved append-only correction. An active Service Session's Comp writes a LIVE_CHECK Charge Adjustment, updates the Check charge, settles the Check when the corrected balance reaches zero, and returns the updated Service Session. A closed Session's Comp writes a POST_SALE adjustment linked to its Completed Sale without rewriting the closed Check or sale, and returns the Completed Sale id, the outstanding post-sale correction amount, and the additive correction history. Requires the initiator's sales.operate and one inline Manager Approval for sales.operate; self-approval is permitted and initiator and approver are recorded separately. A Wasted Remake is uncharged and rejected.
//	@Tags			sales
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			waste_id	path	string			true	"Preparation Waste ID"
//	@Param			request		body	CompWasteCommand	true	"Comp request"
//	@Success		201			{object}	response.APIResponse{data=CompResult}
//	@Failure		400			{object}	response.APIResponse
//	@Failure		401			{object}	response.APIResponse
//	@Failure		403			{object}	response.APIResponse
//	@Failure		404			{object}	response.APIResponse
//	@Failure		409			{object}	response.APIResponse
//	@Failure		422			{object}	response.APIResponse
//	@Failure		500			{object}	response.APIResponse
//	@Router			/sales/wastes/{waste_id}/comp [post]
func (s *Slices) handleCompWaste(c echo.Context) error {
	actor, ids, body, err := httpx.BindCommand[CompWasteCommand](c, "waste_id")
	if err != nil {
		return sendError(c, err)
	}
	// WasteID is json:"-": it comes from the path, never the body.
	body.WasteID = ids[0]
	return httpx.SendCommand(c, httpErrors.Map, actor, s.CompWaste.Handle, body)
}

// handleRecordRefund godoc
//
//	@Summary		Record a Refund
//	@Description	Returns real money through the original Payment method while consuming both corrected Charge Adjustment capacity and original Payment refundable capacity in equal sums. A live Refund resolves the active Service Session's pending Refund and returns the updated Service Session. A post-sale Refund consumes a POST_SALE correction of the Completed Sale, links to it, and returns its additive correction history without rewriting any closed row. A CASH Refund completes in the same transaction; a MANUAL_QR Refund stays PENDING until staff confirm the outbound transfer. Requires the initiator's sales.operate and one inline Manager Approval for sales.operate; self-approval is permitted and initiator and approver are recorded separately.
//	@Tags			sales
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			request	body	RecordRefundCommand	true	"Refund request"
//	@Success		201		{object}	response.APIResponse{data=RefundResult}
//	@Failure		400		{object}	response.APIResponse
//	@Failure		401		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Failure		404		{object}	response.APIResponse
//	@Failure		409		{object}	response.APIResponse
//	@Failure		422		{object}	response.APIResponse
//	@Failure		500		{object}	response.APIResponse
//	@Router			/sales/refunds [post]
func (s *Slices) handleRecordRefund(c echo.Context) error {
	actor, _, body, err := httpx.BindCommand[RecordRefundCommand](c)
	if err != nil {
		return sendError(c, err)
	}
	return httpx.SendCommand(c, httpErrors.Map, actor, s.RecordRefund.Handle, body)
}

// handleConfirmManualQRRefund godoc
//
//	@Summary		Confirm a Manual QR Refund
//	@Description	Completes an approved Manual QR Refund once staff confirm the outbound bank transfer. The Refund must exist, use MANUAL_QR, lack a completion, and belong to the current open Shift. Confirmation re-derives the obligation under the Check lock — the Check's pending Refund for a live Refund, the Completed Sale's outstanding correction for a post-sale Refund — and refuses an amount above it, so a completed Refund can never make a Check's balance positive. It appends exactly one completion with the confirmer identity and session, records an optional trimmed transaction_reference of at most 100 characters, writes MANUAL_QR_REFUND_COMPLETED, and never edits the Refund row or its allocations. Requires current sales.operate and no second Manager Approval. Exact replay returns the stored result; another request id after completion answers REFUND_ALREADY_COMPLETED.
//	@Tags			sales
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			refund_id	path		string							true	"Refund ID"
//	@Param			request		body		ConfirmManualQRRefundCommand	true	"Confirmation request"
//	@Success		200			{object}	response.APIResponse{data=RefundResult}
//	@Failure		400			{object}	response.APIResponse
//	@Failure		401			{object}	response.APIResponse
//	@Failure		403			{object}	response.APIResponse
//	@Failure		404			{object}	response.APIResponse
//	@Failure		409			{object}	response.APIResponse
//	@Failure		500			{object}	response.APIResponse
//	@Router			/sales/refunds/{refund_id}/confirm [post]
func (s *Slices) handleConfirmManualQRRefund(c echo.Context) error {
	actor, ids, body, err := httpx.BindCommand[ConfirmManualQRRefundCommand](c, "refund_id")
	if err != nil {
		return sendError(c, err)
	}
	// RefundID is json:"-": it comes from the path, never the body.
	body.RefundID = ids[0]
	return httpx.SendCommand(c, httpErrors.Map, actor, s.ConfirmManualQRRefund.Handle, body)
}

// handleVoidPayment godoc
//
//	@Summary		Void a whole Payment
//	@Description	Declares one whole Payment incorrect while its original Sales Shift is still open, appends an immutable reversal without editing or deleting the source Payment, recomputes the Check's corrected financials, and reopens the Check with all settlement evidence cleared when the remaining valid coverage no longer covers its charge. Rejected for a merged Check, an already-voided Payment, any Payment carrying a Refund allocation (pending or completed), a closed Service Session, and a Payment whose original Shift is closed or is no longer the currently open one. Requires the initiator's sales.operate and one inline Manager Approval for sales.operate; self-approval is permitted and initiator and approver are recorded separately. The Void is always for the entire applied amount, and a replacement Payment is recorded through the ordinary Cash or Manual QR command.
//	@Tags			sales
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			payment_id	path		string				true	"Payment ID"
//	@Param			request		body		VoidPaymentCommand	true	"Void request"
//	@Success		201			{object}	response.APIResponse{data=ServiceSessionResponse}
//	@Failure		400			{object}	response.APIResponse
//	@Failure		401			{object}	response.APIResponse
//	@Failure		403			{object}	response.APIResponse
//	@Failure		404			{object}	response.APIResponse
//	@Failure		409			{object}	response.APIResponse
//	@Failure		500			{object}	response.APIResponse
//	@Router			/sales/payments/{payment_id}/void [post]
func (s *Slices) handleVoidPayment(c echo.Context) error {
	actor, ids, body, err := httpx.BindCommand[VoidPaymentCommand](c, "payment_id")
	if err != nil {
		return sendError(c, err)
	}
	// PaymentID is json:"-": it comes from the path, never the body.
	body.PaymentID = ids[0]
	return httpx.SendCommand(c, httpErrors.Map, actor, s.VoidPayment.Handle, body)
}

// parseListCompletedSalesQuery parses the filter set at the HTTP boundary.
// Window completeness, instant formats, the method enum, and the UUID are
// validated here so a malformed request never opens a read transaction; the
// handler re-checks the window and the method because a direct caller can
// reach it without this parser.
func parseListCompletedSalesQuery(c echo.Context) (ListCompletedSalesQuery, error) {
	var query ListCompletedSalesQuery

	completedFrom, err := parseOptionalSalesInstant(c.QueryParam("completed_from"), "completed_from")
	if err != nil {
		return query, err
	}
	completedTo, err := parseOptionalSalesInstant(c.QueryParam("completed_to"), "completed_to")
	if err != nil {
		return query, err
	}
	query.CompletedFrom = completedFrom
	query.CompletedTo = completedTo

	query.Query = c.QueryParam("q")
	query.Method = c.QueryParam("method")
	if query.Method != "" && query.Method != PaymentMethodCash &&
		query.Method != PaymentMethodManualQR {
		return query, fmt.Errorf("%w: method must be %s or %s", response.ErrInvalid,
			PaymentMethodCash, PaymentMethodManualQR)
	}

	completedBy, err := parseOptionalSalesUUID(c.QueryParam("completed_by"), "completed_by")
	if err != nil {
		return query, err
	}
	query.CompletedBy = completedBy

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

// parseOptionalSalesInstant parses an optional RFC 3339 query instant.
func parseOptionalSalesInstant(raw, name string) (*time.Time, error) {
	if raw == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return nil, fmt.Errorf("%w: %s must be an RFC 3339 instant", response.ErrInvalid, name)
	}
	return &parsed, nil
}

// parseOptionalSalesUUID parses an optional UUID query parameter.
func parseOptionalSalesUUID(raw, name string) (*uuid.UUID, error) {
	if raw == "" {
		return nil, nil
	}
	parsed, err := uuid.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: %s must be a UUID", response.ErrInvalid, name)
	}
	return &parsed, nil
}

// handleSetDraftItemDiscount sets or replaces a manual discount on one draft item.
//
//	@Summary		Set a draft item's manual discount
//	@Description	Attaches or replaces a manual PERCENT (1-100) or FIXED (positive whole VND) discount on one Order Draft item. Reason is required (trimmed, 1-200 characters). The discounted line is isolated from composition merges until the discount is removed.
//	@Tags			sales
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string						true	"Service Session ID"
//	@Param			item_id	path		string						true	"Order Draft Item ID"
//	@Param			request	body		SetDraftItemDiscountCommand	true	"Request"
//	@Success		200		{object}	response.APIResponse{data=ServiceSessionResponse}
//	@Failure		400		{object}	response.APIResponse
//	@Failure		401		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Failure		404		{object}	response.APIResponse
//	@Failure		409		{object}	response.APIResponse
//	@Router			/sales/service-sessions/{id}/draft/items/{item_id}/discount [put]
func (s *Slices) handleSetDraftItemDiscount(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	cmd, err := httpx.BindBody[SetDraftItemDiscountCommand](c)
	if err != nil {
		return sendError(c, err)
	}
	if err := httpx.RequireRequestID(cmd.RequestID); err != nil {
		return sendError(c, err)
	}
	sessionID, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return sendError(c, err)
	}
	itemID, err := httpx.UUIDParam(c, "item_id")
	if err != nil {
		return sendError(c, err)
	}
	cmd.ServiceSessionID = sessionID
	cmd.DraftItemID = itemID
	return httpx.SendCommand(c, httpErrors.Map, actor, s.SetItemDiscount.Handle, cmd)
}

// handleRemoveDraftItemDiscount removes the manual discount from one draft item.
//
//	@Summary		Remove a draft item's manual discount
//	@Description	Removes the manual discount from one Order Draft item. If an identical undiscounted line exists in the same draft, the two merge. request_id may be sent as a query parameter instead of in the body.
//	@Tags			sales
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id			path		string							true	"Service Session ID"
//	@Param			item_id		path		string							true	"Order Draft Item ID"
//	@Param			request_id	query		string							false	"Idempotency key, if not sent in the body"
//	@Param			request		body		RemoveDraftItemDiscountCommand	false	"Request"
//	@Success		200			{object}	response.APIResponse{data=ServiceSessionResponse}
//	@Failure		400			{object}	response.APIResponse
//	@Failure		401			{object}	response.APIResponse
//	@Failure		403			{object}	response.APIResponse
//	@Failure		404			{object}	response.APIResponse
//	@Failure		409			{object}	response.APIResponse
//	@Router			/sales/service-sessions/{id}/draft/items/{item_id}/discount [delete]
func (s *Slices) handleRemoveDraftItemDiscount(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	cmd, err := httpx.BindBody[RemoveDraftItemDiscountCommand](c)
	if err != nil {
		return sendError(c, err)
	}
	if err := httpx.RequireRequestID(cmd.RequestID); err != nil {
		return sendError(c, err)
	}
	sessionID, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return sendError(c, err)
	}
	itemID, err := httpx.UUIDParam(c, "item_id")
	if err != nil {
		return sendError(c, err)
	}
	cmd.ServiceSessionID = sessionID
	cmd.DraftItemID = itemID
	return httpx.SendCommand(c, httpErrors.Map, actor, s.RemoveItemDiscount.Handle, cmd)
}

// handleSetDraftBillDiscount sets or replaces a manual bill discount on the draft.
//
//	@Summary		Set the Order Draft's manual bill discount
//	@Description	Attaches or replaces a manual PERCENT (1-100) or FIXED (positive whole VND) bill discount on the editable Order Draft. Reason is required (trimmed, 1-200 characters). Refused if the draft is empty or targets an existing Check.
//	@Tags			sales
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string						true	"Service Session ID"
//	@Param			request	body		SetDraftBillDiscountCommand	true	"Request"
//	@Success		200		{object}	response.APIResponse{data=ServiceSessionResponse}
//	@Failure		400		{object}	response.APIResponse
//	@Failure		401		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Failure		404		{object}	response.APIResponse
//	@Failure		409		{object}	response.APIResponse
//	@Router			/sales/service-sessions/{id}/draft/discount [put]
func (s *Slices) handleSetDraftBillDiscount(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	cmd, err := httpx.BindBody[SetDraftBillDiscountCommand](c)
	if err != nil {
		return sendError(c, err)
	}
	if err := httpx.RequireRequestID(cmd.RequestID); err != nil {
		return sendError(c, err)
	}
	sessionID, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return sendError(c, err)
	}
	cmd.ServiceSessionID = sessionID
	return httpx.SendCommand(c, httpErrors.Map, actor, s.SetDraftBillDiscount.Handle, cmd)
}

// handleRemoveDraftBillDiscount removes the manual bill discount from the draft.
//
//	@Summary		Remove the Order Draft's manual bill discount
//	@Description	Removes the manual bill discount from the editable Order Draft. Refused if the draft targets a locked Check. request_id may be sent as a query parameter instead of in the body.
//	@Tags			sales
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id			path		string							true	"Service Session ID"
//	@Param			request_id	query		string							false	"Idempotency key, if not sent in the body"
//	@Param			request		body		RemoveDraftBillDiscountCommand	false	"Request"
//	@Success		200			{object}	response.APIResponse{data=ServiceSessionResponse}
//	@Failure		400			{object}	response.APIResponse
//	@Failure		401			{object}	response.APIResponse
//	@Failure		403			{object}	response.APIResponse
//	@Failure		404			{object}	response.APIResponse
//	@Failure		409			{object}	response.APIResponse
//	@Router			/sales/service-sessions/{id}/draft/discount [delete]
func (s *Slices) handleRemoveDraftBillDiscount(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	cmd, err := httpx.BindBody[RemoveDraftBillDiscountCommand](c)
	if err != nil {
		return sendError(c, err)
	}
	if err := httpx.RequireRequestID(cmd.RequestID); err != nil {
		return sendError(c, err)
	}
	sessionID, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return sendError(c, err)
	}
	cmd.ServiceSessionID = sessionID
	return httpx.SendCommand(c, httpErrors.Map, actor, s.RemoveDraftBillDiscount.Handle, cmd)
}

// handleSetCheckDiscount sets or replaces a manual bill discount on an unpaid Check.
//
//	@Summary		Set a Check's manual bill discount
//	@Description	Attaches or replaces a manual PERCENT (1-100) or FIXED (positive whole VND) bill discount on an unlocked Check. Reason is required (trimmed, 1-200 characters). If the discount brings the Check to 0, confirm_zero must be true and no order draft with items may target this Check.
//	@Tags			sales
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			check_id	path		string					true	"Check ID"
//	@Param			request		body		SetCheckDiscountCommand	true	"Request"
//	@Success		200			{object}	response.APIResponse{data=ServiceSessionResponse}
//	@Failure		400			{object}	response.APIResponse
//	@Failure		401			{object}	response.APIResponse
//	@Failure		403			{object}	response.APIResponse
//	@Failure		404			{object}	response.APIResponse
//	@Failure		409			{object}	response.APIResponse
//	@Router			/sales/checks/{check_id}/discount [put]
func (s *Slices) handleSetCheckDiscount(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	cmd, err := httpx.BindBody[SetCheckDiscountCommand](c)
	if err != nil {
		return sendError(c, err)
	}
	if err := httpx.RequireRequestID(cmd.RequestID); err != nil {
		return sendError(c, err)
	}
	checkID, err := httpx.UUIDParam(c, "check_id")
	if err != nil {
		return sendError(c, err)
	}
	cmd.CheckID = checkID
	return httpx.SendCommand(c, httpErrors.Map, actor, s.SetCheckDiscount.Handle, cmd)
}

// handleRemoveCheckDiscount removes the manual bill discount from an unpaid Check.
//
//	@Summary		Remove a Check's manual bill discount
//	@Description	Removes the manual bill discount from an unlocked Check. request_id may be sent as a query parameter instead of in the body.
//	@Tags			sales
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			check_id	path		string						true	"Check ID"
//	@Param			request_id	query		string						false	"Idempotency key, if not sent in the body"
//	@Param			request		body		RemoveCheckDiscountCommand	false	"Request"
//	@Success		200			{object}	response.APIResponse{data=ServiceSessionResponse}
//	@Failure		400			{object}	response.APIResponse
//	@Failure		401			{object}	response.APIResponse
//	@Failure		403			{object}	response.APIResponse
//	@Failure		404			{object}	response.APIResponse
//	@Failure		409			{object}	response.APIResponse
//	@Router			/sales/checks/{check_id}/discount [delete]
func (s *Slices) handleRemoveCheckDiscount(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	cmd, err := httpx.BindBody[RemoveCheckDiscountCommand](c)
	if err != nil {
		return sendError(c, err)
	}
	if err := httpx.RequireRequestID(cmd.RequestID); err != nil {
		return sendError(c, err)
	}
	checkID, err := httpx.UUIDParam(c, "check_id")
	if err != nil {
		return sendError(c, err)
	}
	cmd.CheckID = checkID
	return httpx.SendCommand(c, httpErrors.Map, actor, s.RemoveCheckDiscount.Handle, cmd)
}

// handleSetCommittedItemDiscount sets or replaces a manual line discount on a Committed Item.
//
//	@Summary		Set a committed item's manual discount
//	@Description	Attaches or replaces a manual PERCENT (1-100) or FIXED (positive whole VND) line discount on a Committed Item across every live Check holding it. Refused with CHECK_DISCOUNTS_LOCKED if any affected Check is locked or settled. Reason is required (trimmed, 1-200 characters).
//	@Tags			sales
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id					path		string							true	"Service Session ID"
//	@Param			committed_item_id	path		string							true	"Committed Item ID"
//	@Param			request				body		SetCommittedItemDiscountCommand	true	"Request"
//	@Success		200					{object}	response.APIResponse{data=ServiceSessionResponse}
//	@Failure		400					{object}	response.APIResponse
//	@Failure		401					{object}	response.APIResponse
//	@Failure		403					{object}	response.APIResponse
//	@Failure		404					{object}	response.APIResponse
//	@Failure		409					{object}	response.APIResponse
//	@Router			/sales/service-sessions/{id}/committed-items/{committed_item_id}/discount [put]
func (s *Slices) handleSetCommittedItemDiscount(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	cmd, err := httpx.BindBody[SetCommittedItemDiscountCommand](c)
	if err != nil {
		return sendError(c, err)
	}
	if err := httpx.RequireRequestID(cmd.RequestID); err != nil {
		return sendError(c, err)
	}
	sessionID, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return sendError(c, err)
	}
	committedItemID, err := httpx.UUIDParam(c, "committed_item_id")
	if err != nil {
		return sendError(c, err)
	}
	cmd.ServiceSessionID = sessionID
	cmd.CommittedItemID = committedItemID
	return httpx.SendCommand(c, httpErrors.Map, actor, s.SetCommittedItemDiscount.Handle, cmd)
}

// handleRemoveCommittedItemDiscount removes the manual line discount from a Committed Item.
//
//	@Summary		Remove a committed item's manual discount
//	@Description	Removes the manual line discount from a Committed Item across every live Check holding it. Refused with CHECK_DISCOUNTS_LOCKED if any affected Check is locked or settled. request_id may be sent as a query parameter instead of in the body.
//	@Tags			sales
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id					path		string								true	"Service Session ID"
//	@Param			committed_item_id	path		string								true	"Committed Item ID"
//	@Param			request_id			query		string								false	"Idempotency key, if not sent in the body"
//	@Param			request				body		RemoveCommittedItemDiscountCommand	false	"Request"
//	@Success		200					{object}	response.APIResponse{data=ServiceSessionResponse}
//	@Failure		400					{object}	response.APIResponse
//	@Failure		401					{object}	response.APIResponse
//	@Failure		403					{object}	response.APIResponse
//	@Failure		404					{object}	response.APIResponse
//	@Failure		409					{object}	response.APIResponse
//	@Router			/sales/service-sessions/{id}/committed-items/{committed_item_id}/discount [delete]
func (s *Slices) handleRemoveCommittedItemDiscount(c echo.Context) error {
	actor, err := httpx.Actor(c)
	if err != nil {
		return sendError(c, err)
	}
	cmd, err := httpx.BindBody[RemoveCommittedItemDiscountCommand](c)
	if err != nil {
		return sendError(c, err)
	}
	if err := httpx.RequireRequestID(cmd.RequestID); err != nil {
		return sendError(c, err)
	}
	sessionID, err := httpx.UUIDParam(c, "id")
	if err != nil {
		return sendError(c, err)
	}
	committedItemID, err := httpx.UUIDParam(c, "committed_item_id")
	if err != nil {
		return sendError(c, err)
	}
	cmd.ServiceSessionID = sessionID
	cmd.CommittedItemID = committedItemID
	return httpx.SendCommand(c, httpErrors.Map, actor, s.RemoveCommittedItemDiscount.Handle, cmd)
}
