package launcherui

import (
	"errors"
	"testing"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/backup"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/winservice"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestSettingsServiceModeCard_RendersActiveAndDriftStates(t *testing.T) {
	coord := app.NewCoordinator(app.HostHooks{})
	cfgSig := ui.NewSignal(config.Default())
	layoutSig := ui.NewSignal(workspace.NewLayout(t.TempDir()))
	backupSig := ui.NewSignal(app.BackupStatus{})
	updateSig := ui.NewSignal(app.UpdateStatus{})
	uninstallingSig := ui.NewSignal(false)
	svcModeSig := ui.NewSignal(app.ServiceModeStatus{
		Supported:           true,
		Enabled:             true,
		Active:              true,
		PostgresServiceName: "OpenPOS-PostgreSQL",
		ServerServiceName:   "OpenPOS-Server",
		ShimOutdated:        true,
	})

	tt := ui.NewTester(func() {
		ui.Themed(ResolveTheme(config.ThemeLight, false)).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			SettingsView(coord, cfgSig, layoutSig, backupSig, updateSig, uninstallingSig, svcModeSig, DialogHooks{}, nil)
		})
	}, 960, 2200)

	if !tt.HasText("OpenPOS-PostgreSQL") || !tt.HasText("OpenPOS-Server") {
		t.Fatalf("expected registered Windows Service names rendered in Settings, texts=%q", tt.Texts())
	}
	if !tt.HasText("Cập nhật Service Host") {
		t.Fatalf("expected shim sync button when ShimOutdated=true, texts=%q", tt.Texts())
	}

	svcModeSig.Set(app.ServiceModeStatus{
		Supported:   true,
		Enabled:     true,
		Active:      false,
		Drifted:     true,
		DriftReason: "Chế độ Windows Service chưa được đăng ký trên máy này (đang chạy tạm chế độ thường)",
	})
	tt.Frame()
	if !tt.HasText("Đăng ký lại") || !tt.HasText("Tắt chế độ Service") {
		t.Fatalf("expected drift recovery buttons in Settings, texts=%q", tt.Texts())
	}
	assertCleanTester(t, tt)
}

func TestOverviewView_ShowsWindowsServiceBadgeWhenActive(t *testing.T) {
	coord := app.NewCoordinator(app.HostHooks{})
	snapSig := ui.NewSignal(supervisor.SystemSnapshot{})
	cfgSig := ui.NewSignal(config.Default())
	layoutSig := ui.NewSignal(workspace.NewLayout(t.TempDir()))
	backupSig := ui.NewSignal(app.BackupStatus{})
	updateSig := ui.NewSignal(app.UpdateStatus{})
	uninstallingSig := ui.NewSignal(false)
	svcModeSig := ui.NewSignal(app.ServiceModeStatus{Supported: true, Enabled: true, Active: true})

	tt := ui.NewTester(func() {
		ui.Themed(ResolveTheme(config.ThemeLight, false)).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			OverviewView(coord, snapSig, cfgSig, layoutSig, backupSig, updateSig, uninstallingSig, svcModeSig, DialogHooks{}, nil, nil)
		})
	}, 960, 1200)

	if !tt.HasText("Windows Service") {
		t.Fatalf("expected Windows Service badge on Overview when active, texts=%q", tt.Texts())
	}

	svcModeSig.Set(app.ServiceModeStatus{Supported: true, Enabled: false, Active: false})
	tt.Frame()
	if tt.HasText("Windows Service") {
		t.Fatalf("did not expect Windows Service badge when inactive, texts=%q", tt.Texts())
	}
	assertCleanTester(t, tt)
}

func TestSettingsServiceModeCard_BusyAndUnsupportedDisableControls(t *testing.T) {
	coord := app.NewCoordinator(app.HostHooks{})
	cfgSig := ui.NewSignal(config.Default())
	layoutSig := ui.NewSignal(workspace.NewLayout(t.TempDir()))
	backupSig := ui.NewSignal(app.BackupStatus{})
	updateSig := ui.NewSignal(app.UpdateStatus{})
	uninstallingSig := ui.NewSignal(false)
	svcModeSig := ui.NewSignal(app.ServiceModeStatus{Supported: true})

	tt := ui.NewTester(func() {
		ui.Themed(ResolveTheme(config.ThemeLight, false)).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			SettingsView(coord, cfgSig, layoutSig, backupSig, updateSig, uninstallingSig, svcModeSig, DialogHooks{}, nil)
		})
	}, 960, 2200)

	assertBtnDisabled := func(label string, want bool, ctx string) {
		t.Helper()
		tt.Frame()
		info, ok := tt.AccessNamed(label)
		if !ok {
			t.Fatalf("%s: button %q not found", ctx, label)
		}
		if info.Disabled != want {
			t.Fatalf("%s: button %q Disabled=%v, want %v", ctx, label, info.Disabled, want)
		}
	}

	assertBtnDisabled("Bật Windows Service", false, "idle supported")

	svcModeSig.Set(app.ServiceModeStatus{Supported: true, Switching: true})
	assertBtnDisabled("Bật Windows Service", true, "switching")

	svcModeSig.Set(app.ServiceModeStatus{Supported: true})
	uninstallingSig.Set(true)
	assertBtnDisabled("Bật Windows Service", true, "uninstalling")

	uninstallingSig.Set(false)
	backupSig.Set(app.BackupStatus{Job: backup.KindManual})
	assertBtnDisabled("Bật Windows Service", true, "backup running")

	backupSig.Set(app.BackupStatus{Restoring: true})
	assertBtnDisabled("Bật Windows Service", true, "restoring")

	backupSig.Set(app.BackupStatus{})
	updateSig.Set(app.UpdateStatus{Staging: true})
	assertBtnDisabled("Bật Windows Service", true, "update staging")

	updateSig.Set(app.UpdateStatus{Applying: true})
	assertBtnDisabled("Bật Windows Service", true, "update applying")

	updateSig.Set(app.UpdateStatus{})
	svcModeSig.Set(app.ServiceModeStatus{Supported: false})
	assertBtnDisabled("Bật Windows Service", true, "unsupported")
	if !tt.HasText("chỉ hỗ trợ trên") {
		t.Fatalf("expected unsupported note when Supported=false, texts=%q", tt.Texts())
	}

	assertCleanTester(t, tt)
}

func TestSettingsServiceModeCard_ConfirmDialogAndCancel(t *testing.T) {
	coord := app.NewCoordinator(app.HostHooks{})
	cfgSig := ui.NewSignal(config.Default())
	layoutSig := ui.NewSignal(workspace.NewLayout(t.TempDir()))
	backupSig := ui.NewSignal(app.BackupStatus{})
	updateSig := ui.NewSignal(app.UpdateStatus{})
	uninstallingSig := ui.NewSignal(false)
	svcModeSig := ui.NewSignal(app.ServiceModeStatus{Supported: true})

	var confirmCalls int
	var gotAction string
	tt := ui.NewTester(func() {
		ui.Themed(ResolveTheme(config.ThemeLight, false)).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			SettingsView(coord, cfgSig, layoutSig, backupSig, updateSig, uninstallingSig, svcModeSig, DialogHooks{
				ConfirmAction: func(_, _, _, action string) bool {
					confirmCalls++
					gotAction = action
					return false
				},
			}, nil)
		})
	}, 960, 2200)

	if err := tt.Click("Bật Windows Service"); err != nil {
		t.Fatalf("click enable: %v", err)
	}
	if confirmCalls != 1 || gotAction != "Bật Windows Service" {
		t.Fatalf("confirmCalls=%d gotAction=%q, want 1 / %q", confirmCalls, gotAction, "Bật Windows Service")
	}

	// Verify UAC cancel error helper maps ErrElevationCancelled to neutral info toast.
	msg, isCancel := serviceModeCancelToast(winservice.ErrElevationCancelled)
	if !isCancel || msg != "Đã hủy yêu cầu quyền Quản trị" {
		t.Fatalf("serviceModeCancelToast(ErrElevationCancelled) = (%q, %v)", msg, isCancel)
	}
	if _, isCancel := serviceModeCancelToast(errors.New("other error")); isCancel {
		t.Fatal("expected non-cancel error to return isCancel=false")
	}

	assertCleanTester(t, tt)
}

func TestSettingsServiceModeCard_UnsupportedDriftAllowsDisable(t *testing.T) {
	coord := newConfiguredCoordinatorWith(t, func(c *config.Config) {
		c.ServiceMode = config.ServiceModeConfig{
			Enabled:             true,
			PostgresServiceName: "OpenPOS-Test-PG",
			ServerServiceName:   "OpenPOS-Test-Server",
		}
	})
	cfgSig := ui.NewSignal(coord.Config())
	layoutSig := ui.NewSignal(coord.Layout())
	backupSig := ui.NewSignal(app.BackupStatus{})
	updateSig := ui.NewSignal(app.UpdateStatus{})
	uninstallingSig := ui.NewSignal(false)
	svcModeSig := ui.NewSignal(app.ServiceModeStatus{
		Supported:   false,
		Enabled:     true,
		Active:      false,
		Drifted:     true,
		DriftReason: "Chế độ Windows Service chỉ hỗ trợ trên Windows",
	})

	var confirmCalls int
	tt := ui.NewTester(func() {
		ui.Themed(ResolveTheme(config.ThemeLight, false)).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			SettingsView(coord, cfgSig, layoutSig, backupSig, updateSig, uninstallingSig, svcModeSig, DialogHooks{
				ConfirmAction: func(_, _, _, _ string) bool {
					confirmCalls++
					return true
				},
			}, nil)
		})
	}, 960, 2200)

	// Re-register stays disabled when !Supported, but "Tắt chế độ Service" must remain enabled to clear drift.
	if info, ok := tt.AccessNamed("Đăng ký lại"); !ok || !info.Disabled {
		t.Fatalf("expected Đăng ký lại disabled when !Supported && Drifted; ok=%v info=%+v", ok, info)
	}
	if info, ok := tt.AccessNamed("Tắt chế độ Service"); !ok || info.Disabled {
		t.Fatalf("expected Tắt chế độ Service enabled when !Supported && Drifted; ok=%v info=%+v", ok, info)
	}

	// Busy guards must still disable "Tắt chế độ Service".
	uninstallingSig.Set(true)
	tt.Frame()
	if info, ok := tt.AccessNamed("Tắt chế độ Service"); !ok || !info.Disabled {
		t.Fatalf("expected Tắt chế độ Service disabled while uninstalling; ok=%v info=%+v", ok, info)
	}
	uninstallingSig.Set(false)
	tt.Frame()

	// Clicking "Tắt chế độ Service" confirms and invokes Coordinator.DisableServiceMode to clear drifted config.
	if err := tt.Click("Tắt chế độ Service"); err != nil {
		t.Fatalf("click disable drift: %v", err)
	}
	if confirmCalls != 1 {
		t.Fatalf("confirmCalls = %d, want 1", confirmCalls)
	}
	waitToast(t, tt, "Đã tắt chế độ Windows Service")
	gotCfg := waitConfig(t, coord.Layout().ConfigFile, func(c config.Config) bool { return !c.ServiceMode.Enabled })
	if gotCfg.ServiceMode.Enabled {
		t.Fatal("expected drifted service_mode.enabled cleared to false")
	}
	assertCleanTester(t, tt)
}
