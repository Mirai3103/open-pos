package store

import (
	"context"
	"fmt"
	"time"

	"github.com/Mirai3103/open-pos/apps/server/internal/platform/command"
	"github.com/Mirai3103/open-pos/apps/server/internal/platform/database/sqlc"
)

// VietQRBeneficiary is the stored beneficiary with its bank's short name.
type VietQRBeneficiary struct {
	BankBIN       string `json:"bank_bin"`
	BankShortName string `json:"bank_short_name"`
	AccountNumber string `json:"account_number"`
	AccountName   string `json:"account_name"`
}

// ProfileResponse is the full Store Profile. VietQR is null when unconfigured.
type ProfileResponse struct {
	StoreName      string             `json:"store_name"`
	Address        string             `json:"address"`
	Hotline        string             `json:"hotline"`
	TransferPrefix string             `json:"transfer_prefix"`
	VietQR         *VietQRBeneficiary `json:"vietqr" extensions:"x-nullable"`
	WifiInfo       string             `json:"wifi_info"`
	ReceiptFooter  string             `json:"receipt_footer"`
	UpdatedAt      time.Time          `json:"updated_at"`
}

// PublicProfileResponse is what an unauthenticated client may read.
type PublicProfileResponse struct {
	StoreName string `json:"store_name"`
}

// profileFromRow is the stored profile in its normalized form.
func profileFromRow(row sqlc.StoreProfile) Profile {
	p := Profile{
		StoreName:      row.StoreName,
		Address:        row.Address,
		Hotline:        row.Hotline,
		TransferPrefix: row.TransferPrefix,
		WifiInfo:       row.WifiInfo,
		ReceiptFooter:  row.ReceiptFooter,
	}
	if row.VietqrBankBin.Valid {
		p.VietQR = &VietQRInput{
			BankBIN:       row.VietqrBankBin.String,
			AccountNumber: row.VietqrAccountNumber.String,
			AccountName:   row.VietqrAccountName.String,
		}
	}
	return p
}

// toResponse resolves the bank's short name. A BIN since removed from the
// embedded list reads with an empty short name rather than failing.
func toResponse(row sqlc.StoreProfile, banks BankList) ProfileResponse {
	p := profileFromRow(row)
	out := ProfileResponse{
		StoreName:      p.StoreName,
		Address:        p.Address,
		Hotline:        p.Hotline,
		TransferPrefix: p.TransferPrefix,
		WifiInfo:       p.WifiInfo,
		ReceiptFooter:  p.ReceiptFooter,
		UpdatedAt:      row.UpdatedAt,
	}
	if p.VietQR != nil {
		bank, _ := banks.Lookup(p.VietQR.BankBIN)
		out.VietQR = &VietQRBeneficiary{
			BankBIN:       p.VietQR.BankBIN,
			BankShortName: bank.ShortName,
			AccountNumber: p.VietQR.AccountNumber,
			AccountName:   p.VietQR.AccountName,
		}
	}
	return out
}

// GetProfileHandler reads the Store Profile for any authenticated staff member.
type GetProfileHandler struct {
	runner *command.Runner
	banks  BankList
}

// Handle returns the profile.
func (h *GetProfileHandler) Handle(ctx context.Context, actor command.Actor) (ProfileResponse, error) {
	return command.ExecuteRead(ctx, h.runner, actor, command.ReadSpec{},
		func(rc command.ReadContext) (ProfileResponse, error) {
			row, err := rc.Queries.GetStoreProfile(ctx)
			if err != nil {
				return ProfileResponse{}, fmt.Errorf("read store profile: %w", err)
			}
			return toResponse(row, h.banks), nil
		})
}
