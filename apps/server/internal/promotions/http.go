package promotions

import (
	"context"
	"fmt"
	"net/http"
	"strconv"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/httpx"
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
)

func rule(target error, status int, code string) response.ErrorRule {
	return response.ErrorRule{Target: target, Spec: response.ErrorSpec{Status: status, Code: code}}
}

var httpErrors = response.ErrorMapper{
	rule(ErrCampaignNotFound, http.StatusNotFound, "CAMPAIGN_NOT_FOUND"),
	rule(ErrPromotionNotFound, http.StatusNotFound, "PROMOTION_NOT_FOUND"),
	rule(ErrCampaignArchived, http.StatusConflict, "CAMPAIGN_ARCHIVED"),
	rule(ErrPromotionArchived, http.StatusConflict, "PROMOTION_ARCHIVED"),
	rule(ErrNameInvalid, http.StatusBadRequest, "PROMOTION_NAME_INVALID"),
	rule(ErrValueInvalid, http.StatusBadRequest, "PROMOTION_VALUE_INVALID"),
	rule(ErrTargetRequired, http.StatusBadRequest, "PROMOTION_TARGET_REQUIRED"),
	rule(ErrTargetUnknown, http.StatusBadRequest, "PROMOTION_TARGET_UNKNOWN"),
	rule(ErrBillRangeInvalid, http.StatusBadRequest, "PROMOTION_BILL_RANGE_INVALID"),
	rule(ErrDatesInvalid, http.StatusBadRequest, "PROMOTION_DATES_INVALID"),
	rule(ErrDatesOutsideCampaign, http.StatusBadRequest, "PROMOTION_DATES_OUTSIDE_CAMPAIGN"),
	rule(ErrWindowInvalid, http.StatusBadRequest, "PROMOTION_WINDOW_INVALID"),
	rule(response.ErrInvalid, http.StatusBadRequest, "INVALID_INPUT"),
}

func sendError(c echo.Context, err error) error { return httpx.SendError(c, err, httpErrors.Map) }

// sendCommand binds a command body and the named id, then runs handle on it.
func sendCommand[B httpx.CommandBody](c echo.Context, param string,
	handle func(context.Context, command.Actor, uuid.UUID, B) (int, CampaignResponse, error),
) error {
	actor, ids, body, err := httpx.BindCommand[B](c, param)
	if err != nil {
		return sendError(c, err)
	}
	return httpx.SendCommand(c, httpErrors.Map, actor,
		func(ctx context.Context, actor command.Actor, cmd B) (int, CampaignResponse, error) {
			return handle(ctx, actor, ids[0], cmd)
		}, body)
}

// handleList list Promotion Campaigns.
//
//	@Summary		List Promotion Campaigns
//	@Description	Campaigns newest first, Promotions in creation order
//	@Tags			promotions
//	@Produce		json
//	@Security		BearerAuth
//	@Param			include_archived	query	bool	false	"Include archived Campaigns and Promotions"
//	@Success		200	{object}	response.APIResponse{data=[]CampaignResponse}
//	@Failure		400	{object}	response.APIResponse
//	@Failure		401	{object}	response.APIResponse
//	@Failure		403	{object}	response.APIResponse
//	@Router			/promotions/campaigns [get]
func (s *Slices) handleList(c echo.Context) error {
	includeArchived := false
	if raw := c.QueryParam("include_archived"); raw != "" {
		value, err := strconv.ParseBool(raw)
		if err != nil {
			return sendError(c, fmt.Errorf("%w: include_archived must be true or false", response.ErrInvalid))
		}
		includeArchived = value
	}
	return httpx.SendRead(c, httpErrors.Map,
		func(ctx context.Context, actor command.Actor) ([]CampaignResponse, error) {
			return s.List(ctx, actor, includeArchived)
		})
}

// handleCreateCampaign create a Promotion Campaign.
//
//	@Summary		Create a Promotion Campaign
//	@Description	Dates are YYYY-MM-DD in the cafe's timezone
//	@Tags			promotions
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			request	body	CampaignInput	true	"Request"
//	@Success		201	{object}	response.APIResponse{data=CampaignResponse}
//	@Failure		400	{object}	response.APIResponse
//	@Failure		401	{object}	response.APIResponse
//	@Failure		403	{object}	response.APIResponse
//	@Failure		409	{object}	response.APIResponse
//	@Router			/promotions/campaigns [post]
func (s *Slices) handleCreateCampaign(c echo.Context) error {
	actor, _, in, err := httpx.BindCommand[CampaignInput](c)
	if err != nil {
		return sendError(c, err)
	}
	return httpx.SendCommand(c, httpErrors.Map, actor, s.CreateCampaign, in)
}

// handleUpdateCampaign update a Promotion Campaign.
//
//	@Summary		Update a Promotion Campaign
//	@Description	Replaces the Campaign. An unchanged Campaign writes no audit event.
//	@Tags			promotions
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			campaign_id	path	string	true	"Campaign ID"
//	@Param			request	body	CampaignInput	true	"Request"
//	@Success		200	{object}	response.APIResponse{data=CampaignResponse}
//	@Failure		400	{object}	response.APIResponse
//	@Failure		401	{object}	response.APIResponse
//	@Failure		403	{object}	response.APIResponse
//	@Failure		404	{object}	response.APIResponse
//	@Failure		409	{object}	response.APIResponse
//	@Router			/promotions/campaigns/{campaign_id} [put]
func (s *Slices) handleUpdateCampaign(c echo.Context) error {
	return sendCommand(c, "campaign_id", s.UpdateCampaign)
}

// handleArchiveCampaign archive a Promotion Campaign.
//
//	@Summary		Archive a Promotion Campaign
//	@Tags			promotions
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			campaign_id	path	string	true	"Campaign ID"
//	@Param			request	body	ArchiveInput	true	"Request"
//	@Success		200	{object}	response.APIResponse{data=CampaignResponse}
//	@Failure		400	{object}	response.APIResponse
//	@Failure		401	{object}	response.APIResponse
//	@Failure		403	{object}	response.APIResponse
//	@Failure		404	{object}	response.APIResponse
//	@Failure		409	{object}	response.APIResponse
//	@Router			/promotions/campaigns/{campaign_id}/archive [post]
func (s *Slices) handleArchiveCampaign(c echo.Context) error {
	return sendCommand(c, "campaign_id", s.ArchiveCampaign)
}

// handleCreatePromotion add a Promotion to a Campaign.
//
//	@Summary		Add a Promotion to a Campaign
//	@Tags			promotions
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			campaign_id	path	string	true	"Campaign ID"
//	@Param			request	body	PromotionInput	true	"Request"
//	@Success		201	{object}	response.APIResponse{data=CampaignResponse}
//	@Failure		400	{object}	response.APIResponse
//	@Failure		401	{object}	response.APIResponse
//	@Failure		403	{object}	response.APIResponse
//	@Failure		404	{object}	response.APIResponse
//	@Failure		409	{object}	response.APIResponse
//	@Router			/promotions/campaigns/{campaign_id}/promotions [post]
func (s *Slices) handleCreatePromotion(c echo.Context) error {
	return sendCommand(c, "campaign_id", s.CreatePromotion)
}

// handleUpdatePromotion update a Promotion.
//
//	@Summary		Update a Promotion
//	@Description	Replaces the Promotion, its targets and its windows. An unchanged Promotion writes no audit event.
//	@Tags			promotions
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			promotion_id	path	string	true	"Promotion ID"
//	@Param			request	body	PromotionInput	true	"Request"
//	@Success		200	{object}	response.APIResponse{data=CampaignResponse}
//	@Failure		400	{object}	response.APIResponse
//	@Failure		401	{object}	response.APIResponse
//	@Failure		403	{object}	response.APIResponse
//	@Failure		404	{object}	response.APIResponse
//	@Failure		409	{object}	response.APIResponse
//	@Router			/promotions/{promotion_id} [put]
func (s *Slices) handleUpdatePromotion(c echo.Context) error {
	return sendCommand(c, "promotion_id", s.UpdatePromotion)
}

// handleArchivePromotion archive a Promotion.
//
//	@Summary		Archive a Promotion
//	@Tags			promotions
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			promotion_id	path	string	true	"Promotion ID"
//	@Param			request	body	ArchiveInput	true	"Request"
//	@Success		200	{object}	response.APIResponse{data=CampaignResponse}
//	@Failure		400	{object}	response.APIResponse
//	@Failure		401	{object}	response.APIResponse
//	@Failure		403	{object}	response.APIResponse
//	@Failure		404	{object}	response.APIResponse
//	@Failure		409	{object}	response.APIResponse
//	@Router			/promotions/{promotion_id}/archive [post]
func (s *Slices) handleArchivePromotion(c echo.Context) error {
	return sendCommand(c, "promotion_id", s.ArchivePromotion)
}

// handleSetCampaignEnabled switch a Promotion Campaign on or off.
//
//	@Summary		Switch a Promotion Campaign on or off
//	@Description	Changes only the enabled switch. An unchanged switch writes no audit event.
//	@Tags			promotions
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			campaign_id	path	string	true	"Campaign ID"
//	@Param			request	body	SetEnabledInput	true	"Request"
//	@Success		200	{object}	response.APIResponse{data=CampaignResponse}
//	@Failure		400	{object}	response.APIResponse
//	@Failure		401	{object}	response.APIResponse
//	@Failure		403	{object}	response.APIResponse
//	@Failure		404	{object}	response.APIResponse
//	@Failure		409	{object}	response.APIResponse
//	@Router			/promotions/campaigns/{campaign_id}/set-enabled [post]
func (s *Slices) handleSetCampaignEnabled(c echo.Context) error {
	return sendCommand(c, "campaign_id", s.SetCampaignEnabled)
}

// handleSetPromotionEnabled switch a Promotion on or off.
//
//	@Summary		Switch a Promotion on or off
//	@Description	Changes only the enabled switch. An unchanged switch writes no audit event.
//	@Tags			promotions
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			promotion_id	path	string	true	"Promotion ID"
//	@Param			request	body	SetEnabledInput	true	"Request"
//	@Success		200	{object}	response.APIResponse{data=CampaignResponse}
//	@Failure		400	{object}	response.APIResponse
//	@Failure		401	{object}	response.APIResponse
//	@Failure		403	{object}	response.APIResponse
//	@Failure		404	{object}	response.APIResponse
//	@Failure		409	{object}	response.APIResponse
//	@Router			/promotions/{promotion_id}/set-enabled [post]
func (s *Slices) handleSetPromotionEnabled(c echo.Context) error {
	return sendCommand(c, "promotion_id", s.SetPromotionEnabled)
}
