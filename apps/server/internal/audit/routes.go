package audit

import (
	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/labstack/echo/v4"
)

// RegisterRoutes mounts the Audit history reads. Both require a session and
// the audit.inspect capability, which only the Manager role holds; the
// pipeline re-verifies the capability inside each read transaction (ADR-048).
//
// The routes are mounted directly on v1 (rather than an /audit-events group
// carrying the middleware) so the router exposes exactly these two routes.
func (s *Slices) RegisterRoutes(v1 *echo.Group, authn *auth.Middleware) {
	v1.GET("/audit-events", s.handleListAuditEvents,
		authn.RequireAuth(), authn.RequireCapability(CapAuditInspect))
	v1.GET("/audit-events/actors", s.handleListAuditActors,
		authn.RequireAuth(), authn.RequireCapability(CapAuditInspect))
}
