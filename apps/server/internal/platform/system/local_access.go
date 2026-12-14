package system

import (
	"net/http"
	"strings"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	_ "github.com/Mirai3103/open-pos/apps/server/internal/response" // referenced by swag annotation
	"github.com/labstack/echo/v4"
)

// LocalAccessResponse reports the server's configured stable staff-LAN URL for
// rendering the Local Access QR. It never contains credentials or tokens.
type LocalAccessResponse struct {
	Configured bool   `json:"configured"`
	URL        string `json:"url"`
}

// LocalAccessHandler serves the configured staff-LAN URL to signed-in staff.
type LocalAccessHandler struct {
	staffLANURL string
}

// NewLocalAccessHandler constructs a LocalAccessHandler with the trimmed staff-LAN URL.
func NewLocalAccessHandler(staffLANURL string) *LocalAccessHandler {
	return &LocalAccessHandler{staffLANURL: strings.TrimSpace(staffLANURL)}
}

// RegisterRoutes mounts /system/local-access for any authenticated staff member.
func RegisterRoutes(v1 *echo.Group, authn *auth.Middleware, staffLANURL string) {
	h := NewLocalAccessHandler(staffLANURL)
	v1.GET("/system/local-access", h.HandleHTTP, authn.RequireAuth())
}

// HandleHTTP godoc
//
//	@Summary		Get configured Local Access QR URL
//	@Description	Returns the configured stable staff-LAN URL for the Local Access QR without any credential or token.
//	@Tags			system
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	LocalAccessResponse
//	@Failure		401	{object}	response.APIResponse
//	@Router			/system/local-access [get]
func (h *LocalAccessHandler) HandleHTTP(c echo.Context) error {
	return c.JSON(http.StatusOK, LocalAccessResponse{
		Configured: h.staffLANURL != "",
		URL:        h.staffLANURL,
	})
}
