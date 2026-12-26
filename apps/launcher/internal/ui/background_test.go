package launcherui

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/filelock"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	agentStoppedText = "Dịch vụ nền đang dừng"
	agentSilentText  = "Dịch vụ nền không phản hồi"
	unconfirmedText  = "Chưa xác nhận được đã tắt truy cập từ Internet"
	waitingText      = "Bản 1.4.0 đã sẵn sàng, đang chờ đóng ca."
	nightSwitch      = "Tự cài lúc 3–5 giờ sáng khi không có ca đang mở"
	startupSwitch    = "Tự tải sẵn & cài đặt khi khởi động Launcher"
)

func agentModeConfig() config.Config {
	cfg := config.Default()
	cfg.ServiceMode = config.ServiceModeConfig{Enabled: true, AgentServiceName: "OpenPOS-Agent"}
	return cfg
}

func TestBackgroundBanner(t *testing.T) {
	bg := ui.NewSignal(app.BackgroundStatus{Mode: app.BackgroundAgentStopped, Stale: true, Message: agentStoppedText})
	var started atomic.Int32
	tt := ui.NewTester(func() {
		backgroundBanner(bg, func(context.Context) error { started.Add(1); return nil })
	}, 900, 400)

	if !tt.HasText(agentStoppedText) {
		t.Fatalf("texts=%q", tt.Texts())
	}
	if err := tt.Click("Khởi động"); err != nil {
		t.Fatal(err)
	}
	eventually(t, tt, "the button starts the agent", func() bool { return started.Load() == 1 })
	assertCleanTester(t, tt)

	bg.Set(app.BackgroundStatus{Mode: app.BackgroundAgent, Stale: true, Message: agentSilentText})
	tt.Frame()
	if !tt.HasText(agentSilentText) || tt.HasText("Khởi động") {
		t.Fatalf("a running agent cannot be started; texts=%q", tt.Texts())
	}

	bg.Set(app.BackgroundStatus{Mode: app.BackgroundAgent})
	tt.Frame()
	if tt.HasText(agentSilentText) {
		t.Fatalf("banner must go away; texts=%q", tt.Texts())
	}
}

func TestShellShowsBackgroundMessage(t *testing.T) {
	dir := writeWorkspace(t, config.Default())
	lock, err := filelock.TryLock(workspace.NewLayout(dir).OwnerLock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lock.Unlock() })
	coord := app.NewCoordinator(app.HostHooks{ExeDir: t.TempDir()})
	if err := coord.OpenExistingWorkspace(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = coord.Shutdown(context.Background()) })

	tt := ui.NewTester(func() { AppView(coord, DialogHooks{}) }, 1200, 800)

	if msg := coord.BackgroundStatus().Message; msg == "" || !tt.HasText(msg) {
		t.Fatalf("message %q missing; texts=%q", msg, tt.Texts())
	}
}

type unconfirmedTunnel struct {
	*app.Coordinator
	stops *atomic.Int32
}

func (unconfirmedTunnel) SetTunnelEnabled(context.Context, bool) error {
	return app.ErrAgentUnconfirmed
}

func (u unconfirmedTunnel) StopAgent(context.Context) error {
	u.stops.Add(1)
	return nil
}

func TestTunnelCard_UnconfirmedOff(t *testing.T) {
	coord := newConfiguredCoordinator(t)
	fake := unconfirmedTunnel{Coordinator: coord, stops: &atomic.Int32{}}
	on := agentModeConfig()
	on.Tunnel.Enabled = true
	tt := ui.NewTester(func() {
		tunnelCard(fake, ui.NewSignal(on), ui.NewSignal(app.TunnelStatus{}), DialogHooks{})
	}, 900, 1200)
	if tt.HasText(unconfirmedText) || tt.HasText("Dừng dịch vụ nền") {
		t.Fatal("nothing to confirm yet")
	}
	if tt.HasText("Launcher phải đang mở") {
		t.Fatalf("the agent keeps access open without the launcher; texts=%q", tt.Texts())
	}

	if err := tt.Click("Truy cập từ Internet"); err != nil {
		t.Fatal(err)
	}
	eventually(t, tt, "unconfirmed off must be visible", func() bool { return tt.HasText(unconfirmedText) })
	assertCleanTester(t, tt)

	if err := tt.Click("Dừng dịch vụ nền"); err != nil {
		t.Fatal(err)
	}
	eventually(t, tt, "stopping the agent closes access", func() bool {
		return fake.stops.Load() == 1 && !tt.HasText(unconfirmedText)
	})
}

func newSettingsTester(cfg config.Config, update app.UpdateStatus, mode app.ServiceModeStatus) *ui.Tester {
	coord := app.NewCoordinator(app.HostHooks{})
	cfgSig := ui.NewSignal(cfg)
	layoutSig := ui.NewSignal(workspace.Layout{})
	backupSig := ui.NewSignal(app.BackupStatus{})
	updateSig := ui.NewSignal(update)
	svcSig := ui.NewSignal(mode)
	return ui.NewTester(func() {
		ui.Themed(ResolveTheme(config.ThemeLight, false)).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			SettingsView(coord, cfgSig, layoutSig, backupSig, updateSig, ui.NewSignal(false), svcSig, DialogHooks{}, nil)
		})
	}, 960, 2400)
}

func TestSettings_AutoInstallWording(t *testing.T) {
	tt := newSettingsTester(config.Default(), app.UpdateStatus{}, app.ServiceModeStatus{})
	if !tt.HasText(startupSwitch) || tt.HasText(nightSwitch) {
		t.Fatalf("normal mode keeps its text; texts=%q", tt.Texts())
	}
	night := newSettingsTester(agentModeConfig(), app.UpdateStatus{}, app.ServiceModeStatus{})
	if !night.HasText(nightSwitch) || night.HasText(startupSwitch) {
		t.Fatalf("texts=%q", night.Texts())
	}
	assertCleanTester(t, night)
}

func TestSettings_WaitingForShift(t *testing.T) {
	waiting := app.UpdateStatus{StagedReady: true, StagedVersion: "1.4.0", WaitingForShift: true}
	tt := newSettingsTester(agentModeConfig(), waiting, app.ServiceModeStatus{})
	if !tt.HasText(waitingText) {
		t.Fatalf("texts=%q", tt.Texts())
	}
}

func TestOverview_WaitingForShift(t *testing.T) {
	coord := app.NewCoordinator(app.HostHooks{})
	waiting := app.UpdateStatus{StagedReady: true, StagedVersion: "v1.4.0", WaitingForShift: true}
	tt := ui.NewTester(func() {
		OverviewView(coord, ui.NewSignal(supervisor.SystemSnapshot{}), ui.NewSignal(agentModeConfig()),
			ui.NewSignal(workspace.Layout{}), ui.NewSignal(app.BackupStatus{}), ui.NewSignal(waiting),
			ui.NewSignal(false), ui.NewSignal(app.ServiceModeStatus{}), DialogHooks{}, nil, nil)
	}, 960, 1200)
	if !tt.HasText(waitingText) {
		t.Fatalf("texts=%q", tt.Texts())
	}
}

func TestSettings_MissingAgentOffersServiceUpdate(t *testing.T) {
	mode := app.ServiceModeStatus{Supported: true, Enabled: true, Active: true, AgentMissing: true, ShimOutdated: true}
	tt := newSettingsTester(config.Default(), app.UpdateStatus{}, mode)
	if !tt.HasText("Cập nhật dịch vụ") || tt.HasText("Cập nhật Service Host") {
		t.Fatalf("one update button; texts=%q", tt.Texts())
	}
	assertCleanTester(t, tt)
}
