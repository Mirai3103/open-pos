package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/brand"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	launcherui "github.com/Mirai3103/open-pos/apps/launcher/internal/ui"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/uninstall"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/winservice"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/preferences"
	"github.com/egoist/mygo/ui"
)

func main() {
	newAgent := func(dataDir string) winservice.ManagedProcess {
		return app.NewAgent(dataDir, mygo.App.Version())
	}
	if handled, code := winservice.RunHostCLI(os.Args[1:], newAgent); handled {
		os.Exit(code)
	}
	if handled, code := winservice.RunCtlCLI(os.Args[1:]); handled {
		os.Exit(code)
	}

	autostart := flag.Bool("autostart", false, "start minimized and auto-start services")
	flag.Parse()
	openedAtLogin := *autostart || mygo.App.WasOpenedAtLogin()

	if !mygo.App.RequestSingleInstanceLock() {
		return
	}

	exePath, _ := os.Executable()
	exeDir := filepath.Dir(exePath)

	var mainWin *mygo.Window
	var tc *trayController
	var explicitQuit atomic.Bool
	var quitting atomic.Bool
	var notifiedMinimize atomic.Bool

	coord := app.NewCoordinator(app.HostHooks{
		ExeDir:          exeDir,
		LauncherVersion: mygo.App.Version(),
		GetPref: func(key string) (string, bool) {
			var v string
			ok := preferences.Get(key, &v)
			return v, ok
		},
		SetPref: func(key, val string) error {
			return preferences.Set(key, val)
		},
		DeletePref: func(key string) error {
			return preferences.Delete(key)
		},
		PrefKeys: func() []string {
			return preferences.Keys()
		},
		SetOpenAtLogin: func(enabled bool) error {
			return mygo.App.SetOpenAtLogin(enabled)
		},
		OpenExternal: func(u string) error { return mygo.Shell.OpenExternal(u) },
		OpenPath:     func(p string) error { return mygo.Shell.OpenPath(p) },
		CopyText:     func(t string) { mygo.Clipboard.WriteText(t) },
		Notify: func(title, body string) {
			_ = mygo.NewNotification(mygo.NotificationOptions{Title: title, Body: body}).Show()
		},
		OnUninstallComplete: func(res uninstall.Result) {
			runUninstallComplete(res, uninstallCompleteDeps{
				exePath: exePath,
				markQuit: func() {
					explicitQuit.Store(true)
					quitting.Store(true)
				},
				stopTray: func() {
					if tc != nil {
						tc.Stop()
					}
				},
				isDevExe: uninstall.IsDevExecutable,
				selfDel:  uninstall.ScheduleSelfDelete,
				warn: func(title, detail string) {
					_, _ = mygo.Dialog.Message(mygo.MessageOptions{
						Parent:  mainWin,
						Type:    mygo.MessageWarning,
						Title:   title,
						Message: title,
						Detail:  detail,
					})
				},
				doQuit: func() { mygo.App.Quit() },
			})
		},
	})

	if err := coord.Boot(context.Background(), openedAtLogin); err != nil {
		slog.Error("launcher boot error", "error", err)
	}

	showWindow := func() {
		if mainWin == nil {
			return
		}
		mainWin.Show()
		mainWin.Restore()
		mainWin.Focus()
	}

	mygo.App.OnSecondInstance(func(_ []string, _ string) {
		showWindow()
	})

	mygo.App.OnWindowAllClosed(func() {
		// Keep running in system tray until explicit quit.
	})

	requestQuit := func() {
		runQuitRequest(quitDeps{
			uninstalling:      coord.Uninstalling,
			restoring:         coord.Restoring,
			updating:          coord.Applying,
			serviceModeActive: coord.ServiceModeActive,
			anyRunning: func() bool {
				snap := coord.Snapshot()
				return snap.Server.State == supervisor.StateRunning || snap.Postgres.State == supervisor.StateRunning
			},
			warnUninstalling: func() {
				msg := "Đang gỡ cài đặt " + brand.Current().AppName
				_, _ = mygo.Dialog.Message(mygo.MessageOptions{
					Parent:  mainWin,
					Type:    mygo.MessageWarning,
					Title:   msg,
					Message: msg,
					Detail:  "Vui lòng chờ quá trình gỡ cài đặt hoàn tất trước khi thoát Launcher.",
				})
			},
			warnRestoring: func() {
				_, _ = mygo.Dialog.Message(mygo.MessageOptions{
					Parent:  mainWin,
					Type:    mygo.MessageWarning,
					Title:   "Đang khôi phục dữ liệu",
					Message: "Đang khôi phục dữ liệu",
					Detail:  "Vui lòng chờ quá trình khôi phục hoàn tất trước khi thoát Launcher.",
				})
			},
			warnUpdating: func() {
				msg := "Đang cập nhật " + brand.Current().AppName
				_, _ = mygo.Dialog.Message(mygo.MessageOptions{
					Parent:  mainWin,
					Type:    mygo.MessageWarning,
					Title:   msg,
					Message: msg,
					Detail:  "Vui lòng chờ quá trình cập nhật hoàn tất trước khi thoát Launcher.",
				})
			},
			confirmQuit: func() bool {
				res, err := mygo.Dialog.Message(mygo.MessageOptions{
					Parent:             mainWin,
					Type:               mygo.MessageWarning,
					Message:            fmt.Sprintf("%s đang chạy. Dừng tất cả dịch vụ và thoát?", brand.Current().AppName),
					Detail:             fmt.Sprintf("PostgreSQL và %s Server đang chạy. Thoát hẳn sẽ dừng phục vụ toàn bộ máy bán hàng trong quán.", brand.Current().AppName),
					Buttons:            []string{"Hủy", "Dừng & Thoát"},
					DestructiveButtons: []int{1},
				})
				return err == nil && res.Button == 1
			},
			preStopBackup: coord.PreStopBackup,
			doQuit: func() {
				explicitQuit.Store(true)
				mygo.App.Quit()
			},
		})
	}

	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		if !e.SessionEnding && !explicitQuit.Load() {
			e.PreventDefault()
			requestQuit()
			return
		}
		explicitQuit.Store(true)
		quitting.Store(true)
		if tc != nil {
			tc.Stop()
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := coord.Shutdown(ctx); err != nil {
			slog.Warn("shutdown warning", "error", err)
		}
	})

	mygo.App.WhenReady(func() {
		confirmAction := func(title, message, detail, action string) bool {
			res, err := mygo.Dialog.Message(mygo.MessageOptions{
				Parent: mainWin, Type: mygo.MessageWarning, Title: title, Message: message, Detail: detail,
				Buttons: []string{"Hủy", action}, CancelButton: 0, DestructiveButtons: []int{1},
			})
			return err == nil && res.Button == 1
		}
		dialogs := launcherui.DialogHooks{
			PickDir: func(title string) string {
				paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
					Parent:    mainWin,
					Title:     title,
					Directory: true,
				})
				if err != nil || len(paths) == 0 {
					return ""
				}
				return paths[0]
			},
			PickFile: func(title string, exts []string) string {
				paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
					Parent:  mainWin,
					Title:   title,
					Filters: []mygo.FileFilter{{Name: "Supported Files", Extensions: exts}},
				})
				if err != nil || len(paths) == 0 {
					return ""
				}
				return paths[0]
			},
			Confirm: func(title, message, detail string) bool {
				return confirmAction(title, message, detail, "Tiếp tục")
			},
			ConfirmAction: confirmAction,
		}

		mainWin = mygo.NewWindow(mygo.WindowOptions{
			Title:     brand.Current().WindowTitle,
			Width:     960,
			Height:    640,
			MinWidth:  800,
			MinHeight: 540,
			StateKey:  "main",
			Hidden:    openedAtLogin && coord.Mode() == app.ModeControlPanel,
			Content: ui.View(func() {
				launcherui.AppView(coord, dialogs)
			}),
		})

		mainWin.OnClose(func(e *mygo.CloseEvent) {
			if explicitQuit.Load() {
				return
			}
			if tc == nil || !coord.Config().Behavior.MinimizeToTrayOnClose {
				e.PreventDefault()
				requestQuit()
				return
			}
			e.PreventDefault()
			mainWin.Hide()
			if notifiedMinimize.CompareAndSwap(false, true) {
				_ = mygo.NewNotification(mygo.NotificationOptions{
					Title: fmt.Sprintf("%s vẫn đang chạy ngầm", brand.Current().AppName),
					Body:  fmt.Sprintf("Bấm chuột phải vào biểu tượng %s ở khay hệ thống để mở lại hoặc thoát hẳn.", brand.Current().AppName),
				}).Show()
			}
		})

		tc = setupTray(coord, showWindow, requestQuit)
		coord.Subscribe(func() {
			if quitting.Load() {
				return
			}
			if tc != nil {
				tc.Sync(coord.Snapshot(), coord.BackupStatus(), coord.UpdateStatus())
			}
		})
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

type quitDeps struct {
	uninstalling      func() bool
	restoring         func() bool
	updating          func() bool
	serviceModeActive func() bool
	anyRunning        func() bool
	warnUninstalling  func()
	warnRestoring     func()
	warnUpdating      func()
	confirmQuit       func() bool
	preStopBackup     func(context.Context) error
	doQuit            func()
	spawn             func(func())
}

// runQuitRequest enforces the mid-uninstall, mid-restore, and mid-update quit
// guards, exits immediately in Windows Service Mode, asks confirmation when
// process-mode services are running, and runs the pre-stop backup before exiting.
func runQuitRequest(deps quitDeps) {
	spawn := deps.spawn
	if spawn == nil {
		spawn = func(fn func()) { go fn() }
	}
	if deps.uninstalling != nil && deps.uninstalling() {
		if deps.warnUninstalling != nil {
			spawn(deps.warnUninstalling)
		}
		return
	}
	if deps.updating != nil && deps.updating() {
		if deps.warnUpdating != nil {
			spawn(deps.warnUpdating)
		}
		return
	}
	if deps.restoring != nil && deps.restoring() {
		if deps.warnRestoring != nil {
			spawn(deps.warnRestoring)
		}
		return
	}
	if deps.serviceModeActive != nil && deps.serviceModeActive() {
		deps.doQuit()
		return
	}
	if deps.anyRunning() {
		spawn(func() {
			if !deps.confirmQuit() {
				return
			}
			if deps.uninstalling != nil && deps.uninstalling() {
				if deps.warnUninstalling != nil {
					deps.warnUninstalling()
				}
				return
			}
			if deps.updating != nil && deps.updating() {
				if deps.warnUpdating != nil {
					deps.warnUpdating()
				}
				return
			}
			if deps.restoring != nil && deps.restoring() {
				if deps.warnRestoring != nil {
					deps.warnRestoring()
				}
				return
			}
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
			if err := deps.preStopBackup(ctx); err != nil {
				slog.Warn("pre-stop backup before quit failed", "error", err)
			}
			cancel()
			deps.doQuit()
		})
		return
	}
	deps.doQuit()
}

type uninstallCompleteDeps struct {
	exePath  string
	markQuit func()
	stopTray func()
	isDevExe func(string) bool
	selfDel  func(exePath, removeDirIfEmpty string) error
	warn     func(title, detail string)
	doQuit   func()
}

func runUninstallComplete(res uninstall.Result, deps uninstallCompleteDeps) {
	const warnTitle = "Gỡ cài đặt hoàn tất với lưu ý"

	if deps.markQuit != nil {
		deps.markQuit()
	}
	if deps.stopTray != nil {
		deps.stopTray()
	}

	var warnings []string
	for _, w := range res.Warnings {
		if trimmed := strings.TrimSpace(w); trimmed != "" {
			warnings = append(warnings, "• "+trimmed)
		}
	}
	if len(warnings) > 0 && deps.warn != nil {
		// Show host cleanup warnings BEFORE spawning the post-exit self-delete
		// helper so a slow user dismissal cannot exhaust the helper's wait timer.
		deps.warn(warnTitle, strings.Join(warnings, "\n"))
	}

	isDev := deps.isDevExe
	if isDev == nil {
		isDev = uninstall.IsDevExecutable
	}
	if deps.selfDel != nil && !isDev(deps.exePath) {
		emptyDir := uninstall.ResolveEmptyDirTarget(deps.exePath, res)
		if err := deps.selfDel(deps.exePath, emptyDir); err != nil && deps.warn != nil {
			deps.warn(warnTitle, "• không thể lên lịch tự xóa tệp Launcher: "+err.Error())
		}
	}
	if deps.doQuit != nil {
		deps.doQuit()
	}
}
