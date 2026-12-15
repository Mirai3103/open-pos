package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

func TestCoordinator_BootsIntoWizardWhenUnconfigured(t *testing.T) {
	c := NewCoordinator(HostHooks{
		ExeDir:  t.TempDir(),
		GetPref: func(string) (string, bool) { return "", false },
		SetPref: func(string, string) error { return nil },
	})
	if err := c.Boot(context.Background(), false); err != nil {
		t.Fatalf("Boot() error = %v", err)
	}
	if c.Mode() != ModeWizard {
		t.Fatalf("expected ModeWizard, got %s", c.Mode())
	}
}

func TestCoordinator_OpensExistingWorkspaceAndPersistsSettings(t *testing.T) {
	dir := t.TempDir()
	layout := workspace.NewLayout(dir)
	_ = layout.EnsureDirs()
	_ = os.MkdirAll(layout.PGDataDir, 0o755)
	_ = os.WriteFile(filepath.Join(layout.PGDataDir, "PG_VERSION"), []byte("18\n"), 0o644)

	cfg := config.Default()
	cfg.Server.Port = 8085
	_ = config.Save(layout.ConfigFile, cfg)
	_ = config.WriteServerEnv(layout.ServerEnvFile, cfg, layout.MediaDir, "testsecretpassword12345678901234")

	var savedPref string
	c := NewCoordinator(HostHooks{
		ExeDir:         t.TempDir(),
		GetPref:        func(string) (string, bool) { return "", false },
		SetPref:        func(k, v string) error { savedPref = v; return nil },
		SetOpenAtLogin: func(bool) error { return nil },
	})
	defer c.Shutdown(context.Background())

	if err := c.OpenExistingWorkspace(context.Background(), dir); err != nil {
		t.Fatalf("OpenExistingWorkspace() error = %v", err)
	}
	if c.Mode() != ModeControlPanel || savedPref != dir {
		t.Fatalf("mode=%s savedPref=%q", c.Mode(), savedPref)
	}

	updated := c.Config()
	updated.Behavior.MinimizeToTrayOnClose = false
	if err := c.ApplySettings(context.Background(), updated, false); err != nil {
		t.Fatalf("ApplySettings() error = %v", err)
	}
	reloaded, err := config.Load(layout.ConfigFile)
	if err != nil || reloaded.Behavior.MinimizeToTrayOnClose {
		t.Fatalf("expected persisted false, got %+v err=%v", reloaded, err)
	}
	if pw, err := config.ReadDBPassword(layout.ServerEnvFile); err != nil || pw != "testsecretpassword12345678901234" {
		t.Fatalf("ApplySettings must preserve existing DB password, got %q err=%v", pw, err)
	}
}

func newBootTestWorkspace(t *testing.T, autoStart bool) string {
	t.Helper()
	dir := t.TempDir()
	layout := workspace.NewLayout(dir)
	if err := layout.EnsureDirs(); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(layout.PGDataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(layout.PGDataDir, "PG_VERSION"), []byte("18\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Behavior.AutoStartServices = autoStart
	if err := config.Save(layout.ConfigFile, cfg); err != nil {
		t.Fatal(err)
	}
	if err := config.WriteServerEnv(layout.ServerEnvFile, cfg, layout.MediaDir, "testsecretpassword12345678901234"); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestCoordinator_BootDoesNotStartServicesWhenAutoStartDisabled(t *testing.T) {
	dir := newBootTestWorkspace(t, false)
	c := NewCoordinator(HostHooks{
		ExeDir:  t.TempDir(),
		GetPref: func(string) (string, bool) { return dir, true },
		SetPref: func(string, string) error { return nil },
	})
	defer c.Shutdown(context.Background())

	if err := c.Boot(context.Background(), true); err != nil {
		t.Fatalf("Boot() error = %v", err)
	}
	if c.Mode() != ModeControlPanel {
		t.Fatalf("expected ModeControlPanel, got %s", c.Mode())
	}

	deadline := time.Now().Add(250 * time.Millisecond)
	for time.Now().Before(deadline) {
		if st := c.Snapshot().Postgres.State; st != supervisor.StateStopped {
			t.Fatalf("auto_start_services=false must not start services (postgres state=%s)", st)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if st := c.Snapshot().Server.State; st != supervisor.StateStopped {
		t.Fatalf("auto_start_services=false must not start server (state=%s)", st)
	}
}

func TestCoordinator_BootStartsServicesWhenAutoStartEnabled(t *testing.T) {
	dir := newBootTestWorkspace(t, true)
	c := NewCoordinator(HostHooks{
		ExeDir:  t.TempDir(),
		GetPref: func(string) (string, bool) { return dir, true },
		SetPref: func(string, string) error { return nil },
	})
	defer c.Shutdown(context.Background())

	if err := c.Boot(context.Background(), false); err != nil {
		t.Fatalf("Boot() error = %v", err)
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if c.Snapshot().Postgres.State != supervisor.StateStopped {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("auto_start_services=true should trigger StartAll, postgres remained stopped")
}

func TestCoordinator_RunWizardSetupReportsStageFailureWithoutLeakingPassword(t *testing.T) {
	const secret = "supersecretpassword12345678901234"
	var steps []SetupStepState
	err := NewCoordinator(HostHooks{ExeDir: t.TempDir()}).RunWizardSetup(context.Background(), WizardInput{
		DataDir:         t.TempDir(),
		PGLocalOverride: filepath.Join(t.TempDir(), "does-not-exist"),
		PGPort:          5432,
		ServerPort:      8080,
		DBPassword:      secret,
	}, func(st SetupStepState) {
		steps = append(steps, st)
	})
	if err == nil {
		t.Fatal("expected provisioning error, got nil")
	}
	if len(steps) == 0 {
		t.Fatal("expected setup step updates")
	}
	last := steps[len(steps)-1]
	if last.Index != 0 || last.Status != "error" {
		t.Fatalf("expected stage 0 error, got %+v", last)
	}
	for _, st := range steps {
		if strings.Contains(st.Detail, secret) {
			t.Fatalf("setup step detail leaked database password: %q", st.Detail)
		}
	}
}

func TestCoordinator_ApplySettingsFailsWithoutValidEnv(t *testing.T) {
	cases := []struct {
		name       string
		envContent *string
	}{
		{name: "missing env"},
		{name: "malformed env", envContent: func() *string {
			s := "DATABASE_URL=postgres://cafe_pos:secretpass%zz@127.0.0.1:5432/cafe_pos\n"
			return &s
		}()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			layout := workspace.NewLayout(dir)
			if err := layout.EnsureDirs(); err != nil {
				t.Fatal(err)
			}
			cfg := config.Default()
			if err := config.Save(layout.ConfigFile, cfg); err != nil {
				t.Fatal(err)
			}
			if tc.envContent != nil {
				if err := os.WriteFile(layout.ServerEnvFile, []byte(*tc.envContent), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			c := NewCoordinator(HostHooks{
				ExeDir:  t.TempDir(),
				GetPref: func(string) (string, bool) { return "", false },
				SetPref: func(string, string) error { return nil },
			})
			defer c.Shutdown(context.Background())
			if err := c.OpenExistingWorkspace(context.Background(), dir); err != nil {
				t.Fatal(err)
			}

			updated := c.Config()
			updated.Server.Port = 8099
			err := c.ApplySettings(context.Background(), updated, false)
			if err == nil {
				t.Fatal("expected ApplySettings to fail without a valid .env")
			}
			if strings.Contains(err.Error(), "secretpass") {
				t.Fatalf("ApplySettings error leaked DB password: %v", err)
			}
			reloaded, loadErr := config.Load(layout.ConfigFile)
			if loadErr != nil {
				t.Fatal(loadErr)
			}
			if reloaded.Server.Port != cfg.Server.Port {
				t.Fatalf("config must not be saved on env error: port=%d want=%d", reloaded.Server.Port, cfg.Server.Port)
			}
			if c.Config().Server.Port != cfg.Server.Port {
				t.Fatalf("in-memory config must not change on env error: port=%d", c.Config().Server.Port)
			}
		})
	}
}

func TestFirewallStageWarningIsNonFatal(t *testing.T) {
	orig := openFirewallRule
	openFirewallRule = func(int) error { return errors.New("UAC cancelled") }
	defer func() { openFirewallRule = orig }()

	var got []SetupStepState
	report := func(st SetupStepState) { got = append(got, st) }
	runFirewallStage(8080, WizardInput{LANEnabled: true, OpenFirewall: true}, report)
	if len(got) == 0 {
		t.Fatal("expected firewall step reports")
	}
	last := got[len(got)-1]
	if last.Index != 3 || last.Status != "warning" {
		t.Fatalf("expected warning on cancelled UAC, got %+v", last)
	}
}
