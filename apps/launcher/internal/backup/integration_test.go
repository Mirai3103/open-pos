//go:build integration && windows

package backup

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

type integrationServices struct{ startErrs []error }

func (s *integrationServices) EnsurePostgres(context.Context) error { return nil }
func (s *integrationServices) StopServer(context.Context) error     { return nil }
func (s *integrationServices) StartServer(context.Context) error {
	if len(s.startErrs) == 0 {
		return nil
	}
	err := s.startErrs[0]
	s.startErrs = s.startErrs[1:]
	return err
}

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func run(ctx context.Context, name string, args, env []string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	if len(env) > 0 {
		cmd.Env = env
	}
	return cmd.CombinedOutput()
}

func TestIntegration_BackupRestoreRollbackRecovery(t *testing.T) {
	bin := os.Getenv("OPENPOS_PG_BIN")
	if bin == "" {
		t.Skip("set OPENPOS_PG_BIN to a PostgreSQL 18 bin directory (e.g. C:\\OpenPOS\\runtime\\postgres\\bin)")
	}
	ctx := context.Background()
	l := workspace.NewLayout(t.TempDir())
	if err := l.EnsureDirs(); err != nil {
		t.Fatal(err)
	}
	const pw = "IntegrationPassw0rd"
	pwFile := filepath.Join(l.TmpDir, "pw")
	_ = os.MkdirAll(l.TmpDir, 0o755)
	_ = os.WriteFile(pwFile, []byte(pw), 0o600)
	if out, err := run(ctx, filepath.Join(bin, "initdb.exe"), []string{"-D", l.PGDataDir, "-U", "cafe_pos", "--pwfile=" + pwFile,
		"--encoding=UTF8", "--locale-provider=builtin", "--builtin-locale=C.UTF-8", "--auth=scram-sha-256"}, nil); err != nil {
		t.Fatalf("initdb: %v %s", err, out)
	}
	port := freePort(t)
	pgctl := filepath.Join(bin, "pg_ctl.exe")
	if out, err := run(ctx, pgctl, []string{"-D", l.PGDataDir, "-l", filepath.Join(l.LogsDir, "pg.log"),
		"-o", "-p " + strconv.Itoa(port) + " -h 127.0.0.1", "-w", "start"}, nil); err != nil {
		t.Fatalf("pg_ctl start: %v %s", err, out)
	}
	t.Cleanup(func() {
		_, _ = run(context.Background(), pgctl, []string{"-D", l.PGDataDir, "-m", "fast", "-w", "stop"}, nil)
	})

	tools := &ExecPGTools{BinDir: bin, User: "cafe_pos", Password: pw, Port: port, Run: run}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	count := func() string {
		t.Helper()
		v, err := tools.QueryScalar(ctx, "cafe_pos", "SELECT count(*) FROM sales")
		must(err)
		return v
	}
	must(tools.Exec(ctx, "postgres", `CREATE DATABASE "cafe_pos"`))
	must(tools.Exec(ctx, "cafe_pos", "CREATE TABLE schema_migrations(version varchar(255) PRIMARY KEY); "+
		"INSERT INTO schema_migrations VALUES ('000028_use_uuidv7_defaults.sql'); "+
		"CREATE TABLE sales(id int PRIMARY KEY); INSERT INTO sales VALUES (1),(2);"))
	_ = os.MkdirAll(filepath.Join(l.MediaDir, "items"), 0o755)
	_ = os.WriteFile(filepath.Join(l.MediaDir, "items", "a.webp"), []byte("IMG-A"), 0o644)

	e := NewEngine(Deps{Layout: l, Database: "cafe_pos", DBUser: "cafe_pos", Tools: tools})
	probe := func(context.Context) (string, error) { return "000028_use_uuidv7_defaults.sql", nil }

	// 1. Round trip.
	b1, err := e.Create(ctx, CreateOptions{Kind: KindManual})
	must(err)
	must(tools.Exec(ctx, "cafe_pos", "INSERT INTO sales VALUES (3)"))
	_ = os.WriteFile(filepath.Join(l.MediaDir, "items", "a.webp"), []byte("IMG-CHANGED"), 0o644)
	_, err = e.Restore(ctx, b1.Entry.Path, RestoreOptions{Probe: probe, Services: &integrationServices{}})
	must(err)
	if count() != "2" {
		t.Fatalf("after restore count = %s, want 2", count())
	}
	if got, _ := os.ReadFile(filepath.Join(l.MediaDir, "items", "a.webp")); string(got) != "IMG-A" {
		t.Fatalf("media = %q", got)
	}

	// 2. Unhealthy after swap -> rollback keeps newer data.
	must(tools.Exec(ctx, "cafe_pos", "INSERT INTO sales VALUES (4)"))
	_, err = e.Restore(ctx, b1.Entry.Path, RestoreOptions{Probe: probe, Services: &integrationServices{startErrs: []error{errors.New("health timeout")}}})
	if !errors.Is(err, ErrRestoreRolledBack) {
		t.Fatalf("want ErrRestoreRolledBack, got %v", err)
	}
	if count() != "3" {
		t.Fatalf("after rollback count = %s, want 3", count())
	}

	// 3. Crash after the first rename -> recovery returns to prev.
	j := e.newJournal(b1.Entry.Path)
	must(tools.Exec(ctx, "postgres", "CREATE DATABASE "+QuoteIdent(j.TempDB)))
	must(tools.Exec(ctx, "postgres", "ALTER DATABASE "+QuoteIdent(j.Database)+" RENAME TO "+QuoteIdent(j.PrevDB)))
	j.Stage = JournalMediaStaged
	must(WriteJournal(JournalPath(l), j))
	out, err := e.RecoverInterrupted(ctx, &integrationServices{})
	if err != nil || out != RecoveryRolledBack {
		t.Fatalf("recover out=%v err=%v", out, err)
	}
	if count() != "3" {
		t.Fatalf("after recovery count = %s, want 3", count())
	}
	if ok, _ := e.dbExists(ctx, j.TempDB); ok {
		t.Fatal("temp db must be dropped")
	}
}
