package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/filelock"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/tunnel"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/uninstall"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/winservice"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

// handoverSCM is the service list Windows would report.
type handoverSCM struct {
	winservice.SCMClient

	mu      sync.Mutex
	infos   map[string]winservice.ServiceInfo
	onStart func(name string)
}

func (s *handoverSCM) Query(_ context.Context, name string) (winservice.ServiceInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if info, ok := s.infos[name]; ok {
		return info, nil
	}
	return winservice.ServiceInfo{Name: name, State: winservice.StateStopped}, nil
}

func (s *handoverSCM) Start(_ context.Context, name string) error {
	if s.onStart != nil {
		s.onStart(name)
	}
	s.set(name, winservice.StateRunning)
	return nil
}

func (s *handoverSCM) Stop(_ context.Context, name string) error {
	s.set(name, winservice.StateStopped)
	return nil
}

func (s *handoverSCM) Close() error { return nil }

func (s *handoverSCM) set(name string, state winservice.ServiceState) {
	s.mu.Lock()
	defer s.mu.Unlock()
	info := s.infos[name]
	info.Name, info.Exists, info.State = name, true, state
	s.infos[name] = info
}

func (s *handoverSCM) state(name string) winservice.ServiceState {
	info, _ := s.Query(context.Background(), name)
	return info.State
}

type loggingMgr struct {
	svcModeFakeMgr
	onStartAll func()
}

func (m *loggingMgr) StartAll(ctx context.Context) error {
	if m.onStartAll != nil {
		m.onStartAll()
	}
	return m.svcModeFakeMgr.StartAll(ctx)
}

const agentServiceName = "OpenPOS-Agent"

type handoverRig struct {
	*launcherRig
	scm  *handoverSCM
	win  *loggingMgr
	runs []winservice.CtlRequest

	// ctlErr fails the elevated helper; during runs while it "works".
	ctlErr error
	during func(winservice.CtlRequest)

	eventMu sync.Mutex
	events  []string
}

func (r *handoverRig) event(name string) {
	r.eventMu.Lock()
	r.events = append(r.events, name)
	r.eventMu.Unlock()
}

func (r *handoverRig) register(withAgent bool) {
	for name, info := range matchingWorkspaceSCM(r.layout, winservice.StateRunning, winservice.StateRunning).infos {
		r.scm.mu.Lock()
		r.scm.infos[name] = info
		r.scm.mu.Unlock()
	}
	if withAgent {
		r.scm.set(agentServiceName, winservice.StateRunning)
	}
}

func newHandoverRig(t *testing.T, mode config.ServiceModeConfig) *handoverRig {
	t.Helper()
	layout, exe := seedServiceModeWorkspace(t, false)
	cfg := agentConfig()
	cfg.ServiceMode = mode
	cfg.Tunnel.Enabled, cfg.Tunnel.Hostname = true, "order.quan.vn"
	saveConfig(t, layout, cfg)
	if err := config.WriteServerEnv(layout.ServerEnvFile, cfg, layout.MediaDir, testDBPassword); err != nil {
		t.Fatal(err)
	}
	if err := tunnel.SaveToken(layout.TunnelTokenFile, validTunnelToken, tunnel.ScopeUser); err != nil {
		t.Fatal(err)
	}

	r := &handoverRig{
		launcherRig: newLauncherRig(t, layout),
		scm:         &handoverSCM{infos: map[string]winservice.ServiceInfo{}},
		win:         &loggingMgr{},
	}
	c := r.c
	c.svcMode.supported = func() bool { return true }
	c.svcMode.exePath = func() (string, error) { return exe, nil }
	c.svcMode.isDevExe = func(string) bool { return false }
	c.svcMode.openSCM = func() (winservice.SCMClient, error) { return r.scm, nil }
	c.svcMode.newWinManager = func(workspace.Layout, config.Config, winservice.ServiceNames) (supervisor.ServiceManager, error) {
		return r.win, nil
	}
	c.svcMode.runCtl = func(_ context.Context, _ string, req winservice.CtlRequest) (winservice.CtlResult, error) {
		r.runs = append(r.runs, req)
		if r.during != nil {
			r.during(req)
		}
		if r.ctlErr != nil {
			return winservice.CtlResult{}, r.ctlErr
		}
		switch req.Action {
		case winservice.ActionUninstall:
			r.scm.mu.Lock()
			clear(r.scm.infos)
			r.scm.mu.Unlock()
		default:
			r.register(false)
			r.scm.set(agentServiceName, winservice.StateStopped)
		}
		return winservice.CtlResult{OK: true, PostgresService: "OpenPOS-PostgreSQL", ServerService: "OpenPOS-Server", AgentService: agentServiceName}, nil
	}
	return r
}

var withAgent = config.ServiceModeConfig{
	Enabled: true, PostgresServiceName: "OpenPOS-PostgreSQL",
	ServerServiceName: "OpenPOS-Server", AgentServiceName: agentServiceName,
}

// machineScoped reads the flag Windows keeps in a DPAPI blob.
func machineScoped(t *testing.T, layout workspace.Layout) bool {
	t.Helper()
	raw, err := os.ReadFile(layout.TunnelTokenFile)
	if err != nil || len(raw) < 44 {
		t.Fatalf("token file: %d bytes, %v", len(raw), err)
	}
	return raw[40]&0x4 != 0
}

func (r *handoverRig) waitWorking(t *testing.T) {
	t.Helper()
	waitForCondition(t, 5*time.Second, "launcher background work", func() bool {
		return r.c.ownsBackground() && r.c.backup.hasScheduler() && r.c.updater.hasLoop() && r.tunnel.running.Load() > 0
	})
}

func ownerLockFree(layout workspace.Layout) bool {
	lock, err := filelock.TryLock(layout.OwnerLock)
	if err != nil {
		return false
	}
	_ = lock.Unlock()
	return true
}

func TestEnableServiceModeHandsOver(t *testing.T) {
	r := newHandoverRig(t, config.ServiceModeConfig{})
	r.open(t)
	r.waitWorking(t)
	r.during = func(winservice.CtlRequest) {
		if r.working() {
			t.Error("launcher still working while services install")
		}
		if machineScoped(t, r.layout) {
			t.Error("token converted before the folder was locked down")
		}
		r.event("install")
	}
	r.win.onStartAll = func() {
		saved, err := config.Load(r.layout.ConfigFile)
		if err != nil || saved.ServiceMode.AgentServiceName != agentServiceName {
			t.Errorf("settings at POS start: %+v, %v", saved.ServiceMode, err)
		}
		if !machineScoped(t, r.layout) {
			t.Error("token not converted before start")
		}
		r.event("pos")
	}
	r.scm.onStart = func(name string) {
		if name == agentServiceName && !ownerLockFree(r.layout) {
			t.Error("owner lock still held when the agent starts")
		}
		r.event("start " + name)
	}

	if err := r.c.EnableServiceMode(context.Background()); err != nil {
		t.Fatal(err)
	}

	if want := []string{"install", "pos", "start " + agentServiceName}; !slices.Equal(r.events, want) {
		t.Fatalf("events = %v, want %v", r.events, want)
	}
	if r.working() || r.c.ownsBackground() {
		t.Fatal("launcher still does the background work")
	}
	st := r.c.ServiceModeStatus()
	if st.AgentServiceName != agentServiceName || st.AgentMissing || r.c.BackgroundStatus().Mode != BackgroundAgent {
		t.Fatalf("status = %+v, %+v", st, r.c.BackgroundStatus())
	}

	// A token entered later must be readable by the agent too.
	if err := r.c.SaveTunnelCredentials(context.Background(), validTunnelToken, "order.quan.vn"); err != nil {
		t.Fatal(err)
	}
	if !machineScoped(t, r.layout) {
		t.Fatal("new token encrypted for this user only")
	}
}

func TestEnableCancelledRestoresBackground(t *testing.T) {
	r := newHandoverRig(t, config.ServiceModeConfig{})
	r.open(t)
	r.waitWorking(t)
	r.ctlErr = winservice.ErrElevationCancelled

	if err := r.c.EnableServiceMode(context.Background()); !errors.Is(err, winservice.ErrElevationCancelled) {
		t.Fatal(err)
	}

	r.waitWorking(t)
	if machineScoped(t, r.layout) || r.c.Config().ServiceMode.Enabled {
		t.Fatal("cancelled change left traces")
	}
}

func TestEnableWithUnreadableToken(t *testing.T) {
	r := newHandoverRig(t, config.ServiceModeConfig{})
	if err := os.WriteFile(r.layout.TunnelTokenFile, []byte("copied from another machine"), 0o600); err != nil {
		t.Fatal(err)
	}
	r.open(t)

	if err := r.c.EnableServiceMode(context.Background()); err != nil {
		t.Fatal(err)
	}

	if !r.c.Config().ServiceMode.Enabled {
		t.Fatal("service mode not enabled")
	}
	agent := newAgentRig(t, r.layout)
	agent.start(t)
	waitForCondition(t, 5*time.Second, "token message", func() bool {
		return r.c.TunnelStatus().Message == msgTunnelTokenNeeded
	})
}

func TestDisableServiceModeTakesBack(t *testing.T) {
	r := newHandoverRig(t, config.ServiceModeConfig{})
	r.open(t)
	if err := r.c.EnableServiceMode(context.Background()); err != nil {
		t.Fatal(err)
	}
	r.during = func(winservice.CtlRequest) {
		if r.working() {
			t.Error("launcher working before the agent is removed")
		}
	}

	if err := r.c.DisableServiceMode(context.Background()); err != nil {
		t.Fatal(err)
	}

	last := r.runs[len(r.runs)-1]
	if last.Action != winservice.ActionUninstall || last.AgentService != agentServiceName {
		t.Fatalf("helper request = %+v", last)
	}
	r.waitWorking(t)
	if machineScoped(t, r.layout) || r.c.Config().ServiceMode.Enabled {
		t.Fatal("still set up for the agent")
	}
}

func TestSyncAddsAgent(t *testing.T) {
	old := withAgent
	old.AgentServiceName = ""
	r := newHandoverRig(t, old)
	r.register(false)
	r.open(t)
	r.waitWorking(t)
	if !r.c.ServiceModeStatus().AgentMissing {
		t.Fatalf("status = %+v", r.c.ServiceModeStatus())
	}

	r.ctlErr = errors.New("no agent for you")
	if err := r.c.SyncServiceShim(context.Background()); err == nil {
		t.Fatal("expected failure")
	}
	r.waitWorking(t)
	if r.c.Config().ServiceMode.AgentServiceName != "" || machineScoped(t, r.layout) {
		t.Fatal("failed sync left traces")
	}

	r.ctlErr = nil
	if err := r.c.SyncServiceShim(context.Background()); err != nil {
		t.Fatal(err)
	}
	st := r.c.ServiceModeStatus()
	if st.AgentServiceName != agentServiceName || st.AgentMissing {
		t.Fatalf("status = %+v", st)
	}
	if r.scm.state(agentServiceName) != winservice.StateRunning || r.working() || !ownerLockFree(r.layout) || !machineScoped(t, r.layout) {
		t.Fatal("agent does not own the work")
	}
}

func TestUninstallStopsAgentFirst(t *testing.T) {
	r := newHandoverRig(t, withAgent)
	r.register(true)
	r.open(t)
	r.ctlErr = winservice.ErrElevationCancelled

	_, err := r.c.Uninstall(context.Background(), uninstall.Options{})

	if !errors.Is(err, winservice.ErrElevationCancelled) {
		t.Fatal(err)
	}
	if len(r.runs) != 1 || r.runs[0].Action != winservice.ActionUninstall || r.runs[0].AgentService != agentServiceName {
		t.Fatalf("helper requests = %+v", r.runs)
	}
	if r.scm.state(agentServiceName) != winservice.StateRunning || r.working() {
		t.Fatal("cancelling must leave the agent in charge")
	}
}

func TestStartAndStopAgent(t *testing.T) {
	r := newHandoverRig(t, withAgent)
	r.register(true)
	r.open(t)

	if err := r.c.StopAgent(context.Background()); err != nil || r.scm.state(agentServiceName) != winservice.StateStopped {
		t.Fatal(err)
	}
	if err := r.c.StartAgent(context.Background()); err != nil || r.scm.state(agentServiceName) != winservice.StateRunning {
		t.Fatal(err)
	}
}

func TestDriftedWithoutAgentKeepsBackgroundInLauncher(t *testing.T) {
	r := newHandoverRig(t, withAgent) // data moved to a PC without the services

	r.open(t)

	r.waitWorking(t)
}

func TestSecondaryFolderAccessWarning(t *testing.T) {
	r := newHandoverRig(t, withAgent)
	r.register(true)
	r.open(t)
	var granted []string
	r.c.grantFolder = func(dir, account string) error {
		granted = []string{dir, account}
		return errors.New("access denied")
	}
	next := r.c.Config().Backup
	next.SecondaryDir = filepath.Join(t.TempDir(), "second")
	if err := os.MkdirAll(next.SecondaryDir, 0o755); err != nil {
		t.Fatal(err)
	}

	warning, err := r.c.SaveBackupSettings(context.Background(), next)

	if err != nil || r.c.Config().Backup.SecondaryDir != next.SecondaryDir {
		t.Fatalf("saving must still succeed: %v", err)
	}
	if !strings.Contains(warning, "quyền") || !slices.Equal(granted, []string{next.SecondaryDir, `NT SERVICE\` + agentServiceName}) {
		t.Fatalf("warning = %q, granted = %v", warning, granted)
	}
	granted = nil
	if warning, err := r.c.SaveBackupSettings(context.Background(), next); err != nil || warning != "" || granted != nil {
		t.Fatalf("unchanged folder: %q %v %v", warning, err, granted)
	}
}
