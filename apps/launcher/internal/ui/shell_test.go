package launcherui

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
	"github.com/egoist/mygo/ui"
)

func newConfiguredCoordinator(t *testing.T) *app.Coordinator {
	t.Helper()
	dir := t.TempDir()
	l := workspace.NewLayout(dir)
	_ = l.EnsureDirs()
	_ = os.MkdirAll(l.PGDataDir, 0o755)
	_ = os.WriteFile(filepath.Join(l.PGDataDir, "PG_VERSION"), []byte("18\n"), 0o644)
	cfg := config.Default()
	cfg.Server.LANIP = "192.168.1.50"
	_ = config.Save(l.ConfigFile, cfg)
	_ = config.WriteServerEnv(l.ServerEnvFile, cfg, l.MediaDir, "testsecretpassword12345678901234")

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

func TestControlPanelShell_NavigatesAllFourTabsCleanly(t *testing.T) {
	coord := newConfiguredCoordinator(t)
	tt := ui.NewTester(func() {
		AppView(coord, DialogHooks{})
	}, 960, 640)

	// Overview tab default
	if !tt.HasText("PostgreSQL 18") || !tt.HasText("Open POS Server") {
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

	// Settings tab (checks L1 switches and L2/L3 locked roadmap labels)
	if err := tt.Click("Cài đặt"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Chặng L2") || !tt.HasText("Chặng L3") {
		t.Errorf("expected L2/L3 preview badges on Settings, texts=%q", tt.Texts())
	}
	assertCleanTester(t, tt)
}
