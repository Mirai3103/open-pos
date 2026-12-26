package updater

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/backup"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/provision"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

type fakeBackupControl struct {
	calls              []string
	createEntry        backup.Entry
	createErr          error
	restorePaths       []string
	restoreErr         error
	recoverOutcome     backup.RecoveryOutcome
	recoverErr         error
	onCreate           func()
	onRestore          func()
	onRecover          func()
	createProgressSend bool
}

func (f *fakeBackupControl) CreateSafety(_ context.Context, onProgress func(backup.Progress)) (backup.Entry, error) {
	f.calls = append(f.calls, "create_safety")
	if f.onCreate != nil {
		f.onCreate()
	}
	if f.createProgressSend && onProgress != nil {
		onProgress(backup.Progress{Stage: backup.StageDump, Done: 50, Total: 100, Message: "dumping"})
	}
	if f.createErr != nil {
		return backup.Entry{}, f.createErr
	}
	return f.createEntry, nil
}

func (f *fakeBackupControl) RestoreSafety(_ context.Context, safetyPath string, onProgress func(backup.Progress)) error {
	f.calls = append(f.calls, "restore_safety")
	f.restorePaths = append(f.restorePaths, safetyPath)
	if f.onRestore != nil {
		f.onRestore()
	}
	if onProgress != nil {
		onProgress(backup.Progress{Stage: backup.StageRestoreDB, Done: 1, Total: 1, Message: "restoring"})
	}
	return f.restoreErr
}

func (f *fakeBackupControl) RecoverInterrupted(_ context.Context) (backup.RecoveryOutcome, error) {
	f.calls = append(f.calls, "recover_backup")
	if f.onRecover != nil {
		f.onRecover()
	}
	return f.recoverOutcome, f.recoverErr
}

type fakeServiceControl struct {
	calls          []string
	ensurePGErr    error
	ensurePGErrSeq []error
	stopErr        error
	startResults   []startResult
	startCount     int
	onStop         func()
	onStart        func(n int)
}

type startResult struct {
	ver string
	err error
}

func (f *fakeServiceControl) EnsurePostgres(_ context.Context) error {
	f.calls = append(f.calls, "ensure_pg")
	if len(f.ensurePGErrSeq) > 0 {
		err := f.ensurePGErrSeq[0]
		f.ensurePGErrSeq = f.ensurePGErrSeq[1:]
		return err
	}
	return f.ensurePGErr
}

func (f *fakeServiceControl) StopServer(_ context.Context) error {
	f.calls = append(f.calls, "stop_server")
	if f.onStop != nil {
		f.onStop()
	}
	return f.stopErr
}

func (f *fakeServiceControl) StartServer(_ context.Context) (string, error) {
	f.startCount++
	f.calls = append(f.calls, "start_server")
	if f.onStart != nil {
		f.onStart(f.startCount)
	}
	if f.startCount <= len(f.startResults) {
		r := f.startResults[f.startCount-1]
		return r.ver, r.err
	}
	return "", nil
}

type schemaReply struct {
	schema string
	count  int
	err    error
}

type fakeSchemaQuerier struct {
	calls        int
	replies      []schemaReply
	defaultReply schemaReply
}

func (f *fakeSchemaQuerier) QueryLiveSchema(_ context.Context) (string, int, error) {
	f.calls++
	if f.calls <= len(f.replies) {
		r := f.replies[f.calls-1]
		return r.schema, r.count, r.err
	}
	return f.defaultReply.schema, f.defaultReply.count, f.defaultReply.err
}

func newApplyFixture(t *testing.T, oldBytes, newBytes []byte) (workspace.Layout, StagedUpdate, func(context.Context, string, []string, []string) ([]byte, error)) {
	t.Helper()
	root := t.TempDir()
	layout := workspace.NewLayout(root)
	if err := os.MkdirAll(layout.ServerDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(layout.ServerExe, oldBytes, 0o755); err != nil {
		t.Fatal(err)
	}

	stageDir := filepath.Join(layout.UpdatesDir, "v1.3.0")
	if err := os.MkdirAll(stageDir, 0o755); err != nil {
		t.Fatal(err)
	}
	stagedExe := filepath.Join(stageDir, "open-pos.exe")
	if err := os.WriteFile(stagedExe, newBytes, 0o755); err != nil {
		t.Fatal(err)
	}

	st := StagedUpdate{
		Version:       "v1.3.0",
		SchemaVersion: "000029_new.sql",
		SHA256:        sha256HexBytes(newBytes),
		Source:        SourceGitHub,
		ReleaseURL:    "https://github.com/Mirai3103/open-pos/releases/tag/v1.3.0",
		StagedAt:      time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC),
		Dir:           stageDir,
		ExePath:       stagedExe,
	}

	runner := func(ctx context.Context, name string, args []string, env []string) ([]byte, error) {
		if len(args) == 1 && args[0] == "--version" {
			return []byte("open-pos v1.2.0 (commit old123, built 2026-12-01)\n"), nil
		}
		if len(args) == 1 && args[0] == "--schema-version" {
			return []byte("000028_init.sql\n"), nil
		}
		return nil, fmt.Errorf("unexpected cmd: %s %v", name, args)
	}
	return layout, st, runner
}

func TestJournalReadWriteAndHasRecoverable(t *testing.T) {
	root := t.TempDir()
	layout := workspace.NewLayout(root)

	if _, ok, err := ReadJournal(layout.UpdateJournalFile); err != nil || ok {
		t.Fatalf("ReadJournal(missing) = (_, %v, %v), want (_, false, nil)", ok, err)
	}
	if HasRecoverableJournal(layout) {
		t.Fatal("HasRecoverableJournal expected false when files missing")
	}

	want := Journal{
		Stage:               JournalSwapping,
		FromVersion:         "v1.2.0",
		ToVersion:           "v1.3.0",
		FromSchema:          "000028_init.sql",
		ToSchema:            "000029_new.sql",
		PreDBSchema:         "000028_init.sql",
		PreDBMigrationCount: 28,
		ServerExe:           layout.ServerExe,
		PrevExe:             layout.ServerPrevExe,
		StagedExe:           filepath.Join(layout.UpdatesDir, "v1.3.0", "open-pos.exe"),
		SafetyBackup:        filepath.Join(layout.BackupsDir, "openpos-20261216-100000-safety.opbak"),
	}
	if err := WriteJournal(layout.UpdateJournalFile, want); err != nil {
		t.Fatalf("WriteJournal error = %v", err)
	}

	got, ok, err := ReadJournal(layout.UpdateJournalFile)
	if err != nil || !ok {
		t.Fatalf("ReadJournal() = (%+v, %v, %v)", got, ok, err)
	}
	if got.UpdatedAt.IsZero() || got.UpdatedAt.Location() != time.UTC {
		t.Errorf("UpdatedAt = %v, want non-zero UTC time", got.UpdatedAt)
	}
	want.UpdatedAt = got.UpdatedAt
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ReadJournal mismatch:\ngot:  %+v\nwant: %+v", got, want)
	}

	// Missing ServerPrevExe -> false.
	if HasRecoverableJournal(layout) {
		t.Fatal("HasRecoverableJournal expected false without ServerPrevExe")
	}

	// ServerPrevExe as directory -> false.
	if err := os.MkdirAll(layout.ServerPrevExe, 0o755); err != nil {
		t.Fatal(err)
	}
	if HasRecoverableJournal(layout) {
		t.Fatal("HasRecoverableJournal expected false when ServerPrevExe is a directory")
	}
	_ = os.RemoveAll(layout.ServerPrevExe)

	// Regular ServerPrevExe -> true.
	if err := os.MkdirAll(filepath.Dir(layout.ServerPrevExe), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(layout.ServerPrevExe, []byte("old-exe"), 0o755); err != nil {
		t.Fatal(err)
	}
	if !HasRecoverableJournal(layout) {
		t.Fatal("HasRecoverableJournal expected true with valid journal and regular ServerPrevExe")
	}

	// Empty-stage JSON -> false.
	if err := os.WriteFile(layout.UpdateJournalFile, []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if HasRecoverableJournal(layout) {
		t.Fatal("HasRecoverableJournal expected false for empty stage JSON")
	}

	// Corrupt JSON -> ReadJournal errors and HasRecoverableJournal is false.
	if err := os.WriteFile(layout.UpdateJournalFile, []byte("{corrupt"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ReadJournal(layout.UpdateJournalFile); err == nil {
		t.Fatal("expected error reading corrupt journal")
	}
	if HasRecoverableJournal(layout) {
		t.Fatal("HasRecoverableJournal expected false for corrupt journal")
	}

	// Missing journal with ServerPrevExe present -> false.
	_ = os.Remove(layout.UpdateJournalFile)
	if HasRecoverableJournal(layout) {
		t.Fatal("HasRecoverableJournal expected false when journal removed")
	}
}

func TestEngineProbeInstalled(t *testing.T) {
	layout := workspace.NewLayout(t.TempDir())
	var cmds [][]string
	var sawDeadline bool
	runner := func(ctx context.Context, name string, args []string, env []string) ([]byte, error) {
		cmds = append(cmds, append([]string{name}, args...))
		if _, ok := ctx.Deadline(); ok {
			sawDeadline = true
		}
		if len(args) == 1 && args[0] == "--version" {
			return []byte("open-pos v1.4.0 (commit abc, built 2026-12-16)\n"), nil
		}
		if len(args) == 1 && args[0] == "--schema-version" {
			return []byte("000028_init.sql\n"), nil
		}
		return nil, fmt.Errorf("unexpected args: %v", args)
	}

	e := NewEngine(Deps{Layout: layout, Runner: runner})

	// When runningVersion is provided, skip --version probe but still probe --schema-version.
	ver, schema := e.ProbeInstalled(context.Background(), "1.4.0")
	if ver != "v1.4.0" || schema != "000028_init.sql" {
		t.Fatalf("ProbeInstalled(running) = (%q, %q), want (v1.4.0, 000028_init.sql)", ver, schema)
	}
	if len(cmds) != 1 || cmds[0][1] != "--schema-version" || !sawDeadline {
		t.Fatalf("expected only --schema-version with deadline, got %v (sawDeadline=%v)", cmds, sawDeadline)
	}

	// When runningVersion is empty, probe both --version and --schema-version.
	cmds = nil
	sawDeadline = false
	ver, schema = e.ProbeInstalled(context.Background(), "")
	if ver != "v1.4.0" || schema != "000028_init.sql" {
		t.Fatalf("ProbeInstalled(empty) = (%q, %q), want (v1.4.0, 000028_init.sql)", ver, schema)
	}
	if len(cmds) != 2 || !sawDeadline {
		t.Fatalf("expected 2 probes with deadline, got %v", cmds)
	}
}

func TestEngineCheckServerAndLauncherComparison(t *testing.T) {
	releaseHandler := func(tag, serverVer, launcherVer, etag string, notModified bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if notModified && r.Header.Get("If-None-Match") == etag {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.Header().Set("ETag", etag)
			w.Header().Set("Content-Type", "application/json")
			assets := []map[string]any{
				{"name": fmt.Sprintf("open-pos_%s_windows_amd64.zip", serverVer), "browser_download_url": "https://example.invalid/server.zip"},
				{"name": "SHA256SUMS.txt", "browser_download_url": "https://example.invalid/SHA256SUMS.txt"},
			}
			if launcherVer != "" {
				assets = append(assets, map[string]any{
					"name":                 fmt.Sprintf("open-pos-launcher_%s_windows_amd64.exe", launcherVer),
					"browser_download_url": "https://example.invalid/launcher.exe",
				})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name": tag,
				"body":     "Notes",
				"html_url": "https://github.com/Mirai3103/open-pos/releases/tag/" + tag,
				"assets":   assets,
			})
		}
	}

	runnerOf := func(ver, schema string) backup.CmdRunner {
		return func(ctx context.Context, name string, args []string, env []string) ([]byte, error) {
			if len(args) == 1 && args[0] == "--version" {
				return []byte("open-pos " + ver + " (commit abc)\n"), nil
			}
			return []byte(schema + "\n"), nil
		}
	}

	t.Run("incremental release v1.5.0 carrying server v1.4.0 and newer launcher v1.3.0", func(t *testing.T) {
		srv := httptest.NewServer(releaseHandler("v1.5.0", "v1.4.0", "v1.3.0", `"etag-150"`, false))
		defer srv.Close()

		e := NewEngine(Deps{
			Layout:          workspace.NewLayout(t.TempDir()),
			HTTP:            srv.Client(),
			Manifest:        provision.Manifest{GitHubAPIBase: srv.URL, GitHubOwner: "Mirai3103", GitHubRepo: "open-pos"},
			Runner:          runnerOf("v1.4.0", "000028_init.sql"),
			LauncherVersion: "v1.2.0",
		})

		got, err := e.Check(context.Background(), "", "")
		if err != nil {
			t.Fatalf("Check error = %v", err)
		}
		if !got.HasRelease || got.NotModified {
			t.Fatalf("unexpected flags: HasRelease=%v NotModified=%v", got.HasRelease, got.NotModified)
		}
		if got.ServerUpdateAvailable {
			t.Error("ServerUpdateAvailable = true, want false for carried-forward v1.4.0")
		}
		if !got.LauncherUpdateAvailable {
			t.Error("LauncherUpdateAvailable = false, want true (v1.3.0 > v1.2.0)")
		}
		if got.InstalledServerVersion != "v1.4.0" || got.InstalledServerSchema != "000028_init.sql" {
			t.Errorf("installed probe mismatch: %+v", got)
		}
	})

	t.Run("newer server version sets ServerUpdateAvailable", func(t *testing.T) {
		srv := httptest.NewServer(releaseHandler("v1.6.0", "v1.6.0", "v1.2.0", `"etag-160"`, false))
		defer srv.Close()

		e := NewEngine(Deps{
			Layout:          workspace.NewLayout(t.TempDir()),
			HTTP:            srv.Client(),
			Manifest:        provision.Manifest{GitHubAPIBase: srv.URL, GitHubOwner: "Mirai3103", GitHubRepo: "open-pos"},
			Runner:          runnerOf("v1.4.0", "000028_init.sql"),
			LauncherVersion: "v1.2.0",
		})

		got, err := e.Check(context.Background(), "v1.4.0", "")
		if err != nil {
			t.Fatalf("Check error = %v", err)
		}
		if !got.ServerUpdateAvailable {
			t.Error("ServerUpdateAvailable = false, want true (v1.6.0 > v1.4.0)")
		}
		if got.LauncherUpdateAvailable {
			t.Error("LauncherUpdateAvailable = true, want false (v1.2.0 == v1.2.0)")
		}
	})

	t.Run("dev server and 0.0.1 launcher suppress update flags while exposing Release", func(t *testing.T) {
		srv := httptest.NewServer(releaseHandler("v1.6.0", "v1.6.0", "v1.3.0", `"etag-dev"`, false))
		defer srv.Close()

		e := NewEngine(Deps{
			Layout:          workspace.NewLayout(t.TempDir()),
			HTTP:            srv.Client(),
			Manifest:        provision.Manifest{GitHubAPIBase: srv.URL, GitHubOwner: "Mirai3103", GitHubRepo: "open-pos"},
			Runner:          runnerOf("dev", "000028_init.sql"),
			LauncherVersion: "0.0.1",
		})

		got, err := e.Check(context.Background(), "", "")
		if err != nil {
			t.Fatalf("Check error = %v", err)
		}
		if !got.HasRelease || got.Release.ServerVersion != "v1.6.0" {
			t.Fatalf("expected HasRelease=true with Release populated, got %+v", got)
		}
		if got.ServerUpdateAvailable || got.LauncherUpdateAvailable {
			t.Errorf("expected both update flags false for dev builds, got server=%v launcher=%v", got.ServerUpdateAvailable, got.LauncherUpdateAvailable)
		}
		if got.InstalledServerVersion != "dev" {
			t.Errorf("InstalledServerVersion = %q, want dev", got.InstalledServerVersion)
		}
	})

	t.Run("304 Not Modified preserves installed info", func(t *testing.T) {
		srv := httptest.NewServer(releaseHandler("v1.6.0", "v1.6.0", "v1.3.0", `"etag-304"`, true))
		defer srv.Close()

		e := NewEngine(Deps{
			Layout:          workspace.NewLayout(t.TempDir()),
			HTTP:            srv.Client(),
			Manifest:        provision.Manifest{GitHubAPIBase: srv.URL, GitHubOwner: "Mirai3103", GitHubRepo: "open-pos"},
			Runner:          runnerOf("v1.4.0", "000028_init.sql"),
			LauncherVersion: "v1.2.0",
		})

		got, err := e.Check(context.Background(), "", `"etag-304"`)
		if err != nil {
			t.Fatalf("Check(304) error = %v", err)
		}
		if !got.NotModified || got.HasRelease {
			t.Fatalf("Check(304) = %+v, want NotModified=true HasRelease=false", got)
		}
		if got.InstalledServerVersion != "v1.4.0" || got.InstalledServerSchema != "000028_init.sql" {
			t.Errorf("Check(304) installed info missing: %+v", got)
		}
	})
}

func TestEngineStageReleaseAndLocalFile(t *testing.T) {
	t.Run("StageRelease prefers live DB schema and forwards progress", func(t *testing.T) {
		layout := workspace.NewLayout(t.TempDir())
		exeBytes := []byte("MZ-v1.5.0")
		zipBytes := buildTestZipBytes(t, map[string][]byte{"open-pos.exe": exeBytes})
		zipHash := sha256HexBytes(zipBytes)

		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/SHA256SUMS.txt":
				_, _ = fmt.Fprintf(w, "%s  open-pos_v1.5.0_windows_amd64.zip\n", zipHash)
			case "/open-pos_v1.5.0_windows_amd64.zip":
				w.Header().Set("Content-Length", fmt.Sprintf("%d", len(zipBytes)))
				_, _ = w.Write(zipBytes)
			}
		}))
		defer srv.Close()

		runner := func(ctx context.Context, name string, args []string, env []string) ([]byte, error) {
			if len(args) == 1 && args[0] == "--version" {
				return []byte("open-pos v1.5.0 (commit abc)\n"), nil
			}
			// Candidate claims schema 000029, installed binary claims 000028, but live DB has 000030!
			if strings.Contains(name, "updates") {
				return []byte("000029_candidate.sql\n"), nil
			}
			return []byte("000028_installed.sql\n"), nil
		}

		e := NewEngine(Deps{
			Layout:    layout,
			HTTP:      srv.Client(),
			Runner:    runner,
			Schema:    &fakeSchemaQuerier{defaultReply: schemaReply{schema: "000030_live.sql", count: 30}},
			FreeBytes: sufficientDisk(0),
		})

		rel := ReleaseInfo{
			TagName:           "v1.5.0",
			ServerVersion:     "v1.5.0",
			ServerArchiveName: "open-pos_v1.5.0_windows_amd64.zip",
			ServerArchiveURL:  srv.URL + "/open-pos_v1.5.0_windows_amd64.zip",
			ChecksumsURL:      srv.URL + "/SHA256SUMS.txt",
		}
		_, err := e.StageRelease(context.Background(), rel, nil)
		if !errors.Is(err, ErrSchemaDowngrade) {
			t.Fatalf("StageRelease() error = %v, want ErrSchemaDowngrade against live DB", err)
		}

		// When live DB is 000028 (or unreachable), staging succeeds and emits download progress.
		e.d.Schema = &fakeSchemaQuerier{defaultReply: schemaReply{err: errors.New("pg stopped")}}
		var stages []Stage
		st, err := e.StageRelease(context.Background(), rel, func(p Progress) {
			stages = append(stages, p.Stage)
		})
		if err != nil {
			t.Fatalf("StageRelease(ok) error = %v", err)
		}
		if st.Version != "v1.5.0" || len(stages) == 0 || stages[0] != StageDownload {
			t.Errorf("unexpected stage result st=%+v stages=%v", st, stages)
		}
	})

	t.Run("StageLocalFile resolves currentSchema from live DB", func(t *testing.T) {
		layout := workspace.NewLayout(t.TempDir())
		pkg := filepath.Join(t.TempDir(), "open-pos.exe")
		if err := os.WriteFile(pkg, []byte("local-exe"), 0o755); err != nil {
			t.Fatal(err)
		}
		runner := func(ctx context.Context, name string, args []string, env []string) ([]byte, error) {
			if len(args) == 1 && args[0] == "--version" {
				return []byte("open-pos v1.5.0 (commit local)\n"), nil
			}
			return []byte("000028_old.sql\n"), nil
		}
		e := NewEngine(Deps{
			Layout:    layout,
			Runner:    runner,
			Schema:    &fakeSchemaQuerier{defaultReply: schemaReply{schema: "000030_live.sql", count: 30}},
			FreeBytes: sufficientDisk(0),
		})
		if _, err := e.StageLocalFile(context.Background(), pkg); !errors.Is(err, ErrSchemaDowngrade) {
			t.Fatalf("StageLocalFile() error = %v, want ErrSchemaDowngrade", err)
		}
	})
}

func TestEngineApplyStagedHappyPath(t *testing.T) {
	oldBytes := []byte("old-server-v1.2.0")
	newBytes := []byte("new-server-v1.3.0")
	layout, st, runner := newApplyFixture(t, oldBytes, newBytes)

	// Pre-populate stale .prev, older staging dir, and stale failed.json to verify cleanup.
	if err := os.WriteFile(layout.ServerPrevExe, []byte("stale-prev"), 0o755); err != nil {
		t.Fatal(err)
	}
	oldStageDir := filepath.Join(layout.UpdatesDir, "v1.2.5")
	if err := os.MkdirAll(oldStageDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := WriteFailedMarker(layout.UpdatesDir, FailedMarker{Version: "v1.2.9", Error: "old err"}); err != nil {
		t.Fatal(err)
	}

	safetyPath := filepath.Join(layout.BackupsDir, "openpos-20261216-100000-safety.opbak")
	var events []string
	bc := &fakeBackupControl{
		createEntry: backup.Entry{Path: safetyPath, Kind: backup.KindSafety},
		onCreate: func() {
			events = append(events, "create_safety")
			// Journal must already be at JournalStarted when CreateSafety runs.
			j, ok, err := ReadJournal(layout.UpdateJournalFile)
			if err != nil || !ok || j.Stage != JournalStarted {
				t.Errorf("during CreateSafety journal = (%+v, %v, %v), want stage=started", j, ok, err)
			}
		},
	}
	sc := &fakeServiceControl{
		startResults: []startResult{{ver: "1.3.0", err: nil}}, // test normalized v-prefix tolerance
		onStop: func() {
			events = append(events, "stop_server")
			// Journal must already be at JournalSafetyDone when StopServer runs.
			j, ok, err := ReadJournal(layout.UpdateJournalFile)
			if err != nil || !ok || j.Stage != JournalSafetyDone || j.SafetyBackup != safetyPath {
				t.Errorf("during StopServer journal = (%+v, %v, %v), want safety_done", j, ok, err)
			}
		},
		onStart: func(n int) {
			events = append(events, fmt.Sprintf("start_server_%d", n))
			// Journal must be at JournalSwapped and ServerExe must contain new bytes when StartServer runs.
			j, ok, err := ReadJournal(layout.UpdateJournalFile)
			if err != nil || !ok || j.Stage != JournalSwapped {
				t.Errorf("during StartServer journal = (%+v, %v, %v), want swapped", j, ok, err)
			}
			gotExe, _ := os.ReadFile(layout.ServerExe)
			if string(gotExe) != string(newBytes) {
				t.Errorf("during StartServer ServerExe = %q, want %q", gotExe, newBytes)
			}
		},
	}
	sq := &fakeSchemaQuerier{defaultReply: schemaReply{schema: "000028_init.sql", count: 28}}

	e := NewEngine(Deps{
		Layout:   layout,
		Runner:   runner,
		Backup:   bc,
		Services: sc,
		Schema:   sq,
	})
	var journalStages []JournalStage
	e.writeJournal = func(path string, j Journal) error {
		journalStages = append(journalStages, j.Stage)
		if j.Stage == JournalSwapping {
			// Spec §6.2: JournalSwapping must be written BEFORE touching open-pos.exe.
			got, _ := os.ReadFile(layout.ServerExe)
			if string(got) != string(oldBytes) {
				t.Errorf("ServerExe modified before JournalSwapping written: got %q, want %q", got, oldBytes)
			}
		}
		return WriteJournal(path, j)
	}

	var stages []Stage
	res, err := e.ApplyStaged(context.Background(), st, func(p Progress) {
		stages = append(stages, p.Stage)
	})
	if err != nil {
		t.Fatalf("ApplyStaged() error = %v", err)
	}

	wantJournalStages := []JournalStage{
		JournalStarted,
		JournalSafetyDone,
		JournalSwapping,
		JournalSwapped,
		JournalCommitted,
	}
	if !reflect.DeepEqual(journalStages, wantJournalStages) {
		t.Errorf("journal stages = %v, want %v", journalStages, wantJournalStages)
	}

	if res.FromVersion != "v1.2.0" || res.ToVersion != "v1.3.0" || res.SafetyBackupPath != safetyPath || res.RolledBack || res.DBRestored {
		t.Errorf("unexpected ApplyResult: %+v", res)
	}
	wantEvents := []string{"create_safety", "stop_server", "start_server_1"}
	if !reflect.DeepEqual(events, wantEvents) {
		t.Errorf("event order = %v, want %v", events, wantEvents)
	}
	if !reflect.DeepEqual(sc.calls, []string{"ensure_pg", "stop_server", "start_server"}) {
		t.Errorf("service calls = %v", sc.calls)
	}
	gotExe, err := os.ReadFile(layout.ServerExe)
	if err != nil || string(gotExe) != string(newBytes) {
		t.Errorf("ServerExe after apply = (%q, %v), want %q", gotExe, err, newBytes)
	}
	if _, err := os.Stat(layout.ServerPrevExe); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected ServerPrevExe removed, err=%v", err)
	}
	if _, err := os.Stat(layout.UpdateJournalFile); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected update journal removed, err=%v", err)
	}
	if _, err := os.Stat(st.Dir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected staged dir removed, err=%v", err)
	}
	if _, err := os.Stat(oldStageDir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected older staged dir removed, err=%v", err)
	}
	if _, ok := ReadFailedMarker(layout.UpdatesDir); ok {
		t.Error("expected failed.json cleared on commit")
	}
	if len(stages) == 0 {
		t.Error("expected progress callbacks")
	}
}

func TestEngineApplyStagedTamperedBinaryAbortsUntouched(t *testing.T) {
	oldBytes := []byte("old-server-v1.2.0")
	newBytes := []byte("new-server-v1.3.0")
	layout, st, runner := newApplyFixture(t, oldBytes, newBytes)

	// Tamper with staged open-pos.exe after staging.
	if err := os.WriteFile(st.ExePath, []byte("corrupted-payload"), 0o755); err != nil {
		t.Fatal(err)
	}

	bc := &fakeBackupControl{}
	sc := &fakeServiceControl{}
	sq := &fakeSchemaQuerier{}

	e := NewEngine(Deps{
		Layout:   layout,
		Runner:   runner,
		Backup:   bc,
		Services: sc,
		Schema:   sq,
	})

	_, err := e.ApplyStaged(context.Background(), st, nil)
	if !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("ApplyStaged(tampered) error = %v, want ErrChecksumMismatch", err)
	}
	if len(bc.calls) != 0 || len(sc.calls) != 0 || sq.calls != 0 {
		t.Errorf("expected zero side effects before verification, got backup=%v svc=%v schema=%d", bc.calls, sc.calls, sq.calls)
	}
	if _, err := os.Stat(st.Dir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected corrupted stage dir %s deleted, err=%v", st.Dir, err)
	}
	gotExe, _ := os.ReadFile(layout.ServerExe)
	if string(gotExe) != string(oldBytes) {
		t.Errorf("live ServerExe altered: got %q, want %q", gotExe, oldBytes)
	}
	if _, ok, _ := ReadJournal(layout.UpdateJournalFile); ok {
		t.Error("expected no journal written")
	}
}

func TestEngineApplyStagedSafetyBackupFailsAbortsUntouched(t *testing.T) {
	oldBytes := []byte("old-server-v1.2.0")
	newBytes := []byte("new-server-v1.3.0")
	layout, st, runner := newApplyFixture(t, oldBytes, newBytes)

	bc := &fakeBackupControl{createErr: errors.New("pg_dump failed postgres://cafe:supersecret@127.0.0.1:5432/cafe")}
	sc := &fakeServiceControl{}
	sq := &fakeSchemaQuerier{defaultReply: schemaReply{schema: "000028_init.sql", count: 28}}

	e := NewEngine(Deps{
		Layout:   layout,
		Runner:   runner,
		Backup:   bc,
		Services: sc,
		Schema:   sq,
	})

	_, err := e.ApplyStaged(context.Background(), st, nil)
	if !errors.Is(err, ErrSafetyBackupFailed) {
		t.Fatalf("ApplyStaged() error = %v, want ErrSafetyBackupFailed", err)
	}
	if strings.Contains(err.Error(), "supersecret") {
		t.Errorf("expected secret redacted from error, got %q", err.Error())
	}
	for _, c := range sc.calls {
		if c == "stop_server" || c == "start_server" {
			t.Errorf("server must not be stopped or started when safety backup fails; calls=%v", sc.calls)
		}
	}
	if _, ok, _ := ReadJournal(layout.UpdateJournalFile); ok {
		t.Error("expected journal removed after safety backup failure")
	}
	gotExe, _ := os.ReadFile(layout.ServerExe)
	if string(gotExe) != string(oldBytes) {
		t.Errorf("live ServerExe altered: %q", gotExe)
	}
}

func TestEngineApplyStagedSchemaDowngradeAgainstLiveDB(t *testing.T) {
	oldBytes := []byte("old-server-v1.2.0")
	newBytes := []byte("new-server-v1.3.0")
	layout, st, runner := newApplyFixture(t, oldBytes, newBytes)

	bc := &fakeBackupControl{}
	sc := &fakeServiceControl{}
	sq := &fakeSchemaQuerier{defaultReply: schemaReply{schema: "000031_live_newer.sql", count: 31}}

	e := NewEngine(Deps{
		Layout:   layout,
		Runner:   runner,
		Backup:   bc,
		Services: sc,
		Schema:   sq,
	})

	_, err := e.ApplyStaged(context.Background(), st, nil)
	if !errors.Is(err, ErrSchemaDowngrade) {
		t.Fatalf("ApplyStaged() error = %v, want ErrSchemaDowngrade", err)
	}
	if len(bc.calls) != 0 {
		t.Errorf("expected CreateSafety not called, got %v", bc.calls)
	}
	for _, c := range sc.calls {
		if c == "stop_server" || c == "start_server" {
			t.Errorf("server must not be stopped on schema downgrade; calls=%v", sc.calls)
		}
	}
	if _, ok, _ := ReadJournal(layout.UpdateJournalFile); ok {
		t.Error("expected no journal written")
	}
}

func TestEngineApplyStagedMidSwapFailureRestoresPrevWithoutTouchingDB(t *testing.T) {
	oldBytes := []byte("old-server-v1.2.0")
	newBytes := []byte("new-server-v1.3.0")
	layout, st, runner := newApplyFixture(t, oldBytes, newBytes)

	safetyPath := filepath.Join(layout.BackupsDir, "safety.opbak")
	bc := &fakeBackupControl{createEntry: backup.Entry{Path: safetyPath}}
	sc := &fakeServiceControl{
		onStop: func() {
			// Simulate staged exe disappearing right before swap installs it.
			_ = os.Remove(st.ExePath)
		},
	}
	sq := &fakeSchemaQuerier{defaultReply: schemaReply{schema: "000028_init.sql", count: 28}}

	e := NewEngine(Deps{
		Layout:   layout,
		Runner:   runner,
		Backup:   bc,
		Services: sc,
		Schema:   sq,
	})

	res, err := e.ApplyStaged(context.Background(), st, nil)
	if err == nil {
		t.Fatal("expected swap error when staged binary vanished")
	}
	if res.DBRestored || len(bc.restorePaths) != 0 {
		t.Errorf("expected DB untouched on pre-start swap failure, got DBRestored=%v restorePaths=%v", res.DBRestored, bc.restorePaths)
	}
	gotExe, _ := os.ReadFile(layout.ServerExe)
	if string(gotExe) != string(oldBytes) {
		t.Errorf("expected ServerPrevExe restored back to ServerExe, got %q", gotExe)
	}
	if _, err := os.Stat(layout.ServerPrevExe); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected ServerPrevExe moved back, stat err=%v", err)
	}
	if _, ok, _ := ReadJournal(layout.UpdateJournalFile); ok {
		t.Error("expected journal removed after swap abort")
	}
	if _, ok := ReadFailedMarker(layout.UpdatesDir); ok {
		t.Error("expected no failed.json written when new binary never started")
	}
}

func TestEngineApplyStagedHealthFailsUnchangedSchemaFastRollback(t *testing.T) {
	oldBytes := []byte("old-server-v1.2.0")
	newBytes := []byte("new-server-v1.3.0")
	layout, st, runner := newApplyFixture(t, oldBytes, newBytes)

	safetyPath := filepath.Join(layout.BackupsDir, "safety.opbak")
	bc := &fakeBackupControl{createEntry: backup.Entry{Path: safetyPath}}
	sc := &fakeServiceControl{
		startResults: []startResult{
			{err: errors.New("health check timeout")}, // new binary fails
			{ver: "v1.2.0", err: nil},                 // fast-path old binary succeeds
		},
	}
	sq := &fakeSchemaQuerier{defaultReply: schemaReply{schema: "000028_init.sql", count: 28}}

	e := NewEngine(Deps{
		Layout:   layout,
		Runner:   runner,
		Backup:   bc,
		Services: sc,
		Schema:   sq,
		Now:      func() time.Time { return time.Date(2026, 12, 16, 11, 0, 0, 0, time.UTC) },
	})

	res, err := e.ApplyStaged(context.Background(), st, nil)
	if !errors.Is(err, ErrHealthCheckFailed) {
		t.Fatalf("ApplyStaged() error = %v, want wrapped ErrHealthCheckFailed", err)
	}
	if !res.RolledBack || res.DBRestored {
		t.Errorf("expected RolledBack=true DBRestored=false, got %+v", res)
	}
	if len(bc.restorePaths) != 0 {
		t.Errorf("expected RestoreSafety NOT called on fast-path rollback, got %v", bc.restorePaths)
	}
	if sc.startCount != 2 {
		t.Errorf("expected 2 StartServer calls (new + fast-path old), got %d", sc.startCount)
	}
	gotExe, _ := os.ReadFile(layout.ServerExe)
	if string(gotExe) != string(oldBytes) {
		t.Errorf("ServerExe = %q, want restored %q", gotExe, oldBytes)
	}
	if _, err := os.Stat(layout.ServerPrevExe); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected ServerPrevExe removed after restore, err=%v", err)
	}
	if _, ok, _ := ReadJournal(layout.UpdateJournalFile); ok {
		t.Error("expected journal removed after successful rollback")
	}
	if _, err := os.Stat(st.Dir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected failed stage dir removed, err=%v", err)
	}
	fm, ok := ReadFailedMarker(layout.UpdatesDir)
	if !ok || fm.Version != "v1.3.0" {
		t.Errorf("expected failed.json for v1.3.0, got (%+v, %v)", fm, ok)
	}
}

func TestEngineApplyStagedHealthFailsSchemaChangedRestoresDB(t *testing.T) {
	cases := []struct {
		name      string
		postReply schemaReply
	}{
		{
			name:      "max schema version increased",
			postReply: schemaReply{schema: "000029_new.sql", count: 29},
		},
		{
			name:      "migration count changed with same max",
			postReply: schemaReply{schema: "000028_init.sql", count: 29},
		},
		{
			name:      "schema query failed after crash",
			postReply: schemaReply{err: errors.New("db crashed")},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			oldBytes := []byte("old-server-v1.2.0")
			newBytes := []byte("new-server-v1.3.0")
			layout, st, runner := newApplyFixture(t, oldBytes, newBytes)

			safetyPath := filepath.Join(layout.BackupsDir, "safety.opbak")
			bc := &fakeBackupControl{createEntry: backup.Entry{Path: safetyPath}}
			sc := &fakeServiceControl{
				startResults: []startResult{{err: errors.New("crash after partial migration")}},
			}
			sq := &fakeSchemaQuerier{
				replies: []schemaReply{
					{schema: "000028_init.sql", count: 28},
					tc.postReply,
				},
			}

			e := NewEngine(Deps{
				Layout:   layout,
				Runner:   runner,
				Backup:   bc,
				Services: sc,
				Schema:   sq,
			})

			res, err := e.ApplyStaged(context.Background(), st, nil)
			if !errors.Is(err, ErrHealthCheckFailed) {
				t.Fatalf("ApplyStaged() error = %v, want wrapped ErrHealthCheckFailed", err)
			}
			if !res.RolledBack || !res.DBRestored {
				t.Errorf("expected RolledBack=true DBRestored=true, got %+v", res)
			}
			if !reflect.DeepEqual(bc.restorePaths, []string{safetyPath}) {
				t.Errorf("RestoreSafety paths = %v, want [%s]", bc.restorePaths, safetyPath)
			}
			if sc.startCount != 1 {
				t.Errorf("expected StartServer called once (RestoreSafety owns restart), got %d", sc.startCount)
			}
			gotExe, _ := os.ReadFile(layout.ServerExe)
			if string(gotExe) != string(oldBytes) {
				t.Errorf("ServerExe = %q, want %q", gotExe, oldBytes)
			}
			if _, ok, _ := ReadJournal(layout.UpdateJournalFile); ok {
				t.Error("expected journal removed")
			}
			if _, ok := ReadFailedMarker(layout.UpdatesDir); !ok {
				t.Error("expected failed.json written")
			}
		})
	}
}

func TestEngineApplyStagedFastRollbackFailsFallsBackToDBRestore(t *testing.T) {
	oldBytes := []byte("old-server-v1.2.0")
	newBytes := []byte("new-server-v1.3.0")
	layout, st, runner := newApplyFixture(t, oldBytes, newBytes)

	safetyPath := filepath.Join(layout.BackupsDir, "safety.opbak")
	bc := &fakeBackupControl{createEntry: backup.Entry{Path: safetyPath}}
	sc := &fakeServiceControl{
		startResults: []startResult{
			{err: errors.New("new binary failed")},
			{err: errors.New("old binary failed on fast path")},
		},
	}
	sq := &fakeSchemaQuerier{defaultReply: schemaReply{schema: "000028_init.sql", count: 28}}

	e := NewEngine(Deps{
		Layout:   layout,
		Runner:   runner,
		Backup:   bc,
		Services: sc,
		Schema:   sq,
	})

	res, err := e.ApplyStaged(context.Background(), st, nil)
	if !errors.Is(err, ErrHealthCheckFailed) {
		t.Fatalf("ApplyStaged() error = %v, want wrapped ErrHealthCheckFailed", err)
	}
	if !res.RolledBack || !res.DBRestored {
		t.Errorf("expected RolledBack=true DBRestored=true, got %+v", res)
	}
	if !reflect.DeepEqual(bc.restorePaths, []string{safetyPath}) {
		t.Errorf("RestoreSafety paths = %v, want [%s]", bc.restorePaths, safetyPath)
	}
}

func TestEngineApplyStagedWrongHealthVersionTriggersRollback(t *testing.T) {
	oldBytes := []byte("old-server-v1.2.0")
	newBytes := []byte("new-server-v1.3.0")
	layout, st, runner := newApplyFixture(t, oldBytes, newBytes)

	safetyPath := filepath.Join(layout.BackupsDir, "safety.opbak")
	bc := &fakeBackupControl{createEntry: backup.Entry{Path: safetyPath}}
	sc := &fakeServiceControl{
		startResults: []startResult{
			{ver: "v1.1.0", err: nil}, // healthy but wrong version!
			{ver: "v1.2.0", err: nil}, // fast rollback old binary
		},
	}
	sq := &fakeSchemaQuerier{defaultReply: schemaReply{schema: "000028_init.sql", count: 28}}

	e := NewEngine(Deps{
		Layout:   layout,
		Runner:   runner,
		Backup:   bc,
		Services: sc,
		Schema:   sq,
	})

	res, err := e.ApplyStaged(context.Background(), st, nil)
	if !errors.Is(err, ErrHealthCheckFailed) || !errors.Is(err, ErrVersionMismatch) {
		t.Fatalf("ApplyStaged(wrong version) error = %v, want ErrHealthCheckFailed & ErrVersionMismatch", err)
	}
	if !res.RolledBack || res.DBRestored {
		t.Errorf("expected RolledBack=true DBRestored=false, got %+v", res)
	}
	gotExe, _ := os.ReadFile(layout.ServerExe)
	if string(gotExe) != string(oldBytes) {
		t.Errorf("ServerExe = %q, want %q", gotExe, oldBytes)
	}
	if _, ok := ReadFailedMarker(layout.UpdatesDir); !ok {
		t.Error("expected failed.json written on version mismatch rollback")
	}

	t.Run("empty health version or dev staged version skips mismatch check", func(t *testing.T) {
		for _, tc := range []struct {
			name      string
			stagedVer string
			healthVer string
		}{
			{name: "empty health version", stagedVer: "v1.3.0", healthVer: ""},
			{name: "dev staged version", stagedVer: "dev", healthVer: "v1.2.0"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				oldB := []byte("old")
				newB := []byte("new")
				l, s, r := newApplyFixture(t, oldB, newB)
				s.Version = tc.stagedVer
				b := &fakeBackupControl{createEntry: backup.Entry{Path: filepath.Join(l.BackupsDir, "s.opbak")}}
				svc := &fakeServiceControl{startResults: []startResult{{ver: tc.healthVer, err: nil}}}
				q := &fakeSchemaQuerier{defaultReply: schemaReply{schema: "000028_init.sql", count: 28}}
				eng := NewEngine(Deps{Layout: l, Runner: r, Backup: b, Services: svc, Schema: q})

				applyRes, applyErr := eng.ApplyStaged(context.Background(), s, nil)
				if applyErr != nil || applyRes.RolledBack {
					t.Fatalf("ApplyStaged() = (%+v, %v), want clean commit", applyRes, applyErr)
				}
			})
		}
	})
}

func TestCopyToTempAndRename(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.exe")
	dstDir := filepath.Join(dir, "server")
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(dstDir, "open-pos.exe")
	payload := []byte("copied-binary-payload")
	if err := os.WriteFile(src, payload, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := copyToTempAndRename(src, dst); err != nil {
		t.Fatalf("copyToTempAndRename error = %v", err)
	}
	got, err := os.ReadFile(dst)
	if err != nil || string(got) != string(payload) {
		t.Fatalf("dst = (%q, %v), want %q", got, err, payload)
	}
	entries, _ := os.ReadDir(dstDir)
	if len(entries) != 1 || entries[0].Name() != "open-pos.exe" {
		t.Errorf("expected no leftover temp files in dstDir, got %d entries", len(entries))
	}
	if err := copyToTempAndRename(filepath.Join(dir, "missing.exe"), dst); err == nil {
		t.Fatal("expected error for missing source file")
	}
}

func TestEngineApplyStagedRollbackFailureKeepsJournal(t *testing.T) {
	oldBytes := []byte("old-server-v1.2.0")
	newBytes := []byte("new-server-v1.3.0")
	layout, st, runner := newApplyFixture(t, oldBytes, newBytes)

	safetyPath := filepath.Join(layout.BackupsDir, "openpos-20261216-safety.opbak")
	bc := &fakeBackupControl{
		createEntry: backup.Entry{Path: safetyPath},
		restoreErr:  errors.New("pg_restore crashed postgres://cafe:topsecret@127.0.0.1:5432/cafe"),
	}
	sc := &fakeServiceControl{
		startResults: []startResult{{err: errors.New("new failed")}},
	}
	sq := &fakeSchemaQuerier{
		replies: []schemaReply{
			{schema: "000028_init.sql", count: 28},
			{schema: "000029_new.sql", count: 29},
		},
	}

	e := NewEngine(Deps{
		Layout:   layout,
		Runner:   runner,
		Backup:   bc,
		Services: sc,
		Schema:   sq,
	})

	res, err := e.ApplyStaged(context.Background(), st, nil)
	if !errors.Is(err, ErrRollbackFailed) {
		t.Fatalf("ApplyStaged() error = %v, want ErrRollbackFailed", err)
	}
	if res.RolledBack {
		t.Errorf("expected RolledBack=false when rollback failed")
	}
	if !strings.Contains(err.Error(), safetyPath) {
		t.Errorf("expected ErrRollbackFailed to include safety backup path %q, got %q", safetyPath, err.Error())
	}
	if strings.Contains(err.Error(), "topsecret") {
		t.Errorf("expected secret redacted, got %q", err.Error())
	}
	if _, ok, jerr := ReadJournal(layout.UpdateJournalFile); jerr != nil || !ok {
		t.Errorf("expected journal KEPT on disk when rollback fails, got ok=%v err=%v", ok, jerr)
	}
}

func TestEngineRecoverInterruptedAllStages(t *testing.T) {
	t.Run("no journal delegates to backup", func(t *testing.T) {
		layout := workspace.NewLayout(t.TempDir())
		bc := &fakeBackupControl{recoverOutcome: backup.RecoveryCleaned}
		e := NewEngine(Deps{Layout: layout, Backup: bc, Services: &fakeServiceControl{}, Schema: &fakeSchemaQuerier{}})

		out, err := e.RecoverInterrupted(context.Background())
		if err != nil || out != RecoveryNone {
			t.Fatalf("RecoverInterrupted() = (%v, %v), want (RecoveryNone, nil)", out, err)
		}
		if !reflect.DeepEqual(bc.calls, []string{"recover_backup"}) {
			t.Errorf("backup calls = %v", bc.calls)
		}
	})

	for _, stage := range []JournalStage{JournalStarted, JournalSafetyDone} {
		t.Run("stage "+string(stage)+" cleans journal", func(t *testing.T) {
			layout := workspace.NewLayout(t.TempDir())
			if err := os.MkdirAll(layout.ServerDir, 0o755); err != nil {
				t.Fatal(err)
			}
			_ = os.WriteFile(layout.ServerExe, []byte("current-exe"), 0o755)
			_ = WriteJournal(layout.UpdateJournalFile, Journal{
				Stage:     stage,
				ToVersion: "v1.3.0",
				ServerExe: layout.ServerExe,
				PrevExe:   layout.ServerPrevExe,
			})

			bc := &fakeBackupControl{recoverOutcome: backup.RecoveryNone}
			e := NewEngine(Deps{Layout: layout, Backup: bc, Services: &fakeServiceControl{}, Schema: &fakeSchemaQuerier{}})

			out, err := e.RecoverInterrupted(context.Background())
			if err != nil || out != RecoveryCleaned {
				t.Fatalf("RecoverInterrupted(%s) = (%v, %v), want (RecoveryCleaned, nil)", stage, out, err)
			}
			if _, ok, _ := ReadJournal(layout.UpdateJournalFile); ok {
				t.Error("expected journal removed")
			}
			if _, ok := ReadFailedMarker(layout.UpdatesDir); ok {
				t.Error("expected no failed.json")
			}
			if len(bc.restorePaths) != 0 || !reflect.DeepEqual(bc.calls, []string{"recover_backup"}) {
				t.Errorf("unexpected backup calls = %v", bc.calls)
			}
		})
	}

	t.Run("swapping with missing open-pos.exe restores prev without failed.json or DB restore", func(t *testing.T) {
		layout := workspace.NewLayout(t.TempDir())
		if err := os.MkdirAll(layout.ServerDir, 0o755); err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(layout.ServerPrevExe, []byte("old-server-bytes"), 0o755)
		_ = WriteJournal(layout.UpdateJournalFile, Journal{
			Stage:        JournalSwapping,
			FromVersion:  "v1.2.0",
			ToVersion:    "v1.3.0",
			ServerExe:    layout.ServerExe,
			PrevExe:      layout.ServerPrevExe,
			SafetyBackup: filepath.Join(layout.BackupsDir, "safety.opbak"),
		})

		bc := &fakeBackupControl{recoverOutcome: backup.RecoveryNone}
		sc := &fakeServiceControl{}
		sq := &fakeSchemaQuerier{}
		e := NewEngine(Deps{Layout: layout, Backup: bc, Services: sc, Schema: sq})

		out, err := e.RecoverInterrupted(context.Background())
		if err != nil || out != RecoveryRestoredBinary {
			t.Fatalf("RecoverInterrupted(swapping) = (%v, %v), want (RecoveryRestoredBinary, nil)", out, err)
		}
		gotExe, _ := os.ReadFile(layout.ServerExe)
		if string(gotExe) != "old-server-bytes" {
			t.Errorf("ServerExe = %q, want old-server-bytes", gotExe)
		}
		if _, err := os.Stat(layout.ServerPrevExe); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("expected ServerPrevExe removed, err=%v", err)
		}
		if _, ok := ReadFailedMarker(layout.UpdatesDir); ok {
			t.Error("expected NO failed.json on power loss during swap")
		}
		if _, ok, _ := ReadJournal(layout.UpdateJournalFile); ok {
			t.Error("expected journal removed")
		}
		if len(bc.restorePaths) != 0 || len(sc.calls) != 0 || sq.calls != 0 {
			t.Errorf("expected no DB/service/restore operations, got restore=%v svc=%v schema=%d", bc.restorePaths, sc.calls, sq.calls)
		}
	})

	t.Run("swapping before prev existed keeps existing open-pos.exe", func(t *testing.T) {
		layout := workspace.NewLayout(t.TempDir())
		if err := os.MkdirAll(layout.ServerDir, 0o755); err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(layout.ServerExe, []byte("intact-old-exe"), 0o755)
		_ = WriteJournal(layout.UpdateJournalFile, Journal{
			Stage:     JournalSwapping,
			ServerExe: layout.ServerExe,
			PrevExe:   layout.ServerPrevExe,
		})

		bc := &fakeBackupControl{recoverOutcome: backup.RecoveryNone}
		e := NewEngine(Deps{Layout: layout, Backup: bc, Services: &fakeServiceControl{}, Schema: &fakeSchemaQuerier{}})

		out, err := e.RecoverInterrupted(context.Background())
		if err != nil || out != RecoveryRestoredBinary {
			t.Fatalf("RecoverInterrupted(swapping-no-prev) = (%v, %v)", out, err)
		}
		gotExe, _ := os.ReadFile(layout.ServerExe)
		if string(gotExe) != "intact-old-exe" {
			t.Errorf("ServerExe = %q, want intact-old-exe", gotExe)
		}
	})

	t.Run("committed cleans prev, staging, and journal", func(t *testing.T) {
		layout := workspace.NewLayout(t.TempDir())
		if err := os.MkdirAll(layout.ServerDir, 0o755); err != nil {
			t.Fatal(err)
		}
		stageDir := filepath.Join(layout.UpdatesDir, "v1.3.0")
		_ = os.MkdirAll(stageDir, 0o755)
		_ = os.WriteFile(filepath.Join(stageDir, "open-pos.exe"), []byte("new"), 0o755)
		_ = os.WriteFile(layout.ServerExe, []byte("new"), 0o755)
		_ = os.WriteFile(layout.ServerPrevExe, []byte("old"), 0o755)
		_ = WriteJournal(layout.UpdateJournalFile, Journal{
			Stage:     JournalCommitted,
			ServerExe: layout.ServerExe,
			PrevExe:   layout.ServerPrevExe,
		})

		bc := &fakeBackupControl{recoverOutcome: backup.RecoveryNone}
		e := NewEngine(Deps{Layout: layout, Backup: bc, Services: &fakeServiceControl{}, Schema: &fakeSchemaQuerier{}})

		out, err := e.RecoverInterrupted(context.Background())
		if err != nil || out != RecoveryCompleted {
			t.Fatalf("RecoverInterrupted(committed) = (%v, %v), want (RecoveryCompleted, nil)", out, err)
		}
		if _, err := os.Stat(layout.ServerPrevExe); !errors.Is(err, os.ErrNotExist) {
			t.Error("expected ServerPrevExe deleted")
		}
		if _, err := os.Stat(stageDir); !errors.Is(err, os.ErrNotExist) {
			t.Error("expected stage dir cleaned")
		}
		if _, ok, _ := ReadJournal(layout.UpdateJournalFile); ok {
			t.Error("expected journal removed")
		}
	})

	t.Run("swapped + backup RecoveryCompleted cleans staging and journal without RestoreSafety", func(t *testing.T) {
		layout := workspace.NewLayout(t.TempDir())
		if err := os.MkdirAll(layout.ServerDir, 0o755); err != nil {
			t.Fatal(err)
		}
		stageDir := filepath.Join(layout.UpdatesDir, "v1.3.0")
		_ = os.MkdirAll(stageDir, 0o755)
		_ = os.WriteFile(filepath.Join(stageDir, "open-pos.exe"), []byte("new"), 0o755)
		_ = os.WriteFile(layout.ServerExe, []byte("failed-new"), 0o755)
		_ = os.WriteFile(layout.ServerPrevExe, []byte("old-exe"), 0o755)
		_ = WriteJournal(layout.UpdateJournalFile, Journal{
			Stage:        JournalSwapped,
			ToVersion:    "v1.3.0",
			ServerExe:    layout.ServerExe,
			PrevExe:      layout.ServerPrevExe,
			StagedExe:    filepath.Join(stageDir, "open-pos.exe"),
			SafetyBackup: filepath.Join(layout.BackupsDir, "safety.opbak"),
		})

		bc := &fakeBackupControl{recoverOutcome: backup.RecoveryCompleted}
		sc := &fakeServiceControl{}
		e := NewEngine(Deps{Layout: layout, Backup: bc, Services: sc, Schema: &fakeSchemaQuerier{}})

		out, err := e.RecoverInterrupted(context.Background())
		if err != nil || out != RecoveryCompleted {
			t.Fatalf("RecoverInterrupted() = (%v, %v), want (RecoveryCompleted, nil)", out, err)
		}
		gotExe, _ := os.ReadFile(layout.ServerExe)
		if string(gotExe) != "old-exe" {
			t.Errorf("ServerExe = %q, want old-exe", gotExe)
		}
		if len(bc.restorePaths) != 0 {
			t.Errorf("expected no RestoreSafety call when backup already RecoveryCompleted, got %v", bc.restorePaths)
		}
		if _, err := os.Stat(stageDir); !errors.Is(err, os.ErrNotExist) {
			t.Error("expected staging cleaned")
		}
		if _, ok, _ := ReadJournal(layout.UpdateJournalFile); ok {
			t.Error("expected journal removed")
		}
	})

	t.Run("swapped + backup RecoveryRolledBack with drifted schema re-runs RestoreSafety", func(t *testing.T) {
		layout := workspace.NewLayout(t.TempDir())
		if err := os.MkdirAll(layout.ServerDir, 0o755); err != nil {
			t.Fatal(err)
		}
		stageDir := filepath.Join(layout.UpdatesDir, "v1.3.0")
		_ = os.MkdirAll(stageDir, 0o755)
		stagedExe := filepath.Join(stageDir, "open-pos.exe")
		_ = os.WriteFile(stagedExe, []byte("new"), 0o755)
		_ = os.WriteFile(layout.ServerExe, []byte("failed-new"), 0o755)
		_ = os.WriteFile(layout.ServerPrevExe, []byte("old-exe"), 0o755)

		safetyPath := filepath.Join(layout.BackupsDir, "safety.opbak")
		_ = WriteJournal(layout.UpdateJournalFile, Journal{
			Stage:               JournalSwapped,
			FromVersion:         "v1.2.0",
			ToVersion:           "v1.3.0",
			PreDBSchema:         "000028_init.sql",
			PreDBMigrationCount: 28,
			ServerExe:           layout.ServerExe,
			PrevExe:             layout.ServerPrevExe,
			StagedExe:           stagedExe,
			SafetyBackup:        safetyPath,
		})

		var callOrder []string
		bc := &fakeBackupControl{
			recoverOutcome: backup.RecoveryRolledBack,
			onRecover: func() {
				callOrder = append(callOrder, "recover_backup")
				// Binary must already be restored BEFORE Backup.RecoverInterrupted runs.
				if got, _ := os.ReadFile(layout.ServerExe); string(got) != "old-exe" {
					t.Errorf("during Backup.RecoverInterrupted ServerExe = %q, want old-exe", got)
				}
			},
			onRestore: func() {
				callOrder = append(callOrder, "restore_safety")
			},
		}
		sc := &fakeServiceControl{}
		sq := &fakeSchemaQuerier{defaultReply: schemaReply{schema: "000029_partial.sql", count: 29}}
		e := NewEngine(Deps{Layout: layout, Backup: bc, Services: sc, Schema: sq})

		out, err := e.RecoverInterrupted(context.Background())
		if err != nil || out != RecoveryRolledBack {
			t.Fatalf("RecoverInterrupted() = (%v, %v), want (RecoveryRolledBack, nil)", out, err)
		}
		if !reflect.DeepEqual(callOrder, []string{"recover_backup", "restore_safety"}) {
			t.Errorf("callOrder = %v, want [recover_backup restore_safety]", callOrder)
		}
		if !reflect.DeepEqual(bc.restorePaths, []string{safetyPath}) {
			t.Errorf("RestoreSafety paths = %v, want [%s]", bc.restorePaths, safetyPath)
		}
		fm, ok := ReadFailedMarker(layout.UpdatesDir)
		if !ok || fm.Version != "v1.3.0" {
			t.Errorf("expected failed.json for v1.3.0, got (%+v, %v)", fm, ok)
		}
		if _, err := os.Stat(stageDir); !errors.Is(err, os.ErrNotExist) {
			t.Error("expected failed stage dir deleted")
		}
		if _, ok, _ := ReadJournal(layout.UpdateJournalFile); ok {
			t.Error("expected journal removed")
		}
	})

	t.Run("swapped + backup RecoveryNone with unchanged schema uses fast-path StartServer", func(t *testing.T) {
		layout := workspace.NewLayout(t.TempDir())
		if err := os.MkdirAll(layout.ServerDir, 0o755); err != nil {
			t.Fatal(err)
		}
		stageDir := filepath.Join(layout.UpdatesDir, "v1.3.0")
		_ = os.MkdirAll(stageDir, 0o755)
		stagedExe := filepath.Join(stageDir, "open-pos.exe")
		_ = os.WriteFile(stagedExe, []byte("new"), 0o755)
		_ = os.WriteFile(layout.ServerExe, []byte("failed-new"), 0o755)
		_ = os.WriteFile(layout.ServerPrevExe, []byte("old-exe"), 0o755)

		_ = WriteJournal(layout.UpdateJournalFile, Journal{
			Stage:               JournalSwapped,
			FromVersion:         "v1.2.0",
			ToVersion:           "v1.3.0",
			PreDBSchema:         "000028_init.sql",
			PreDBMigrationCount: 28,
			ServerExe:           layout.ServerExe,
			PrevExe:             layout.ServerPrevExe,
			StagedExe:           stagedExe,
			SafetyBackup:        filepath.Join(layout.BackupsDir, "safety.opbak"),
		})

		bc := &fakeBackupControl{recoverOutcome: backup.RecoveryNone}
		sc := &fakeServiceControl{startResults: []startResult{{ver: "v1.2.0", err: nil}}}
		sq := &fakeSchemaQuerier{defaultReply: schemaReply{schema: "000028_init.sql", count: 28}}
		e := NewEngine(Deps{Layout: layout, Backup: bc, Services: sc, Schema: sq})

		out, err := e.RecoverInterrupted(context.Background())
		if err != nil || out != RecoveryRolledBack {
			t.Fatalf("RecoverInterrupted() = (%v, %v), want (RecoveryRolledBack, nil)", out, err)
		}
		if len(bc.restorePaths) != 0 {
			t.Errorf("expected no RestoreSafety call on fast path, got %v", bc.restorePaths)
		}
		if sc.startCount != 1 {
			t.Errorf("expected 1 StartServer call, got %d", sc.startCount)
		}
		if _, ok := ReadFailedMarker(layout.UpdatesDir); !ok {
			t.Error("expected failed.json written")
		}
		if _, ok, _ := ReadJournal(layout.UpdateJournalFile); ok {
			t.Error("expected journal removed")
		}
	})

	t.Run("swapped + backup error keeps journal", func(t *testing.T) {
		layout := workspace.NewLayout(t.TempDir())
		if err := os.MkdirAll(layout.ServerDir, 0o755); err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(layout.ServerExe, []byte("new"), 0o755)
		_ = os.WriteFile(layout.ServerPrevExe, []byte("old"), 0o755)
		_ = WriteJournal(layout.UpdateJournalFile, Journal{
			Stage:        JournalSwapped,
			ServerExe:    layout.ServerExe,
			PrevExe:      layout.ServerPrevExe,
			SafetyBackup: filepath.Join(layout.BackupsDir, "safety.opbak"),
		})

		bc := &fakeBackupControl{recoverErr: errors.New("backup recovery error")}
		e := NewEngine(Deps{Layout: layout, Backup: bc, Services: &fakeServiceControl{}, Schema: &fakeSchemaQuerier{}})

		if _, err := e.RecoverInterrupted(context.Background()); err == nil {
			t.Fatal("expected error when Backup.RecoverInterrupted fails")
		}
		if _, ok, _ := ReadJournal(layout.UpdateJournalFile); !ok {
			t.Error("expected journal kept when recovery fails")
		}
	})

	t.Run("swapped + backup RecoveryCleaned with drifted schema runs RestoreSafety", func(t *testing.T) {
		layout := workspace.NewLayout(t.TempDir())
		_ = os.MkdirAll(layout.ServerDir, 0o755)
		_ = os.WriteFile(layout.ServerExe, []byte("failed-new"), 0o755)
		_ = os.WriteFile(layout.ServerPrevExe, []byte("old-exe"), 0o755)
		safetyPath := filepath.Join(layout.BackupsDir, "safety.opbak")
		_ = WriteJournal(layout.UpdateJournalFile, Journal{
			Stage:               JournalSwapped,
			ToVersion:           "v1.3.0",
			PreDBSchema:         "000028_init.sql",
			PreDBMigrationCount: 28,
			ServerExe:           layout.ServerExe,
			PrevExe:             layout.ServerPrevExe,
			SafetyBackup:        safetyPath,
		})

		bc := &fakeBackupControl{recoverOutcome: backup.RecoveryCleaned}
		sq := &fakeSchemaQuerier{defaultReply: schemaReply{schema: "000029_partial.sql", count: 29}}
		e := NewEngine(Deps{Layout: layout, Backup: bc, Services: &fakeServiceControl{}, Schema: sq})

		out, err := e.RecoverInterrupted(context.Background())
		if err != nil || out != RecoveryRolledBack {
			t.Fatalf("RecoverInterrupted() = (%v, %v), want (RecoveryRolledBack, nil)", out, err)
		}
		if !reflect.DeepEqual(bc.restorePaths, []string{safetyPath}) {
			t.Errorf("RestoreSafety paths = %v, want [%s]", bc.restorePaths, safetyPath)
		}
		if _, ok, _ := ReadJournal(layout.UpdateJournalFile); ok {
			t.Error("expected journal removed")
		}
	})

	t.Run("swapped + unchanged schema fast-start failure falls back to RestoreSafety", func(t *testing.T) {
		layout := workspace.NewLayout(t.TempDir())
		_ = os.MkdirAll(layout.ServerDir, 0o755)
		_ = os.WriteFile(layout.ServerExe, []byte("failed-new"), 0o755)
		_ = os.WriteFile(layout.ServerPrevExe, []byte("old-exe"), 0o755)
		safetyPath := filepath.Join(layout.BackupsDir, "safety.opbak")
		_ = WriteJournal(layout.UpdateJournalFile, Journal{
			Stage:               JournalSwapped,
			ToVersion:           "v1.3.0",
			PreDBSchema:         "000028_init.sql",
			PreDBMigrationCount: 28,
			ServerExe:           layout.ServerExe,
			PrevExe:             layout.ServerPrevExe,
			SafetyBackup:        safetyPath,
		})

		bc := &fakeBackupControl{recoverOutcome: backup.RecoveryNone}
		sc := &fakeServiceControl{startResults: []startResult{{err: errors.New("old binary failed")}}}
		sq := &fakeSchemaQuerier{defaultReply: schemaReply{schema: "000028_init.sql", count: 28}}
		e := NewEngine(Deps{Layout: layout, Backup: bc, Services: sc, Schema: sq})

		out, err := e.RecoverInterrupted(context.Background())
		if err != nil || out != RecoveryRolledBack {
			t.Fatalf("RecoverInterrupted() = (%v, %v), want (RecoveryRolledBack, nil)", out, err)
		}
		if !reflect.DeepEqual(bc.restorePaths, []string{safetyPath}) {
			t.Errorf("RestoreSafety paths = %v, want [%s]", bc.restorePaths, safetyPath)
		}
	})

	t.Run("swapped + RestoreSafety failure keeps journal and returns ErrRollbackFailed", func(t *testing.T) {
		layout := workspace.NewLayout(t.TempDir())
		_ = os.MkdirAll(layout.ServerDir, 0o755)
		_ = os.WriteFile(layout.ServerExe, []byte("failed-new"), 0o755)
		_ = os.WriteFile(layout.ServerPrevExe, []byte("old-exe"), 0o755)
		safetyPath := filepath.Join(layout.BackupsDir, "safety.opbak")
		_ = WriteJournal(layout.UpdateJournalFile, Journal{
			Stage:               JournalSwapped,
			ToVersion:           "v1.3.0",
			PreDBSchema:         "000028_init.sql",
			PreDBMigrationCount: 28,
			ServerExe:           layout.ServerExe,
			PrevExe:             layout.ServerPrevExe,
			SafetyBackup:        safetyPath,
		})

		bc := &fakeBackupControl{
			recoverOutcome: backup.RecoveryRolledBack,
			restoreErr:     errors.New("restore error postgres://u:secretpw@127.0.0.1/db"),
		}
		sq := &fakeSchemaQuerier{defaultReply: schemaReply{schema: "000029_new.sql", count: 29}}
		e := NewEngine(Deps{Layout: layout, Backup: bc, Services: &fakeServiceControl{}, Schema: sq})

		out, err := e.RecoverInterrupted(context.Background())
		if !errors.Is(err, ErrRollbackFailed) || out != RecoveryNone {
			t.Fatalf("RecoverInterrupted() = (%v, %v), want (RecoveryNone, ErrRollbackFailed)", out, err)
		}
		if !strings.Contains(err.Error(), safetyPath) || strings.Contains(err.Error(), "secretpw") {
			t.Errorf("unexpected error formatting: %q", err.Error())
		}
		if _, ok, _ := ReadJournal(layout.UpdateJournalFile); !ok {
			t.Error("expected journal kept when recovery rollback fails")
		}
	})

	t.Run("unknown journal stage returns error and keeps journal", func(t *testing.T) {
		layout := workspace.NewLayout(t.TempDir())
		_ = WriteJournal(layout.UpdateJournalFile, Journal{Stage: JournalStage("bogus")})
		e := NewEngine(Deps{Layout: layout, Backup: &fakeBackupControl{}})
		if _, err := e.RecoverInterrupted(context.Background()); err == nil {
			t.Fatal("expected error for unknown journal stage")
		}
		if _, ok, _ := ReadJournal(layout.UpdateJournalFile); !ok {
			t.Error("expected journal kept on unknown stage")
		}
	})
}

func TestEngineApplyStagedRefusesUnresolvedJournals(t *testing.T) {
	t.Run("refuses valid unresolved update journal without overwriting", func(t *testing.T) {
		oldBytes := []byte("old-server-v1.2.0")
		newBytes := []byte("new-server-v1.3.0")
		layout, st, runner := newApplyFixture(t, oldBytes, newBytes)

		safetyPath := filepath.Join(layout.BackupsDir, "safety-keep.opbak")
		if err := WriteJournal(layout.UpdateJournalFile, Journal{
			Stage:               JournalSwapped,
			FromVersion:         "v1.2.0",
			ToVersion:           "v1.3.0",
			PreDBSchema:         "000028_init.sql",
			PreDBMigrationCount: 28,
			ServerExe:           layout.ServerExe,
			PrevExe:             layout.ServerPrevExe,
			SafetyBackup:        safetyPath,
		}); err != nil {
			t.Fatal(err)
		}
		wantJournal, err := os.ReadFile(layout.UpdateJournalFile)
		if err != nil {
			t.Fatal(err)
		}

		bc := &fakeBackupControl{}
		sc := &fakeServiceControl{}
		sq := &fakeSchemaQuerier{}
		e := NewEngine(Deps{Layout: layout, Runner: runner, Backup: bc, Services: sc, Schema: sq})

		if _, err := e.ApplyStaged(context.Background(), st, nil); !errors.Is(err, ErrUpdateBusy) {
			t.Fatalf("ApplyStaged() error = %v, want ErrUpdateBusy", err)
		}
		if len(bc.calls) != 0 || len(sc.calls) != 0 || sq.calls != 0 {
			t.Fatalf("expected zero side effects, got backup=%v svc=%v schema=%d", bc.calls, sc.calls, sq.calls)
		}
		gotJournal, err := os.ReadFile(layout.UpdateJournalFile)
		if err != nil || string(gotJournal) != string(wantJournal) {
			t.Fatalf("update journal modified: err=%v got=%s want=%s", err, gotJournal, wantJournal)
		}
		if gotExe, _ := os.ReadFile(layout.ServerExe); string(gotExe) != string(oldBytes) {
			t.Fatalf("ServerExe modified: %q", gotExe)
		}
		if _, err := os.Stat(st.Dir); err != nil {
			t.Fatalf("staged dir should remain intact: %v", err)
		}
	})

	t.Run("refuses corrupt update journal without overwriting", func(t *testing.T) {
		oldBytes := []byte("old-server-v1.2.0")
		newBytes := []byte("new-server-v1.3.0")
		layout, st, runner := newApplyFixture(t, oldBytes, newBytes)

		if err := os.MkdirAll(filepath.Dir(layout.UpdateJournalFile), 0o755); err != nil {
			t.Fatal(err)
		}
		corrupt := []byte("{corrupt-update-journal")
		if err := os.WriteFile(layout.UpdateJournalFile, corrupt, 0o644); err != nil {
			t.Fatal(err)
		}

		bc := &fakeBackupControl{}
		sc := &fakeServiceControl{}
		sq := &fakeSchemaQuerier{}
		e := NewEngine(Deps{Layout: layout, Runner: runner, Backup: bc, Services: sc, Schema: sq})

		if _, err := e.ApplyStaged(context.Background(), st, nil); !errors.Is(err, ErrUpdateBusy) {
			t.Fatalf("ApplyStaged() error = %v, want ErrUpdateBusy", err)
		}
		if len(bc.calls) != 0 || len(sc.calls) != 0 || sq.calls != 0 {
			t.Fatalf("expected zero side effects, got backup=%v svc=%v schema=%d", bc.calls, sc.calls, sq.calls)
		}
		gotJournal, err := os.ReadFile(layout.UpdateJournalFile)
		if err != nil || string(gotJournal) != string(corrupt) {
			t.Fatalf("corrupt update journal overwritten: err=%v got=%q", err, gotJournal)
		}
	})

	t.Run("refuses valid or corrupt restore journal without creating update journal", func(t *testing.T) {
		for _, corrupt := range []bool{false, true} {
			oldBytes := []byte("old-server-v1.2.0")
			newBytes := []byte("new-server-v1.3.0")
			layout, st, runner := newApplyFixture(t, oldBytes, newBytes)

			restorePath := backup.JournalPath(layout)
			if err := os.MkdirAll(filepath.Dir(restorePath), 0o755); err != nil {
				t.Fatal(err)
			}
			var wantRestore []byte
			if corrupt {
				wantRestore = []byte("{corrupt-restore-journal")
				if err := os.WriteFile(restorePath, wantRestore, 0o644); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := backup.WriteJournal(restorePath, backup.Journal{
					Stage:    backup.JournalSwapped,
					Database: "cafe_pos",
					Safety:   filepath.Join(layout.BackupsDir, "safety.opbak"),
				}); err != nil {
					t.Fatal(err)
				}
				var rerr error
				wantRestore, rerr = os.ReadFile(restorePath)
				if rerr != nil {
					t.Fatal(rerr)
				}
			}

			bc := &fakeBackupControl{}
			sc := &fakeServiceControl{}
			sq := &fakeSchemaQuerier{}
			e := NewEngine(Deps{Layout: layout, Runner: runner, Backup: bc, Services: sc, Schema: sq})

			if _, err := e.ApplyStaged(context.Background(), st, nil); !errors.Is(err, ErrUpdateBusy) {
				t.Fatalf("ApplyStaged(corrupt=%v) error = %v, want ErrUpdateBusy", corrupt, err)
			}
			if len(bc.calls) != 0 || len(sc.calls) != 0 || sq.calls != 0 {
				t.Fatalf("expected zero side effects, got backup=%v svc=%v schema=%d", bc.calls, sc.calls, sq.calls)
			}
			if _, ok, _ := ReadJournal(layout.UpdateJournalFile); ok {
				t.Fatal("expected no update journal created")
			}
			gotRestore, err := os.ReadFile(restorePath)
			if err != nil || string(gotRestore) != string(wantRestore) {
				t.Fatalf("restore journal modified: err=%v got=%q", err, gotRestore)
			}
		}
	})
}

func TestApplyDeferredWhenShiftOpens(t *testing.T) {
	oldBytes := []byte("old-server-v1.2.0")
	layout, st, runner := newApplyFixture(t, oldBytes, []byte("new-server-v1.3.0"))
	bc := &fakeBackupControl{createEntry: backup.Entry{Path: filepath.Join(layout.BackupsDir, "safety.opbak"), Kind: backup.KindSafety}}
	sc := &fakeServiceControl{}
	var order []string
	bc.onCreate = func() { order = append(order, "safety") }
	e := NewEngine(Deps{
		Layout: layout, Runner: runner, Backup: bc, Services: sc,
		Schema: &fakeSchemaQuerier{defaultReply: schemaReply{schema: "000028_init.sql", count: 28}},
		BeforeStop: func(context.Context) error {
			order = append(order, "before-stop")
			return errors.New("a shift is open")
		},
	})

	_, err := e.ApplyStaged(context.Background(), st, nil)

	if !errors.Is(err, ErrDeferred) {
		t.Fatalf("error = %v, want ErrDeferred", err)
	}
	if !reflect.DeepEqual(order, []string{"safety", "before-stop"}) {
		t.Errorf("order = %v", order)
	}
	if !reflect.DeepEqual(sc.calls, []string{"ensure_pg"}) {
		t.Errorf("service calls = %v", sc.calls)
	}
	if _, ok, _ := ReadJournal(layout.UpdateJournalFile); ok {
		t.Error("journal left behind")
	}
	if _, ok := ReadFailedMarker(layout.UpdatesDir); ok {
		t.Error("version marked as failed")
	}
	if _, err := os.Stat(st.ExePath); err != nil {
		t.Errorf("staged file removed: %v", err)
	}
	if got, _ := os.ReadFile(layout.ServerExe); string(got) != string(oldBytes) {
		t.Errorf("server replaced: %q", got)
	}
}
