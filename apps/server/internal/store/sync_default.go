package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// SyncDefaultProfile applies the build-time brand store name and transfer prefix
// to the singleton store_profile row ONLY while it has never been edited by a
// staff member (updated_by_staff_identity_id IS NULL).
func SyncDefaultProfile(ctx context.Context, db *sql.DB, storeName, transferPrefix string) error {
	name := strings.TrimSpace(storeName)
	prefix := strings.TrimSpace(transferPrefix)
	if name == "" || prefix == "" {
		return nil
	}
	_, err := db.ExecContext(ctx,
		`UPDATE store_profile
		 SET store_name = $1, transfer_prefix = $2
		 WHERE id = 1 AND updated_by_staff_identity_id IS NULL`,
		name, prefix,
	)
	if err != nil {
		return fmt.Errorf("sync default store profile: %w", err)
	}
	return nil
}
