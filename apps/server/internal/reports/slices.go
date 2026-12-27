package reports

import (
	"database/sql"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/labstack/echo/v4"
)

// Slices aggregates the Reports Runner and Read service.
type Slices struct {
	Runner *Runner
	Reads  *Reads
}

// NewSlices wires Reports onto one Runner.
func NewSlices(db *sql.DB, queries *sqlc.Queries) *Slices {
	runner := NewRunner(db, queries)
	return &Slices{
		Runner: runner,
		Reads:  NewReads(runner),
	}
}

// RegisterRoutes mounts the eight Core POS business report endpoints directly on
// v1 using authMiddleware for authentication. Capability and ownership checks
// run inside each read transaction (ADR-048) so every authorization denial is
// audited as reports.authorization_denied.
func (s *Slices) RegisterRoutes(v1 *echo.Group, authMiddleware echo.MiddlewareFunc) {
	v1.GET("/reports/overview", s.handleOverview, authMiddleware)
	v1.GET("/reports/products", s.handleProducts, authMiddleware)
	v1.GET("/reports/shifts", s.handleShifts, authMiddleware)
	v1.GET("/reports/shifts/:shiftId/detail", s.handleShiftDetail, authMiddleware)
	v1.GET("/reports/shifts/:shiftId/handover", s.handleShiftHandover, authMiddleware)
	v1.GET("/reports/operations", s.handleOperations, authMiddleware)
	v1.GET("/reports/promotions", s.handlePromotions, authMiddleware)
	v1.GET("/reports/export.xlsx", s.handleExportXLSX, authMiddleware)
}
