package changes

import (
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/labstack/echo/v4"
)

const (
	maxHold = 10 * time.Second
	minHold = time.Second
	// writeMargin is what the response keeps of the server's write timeout.
	writeMargin = 5 * time.Second
)

// HoldFor returns how long a request may wait and still be answered within
// writeTimeout.
func HoldFor(writeTimeout time.Duration) time.Duration {
	return max(minHold, min(maxHold, writeTimeout-writeMargin))
}

type handler struct {
	hub  *Hub
	hold time.Duration
}

// RegisterRoutes mounts /changes for any signed-in staff member. Waiting is
// not human activity, so inactivity locking is unaffected.
func RegisterRoutes(v1 *echo.Group, authn *auth.Middleware, hub *Hub, hold time.Duration) {
	h := &handler{hub: hub, hold: hold}
	v1.GET("/changes", h.handle, authn.RequireAuth())
}

// handle godoc
//
//	@Summary		Wait for changes
//	@Description	Long poll: answers as soon as something commits after the cursor, or with no topics when the hold expires. Signals carry no business data.
//	@Tags			changes
//	@Produce		json
//	@Security		BearerAuth
//	@Param			since	query		string	false	"Cursor from the previous response"
//	@Success		200		{object}	response.APIResponse{data=SignalResponse}
//	@Failure		401		{object}	response.APIResponse
//	@Failure		403		{object}	response.APIResponse
//	@Router			/changes [get]
func (h *handler) handle(c echo.Context) error {
	signal := h.hub.Wait(c.Request().Context(), c.QueryParam("since"), h.hold)
	c.Response().Header().Set(echo.HeaderCacheControl, "no-store")
	return response.OK(c, signal)
}
