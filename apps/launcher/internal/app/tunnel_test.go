package app

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/tunnel"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/uninstall"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/winservice"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

var validTunnelToken = base64.StdEncoding.EncodeToString([]byte(`{"a":"acc","t":"tid","s":"c2VjcmV0"}`))

type closerFunc func() error

func (f closerFunc) Close() error { return f() }

// tunnelRig replaces the network, download and process parts of the controller.
type tunnelRig struct {
	t      *testing.T
	c      *Coordinator
	layout workspace.Layout

	mu         sync.Mutex
	events     []string
	gatewayErr error
	specs      []tunnel.RunSpec
	opts       tunnel.GatewayOptions

	running    atomic.Int32
	maxRunning atomic.Int32
	gateways   atomic.Int32
}

func (r *tunnelRig) log(ev string) {
	r.mu.Lock()
	r.events = append(r.events, ev)
	r.mu.Unlock()
}

func (r *tunnelRig) install(c *Coordinator) {
	r.c = c
	tc := c.tunnel
	tc.retryDelay = time.Millisecond
	tc.startGateway = func(_ int, opts tunnel.GatewayOptions) (io.Closer, error) {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.gatewayErr != nil {
			return nil, r.gatewayErr
		}
		r.opts = opts
		r.events = append(r.events, "gateway-open")
		r.gateways.Add(1)
		return closerFunc(func() error { r.gateways.Add(-1); r.log("gateway-close"); return nil }), nil
	}
	tc.ensureBinary = func(context.Context, string, func(int64, int64)) error { return nil }
	tc.run = func(ctx context.Context, spec tunnel.RunSpec, onStatus func(tunnel.RunStatus)) error {
		n := r.running.Add(1)
		if n > r.maxRunning.Load() {
			r.maxRunning.Store(n)
		}
		r.mu.Lock()
		r.specs = append(r.specs, spec)
		r.events = append(r.events, "run-start")
		r.mu.Unlock()
		onStatus(tunnel.RunStatus{State: tunnel.StateOnline, PublicURL: "https://x", Temporary: spec.Token == ""})
		<-ctx.Done()
		r.log("run-stop")
		r.running.Add(-1)
		return ctx.Err()
	}
}

func newTunnelRig(t *testing.T) *tunnelRig {
	t.Helper()
	r := &tunnelRig{t: t}
	c, layout, _ := newCoordinatorWithFake(t, supervisor.SystemSnapshot{})
	r.layout = layout
	r.install(c)
	t.Cleanup(func() { _ = c.Shutdown(context.Background()) })
	return r
}

func (r *tunnelRig) waitState(want tunnel.State) TunnelStatus {
	r.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if st := r.c.TunnelStatus(); st.State == want {
			return st
		}
		time.Sleep(time.Millisecond)
	}
	r.t.Fatalf("state=%+v want %s", r.c.TunnelStatus(), want)
	return TunnelStatus{}
}

func (r *tunnelRig) saved() config.TunnelConfig {
	r.t.Helper()
	cfg, err := config.Load(r.layout.ConfigFile)
	if err != nil {
		r.t.Fatal(err)
	}
	return cfg.Tunnel
}

func (r *tunnelRig) enable() {
	r.t.Helper()
	if err := r.c.SetTunnelEnabled(context.Background(), true); err != nil {
		r.t.Fatal(err)
	}
	r.waitState(tunnel.StateOnline)
}

// breakConfig makes launcher.json impossible to save.
func (r *tunnelRig) breakConfig() {
	r.t.Helper()
	r.c.mu.Lock()
	r.c.layout.ConfigFile = filepath.Join(r.layout.ServerEnvFile, "launcher.json")
	r.c.mu.Unlock()
}

func TestTunnel_EnableDisableOrder(t *testing.T) {
	r := newTunnelRig(t)
	if st := r.c.TunnelStatus(); st.State != tunnel.StateOff {
		t.Fatalf("%+v", st)
	}
	r.enable()
	if !r.saved().Enabled {
		t.Fatal("not saved")
	}
	if err := r.c.SetTunnelEnabled(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if st := r.c.TunnelStatus(); st.State != tunnel.StateOff || st.PublicURL != "" {
		t.Fatalf("%+v", st)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if got := strings.Join(r.events, " "); got != "gateway-open run-start run-stop gateway-close" {
		t.Fatalf("events=%s", got)
	}
	if r.saved().Enabled {
		t.Fatal("still enabled on disk")
	}
}

func TestTunnel_StartsWithWorkspaceAndCleansLeftovers(t *testing.T) {
	r := newTunnelRig(t)
	cfg := config.Default()
	cfg.Tunnel.Enabled = true
	if err := config.Save(r.layout.ConfigFile, cfg); err != nil {
		t.Fatal(err)
	}
	_ = os.MkdirAll(r.layout.TunnelDir, 0o755)
	if err := os.WriteFile(r.layout.TunnelCredentialsFile, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := r.c.OpenExistingWorkspace(context.Background(), r.layout.Root); err != nil {
		t.Fatal(err)
	}
	r.waitState(tunnel.StateOnline)
	if _, err := os.Stat(r.layout.TunnelCredentialsFile); !os.IsNotExist(err) {
		t.Fatal("credentials from a crashed run must be removed")
	}
}

func TestTunnel_RapidToggleKeepsOneRunner(t *testing.T) {
	r := newTunnelRig(t)
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = r.c.SetTunnelEnabled(context.Background(), i%2 == 0)
		}()
	}
	wg.Wait()
	if err := r.c.SetTunnelEnabled(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if r.running.Load() != 0 || r.gateways.Load() != 0 || r.maxRunning.Load() > 1 {
		t.Fatalf("running=%d gateways=%d max=%d", r.running.Load(), r.gateways.Load(), r.maxRunning.Load())
	}
}

func TestTunnel_DisableCancelsDownload(t *testing.T) {
	r := newTunnelRig(t)
	cancelled := make(chan struct{})
	r.c.tunnel.ensureBinary = func(ctx context.Context, _ string, progress func(int64, int64)) error {
		progress(40, 100)
		<-ctx.Done()
		close(cancelled)
		return ctx.Err()
	}
	if err := r.c.SetTunnelEnabled(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	if st := r.waitState(tunnel.StateDownloading); st.Total != 0 && st.Downloaded != 40 {
		t.Fatalf("%+v", st)
	}
	if err := r.c.SetTunnelEnabled(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	<-cancelled
	if len(r.specs) != 0 || r.c.TunnelStatus().State != tunnel.StateOff {
		t.Fatalf("ran after cancel: %+v", r.c.TunnelStatus())
	}
}

func TestTunnel_DownloadFailureRetries(t *testing.T) {
	r := newTunnelRig(t)
	var tries atomic.Int32
	r.c.tunnel.ensureBinary = func(context.Context, string, func(int64, int64)) error {
		if tries.Add(1) < 3 {
			return errors.New("offline")
		}
		return nil
	}
	r.enable()
	if tries.Load() != 3 {
		t.Fatalf("tries=%d", tries.Load())
	}
}

func TestTunnel_ExposeStaffIsLive(t *testing.T) {
	r := newTunnelRig(t)
	r.enable()
	if r.opts.ExposeStaff() {
		t.Fatal("staff pages must start hidden")
	}
	if err := r.c.SetTunnelExposeStaff(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	if !r.opts.ExposeStaff() || !r.saved().ExposeStaff {
		t.Fatal("not exposed")
	}
	if len(r.specs) != 1 {
		t.Fatal("the tunnel must not restart")
	}

	r.breakConfig()
	if err := r.c.SetTunnelExposeStaff(context.Background(), false); err == nil {
		t.Fatal("expected a save error")
	}
	if r.opts.ExposeStaff() {
		t.Fatal("closing must take effect even when saving fails")
	}
}

func TestTunnel_ExposeStaffFailedSaveStaysClosed(t *testing.T) {
	r := newTunnelRig(t)
	r.enable()
	r.breakConfig()
	if err := r.c.SetTunnelExposeStaff(context.Background(), true); err == nil {
		t.Fatal("expected a save error")
	}
	if r.opts.ExposeStaff() {
		t.Fatal("must stay closed")
	}
}

func TestTunnel_StaleSettingsCannotChangeIt(t *testing.T) {
	r := newTunnelRig(t)
	stale := r.c.Config()
	r.enable()
	if err := r.c.SetTunnelExposeStaff(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	exposed := r.c.Config()
	if err := r.c.ApplySettings(context.Background(), stale, false); err != nil {
		t.Fatal(err)
	}
	if got := r.saved(); !got.Enabled || !got.ExposeStaff {
		t.Fatalf("reverted: %+v", got)
	}
	if err := r.c.SetTunnelExposeStaff(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if err := r.c.ApplySettings(context.Background(), exposed, false); err != nil {
		t.Fatal(err)
	}
	if r.saved().ExposeStaff || r.opts.ExposeStaff() {
		t.Fatal("a stale snapshot reopened staff pages")
	}
}

func TestTunnel_FollowsServerPort(t *testing.T) {
	r := newTunnelRig(t)
	r.enable()
	next := r.c.Config()
	next.Server.Port = 8099
	if err := r.c.ApplySettings(context.Background(), next, true); err != nil {
		t.Fatal(err)
	}
	if got := r.opts.ServerPort(); got != 8099 {
		t.Fatalf("port=%d", got)
	}
}

func TestTunnel_Credentials(t *testing.T) {
	ctx := context.Background()
	r := newTunnelRig(t)
	r.enable()

	if err := r.c.SaveTunnelCredentials(ctx, validTunnelToken, "không hợp lệ"); err == nil {
		t.Fatal("bad hostname accepted")
	}
	if err := r.c.SaveTunnelCredentials(ctx, "", "order.quan.vn"); err == nil {
		t.Fatal("hostname without any token accepted")
	}
	if err := r.c.SaveTunnelCredentials(ctx, "cloudflared.exe service install "+validTunnelToken, "https://Order.quan.vn/"); err != nil {
		t.Fatal(err)
	}
	r.waitState(tunnel.StateOnline)
	r.mu.Lock()
	last := r.specs[len(r.specs)-1]
	r.mu.Unlock()
	if len(r.specs) != 2 || last.Token != validTunnelToken || last.Hostname != "order.quan.vn" || !r.c.TunnelStatus().HasToken {
		t.Fatalf("runs=%d host=%s", len(r.specs), last.Hostname)
	}

	if err := r.c.SaveTunnelCredentials(ctx, "garbage", "order.quan.vn"); !errors.Is(err, tunnel.ErrInvalidToken) {
		t.Fatalf("err=%v", err)
	}
	if err := r.c.SaveTunnelCredentials(ctx, "", "menu.quan.vn"); err != nil {
		t.Fatal(err)
	}
	if tok, _, _ := tunnel.LoadToken(r.layout.TunnelTokenFile); tok != validTunnelToken || r.saved().Hostname != "menu.quan.vn" {
		t.Fatal("changing the hostname must keep the token")
	}
	raw, _ := os.ReadFile(r.layout.ConfigFile)
	if strings.Contains(string(raw), validTunnelToken) {
		t.Fatal("token in launcher.json")
	}

	if err := r.c.ClearTunnelCredentials(ctx); err != nil {
		t.Fatal(err)
	}
	if r.c.TunnelStatus().HasToken || r.saved().Hostname != "" {
		t.Fatalf("not cleared: %+v", r.c.TunnelStatus())
	}
}

func TestTunnel_NeverFallsBackToTemporaryAddress(t *testing.T) {
	for name, prepare := range map[string]func(*tunnelRig){
		"unreadable token": func(r *tunnelRig) { _ = os.WriteFile(r.layout.TunnelTokenFile, []byte("other machine"), 0o600) },
		"missing token":    func(r *tunnelRig) { _ = os.Remove(r.layout.TunnelTokenFile) },
	} {
		t.Run(name, func(t *testing.T) {
			r := newTunnelRig(t)
			if err := r.c.SaveTunnelCredentials(context.Background(), validTunnelToken, "order.quan.vn"); err != nil {
				t.Fatal(err)
			}
			prepare(r)
			if err := r.c.SetTunnelEnabled(context.Background(), true); err != nil {
				t.Fatal(err)
			}
			if st := r.waitState(tunnel.StateError); st.Message != "Hãy nhập lại token Cloudflare trên máy này." {
				t.Fatalf("%+v", st)
			}
			if len(r.specs) != 0 {
				t.Fatal("must not run")
			}
		})
	}
}

func TestTunnel_GatewayPortBusy(t *testing.T) {
	r := newTunnelRig(t)
	r.gatewayErr = tunnel.ErrGatewayPortBusy
	if err := r.c.SetTunnelEnabled(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	if st := r.waitState(tunnel.StateError); !strings.Contains(st.Message, "8790") {
		t.Fatalf("%+v", st)
	}
}

func TestTunnel_SwitchDataDirStops(t *testing.T) {
	r := newTunnelRig(t)
	r.enable()
	if err := r.c.SwitchDataDir(context.Background(), t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if r.running.Load() != 0 || r.c.TunnelStatus().State != tunnel.StateOff {
		t.Fatalf("%+v", r.c.TunnelStatus())
	}
}

func TestTunnel_FailedSwitchAndUninstallResume(t *testing.T) {
	r := newTunnelRig(t)
	r.enable()
	r.c.svc.(*fakeServiceManager).stopAllErr = errors.New("busy")
	if err := r.c.SwitchDataDir(context.Background(), t.TempDir()); err == nil {
		t.Fatal("expected error")
	}
	r.waitState(tunnel.StateOnline)
	if _, err := r.c.Uninstall(context.Background(), uninstall.Options{}); err == nil {
		t.Fatal("expected error")
	}
	r.waitState(tunnel.StateOnline)
	if r.running.Load() != 1 || r.maxRunning.Load() != 1 {
		t.Fatalf("running=%d max=%d", r.running.Load(), r.maxRunning.Load())
	}
}

func TestTunnel_ShutdownStopsForGood(t *testing.T) {
	r := newTunnelRig(t)
	r.enable()
	if err := r.c.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	r.c.tunnel.start()
	if err := r.c.SetTunnelEnabled(context.Background(), true); err == nil {
		t.Fatal("must refuse after shutdown")
	}
	if r.running.Load() != 0 || r.gateways.Load() != 0 {
		t.Fatal("tunnel outlived the launcher")
	}
}

func TestTunnel_SurvivesServiceModeSwitch(t *testing.T) {
	ctx := context.Background()
	l, exe := seedServiceModeWorkspace(t, false)
	c := NewCoordinator(HostHooks{ExeDir: filepath.Dir(exe), LauncherVersion: "v1.0.0"})
	c.newServiceManager = func(workspace.Layout, config.Config, func(string)) (supervisor.ServiceManager, error) {
		return &svcModeFakeMgr{}, nil
	}
	c.svcMode.supported = func() bool { return true }
	c.svcMode.exePath = func() (string, error) { return exe, nil }
	c.svcMode.isDevExe = func(string) bool { return false }
	c.svcMode.newWinManager = func(workspace.Layout, config.Config, winservice.ServiceNames) (supervisor.ServiceManager, error) {
		return &svcModeFakeMgr{isWinSvc: true}, nil
	}
	c.svcMode.openSCM = func() (winservice.SCMClient, error) {
		return matchingWorkspaceSCM(l, winservice.StateRunning, winservice.StateRunning), nil
	}
	r := &tunnelRig{t: t, layout: l}
	r.install(c)
	t.Cleanup(func() { _ = c.Shutdown(ctx) })
	if err := c.OpenExistingWorkspace(ctx, l.Root); err != nil {
		t.Fatal(err)
	}
	r.enable()

	ctlErr := winservice.ErrElevationCancelled
	c.svcMode.runCtl = func(context.Context, string, winservice.CtlRequest) (winservice.CtlResult, error) {
		return winservice.CtlResult{OK: ctlErr == nil}, ctlErr
	}
	// The tunnel stops while the mode changes and comes back afterwards.
	check := func(step string) {
		t.Helper()
		waitForCondition(t, 5*time.Second, step, func() bool {
			return c.TunnelStatus().State == tunnel.StateOnline && r.running.Load() == 1 && r.saved().Enabled
		})
	}
	if err := c.EnableServiceMode(ctx); err == nil {
		t.Fatal("expected UAC cancel")
	}
	check("enable cancelled")
	ctlErr = nil
	if err := c.EnableServiceMode(ctx); err != nil {
		t.Fatal(err)
	}
	check("enabled")
	if err := c.DisableServiceMode(ctx); err != nil {
		t.Fatal(err)
	}
	check("disabled")
}
