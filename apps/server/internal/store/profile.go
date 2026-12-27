package store

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// VietQRInput is a VietQR Beneficiary as sent and as stored.
type VietQRInput struct {
	BankBIN       string `json:"bank_bin"`
	AccountNumber string `json:"account_number"`
	AccountName   string `json:"account_name"`
}

// UpdateProfileCommand replaces the whole Store Profile. A nil VietQR removes
// the beneficiary.
type UpdateProfileCommand struct {
	RequestID      uuid.UUID    `json:"request_id"`
	StoreName      string       `json:"store_name"`
	Address        string       `json:"address"`
	Hotline        string       `json:"hotline"`
	TransferPrefix string       `json:"transfer_prefix"`
	VietQR         *VietQRInput `json:"vietqr" extensions:"x-nullable"`
	WifiInfo       string       `json:"wifi_info"`
	ReceiptFooter  string       `json:"receipt_footer"`
}

// Profile is a normalized Store Profile: the idempotency fingerprint, the
// audit before/after, and what is written.
type Profile struct {
	StoreName      string       `json:"store_name"`
	Address        string       `json:"address"`
	Hotline        string       `json:"hotline"`
	TransferPrefix string       `json:"transfer_prefix"`
	VietQR         *VietQRInput `json:"vietqr" extensions:"x-nullable"`
	WifiInfo       string       `json:"wifi_info"`
	ReceiptFooter  string       `json:"receipt_footer"`
}

var (
	hotlinePattern       = regexp.MustCompile(`^[0-9 .+-]{0,20}$`)
	prefixPattern        = regexp.MustCompile(`^[A-Z]{2,5}$`)
	accountNumberPattern = regexp.MustCompile(`^[0-9A-Z]{6,19}$`)
	accountNamePattern   = regexp.MustCompile(`^[A-Z ]{2,50}$`)
	diacritics           = transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
)

// FoldAccountName turns a holder's name into the form banks show: no
// diacritics, đ as D, uppercase, single spaces.
func FoldAccountName(s string) string {
	s = strings.NewReplacer("đ", "d", "Đ", "D").Replace(s)
	if folded, _, err := transform.String(diacritics, s); err == nil {
		s = folded
	}
	return strings.Join(strings.Fields(strings.ToUpper(s)), " ")
}

// NormalizeProfile trims every field, uppercases the prefix, removes spaces
// from the account number and folds the holder's name.
func NormalizeProfile(cmd UpdateProfileCommand) Profile {
	footer := strings.ReplaceAll(cmd.ReceiptFooter, "\r\n", "\n")
	footer = strings.ReplaceAll(footer, "\r", "\n")
	p := Profile{
		StoreName:      strings.TrimSpace(cmd.StoreName),
		Address:        strings.TrimSpace(cmd.Address),
		Hotline:        strings.TrimSpace(cmd.Hotline),
		TransferPrefix: strings.ToUpper(strings.TrimSpace(cmd.TransferPrefix)),
		WifiInfo:       strings.TrimSpace(cmd.WifiInfo),
		ReceiptFooter:  strings.TrimSpace(footer),
	}
	if cmd.VietQR != nil {
		p.VietQR = &VietQRInput{
			BankBIN:       strings.TrimSpace(cmd.VietQR.BankBIN),
			AccountNumber: strings.ToUpper(strings.Join(strings.Fields(cmd.VietQR.AccountNumber), "")),
			AccountName:   FoldAccountName(cmd.VietQR.AccountName),
		}
	}
	return p
}

// ValidateProfile checks a normalized profile field by field (spec §3.1).
func ValidateProfile(p Profile, banks BankList) error {
	if n := utf8.RuneCountInString(p.StoreName); n < 1 || n > 80 {
		return ErrStoreNameInvalid
	}
	if utf8.RuneCountInString(p.Address) > 200 {
		return ErrAddressInvalid
	}
	if !hotlinePattern.MatchString(p.Hotline) {
		return ErrHotlineInvalid
	}
	if !prefixPattern.MatchString(p.TransferPrefix) {
		return ErrTransferPrefixInvalid
	}
	if utf8.RuneCountInString(p.WifiInfo) > 120 || strings.ContainsAny(p.WifiInfo, "\r\n") {
		return ErrWifiInfoInvalid
	}
	if utf8.RuneCountInString(p.ReceiptFooter) > 200 || strings.Count(p.ReceiptFooter, "\n") > 2 {
		return ErrReceiptFooterInvalid
	}
	if p.VietQR == nil {
		return nil
	}
	if _, ok := banks.Lookup(p.VietQR.BankBIN); !ok {
		return fmt.Errorf("%w: %q", ErrBankUnknown, p.VietQR.BankBIN)
	}
	if !accountNumberPattern.MatchString(p.VietQR.AccountNumber) {
		return ErrAccountNumberInvalid
	}
	if !accountNamePattern.MatchString(p.VietQR.AccountName) {
		return ErrAccountNameInvalid
	}
	return nil
}

// IdempotencyKey is the request id the command pipeline keys on; it makes each
// JSON command DTO an httpx.CommandBody.
func (b UpdateProfileCommand) IdempotencyKey() uuid.UUID { return b.RequestID }
