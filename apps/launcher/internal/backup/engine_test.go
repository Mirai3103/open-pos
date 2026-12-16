package backup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

func newTestEngine(t *testing.T, tools PGTools) (*Engine, workspace.Layout) {
	t.Helper()
	l := workspace.NewLayout(t.TempDir())
	for _, d := range []string{l.BackupsDir, l.TmpDir, l.MediaDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.MkdirAll(filepath.Join(l.MediaDir, "items"), 0o755)
	_ = os.WriteFile(filepath.Join(l.MediaDir, "items", "a.webp"), []byte("IMG-A"), 0o644)
	clock := time.Date(2026, 12, 16, 12, 0, 0, 0, ict)
	e := NewEngine(Deps{
		Layout: l, Database: "cafe_pos", DBUser: "cafe_pos", Tools: tools, Loc: ict,
		Now:        func() time.Time { clock = clock.Add(time.Second); return clock },
		AppVersion: func(context.Context) string { return "v0.12.0" },
		FreeBytes:  func(string) (uint64, error) { return 1 << 40, nil },
	})
	return e, l
}

func TestCreate_WritesVerifiedArchiveWithManifestAndMedia(t *testing.T) {
	tools := newFakeTools()
	e, l := newTestEngine(t, tools)
	var stages []Stage
	res, err := e.Create(context.Background(), CreateOptions{Kind: KindManual, Progress: func(p Progress) { stages = append(stages, p.Stage) }})
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(res.Entry.Path) != l.BackupsDir || res.Entry.Kind != KindManual || res.Entry.Broken {
		t.Fatalf("entry = %+v", res.Entry)
	}
	r, err := OpenArchive(res.Entry.Path)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if err := r.Verify(nil); err != nil {
		t.Fatal(err)
	}
	m := r.Manifest()
	if m.SchemaVersion != "000028_use_uuidv7_defaults.sql" || m.AppVersion != "v0.12.0" || m.PGVersion != "18.1" ||
		m.MediaCount != 1 || m.MediaBytes != 5 || m.Database != "cafe_pos" {
		t.Fatalf("manifest = %+v", m)
	}
	if _, ok := m.File("media/items/a.webp"); !ok {
		t.Fatal("media file missing from manifest")
	}
	if des, _ := os.ReadDir(PartialDir(l)); len(des) != 0 {
		t.Fatalf("partial dir not empty: %v", des)
	}
	if des, _ := os.ReadDir(l.TmpDir); len(des) != 0 {
		t.Fatalf("tmp dir not cleaned: %v", des)
	}
	if len(stages) == 0 || stages[0] != StagePrepare {
		t.Fatalf("stages = %v", stages)
	}
}

func TestCreate_CopiesToSecondaryAndReportsMissingSecondary(t *testing.T) {
	tools := newFakeTools()
	e, _ := newTestEngine(t, tools)
	sec := filepath.Join(t.TempDir(), "usb")
	res, err := e.Create(context.Background(), CreateOptions{Kind: KindAuto, SecondaryDir: sec})
	if err != nil || res.SecondaryErr != nil {
		t.Fatalf("err=%v secErr=%v", err, res.SecondaryErr)
	}
	a, _ := os.ReadFile(res.Entry.Path)
	b, _ := os.ReadFile(res.SecondaryPath)
	if sha256Hex(a) != sha256Hex(b) {
		t.Fatal("secondary copy differs")
	}

	blocker := filepath.Join(t.TempDir(), "file-not-dir")
	_ = os.WriteFile(blocker, []byte("x"), 0o644)
	res, err = e.Create(context.Background(), CreateOptions{Kind: KindAuto, SecondaryDir: filepath.Join(blocker, "sub")})
	if err != nil || res.SecondaryErr == nil {
		t.Fatalf("want local success + secondary error, got err=%v secErr=%v", err, res.SecondaryErr)
	}
}

func TestCreate_FailuresLeaveNoArchive(t *testing.T) {
	cases := map[string]func(*fakeTools, *Engine) (context.Context, error){
		"dump fails": func(f *fakeTools, _ *Engine) (context.Context, error) {
			f.dumpErr = func(string) error { return errors.New("pg_dump boom") }
			return context.Background(), nil
		},
		"verify fails": func(f *fakeTools, _ *Engine) (context.Context, error) {
			f.listErr = func(string) error { return errors.New("corrupt dump") }
			return context.Background(), ErrVerifyFailed
		},
		"cancelled": func(_ *fakeTools, _ *Engine) (context.Context, error) {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			return ctx, context.Canceled
		},
		"tools missing": func(f *fakeTools, _ *Engine) (context.Context, error) {
			f.missing = ErrMissingTools
			return context.Background(), ErrMissingTools
		},
		"no space": func(_ *fakeTools, e *Engine) (context.Context, error) {
			e.d.FreeBytes = func(string) (uint64, error) { return 10, nil }
			return context.Background(), ErrInsufficientSpace
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			tools := newFakeTools()
			e, l := newTestEngine(t, tools)
			ctx, wantErr := setup(tools, e)
			_, err := e.Create(ctx, CreateOptions{Kind: KindManual})
			if err == nil || (wantErr != nil && !errors.Is(err, wantErr)) {
				t.Fatalf("err = %v, want %v", err, wantErr)
			}
			es, _ := Scan(l.BackupsDir, LocationLocal, ict)
			if len(es) != 0 {
				t.Fatalf("archives left behind: %+v", es)
			}
			if des, _ := os.ReadDir(PartialDir(l)); len(des) != 0 {
				t.Fatalf("partials left behind: %v", des)
			}
		})
	}
}

func TestCreate_PrunesOldAutoBackupsAfterSuccess(t *testing.T) {
	tools := newFakeTools()
	e, l := newTestEngine(t, tools)
	old := filepath.Join(l.BackupsDir, FileName(KindAuto, time.Date(2026, 10, 1, 8, 0, 0, 0, ict)))
	manual := filepath.Join(l.BackupsDir, FileName(KindManual, time.Date(2026, 10, 1, 9, 0, 0, 0, ict)))
	_ = os.WriteFile(old, []byte("x"), 0o644)
	_ = os.WriteFile(manual, []byte("x"), 0o644)
	res, err := e.Create(context.Background(), CreateOptions{Kind: KindAuto, Prune: true, Policy: Policy{KeepAll: 48 * time.Hour, KeepDailyDays: 14}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("old auto backup should be pruned")
	}
	if _, err := os.Stat(manual); err != nil {
		t.Fatal("manual backup must never be pruned")
	}
	if len(res.Pruned) != 1 {
		t.Fatalf("pruned = %+v", res.Pruned)
	}
}

func TestCreate_CreatesBackupsDirBeforeFreeSpaceCheck(t *testing.T) {
	tools := newFakeTools()
	l := workspace.NewLayout(t.TempDir())
	var checkedExistingDir bool
	e := NewEngine(Deps{
		Layout: l, Database: "cafe_pos", DBUser: "cafe_pos", Tools: tools, Loc: ict,
		Now:        func() time.Time { return time.Date(2026, 12, 16, 12, 0, 0, 0, ict) },
		AppVersion: func(context.Context) string { return "v0.12.0" },
		FreeBytes: func(dir string) (uint64, error) {
			info, err := os.Stat(dir)
			checkedExistingDir = err == nil && info.IsDir()
			if !checkedExistingDir {
				return 0, err
			}
			return 10, nil
		},
	})
	_, err := e.Create(context.Background(), CreateOptions{Kind: KindManual})
	if !checkedExistingDir {
		t.Fatal("expected BackupsDir to exist before FreeBytes check")
	}
	if !errors.Is(err, ErrInsufficientSpace) {
		t.Fatalf("err = %v, want ErrInsufficientSpace", err)
	}
}

func TestCreate_SchemaMigrationsErrors(t *testing.T) {
	t.Run("empty schema returns clean message without nil", func(t *testing.T) {
		tools := newFakeTools()
		tools.setDB("cafe_pos", "|ORIGINAL")
		e, _ := newTestEngine(t, tools)
		_, err := e.Create(context.Background(), CreateOptions{Kind: KindManual})
		if err == nil {
			t.Fatal("expected error for empty schema_migrations")
		}
		if strings.Contains(err.Error(), "<nil>") {
			t.Fatalf("error should not format <nil>: %v", err)
		}
	})

	t.Run("query error is wrapped", func(t *testing.T) {
		tools := newFakeTools()
		sentinel := errors.New("query boom")
		tools.queryErr = func(_, sql string) error {
			if strings.Contains(sql, "schema_migrations") {
				return sentinel
			}
			return nil
		}
		e, _ := newTestEngine(t, tools)
		_, err := e.Create(context.Background(), CreateOptions{Kind: KindManual})
		if !errors.Is(err, sentinel) {
			t.Fatalf("err = %v, want wrapped %v", err, sentinel)
		}
	})
}

func TestHumanBytes(t *testing.T) {
	if got := HumanBytes(512); got != "512 B" {
		t.Fatalf("HumanBytes(512) = %q", got)
	}
	if got := HumanBytes(1536); got != "1.5 KB" {
		t.Fatalf("HumanBytes(1536) = %q", got)
	}
	if got := HumanBytes(2 * 1024 * 1024); got != "2.0 MB" {
		t.Fatalf("HumanBytes(2MB) = %q", got)
	}
}
