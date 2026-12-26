package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/backup"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/brand"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/egoist/mygo"
)

//go:embed resources/icon.png
var appIconPNG []byte

type trayController struct {
	tray       *mygo.Tray
	openPOS    *mygo.MenuItem
	backupItem *mygo.MenuItem
	startItem  *mygo.MenuItem
	stopItem   *mygo.MenuItem
	quitItem   *mygo.MenuItem

	syncMu         sync.Mutex
	pending        supervisor.SystemSnapshot
	pendingBackup  app.BackupStatus
	pendingUpdate  app.UpdateStatus
	hasPending     bool
	kick           chan struct{}
	stopCh         chan struct{}
	stopOnce       sync.Once
	stopped        atomic.Bool
	isUninstalling func() bool
	isServiceMode  func() bool
}

func trayQuitLabel(serviceMode bool) string {
	if serviceMode {
		return "Thoát Launcher (giữ dịch vụ chạy ngầm)"
	}
	return "Thoát hẳn Launcher"
}

func setupTray(coord *app.Coordinator, showWindow func(), requestQuit func()) *trayController {
	tc := &trayController{
		kick:           make(chan struct{}, 1),
		stopCh:         make(chan struct{}),
		isUninstalling: coord.Uninstalling,
		isServiceMode:  coord.ServiceModeActive,
	}
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{Label: "Mở bảng điều khiển", Click: func(*mygo.MenuItem, *mygo.Window) { showWindow() }},
		{ID: "open-pos", Label: fmt.Sprintf("Mở %s (Trình duyệt)", brand.Current().AppName), Disabled: true, Click: func(*mygo.MenuItem, *mygo.Window) {
			_ = mygo.Shell.OpenExternal(coord.LocalPOSURL())
		}},
		{ID: "backup-now", Label: "Sao lưu ngay", Disabled: true, Click: func(*mygo.MenuItem, *mygo.Window) {
			go func() {
				if _, err := coord.BackupNow(context.Background()); err != nil && !errors.Is(err, context.Canceled) {
					slog.Warn("tray backup failed", "error", err)
				}
			}()
		}},
		mygo.Separator(),
		{ID: "start-all", Label: "Khởi động tất cả", Click: func(*mygo.MenuItem, *mygo.Window) {
			if coord.Uninstalling() {
				return
			}
			if svc := coord.Services(); svc != nil {
				go func() {
					// The menu has nowhere to show an error, and this refusal needs one.
					err := svc.StartAll(context.Background())
					if notify := coord.Hooks().Notify; notify != nil && errors.Is(err, app.ErrRecoveryPending) {
						notify(brand.Current().LauncherName, err.Error())
					}
				}()
			}
		}},
		{ID: "stop-all", Label: "Dừng tất cả", Disabled: true, Click: func(*mygo.MenuItem, *mygo.Window) {
			if coord.Uninstalling() {
				return
			}
			go func() { _, _ = coord.StopAllServices(context.Background()) }()
		}},
		mygo.Separator(),
		{ID: "quit", Label: trayQuitLabel(coord.ServiceModeActive()), Click: func(*mygo.MenuItem, *mygo.Window) { requestQuit() }},
	})

	tray, err := mygo.NewTray(mygo.TrayOptions{
		Icon:    appIconPNG,
		ToolTip: brand.Current().LauncherName,
		Menu:    menu,
	})
	if err != nil {
		slog.Warn("failed to create system tray", "error", err)
		return nil
	}
	tc.tray = tray
	tc.openPOS = menu.ItemByID("open-pos")
	tc.startItem = menu.ItemByID("start-all")
	tc.stopItem = menu.ItemByID("stop-all")
	tc.backupItem = menu.ItemByID("backup-now")
	tc.quitItem = menu.ItemByID("quit")
	go tc.syncLoop()
	tc.Sync(coord.Snapshot(), coord.BackupStatus(), coord.UpdateStatus())
	return tc
}

// Sync queues the latest snapshot, backup status, and update status for the
// tray worker. It never blocks the caller, so supervisor and coordinator
// shutdown paths cannot stall on the UI thread.
func (tc *trayController) Sync(snap supervisor.SystemSnapshot, st app.BackupStatus, up app.UpdateStatus) {
	if tc == nil || tc.tray == nil || tc.stopped.Load() {
		return
	}
	tc.syncMu.Lock()
	tc.pending, tc.pendingBackup, tc.pendingUpdate = snap, st, up
	tc.hasPending = true
	tc.syncMu.Unlock()
	select {
	case tc.kick <- struct{}{}:
	default:
	}
}

// Stop prevents further tray updates and asks the sync worker to exit.
func (tc *trayController) Stop() {
	if tc == nil {
		return
	}
	tc.stopped.Store(true)
	tc.stopOnce.Do(func() { close(tc.stopCh) })
}

func (tc *trayController) syncLoop() {
	for {
		if tc.stopped.Load() {
			return
		}
		select {
		case <-tc.stopCh:
			return
		case <-tc.kick:
			if tc.stopped.Load() {
				return
			}
			tc.syncMu.Lock()
			snap, st, up, ok := tc.pending, tc.pendingBackup, tc.pendingUpdate, tc.hasPending
			tc.hasPending = false
			tc.syncMu.Unlock()
			if !ok {
				continue
			}
			tc.applySync(snap, st, up)
		}
	}
}

func trayTooltip(snap supervisor.SystemSnapshot, st app.BackupStatus, up app.UpdateStatus) string {
	launcherName := brand.Current().LauncherName
	switch {
	case up.Applying:
		return launcherName + " — Đang cập nhật..."
	case st.Restoring:
		return launcherName + " — Đang khôi phục..."
	case st.ConsecutiveFailures >= backup.FailureNotifyThreshold:
		return launcherName + " — Sao lưu lỗi"
	case snap.Server.State == supervisor.StateRunning && snap.Server.Healthy:
		return fmt.Sprintf("%s — Đang chạy (Cổng %d)", launcherName, snap.Server.Port)
	case snap.Server.State == supervisor.StateError || snap.Postgres.State == supervisor.StateError:
		return launcherName + " — Gặp lỗi"
	case snap.Server.State == supervisor.StateStarting || snap.Postgres.State == supervisor.StateStarting:
		return launcherName + " — Đang khởi động..."
	}
	return launcherName + " — Đã dừng"
}

func (tc *trayController) applySync(snap supervisor.SystemSnapshot, st app.BackupStatus, up app.UpdateStatus) {
	if tc == nil || tc.stopped.Load() {
		return
	}
	running := snap.Server.State == supervisor.StateRunning && snap.Server.Healthy
	anyRunning := snap.Server.State == supervisor.StateRunning || snap.Postgres.State == supervisor.StateRunning
	pgHealthy := snap.Postgres.State == supervisor.StateRunning && snap.Postgres.Healthy
	uninstalling := tc.isUninstalling != nil && tc.isUninstalling()
	serviceMode := tc.isServiceMode != nil && tc.isServiceMode()
	busy := st.Restoring || up.Applying || uninstalling
	if tc.tray != nil {
		if uninstalling {
			tc.tray.SetToolTip(brand.Current().LauncherName + " — Đang gỡ cài đặt...")
		} else {
			tc.tray.SetToolTip(trayTooltip(snap, st, up))
		}
	}
	if tc.openPOS != nil {
		tc.openPOS.SetEnabled(running && !uninstalling)
	}
	if tc.startItem != nil {
		tc.startItem.SetEnabled(!running && !busy)
	}
	if tc.stopItem != nil {
		tc.stopItem.SetEnabled(anyRunning && !busy)
	}
	if tc.backupItem != nil {
		tc.backupItem.SetEnabled(pgHealthy && st.Job == "" && !busy)
	}
	if tc.quitItem != nil {
		tc.quitItem.SetLabel(trayQuitLabel(serviceMode))
	}
}
