package staff

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/auth"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

// The reset below is for the person at the host PC (ADR-085). It is reachable
// only through a command of the server program, never over HTTP, so it has no
// acting Staff Identity.

// ErrNotEnabledManager is returned for any target that is not an enabled Manager.
var ErrNotEnabledManager = errors.New("nhân viên này không phải Quản lý đang hoạt động")

// ManagerRef identifies an enabled Manager in the launcher's picker.
type ManagerRef struct {
	ID          uuid.UUID `json:"id"`
	DisplayName string    `json:"display_name"`
	LoginCode   string    `json:"login_code"`
}

type launcherPINResetDetails struct {
	StaffIdentityID uuid.UUID `json:"staff_identity_id"`
	Source          string    `json:"source"`
}

// ListManagers returns the enabled Managers ordered by display name.
func ListManagers(ctx context.Context, db *sql.DB) ([]ManagerRef, error) {
	rows, err := sqlc.New(db).ListEnabledManagers(ctx)
	if err != nil {
		return nil, fmt.Errorf("list managers: %w", err)
	}
	managers := make([]ManagerRef, 0, len(rows))
	for _, row := range rows {
		managers = append(managers, ManagerRef{ID: row.ID, DisplayName: row.DisplayName, LoginCode: row.LoginCode})
	}
	return managers, nil
}

// ResetManagerPIN stores a new PIN for an enabled Manager, signs them out
// everywhere and records the change, all in one transaction.
func ResetManagerPIN(ctx context.Context, db *sql.DB, staffID uuid.UUID, pin string) error {
	pinHash, err := auth.HashPin(pin)
	if err != nil {
		return err
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin PIN reset: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	q := sqlc.New(db).WithTx(tx)

	target, err := q.GetStaffByIDForUpdate(ctx, staffID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotEnabledManager
	}
	if err != nil {
		return fmt.Errorf("get target: %w", err)
	}
	roles, err := q.GetStaffRolesForUpdate(ctx, staffID)
	if err != nil {
		return fmt.Errorf("get target roles: %w", err)
	}
	if !target.Enabled || !slices.Contains(roles, auth.RoleManager) {
		return ErrNotEnabledManager
	}

	if err := q.UpdateStaffPin(ctx, sqlc.UpdateStaffPinParams{ID: staffID, PinHash: pinHash}); err != nil {
		return fmt.Errorf("update pin: %w", err)
	}
	if err := q.RevokeAllStaffSessions(ctx, staffID); err != nil {
		return fmt.Errorf("revoke sessions: %w", err)
	}
	details, err := json.Marshal(launcherPINResetDetails{StaffIdentityID: staffID, Source: "launcher"})
	if err != nil {
		return fmt.Errorf("encode audit details: %w", err)
	}
	if _, err := q.InsertAuditEvent(ctx, sqlc.InsertAuditEventParams{
		EventType: EventPinReset, Details: details, OccurredAt: time.Now(),
	}); err != nil {
		return fmt.Errorf("record PIN reset: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit PIN reset: %w", err)
	}
	return nil
}
