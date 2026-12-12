package staff

import (
	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/labstack/echo/v4"
)

// RegisterRoutes mounts /staff. The group keeps the MANAGER role as its
// transport gate and adds the staff.administer capability; the pipeline
// re-verifies both inside each transaction.
func (s *Slices) RegisterRoutes(v1 *echo.Group, authn *auth.Middleware) {
	g := v1.Group("/staff", authn.RequireAuth(auth.RoleManager), authn.RequireCapability(CapAdminister))
	g.GET("/me", s.handleMe)
	g.GET("", s.handleList)
	g.POST("", s.handleCreate)
	g.PATCH("/:id", s.handleUpdate)
	g.PATCH("/:id/enabled", s.handleSetEnabled)
	g.PUT("/:id/roles", s.handleReplaceRoles)
	g.POST("/:id/reset-pin", s.handleResetPin)
}
