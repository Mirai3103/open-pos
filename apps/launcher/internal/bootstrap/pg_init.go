package bootstrap

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

type CmdRunner func(ctx context.Context, name string, args []string, env []string) ([]byte, error)

func InitPostgresCluster(
	ctx context.Context,
	run CmdRunner,
	layout workspace.Layout,
	pgPort int,
	dbUser, dbPassword string,
) error {
	if _, err := os.Stat(filepath.Join(layout.PGDataDir, "PG_VERSION")); err == nil {
		return nil // Already initialized.
	}
	if err := os.MkdirAll(layout.TmpDir, 0o755); err != nil {
		return err
	}

	pwFile, err := os.CreateTemp(layout.TmpDir, "pgpw-*")
	if err != nil {
		return fmt.Errorf("create temp pwfile: %w", err)
	}
	pwPath := pwFile.Name()
	defer os.Remove(pwPath)

	if err := pwFile.Chmod(0o600); err != nil {
		_ = pwFile.Close()
		return err
	}
	if _, err := pwFile.WriteString(dbPassword); err != nil {
		_ = pwFile.Close()
		return err
	}
	if err := pwFile.Close(); err != nil {
		return err
	}

	initdbExe := filepath.Join(layout.PostgresBinDir, "initdb.exe")
	args := []string{
		"-D", layout.PGDataDir,
		"-U", dbUser,
		"--pwfile=" + pwPath,
		"--encoding=UTF8",
		"--locale-provider=builtin",
		"--builtin-locale=C.UTF-8",
		"--auth=scram-sha-256",
	}
	if out, err := run(ctx, initdbExe, args, nil); err != nil {
		return fmt.Errorf("initdb failed: %w (%s)", err, strings.TrimSpace(string(out)))
	}

	confPath := filepath.Join(layout.PGDataDir, "postgresql.conf")
	f, err := os.OpenFile(confPath, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("open postgresql.conf: %w", err)
	}
	defer f.Close()

	managed := fmt.Sprintf("\n# Managed by Open POS Launcher\nlisten_addresses = '127.0.0.1'\nport = %d\n", pgPort)
	if _, err := f.WriteString(managed); err != nil {
		return fmt.Errorf("write postgresql.conf: %w", err)
	}
	return nil
}

func EnsureDatabase(
	ctx context.Context,
	run CmdRunner,
	layout workspace.Layout,
	pgPort int,
	dbUser, dbPassword, dbName string,
) error {
	createdbExe := filepath.Join(layout.PostgresBinDir, "createdb.exe")
	args := []string{
		"-h", "127.0.0.1",
		"-p", strconv.Itoa(pgPort),
		"-U", dbUser,
		dbName,
	}
	env := append(os.Environ(), "PGPASSWORD="+dbPassword)
	out, err := run(ctx, createdbExe, args, env)
	if err != nil {
		if strings.Contains(strings.ToLower(string(out)), "already exists") {
			return nil
		}
		return fmt.Errorf("createdb %s failed: %w (%s)", dbName, err, strings.TrimSpace(string(out)))
	}
	return nil
}
