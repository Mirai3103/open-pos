package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/brand"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	launcherui "github.com/Mirai3103/open-pos/apps/launcher/internal/ui"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/uninstall"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestRootAppView_FirstRunWizardMountsCleanly(t *testing.T) {
	coord := app.NewCoordinator(app.HostHooks{
		ExeDir:  t.TempDir(),
		GetPref: func(string) (string, bool) { return "", false },
	})
	tt := ui.NewTester(func() {
		launcherui.AppView(coord, launcherui.DialogHooks{})
	}, 960, 640)

	if !tt.HasText("Thiết lập " + brand.Current().LauncherName) {
		t.Fatalf("expected Wizard title, texts=%q", tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if se := tt.StaticEffects(); len(se) > 0 {
		t.Errorf("static effects: %v", se)
	}
	if ow := tt.OwnedWrites(); len(ow) > 0 {
		t.Errorf("owned writes: %v", ow)
	}
}

func TestTrayTooltip(t *testing.T) {
	running := supervisor.SystemSnapshot{Server: supervisor.ServiceStatus{State: supervisor.StateRunning, Healthy: true, Port: 8080}}
	launcherName := brand.Current().LauncherName
	cases := []struct {
		name string
		snap supervisor.SystemSnapshot
		st   app.BackupStatus
		want string
	}{
		{"running", running, app.BackupStatus{}, launcherName + " — Đang chạy (Cổng 8080)"},
		{"restoring wins", running, app.BackupStatus{Restoring: true}, launcherName + " — Đang khôi phục..."},
		{"backup failing", running, app.BackupStatus{ConsecutiveFailures: 3}, launcherName + " — Sao lưu lỗi"},
		{"stopped", supervisor.SystemSnapshot{}, app.BackupStatus{}, launcherName + " — Đã dừng"},
	}
	for _, tc := range cases {
		if got := trayTooltip(tc.snap, tc.st, app.UpdateStatus{}); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestRunQuitRequest(t *testing.T) {
	syncSpawn := func(fn func()) { fn() }

	t.Run("restoring blocks quit and warns", func(t *testing.T) {
		var warned, confirmed, backedUp, quit bool
		runQuitRequest(quitDeps{
			restoring:     func() bool { return true },
			anyRunning:    func() bool { return true },
			warnRestoring: func() { warned = true },
			confirmQuit:   func() bool { confirmed = true; return true },
			preStopBackup: func(context.Context) error { backedUp = true; return nil },
			doQuit:        func() { quit = true },
			spawn:         syncSpawn,
		})
		if !warned || confirmed || backedUp || quit {
			t.Fatalf("unexpected calls: warned=%v confirmed=%v backedUp=%v quit=%v", warned, confirmed, backedUp, quit)
		}
	})

	t.Run("stopped services quit immediately", func(t *testing.T) {
		var warned, confirmed, backedUp, quit bool
		runQuitRequest(quitDeps{
			restoring:     func() bool { return false },
			anyRunning:    func() bool { return false },
			warnRestoring: func() { warned = true },
			confirmQuit:   func() bool { confirmed = true; return true },
			preStopBackup: func(context.Context) error { backedUp = true; return nil },
			doQuit:        func() { quit = true },
			spawn:         syncSpawn,
		})
		if warned || confirmed || backedUp || !quit {
			t.Fatalf("unexpected calls: warned=%v confirmed=%v backedUp=%v quit=%v", warned, confirmed, backedUp, quit)
		}
	})

	t.Run("cancelled confirm does not backup or quit", func(t *testing.T) {
		var backedUp, quit bool
		runQuitRequest(quitDeps{
			restoring:     func() bool { return false },
			anyRunning:    func() bool { return true },
			warnRestoring: func() {},
			confirmQuit:   func() bool { return false },
			preStopBackup: func(context.Context) error { backedUp = true; return nil },
			doQuit:        func() { quit = true },
			spawn:         syncSpawn,
		})
		if backedUp || quit {
			t.Fatalf("expected no backup/quit on cancel, got backedUp=%v quit=%v", backedUp, quit)
		}
	})

	t.Run("confirmed quit runs pre-stop backup before quitting", func(t *testing.T) {
		var order []string
		runQuitRequest(quitDeps{
			restoring:     func() bool { return false },
			anyRunning:    func() bool { return true },
			warnRestoring: func() { order = append(order, "warn") },
			confirmQuit:   func() bool { order = append(order, "confirm"); return true },
			preStopBackup: func(ctx context.Context) error {
				if _, ok := ctx.Deadline(); !ok {
					t.Error("expected pre-stop backup context to have deadline")
				}
				order = append(order, "backup")
				return nil
			},
			doQuit: func() { order = append(order, "quit") },
			spawn:  syncSpawn,
		})
		want := []string{"confirm", "backup", "quit"}
		if len(order) != len(want) {
			t.Fatalf("order=%v, want %v", order, want)
		}
		for i := range want {
			if order[i] != want[i] {
				t.Fatalf("order=%v, want %v", order, want)
			}
		}
	})

	t.Run("pre-stop backup failure does not block quit", func(t *testing.T) {
		var quit bool
		runQuitRequest(quitDeps{
			restoring:     func() bool { return false },
			anyRunning:    func() bool { return true },
			warnRestoring: func() {},
			confirmQuit:   func() bool { return true },
			preStopBackup: func(context.Context) error { return errors.New("pg_dump failed") },
			doQuit:        func() { quit = true },
			spawn:         syncSpawn,
		})
		if !quit {
			t.Fatal("expected quit even when pre-stop backup fails")
		}
	})

	t.Run("restore started during confirm blocks quit", func(t *testing.T) {
		isRestoring := false
		var warned, backedUp, quit bool
		runQuitRequest(quitDeps{
			restoring:     func() bool { return isRestoring },
			anyRunning:    func() bool { return true },
			warnRestoring: func() { warned = true },
			confirmQuit:   func() bool { isRestoring = true; return true },
			preStopBackup: func(context.Context) error { backedUp = true; return nil },
			doQuit:        func() { quit = true },
			spawn:         syncSpawn,
		})
		if !warned || backedUp || quit {
			t.Fatalf("expected warn without backup/quit, got warned=%v backedUp=%v quit=%v", warned, backedUp, quit)
		}
	})
}

func TestTrayTooltipWhileUpdating(t *testing.T) {
	want := brand.Current().LauncherName + " — Đang cập nhật..."
	running := supervisor.SystemSnapshot{Server: supervisor.ServiceStatus{State: supervisor.StateRunning, Healthy: true, Port: 8080}}
	cases := []struct {
		name string
		snap supervisor.SystemSnapshot
		st   app.BackupStatus
		up   app.UpdateStatus
	}{
		{"running overridden by updating", running, app.BackupStatus{}, app.UpdateStatus{Applying: true}},
		{"stopped overridden by updating", supervisor.SystemSnapshot{}, app.BackupStatus{}, app.UpdateStatus{Applying: true}},
		{"backup failing overridden by updating", running, app.BackupStatus{ConsecutiveFailures: 3}, app.UpdateStatus{Applying: true}},
	}
	for _, tc := range cases {
		if got := trayTooltip(tc.snap, tc.st, tc.up); got != want {
			t.Errorf("%s: %q, want %q", tc.name, got, want)
		}
	}
}

func TestRunQuitRequestBlocksWhileUpdating(t *testing.T) {
	syncSpawn := func(fn func()) { fn() }

	t.Run("updating blocks quit and warns", func(t *testing.T) {
		var warnedUpdating, warnedRestoring, confirmed, backedUp, quit bool
		runQuitRequest(quitDeps{
			restoring:     func() bool { return false },
			updating:      func() bool { return true },
			anyRunning:    func() bool { return true },
			warnRestoring: func() { warnedRestoring = true },
			warnUpdating:  func() { warnedUpdating = true },
			confirmQuit:   func() bool { confirmed = true; return true },
			preStopBackup: func(context.Context) error { backedUp = true; return nil },
			doQuit:        func() { quit = true },
			spawn:         syncSpawn,
		})
		if !warnedUpdating || warnedRestoring || confirmed || backedUp || quit {
			t.Fatalf("unexpected calls: warnedUpdating=%v warnedRestoring=%v confirmed=%v backedUp=%v quit=%v", warnedUpdating, warnedRestoring, confirmed, backedUp, quit)
		}
	})

	t.Run("updating blocks quit even when services stopped", func(t *testing.T) {
		var warnedUpdating, confirmed, backedUp, quit bool
		runQuitRequest(quitDeps{
			restoring:     func() bool { return false },
			updating:      func() bool { return true },
			anyRunning:    func() bool { return false },
			warnRestoring: func() {},
			warnUpdating:  func() { warnedUpdating = true },
			confirmQuit:   func() bool { confirmed = true; return true },
			preStopBackup: func(context.Context) error { backedUp = true; return nil },
			doQuit:        func() { quit = true },
			spawn:         syncSpawn,
		})
		if !warnedUpdating || confirmed || backedUp || quit {
			t.Fatalf("unexpected calls: warnedUpdating=%v confirmed=%v backedUp=%v quit=%v", warnedUpdating, confirmed, backedUp, quit)
		}
	})

	t.Run("update started during confirm blocks quit", func(t *testing.T) {
		isUpdating := false
		var warnedUpdating, backedUp, quit bool
		runQuitRequest(quitDeps{
			restoring:     func() bool { return false },
			updating:      func() bool { return isUpdating },
			anyRunning:    func() bool { return true },
			warnRestoring: func() {},
			warnUpdating:  func() { warnedUpdating = true },
			confirmQuit:   func() bool { isUpdating = true; return true },
			preStopBackup: func(context.Context) error { backedUp = true; return nil },
			doQuit:        func() { quit = true },
			spawn:         syncSpawn,
		})
		if !warnedUpdating || backedUp || quit {
			t.Fatalf("expected warnUpdating without backup/quit, got warnedUpdating=%v backedUp=%v quit=%v", warnedUpdating, backedUp, quit)
		}
	})
}

func TestRunQuitRequestBlocksWhileUninstalling(t *testing.T) {
	syncSpawn := func(fn func()) { fn() }

	t.Run("uninstalling blocks quit and warns when services running", func(t *testing.T) {
		var warnedUninstall, warnedUpdating, warnedRestoring, confirmed, backedUp, quit bool
		runQuitRequest(quitDeps{
			uninstalling:     func() bool { return true },
			restoring:        func() bool { return false },
			updating:         func() bool { return false },
			anyRunning:       func() bool { return true },
			warnUninstalling: func() { warnedUninstall = true },
			warnRestoring:    func() { warnedRestoring = true },
			warnUpdating:     func() { warnedUpdating = true },
			confirmQuit:      func() bool { confirmed = true; return true },
			preStopBackup:    func(context.Context) error { backedUp = true; return nil },
			doQuit:           func() { quit = true },
			spawn:            syncSpawn,
		})
		if !warnedUninstall || warnedUpdating || warnedRestoring || confirmed || backedUp || quit {
			t.Fatalf("unexpected calls: warnedUninstall=%v warnedUpdating=%v warnedRestoring=%v confirmed=%v backedUp=%v quit=%v",
				warnedUninstall, warnedUpdating, warnedRestoring, confirmed, backedUp, quit)
		}
	})

	t.Run("uninstalling blocks quit even when services stopped", func(t *testing.T) {
		var warnedUninstall, confirmed, backedUp, quit bool
		runQuitRequest(quitDeps{
			uninstalling:     func() bool { return true },
			anyRunning:       func() bool { return false },
			warnUninstalling: func() { warnedUninstall = true },
			confirmQuit:      func() bool { confirmed = true; return true },
			preStopBackup:    func(context.Context) error { backedUp = true; return nil },
			doQuit:           func() { quit = true },
			spawn:            syncSpawn,
		})
		if !warnedUninstall || confirmed || backedUp || quit {
			t.Fatalf("unexpected calls: warnedUninstall=%v confirmed=%v backedUp=%v quit=%v", warnedUninstall, confirmed, backedUp, quit)
		}
	})

	t.Run("uninstall started during confirm blocks quit", func(t *testing.T) {
		isUninstalling := false
		var warnedUninstall, backedUp, quit bool
		runQuitRequest(quitDeps{
			uninstalling:     func() bool { return isUninstalling },
			anyRunning:       func() bool { return true },
			warnUninstalling: func() { warnedUninstall = true },
			confirmQuit:      func() bool { isUninstalling = true; return true },
			preStopBackup:    func(context.Context) error { backedUp = true; return nil },
			doQuit:           func() { quit = true },
			spawn:            syncSpawn,
		})
		if !warnedUninstall || backedUp || quit {
			t.Fatalf("expected warnUninstalling without backup/quit, got warnedUninstall=%v backedUp=%v quit=%v", warnedUninstall, backedUp, quit)
		}
	})
}

func TestRunUninstallComplete(t *testing.T) {
	t.Run("schedules self-delete for normal portable exe without empty dir or warning dialog", func(t *testing.T) {
		var order []string
		var gotExe, gotDir string
		warnCalled := false
		runUninstallComplete(uninstall.Result{
			DataDir:        `E:\OpenPOS`,
			DeletedAllData: true,
		}, uninstallCompleteDeps{
			exePath:  `E:\Apps\open-pos-launcher.exe`,
			markQuit: func() { order = append(order, "markQuit") },
			stopTray: func() { order = append(order, "stopTray") },
			isDevExe: uninstall.IsDevExecutable,
			selfDel:  func(exe, dir string) error { order = append(order, "selfDel"); gotExe, gotDir = exe, dir; return nil },
			warn:     func(_, _ string) { warnCalled = true; order = append(order, "warn") },
			doQuit:   func() { order = append(order, "quit") },
		})
		want := []string{"markQuit", "stopTray", "selfDel", "quit"}
		if len(order) != len(want) {
			t.Fatalf("order=%v, want %v", order, want)
		}
		for i := range want {
			if order[i] != want[i] {
				t.Fatalf("order=%v, want %v", order, want)
			}
		}
		if warnCalled {
			t.Fatal("must not call warn dialog on clean uninstall")
		}
		if gotExe != `E:\Apps\open-pos-launcher.exe` || gotDir != "" {
			t.Fatalf("got exe=%q dir=%q", gotExe, gotDir)
		}
	})

	t.Run("portable sibling with delete-all passes empty dir target", func(t *testing.T) {
		var gotDir string
		warnCalled := false
		runUninstallComplete(uninstall.Result{
			DataDir:        `E:\OpenPOS`,
			DeletedAllData: true,
			RemovedRoot:    false,
		}, uninstallCompleteDeps{
			exePath:  `E:\OpenPOS\open-pos-launcher.exe`,
			markQuit: func() {},
			stopTray: func() {},
			isDevExe: uninstall.IsDevExecutable,
			selfDel:  func(_, dir string) error { gotDir = dir; return nil },
			warn:     func(_, _ string) { warnCalled = true },
			doQuit:   func() {},
		})
		if gotDir != `E:\OpenPOS` {
			t.Fatalf("expected empty dir target E:\\OpenPOS, got %q", gotDir)
		}
		if warnCalled {
			t.Fatal("must not call warn dialog when no warnings occurred")
		}
	})

	t.Run("portable sibling with keep-data preserves DataDir", func(t *testing.T) {
		var gotExe, gotDir string
		warnCalled := false
		runUninstallComplete(uninstall.Result{
			DataDir:        `E:\OpenPOS`,
			DeletedAllData: false,
		}, uninstallCompleteDeps{
			exePath:  `E:\OpenPOS\open-pos-launcher.exe`,
			markQuit: func() {},
			stopTray: func() {},
			isDevExe: uninstall.IsDevExecutable,
			selfDel:  func(exe, dir string) error { gotExe, gotDir = exe, dir; return nil },
			warn:     func(_, _ string) { warnCalled = true },
			doQuit:   func() {},
		})
		if gotExe != `E:\OpenPOS\open-pos-launcher.exe` {
			t.Fatalf("got exe=%q, want E:\\OpenPOS\\open-pos-launcher.exe", gotExe)
		}
		if gotDir != "" {
			t.Fatalf("expected empty dir target to be blank in keep-data mode, got %q", gotDir)
		}
		if warnCalled {
			t.Fatal("must not call warn dialog when no warnings occurred")
		}
	})

	t.Run("skips self-delete for dev/test executable", func(t *testing.T) {
		devPaths := []string{
			`C:\Users\dev\AppData\Local\Temp\go-build123\b001\exe\launcher.exe`,
			filepath.Join(os.TempDir(), "open-pos-launcher.exe"),
			`E:\Code\pos-cafe\apps\launcher\launcher.test.exe`,
		}
		for _, exePath := range devPaths {
			calledSelfDel := false
			warnCalled := false
			quit := false
			runUninstallComplete(uninstall.Result{
				DataDir:        `E:\OpenPOS`,
				DeletedAllData: false,
			}, uninstallCompleteDeps{
				exePath:  exePath,
				markQuit: func() {},
				stopTray: func() {},
				isDevExe: uninstall.IsDevExecutable,
				selfDel:  func(_, _ string) error { calledSelfDel = true; return nil },
				warn:     func(_, _ string) { warnCalled = true },
				doQuit:   func() { quit = true },
			})
			if calledSelfDel {
				t.Fatalf("must skip self-delete for dev executable %q", exePath)
			}
			if warnCalled {
				t.Fatalf("must not call warn dialog on clean dev uninstall for %q", exePath)
			}
			if !quit {
				t.Fatalf("expected app to quit even when self-delete is skipped for %q", exePath)
			}
		}
	})

	t.Run("shows res.Warnings modal before spawning self-delete", func(t *testing.T) {
		var order []string
		var warnTitle, warnDetail string
		runUninstallComplete(uninstall.Result{
			DataDir:        `E:\OpenPOS`,
			DeletedAllData: true,
			Warnings:       []string{"chưa gỡ được quy tắc Windows Firewall"},
		}, uninstallCompleteDeps{
			exePath:  `C:\Program Files\OpenPOS\open-pos-launcher.exe`,
			markQuit: func() { order = append(order, "markQuit") },
			stopTray: func() { order = append(order, "stopTray") },
			isDevExe: uninstall.IsDevExecutable,
			selfDel:  func(_, _ string) error { order = append(order, "selfDel"); return nil },
			warn: func(title, detail string) {
				order = append(order, "warn")
				warnTitle, warnDetail = title, detail
			},
			doQuit: func() { order = append(order, "quit") },
		})
		want := []string{"markQuit", "stopTray", "warn", "selfDel", "quit"}
		if len(order) != len(want) {
			t.Fatalf("order=%v, want %v", order, want)
		}
		for i := range want {
			if order[i] != want[i] {
				t.Fatalf("order=%v, want %v", order, want)
			}
		}
		if warnTitle != "Gỡ cài đặt hoàn tất với lưu ý" {
			t.Fatalf("warnTitle=%q, want %q", warnTitle, "Gỡ cài đặt hoàn tất với lưu ý")
		}
		if !strings.Contains(warnDetail, "chưa gỡ được quy tắc Windows Firewall") {
			t.Fatalf("expected warnDetail to include firewall warning, got %q", warnDetail)
		}
	})

	t.Run("surfaces self-delete error via warn dialog right before quitting", func(t *testing.T) {
		var order []string
		var warnTitles, warnDetails []string
		runUninstallComplete(uninstall.Result{
			DataDir:        `E:\OpenPOS`,
			DeletedAllData: true,
			Warnings:       []string{"chưa gỡ được quy tắc Windows Firewall"},
		}, uninstallCompleteDeps{
			exePath:  `C:\Program Files\OpenPOS\open-pos-launcher.exe`,
			markQuit: func() { order = append(order, "markQuit") },
			stopTray: func() { order = append(order, "stopTray") },
			isDevExe: uninstall.IsDevExecutable,
			selfDel:  func(_, _ string) error { order = append(order, "selfDel"); return errors.New("powershell failed") },
			warn: func(title, detail string) {
				order = append(order, "warn")
				warnTitles = append(warnTitles, title)
				warnDetails = append(warnDetails, detail)
			},
			doQuit: func() { order = append(order, "quit") },
		})
		want := []string{"markQuit", "stopTray", "warn", "selfDel", "warn", "quit"}
		if len(order) != len(want) {
			t.Fatalf("order=%v, want %v", order, want)
		}
		for i := range want {
			if order[i] != want[i] {
				t.Fatalf("order=%v, want %v", order, want)
			}
		}
		if len(warnTitles) != 2 || warnTitles[0] != "Gỡ cài đặt hoàn tất với lưu ý" || warnTitles[1] != "Gỡ cài đặt hoàn tất với lưu ý" {
			t.Fatalf("warnTitles=%v", warnTitles)
		}
		if !strings.Contains(warnDetails[0], "chưa gỡ được quy tắc Windows Firewall") {
			t.Fatalf("expected first warnDetail to include firewall warning, got %q", warnDetails[0])
		}
		if !strings.Contains(warnDetails[1], "powershell failed") {
			t.Fatalf("expected second warnDetail to include self-delete error, got %q", warnDetails[1])
		}
	})

	t.Run("self-delete error alone warns right before quitting", func(t *testing.T) {
		var order []string
		var warnDetail string
		runUninstallComplete(uninstall.Result{
			DataDir:        `E:\OpenPOS`,
			DeletedAllData: true,
		}, uninstallCompleteDeps{
			exePath:  `C:\Program Files\OpenPOS\open-pos-launcher.exe`,
			markQuit: func() { order = append(order, "markQuit") },
			stopTray: func() { order = append(order, "stopTray") },
			isDevExe: uninstall.IsDevExecutable,
			selfDel:  func(_, _ string) error { order = append(order, "selfDel"); return errors.New("powershell failed") },
			warn: func(_, detail string) {
				order = append(order, "warn")
				warnDetail = detail
			},
			doQuit: func() { order = append(order, "quit") },
		})
		want := []string{"markQuit", "stopTray", "selfDel", "warn", "quit"}
		if len(order) != len(want) {
			t.Fatalf("order=%v, want %v", order, want)
		}
		for i := range want {
			if order[i] != want[i] {
				t.Fatalf("order=%v, want %v", order, want)
			}
		}
		if !strings.Contains(warnDetail, "powershell failed") {
			t.Fatalf("expected warnDetail to include self-delete error, got %q", warnDetail)
		}
	})
}

func TestRunQuitRequest_ServiceModeExitsImmediatelyWithoutStoppingOrPreStopBackup(t *testing.T) {
	confirmed := false
	backedUp := false
	quit := false

	runQuitRequest(quitDeps{
		serviceModeActive: func() bool { return true },
		anyRunning:        func() bool { return true },
		confirmQuit: func() bool {
			confirmed = true
			return true
		},
		preStopBackup: func(context.Context) error {
			backedUp = true
			return nil
		},
		doQuit: func() { quit = true },
		spawn:  func(fn func()) { fn() },
	})

	if !quit {
		t.Fatal("expected immediate quit in Service Mode")
	}
	if confirmed || backedUp {
		t.Fatalf("expected no confirmQuit (%v) and no preStopBackup (%v) in Service Mode", confirmed, backedUp)
	}
}

func TestRunQuitRequest_ServiceModeStillBlocksDuringActiveOps(t *testing.T) {
	syncSpawn := func(fn func()) { fn() }

	cases := []struct {
		name         string
		uninstalling bool
		updating     bool
		restoring    bool
		wantWarn     string
	}{
		{name: "uninstalling blocks", uninstalling: true, wantWarn: "uninstalling"},
		{name: "updating blocks", updating: true, wantWarn: "updating"},
		{name: "restoring blocks", restoring: true, wantWarn: "restoring"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var gotWarn string
			var confirmed, backedUp, quit bool
			runQuitRequest(quitDeps{
				serviceModeActive: func() bool { return true },
				uninstalling:      func() bool { return tc.uninstalling },
				updating:          func() bool { return tc.updating },
				restoring:         func() bool { return tc.restoring },
				anyRunning:        func() bool { return true },
				warnUninstalling:  func() { gotWarn = "uninstalling" },
				warnUpdating:      func() { gotWarn = "updating" },
				warnRestoring:     func() { gotWarn = "restoring" },
				confirmQuit:       func() bool { confirmed = true; return true },
				preStopBackup:     func(context.Context) error { backedUp = true; return nil },
				doQuit:            func() { quit = true },
				spawn:             syncSpawn,
			})
			if gotWarn != tc.wantWarn || confirmed || backedUp || quit {
				t.Fatalf("gotWarn=%q want=%q confirmed=%v backedUp=%v quit=%v", gotWarn, tc.wantWarn, confirmed, backedUp, quit)
			}
		})
	}
}

func TestTrayController_QuitLabelFollowsServiceMode(t *testing.T) {
	serviceMode := false
	quitItem := &mygo.MenuItem{ID: "quit", Label: "Thoát hẳn Launcher"}
	tc := &trayController{
		quitItem:      quitItem,
		isServiceMode: func() bool { return serviceMode },
	}

	tc.applySync(supervisor.SystemSnapshot{}, app.BackupStatus{}, app.UpdateStatus{})
	if quitItem.Label != "Thoát hẳn Launcher" {
		t.Fatalf("label when serviceMode=false: got %q, want %q", quitItem.Label, "Thoát hẳn Launcher")
	}

	serviceMode = true
	tc.applySync(supervisor.SystemSnapshot{}, app.BackupStatus{}, app.UpdateStatus{})
	if quitItem.Label != "Thoát Launcher (giữ dịch vụ chạy ngầm)" {
		t.Fatalf("label when serviceMode=true: got %q, want %q", quitItem.Label, "Thoát Launcher (giữ dịch vụ chạy ngầm)")
	}

	serviceMode = false
	tc.applySync(supervisor.SystemSnapshot{}, app.BackupStatus{}, app.UpdateStatus{})
	if quitItem.Label != "Thoát hẳn Launcher" {
		t.Fatalf("label after reverting serviceMode=false: got %q, want %q", quitItem.Label, "Thoát hẳn Launcher")
	}
}
