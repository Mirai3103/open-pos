package staff

import (
	"database/sql"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
)

// Slices aggregates the staff administration handlers.
type Slices struct {
	Runner       *command.Runner
	List         *ListHandler
	Me           *MeHandler
	Create       *CreateHandler
	Update       *UpdateHandler
	ReplaceRoles *ReplaceRolesHandler
	SetEnabled   *SetEnabledHandler
	ResetPin     *ResetPinHandler
}

// NewSlices wires the handlers onto one Runner.
func NewSlices(db *sql.DB, queries *sqlc.Queries) *Slices {
	runner := NewRunner(db, queries)
	return &Slices{
		Runner:       runner,
		List:         &ListHandler{runner: runner},
		Me:           &MeHandler{runner: runner},
		Create:       &CreateHandler{runner: runner},
		Update:       &UpdateHandler{runner: runner},
		ReplaceRoles: &ReplaceRolesHandler{runner: runner},
		SetEnabled:   &SetEnabledHandler{runner: runner},
		ResetPin:     &ResetPinHandler{runner: runner},
	}
}
