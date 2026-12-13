package guestorder

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
	"github.com/google/uuid"
)

// ErrStaffTableNotFound is returned when a staff table QR request names a table
// ID that does not exist.
var ErrStaffTableNotFound = errors.New("table not found")

const guestTableRelativePrefix = "/guest/t/"

type rotateTableQRFingerprint struct {
	TableID uuid.UUID `json:"table_id"`
}

type tableQRRotatedAuditDetails struct {
	TableID   uuid.UUID `json:"table_id"`
	TableName string    `json:"table_name"`
	RotatedAt time.Time `json:"rotated_at"`
}

// QRAdminHandler handles staff Table QR token reads (with lazy provisioning)
// and Manager QR token rotation.
type QRAdminHandler struct {
	runner *Runner
}

// NewQRAdminHandler creates a QRAdminHandler backed by runner.
func NewQRAdminHandler(runner *Runner) *QRAdminHandler {
	return &QRAdminHandler{runner: runner}
}

// GetTableQR returns the stable QR token for tableID, lazily provisioning one
// if the table was created without a token row.
func (h *QRAdminHandler) GetTableQR(ctx context.Context, actor Actor, tableID uuid.UUID) (TableQRResponse, error) {
	row, err := ExecuteRead(ctx, h.runner, actor, CapSalesOperate,
		func(rc ReadContext) (sqlc.GetTableQRTokenRow, error) {
			r, err := rc.Queries.GetTableQRToken(ctx, tableID)
			if err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					return sqlc.GetTableQRTokenRow{}, ErrStaffTableNotFound
				}
				return sqlc.GetTableQRTokenRow{}, fmt.Errorf("get table qr token: %w", err)
			}
			return r, nil
		})
	if err != nil {
		return TableQRResponse{}, err
	}

	if row.Token.Valid {
		return toTableQRResponse(row.TableID, row.TableName, row.Token.String, row.RotatedAt.Time), nil
	}

	return h.provisionAndReadSingle(ctx, tableID)
}

// ListTableQRCodes returns QR tokens for all tables ordered by table name,
// lazily provisioning any table that does not yet have a token row.
func (h *QRAdminHandler) ListTableQRCodes(ctx context.Context, actor Actor) ([]TableQRResponse, error) {
	rows, err := ExecuteRead(ctx, h.runner, actor, CapSalesOperate,
		func(rc ReadContext) ([]sqlc.ListAllTableQRTokensRow, error) {
			list, err := rc.Queries.ListAllTableQRTokens(ctx)
			if err != nil {
				return nil, fmt.Errorf("list all table qr tokens: %w", err)
			}
			return list, nil
		})
	if err != nil {
		return nil, err
	}

	var missing []uuid.UUID
	for _, r := range rows {
		if !r.Token.Valid {
			missing = append(missing, r.TableID)
		}
	}
	if len(missing) > 0 {
		rows, err = h.provisionAndListAll(ctx, missing)
		if err != nil {
			return nil, err
		}
	}

	out := make([]TableQRResponse, 0, len(rows))
	for _, r := range rows {
		if !r.Token.Valid {
			continue
		}
		out = append(out, toTableQRResponse(r.TableID, r.TableName, r.Token.String, r.RotatedAt.Time))
	}
	return out, nil
}

// RotateTableQR atomically replaces tableID's QR token, immediately
// invalidating the old token, and writes table_qr.rotated in audit_events.
func (h *QRAdminHandler) RotateTableQR(
	ctx context.Context,
	actor Actor,
	tableID uuid.UUID,
	cmd RotateTableQRCommand,
) (int, TableQRResponse, error) {
	fp := rotateTableQRFingerprint{TableID: tableID}

	return ExecuteMutation(ctx, h.runner, actor, cmd.RequestID, CapTablesAdminister, OpRotateTableQR, fp,
		func(mc MutationContext) (int, TableQRResponse, AuditRecord, error) {
			var zero TableQRResponse

			tbl, err := mc.Queries.GetTableForUpdate(ctx, tableID)
			if err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					return 0, zero, AuditRecord{}, ErrStaffTableNotFound
				}
				return 0, zero, AuditRecord{}, fmt.Errorf("lock table for qr rotate: %w", err)
			}

			newToken, err := GenerateToken()
			if err != nil {
				return 0, zero, AuditRecord{}, err
			}

			upserted, err := mc.Queries.UpsertTableQRToken(ctx, sqlc.UpsertTableQRTokenParams{
				TableID:          tbl.ID,
				Token:            newToken,
				RotatedByStaffID: uuid.NullUUID{UUID: mc.Actor.StaffID, Valid: true},
			})
			if err != nil {
				return 0, zero, AuditRecord{}, fmt.Errorf("upsert table qr token: %w", err)
			}

			resp := toTableQRResponse(tbl.ID, tbl.Name, upserted.Token, upserted.RotatedAt)
			audit := AuditRecord{
				EventType: EventTableQRRotated,
				Details: tableQRRotatedAuditDetails{
					TableID:   tbl.ID,
					TableName: tbl.Name,
					RotatedAt: upserted.RotatedAt,
				},
			}
			return http.StatusOK, resp, audit, nil
		})
}

func (h *QRAdminHandler) provisionAndReadSingle(ctx context.Context, tableID uuid.UUID) (TableQRResponse, error) {
	tx, err := h.runner.DB().BeginTx(ctx, nil)
	if err != nil {
		return TableQRResponse{}, fmt.Errorf("begin qr provision tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	qtx := h.runner.Queries().WithTx(tx)
	tok, err := GenerateToken()
	if err != nil {
		return TableQRResponse{}, err
	}
	if _, err := qtx.EnsureTableQRToken(ctx, sqlc.EnsureTableQRTokenParams{
		TableID: tableID,
		Token:   tok,
	}); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return TableQRResponse{}, fmt.Errorf("ensure table qr token: %w", err)
	}

	row, err := qtx.GetTableQRToken(ctx, tableID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return TableQRResponse{}, ErrStaffTableNotFound
		}
		return TableQRResponse{}, fmt.Errorf("reload table qr token: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return TableQRResponse{}, fmt.Errorf("commit qr provision tx: %w", err)
	}
	return toTableQRResponse(row.TableID, row.TableName, row.Token.String, row.RotatedAt.Time), nil
}

func (h *QRAdminHandler) provisionAndListAll(
	ctx context.Context,
	missingTableIDs []uuid.UUID,
) ([]sqlc.ListAllTableQRTokensRow, error) {
	tx, err := h.runner.DB().BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin bulk qr provision tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	qtx := h.runner.Queries().WithTx(tx)
	for _, tableID := range missingTableIDs {
		tok, err := GenerateToken()
		if err != nil {
			return nil, err
		}
		if _, err := qtx.EnsureTableQRToken(ctx, sqlc.EnsureTableQRTokenParams{
			TableID: tableID,
			Token:   tok,
		}); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("ensure table qr token for %s: %w", tableID, err)
		}
	}

	rows, err := qtx.ListAllTableQRTokens(ctx)
	if err != nil {
		return nil, fmt.Errorf("reload all table qr tokens: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit bulk qr provision tx: %w", err)
	}
	return rows, nil
}

func toTableQRResponse(tableID uuid.UUID, tableName, token string, rotatedAt time.Time) TableQRResponse {
	return TableQRResponse{
		TableID:      tableID,
		TableName:    tableName,
		Token:        token,
		RelativePath: guestTableRelativePrefix + token,
		RotatedAt:    rotatedAt,
	}
}
