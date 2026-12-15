package app

import (
	"context"
	"fmt"
	"sync"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/provision"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/sysnet"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

type Coordinator struct {
	hooks HostHooks

	mu       sync.Mutex
	mode     Mode
	layout   workspace.Layout
	cfg      config.Config
	svc      supervisor.ServiceManager
	svcUnsub func()
	subs     map[int]func()
	nextSub  int
}

func NewCoordinator(hooks HostHooks) *Coordinator {
	return &Coordinator{
		hooks: hooks,
		mode:  ModeWizard,
		cfg:   config.Default(),
		subs:  make(map[int]func()),
	}
}

// Boot resolves the persisted workspace and opens it. The auto-start flag only
// takes effect when auto_start_services is enabled in the saved config (spec §6.4).
func (c *Coordinator) Boot(ctx context.Context, _ bool) error {
	dir, _ := workspace.ResolvePointer(c.hooks.ExeDir, c.hooks.GetPref)
	if dir == "" {
		c.mu.Lock()
		c.mode = ModeWizard
		c.mu.Unlock()
		return nil
	}
	insp := workspace.Inspect(dir)
	if !insp.HasExistingInstallation {
		c.mu.Lock()
		c.mode = ModeWizard
		c.mu.Unlock()
		return nil
	}
	if err := c.OpenExistingWorkspace(ctx, dir); err != nil {
		return err
	}
	if c.Config().Behavior.AutoStartServices {
		go func() {
			_ = c.Services().StartAll(context.Background())
		}()
	}
	return nil
}

func (c *Coordinator) OpenExistingWorkspace(ctx context.Context, dir string) error {
	layout := workspace.NewLayout(dir)
	cfg, err := config.Load(layout.ConfigFile)
	if err != nil {
		return err
	}
	if c.hooks.SetPref != nil {
		_ = c.hooks.SetPref(workspace.PrefKeyDataDir, layout.Root)
	}
	if err := c.attachSupervisor(layout, cfg); err != nil {
		return err
	}
	c.mu.Lock()
	c.mode = ModeControlPanel
	c.mu.Unlock()
	c.notifyChange()
	return nil
}

func (c *Coordinator) attachSupervisor(layout workspace.Layout, cfg config.Config) error {
	sup, err := supervisor.NewProcessSupervisor(layout, cfg, func(msg string) {
		if c.hooks.Notify != nil {
			c.hooks.Notify("Open POS Launcher", msg)
		}
	})
	if err != nil {
		return err
	}

	c.mu.Lock()
	if c.svcUnsub != nil {
		c.svcUnsub()
	}
	if c.svc != nil {
		_ = c.svc.Close()
	}
	c.layout = layout
	c.cfg = cfg
	c.svc = sup
	c.svcUnsub = sup.Subscribe(func(supervisor.SystemSnapshot) { c.notifyChange() })
	c.mu.Unlock()
	return nil
}

func (c *Coordinator) ApplySettings(ctx context.Context, newCfg config.Config, restartServices bool) error {
	c.mu.Lock()
	layout := c.layout
	oldCfg := c.cfg
	svc := c.svc
	c.mu.Unlock()

	// Validate and preserve the existing DB password before persisting anything so
	// a missing/malformed .env never leaves launcher.json updated with a stale runtime env.
	pw, err := config.ReadDBPassword(layout.ServerEnvFile)
	if err != nil {
		return fmt.Errorf("không thể đọc mật khẩu cơ sở dữ liệu từ tệp .env; vui lòng chạy lại trình thiết lập: %s", config.RedactSecrets(err.Error()))
	}
	if err := config.Save(layout.ConfigFile, newCfg); err != nil {
		return err
	}
	if err := config.WriteServerEnv(layout.ServerEnvFile, newCfg, layout.MediaDir, pw); err != nil {
		return err
	}
	if c.hooks.SetOpenAtLogin != nil && oldCfg.Behavior.OpenAtLogin != newCfg.Behavior.OpenAtLogin {
		_ = c.hooks.SetOpenAtLogin(newCfg.Behavior.OpenAtLogin)
	}

	c.mu.Lock()
	c.cfg = newCfg
	c.mu.Unlock()
	if svc != nil {
		svc.UpdateConfig(newCfg)
		if restartServices {
			if err := svc.StopAll(ctx); err != nil {
				return err
			}
			if err := svc.StartAll(ctx); err != nil {
				return err
			}
		}
	}
	c.notifyChange()
	return nil
}

func (c *Coordinator) SwitchDataDir(ctx context.Context, newDir string) error {
	if svc := c.Services(); svc != nil {
		_ = svc.StopAll(ctx)
	}
	if workspace.Inspect(newDir).HasExistingInstallation {
		return c.OpenExistingWorkspace(ctx, newDir)
	}
	if c.hooks.SetPref != nil {
		_ = c.hooks.SetPref(workspace.PrefKeyDataDir, "")
	}
	c.mu.Lock()
	c.mode = ModeWizard
	c.layout = workspace.NewLayout(newDir)
	c.mu.Unlock()
	c.notifyChange()
	return nil
}

func (c *Coordinator) Mode() Mode {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.mode
}

func (c *Coordinator) Layout() workspace.Layout {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.layout
}

func (c *Coordinator) Config() config.Config {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cfg
}

func (c *Coordinator) Services() supervisor.ServiceManager {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.svc
}

func (c *Coordinator) Snapshot() supervisor.SystemSnapshot {
	if svc := c.Services(); svc != nil {
		return svc.Snapshot()
	}
	cfg := c.Config()
	return supervisor.SystemSnapshot{
		Postgres: supervisor.ServiceStatus{ID: supervisor.ServicePostgres, State: supervisor.StateStopped, Port: cfg.Postgres.Port},
		Server:   supervisor.ServiceStatus{ID: supervisor.ServiceServer, State: supervisor.StateStopped, Port: cfg.Server.Port},
	}
}

func (c *Coordinator) Hooks() HostHooks { return c.hooks }

func (c *Coordinator) DetectComponents(dir string) provision.Detection {
	return provision.Detect(workspace.NewLayout(dir), c.hooks.ExeDir)
}

func (c *Coordinator) FirewallStatus(ctx context.Context) bool {
	ok, _ := sysnet.CheckFirewallRule(ctx, c.Config().Server.Port)
	return ok
}

func (c *Coordinator) OpenFirewall() error {
	return sysnet.OpenFirewallRuleElevated(c.Config().Server.Port)
}

func (c *Coordinator) LocalPOSURL() string {
	return fmt.Sprintf("http://127.0.0.1:%d", c.Config().Server.Port)
}

func (c *Coordinator) LocalGuestURL() string {
	return fmt.Sprintf("http://127.0.0.1:%d/guest/", c.Config().Server.Port)
}

func (c *Coordinator) Subscribe(fn func()) func() {
	c.mu.Lock()
	id := c.nextSub
	c.nextSub++
	c.subs[id] = fn
	c.mu.Unlock()
	return func() {
		c.mu.Lock()
		delete(c.subs, id)
		c.mu.Unlock()
	}
}

func (c *Coordinator) notifyChange() {
	c.mu.Lock()
	subs := make([]func(), 0, len(c.subs))
	for _, fn := range c.subs {
		subs = append(subs, fn)
	}
	c.mu.Unlock()
	for _, fn := range subs {
		fn()
	}
}

func (c *Coordinator) Shutdown(ctx context.Context) error {
	c.mu.Lock()
	svc := c.svc
	unsub := c.svcUnsub
	c.svcUnsub = nil
	c.mu.Unlock()
	if unsub != nil {
		unsub()
	}
	if svc == nil {
		return nil
	}
	stopErr := svc.StopAll(ctx)
	closeErr := svc.Close()
	if stopErr != nil {
		return stopErr
	}
	return closeErr
}
