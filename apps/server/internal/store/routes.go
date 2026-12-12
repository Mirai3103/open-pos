package store

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/labstack/echo/v4"
)

// Slices aggregates the Store Profile handlers.
type Slices struct {
	Runner  *command.Runner
	Banks   BankList
	Get     *GetProfileHandler
	Update  *UpdateProfileHandler
	queries *sqlc.Queries
}

// NewSlices wires the handlers onto one Runner and the embedded bank list.
func NewSlices(db *sql.DB, queries *sqlc.Queries) *Slices {
	runner := NewRunner(db, queries)
	banks := MustLoadBanks()
	return &Slices{
		Runner:  runner,
		Banks:   banks,
		Get:     &GetProfileHandler{runner: runner, banks: banks},
		Update:  &UpdateProfileHandler{runner: runner, banks: banks},
		queries: queries,
	}
}

// PublicProfile reads only the store name, outside any authenticated read.
func (s *Slices) PublicProfile(ctx context.Context) (PublicProfileResponse, error) {
	name, err := s.queries.GetStoreName(ctx)
	if err != nil {
		return PublicProfileResponse{}, fmt.Errorf("read store name: %w", err)
	}
	return PublicProfileResponse{StoreName: name}, nil
}

// RegisterRoutes mounts /store. These routes are never feature-gated.
func (s *Slices) RegisterRoutes(v1 *echo.Group, authn *auth.Middleware) {
	v1.GET("/store/public-profile", s.handlePublicProfile)
	v1.GET("/store/profile", s.handleGetProfile, authn.RequireAuth())
	v1.PUT("/store/profile", s.handleUpdateProfile, authn.RequireAuth(), authn.RequireCapability(CapAdminister))
	v1.GET("/store/banks", s.handleBanks, authn.RequireAuth())
}
