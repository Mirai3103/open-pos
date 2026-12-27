package catalog

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/google/uuid"
)

type categoryRoutingFingerprint struct {
	CategoryID           uuid.UUID  `json:"category_id"`
	PreparationStationID *uuid.UUID `json:"preparation_station_id"`
	SkipKitchenTicket    bool       `json:"skip_kitchen_ticket"`
	PrintLabel           bool       `json:"print_label"`
}

type categoryRoutingValues struct {
	PreparationStationID *uuid.UUID `json:"preparation_station_id"`
	SkipKitchenTicket    bool       `json:"skip_kitchen_ticket"`
	PrintLabel           bool       `json:"print_label"`
}

type categoryRoutingChangedAudit struct {
	CategoryID uuid.UUID             `json:"category_id"`
	Before     categoryRoutingValues `json:"before"`
	After      categoryRoutingValues `json:"after"`
}

// SetCategoryRoutingHandler updates a menu category's preparation station and
// print routing flags (skip_kitchen_ticket, print_label).
type SetCategoryRoutingHandler struct {
	runner *Runner
}

// NewSetCategoryRoutingHandler creates a SetCategoryRoutingHandler.
func NewSetCategoryRoutingHandler(runner *Runner) *SetCategoryRoutingHandler {
	return &SetCategoryRoutingHandler{runner: runner}
}

// Handle sets a category's station assignment and print flags.
func (h *SetCategoryRoutingHandler) Handle(ctx context.Context, actor Actor, cmd SetCategoryRoutingCommand) (int, CategoryRoutingResponse, error) {
	if cmd.PreparationStationID != nil && *cmd.PreparationStationID == uuid.Nil {
		return 0, CategoryRoutingResponse{}, fmt.Errorf("%w: preparation_station_id must not be nil UUID", response.ErrInvalid)
	}

	spec := MutationSpec{
		RequestID: cmd.RequestID,
		Operation: OpCategorySetRouting,
		Fingerprint: categoryRoutingFingerprint{
			CategoryID:           cmd.CategoryID,
			PreparationStationID: cmd.PreparationStationID,
			SkipKitchenTicket:    cmd.SkipKitchenTicket,
			PrintLabel:           cmd.PrintLabel,
		},
		Required: []string{CapAdministerStructure},
	}

	return ExecuteMutation(ctx, h.runner, actor, spec, func(q *sqlc.Queries) (int, CategoryRoutingResponse, AuditRecord, error) {
		// Lock parent preparation_stations before child menu_categories to
		// prevent AB/BA deadlocks with RetireStationHandler (which locks
		// preparation_stations then updates menu_categories).
		var (
			station    sqlc.PreparationStation
			stationErr error
		)
		if cmd.PreparationStationID != nil {
			station, stationErr = q.GetPreparationStationForUpdate(ctx, *cmd.PreparationStationID)
			if stationErr != nil && !errors.Is(stationErr, sql.ErrNoRows) {
				return 0, CategoryRoutingResponse{}, AuditRecord{}, MapDBError(stationErr)
			}
		}

		existing, err := q.GetMenuCategoryForUpdate(ctx, cmd.CategoryID)
		if err != nil {
			return 0, CategoryRoutingResponse{}, AuditRecord{}, MapDBError(err)
		}
		if existing.RetiredAt.Valid {
			return 0, CategoryRoutingResponse{}, AuditRecord{}, fmt.Errorf("%w: category is retired", ErrEntityRetired)
		}

		var (
			stationNull uuid.NullUUID
			stationName *string
		)
		if cmd.PreparationStationID != nil {
			if stationErr != nil {
				return 0, CategoryRoutingResponse{}, AuditRecord{}, MapDBError(stationErr)
			}
			if station.RetiredAt.Valid {
				return 0, CategoryRoutingResponse{}, AuditRecord{}, fmt.Errorf("%w: station is retired", ErrEntityRetired)
			}
			stationNull = uuid.NullUUID{UUID: station.ID, Valid: true}
			name := station.Name
			stationName = &name
		}

		updated, err := q.UpdateMenuCategoryRouting(ctx, sqlc.UpdateMenuCategoryRoutingParams{
			ID:                   cmd.CategoryID,
			PreparationStationID: stationNull,
			SkipKitchenTicket:    cmd.SkipKitchenTicket,
			PrintLabel:           cmd.PrintLabel,
		})
		if err != nil {
			return 0, CategoryRoutingResponse{}, AuditRecord{}, MapDBError(err)
		}

		afterStationID := nullUUIDPtr(updated.PreparationStationID)
		res := CategoryRoutingResponse{
			CategoryID:           updated.ID,
			PreparationStationID: afterStationID,
			StationName:          stationName,
			SkipKitchenTicket:    updated.SkipKitchenTicket,
			PrintLabel:           updated.PrintLabel,
		}
		audit := AuditRecord{
			EventType: EventCategoryRoutingChanged,
			Details: categoryRoutingChangedAudit{
				CategoryID: updated.ID,
				Before: categoryRoutingValues{
					PreparationStationID: nullUUIDPtr(existing.PreparationStationID),
					SkipKitchenTicket:    existing.SkipKitchenTicket,
					PrintLabel:           existing.PrintLabel,
				},
				After: categoryRoutingValues{
					PreparationStationID: afterStationID,
					SkipKitchenTicket:    updated.SkipKitchenTicket,
					PrintLabel:           updated.PrintLabel,
				},
			},
		}
		return http.StatusOK, res, audit, nil
	})
}
