package backup

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"
)

// fakeTools simulates PostgreSQL CLI tools in memory against fakeDB map entries ("schema|content").
type fakeTools struct {
	mu        sync.Mutex
	dbs       map[string]string
	missing   error
	dumpErr   func(db string) error
	listErr   func(file string) error
	restoreFn func(db string) error
	queryErr  func(db, sql string) error
	execErr   func(db, sql string) error
	execLog   []string
}

func newFakeTools() *fakeTools {
	return &fakeTools{dbs: map[string]string{"postgres": "", "cafe_pos": "000028_use_uuidv7_defaults.sql|ORIGINAL"}}
}

func (f *fakeTools) Available() error { return f.missing }

func (f *fakeTools) Dump(ctx context.Context, db, out string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.dumpErr != nil {
		if err := f.dumpErr(db); err != nil {
			return err
		}
	}
	v, ok := f.dbs[db]
	if !ok {
		return fmt.Errorf("database %q does not exist", db)
	}
	return os.WriteFile(out, []byte("DUMP:"+v), 0o644)
}

func (f *fakeTools) ListArchive(_ context.Context, file string) error {
	f.mu.Lock()
	listErr := f.listErr
	f.mu.Unlock()
	if listErr != nil {
		if err := listErr(file); err != nil {
			return err
		}
	}
	raw, err := os.ReadFile(file)
	if err != nil || !strings.HasPrefix(string(raw), "DUMP:") {
		return errors.New("pg_restore: input file does not appear to be a valid archive")
	}
	return nil
}

func (f *fakeTools) RestoreInto(_ context.Context, db, file string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.restoreFn != nil {
		if err := f.restoreFn(db); err != nil {
			return err
		}
	}
	if _, ok := f.dbs[db]; !ok {
		return fmt.Errorf("database %q does not exist", db)
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	f.dbs[db] = strings.TrimPrefix(string(raw), "DUMP:")
	return nil
}

var (
	reDrop   = regexp.MustCompile(`^DROP DATABASE IF EXISTS "(.+)" WITH \(FORCE\)$`)
	reCreate = regexp.MustCompile(`^CREATE DATABASE "(.+)" TEMPLATE template0 ENCODING 'UTF8' OWNER "(.+)"$`)
	reRename = regexp.MustCompile(`^ALTER DATABASE "(.+)" RENAME TO "(.+)"$`)
	reExists = regexp.MustCompile(`^SELECT 1 FROM pg_database WHERE datname = '(.+)'$`)
)

func (f *fakeTools) Exec(_ context.Context, db, sql string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.execLog = append(f.execLog, sql)
	if f.execErr != nil {
		if err := f.execErr(db, sql); err != nil {
			return err
		}
	}
	switch {
	case strings.HasPrefix(sql, "SELECT pg_terminate_backend"):
		return nil
	case reDrop.MatchString(sql):
		delete(f.dbs, reDrop.FindStringSubmatch(sql)[1])
	case reCreate.MatchString(sql):
		name := reCreate.FindStringSubmatch(sql)[1]
		if _, ok := f.dbs[name]; ok {
			return fmt.Errorf("database %q already exists", name)
		}
		f.dbs[name] = "|"
	case reRename.MatchString(sql):
		m := reRename.FindStringSubmatch(sql)
		v, ok := f.dbs[m[1]]
		if !ok {
			return fmt.Errorf("database %q does not exist", m[1])
		}
		if _, taken := f.dbs[m[2]]; taken {
			return fmt.Errorf("database %q already exists", m[2])
		}
		delete(f.dbs, m[1])
		f.dbs[m[2]] = v
	default:
		return fmt.Errorf("fake: unexpected SQL %q", sql)
	}
	return nil
}

func (f *fakeTools) QueryScalar(_ context.Context, db, sql string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.queryErr != nil {
		if err := f.queryErr(db, sql); err != nil {
			return "", err
		}
	}
	if m := reExists.FindStringSubmatch(sql); m != nil {
		if _, ok := f.dbs[m[1]]; ok {
			return "1", nil
		}
		return "", nil
	}
	v, ok := f.dbs[db]
	if !ok {
		return "", fmt.Errorf("database %q does not exist", db)
	}
	switch {
	case strings.Contains(sql, "pg_database_size"):
		return "1000", nil
	case strings.Contains(sql, "schema_migrations"):
		return strings.SplitN(v, "|", 2)[0], nil
	case strings.Contains(sql, "server_version"):
		return "18.1", nil
	}
	return "", fmt.Errorf("fake: unexpected query %q", sql)
}

func (f *fakeTools) content(db string) (string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	v, ok := f.dbs[db]
	return v, ok
}

func (f *fakeTools) setDB(db, v string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.dbs[db] = v
}
