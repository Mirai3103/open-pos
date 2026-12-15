package main

import (
	"context"
	_ "embed"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/egoist/mygo"
)

//go:embed resources/icon.png
var appIconPNG []byte

type trayController struct {
	tray      *mygo.Tray
	openPOS   *mygo.MenuItem
	startItem *mygo.MenuItem
	stopItem  *mygo.MenuItem

	syncMu     sync.Mutex
	pending    supervisor.SystemSnapshot
	hasPending bool
	kick       chan struct{}
	stopCh     chan struct{}
	stopOnce   sync.Once
	stopped    atomic.Bool
}

func setupTray(coord *app.Coordinator, showWindow func(), requestQuit func()) *trayController {
	tc := &trayController{
		kick:   make(chan struct{}, 1),
		stopCh: make(chan struct{}),
	}
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{Label: "Mở bảng điều khiển", Click: func(*mygo.MenuItem, *mygo.Window) { showWindow() }},
		{ID: "open-pos", Label: "Mở Open POS (Trình duyệt)", Disabled: true, Click: func(*mygo.MenuItem, *mygo.Window) {
			_ = mygo.Shell.OpenExternal(coord.LocalPOSURL())
		}},
		mygo.Separator(),
		{ID: "start-all", Label: "Khởi động tất cả", Click: func(*mygo.MenuItem, *mygo.Window) {
			if svc := coord.Services(); svc != nil {
				go func() { _ = svc.StartAll(context.Background()) }()
			}
		}},
		{ID: "stop-all", Label: "Dừng tất cả", Disabled: true, Click: func(*mygo.MenuItem, *mygo.Window) {
			if svc := coord.Services(); svc != nil {
				go func() { _ = svc.StopAll(context.Background()) }()
			}
		}},
		mygo.Separator(),
		{Label: "Thoát hẳn Launcher", Click: func(*mygo.MenuItem, *mygo.Window) { requestQuit() }},
	})

	tray, err := mygo.NewTray(mygo.TrayOptions{
		Icon:    appIconPNG,
		ToolTip: "Open POS Launcher",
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
	go tc.syncLoop()
	tc.Sync(coord.Snapshot())
	return tc
}

// Sync queues the latest snapshot for the tray worker. It never blocks the
// caller, so supervisor and coordinator shutdown paths cannot stall on the UI
// thread.
func (tc *trayController) Sync(snap supervisor.SystemSnapshot) {
	if tc == nil || tc.tray == nil || tc.stopped.Load() {
		return
	}
	tc.syncMu.Lock()
	tc.pending = snap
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
			snap, ok := tc.pending, tc.hasPending
			tc.hasPending = false
			tc.syncMu.Unlock()
			if !ok {
				continue
			}
			tc.applySync(snap)
		}
	}
}

func (tc *trayController) applySync(snap supervisor.SystemSnapshot) {
	if tc == nil || tc.tray == nil || tc.stopped.Load() {
		return
	}
	running := snap.Server.State == supervisor.StateRunning && snap.Server.Healthy
	anyRunning := snap.Server.State == supervisor.StateRunning || snap.Postgres.State == supervisor.StateRunning

	tip := "Open POS Launcher — Đã dừng"
	switch {
	case running:
		tip = fmt.Sprintf("Open POS Launcher — Đang chạy (Cổng %d)", snap.Server.Port)
	case snap.Server.State == supervisor.StateError || snap.Postgres.State == supervisor.StateError:
		tip = "Open POS Launcher — Gặp lỗi"
	case snap.Server.State == supervisor.StateStarting || snap.Postgres.State == supervisor.StateStarting:
		tip = "Open POS Launcher — Đang khởi động..."
	}
	tc.tray.SetToolTip(tip)
	if tc.openPOS != nil {
		tc.openPOS.SetEnabled(running)
	}
	if tc.startItem != nil {
		tc.startItem.SetEnabled(!running)
	}
	if tc.stopItem != nil {
		tc.stopItem.SetEnabled(anyRunning)
	}
}
