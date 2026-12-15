package launcherui

import (
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func TestWizardView_StepNavigationAndInlineValidation(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "OpenPOS")
	coord := app.NewCoordinator(app.HostHooks{ExeDir: t.TempDir()})
	dialogs := DialogHooks{
		PickDir: func(string) string { return dataDir },
	}

	tt := ui.NewTester(func() {
		ui.Themed(ResolveTheme(config.ThemeLight, false)).Children(func() {
			WizardView(coord, dialogs)
		})
	}, 960, 640)

	// Step 1: pick writable dir and advance to Step 2.
	if err := tt.Click("Chọn thư mục..."); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Tiếp tục"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("PostgreSQL 18") || !tt.HasText("Open POS Server") {
		t.Fatalf("expected Step 2 runtime cards, texts=%q", tt.Texts())
	}

	// Advance to Step 3 and submit with empty PIN -> inline error appears.
	if err := tt.Click("Tiếp tục"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Bắt đầu cài đặt"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Mã PIN phải gồm từ 4 đến 8 chữ số.") {
		t.Errorf("expected inline PIN error, texts=%q", tt.Texts())
	}
	assertCleanTester(t, tt)
}

func TestWizardView_DetectsExistingDataBanner(t *testing.T) {
	dir := t.TempDir()
	l := workspace.NewLayout(dir)
	_ = l.EnsureDirs()
	_ = os.MkdirAll(l.PGDataDir, 0o755)
	_ = os.WriteFile(filepath.Join(l.PGDataDir, "PG_VERSION"), []byte("18\n"), 0o644)
	_ = config.Save(l.ConfigFile, config.Default())

	coord := app.NewCoordinator(app.HostHooks{ExeDir: t.TempDir()})
	tt := ui.NewTester(func() {
		ui.Themed(ResolveTheme(config.ThemeLight, false)).Children(func() {
			WizardView(coord, DialogHooks{PickDir: func(string) string { return dir }})
		})
	}, 960, 640)

	if err := tt.Click("Chọn thư mục..."); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Mở lại dữ liệu có sẵn") {
		t.Errorf("expected existing installation banner, texts=%q", tt.Texts())
	}
	assertCleanTester(t, tt)
}

func TestWizardView_ExistingMissingRuntimesContinuesProvisioningWithConfigPrefill(t *testing.T) {
	dir := t.TempDir()
	l := workspace.NewLayout(dir)
	_ = l.EnsureDirs()
	_ = os.MkdirAll(l.PGDataDir, 0o755)
	_ = os.WriteFile(filepath.Join(l.PGDataDir, "PG_VERSION"), []byte("18\n"), 0o644)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	busyPort := ln.Addr().(*net.TCPAddr).Port
	cfg := config.Default()
	cfg.Server.Port = busyPort
	cfg.Postgres.Port = 5544
	cfg.Server.LANEnabled = false
	cfg.Server.LANIP = "192.168.1.77"
	if err := config.Save(l.ConfigFile, cfg); err != nil {
		t.Fatal(err)
	}

	coord := app.NewCoordinator(app.HostHooks{ExeDir: t.TempDir()})
	tt := ui.NewTester(func() {
		ui.Themed(ResolveTheme(config.ThemeLight, false)).Children(func() {
			WizardView(coord, DialogHooks{PickDir: func(string) string { return dir }})
		})
	}, 960, 900)

	if err := tt.Click("Chọn thư mục..."); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Mở lại dữ liệu có sẵn"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if coord.Mode() != app.ModeWizard {
		t.Fatalf("mode = %s, want wizard (must not open broken control panel)", coord.Mode())
	}
	if !tt.HasText("Thành phần cài đặt (Hybrid)") {
		t.Fatalf("expected step 2 for provisioning, texts=%q", tt.Texts())
	}
	if err := tt.Click("Tiếp tục"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("192.168.1.77") {
		t.Errorf("expected prefilled LAN IP on step 3, texts=%q", tt.Texts())
	}
	if err := tt.Click("Mã PIN"); err != nil {
		t.Fatal(err)
	}
	tt.Type("123456")
	if err := tt.Click("Xác nhận mã PIN"); err != nil {
		t.Fatal(err)
	}
	tt.Type("123456")
	if err := tt.Click("Bắt đầu cài đặt"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	wantErr := "Cổng " + strconv.Itoa(busyPort) + " đang được ứng dụng khác sử dụng."
	if !tt.HasText(wantErr) {
		t.Fatalf("expected prefilled server port %d to be validated as busy; texts=%q", busyPort, tt.Texts())
	}
	assertCleanTester(t, tt)
}
