package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/brand"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/provision"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/sysnet"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/updater"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/winservice"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

// ErrRestartRequired is returned when network settings change while services
// are running and the caller did not request a restart.
var ErrRestartRequired = errors.New(`cấu hình mạng đã thay đổi khi dịch vụ đang chạy; hãy dùng "Lưu & Khởi động lại dịch vụ" để áp dụng`)

var errCoordinatorClosed = errors.New("launcher đã đóng")

// writeServerEnv is a seam for tests to simulate .env write failures.
var writeServerEnv = config.WriteServerEnv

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

	ops          chan struct{}
	closed       bool
	uninstalling bool

	autoStartCancel context.CancelFunc
	autoStartDone   chan struct{}
	backup          *backupController
	updater         *updateController
	tunnel          *tunnelController
	svcMode         *serviceModeController
	// grantFolder lets the agent account write the second backup folder.
	grantFolder       func(dir, account string) error
	newServiceManager func(layout workspace.Layout, cfg config.Config, onCrash func(string)) (supervisor.ServiceManager, error)
	runManagerCommand func(ctx context.Context, command managerCommand) (managerResult, error)

	isAgent        bool // this process is the background agent
	bg             backgroundState
	noticeMu       sync.Mutex
	now            func() time.Time
	ownerRetry     time.Duration
	watchEvery     time.Duration
	confirmTimeout time.Duration
}

func (c *Coordinator) logFile(layout workspace.Layout) string {
	if c.isAgent {
		return layout.AgentLog
	}
	return layout.LauncherLog
}

func NewCoordinator(hooks HostHooks) *Coordinator {
	c := &Coordinator{
		hooks:             hooks,
		mode:              ModeWizard,
		cfg:               config.Default(),
		subs:              make(map[int]func()),
		ops:               make(chan struct{}, 1),
		runManagerCommand: runManagerProcess,
		now:               time.Now,
		ownerRetry:        defaultOwnerRetry,
		watchEvery:        defaultWatchEvery,
		confirmTimeout:    defaultConfirmLimit,
		newServiceManager: func(layout workspace.Layout, cfg config.Config, onCrash func(string)) (supervisor.ServiceManager, error) {
			return supervisor.NewProcessSupervisor(layout, cfg, onCrash)
		},
	}
	c.backup = newBackupController(c)
	c.updater = newUpdateController(c)
	c.tunnel = newTunnelController(c)
	c.svcMode = newServiceModeController(c)
	c.grantFolder = winservice.GrantFolderChange
	return c
}

func (c *Coordinator) acquireOps(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	select {
	case c.ops <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (c *Coordinator) releaseOps() {
	<-c.ops
}

func (c *Coordinator) isClosed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closed
}

// Boot resolves the persisted workspace and opens it. The auto-start flag only
// takes effect when auto_start_services is enabled in the saved config (spec §6.4).
func (c *Coordinator) Boot(ctx context.Context, _ bool) error {
	if err := c.acquireOps(ctx); err != nil {
		return err
	}
	defer c.releaseOps()
	if c.isClosed() {
		return errCoordinatorClosed
	}

	dir, _ := workspace.ResolvePointer(c.hooks.ExeDir, c.hooks.GetPref)
	if dir == "" {
		c.mu.Lock()
		c.mode = ModeWizard
		c.mu.Unlock()
		slog.Info("boot mode", "mode", string(ModeWizard), "reason", "unconfigured")
		return nil
	}
	insp := workspace.Inspect(dir)
	if !insp.HasExistingInstallation {
		c.mu.Lock()
		c.mode = ModeWizard
		c.mu.Unlock()
		slog.Info("boot mode", "mode", string(ModeWizard), "reason", "no_existing_installation", "root", dir)
		return nil
	}
	layout := workspace.NewLayout(dir)
	recoverable := !insp.HasServerExe && updater.HasRecoverableJournal(layout)
	if !insp.HasPostgresBin || (!insp.HasServerExe && !recoverable) {
		c.mu.Lock()
		c.mode = ModeWizard
		c.layout = layout
		c.mu.Unlock()
		if err := openWorkspaceLog(c.logFile(layout)); err != nil {
			slog.Warn("không mở được launcher.log", "error", config.RedactSecrets(err.Error()))
		}
		slog.Info("boot mode", "mode", string(ModeWizard), "reason", "missing_runtimes", "root", dir)
		return nil
	}
	if err := c.openExistingWorkspaceLocked(ctx, dir); err != nil {
		slog.Error("launcher boot error", "error", config.RedactSecrets(err.Error()))
		return err
	}

	svcModeActive := c.ServiceModeActive()
	agentOwns := c.agentOwns()
	bootSnap := c.Snapshot()
	c.mu.Lock()
	autoStart := c.cfg.Behavior.AutoStartServices && !c.closed
	autoApply := c.cfg.Update.AutoApply && !c.closed && !agentOwns
	if svcModeActive {
		// In Windows Service Mode, never stop or restart an already-running
		// Server service for L3a boot auto_apply; only auto_apply when Stopped.
		if bootSnap.Server.State != supervisor.StateStopped && bootSnap.Server.State != "" {
			autoApply = false
		}
		if bootSnap.Postgres.State == supervisor.StateRunning && bootSnap.Server.State == supervisor.StateRunning {
			autoStart = false
		}
	}
	if autoStart || autoApply {
		var cancel context.CancelFunc
		var autoCtx context.Context
		autoCtx, cancel = context.WithCancel(context.Background())
		done := make(chan struct{})
		c.autoStartCancel = cancel
		c.autoStartDone = done
		go func() {
			defer close(done)
			if c.isClosed() || autoCtx.Err() != nil {
				return
			}
			if autoApply {
				c.updater.applyStagedAtBoot(autoCtx, autoStart)
			}
			if !autoStart || c.isClosed() || autoCtx.Err() != nil {
				return
			}
			svc := c.Services()
			if svc == nil {
				return
			}
			err := svc.StartAll(autoCtx)
			if errors.Is(err, ErrRecoveryPending) && c.hooks.Notify != nil {
				c.hooks.Notify(brand.Current().LauncherName, ErrRecoveryPending.Error())
			}
			if err != nil && !errors.Is(err, supervisor.ErrClosed) && autoCtx.Err() == nil {
				slog.Warn("auto-start services failed", "error", config.RedactSecrets(err.Error()))
			}
		}()
	}
	c.mu.Unlock()
	slog.Info("boot mode", "mode", string(ModeControlPanel), "root", dir, "auto_start", autoStart, "auto_apply", autoApply)
	return nil
}

func (c *Coordinator) OpenExistingWorkspace(ctx context.Context, dir string) error {
	if c.Uninstalling() {
		return errUninstalling
	}
	if err := c.acquireOps(ctx); err != nil {
		return err
	}
	defer c.releaseOps()
	if c.isClosed() {
		return errCoordinatorClosed
	}
	if c.Uninstalling() {
		return errUninstalling
	}
	return c.openExistingWorkspaceLocked(ctx, dir)
}

func (c *Coordinator) openExistingWorkspaceLocked(ctx context.Context, dir string) error {
	layout := workspace.NewLayout(dir)
	cfg, err := config.Load(layout.ConfigFile)
	if err != nil {
		return err
	}
	if c.hooks.SetPref != nil {
		if err := c.hooks.SetPref(workspace.PrefKeyDataDir, layout.Root); err != nil {
			slog.Warn("không lưu được thư mục dữ liệu", "error", config.RedactSecrets(err.Error()))
		}
	}
	if err := c.stopBackground(ctx); err != nil {
		return err
	}
	if err := c.attachSupervisorContext(ctx, layout, cfg); err != nil {
		return err
	}
	c.mu.Lock()
	c.mode = ModeControlPanel
	c.mu.Unlock()
	slog.Info("workspace opened", "root", layout.Root)
	c.notifyChange()
	c.startBackground(ctx)
	// The agent owns recovery, but it looks only once a minute and may be
	// stopped. jobs.lock keeps this from colliding with it.
	if c.agentOwns() && recoveryPending(layout) {
		c.updater.recoverInterrupted(ctx)
	}
	return nil
}

func (c *Coordinator) attachSupervisor(layout workspace.Layout, cfg config.Config) error {
	return c.attachSupervisorContext(context.Background(), layout, cfg)
}

func (c *Coordinator) attachSupervisorContext(ctx context.Context, layout workspace.Layout, cfg config.Config) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if cfg.ServiceMode.Enabled {
		names, probe := c.svcMode.probeWorkspaceServices(ctx, layout, cfg)
		if probe.probeErr == nil && probe.pgMatches && probe.srvMatches {
			return c.attachWindowsServiceManager(layout, cfg, names)
		}
		c.svcMode.setAgentAbsent(c.agentNotInstalled(ctx, cfg))
		slog.Warn("windows service mode drifted; falling back to process supervisor",
			"pg_exists", probe.pgExists,
			"srv_exists", probe.srvExists,
			"pg_matches", probe.pgMatches,
			"srv_matches", probe.srvMatches,
			"error", probeErrString(probe.probeErr),
		)
		return c.attachProcessSupervisor(layout, cfg)
	}
	c.svcMode.setAgentAbsent(false)
	return c.attachProcessSupervisor(layout, cfg)
}

// agentNotInstalled reports whether Windows is sure it has no agent.
func (c *Coordinator) agentNotInstalled(ctx context.Context, cfg config.Config) bool {
	if cfg.ServiceMode.AgentServiceName == "" || !c.svcMode.supported() {
		return false
	}
	scm, err := c.svcMode.openSCM()
	if err != nil {
		return false
	}
	defer scm.Close()
	info, err := scm.Query(ctx, cfg.ServiceMode.AgentServiceName)
	return err == nil && !info.Exists
}

func (c *Coordinator) attachWindowsServiceManager(layout workspace.Layout, cfg config.Config, names winservice.ServiceNames) error {
	mkWin := c.svcMode.newWinManager
	if mkWin == nil {
		mkWin = func(l workspace.Layout, cfg config.Config, names winservice.ServiceNames) (supervisor.ServiceManager, error) {
			return supervisor.NewWindowsServiceManager(l, cfg, names)
		}
	}
	sup, err := mkWin(layout, cfg, names)
	if err != nil {
		return err
	}
	c.svcMode.setAgentAbsent(false)
	if err := openWorkspaceLog(c.logFile(layout)); err != nil {
		_ = sup.Close()
		return fmt.Errorf("không mở được nhật ký launcher: %w", err)
	}

	c.mu.Lock()
	oldUnsub := c.svcUnsub
	oldSvc := c.svc
	c.layout = layout
	c.cfg = cfg
	c.svc = sup
	c.svcUnsub = sup.Subscribe(func(supervisor.SystemSnapshot) { c.notifyChange() })
	c.mu.Unlock()

	if oldUnsub != nil {
		oldUnsub()
	}
	if oldSvc != nil && oldSvc != sup {
		_ = oldSvc.Close()
	}

	supported := c.svcMode.supported()
	shimOutdated := c.svcMode.checkShimOutdated(layout)
	c.svcMode.setStatus(func(st *ServiceModeStatus) {
		st.Supported = supported
		st.Enabled = true
		st.Active = true
		st.Drifted = false
		st.DriftReason = ""
		st.ShimOutdated = shimOutdated
		st.PostgresServiceName = names.PostgresName
		st.ServerServiceName = names.ServerName
		st.LastError = ""
	})
	slog.Info("windows service manager attached", "root", layout.Root, "pg_service", names.PostgresName, "server_service", names.ServerName, "shim_outdated", shimOutdated)
	return nil
}

func (c *Coordinator) attachProcessSupervisor(layout workspace.Layout, cfg config.Config) error {
	mkSvc := c.newServiceManager
	if mkSvc == nil {
		mkSvc = func(l workspace.Layout, cfg config.Config, onCrash func(string)) (supervisor.ServiceManager, error) {
			return supervisor.NewProcessSupervisor(l, cfg, onCrash)
		}
	}
	sup, err := mkSvc(layout, cfg, func(msg string) {
		if c.hooks.Notify != nil {
			c.hooks.Notify(brand.Current().LauncherName, msg)
		}
	})
	if err != nil {
		return err
	}
	if err := openWorkspaceLog(c.logFile(layout)); err != nil {
		_ = sup.Close()
		return fmt.Errorf("không mở được nhật ký launcher: %w", err)
	}

	c.mu.Lock()
	oldUnsub := c.svcUnsub
	oldSvc := c.svc
	c.layout = layout
	c.cfg = cfg
	c.svc = sup
	c.svcUnsub = sup.Subscribe(func(supervisor.SystemSnapshot) { c.notifyChange() })
	c.mu.Unlock()

	if oldUnsub != nil {
		oldUnsub()
	}
	if oldSvc != nil && oldSvc != sup {
		_ = oldSvc.Close()
	}

	supported := c.svcMode.supported()
	if cfg.ServiceMode.Enabled {
		names := winservice.ResolveNames(brand.Current().AppName, cfg.ServiceMode.PostgresServiceName, cfg.ServiceMode.ServerServiceName, cfg.ServiceMode.AgentServiceName)
		c.svcMode.setStatus(func(st *ServiceModeStatus) {
			st.Supported = supported
			st.Enabled = true
			st.Active = false
			st.Drifted = true
			if st.DriftReason == "" {
				st.DriftReason = defaultServiceDriftReason
			}
			st.ShimOutdated = false
			st.PostgresServiceName = names.PostgresName
			st.ServerServiceName = names.ServerName
		})
	} else {
		c.svcMode.setStatus(func(st *ServiceModeStatus) {
			st.Supported = supported
			st.Enabled = false
			st.Active = false
			st.Drifted = false
			st.DriftReason = ""
			st.ShimOutdated = false
			st.PostgresServiceName = ""
			st.ServerServiceName = ""
			st.LastError = ""
		})
	}
	slog.Info("supervisor attached", "root", layout.Root)
	return nil
}

// AttachServiceManager replaces the active service manager (a seam for tests
// and future service-mode integrations).
func (c *Coordinator) AttachServiceManager(svc supervisor.ServiceManager) {
	c.mu.Lock()
	oldUnsub := c.svcUnsub
	oldSvc := c.svc
	c.svc = svc
	c.svcUnsub = nil
	if svc != nil {
		c.svcUnsub = svc.Subscribe(func(supervisor.SystemSnapshot) { c.notifyChange() })
	}
	c.mu.Unlock()
	if oldUnsub != nil {
		oldUnsub()
	}
	if oldSvc != nil && oldSvc != svc {
		_ = oldSvc.Close()
	}
	c.notifyChange()
}

// detachSupervisor leaves the tunnel running: it only needs the server port, and
// answers visitors with a "try again later" page meanwhile.
func (c *Coordinator) detachSupervisor() {
	_ = c.stopJobs(context.Background())
	c.mu.Lock()
	svc := c.svc
	unsub := c.svcUnsub
	layout := c.layout
	c.svc = nil
	c.svcUnsub = nil
	c.mu.Unlock()
	if unsub != nil {
		unsub()
	}
	if svc != nil {
		if err := svc.Close(); err != nil {
			slog.Warn("đóng dịch vụ cũ gặp lỗi", "error", config.RedactSecrets(err.Error()))
		}
	}
	if layout.Root != "" {
		closeWorkspaceLog(c.logFile(layout))
	}
}

func readOldFile(path string) (data []byte, existed bool, err error) {
	raw, err := os.ReadFile(path)
	if err == nil {
		return raw, true, nil
	}
	if os.IsNotExist(err) {
		return nil, false, nil
	}
	return nil, false, err
}

func restoreOldFile(path string, data []byte, existed bool) error {
	if !existed {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	return config.WriteFileAtomic(path, data, 0o644)
}

func networkConfigChanged(oldCfg, newCfg config.Config) bool {
	return oldCfg.Server.Port != newCfg.Server.Port ||
		oldCfg.Postgres.Port != newCfg.Postgres.Port ||
		oldCfg.Server.LANEnabled != newCfg.Server.LANEnabled ||
		oldCfg.Server.LANIP != newCfg.Server.LANIP
}

func snapshotStartingOrRunning(snap supervisor.SystemSnapshot) bool {
	active := func(st supervisor.ServiceState) bool {
		return st == supervisor.StateRunning || st == supervisor.StateStarting
	}
	return active(snap.Server.State) || active(snap.Postgres.State)
}

func (c *Coordinator) ApplySettings(ctx context.Context, newCfg config.Config, restartServices bool) error {
	if c.Uninstalling() {
		return errUninstalling
	}
	if err := c.acquireOps(ctx); err != nil {
		return err
	}
	defer c.releaseOps()
	return c.applySettingsLocked(ctx, newCfg, restartServices)
}

func (c *Coordinator) applySettingsLocked(ctx context.Context, newCfg config.Config, restartServices bool) error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return errCoordinatorClosed
	}
	if c.uninstalling {
		c.mu.Unlock()
		return errUninstalling
	}
	layout := c.layout
	oldCfg := c.cfg
	svc := c.svc
	c.mu.Unlock()

	if layout.Root == "" {
		return fmt.Errorf("chưa có thư mục dữ liệu")
	}
	// Service Mode persistence is exclusively owned by EnableServiceMode/DisableServiceMode;
	// preserve the current config so a stale settings snapshot cannot revert service_mode.
	newCfg.ServiceMode = oldCfg.ServiceMode
	// Likewise the tunnel: a stale snapshot must never reopen the POS to the Internet.
	newCfg.Tunnel = oldCfg.Tunnel
	if err := newCfg.Validate(); err != nil {
		return err
	}

	networkChanged := networkConfigChanged(oldCfg, newCfg)
	if networkChanged && svc != nil && snapshotStartingOrRunning(svc.Snapshot()) && !restartServices {
		return ErrRestartRequired
	}
	if restartServices {
		if err := c.startAllowed(); err != nil {
			return err
		}
	}

	// Validate and preserve the existing DB password before persisting anything so
	// a missing/malformed .env never leaves launcher.json updated with a stale runtime env.
	pw, err := config.ReadDBPassword(layout.ServerEnvFile)
	if err != nil {
		return fmt.Errorf("không thể đọc mật khẩu cơ sở dữ liệu từ tệp .env; vui lòng chạy lại trình thiết lập: %s", config.RedactSecrets(err.Error()))
	}

	openAtLoginChanged := oldCfg.Behavior.OpenAtLogin != newCfg.Behavior.OpenAtLogin
	revertOpenAtLogin := func() {
		if openAtLoginChanged && c.hooks.SetOpenAtLogin != nil {
			_ = c.hooks.SetOpenAtLogin(oldCfg.Behavior.OpenAtLogin)
		}
	}
	if openAtLoginChanged && c.hooks.SetOpenAtLogin != nil {
		if err := c.hooks.SetOpenAtLogin(newCfg.Behavior.OpenAtLogin); err != nil {
			return fmt.Errorf("không thể cập nhật khởi động cùng Windows: %w", err)
		}
	}

	oldCfgBytes, cfgExisted, err := readOldFile(layout.ConfigFile)
	if err != nil {
		revertOpenAtLogin()
		return fmt.Errorf("không thể đọc launcher.json hiện tại: %w", err)
	}
	oldEnvBytes, envExisted, err := readOldFile(layout.ServerEnvFile)
	if err != nil {
		revertOpenAtLogin()
		return fmt.Errorf("không thể đọc tệp .env hiện tại: %s", config.RedactSecrets(err.Error()))
	}

	stopped := false
	restartOldServices := func() {
		if stopped && svc != nil {
			svc.UpdateConfig(oldCfg)
			_ = svc.StartAll(context.Background())
		}
	}

	if restartServices && svc != nil {
		if err := svc.StopAll(ctx); err != nil {
			revertOpenAtLogin()
			return fmt.Errorf("không thể dừng dịch vụ để áp dụng cấu hình mới: %w", err)
		}
		stopped = true
	}

	if err := config.Save(layout.ConfigFile, newCfg); err != nil {
		revertOpenAtLogin()
		restartOldServices()
		return err
	}
	if err := writeServerEnv(layout.ServerEnvFile, newCfg, layout.MediaDir, pw); err != nil {
		_ = restoreOldFile(layout.ConfigFile, oldCfgBytes, cfgExisted)
		_ = restoreOldFile(layout.ServerEnvFile, oldEnvBytes, envExisted)
		revertOpenAtLogin()
		restartOldServices()
		return fmt.Errorf("không thể ghi tệp .env: %s", config.RedactSecrets(err.Error()))
	}

	c.mu.Lock()
	c.cfg = newCfg
	c.mu.Unlock()

	if svc != nil {
		svc.UpdateConfig(newCfg)
		if restartServices {
			if err := svc.StartAll(ctx); err != nil {
				c.notifyChange()
				return fmt.Errorf("không thể khởi động lại dịch vụ trên cổng mới (%s %d, PostgreSQL %d): %w", brand.Current().AppName, newCfg.Server.Port, newCfg.Postgres.Port, err)
			}
		}
	}
	slog.Info("settings applied",
		"restart_services", restartServices,
		"network_changed", networkChanged,
		"server_port", newCfg.Server.Port,
		"postgres_port", newCfg.Postgres.Port,
		"theme", newCfg.UI.Theme,
	)
	c.notifyChange()
	c.updater.onSettingsApplied(oldCfg, newCfg)
	return nil
}

func (c *Coordinator) SwitchDataDir(ctx context.Context, newDir string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if c.Uninstalling() {
		return errUninstalling
	}
	if c.updater.isBusy() {
		return fmt.Errorf("đang cập nhật %s; không thể chuyển thư mục dữ liệu lúc này", brand.Current().AppName)
	}
	if c.Config().ServiceMode.Enabled || c.ServiceModeActive() {
		return errors.New("vui lòng tắt chế độ Windows Service trước khi chuyển thư mục dữ liệu")
	}
	if err := c.acquireOps(ctx); err != nil {
		return err
	}
	defer c.releaseOps()
	if c.isClosed() {
		return errCoordinatorClosed
	}
	if c.Uninstalling() {
		return errUninstalling
	}
	if c.updater.isBusy() {
		return fmt.Errorf("đang cập nhật %s; không thể chuyển thư mục dữ liệu lúc này", brand.Current().AppName)
	}
	if c.Config().ServiceMode.Enabled || c.ServiceModeActive() {
		return errors.New("vui lòng tắt chế độ Windows Service trước khi chuyển thư mục dữ liệu")
	}

	val := workspace.ValidateTarget(newDir)
	if !val.Valid {
		return fmt.Errorf("thư mục dữ liệu không hợp lệ: %s", val.Error)
	}

	updaterActive := c.updater.hasLoop()
	updaterHadStatus := c.updater.hasLocalStatus()
	backupActive := c.backup.hasScheduler()
	restoreLoops := func() {
		if c.isClosed() {
			return
		}
		c.updater.resumeAfterFailedStop(updaterActive, updaterHadStatus)
		if backupActive {
			c.backup.resumeAfterFailedStop()
		}
		c.restartTunnel()
	}

	c.tunnel.stop()
	if err := c.updater.stop(ctx); err != nil {
		restoreLoops()
		return err
	}
	if err := c.backup.stopContext(ctx); err != nil {
		restoreLoops()
		return err
	}
	c.mu.Lock()
	svc := c.svc
	c.mu.Unlock()
	if svc != nil {
		if err := svc.StopAll(ctx); err != nil {
			restoreLoops()
			return fmt.Errorf("không thể dừng dịch vụ trước khi chuyển thư mục: %w", err)
		}
	}
	c.endBackgroundWait()
	c.releaseOwnership() // the lock file is in the directory being left
	c.detachSupervisor()

	newLayout := workspace.NewLayout(newDir)
	insp := workspace.Inspect(newDir)
	recoverable := !insp.HasServerExe && updater.HasRecoverableJournal(newLayout)
	if insp.HasExistingInstallation && insp.HasPostgresBin && (insp.HasServerExe || recoverable) {
		return c.openExistingWorkspaceLocked(ctx, newDir)
	}
	if insp.HasExistingInstallation {
		if c.hooks.SetPref != nil {
			if err := c.hooks.SetPref(workspace.PrefKeyDataDir, newLayout.Root); err != nil {
				slog.Warn("không lưu được thư mục dữ liệu", "error", config.RedactSecrets(err.Error()))
			}
		}
		cfg, err := config.Load(newLayout.ConfigFile)
		if err != nil {
			cfg = config.Default()
		}
		c.mu.Lock()
		c.mode = ModeWizard
		c.layout = newLayout
		c.cfg = cfg
		c.mu.Unlock()
		if err := openWorkspaceLog(c.logFile(newLayout)); err != nil {
			slog.Warn("không mở được launcher.log", "error", config.RedactSecrets(err.Error()))
		}
		slog.Info("switch data dir", "mode", string(ModeWizard), "reason", "missing_runtimes", "root", newLayout.Root)
		c.notifyChange()
		return nil
	}

	if c.hooks.SetPref != nil {
		if err := c.hooks.SetPref(workspace.PrefKeyDataDir, ""); err != nil {
			slog.Warn("không xoá được thư mục dữ liệu cũ", "error", config.RedactSecrets(err.Error()))
		}
	}
	c.mu.Lock()
	c.mode = ModeWizard
	c.layout = newLayout
	c.cfg = config.Default()
	c.mu.Unlock()
	slog.Info("switch data dir", "mode", string(ModeWizard), "reason", "new_workspace", "root", newLayout.Root)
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

// Services is the manager for the UI, the tray and everything that starts the
// POS on someone's behalf.
func (c *Coordinator) Services() supervisor.ServiceManager {
	if svc := c.manager(); svc != nil {
		return guardedServices{ServiceManager: svc, c: c}
	}
	return nil
}

// manager is the unguarded service manager, for the restore and update flows.
func (c *Coordinator) manager() supervisor.ServiceManager {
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
	if ctx == nil {
		ctx = context.Background()
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	c.closed = true
	cancel := c.autoStartCancel
	c.autoStartCancel = nil
	done := c.autoStartDone
	c.autoStartDone = nil
	c.mu.Unlock()

	var errs []error
	c.endBackgroundWait()
	c.tunnel.stop()
	if cancel != nil {
		cancel()
	}
	if done != nil {
		select {
		case <-done:
		case <-ctx.Done():
			errs = append(errs, ctx.Err())
		}
	}
	if err := c.stopBackground(ctx); err != nil {
		errs = append(errs, err)
		c.releaseOwnership()
	}

	opsAcquired := false
	if err := c.acquireOps(ctx); err != nil {
		errs = append(errs, err)
	} else {
		opsAcquired = true
	}
	if opsAcquired {
		defer c.releaseOps()
	}

	keepRunning := c.isAgent || c.ServiceModeActive()

	c.mu.Lock()
	svc := c.svc
	unsub := c.svcUnsub
	c.svc = nil
	c.svcUnsub = nil
	layout := c.layout
	c.mu.Unlock()

	if unsub != nil {
		unsub()
	}
	if svc != nil {
		if !keepRunning {
			stopCtx := ctx
			var stopCancel context.CancelFunc
			if stopCtx.Err() != nil {
				stopCtx, stopCancel = context.WithTimeout(context.Background(), 5*time.Second)
			}
			if stopErr := svc.StopAll(stopCtx); stopErr != nil {
				errs = append(errs, stopErr)
			}
			if stopCancel != nil {
				stopCancel()
			}
		}
		if closeErr := svc.Close(); closeErr != nil {
			errs = append(errs, closeErr)
		}
	}
	slog.Info("launcher shutdown")
	if layout.Root != "" {
		closeWorkspaceLog(c.logFile(layout))
	}
	return errors.Join(errs...)
}
