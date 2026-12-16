package database

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
)

// LatestEmbeddedMigration returns the newest embedded migration filename,
// exactly as runMigrations records it in schema_migrations.version
// (for example "000028_use_uuidv7_defaults.sql"). It reads the same embedded
// FS and sorted listing the migrator uses, so it cannot drift from what is
// applied. It never touches a database.
func LatestEmbeddedMigration() (string, error) {
	return latestMigration(migrationFS)
}

func latestMigration(fsys fs.FS) (string, error) {
	entries, err := fs.ReadDir(fsys, "migrations")
	if err != nil {
		return "", fmt.Errorf("read embedded migrations: %w", err)
	}
	latest := ""
	for _, e := range entries { // fs.ReadDir returns entries sorted by filename
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		latest = e.Name()
	}
	if latest == "" {
		return "", errors.New("no embedded migrations found")
	}
	return latest, nil
}
