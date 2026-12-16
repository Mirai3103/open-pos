package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/backup"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/uninstall"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/updater"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

type uninstallFakeSvc struct {
	stopped    bool
	closed     bool
	stopAllErr error
}

func (f *uninstallFakeSvc) Snapshot() supervisor.SystemSnapshot                 { return supervisor.SystemSnapshot{} }
func (f *uninstallFakeSvc) StartAll(context.Context) error                      { return nil }
func (f *uninstallFakeSvc) StopAll(context.Context) error                       { f.stopped = true; return f.stopAllErr }
func (f *uninstallFakeSvc) Start(context.Context, supervisor.ServiceID) error   { return nil }
func (f *uninstallFakeSvc) Stop(context.Context, supervisor.ServiceID) error    { return nil }
func (f *uninstallFakeSvc) Restart(context.Context, supervisor.ServiceID) error { return nil }
func (f *uninstallFakeSvc) Subscribe(func(supervisor.SystemSnapshot)) func()    { return func() {} }
func (f *uninstallFakeSvc) Logs(supervisor.ServiceID) supervisor.LogReader      { return nil }
func (f *uninstallFakeSvc) UpdateConfig(config.Config)                          {}
func (f *uninstallFakeSvc) Close() error                                        { f.closed = true; return nil }

func seedUninstallWorkspace(t *testing.T) (string, workspace.Layout, config.Config) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "OpenPOS")
	l := workspace.NewLayout(dir)
	if err := l.EnsureDirs(); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Server.Port = 18080
	cfg.Postgres.Port = 15432
	if err := config.Save(l.ConfigFile, cfg); err != nil {
		t.Fatal(err)
	}
	if err := config.WriteServerEnv(l.ServerEnvFile, cfg, l.MediaDir, "testpassword123456"); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(l.PGDataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(l.PGDataDir, "PG_VERSION"), []byte("18\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(l.PostgresBinDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, bin := range []string{"pg_ctl.exe", "initdb.exe", "postgres.exe", "pg_isready.exe", "createdb.exe"} {
		if err := os.WriteFile(filepath.Join(l.PostgresBinDir, bin), []byte("stub"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(l.ServerExe, []byte("stub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(l.BackupsDir, "openpos-20261216-manual.opbak"), []byte("zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, l, cfg
}

func stubFirewallHooks(t *testing.T, exists bool, removeErr error) (removedPort *int) {
	t.Helper()
	var port int
	origCheck := checkFirewallRule
	origRemove := removeFirewallRule
	checkFirewallRule = func(context.Context, int) (bool, error) { return exists, nil }
	removeFirewallRule = func(p int) error {
		port = p
		return removeErr
	}
	t.Cleanup(func() {
		checkFirewallRule = origCheck
		removeFirewallRule = origRemove
	})
	return &port
}

func TestCoordinator_Uninstall_KeepData(t *testing.T) {
	dir, l, _ := seedUninstallWorkspace(t)
	removedPort := stubFirewallHooks(t, true, nil)

	prefs := map[string]string{
		workspace.PrefKeyDataDir: dir,
		"window.main":            "{}",
	}
	var openAtLoginCalls []bool
	var completed *uninstall.Result

	coord := NewCoordinator(HostHooks{
		ExeDir: t.TempDir(),
		GetPref: func(k string) (string, bool) {
			v, ok := prefs[k]
			return v, ok
		},
		SetPref: func(k, v string) error {
			prefs[k] = v
			return nil
		},
		DeletePref: func(k string) error {
			delete(prefs, k)
			return nil
		},
		PrefKeys: func() []string {
			keys := make([]string, 0, len(prefs))
			for k := range prefs {
				keys = append(keys, k)
			}
			return keys
		},
		SetOpenAtLogin: func(enabled bool) error {
			openAtLoginCalls = append(openAtLoginCalls, enabled)
			return nil
		},
		OnUninstallComplete: func(res uninstall.Result) {
			cp := res
			completed = &cp
		},
	})
	fakeSvc := &uninstallFakeSvc{}
	coord.newServiceManager = func(workspace.Layout, config.Config, func(string)) (supervisor.ServiceManager, error) {
		return fakeSvc, nil
	}
	if err := coord.OpenExistingWorkspace(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = coord.Shutdown(context.Background()) })

	res, err := coord.Uninstall(context.Background(), uninstall.Options{DeleteAllData: false})
	if err != nil {
		t.Fatalf("Uninstall(keep): %v", err)
	}
	if res.DataDir != dir || res.DeletedAllData || res.RemovedRoot {
		t.Fatalf("unexpected result: %+v", res)
	}
	if completed == nil || completed.DataDir != dir {
		t.Fatalf("expected OnUninstallComplete callback, got %+v", completed)
	}
	if !fakeSvc.stopped || !fakeSvc.closed {
		t.Fatalf("expected service stopped & closed, got stopped=%v closed=%v", fakeSvc.stopped, fakeSvc.closed)
	}
	if *removedPort != 18080 {
		t.Fatalf("expected firewall rule removed for port 18080, got %d", *removedPort)
	}
	if len(openAtLoginCalls) != 1 || openAtLoginCalls[0] {
		t.Fatalf("expected SetOpenAtLogin(false), got %v", openAtLoginCalls)
	}
	if len(prefs) != 0 {
		t.Fatalf("expected all preferences cleared, remaining=%v", prefs)
	}
	if !coord.isClosed() {
		t.Fatal("expected coordinator to be marked closed after Uninstall")
	}
	if _, err := os.Stat(l.LogsDir); !os.IsNotExist(err) {
		t.Fatalf("expected logs dir removed (launcher.log handle released), err=%v", err)
	}
	if _, err := os.Stat(l.PostgresDir); !os.IsNotExist(err) {
		t.Fatalf("expected postgres runtime removed, err=%v", err)
	}
	if _, err := os.Stat(l.ServerEnvFile); err != nil {
		t.Fatalf("expected .env preserved in keep-data mode, err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(l.PGDataDir, "PG_VERSION")); err != nil {
		t.Fatalf("expected pgdata preserved in keep-data mode, err=%v", err)
	}
	if _, err := os.Stat(l.ConfigFile); err != nil {
		t.Fatalf("expected launcher.json preserved in keep-data mode, err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(l.BackupsDir, "openpos-20261216-manual.opbak")); err != nil {
		t.Fatalf("expected backups preserved in keep-data mode, err=%v", err)
	}
	// Second Uninstall after completion rejects with errCoordinatorClosed.
	if _, err := coord.Uninstall(context.Background(), uninstall.Options{}); !errors.Is(err, errCoordinatorClosed) {
		t.Fatalf("expected errCoordinatorClosed after completed Uninstall, got %v", err)
	}
}

func TestCoordinator_Uninstall_DeleteAllData(t *testing.T) {
	dir, _, _ := seedUninstallWorkspace(t)
	removedPort := stubFirewallHooks(t, false, nil)

	coord := NewCoordinator(HostHooks{
		ExeDir:  t.TempDir(),
		GetPref: func(string) (string, bool) { return dir, true },
		SetPref: func(string, string) error { return nil },
	})
	fakeSvc := &uninstallFakeSvc{}
	coord.newServiceManager = func(workspace.Layout, config.Config, func(string)) (supervisor.ServiceManager, error) {
		return fakeSvc, nil
	}
	if err := coord.OpenExistingWorkspace(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = coord.Shutdown(context.Background()) })

	res, err := coord.Uninstall(context.Background(), uninstall.Options{DeleteAllData: true})
	if err != nil {
		t.Fatalf("Uninstall(delete-all): %v", err)
	}
	if !res.DeletedAllData || !res.RemovedRoot {
		t.Fatalf("expected DeletedAllData=true RemovedRoot=true, got %+v", res)
	}
	if *removedPort != 0 {
		t.Fatalf("expected no firewall UAC when rule does not exist, got port %d", *removedPort)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("expected workspace root deleted, err=%v", err)
	}
}

func TestCoordinator_Uninstall_BlockedWhileBusy(t *testing.T) {
	dir, _, _ := seedUninstallWorkspace(t)
	stubFirewallHooks(t, false, nil)

	coord := NewCoordinator(HostHooks{
		ExeDir:  t.TempDir(),
		GetPref: func(string) (string, bool) { return dir, true },
		SetPref: func(string, string) error { return nil },
	})
	coord.newServiceManager = func(workspace.Layout, config.Config, func(string)) (supervisor.ServiceManager, error) {
		return &uninstallFakeSvc{}, nil
	}
	if err := coord.OpenExistingWorkspace(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = coord.Shutdown(context.Background()) })

	// Active backup job blocks uninstall.
	coord.backup.mu.Lock()
	coord.backup.status.Job = backup.KindManual
	coord.backup.mu.Unlock()
	if _, err := coord.Uninstall(context.Background(), uninstall.Options{}); err == nil || !strings.Contains(err.Error(), "sao lưu") {
		t.Fatalf("expected backup busy error, got %v", err)
	}
	coord.backup.mu.Lock()
	coord.backup.status.Job = ""
	coord.backup.mu.Unlock()

	// Active restore blocks uninstall.
	coord.backup.mu.Lock()
	coord.backup.status.Restoring = true
	coord.backup.mu.Unlock()
	if _, err := coord.Uninstall(context.Background(), uninstall.Options{}); err == nil || !strings.Contains(err.Error(), "khôi phục") {
		t.Fatalf("expected restore busy error, got %v", err)
	}
	coord.backup.mu.Lock()
	coord.backup.status.Restoring = false
	coord.backup.mu.Unlock()

	// Active update applying blocks uninstall.
	coord.updater.mu.Lock()
	coord.updater.status.Applying = true
	coord.updater.mu.Unlock()
	if _, err := coord.Uninstall(context.Background(), uninstall.Options{}); err == nil || !strings.Contains(err.Error(), "cập nhật") {
		t.Fatalf("expected update applying busy error, got %v", err)
	}
	coord.updater.mu.Lock()
	coord.updater.status.Applying = false
	coord.updater.mu.Unlock()

	// Active update staging blocks uninstall.
	coord.updater.mu.Lock()
	coord.updater.status.Staging = true
	coord.updater.mu.Unlock()
	if _, err := coord.Uninstall(context.Background(), uninstall.Options{}); err == nil || !strings.Contains(err.Error(), "cập nhật") {
		t.Fatalf("expected update staging busy error, got %v", err)
	}
	coord.updater.mu.Lock()
	coord.updater.status.Staging = false
	coord.updater.mu.Unlock()

	// Concurrent uninstall blocks second uninstall immediately.
	coord.mu.Lock()
	coord.uninstalling = true
	coord.mu.Unlock()
	if _, err := coord.Uninstall(context.Background(), uninstall.Options{}); err == nil || !strings.Contains(err.Error(), "đang gỡ cài đặt") {
		t.Fatalf("expected concurrent uninstall busy error, got %v", err)
	}
	coord.mu.Lock()
	coord.uninstalling = false
	coord.mu.Unlock()
}

func TestCoordinator_Uninstall_StopAllErrorAbortsBeforeDeletion(t *testing.T) {
	dir, l, _ := seedUninstallWorkspace(t)
	stubFirewallHooks(t, false, nil)

	deletedPref := false
	completed := false
	coord := NewCoordinator(HostHooks{
		ExeDir:              t.TempDir(),
		GetPref:             func(string) (string, bool) { return dir, true },
		SetPref:             func(string, string) error { return nil },
		DeletePref:          func(string) error { deletedPref = true; return nil },
		OnUninstallComplete: func(uninstall.Result) { completed = true },
	})
	fakeSvc := &uninstallFakeSvc{stopAllErr: errors.New("pg_ctl refused")}
	coord.newServiceManager = func(workspace.Layout, config.Config, func(string)) (supervisor.ServiceManager, error) {
		return fakeSvc, nil
	}
	if err := coord.OpenExistingWorkspace(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = coord.Shutdown(context.Background()) })

	if _, err := coord.Uninstall(context.Background(), uninstall.Options{DeleteAllData: true}); err == nil {
		t.Fatal("expected error when StopAll fails")
	}
	if fakeSvc.closed {
		t.Fatal("must not close supervisor when StopAll fails")
	}
	if deletedPref {
		t.Fatal("must not clear preferences when StopAll fails")
	}
	if completed {
		t.Fatal("must not fire OnUninstallComplete when StopAll fails")
	}
	if _, err := os.Stat(l.ConfigFile); err != nil {
		t.Fatalf("must not delete workspace files when StopAll fails, err=%v", err)
	}
}

func TestCoordinator_Uninstall_RetryAfterCleanupFailure(t *testing.T) {
	dir, _, _ := seedUninstallWorkspace(t)
	stubFirewallHooks(t, false, nil)

	origClean := cleanWorkspace
	failOnce := true
	cleanWorkspace = func(layout workspace.Layout, opts uninstall.Options) (uninstall.CleanReport, error) {
		if failOnce {
			failOnce = false
			return uninstall.CleanReport{}, errors.New("sharing violation")
		}
		return origClean(layout, opts)
	}
	t.Cleanup(func() { cleanWorkspace = origClean })

	var completedCount int
	var deletedPrefs int
	coord := NewCoordinator(HostHooks{
		ExeDir:     t.TempDir(),
		GetPref:    func(string) (string, bool) { return dir, true },
		SetPref:    func(string, string) error { return nil },
		DeletePref: func(string) error { deletedPrefs++; return nil },
		OnUninstallComplete: func(uninstall.Result) {
			completedCount++
		},
	})
	coord.newServiceManager = func(workspace.Layout, config.Config, func(string)) (supervisor.ServiceManager, error) {
		return &uninstallFakeSvc{}, nil
	}
	if err := coord.OpenExistingWorkspace(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = coord.Shutdown(context.Background()) })

	var notified atomic.Int32
	unsub := coord.Subscribe(func() { notified.Add(1) })
	defer unsub()

	if _, err := coord.Uninstall(context.Background(), uninstall.Options{DeleteAllData: true}); err == nil {
		t.Fatal("expected first attempt to fail")
	}
	if notified.Load() == 0 {
		t.Fatal("expected subscribers to be notified when cleanWorkspace fails after detaching svc")
	}
	if completedCount != 0 {
		t.Fatal("must not fire OnUninstallComplete on failed cleanup")
	}
	if deletedPrefs != 0 {
		t.Fatal("must not delete preferences on failed cleanup")
	}
	if coord.isClosed() {
		t.Fatal("must not mark coordinator closed on failed cleanup")
	}
	if _, err := coord.Uninstall(context.Background(), uninstall.Options{DeleteAllData: true}); err != nil {
		t.Fatalf("expected retry to succeed, got %v", err)
	}
	if completedCount != 1 {
		t.Fatalf("expected OnUninstallComplete once on retry, got %d", completedCount)
	}
	if deletedPrefs == 0 {
		t.Fatal("expected preferences cleared on successful retry")
	}
}

func TestCoordinator_Uninstall_NonFatalHostWarnings(t *testing.T) {
	dir, _, _ := seedUninstallWorkspace(t)
	stubFirewallHooks(t, true, errors.New("uac cancelled"))

	var completed *uninstall.Result
	coord := NewCoordinator(HostHooks{
		ExeDir:         t.TempDir(),
		GetPref:        func(string) (string, bool) { return dir, true },
		SetPref:        func(string, string) error { return nil },
		SetOpenAtLogin: func(bool) error { return errors.New("registry denied") },
		DeletePref:     func(string) error { return errors.New("pref locked") },
		OnUninstallComplete: func(res uninstall.Result) {
			cp := res
			completed = &cp
		},
	})
	coord.newServiceManager = func(workspace.Layout, config.Config, func(string)) (supervisor.ServiceManager, error) {
		return &uninstallFakeSvc{}, nil
	}
	if err := coord.OpenExistingWorkspace(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = coord.Shutdown(context.Background()) })

	res, err := coord.Uninstall(context.Background(), uninstall.Options{DeleteAllData: false})
	if err != nil {
		t.Fatalf("expected uninstall to succeed despite host warnings, got %v", err)
	}
	if len(res.Warnings) != 3 {
		t.Fatalf("expected 3 host warnings (auto-start, firewall, pref), got %d: %v", len(res.Warnings), res.Warnings)
	}
	if completed == nil || len(completed.Warnings) != 3 {
		t.Fatalf("expected OnUninstallComplete with warnings, got %+v", completed)
	}
}

func TestCoordinator_Uninstall_NoDeadlockWithAutoStartHoldingOps(t *testing.T) {
	dir, _, _ := seedUninstallWorkspace(t)
	stubFirewallHooks(t, false, nil)

	var hookOpsFree bool
	var hookUninstalling bool
	var coord *Coordinator
	coord = NewCoordinator(HostHooks{
		ExeDir:  t.TempDir(),
		GetPref: func(string) (string, bool) { return dir, true },
		SetPref: func(string, string) error { return nil },
		OnUninstallComplete: func(uninstall.Result) {
			// c.ops must be released and c.uninstalling cleared before invoking host hook.
			ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
			defer cancel()
			if err := coord.acquireOps(ctx); err == nil {
				hookOpsFree = true
				coord.releaseOps()
			}
			coord.mu.Lock()
			hookUninstalling = coord.uninstalling
			coord.mu.Unlock()
		},
	})
	coord.newServiceManager = func(workspace.Layout, config.Config, func(string)) (supervisor.ServiceManager, error) {
		return &uninstallFakeSvc{}, nil
	}
	if err := coord.OpenExistingWorkspace(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = coord.Shutdown(context.Background()) })

	// Simulate Boot's auto-start goroutine calling applyStagedAtBoot (which acquires
	// c.ops with context.WithoutCancel and cannot abort on autoCtx cancellation).
	autoCtx, autoCancel := context.WithCancel(context.Background())
	doneAuto := make(chan struct{})
	coord.mu.Lock()
	coord.autoStartCancel = autoCancel
	coord.autoStartDone = doneAuto
	coord.mu.Unlock()

	go func() {
		defer close(doneAuto)
		// Wait until Uninstall cancels autoStartCancel, then acquire and release c.ops.
		<-autoCtx.Done()
		if err := coord.acquireOps(context.Background()); err != nil {
			return
		}
		coord.releaseOps()
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if _, err := coord.Uninstall(ctx, uninstall.Options{DeleteAllData: true}); err != nil {
		t.Fatalf("Uninstall deadlocked or failed with autoStart acquiring ops: %v", err)
	}
	if !hookOpsFree {
		t.Fatal("expected c.ops to be released before OnUninstallComplete runs")
	}
	if hookUninstalling {
		t.Fatal("expected c.uninstalling to be false before OnUninstallComplete runs")
	}
}

func TestCoordinator_Uninstall_AutoStartTimeoutPreservesHandle(t *testing.T) {
	dir, _, _ := seedUninstallWorkspace(t)
	stubFirewallHooks(t, false, nil)

	coord := NewCoordinator(HostHooks{
		ExeDir:  t.TempDir(),
		GetPref: func(string) (string, bool) { return dir, true },
		SetPref: func(string, string) error { return nil },
	})
	coord.newServiceManager = func(workspace.Layout, config.Config, func(string)) (supervisor.ServiceManager, error) {
		return &uninstallFakeSvc{}, nil
	}
	if err := coord.OpenExistingWorkspace(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = coord.Shutdown(context.Background()) })

	doneAuto := make(chan struct{})
	releaseAuto := make(chan struct{})
	coord.mu.Lock()
	coord.autoStartCancel = func() {}
	coord.autoStartDone = doneAuto
	coord.mu.Unlock()
	go func() {
		<-releaseAuto
		close(doneAuto)
	}()

	shortCtx, shortCancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer shortCancel()
	if _, err := coord.Uninstall(shortCtx, uninstall.Options{DeleteAllData: true}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected DeadlineExceeded while waiting on autoStartDone, got %v", err)
	}

	coord.mu.Lock()
	keptDone := coord.autoStartDone == doneAuto
	stillUninstalling := coord.uninstalling
	coord.mu.Unlock()
	if !keptDone {
		t.Fatal("expected autoStartDone handle to be preserved after ctx timeout")
	}
	if stillUninstalling {
		t.Fatal("expected uninstalling flag reset after ctx timeout")
	}

	// Once autoStartDone closes, retry must succeed cleanly.
	close(releaseAuto)
	if _, err := coord.Uninstall(context.Background(), uninstall.Options{DeleteAllData: true}); err != nil {
		t.Fatalf("expected retry after autoStartDone completes to succeed, got %v", err)
	}
}

func TestCoordinator_Uninstall_MutualExclusionWhileUninstalling(t *testing.T) {
	dir, l, cfg := seedUninstallWorkspace(t)
	stubFirewallHooks(t, false, nil)

	coord := NewCoordinator(HostHooks{
		ExeDir:  t.TempDir(),
		GetPref: func(string) (string, bool) { return dir, true },
		SetPref: func(string, string) error { return nil },
	})
	coord.newServiceManager = func(workspace.Layout, config.Config, func(string)) (supervisor.ServiceManager, error) {
		return &uninstallFakeSvc{}, nil
	}
	if err := coord.OpenExistingWorkspace(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = coord.Shutdown(context.Background()) })

	// Simulate an in-flight Uninstall holding both c.uninstalling and c.ops.
	if err := coord.acquireOps(context.Background()); err != nil {
		t.Fatal(err)
	}
	coord.mu.Lock()
	coord.uninstalling = true
	coord.mu.Unlock()
	t.Cleanup(func() {
		coord.mu.Lock()
		coord.uninstalling = false
		coord.mu.Unlock()
		coord.releaseOps()
	})

	if !coord.Uninstalling() {
		t.Fatal("expected Uninstalling() == true")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	assertRejected := func(name string, err error) {
		t.Helper()
		if !errors.Is(err, errUninstalling) {
			t.Fatalf("%s: got err=%v, want errUninstalling", name, err)
		}
	}

	_, err := coord.BackupNow(ctx)
	assertRejected("BackupNow", err)

	_, err = coord.CheckForUpdates(ctx)
	assertRejected("CheckForUpdates", err)

	_, err = coord.StageLocalUpdate(ctx, filepath.Join(t.TempDir(), "pkg.zip"))
	assertRejected("StageLocalUpdate", err)

	_, err = coord.ApplyOnlineUpdate(ctx)
	assertRejected("ApplyOnlineUpdate", err)

	_, err = coord.ApplyStagedUpdate(ctx, updater.StagedUpdate{ExePath: filepath.Join(l.UpdatesDir, "v1.0.0", "open-pos.exe")})
	assertRejected("ApplyStagedUpdate", err)

	assertRejected("ApplySettings", coord.ApplySettings(ctx, cfg, false))
	assertRejected("SwitchDataDir", coord.SwitchDataDir(ctx, t.TempDir()))

	_, err = coord.RestoreBackup(ctx, filepath.Join(l.BackupsDir, "openpos-20261216-manual.opbak"), false)
	assertRejected("RestoreBackup", err)

	assertRejected("OpenExistingWorkspace", coord.OpenExistingWorkspace(ctx, dir))

	_, err = coord.StopAllServices(ctx)
	assertRejected("StopAllServices", err)
	assertRejected("PreStopBackup", coord.PreStopBackup(ctx))
}

func TestCoordinator_Uninstall_NotifiesUninstallingTransitions(t *testing.T) {
	dir, _, _ := seedUninstallWorkspace(t)
	stubFirewallHooks(t, false, nil)

	origClean := cleanWorkspace
	inClean := make(chan struct{})
	releaseClean := make(chan struct{})
	cleanWorkspace = func(layout workspace.Layout, opts uninstall.Options) (uninstall.CleanReport, error) {
		close(inClean)
		<-releaseClean
		return origClean(layout, opts)
	}
	t.Cleanup(func() { cleanWorkspace = origClean })

	coord := NewCoordinator(HostHooks{
		ExeDir:  t.TempDir(),
		GetPref: func(string) (string, bool) { return dir, true },
		SetPref: func(string, string) error { return nil },
	})
	coord.newServiceManager = func(workspace.Layout, config.Config, func(string)) (supervisor.ServiceManager, error) {
		return &uninstallFakeSvc{}, nil
	}
	if err := coord.OpenExistingWorkspace(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = coord.Shutdown(context.Background()) })

	var sawTrue, sawFalseAfterTrue atomic.Bool
	unsub := coord.Subscribe(func() {
		if coord.Uninstalling() {
			sawTrue.Store(true)
		} else if sawTrue.Load() {
			sawFalseAfterTrue.Store(true)
		}
	})
	defer unsub()

	done := make(chan error, 1)
	go func() {
		_, err := coord.Uninstall(context.Background(), uninstall.Options{DeleteAllData: false})
		done <- err
	}()

	<-inClean
	if !coord.Uninstalling() {
		t.Fatal("expected coord.Uninstalling() == true while cleanWorkspace is running")
	}
	if !sawTrue.Load() {
		t.Fatal("expected subscriber notification when uninstalling became true")
	}

	close(releaseClean)
	if err := <-done; err != nil {
		t.Fatalf("Uninstall: %v", err)
	}
	if coord.Uninstalling() {
		t.Fatal("expected coord.Uninstalling() == false after Uninstall finishes")
	}
	if !sawFalseAfterTrue.Load() {
		t.Fatal("expected subscriber notification when uninstalling reset to false")
	}
}
