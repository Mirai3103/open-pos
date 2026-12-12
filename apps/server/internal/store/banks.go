package store

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
)

//go:embed banks.json
var banksJSON []byte

var binPattern = regexp.MustCompile(`^[0-9]{6}$`)

// Bank is one VietQR participant, identified by its NAPAS BIN.
type Bank struct {
	BIN       string `json:"bin"`
	Code      string `json:"code"`
	ShortName string `json:"short_name"`
	Name      string `json:"name"`
}

// BankList is the embedded bank list, in file order (sorted by short name).
type BankList struct {
	banks []Bank
	byBIN map[string]Bank
}

// LoadBanks parses the embedded list and rejects a malformed or repeated BIN.
func LoadBanks() (BankList, error) {
	var banks []Bank
	if err := json.Unmarshal(banksJSON, &banks); err != nil {
		return BankList{}, fmt.Errorf("parse banks.json: %w", err)
	}
	byBIN := make(map[string]Bank, len(banks))
	for _, b := range banks {
		if !binPattern.MatchString(b.BIN) {
			return BankList{}, fmt.Errorf("banks.json: invalid BIN %q", b.BIN)
		}
		if _, dup := byBIN[b.BIN]; dup {
			return BankList{}, fmt.Errorf("banks.json: BIN %s listed twice", b.BIN)
		}
		byBIN[b.BIN] = b
	}
	return BankList{banks: banks, byBIN: byBIN}, nil
}

// MustLoadBanks is LoadBanks for wiring: the file is embedded, so a failure is
// a build defect.
func MustLoadBanks() BankList {
	banks, err := LoadBanks()
	if err != nil {
		panic(err)
	}
	return banks
}

// All returns a copy of every bank.
func (l BankList) All() []Bank {
	out := make([]Bank, len(l.banks))
	copy(out, l.banks)
	return out
}

// Lookup finds a bank by BIN.
func (l BankList) Lookup(bin string) (Bank, bool) {
	b, ok := l.byBIN[bin]
	return b, ok
}
