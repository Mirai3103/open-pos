package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/agentstatus"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/tunnel"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/winservice"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

// agentSCM answers status queries for the agent service.
type agentSCM struct {
	winservice.SCMClient
	state winservice.ServiceState
}

func (s agentSCM) Query(_ context.Context, name string) (winservice.ServiceInfo, error) {
	return winservice.ServiceInfo{Name: name, Exists: true, State: s.state}, nil
}
func (agentSCM) Close() error { return nil }

type launcherRig struct {
	c      *Coordinator
	tunnel *tunnelRig
	layout workspace.Layout
	state  winservice.ServiceState

	mu    sync.Mutex
	notes []string
	prefs map[string]string
}

func newLauncherRig(t *testing.T, layout workspace.Layout) *launcherRig {
	t.Helper()
	r := &launcherRig{layout: layout, state: winservice.StateRunning, prefs: map[string]string{}}
	r.launch(t)
	return r
}

// launch starts a new launcher over the same workspace and preferences.
func (r *launcherRig) launch(t *testing.T) {
	t.Helper()
	c := NewCoordinator(HostHooks{
		ExeDir: t.TempDir(),
		GetPref: func(k string) (string, bool) {
			r.mu.Lock()
			defer r.mu.Unlock()
			v, ok := r.prefs[k]
			return v, ok
		},
		SetPref: func(k, v string) error {
			r.mu.Lock()
			defer r.mu.Unlock()
			r.prefs[k] = v
			return nil
		},
		Notify: func(title, body string) {
			r.mu.Lock()
			r.notes = append(r.notes, title+": "+body)
			r.mu.Unlock()
		},
	})
	r.c = c
	r.tunnel = &tunnelRig{t: t, layout: r.layout}
	r.tunnel.install(c)
	c.ownerRetry, c.watchEvery = 10*time.Millisecond, 10*time.Millisecond
	c.svcMode.openSCM = func() (winservice.SCMClient, error) { return agentSCM{state: r.state}, nil }
	c.newServiceManager = func(workspace.Layout, config.Config, func(string)) (supervisor.ServiceManager, error) {
		return newFakeServiceManager(healthySnap), nil
	}
	t.Cleanup(func() { _ = c.Shutdown(context.Background()) })
}

func (r *launcherRig) open(t *testing.T) {
	t.Helper()
	if err := r.c.OpenExistingWorkspace(context.Background(), r.layout.Root); err != nil {
		t.Fatal(err)
	}
}

func (r *launcherRig) noteCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.notes)
}

func (r *launcherRig) working() bool {
	return r.c.backup.hasScheduler() || r.c.updater.hasLoop() || r.tunnel.running.Load() > 0
}

// writeStatus plays the agent: it reports the settings now on disk.
func writeStatus(t *testing.T, layout workspace.Layout, at time.Time, edit func(*agentstatus.File)) {
	t.Helper()
	fp, err := agentstatus.Fingerprint(layout.ConfigFile, layout.TunnelTokenFile)
	if err != nil {
		t.Fatal(err)
	}
	f := agentstatus.File{WrittenAt: at, Fingerprint: fp, Tunnel: agentstatus.Tunnel{State: string(tunnel.StateOnline), PublicURL: "https://x"}}
	if edit != nil {
		edit(&f)
	}
	if err := agentstatus.Write(layout.AgentStatusFile, f); err != nil {
		t.Fatal(err)
	}
}

// reportUntil reports again and again, as the agent does, until done answers. A
// single report can come before a slow save, and then rightly confirms nothing.
func reportUntil(t *testing.T, layout workspace.Layout, done <-chan error) error {
	t.Helper()
	for {
		writeStatus(t, layout, time.Now(), nil)
		select {
		case err := <-done:
			return err
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func TestLauncherLeavesBackgroundToAgent(t *testing.T) {
	cfg := agentConfig()
	cfg.Tunnel.Enabled = true
	cfg.Backup.AutoEnabled = true
	r := newLauncherRig(t, writeAgentWorkspace(t, cfg))
	r.state = winservice.StateStopped

	r.open(t)

	if r.working() {
		t.Fatal("the launcher does the agent's work")
	}
	if err := r.c.SetTunnelEnabled(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	if r.working() {
		t.Fatal("changing a setting started background work")
	}
	if got := r.c.BackgroundStatus(); got.Mode != BackgroundAgentStopped || got.Message != "Dịch vụ nền đang dừng" {
		t.Fatalf("status = %+v", got)
	}
	holdLock(t, r.layout.OwnerLock)
}

func TestLauncherOwnsBackgroundWithoutAgent(t *testing.T) {
	cfg := agentConfig()
	cfg.ServiceMode.AgentServiceName = ""
	cfg.Tunnel.Enabled = true
	r := newLauncherRig(t, writeAgentWorkspace(t, cfg))

	r.open(t)

	waitForCondition(t, 3*time.Second, "all background work", func() bool {
		return r.c.backup.hasScheduler() && r.c.updater.hasLoop() && r.tunnel.running.Load() == 1
	})
	if got := r.c.BackgroundStatus(); got.Mode != BackgroundLocal || got.Message != "" {
		t.Fatalf("status = %+v", got)
	}
}

func TestOnlyOneOwner(t *testing.T) {
	cfg := config.Default()
	cfg.Tunnel.Enabled = true
	cfg.Update.AutoCheck = false
	r := newLauncherRig(t, writeAgentWorkspace(t, cfg))
	lock := holdLock(t, r.layout.OwnerLock)

	r.open(t)
	time.Sleep(50 * time.Millisecond)

	if r.working() {
		t.Fatal("two owners")
	}
	if r.c.BackgroundStatus().Message == "" {
		t.Fatal("no message")
	}
	if err := lock.Unlock(); err != nil {
		t.Fatal(err)
	}
	waitForCondition(t, 3*time.Second, "background work after release", func() bool {
		return r.c.backup.hasScheduler() && r.c.updater.hasLoop() && r.tunnel.running.Load() == 1
	})
	if got := r.c.BackgroundStatus().Message; got != "" {
		t.Fatalf("message = %q", got)
	}
}

func TestTunnelOffNeedsConfirmation(t *testing.T) {
	setups := map[string]func(c *Coordinator) error{
		"internet": func(c *Coordinator) error { return c.SetTunnelEnabled(context.Background(), false) },
		"staff":    func(c *Coordinator) error { return c.SetTunnelExposeStaff(context.Background(), false) },
		"forget":   func(c *Coordinator) error { return c.ClearTunnelCredentials(context.Background()) },
	}
	for name, turnOff := range setups {
		t.Run(name, func(t *testing.T) {
			cfg := agentConfig()
			cfg.Tunnel.Enabled, cfg.Tunnel.ExposeStaff = true, true
			r := newLauncherRig(t, writeAgentWorkspace(t, cfg))
			r.open(t)
			r.c.confirmTimeout = 100 * time.Millisecond
			writeStatus(t, r.layout, time.Now(), nil) // still the old settings

			if err := turnOff(r.c); !errors.Is(err, ErrAgentUnconfirmed) {
				t.Fatalf("unconfirmed: %v", err)
			}
			saved, err := config.Load(r.layout.ConfigFile)
			if err != nil {
				t.Fatal(err)
			}
			if saved.Tunnel.Enabled && saved.Tunnel.ExposeStaff {
				t.Fatalf("not saved as off: %+v", saved.Tunnel)
			}

			r.c.confirmTimeout = 3 * time.Second
			done := make(chan error, 1)
			go func() { done <- turnOff(r.c) }()
			select {
			case err := <-done:
				t.Fatalf("reported done before the agent confirmed: %v", err)
			case <-time.After(150 * time.Millisecond):
			}
			if err := reportUntil(t, r.layout, done); err != nil {
				t.Fatalf("confirmed: %v", err)
			}
		})
	}
}

func TestTunnelOffWithStoppedAgent(t *testing.T) {
	cfg := agentConfig()
	cfg.Tunnel.Enabled = true
	r := newLauncherRig(t, writeAgentWorkspace(t, cfg))
	r.state = winservice.StateStopped
	r.open(t)
	r.c.confirmTimeout = time.Second

	if err := r.c.SetTunnelEnabled(context.Background(), false); err != nil {
		t.Fatalf("a stopped agent exposes nothing: %v", err)
	}
}

func TestStaleStatus(t *testing.T) {
	r := newLauncherRig(t, writeAgentWorkspace(t, agentConfig()))
	r.open(t)
	now := time.Now()
	r.c.now = func() time.Time { return now }
	writeStatus(t, r.layout, now.Add(-19*time.Second), func(f *agentstatus.File) {
		f.Backup.Job = "auto"
	})
	if got := r.c.BackgroundStatus(); got.Mode != BackgroundAgent || got.Stale {
		t.Fatalf("fresh: %+v", got)
	}
	if st := r.c.TunnelStatus(); st.State != tunnel.StateOnline || st.PublicURL != "https://x" {
		t.Fatalf("fresh tunnel: %+v", st)
	}
	if st := r.c.BackupStatus(); st.Job != "auto" {
		t.Fatalf("fresh backup: %+v", st)
	}

	writeStatus(t, r.layout, now.Add(-21*time.Second), func(f *agentstatus.File) {
		f.Backup.Job = "auto"
	})

	got := r.c.BackgroundStatus()
	if got.Mode != BackgroundAgent || !got.Stale || got.Message != "Dịch vụ nền không phản hồi" {
		t.Fatalf("stale: %+v", got)
	}
	if st := r.c.TunnelStatus(); st.State == tunnel.StateOnline || st.PublicURL != "" {
		t.Fatalf("stale tunnel shown connected: %+v", st)
	}
	if st := r.c.BackupStatus(); st.Job != "" {
		t.Fatalf("stale job shown: %+v", st)
	}
}

func TestNoticesShownOnce(t *testing.T) {
	r := newLauncherRig(t, writeAgentWorkspace(t, agentConfig()))
	first := agentstatus.Notice{ID: "1", Title: "Sao lưu thất bại", Body: "lỗi", At: time.Now()}
	writeStatus(t, r.layout, time.Now(), func(f *agentstatus.File) { f.Notices = []agentstatus.Notice{first} })
	r.open(t)
	waitForCondition(t, 3*time.Second, "the notice", func() bool { return r.noteCount() == 1 })
	if err := r.c.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}

	r.launch(t)
	r.open(t)
	time.Sleep(60 * time.Millisecond)
	if n := r.noteCount(); n != 1 {
		t.Fatalf("shown again: %d", n)
	}

	second := agentstatus.Notice{ID: "2", Title: "Cập nhật", Body: "xong", At: time.Now()}
	writeStatus(t, r.layout, time.Now(), func(f *agentstatus.File) { f.Notices = []agentstatus.Notice{first, second} })
	waitForCondition(t, 3*time.Second, "the new notice", func() bool { return r.noteCount() == 2 })
	if r.notes[1] != "Cập nhật: xong" {
		t.Fatalf("notes = %v", r.notes)
	}
}

func (r *launcherRig) notified(text string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.ContainsFunc(r.notes, func(n string) bool { return strings.Contains(n, text) })
}
