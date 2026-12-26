package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/agentstatus"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/backup"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/brand"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/tunnel"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/winservice"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

// Agent does the background work without a window (ADR-084). It runs a
// Coordinator that follows launcher.json and never writes it, and never starts
// the POS services on its own.
type Agent struct {
	c       *Coordinator
	layout  workspace.Layout
	version string

	reloadEvery, maintainEvery time.Duration
	statusGap, statusEvery     time.Duration

	mu      sync.Mutex
	applied string // fingerprint of the settings in force
	notices []agentstatus.Notice

	// Touched only by the settings loop.
	token    []byte
	rejected string

	dirty       atomic.Bool
	maintaining atomic.Bool
	cancel      context.CancelFunc
	wg          sync.WaitGroup
	exit        chan error
}

// NewAgent builds the agent for one data directory.
func NewAgent(dataDir, version string) *Agent {
	a := &Agent{
		layout:        workspace.NewLayout(dataDir),
		version:       version,
		reloadEvery:   time.Second,
		maintainEvery: time.Minute,
		statusGap:     time.Second,
		statusEvery:   5 * time.Second,
		exit:          make(chan error, 1),
	}
	a.c = NewCoordinator(HostHooks{LauncherVersion: version, Notify: a.notify})
	a.c.isAgent = true
	return a
}

// Start returns at once; the work runs until Stop. The channel reports a failure
// that ends the agent.
func (a *Agent) Start(context.Context) (<-chan error, error) {
	if err := openWorkspaceLog(a.layout.AgentLog); err != nil {
		return nil, fmt.Errorf("open agent log: %w", err)
	}
	if prev, err := agentstatus.Read(a.layout.AgentStatusFile); err == nil {
		a.mu.Lock()
		a.notices = prev.Notices
		a.mu.Unlock()
	}
	a.c.Subscribe(func() { a.dirty.Store(true) })

	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	a.wg.Add(2)
	go a.followSettings(ctx)
	go a.report(ctx)
	slog.Info("background agent started", "root", a.layout.Root, "version", a.version)
	return a.exit, nil
}

// Stop ends the background work and leaves the POS services running.
func (a *Agent) Stop(ctx context.Context) error {
	if a.cancel == nil {
		return nil
	}
	a.cancel()
	// Close access first: waiting for an installation can take a while.
	a.c.tunnel.halt()
	done := make(chan struct{})
	go func() {
		a.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
	}
	a.cancel = nil
	err := a.c.Shutdown(ctx)
	closeWorkspaceLog(a.layout.AgentLog)
	return err
}

func (a *Agent) notify(title, body string) {
	now := time.Now()
	scrub := a.scrubber()
	a.mu.Lock()
	a.notices = append(a.notices, agentstatus.Notice{
		ID: now.UTC().Format("20060102T150405.000000000"), Title: scrub(title), Body: scrub(body), At: now,
	})
	a.mu.Unlock()
	a.dirty.Store(true)
}

// followSettings applies launcher.json when it changes and recovers jobs that
// another process abandoned.
func (a *Agent) followSettings(ctx context.Context) {
	defer a.wg.Done()
	a.reload(ctx)
	reload := time.NewTicker(a.reloadEvery)
	defer reload.Stop()
	maintain := time.NewTicker(a.maintainEvery)
	defer maintain.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-reload.C:
			a.reload(ctx)
		case <-maintain.C:
			// Apart from the settings loop: an installation takes minutes, and
			// turning access off must not wait for it.
			if a.maintaining.CompareAndSwap(false, true) {
				a.wg.Add(1)
				go func() {
					defer a.wg.Done()
					defer a.maintaining.Store(false)
					a.maintain(ctx)
				}()
			}
		}
	}
}

func (a *Agent) reload(ctx context.Context) {
	fingerprint, err := agentstatus.Fingerprint(a.layout.ConfigFile, a.layout.TunnelTokenFile)
	if err != nil {
		return
	}
	a.mu.Lock()
	applied := a.applied
	a.mu.Unlock()
	if fingerprint == applied {
		return
	}
	cfg, err := config.Load(a.layout.ConfigFile)
	if err != nil {
		if fingerprint != a.rejected {
			a.rejected = fingerprint
			slog.Warn("giữ cài đặt cũ vì không đọc được launcher.json", "error", config.RedactSecrets(err.Error()))
		}
		return
	}
	token, err := os.ReadFile(a.layout.TunnelTokenFile)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return
	}
	if err := a.c.applyAgentSettings(ctx, a.layout, cfg, !bytes.Equal(token, a.token)); err != nil {
		slog.Warn("chưa áp dụng được cài đặt mới", "error", config.RedactSecrets(err.Error()))
		return
	}
	a.token = token
	a.mu.Lock()
	a.applied = fingerprint
	a.mu.Unlock()
	a.dirty.Store(true)
}

func (a *Agent) maintain(ctx context.Context) {
	if !a.c.ownsBackground() {
		return
	}
	if fileExists(a.layout.UpdateJournalFile) || fileExists(backup.JournalPath(a.layout)) {
		if err := a.c.acquireOps(ctx); err != nil {
			return
		}
		// Does nothing while the job that wrote the journal holds jobs.lock.
		a.c.updater.recoverInterrupted(ctx)
		a.c.releaseOps()
	}
	// The Launcher makes backups and stages updates of its own.
	a.c.backup.refresh()
	a.c.updater.refreshLocalStatus(ctx)
	a.c.autoInstall(ctx)
}

// report writes status.json when something changed, and regularly otherwise.
func (a *Agent) report(ctx context.Context) {
	defer a.wg.Done()
	ticker := time.NewTicker(a.statusGap)
	defer ticker.Stop()
	var last time.Time
	for {
		if a.dirty.Swap(false) || time.Since(last) >= a.statusEvery-a.statusGap/2 {
			last = time.Now()
			if err := a.writeStatus(); err != nil {
				slog.Warn("không ghi được trạng thái dịch vụ nền", "error", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// scrubber removes the database password and tunnel token from text that is
// about to leave the process.
func (a *Agent) scrubber() func(string) string {
	var secrets []string
	if pw, err := config.ReadDBPassword(a.layout.ServerEnvFile); err == nil && pw != "" {
		secrets = append(secrets, pw, "***")
	}
	if token, _, err := tunnel.LoadToken(a.layout.TunnelTokenFile); err == nil && token != "" {
		secrets = append(secrets, token, "***")
	}
	replacer := strings.NewReplacer(secrets...)
	return func(s string) string {
		if len(secrets) > 0 {
			s = replacer.Replace(s)
		}
		return config.RedactSecrets(s)
	}
}

func (a *Agent) writeStatus() error {
	// Read the fingerprint first: it must not be newer than the state below.
	a.mu.Lock()
	fingerprint := a.applied
	notices := append([]agentstatus.Notice(nil), a.notices...)
	a.mu.Unlock()
	if a.c.BackgroundStatus().Message != "" {
		fingerprint = "" // another process runs the work, so nothing is in force here
	}
	scrub := a.scrubber()
	t := a.c.tunnel.snapshot()
	f := agentstatus.File{
		WrittenAt: time.Now(), Version: a.version, Fingerprint: fingerprint, Notices: notices,
		Tunnel: agentstatus.Tunnel{
			State: string(t.State), PublicURL: scrub(t.PublicURL), Temporary: t.Temporary,
			Message: scrub(t.Message), Downloaded: t.Downloaded, Total: t.Total, HasToken: t.HasToken,
		},
		Backup: agentstatus.Backup(a.c.backup.snapshot()),
		Update: agentstatus.Update(a.c.updater.snapshot()),
	}
	f.Backup.LastError = scrub(f.Backup.LastError)
	f.Backup.SecondaryDetail = scrub(f.Backup.SecondaryDetail)
	f.Backup.ToolsError = scrub(f.Backup.ToolsError)
	f.Backup.Progress.Message = scrub(f.Backup.Progress.Message)
	f.Update.ReleaseNotes = scrub(f.Update.ReleaseNotes)
	f.Update.LastCheckError = scrub(f.Update.LastCheckError)
	f.Update.LastApplyError = scrub(f.Update.LastApplyError)
	f.Update.Progress.Message = scrub(f.Update.Progress.Message)
	return agentstatus.Write(a.layout.AgentStatusFile, f)
}

// applyAgentSettings puts cfg in force. Outside Service mode with an agent the
// work belongs to the Launcher, so the agent idles. ops is taken only to change
// who works or which services are managed: an installation holds it for minutes.
func (c *Coordinator) applyAgentSettings(ctx context.Context, layout workspace.Layout, cfg config.Config, tokenChanged bool) error {
	old := c.Config()
	if !cfg.Tunnel.ExposeStaff {
		c.tunnel.expose.Store(false)
	}
	hasAgent := cfg.ServiceMode.Enabled && cfg.ServiceMode.AgentServiceName != ""
	if svc := c.Services(); svc != nil && hasAgent && old.ServiceMode == cfg.ServiceMode && c.ownsBackground() {
		c.mu.Lock()
		c.cfg = cfg
		c.mu.Unlock()
		svc.UpdateConfig(cfg)
		c.applyToRunningWork(old, cfg, tokenChanged)
		return nil
	}

	if err := c.acquireOps(ctx); err != nil {
		return err
	}
	defer c.releaseOps()
	if !hasAgent {
		if err := c.stopBackground(ctx); err != nil {
			return err
		}
		c.mu.Lock()
		c.cfg = cfg
		c.mu.Unlock()
		return nil
	}

	// Always the Windows services: a child process started here would be a
	// second PostgreSQL or server.
	svc := c.Services()
	if svc == nil || old.ServiceMode != cfg.ServiceMode {
		names := winservice.ResolveNames(brand.Current().AppName, cfg.ServiceMode.PostgresServiceName, cfg.ServiceMode.ServerServiceName, cfg.ServiceMode.AgentServiceName)
		if err := c.attachWindowsServiceManager(layout, cfg, names); err != nil {
			return err
		}
		c.mu.Lock()
		c.mode = ModeControlPanel
		c.mu.Unlock()
	} else {
		c.mu.Lock()
		c.cfg = cfg
		c.mu.Unlock()
		svc.UpdateConfig(cfg)
	}

	if !c.ownsOrAwaitsBackground() {
		c.startBackground(ctx)
		return nil
	}
	if c.ownsBackground() {
		c.applyToRunningWork(old, cfg, tokenChanged)
	}
	return nil
}

// applyToRunningWork brings running background work in line with new settings.
func (c *Coordinator) applyToRunningWork(old, cfg config.Config, tokenChanged bool) {
	connection := func(t config.TunnelConfig) config.TunnelConfig {
		t.ExposeStaff = false // changes without reconnecting
		return t
	}
	if tokenChanged || connection(old.Tunnel) != connection(cfg.Tunnel) {
		c.tunnel.start()
	} else {
		c.tunnel.expose.Store(cfg.Tunnel.ExposeStaff)
	}
	if old.Backup != cfg.Backup {
		c.backup.refresh()
	}
	c.updater.onSettingsApplied(old, cfg)
}
