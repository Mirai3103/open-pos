package launcherui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/backup"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/brand"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/uninstall"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type failingStopService struct {
	uiFakeService
	stopErr error
}

func (f *failingStopService) StopAll(context.Context) error {
	return f.stopErr
}

func TestMatchesUninstallConfirm(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"XOA", true},
		{"xoa", true},
		{"  Xóa  ", true},
		{"XÓA", true},
		{"xÓa", true},
		{"", false},
		{"   ", false},
		{"XO", false},
		{"XOA!", false},
		{"DELETE", false},
	}
	for _, tc := range cases {
		if got := matchesUninstallConfirm(tc.in); got != tc.want {
			t.Errorf("matchesUninstallConfirm(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestSettingsUninstallCard_KeepDataFlow(t *testing.T) {
	cfg := config.Default()
	dir := writeWorkspace(t, cfg)

	doneCh := make(chan uninstall.Result, 1)
	coord := app.NewCoordinator(app.HostHooks{
		ExeDir:  t.TempDir(),
		GetPref: func(string) (string, bool) { return dir, true },
		SetPref: func(string, string) error { return nil },
		OnUninstallComplete: func(res uninstall.Result) {
			doneCh <- res
		},
	})
	if err := coord.OpenExistingWorkspace(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = coord.Shutdown(context.Background()) })

	var confirmCalled bool
	var confirmTitle, confirmDetail string
	tt := ui.NewTester(func() {
		cfgSig := ui.NewSignal(coord.Config())
		layoutSig := ui.NewSignal(coord.Layout())
		backupSig := ui.NewSignal(coord.BackupStatus())
		updateSig := ui.NewSignal(coord.UpdateStatus())
		ui.Themed(ResolveTheme(config.ThemeLight, false)).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			SettingsView(coord, cfgSig, layoutSig, backupSig, updateSig, ui.NewSignal(false), nil, DialogHooks{
				ConfirmAction: func(title, _, detail, _ string) bool {
					confirmCalled = true
					confirmTitle = title
					confirmDetail = detail
					return true
				},
			}, nil)
		})
	}, 960, 2200)

	if !tt.HasText("Gỡ cài đặt " + brand.Current().AppName) {
		t.Fatalf("expected uninstall card heading, texts=%q", tt.Texts())
	}
	if !tt.HasText("Giữ lại dữ liệu quán") {
		t.Fatalf("expected default keep-data notice, texts=%q", tt.Texts())
	}

	if err := tt.Click("Gỡ cài đặt"); err != nil {
		t.Fatalf("click uninstall: %v", err)
	}
	if !confirmCalled {
		t.Fatal("expected confirmation dialog before uninstalling")
	}
	if !strings.Contains(confirmTitle, "Gỡ cài đặt") || !strings.Contains(confirmDetail, dir) {
		t.Fatalf("unexpected confirm dialog: title=%q detail=%q", confirmTitle, confirmDetail)
	}

	select {
	case res := <-doneCh:
		if res.DeletedAllData {
			t.Fatal("expected DeletedAllData=false when checkbox left unchecked")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for uninstall completion")
	}

	if _, err := os.Stat(filepath.Join(dir, "launcher.json")); err != nil {
		t.Fatalf("expected launcher.json preserved in keep-data mode, err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "runtime", "server", ".env")); err != nil {
		t.Fatalf("expected runtime/server/.env preserved in keep-data mode, err=%v", err)
	}
	tt.Frame()
	assertCleanTester(t, tt)
}

func TestSettingsUninstallCard_DeleteAllRequiresTypedConfirm(t *testing.T) {
	cfg := config.Default()
	dir := writeWorkspace(t, cfg)

	doneCh := make(chan uninstall.Result, 1)
	coord := app.NewCoordinator(app.HostHooks{
		ExeDir:  t.TempDir(),
		GetPref: func(string) (string, bool) { return dir, true },
		SetPref: func(string, string) error { return nil },
		OnUninstallComplete: func(res uninstall.Result) {
			doneCh <- res
		},
	})
	if err := coord.OpenExistingWorkspace(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = coord.Shutdown(context.Background()) })

	confirmCalls := 0
	var confirmDetail string
	tt := ui.NewTester(func() {
		cfgSig := ui.NewSignal(coord.Config())
		layoutSig := ui.NewSignal(coord.Layout())
		backupSig := ui.NewSignal(coord.BackupStatus())
		updateSig := ui.NewSignal(coord.UpdateStatus())
		ui.Themed(ResolveTheme(config.ThemeLight, false)).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			SettingsView(coord, cfgSig, layoutSig, backupSig, updateSig, ui.NewSignal(false), nil, DialogHooks{
				ConfirmAction: func(_, _, detail, _ string) bool {
					confirmCalls++
					confirmDetail = detail
					return true
				},
			}, nil)
		})
	}, 960, 2200)

	checkboxLabel := "Xóa toàn bộ dữ liệu (CSDL, ảnh, bản sao lưu và cấu hình)"
	if err := tt.Click(checkboxLabel); err != nil {
		t.Fatalf("check delete-all checkbox: %v", err)
	}
	if !tt.HasText("Cảnh báo: Xóa vĩnh viễn toàn bộ dữ liệu") {
		t.Fatalf("expected danger warning after checking delete-all, texts=%q", tt.Texts())
	}

	// Button must be disabled until XOA/XÓA is entered.
	if info, ok := tt.AccessNamed("Xóa toàn bộ và gỡ cài đặt"); !ok || !info.Disabled {
		t.Fatalf("expected delete-all button disabled before typing confirmation; ok=%v info=%+v", ok, info)
	}
	_ = tt.Click("Xóa toàn bộ và gỡ cài đặt")
	if confirmCalls != 0 {
		t.Fatal("button must remain disabled until XOA confirmation is entered")
	}

	// Focus input and type "xóa"; unchecking then re-checking must clear confirmation text.
	if err := tt.Click("Xác nhận xóa dữ liệu"); err != nil {
		t.Fatalf("focus confirmation input: %v", err)
	}
	tt.Type("xóa")
	tt.Frame()
	if info, ok := tt.AccessNamed("Xóa toàn bộ và gỡ cài đặt"); !ok || info.Disabled {
		t.Fatalf("expected delete-all button enabled after typing xóa; ok=%v info=%+v", ok, info)
	}

	// Toggle checkbox off and back on: confirmation text must be cleared so button disables again.
	if err := tt.Click(checkboxLabel); err != nil {
		t.Fatalf("uncheck delete-all checkbox: %v", err)
	}
	if err := tt.Click(checkboxLabel); err != nil {
		t.Fatalf("re-check delete-all checkbox: %v", err)
	}
	if info, ok := tt.AccessNamed("Xóa toàn bộ và gỡ cài đặt"); !ok || !info.Disabled {
		t.Fatalf("expected delete-all button disabled again after unchecking/re-checking; ok=%v info=%+v", ok, info)
	}

	if err := tt.Click("Xác nhận xóa dữ liệu"); err != nil {
		t.Fatalf("re-focus confirmation input: %v", err)
	}
	tt.Type("xóa")
	tt.Frame()

	if err := tt.Click("Xóa toàn bộ và gỡ cài đặt"); err != nil {
		t.Fatalf("click delete-all uninstall button: %v", err)
	}
	if confirmCalls != 1 {
		t.Fatalf("expected 1 confirm call, got %d", confirmCalls)
	}
	if !strings.Contains(confirmDetail, dir) {
		t.Fatalf("expected confirm detail to mention workspace dir %q, got %q", dir, confirmDetail)
	}

	select {
	case res := <-doneCh:
		if !res.DeletedAllData {
			t.Fatal("expected DeletedAllData=true")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for delete-all uninstall")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("expected workspace directory removed, err=%v", err)
	}
	tt.Frame()
	assertCleanTester(t, tt)
}

func TestSettingsUninstallCard_CancelConfirmAborts(t *testing.T) {
	cfg := config.Default()
	dir := writeWorkspace(t, cfg)

	completed := false
	coord := app.NewCoordinator(app.HostHooks{
		ExeDir:  t.TempDir(),
		GetPref: func(string) (string, bool) { return dir, true },
		SetPref: func(string, string) error { return nil },
		OnUninstallComplete: func(uninstall.Result) {
			completed = true
		},
	})
	if err := coord.OpenExistingWorkspace(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = coord.Shutdown(context.Background()) })

	confirmCalled := false
	tt := ui.NewTester(func() {
		cfgSig := ui.NewSignal(coord.Config())
		layoutSig := ui.NewSignal(coord.Layout())
		backupSig := ui.NewSignal(coord.BackupStatus())
		updateSig := ui.NewSignal(coord.UpdateStatus())
		ui.Themed(ResolveTheme(config.ThemeLight, false)).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			SettingsView(coord, cfgSig, layoutSig, backupSig, updateSig, ui.NewSignal(false), nil, DialogHooks{
				ConfirmAction: func(_, _, _, _ string) bool {
					confirmCalled = true
					return false
				},
			}, nil)
		})
	}, 960, 2200)

	if err := tt.Click("Gỡ cài đặt"); err != nil {
		t.Fatalf("click uninstall: %v", err)
	}
	if !confirmCalled {
		t.Fatal("expected confirmation dialog to be called")
	}
	if completed {
		t.Fatal("expected uninstall not to run when user cancels confirmation")
	}
	if _, err := os.Stat(filepath.Join(dir, "launcher.json")); err != nil {
		t.Fatalf("expected workspace untouched on cancel, err=%v", err)
	}
	assertCleanTester(t, tt)
}

func TestSettingsUninstallCard_DisabledWhileBackupOrUpdateBusy(t *testing.T) {
	coord := newConfiguredCoordinator(t)
	cfgSig := ui.NewSignal(coord.Config())
	layoutSig := ui.NewSignal(coord.Layout())
	backupSig := ui.NewSignal(app.BackupStatus{})
	updateSig := ui.NewSignal(app.UpdateStatus{})

	tt := ui.NewTester(func() {
		ui.Themed(ResolveTheme(config.ThemeLight, false)).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			SettingsView(coord, cfgSig, layoutSig, backupSig, updateSig, ui.NewSignal(false), nil, DialogHooks{}, nil)
		})
	}, 960, 2200)

	assertDisabled := func(want bool, label string) {
		t.Helper()
		tt.Frame()
		info, ok := tt.AccessNamed("Gỡ cài đặt")
		if !ok {
			t.Fatalf("%s: uninstall button not found", label)
		}
		if info.Disabled != want {
			t.Fatalf("%s: uninstall button Disabled=%v, want %v", label, info.Disabled, want)
		}
	}

	assertDisabled(false, "idle")

	backupSig.Set(app.BackupStatus{Job: backup.KindManual})
	assertDisabled(true, "backup job running")

	backupSig.Set(app.BackupStatus{Restoring: true})
	assertDisabled(true, "backup restoring")

	backupSig.Set(app.BackupStatus{})
	updateSig.Set(app.UpdateStatus{Staging: true})
	assertDisabled(true, "update staging")

	updateSig.Set(app.UpdateStatus{Applying: true})
	assertDisabled(true, "update applying")

	updateSig.Set(app.UpdateStatus{})
	assertDisabled(false, "back to idle")

	assertCleanTester(t, tt)
}

func TestSettingsUninstallCard_InlineErrorOnFailure(t *testing.T) {
	cfg := config.Default()
	dir := writeWorkspace(t, cfg)

	completed := false
	coord := app.NewCoordinator(app.HostHooks{
		ExeDir:  t.TempDir(),
		GetPref: func(string) (string, bool) { return dir, true },
		SetPref: func(string, string) error { return nil },
		OnUninstallComplete: func(uninstall.Result) {
			completed = true
		},
	})
	if err := coord.OpenExistingWorkspace(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = coord.Shutdown(context.Background()) })

	coord.AttachServiceManager(&failingStopService{
		stopErr: errors.New("postgres still locked"),
	})

	tt := ui.NewTester(func() {
		cfgSig := ui.NewSignal(coord.Config())
		layoutSig := ui.NewSignal(coord.Layout())
		backupSig := ui.NewSignal(coord.BackupStatus())
		updateSig := ui.NewSignal(coord.UpdateStatus())
		ui.Themed(ResolveTheme(config.ThemeLight, false)).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			SettingsView(coord, cfgSig, layoutSig, backupSig, updateSig, ui.NewSignal(false), nil, DialogHooks{
				ConfirmAction: func(_, _, _, _ string) bool { return true },
			}, nil)
		})
	}, 960, 2200)

	if err := tt.Click("Gỡ cài đặt"); err != nil {
		t.Fatalf("click uninstall: %v", err)
	}

	waitToast(t, tt, "Gỡ cài đặt thất bại")
	if !tt.HasText("postgres still locked") {
		t.Fatalf("expected inline error mentioning postgres still locked, texts=%q", tt.Texts())
	}
	if completed {
		t.Fatal("OnUninstallComplete must not be called when uninstall fails")
	}
	if info, ok := tt.AccessNamed("Gỡ cài đặt"); !ok || info.Disabled {
		t.Fatalf("expected uninstall button re-enabled for retry after failure; ok=%v info=%+v", ok, info)
	}
	assertCleanTester(t, tt)
}

func TestOverviewView_NilServicesNoPanicAndDisablesButtons(t *testing.T) {
	coord := newConfiguredCoordinator(t)
	svc := &uiFakeService{snap: supervisor.SystemSnapshot{
		Postgres: supervisor.ServiceStatus{ID: supervisor.ServicePostgres, State: supervisor.StateStopped, Port: 5432},
		Server:   supervisor.ServiceStatus{ID: supervisor.ServiceServer, State: supervisor.StateStopped, Port: 8080},
	}}
	coord.AttachServiceManager(svc)

	snapSig := ui.NewSignal(coord.Snapshot())
	cfgSig := ui.NewSignal(coord.Config())
	layoutSig := ui.NewSignal(coord.Layout())
	statusSig := ui.NewSignal(app.BackupStatus{})
	updateSig := ui.NewSignal(app.UpdateStatus{})
	uninstallingSig := ui.NewSignal(false)

	tt := ui.NewTester(func() {
		ui.Themed(ResolveTheme(config.ThemeLight, false)).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			OverviewView(coord, snapSig, cfgSig, layoutSig, statusSig, updateSig, uninstallingSig, nil, DialogHooks{}, func() {}, func() {})
		})
	}, 960, 900)

	// While services are attached and stopped, "Khởi động tất cả" and "Bật" are enabled.
	for _, label := range []string{"Khởi động tất cả", "Khởi động lại", "Bật"} {
		info, ok := tt.AccessNamed(label)
		if !ok || info.Disabled {
			t.Fatalf("expected %q enabled while service attached; ok=%v info=%+v", label, ok, info)
		}
	}

	// Simulate post-cleanWorkspace failure: service manager is detached (nil).
	// Clicking "Khởi động tất cả" before the queued frame sync runs must NOT panic
	// and must surface the error toast instead of crashing.
	coord.AttachServiceManager(nil)
	_ = tt.Click("Khởi động tất cả")
	waitToast(t, tt, "Thao tác thất bại")

	// After reactive sync, all service action buttons must be disabled.
	for _, label := range []string{"Khởi động tất cả", "Khởi động lại", "Dừng tất cả", "Bật", "Dừng"} {
		info, ok := tt.AccessNamed(label)
		if !ok || !info.Disabled {
			t.Fatalf("expected %q disabled when coord.Services() == nil; ok=%v info=%+v", label, ok, info)
		}
	}

	// Re-attach, let buttons re-enable, then detach again and click "Bật" before frame sync
	// to prove the per-service Start guard also never panics when coord.Services() == nil.
	coord.AttachServiceManager(svc)
	tt.Frame()
	if info, ok := tt.AccessNamed("Bật"); !ok || info.Disabled {
		t.Fatalf("expected Bật re-enabled after re-attaching svc; ok=%v info=%+v", ok, info)
	}
	coord.AttachServiceManager(nil)
	_ = tt.Click("Bật")
	waitToast(t, tt, "Thao tác thất bại")
	tt.Frame()
	if info, ok := tt.AccessNamed("Bật"); !ok || !info.Disabled {
		t.Fatalf("expected Bật disabled after frame sync; ok=%v info=%+v", ok, info)
	}

	// Re-attach services and verify uninstallingSig reactively disables all service buttons.
	coord.AttachServiceManager(svc)
	tt.Frame()
	if info, ok := tt.AccessNamed("Khởi động tất cả"); !ok || info.Disabled {
		t.Fatalf("expected Khởi động tất cả re-enabled after re-attaching svc; ok=%v info=%+v", ok, info)
	}

	uninstallingSig.Set(true)
	tt.Frame()
	for _, label := range []string{"Khởi động tất cả", "Khởi động lại", "Dừng tất cả", "Bật", "Dừng"} {
		info, ok := tt.AccessNamed(label)
		if !ok || !info.Disabled {
			t.Fatalf("expected %q disabled while uninstalling; ok=%v info=%+v", label, ok, info)
		}
	}

	assertCleanTester(t, tt)
}

type blockingStopService struct {
	uiFakeService
	enteredOnce sync.Once
	entered     chan struct{}
	release     chan struct{}
	stopErr     error
}

func (b *blockingStopService) StopAll(context.Context) error {
	b.enteredOnce.Do(func() { close(b.entered) })
	<-b.release
	return b.stopErr
}

func TestAppView_DisablesSidebarNavWhileUninstalling(t *testing.T) {
	cfg := config.Default()
	dir := writeWorkspace(t, cfg)

	coord := app.NewCoordinator(app.HostHooks{
		ExeDir:  t.TempDir(),
		GetPref: func(string) (string, bool) { return dir, true },
		SetPref: func(string, string) error { return nil },
	})
	if err := coord.OpenExistingWorkspace(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = coord.Shutdown(context.Background()) })

	blkSvc := &blockingStopService{
		entered: make(chan struct{}),
		release: make(chan struct{}),
		stopErr: errors.New("aborted for test"),
	}
	coord.AttachServiceManager(blkSvc)

	tt := ui.NewTester(func() {
		AppView(coord, DialogHooks{
			ConfirmAction: func(_, _, _, _ string) bool { return true },
		})
	}, 960, 2200)

	if err := tt.Click("Cài đặt"); err != nil {
		t.Fatalf("switch to settings: %v", err)
	}
	if err := tt.Click("Gỡ cài đặt"); err != nil {
		t.Fatalf("click uninstall: %v", err)
	}

	select {
	case <-blkSvc.entered:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for StopAll to begin")
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if info, ok := tt.AccessNamed("Tổng quan"); ok && info.Disabled {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	for _, nav := range []string{"Tổng quan", "Nhật ký", "Mạng LAN & QR", "Sao lưu", "Cài đặt"} {
		info, ok := tt.AccessNamed(nav)
		if !ok || !info.Disabled {
			close(blkSvc.release)
			t.Fatalf("expected sidebar item %q disabled while uninstalling; ok=%v info=%+v", nav, ok, info)
		}
	}
	// Clicking a disabled nav item must not leave Settings view.
	_ = tt.Click("Tổng quan")
	tt.Frame()
	if !tt.HasText("Gỡ cài đặt " + brand.Current().AppName) {
		close(blkSvc.release)
		t.Fatalf("expected to remain on Settings view while uninstalling; texts=%q", tt.Texts())
	}

	close(blkSvc.release)
	waitToast(t, tt, "Gỡ cài đặt thất bại")
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if info, ok := tt.AccessNamed("Tổng quan"); ok && !info.Disabled {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if info, ok := tt.AccessNamed("Tổng quan"); !ok || info.Disabled {
		t.Fatalf("expected sidebar item re-enabled after uninstall failure; ok=%v info=%+v", ok, info)
	}
	assertCleanTester(t, tt)
}

func TestSettingsView_DisablesControlsWhileUninstalling(t *testing.T) {
	coord := newConfiguredCoordinator(t)
	cfgSig := ui.NewSignal(coord.Config())
	layoutSig := ui.NewSignal(coord.Layout())
	backupSig := ui.NewSignal(app.BackupStatus{})
	updateSig := ui.NewSignal(app.UpdateStatus{
		InstalledServerVersion: "v1.2.0",
		LatestServerVersion:    "v1.3.0",
		ServerUpdateAvailable:  true,
	})
	uninstallingSig := ui.NewSignal(false)

	tt := ui.NewTester(func() {
		ui.Themed(ResolveTheme(config.ThemeLight, false)).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			SettingsView(coord, cfgSig, layoutSig, backupSig, updateSig, uninstallingSig, nil, DialogHooks{}, nil)
		})
	}, 960, 2200)

	uninstallingSig.Set(true)
	tt.Frame()

	for _, label := range []string{
		"Lưu cấu hình mạng",
		"Lưu & Khởi động lại dịch vụ",
		"Chuyển thư mục dữ liệu...",
		"Kiểm tra ngay",
		"Cài từ tệp (.zip / .exe)...",
		"Cập nhật ngay",
		"Mở tab Sao lưu",
		"Gỡ cài đặt",
	} {
		info, ok := tt.AccessNamed(label)
		if !ok || !info.Disabled {
			t.Fatalf("expected %q disabled while uninstalling; ok=%v info=%+v", label, ok, info)
		}
	}
	assertCleanTester(t, tt)
}
