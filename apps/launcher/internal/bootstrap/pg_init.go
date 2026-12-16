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
	confPath := filepath.Join(layout.PGDataDir, "postgresql.conf")
	if _, err := os.Stat(filepath.Join(layout.PGDataDir, "PG_VERSION")); err == nil {
		// Already initialized: ensure the launcher-managed settings still exist
		// and reflect the requested port without duplicating the block.
		return ensureManagedPostgresConf(confPath, pgPort)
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

	return ensureManagedPostgresConf(confPath, pgPort)
}

const pgManagedMarker = "# Managed by Open POS Launcher"

// ensureManagedPostgresConf writes the launcher-managed listen/port block
// exactly once and updates it in place on reprovision.
func ensureManagedPostgresConf(confPath string, pgPort int) error {
	raw, err := os.ReadFile(confPath)
	if err != nil {
		return fmt.Errorf("read postgresql.conf: %w", err)
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines)+4)
	for i := 0; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == pgManagedMarker {
			j := i + 1
			for j < len(lines) {
				trimmed := strings.TrimSpace(lines[j])
				if trimmed == "listen_addresses = '127.0.0.1'" || strings.HasPrefix(trimmed, "port = ") {
					j++
					continue
				}
				break
			}
			i = j - 1
			continue
		}
		out = append(out, lines[i])
	}
	for len(out) > 0 && strings.TrimSpace(out[len(out)-1]) == "" {
		out = out[:len(out)-1]
	}
	content := strings.Join(out, "\n")
	if content != "" {
		content += "\n"
	}
	content += fmt.Sprintf("\n%s\nlisten_addresses = '127.0.0.1'\nport = %d\n", pgManagedMarker, pgPort)
	if err := os.WriteFile(confPath, []byte(content), 0o644); err != nil {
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
