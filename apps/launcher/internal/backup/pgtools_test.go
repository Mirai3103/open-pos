package backup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type recordedCall struct {
	name string
	args []string
	env  []string
}

func newRecordingTools(t *testing.T, out string, err error) (*ExecPGTools, *[]recordedCall) {
	t.Helper()
	var calls []recordedCall
	return &ExecPGTools{
		BinDir: `C:\OpenPOS\runtime\postgres\bin`, User: "cafe_pos", Password: "S3cretPassw0rd", Port: 5433,
		Run: func(_ context.Context, name string, args, env []string) ([]byte, error) {
			calls = append(calls, recordedCall{name, args, env})
			return []byte(out), err
		},
	}, &calls
}

func TestExecPGTools_DumpArgsAndPasswordOnlyInEnv(t *testing.T) {
	tools, calls := newRecordingTools(t, "", nil)
	if err := tools.Dump(context.Background(), "cafe_pos", `C:\tmp\x.dump`); err != nil {
		t.Fatal(err)
	}
	c := (*calls)[0]
	if filepath.Base(c.name) != "pg_dump.exe" {
		t.Fatalf("exe = %s", c.name)
	}
	for _, want := range []string{"-h", "127.0.0.1", "-p", "5433", "-U", "cafe_pos", "-w", "-Fc", "--no-owner", "--no-privileges", "-f", `C:\tmp\x.dump`, "cafe_pos"} {
		if !slices.Contains(c.args, want) {
			t.Errorf("args missing %q: %v", want, c.args)
		}
	}
	if strings.Contains(strings.Join(c.args, " "), "S3cretPassw0rd") {
		t.Fatal("password leaked into args")
	}
	if !slices.Contains(c.env, "PGPASSWORD=S3cretPassw0rd") {
		t.Fatal("PGPASSWORD not set in env")
	}
}

func TestExecPGTools_RestoreIntoArgs(t *testing.T) {
	tools, calls := newRecordingTools(t, "", nil)
	_ = tools.RestoreInto(context.Background(), "cafe_pos_restore", "x.dump")
	args := strings.Join((*calls)[0].args, " ")
	for _, want := range []string{"--no-owner", "--role=cafe_pos", "--exit-on-error", "--single-transaction", "-d cafe_pos_restore", "x.dump"} {
		if !strings.Contains(args, want) {
			t.Errorf("missing %q in %q", want, args)
		}
	}
}

func TestExecPGTools_ErrorsRedactPassword(t *testing.T) {
	tools, _ := newRecordingTools(t, "FATAL: password S3cretPassw0rd rejected for postgres://cafe_pos:S3cretPassw0rd@127.0.0.1/x", errors.New("exit status 2"))
	err := tools.Exec(context.Background(), "postgres", "SELECT 1")
	if err == nil || strings.Contains(err.Error(), "S3cretPassw0rd") {
		t.Fatalf("error must exist and be redacted: %v", err)
	}
}

func TestExecPGTools_QueryScalarTakesLastLine(t *testing.T) {
	tools, calls := newRecordingTools(t, "\n000028_use_uuidv7_defaults.sql\n", nil)
	got, err := tools.QueryScalar(context.Background(), "cafe_pos", "SELECT 1")
	if err != nil || got != "000028_use_uuidv7_defaults.sql" {
		t.Fatalf("got %q %v", got, err)
	}
	args := strings.Join((*calls)[0].args, " ")
	if !strings.Contains(args, "-At") || !strings.Contains(args, "ON_ERROR_STOP=1") {
		t.Fatalf("psql args = %q", args)
	}
}

func TestExecPGTools_AvailableReportsMissing(t *testing.T) {
	dir := t.TempDir()
	tools := &ExecPGTools{BinDir: dir}
	if err := tools.Available(); !errors.Is(err, ErrMissingTools) {
		t.Fatalf("want ErrMissingTools, got %v", err)
	}
	for _, n := range []string{"pg_dump.exe", "pg_restore.exe", "psql.exe"} {
		_ = os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o755)
	}
	if err := tools.Available(); err != nil {
		t.Fatal(err)
	}
}

func TestQuoting(t *testing.T) {
	if QuoteIdent(`a"b`) != `"a""b"` || QuoteLiteral(`it's`) != `'it''s'` {
		t.Fatal("quoting mismatch")
	}
}
