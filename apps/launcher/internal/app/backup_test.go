package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/backup"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

type appFakePG struct {
	mu       sync.Mutex
	dumpErr  error
	block    chan struct{}
	started  chan struct{}
	onCancel func()
}

func (f *appFakePG) Available() error { return nil }
func (f *appFakePG) Dump(ctx context.Context, _ string, out string) error {
	f.mu.Lock()
	block, started, derr, onCancel := f.block, f.started, f.dumpErr, f.onCancel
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
			if onCancel != nil {
				onCancel()
			}
			return ctx.Err()
		}
	}
	if derr != nil {
		return derr
	}
	return os.WriteFile(out, []byte("DUMP"), 0o644)
}
func (f *appFakePG) ListArchive(context.Context, string) error         { return nil }
func (f *appFakePG) RestoreInto(context.Context, string, string) error { return nil }
func (f *appFakePG) Exec(context.Context, string, string) error        { return nil }
func (f *appFakePG) QueryScalar(_ context.Context, _ string, sql string) (string, error) {
	switch {
	case strings.Contains(sql, "pg_database_size"):
		return "1000", nil
	case strings.Contains(sql, "schema_migrations"):
		return "000028_use_uuidv7_defaults.sql", nil
	case strings.Contains(sql, "server_version"):
		return "18.1", nil
	}
	return "", nil
}

type stepClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *stepClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(time.Second)
	return c.t
}

var healthySnap = supervisor.SystemSnapshot{
	Postgres: supervisor.ServiceStatus{ID: supervisor.ServicePostgres, State: supervisor.StateRunning, Healthy: true},
	Server:   supervisor.ServiceStatus{ID: supervisor.ServiceServer, State: supervisor.StateRunning, Healthy: true, Version: "v0.12.0"},
}

func newBackupTestCoordinator(t *testing.T, snap supervisor.SystemSnapshot) (*Coordinator, workspace.Layout, *fakeServiceManager, *appFakePG, *[]string) {
	t.Helper()
	c, layout, svc := newCoordinatorWithFake(t, snap)
	if err := os.WriteFile(layout.ServerExe, []byte("stub"), 0o755); err != nil {
		t.Fatal(err)
	}
	pg := &appFakePG{}
	var notes []string
	var mu sync.Mutex
	c.hooks.Notify = func(title, body string) { mu.Lock(); notes = append(notes, title+": "+body); mu.Unlock() }
	c.backup.clock = &stepClock{t: time.Date(2026, 12, 16, 12, 0, 0, 0, time.Local)}
	c.backup.newTools = func(workspace.Layout, config.Config, string) backup.PGTools { return pg }
	c.backup.runner = func(context.Context, string, []string, []string) ([]byte, error) {
		return []byte("000028_use_uuidv7_defaults.sql\n"), nil
	}
	return c, layout, svc, pg, &notes
}

func TestBackupNow_RecordsSuccess(t *testing.T) {
	c, layout, _, _, _ := newBackupTestCoordinator(t, healthySnap)
	changed := 0
	unsub := c.Subscribe(func() { changed++ })
	defer unsub()
	res, err := c.BackupNow(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(res.Entry.Path) != layout.BackupsDir || res.Entry.Kind != backup.KindManual {
		t.Fatalf("entry = %+v", res.Entry)
	}
	st := c.BackupStatus()
	if !st.HasLastSuccess || st.LastSuccess.Name != res.Entry.Name || st.ConsecutiveFailures != 0 || st.Job != "" {
		t.Fatalf("status = %+v", st)
	}
	if changed == 0 {
		t.Fatal("subscribers not notified")
	}
}

func TestBackupNow_FailsWhenPostgresStoppedAndNotifiesAtThreshold(t *testing.T) {
	stopped := supervisor.SystemSnapshot{}
	c, _, _, _, notes := newBackupTestCoordinator(t, stopped)
	for i := 1; i <= backup.FailureNotifyThreshold; i++ {
		if _, err := c.BackupNow(context.Background()); !errors.Is(err, backup.ErrPostgresNotRunning) {
			t.Fatalf("attempt %d: want ErrPostgresNotRunning, got %v", i, err)
		}
	}
	st := c.BackupStatus()
	if st.ConsecutiveFailures != backup.FailureNotifyThreshold || st.LastError == "" {
		t.Fatalf("status = %+v", st)
	}
	if len(*notes) != 1 || !strings.HasPrefix((*notes)[0], "Sao lưu thất bại") {
		t.Fatalf("notes = %v", *notes)
	}
}

func TestBackupNow_BusyWhileRestoring(t *testing.T) {
	c, _, _, pg, _ := newBackupTestCoordinator(t, healthySnap)
	src, err := c.BackupNow(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	pg.mu.Lock()
	pg.block = make(chan struct{})
	pg.started = make(chan struct{}, 1)
	pg.mu.Unlock()

	restoreDone := make(chan error, 1)
	go func() {
		_, rerr := c.RestoreBackup(context.Background(), src.Entry.Path, false)
		restoreDone <- rerr
	}()

	select {
	case <-pg.started:
	case <-time.After(3 * time.Second):
		close(pg.block)
		t.Fatal("restore did not reach safety dump in time")
	}

	// BackupNow must immediately return ErrBusy without blocking on runMu while restore is in flight.
	done := make(chan error, 1)
	go func() {
		_, berr := c.BackupNow(context.Background())
		done <- berr
	}()
	select {
	case berr := <-done:
		if !errors.Is(berr, backup.ErrBusy) {
			close(pg.block)
			<-restoreDone
			t.Fatalf("want ErrBusy, got %v", berr)
		}
	case <-time.After(500 * time.Millisecond):
		close(pg.block)
		<-restoreDone
		t.Fatal("BackupNow blocked while restore held runMu")
	}

	close(pg.block)
	if rerr := <-restoreDone; rerr != nil {
		t.Fatalf("restore err = %v", rerr)
	}
}

func countKind(t *testing.T, dir string, kind backup.Kind) int {
	t.Helper()
	es, _ := backup.Scan(dir, backup.LocationLocal, time.Local)
	n := 0
	for _, e := range es {
		if e.Kind == kind {
			n++
		}
	}
	return n
}

func TestStopAllServices_RunsPreStopBackupFirst(t *testing.T) {
	c, layout, svc, _, _ := newBackupTestCoordinator(t, healthySnap)
	warn, err := c.StopAllServices(context.Background())
	if err != nil || warn != nil {
		t.Fatalf("warn=%v err=%v", warn, err)
	}
	if countKind(t, layout.BackupsDir, backup.KindPreStop) != 1 {
		t.Fatal("expected one prestop backup")
	}
	if order := svc.snapshotOrder(); len(order) == 0 || order[len(order)-1] != "stop-all" {
		t.Fatalf("order = %v", order)
	}
}

func TestStopAllServices_SkipsWhenFreshBackupExists(t *testing.T) {
	c, layout, _, _, _ := newBackupTestCoordinator(t, healthySnap)
	if _, err := c.BackupNow(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := c.StopAllServices(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := countKind(t, layout.BackupsDir, backup.KindPreStop); n != 0 {
		t.Fatalf("prestop count = %d, want 0 (fresh manual backup)", n)
	}
}

func TestStopAllServices_SkipButtonCancelsWithoutFailure(t *testing.T) {
	c, _, svc, pg, _ := newBackupTestCoordinator(t, healthySnap)
	pg.block, pg.started = make(chan struct{}), make(chan struct{}, 1)
	go func() {
		<-pg.started
		c.CancelBackup()
	}()
	warn, err := c.StopAllServices(context.Background())
	if err != nil || warn != nil {
		t.Fatalf("warn=%v err=%v", warn, err)
	}
	if c.BackupStatus().ConsecutiveFailures != 0 {
		t.Fatal("skip must not count as failure")
	}
	if order := svc.snapshotOrder(); order[len(order)-1] != "stop-all" {
		t.Fatalf("order = %v", order)
	}
}

func TestStopAllServices_PreStopFailureStillStops(t *testing.T) {
	c, _, svc, pg, _ := newBackupTestCoordinator(t, healthySnap)
	pg.dumpErr = errors.New("disk on fire")
	warn, err := c.StopAllServices(context.Background())
	if err != nil || warn == nil {
		t.Fatalf("want warning and nil err, got warn=%v err=%v", warn, err)
	}
	if order := svc.snapshotOrder(); order[len(order)-1] != "stop-all" {
		t.Fatalf("order = %v", order)
	}
}

func TestSaveBackupSettings_PersistsValidatesAndRefreshesStatus(t *testing.T) {
	c, layout, _, _, _ := newBackupTestCoordinator(t, healthySnap)
	nb := config.DefaultBackup()
	nb.IntervalHours = 6
	nb.SecondaryDir = filepath.Join(filepath.Dir(layout.Root), "usb-missing-"+filepath.Base(layout.Root))
	if _, err := c.SaveBackupSettings(context.Background(), nb); err != nil {
		t.Fatal(err)
	}
	got, _ := config.Load(layout.ConfigFile)
	if got.Backup != nb {
		t.Fatalf("persisted %+v", got.Backup)
	}
	if st := c.BackupStatus(); st.SecondaryState != SecondaryMissing {
		t.Fatalf("SecondaryState after setting missing dir = %q, want %q", st.SecondaryState, SecondaryMissing)
	}

	nb.SecondaryDir = ""
	if _, err := c.SaveBackupSettings(context.Background(), nb); err != nil {
		t.Fatal(err)
	}
	if st := c.BackupStatus(); st.SecondaryState != SecondaryUnset {
		t.Fatalf("SecondaryState after clearing dir = %q, want %q", st.SecondaryState, SecondaryUnset)
	}

	nb.SecondaryDir = filepath.Join(layout.Root, "inside")
	if _, err := c.SaveBackupSettings(context.Background(), nb); err == nil {
		t.Fatal("secondary inside data dir must be rejected")
	}
}

func TestDeleteBackup_ProtectsNewest(t *testing.T) {
	c, _, _, _, _ := newBackupTestCoordinator(t, healthySnap)
	first, _ := c.BackupNow(context.Background())
	second, _ := c.BackupNow(context.Background())
	items, err := c.ListBackups()
	if err != nil || len(items) != 2 {
		t.Fatalf("items=%v err=%v", items, err)
	}
	for _, it := range items {
		err := c.DeleteBackup(it)
		switch it.Name {
		case second.Entry.Name:
			if !errors.Is(err, backup.ErrProtectedBackup) {
				t.Fatalf("newest delete err = %v", err)
			}
		case first.Entry.Name:
			if err != nil {
				t.Fatalf("older delete err = %v", err)
			}
		}
	}
}

func TestRestoreBackup_StopsAndStartsServerAndNotifies(t *testing.T) {
	c, layout, svc, _, notes := newBackupTestCoordinator(t, healthySnap)
	probeCalled := false
	c.backup.runner = func(_ context.Context, exe string, args []string, _ []string) ([]byte, error) {
		if exe == layout.ServerExe && len(args) > 0 && args[0] == "--schema-version" {
			probeCalled = true
		}
		return []byte("000028_use_uuidv7_defaults.sql\n"), nil
	}
	src, err := c.BackupNow(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.RestoreBackup(context.Background(), src.Entry.Path, false); err != nil {
		t.Fatal(err)
	}
	if !probeCalled {
		t.Fatal("expected BinarySchemaProbe to invoke c.backup.runner")
	}
	order := strings.Join(svc.snapshotOrder(), ",")
	if !strings.Contains(order, "stop") || !strings.HasSuffix(order, "start") {
		t.Fatalf("order = %s", order)
	}
	if c.BackupStatus().Restoring {
		t.Fatal("Restoring must be cleared")
	}
	if len(*notes) == 0 || !strings.HasPrefix((*notes)[len(*notes)-1], "Khôi phục thành công") {
		t.Fatalf("notes = %v", *notes)
	}
}

func TestInspectBackup_EnsuresPostgres(t *testing.T) {
	c, _, svc, _, _ := newBackupTestCoordinator(t, healthySnap)
	src, err := c.BackupNow(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	svc.mu.Lock()
	svc.snap = supervisor.SystemSnapshot{}
	svc.order = nil
	svc.mu.Unlock()

	ins, err := c.InspectBackup(context.Background(), src.Entry.Path)
	if err != nil {
		t.Fatal(err)
	}
	if ins.InstalledSchema == "" {
		t.Fatal("expected InstalledSchema")
	}
	order := svc.snapshotOrder()
	if len(order) == 0 || order[0] != "start" {
		t.Fatalf("expected EnsurePostgres to start postgres before inspect, order = %v", order)
	}
}

func TestScheduleInput_TracksHealthySinceAndBusy(t *testing.T) {
	c, _, svc, _, _ := newBackupTestCoordinator(t, healthySnap)
	in := c.backup.scheduleInput()
	if in.HealthySince.IsZero() || !in.Enabled || in.Interval != 2*time.Hour {
		t.Fatalf("input = %+v", in)
	}
	svc.mu.Lock()
	svc.snap = supervisor.SystemSnapshot{}
	svc.mu.Unlock()
	if in := c.backup.scheduleInput(); !in.HealthySince.IsZero() {
		t.Fatal("HealthySince must reset when unhealthy")
	}
}

func TestOpenExistingWorkspace_CleansStalePartialsAndStartsScheduler(t *testing.T) {
	dir := t.TempDir()
	layout := workspace.NewLayout(dir)
	if err := layout.EnsureDirs(); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	if err := config.Save(layout.ConfigFile, cfg); err != nil {
		t.Fatal(err)
	}
	if err := config.WriteServerEnv(layout.ServerEnvFile, cfg, layout.MediaDir, "passwordA123456789012345678901234"); err != nil {
		t.Fatal(err)
	}
	partialDir := backup.PartialDir(layout)
	if err := os.MkdirAll(partialDir, 0o755); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(partialDir, "stale.opbak.part")
	if err := os.WriteFile(stale, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(stale, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}

	c := NewCoordinator(HostHooks{ExeDir: t.TempDir()})
	defer func() { _ = c.Shutdown(context.Background()) }()
	if err := c.OpenExistingWorkspace(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatalf("expected stale partial to be removed, stat err = %v", err)
	}
	c.backup.mu.Lock()
	hasSched := c.backup.sched != nil
	c.backup.mu.Unlock()
	if !hasSched {
		t.Fatal("expected backup scheduler to be started")
	}
}

func TestSwitchDataDir_StopsBackupBeforeServicesAndClearsFailureState(t *testing.T) {
	c, _, svc, pg, _ := newBackupTestCoordinator(t, healthySnap)

	// Record failure state + retry suppression timestamp in Workspace A.
	pg.mu.Lock()
	pg.dumpErr = errors.New("workspace A disk full")
	pg.mu.Unlock()
	if _, err := c.BackupNow(context.Background()); err == nil {
		t.Fatal("expected backup failure in workspace A")
	}
	stA := c.BackupStatus()
	if stA.ConsecutiveFailures != 1 || stA.LastError == "" || stA.LastErrorAt.IsZero() {
		t.Fatalf("expected failure state in workspace A, got %+v", stA)
	}
	if c.backup.scheduleInput().LastFailure.IsZero() {
		t.Fatal("expected LastFailure to be recorded in workspace A")
	}

	// Prepare Workspace B.
	dirB := t.TempDir()
	layoutB := workspace.NewLayout(dirB)
	if err := layoutB.EnsureDirs(); err != nil {
		t.Fatal(err)
	}
	cfgB := config.Default()
	if err := config.Save(layoutB.ConfigFile, cfgB); err != nil {
		t.Fatal(err)
	}
	if err := config.WriteServerEnv(layoutB.ServerEnvFile, cfgB, layoutB.MediaDir, "passwordB123456789012345678901234"); err != nil {
		t.Fatal(err)
	}
	seedRuntimeStubs(t, layoutB)

	// Start an in-flight backup in Workspace A and verify SwitchDataDir stops it before StopAll.
	var evMu sync.Mutex
	var events []string
	record := func(ev string) {
		evMu.Lock()
		events = append(events, ev)
		evMu.Unlock()
	}

	pg.mu.Lock()
	pg.dumpErr = nil
	pg.block = make(chan struct{})
	pg.started = make(chan struct{}, 1)
	pg.onCancel = func() { record("dump-canceled") }
	pg.mu.Unlock()

	svc.mu.Lock()
	svc.onStopAll = func() { record("stop-all") }
	svc.mu.Unlock()

	backupErrCh := make(chan error, 1)
	go func() {
		_, err := c.BackupNow(context.Background())
		backupErrCh <- err
	}()

	select {
	case <-pg.started:
	case <-time.After(3 * time.Second):
		close(pg.block)
		t.Fatal("in-flight backup did not start")
	}

	if err := c.SwitchDataDir(context.Background(), dirB); err != nil {
		close(pg.block)
		t.Fatalf("SwitchDataDir failed: %v", err)
	}
	if berr := <-backupErrCh; !errors.Is(berr, context.Canceled) {
		t.Fatalf("in-flight backup err = %v, want context.Canceled", berr)
	}

	evMu.Lock()
	gotEvents := append([]string(nil), events...)
	evMu.Unlock()
	if len(gotEvents) != 2 || gotEvents[0] != "dump-canceled" || gotEvents[1] != "stop-all" {
		t.Fatalf("events = %v, want [dump-canceled stop-all]", gotEvents)
	}

	stB := c.BackupStatus()
	if stB.LastError != "" || !stB.LastErrorAt.IsZero() || stB.ConsecutiveFailures != 0 || stB.Job != "" || stB.HasLastSuccess {
		t.Fatalf("workspace B retained stale backup status: %+v", stB)
	}
	inB := c.backup.scheduleInput()
	if !inB.LastFailure.IsZero() || inB.ConsecutiveFailures != 0 || !inB.HealthySince.IsZero() {
		t.Fatalf("workspace B retained stale schedule state: %+v", inB)
	}
}
