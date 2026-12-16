package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/uninstall"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/winservice"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

type svcModeFakeMgr struct {
	mu         sync.Mutex
	snap       supervisor.SystemSnapshot
	startCalls int
	stopCalls  int
	closed     bool
	isWinSvc   bool
}

func (f *svcModeFakeMgr) StartAll(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.startCalls++
	f.snap.Postgres.State = supervisor.StateRunning
	f.snap.Postgres.Healthy = true
	f.snap.Server.State = supervisor.StateRunning
	f.snap.Server.Healthy = true
	return nil
}

func (f *svcModeFakeMgr) StopAll(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stopCalls++
	f.snap.Postgres.State = supervisor.StateStopped
	f.snap.Postgres.Healthy = false
	f.snap.Server.State = supervisor.StateStopped
	f.snap.Server.Healthy = false
	return nil
}

func (f *svcModeFakeMgr) Start(_ context.Context, id supervisor.ServiceID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if id == supervisor.ServicePostgres {
		f.snap.Postgres.State = supervisor.StateRunning
		f.snap.Postgres.Healthy = true
	} else {
		f.snap.Server.State = supervisor.StateRunning
		f.snap.Server.Healthy = true
	}
	return nil
}

func (f *svcModeFakeMgr) Stop(_ context.Context, id supervisor.ServiceID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if id == supervisor.ServicePostgres {
		f.snap.Postgres.State = supervisor.StateStopped
		f.snap.Postgres.Healthy = false
	} else {
		f.snap.Server.State = supervisor.StateStopped
		f.snap.Server.Healthy = false
	}
	return nil
}

func (f *svcModeFakeMgr) Restart(ctx context.Context, id supervisor.ServiceID) error {
	_ = f.Stop(ctx, id)
	return f.Start(ctx, id)
}

func (f *svcModeFakeMgr) Snapshot() supervisor.SystemSnapshot {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.snap
}

func (f *svcModeFakeMgr) Subscribe(func(supervisor.SystemSnapshot)) func() { return func() {} }
func (f *svcModeFakeMgr) Logs(supervisor.ServiceID) supervisor.LogReader {
	return supervisor.NewLogBuffer(10, nil)
}
func (f *svcModeFakeMgr) UpdateConfig(config.Config) {}
func (f *svcModeFakeMgr) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = true
	return nil
}

func (f *svcModeFakeMgr) getStartCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.startCalls
}

func (f *svcModeFakeMgr) getStopCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.stopCalls
}

func (f *svcModeFakeMgr) isClosed() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.closed
}

type appFakeSCM struct {
	infos    map[string]winservice.ServiceInfo
	queryErr error
}

func (a *appFakeSCM) Query(_ context.Context, name string) (winservice.ServiceInfo, error) {
	if a.queryErr != nil {
		return winservice.ServiceInfo{}, a.queryErr
	}
	if info, ok := a.infos[name]; ok {
		return info, nil
	}
	return winservice.ServiceInfo{Name: name, Exists: false, State: winservice.StateStopped}, nil
}
func (a *appFakeSCM) Start(context.Context, string) error                               { return nil }
func (a *appFakeSCM) Stop(context.Context, string) error                                { return nil }
func (a *appFakeSCM) CreateOrUpdate(context.Context, winservice.ServiceConfigSpec) error { return nil }
func (a *appFakeSCM) Delete(context.Context, string) error                              { return nil }
func (a *appFakeSCM) Close() error                                                      { return nil }

func matchingWorkspaceSCM(l workspace.Layout, pgState, srvState winservice.ServiceState) *appFakeSCM {
	return &appFakeSCM{infos: map[string]winservice.ServiceInfo{
		"OpenPOS-PostgreSQL": {
			Name:           "OpenPOS-PostgreSQL",
			Exists:         true,
			State:          pgState,
			BinaryPathName: winservice.BuildServiceBinaryPath(l.ServiceExe, winservice.RolePostgres, l.Root),
		},
		"OpenPOS-Server": {
			Name:           "OpenPOS-Server",
			Exists:         true,
			State:          srvState,
			BinaryPathName: winservice.BuildServiceBinaryPath(l.ServiceExe, winservice.RoleServer, l.Root),
		},
	}}
}

func seedServiceModeWorkspace(t *testing.T, svcEnabled bool) (workspace.Layout, string) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "OpenPOS")
	l := workspace.NewLayout(root)
	if err := l.EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs: %v", err)
	}
	seedRuntimeStubs(t, l)
	_ = os.MkdirAll(l.PGDataDir, 0o755)
	_ = os.MkdirAll(l.ServiceDir, 0o755)
	for _, f := range []string{
		filepath.Join(l.PGDataDir, "PG_VERSION"),
		l.ServiceExe,
	} {
		_ = os.WriteFile(f, []byte("stub"), 0o644)
	}
	cfg := config.Default()
	cfg.ServiceMode.Enabled = svcEnabled
	if svcEnabled {
		cfg.ServiceMode.PostgresServiceName = "OpenPOS-PostgreSQL"
		cfg.ServiceMode.ServerServiceName = "OpenPOS-Server"
	}
	if err := config.Save(l.ConfigFile, cfg); err != nil {
		t.Fatalf("config.Save: %v", err)
	}
	exe := filepath.Join(t.TempDir(), "open-pos-launcher.exe")
	_ = os.WriteFile(exe, []byte("stub"), 0o755)
	return l, exe
}

func TestCoordinator_EnableServiceMode_SuccessAndUACCancelRollback(t *testing.T) {
	l, exe := seedServiceModeWorkspace(t, false)
	procMgr := &svcModeFakeMgr{snap: supervisor.SystemSnapshot{
		Postgres: supervisor.ServiceStatus{State: supervisor.StateRunning, Healthy: true},
		Server:   supervisor.ServiceStatus{State: supervisor.StateRunning, Healthy: true},
	}}
	winMgr := &svcModeFakeMgr{isWinSvc: true}

	c := NewCoordinator(HostHooks{ExeDir: filepath.Dir(exe), LauncherVersion: "v1.0.0"})
	c.newServiceManager = func(workspace.Layout, config.Config, func(string)) (supervisor.ServiceManager, error) {
		return procMgr, nil
	}
	c.svcMode.supported = func() bool { return true }
	c.svcMode.exePath = func() (string, error) { return exe, nil }
	c.svcMode.isDevExe = func(string) bool { return false }
	c.svcMode.newWinManager = func(workspace.Layout, config.Config, winservice.ServiceNames) (supervisor.ServiceManager, error) {
		return winMgr, nil
	}

	if err := c.OpenExistingWorkspace(context.Background(), l.Root); err != nil {
		t.Fatalf("OpenExistingWorkspace: %v", err)
	}

	// 1. Cancel UAC -> rolls back to ProcessSupervisor and restarts services.
	c.svcMode.runCtl = func(context.Context, string, winservice.CtlRequest) (winservice.CtlResult, error) {
		return winservice.CtlResult{}, winservice.ErrElevationCancelled
	}
	err := c.EnableServiceMode(context.Background())
	if !errors.Is(err, winservice.ErrElevationCancelled) {
		t.Fatalf("expected ErrElevationCancelled, got %v", err)
	}
	if c.ServiceModeActive() || c.Config().ServiceMode.Enabled {
		t.Fatalf("expected service mode still disabled after UAC cancel")
	}
	if procMgr.getStartCalls() == 0 {
		t.Fatalf("expected ProcessSupervisor restarted after UAC cancel rollback")
	}

	// 2. Approve UAC -> persists enabled, attaches WindowsServiceManager, starts services.
	c.svcMode.runCtl = func(context.Context, string, winservice.CtlRequest) (winservice.CtlResult, error) {
		return winservice.CtlResult{OK: true, PostgresService: "OpenPOS-PostgreSQL", ServerService: "OpenPOS-Server"}, nil
	}
	c.svcMode.openSCM = func() (winservice.SCMClient, error) {
		return matchingWorkspaceSCM(l, winservice.StateRunning, winservice.StateRunning), nil
	}
	if err := c.EnableServiceMode(context.Background()); err != nil {
		t.Fatalf("EnableServiceMode: %v", err)
	}
	if !c.ServiceModeActive() || !c.Config().ServiceMode.Enabled {
		t.Fatalf("expected service mode active: %+v", c.ServiceModeStatus())
	}
	if winMgr.getStartCalls() != 1 {
		t.Fatalf("expected WindowsServiceManager.StartAll called once, got %d", winMgr.getStartCalls())
	}

	// SwitchDataDir must be rejected while Service Mode is active.
	if err := c.SwitchDataDir(context.Background(), t.TempDir()); err == nil {
		t.Fatalf("expected SwitchDataDir blocked while Service Mode active")
	}

	// Shutdown in Service Mode must NOT call StopAll.
	stopsBefore := winMgr.getStopCalls()
	if err := c.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if winMgr.getStopCalls() != stopsBefore {
		t.Fatalf("Shutdown in Service Mode must not call StopAll")
	}
	if !winMgr.isClosed() {
		t.Fatalf("Shutdown in Service Mode must still Close() the WindowsServiceManager")
	}
}

func TestCoordinator_DisableServiceMode_SuccessAndUACCancelRollback(t *testing.T) {
	l, exe := seedServiceModeWorkspace(t, true)
	winMgr := &svcModeFakeMgr{
		isWinSvc: true,
		snap: supervisor.SystemSnapshot{
			Postgres: supervisor.ServiceStatus{State: supervisor.StateRunning, Healthy: true},
			Server:   supervisor.ServiceStatus{State: supervisor.StateRunning, Healthy: true},
		},
	}
	procMgr := &svcModeFakeMgr{}

	c := NewCoordinator(HostHooks{ExeDir: filepath.Dir(exe), LauncherVersion: "v1.0.0"})
	t.Cleanup(func() { _ = c.Shutdown(context.Background()) })
	c.newServiceManager = func(workspace.Layout, config.Config, func(string)) (supervisor.ServiceManager, error) {
		return procMgr, nil
	}
	c.svcMode.supported = func() bool { return true }
	c.svcMode.exePath = func() (string, error) { return exe, nil }
	c.svcMode.isDevExe = func(string) bool { return false }
	c.svcMode.openSCM = func() (winservice.SCMClient, error) {
		return matchingWorkspaceSCM(l, winservice.StateRunning, winservice.StateRunning), nil
	}
	c.svcMode.newWinManager = func(workspace.Layout, config.Config, winservice.ServiceNames) (supervisor.ServiceManager, error) {
		return winMgr, nil
	}

	if err := c.OpenExistingWorkspace(context.Background(), l.Root); err != nil {
		t.Fatalf("OpenExistingWorkspace: %v", err)
	}
	if !c.ServiceModeActive() {
		t.Fatalf("precondition: expected active Service Mode, got %+v", c.ServiceModeStatus())
	}

	// 1. Cancel UAC -> rolls back to WindowsServiceManager and restarts it because wasRunning=true.
	c.svcMode.runCtl = func(context.Context, string, winservice.CtlRequest) (winservice.CtlResult, error) {
		return winservice.CtlResult{}, winservice.ErrElevationCancelled
	}
	if err := c.DisableServiceMode(context.Background()); !errors.Is(err, winservice.ErrElevationCancelled) {
		t.Fatalf("expected ErrElevationCancelled, got %v", err)
	}
	if !c.ServiceModeActive() || !c.Config().ServiceMode.Enabled {
		t.Fatalf("expected Service Mode still active after UAC cancel rollback, got %+v", c.ServiceModeStatus())
	}
	if winMgr.getStartCalls() != 1 {
		t.Fatalf("expected WindowsServiceManager restarted after UAC cancel rollback, got startCalls=%d", winMgr.getStartCalls())
	}
	if c.ServiceModeStatus().LastError != "" {
		t.Fatalf("expected empty LastError on UAC cancel, got %q", c.ServiceModeStatus().LastError)
	}

	// 2. Approve UAC -> disables Service Mode, attaches ProcessSupervisor, and restarts because wasRunning=true.
	var gotReq winservice.CtlRequest
	c.svcMode.runCtl = func(_ context.Context, _ string, req winservice.CtlRequest) (winservice.CtlResult, error) {
		gotReq = req
		return winservice.CtlResult{OK: true}, nil
	}
	if err := c.DisableServiceMode(context.Background()); err != nil {
		t.Fatalf("DisableServiceMode: %v", err)
	}
	if gotReq.Action != winservice.ActionUninstall || gotReq.DataDir != l.Root {
		t.Fatalf("unexpected ctl request: %+v", gotReq)
	}
	st := c.ServiceModeStatus()
	if st.Enabled || st.Active || st.Drifted || c.Config().ServiceMode.Enabled {
		t.Fatalf("expected clean disabled state, status=%+v cfg=%+v", st, c.Config().ServiceMode)
	}
	if procMgr.getStartCalls() != 1 {
		t.Fatalf("expected ProcessSupervisor started after DisableServiceMode (wasRunning=true), got %d", procMgr.getStartCalls())
	}
	reloaded, err := config.Load(l.ConfigFile)
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	if reloaded.ServiceMode.Enabled {
		t.Fatalf("expected launcher.json service_mode.enabled=false, got %+v", reloaded.ServiceMode)
	}
}

func TestCoordinator_BootDriftFallsBackToProcessSupervisor(t *testing.T) {
	t.Run("zero SCM services disables with zero UAC", func(t *testing.T) {
		l, exe := seedServiceModeWorkspace(t, true)
		procMgr := &svcModeFakeMgr{}
		c := NewCoordinator(HostHooks{
			ExeDir:  filepath.Dir(exe),
			GetPref: func(string) (string, bool) { return l.Root, true },
		})
		t.Cleanup(func() { _ = c.Shutdown(context.Background()) })
		c.newServiceManager = func(workspace.Layout, config.Config, func(string)) (supervisor.ServiceManager, error) {
			return procMgr, nil
		}
		c.svcMode.supported = func() bool { return true }
		c.svcMode.openSCM = func() (winservice.SCMClient, error) {
			return &appFakeSCM{infos: map[string]winservice.ServiceInfo{}}, nil // services missing -> drift
		}

		if err := c.Boot(context.Background(), false); err != nil {
			t.Fatalf("Boot: %v", err)
		}
		st := c.ServiceModeStatus()
		if !st.Enabled || st.Active || !st.Drifted || st.DriftReason == "" {
			t.Fatalf("expected drifted fallback status, got %+v", st)
		}
		// Disabling from drift with zero leftover services needs NO UAC.
		ctlCalled := false
		c.svcMode.runCtl = func(context.Context, string, winservice.CtlRequest) (winservice.CtlResult, error) {
			ctlCalled = true
			return winservice.CtlResult{OK: true}, nil
		}
		if err := c.DisableServiceMode(context.Background()); err != nil {
			t.Fatalf("DisableServiceMode from drift: %v", err)
		}
		if ctlCalled {
			t.Fatal("expected zero UAC when neither SCM service exists")
		}
		if c.Config().ServiceMode.Enabled || c.ServiceModeStatus().Drifted || c.ServiceModeStatus().Enabled {
			t.Fatalf("expected clean disabled state after drift disable, got %+v", c.ServiceModeStatus())
		}
	})

	t.Run("foreign SCM service pointing to another DataDir disables with zero UAC and preserves foreign service", func(t *testing.T) {
		l, exe := seedServiceModeWorkspace(t, true)
		otherDir := filepath.Join(t.TempDir(), "OtherShop")
		otherLayout := workspace.NewLayout(otherDir)

		procMgr := &svcModeFakeMgr{}
		c := NewCoordinator(HostHooks{
			ExeDir:  filepath.Dir(exe),
			GetPref: func(string) (string, bool) { return l.Root, true },
		})
		t.Cleanup(func() { _ = c.Shutdown(context.Background()) })
		c.newServiceManager = func(workspace.Layout, config.Config, func(string)) (supervisor.ServiceManager, error) {
			return procMgr, nil
		}
		c.svcMode.supported = func() bool { return true }
		c.svcMode.openSCM = func() (winservice.SCMClient, error) {
			return matchingWorkspaceSCM(otherLayout, winservice.StateRunning, winservice.StateRunning), nil
		}

		if err := c.Boot(context.Background(), false); err != nil {
			t.Fatalf("Boot: %v", err)
		}
		st := c.ServiceModeStatus()
		if !st.Enabled || st.Active || !st.Drifted {
			t.Fatalf("expected drifted status when SCM points to foreign DataDir, got %+v", st)
		}

		// UAC cancel during drifted Re-register must preserve drifted status.
		c.svcMode.exePath = func() (string, error) { return exe, nil }
		c.svcMode.isDevExe = func(string) bool { return false }
		c.svcMode.runCtl = func(context.Context, string, winservice.CtlRequest) (winservice.CtlResult, error) {
			return winservice.CtlResult{}, winservice.ErrElevationCancelled
		}
		if err := c.EnableServiceMode(context.Background()); !errors.Is(err, winservice.ErrElevationCancelled) {
			t.Fatalf("expected ErrElevationCancelled, got %v", err)
		}
		afterRollback := c.ServiceModeStatus()
		if !afterRollback.Enabled || afterRollback.Active || !afterRollback.Drifted || afterRollback.DriftReason == "" {
			t.Fatalf("expected drifted status preserved after Re-register UAC cancel, got %+v", afterRollback)
		}

		// DisableServiceMode must NOT invoke --service-ctl uninstall (would delete foreign shop's services!).
		ctlCalled := false
		c.svcMode.runCtl = func(context.Context, string, winservice.CtlRequest) (winservice.CtlResult, error) {
			ctlCalled = true
			return winservice.CtlResult{OK: true}, nil
		}
		if err := c.DisableServiceMode(context.Background()); err != nil {
			t.Fatalf("DisableServiceMode with foreign SCM service: %v", err)
		}
		if ctlCalled {
			t.Fatal("must NOT run --service-ctl uninstall when SCM services belong to a foreign DataDir")
		}
		if c.Config().ServiceMode.Enabled || c.ServiceModeStatus().Drifted || c.ServiceModeStatus().Enabled {
			t.Fatalf("expected clean disabled state, got %+v", c.ServiceModeStatus())
		}
	})

	t.Run("SCM probe error does not silently clear drifted config", func(t *testing.T) {
		l, exe := seedServiceModeWorkspace(t, true)
		procMgr := &svcModeFakeMgr{}
		c := NewCoordinator(HostHooks{
			ExeDir:  filepath.Dir(exe),
			GetPref: func(string) (string, bool) { return l.Root, true },
		})
		t.Cleanup(func() { _ = c.Shutdown(context.Background()) })
		c.newServiceManager = func(workspace.Layout, config.Config, func(string)) (supervisor.ServiceManager, error) {
			return procMgr, nil
		}
		c.svcMode.supported = func() bool { return true }
		c.svcMode.openSCM = func() (winservice.SCMClient, error) {
			return nil, errors.New("scm access denied")
		}

		if err := c.Boot(context.Background(), false); err != nil {
			t.Fatalf("Boot: %v", err)
		}
		if !c.ServiceModeStatus().Drifted {
			t.Fatalf("expected drifted status on SCM open error")
		}

		if err := c.DisableServiceMode(context.Background()); err == nil {
			t.Fatal("expected DisableServiceMode to fail when SCM probe fails instead of silently clearing config")
		}
		if !c.Config().ServiceMode.Enabled {
			t.Fatal("config must remain enabled when SCM probe fails")
		}
	})
}

func TestCoordinator_BootHealthyServiceMode_AutoApplyRespectsServerState(t *testing.T) {
	t.Run("skips boot auto_apply when Server is already Running", func(t *testing.T) {
		dir, layout := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", true, false, true)
		_ = os.MkdirAll(layout.ServiceDir, 0o755)
		_ = os.WriteFile(layout.ServiceExe, []byte("stub"), 0o644)
		cfg, err := config.Load(layout.ConfigFile)
		if err != nil {
			t.Fatal(err)
		}
		cfg.ServiceMode = config.ServiceModeConfig{
			Enabled:             true,
			PostgresServiceName: "OpenPOS-PostgreSQL",
			ServerServiceName:   "OpenPOS-Server",
		}
		if err := config.Save(layout.ConfigFile, cfg); err != nil {
			t.Fatal(err)
		}
		stageFakeUpdateOnDisk(t, layout, "v1.3.0", "000029_feature.sql")

		pg := newUpdateFakePG("000028_init.sql", 28)
		c, _ := wireUpdateCoordinator(t, dir, "v1.2.0", pg, func(l workspace.Layout) *updateFakeService {
			return newUpdateFakeService(l, supervisor.SystemSnapshot{})
		}, nil, nil)
		t.Cleanup(func() { _ = c.Shutdown(context.Background()) })

		winSvc := newUpdateFakeService(layout, supervisor.SystemSnapshot{
			Postgres: supervisor.ServiceStatus{ID: supervisor.ServicePostgres, State: supervisor.StateRunning, Healthy: true},
			Server:   supervisor.ServiceStatus{ID: supervisor.ServiceServer, State: supervisor.StateRunning, Healthy: true, Version: "v1.2.0"},
		})
		c.svcMode.supported = func() bool { return true }
		c.svcMode.openSCM = func() (winservice.SCMClient, error) {
			return matchingWorkspaceSCM(layout, winservice.StateRunning, winservice.StateRunning), nil
		}
		c.svcMode.newWinManager = func(workspace.Layout, config.Config, winservice.ServiceNames) (supervisor.ServiceManager, error) {
			return winSvc, nil
		}

		if err := c.Boot(context.Background(), false); err != nil {
			t.Fatalf("Boot: %v", err)
		}
		if !c.ServiceModeActive() {
			t.Fatalf("expected active Service Mode, got %+v", c.ServiceModeStatus())
		}

		// Give any background goroutine a chance to run if mistakenly spawned.
		time.Sleep(150 * time.Millisecond)

		winSvc.mu.Lock()
		order := append([]string(nil), winSvc.order...)
		winSvc.mu.Unlock()
		if len(order) != 0 {
			t.Fatalf("boot auto_apply/autoStart must NOT stop or restart already-running services, order=%v", order)
		}
		if got := string(mustReadFile(t, layout.ServerExe)); got != string(fakeExePayload("v1.2.0", "000028_init.sql")) {
			t.Fatalf("server binary must remain untouched at v1.2.0 while Server is Running")
		}
	})

	t.Run("runs boot auto_apply when Server is Stopped", func(t *testing.T) {
		dir, layout := writeUpdateWorkspace(t, "v1.2.0", "000028_init.sql", true, false, true)
		_ = os.MkdirAll(layout.ServiceDir, 0o755)
		_ = os.WriteFile(layout.ServiceExe, []byte("stub"), 0o644)
		cfg, err := config.Load(layout.ConfigFile)
		if err != nil {
			t.Fatal(err)
		}
		cfg.ServiceMode = config.ServiceModeConfig{
			Enabled:             true,
			PostgresServiceName: "OpenPOS-PostgreSQL",
			ServerServiceName:   "OpenPOS-Server",
		}
		if err := config.Save(layout.ConfigFile, cfg); err != nil {
			t.Fatal(err)
		}
		stageFakeUpdateOnDisk(t, layout, "v1.3.0", "000029_feature.sql")

		pg := newUpdateFakePG("000028_init.sql", 28)
		c, _ := wireUpdateCoordinator(t, dir, "v1.2.0", pg, func(l workspace.Layout) *updateFakeService {
			return newUpdateFakeService(l, supervisor.SystemSnapshot{})
		}, nil, nil)
		t.Cleanup(func() { _ = c.Shutdown(context.Background()) })

		winSvc := newUpdateFakeService(layout, supervisor.SystemSnapshot{
			Postgres: supervisor.ServiceStatus{ID: supervisor.ServicePostgres, State: supervisor.StateStopped},
			Server:   supervisor.ServiceStatus{ID: supervisor.ServiceServer, State: supervisor.StateStopped},
		})
		c.svcMode.supported = func() bool { return true }
		c.svcMode.openSCM = func() (winservice.SCMClient, error) {
			return matchingWorkspaceSCM(layout, winservice.StateStopped, winservice.StateStopped), nil
		}
		c.svcMode.newWinManager = func(workspace.Layout, config.Config, winservice.ServiceNames) (supervisor.ServiceManager, error) {
			return winSvc, nil
		}

		if err := c.Boot(context.Background(), false); err != nil {
			t.Fatalf("Boot: %v", err)
		}
		if !c.ServiceModeActive() {
			t.Fatalf("expected active Service Mode, got %+v", c.ServiceModeStatus())
		}

		waitForCondition(t, 3*time.Second, "boot auto_apply applied v1.3.0", func() bool {
			return c.UpdateStatus().InstalledServerVersion == "v1.3.0"
		})
	})
}

func mustReadFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%s): %v", path, err)
	}
	return b
}

func TestCoordinator_SyncServiceShim_SuccessAndUACCancel(t *testing.T) {
	l, exe := seedServiceModeWorkspace(t, true)
	// Make launcher exe and service shim differ so ShimOutdated becomes true.
	if err := os.WriteFile(exe, []byte("launcher-v1.1.0"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(l.ServiceExe, []byte("launcher-v1.0.0"), 0o755); err != nil {
		t.Fatal(err)
	}

	winMgr := &svcModeFakeMgr{isWinSvc: true}
	c := NewCoordinator(HostHooks{ExeDir: filepath.Dir(exe), LauncherVersion: "v1.1.0"})
	t.Cleanup(func() { _ = c.Shutdown(context.Background()) })
	c.svcMode.supported = func() bool { return true }
	c.svcMode.exePath = func() (string, error) { return exe, nil }
	c.svcMode.isDevExe = func(string) bool { return false }
	c.svcMode.openSCM = func() (winservice.SCMClient, error) {
		return matchingWorkspaceSCM(l, winservice.StateRunning, winservice.StateRunning), nil
	}
	c.svcMode.newWinManager = func(workspace.Layout, config.Config, winservice.ServiceNames) (supervisor.ServiceManager, error) {
		return winMgr, nil
	}

	if err := c.OpenExistingWorkspace(context.Background(), l.Root); err != nil {
		t.Fatalf("OpenExistingWorkspace: %v", err)
	}
	if !c.ServiceModeStatus().ShimOutdated {
		t.Fatalf("expected ShimOutdated=true when SHA256 differs, got %+v", c.ServiceModeStatus())
	}

	// 1. Cancel UAC -> ShimOutdated remains true and LastError remains empty.
	c.svcMode.runCtl = func(context.Context, string, winservice.CtlRequest) (winservice.CtlResult, error) {
		return winservice.CtlResult{}, winservice.ErrElevationCancelled
	}
	if err := c.SyncServiceShim(context.Background()); !errors.Is(err, winservice.ErrElevationCancelled) {
		t.Fatalf("expected ErrElevationCancelled, got %v", err)
	}
	st := c.ServiceModeStatus()
	if !st.ShimOutdated || st.LastError != "" {
		t.Fatalf("expected ShimOutdated=true & LastError='' after UAC cancel, got %+v", st)
	}

	// 2. Approve UAC -> clears ShimOutdated.
	var gotReq winservice.CtlRequest
	c.svcMode.runCtl = func(_ context.Context, _ string, req winservice.CtlRequest) (winservice.CtlResult, error) {
		gotReq = req
		return winservice.CtlResult{OK: true}, nil
	}
	if err := c.SyncServiceShim(context.Background()); err != nil {
		t.Fatalf("SyncServiceShim: %v", err)
	}
	if gotReq.Action != winservice.ActionSyncShim || gotReq.SourceExe != exe || gotReq.DataDir != l.Root {
		t.Fatalf("unexpected sync-shim request: %+v", gotReq)
	}
	if c.ServiceModeStatus().ShimOutdated {
		t.Fatalf("expected ShimOutdated=false after SyncServiceShim")
	}
}

func TestCoordinator_UninstallAbortsIfServiceModeUACCancelled(t *testing.T) {
	l, exe := seedServiceModeWorkspace(t, true)
	stubFirewallHooks(t, false, nil)

	winMgr := &svcModeFakeMgr{isWinSvc: true}
	c := NewCoordinator(HostHooks{ExeDir: filepath.Dir(exe)})
	t.Cleanup(func() { _ = c.Shutdown(context.Background()) })
	c.svcMode.supported = func() bool { return true }
	c.svcMode.exePath = func() (string, error) { return exe, nil }
	c.svcMode.openSCM = func() (winservice.SCMClient, error) {
		return matchingWorkspaceSCM(l, winservice.StateRunning, winservice.StateRunning), nil
	}
	c.svcMode.newWinManager = func(workspace.Layout, config.Config, winservice.ServiceNames) (supervisor.ServiceManager, error) {
		return winMgr, nil
	}
	if err := c.OpenExistingWorkspace(context.Background(), l.Root); err != nil {
		t.Fatalf("OpenExistingWorkspace: %v", err)
	}

	c.svcMode.runCtl = func(context.Context, string, winservice.CtlRequest) (winservice.CtlResult, error) {
		return winservice.CtlResult{}, winservice.ErrElevationCancelled
	}
	_, err := c.Uninstall(context.Background(), uninstall.Options{DeleteAllData: false})
	if !errors.Is(err, winservice.ErrElevationCancelled) {
		t.Fatalf("expected ErrElevationCancelled aborting uninstall, got %v", err)
	}
	if _, statErr := os.Stat(l.ConfigFile); statErr != nil {
		t.Fatalf("workspace must remain untouched when uninstall UAC is cancelled: %v", statErr)
	}
	if !c.ServiceModeActive() {
		t.Fatalf("expected supervisor re-attached in active Service Mode after uninstall UAC cancel, got %+v", c.ServiceModeStatus())
	}
	if c.isClosed() {
		t.Fatal("coordinator must remain open after cancelled uninstall")
	}
}

func TestCoordinator_UninstallServiceMode_CallsCtlBeforeCleanWorkspace(t *testing.T) {
	l, exe := seedServiceModeWorkspace(t, true)
	stubFirewallHooks(t, false, nil)

	var order []string
	origClean := cleanWorkspace
	cleanWorkspace = func(layout workspace.Layout, opts uninstall.Options) (uninstall.CleanReport, error) {
		order = append(order, "clean-workspace")
		return origClean(layout, opts)
	}
	t.Cleanup(func() { cleanWorkspace = origClean })

	winMgr := &svcModeFakeMgr{isWinSvc: true}
	c := NewCoordinator(HostHooks{ExeDir: filepath.Dir(exe)})
	t.Cleanup(func() { _ = c.Shutdown(context.Background()) })
	c.svcMode.supported = func() bool { return true }
	c.svcMode.exePath = func() (string, error) { return exe, nil }
	c.svcMode.openSCM = func() (winservice.SCMClient, error) {
		return matchingWorkspaceSCM(l, winservice.StateRunning, winservice.StateRunning), nil
	}
	c.svcMode.newWinManager = func(workspace.Layout, config.Config, winservice.ServiceNames) (supervisor.ServiceManager, error) {
		return winMgr, nil
	}
	if err := c.OpenExistingWorkspace(context.Background(), l.Root); err != nil {
		t.Fatalf("OpenExistingWorkspace: %v", err)
	}

	c.svcMode.runCtl = func(_ context.Context, _ string, req winservice.CtlRequest) (winservice.CtlResult, error) {
		if !winMgr.isClosed() {
			t.Errorf("WindowsServiceManager must be closed before --service-ctl uninstall runs")
		}
		if req.Action != winservice.ActionUninstall || req.DataDir != l.Root {
			t.Errorf("unexpected ctl request: %+v", req)
		}
		order = append(order, "service-ctl-uninstall")
		return winservice.CtlResult{OK: true}, nil
	}

	res, err := c.Uninstall(context.Background(), uninstall.Options{DeleteAllData: true})
	if err != nil {
		t.Fatalf("Uninstall: %v", err)
	}
	if !res.RemovedRoot {
		t.Fatalf("expected RemovedRoot=true, got %+v", res)
	}
	if len(order) != 2 || order[0] != "service-ctl-uninstall" || order[1] != "clean-workspace" {
		t.Fatalf("expected [service-ctl-uninstall clean-workspace], got %v", order)
	}
}

func TestCoordinator_UninstallPureDrift_SkipsServiceCtl(t *testing.T) {
	l, exe := seedServiceModeWorkspace(t, true)
	stubFirewallHooks(t, false, nil)
	otherLayout := workspace.NewLayout(filepath.Join(t.TempDir(), "OtherShop"))

	procMgr := &svcModeFakeMgr{}
	c := NewCoordinator(HostHooks{ExeDir: filepath.Dir(exe)})
	t.Cleanup(func() { _ = c.Shutdown(context.Background()) })
	c.newServiceManager = func(workspace.Layout, config.Config, func(string)) (supervisor.ServiceManager, error) {
		return procMgr, nil
	}
	c.svcMode.supported = func() bool { return true }
	c.svcMode.exePath = func() (string, error) { return exe, nil }
	c.svcMode.openSCM = func() (winservice.SCMClient, error) {
		return matchingWorkspaceSCM(otherLayout, winservice.StateRunning, winservice.StateRunning), nil
	}
	if err := c.OpenExistingWorkspace(context.Background(), l.Root); err != nil {
		t.Fatalf("OpenExistingWorkspace: %v", err)
	}
	if !c.ServiceModeStatus().Drifted {
		t.Fatalf("precondition: expected drifted state")
	}

	ctlCalled := false
	c.svcMode.runCtl = func(context.Context, string, winservice.CtlRequest) (winservice.CtlResult, error) {
		ctlCalled = true
		return winservice.CtlResult{OK: true}, nil
	}
	res, err := c.Uninstall(context.Background(), uninstall.Options{DeleteAllData: true})
	if err != nil {
		t.Fatalf("Uninstall pure drift: %v", err)
	}
	if ctlCalled {
		t.Fatal("must NOT run --service-ctl uninstall when neither SCM service matches this workspace")
	}
	if !res.RemovedRoot {
		t.Fatalf("expected workspace cleaned, got %+v", res)
	}
}

func TestCoordinator_ServiceModeSwitch_StopsLoopsBeforeStopAllAndRespectsCtx(t *testing.T) {
	t.Run("EnableServiceMode respects ctx timeout waiting on backup before StopAll", func(t *testing.T) {
		l, exe := seedServiceModeWorkspace(t, false)
		procMgr := &svcModeFakeMgr{snap: supervisor.SystemSnapshot{
			Postgres: supervisor.ServiceStatus{State: supervisor.StateRunning, Healthy: true},
			Server:   supervisor.ServiceStatus{State: supervisor.StateRunning, Healthy: true},
		}}
		c := NewCoordinator(HostHooks{ExeDir: filepath.Dir(exe), LauncherVersion: "v1.0.0"})
		t.Cleanup(func() { _ = c.Shutdown(context.Background()) })
		c.newServiceManager = func(workspace.Layout, config.Config, func(string)) (supervisor.ServiceManager, error) {
			return procMgr, nil
		}
		c.svcMode.supported = func() bool { return true }
		c.svcMode.exePath = func() (string, error) { return exe, nil }
		c.svcMode.isDevExe = func(string) bool { return false }

		if err := c.OpenExistingWorkspace(context.Background(), l.Root); err != nil {
			t.Fatalf("OpenExistingWorkspace: %v", err)
		}

		// Simulate a backup job starting in the window after checkServiceModeSwitchIdle.
		c.backup.runMu.Lock()
		shortCtx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
		defer cancel()
		err := c.EnableServiceMode(shortCtx)
		c.backup.runMu.Unlock()

		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected DeadlineExceeded waiting on backup stop, got %v", err)
		}
		if procMgr.getStopCalls() != 0 {
			t.Fatalf("must NOT call StopAll before backup stops, got stopCalls=%d", procMgr.getStopCalls())
		}
		if !c.backup.hasScheduler() {
			t.Fatal("expected backup scheduler restored after failed stop")
		}
	})

	t.Run("DisableServiceMode respects ctx timeout waiting on backup before StopAll", func(t *testing.T) {
		l, exe := seedServiceModeWorkspace(t, true)
		winMgr := &svcModeFakeMgr{
			isWinSvc: true,
			snap: supervisor.SystemSnapshot{
				Postgres: supervisor.ServiceStatus{State: supervisor.StateRunning, Healthy: true},
				Server:   supervisor.ServiceStatus{State: supervisor.StateRunning, Healthy: true},
			},
		}
		c := NewCoordinator(HostHooks{ExeDir: filepath.Dir(exe), LauncherVersion: "v1.0.0"})
		t.Cleanup(func() { _ = c.Shutdown(context.Background()) })
		c.svcMode.supported = func() bool { return true }
		c.svcMode.exePath = func() (string, error) { return exe, nil }
		c.svcMode.isDevExe = func(string) bool { return false }
		c.svcMode.openSCM = func() (winservice.SCMClient, error) {
			return matchingWorkspaceSCM(l, winservice.StateRunning, winservice.StateRunning), nil
		}
		c.svcMode.newWinManager = func(workspace.Layout, config.Config, winservice.ServiceNames) (supervisor.ServiceManager, error) {
			return winMgr, nil
		}

		if err := c.OpenExistingWorkspace(context.Background(), l.Root); err != nil {
			t.Fatalf("OpenExistingWorkspace: %v", err)
		}

		c.backup.runMu.Lock()
		shortCtx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
		defer cancel()
		err := c.DisableServiceMode(shortCtx)
		c.backup.runMu.Unlock()

		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected DeadlineExceeded waiting on backup stop, got %v", err)
		}
		if winMgr.getStopCalls() != 0 {
			t.Fatalf("must NOT call StopAll before backup stops, got stopCalls=%d", winMgr.getStopCalls())
		}
		if !c.backup.hasScheduler() {
			t.Fatal("expected backup scheduler restored after failed stop")
		}
	})
}

func TestCoordinator_ServiceModeSwitch_PostSaveAttachFailureFallback(t *testing.T) {
	t.Run("EnableServiceMode falls back to ProcessSupervisor and syncs drifted state on attach failure", func(t *testing.T) {
		l, exe := seedServiceModeWorkspace(t, false)
		procMgr := &svcModeFakeMgr{}
		attachErr := errors.New("scm handle denied")

		c := NewCoordinator(HostHooks{ExeDir: filepath.Dir(exe), LauncherVersion: "v1.0.0"})
		t.Cleanup(func() { _ = c.Shutdown(context.Background()) })
		c.newServiceManager = func(workspace.Layout, config.Config, func(string)) (supervisor.ServiceManager, error) {
			return procMgr, nil
		}
		c.svcMode.supported = func() bool { return true }
		c.svcMode.exePath = func() (string, error) { return exe, nil }
		c.svcMode.isDevExe = func(string) bool { return false }
		c.svcMode.runCtl = func(context.Context, string, winservice.CtlRequest) (winservice.CtlResult, error) {
			return winservice.CtlResult{OK: true, PostgresService: "OpenPOS-PostgreSQL", ServerService: "OpenPOS-Server"}, nil
		}
		c.svcMode.newWinManager = func(workspace.Layout, config.Config, winservice.ServiceNames) (supervisor.ServiceManager, error) {
			return nil, attachErr
		}

		if err := c.OpenExistingWorkspace(context.Background(), l.Root); err != nil {
			t.Fatalf("OpenExistingWorkspace: %v", err)
		}
		err := c.EnableServiceMode(context.Background())
		if !errors.Is(err, attachErr) {
			t.Fatalf("expected attachErr, got %v", err)
		}
		if c.Services() == nil {
			t.Fatal("expected fallback ProcessSupervisor attached instead of leaving c.svc == nil")
		}
		if !c.Config().ServiceMode.Enabled {
			t.Fatal("expected in-memory c.cfg synced with persisted Enabled=true")
		}
		st := c.ServiceModeStatus()
		if !st.Enabled || st.Active || !st.Drifted || st.LastError == "" {
			t.Fatalf("expected recoverable drifted state with LastError, got %+v", st)
		}
	})

	t.Run("DisableServiceMode syncs disabled state when ProcessSupervisor attach fails after save", func(t *testing.T) {
		l, exe := seedServiceModeWorkspace(t, true)
		winMgr := &svcModeFakeMgr{isWinSvc: true}
		procAttachErr := errors.New("process supervisor init failed")

		c := NewCoordinator(HostHooks{ExeDir: filepath.Dir(exe), LauncherVersion: "v1.0.0"})
		t.Cleanup(func() { _ = c.Shutdown(context.Background()) })
		c.newServiceManager = func(workspace.Layout, config.Config, func(string)) (supervisor.ServiceManager, error) {
			return nil, procAttachErr
		}
		c.svcMode.supported = func() bool { return true }
		c.svcMode.exePath = func() (string, error) { return exe, nil }
		c.svcMode.isDevExe = func(string) bool { return false }
		c.svcMode.openSCM = func() (winservice.SCMClient, error) {
			return matchingWorkspaceSCM(l, winservice.StateRunning, winservice.StateRunning), nil
		}
		c.svcMode.newWinManager = func(workspace.Layout, config.Config, winservice.ServiceNames) (supervisor.ServiceManager, error) {
			return winMgr, nil
		}
		c.svcMode.runCtl = func(context.Context, string, winservice.CtlRequest) (winservice.CtlResult, error) {
			return winservice.CtlResult{OK: true}, nil
		}

		if err := c.OpenExistingWorkspace(context.Background(), l.Root); err != nil {
			t.Fatalf("OpenExistingWorkspace: %v", err)
		}
		err := c.DisableServiceMode(context.Background())
		if !errors.Is(err, procAttachErr) {
			t.Fatalf("expected procAttachErr, got %v", err)
		}
		if c.Config().ServiceMode.Enabled {
			t.Fatal("expected in-memory c.cfg synced with persisted Enabled=false")
		}
		st := c.ServiceModeStatus()
		if st.Enabled || st.Active || st.Drifted || st.LastError == "" {
			t.Fatalf("expected disabled status with LastError, got %+v", st)
		}
	})
}

func TestCoordinator_UninstallDrifted_AbortsOnSCMProbeError(t *testing.T) {
	t.Run("drifted Service Mode aborts uninstall on SCM probe failure without deleting files", func(t *testing.T) {
		l, exe := seedServiceModeWorkspace(t, true)
		stubFirewallHooks(t, false, nil)

		procMgr := &svcModeFakeMgr{}
		c := NewCoordinator(HostHooks{ExeDir: filepath.Dir(exe)})
		t.Cleanup(func() { _ = c.Shutdown(context.Background()) })
		c.newServiceManager = func(workspace.Layout, config.Config, func(string)) (supervisor.ServiceManager, error) {
			return procMgr, nil
		}
		c.svcMode.supported = func() bool { return true }
		c.svcMode.exePath = func() (string, error) { return exe, nil }
		c.svcMode.openSCM = func() (winservice.SCMClient, error) {
			return nil, errors.New("scm access denied")
		}
		if err := c.OpenExistingWorkspace(context.Background(), l.Root); err != nil {
			t.Fatalf("OpenExistingWorkspace: %v", err)
		}
		if !c.ServiceModeStatus().Drifted || c.ServiceModeActive() {
			t.Fatalf("precondition: expected drifted non-active status, got %+v", c.ServiceModeStatus())
		}

		if _, err := c.Uninstall(context.Background(), uninstall.Options{DeleteAllData: true}); err == nil {
			t.Fatal("expected Uninstall to abort when SCM probe fails for ServiceMode-enabled workspace")
		}
		if _, statErr := os.Stat(l.ConfigFile); statErr != nil {
			t.Fatalf("workspace files must remain untouched on SCM probe failure: %v", statErr)
		}
		if c.isClosed() {
			t.Fatal("coordinator must remain open after aborted uninstall")
		}
		if !c.backup.hasScheduler() {
			t.Fatal("backup scheduler must be restored after aborted uninstall")
		}
	})

	t.Run("non-Service Mode uninstall proceeds despite SCM probe error", func(t *testing.T) {
		l, exe := seedServiceModeWorkspace(t, false)
		stubFirewallHooks(t, false, nil)

		procMgr := &svcModeFakeMgr{}
		c := NewCoordinator(HostHooks{ExeDir: filepath.Dir(exe)})
		t.Cleanup(func() { _ = c.Shutdown(context.Background()) })
		c.newServiceManager = func(workspace.Layout, config.Config, func(string)) (supervisor.ServiceManager, error) {
			return procMgr, nil
		}
		c.svcMode.supported = func() bool { return true }
		c.svcMode.exePath = func() (string, error) { return exe, nil }
		c.svcMode.openSCM = func() (winservice.SCMClient, error) {
			return nil, errors.New("scm access denied")
		}
		if err := c.OpenExistingWorkspace(context.Background(), l.Root); err != nil {
			t.Fatalf("OpenExistingWorkspace: %v", err)
		}

		res, err := c.Uninstall(context.Background(), uninstall.Options{DeleteAllData: true})
		if err != nil {
			t.Fatalf("non-Service Mode Uninstall should not fail on SCM probe error, got %v", err)
		}
		if !res.RemovedRoot {
			t.Fatalf("expected workspace removed, got %+v", res)
		}
	})
}

func TestCoordinator_ApplySettingsPreservesServiceModeConfig(t *testing.T) {
	l, exe := seedServiceModeWorkspace(t, true)
	loadedCfg, err := config.Load(l.ConfigFile)
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	if err := config.WriteServerEnv(l.ServerEnvFile, loadedCfg, l.MediaDir, "passwordA123456789012345678901234"); err != nil {
		t.Fatalf("WriteServerEnv: %v", err)
	}

	winMgr := &svcModeFakeMgr{
		isWinSvc: true,
		snap: supervisor.SystemSnapshot{
			Postgres: supervisor.ServiceStatus{State: supervisor.StateRunning, Healthy: true},
			Server:   supervisor.ServiceStatus{State: supervisor.StateRunning, Healthy: true},
		},
	}
	c := NewCoordinator(HostHooks{ExeDir: filepath.Dir(exe), LauncherVersion: "v1.0.0"})
	t.Cleanup(func() { _ = c.Shutdown(context.Background()) })
	c.svcMode.supported = func() bool { return true }
	c.svcMode.exePath = func() (string, error) { return exe, nil }
	c.svcMode.isDevExe = func(string) bool { return false }
	c.svcMode.openSCM = func() (winservice.SCMClient, error) {
		return matchingWorkspaceSCM(l, winservice.StateRunning, winservice.StateRunning), nil
	}
	c.svcMode.newWinManager = func(workspace.Layout, config.Config, winservice.ServiceNames) (supervisor.ServiceManager, error) {
		return winMgr, nil
	}

	if err := c.OpenExistingWorkspace(context.Background(), l.Root); err != nil {
		t.Fatalf("OpenExistingWorkspace: %v", err)
	}
	wantSvcMode := config.ServiceModeConfig{
		Enabled:             true,
		PostgresServiceName: "OpenPOS-PostgreSQL",
		ServerServiceName:   "OpenPOS-Server",
	}
	if got := c.Config().ServiceMode; got != wantSvcMode {
		t.Fatalf("precondition: ServiceMode = %+v, want %+v", got, wantSvcMode)
	}

	// Simulate a stale settings snapshot captured before Service Mode was enabled.
	stale := c.Config()
	stale.UI.Theme = config.ThemeDark
	stale.ServiceMode = config.ServiceModeConfig{Enabled: false}

	if err := c.ApplySettings(context.Background(), stale, false); err != nil {
		t.Fatalf("ApplySettings: %v", err)
	}

	// Verify in-memory config preserved ServiceMode while applying the settings update.
	memCfg := c.Config()
	if memCfg.UI.Theme != config.ThemeDark {
		t.Fatalf("in-memory UI.Theme = %q, want %q", memCfg.UI.Theme, config.ThemeDark)
	}
	if memCfg.ServiceMode != wantSvcMode {
		t.Fatalf("in-memory ServiceMode = %+v, want %+v", memCfg.ServiceMode, wantSvcMode)
	}

	// Verify persisted launcher.json on disk preserved ServiceMode as well.
	diskCfg, err := config.Load(l.ConfigFile)
	if err != nil {
		t.Fatalf("config.Load after ApplySettings: %v", err)
	}
	if diskCfg.UI.Theme != config.ThemeDark {
		t.Fatalf("persisted UI.Theme = %q, want %q", diskCfg.UI.Theme, config.ThemeDark)
	}
	if diskCfg.ServiceMode != wantSvcMode {
		t.Fatalf("persisted ServiceMode = %+v, want %+v", diskCfg.ServiceMode, wantSvcMode)
	}
}
