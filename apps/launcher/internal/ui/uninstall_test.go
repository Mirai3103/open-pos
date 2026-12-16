package launcherui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/backup"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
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
			SettingsView(coord, cfgSig, layoutSig, backupSig, updateSig, DialogHooks{
				ConfirmAction: func(title, _, detail, _ string) bool {
					confirmCalled = true
					confirmTitle = title
					confirmDetail = detail
					return true
				},
			}, nil)
		})
	}, 960, 2200)

	if !tt.HasText("Gỡ cài đặt Open POS") {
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
			SettingsView(coord, cfgSig, layoutSig, backupSig, updateSig, DialogHooks{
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
	if info, ok := tt.AccessNamed("Xóa toàn bộ & Gỡ cài đặt"); !ok || !info.Disabled {
		t.Fatalf("expected delete-all button disabled before typing confirmation; ok=%v info=%+v", ok, info)
	}
	_ = tt.Click("Xóa toàn bộ & Gỡ cài đặt")
	if confirmCalls != 0 {
		t.Fatal("button must remain disabled until XOA confirmation is entered")
	}

	// Focus input and type "xóa"; unchecking then re-checking must clear confirmation text.
	if err := tt.Click("Xác nhận xóa dữ liệu"); err != nil {
		t.Fatalf("focus confirmation input: %v", err)
	}
	tt.Type("xóa")
	tt.Frame()
	if info, ok := tt.AccessNamed("Xóa toàn bộ & Gỡ cài đặt"); !ok || info.Disabled {
		t.Fatalf("expected delete-all button enabled after typing xóa; ok=%v info=%+v", ok, info)
	}

	// Toggle checkbox off and back on: confirmation text must be cleared so button disables again.
	if err := tt.Click(checkboxLabel); err != nil {
		t.Fatalf("uncheck delete-all checkbox: %v", err)
	}
	if err := tt.Click(checkboxLabel); err != nil {
		t.Fatalf("re-check delete-all checkbox: %v", err)
	}
	if info, ok := tt.AccessNamed("Xóa toàn bộ & Gỡ cài đặt"); !ok || !info.Disabled {
		t.Fatalf("expected delete-all button disabled again after unchecking/re-checking; ok=%v info=%+v", ok, info)
	}

	if err := tt.Click("Xác nhận xóa dữ liệu"); err != nil {
		t.Fatalf("re-focus confirmation input: %v", err)
	}
	tt.Type("xóa")
	tt.Frame()

	if err := tt.Click("Xóa toàn bộ & Gỡ cài đặt"); err != nil {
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

	tt := ui.NewTester(func() {
		cfgSig := ui.NewSignal(coord.Config())
		layoutSig := ui.NewSignal(coord.Layout())
		backupSig := ui.NewSignal(coord.BackupStatus())
		updateSig := ui.NewSignal(coord.UpdateStatus())
		ui.Themed(ResolveTheme(config.ThemeLight, false)).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			SettingsView(coord, cfgSig, layoutSig, backupSig, updateSig, DialogHooks{
				ConfirmAction: func(_, _, _, _ string) bool { return false },
			}, nil)
		})
	}, 960, 2200)

	if err := tt.Click("Gỡ cài đặt"); err != nil {
		t.Fatalf("click uninstall: %v", err)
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
			SettingsView(coord, cfgSig, layoutSig, backupSig, updateSig, DialogHooks{}, nil)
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
			SettingsView(coord, cfgSig, layoutSig, backupSig, updateSig, DialogHooks{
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
