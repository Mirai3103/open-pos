package app

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

func seedRuntimeStubs(t *testing.T, layout workspace.Layout) {
	t.Helper()
	if err := os.MkdirAll(layout.PostgresBinDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(layout.ServerDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"pg_ctl.exe", "initdb.exe", "postgres.exe", "pg_isready.exe", "createdb.exe"} {
		if err := os.WriteFile(filepath.Join(layout.PostgresBinDir, name), []byte("stub"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(layout.ServerExe, []byte("stub"), 0o755); err != nil {
		t.Fatal(err)
	}
}

type fakeServiceManager struct {
	mu           sync.Mutex
	order        []string
	snap         supervisor.SystemSnapshot
	stopAllErr   error
	onStopAll    func()
	startAllErr  error
	updateCfg    config.Config
	updateCalled int
	closed       bool
	subs         map[int]func(supervisor.SystemSnapshot)
	nextSub      int
}

func newFakeServiceManager(snap supervisor.SystemSnapshot) *fakeServiceManager {
	return &fakeServiceManager{snap: snap, subs: make(map[int]func(supervisor.SystemSnapshot))}
}

func (f *fakeServiceManager) record(op string) {
	f.mu.Lock()
	f.order = append(f.order, op)
	f.mu.Unlock()
}

func (f *fakeServiceManager) StartAll(context.Context) error {
	f.record("start-all")
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.startAllErr
}

func (f *fakeServiceManager) StopAll(context.Context) error {
	f.record("stop-all")
	f.mu.Lock()
	onStopAll := f.onStopAll
	err := f.stopAllErr
	f.mu.Unlock()
	if onStopAll != nil {
		onStopAll()
	}
	return err
}

func (f *fakeServiceManager) Start(context.Context, supervisor.ServiceID) error {
	f.record("start")
	return nil
}

func (f *fakeServiceManager) Stop(context.Context, supervisor.ServiceID) error {
	f.record("stop")
	return nil
}

func (f *fakeServiceManager) Restart(context.Context, supervisor.ServiceID) error {
	f.record("restart")
	return nil
}

func (f *fakeServiceManager) Snapshot() supervisor.SystemSnapshot {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.snap
}

func (f *fakeServiceManager) Subscribe(fn func(supervisor.SystemSnapshot)) func() {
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

func (f *fakeServiceManager) Logs(supervisor.ServiceID) supervisor.LogReader {
	return supervisor.NewLogBuffer(10, nil)
}

func (f *fakeServiceManager) UpdateConfig(cfg config.Config) {
	f.mu.Lock()
	f.order = append(f.order, "update-config")
	f.updateCfg = cfg
	f.updateCalled++
	f.mu.Unlock()
}

func (f *fakeServiceManager) Close() error {
	f.mu.Lock()
	f.order = append(f.order, "close")
	f.closed = true
	f.mu.Unlock()
	return nil
}

func (f *fakeServiceManager) snapshotOrder() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.order...)
}

func newCoordinatorWithFake(t *testing.T, snap supervisor.SystemSnapshot) (*Coordinator, workspace.Layout, *fakeServiceManager) {
	t.Helper()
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
	svc := newFakeServiceManager(snap)
	c := NewCoordinator(HostHooks{ExeDir: t.TempDir()})
	c.mu.Lock()
	c.layout = layout
	c.cfg = cfg
	c.mode = ModeControlPanel
	c.svc = svc
	c.mu.Unlock()
	return c, layout, svc
}

func TestCoordinator_ApplySettingsNetworkChangeRequiresRestart(t *testing.T) {
	running := supervisor.SystemSnapshot{
		Postgres: supervisor.ServiceStatus{ID: supervisor.ServicePostgres, State: supervisor.StateRunning},
		Server:   supervisor.ServiceStatus{ID: supervisor.ServiceServer, State: supervisor.StateRunning},
	}
	c, layout, svc := newCoordinatorWithFake(t, running)
	updated := c.Config()
	updated.Server.Port = 9099
	err := c.ApplySettings(context.Background(), updated, false)
	if !errors.Is(err, ErrRestartRequired) {
		t.Fatalf("ApplySettings error = %v, want ErrRestartRequired", err)
	}
	reloaded, loadErr := config.Load(layout.ConfigFile)
	if loadErr != nil {
		t.Fatal(loadErr)
	}
	if reloaded.Server.Port != 8080 {
		t.Fatalf("config must not be saved on ErrRestartRequired: port=%d", reloaded.Server.Port)
	}
	if pw, err := config.ReadDBPassword(layout.ServerEnvFile); err != nil || pw != "passwordA123456789012345678901234" {
		t.Fatalf("env must not change: pw=%q err=%v", pw, err)
	}
	if c.Config().Server.Port != 8080 {
		t.Fatalf("in-memory config must not change: port=%d", c.Config().Server.Port)
	}
	if order := svc.snapshotOrder(); len(order) != 0 {
		t.Fatalf("service calls on rejected change: %v", order)
	}
}

func TestCoordinator_ApplySettingsRestartOrderAndPersistence(t *testing.T) {
	running := supervisor.SystemSnapshot{
		Postgres: supervisor.ServiceStatus{ID: supervisor.ServicePostgres, State: supervisor.StateRunning},
		Server:   supervisor.ServiceStatus{ID: supervisor.ServiceServer, State: supervisor.StateRunning},
	}
	c, layout, svc := newCoordinatorWithFake(t, running)
	updated := c.Config()
	updated.Server.Port = 9099
	updated.Postgres.Port = 5544
	if err := c.ApplySettings(context.Background(), updated, true); err != nil {
		t.Fatalf("ApplySettings() error = %v", err)
	}
	order := svc.snapshotOrder()
	want := []string{"stop-all", "update-config", "start-all"}
	if len(order) != len(want) {
		t.Fatalf("service order = %v, want %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("service order = %v, want %v", order, want)
		}
	}
	reloaded, err := config.Load(layout.ConfigFile)
	if err != nil || reloaded.Server.Port != 9099 || reloaded.Postgres.Port != 5544 {
		t.Fatalf("persisted config = %+v err=%v", reloaded, err)
	}
	envRaw, _ := os.ReadFile(layout.ServerEnvFile)
	if !strings.Contains(string(envRaw), "PORT=9099") || !strings.Contains(string(envRaw), "127.0.0.1:5544") {
		t.Fatalf(".env not updated for new ports:\n%s", string(envRaw))
	}
	if pw, _ := config.ReadDBPassword(layout.ServerEnvFile); pw != "passwordA123456789012345678901234" {
		t.Fatalf("DB password changed: %q", pw)
	}
}

func TestCoordinator_ApplySettingsNonNetworkChangeWhileRunning(t *testing.T) {
	running := supervisor.SystemSnapshot{
		Postgres: supervisor.ServiceStatus{ID: supervisor.ServicePostgres, State: supervisor.StateRunning},
		Server:   supervisor.ServiceStatus{ID: supervisor.ServiceServer, State: supervisor.StateRunning},
	}
	c, _, svc := newCoordinatorWithFake(t, running)
	updated := c.Config()
	updated.UI.Theme = config.ThemeDark
	if err := c.ApplySettings(context.Background(), updated, false); err != nil {
		t.Fatalf("ApplySettings() error = %v", err)
	}
	order := svc.snapshotOrder()
	if len(order) != 1 || order[0] != "update-config" {
		t.Fatalf("service order = %v, want [update-config]", order)
	}
	if c.Config().UI.Theme != config.ThemeDark {
		t.Fatalf("theme not applied in memory")
	}
}

func TestCoordinator_ApplySettingsRollsBackConfigOnEnvFailure(t *testing.T) {
	orig := writeServerEnv
	writeServerEnv = func(path string, _ config.Config, _ string, _ string) error {
		_ = os.WriteFile(path, []byte("corrupted"), 0o600)
		return errors.New("disk full")
	}
	defer func() { writeServerEnv = orig }()

	c, layout, _ := newCoordinatorWithFake(t, supervisor.SystemSnapshot{})
	updated := c.Config()
	updated.Server.Port = 9099
	err := c.ApplySettings(context.Background(), updated, false)
	if err == nil || !strings.Contains(err.Error(), "disk full") {
		t.Fatalf("ApplySettings error = %v, want env write error", err)
	}
	reloaded, loadErr := config.Load(layout.ConfigFile)
	if loadErr != nil {
		t.Fatal(loadErr)
	}
	if reloaded.Server.Port != 8080 {
		t.Fatalf("launcher.json not rolled back: port=%d", reloaded.Server.Port)
	}
	if c.Config().Server.Port != 8080 {
		t.Fatalf("in-memory config changed on env failure: port=%d", c.Config().Server.Port)
	}
	if pw, err := config.ReadDBPassword(layout.ServerEnvFile); err != nil || pw != "passwordA123456789012345678901234" {
		t.Fatalf(".env not restored after write failure: pw=%q err=%v", pw, err)
	}
}

func TestCoordinator_ApplySettingsReturnsOpenAtLoginError(t *testing.T) {
	c, layout, _ := newCoordinatorWithFake(t, supervisor.SystemSnapshot{})
	loginErr := errors.New("registry denied")
	c.hooks.SetOpenAtLogin = func(bool) error { return loginErr }
	updated := c.Config()
	updated.Behavior.OpenAtLogin = true
	err := c.ApplySettings(context.Background(), updated, false)
	if !errors.Is(err, loginErr) {
		t.Fatalf("ApplySettings error = %v, want wrapped login error", err)
	}
	reloaded, loadErr := config.Load(layout.ConfigFile)
	if loadErr != nil {
		t.Fatal(loadErr)
	}
	if reloaded.Behavior.OpenAtLogin {
		t.Fatal("OpenAtLogin must not be persisted when hook fails")
	}
}

func TestCoordinator_BootsIntoWizardWhenUnconfigured(t *testing.T) {
	c := NewCoordinator(HostHooks{
		ExeDir:  t.TempDir(),
		GetPref: func(string) (string, bool) { return "", false },
		SetPref: func(string, string) error { return nil },
	})
	if err := c.Boot(context.Background(), false); err != nil {
		t.Fatalf("Boot() error = %v", err)
	}
	if c.Mode() != ModeWizard {
		t.Fatalf("expected ModeWizard, got %s", c.Mode())
	}
}

func TestCoordinator_OpensExistingWorkspaceAndPersistsSettings(t *testing.T) {
	dir := t.TempDir()
	layout := workspace.NewLayout(dir)
	_ = layout.EnsureDirs()
	_ = os.MkdirAll(layout.PGDataDir, 0o755)
	_ = os.WriteFile(filepath.Join(layout.PGDataDir, "PG_VERSION"), []byte("18\n"), 0o644)

	cfg := config.Default()
	cfg.Server.Port = 8085
	_ = config.Save(layout.ConfigFile, cfg)
	_ = config.WriteServerEnv(layout.ServerEnvFile, cfg, layout.MediaDir, "testsecretpassword12345678901234")

	var savedPref string
	c := NewCoordinator(HostHooks{
		ExeDir:         t.TempDir(),
		GetPref:        func(string) (string, bool) { return "", false },
		SetPref:        func(k, v string) error { savedPref = v; return nil },
		SetOpenAtLogin: func(bool) error { return nil },
	})
	defer c.Shutdown(context.Background())

	if err := c.OpenExistingWorkspace(context.Background(), dir); err != nil {
		t.Fatalf("OpenExistingWorkspace() error = %v", err)
	}
	if c.Mode() != ModeControlPanel || savedPref != dir {
		t.Fatalf("mode=%s savedPref=%q", c.Mode(), savedPref)
	}

	updated := c.Config()
	updated.Behavior.MinimizeToTrayOnClose = false
	if err := c.ApplySettings(context.Background(), updated, false); err != nil {
		t.Fatalf("ApplySettings() error = %v", err)
	}
	reloaded, err := config.Load(layout.ConfigFile)
	if err != nil || reloaded.Behavior.MinimizeToTrayOnClose {
		t.Fatalf("expected persisted false, got %+v err=%v", reloaded, err)
	}
	if pw, err := config.ReadDBPassword(layout.ServerEnvFile); err != nil || pw != "testsecretpassword12345678901234" {
		t.Fatalf("ApplySettings must preserve existing DB password, got %q err=%v", pw, err)
	}
}

func newBootTestWorkspace(t *testing.T, autoStart bool) string {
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
	cfg := config.Default()
	cfg.Behavior.AutoStartServices = autoStart
	if err := config.Save(layout.ConfigFile, cfg); err != nil {
		t.Fatal(err)
	}
	if err := config.WriteServerEnv(layout.ServerEnvFile, cfg, layout.MediaDir, "testsecretpassword12345678901234"); err != nil {
		t.Fatal(err)
	}
	return dir
}

func newExistingWorkspaceWithoutRuntimes(t *testing.T) string {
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
	cfg := config.Default()
	cfg.Server.Port = 9091
	cfg.UI.Theme = config.ThemeDark
	if err := config.Save(layout.ConfigFile, cfg); err != nil {
		t.Fatal(err)
	}
	if err := config.WriteServerEnv(layout.ServerEnvFile, cfg, layout.MediaDir, "testsecretpassword12345678901234"); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestCoordinator_BootDoesNotStartServicesWhenAutoStartDisabled(t *testing.T) {
	dir := newBootTestWorkspace(t, false)
	c := NewCoordinator(HostHooks{
		ExeDir:  t.TempDir(),
		GetPref: func(string) (string, bool) { return dir, true },
		SetPref: func(string, string) error { return nil },
	})
	defer c.Shutdown(context.Background())

	if err := c.Boot(context.Background(), true); err != nil {
		t.Fatalf("Boot() error = %v", err)
	}
	if c.Mode() != ModeControlPanel {
		t.Fatalf("expected ModeControlPanel, got %s", c.Mode())
	}

	deadline := time.Now().Add(250 * time.Millisecond)
	for time.Now().Before(deadline) {
		if st := c.Snapshot().Postgres.State; st != supervisor.StateStopped {
			t.Fatalf("auto_start_services=false must not start services (postgres state=%s)", st)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if st := c.Snapshot().Server.State; st != supervisor.StateStopped {
		t.Fatalf("auto_start_services=false must not start server (state=%s)", st)
	}
}

func TestCoordinator_BootStartsServicesWhenAutoStartEnabled(t *testing.T) {
	dir := newBootTestWorkspace(t, true)
	c := NewCoordinator(HostHooks{
		ExeDir:  t.TempDir(),
		GetPref: func(string) (string, bool) { return dir, true },
		SetPref: func(string, string) error { return nil },
	})
	defer c.Shutdown(context.Background())

	if err := c.Boot(context.Background(), false); err != nil {
		t.Fatalf("Boot() error = %v", err)
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if c.Snapshot().Postgres.State != supervisor.StateStopped {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("auto_start_services=true should trigger StartAll, postgres remained stopped")
}

func TestCoordinator_RunWizardSetupReportsStageFailureWithoutLeakingPassword(t *testing.T) {
	const secret = "supersecretpassword12345678901234"
	var steps []SetupStepState
	err := NewCoordinator(HostHooks{ExeDir: t.TempDir()}).RunWizardSetup(context.Background(), WizardInput{
		DataDir:         t.TempDir(),
		PGLocalOverride: filepath.Join(t.TempDir(), "does-not-exist"),
		PGPort:          5432,
		ServerPort:      8080,
		DBPassword:      secret,
	}, func(st SetupStepState) {
		steps = append(steps, st)
	})
	if err == nil {
		t.Fatal("expected provisioning error, got nil")
	}
	if len(steps) == 0 {
		t.Fatal("expected setup step updates")
	}
	last := steps[len(steps)-1]
	if last.Index != 0 || last.Status != "error" {
		t.Fatalf("expected stage 0 error, got %+v", last)
	}
	for _, st := range steps {
		if strings.Contains(st.Detail, secret) {
			t.Fatalf("setup step detail leaked database password: %q", st.Detail)
		}
	}
}

func TestCoordinator_ApplySettingsFailsWithoutValidEnv(t *testing.T) {
	cases := []struct {
		name       string
		envContent *string
	}{
		{name: "missing env"},
		{name: "malformed env", envContent: func() *string {
			s := "DATABASE_URL=postgres://cafe_pos:secretpass%zz@127.0.0.1:5432/cafe_pos\n"
			return &s
		}()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			layout := workspace.NewLayout(dir)
			if err := layout.EnsureDirs(); err != nil {
				t.Fatal(err)
			}
			cfg := config.Default()
			if err := config.Save(layout.ConfigFile, cfg); err != nil {
				t.Fatal(err)
			}
			if tc.envContent != nil {
				if err := os.WriteFile(layout.ServerEnvFile, []byte(*tc.envContent), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			c := NewCoordinator(HostHooks{
				ExeDir:  t.TempDir(),
				GetPref: func(string) (string, bool) { return "", false },
				SetPref: func(string, string) error { return nil },
			})
			defer c.Shutdown(context.Background())
			if err := c.OpenExistingWorkspace(context.Background(), dir); err != nil {
				t.Fatal(err)
			}

			updated := c.Config()
			updated.Server.Port = 8099
			err := c.ApplySettings(context.Background(), updated, false)
			if err == nil {
				t.Fatal("expected ApplySettings to fail without a valid .env")
			}
			if strings.Contains(err.Error(), "secretpass") {
				t.Fatalf("ApplySettings error leaked DB password: %v", err)
			}
			reloaded, loadErr := config.Load(layout.ConfigFile)
			if loadErr != nil {
				t.Fatal(loadErr)
			}
			if reloaded.Server.Port != cfg.Server.Port {
				t.Fatalf("config must not be saved on env error: port=%d want=%d", reloaded.Server.Port, cfg.Server.Port)
			}
			if c.Config().Server.Port != cfg.Server.Port {
				t.Fatalf("in-memory config must not change on env error: port=%d", c.Config().Server.Port)
			}
		})
	}
}

func TestFirewallStageWarningIsNonFatal(t *testing.T) {
	orig := openFirewallRule
	openFirewallRule = func(int) error { return errors.New("UAC cancelled") }
	defer func() { openFirewallRule = orig }()

	var got []SetupStepState
	report := func(st SetupStepState) { got = append(got, st) }
	runFirewallStage(context.Background(), 8080, WizardInput{LANEnabled: true, OpenFirewall: true}, report)
	if len(got) == 0 {
		t.Fatal("expected firewall step reports")
	}
	last := got[len(got)-1]
	if last.Index != 3 || last.Status != "warning" {
		t.Fatalf("expected warning on cancelled UAC, got %+v", last)
	}
}

func TestCoordinator_SwitchDataDirPropagatesStopError(t *testing.T) {
	c, layout, svc := newCoordinatorWithFake(t, supervisor.SystemSnapshot{})
	svc.stopAllErr = errors.New("stop failed")
	var prefCalls []string
	c.hooks.SetPref = func(k, v string) error {
		prefCalls = append(prefCalls, k+"="+v)
		return nil
	}
	target := t.TempDir()
	err := c.SwitchDataDir(context.Background(), target)
	if err == nil || !strings.Contains(err.Error(), "stop failed") {
		t.Fatalf("SwitchDataDir error = %v, want stop failure", err)
	}
	if c.Layout().Root != layout.Root {
		t.Fatalf("layout changed on stop failure: %q -> %q", layout.Root, c.Layout().Root)
	}
	if len(prefCalls) != 0 {
		t.Fatalf("pointer changed on stop failure: %v", prefCalls)
	}
	if svc.closed {
		t.Fatal("old supervisor must not be closed when stop fails")
	}
}

func TestCoordinator_BootExistingMissingRuntimesRoutesToWizard(t *testing.T) {
	dir := newExistingWorkspaceWithoutRuntimes(t)
	c := NewCoordinator(HostHooks{
		ExeDir:  t.TempDir(),
		GetPref: func(string) (string, bool) { return dir, true },
		SetPref: func(string, string) error { return nil },
	})
	defer c.Shutdown(context.Background())
	if err := c.Boot(context.Background(), false); err != nil {
		t.Fatalf("Boot() error = %v", err)
	}
	if c.Mode() != ModeWizard {
		t.Fatalf("mode = %s, want wizard", c.Mode())
	}
	if c.Layout().Root != dir {
		t.Fatalf("layout root = %q, want %q", c.Layout().Root, dir)
	}
	if c.Services() != nil {
		t.Fatal("no supervisor should be attached when runtimes are missing")
	}
}

func TestCoordinator_SwitchDataDirExistingMissingRuntimesRoutesToWizard(t *testing.T) {
	oldDir := newBootTestWorkspace(t, false)
	c := NewCoordinator(HostHooks{
		ExeDir:  t.TempDir(),
		GetPref: func(string) (string, bool) { return oldDir, true },
		SetPref: func(string, string) error { return nil },
	})
	defer c.Shutdown(context.Background())
	if err := c.Boot(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if c.Mode() != ModeControlPanel {
		t.Fatalf("precondition: mode = %s", c.Mode())
	}
	target := newExistingWorkspaceWithoutRuntimes(t)
	if err := c.SwitchDataDir(context.Background(), target); err != nil {
		t.Fatalf("SwitchDataDir() error = %v", err)
	}
	if c.Mode() != ModeWizard {
		t.Fatalf("mode = %s, want wizard", c.Mode())
	}
	if c.Layout().Root != target {
		t.Fatalf("layout root = %q, want %q", c.Layout().Root, target)
	}
	if c.Services() != nil {
		t.Fatal("old supervisor should be detached")
	}
}

func TestCoordinator_BootAutoStartImmediateShutdown(t *testing.T) {
	dir := newBootTestWorkspace(t, true)
	c := NewCoordinator(HostHooks{
		ExeDir:  t.TempDir(),
		GetPref: func(string) (string, bool) { return dir, true },
		SetPref: func(string, string) error { return nil },
	})
	if err := c.Boot(context.Background(), false); err != nil {
		t.Fatalf("Boot() error = %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- c.Shutdown(ctx) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Shutdown() error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Shutdown blocked while auto-start was running")
	}
	if err := c.Shutdown(ctx); err != nil {
		t.Fatalf("second Shutdown() error = %v", err)
	}
}

func TestResolveWizardSetupReusesExistingPasswordAndConfig(t *testing.T) {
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
	existing := config.Default()
	existing.Server.Port = 9000
	existing.Server.LANIP = "10.0.0.5"
	existing.UI.Theme = config.ThemeDark
	existing.Behavior.OpenAtLogin = true
	existing.Backup.AutoEnabled = true
	if err := config.Save(layout.ConfigFile, existing); err != nil {
		t.Fatal(err)
	}
	const passwordA = "passwordA_keepme_1234567890123456"
	const passwordB = "passwordB_ignored_12345678901234"
	if err := config.WriteServerEnv(layout.ServerEnvFile, existing, layout.MediaDir, passwordA); err != nil {
		t.Fatal(err)
	}
	in := WizardInput{
		DataDir:    dir,
		PGPort:     5433,
		ServerPort: 8099,
		LANEnabled: false,
		LANIP:      "10.0.0.7",
		DBPassword: passwordB,
	}
	gotCfg, gotPw, err := resolveWizardSetup(layout, in)
	if err != nil {
		t.Fatalf("resolveWizardSetup() error = %v", err)
	}
	if gotPw != passwordA {
		t.Fatalf("password = %q, want existing %q", gotPw, passwordA)
	}
	if gotCfg.Server.Port != 8099 || gotCfg.Postgres.Port != 5433 || gotCfg.Server.LANEnabled || gotCfg.Server.LANIP != "10.0.0.7" {
		t.Fatalf("network fields not applied: %+v", gotCfg)
	}
	if !gotCfg.Behavior.OpenAtLogin || gotCfg.UI.Theme != config.ThemeDark || !gotCfg.Backup.AutoEnabled {
		t.Fatalf("existing config fields not preserved: %+v", gotCfg)
	}

	// Existing cluster + config but missing .env must fail rather than overwrite.
	if err := os.Remove(layout.ServerEnvFile); err != nil {
		t.Fatal(err)
	}
	if _, _, err := resolveWizardSetup(layout, in); err == nil {
		t.Fatal("expected error for existing cluster with missing .env")
	}
	if err := os.WriteFile(layout.ServerEnvFile, []byte("DATABASE_URL=postgres://cafe_pos:bad%zz@127.0.0.1:5432/cafe_pos\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := resolveWizardSetup(layout, in); err == nil {
		t.Fatal("expected error for malformed .env")
	}

	// Partial first attempt: PG_VERSION exists but no launcher.json/.env.
	partial := workspace.NewLayout(t.TempDir())
	if err := partial.EnsureDirs(); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(partial.PGDataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(partial.PGDataDir, "PG_VERSION"), []byte("18\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, pw, err := resolveWizardSetup(partial, in)
	if err != nil || pw != passwordB {
		t.Fatalf("partial first attempt pw=%q err=%v, want input password", pw, err)
	}
}

func TestFirewallStagePollsUntilObserved(t *testing.T) {
	origOpen, origCheck := openFirewallRule, checkFirewallRule
	origInterval, origTimeout := firewallPollInterval, firewallPollTimeout
	defer func() {
		openFirewallRule, checkFirewallRule = origOpen, origCheck
		firewallPollInterval, firewallPollTimeout = origInterval, origTimeout
	}()
	openFirewallRule = func(int) error { return nil }
	firewallPollInterval = time.Millisecond
	firewallPollTimeout = 100 * time.Millisecond

	checkFirewallRule = func(context.Context, int) (bool, error) { return true, nil }
	var got []SetupStepState
	runFirewallStage(context.Background(), 8080, WizardInput{LANEnabled: true, OpenFirewall: true}, func(st SetupStepState) {
		got = append(got, st)
	})
	last := got[len(got)-1]
	if last.Status != "done" {
		t.Fatalf("expected done when rule observed, got %+v", last)
	}

	checkFirewallRule = func(context.Context, int) (bool, error) { return false, nil }
	firewallPollTimeout = 5 * time.Millisecond
	got = nil
	start := time.Now()
	runFirewallStage(context.Background(), 8080, WizardInput{LANEnabled: true, OpenFirewall: true}, func(st SetupStepState) {
		got = append(got, st)
	})
	last = got[len(got)-1]
	if last.Status != "warning" {
		t.Fatalf("expected warning when rule never observed, got %+v", last)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("firewall timeout polling took too long: %s", elapsed)
	}
}

func TestCoordinator_LauncherLogRedactsSecrets(t *testing.T) {
	oldDefault := slog.Default()
	defer slog.SetDefault(oldDefault)

	dir := newExistingWorkspaceWithoutRuntimes(t)
	c := NewCoordinator(HostHooks{
		ExeDir:  t.TempDir(),
		GetPref: func(string) (string, bool) { return dir, true },
		SetPref: func(string, string) error { return nil },
	})
	if err := c.OpenExistingWorkspace(context.Background(), dir); err != nil {
		t.Fatalf("OpenExistingWorkspace() error = %v", err)
	}
	defer c.Shutdown(context.Background())

	slog.Info("loaded postgres://user:supersecret@127.0.0.1:5432/db",
		"password", "topsecretpin",
		"database_url", "postgres://cafe:s2cr3t@127.0.0.1:5432/cafe_pos",
	)
	logPath := workspace.NewLayout(dir).LauncherLog
	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read launcher log: %v", err)
	}
	text := string(raw)
	for _, secret := range []string{"supersecret", "topsecretpin", "s2cr3t"} {
		if strings.Contains(text, secret) {
			t.Fatalf("launcher.log leaked secret %q:\n%s", secret, text)
		}
	}
	if !strings.Contains(text, "postgres://user:***@") {
		t.Fatalf("expected redacted URL in launcher.log:\n%s", text)
	}
}
