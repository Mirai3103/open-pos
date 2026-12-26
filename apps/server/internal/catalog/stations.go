package catalog

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/features"
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/google/uuid"
)

type createStationFingerprint struct {
	Name         string `json:"name"`
	DisplayOrder int32  `json:"display_order"`
}

type stationCreatedAudit struct {
	StationID    uuid.UUID `json:"station_id"`
	Name         string    `json:"name"`
	DisplayOrder int32     `json:"display_order"`
}

type updateStationFingerprint struct {
	StationID    uuid.UUID `json:"station_id"`
	Name         string    `json:"name"`
	DisplayOrder int32     `json:"display_order"`
}

type stationValues struct {
	Name         string `json:"name"`
	DisplayOrder int32  `json:"display_order"`
}

type stationUpdatedAudit struct {
	StationID uuid.UUID     `json:"station_id"`
	Before    stationValues `json:"before"`
	After     stationValues `json:"after"`
}

type retireStationFingerprint struct {
	StationID uuid.UUID `json:"station_id"`
	Reason    string    `json:"reason"`
	Note      string    `json:"note,omitempty"`
}

type stationRetiredAudit struct {
	StationID          uuid.UUID   `json:"station_id"`
	Name               string      `json:"name"`
	Reason             string      `json:"reason"`
	Note               string      `json:"note,omitempty"`
	ClearedCategoryIDs []uuid.UUID `json:"cleared_category_ids"`
}

func stationResponse(row sqlc.PreparationStation) StationResponse {
	retiredAt, reason, note := retirementDetails(row.RetiredAt, row.RetirementReason, row.RetirementNote)
	if retiredAt != nil {
		t := retiredAt.UTC()
		retiredAt = &t
	}
	return StationResponse{
		ID:               row.ID,
		Name:             row.Name,
		DisplayOrder:     row.DisplayOrder,
		Retired:          row.RetiredAt.Valid,
		RetiredAt:        retiredAt,
		RetirementReason: reason,
		RetirementNote:   note,
	}
}

func requirePreparationStationsEnabled(ctx context.Context, q *sqlc.Queries) error {
	enabled, err := features.Enabled(ctx, q, FeaturePreparationStations)
	if err != nil {
		return err
	}
	if !enabled {
		return features.ErrFeatureDisabled
	}
	return nil
}

// ListStationsHandler lists active or all preparation stations.
type ListStationsHandler struct {
	runner *Runner
}

// NewListStationsHandler creates a ListStationsHandler.
func NewListStationsHandler(runner *Runner) *ListStationsHandler {
	return &ListStationsHandler{runner: runner}
}

// Handle returns preparation stations ordered by display_order, name, and id.
func (h *ListStationsHandler) Handle(ctx context.Context, actor Actor, includeRetired bool) (StationsListResponse, error) {
	return ExecuteRead(ctx, h.runner, actor, "", func(q *sqlc.Queries) (StationsListResponse, error) {
		var (
			rows []sqlc.PreparationStation
			err  error
		)
		if includeRetired {
			rows, err = q.ListPreparationStations(ctx)
		} else {
			rows, err = q.ListActivePreparationStations(ctx)
		}
		if err != nil {
			return StationsListResponse{}, err
		}

		stations := make([]StationResponse, 0, len(rows))
		for _, row := range rows {
			stations = append(stations, stationResponse(row))
		}
		return StationsListResponse{Stations: stations}, nil
	})
}

// CreateStationHandler creates a preparation station when preparation_stations is enabled.
type CreateStationHandler struct {
	runner *Runner
}

// NewCreateStationHandler creates a CreateStationHandler.
func NewCreateStationHandler(runner *Runner) *CreateStationHandler {
	return &CreateStationHandler{runner: runner}
}

// Handle creates a new preparation station.
func (h *CreateStationHandler) Handle(ctx context.Context, actor Actor, cmd CreateStationCommand) (int, StationResponse, error) {
	name, nameErr := ValidateStationName(cmd.Name)
	if err := errors.Join(nameErr, ValidateDisplayOrder(cmd.DisplayOrder)); err != nil {
		return 0, StationResponse{}, fmt.Errorf("%w: %s", response.ErrInvalid, err.Error())
	}

	spec := MutationSpec{
		RequestID: cmd.RequestID,
		Operation: OpStationCreate,
		Fingerprint: createStationFingerprint{
			Name:         name,
			DisplayOrder: cmd.DisplayOrder,
		},
		Required: []string{CapAdministerStructure},
	}

	return ExecuteMutation(ctx, h.runner, actor, spec, func(q *sqlc.Queries) (int, StationResponse, AuditRecord, error) {
		if err := requirePreparationStationsEnabled(ctx, q); err != nil {
			return 0, StationResponse{}, AuditRecord{}, err
		}

		station, err := q.CreatePreparationStation(ctx, sqlc.CreatePreparationStationParams{
			Name:         name,
			DisplayOrder: cmd.DisplayOrder,
		})
		if err != nil {
			return 0, StationResponse{}, AuditRecord{}, MapDBError(err)
		}

		res := stationResponse(station)
		audit := AuditRecord{
			EventType: EventStationCreated,
			Details: stationCreatedAudit{
				StationID:    station.ID,
				Name:         station.Name,
				DisplayOrder: station.DisplayOrder,
			},
		}
		return http.StatusCreated, res, audit, nil
	})
}

// UpdateStationHandler updates a preparation station's name and display order.
type UpdateStationHandler struct {
	runner *Runner
}

// NewUpdateStationHandler creates an UpdateStationHandler.
func NewUpdateStationHandler(runner *Runner) *UpdateStationHandler {
	return &UpdateStationHandler{runner: runner}
}

// Handle updates an active preparation station.
func (h *UpdateStationHandler) Handle(ctx context.Context, actor Actor, cmd UpdateStationCommand) (int, StationResponse, error) {
	name, nameErr := ValidateStationName(cmd.Name)
	if err := errors.Join(nameErr, ValidateDisplayOrder(cmd.DisplayOrder)); err != nil {
		return 0, StationResponse{}, fmt.Errorf("%w: %s", response.ErrInvalid, err.Error())
	}

	spec := MutationSpec{
		RequestID: cmd.RequestID,
		Operation: OpStationUpdate,
		Fingerprint: updateStationFingerprint{
			StationID:    cmd.StationID,
			Name:         name,
			DisplayOrder: cmd.DisplayOrder,
		},
		Required: []string{CapAdministerStructure},
	}

	return ExecuteMutation(ctx, h.runner, actor, spec, func(q *sqlc.Queries) (int, StationResponse, AuditRecord, error) {
		if err := requirePreparationStationsEnabled(ctx, q); err != nil {
			return 0, StationResponse{}, AuditRecord{}, err
		}

		existing, err := q.GetPreparationStationForUpdate(ctx, cmd.StationID)
		if err != nil {
			return 0, StationResponse{}, AuditRecord{}, MapDBError(err)
		}
		if existing.RetiredAt.Valid {
			return 0, StationResponse{}, AuditRecord{}, fmt.Errorf("%w: station is retired", ErrEntityRetired)
		}

		updated, err := q.UpdatePreparationStation(ctx, sqlc.UpdatePreparationStationParams{
			ID:           cmd.StationID,
			Name:         name,
			DisplayOrder: cmd.DisplayOrder,
		})
		if err != nil {
			return 0, StationResponse{}, AuditRecord{}, MapDBError(err)
		}

		res := stationResponse(updated)
		audit := AuditRecord{
			EventType: EventStationUpdated,
			Details: stationUpdatedAudit{
				StationID: updated.ID,
				Before: stationValues{
					Name:         existing.Name,
					DisplayOrder: existing.DisplayOrder,
				},
				After: stationValues{
					Name:         updated.Name,
					DisplayOrder: updated.DisplayOrder,
				},
			},
		}
		return http.StatusOK, res, audit, nil
	})
}

// RetireStationHandler permanently retires a preparation station and clears any
// menu category assignments pointing to it.
type RetireStationHandler struct {
	runner *Runner
}

// NewRetireStationHandler creates a RetireStationHandler.
func NewRetireStationHandler(runner *Runner) *RetireStationHandler {
	return &RetireStationHandler{runner: runner}
}

// Handle permanently retires an active preparation station.
func (h *RetireStationHandler) Handle(ctx context.Context, actor Actor, cmd RetireStationCommand) (int, StationResponse, error) {
	trimmedNote, valErr := validateRetirementInput(cmd.Reason, cmd.Note)
	if valErr != nil {
		return 0, StationResponse{}, valErr
	}

	spec := MutationSpec{
		RequestID: cmd.RequestID,
		Operation: OpStationRetire,
		Fingerprint: retireStationFingerprint{
			StationID: cmd.StationID,
			Reason:    cmd.Reason,
			Note:      trimmedNote,
		},
		Required: []string{CapAdministerStructure},
	}

	return ExecuteMutation(ctx, h.runner, actor, spec, func(q *sqlc.Queries) (int, StationResponse, AuditRecord, error) {
		if err := requirePreparationStationsEnabled(ctx, q); err != nil {
			return 0, StationResponse{}, AuditRecord{}, err
		}

		existing, err := q.GetPreparationStationForUpdate(ctx, cmd.StationID)
		if err != nil {
			return 0, StationResponse{}, AuditRecord{}, MapDBError(err)
		}
		if existing.RetiredAt.Valid {
			return 0, StationResponse{}, AuditRecord{}, fmt.Errorf("%w: station is retired", ErrEntityRetired)
		}

		var noteNull sql.NullString
		if trimmedNote != "" {
			noteNull = sql.NullString{String: trimmedNote, Valid: true}
		}

		retired, err := q.RetirePreparationStation(ctx, sqlc.RetirePreparationStationParams{
			ID:               cmd.StationID,
			RetirementReason: sql.NullString{String: cmd.Reason, Valid: true},
			RetirementNote:   noteNull,
		})
		if err != nil {
			return 0, StationResponse{}, AuditRecord{}, MapDBError(err)
		}

		clearedIDs, err := q.ClearCategoryStationByStationID(ctx, uuid.NullUUID{UUID: cmd.StationID, Valid: true})
		if err != nil {
			return 0, StationResponse{}, AuditRecord{}, MapDBError(err)
		}
		sortUUIDs(clearedIDs)

		res := stationResponse(retired)
		audit := AuditRecord{
			EventType: EventStationRetired,
			Details: stationRetiredAudit{
				StationID:          retired.ID,
				Name:               retired.Name,
				Reason:             cmd.Reason,
				Note:               trimmedNote,
				ClearedCategoryIDs: nonNil(clearedIDs),
			},
		}
		return http.StatusOK, res, audit, nil
	})
}
