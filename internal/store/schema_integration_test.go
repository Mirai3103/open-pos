//go:build integration

package store_test

import (
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var referencePattern = regexp.MustCompile(`^MAY[0-9A-HJKMNP-TV-Z]{6}$`)

func TestStoreProfileSchema(t *testing.T) {
	t.Run("the seeded row exists", func(t *testing.T) {
		var name, prefix string
		require.NoError(t, storeTestDB.QueryRow(
			`SELECT store_name, transfer_prefix FROM store_profile WHERE id = 1`).Scan(&name, &prefix))
		assert.Equal(t, "The MAY Coffee", name)
		assert.Equal(t, "MAY", prefix)
	})

	t.Run("a second row is rejected", func(t *testing.T) {
		_, err := storeTestDB.Exec(
			`INSERT INTO store_profile (id, store_name, transfer_prefix) VALUES (2, 'X', 'XX')`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "store_profile_single_row")
	})

	t.Run("a half-configured VietQR is rejected", func(t *testing.T) {
		_, err := storeTestDB.Exec(`UPDATE store_profile SET vietqr_bank_bin = '970422' WHERE id = 1`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "store_profile_vietqr_complete")
	})

	t.Run("a lowercase prefix is rejected", func(t *testing.T) {
		_, err := storeTestDB.Exec(`UPDATE store_profile SET transfer_prefix = 'may' WHERE id = 1`)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "store_profile_prefix_valid")
	})

	t.Run("the generator uses the prefix and the Crockford alphabet", func(t *testing.T) {
		seen := map[string]bool{}
		for range 50 {
			var ref string
			require.NoError(t, storeTestDB.QueryRow(`SELECT generate_transfer_reference()`).Scan(&ref))
			assert.Regexp(t, referencePattern, ref)
			seen[ref] = true
		}
		assert.Greater(t, len(seen), 45, "50 draws should be almost all distinct")
	})
}
