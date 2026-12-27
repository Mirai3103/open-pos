package app

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/agentstatus"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/backup"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/tunnel"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/winservice"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

const testDBPassword = "passwordA123456789012345678901234"

// agentConfig is a Service mode installation with a background agent.
func agentConfig() config.Config {
	cfg := config.Default()
	cfg.ServiceMode = config.ServiceModeConfig{
		Enabled: true, PostgresServiceName: "Test-PostgreSQL",
		ServerServiceName: "Test-Server", AgentServiceName: "Test-Agent",
	}
	cfg.Update.AutoCheck = false
	cfg.Backup.AutoEnabled = false
	return cfg
}

func writeAgentWorkspace(t *testing.T, cfg config.Config) workspace.Layout {
	t.Helper()
	layout := workspace.NewLayout(t.TempDir())
	if err := layout.EnsureDirs(); err != nil {
		t.Fatal(err)
	}
	saveConfig(t, layout, cfg)
	if err := config.WriteServerEnv(layout.ServerEnvFile, cfg, layout.MediaDir, testDBPassword); err != nil {
		t.Fatal(err)
	}
	return layout
}

func saveConfig(t *testing.T, layout workspace.Layout, cfg config.Config) {
	t.Helper()
	if err := config.Save(layout.ConfigFile, cfg); err != nil {
		t.Fatal(err)
	}
}

// startsAndStops filters the calls that change whether a POS service runs.
func startsAndStops(order []string) []string {
	var out []string
	for _, call := range order {
		if call != "update-config" && call != "close" {
			out = append(out, call)
		}
	}
	return out
}

type agentRig struct {
	a      *Agent
	tunnel *tunnelRig
	svc    *fakeServiceManager
	layout workspace.Layout
}

func newAgentRig(t *testing.T, layout workspace.Layout) *agentRig {
	t.Helper()
	a := NewAgent(layout.Root, "1.0.0")
	a.reloadEvery, a.maintainEvery = 10*time.Millisecond, 20*time.Millisecond
	a.statusGap, a.statusEvery = 10*time.Millisecond, 50*time.Millisecond

	rig := &agentRig{a: a, layout: layout, svc: newFakeServiceManager(healthySnap), tunnel: &tunnelRig{t: t, layout: layout}}
	rig.tunnel.install(a.c)
	a.c.svcMode.newWinManager = func(workspace.Layout, config.Config, winservice.ServiceNames) (supervisor.ServiceManager, error) {
		return rig.svc, nil
	}
	a.c.backup.newTools = func(workspace.Layout, config.Config, string) backup.PGTools { return &appFakePG{} }
	a.c.backup.runner = func(context.Context, string, []string, []string) ([]byte, error) { return nil, nil }
	t.Cleanup(func() { _ = a.Stop(context.Background()) })
	return rig
}

func (r *agentRig) start(t *testing.T) {
	t.Helper()
	if _, err := r.a.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// status is the agent's last report, empty before its first. On Windows a read
// can collide with the agent replacing the file, so a failed one is retried.
func (r *agentRig) status(t *testing.T) agentstatus.File {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for {
		f, err := agentstatus.Read(r.layout.AgentStatusFile)
		if err == nil || errors.Is(err, os.ErrNotExist) {
			return f
		}
		if time.Now().After(deadline) {
			t.Fatalf("read agent status: %v", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestAgentRigStatusRetriesAFailedRead(t *testing.T) {
	r := &agentRig{layout: workspace.Layout{AgentStatusFile: filepath.Join(t.TempDir(), "status.json")}}
	if err := os.WriteFile(r.layout.AgentStatusFile, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	written := make(chan error, 1)
	go func() {
		time.Sleep(50 * time.Millisecond)
		written <- agentstatus.Write(r.layout.AgentStatusFile, agentstatus.File{Version: "1.0.0"})
	}()

	got := r.status(t).Version
	if err := <-written; err != nil {
		t.Fatal(err)
	}
	if got != "1.0.0" {
		t.Fatalf("version = %q", got)
	}
}

// waitApplied waits until the status reports the files now on disk.
func (r *agentRig) waitApplied(t *testing.T) {
	t.Helper()
	want, err := agentstatus.Fingerprint(r.layout.ConfigFile, r.layout.TunnelTokenFile)
	if err != nil {
		t.Fatal(err)
	}
	waitForCondition(t, 3*time.Second, "the settings to be applied", func() bool {
		return r.status(t).Fingerprint == want
	})
}

func (r *agentRig) specs() []tunnel.RunSpec {
	r.tunnel.mu.Lock()
	defer r.tunnel.mu.Unlock()
	return append([]tunnel.RunSpec(nil), r.tunnel.specs...)
}

func TestAgentReloadsSettings(t *testing.T) {
	cfg := agentConfig()
	layout := writeAgentWorkspace(t, cfg)
	r := newAgentRig(t, layout)
	r.start(t)
	r.waitApplied(t)
	if n := len(r.specs()); n != 0 {
		t.Fatalf("tunnel started while off: %d", n)
	}

	cfg.Tunnel.Enabled = true
	saveConfig(t, layout, cfg)
	waitForCondition(t, 3*time.Second, "the tunnel to start", func() bool { return len(r.specs()) == 1 })

	cfg.Tunnel.Hostname = "pos.example.com"
	saveConfig(t, layout, cfg)
	if err := tunnel.SaveToken(layout.TunnelTokenFile, validTunnelToken, tunnel.ScopeUser); err != nil {
		t.Fatal(err)
	}
	waitForCondition(t, 3*time.Second, "a restart with the token", func() bool {
		specs := r.specs()
		return len(specs) > 1 && specs[len(specs)-1].Token == validTunnelToken
	})

	before := len(r.specs())
	cfg.Tunnel.ExposeStaff = true
	cfg.Backup.SecondaryDir = t.TempDir()
	saveConfig(t, layout, cfg)
	r.waitApplied(t)
	if len(r.specs()) != before {
		t.Fatal("opening the staff page reconnected the tunnel")
	}
	if !r.a.c.tunnel.expose.Load() || r.status(t).Backup.SecondaryDir != cfg.Backup.SecondaryDir {
		t.Fatalf("settings not applied: %+v", r.status(t).Backup)
	}

	// A new token for the same address.
	before = len(r.specs())
	if err := tunnel.SaveToken(layout.TunnelTokenFile, validTunnelToken, tunnel.ScopeUser); err != nil {
		t.Fatal(err)
	}
	waitForCondition(t, 3*time.Second, "a restart for the new token", func() bool { return len(r.specs()) > before })

	cfg.Tunnel.Enabled = false
	saveConfig(t, layout, cfg)
	r.waitApplied(t)
	if r.tunnel.running.Load() != 0 || r.status(t).Tunnel.State != string(tunnel.StateOff) {
		t.Fatalf("still running: %+v", r.status(t).Tunnel)
	}
	if order := startsAndStops(r.svc.snapshotOrder()); len(order) != 0 {
		t.Fatalf("POS services were touched: %v", order)
	}
}

func TestAgentKeepsLastGoodSettings(t *testing.T) {
	cfg := agentConfig()
	cfg.Tunnel.Enabled = true
	layout := writeAgentWorkspace(t, cfg)
	r := newAgentRig(t, layout)
	r.start(t)
	r.waitApplied(t)
	good := r.status(t).Fingerprint

	invalid := cfg
	invalid.Server.Port = 0
	invalid.Tunnel.ExposeStaff = true
	raw := []byte(`{"schema_version": 3, "server": {"port": 0}, "tunnel": {"enabled": true, "expose_staff": true}}`)
	for name, content := range map[string][]byte{"half written": []byte(`{"tunnel": {"expose_st`), "invalid port": raw} {
		if err := os.WriteFile(layout.ConfigFile, content, 0o644); err != nil {
			t.Fatal(err)
		}
		written := r.status(t).WrittenAt
		waitForCondition(t, 3*time.Second, "two more status writes", func() bool {
			return r.status(t).WrittenAt.Sub(written) >= 100*time.Millisecond
		})
		if got := r.status(t).Fingerprint; got != good {
			t.Fatalf("%s: fingerprint moved", name)
		}
		if r.a.c.tunnel.expose.Load() || r.a.c.Config().Server.Port != cfg.Server.Port || r.tunnel.running.Load() != 1 {
			t.Fatalf("%s: settings changed", name)
		}
	}
}

func TestAgentRecoversAbandonedJob(t *testing.T) {
	layout := writeAgentWorkspace(t, agentConfig())
	journal := backup.JournalPath(layout)
	if err := backup.WriteJournal(journal, backup.Journal{
		Stage: backup.JournalCommitted, Database: "cafe_pos", PrevDB: "cafe_pos_prev",
		MediaPrev: filepath.Join(layout.DataDir, "media.prev"),
	}); err != nil {
		t.Fatal(err)
	}
	lock := holdLock(t, layout.JobsLock)
	r := newAgentRig(t, layout)
	r.start(t)
	r.waitApplied(t)
	time.Sleep(60 * time.Millisecond)
	if _, err := os.Stat(journal); err != nil {
		t.Fatalf("recovered while the job was alive: %v", err)
	}

	if err := lock.Unlock(); err != nil {
		t.Fatal(err)
	}

	waitForCondition(t, 3*time.Second, "the journal to be recovered", func() bool {
		_, err := os.Stat(journal)
		return errors.Is(err, os.ErrNotExist)
	})
}

func TestStatusHasNoSecrets(t *testing.T) {
	cfg := agentConfig()
	cfg.Tunnel = config.TunnelConfig{Enabled: true, Hostname: "pos.example.com", GatewayPort: cfg.Tunnel.GatewayPort}
	layout := writeAgentWorkspace(t, cfg)
	if err := tunnel.SaveToken(layout.TunnelTokenFile, validTunnelToken, tunnel.ScopeUser); err != nil {
		t.Fatal(err)
	}
	r := newAgentRig(t, layout)
	leak := "token " + validTunnelToken + " password " + testDBPassword
	r.a.c.tunnel.run = func(ctx context.Context, _ tunnel.RunSpec, onStatus func(tunnel.RunStatus)) error {
		onStatus(tunnel.RunStatus{State: tunnel.StateError, Message: leak, PublicURL: leak})
		<-ctx.Done()
		return ctx.Err()
	}
	r.start(t)
	r.waitApplied(t)
	r.a.c.hooks.Notify(leak, leak)

	var raw []byte
	waitForCondition(t, 3*time.Second, "the notice and the error", func() bool {
		raw, _ = os.ReadFile(layout.AgentStatusFile)
		return bytes.Contains(raw, []byte(`"notices"`)) && bytes.Contains(raw, []byte("password ***"))
	})
	for _, secret := range []string{validTunnelToken, testDBPassword} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("status leaks a secret: %s", raw)
		}
	}
}

func TestAgentNeverWritesConfig(t *testing.T) {
	cfg := agentConfig()
	layout := writeAgentWorkspace(t, cfg)
	read := func() []byte {
		t.Helper()
		raw, err := os.ReadFile(layout.ConfigFile)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	first := read()
	r := newAgentRig(t, layout)
	r.start(t)
	r.waitApplied(t)
	if !bytes.Equal(read(), first) {
		t.Fatal("start wrote launcher.json")
	}

	cfg.Tunnel.Enabled = true
	saveConfig(t, layout, cfg)
	second := read()
	r.waitApplied(t)
	if err := r.a.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(read(), second) {
		t.Fatal("reload or stop wrote launcher.json")
	}
	if r.tunnel.running.Load() != 0 || len(startsAndStops(r.svc.snapshotOrder())) != 0 {
		t.Fatalf("after stop: tunnels=%d services=%v", r.tunnel.running.Load(), r.svc.snapshotOrder())
	}
}

func TestAgentIdlesOutsideServiceMode(t *testing.T) {
	cfg := agentConfig()
	cfg.Tunnel.Enabled = true
	layout := writeAgentWorkspace(t, cfg)
	r := newAgentRig(t, layout)
	r.start(t)
	r.waitApplied(t)

	cfg.ServiceMode = config.ServiceModeConfig{}
	saveConfig(t, layout, cfg)

	waitForCondition(t, 3*time.Second, "background work to stop", func() bool {
		return r.tunnel.running.Load() == 0 && !r.a.c.backup.hasScheduler() && !r.a.c.updater.hasLoop()
	})
	holdLock(t, layout.OwnerLock)
}
