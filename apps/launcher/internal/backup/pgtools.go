package backup

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
)

// CmdRunner executes a child process and returns its combined output.
type CmdRunner func(ctx context.Context, name string, args []string, env []string) ([]byte, error)

// PGTools wraps PostgreSQL CLI tools used for backup, verification, and restore.
type PGTools interface {
	Available() error
	Dump(ctx context.Context, db, outFile string) error
	ListArchive(ctx context.Context, dumpFile string) error
	RestoreInto(ctx context.Context, db, dumpFile string) error
	Exec(ctx context.Context, db, sql string) error
	QueryScalar(ctx context.Context, db, sql string) (string, error)
}

// ExecPGTools implements PGTools using pg_dump.exe, pg_restore.exe, and psql.exe.
type ExecPGTools struct {
	BinDir   string
	User     string
	Password string
	Port     int
	Run      CmdRunner
}

var requiredTools = []string{"pg_dump.exe", "pg_restore.exe", "psql.exe"}

func (t *ExecPGTools) exe(name string) string { return filepath.Join(t.BinDir, name) }

// Available checks that all required PostgreSQL client binaries exist in BinDir.
func (t *ExecPGTools) Available() error {
	var missing []string
	for _, n := range requiredTools {
		if _, err := os.Stat(t.exe(n)); err != nil {
			missing = append(missing, n)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("%w: thiếu %s", ErrMissingTools, strings.Join(missing, ", "))
	}
	return nil
}

func (t *ExecPGTools) conn() []string {
	return []string{"-h", "127.0.0.1", "-p", strconv.Itoa(t.Port), "-U", t.User, "-w"}
}

func (t *ExecPGTools) env() []string {
	return append(os.Environ(), "PGPASSWORD="+t.Password, "PGCONNECT_TIMEOUT=10", "PGCLIENTENCODING=UTF8")
}

func (t *ExecPGTools) redact(s string) string {
	if t.Password != "" {
		s = strings.ReplaceAll(s, t.Password, "***")
	}
	s = config.RedactSecrets(strings.TrimSpace(s))
	if len(s) > 2000 {
		s = s[len(s)-2000:]
	}
	return s
}

func (t *ExecPGTools) run(ctx context.Context, tool string, args []string) (string, error) {
	out, err := t.Run(ctx, t.exe(tool), args, t.env())
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", fmt.Errorf("%s thất bại: %s (%s)", tool, t.redact(err.Error()), t.redact(string(out)))
	}
	return string(out), nil
}

// Dump exports db into a PostgreSQL custom-format archive at outFile.
func (t *ExecPGTools) Dump(ctx context.Context, db, outFile string) error {
	args := append(t.conn(), "-Fc", "--no-owner", "--no-privileges", "-f", outFile, db)
	_, err := t.run(ctx, "pg_dump.exe", args)
	return err
}

// ListArchive validates a custom-format dump file via pg_restore --list.
func (t *ExecPGTools) ListArchive(ctx context.Context, dumpFile string) error {
	_, err := t.run(ctx, "pg_restore.exe", []string{"--list", dumpFile})
	return err
}

// RestoreInto restores dumpFile into an existing target database within a single transaction.
func (t *ExecPGTools) RestoreInto(ctx context.Context, db, dumpFile string) error {
	args := append(t.conn(), "--no-owner", "--role="+t.User, "--exit-on-error", "--single-transaction", "-d", db, dumpFile)
	_, err := t.run(ctx, "pg_restore.exe", args)
	return err
}

func (t *ExecPGTools) psqlArgs(db, sql string, tuplesOnly bool) []string {
	args := append(t.conn(), "-X", "-q", "-v", "ON_ERROR_STOP=1", "-d", db)
	if tuplesOnly {
		args = append(args, "-At")
	}
	return append(args, "-c", sql)
}

// Exec runs a SQL statement against db via psql.
func (t *ExecPGTools) Exec(ctx context.Context, db, sql string) error {
	_, err := t.run(ctx, "psql.exe", t.psqlArgs(db, sql, false))
	return err
}

// QueryScalar runs a SQL query and returns the last non-empty output line.
func (t *ExecPGTools) QueryScalar(ctx context.Context, db, sql string) (string, error) {
	out, err := t.run(ctx, "psql.exe", t.psqlArgs(db, sql, true))
	if err != nil {
		return "", err
	}
	lines := strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if v := strings.TrimSpace(lines[i]); v != "" {
			return v, nil
		}
	}
	return "", nil
}

// QuoteIdent quotes a PostgreSQL identifier safely.
func QuoteIdent(s string) string { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }

// QuoteLiteral quotes a PostgreSQL string literal safely.
func QuoteLiteral(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
