package database

import (
	"io/fs"
	"regexp"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLatestMigration_PicksLexicallyGreatestSQLFile(t *testing.T) {
	fsys := fstest.MapFS{
		"migrations/000001_init.sql":    {Data: []byte("--")},
		"migrations/000010_tables.sql":  {Data: []byte("--")},
		"migrations/000002_auth.sql":    {Data: []byte("--")},
		"migrations/README.md":          {Data: []byte("x")},
		"migrations/zz_dir/ignored.sql": {Data: []byte("--")},
	}
	got, err := latestMigration(fsys)
	require.NoError(t, err)
	assert.Equal(t, "000010_tables.sql", got)
}

func TestLatestMigration_EmptyIsError(t *testing.T) {
	_, err := latestMigration(fstest.MapFS{"migrations/README.md": {Data: []byte("x")}})
	require.Error(t, err)
}

func TestLatestEmbeddedMigration_MatchesLastEmbeddedFile(t *testing.T) {
	entries, err := fs.ReadDir(migrationFS, "migrations")
	require.NoError(t, err)
	var last string
	for _, e := range entries {
		if !e.IsDir() {
			last = e.Name()
		}
	}
	got, err := LatestEmbeddedMigration()
	require.NoError(t, err)
	assert.Equal(t, last, got)
	assert.Regexp(t, regexp.MustCompile(`^\d{6}_.+\.sql$`), got)
}
