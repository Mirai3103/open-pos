package checkledger

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestOnlyTheLedgerWritesCheckMoney keeps ADR-093: no other package calls the
// queries that write a live Check's money, and the ledger imports no slice.
func TestOnlyTheLedgerWritesCheckMoney(t *testing.T) {
	writes := regexp.MustCompile(`\.(SettleCheck|SetCheckCharge|ReopenCheckAfterPaymentVoid|` +
		`InsertChargeAdjustment|InsertDiscountRelease|InsertCheckDiscount|` +
		`InsertCheckDiscountAllocations|DeleteCheckDiscounts|MoveCheckDiscounts|LockCheckDiscounts|` +
		`InsertCheckManualDiscount|DeleteCheckManualDiscounts|MoveCheckManualDiscounts|` +
		`UpsertLineManualDiscount|DeleteLineManualDiscount)\(`)
	imports := regexp.MustCompile(`"github\.com/Mirai3103/open-pos/apps/server/internal/([^"]+)"`)
	allowed := map[string]bool{"discount": true, "platform/database/sqlc": true}

	err := filepath.WalkDir("..", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") ||
			strings.HasSuffix(path, "_test.go") {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		switch dir := filepath.ToSlash(filepath.Dir(path)); dir {
		case "../checkledger":
			for _, match := range imports.FindAllStringSubmatch(string(raw), -1) {
				if !allowed[match[1]] {
					t.Errorf("%s imports %s: the ledger is a leaf", path, match[1])
				}
			}
		case "../platform/database/sqlc":
		default:
			for _, call := range writes.FindAllString(string(raw), -1) {
				t.Errorf("%s calls %s...): only internal/checkledger may", path, call)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
