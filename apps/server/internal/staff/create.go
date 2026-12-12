package staff

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/Mirai3103/open-pos/apps/server/internal/response"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

// CreateHandler creates a staff identity with its roles.
type CreateHandler struct {
	runner *command.Runner
}

// createFingerprint is the normalized business input of staff.create. It never
// carries pin or manager_pin.
type createFingerprint struct {
	DisplayName string   `json:"display_name"`
	LoginCode   string   `json:"login_code"`
	Roles       []string `json:"roles"`
	Enabled     bool     `json:"enabled"`
}

// Handle creates the identity after re-verifying the acting Manager inside the
// transaction. It returns 201 and the new staff member, and writes one
// STAFF_CREATED event.
func (h *CreateHandler) Handle(ctx context.Context, actor command.Actor, req CreateStaffRequest) (int, StaffDetailResponse, error) {
	displayName := strings.TrimSpace(req.DisplayName)
	loginCode := strings.ToUpper(strings.TrimSpace(req.LoginCode))
	if displayName == "" || loginCode == "" {
		return 0, StaffDetailResponse{}, fmt.Errorf("%w: tên và mã đăng nhập không được để trống", response.ErrInvalid)
	}
	roles := sortedRoles(req.Roles)

	return command.ExecuteMutation(ctx, h.runner, actor, command.MutationSpec{
		RequestID: req.RequestID,
		Operation: OpCreate,
		Fingerprint: createFingerprint{
			DisplayName: displayName, LoginCode: loginCode, Roles: roles, Enabled: req.Enabled,
		},
		Required: []string{CapAdminister},
		Gate:     managerPINGate(req.ManagerPin),
	}, func(mc command.MutationContext) (int, StaffDetailResponse, command.AuditRecord, error) {
		pinHash, err := auth.HashPin(req.Pin)
		if err != nil {
			return 0, StaffDetailResponse{}, command.AuditRecord{},
				fmt.Errorf("%w: %s", response.ErrInvalid, err.Error())
		}

		created, err := mc.Queries.CreateStaffIdentity(ctx, sqlc.CreateStaffIdentityParams{
			DisplayName: displayName,
			Btrim:       loginCode,
			PinHash:     pinHash,
			Enabled:     req.Enabled,
		})
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return 0, StaffDetailResponse{}, command.AuditRecord{},
					fmt.Errorf("%w: mã đăng nhập đã được sử dụng", response.ErrConflict)
			}
			return 0, StaffDetailResponse{}, command.AuditRecord{}, fmt.Errorf("insert staff: %w", err)
		}
		for _, role := range roles {
			if err := mc.Queries.AddStaffRole(ctx, sqlc.AddStaffRoleParams{
				StaffIdentityID: created.ID,
				Role:            role,
			}); err != nil {
				return 0, StaffDetailResponse{}, command.AuditRecord{}, fmt.Errorf("add role: %w", err)
			}
		}

		return http.StatusCreated, StaffDetailResponse{
			ID:          created.ID,
			DisplayName: created.DisplayName,
			LoginCode:   created.LoginCode,
			Enabled:     created.Enabled,
			Roles:       roles,
			CreatedAt:   created.CreatedAt,
		}, command.AuditRecord{
			EventType: EventCreated,
			Details: createdDetails{
				StaffIdentityID: created.ID,
				DisplayName:     created.DisplayName,
				LoginCode:       created.LoginCode,
				Roles:           roles,
				Enabled:         created.Enabled,
			},
		}, nil
	})
}

type createdDetails struct {
	StaffIdentityID uuid.UUID `json:"staff_identity_id"`
	DisplayName     string    `json:"display_name"`
	LoginCode       string    `json:"login_code"`
	Roles           []string  `json:"roles"`
	Enabled         bool      `json:"enabled"`
}
