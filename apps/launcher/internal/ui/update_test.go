package launcherui

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/brand"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/updater"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func writeTestStagedLocal(t *testing.T, updatesDir, version string) updater.StagedUpdate {
	t.Helper()
	stageDir := filepath.Join(updatesDir, "local-test")
	if err := os.MkdirAll(stageDir, 0o755); err != nil {
		t.Fatal(err)
	}
	exeBytes := []byte("stub-server-" + version)
	exePath := filepath.Join(stageDir, "open-pos.exe")
	if err := os.WriteFile(exePath, exeBytes, 0o755); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(exeBytes)
	meta := updater.StagedUpdate{
		Version:       version,
		SchemaVersion: "000028_use_uuidv7_defaults.sql",
		SHA256:        hex.EncodeToString(sum[:]),
		Source:        updater.SourceLocal,
		StagedAt:      time.Now().UTC(),
		Dir:           stageDir,
		ExePath:       exePath,
	}
	raw, err := json.Marshal(meta)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stageDir, "staged.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return meta
}

func TestFormatLauncherVersion(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"1.2.0", "Launcher v1.2.0"},
		{"v1.2.0", "Launcher v1.2.0"},
		{"  1.2.3 ", "Launcher v1.2.3"},
		{"", "Launcher dev"},
		{"0.0.1", "Launcher dev"},
		{"dev", "Launcher dev"},
		{"1.2.0-dev", "Launcher dev"},
	}
	for _, tc := range cases {
		if got := formatLauncherVersion(tc.in); got != tc.want {
			t.Errorf("formatLauncherVersion(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestHasUpdateBadge(t *testing.T) {
	if hasUpdateBadge(app.UpdateStatus{}) {
		t.Fatal("expected false for empty UpdateStatus")
	}
	if !hasUpdateBadge(app.UpdateStatus{ServerUpdateAvailable: true}) {
		t.Fatal("expected true when ServerUpdateAvailable")
	}
	if !hasUpdateBadge(app.UpdateStatus{StagedReady: true}) {
		t.Fatal("expected true when StagedReady")
	}
	if !hasUpdateBadge(app.UpdateStatus{LauncherUpdateAvailable: true}) {
		t.Fatal("expected true when LauncherUpdateAvailable")
	}
}

func TestShellShowsRealLauncherVersionAndSettingsBadge(t *testing.T) {
	cfg := config.Default()
	dir := writeWorkspace(t, cfg)
	coord := app.NewCoordinator(app.HostHooks{
		ExeDir:          t.TempDir(),
		LauncherVersion: "1.2.0",
		GetPref:         func(string) (string, bool) { return dir, true },
		SetPref:         func(string, string) error { return nil },
	})
	if err := coord.OpenExistingWorkspace(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = coord.Shutdown(context.Background()) })

	tt := ui.NewTester(func() {
		AppView(coord, DialogHooks{})
	}, 960, 640)

	if !tt.HasText("Launcher v1.2.0") {
		t.Fatalf("expected Launcher v1.2.0 in sidebar; texts=%q", tt.Texts())
	}
	if tt.HasText("Launcher v1.0") {
		t.Fatalf("hardcoded Launcher v1.0 must be removed; texts=%q", tt.Texts())
	}
	if _, ok := tt.AccessNamed("Có bản cập nhật mới"); ok {
		t.Fatalf("did not expect Settings update badge before update exists")
	}

	writeTestStagedLocal(t, coord.Layout().UpdatesDir, "v1.3.0")
	if err := coord.OpenExistingWorkspace(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if _, ok := tt.AccessNamed("Có bản cập nhật mới"); ok {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, ok := tt.AccessNamed("Có bản cập nhật mới"); !ok {
		t.Fatalf("expected Settings update badge dot when StagedReady; texts=%q", tt.Texts())
	}
	assertCleanTester(t, tt)
}

func TestOverviewUpdateBannerStates(t *testing.T) {
	coord := newConfiguredCoordinator(t)
	snapSig := ui.NewSignal(supervisor.SystemSnapshot{
		Postgres: supervisor.ServiceStatus{ID: supervisor.ServicePostgres, State: supervisor.StateStopped},
		Server:   supervisor.ServiceStatus{ID: supervisor.ServiceServer, State: supervisor.StateStopped},
	})
	cfgSig := ui.NewSignal(coord.Config())
	layoutSig := ui.NewSignal(coord.Layout())
	statusSig := ui.NewSignal(app.BackupStatus{})
	updateSig := ui.NewSignal(app.UpdateStatus{})

	var wentSettings int
	var openedURLs []string
	var confirmTitles []string
	var confirmResult bool
	coordWithOpen := app.NewCoordinator(app.HostHooks{
		ExeDir: t.TempDir(),
		OpenExternal: func(u string) error {
			openedURLs = append(openedURLs, u)
			return nil
		},
	})
	if err := coordWithOpen.OpenExistingWorkspace(context.Background(), coord.Layout().Root); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = coordWithOpen.Shutdown(context.Background()) })

	dialogs := DialogHooks{
		ConfirmAction: func(title, message, detail, action string) bool {
			confirmTitles = append(confirmTitles, title+"|"+action)
			return confirmResult
		},
	}

	tt := ui.NewTester(func() {
		ui.Themed(ResolveTheme(config.ThemeLight, false)).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			OverviewView(
				coordWithOpen,
				snapSig,
				cfgSig,
				layoutSig,
				statusSig,
				updateSig,
				ui.NewSignal(false),
				dialogs,
				func() {},
				func() { wentSettings++ },
			)
		})
	}, 960, 900)

	// (a) Idle / no update
	for _, unexpected := range []string{"Có bản cập nhật", "Đã tải sẵn", "Mở trang tải"} {
		if tt.HasText(unexpected) {
			t.Fatalf("unexpected %q in idle state; texts=%q", unexpected, tt.Texts())
		}
	}

	// (b) ServerUpdateAvailable
	updateSig.Set(app.UpdateStatus{
		InstalledServerVersion: "v1.2.0",
		LatestServerVersion:    "v1.3.0",
		ServerUpdateAvailable:  true,
	})
	tt.Frame()
	for _, want := range []string{"Có bản cập nhật", "v1.3.0", "Cập nhật ngay", "Xem chi tiết"} {
		if !tt.HasText(want) {
			t.Fatalf("state (b) missing %q; texts=%q", want, tt.Texts())
		}
	}
	if err := tt.Click("Xem chi tiết"); err != nil {
		t.Fatal(err)
	}
	if wentSettings != 1 {
		t.Fatalf("wentSettings = %d, want 1", wentSettings)
	}

	// Clicking "Cập nhật ngay" while Server is running opens ConfirmAction.
	snapSig.Set(supervisor.SystemSnapshot{
		Postgres: supervisor.ServiceStatus{ID: supervisor.ServicePostgres, State: supervisor.StateRunning, Healthy: true},
		Server:   supervisor.ServiceStatus{ID: supervisor.ServiceServer, State: supervisor.StateRunning, Healthy: true},
	})
	tt.Frame()
	confirmResult = false
	if err := tt.Click("Cập nhật ngay"); err != nil {
		t.Fatal(err)
	}
	if len(confirmTitles) != 1 || !strings.Contains(confirmTitles[0], "Cập nhật "+brand.Current().AppName+" lên v1.3.0|Cập nhật ngay") {
		t.Fatalf("confirmTitles = %v, want title with v1.3.0 and action Cập nhật ngay", confirmTitles)
	}

	// Reset snap to stopped for Start/Stop disable verification below.
	snapSig.Set(supervisor.SystemSnapshot{
		Postgres: supervisor.ServiceStatus{ID: supervisor.ServicePostgres, State: supervisor.StateStopped},
		Server:   supervisor.ServiceStatus{ID: supervisor.ServiceServer, State: supervisor.StateStopped},
	})

	// (c) StagedReady
	updateSig.Set(app.UpdateStatus{
		InstalledServerVersion: "v1.2.0",
		LatestServerVersion:    "v1.3.0",
		ServerUpdateAvailable:  true,
		StagedReady:            true,
		StagedVersion:          "v1.3.0",
	})
	tt.Frame()
	if !tt.HasText("Đã tải sẵn") {
		t.Fatalf("state (c) expected Đã tải sẵn; texts=%q", tt.Texts())
	}

	// (d) Applying: true -> shows progress message and disables Start/Stop/Restart
	updateSig.Set(app.UpdateStatus{
		Applying: true,
		Progress: updater.Progress{
			Stage:   updater.StageSafetyBackup,
			Done:    1,
			Total:   4,
			Message: "Đang sao lưu an toàn trước khi cập nhật...",
		},
	})
	tt.Frame()
	if !tt.HasText("Đang sao lưu an toàn trước khi cập nhật...") {
		t.Fatalf("state (d) missing progress message; texts=%q", tt.Texts())
	}
	for _, label := range []string{"Khởi động tất cả", "Khởi động lại", "Dừng tất cả", "Bật", "Dừng"} {
		info, ok := tt.AccessNamed(label)
		if !ok || !info.Disabled {
			t.Fatalf("state (d) expected %q disabled while Applying; ok=%v info=%+v", label, ok, info)
		}
	}

	// (e) LauncherUpdateAvailable
	updateSig.Set(app.UpdateStatus{
		LauncherUpdateAvailable: true,
		LatestLauncherVersion:   "v1.4.0",
		ReleaseURL:              "https://github.com/Mirai3103/open-pos/releases/tag/v1.4.0",
	})
	tt.Frame()
	if !tt.HasText("Mở trang tải") {
		t.Fatalf("state (e) missing Mở trang tải; texts=%q", tt.Texts())
	}
	if err := tt.Click("Mở trang tải"); err != nil {
		t.Fatal(err)
	}
	if len(openedURLs) != 1 || openedURLs[0] != "https://github.com/Mirai3103/open-pos/releases/tag/v1.4.0" {
		t.Fatalf("openedURLs = %v", openedURLs)
	}

	// Transition back to idle hides the banner cleanly.
	updateSig.Set(app.UpdateStatus{})
	tt.Frame()
	if tt.HasText("Mở trang tải") || tt.HasText("Có bản cập nhật") || tt.HasText("Đã tải sẵn") {
		t.Fatalf("expected banner hidden after returning to idle; texts=%q", tt.Texts())
	}

	assertCleanTester(t, tt)
}

func TestSettingsUpdateCardAndSwitches(t *testing.T) {
	var openedURLs []string
	coord := app.NewCoordinator(app.HostHooks{
		ExeDir: t.TempDir(),
		OpenExternal: func(u string) error {
			openedURLs = append(openedURLs, u)
			return nil
		},
	})
	cfg := config.Default()
	cfg.Update = config.UpdateConfig{
		AutoCheck: true,
		AutoApply: false,
	}
	dir := writeWorkspace(t, cfg)
	if err := coord.OpenExistingWorkspace(context.Background(), dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = coord.Shutdown(context.Background()) })

	configPath := coord.Layout().ConfigFile
	cfgSig := ui.NewSignal(coord.Config())
	layoutSig := ui.NewSignal(coord.Layout())
	longNotes := "Sửa lỗi in hóa đơn và cải thiện tốc độ đồng bộ KDS. " + strings.Repeat("Chi tiết cải tiến hiệu năng ổn định. ", 15)
	updateSig := ui.NewSignal(app.UpdateStatus{
		InstalledServerVersion:   "v1.2.0",
		InstalledServerSchema:    "000028",
		InstalledLauncherVersion: "v1.2.0",
		LatestServerVersion:      "v1.3.0",
		LatestLauncherVersion:    "v1.4.0",
		ReleaseNotes:             longNotes,
		ReleaseURL:               "https://github.com/Mirai3103/open-pos/releases/tag/v1.3.0",
		ServerUpdateAvailable:    true,
		LauncherUpdateAvailable:  true,
		LastCheckedAt:            time.Now().Add(-5 * time.Minute),
	})

	badPkg := filepath.Join(t.TempDir(), "broken.zip")
	if err := os.WriteFile(badPkg, []byte("not-a-zip"), 0o644); err != nil {
		t.Fatal(err)
	}

	tt := ui.NewTester(func() {
		backupSig := ui.NewSignal(coord.BackupStatus())
		ui.Themed(ResolveTheme(config.ThemeLight, false)).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			SettingsView(coord, cfgSig, layoutSig, backupSig, updateSig, ui.NewSignal(false), DialogHooks{
				PickFile: func(string, []string) string { return badPkg },
			}, func() {})
		})
	}, 960, 1650)

	for _, want := range []string{
		"Cập nhật " + brand.Current().AppName,
		"Kiểm tra ngay",
		"Cài từ tệp (.zip / .exe)...",
		"Cập nhật ngay",
		"v1.2.0",
		"000028",
		"Sửa lỗi in hóa đơn",
		"Xem đầy đủ trên GitHub",
		"Mở trang tải",
		"Tự động kiểm tra bản cập nhật mới",
		"Tự tải sẵn & cài đặt khi khởi động Launcher",
		"Chạy ở chế độ Windows Service",
		"Chặng L3",
	} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q on Settings update card; texts=%q", want, tt.Texts())
		}
	}

	if err := tt.Click("Xem đầy đủ trên GitHub"); err != nil {
		t.Fatal(err)
	}
	if len(openedURLs) != 1 || openedURLs[0] != "https://github.com/Mirai3103/open-pos/releases/tag/v1.3.0" {
		t.Fatalf("openedURLs = %v", openedURLs)
	}

	// Old L3 auto-update preview row must be gone.
	if tt.HasText("Tự động kiểm tra & cập nhật " + brand.Current().AppName) {
		t.Fatalf("old L3 auto-update preview row must be removed; texts=%q", tt.Texts())
	}

	// AutoCheck & AutoApply switches must be enabled; Windows Service must remain disabled.
	swCheck, ok := tt.AccessByRole(ui.RoleSwitch, "Tự động kiểm tra bản cập nhật mới")
	if !ok || swCheck.Disabled || !swCheck.Checked {
		t.Fatalf("auto_check switch = %+v (ok=%v), want enabled+checked", swCheck, ok)
	}
	swApply, ok := tt.AccessByRole(ui.RoleSwitch, "Tự tải sẵn & cài đặt khi khởi động Launcher")
	if !ok || swApply.Disabled || swApply.Checked {
		t.Fatalf("auto_apply switch = %+v (ok=%v), want enabled+unchecked", swApply, ok)
	}
	swWinSvc, ok := tt.AccessByRole(ui.RoleSwitch, "Chạy ở chế độ Windows Service")
	if !ok || !swWinSvc.Disabled {
		t.Fatalf("windows service switch = %+v (ok=%v), want disabled", swWinSvc, ok)
	}

	// Toggling auto_check & auto_apply persists immediately to launcher.json.
	if err := tt.Click("Tự động kiểm tra bản cập nhật mới"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Tự tải sẵn & cài đặt khi khởi động Launcher"); err != nil {
		t.Fatal(err)
	}
	got := waitConfig(t, configPath, func(c config.Config) bool {
		return !c.Update.AutoCheck && c.Update.AutoApply
	})
	if got.Update.AutoCheck || !got.Update.AutoApply {
		t.Fatalf("expected Update={AutoCheck:false AutoApply:true}, got %+v", got.Update)
	}

	// Staging progress state displays percentage.
	updateSig.Set(app.UpdateStatus{
		InstalledServerVersion:   "v1.2.0",
		InstalledLauncherVersion: "v1.2.0",
		Staging:                  true,
		Progress: updater.Progress{
			Stage:   updater.StageDownload,
			Done:    45,
			Total:   100,
			Message: "Đang tải gói cập nhật...",
		},
	})
	tt.Frame()
	if !tt.HasText("Đang tải 45%") {
		t.Fatalf("expected 45%% download status; texts=%q", tt.Texts())
	}

	// Applying disables action buttons.
	updateSig.Set(app.UpdateStatus{
		InstalledServerVersion:   "v1.2.0",
		InstalledLauncherVersion: "v1.2.0",
		Applying:                 true,
		Progress:                 updater.Progress{Stage: updater.StageSafetyBackup, Message: "Đang sao lưu an toàn..."},
	})
	tt.Frame()
	for _, label := range []string{"Kiểm tra ngay", "Cài từ tệp (.zip / .exe)...", "Cập nhật ngay"} {
		info, ok := tt.AccessNamed(label)
		if !ok || !info.Disabled {
			t.Fatalf("expected %q disabled while Applying; ok=%v info=%+v", label, ok, info)
		}
	}

	// Error state shows last check error cleanly with accurate headline (even when LastCheckedAt is non-zero).
	updateSig.Set(app.UpdateStatus{
		InstalledServerVersion:   "v1.2.0",
		InstalledLauncherVersion: "v1.2.0",
		LastCheckedAt:            time.Now(),
		LastCheckError:           "network timeout",
	})
	tt.Frame()
	if !tt.HasText("Không kiểm tra được bản cập nhật") || tt.HasText("Đang dùng bản mới nhất") {
		t.Fatalf("expected check-error headline instead of up-to-date; texts=%q", tt.Texts())
	}
	if !tt.HasText("Lỗi kiểm tra gần nhất: network timeout") {
		t.Fatalf("expected check error message; texts=%q", tt.Texts())
	}

	// Apply error state shows apply-failed headline cleanly even when LastCheckedAt is non-zero.
	updateSig.Set(app.UpdateStatus{
		InstalledServerVersion:   "v1.2.0",
		InstalledLauncherVersion: "v1.2.0",
		LastCheckedAt:            time.Now(),
		LastApplyError:           "rollback completed",
	})
	tt.Frame()
	if !tt.HasText("Cập nhật gần nhất thất bại") || tt.HasText("Đang dùng bản mới nhất") {
		t.Fatalf("expected apply-error headline instead of up-to-date; texts=%q", tt.Texts())
	}
	if !tt.HasText("Lỗi cập nhật gần nhất: rollback completed") {
		t.Fatalf("expected apply error message; texts=%q", tt.Texts())
	}

	// Idle state + clicking invalid local update shows error toast before stopping anything.
	updateSig.Set(app.UpdateStatus{
		InstalledServerVersion:   "v1.2.0",
		InstalledLauncherVersion: "v1.2.0",
		LastCheckedAt:            time.Now(),
	})
	tt.Frame()
	if !tt.HasText("Đang dùng bản mới nhất") {
		t.Fatalf("expected Đang dùng bản mới nhất; texts=%q", tt.Texts())
	}
	if err := tt.Click("Cài từ tệp (.zip / .exe)..."); err != nil {
		t.Fatal(err)
	}
	waitToast(t, tt, "Gói cập nhật không hợp lệ")

	assertCleanTester(t, tt)
}

func TestControlPanelShell_ApplyingLocksNavigation(t *testing.T) {
	coord := newConfiguredCoordinator(t)
	staged := writeTestStagedLocal(t, coord.Layout().UpdatesDir, "v1.3.0")
	svc := &blockingRestoreService{
		uiFakeService: uiFakeService{snap: supervisor.SystemSnapshot{
			Postgres: supervisor.ServiceStatus{ID: supervisor.ServicePostgres, State: supervisor.StateStopped},
			Server:   supervisor.ServiceStatus{ID: supervisor.ServiceServer, State: supervisor.StateStopped},
		}},
		started: make(chan struct{}, 1),
		unblock: make(chan struct{}),
	}
	coord.AttachServiceManager(svc)

	tt := ui.NewTester(func() { AppView(coord, DialogHooks{}) }, 960, 640)
	if !tt.HasText("TỔNG QUAN DỊCH VỤ") {
		t.Fatalf("expected Overview tab initially; texts=%q", tt.Texts())
	}

	applyDone := make(chan error, 1)
	go func() {
		_, err := coord.ApplyStagedUpdate(context.Background(), staged)
		applyDone <- err
	}()

	select {
	case <-svc.started:
	case <-time.After(3 * time.Second):
		close(svc.unblock)
		t.Fatal("ApplyStagedUpdate did not reach EnsurePostgres")
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if info, ok := tt.AccessNamed("Cài đặt"); ok && info.Disabled {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Overview stays visible and nav items are disabled while Applying.
	if !tt.HasText("TỔNG QUAN DỊCH VỤ") {
		close(svc.unblock)
		<-applyDone
		t.Fatalf("expected Overview to remain visible while applying; texts=%q", tt.Texts())
	}
	for _, navLabel := range []string{"Tổng quan", "Nhật ký", "Mạng LAN & QR", "Sao lưu", "Cài đặt"} {
		info, ok := tt.AccessNamed(navLabel)
		if !ok || !info.Disabled {
			close(svc.unblock)
			<-applyDone
			t.Fatalf("expected nav %q disabled while Applying; ok=%v info=%+v", navLabel, ok, info)
		}
	}
	_ = tt.Click("Cài đặt")
	tt.Frame()
	if tt.HasText("Cài đặt Launcher") || !tt.HasText("TỔNG QUAN DỊCH VỤ") {
		close(svc.unblock)
		<-applyDone
		t.Fatalf("sidebar navigation should stay locked while Applying; texts=%q", tt.Texts())
	}

	close(svc.unblock)
	<-applyDone
	tt.Frame()
	assertCleanTester(t, tt)
}

func TestOverviewUpdateBanner_ConfirmUsesStagedVersionWhenDifferentFromLatest(t *testing.T) {
	coord := newConfiguredCoordinator(t)
	snapSig := ui.NewSignal(supervisor.SystemSnapshot{
		Postgres: supervisor.ServiceStatus{ID: supervisor.ServicePostgres, State: supervisor.StateRunning, Healthy: true},
		Server:   supervisor.ServiceStatus{ID: supervisor.ServiceServer, State: supervisor.StateRunning, Healthy: true},
	})
	cfgSig := ui.NewSignal(coord.Config())
	layoutSig := ui.NewSignal(coord.Layout())
	statusSig := ui.NewSignal(app.BackupStatus{})
	updateSig := ui.NewSignal(app.UpdateStatus{
		InstalledServerVersion: "v1.2.0",
		LatestServerVersion:    "v1.2.0",
		ServerUpdateAvailable:  false,
		StagedReady:            true,
		StagedVersion:          "v1.2.1",
	})

	var confirmTitles []string
	var confirmMessages []string
	dialogs := DialogHooks{
		ConfirmAction: func(title, message, detail, action string) bool {
			confirmTitles = append(confirmTitles, title)
			confirmMessages = append(confirmMessages, message)
			return false
		},
	}

	tt := ui.NewTester(func() {
		ui.Themed(ResolveTheme(config.ThemeLight, false)).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			OverviewView(coord, snapSig, cfgSig, layoutSig, statusSig, updateSig, ui.NewSignal(false), dialogs, func() {}, func() {})
		})
	}, 960, 900)

	appName := brand.Current().AppName
	if !tt.HasText("Đã tải sẵn " + appName + " v1.2.1") {
		t.Fatalf("expected staged banner for v1.2.1; texts=%q", tt.Texts())
	}
	if err := tt.Click("Cập nhật ngay"); err != nil {
		t.Fatal(err)
	}
	wantTitle := "Cập nhật " + appName + " lên v1.2.1"
	if len(confirmTitles) != 1 || confirmTitles[0] != wantTitle {
		t.Fatalf("confirmTitles = %v, want [%s]", confirmTitles, wantTitle)
	}
	wantMsg := "Cập nhật " + appName + " lên v1.2.1?"
	if len(confirmMessages) != 1 || confirmMessages[0] != wantMsg {
		t.Fatalf("confirmMessages = %v, want [%s]", confirmMessages, wantMsg)
	}
	assertCleanTester(t, tt)
}

