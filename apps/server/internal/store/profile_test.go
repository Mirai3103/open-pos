package store

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validProfile() Profile {
	return Profile{
		StoreName:      "The MAY Coffee",
		Address:        "12 Lý Tự Trọng, Q.1",
		Hotline:        "0987 654 321",
		TransferPrefix: "MAY",
		VietQR: &VietQRInput{
			BankBIN: "970422", AccountNumber: "0987654321", AccountName: "NGUYEN THU NGAN",
		},
	}
}

func TestFoldAccountName(t *testing.T) {
	cases := map[string]string{
		"Nguyễn Thu Ngân":   "NGUYEN THU NGAN",
		"  đỗ   văn  đạt ":  "DO VAN DAT",
		"ĐẶNG THỊ HỒNG ÁNH": "DANG THI HONG ANH",
		"Trần Quốc Tuấn":    "TRAN QUOC TUAN",
		"already UPPER":     "ALREADY UPPER",
	}
	for in, want := range cases {
		assert.Equal(t, want, FoldAccountName(in), in)
	}
}

func TestNormalizeProfile(t *testing.T) {
	got := NormalizeProfile(UpdateProfileCommand{
		StoreName:      "  Quán Mây  ",
		Address:        " 12 Lý Tự Trọng ",
		Hotline:        " 0987 654 321 ",
		TransferPrefix: " may ",
		VietQR: &VietQRInput{
			BankBIN: " 970422 ", AccountNumber: "0987 654 321", AccountName: "Nguyễn Thu Ngân",
		},
	})
	assert.Equal(t, Profile{
		StoreName:      "Quán Mây",
		Address:        "12 Lý Tự Trọng",
		Hotline:        "0987 654 321",
		TransferPrefix: "MAY",
		VietQR: &VietQRInput{
			BankBIN: "970422", AccountNumber: "0987654321", AccountName: "NGUYEN THU NGAN",
		},
	}, got)

	assert.Nil(t, NormalizeProfile(UpdateProfileCommand{StoreName: "x"}).VietQR)
}

func TestNormalizeProfileReceiptFields(t *testing.T) {
	got := NormalizeProfile(UpdateProfileCommand{
		StoreName:      "Quán Mây",
		TransferPrefix: "MAY",
		WifiInfo:       "  The MAY · MK: 12345678  ",
		ReceiptFooter:  "  Cảm ơn quý khách!\r\nHẹn gặp lại\r\n  ",
	})
	assert.Equal(t, "The MAY · MK: 12345678", got.WifiInfo)
	assert.Equal(t, "Cảm ơn quý khách!\nHẹn gặp lại", got.ReceiptFooter)
}

func TestValidateProfile(t *testing.T) {
	banks := MustLoadBanks()
	require.NoError(t, ValidateProfile(validProfile(), banks))

	noQR := validProfile()
	noQR.VietQR = nil
	require.NoError(t, ValidateProfile(noQR, banks))

	cases := []struct {
		name   string
		mutate func(*Profile)
		want   error
	}{
		{"empty name", func(p *Profile) { p.StoreName = "" }, ErrStoreNameInvalid},
		{"long name", func(p *Profile) { p.StoreName = strings.Repeat("á", 81) }, ErrStoreNameInvalid},
		{"long address", func(p *Profile) { p.Address = strings.Repeat("a", 201) }, ErrAddressInvalid},
		{"letters in hotline", func(p *Profile) { p.Hotline = "call me" }, ErrHotlineInvalid},
		{"long hotline", func(p *Profile) { p.Hotline = strings.Repeat("1", 21) }, ErrHotlineInvalid},
		{"one-letter prefix", func(p *Profile) { p.TransferPrefix = "M" }, ErrTransferPrefixInvalid},
		{"digit in prefix", func(p *Profile) { p.TransferPrefix = "MA1" }, ErrTransferPrefixInvalid},
		{"unknown bank", func(p *Profile) { p.VietQR.BankBIN = "000000" }, ErrBankUnknown},
		{"short account", func(p *Profile) { p.VietQR.AccountNumber = "12345" }, ErrAccountNumberInvalid},
		{"symbol in account", func(p *Profile) { p.VietQR.AccountNumber = "1234-5678" }, ErrAccountNumberInvalid},
		{"digit in holder", func(p *Profile) { p.VietQR.AccountName = "NGAN 2" }, ErrAccountNameInvalid},
		{"empty holder", func(p *Profile) { p.VietQR.AccountName = "" }, ErrAccountNameInvalid},
		{"valid receipt fields", func(p *Profile) {
			p.WifiInfo = strings.Repeat("á", 120)
			p.ReceiptFooter = "Dòng 1\nDòng 2\nDòng 3"
		}, nil},
		{"long wifi info", func(p *Profile) { p.WifiInfo = strings.Repeat("á", 121) }, ErrWifiInfoInvalid},
		{"multiline wifi info", func(p *Profile) { p.WifiInfo = "SSID\nPASS" }, ErrWifiInfoInvalid},
		{"long receipt footer", func(p *Profile) { p.ReceiptFooter = strings.Repeat("a", 201) }, ErrReceiptFooterInvalid},
		{"too many footer lines", func(p *Profile) { p.ReceiptFooter = "1\n2\n3\n4" }, ErrReceiptFooterInvalid},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := validProfile()
			tc.mutate(&p)
			if tc.want == nil {
				require.NoError(t, ValidateProfile(p, banks))
				return
			}
			assert.ErrorIs(t, ValidateProfile(p, banks), tc.want)
		})
	}
}
