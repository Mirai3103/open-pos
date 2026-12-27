package store

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"reflect"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
)

// UpdateProfileHandler replaces the Store Profile.
type UpdateProfileHandler struct {
	runner *command.Runner
	banks  BankList
}

// Handle normalizes and validates, then writes the profile and one
// STORE_PROFILE_UPDATED event. An unchanged profile writes nothing.
func (h *UpdateProfileHandler) Handle(ctx context.Context, actor command.Actor, cmd UpdateProfileCommand,
) (int, ProfileResponse, error) {
	p := NormalizeProfile(cmd)
	if err := ValidateProfile(p, h.banks); err != nil {
		return 0, ProfileResponse{}, err
	}
	spec := command.MutationSpec{
		RequestID:   cmd.RequestID,
		Operation:   OpUpdateProfile,
		Fingerprint: p,
		Required:    []string{CapAdminister},
	}
	return command.ExecuteMutation(ctx, h.runner, actor, spec,
		func(mc command.MutationContext) (int, ProfileResponse, command.AuditRecord, error) {
			row, err := mc.Queries.LockStoreProfile(ctx)
			if err != nil {
				return 0, ProfileResponse{}, command.AuditRecord{}, fmt.Errorf("lock store profile: %w", err)
			}
			before := profileFromRow(row)
			if reflect.DeepEqual(before, p) {
				return http.StatusOK, toResponse(row, h.banks), command.AuditRecord{}, nil
			}
			updated, err := mc.Queries.UpdateStoreProfile(ctx, updateParams(p, mc.Actor))
			if err != nil {
				return 0, ProfileResponse{}, command.AuditRecord{}, fmt.Errorf("update store profile: %w", err)
			}
			return http.StatusOK, toResponse(updated, h.banks), command.AuditRecord{
				EventType: EventProfileUpdated,
				Details:   map[string]any{"before": before, "after": p},
			}, nil
		})
}

func updateParams(p Profile, actor command.Actor) sqlc.UpdateStoreProfileParams {
	params := sqlc.UpdateStoreProfileParams{
		StoreName:      p.StoreName,
		Address:        p.Address,
		Hotline:        p.Hotline,
		TransferPrefix: p.TransferPrefix,
		WifiInfo:       p.WifiInfo,
		ReceiptFooter:  p.ReceiptFooter,
		ActorID:        actor.StaffID,
	}
	if p.VietQR != nil {
		params.VietqrBankBin = sql.NullString{String: p.VietQR.BankBIN, Valid: true}
		params.VietqrAccountNumber = sql.NullString{String: p.VietQR.AccountNumber, Valid: true}
		params.VietqrAccountName = sql.NullString{String: p.VietQR.AccountName, Valid: true}
	}
	return params
}
