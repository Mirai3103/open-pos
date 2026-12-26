package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/backup"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/sysnet"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/uninstall"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/winservice"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

var errUninstalling = errors.New("đang gỡ cài đặt, không thể thực hiện thao tác này")

// Uninstalling reports whether an uninstall operation is currently in progress.
func (c *Coordinator) Uninstalling() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.uninstalling
}

var (
	removeFirewallRule = sysnet.RemoveFirewallRuleElevated
	cleanWorkspace     = uninstall.CleanWorkspace
)

func (c *Coordinator) checkUninstallJobsIdle() error {
	bStatus := c.BackupStatus()
	if bStatus.Job != "" || bStatus.Restoring {
		return fmt.Errorf("đang sao lưu hoặc khôi phục dữ liệu, vui lòng chờ hoàn tất trước khi gỡ cài đặt")
	}
	if c.updater.isBusy() {
		return fmt.Errorf("đang tải hoặc cài bản cập nhật, vui lòng chờ hoàn tất trước khi gỡ cài đặt")
	}
	if c.ServiceModeStatus().Switching {
		return fmt.Errorf("đang chuyển chế độ Windows Service, vui lòng chờ hoàn tất trước khi gỡ cài đặt")
	}
	return nil
}

// Uninstall stops all services, releases workspace log handles, removes managed
// workspace files according to opts, disables login auto-start, removes the
// Firewall rule if present, clears Launcher preferences, marks the coordinator
// closed, and invokes HostHooks.OnUninstallComplete.
func (c *Coordinator) Uninstall(ctx context.Context, opts uninstall.Options) (uninstall.Result, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	res, err := c.runUninstall(ctx, opts)
	if err != nil {
		return uninstall.Result{}, err
	}
	if c.hooks.OnUninstallComplete != nil {
		c.hooks.OnUninstallComplete(res)
	}
	return res, nil
}

func (c *Coordinator) runUninstall(ctx context.Context, opts uninstall.Options) (uninstall.Result, error) {
	// Fast-fail before waiting on boot auto-start or ops, and claim uninstalling
	// atomically so concurrent Uninstall calls reject immediately.
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return uninstall.Result{}, errCoordinatorClosed
	}
	if c.uninstalling {
		c.mu.Unlock()
		return uninstall.Result{}, fmt.Errorf("đang gỡ cài đặt, vui lòng chờ hoàn tất")
	}
	layout := c.layout
	c.uninstalling = true
	c.mu.Unlock()
	c.notifyChange()
	defer func() {
		c.mu.Lock()
		c.uninstalling = false
		c.mu.Unlock()
		c.notifyChange()
	}()

	if err := c.checkUninstallJobsIdle(); err != nil {
		return uninstall.Result{}, err
	}
	if err := uninstall.ValidateWorkspaceRoot(layout); err != nil {
		return uninstall.Result{}, err
	}

	// Cancel and wait for boot auto-start BEFORE acquiring c.ops (matching
	// Coordinator.Shutdown lock ordering) so applyStagedAtBoot cannot deadlock
	// waiting on c.ops. Only clear the handles after doneAuto actually closes so
	// a cancelled wait leaves them intact for retry or Shutdown.
	c.mu.Lock()
	cancelAuto := c.autoStartCancel
	doneAuto := c.autoStartDone
	c.mu.Unlock()
	if cancelAuto != nil {
		cancelAuto()
	}
	if doneAuto != nil {
		select {
		case <-doneAuto:
			c.mu.Lock()
			if c.autoStartDone == doneAuto {
				c.autoStartCancel = nil
				c.autoStartDone = nil
			}
			c.mu.Unlock()
		case <-ctx.Done():
			return uninstall.Result{}, ctx.Err()
		}
	}

	if err := c.acquireOps(ctx); err != nil {
		return uninstall.Result{}, err
	}
	defer c.releaseOps()

	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return uninstall.Result{}, errCoordinatorClosed
	}
	layout = c.layout
	cfg := c.cfg
	c.mu.Unlock()

	if err := c.checkUninstallJobsIdle(); err != nil {
		return uninstall.Result{}, err
	}
	if err := uninstall.ValidateWorkspaceRoot(layout); err != nil {
		return uninstall.Result{}, err
	}

	// Held until the managed files are deleted: the lock file is one of them.
	releaseJobs, err := lockShared(layout.JobsLock, backup.ErrBusy)
	if err != nil {
		return uninstall.Result{}, err
	}
	defer releaseJobs()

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
		return uninstall.Result{}, fmt.Errorf("không thể dừng trình kiểm tra cập nhật: %w", err)
	}
	if err := c.backup.stopContext(ctx); err != nil {
		restoreLoops()
		return uninstall.Result{}, fmt.Errorf("không thể dừng trình sao lưu tự động: %w", err)
	}

	svcUninstalledViaCtl := false
	if c.svcMode.supported() {
		names, probe := c.svcMode.probeWorkspaceServices(ctx, layout, cfg)
		if probe.probeErr != nil {
			if c.ServiceModeActive() || (cfg.ServiceMode.Enabled && !errors.Is(probe.probeErr, winservice.ErrUnsupportedPlatform)) {
				restoreLoops()
				return uninstall.Result{}, fmt.Errorf("không thể kiểm tra Windows Service trước khi gỡ cài đặt: %w", probe.probeErr)
			}
		} else if probe.pgMatches || probe.srvMatches {
			exe, exeErr := c.svcMode.exePath()
			if exeErr != nil || strings.TrimSpace(exe) == "" {
				restoreLoops()
				return uninstall.Result{}, errors.New("không xác định được tệp thực thi Launcher")
			}
			// If a local ProcessSupervisor was attached alongside a matching SCM service
			// (partial drift), stop its child processes before detaching. When active in
			// Service Mode, leave Windows Services running until --service-ctl uninstall
			// succeeds so cancelling UAC does not interrupt running services.
			if !c.ServiceModeActive() {
				c.mu.Lock()
				curSvc := c.svc
				c.mu.Unlock()
				if curSvc != nil {
					if err := curSvc.StopAll(ctx); err != nil {
						restoreLoops()
						return uninstall.Result{}, fmt.Errorf("không thể dừng các dịch vụ đang chạy: %w", err)
					}
				}
			}

			// Detach and close supervisor so SCM handles (and log handles) are released
			// before invoking the elevated --service-ctl uninstall helper.
			c.mu.Lock()
			svc := c.svc
			unsub := c.svcUnsub
			c.svc = nil
			c.svcUnsub = nil
			c.mu.Unlock()
			if unsub != nil {
				unsub()
			}
			if svc != nil {
				if err := svc.Close(); err != nil {
					slog.Warn("đóng supervisor trước khi gỡ Windows Service gặp cảnh báo", "error", config.RedactSecrets(err.Error()))
				}
			}

			_, ctlErr := c.svcMode.runCtl(ctx, exe, winservice.CtlRequest{
				Action:          winservice.ActionUninstall,
				DataDir:         layout.Root,
				PostgresService: names.PostgresName,
				ServerService:   names.ServerName,
				AgentService:    names.AgentName,
			})
			if ctlErr != nil {
				_ = c.attachSupervisorContext(context.Background(), layout, cfg)
				restoreLoops()
				return uninstall.Result{}, ctlErr
			}
			svcUninstalledViaCtl = true
			supported := c.svcMode.supported()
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
	}

	if !svcUninstalledViaCtl {
		c.mu.Lock()
		svc := c.svc
		c.mu.Unlock()

		if svc != nil {
			if err := svc.StopAll(ctx); err != nil {
				restoreLoops()
				return uninstall.Result{}, fmt.Errorf("không thể dừng các dịch vụ đang chạy: %w", err)
			}
		}

		// Detach and close supervisor so server.log / postgres.log handles release before deleting logs/.
		c.mu.Lock()
		svc = c.svc
		unsub := c.svcUnsub
		c.svc = nil
		c.svcUnsub = nil
		c.mu.Unlock()
		if unsub != nil {
			unsub()
		}
		if svc != nil {
			if err := svc.Close(); err != nil {
				slog.Warn("đóng supervisor khi gỡ cài đặt gặp cảnh báo", "error", config.RedactSecrets(err.Error()))
			}
		}
	}

	slog.Info("uninstalling launcher", "root", layout.Root, "delete_all_data", opts.DeleteAllData)
	closeWorkspaceLog(layout.LauncherLog)
	releaseJobs()
	c.endBackgroundWait()
	c.releaseOwnership()

	rep, err := cleanWorkspace(layout, opts)
	if err != nil {
		c.notifyChange()
		return uninstall.Result{}, err
	}

	var warnings []string
	if c.hooks.SetOpenAtLogin != nil {
		if err := c.hooks.SetOpenAtLogin(false); err != nil {
			warnings = append(warnings, "không thể tắt tự khởi động cùng Windows: "+err.Error())
		}
	}

	if cfg.Server.Port > 0 {
		if exists, err := checkFirewallRule(ctx, cfg.Server.Port); err == nil && exists {
			if rmErr := removeFirewallRule(cfg.Server.Port); rmErr != nil {
				warnings = append(warnings, "chưa gỡ được quy tắc Windows Firewall: "+rmErr.Error())
			}
		}
	}

	if c.hooks.DeletePref != nil {
		keySet := map[string]struct{}{
			workspace.PrefKeyDataDir: {},
		}
		if c.hooks.PrefKeys != nil {
			for _, k := range c.hooks.PrefKeys() {
				if k != "" {
					keySet[k] = struct{}{}
				}
			}
		}
		keys := make([]string, 0, len(keySet))
		for k := range keySet {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			if err := c.hooks.DeletePref(k); err != nil {
				warnings = append(warnings, fmt.Sprintf("không thể xóa tùy chọn %q: %v", k, err))
			}
		}
	}

	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()

	return uninstall.Result{
		DataDir:        layout.Root,
		DeletedAllData: opts.DeleteAllData,
		RemovedRoot:    rep.RemovedRoot,
		Warnings:       warnings,
	}, nil
}
