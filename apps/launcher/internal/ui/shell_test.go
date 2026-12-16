package launcherui

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/backup"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/brand"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func writeWorkspace(t *testing.T, cfg config.Config) string {
	t.Helper()
	dir := t.TempDir()
	l := workspace.NewLayout(dir)
	_ = l.EnsureDirs()
	_ = os.MkdirAll(l.PGDataDir, 0o755)
	_ = os.WriteFile(filepath.Join(l.PGDataDir, "PG_VERSION"), []byte("18\n"), 0o644)
	if err := config.Save(l.ConfigFile, cfg); err != nil {
		t.Fatal(err)
	}
	if err := config.WriteServerEnv(l.ServerEnvFile, cfg, l.MediaDir, "testsecretpassword12345678901234"); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(l.PostgresBinDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(l.ServerDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"pg_ctl.exe", "initdb.exe", "postgres.exe", "pg_isready.exe", "createdb.exe"} {
		if err := os.WriteFile(filepath.Join(l.PostgresBinDir, name), []byte("stub"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(l.ServerExe, []byte("stub"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func newConfiguredCoordinator(t *testing.T) *app.Coordinator {
	return newConfiguredCoordinatorWith(t, nil)
}

func newConfiguredCoordinatorWith(t *testing.T, mutate func(*config.Config)) *app.Coordinator {
	t.Helper()
	cfg := config.Default()
	cfg.Server.LANIP = "192.168.1.50"
	if mutate != nil {
		mutate(&cfg)
	}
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
	return coord
}

func waitConfig(t *testing.T, path string, pred func(config.Config) bool) config.Config {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	var lastErr error
	var last config.Config
	for {
		cfg, err := config.Load(path)
		if err == nil && pred(cfg) {
			return cfg
		}
		lastErr, last = err, cfg
		if time.Now().After(deadline) {
			t.Fatalf("config %s did not reach expected state; err=%v cfg=%+v", path, lastErr, last)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func waitToast(t *testing.T, tt *ui.Tester, text string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if tt.HasText(text) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("toast %q not shown; texts=%q", text, tt.Texts())
}

func TestControlPanelShell_NavigatesAllTabsCleanly(t *testing.T) {
	coord := newConfiguredCoordinator(t)
	tt := ui.NewTester(func() {
		AppView(coord, DialogHooks{})
	}, 960, 640)

	// Overview tab default
	if !tt.HasText("PostgreSQL 18") || !tt.HasText(brand.Current().AppName+" Server") {
		t.Fatalf("expected service cards on Overview, texts=%q", tt.Texts())
	}

	// Logs tab
	if err := tt.Click("Nhật ký"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Nhật ký hệ thống") {
		t.Errorf("expected Logs view, texts=%q", tt.Texts())
	}

	// LAN & QR tab
	if err := tt.Click("Mạng LAN & QR"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("http://192.168.1.50:8080") {
		t.Errorf("expected LAN URL on LAN tab, texts=%q", tt.Texts())
	}

	// Settings tab (checks backup link and live Windows Service Mode controls)
	if err := tt.Click("Cài đặt"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Mở tab Sao lưu") || !tt.HasText("Chạy ở chế độ Windows Service") {
		t.Errorf("expected backup link and Windows Service Mode controls on Settings, texts=%q", tt.Texts())
	}

	// Backup tab
	if err := tt.Click("Sao lưu"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("SAO LƯU & KHÔI PHỤC") {
		t.Errorf("expected Backup view, texts=%q", tt.Texts())
	}
	assertCleanTester(t, tt)
}

func TestSettings_WorkspaceSwitchResyncsAndPreservesNewConfig(t *testing.T) {
	coord := newConfiguredCoordinator(t)
	cfgB := config.Default()
	cfgB.Server.Port = 9091
	cfgB.Server.LANIP = "192.168.1.77"
	cfgB.Server.LANEnabled = false
	cfgB.Postgres.Port = 5544
	dirB := writeWorkspace(t, cfgB)
	configPathB := workspace.NewLayout(dirB).ConfigFile

	tt := ui.NewTester(func() {
		AppView(coord, DialogHooks{})
	}, 960, 1500)
	if err := tt.Click("Cài đặt"); err != nil {
		t.Fatal(err)
	}
	if err := coord.SwitchDataDir(context.Background(), dirB); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()

	if err := tt.Click("Lưu cấu hình mạng"); err != nil {
		t.Fatal(err)
	}
	waitToast(t, tt, "Đã lưu cài đặt")
	got, err := config.Load(configPathB)
	if err != nil {
		t.Fatal(err)
	}
	if got.Server.Port != 9091 || got.Postgres.Port != 5544 || got.Server.LANIP != "192.168.1.77" || got.Server.LANEnabled {
		t.Fatalf("saving network after workspace switch overwrote new config: %+v", got)
	}

	if err := tt.Click("Tự khởi động lại " + brand.Current().AppName + " Server khi gặp sự cố"); err != nil {
		t.Fatal(err)
	}
	got = waitConfig(t, configPathB, func(c config.Config) bool { return !c.Behavior.AutoRestartOnCrash })
	if got.Server.Port != 9091 || got.Postgres.Port != 5544 || got.Server.LANIP != "192.168.1.77" || got.Server.LANEnabled {
		t.Fatalf("behavior auto-save overwrote network config: %+v", got)
	}
	tt.Frame()
	assertCleanTester(t, tt)
}

func TestSettings_BehaviorAndThemeSaveOnlyBehaviorAndTheme(t *testing.T) {
	coord := newConfiguredCoordinatorWith(t, func(c *config.Config) {
		c.Server.LANIP = ""
		c.Server.LANEnabled = false
		c.UI.Theme = config.ThemeSystem
		c.Behavior.AutoRestartOnCrash = true
	})
	configPath := coord.Layout().ConfigFile

	tt := ui.NewTester(func() {
		AppView(coord, DialogHooks{})
	}, 960, 1500)
	if err := tt.Click("Cài đặt"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Tự khởi động lại " + brand.Current().AppName + " Server khi gặp sự cố"); err != nil {
		t.Fatal(err)
	}
	got := waitConfig(t, configPath, func(c config.Config) bool { return !c.Behavior.AutoRestartOnCrash })
	if got.Server.LANIP != "" {
		t.Fatalf("behavior save auto-filled LANIP: %q", got.Server.LANIP)
	}
	if got.Server.Port != 8080 || got.Postgres.Port != 5432 || got.Server.LANEnabled {
		t.Fatalf("behavior save changed network fields: %+v", got)
	}

	if err := tt.Click("Sáng"); err != nil {
		t.Fatal(err)
	}
	got = waitConfig(t, configPath, func(c config.Config) bool { return c.UI.Theme == config.ThemeLight })
	if got.Server.LANIP != "" || got.Server.Port != 8080 || got.Postgres.Port != 5432 || got.Server.LANEnabled {
		t.Fatalf("theme save changed network fields: %+v", got)
	}
	tt.Frame()
	assertCleanTester(t, tt)
}

func TestWizardView_SeedsPendingDirAfterSwitchDataDir(t *testing.T) {
	coord := newConfiguredCoordinator(t)
	newDir := filepath.Join(t.TempDir(), "PendingPOS")
	if err := coord.SwitchDataDir(context.Background(), newDir); err != nil {
		t.Fatal(err)
	}
	if coord.Mode() != app.ModeWizard {
		t.Fatalf("mode = %q, want wizard", coord.Mode())
	}

	tt := ui.NewTester(func() {
		AppView(coord, DialogHooks{})
	}, 960, 640)
	if !tt.HasText("Thiết lập " + brand.Current().LauncherName) {
		t.Fatalf("expected wizard, texts=%q", tt.Texts())
	}
	if !tt.HasText("Không nên lưu dữ liệu quán trong Program Files, Windows, Downloads hoặc Temp.") {
		t.Fatalf("wizard did not seed pending data dir %q; texts=%q", newDir, tt.Texts())
	}
	if err := tt.Click("Tiếp tục"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Thành phần cài đặt (Hybrid)") {
		t.Fatalf("expected wizard step 2 after Continue, texts=%q", tt.Texts())
	}
	assertCleanTester(t, tt)
}

func TestSettings_SaveNetworkShowsBusyPortError(t *testing.T) {
	coord := newConfiguredCoordinator(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	busyPort := ln.Addr().(*net.TCPAddr).Port
	if busyPort == 8080 || busyPort == 5432 {
		t.Skipf("random busy port collided with defaults: %d", busyPort)
	}

	tt := ui.NewTester(func() {
		AppView(coord, DialogHooks{})
	}, 960, 1500)
	if err := tt.Click("Cài đặt"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Cổng " + brand.Current().AppName); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type(strconv.Itoa(busyPort))
	if err := tt.Click("Lưu cấu hình mạng"); err != nil {
		t.Fatal(err)
	}
	want := "Cổng " + brand.Current().AppName + " " + strconv.Itoa(busyPort) + " đang được ứng dụng khác sử dụng."
	if !tt.HasText(want) {
		t.Fatalf("expected busy port inline error %q, texts=%q", want, tt.Texts())
	}
	assertCleanTester(t, tt)
}

type uiFakeService struct {
	snap supervisor.SystemSnapshot
}

func (f *uiFakeService) StartAll(context.Context) error                      { return nil }
func (f *uiFakeService) StopAll(context.Context) error                       { return nil }
func (f *uiFakeService) Start(context.Context, supervisor.ServiceID) error   { return nil }
func (f *uiFakeService) Stop(context.Context, supervisor.ServiceID) error    { return nil }
func (f *uiFakeService) Restart(context.Context, supervisor.ServiceID) error { return nil }
func (f *uiFakeService) Snapshot() supervisor.SystemSnapshot                 { return f.snap }
func (f *uiFakeService) Subscribe(func(supervisor.SystemSnapshot)) func()    { return func() {} }
func (f *uiFakeService) Logs(supervisor.ServiceID) supervisor.LogReader {
	return supervisor.NewLogBuffer(10, nil)
}
func (f *uiFakeService) UpdateConfig(config.Config) {}
func (f *uiFakeService) Close() error               { return nil }

func TestSettings_SwitchDataDirConfirmCancelLeavesDirectory(t *testing.T) {
	coord := newConfiguredCoordinator(t)
	coord.AttachServiceManager(&uiFakeService{snap: supervisor.SystemSnapshot{
		Server:   supervisor.ServiceStatus{ID: supervisor.ServiceServer, State: supervisor.StateRunning},
		Postgres: supervisor.ServiceStatus{ID: supervisor.ServicePostgres, State: supervisor.StateRunning},
	}})
	oldRoot := coord.Layout().Root
	target := filepath.Join(t.TempDir(), "NewPOSData")
	confirmCalls := 0
	dialogs := DialogHooks{
		PickDir: func(string) string { return target },
		Confirm: func(string, string, string) bool {
			confirmCalls++
			return false
		},
	}
	tt := ui.NewTester(func() {
		AppView(coord, dialogs)
	}, 960, 1500)
	if err := tt.Click("Cài đặt"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Chuyển thư mục dữ liệu..."); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if confirmCalls != 1 {
		t.Fatalf("confirm calls = %d, want 1", confirmCalls)
	}
	if coord.Layout().Root != oldRoot {
		t.Fatalf("directory changed despite cancelled confirmation: %q -> %q", oldRoot, coord.Layout().Root)
	}
	assertCleanTester(t, tt)
}

func TestOverviewDashboard_GridSectionsAndRecentLogNavigation(t *testing.T) {
	coord := newConfiguredCoordinator(t)
	tt := ui.NewTester(func() {
		AppView(coord, DialogHooks{})
	}, 960, 640)

	for _, want := range []string{
		"TỔNG QUAN DỊCH VỤ",
		"○ ĐÃ DỪNG (0/2)",
		"PostgreSQL 18",
		brand.Current().AppName + " Server",
		"TRUY CẬP NHANH",
		"SỰ KIỆN GẦN NHẤT",
		"HỆ THỐNG",
		"LAN IP",
		"192.168.1.50",
		"[--:--] Chưa có dịch vụ nào chạy.",
	} {
		if !tt.HasText(want) {
			t.Fatalf("expected dashboard text %q, texts=%q", want, tt.Texts())
		}
	}

	if err := tt.Click("Xem log >"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Nhật ký hệ thống") {
		t.Fatalf("expected Logs view after clicking Xem log >, texts=%q", tt.Texts())
	}
	assertCleanTester(t, tt)
}

func TestControlPanelShell_HasBackupTabAndFooter(t *testing.T) {
	coord := newConfiguredCoordinator(t)
	tt := ui.NewTester(func() { AppView(coord, DialogHooks{}) }, 960, 640)
	if !tt.HasText("SAO LƯU") {
		t.Fatalf("footer row missing; texts=%q", tt.Texts())
	}
	if err := tt.Click("Sao lưu"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("SAO LƯU & KHÔI PHỤC") {
		t.Fatalf("backup tab not shown; texts=%q", tt.Texts())
	}
	assertCleanTester(t, tt)
}

func TestBackupTab_RendersStatusAndSettings(t *testing.T) {
	coord := newConfiguredCoordinator(t)
	tt := ui.NewTester(func() { AppView(coord, DialogHooks{}) }, 960, 640)
	if err := tt.Click("Sao lưu"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"SAO LƯU & KHÔI PHỤC", "LẦN GẦN NHẤT", "LẦN TIẾP THEO", "ĐÍCH PHỤ", "Cài đặt sao lưu", "Các bản sao lưu"} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q; texts=%q", want, tt.Texts())
		}
	}
	// The stub workspace has no pg_dump.exe, so the missing-tools card is shown.
	if !tt.HasText("Chưa thể sao lưu") {
		t.Fatalf("expected missing-tools card; texts=%q", tt.Texts())
	}
	assertCleanTester(t, tt)
}

func TestBackupTab_SavesSettings(t *testing.T) {
	coord := newConfiguredCoordinator(t)
	tt := ui.NewTester(func() { AppView(coord, DialogHooks{}) }, 960, 1500)
	if err := tt.Click("Sao lưu"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Sao lưu trước khi Dừng tất cả"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Lưu cài đặt sao lưu"); err != nil {
		t.Fatal(err)
	}
	waitToast(t, tt, "Đã lưu cài đặt sao lưu")
	if coord.Config().Backup.BackupBeforeStop {
		t.Fatal("backup_before_stop should be false after toggle + save")
	}
	assertCleanTester(t, tt)
}

func TestSettings_L2PreviewReplacedByLink(t *testing.T) {
	coord := newConfiguredCoordinator(t)
	tt := ui.NewTester(func() { AppView(coord, DialogHooks{}) }, 960, 1500)
	if err := tt.Click("Cài đặt"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("Chặng L2") {
		t.Fatal("L2 preview badge must be gone")
	}
	if err := tt.Click("Mở tab Sao lưu"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("SAO LƯU & KHÔI PHỤC") {
		t.Fatal("link must open the backup tab")
	}
	assertCleanTester(t, tt)
}

type blockingRestoreService struct {
	uiFakeService
	mu         sync.Mutex
	startCalls int
	started    chan struct{}
	unblock    chan struct{}
}

func (s *blockingRestoreService) Start(ctx context.Context, id supervisor.ServiceID) error {
	s.mu.Lock()
	s.startCalls++
	s.mu.Unlock()
	select {
	case s.started <- struct{}{}:
	default:
	}
	select {
	case <-s.unblock:
		return errors.New("aborted in test")
	case <-ctx.Done():
		return ctx.Err()
	}
}

func TestControlPanelShell_RestoreLocksNavigation(t *testing.T) {
	coord := newConfiguredCoordinator(t)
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
	// Start on Overview tab.
	if !tt.HasText("TỔNG QUAN DỊCH VỤ") {
		t.Fatalf("expected Overview tab initially; texts=%q", tt.Texts())
	}

	restoreDone := make(chan error, 1)
	go func() {
		_, err := coord.RestoreBackup(context.Background(), filepath.Join(t.TempDir(), "missing.opbak"), false)
		restoreDone <- err
	}()

	select {
	case <-svc.started:
	case <-time.After(3 * time.Second):
		close(svc.unblock)
		t.Fatal("restore did not reach EnsurePostgres")
	}

	// Wait for UI to auto-switch to Backup restore screen and lock sidebar.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if tt.HasText("Đang khôi phục dữ liệu") && tt.HasText("Đang khôi phục") {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !tt.HasText("Đang khôi phục dữ liệu") {
		close(svc.unblock)
		<-restoreDone
		t.Fatalf("expected restore screen while restoring; texts=%q", tt.Texts())
	}

	// Attempting to switch tabs via sidebar while restoring must stay locked on Backup.
	if info, ok := tt.AccessNamed("Tổng quan"); !ok || !info.Disabled {
		close(svc.unblock)
		<-restoreDone
		t.Fatalf("expected Tổng quan nav item disabled during restore: ok=%v info=%+v", ok, info)
	}
	_ = tt.Click("Tổng quan")
	tt.Frame()
	if tt.HasText("TỔNG QUAN DỊCH VỤ") || !tt.HasText("Đang khôi phục dữ liệu") {
		close(svc.unblock)
		<-restoreDone
		t.Fatalf("sidebar navigation should be locked during restore; texts=%q", tt.Texts())
	}

	close(svc.unblock)
	<-restoreDone
	tt.Frame()
	assertCleanTester(t, tt)
}

type stopTrackingService struct {
	uiFakeService
	mu           sync.Mutex
	stopAllCalls int
}

func (s *stopTrackingService) StopAll(context.Context) error {
	s.mu.Lock()
	s.stopAllCalls++
	s.mu.Unlock()
	return nil
}

func TestOverview_StopAllUsesStopAllServicesAndRestoreDisables(t *testing.T) {
	coord := newConfiguredCoordinator(t)
	svc := &stopTrackingService{
		uiFakeService: uiFakeService{snap: supervisor.SystemSnapshot{
			Postgres: supervisor.ServiceStatus{ID: supervisor.ServicePostgres, State: supervisor.StateRunning, Healthy: true},
			Server:   supervisor.ServiceStatus{ID: supervisor.ServiceServer, State: supervisor.StateRunning, Healthy: true},
		}},
	}
	coord.AttachServiceManager(svc)

	// 1. Clicking "Dừng tất cả" in AppView calls coord.StopAllServices (runs pre-stop backup, shows warning toast on missing tools, still calls StopAll).
	tt := ui.NewTester(func() { AppView(coord, DialogHooks{}) }, 960, 640)
	if err := tt.Click("Dừng tất cả"); err != nil {
		t.Fatal(err)
	}
	waitToast(t, tt, "Sao lưu trước khi dừng thất bại")
	waitToast(t, tt, "Đã dừng dịch vụ")
	svc.mu.Lock()
	calls := svc.stopAllCalls
	svc.mu.Unlock()
	if calls != 1 {
		t.Fatalf("StopAll calls = %d, want 1", calls)
	}
	assertCleanTester(t, tt)

	// 2. Direct OverviewView check: pre-stop banner and restore-state button disabling.
	statusSig := ui.NewSignal(app.BackupStatus{
		Job:      backup.KindPreStop,
		Progress: backup.Progress{Message: "Đang sao lưu trước khi dừng…"},
	})
	updateSig := ui.NewSignal(app.UpdateStatus{})
	snapSig := ui.NewSignal(svc.snap)
	cfgSig := ui.NewSignal(coord.Config())
	layoutSig := ui.NewSignal(coord.Layout())
	ttOv := ui.NewTester(func() {
		ui.Themed(ResolveTheme(config.ThemeLight, false)).Children(func() {
			OverviewView(coord, snapSig, cfgSig, layoutSig, statusSig, updateSig, ui.NewSignal(false), nil, DialogHooks{}, func() {}, func() {})
		})
	}, 960, 640)

	if !ttOv.HasText("Đang sao lưu trước khi dừng…") || !ttOv.HasText("Bỏ qua & Dừng ngay") {
		t.Fatalf("expected pre-stop banner; texts=%q", ttOv.Texts())
	}

	statusSig.Set(app.BackupStatus{Restoring: true})
	ttOv.Frame()
	for _, label := range []string{"Dừng tất cả", "Khởi động lại", "Dừng"} {
		info, ok := ttOv.AccessNamed(label)
		if !ok || !info.Disabled {
			t.Fatalf("expected %q disabled while restoring; ok=%v info=%+v", label, ok, info)
		}
	}
	_ = ttOv.Click("Dừng tất cả")
	ttOv.Frame()
	svc.mu.Lock()
	afterCalls := svc.stopAllCalls
	svc.mu.Unlock()
	if afterCalls != 1 {
		t.Fatalf("StopAll calls after disabled click = %d, want 1", afterCalls)
	}
	assertCleanTester(t, ttOv)
}

func TestControlPanelShell_SidebarBackupFooterTicksWhileIdle(t *testing.T) {
	origClock := sidebarClock
	origInterval := sidebarTickInterval
	t.Cleanup(func() {
		sidebarClock = origClock
		sidebarTickInterval = origInterval
	})

	var mu sync.Mutex
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.Local)
	sidebarClock = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}
	sidebarTickInterval = 15 * time.Millisecond

	coord := newConfiguredCoordinator(t)
	writeTestOpbak(t, coord.Layout().BackupsDir, backup.KindManual, now.Add(-20*time.Second), "v0.12.0")
	if err := coord.OpenExistingWorkspace(context.Background(), coord.Layout().Root); err != nil {
		t.Fatal(err)
	}

	tt := ui.NewTester(func() { AppView(coord, DialogHooks{}) }, 960, 640)
	if !tt.HasText("vừa xong") {
		t.Fatalf("expected initial SAO LƯU age 'vừa xong'; texts=%q", tt.Texts())
	}

	mu.Lock()
	now = now.Add(5 * time.Minute)
	mu.Unlock()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if tt.HasText("5p trước") {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !tt.HasText("5p trước") {
		t.Fatalf("expected sidebar SAO LƯU footer to tick to '5p trước' while idle; texts=%q", tt.Texts())
	}
	assertCleanTester(t, tt)
}
