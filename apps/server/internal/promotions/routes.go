package promotions

import (
	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/labstack/echo/v4"
)

// RegisterRoutes mounts /promotions. These routes are never feature-gated.
func (s *Slices) RegisterRoutes(v1 *echo.Group, authn *auth.Middleware) {
	admin := []echo.MiddlewareFunc{authn.RequireAuth(), authn.RequireCapability(CapAdminister)}
	v1.GET("/promotions/campaigns", s.handleList, admin...)
	v1.POST("/promotions/campaigns", s.handleCreateCampaign, admin...)
	v1.PUT("/promotions/campaigns/:campaign_id", s.handleUpdateCampaign, admin...)
	v1.POST("/promotions/campaigns/:campaign_id/archive", s.handleArchiveCampaign, admin...)
	v1.POST("/promotions/campaigns/:campaign_id/set-enabled", s.handleSetCampaignEnabled, admin...)
	v1.POST("/promotions/campaigns/:campaign_id/promotions", s.handleCreatePromotion, admin...)
	v1.PUT("/promotions/:promotion_id", s.handleUpdatePromotion, admin...)
	v1.POST("/promotions/:promotion_id/archive", s.handleArchivePromotion, admin...)
	v1.POST("/promotions/:promotion_id/set-enabled", s.handleSetPromotionEnabled, admin...)
}
