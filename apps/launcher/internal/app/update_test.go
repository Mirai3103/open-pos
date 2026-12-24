package app

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/backup"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/brand"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/provision"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/updater"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

type updateFakePG struct {
	mu             sync.Mutex
	schema         string
	migrationCount int
	queryErr       error
	dumpErr        error
	restoreErr     error
	dumpCalls      int
	restoreCalls   int
	block          chan struct{}
	started        chan struct{}
	restoreStarted chan struct{}
	restoreBlock   chan struct{}
}

func newUpdateFakePG(schema string, count int) *updateFakePG {
	return &updateFakePG{
		schema:         schema,
		migrationCount: count,
	}
}

func (f *updateFakePG) Available() error { return nil }

func (f *updateFakePG) Dump(ctx context.Context, _ string, out string) error {
	f.mu.Lock()
	f.dumpCalls++
	block, started, derr := f.block, f.started, f.dumpErr
	f.mu.Unlock()
	if started != nil {
		select {
		case started <- struct{}{}:
		default:
		}
	}
	if block != nil {
		select {
		case <-block:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if derr != nil {
		return derr
	}
	return os.WriteFile(out, []byte("PGDUMP"), 0o644)
}

func (f *updateFakePG) ListArchive(context.Context, string) error { return nil }

func (f *updateFakePG) RestoreInto(ctx context.Context, _ string, _ string) error {
	f.mu.Lock()
	f.restoreCalls++
	block, started, rerr := f.restoreBlock, f.restoreStarted, f.restoreErr
	f.mu.Unlock()
	if started != nil {
		select {
		case started <- struct{}{}:
		default:
		}
	}
	if block != nil {
		select {
		case <-block:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return rerr
}

func (f *updateFakePG) Exec(context.Context, string, string) error { return nil }

func (f *updateFakePG) QueryScalar(_ context.Context, _ string, sql string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case strings.Contains(sql, "pg_database_size"):
		return "1024", nil
	case strings.Contains(sql, "schema_migrations"):
		if f.queryErr != nil {
			return "", f.queryErr
		}
		if strings.Contains(sql, "|") {
			return fmt.Sprintf("%s|%d", f.schema, f.migrationCount), nil
		}
		return f.schema, nil
	case strings.Contains(sql, "server_version"):
		return "18.4", nil
	}
	return "", nil
}

type updateFakeService struct {
	mu           sync.Mutex
	layout       workspace.Layout
	snap         supervisor.SystemSnapshot
	order        []string
	subs         map[int]func(supervisor.SystemSnapshot)
	nextSub      int
	startErr     func(ctx context.Context, exeBytes []byte) (string, error)
	onStartAfter func()
	stopAllErr   error
	closed       bool
}

func newUpdateFakeService(layout workspace.Layout, snap supervisor.SystemSnapshot) *updateFakeService {
	return &updateFakeService{
		layout: layout,
		snap:   snap,
		subs:   make(map[int]func(supervisor.SystemSnapshot)),
	}
}

func (f *updateFakeService) emitLocked() {
	snap := f.snap
	subs := make([]func(supervisor.SystemSnapshot), 0, len(f.subs))
	for _, fn := range f.subs {
		subs = append(subs, fn)
	}
	f.mu.Unlock()
	for _, fn := range subs {
		fn(snap)
	}
	f.mu.Lock()
}

func (f *updateFakeService) StartAll(ctx context.Context) error {
	f.mu.Lock()
	f.order = append(f.order, "start-all")
	pgRunning := f.snap.Postgres.State == supervisor.StateRunning && f.snap.Postgres.Healthy
	srvRunning := f.snap.Server.State == supervisor.StateRunning && f.snap.Server.Healthy
	f.mu.Unlock()
	if !pgRunning {
		if err := f.startService(ctx, supervisor.ServicePostgres, false); err != nil {
			return err
		}
	}
	if !srvRunning {
		if err := f.startService(ctx, supervisor.ServiceServer, false); err != nil {
			return err
		}
	}
	return nil
}

func (f *updateFakeService) StopAll(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.order = append(f.order, "stop-all")
	if f.stopAllErr != nil {
		return f.stopAllErr
	}
	f.snap.Server.State = supervisor.StateStopped
	f.snap.Server.Healthy = false
	f.snap.Server.Version = ""
	f.snap.Postgres.State = supervisor.StateStopped
	f.snap.Postgres.Healthy = false
	f.emitLocked()
	return nil
}

func (f *updateFakeService) Start(ctx context.Context, id supervisor.ServiceID) error {
	return f.startService(ctx, id, true)
}

func (f *updateFakeService) startService(ctx context.Context, id supervisor.ServiceID, record bool) error {
	f.mu.Lock()
	if record {
		f.order = append(f.order, "start:"+string(id))
	}
	startFn := f.startErr
	afterFn := f.onStartAfter
	layout := f.layout
	f.mu.Unlock()

	if id == supervisor.ServicePostgres {
		f.mu.Lock()
		f.snap.Postgres.ID = supervisor.ServicePostgres
		f.snap.Postgres.State = supervisor.StateRunning
		f.snap.Postgres.Healthy = true
		f.emitLocked()
		f.mu.Unlock()
		return nil
	}

	raw, _ := os.ReadFile(layout.ServerExe)
	ver := parseFakeExeVersion(raw)
	var err error
	if startFn != nil {
		ver, err = startFn(ctx, raw)
	}
	if afterFn != nil {
		afterFn()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if err != nil {
		f.snap.Server.ID = supervisor.ServiceServer
		f.snap.Server.State = supervisor.StateError
		f.snap.Server.Healthy = false
		f.snap.Server.Version = ""
		f.snap.Server.LastError = err.Error()
		f.emitLocked()
		return err
	}
	f.snap.Server.ID = supervisor.ServiceServer
	f.snap.Server.State = supervisor.StateRunning
	f.snap.Server.Healthy = true
	f.snap.Server.Version = ver
	f.snap.Server.LastError = ""
	f.emitLocked()
	return nil
}

func (f *updateFakeService) Stop(_ context.Context, id supervisor.ServiceID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.order = append(f.order, "stop:"+string(id))
	if id == supervisor.ServiceServer {
		f.snap.Server.State = supervisor.StateStopped
		f.snap.Server.Healthy = false
		f.snap.Server.Version = ""
	} else if id == supervisor.ServicePostgres {
		f.snap.Postgres.State = supervisor.StateStopped
		f.snap.Postgres.Healthy = false
	}
	f.emitLocked()
	return nil
}

func (f *updateFakeService) Restart(ctx context.Context, id supervisor.ServiceID) error {
	if err := f.Stop(ctx, id); err != nil {
		return err
	}
	return f.Start(ctx, id)
}

func (f *updateFakeService) Snapshot() supervisor.SystemSnapshot {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.snap
}

func (f *updateFakeService) Subscribe(fn func(supervisor.SystemSnapshot)) func() {
	f.mu.Lock()
	id := f.nextSub
	f.nextSub++
	f.subs[id] = fn
	f.mu.Unlock()
	return func() {
		f.mu.Lock()
		delete(f.subs, id)
		f.mu.Unlock()
	}
}

func (f *updateFakeService) Logs(supervisor.ServiceID) supervisor.LogReader {
	return supervisor.NewLogBuffer(10, nil)
}

func (f *updateFakeService) UpdateConfig(config.Config) {}

func (f *updateFakeService) Close() error {
	f.mu.Lock()
	f.closed = true
	f.mu.Unlock()
	return nil
}

func (f *updateFakeService) snapshotOrder() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.order...)
}

func fakeExePayload(ver, schema string) []byte {
	return []byte(fmt.Sprintf("FAKE-OPEN-POS|%s|%s", ver, schema))
}

func parseFakeExeVersion(raw []byte) string {
	parts := strings.Split(string(raw), "|")
	if len(parts) >= 2 && parts[0] == "FAKE-OPEN-POS" {
		return parts[1]
	}
	return ""
}

func parseFakeExeSchema(raw []byte) string {
	parts := strings.Split(string(raw), "|")
	if len(parts) >= 3 && parts[0] == "FAKE-OPEN-POS" {
		return parts[2]
	}
	return ""
}

func fakeCmdRunnerForWorkspace() backup.CmdRunner {
	return func(_ context.Context, exe string, args []string, _ []string) ([]byte, error) {
		raw, err := os.ReadFile(exe)
		if err != nil {
			return nil, err
		}
		ver := parseFakeExeVersion(raw)
		schema := parseFakeExeSchema(raw)
		if ver == "" {
			return nil, fmt.Errorf("not a fake open-pos binary: %s", exe)
		}
		if len(args) > 0 && args[0] == "--version" {
			return []byte(fmt.Sprintf("open-pos %s (commit test123, built 2026-12-16T00:00:00Z)\n", ver)), nil
		}
		if len(args) > 0 && args[0] == "--schema-version" {
			return []byte(schema + "\n"), nil
		}
		return nil, fmt.Errorf("unexpected args: %v", args)
	}
}

func writeUpdateWorkspace(t *testing.T, ver, schema string, autoStart, autoCheck, autoApply bool) (string, workspace.Layout) {
	t.Helper()
	dir := t.TempDir()
	layout := workspace.NewLayout(dir)
	if err := layout.EnsureDirs(); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(layout.PGDataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(layout.PGDataDir, "PG_VERSION"), []byte("18\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	seedRuntimeStubs(t, layout)
	if ver != "" {
		if err := os.WriteFile(layout.ServerExe, fakeExePayload(ver, schema), 0o755); err != nil {
			t.Fatal(err)
		}
	} else {
		_ = os.Remove(layout.ServerExe)
	}
	cfg := config.Default()
	cfg.Behavior.AutoStartServices = autoStart
	cfg.Update.AutoCheck = autoCheck
	cfg.Update.AutoApply = autoApply
	if err := config.Save(layout.ConfigFile, cfg); err != nil {
		t.Fatal(err)
	}
	if err := config.WriteServerEnv(layout.ServerEnvFile, cfg, layout.MediaDir, "testsecretpassword12345678901234"); err != nil {
		t.Fatal(err)
	}
	return dir, layout
}

func stageFakeUpdateOnDisk(t *testing.T, layout workspace.Layout, ver, schema string) updater.StagedUpdate {
	t.Helper()
	srcExe := filepath.Join(t.TempDir(), "open-pos.exe")
	if err := os.WriteFile(srcExe, fakeExePayload(ver, schema), 0o755); err != nil {
		t.Fatal(err)
	}
	st, err := updater.StageLocalFile(
		context.Background(),
		layout,
		srcExe,
		"",
		fakeCmdRunnerForWorkspace(),
		func(string) (uint64, error) { return updater.MinStagingFreeBytes + 10*1024*1024, nil },
		time.Now,
	)
	if err != nil {
		t.Fatalf("stageFakeUpdateOnDisk(%s): %v", ver, err)
	}
	return st
}

func newTestUpdateZip(t *testing.T, exeBytes []byte) ([]byte, string) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("open-pos.exe")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(exeBytes); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	raw := buf.Bytes()
	sum := sha256.Sum256(raw)
	return raw, hex.EncodeToString(sum[:])
}

func waitForCondition(t *testing.T, timeout time.Duration, desc string, fn func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if fn() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", desc)
}

func wireUpdateCoordinator(
	t *testing.T,
	dir string,
	launcherVer string,
	pg *updateFakePG,
	svcHook func(layout workspace.Layout) *updateFakeService,
	notes *[]string,
	notesMu *sync.Mutex,
) (*Coordinator, **updateFakeService) {
	t.Helper()
	var attachedSvc *updateFakeService
	c := NewCoordinator(HostHooks{
		ExeDir:          t.TempDir(),
		LauncherVersion: launcherVer,
		GetPref:         func(string) (string, bool) { return dir, true },
		SetPref:         func(string, string) error { return nil },
		Notify: func(title, body string) {
			if notes == nil {
				return
			}
			notesMu.Lock()
			*notes = append(*notes, title+": "+body)
			notesMu.Unlock()
		},
	})
	c.newServiceManager = func(layout workspace.Layout, _ config.Config, _ func(string)) (supervisor.ServiceManager, error) {
		attachedSvc = svcHook(layout)
		return attachedSvc, nil
	}
	runner := fakeCmdRunnerForWorkspace()
	c.backup.clock = &stepClock{t: time.Date(2026, 12, 16, 12, 0, 0, 0, time.Local)}
	c.backup.newTools = func(workspace.Layout, config.Config, string) backup.PGTools { return pg }
	c.backup.runner = runner
	c.updater.clock = &stepClock{t: time.Date(2026, 12, 16, 12, 0, 0, 0, time.Local)}
	c.updater.runner = runner
	c.updater.freeBytes = func(string) (uint64, error) { return updater.MinStagingFreeBytes + 50*1024*1024, nil }
	c.updater.initialDelay = time.Hour // disable automatic background tick unless test overrides
	return c, &attachedSvc
}

func TestBootAutoApplyWithAutoStartTrue(t *testing.T) {
	dir, layout := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", true, false, true)
	stageFakeUpdateOnDisk(t, layout, "v1.3.0", "000029_feature.sql")

	pg := newUpdateFakePG("000028_init.sql", 28)
	var notes []string
	var notesMu sync.Mutex
	c, svcPtr := wireUpdateCoordinator(t, dir, "v1.2.0", pg, func(l workspace.Layout) *updateFakeService {
		return newUpdateFakeService(l, supervisor.SystemSnapshot{
			Postgres: supervisor.ServiceStatus{ID: supervisor.ServicePostgres, State: supervisor.StateStopped},
			Server:   supervisor.ServiceStatus{ID: supervisor.ServiceServer, State: supervisor.StateStopped},
		})
	}, &notes, &notesMu)
	defer func() { _ = c.Shutdown(context.Background()) }()

	if err := c.Boot(context.Background(), false); err != nil {
		t.Fatalf("Boot() error = %v", err)
	}
	svc := *svcPtr
	waitForCondition(t, 5*time.Second, "boot auto-apply and StartAll completion", func() bool {
		order := svc.snapshotOrder()
		snap := c.Snapshot()
		return len(order) > 0 && order[len(order)-1] == "start-all" &&
			snap.Server.State == supervisor.StateRunning && !c.UpdateStatus().Applying
	})

	order := svc.snapshotOrder()
	stopIdx, startIdx, startAllIdx := -1, -1, -1
	for i, op := range order {
		switch op {
		case "stop:server":
			if stopIdx == -1 {
				stopIdx = i
			}
		case "start:server":
			if startIdx == -1 {
				startIdx = i
			}
		case "start-all":
			startAllIdx = i
		}
	}
	if stopIdx == -1 || startIdx == -1 || startAllIdx == -1 || !(stopIdx < startIdx && startIdx < startAllIdx) {
		t.Fatalf("expected apply (stop:server -> start:server) before start-all, got order=%v", order)
	}

	rawExe, err := os.ReadFile(layout.ServerExe)
	if err != nil {
		t.Fatal(err)
	}
	if parseFakeExeVersion(rawExe) != "v1.3.0" {
		t.Fatalf("installed ServerExe version = %q, want v1.3.0", parseFakeExeVersion(rawExe))
	}
	if snap := c.Snapshot(); snap.Server.State != supervisor.StateRunning || snap.Server.Version != "v1.3.0" {
		t.Fatalf("snapshot = %+v, want running v1.3.0", snap)
	}
	st := c.UpdateStatus()
	if st.InstalledServerVersion != "v1.3.0" || st.StagedReady {
		t.Fatalf("UpdateStatus = %+v, want InstalledServerVersion=v1.3.0 and StagedReady=false", st)
	}
	if pg.dumpCalls != 1 {
		t.Fatalf("expected 1 safety backup dump, got %d", pg.dumpCalls)
	}
	notesMu.Lock()
	joinedNotes := strings.Join(notes, "\n")
	notesMu.Unlock()
	if !strings.Contains(joinedNotes, fmt.Sprintf("Đã cập nhật %s lên phiên bản v1.3.0", brand.Current().AppName)) {
		t.Fatalf("expected success notification, got %q", joinedNotes)
	}
}

func TestBootAutoApplyWithAutoStartFalse(t *testing.T) {
	dir, layout := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, false, true)
	stageFakeUpdateOnDisk(t, layout, "v1.3.0", "000029_feature.sql")

	pg := newUpdateFakePG("000028_init.sql", 28)
	var notes []string
	var notesMu sync.Mutex
	c, svcPtr := wireUpdateCoordinator(t, dir, "v1.2.0", pg, func(l workspace.Layout) *updateFakeService {
		return newUpdateFakeService(l, supervisor.SystemSnapshot{})
	}, &notes, &notesMu)
	defer func() { _ = c.Shutdown(context.Background()) }()

	if err := c.Boot(context.Background(), false); err != nil {
		t.Fatalf("Boot() error = %v", err)
	}
	svc := *svcPtr
	waitForCondition(t, 5*time.Second, "boot auto-apply followed by StopAll", func() bool {
		order := svc.snapshotOrder()
		return len(order) > 0 && order[len(order)-1] == "stop-all" && !c.UpdateStatus().Applying
	})

	order := svc.snapshotOrder()
	for _, op := range order {
		if op == "start-all" {
			t.Fatalf("auto_start_services=false must not call StartAll, order=%v", order)
		}
	}
	rawExe, _ := os.ReadFile(layout.ServerExe)
	if parseFakeExeVersion(rawExe) != "v1.3.0" {
		t.Fatalf("installed ServerExe = %q, want v1.3.0", parseFakeExeVersion(rawExe))
	}
	snap := c.Snapshot()
	if snap.Server.State != supervisor.StateStopped || snap.Postgres.State != supervisor.StateStopped {
		t.Fatalf("expected services stopped after auto_apply with auto_start_services=false, got %+v", snap)
	}
	notesMu.Lock()
	joinedNotes := strings.Join(notes, "\n")
	notesMu.Unlock()
	if !strings.Contains(joinedNotes, fmt.Sprintf("Đã cập nhật %s lên phiên bản v1.3.0", brand.Current().AppName)) {
		t.Fatalf("expected success notification, got %q", joinedNotes)
	}
}

func TestBootAutoApplyDisabledSkipsStaged(t *testing.T) {
	dir, layout := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", true, false, false)
	stageFakeUpdateOnDisk(t, layout, "v1.3.0", "000029_feature.sql")

	pg := newUpdateFakePG("000028_init.sql", 28)
	c, svcPtr := wireUpdateCoordinator(t, dir, "v1.2.0", pg, func(l workspace.Layout) *updateFakeService {
		return newUpdateFakeService(l, supervisor.SystemSnapshot{})
	}, nil, nil)
	defer func() { _ = c.Shutdown(context.Background()) }()

	if err := c.Boot(context.Background(), false); err != nil {
		t.Fatalf("Boot() error = %v", err)
	}
	svc := *svcPtr
	waitForCondition(t, 5*time.Second, "StartAll on existing binary", func() bool {
		return c.Snapshot().Server.State == supervisor.StateRunning && len(svc.snapshotOrder()) > 0
	})

	order := svc.snapshotOrder()
	if len(order) != 1 || order[0] != "start-all" {
		t.Fatalf("expected only start-all when auto_apply=false, got %v", order)
	}
	rawExe, _ := os.ReadFile(layout.ServerExe)
	if parseFakeExeVersion(rawExe) != "v1.2.0" {
		t.Fatalf("installed ServerExe = %q, want v1.2.0", parseFakeExeVersion(rawExe))
	}
	if snap := c.Snapshot(); snap.Server.Version != "v1.2.0" {
		t.Fatalf("running version = %q, want v1.2.0", snap.Server.Version)
	}
	if pg.dumpCalls != 0 {
		t.Fatalf("expected 0 safety dumps, got %d", pg.dumpCalls)
	}
	if st := c.UpdateStatus(); !st.StagedReady || st.StagedVersion != "v1.3.0" {
		t.Fatalf("expected staged v1.3.0 preserved on disk, status = %+v", st)
	}
}

func TestBootAutoApplyFailureRollsBackStartsServicesAndSkipsNextBoot(t *testing.T) {
	dir, layout := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", true, false, true)
	stageFakeUpdateOnDisk(t, layout, "v1.3.0", "000029_feature.sql")

	pg := newUpdateFakePG("000028_init.sql", 28)
	var notes []string
	var notesMu sync.Mutex
	c, svcPtr := wireUpdateCoordinator(t, dir, "v1.2.0", pg, func(l workspace.Layout) *updateFakeService {
		svc := newUpdateFakeService(l, supervisor.SystemSnapshot{})
		svc.startErr = func(_ context.Context, exeBytes []byte) (string, error) {
			v := parseFakeExeVersion(exeBytes)
			if v == "v1.3.0" {
				return "", errors.New("health check failed on v1.3.0")
			}
			return v, nil
		}
		return svc
	}, &notes, &notesMu)

	if err := c.Boot(context.Background(), false); err != nil {
		t.Fatalf("first Boot() error = %v", err)
	}
	svc := *svcPtr
	waitForCondition(t, 5*time.Second, "rollback and StartAll", func() bool {
		order := svc.snapshotOrder()
		return len(order) > 0 && order[len(order)-1] == "start-all" &&
			c.Snapshot().Server.State == supervisor.StateRunning && !c.UpdateStatus().Applying
	})

	rawExe, _ := os.ReadFile(layout.ServerExe)
	if parseFakeExeVersion(rawExe) != "v1.2.0" {
		t.Fatalf("expected rollback to v1.2.0, got %q", parseFakeExeVersion(rawExe))
	}
	if snap := c.Snapshot(); snap.Server.State != supervisor.StateRunning || snap.Server.Version != "v1.2.0" {
		t.Fatalf("expected rolled-back server running v1.2.0, got %+v", snap)
	}
	marker, ok := updater.ReadFailedMarker(layout.UpdatesDir)
	if !ok || marker.Version != "v1.3.0" {
		t.Fatalf("expected failed.json for v1.3.0, got (%+v, %v)", marker, ok)
	}
	notesMu.Lock()
	joinedNotes := strings.Join(notes, "\n")
	notesMu.Unlock()
	if !strings.Contains(joinedNotes, fmt.Sprintf("Cập nhật %s thất bại — đã hoàn tác về v1.2.0", brand.Current().AppName)) {
		t.Fatalf("expected rollback notification, got %q", joinedNotes)
	}
	_ = c.Shutdown(context.Background())

	// Re-stage the same failing v1.3.0 and ensure a second Boot skips it.
	stageFakeUpdateOnDisk(t, layout, "v1.3.0", "000029_feature.sql")
	pg2 := newUpdateFakePG("000028_init.sql", 28)
	c2, svcPtr2 := wireUpdateCoordinator(t, dir, "v1.2.0", pg2, func(l workspace.Layout) *updateFakeService {
		return newUpdateFakeService(l, supervisor.SystemSnapshot{})
	}, nil, nil)
	defer func() { _ = c2.Shutdown(context.Background()) }()

	if err := c2.Boot(context.Background(), false); err != nil {
		t.Fatalf("second Boot() error = %v", err)
	}
	svc2 := *svcPtr2
	waitForCondition(t, 5*time.Second, "second boot StartAll", func() bool {
		return c2.Snapshot().Server.State == supervisor.StateRunning && len(svc2.snapshotOrder()) > 0
	})
	if order := svc2.snapshotOrder(); len(order) != 1 || order[0] != "start-all" {
		t.Fatalf("second Boot must not retry failed v1.3.0, order=%v", order)
	}
	if pg2.dumpCalls != 0 {
		t.Fatalf("expected 0 safety dumps on skipped second boot, got %d", pg2.dumpCalls)
	}
	rawExe2, _ := os.ReadFile(layout.ServerExe)
	if parseFakeExeVersion(rawExe2) != "v1.2.0" {
		t.Fatalf("second Boot changed ServerExe to %q", parseFakeExeVersion(rawExe2))
	}
}

func TestBootAndSwitchDataDirRecoverMissingServerExeWithJournal(t *testing.T) {
	seedSwappingJournal := func(t *testing.T) (string, workspace.Layout) {
		t.Helper()
		dir, layout := writeUpdateWorkspace(t, "", "000028_init.sql", false, false, false)
		if err := os.WriteFile(layout.ServerPrevExe, fakeExePayload("v1.2.0", "000028_init.sql"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := updater.WriteJournal(layout.UpdateJournalFile, updater.Journal{
			Stage:       updater.JournalSwapping,
			FromVersion: "v1.2.0",
			ToVersion:   "v1.3.0",
			ServerExe:   layout.ServerExe,
			PrevExe:     layout.ServerPrevExe,
		}); err != nil {
			t.Fatal(err)
		}
		return dir, layout
	}

	t.Run("Boot recovers missing open-pos.exe", func(t *testing.T) {
		dir, layout := seedSwappingJournal(t)
		pg := newUpdateFakePG("000028_init.sql", 28)
		c, _ := wireUpdateCoordinator(t, dir, "v1.2.0", pg, func(l workspace.Layout) *updateFakeService {
			return newUpdateFakeService(l, supervisor.SystemSnapshot{})
		}, nil, nil)
		defer func() { _ = c.Shutdown(context.Background()) }()

		if err := c.Boot(context.Background(), false); err != nil {
			t.Fatalf("Boot() error = %v", err)
		}
		if c.Mode() != ModeControlPanel {
			t.Fatalf("Mode = %s, want %s", c.Mode(), ModeControlPanel)
		}
		raw, err := os.ReadFile(layout.ServerExe)
		if err != nil {
			t.Fatalf("expected restored ServerExe: %v", err)
		}
		if parseFakeExeVersion(raw) != "v1.2.0" {
			t.Fatalf("restored version = %q, want v1.2.0", parseFakeExeVersion(raw))
		}
		if _, err := os.Stat(layout.ServerPrevExe); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected ServerPrevExe removed, stat err = %v", err)
		}
		if _, ok, _ := updater.ReadJournal(layout.UpdateJournalFile); ok {
			t.Fatal("expected update journal removed after recovery")
		}
		if _, ok := updater.ReadFailedMarker(layout.UpdatesDir); ok {
			t.Fatal("JournalSwapping recovery must not write failed.json")
		}
	})

	t.Run("SwitchDataDir recovers missing open-pos.exe", func(t *testing.T) {
		dirA, _ := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, false, false)
		dirB, layoutB := seedSwappingJournal(t)

		pg := newUpdateFakePG("000028_init.sql", 28)
		c, _ := wireUpdateCoordinator(t, dirA, "v1.2.0", pg, func(l workspace.Layout) *updateFakeService {
			return newUpdateFakeService(l, supervisor.SystemSnapshot{})
		}, nil, nil)
		defer func() { _ = c.Shutdown(context.Background()) }()

		if err := c.Boot(context.Background(), false); err != nil {
			t.Fatalf("Boot(A) error = %v", err)
		}
		if err := c.SwitchDataDir(context.Background(), dirB); err != nil {
			t.Fatalf("SwitchDataDir(B) error = %v", err)
		}
		if c.Mode() != ModeControlPanel || c.Layout().Root != dirB {
			t.Fatalf("mode=%s root=%q, want control_panel & %q", c.Mode(), c.Layout().Root, dirB)
		}
		raw, err := os.ReadFile(layoutB.ServerExe)
		if err != nil {
			t.Fatalf("expected restored ServerExe in dirB: %v", err)
		}
		if parseFakeExeVersion(raw) != "v1.2.0" {
			t.Fatalf("restored dirB version = %q, want v1.2.0", parseFakeExeVersion(raw))
		}
		if _, ok := updater.ReadFailedMarker(layoutB.UpdatesDir); ok {
			t.Fatal("JournalSwapping recovery must not write failed.json")
		}
	})
}

func TestBackgroundAutoApplyStagesWithoutStoppingRunningServer(t *testing.T) {
	dir, layout := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, true, true)
	zipBytes, zipHash := newTestUpdateZip(t, fakeExePayload("v1.3.0", "000029_next.sql"))

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/Mirai3103/open-pos/releases/latest":
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{
				"tag_name": "v1.3.0",
				"body": "Sửa lỗi và cải tiến",
				"html_url": "https://github.com/Mirai3103/open-pos/releases/tag/v1.3.0",
				"assets": [
					{"name": "open-pos_v1.3.0_windows_amd64.zip", "browser_download_url": "%s/dl/open-pos.zip"},
					{"name": "SHA256SUMS.txt", "browser_download_url": "%s/dl/SHA256SUMS.txt"}
				]
			}`, srv.URL, srv.URL)
		case "/dl/SHA256SUMS.txt":
			_, _ = fmt.Fprintf(w, "%s  open-pos_v1.3.0_windows_amd64.zip\n", zipHash)
		case "/dl/open-pos.zip":
			_, _ = w.Write(zipBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	pg := newUpdateFakePG("000028_init.sql", 28)
	c, svcPtr := wireUpdateCoordinator(t, dir, "v1.2.0", pg, func(l workspace.Layout) *updateFakeService {
		return newUpdateFakeService(l, supervisor.SystemSnapshot{
			Postgres: supervisor.ServiceStatus{ID: supervisor.ServicePostgres, State: supervisor.StateRunning, Healthy: true},
			Server:   supervisor.ServiceStatus{ID: supervisor.ServiceServer, State: supervisor.StateRunning, Healthy: true, Version: "v1.2.0"},
		})
	}, nil, nil)
	c.updater.httpClient = srv.Client()
	c.updater.manifest = provision.Manifest{GitHubAPIBase: srv.URL, GitHubOwner: "Mirai3103", GitHubRepo: "open-pos"}
	c.updater.initialDelay = 5 * time.Millisecond
	c.updater.checkInterval = time.Hour
	defer func() { _ = c.Shutdown(context.Background()) }()

	if err := c.Boot(context.Background(), false); err != nil {
		t.Fatalf("Boot() error = %v", err)
	}
	waitForCondition(t, 5*time.Second, "background staging complete", func() bool {
		st := c.UpdateStatus()
		return st.StagedReady && st.StagedVersion == "v1.3.0" && !st.Staging && !st.Checking
	})

	svc := *svcPtr
	for _, op := range svc.snapshotOrder() {
		if strings.HasPrefix(op, "stop") || op == "restart" {
			t.Fatalf("background auto_apply must NEVER stop running server, order=%v", svc.snapshotOrder())
		}
	}
	rawExe, _ := os.ReadFile(layout.ServerExe)
	if parseFakeExeVersion(rawExe) != "v1.2.0" {
		t.Fatalf("running ServerExe must remain v1.2.0 while staged, got %q", parseFakeExeVersion(rawExe))
	}
	best, ok, err := updater.LoadBestStaged(layout.UpdatesDir)
	if err != nil || !ok || best.Version != "v1.3.0" {
		t.Fatalf("LoadBestStaged = (%+v, %v, %v), want v1.3.0", best, ok, err)
	}
	if err := updater.VerifyStagedBinary(best); err != nil {
		t.Fatalf("VerifyStagedBinary failed: %v", err)
	}
}

func TestToggleAutoApplyWhileRunningStagesInBackgroundWithoutStoppingServer(t *testing.T) {
	dir, layout := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, true, false)
	zipBytes, zipHash := newTestUpdateZip(t, fakeExePayload("v1.3.0", "000029_next.sql"))

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/Mirai3103/open-pos/releases/latest":
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{
				"tag_name": "v1.3.0",
				"assets": [
					{"name": "open-pos_v1.3.0_windows_amd64.zip", "browser_download_url": "%s/dl/open-pos.zip"},
					{"name": "SHA256SUMS.txt", "browser_download_url": "%s/dl/SHA256SUMS.txt"}
				]
			}`, srv.URL, srv.URL)
		case "/dl/SHA256SUMS.txt":
			_, _ = fmt.Fprintf(w, "%s  open-pos_v1.3.0_windows_amd64.zip\n", zipHash)
		case "/dl/open-pos.zip":
			_, _ = w.Write(zipBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	pg := newUpdateFakePG("000028_init.sql", 28)
	c, svcPtr := wireUpdateCoordinator(t, dir, "v1.2.0", pg, func(l workspace.Layout) *updateFakeService {
		return newUpdateFakeService(l, supervisor.SystemSnapshot{
			Postgres: supervisor.ServiceStatus{ID: supervisor.ServicePostgres, State: supervisor.StateRunning, Healthy: true},
			Server:   supervisor.ServiceStatus{ID: supervisor.ServiceServer, State: supervisor.StateRunning, Healthy: true, Version: "v1.2.0"},
		})
	}, nil, nil)
	c.updater.httpClient = srv.Client()
	c.updater.manifest = provision.Manifest{GitHubAPIBase: srv.URL, GitHubOwner: "Mirai3103", GitHubRepo: "open-pos"}
	defer func() { _ = c.Shutdown(context.Background()) }()

	if err := c.Boot(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if _, err := c.CheckForUpdates(context.Background()); err != nil {
		t.Fatal(err)
	}
	if c.UpdateStatus().StagedReady {
		t.Fatal("expected not staged while auto_apply=false")
	}

	next := c.Config()
	next.Update.AutoApply = true
	if err := c.ApplySettings(context.Background(), next, false); err != nil {
		t.Fatalf("ApplySettings() error = %v", err)
	}

	waitForCondition(t, 5*time.Second, "toggling auto_apply ON triggers background stage", func() bool {
		st := c.UpdateStatus()
		return st.StagedReady && st.StagedVersion == "v1.3.0" && !st.Staging
	})

	svc := *svcPtr
	for _, op := range svc.snapshotOrder() {
		if strings.HasPrefix(op, "stop") || op == "restart" {
			t.Fatalf("toggling auto_apply ON must NEVER stop running server, order=%v", svc.snapshotOrder())
		}
	}
	rawExe, _ := os.ReadFile(layout.ServerExe)
	if parseFakeExeVersion(rawExe) != "v1.2.0" {
		t.Fatalf("running ServerExe must remain v1.2.0, got %q", parseFakeExeVersion(rawExe))
	}
}

func TestDevServerVersionNeverAutoStagesOrAutoApplies(t *testing.T) {
	t.Run("background check does not stage when server is dev", func(t *testing.T) {
		dir, layout := writeUpdateWorkspace(t, "dev", "000028_init.sql", false, true, true)
		zipDownloaded := false
		var srv *httptest.Server
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/repos/Mirai3103/open-pos/releases/latest":
				w.Header().Set("Content-Type", "application/json")
				_, _ = fmt.Fprintf(w, `{
					"tag_name": "v1.5.0",
					"assets": [
						{"name": "open-pos_v1.5.0_windows_amd64.zip", "browser_download_url": "%s/dl/open-pos.zip"},
						{"name": "SHA256SUMS.txt", "browser_download_url": "%s/dl/SHA256SUMS.txt"}
					]
				}`, srv.URL, srv.URL)
			case "/dl/open-pos.zip", "/dl/SHA256SUMS.txt":
				zipDownloaded = true
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()

		pg := newUpdateFakePG("000028_init.sql", 28)
		c, _ := wireUpdateCoordinator(t, dir, "0.0.1", pg, func(l workspace.Layout) *updateFakeService {
			return newUpdateFakeService(l, supervisor.SystemSnapshot{
				Postgres: supervisor.ServiceStatus{ID: supervisor.ServicePostgres, State: supervisor.StateRunning, Healthy: true},
				Server:   supervisor.ServiceStatus{ID: supervisor.ServiceServer, State: supervisor.StateRunning, Healthy: true, Version: "dev"},
			})
		}, nil, nil)
		c.updater.httpClient = srv.Client()
		c.updater.manifest = provision.Manifest{GitHubAPIBase: srv.URL, GitHubOwner: "Mirai3103", GitHubRepo: "open-pos"}
		c.updater.initialDelay = 5 * time.Millisecond
		c.updater.checkInterval = time.Hour
		defer func() { _ = c.Shutdown(context.Background()) }()

		if err := c.Boot(context.Background(), false); err != nil {
			t.Fatalf("Boot() error = %v", err)
		}
		waitForCondition(t, 5*time.Second, "initial background check complete", func() bool {
			st := c.UpdateStatus()
			return !st.LastCheckedAt.IsZero() && !st.Checking
		})

		st := c.UpdateStatus()
		if st.ServerUpdateAvailable || st.StagedReady {
			t.Fatalf("dev server must not advertise auto update or stage: %+v", st)
		}
		if st.LatestServerVersion != "v1.5.0" {
			t.Fatalf("LatestServerVersion = %q, want v1.5.0 for manual settings display", st.LatestServerVersion)
		}
		if zipDownloaded {
			t.Fatal("background check on dev server must not download archive")
		}
		if _, ok, _ := updater.LoadBestStaged(layout.UpdatesDir); ok {
			t.Fatal("expected nothing staged for dev server")
		}
	})

	t.Run("boot does not auto-apply when server is dev", func(t *testing.T) {
		dir, layout := writeUpdateWorkspace(t, "dev", "000028_init.sql", true, false, true)
		stageFakeUpdateOnDisk(t, layout, "v1.5.0", "000029_next.sql")

		pg := newUpdateFakePG("000028_init.sql", 28)
		c, svcPtr := wireUpdateCoordinator(t, dir, "0.0.1", pg, func(l workspace.Layout) *updateFakeService {
			return newUpdateFakeService(l, supervisor.SystemSnapshot{})
		}, nil, nil)
		defer func() { _ = c.Shutdown(context.Background()) }()

		if err := c.Boot(context.Background(), false); err != nil {
			t.Fatalf("Boot() error = %v", err)
		}
		svc := *svcPtr
		waitForCondition(t, 5*time.Second, "dev boot StartAll", func() bool {
			return c.Snapshot().Server.State == supervisor.StateRunning && len(svc.snapshotOrder()) > 0
		})
		if order := svc.snapshotOrder(); len(order) != 1 || order[0] != "start-all" {
			t.Fatalf("dev boot must not run apply before start-all, order=%v", order)
		}
		rawExe, _ := os.ReadFile(layout.ServerExe)
		if parseFakeExeVersion(rawExe) != "dev" {
			t.Fatalf("dev ServerExe must not be replaced by boot auto-apply, got %q", parseFakeExeVersion(rawExe))
		}
	})
}

func TestSwitchDataDirRefusedWhileUpdating(t *testing.T) {
	t.Run("refused while Applying", func(t *testing.T) {
		dirA, layoutA := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, false, false)
		dirB, _ := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, false, false)
		st := stageFakeUpdateOnDisk(t, layoutA, "v1.3.0", "000029_next.sql")

		pg := newUpdateFakePG("000028_init.sql", 28)
		applyBlocked := make(chan struct{})
		applyEntered := make(chan struct{}, 1)
		c, _ := wireUpdateCoordinator(t, dirA, "v1.2.0", pg, func(l workspace.Layout) *updateFakeService {
			svc := newUpdateFakeService(l, supervisor.SystemSnapshot{
				Postgres: supervisor.ServiceStatus{ID: supervisor.ServicePostgres, State: supervisor.StateRunning, Healthy: true},
				Server:   supervisor.ServiceStatus{ID: supervisor.ServiceServer, State: supervisor.StateRunning, Healthy: true, Version: "v1.2.0"},
			})
			svc.startErr = func(ctx context.Context, exeBytes []byte) (string, error) {
				v := parseFakeExeVersion(exeBytes)
				if v == "v1.3.0" {
					select {
					case applyEntered <- struct{}{}:
					default:
					}
					<-applyBlocked
				}
				return v, nil
			}
			return svc
		}, nil, nil)
		defer func() { _ = c.Shutdown(context.Background()) }()

		if err := c.Boot(context.Background(), false); err != nil {
			t.Fatalf("Boot() error = %v", err)
		}

		applyErrCh := make(chan error, 1)
		go func() {
			_, err := c.ApplyStagedUpdate(context.Background(), st)
			applyErrCh <- err
		}()

		select {
		case <-applyEntered:
		case <-time.After(3 * time.Second):
			close(applyBlocked)
			t.Fatal("apply did not enter StartServer in time")
		}

		switchDone := make(chan error, 1)
		go func() {
			switchDone <- c.SwitchDataDir(context.Background(), dirB)
		}()
		select {
		case err := <-switchDone:
			if err == nil {
				close(applyBlocked)
				<-applyErrCh
				t.Fatal("SwitchDataDir must return error while Applying")
			}
		case <-time.After(500 * time.Millisecond):
			close(applyBlocked)
			<-applyErrCh
			t.Fatal("SwitchDataDir blocked instead of returning immediate error while Applying")
		}
		if c.Layout().Root != dirA {
			close(applyBlocked)
			<-applyErrCh
			t.Fatalf("layout changed to %q while Applying", c.Layout().Root)
		}

		close(applyBlocked)
		if err := <-applyErrCh; err != nil {
			t.Fatalf("ApplyStagedUpdate() error = %v", err)
		}
	})

	t.Run("refused while Staging", func(t *testing.T) {
		dirA, _ := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, false, false)
		dirB, _ := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, false, false)

		pg := newUpdateFakePG("000028_init.sql", 28)
		c, _ := wireUpdateCoordinator(t, dirA, "v1.2.0", pg, func(l workspace.Layout) *updateFakeService {
			return newUpdateFakeService(l, supervisor.SystemSnapshot{})
		}, nil, nil)
		defer func() { _ = c.Shutdown(context.Background()) }()

		if err := c.Boot(context.Background(), false); err != nil {
			t.Fatalf("Boot() error = %v", err)
		}

		downloadEntered := make(chan struct{}, 1)
		downloadBlocked := make(chan struct{})
		zipBytes, zipHash := newTestUpdateZip(t, fakeExePayload("v1.3.0", "000029_next.sql"))
		var srv *httptest.Server
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/repos/Mirai3103/open-pos/releases/latest":
				w.Header().Set("Content-Type", "application/json")
				_, _ = fmt.Fprintf(w, `{
					"tag_name": "v1.3.0",
					"assets": [
						{"name": "open-pos_v1.3.0_windows_amd64.zip", "browser_download_url": "%s/dl/open-pos.zip"},
						{"name": "SHA256SUMS.txt", "browser_download_url": "%s/dl/SHA256SUMS.txt"}
					]
				}`, srv.URL, srv.URL)
			case "/dl/SHA256SUMS.txt":
				_, _ = fmt.Fprintf(w, "%s  open-pos_v1.3.0_windows_amd64.zip\n", zipHash)
			case "/dl/open-pos.zip":
				select {
				case downloadEntered <- struct{}{}:
				default:
				}
				<-downloadBlocked
				_, _ = w.Write(zipBytes)
			}
		}))
		defer srv.Close()

		c.updater.httpClient = srv.Client()
		c.updater.manifest = provision.Manifest{GitHubAPIBase: srv.URL, GitHubOwner: "Mirai3103", GitHubRepo: "open-pos"}

		applyErrCh := make(chan error, 1)
		go func() {
			_, err := c.ApplyOnlineUpdate(context.Background())
			applyErrCh <- err
		}()

		select {
		case <-downloadEntered:
		case <-time.After(3 * time.Second):
			close(downloadBlocked)
			t.Fatal("ApplyOnlineUpdate did not reach staging download in time")
		}

		if err := c.SwitchDataDir(context.Background(), dirB); err == nil {
			close(downloadBlocked)
			<-applyErrCh
			t.Fatal("SwitchDataDir must refuse while Staging is true")
		}

		close(downloadBlocked)
		if err := <-applyErrCh; err != nil {
			t.Fatalf("ApplyOnlineUpdate() error = %v", err)
		}
	})
}

func TestApplyUpdateWaitsForInFlightBackupAndPausesScheduler(t *testing.T) {
	dir, layout := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, false, false)
	st := stageFakeUpdateOnDisk(t, layout, "v1.3.0", "000029_next.sql")

	pg := newUpdateFakePG("000028_init.sql", 28)
	c, svcPtr := wireUpdateCoordinator(t, dir, "v1.2.0", pg, func(l workspace.Layout) *updateFakeService {
		return newUpdateFakeService(l, supervisor.SystemSnapshot{
			Postgres: supervisor.ServiceStatus{ID: supervisor.ServicePostgres, State: supervisor.StateRunning, Healthy: true},
			Server:   supervisor.ServiceStatus{ID: supervisor.ServiceServer, State: supervisor.StateRunning, Healthy: true, Version: "v1.2.0"},
		})
	}, nil, nil)
	c.backup.tick = 10 * time.Millisecond
	defer func() { _ = c.Shutdown(context.Background()) }()

	if err := c.Boot(context.Background(), false); err != nil {
		t.Fatalf("Boot() error = %v", err)
	}

	// Start an in-flight backup and hold it inside Dump.
	pg.mu.Lock()
	pg.block = make(chan struct{})
	pg.started = make(chan struct{}, 1)
	pg.mu.Unlock()

	backupErrCh := make(chan error, 1)
	go func() {
		_, err := c.BackupNow(context.Background())
		backupErrCh <- err
	}()

	select {
	case <-pg.started:
	case <-time.After(3 * time.Second):
		close(pg.block)
		t.Fatal("BackupNow did not start dump in time")
	}

	svc := *svcPtr
	applyStarted := make(chan struct{}, 1)
	applyHold := make(chan struct{})
	svc.mu.Lock()
	svc.startErr = func(ctx context.Context, exeBytes []byte) (string, error) {
		v := parseFakeExeVersion(exeBytes)
		if v == "v1.3.0" {
			select {
			case applyStarted <- struct{}{}:
			default:
			}
			<-applyHold
		}
		return v, nil
	}
	svc.mu.Unlock()

	applyErrCh := make(chan error, 1)
	go func() {
		_, err := c.ApplyStagedUpdate(context.Background(), st)
		applyErrCh <- err
	}()

	waitForCondition(t, 2*time.Second, "ApplyStagedUpdate to pause scheduler and mark Applying", func() bool {
		return c.UpdateStatus().Applying && !c.backup.scheduleInput().Enabled && c.backup.scheduleInput().Busy
	})

	// While BackupNow is still blocked, ApplyStaged must NOT have stopped Server or started safety backup.
	if len(svc.snapshotOrder()) != 0 {
		close(pg.block)
		close(applyHold)
		t.Fatalf("ApplyStaged touched services while BackupNow held runMu: order=%v", svc.snapshotOrder())
	}
	pg.mu.Lock()
	dumpsBeforeUnblock := pg.dumpCalls
	pg.mu.Unlock()
	if dumpsBeforeUnblock != 1 {
		close(pg.block)
		close(applyHold)
		t.Fatalf("expected only 1 dump (the in-flight backup), got %d", dumpsBeforeUnblock)
	}

	// Finish in-flight backup; ApplyStaged proceeds into safety backup + swap + StartServer.
	close(pg.block)
	pg.mu.Lock()
	pg.block = nil
	pg.started = nil
	pg.mu.Unlock()

	if err := <-backupErrCh; err != nil {
		close(applyHold)
		t.Fatalf("BackupNow() error = %v", err)
	}

	select {
	case <-applyStarted:
	case <-time.After(3 * time.Second):
		close(applyHold)
		t.Fatal("ApplyStagedUpdate did not advance to StartServer after backup finished")
	}

	// Scheduler remains paused and BackupNow remains ErrBusy during apply.
	if in := c.backup.scheduleInput(); in.Enabled || !in.Busy {
		close(applyHold)
		t.Fatalf("expected backup scheduler paused during apply, got %+v", in)
	}
	if _, berr := c.BackupNow(context.Background()); !errors.Is(berr, backup.ErrBusy) {
		close(applyHold)
		t.Fatalf("expected BackupNow ErrBusy during apply, got %v", berr)
	}

	close(applyHold)
	if err := <-applyErrCh; err != nil {
		t.Fatalf("ApplyStagedUpdate() error = %v", err)
	}

	if in := c.backup.scheduleInput(); !in.Enabled || in.Busy {
		t.Fatalf("expected backup scheduler resumed after apply, got %+v", in)
	}
	if _, berr := c.BackupNow(context.Background()); berr != nil {
		t.Fatalf("BackupNow after apply error = %v", berr)
	}
}

func TestApplyOnlineUpdateReusesValidStagedOrStagesFresh(t *testing.T) {
	t.Run("reuses already-staged release matching LatestServerVersion", func(t *testing.T) {
		dir, layout := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, false, false)
		stageFakeUpdateOnDisk(t, layout, "v1.3.0", "000029_next.sql")

		zipHits := 0
		var srv *httptest.Server
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/repos/Mirai3103/open-pos/releases/latest":
				w.Header().Set("Content-Type", "application/json")
				_, _ = fmt.Fprintf(w, `{
					"tag_name": "v1.3.0",
					"assets": [
						{"name": "open-pos_v1.3.0_windows_amd64.zip", "browser_download_url": "%s/dl/open-pos.zip"},
						{"name": "SHA256SUMS.txt", "browser_download_url": "%s/dl/SHA256SUMS.txt"}
					]
				}`, srv.URL, srv.URL)
			default:
				zipHits++
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()

		pg := newUpdateFakePG("000028_init.sql", 28)
		c, _ := wireUpdateCoordinator(t, dir, "v1.2.0", pg, func(l workspace.Layout) *updateFakeService {
			return newUpdateFakeService(l, supervisor.SystemSnapshot{
				Postgres: supervisor.ServiceStatus{ID: supervisor.ServicePostgres, State: supervisor.StateRunning, Healthy: true},
				Server:   supervisor.ServiceStatus{ID: supervisor.ServiceServer, State: supervisor.StateRunning, Healthy: true, Version: "v1.2.0"},
			})
		}, nil, nil)
		c.updater.httpClient = srv.Client()
		c.updater.manifest = provision.Manifest{GitHubAPIBase: srv.URL, GitHubOwner: "Mirai3103", GitHubRepo: "open-pos"}
		defer func() { _ = c.Shutdown(context.Background()) }()

		if err := c.Boot(context.Background(), false); err != nil {
			t.Fatal(err)
		}
		if _, err := c.CheckForUpdates(context.Background()); err != nil {
			t.Fatal(err)
		}
		res, err := c.ApplyOnlineUpdate(context.Background())
		if err != nil {
			t.Fatalf("ApplyOnlineUpdate() error = %v", err)
		}
		if res.ToVersion != "v1.3.0" {
			t.Fatalf("ToVersion = %q, want v1.3.0", res.ToVersion)
		}
		if zipHits != 0 {
			t.Fatalf("expected already-staged binary to be reused without downloading zip/checksums, got %d hits", zipHits)
		}
		rawExe, _ := os.ReadFile(layout.ServerExe)
		if parseFakeExeVersion(rawExe) != "v1.3.0" {
			t.Fatalf("installed version = %q, want v1.3.0", parseFakeExeVersion(rawExe))
		}
	})

	t.Run("fetches release and stages fresh when nothing staged or tampered", func(t *testing.T) {
		dir, layout := writeUpdateWorkspace(t, "dev", "000028_init.sql", false, false, false)
		// Place a tampered staged v1.3.0 on disk so ApplyOnlineUpdate must re-stage!
		tampered := stageFakeUpdateOnDisk(t, layout, "v1.3.0", "000029_next.sql")
		if err := os.WriteFile(tampered.ExePath, []byte("corrupted"), 0o755); err != nil {
			t.Fatal(err)
		}

		zipBytes, zipHash := newTestUpdateZip(t, fakeExePayload("v1.3.0", "000029_next.sql"))
		downloads := 0
		var srv *httptest.Server
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/repos/Mirai3103/open-pos/releases/latest":
				w.Header().Set("Content-Type", "application/json")
				_, _ = fmt.Fprintf(w, `{
					"tag_name": "v1.3.0",
					"assets": [
						{"name": "open-pos_v1.3.0_windows_amd64.zip", "browser_download_url": "%s/dl/open-pos.zip"},
						{"name": "SHA256SUMS.txt", "browser_download_url": "%s/dl/SHA256SUMS.txt"}
					]
				}`, srv.URL, srv.URL)
			case "/dl/SHA256SUMS.txt":
				_, _ = fmt.Fprintf(w, "%s  open-pos_v1.3.0_windows_amd64.zip\n", zipHash)
			case "/dl/open-pos.zip":
				downloads++
				_, _ = w.Write(zipBytes)
			default:
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()

		pg := newUpdateFakePG("000028_init.sql", 28)
		c, _ := wireUpdateCoordinator(t, dir, "v1.0.0", pg, func(l workspace.Layout) *updateFakeService {
			return newUpdateFakeService(l, supervisor.SystemSnapshot{
				Postgres: supervisor.ServiceStatus{ID: supervisor.ServicePostgres, State: supervisor.StateRunning, Healthy: true},
				Server:   supervisor.ServiceStatus{ID: supervisor.ServiceServer, State: supervisor.StateRunning, Healthy: true, Version: "dev"},
			})
		}, nil, nil)
		c.updater.httpClient = srv.Client()
		c.updater.manifest = provision.Manifest{GitHubAPIBase: srv.URL, GitHubOwner: "Mirai3103", GitHubRepo: "open-pos"}
		defer func() { _ = c.Shutdown(context.Background()) }()

		if err := c.Boot(context.Background(), false); err != nil {
			t.Fatal(err)
		}
		// Notice: CheckForUpdates NOT called beforehand, and installed is "dev"!
		res, err := c.ApplyOnlineUpdate(context.Background())
		if err != nil {
			t.Fatalf("ApplyOnlineUpdate() error = %v", err)
		}
		if res.ToVersion != "v1.3.0" || downloads != 1 {
			t.Fatalf("res=%+v downloads=%d, want v1.3.0 and 1 download", res, downloads)
		}
		rawExe, _ := os.ReadFile(layout.ServerExe)
		if parseFakeExeVersion(rawExe) != "v1.3.0" {
			t.Fatalf("installed version = %q, want v1.3.0", parseFakeExeVersion(rawExe))
		}
	})
}

func TestCheckForUpdatesETag304AndQuietBackgroundErrors(t *testing.T) {
	dir, _ := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, true, false)

	mode := "ok"
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch mode {
		case "ok":
			w.Header().Set("ETag", `"etag-130"`)
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{
				"tag_name": "v1.3.0",
				"body": "Ghi chú phát hành v1.3.0",
				"html_url": "https://github.com/Mirai3103/open-pos/releases/tag/v1.3.0",
				"assets": [
					{"name": "open-pos_v1.3.0_windows_amd64.zip", "browser_download_url": "%s/dl/open-pos.zip"},
					{"name": "open-pos-launcher_v1.4.0_windows_amd64.exe", "browser_download_url": "%s/dl/launcher.exe"},
					{"name": "SHA256SUMS.txt", "browser_download_url": "%s/dl/SHA256SUMS.txt"}
				]
			}`, srv.URL, srv.URL, srv.URL)
		case "304":
			if got := r.Header.Get("If-None-Match"); got != `"etag-130"` {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusNotModified)
		case "fail":
			w.WriteHeader(http.StatusBadGateway)
		}
	}))
	defer srv.Close()

	var notes []string
	var notesMu sync.Mutex
	pg := newUpdateFakePG("000028_init.sql", 28)
	c, _ := wireUpdateCoordinator(t, dir, "1.2.0", pg, func(l workspace.Layout) *updateFakeService {
		return newUpdateFakeService(l, supervisor.SystemSnapshot{})
	}, &notes, &notesMu)
	c.updater.httpClient = srv.Client()
	c.updater.manifest = provision.Manifest{GitHubAPIBase: srv.URL, GitHubOwner: "Mirai3103", GitHubRepo: "open-pos"}
	defer func() { _ = c.Shutdown(context.Background()) }()

	if c.LauncherVersion() != "1.2.0" {
		t.Fatalf("LauncherVersion() = %q, want 1.2.0", c.LauncherVersion())
	}
	if err := c.Boot(context.Background(), false); err != nil {
		t.Fatal(err)
	}

	st1, err := c.CheckForUpdates(context.Background())
	if err != nil {
		t.Fatalf("CheckForUpdates(1) error = %v", err)
	}
	if !st1.ServerUpdateAvailable || !st1.LauncherUpdateAvailable || st1.LatestServerVersion != "v1.3.0" || st1.LatestLauncherVersion != "v1.4.0" {
		t.Fatalf("st1 = %+v", st1)
	}

	mode = "304"
	st2, err := c.CheckForUpdates(context.Background())
	if err != nil {
		t.Fatalf("CheckForUpdates(304) error = %v", err)
	}
	if !st2.ServerUpdateAvailable || st2.LatestServerVersion != "v1.3.0" || st2.ReleaseNotes != "Ghi chú phát hành v1.3.0" || st2.LastCheckError != "" {
		t.Fatalf("304 did not preserve cached release metadata: %+v", st2)
	}

	// Background error updates LastCheckError quietly without Notify spam.
	mode = "fail"
	c.updater.runBackgroundCycle(context.Background())
	st3 := c.UpdateStatus()
	if st3.LastCheckError == "" {
		t.Fatal("expected LastCheckError on background failure")
	}
	notesMu.Lock()
	noteCount := len(notes)
	notesMu.Unlock()
	if noteCount != 0 {
		t.Fatalf("expected 0 notifications on check failure, got %v", notes)
	}
}

func TestStageLocalUpdateAndCancelUpdateAndShutdown(t *testing.T) {
	dir, layout := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, false, false)
	pg := newUpdateFakePG("000028_init.sql", 28)
	c, _ := wireUpdateCoordinator(t, dir, "v1.2.0", pg, func(l workspace.Layout) *updateFakeService {
		return newUpdateFakeService(l, supervisor.SystemSnapshot{
			Postgres: supervisor.ServiceStatus{ID: supervisor.ServicePostgres, State: supervisor.StateRunning, Healthy: true},
			Server:   supervisor.ServiceStatus{ID: supervisor.ServiceServer, State: supervisor.StateRunning, Healthy: true, Version: "v1.2.0"},
		})
	}, nil, nil)

	if err := c.Boot(context.Background(), false); err != nil {
		t.Fatal(err)
	}

	// Local offline staging + apply.
	localExe := filepath.Join(t.TempDir(), "open-pos-offline.exe")
	if err := os.WriteFile(localExe, fakeExePayload("v1.4.0", "000030_offline.sql"), 0o755); err != nil {
		t.Fatal(err)
	}
	st, err := c.StageLocalUpdate(context.Background(), localExe)
	if err != nil {
		t.Fatalf("StageLocalUpdate() error = %v", err)
	}
	if st.Version != "v1.4.0" || st.SchemaVersion != "000030_offline.sql" {
		t.Fatalf("staged = %+v", st)
	}
	if us := c.UpdateStatus(); !us.StagedReady || us.StagedVersion != "v1.4.0" {
		t.Fatalf("UpdateStatus = %+v", us)
	}

	// CancelUpdate cancels an in-flight check/download.
	reqEntered := make(chan struct{}, 1)
	reqRelease := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case reqEntered <- struct{}{}:
		default:
		}
		select {
		case <-r.Context().Done():
		case <-reqRelease:
		}
	}))
	defer srv.Close()
	defer close(reqRelease)
	c.updater.httpClient = srv.Client()
	c.updater.manifest = provision.Manifest{GitHubAPIBase: srv.URL, GitHubOwner: "Mirai3103", GitHubRepo: "open-pos"}

	checkErrCh := make(chan error, 1)
	go func() {
		_, cerr := c.CheckForUpdates(context.Background())
		checkErrCh <- cerr
	}()
	select {
	case <-reqEntered:
	case <-time.After(3 * time.Second):
		t.Fatal("CheckForUpdates did not enter HTTP server")
	}
	c.CancelUpdate()
	select {
	case cerr := <-checkErrCh:
		if cerr == nil {
			t.Fatal("expected CheckForUpdates to fail after CancelUpdate")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("CheckForUpdates did not stop on CancelUpdate")
	}

	// ApplyStagedUpdate succeeds cleanly and Shutdown waits for it if in flight.
	applyRes, err := c.ApplyStagedUpdate(context.Background(), st)
	if err != nil || applyRes.ToVersion != "v1.4.0" {
		t.Fatalf("ApplyStagedUpdate = (%+v, %v)", applyRes, err)
	}
	rawExe, _ := os.ReadFile(layout.ServerExe)
	if parseFakeExeVersion(rawExe) != "v1.4.0" {
		t.Fatalf("installed ServerExe = %q, want v1.4.0", parseFakeExeVersion(rawExe))
	}
	if err := c.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown() error = %v", err)
	}
}

func TestShutdownWaitsForActiveApplyWithoutCancelingSwap(t *testing.T) {
	dir, layout := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, false, false)
	st := stageFakeUpdateOnDisk(t, layout, "v1.3.0", "000029_next.sql")

	pg := newUpdateFakePG("000028_init.sql", 28)
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	var sawCanceled atomicBool
	c, _ := wireUpdateCoordinator(t, dir, "v1.2.0", pg, func(l workspace.Layout) *updateFakeService {
		svc := newUpdateFakeService(l, supervisor.SystemSnapshot{
			Postgres: supervisor.ServiceStatus{ID: supervisor.ServicePostgres, State: supervisor.StateRunning, Healthy: true},
			Server:   supervisor.ServiceStatus{ID: supervisor.ServiceServer, State: supervisor.StateRunning, Healthy: true, Version: "v1.2.0"},
		})
		svc.startErr = func(ctx context.Context, exeBytes []byte) (string, error) {
			v := parseFakeExeVersion(exeBytes)
			if v == "v1.3.0" {
				select {
				case entered <- struct{}{}:
				default:
				}
				<-release
				if ctx.Err() != nil {
					sawCanceled.set(true)
				}
			}
			return v, nil
		}
		return svc
	}, nil, nil)

	if err := c.Boot(context.Background(), false); err != nil {
		t.Fatal(err)
	}

	applyErrCh := make(chan error, 1)
	go func() {
		_, err := c.ApplyStagedUpdate(context.Background(), st)
		applyErrCh <- err
	}()

	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		close(release)
		t.Fatal("apply did not reach StartServer")
	}

	shutdownDone := make(chan error, 1)
	go func() {
		shutdownDone <- c.Shutdown(context.Background())
	}()

	select {
	case err := <-shutdownDone:
		close(release)
		t.Fatalf("Shutdown returned early while apply was active: %v", err)
	case <-time.After(80 * time.Millisecond):
	}

	close(release)
	if err := <-applyErrCh; err != nil {
		t.Fatalf("ApplyStagedUpdate() error = %v", err)
	}
	if sawCanceled.get() {
		t.Fatal("Shutdown must never cancel mid-apply swap context")
	}
	if err := <-shutdownDone; err != nil {
		t.Fatalf("Shutdown() error = %v", err)
	}
	rawExe, _ := os.ReadFile(layout.ServerExe)
	if parseFakeExeVersion(rawExe) != "v1.3.0" {
		t.Fatalf("expected apply to finish cleanly before shutdown, got %q", parseFakeExeVersion(rawExe))
	}
}

type atomicBool struct {
	mu sync.Mutex
	v  bool
}

func (a *atomicBool) set(v bool) {
	a.mu.Lock()
	a.v = v
	a.mu.Unlock()
}

func (a *atomicBool) get() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.v
}

func TestShutdownTimeoutStillStopsBackupAndServices(t *testing.T) {
	dir, layout := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, false, true)
	stageFakeUpdateOnDisk(t, layout, "v1.3.0", "000029_next.sql")

	pg := newUpdateFakePG("000028_init.sql", 28)
	applyEntered := make(chan struct{}, 1)
	release := make(chan struct{})
	c, svcPtr := wireUpdateCoordinator(t, dir, "v1.2.0", pg, func(l workspace.Layout) *updateFakeService {
		svc := newUpdateFakeService(l, supervisor.SystemSnapshot{})
		svc.startErr = func(_ context.Context, exeBytes []byte) (string, error) {
			v := parseFakeExeVersion(exeBytes)
			if v == "v1.3.0" {
				select {
				case applyEntered <- struct{}{}:
				default:
				}
				<-release
			}
			return v, nil
		}
		return svc
	}, nil, nil)

	if err := c.Boot(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	svc := *svcPtr
	select {
	case <-applyEntered:
	case <-time.After(3 * time.Second):
		close(release)
		t.Fatal("boot auto-apply did not enter StartServer")
	}

	shortCtx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	err := c.Shutdown(shortCtx)
	if !errors.Is(err, context.DeadlineExceeded) {
		close(release)
		t.Fatalf("Shutdown(shortCtx) error = %v, want context.DeadlineExceeded", err)
	}

	// Backup scheduler, child services, and workspace log must still have been cleaned up.
	c.backup.mu.Lock()
	sched := c.backup.sched
	c.backup.mu.Unlock()
	if sched != nil {
		close(release)
		t.Fatal("expected backup scheduler to be stopped even on bounded Shutdown timeout")
	}
	order := svc.snapshotOrder()
	hasStopAll := false
	for _, op := range order {
		if op == "stop-all" {
			hasStopAll = true
			break
		}
	}
	svc.mu.Lock()
	svcClosed := svc.closed
	svc.mu.Unlock()
	if !hasStopAll || !svcClosed {
		close(release)
		t.Fatalf("expected StopAll and Close even on bounded Shutdown timeout, order=%v closed=%v", order, svcClosed)
	}
	// On Windows, launcher.log cannot be removed if still open by the process logger.
	if remErr := os.Remove(layout.LauncherLog); remErr != nil && !errors.Is(remErr, os.ErrNotExist) {
		close(release)
		t.Fatalf("expected launcher.log closed on Shutdown timeout, remove err=%v", remErr)
	}

	close(release)
	waitForCondition(t, 3*time.Second, "boot auto-apply goroutine exit", func() bool {
		c.mu.Lock()
		done := c.autoStartDone
		c.mu.Unlock()
		if done == nil {
			return true
		}
		select {
		case <-done:
			return true
		default:
			return false
		}
	})
}

func TestSwitchDataDirTimeoutPreservesUpdaterLoop(t *testing.T) {
	dirA, _ := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, true, false)
	dirB, _ := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, true, false)

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/repos/Mirai3103/open-pos/releases/latest" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"tag_name":"v1.3.0","assets":[{"name":"open-pos_v1.3.0_windows_amd64.zip","browser_download_url":"%s/dl/z.zip"},{"name":"SHA256SUMS.txt","browser_download_url":"%s/dl/s.txt"}]}`, srv.URL, srv.URL)
		}
	}))
	defer srv.Close()

	runnerEntered := make(chan struct{}, 1)
	runnerRelease := make(chan struct{})
	var releaseOnce sync.Once
	defer releaseOnce.Do(func() { close(runnerRelease) })

	pg := newUpdateFakePG("000028_init.sql", 28)
	c, _ := wireUpdateCoordinator(t, dirA, "v1.2.0", pg, func(l workspace.Layout) *updateFakeService {
		return newUpdateFakeService(l, supervisor.SystemSnapshot{})
	}, nil, nil)
	c.updater.httpClient = srv.Client()
	c.updater.manifest = provision.Manifest{GitHubAPIBase: srv.URL, GitHubOwner: "Mirai3103", GitHubRepo: "open-pos"}
	baseRunner := fakeCmdRunnerForWorkspace()
	var blockNextRunner atomicBool
	c.updater.runner = func(ctx context.Context, exe string, args []string, env []string) ([]byte, error) {
		if blockNextRunner.get() {
			select {
			case runnerEntered <- struct{}{}:
			default:
			}
			// Deliberately ignore ctx until runnerRelease closes so stop(shortCtx) times out.
			<-runnerRelease
		}
		return baseRunner(ctx, exe, args, env)
	}
	defer func() { _ = c.Shutdown(context.Background()) }()

	if err := c.Boot(context.Background(), false); err != nil {
		t.Fatal(err)
	}

	blockNextRunner.set(true)
	checkDone := make(chan error, 1)
	go func() {
		_, err := c.CheckForUpdates(context.Background())
		checkDone <- err
	}()
	select {
	case <-runnerEntered:
	case <-time.After(3 * time.Second):
		t.Fatal("CheckForUpdates did not reach runner")
	}

	shortCtx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	err := c.SwitchDataDir(shortCtx, dirB)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("SwitchDataDir(shortCtx) error = %v, want context.DeadlineExceeded", err)
	}

	blockNextRunner.set(false)
	releaseOnce.Do(func() { close(runnerRelease) })
	<-checkDone

	if c.Layout().Root != dirA {
		t.Fatalf("expected coordinator to remain on %q, got %q", dirA, c.Layout().Root)
	}
	// Updater background loop must still be alive (not permanently killed).
	waitForCondition(t, 2*time.Second, "updater loop alive on old workspace", func() bool {
		c.updater.mu.Lock()
		loopDone := c.updater.loopDone
		c.updater.mu.Unlock()
		if loopDone == nil {
			return false
		}
		select {
		case <-loopDone:
			return false
		default:
			return true
		}
	})
	if st, cerr := c.CheckForUpdates(context.Background()); cerr != nil || st.LatestServerVersion != "v1.3.0" {
		t.Fatalf("expected CheckForUpdates to still work on preserved workspace: st=%+v err=%v", st, cerr)
	}
}

func TestApplyOnlineUpdateIsBusyThroughCheckReuseAndWorkspaceGuard(t *testing.T) {
	t.Run("SwitchDataDir refused while ApplyOnlineUpdate is checking metadata", func(t *testing.T) {
		dirA, _ := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, false, false)
		dirB, _ := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, false, false)
		zipBytes, zipHash := newTestUpdateZip(t, fakeExePayload("v1.3.0", "000029_next.sql"))

		checkEntered := make(chan struct{}, 1)
		checkRelease := make(chan struct{})
		var releaseOnce sync.Once
		defer releaseOnce.Do(func() { close(checkRelease) })

		var srv *httptest.Server
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/repos/Mirai3103/open-pos/releases/latest":
				select {
				case checkEntered <- struct{}{}:
				default:
				}
				<-checkRelease
				w.Header().Set("Content-Type", "application/json")
				_, _ = fmt.Fprintf(w, `{
					"tag_name": "v1.3.0",
					"assets": [
						{"name": "open-pos_v1.3.0_windows_amd64.zip", "browser_download_url": "%s/dl/open-pos.zip"},
						{"name": "SHA256SUMS.txt", "browser_download_url": "%s/dl/SHA256SUMS.txt"}
					]
				}`, srv.URL, srv.URL)
			case "/dl/SHA256SUMS.txt":
				_, _ = fmt.Fprintf(w, "%s  open-pos_v1.3.0_windows_amd64.zip\n", zipHash)
			case "/dl/open-pos.zip":
				_, _ = w.Write(zipBytes)
			}
		}))
		defer srv.Close()

		pg := newUpdateFakePG("000028_init.sql", 28)
		c, _ := wireUpdateCoordinator(t, dirA, "v1.2.0", pg, func(l workspace.Layout) *updateFakeService {
			return newUpdateFakeService(l, supervisor.SystemSnapshot{})
		}, nil, nil)
		c.updater.httpClient = srv.Client()
		c.updater.manifest = provision.Manifest{GitHubAPIBase: srv.URL, GitHubOwner: "Mirai3103", GitHubRepo: "open-pos"}
		defer func() { _ = c.Shutdown(context.Background()) }()

		if err := c.Boot(context.Background(), false); err != nil {
			t.Fatal(err)
		}

		applyErrCh := make(chan error, 1)
		go func() {
			_, err := c.ApplyOnlineUpdate(context.Background())
			applyErrCh <- err
		}()

		select {
		case <-checkEntered:
		case <-time.After(3 * time.Second):
			t.Fatal("ApplyOnlineUpdate did not enter metadata check")
		}

		if err := c.SwitchDataDir(context.Background(), dirB); err == nil {
			releaseOnce.Do(func() { close(checkRelease) })
			<-applyErrCh
			t.Fatal("SwitchDataDir must refuse while ApplyOnlineUpdate is preparing/checking")
		}

		releaseOnce.Do(func() { close(checkRelease) })
		if err := <-applyErrCh; err != nil {
			t.Fatalf("ApplyOnlineUpdate() error = %v", err)
		}
	})

	t.Run("ApplyStagedUpdate rejects staged binary from a different workspace", func(t *testing.T) {
		dirA, layoutA := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, false, false)
		dirB, _ := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, false, false)
		stA := stageFakeUpdateOnDisk(t, layoutA, "v1.3.0", "000029_next.sql")

		pg := newUpdateFakePG("000028_init.sql", 28)
		c, _ := wireUpdateCoordinator(t, dirA, "v1.2.0", pg, func(l workspace.Layout) *updateFakeService {
			return newUpdateFakeService(l, supervisor.SystemSnapshot{})
		}, nil, nil)
		defer func() { _ = c.Shutdown(context.Background()) }()

		if err := c.Boot(context.Background(), false); err != nil {
			t.Fatal(err)
		}
		if err := c.SwitchDataDir(context.Background(), dirB); err != nil {
			t.Fatal(err)
		}
		if _, err := c.ApplyStagedUpdate(context.Background(), stA); !errors.Is(err, updater.ErrInvalidPackage) {
			t.Fatalf("ApplyStagedUpdate(stA on dirB) error = %v, want ErrInvalidPackage", err)
		}
	})
}

func TestSwitchDataDirAndShutdownPreventQueuedStageEntry(t *testing.T) {
	t.Run("queued StageLocalUpdate aborts on SwitchDataDir without staging into new workspace", func(t *testing.T) {
		dirA, _ := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, false, false)
		dirB, layoutB := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, false, false)

		localExe := filepath.Join(t.TempDir(), "open-pos.exe")
		if err := os.WriteFile(localExe, fakeExePayload("v1.4.0", "000030_offline.sql"), 0o755); err != nil {
			t.Fatal(err)
		}

		checkEntered := make(chan struct{}, 1)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case checkEntered <- struct{}{}:
			default:
			}
			<-r.Context().Done()
		}))
		defer srv.Close()

		pg := newUpdateFakePG("000028_init.sql", 28)
		c, _ := wireUpdateCoordinator(t, dirA, "v1.2.0", pg, func(l workspace.Layout) *updateFakeService {
			return newUpdateFakeService(l, supervisor.SystemSnapshot{})
		}, nil, nil)
		c.updater.httpClient = srv.Client()
		c.updater.manifest = provision.Manifest{GitHubAPIBase: srv.URL, GitHubOwner: "Mirai3103", GitHubRepo: "open-pos"}
		defer func() { _ = c.Shutdown(context.Background()) }()

		if err := c.Boot(context.Background(), false); err != nil {
			t.Fatal(err)
		}

		checkErrCh := make(chan error, 1)
		go func() {
			_, err := c.CheckForUpdates(context.Background())
			checkErrCh <- err
		}()
		select {
		case <-checkEntered:
		case <-time.After(3 * time.Second):
			t.Fatal("CheckForUpdates did not enter HTTP handler")
		}

		// Queue StageLocalUpdate behind CheckForUpdates holding the stage lock.
		stageErrCh := make(chan error, 1)
		go func() {
			_, err := c.StageLocalUpdate(context.Background(), localExe)
			stageErrCh <- err
		}()
		time.Sleep(30 * time.Millisecond)

		if err := c.SwitchDataDir(context.Background(), dirB); err != nil {
			t.Fatalf("SwitchDataDir(B) error = %v", err)
		}
		if err := <-checkErrCh; err == nil {
			t.Fatal("expected CheckForUpdates to abort on SwitchDataDir")
		}
		if err := <-stageErrCh; err == nil {
			t.Fatal("expected queued StageLocalUpdate to abort on SwitchDataDir")
		}
		if _, ok, _ := updater.LoadBestStaged(layoutB.UpdatesDir); ok {
			t.Fatal("queued StageLocalUpdate from old workspace must not stage into dirB")
		}
	})

	t.Run("queued StageLocalUpdate aborts on Shutdown without staging", func(t *testing.T) {
		dirA, layoutA := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, false, false)

		localExe := filepath.Join(t.TempDir(), "open-pos.exe")
		if err := os.WriteFile(localExe, fakeExePayload("v1.4.0", "000030_offline.sql"), 0o755); err != nil {
			t.Fatal(err)
		}

		checkEntered := make(chan struct{}, 1)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case checkEntered <- struct{}{}:
			default:
			}
			<-r.Context().Done()
		}))
		defer srv.Close()

		pg := newUpdateFakePG("000028_init.sql", 28)
		c, _ := wireUpdateCoordinator(t, dirA, "v1.2.0", pg, func(l workspace.Layout) *updateFakeService {
			return newUpdateFakeService(l, supervisor.SystemSnapshot{})
		}, nil, nil)
		c.updater.httpClient = srv.Client()
		c.updater.manifest = provision.Manifest{GitHubAPIBase: srv.URL, GitHubOwner: "Mirai3103", GitHubRepo: "open-pos"}

		if err := c.Boot(context.Background(), false); err != nil {
			t.Fatal(err)
		}

		checkErrCh := make(chan error, 1)
		go func() {
			_, err := c.CheckForUpdates(context.Background())
			checkErrCh <- err
		}()
		select {
		case <-checkEntered:
		case <-time.After(3 * time.Second):
			t.Fatal("CheckForUpdates did not enter HTTP handler")
		}

		stageErrCh := make(chan error, 1)
		go func() {
			_, err := c.StageLocalUpdate(context.Background(), localExe)
			stageErrCh <- err
		}()
		time.Sleep(30 * time.Millisecond)

		if err := c.Shutdown(context.Background()); err != nil {
			t.Fatalf("Shutdown() error = %v", err)
		}
		<-checkErrCh
		if err := <-stageErrCh; err == nil {
			t.Fatal("expected queued StageLocalUpdate to abort on Shutdown")
		}
		if _, ok, _ := updater.LoadBestStaged(layoutA.UpdatesDir); ok {
			t.Fatal("queued StageLocalUpdate must not stage after Shutdown")
		}
	})
}

func TestBackgroundAutoStageDoesNotRunConcurrentlyWithApplyStaged(t *testing.T) {
	t.Run("background check skips auto-staging and preserves Progress while Applying", func(t *testing.T) {
		dir, layout := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, true, true)
		st := stageFakeUpdateOnDisk(t, layout, "v1.3.0", "000029_next.sql")

		zipDownloaded := false
		var srv *httptest.Server
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/repos/Mirai3103/open-pos/releases/latest":
				w.Header().Set("Content-Type", "application/json")
				_, _ = fmt.Fprintf(w, `{
					"tag_name": "v1.4.0",
					"assets": [
						{"name": "open-pos_v1.4.0_windows_amd64.zip", "browser_download_url": "%s/dl/open-pos.zip"},
						{"name": "SHA256SUMS.txt", "browser_download_url": "%s/dl/SHA256SUMS.txt"}
					]
				}`, srv.URL, srv.URL)
			case "/dl/SHA256SUMS.txt", "/dl/open-pos.zip":
				zipDownloaded = true
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()

		pg := newUpdateFakePG("000028_init.sql", 28)
		applyEntered := make(chan struct{}, 1)
		applyRelease := make(chan struct{})
		c, _ := wireUpdateCoordinator(t, dir, "v1.2.0", pg, func(l workspace.Layout) *updateFakeService {
			svc := newUpdateFakeService(l, supervisor.SystemSnapshot{
				Postgres: supervisor.ServiceStatus{ID: supervisor.ServicePostgres, State: supervisor.StateRunning, Healthy: true},
				Server:   supervisor.ServiceStatus{ID: supervisor.ServiceServer, State: supervisor.StateRunning, Healthy: true, Version: "v1.2.0"},
			})
			svc.startErr = func(_ context.Context, exeBytes []byte) (string, error) {
				v := parseFakeExeVersion(exeBytes)
				if v == "v1.3.0" {
					select {
					case applyEntered <- struct{}{}:
					default:
					}
					<-applyRelease
				}
				return v, nil
			}
			return svc
		}, nil, nil)
		c.updater.httpClient = srv.Client()
		c.updater.manifest = provision.Manifest{GitHubAPIBase: srv.URL, GitHubOwner: "Mirai3103", GitHubRepo: "open-pos"}
		defer func() { _ = c.Shutdown(context.Background()) }()

		// Not Boot: with auto_apply on, Boot applies the staged update itself in the
		// background and would race the call below.
		if err := c.OpenExistingWorkspace(context.Background(), dir); err != nil {
			t.Fatal(err)
		}

		applyErrCh := make(chan error, 1)
		go func() {
			_, err := c.ApplyStagedUpdate(context.Background(), st)
			applyErrCh <- err
		}()

		select {
		case <-applyEntered:
		case <-time.After(3 * time.Second):
			close(applyRelease)
			t.Fatal("apply did not enter StartServer")
		}

		// Trigger background check cycle while ApplyStagedUpdate is active.
		c.updater.runBackgroundCycle(context.Background())

		us := c.UpdateStatus()
		if us.Staging {
			close(applyRelease)
			t.Fatal("background auto-staging must not run while Applying is true")
		}
		if us.Progress.Stage != updater.StageStartServer {
			close(applyRelease)
			t.Fatalf("background check clobbered ApplyStaged Progress: got %+v, want stage=%s", us.Progress, updater.StageStartServer)
		}
		if zipDownloaded {
			close(applyRelease)
			t.Fatal("background check must not download zip while Applying is true")
		}

		close(applyRelease)
		if err := <-applyErrCh; err != nil {
			t.Fatalf("ApplyStagedUpdate() error = %v", err)
		}
	})

	t.Run("ApplyStagedUpdate cancels in-flight background auto-stage before touching UpdatesDir", func(t *testing.T) {
		dir, layout := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, true, true)
		st130 := stageFakeUpdateOnDisk(t, layout, "v1.3.0", "000029_next.sql")
		zipBytes, zipHash := newTestUpdateZip(t, fakeExePayload("v1.4.0", "000030_next.sql"))

		dlEntered := make(chan struct{}, 1)
		dlCanceled := make(chan struct{}, 1)
		var srv *httptest.Server
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/repos/Mirai3103/open-pos/releases/latest":
				w.Header().Set("Content-Type", "application/json")
				_, _ = fmt.Fprintf(w, `{
					"tag_name": "v1.4.0",
					"assets": [
						{"name": "open-pos_v1.4.0_windows_amd64.zip", "browser_download_url": "%s/dl/open-pos.zip"},
						{"name": "SHA256SUMS.txt", "browser_download_url": "%s/dl/SHA256SUMS.txt"}
					]
				}`, srv.URL, srv.URL)
			case "/dl/SHA256SUMS.txt":
				_, _ = fmt.Fprintf(w, "%s  open-pos_v1.4.0_windows_amd64.zip\n", zipHash)
			case "/dl/open-pos.zip":
				select {
				case dlEntered <- struct{}{}:
				default:
				}
				<-r.Context().Done()
				select {
				case dlCanceled <- struct{}{}:
				default:
				}
				_ = zipBytes
			}
		}))
		defer srv.Close()

		pg := newUpdateFakePG("000028_init.sql", 28)
		c, _ := wireUpdateCoordinator(t, dir, "v1.2.0", pg, func(l workspace.Layout) *updateFakeService {
			return newUpdateFakeService(l, supervisor.SystemSnapshot{
				Postgres: supervisor.ServiceStatus{ID: supervisor.ServicePostgres, State: supervisor.StateRunning, Healthy: true},
				Server:   supervisor.ServiceStatus{ID: supervisor.ServiceServer, State: supervisor.StateRunning, Healthy: true, Version: "v1.2.0"},
			})
		}, nil, nil)
		c.updater.httpClient = srv.Client()
		c.updater.manifest = provision.Manifest{GitHubAPIBase: srv.URL, GitHubOwner: "Mirai3103", GitHubRepo: "open-pos"}
		c.updater.initialDelay = 5 * time.Millisecond
		defer func() { _ = c.Shutdown(context.Background()) }()

		if err := c.OpenExistingWorkspace(context.Background(), dir); err != nil {
			t.Fatal(err)
		}

		select {
		case <-dlEntered:
		case <-time.After(3 * time.Second):
			t.Fatal("background auto-stage did not enter download")
		}

		res, err := c.ApplyStagedUpdate(context.Background(), st130)
		if err != nil {
			t.Fatalf("ApplyStagedUpdate() error = %v", err)
		}
		if res.ToVersion != "v1.3.0" {
			t.Fatalf("ToVersion = %q, want v1.3.0", res.ToVersion)
		}
		select {
		case <-dlCanceled:
		case <-time.After(1 * time.Second):
			t.Fatal("expected in-flight background auto-stage download to be canceled before ApplyStaged")
		}
	})
}

type blockingDumpPG struct {
	backup.PGTools
	started chan struct{}
	release chan struct{}
}

func (p *blockingDumpPG) Dump(_ context.Context, db, out string) error {
	select {
	case p.started <- struct{}{}:
	default:
	}
	<-p.release
	return os.WriteFile(out, []byte("PGDUMP"), 0o644)
}

func TestSwitchDataDirTimeoutWhileBackupRunMuHeldReturnsPromptlyAndRestoresScheduler(t *testing.T) {
	dirA, _ := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, true, false)
	dirB, _ := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, true, false)

	basePG := newUpdateFakePG("000028_init.sql", 28)
	dumpStarted := make(chan struct{}, 1)
	dumpRelease := make(chan struct{})
	var releaseOnce sync.Once
	defer releaseOnce.Do(func() { close(dumpRelease) })

	blockingPG := &blockingDumpPG{
		PGTools: basePG,
		started: dumpStarted,
		release: dumpRelease,
	}

	c, _ := wireUpdateCoordinator(t, dirA, "v1.2.0", basePG, func(l workspace.Layout) *updateFakeService {
		return newUpdateFakeService(l, supervisor.SystemSnapshot{
			Postgres: supervisor.ServiceStatus{ID: supervisor.ServicePostgres, State: supervisor.StateRunning, Healthy: true},
			Server:   supervisor.ServiceStatus{ID: supervisor.ServiceServer, State: supervisor.StateRunning, Healthy: true, Version: "v1.2.0"},
		})
	}, nil, nil)
	c.backup.newTools = func(workspace.Layout, config.Config, string) backup.PGTools { return blockingPG }
	defer func() {
		releaseOnce.Do(func() { close(dumpRelease) })
		_ = c.Shutdown(context.Background())
	}()

	if err := c.Boot(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if !c.backup.hasScheduler() || !c.updater.hasLoop() {
		t.Fatal("precondition: expected both backup scheduler and updater loop active")
	}

	backupErrCh := make(chan error, 1)
	go func() {
		_, err := c.BackupNow(context.Background())
		backupErrCh <- err
	}()

	select {
	case <-dumpStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("BackupNow did not enter Dump")
	}

	shortCtx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	switchDone := make(chan error, 1)
	go func() {
		switchDone <- c.SwitchDataDir(shortCtx, dirB)
	}()

	select {
	case err := <-switchDone:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("SwitchDataDir(shortCtx) error = %v, want context.DeadlineExceeded", err)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("SwitchDataDir blocked on backup runMu inside restoreLoops instead of returning promptly on ctx timeout")
	}

	if c.Layout().Root != dirA {
		t.Fatalf("expected coordinator to remain on %q, got %q", dirA, c.Layout().Root)
	}
	if !c.backup.hasScheduler() {
		t.Fatal("expected backup scheduler to be restored after failed SwitchDataDir")
	}
	waitForCondition(t, 2*time.Second, "updater loop restored after failed SwitchDataDir", func() bool {
		return c.updater.hasLoop()
	})

	// Unblock the in-flight backup and verify ops lock and backup job still complete cleanly.
	releaseOnce.Do(func() { close(dumpRelease) })
	if berr := <-backupErrCh; berr != nil {
		t.Fatalf("in-flight BackupNow() error = %v", berr)
	}
	if err := c.acquireOps(context.Background()); err != nil {
		t.Fatalf("expected ops lock to be released: %v", err)
	}
	c.releaseOps()
}

func TestBootAutoApplyAndBackgroundCheckOverlapDoesNotClobberOrRestage(t *testing.T) {
	t.Run("background check started before applyStagedAtBoot enters beginApply", func(t *testing.T) {
		dir, layout := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, true, true)
		stageFakeUpdateOnDisk(t, layout, "v1.3.0", "000029_next.sql")
		zipBytes, zipHash := newTestUpdateZip(t, fakeExePayload("v1.3.0", "000029_next.sql"))

		httpEntered := make(chan struct{}, 1)
		httpRelease := make(chan struct{})
		var releaseOnce sync.Once
		defer releaseOnce.Do(func() { close(httpRelease) })

		var dlMu sync.Mutex
		zipDownloads := 0

		var srv *httptest.Server
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/repos/Mirai3103/open-pos/releases/latest":
				select {
				case httpEntered <- struct{}{}:
				default:
				}
				select {
				case <-r.Context().Done():
					return
				case <-httpRelease:
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = fmt.Fprintf(w, `{
					"tag_name": "v1.3.0",
					"assets": [
						{"name": "open-pos_v1.3.0_windows_amd64.zip", "browser_download_url": "%s/dl/open-pos.zip"},
						{"name": "SHA256SUMS.txt", "browser_download_url": "%s/dl/SHA256SUMS.txt"}
					]
				}`, srv.URL, srv.URL)
			case "/dl/SHA256SUMS.txt":
				_, _ = fmt.Fprintf(w, "%s  open-pos_v1.3.0_windows_amd64.zip\n", zipHash)
			case "/dl/open-pos.zip":
				dlMu.Lock()
				zipDownloads++
				dlMu.Unlock()
				_, _ = w.Write(zipBytes)
			}
		}))
		defer srv.Close()

		pg := newUpdateFakePG("000028_init.sql", 28)
		c, _ := wireUpdateCoordinator(t, dir, "v1.2.0", pg, func(l workspace.Layout) *updateFakeService {
			return newUpdateFakeService(l, supervisor.SystemSnapshot{})
		}, nil, nil)
		c.updater.httpClient = srv.Client()
		c.updater.manifest = provision.Manifest{GitHubAPIBase: srv.URL, GitHubOwner: "Mirai3103", GitHubRepo: "open-pos"}
		c.updater.initialDelay = 5 * time.Millisecond
		c.updater.checkInterval = time.Hour
		defer func() {
			releaseOnce.Do(func() { close(httpRelease) })
			_ = c.Shutdown(context.Background())
		}()

		if err := c.OpenExistingWorkspace(context.Background(), dir); err != nil {
			t.Fatal(err)
		}
		select {
		case <-httpEntered:
		case <-time.After(3 * time.Second):
			t.Fatal("background check did not enter HTTP handler")
		}

		applyDone := make(chan struct{})
		go func() {
			defer close(applyDone)
			c.updater.applyStagedAtBoot(context.Background(), false)
		}()

		select {
		case <-applyDone:
		case <-time.After(500 * time.Millisecond):
			// If applyStagedAtBoot didn't cancel or wait, or finished already, release HTTP to expose stale write.
		}
		releaseOnce.Do(func() { close(httpRelease) })
		<-applyDone

		waitForCondition(t, 2*time.Second, "background check loop settled", func() bool {
			return !c.UpdateStatus().Checking && !c.UpdateStatus().Staging && !c.UpdateStatus().Applying
		})

		st := c.UpdateStatus()
		if st.InstalledServerVersion != "v1.3.0" {
			t.Fatalf("InstalledServerVersion = %q, want v1.3.0 (must not be clobbered by pre-swap check)", st.InstalledServerVersion)
		}
		if st.ServerUpdateAvailable {
			t.Fatalf("ServerUpdateAvailable = true after upgrading to v1.3.0: %+v", st)
		}
		if st.StagedReady {
			t.Fatalf("StagedReady = true after upgrading to v1.3.0: %+v", st)
		}
		if st.LastCheckError != "" {
			t.Fatalf("LastCheckError = %q, want empty after apply canceled background check", st.LastCheckError)
		}
		dlMu.Lock()
		gotDownloads := zipDownloads
		dlMu.Unlock()
		if gotDownloads != 0 {
			t.Fatalf("zipDownloads = %d, want 0 (must not re-download already-applied v1.3.0)", gotDownloads)
		}
	})

	t.Run("background check triggered during Boot auto-apply does not probe pre-swap or restage", func(t *testing.T) {
		dir, layout := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, true, true)
		stageFakeUpdateOnDisk(t, layout, "v1.3.0", "000029_next.sql")
		zipBytes, zipHash := newTestUpdateZip(t, fakeExePayload("v1.3.0", "000029_next.sql"))

		var dlMu sync.Mutex
		releaseHits := 0
		zipDownloads := 0
		var srv *httptest.Server
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/repos/Mirai3103/open-pos/releases/latest":
				dlMu.Lock()
				releaseHits++
				dlMu.Unlock()
				w.Header().Set("Content-Type", "application/json")
				_, _ = fmt.Fprintf(w, `{
					"tag_name": "v1.3.0",
					"assets": [
						{"name": "open-pos_v1.3.0_windows_amd64.zip", "browser_download_url": "%s/dl/open-pos.zip"},
						{"name": "SHA256SUMS.txt", "browser_download_url": "%s/dl/SHA256SUMS.txt"}
					]
				}`, srv.URL, srv.URL)
			case "/dl/SHA256SUMS.txt":
				_, _ = fmt.Fprintf(w, "%s  open-pos_v1.3.0_windows_amd64.zip\n", zipHash)
			case "/dl/open-pos.zip":
				dlMu.Lock()
				zipDownloads++
				dlMu.Unlock()
				_, _ = w.Write(zipBytes)
			}
		}))
		defer srv.Close()

		pg := newUpdateFakePG("000028_init.sql", 28)
		applyStarted := make(chan struct{}, 1)
		applyRelease := make(chan struct{})
		var releaseOnce sync.Once
		defer releaseOnce.Do(func() { close(applyRelease) })

		c, _ := wireUpdateCoordinator(t, dir, "v1.2.0", pg, func(l workspace.Layout) *updateFakeService {
			svc := newUpdateFakeService(l, supervisor.SystemSnapshot{})
			svc.startErr = func(_ context.Context, exeBytes []byte) (string, error) {
				v := parseFakeExeVersion(exeBytes)
				if v == "v1.3.0" {
					select {
					case applyStarted <- struct{}{}:
					default:
					}
					<-applyRelease
				}
				return v, nil
			}
			return svc
		}, nil, nil)
		c.updater.httpClient = srv.Client()
		c.updater.manifest = provision.Manifest{GitHubAPIBase: srv.URL, GitHubOwner: "Mirai3103", GitHubRepo: "open-pos"}
		c.updater.initialDelay = 15 * time.Millisecond
		c.updater.checkInterval = time.Hour
		defer func() {
			releaseOnce.Do(func() { close(applyRelease) })
			_ = c.Shutdown(context.Background())
		}()

		if err := c.Boot(context.Background(), false); err != nil {
			t.Fatal(err)
		}
		select {
		case <-applyStarted:
		case <-time.After(3 * time.Second):
			t.Fatal("boot auto-apply did not enter StartServer")
		}

		// Wait long enough for initialDelay (15ms) to trigger background check while Applying == true.
		time.Sleep(60 * time.Millisecond)
		releaseOnce.Do(func() { close(applyRelease) })

		waitForCondition(t, 3*time.Second, "boot auto-apply finished", func() bool {
			return !c.UpdateStatus().Applying && c.UpdateStatus().InstalledServerVersion == "v1.3.0"
		})
		st := c.UpdateStatus()
		if st.ServerUpdateAvailable || st.StagedReady {
			t.Fatalf("unexpected update available / staged after boot apply: %+v", st)
		}
		dlMu.Lock()
		gotDownloads := zipDownloads
		gotHits := releaseHits
		dlMu.Unlock()
		if gotHits != 0 || gotDownloads != 0 {
			t.Fatalf("expected background check skipped while Applying, got releaseHits=%d zipDownloads=%d", gotHits, gotDownloads)
		}
	})
}

func TestApplyStagedUpdateRejectsConcurrentStageLocalOrApplyOnline(t *testing.T) {
	t.Run("rejects ErrUpdateBusy while StageLocalUpdate is active", func(t *testing.T) {
		dir, layout := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, false, false)
		st130 := stageFakeUpdateOnDisk(t, layout, "v1.3.0", "000029_next.sql")

		localExe := filepath.Join(t.TempDir(), "open-pos-local.exe")
		if err := os.WriteFile(localExe, fakeExePayload("v1.4.0", "000030_offline.sql"), 0o755); err != nil {
			t.Fatal(err)
		}

		pg := newUpdateFakePG("000028_init.sql", 28)
		stageEntered := make(chan struct{}, 1)
		stageRelease := make(chan struct{})
		var releaseOnce sync.Once
		defer releaseOnce.Do(func() { close(stageRelease) })

		c, _ := wireUpdateCoordinator(t, dir, "v1.2.0", pg, func(l workspace.Layout) *updateFakeService {
			return newUpdateFakeService(l, supervisor.SystemSnapshot{
				Postgres: supervisor.ServiceStatus{ID: supervisor.ServicePostgres, State: supervisor.StateRunning, Healthy: true},
				Server:   supervisor.ServiceStatus{ID: supervisor.ServiceServer, State: supervisor.StateRunning, Healthy: true, Version: "v1.2.0"},
			})
		}, nil, nil)
		baseRunner := fakeCmdRunnerForWorkspace()
		c.updater.runner = func(ctx context.Context, exe string, args []string, env []string) ([]byte, error) {
			if strings.Contains(exe, "updates") {
				select {
				case stageEntered <- struct{}{}:
				default:
				}
				select {
				case <-stageRelease:
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			}
			return baseRunner(ctx, exe, args, env)
		}
		defer func() {
			releaseOnce.Do(func() { close(stageRelease) })
			_ = c.Shutdown(context.Background())
		}()

		if err := c.Boot(context.Background(), false); err != nil {
			t.Fatal(err)
		}

		stageErrCh := make(chan error, 1)
		go func() {
			_, err := c.StageLocalUpdate(context.Background(), localExe)
			stageErrCh <- err
		}()
		select {
		case <-stageEntered:
		case <-time.After(3 * time.Second):
			t.Fatal("StageLocalUpdate did not reach candidate preflight")
		}
		waitForCondition(t, time.Second, "Staging status visible", func() bool {
			return c.UpdateStatus().Staging
		})

		applyErrCh := make(chan error, 1)
		go func() {
			_, err := c.ApplyStagedUpdate(context.Background(), st130)
			applyErrCh <- err
		}()
		select {
		case err := <-applyErrCh:
			if !errors.Is(err, updater.ErrUpdateBusy) {
				t.Fatalf("ApplyStagedUpdate during StageLocalUpdate error = %v, want ErrUpdateBusy", err)
			}
		case <-time.After(500 * time.Millisecond):
			t.Fatal("ApplyStagedUpdate blocked instead of rejecting with ErrUpdateBusy during StageLocalUpdate")
		}

		if st := c.UpdateStatus(); !st.Staging || st.Applying || st.Progress.Stage == "" {
			t.Fatalf("ApplyStagedUpdate disturbed active StageLocalUpdate status: %+v", st)
		}
		if _, err := os.Stat(st130.Dir); err != nil {
			t.Fatalf("pre-staged dir deleted while StageLocalUpdate active: %v", err)
		}

		releaseOnce.Do(func() { close(stageRelease) })
		if err := <-stageErrCh; err != nil {
			t.Fatalf("StageLocalUpdate() error = %v", err)
		}
		if us := c.UpdateStatus(); !us.StagedReady || us.StagedVersion != "v1.4.0" {
			t.Fatalf("expected v1.4.0 staged after StageLocalUpdate, got %+v", us)
		}
	})

	t.Run("rejects ErrUpdateBusy while ApplyOnlineUpdate is preparing", func(t *testing.T) {
		dir, layout := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, false, false)
		st130 := stageFakeUpdateOnDisk(t, layout, "v1.3.0", "000029_next.sql")
		zipBytes, zipHash := newTestUpdateZip(t, fakeExePayload("v1.4.0", "000030_next.sql"))

		checkEntered := make(chan struct{}, 1)
		checkRelease := make(chan struct{})
		dlEntered := make(chan struct{}, 1)
		dlRelease := make(chan struct{})
		var checkOnce sync.Once
		var dlOnce sync.Once
		releaseAll := func() {
			checkOnce.Do(func() { close(checkRelease) })
			dlOnce.Do(func() { close(dlRelease) })
		}
		defer releaseAll()

		var srv *httptest.Server
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/repos/Mirai3103/open-pos/releases/latest":
				select {
				case checkEntered <- struct{}{}:
				default:
				}
				select {
				case <-checkRelease:
				case <-r.Context().Done():
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = fmt.Fprintf(w, `{
					"tag_name": "v1.4.0",
					"assets": [
						{"name": "open-pos_v1.4.0_windows_amd64.zip", "browser_download_url": "%s/dl/open-pos.zip"},
						{"name": "SHA256SUMS.txt", "browser_download_url": "%s/dl/SHA256SUMS.txt"}
					]
				}`, srv.URL, srv.URL)
			case "/dl/SHA256SUMS.txt":
				_, _ = fmt.Fprintf(w, "%s  open-pos_v1.4.0_windows_amd64.zip\n", zipHash)
			case "/dl/open-pos.zip":
				select {
				case dlEntered <- struct{}{}:
				default:
				}
				select {
				case <-dlRelease:
				case <-r.Context().Done():
					return
				}
				_, _ = w.Write(zipBytes)
			}
		}))
		defer srv.Close()

		pg := newUpdateFakePG("000028_init.sql", 28)
		c, _ := wireUpdateCoordinator(t, dir, "v1.2.0", pg, func(l workspace.Layout) *updateFakeService {
			return newUpdateFakeService(l, supervisor.SystemSnapshot{
				Postgres: supervisor.ServiceStatus{ID: supervisor.ServicePostgres, State: supervisor.StateRunning, Healthy: true},
				Server:   supervisor.ServiceStatus{ID: supervisor.ServiceServer, State: supervisor.StateRunning, Healthy: true, Version: "v1.2.0"},
			})
		}, nil, nil)
		c.updater.httpClient = srv.Client()
		c.updater.manifest = provision.Manifest{GitHubAPIBase: srv.URL, GitHubOwner: "Mirai3103", GitHubRepo: "open-pos"}
		defer func() {
			releaseAll()
			_ = c.Shutdown(context.Background())
		}()

		if err := c.Boot(context.Background(), false); err != nil {
			t.Fatal(err)
		}

		onlineErrCh := make(chan error, 1)
		go func() {
			_, err := c.ApplyOnlineUpdate(context.Background())
			onlineErrCh <- err
		}()

		// Phase 1: during online metadata check (onlinePreparing > 0, Staging == false).
		select {
		case <-checkEntered:
		case <-time.After(3 * time.Second):
			t.Fatal("ApplyOnlineUpdate did not reach metadata check")
		}
		errCh := make(chan error, 1)
		go func() {
			_, err := c.ApplyStagedUpdate(context.Background(), st130)
			errCh <- err
		}()
		select {
		case err := <-errCh:
			if !errors.Is(err, updater.ErrUpdateBusy) {
				t.Fatalf("ApplyStagedUpdate during online metadata check error = %v, want ErrUpdateBusy", err)
			}
		case <-time.After(500 * time.Millisecond):
			t.Fatal("ApplyStagedUpdate blocked during ApplyOnlineUpdate metadata check")
		}

		checkOnce.Do(func() { close(checkRelease) })

		// Phase 2: during online download (onlinePreparing > 0, Staging == true).
		select {
		case <-dlEntered:
		case <-time.After(3 * time.Second):
			t.Fatal("ApplyOnlineUpdate did not reach download")
		}
		errCh2 := make(chan error, 1)
		go func() {
			_, err := c.ApplyStagedUpdate(context.Background(), st130)
			errCh2 <- err
		}()
		select {
		case err := <-errCh2:
			if !errors.Is(err, updater.ErrUpdateBusy) {
				t.Fatalf("ApplyStagedUpdate during online download error = %v, want ErrUpdateBusy", err)
			}
		case <-time.After(500 * time.Millisecond):
			t.Fatal("ApplyStagedUpdate blocked during ApplyOnlineUpdate download")
		}

		dlOnce.Do(func() { close(dlRelease) })
		if err := <-onlineErrCh; err != nil {
			t.Fatalf("ApplyOnlineUpdate() error = %v", err)
		}
		rawExe, _ := os.ReadFile(layout.ServerExe)
		if parseFakeExeVersion(rawExe) != "v1.4.0" {
			t.Fatalf("installed ServerExe = %q, want v1.4.0", parseFakeExeVersion(rawExe))
		}
	})
}

func TestBootAutoApplySkipsWhenUnresolvedJournalsExist(t *testing.T) {
	t.Run("corrupt update journal skips boot auto-apply without overwriting", func(t *testing.T) {
		dir, layout := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", true, false, true)
		stageFakeUpdateOnDisk(t, layout, "v1.3.0", "000029_next.sql")

		corrupt := []byte("{corrupt-update-journal")
		if err := os.WriteFile(layout.UpdateJournalFile, corrupt, 0o644); err != nil {
			t.Fatal(err)
		}

		pg := newUpdateFakePG("000028_init.sql", 28)
		c, svcPtr := wireUpdateCoordinator(t, dir, "v1.2.0", pg, func(l workspace.Layout) *updateFakeService {
			return newUpdateFakeService(l, supervisor.SystemSnapshot{})
		}, nil, nil)
		defer func() { _ = c.Shutdown(context.Background()) }()

		if err := c.Boot(context.Background(), false); err != nil {
			t.Fatalf("Boot() error = %v", err)
		}
		svc := *svcPtr
		waitForCondition(t, 3*time.Second, "StartAll after skipped boot auto-apply", func() bool {
			return c.Snapshot().Server.State == supervisor.StateRunning && len(svc.snapshotOrder()) > 0
		})
		c.mu.Lock()
		done := c.autoStartDone
		c.mu.Unlock()
		if done != nil {
			<-done
		}

		gotJournal, err := os.ReadFile(layout.UpdateJournalFile)
		if err != nil || string(gotJournal) != string(corrupt) {
			t.Fatalf("corrupt update journal overwritten: err=%v got=%q", err, gotJournal)
		}
		if pg.dumpCalls != 0 {
			t.Fatalf("expected 0 safety backup dumps, got %d", pg.dumpCalls)
		}
		rawExe, _ := os.ReadFile(layout.ServerExe)
		if parseFakeExeVersion(rawExe) != "v1.2.0" {
			t.Fatalf("ServerExe = %q, want v1.2.0", parseFakeExeVersion(rawExe))
		}
		if c.UpdateStatus().LastApplyError == "" {
			t.Fatal("expected LastApplyError preserved from failed recoverInterrupted")
		}
	})

	t.Run("unresolved update journal from failed backup recovery preserves SafetyBackup and PreDBSchema", func(t *testing.T) {
		dir, layout := writeUpdateWorkspace(t, "v1.3.0", "000029_next.sql", false, false, true)
		stageFakeUpdateOnDisk(t, layout, "v1.4.0", "000030_next.sql")

		if err := os.WriteFile(layout.ServerPrevExe, fakeExePayload("v1.2.0", "000028_init.sql"), 0o755); err != nil {
			t.Fatal(err)
		}
		safetyPath := filepath.Join(layout.BackupsDir, "openpos-safety-preserve.opbak")
		if err := updater.WriteJournal(layout.UpdateJournalFile, updater.Journal{
			Stage:               updater.JournalSwapped,
			FromVersion:         "v1.2.0",
			ToVersion:           "v1.3.0",
			FromSchema:          "000028_init.sql",
			ToSchema:            "000029_next.sql",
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
		// Corrupt restore journal causes Backup.RecoverInterrupted to fail before update journal can be resolved.
		if err := os.WriteFile(backup.JournalPath(layout), []byte("{corrupt-restore"), 0o644); err != nil {
			t.Fatal(err)
		}

		pg := newUpdateFakePG("000028_init.sql", 28)
		c, _ := wireUpdateCoordinator(t, dir, "v1.2.0", pg, func(l workspace.Layout) *updateFakeService {
			return newUpdateFakeService(l, supervisor.SystemSnapshot{})
		}, nil, nil)
		defer func() { _ = c.Shutdown(context.Background()) }()

		if err := c.Boot(context.Background(), false); err != nil {
			t.Fatalf("Boot() error = %v", err)
		}
		c.mu.Lock()
		done := c.autoStartDone
		c.mu.Unlock()
		if done != nil {
			<-done
		}

		gotJournal, err := os.ReadFile(layout.UpdateJournalFile)
		if err != nil || string(gotJournal) != string(wantJournal) {
			t.Fatalf("update journal overwritten: err=%v got=%s want=%s", err, gotJournal, wantJournal)
		}
		if pg.dumpCalls != 0 {
			t.Fatalf("expected 0 safety backup dumps, got %d", pg.dumpCalls)
		}
		rawExe, _ := os.ReadFile(layout.ServerExe)
		if parseFakeExeVersion(rawExe) != "v1.2.0" {
			t.Fatalf("ServerExe = %q, want restored v1.2.0 without applying v1.4.0", parseFakeExeVersion(rawExe))
		}
		if c.UpdateStatus().LastApplyError == "" {
			t.Fatal("expected LastApplyError preserved from failed recoverInterrupted")
		}
	})

	t.Run("corrupt restore journal skips boot auto-apply", func(t *testing.T) {
		dir, layout := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, false, true)
		stageFakeUpdateOnDisk(t, layout, "v1.3.0", "000029_next.sql")

		corruptRestore := []byte("{corrupt-restore-journal")
		if err := os.WriteFile(backup.JournalPath(layout), corruptRestore, 0o644); err != nil {
			t.Fatal(err)
		}

		pg := newUpdateFakePG("000028_init.sql", 28)
		c, _ := wireUpdateCoordinator(t, dir, "v1.2.0", pg, func(l workspace.Layout) *updateFakeService {
			return newUpdateFakeService(l, supervisor.SystemSnapshot{})
		}, nil, nil)
		defer func() { _ = c.Shutdown(context.Background()) }()

		if err := c.Boot(context.Background(), false); err != nil {
			t.Fatalf("Boot() error = %v", err)
		}
		c.mu.Lock()
		done := c.autoStartDone
		c.mu.Unlock()
		if done != nil {
			<-done
		}

		gotRestore, err := os.ReadFile(backup.JournalPath(layout))
		if err != nil || string(gotRestore) != string(corruptRestore) {
			t.Fatalf("restore journal modified: err=%v got=%q", err, gotRestore)
		}
		if _, ok, _ := updater.ReadJournal(layout.UpdateJournalFile); ok {
			t.Fatal("expected no update journal created when restore journal unresolved")
		}
		if pg.dumpCalls != 0 {
			t.Fatalf("expected 0 safety backup dumps, got %d", pg.dumpCalls)
		}
		rawExe, _ := os.ReadFile(layout.ServerExe)
		if parseFakeExeVersion(rawExe) != "v1.2.0" {
			t.Fatalf("ServerExe = %q, want v1.2.0", parseFakeExeVersion(rawExe))
		}
		if c.UpdateStatus().LastApplyError == "" {
			t.Fatal("expected LastApplyError preserved from failed recoverInterrupted")
		}
	})
}

func TestSwitchDataDirFailureRestoresUpdateStatus(t *testing.T) {
	t.Run("svc.StopAll failure restores UpdateStatus immediately", func(t *testing.T) {
		dirA, layoutA := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, false, false)
		dirB, _ := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, false, false)
		stageFakeUpdateOnDisk(t, layoutA, "v1.3.0", "000029_next.sql")

		pg := newUpdateFakePG("000028_init.sql", 28)
		c, svcPtr := wireUpdateCoordinator(t, dirA, "v1.2.0", pg, func(l workspace.Layout) *updateFakeService {
			svc := newUpdateFakeService(l, supervisor.SystemSnapshot{})
			svc.stopAllErr = errors.New("stop services failed")
			return svc
		}, nil, nil)
		defer func() { _ = c.Shutdown(context.Background()) }()

		if err := c.Boot(context.Background(), false); err != nil {
			t.Fatal(err)
		}
		pre := c.UpdateStatus()
		if pre.InstalledServerVersion != "v1.2.0" || pre.InstalledServerSchema != "000028_init.sql" || !pre.StagedReady || pre.StagedVersion != "v1.3.0" {
			t.Fatalf("unexpected precondition UpdateStatus = %+v", pre)
		}

		err := c.SwitchDataDir(context.Background(), dirB)
		if err == nil || !strings.Contains(err.Error(), "stop services failed") {
			t.Fatalf("SwitchDataDir() error = %v, want stop services failed", err)
		}
		(*svcPtr).mu.Lock()
		(*svcPtr).stopAllErr = nil
		(*svcPtr).mu.Unlock()

		waitForCondition(t, 2*time.Second, "UpdateStatus restored after failed SwitchDataDir", func() bool {
			st := c.UpdateStatus()
			return st.InstalledServerVersion == "v1.2.0" &&
				st.InstalledServerSchema == "000028_init.sql" &&
				st.StagedReady &&
				st.StagedVersion == "v1.3.0"
		})
	})

	t.Run("backup.stopContext timeout restores UpdateStatus immediately", func(t *testing.T) {
		dirA, layoutA := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, false, false)
		dirB, _ := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, false, false)
		stageFakeUpdateOnDisk(t, layoutA, "v1.3.0", "000029_next.sql")

		basePG := newUpdateFakePG("000028_init.sql", 28)
		dumpStarted := make(chan struct{}, 1)
		dumpRelease := make(chan struct{})
		var releaseOnce sync.Once
		defer releaseOnce.Do(func() { close(dumpRelease) })

		blockingPG := &blockingDumpPG{
			PGTools: basePG,
			started: dumpStarted,
			release: dumpRelease,
		}
		c, _ := wireUpdateCoordinator(t, dirA, "v1.2.0", basePG, func(l workspace.Layout) *updateFakeService {
			return newUpdateFakeService(l, supervisor.SystemSnapshot{
				Postgres: supervisor.ServiceStatus{ID: supervisor.ServicePostgres, State: supervisor.StateRunning, Healthy: true},
				Server:   supervisor.ServiceStatus{ID: supervisor.ServiceServer, State: supervisor.StateRunning, Healthy: true, Version: "v1.2.0"},
			})
		}, nil, nil)
		c.backup.newTools = func(workspace.Layout, config.Config, string) backup.PGTools { return blockingPG }
		defer func() {
			releaseOnce.Do(func() { close(dumpRelease) })
			_ = c.Shutdown(context.Background())
		}()

		if err := c.Boot(context.Background(), false); err != nil {
			t.Fatal(err)
		}

		backupErrCh := make(chan error, 1)
		go func() {
			_, err := c.BackupNow(context.Background())
			backupErrCh <- err
		}()
		select {
		case <-dumpStarted:
		case <-time.After(3 * time.Second):
			t.Fatal("BackupNow did not enter Dump")
		}

		shortCtx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		defer cancel()
		err := c.SwitchDataDir(shortCtx, dirB)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("SwitchDataDir(shortCtx) error = %v, want context.DeadlineExceeded", err)
		}

		waitForCondition(t, 2*time.Second, "UpdateStatus restored after backup.stopContext timeout", func() bool {
			st := c.UpdateStatus()
			return st.InstalledServerVersion == "v1.2.0" &&
				st.InstalledServerSchema == "000028_init.sql" &&
				st.StagedReady &&
				st.StagedVersion == "v1.3.0"
		})

		releaseOnce.Do(func() { close(dumpRelease) })
		if berr := <-backupErrCh; berr != nil {
			t.Fatalf("in-flight BackupNow() error = %v", berr)
		}
	})
}

func TestSwitchDataDirFailureWithoutLoopClearsStopping(t *testing.T) {
	t.Run("stop timeout with hasLoop false clears stopping so subsequent operations succeed", func(t *testing.T) {
		dirA, _ := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, false, false)
		dirB, _ := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, false, false)

		var srv *httptest.Server
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/repos/Mirai3103/open-pos/releases/latest" {
				w.Header().Set("Content-Type", "application/json")
				_, _ = fmt.Fprintf(w, `{"tag_name":"v1.3.0","assets":[{"name":"open-pos_v1.3.0_windows_amd64.zip","browser_download_url":"%s/dl/z.zip"},{"name":"SHA256SUMS.txt","browser_download_url":"%s/dl/s.txt"}]}`, srv.URL, srv.URL)
			}
		}))
		defer srv.Close()

		runnerEntered := make(chan struct{}, 1)
		runnerRelease := make(chan struct{})
		var releaseOnce sync.Once
		defer releaseOnce.Do(func() { close(runnerRelease) })

		pg := newUpdateFakePG("000028_init.sql", 28)
		c, _ := wireUpdateCoordinator(t, dirA, "v1.2.0", pg, func(l workspace.Layout) *updateFakeService {
			return newUpdateFakeService(l, supervisor.SystemSnapshot{})
		}, nil, nil)
		c.updater.httpClient = srv.Client()
		c.updater.manifest = provision.Manifest{GitHubAPIBase: srv.URL, GitHubOwner: "Mirai3103", GitHubRepo: "open-pos"}

		baseRunner := fakeCmdRunnerForWorkspace()
		var blockNextRunner atomicBool
		c.updater.runner = func(ctx context.Context, exe string, args []string, env []string) ([]byte, error) {
			if blockNextRunner.get() {
				select {
				case runnerEntered <- struct{}{}:
				default:
				}
				<-runnerRelease
			}
			return baseRunner(ctx, exe, args, env)
		}
		defer func() {
			releaseOnce.Do(func() { close(runnerRelease) })
			_ = c.Shutdown(context.Background())
		}()

		if err := c.Boot(context.Background(), false); err != nil {
			t.Fatal(err)
		}
		// Stop the background loop cleanly to simulate a state with hasLoop() == false (e.g. ModeWizard / stopped loop).
		if err := c.updater.stop(context.Background()); err != nil {
			t.Fatal(err)
		}
		if c.updater.hasLoop() {
			t.Fatal("precondition: expected hasLoop() == false")
		}

		blockNextRunner.set(true)
		checkDone := make(chan error, 1)
		go func() {
			_, err := c.CheckForUpdates(context.Background())
			checkDone <- err
		}()
		select {
		case <-runnerEntered:
		case <-time.After(3 * time.Second):
			t.Fatal("CheckForUpdates did not reach runner")
		}

		shortCtx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		defer cancel()
		err := c.SwitchDataDir(shortCtx, dirB)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("SwitchDataDir(shortCtx) error = %v, want context.DeadlineExceeded", err)
		}

		blockNextRunner.set(false)
		releaseOnce.Do(func() { close(runnerRelease) })
		<-checkDone

		if c.updater.hasLoop() {
			t.Fatal("expected hasLoop() to remain false when updater had no loop before SwitchDataDir")
		}
		if st, cerr := c.CheckForUpdates(context.Background()); cerr != nil || st.LatestServerVersion != "v1.3.0" {
			t.Fatalf("expected CheckForUpdates to succeed after SwitchDataDir failure without loop, got st=%+v err=%v", st, cerr)
		}
		localExe := filepath.Join(t.TempDir(), "open-pos-offline.exe")
		if err := os.WriteFile(localExe, fakeExePayload("v1.4.0", "000030_offline.sql"), 0o755); err != nil {
			t.Fatal(err)
		}
		if st, serr := c.StageLocalUpdate(context.Background(), localExe); serr != nil || st.Version != "v1.4.0" {
			t.Fatalf("expected StageLocalUpdate to succeed after SwitchDataDir failure without loop, got st=%+v err=%v", st, serr)
		}
	})

	t.Run("svc.StopAll failure with hasLoop false restores populated local status", func(t *testing.T) {
		dirA, layoutA := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, false, false)
		dirB, _ := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", false, false, false)
		stageFakeUpdateOnDisk(t, layoutA, "v1.3.0", "000029_next.sql")

		pg := newUpdateFakePG("000028_init.sql", 28)
		c, svcPtr := wireUpdateCoordinator(t, dirA, "v1.2.0", pg, func(l workspace.Layout) *updateFakeService {
			svc := newUpdateFakeService(l, supervisor.SystemSnapshot{})
			svc.stopAllErr = errors.New("stop failed without loop")
			return svc
		}, nil, nil)
		defer func() { _ = c.Shutdown(context.Background()) }()

		if err := c.Boot(context.Background(), false); err != nil {
			t.Fatal(err)
		}
		if err := c.updater.stop(context.Background()); err != nil {
			t.Fatal(err)
		}
		c.updater.refreshLocalStatus(context.Background())
		if pre := c.UpdateStatus(); pre.InstalledServerVersion != "v1.2.0" || !pre.StagedReady {
			t.Fatalf("precondition failed: %+v", pre)
		}

		err := c.SwitchDataDir(context.Background(), dirB)
		if err == nil || !strings.Contains(err.Error(), "stop failed without loop") {
			t.Fatalf("SwitchDataDir() error = %v, want stop failed without loop", err)
		}
		(*svcPtr).mu.Lock()
		(*svcPtr).stopAllErr = nil
		(*svcPtr).mu.Unlock()

		waitForCondition(t, 2*time.Second, "local status restored without loop", func() bool {
			st := c.UpdateStatus()
			return st.InstalledServerVersion == "v1.2.0" && st.StagedReady && st.StagedVersion == "v1.3.0"
		})
	})
}
