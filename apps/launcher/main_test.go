package main

import (
	"context"
	"errors"
	"testing"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/brand"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	launcherui "github.com/Mirai3103/open-pos/apps/launcher/internal/ui"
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

	if !tt.HasText("Thiết lập Open POS Launcher") {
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
	cases := []struct {
		name string
		snap supervisor.SystemSnapshot
		st   app.BackupStatus
		want string
	}{
		{"running", running, app.BackupStatus{}, "Open POS Launcher — Đang chạy (Cổng 8080)"},
		{"restoring wins", running, app.BackupStatus{Restoring: true}, "Open POS Launcher — Đang khôi phục..."},
		{"backup failing", running, app.BackupStatus{ConsecutiveFailures: 3}, "Open POS Launcher — Sao lưu lỗi"},
		{"stopped", supervisor.SystemSnapshot{}, app.BackupStatus{}, "Open POS Launcher — Đã dừng"},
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
