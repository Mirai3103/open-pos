package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/brand"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/tunnel"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/uninstall"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/updater"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/winservice"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

const defaultServiceDriftReason = "Chế độ Windows Service chưa được đăng ký trên máy này (đang chạy tạm chế độ thường)"

type ServiceModeStatus struct {
	Supported           bool
	Enabled             bool
	Active              bool
	Drifted             bool
	DriftReason         string
	ShimOutdated        bool
	Switching           bool
	PostgresServiceName string
	ServerServiceName   string
	AgentServiceName    string
	// AgentMissing means a Service mode installation from before the agent.
	AgentMissing bool
	LastError    string
}

type serviceModeController struct {
	c *Coordinator

	supported     func() bool
	openSCM       func() (winservice.SCMClient, error)
	runCtl        func(ctx context.Context, launcherExe string, req winservice.CtlRequest) (winservice.CtlResult, error)
	newWinManager func(layout workspace.Layout, cfg config.Config, names winservice.ServiceNames) (supervisor.ServiceManager, error)
	exePath       func() (string, error)
	isDevExe      func(string) bool

	mu     sync.Mutex
	status ServiceModeStatus
	// agentAbsent means Service mode drifted and Windows has no agent, so the
	// background work stays in this process.
	agentAbsent bool
}

func newServiceModeController(c *Coordinator) *serviceModeController {
	return &serviceModeController{
		c:         c,
		supported: winservice.IsSupported,
		openSCM:   winservice.OpenSCMReadControl,
		runCtl:    winservice.RunElevatedCtl,
		newWinManager: func(layout workspace.Layout, cfg config.Config, names winservice.ServiceNames) (supervisor.ServiceManager, error) {
			return supervisor.NewWindowsServiceManager(layout, cfg, names)
		},
		exePath:  os.Executable,
		isDevExe: uninstall.IsDevExecutable,
		status: ServiceModeStatus{
			Supported: winservice.IsSupported(),
		},
	}
}

func (s *serviceModeController) snapshot() ServiceModeStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

func (s *serviceModeController) setStatus(mut func(*ServiceModeStatus)) {
	s.mu.Lock()
	mut(&s.status)
	s.mu.Unlock()
	s.c.notifyChange()
}

type scmProbeResult struct {
	pgExists   bool
	srvExists  bool
	pgMatches  bool
	srvMatches bool
	pgRunning  bool
	srvRunning bool
	probeErr   error
}

func probeErrString(err error) string {
	if err == nil {
		return ""
	}
	return config.RedactSecrets(err.Error())
}

func (s *serviceModeController) probeWorkspaceServices(ctx context.Context, layout workspace.Layout, cfg config.Config) (winservice.ServiceNames, scmProbeResult) {
	names := winservice.ResolveNames(brand.Current().AppName, cfg.ServiceMode.PostgresServiceName, cfg.ServiceMode.ServerServiceName, cfg.ServiceMode.AgentServiceName)
	if !s.supported() {
		return names, scmProbeResult{probeErr: winservice.ErrUnsupportedPlatform}
	}
	scm, err := s.openSCM()
	if err != nil {
		return names, scmProbeResult{probeErr: err}
	}
	defer scm.Close()

	pgInfo, pgErr := scm.Query(ctx, names.PostgresName)
	srvInfo, srvErr := scm.Query(ctx, names.ServerName)
	if pgErr != nil {
		return names, scmProbeResult{probeErr: pgErr}
	}
	if srvErr != nil {
		return names, scmProbeResult{probeErr: srvErr}
	}
	return names, scmProbeResult{
		pgExists:   pgInfo.Exists,
		srvExists:  srvInfo.Exists,
		pgMatches:  pgInfo.Exists && winservice.MatchesWorkspaceBinaryPath(pgInfo.BinaryPathName, layout.ServiceExe, winservice.RolePostgres, layout.Root),
		srvMatches: srvInfo.Exists && winservice.MatchesWorkspaceBinaryPath(srvInfo.BinaryPathName, layout.ServiceExe, winservice.RoleServer, layout.Root),
		pgRunning:  pgInfo.Exists && pgInfo.State == winservice.StateRunning,
		srvRunning: srvInfo.Exists && srvInfo.State == winservice.StateRunning,
	}
}

func (s *serviceModeController) checkShimOutdated(layout workspace.Layout) bool {
	if !updater.IsReleaseVersion(s.c.LauncherVersion()) {
		return false
	}
	exe, err := s.exePath()
	if err != nil || strings.TrimSpace(exe) == "" || s.isDevExe(exe) {
		return false
	}
	match, err := winservice.FilesSHA256Match(exe, layout.ServiceExe)
	if err != nil {
		return true
	}
	return !match
}

func (c *Coordinator) ServiceModeStatus() ServiceModeStatus {
	st := c.svcMode.snapshot()
	if st.Enabled {
		st.AgentServiceName = c.Config().ServiceMode.AgentServiceName
		st.AgentMissing = !st.Drifted && st.AgentServiceName == ""
	}
	return st
}

func (s *serviceModeController) setAgentAbsent(absent bool) {
	s.mu.Lock()
	s.agentAbsent = absent
	s.mu.Unlock()
}

func (s *serviceModeController) isAgentAbsent() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.agentAbsent
}

// StartAgent starts the background agent service.
func (c *Coordinator) StartAgent(ctx context.Context) error {
	return c.controlAgent(ctx, winservice.SCMClient.Start)
}

// StopAgent stops the background agent service: the way to close Internet
// access when the agent does not answer.
// Windows only accepts the request here, and the tunnel is open until the
// service has stopped, so an unfinished stop is ErrAgentUnconfirmed.
func (c *Coordinator) StopAgent(ctx context.Context) error {
	if err := c.controlAgent(ctx, winservice.SCMClient.Stop); err != nil {
		return err
	}
	deadline := time.Now().Add(c.confirmTimeout)
	for !c.agentStopped() {
		if time.Now().After(deadline) {
			return ErrAgentUnconfirmed
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(confirmPoll):
		}
	}
	c.notifyChange()
	return nil
}

func (c *Coordinator) controlAgent(ctx context.Context, do func(winservice.SCMClient, context.Context, string) error) error {
	name := c.Config().ServiceMode.AgentServiceName
	if name == "" {
		return winservice.ErrServiceNotInstalled
	}
	scm, err := c.svcMode.openSCM()
	if err != nil {
		return err
	}
	defer scm.Close()
	err = do(scm, ctx, name)
	c.notifyChange()
	return err
}

func (c *Coordinator) ServiceModeActive() bool {
	return c.svcMode.snapshot().Active
}

func (c *Coordinator) checkServiceModeSwitchIdle() error {
	bStatus := c.BackupStatus()
	if bStatus.Job != "" || bStatus.Restoring {
		return errors.New("đang sao lưu hoặc khôi phục dữ liệu, vui lòng chờ hoàn tất trước khi đổi chế độ dịch vụ")
	}
	// UpdateStatus includes an installation the agent is running.
	if u := c.UpdateStatus(); c.updater.isBusy() || u.Staging || u.Applying {
		return errors.New("đang tải hoặc cài bản cập nhật, vui lòng chờ hoàn tất trước khi đổi chế độ dịch vụ")
	}
	if c.Uninstalling() {
		return errUninstalling
	}
	return nil
}

func (c *Coordinator) clearDriftedServiceModeConfig(layout workspace.Layout, cfg config.Config) error {
	nextCfg := cfg
	nextCfg.ServiceMode = config.ServiceModeConfig{Enabled: false}
	if err := config.Save(layout.ConfigFile, nextCfg); err != nil {
		c.svcMode.setStatus(func(cur *ServiceModeStatus) { cur.LastError = config.RedactSecrets(err.Error()) })
		return err
	}
	c.mu.Lock()
	c.cfg = nextCfg
	svc := c.svc
	c.mu.Unlock()
	if svc != nil {
		svc.UpdateConfig(nextCfg)
	}
	c.svcMode.setAgentAbsent(false)
	supported := c.svcMode.supported()
	c.svcMode.setStatus(func(cur *ServiceModeStatus) {
		cur.Supported = supported
		cur.Enabled = false
		cur.Active = false
		cur.Drifted = false
		cur.DriftReason = ""
		cur.ShimOutdated = false
		cur.PostgresServiceName = ""
		cur.ServerServiceName = ""
		cur.LastError = ""
	})
	c.rescopeToken(tunnel.ScopeUser)
	c.startBackground(context.Background())
	return nil
}

func (c *Coordinator) EnableServiceMode(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if !c.svcMode.supported() {
		return winservice.ErrUnsupportedPlatform
	}
	if err := c.checkServiceModeSwitchIdle(); err != nil {
		return err
	}
	exe, err := c.svcMode.exePath()
	if err != nil || strings.TrimSpace(exe) == "" {
		return errors.New("không xác định được tệp thực thi Launcher")
	}
	if c.svcMode.isDevExe(exe) {
		return errors.New("chế độ Windows Service cần chạy từ bản dựng open-pos-launcher.exe (không hỗ trợ go run)")
	}

	if err := c.acquireOps(ctx); err != nil {
		return err
	}
	defer c.releaseOps()
	if c.isClosed() {
		return errCoordinatorClosed
	}
	if err := c.checkServiceModeSwitchIdle(); err != nil {
		return err
	}
	layout, cfg := c.Layout(), c.Config()
	if layout.Root == "" {
		return errors.New("chưa có thư mục dữ liệu")
	}

	c.svcMode.setStatus(func(st *ServiceModeStatus) {
		st.Switching = true
		st.LastError = ""
	})
	defer c.svcMode.setStatus(func(st *ServiceModeStatus) { st.Switching = false })

	snap := c.Snapshot()
	wasRunning := snap.Postgres.State == supervisor.StateRunning || snap.Server.State == supervisor.StateRunning
	wasActive := c.ServiceModeActive()
	names := winservice.ResolveNames(brand.Current().AppName, cfg.ServiceMode.PostgresServiceName, cfg.ServiceMode.ServerServiceName, cfg.ServiceMode.AgentServiceName)

	// Stop everything here first; startBackground then decides who continues:
	// this process, or the agent.
	restartLoops := func() { c.startBackground(context.Background()) }
	if err := c.stopForSwitch(ctx); err != nil {
		c.svcMode.setStatus(func(st *ServiceModeStatus) { st.LastError = config.RedactSecrets(err.Error()) })
		return fmt.Errorf("không thể dừng tác vụ nền trước khi bật Windows Service: %w", err)
	}

	if svc := c.Services(); svc != nil {
		if err := svc.StopAll(ctx); err != nil {
			restartLoops()
			c.svcMode.setStatus(func(st *ServiceModeStatus) { st.LastError = config.RedactSecrets(err.Error()) })
			return fmt.Errorf("không thể dừng dịch vụ hiện tại trước khi bật Windows Service: %w", err)
		}
	}
	c.detachSupervisor()

	res, ctlErr := c.svcMode.runCtl(ctx, exe, winservice.CtlRequest{
		Action:          winservice.ActionInstall,
		DataDir:         layout.Root,
		SourceExe:       exe,
		PostgresService: names.PostgresName,
		ServerService:   names.ServerName,
		AgentService:    names.AgentName,
	})
	if ctlErr != nil {
		// Rollback: re-attach previous supervisor and restart if services were running.
		var attachErr error
		if wasActive {
			attachErr = c.attachWindowsServiceManager(layout, cfg, names)
		} else {
			attachErr = c.attachProcessSupervisor(layout, cfg)
		}
		if attachErr == nil && wasRunning {
			if svc := c.Services(); svc != nil {
				_ = svc.StartAll(context.Background())
			}
		}
		restartLoops()
		if !errors.Is(ctlErr, winservice.ErrElevationCancelled) {
			c.svcMode.setStatus(func(st *ServiceModeStatus) { st.LastError = config.RedactSecrets(ctlErr.Error()) })
		}
		return ctlErr
	}

	pgName := strings.TrimSpace(res.PostgresService)
	if pgName == "" {
		pgName = names.PostgresName
	}
	srvName := strings.TrimSpace(res.ServerService)
	if srvName == "" {
		srvName = names.ServerName
	}
	nextCfg := cfg
	nextCfg.ServiceMode = config.ServiceModeConfig{
		Enabled:             true,
		PostgresServiceName: pgName,
		ServerServiceName:   srvName,
		AgentServiceName:    strings.TrimSpace(res.AgentService),
	}
	// The folder is locked down now, so the agent's copy can be written.
	if nextCfg.ServiceMode.AgentServiceName != "" {
		c.rescopeToken(tunnel.ScopeMachine)
	}
	if err := config.Save(layout.ConfigFile, nextCfg); err != nil {
		c.rescopeToken(tunnel.ScopeUser)
		if wasActive {
			_ = c.attachWindowsServiceManager(layout, cfg, names)
		} else {
			_ = c.attachProcessSupervisor(layout, cfg)
		}
		restartLoops()
		c.svcMode.setStatus(func(st *ServiceModeStatus) { st.LastError = config.RedactSecrets(err.Error()) })
		return fmt.Errorf("lưu cấu hình Windows Service thất bại: %w", err)
	}

	installedNames := winservice.ResolveNames(brand.Current().AppName, pgName, srvName, nextCfg.ServiceMode.AgentServiceName)
	if err := c.attachWindowsServiceManager(layout, nextCfg, installedNames); err != nil {
		if fallbackErr := c.attachProcessSupervisor(layout, nextCfg); fallbackErr != nil {
			c.mu.Lock()
			c.cfg = nextCfg
			c.mu.Unlock()
			supported := c.svcMode.supported()
			c.svcMode.setStatus(func(st *ServiceModeStatus) {
				st.Supported = supported
				st.Enabled = true
				st.Active = false
				st.Drifted = true
				st.DriftReason = defaultServiceDriftReason
				st.ShimOutdated = false
				st.PostgresServiceName = installedNames.PostgresName
				st.ServerServiceName = installedNames.ServerName
			})
		}
		c.startAgentAfterSwitch(ctx)
		restartLoops()
		c.svcMode.setStatus(func(st *ServiceModeStatus) { st.LastError = config.RedactSecrets(err.Error()) })
		return err
	}
	// The POS services come up first, then whoever does the background work.
	defer func() {
		c.startAgentAfterSwitch(ctx)
		restartLoops()
	}()
	if svc := c.Services(); svc != nil {
		if err := svc.StartAll(ctx); err != nil {
			slog.Warn("khởi động Windows Service ngay sau khi đăng ký gặp lỗi", "error", config.RedactSecrets(err.Error()))
			c.svcMode.setStatus(func(st *ServiceModeStatus) { st.LastError = config.RedactSecrets(err.Error()) })
			return err
		}
	}
	return nil
}

func (c *Coordinator) DisableServiceMode(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := c.checkServiceModeSwitchIdle(); err != nil {
		return err
	}
	if err := c.acquireOps(ctx); err != nil {
		return err
	}
	defer c.releaseOps()
	if c.isClosed() {
		return errCoordinatorClosed
	}
	if err := c.checkServiceModeSwitchIdle(); err != nil {
		return err
	}
	layout, cfg := c.Layout(), c.Config()
	if layout.Root == "" {
		return errors.New("chưa có thư mục dữ liệu")
	}

	c.svcMode.setStatus(func(st *ServiceModeStatus) {
		st.Switching = true
		st.LastError = ""
	})
	defer c.svcMode.setStatus(func(st *ServiceModeStatus) { st.Switching = false })

	st := c.ServiceModeStatus()
	names, probe := c.svcMode.probeWorkspaceServices(ctx, layout, cfg)

	if probe.probeErr != nil {
		if st.Drifted && errors.Is(probe.probeErr, winservice.ErrUnsupportedPlatform) {
			return c.clearDriftedServiceModeConfig(layout, cfg)
		}
		c.svcMode.setStatus(func(cur *ServiceModeStatus) { cur.LastError = config.RedactSecrets(probe.probeErr.Error()) })
		return fmt.Errorf("không thể kiểm tra trạng thái Windows Service: %w", probe.probeErr)
	}

	// Drift with zero SCM services matching this workspace (including when a foreign
	// installation owns the same service name): clear config directly with zero UAC.
	if st.Drifted && !probe.pgMatches && !probe.srvMatches {
		return c.clearDriftedServiceModeConfig(layout, cfg)
	}

	if !cfg.ServiceMode.Enabled && !st.Active && !probe.pgMatches && !probe.srvMatches {
		supported := c.svcMode.supported()
		c.svcMode.setStatus(func(cur *ServiceModeStatus) {
			cur.Supported = supported
			cur.Enabled = false
			cur.Active = false
			cur.Drifted = false
			cur.DriftReason = ""
			cur.ShimOutdated = false
			cur.PostgresServiceName = ""
			cur.ServerServiceName = ""
			cur.LastError = ""
		})
		return nil
	}

	exe, err := c.svcMode.exePath()
	if err != nil || strings.TrimSpace(exe) == "" {
		return errors.New("không xác định được tệp thực thi Launcher")
	}

	snap := c.Snapshot()
	wasRunning := snap.Postgres.State == supervisor.StateRunning || snap.Server.State == supervisor.StateRunning

	restartLoops := func() { c.startBackground(context.Background()) }
	if err := c.stopForSwitch(ctx); err != nil {
		c.svcMode.setStatus(func(cur *ServiceModeStatus) { cur.LastError = config.RedactSecrets(err.Error()) })
		return fmt.Errorf("không thể dừng tác vụ nền trước khi tắt Windows Service: %w", err)
	}

	if svc := c.Services(); svc != nil {
		if err := svc.StopAll(ctx); err != nil {
			slog.Warn("dừng Windows Service trước khi gỡ gặp cảnh báo", "error", config.RedactSecrets(err.Error()))
		}
	}
	c.detachSupervisor()

	_, ctlErr := c.svcMode.runCtl(ctx, exe, winservice.CtlRequest{
		Action:          winservice.ActionUninstall,
		DataDir:         layout.Root,
		PostgresService: names.PostgresName,
		ServerService:   names.ServerName,
		AgentService:    names.AgentName,
	})
	if ctlErr != nil {
		// Rollback: re-attach previous supervisor.
		var attachErr error
		if st.Active {
			attachErr = c.attachWindowsServiceManager(layout, cfg, names)
		} else {
			attachErr = c.attachProcessSupervisor(layout, cfg)
		}
		if attachErr == nil && wasRunning {
			if svc := c.Services(); svc != nil {
				_ = svc.StartAll(context.Background())
			}
		}
		restartLoops()
		if !errors.Is(ctlErr, winservice.ErrElevationCancelled) {
			c.svcMode.setStatus(func(cur *ServiceModeStatus) { cur.LastError = config.RedactSecrets(ctlErr.Error()) })
		}
		return ctlErr
	}

	// The agent is gone: the token goes back to this account only.
	c.rescopeToken(tunnel.ScopeUser)
	nextCfg := cfg
	nextCfg.ServiceMode = config.ServiceModeConfig{Enabled: false}
	if err := config.Save(layout.ConfigFile, nextCfg); err != nil {
		_ = c.attachProcessSupervisor(layout, cfg)
		restartLoops()
		c.svcMode.setStatus(func(cur *ServiceModeStatus) { cur.LastError = config.RedactSecrets(err.Error()) })
		return err
	}
	if err := c.attachProcessSupervisor(layout, nextCfg); err != nil {
		c.mu.Lock()
		c.cfg = nextCfg
		c.mu.Unlock()
		supported := c.svcMode.supported()
		c.svcMode.setStatus(func(cur *ServiceModeStatus) {
			cur.Supported = supported
			cur.Enabled = false
			cur.Active = false
			cur.Drifted = false
			cur.DriftReason = ""
			cur.ShimOutdated = false
			cur.PostgresServiceName = ""
			cur.ServerServiceName = ""
			cur.LastError = config.RedactSecrets(err.Error())
		})
		restartLoops()
		return err
	}
	defer restartLoops()
	if wasRunning {
		if svc := c.Services(); svc != nil {
			if err := svc.StartAll(ctx); err != nil {
				slog.Warn("khởi động lại dịch vụ sau khi tắt Windows Service gặp cảnh báo", "error", config.RedactSecrets(err.Error()))
			}
		}
	}
	return nil
}

func (c *Coordinator) SyncServiceShim(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if !c.ServiceModeActive() {
		return winservice.ErrServiceNotInstalled
	}
	if err := c.checkServiceModeSwitchIdle(); err != nil {
		return err
	}
	exe, err := c.svcMode.exePath()
	if err != nil || strings.TrimSpace(exe) == "" {
		return errors.New("không xác định được tệp thực thi Launcher")
	}
	if err := c.acquireOps(ctx); err != nil {
		return err
	}
	defer c.releaseOps()
	if c.isClosed() {
		return errCoordinatorClosed
	}
	if !c.ServiceModeActive() {
		return winservice.ErrServiceNotInstalled
	}
	if err := c.checkServiceModeSwitchIdle(); err != nil {
		return err
	}

	c.svcMode.setStatus(func(st *ServiceModeStatus) {
		st.Switching = true
		st.LastError = ""
	})
	defer c.svcMode.setStatus(func(st *ServiceModeStatus) { st.Switching = false })

	layout, cfg := c.Layout(), c.Config()
	names := winservice.ResolveNames(brand.Current().AppName, cfg.ServiceMode.PostgresServiceName, cfg.ServiceMode.ServerServiceName, cfg.ServiceMode.AgentServiceName)
	// An installation without the agent gains one here, and the helper stops the
	// POS services meanwhile: no job may start in this process.
	if err := c.stopForSwitch(ctx); err != nil {
		return fmt.Errorf("không thể dừng tác vụ nền trước khi cập nhật dịch vụ: %w", err)
	}
	defer c.startBackground(context.Background())
	res, err := c.svcMode.runCtl(ctx, exe, winservice.CtlRequest{
		Action:          winservice.ActionSyncShim,
		DataDir:         layout.Root,
		SourceExe:       exe,
		PostgresService: names.PostgresName,
		ServerService:   names.ServerName,
		AgentService:    names.AgentName,
	})
	if err != nil {
		if !errors.Is(err, winservice.ErrElevationCancelled) {
			c.svcMode.setStatus(func(st *ServiceModeStatus) { st.LastError = config.RedactSecrets(err.Error()) })
		}
		return err
	}
	if added := strings.TrimSpace(res.AgentService); added != "" && added != cfg.ServiceMode.AgentServiceName {
		c.rescopeToken(tunnel.ScopeMachine)
		next := cfg
		next.ServiceMode.AgentServiceName = added
		if err := config.Save(layout.ConfigFile, next); err != nil {
			c.rescopeToken(tunnel.ScopeUser)
			c.svcMode.setStatus(func(st *ServiceModeStatus) { st.LastError = config.RedactSecrets(err.Error()) })
			return fmt.Errorf("lưu cấu hình Windows Service thất bại: %w", err)
		}
		c.mu.Lock()
		c.cfg.ServiceMode = next.ServiceMode
		c.mu.Unlock()
		c.startAgentAfterSwitch(ctx)
	}
	c.svcMode.setStatus(func(st *ServiceModeStatus) {
		st.ShimOutdated = false
		st.LastError = ""
	})
	return nil
}

// startAgentAfterSwitch starts a newly registered agent. A failure is not one of
// the switch: the screens report a stopped agent and offer to start it.
func (c *Coordinator) startAgentAfterSwitch(ctx context.Context) {
	if !c.agentOwns() {
		return
	}
	// The agent takes the owner lock as soon as it starts.
	c.releaseOwnership()
	if err := c.StartAgent(ctx); err != nil {
		slog.Warn("không khởi động được dịch vụ nền", "error", config.RedactSecrets(err.Error()))
		c.svcMode.setStatus(func(st *ServiceModeStatus) { st.LastError = config.RedactSecrets(err.Error()) })
	}
}
