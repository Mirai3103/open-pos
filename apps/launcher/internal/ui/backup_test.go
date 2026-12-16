package launcherui

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/app"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/backup"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/brand"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/egoist/mygo/ui"
)

func TestRelativeAgo(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.Local)
	cases := map[time.Duration]string{
		20 * time.Second: "vừa xong",
		35 * time.Minute: "35 phút trước",
		3 * time.Hour:    "3 giờ trước",
		50 * time.Hour:   "2 ngày trước",
	}
	for d, want := range cases {
		if got := relativeAgo(now, now.Add(-d)); got != want {
			t.Errorf("relativeAgo(%v) = %q, want %q", d, got, want)
		}
	}
	if got := shortAgo(now, now.Add(-35*time.Minute)); got != "35p trước" {
		t.Errorf("shortAgo = %q", got)
	}
}

func TestBackupBadge(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.Local)
	ok := app.BackupStatus{
		AutoEnabled:    true,
		HasLastSuccess: true,
		LastSuccess:    backup.Entry{CreatedAt: now.Add(-35 * time.Minute)},
		NextDue:        now.Add(85 * time.Minute),
	}
	cases := []struct {
		name string
		st   app.BackupStatus
		text string
		tone badgeTone
	}{
		{"healthy", ok, "Đã sao lưu · 35 phút trước", toneSuccess},
		{"restoring", func() app.BackupStatus { s := ok; s.Restoring = true; return s }(), "Đang khôi phục…", toneWarning},
		{"running", func() app.BackupStatus { s := ok; s.Job = backup.KindAuto; return s }(), "Đang sao lưu…", toneInfo},
		{"error", func() app.BackupStatus { s := ok; s.ConsecutiveFailures, s.LastError = 1, "x"; return s }(), "Lỗi", toneDanger},
		{"auto off", func() app.BackupStatus { s := ok; s.AutoEnabled = false; return s }(), "Tự động đang tắt", toneMuted},
		{"never", app.BackupStatus{AutoEnabled: true}, "Chưa có bản sao lưu", toneWarning},
		{"overdue", func() app.BackupStatus { s := ok; s.NextDue = now.Add(-2 * time.Hour); return s }(), "Quá hạn", toneWarning},
	}
	for _, tc := range cases {
		text, tone := backupBadge(tc.st, now)
		if text != tc.text || tone != tc.tone {
			t.Errorf("%s: got %q/%v want %q/%v", tc.name, text, tone, tc.text, tc.tone)
		}
	}
}

func TestNextDueAndSecondaryLabels(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.Local)
	healthy := supervisor.SystemSnapshot{
		Postgres: supervisor.ServiceStatus{State: supervisor.StateRunning, Healthy: true},
		Server:   supervisor.ServiceStatus{State: supervisor.StateRunning, Healthy: true},
	}
	st := app.BackupStatus{AutoEnabled: true, NextDue: now.Add(85 * time.Minute)}
	if got := nextDueLabel(st, healthy, now); got != "sau 1 giờ 25 phút" {
		t.Errorf("nextDue = %q", got)
	}
	if got := nextDueLabel(st, supervisor.SystemSnapshot{}, now); got != "Chờ dịch vụ chạy" {
		t.Errorf("nextDue stopped = %q", got)
	}
	st.AutoEnabled = false
	if got := nextDueLabel(st, healthy, now); got != "Đang tắt" {
		t.Errorf("nextDue off = %q", got)
	}
	for state, want := range map[app.SecondaryState]string{
		app.SecondaryUnset:   "Chưa cấu hình",
		app.SecondaryOK:      "Đã đồng bộ",
		app.SecondaryMissing: "Không tìm thấy ổ",
	} {
		if got := secondaryLabel(app.BackupStatus{SecondaryState: state}); got != want {
			t.Errorf("secondary %s = %q", state, got)
		}
	}
}

func TestRestoreStepIndex(t *testing.T) {
	want := map[backup.Stage]int{
		backup.StageStopServer: 0, backup.StageSafety: 1, backup.StageDump: 1, backup.StageRestoreDB: 2,
		backup.StageRestoreMedia: 3, backup.StageSwap: 4, backup.StageStartServer: 5, backup.StageCommit: 5,
	}
	for st, idx := range want {
		if got := restoreStepIndex(st); got != idx {
			t.Errorf("restoreStepIndex(%s) = %d, want %d", st, got, idx)
		}
	}
	if len(restoreStepTitles) != 6 || restoreStepTitles[5] != "Khởi động & kiểm tra" {
		t.Fatalf("titles = %v", restoreStepTitles)
	}
}

func TestBuildRestoreSteps_SupportsFailedState(t *testing.T) {
	steps := buildRestoreSteps(2, true)
	if len(steps) != 6 {
		t.Fatalf("len = %d, want 6", len(steps))
	}
	if steps[0].State != "done" || steps[1].State != "done" {
		t.Fatalf("steps before failed should be done: %+v", steps[:2])
	}
	if steps[2].State != "failed" {
		t.Fatalf("step 2 state = %q, want failed", steps[2].State)
	}
	if steps[3].State != "pending" || steps[5].State != "pending" {
		t.Fatalf("steps after failed should be pending: %+v", steps[3:])
	}
}

func TestRestoreConfirmDetailWarnsOnLiveDBFallback(t *testing.T) {
	ins := backup.Inspection{
		Manifest: backup.Manifest{
			Kind:       backup.KindManual,
			AppVersion: "v0.12.0",
			MediaCount: 214,
			CreatedAt:  time.Date(2026, 12, 16, 2, 0, 0, 0, time.UTC),
		},
		SchemaFromLiveDB: true,
	}
	d := restoreConfirmDetail(ins)
	for _, want := range []string{"Thủ công", "v0.12.0", "214 ảnh", "Dữ liệu phát sinh sau thời điểm này sẽ bị thay thế", "nên cập nhật " + brand.Current().AppName} {
		if !strings.Contains(d, want) {
			t.Errorf("detail missing %q:\n%s", want, d)
		}
	}
}

func TestConfirmAction_PrefersConfirmActionAndFallsBackToConfirm(t *testing.T) {
	usedAction := false
	d1 := DialogHooks{
		Confirm: func(string, string, string) bool { return false },
		ConfirmAction: func(title, message, detail, action string) bool {
			usedAction = title == "t" && message == "m" && detail == "d" && action == "a"
			return true
		},
	}
	if !confirmAction(d1, "t", "m", "d", "a") || !usedAction {
		t.Fatal("expected ConfirmAction to be preferred")
	}

	usedConfirm := false
	d2 := DialogHooks{
		Confirm: func(title, message, detail string) bool {
			usedConfirm = title == "t" && message == "m" && detail == "d"
			return true
		},
	}
	if !confirmAction(d2, "t", "m", "d", "a") || !usedConfirm {
		t.Fatal("expected fallback to Confirm")
	}
}

func writeTestOpbak(t *testing.T, dir string, kind backup.Kind, at time.Time, appVersion string) string {
	t.Helper()
	name := backup.FileName(kind, at)
	path := filepath.Join(dir, name)
	w, err := backup.NewWriter(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.AddFile(backup.EntryDump, strings.NewReader("DUMP")); err != nil {
		w.Abort()
		t.Fatal(err)
	}
	m := backup.Manifest{
		FormatVersion:  backup.FormatVersion,
		Kind:           kind,
		CreatedAt:      at,
		CreatedAtLocal: at.Format(time.RFC3339),
		AppVersion:     appVersion,
		SchemaVersion:  "000028_use_uuidv7_defaults.sql",
		PGVersion:      "18.1",
		Database:       "cafe_pos",
	}
	if err := w.Finish(m); err != nil {
		t.Fatal(err)
	}
	return path
}

type backupFakeService struct {
	uiFakeService
	startAllCalls int
	startAllErr   error
}

func (f *backupFakeService) StartAll(ctx context.Context) error {
	f.startAllCalls++
	return f.startAllErr
}

func bindBackupTestSignals(coord *app.Coordinator, statusSig *ui.Signal[app.BackupStatus], snapSig *ui.Signal[supervisor.SystemSnapshot], cfgSig *ui.Signal[config.Config]) {
	c := ui.Current()
	alive := true
	unsub := coord.Subscribe(func() {
		c.Post(func() {
			if !alive {
				return
			}
			statusSig.Set(coord.BackupStatus())
			snapSig.Set(coord.Snapshot())
			cfgSig.Set(coord.Config())
		})
	})
	ui.OnCleanup(func() {
		alive = false
		unsub()
	})
}

func TestBackupView_StatesProgressAndPostgresStoppedAction(t *testing.T) {
	coord := newConfiguredCoordinator(t)
	svc := &backupFakeService{}
	coord.AttachServiceManager(svc)

	now := time.Now()
	statusSig := ui.NewSignal(app.BackupStatus{AutoEnabled: true})
	snapSig := ui.NewSignal(coord.Snapshot())
	cfgSig := ui.NewSignal(coord.Config())

	tt := ui.NewTester(func() {
		bindBackupTestSignals(coord, statusSig, snapSig, cfgSig)
		ui.Themed(ResolveTheme(config.ThemeLight, false)).Children(func() {
			BackupView(coord, statusSig, snapSig, cfgSig, DialogHooks{}, nil)
		})
	}, 960, 1200)

	// Never backed up state.
	for _, want := range []string{"SAO LƯU & KHÔI PHỤC", "Chưa có bản sao lưu", "LẦN GẦN NHẤT", "LẦN TIẾP THEO", "ĐÍCH PHỤ", "Chờ dịch vụ chạy"} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q; texts=%q", want, tt.Texts())
		}
	}

	// Running indeterminate progress & prestop cancel button.
	statusSig.Set(app.BackupStatus{
		AutoEnabled: true,
		Job:         backup.KindPreStop,
		Progress:    backup.Progress{Stage: backup.StageDump, Message: "Đang xuất dữ liệu…"},
	})
	tt.Frame()
	if !tt.HasText("Đang sao lưu…") || !tt.HasText("Đang xuất dữ liệu…") || !tt.HasText("Bỏ qua & Dừng ngay") {
		t.Fatalf("expected running prestop progress; texts=%q", tt.Texts())
	}

	// Overdue state.
	statusSig.Set(app.BackupStatus{
		AutoEnabled:    true,
		HasLastSuccess: true,
		LastSuccess:    backup.Entry{CreatedAt: now.Add(-4 * time.Hour), Kind: backup.KindAuto, SizeBytes: 2048},
		NextDue:        now.Add(-2 * time.Hour),
	})
	tt.Frame()
	if !tt.HasText("Quá hạn") {
		t.Fatalf("expected Quá hạn badge; texts=%q", tt.Texts())
	}

	// Trigger manual backup while Postgres stopped -> inline error + "Khởi động tất cả" button.
	if err := tt.Click("Sao lưu ngay"); err != nil {
		t.Fatal(err)
	}
	waitToast(t, tt, "Sao lưu thất bại")
	if !tt.HasText(backup.ErrPostgresNotRunning.Error()) || !tt.HasText("Khởi động tất cả") {
		t.Fatalf("expected ErrPostgresNotRunning and Khởi động tất cả button; texts=%q", tt.Texts())
	}
	if err := tt.Click("Khởi động tất cả"); err != nil {
		t.Fatal(err)
	}
	waitToast(t, tt, "Đã khởi động toàn bộ dịch vụ")
	if svc.startAllCalls != 1 {
		t.Fatalf("StartAll calls = %d, want 1", svc.startAllCalls)
	}
	assertCleanTester(t, tt)
}

func TestBackupView_ListFilterDeleteAndSecondaryReload(t *testing.T) {
	coord := newConfiguredCoordinator(t)
	now := time.Now()
	bDir := coord.Layout().BackupsDir
	writeTestOpbak(t, bDir, backup.KindManual, now.Add(-10*time.Minute), "v0.12.0")
	writeTestOpbak(t, bDir, backup.KindAuto, now.Add(-2*time.Hour), "v0.11.0")
	writeTestOpbak(t, bDir, backup.KindSafety, now.Add(-3*time.Hour), "v0.10.0")

	// Re-open or refresh backup status by triggering ListBackups; writeTestOpbak wrote after OpenExistingWorkspace.
	// Create a secondary dir outside DataDir.
	secDir := filepath.Join(t.TempDir(), "USB")
	if err := os.MkdirAll(secDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestOpbak(t, secDir, backup.KindAuto, now.Add(-4*time.Hour), "v0.9.0")

	statusSig := ui.NewSignal(coord.BackupStatus())
	snapSig := ui.NewSignal(coord.Snapshot())
	cfgSig := ui.NewSignal(coord.Config())

	confirmCalls := 0
	dialogs := DialogHooks{
		PickDir: func(string) string { return secDir },
		Confirm: func(string, string, string) bool {
			confirmCalls++
			return true
		},
	}

	tt := ui.NewTester(func() {
		bindBackupTestSignals(coord, statusSig, snapSig, cfgSig)
		ui.Themed(ResolveTheme(config.ThemeLight, false)).Children(func() {
			BackupView(coord, statusSig, snapSig, cfgSig, dialogs, nil)
		})
	}, 1100, 1500)

	waitToast(t, tt, "v0.12.0")
	if !tt.HasText("v0.11.0") || !tt.HasText("v0.10.0") {
		t.Fatalf("expected all local backups listed; texts=%q", tt.Texts())
	}
	if tt.HasText("v0.9.0") {
		t.Fatalf("did not expect unconfigured secondary backup yet; texts=%q", tt.Texts())
	}

	// Filter to Safety only, then delete the safety backup.
	if err := tt.Click("An toàn"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("v0.10.0") || tt.HasText("v0.12.0") {
		t.Fatalf("safety filter failed; texts=%q", tt.Texts())
	}
	if err := tt.Click("Xóa"); err != nil {
		t.Fatal(err)
	}
	waitToast(t, tt, "Đã xóa bản sao lưu")
	if confirmCalls != 1 {
		t.Fatalf("confirm calls = %d, want 1", confirmCalls)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && tt.HasText("v0.10.0") {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if tt.HasText("v0.10.0") {
		t.Fatalf("deleted safety backup still visible; texts=%q", tt.Texts())
	}

	// Reset filter to All.
	if err := tt.Click("Tất cả"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	// Pick secondary dir and save settings -> Watch on SecondaryDir reloads list with v0.9.0.
	if err := tt.Click("Chọn thư mục…"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Lưu cài đặt sao lưu"); err != nil {
		t.Fatal(err)
	}
	waitToast(t, tt, "Đã lưu cài đặt sao lưu")
	waitToast(t, tt, "v0.9.0")

	assertCleanTester(t, tt)
}

func TestBackupView_SettingsValidationAndSameVolumeWarning(t *testing.T) {
	coord := newConfiguredCoordinator(t)
	insideDir := filepath.Join(coord.Layout().Root, "backups-sub")
	sameVolDir := filepath.Join(t.TempDir(), "SameVolSecondary")

	pick := insideDir
	statusSig := ui.NewSignal(coord.BackupStatus())
	snapSig := ui.NewSignal(coord.Snapshot())
	cfgSig := ui.NewSignal(coord.Config())

	tt := ui.NewTester(func() {
		bindBackupTestSignals(coord, statusSig, snapSig, cfgSig)
		ui.Themed(ResolveTheme(config.ThemeLight, false)).Children(func() {
			BackupView(coord, statusSig, snapSig, cfgSig, DialogHooks{
				PickDir: func(string) string { return pick },
			}, nil)
		})
	}, 1000, 1800)

	// Secondary dir inside DataDir -> inline validation error.
	if err := tt.Click("Chọn thư mục…"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Lưu cài đặt sao lưu"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("không được nằm trong thư mục dữ liệu") {
		t.Fatalf("expected inline location error; texts=%q", tt.Texts())
	}

	// Same volume outside DataDir -> non-blocking warning text.
	pick = sameVolDir
	if err := tt.Click("Chọn thư mục…"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Nên chọn ổ khác hoặc USB để phòng hỏng ổ cứng.") {
		t.Fatalf("expected same-volume warning; texts=%q", tt.Texts())
	}

	// Invalid retention input -> inline integer error.
	if err := tt.Click("Giữ bản sao lưu"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	if err := tt.Click("Giữ mọi bản trong (giờ)"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("abc")
	if err := tt.Click("Lưu cài đặt sao lưu"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Số giờ và số ngày giữ bản sao lưu phải là số nguyên.") {
		t.Fatalf("expected integer retention error; texts=%q", tt.Texts())
	}
	assertCleanTester(t, tt)
}

func TestBackupView_RestoreScreenFailedStepAndViewLogs(t *testing.T) {
	coord := newConfiguredCoordinator(t)
	now := time.Now()
	p := writeTestOpbak(t, coord.Layout().BackupsDir, backup.KindManual, now.Add(-10*time.Minute), "v0.12.0")

	statusSig := ui.NewSignal(coord.BackupStatus())
	snapSig := ui.NewSignal(coord.Snapshot())
	cfgSig := ui.NewSignal(coord.Config())

	tt := ui.NewTester(func() {
		ui.Themed(ResolveTheme(config.ThemeLight, false)).Children(func() {
			BackupView(coord, statusSig, snapSig, cfgSig, DialogHooks{
				PickFile: func(string, []string) string { return p },
			}, nil)
		})
	}, 960, 1200)

	statusSig.Set(app.BackupStatus{
		Restoring: true,
		Progress:  backup.Progress{Stage: backup.StageRestoreDB, Message: "Đang khôi phục cơ sở dữ liệu…"},
	})
	tt.Frame()
	if !tt.HasText("Đang khôi phục dữ liệu") || !tt.HasText("Đang khôi phục cơ sở dữ liệu…") {
		t.Fatalf("expected restore screen; texts=%q", tt.Texts())
	}
	assertCleanTester(t, tt)

	// Verify restoreScreen failed state with production restoreErrorBanner:
	// 1. onViewLogs != nil -> "Xem nhật ký" calls onBack() before onViewLogs(), and "Quay lại" calls onBack().
	steps := ui.NewSignalFunc(buildRestoreSteps(2, true), slices.Equal)
	restoreErr := ui.NewSignal("khôi phục thất bại, đã quay về dữ liệu trước đó")
	var events []string
	ttFail := ui.NewTester(func() {
		stepsMemo := ui.NewMemoFunc(steps.Get, slices.Equal)
		ui.Themed(ResolveTheme(config.ThemeLight, false)).Children(func() {
			restoreScreen(stepsMemo, func() string { return "Lỗi bước 3" }, restoreErr, func() {
				restoreErrorBanner(
					restoreErr,
					func() { events = append(events, "logs") },
					func() { events = append(events, "back") },
				)
			})
		})
	}, 960, 900)

	if !ttFail.HasText("Khôi phục dữ liệu") || !ttFail.HasText("Khôi phục thất bại") || !ttFail.HasText("khôi phục thất bại, đã quay về dữ liệu trước đó") {
		t.Fatalf("expected failed restore screen; texts=%q", ttFail.Texts())
	}
	if err := ttFail.Click("Xem nhật ký"); err != nil {
		t.Fatal(err)
	}
	if err := ttFail.Click("Quay lại"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(events, []string{"back", "logs", "back"}) {
		t.Fatalf("events = %v, want [back logs back]", events)
	}
	assertCleanTester(t, ttFail)

	// 2. onViewLogs == nil -> omits "Xem nhật ký" without panic; "Quay lại" still works.
	nilLogsBack := 0
	ttNilLogs := ui.NewTester(func() {
		stepsMemo := ui.NewMemoFunc(steps.Get, slices.Equal)
		ui.Themed(ResolveTheme(config.ThemeLight, false)).Children(func() {
			restoreScreen(stepsMemo, func() string { return "Lỗi bước 3" }, restoreErr, func() {
				restoreErrorBanner(restoreErr, nil, func() { nilLogsBack++ })
			})
		})
	}, 960, 900)

	if ttNilLogs.HasText("Xem nhật ký") {
		t.Fatalf("did not expect Xem nhật ký when onViewLogs is nil; texts=%q", ttNilLogs.Texts())
	}
	if err := ttNilLogs.Click("Quay lại"); err != nil {
		t.Fatal(err)
	}
	if nilLogsBack != 1 {
		t.Fatalf("nilLogsBack = %d, want 1", nilLogsBack)
	}
	assertCleanTester(t, ttNilLogs)
}

func TestBackupView_InspectingGuardDisablesRestoreButtonsAndDeduplicates(t *testing.T) {
	coord := newConfiguredCoordinator(t)
	now := time.Now()
	p := writeTestOpbak(t, coord.Layout().BackupsDir, backup.KindManual, now.Add(-10*time.Minute), "v0.12.0")

	svc := &blockingRestoreService{
		uiFakeService: uiFakeService{snap: supervisor.SystemSnapshot{
			Postgres: supervisor.ServiceStatus{ID: supervisor.ServicePostgres, State: supervisor.StateStopped},
			Server:   supervisor.ServiceStatus{ID: supervisor.ServiceServer, State: supervisor.StateStopped},
		}},
		started: make(chan struct{}, 4),
		unblock: make(chan struct{}),
	}
	coord.AttachServiceManager(svc)

	statusSig := ui.NewSignal(coord.BackupStatus())
	snapSig := ui.NewSignal(coord.Snapshot())
	cfgSig := ui.NewSignal(coord.Config())

	tt := ui.NewTester(func() {
		bindBackupTestSignals(coord, statusSig, snapSig, cfgSig)
		ui.Themed(ResolveTheme(config.ThemeLight, false)).Children(func() {
			BackupView(coord, statusSig, snapSig, cfgSig, DialogHooks{
				PickFile: func(string, []string) string { return p },
			}, nil)
		})
	}, 1100, 1400)

	waitToast(t, tt, "v0.12.0")

	if err := tt.Click("Khôi phục từ file…"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-svc.started:
	case <-time.After(3 * time.Second):
		close(svc.unblock)
		t.Fatal("InspectBackup did not reach EnsurePostgres in time")
	}
	tt.Frame()

	for _, label := range []string{"Khôi phục từ file…", "Khôi phục"} {
		info, ok := tt.AccessNamed(label)
		if !ok || !info.Disabled {
			close(svc.unblock)
			t.Fatalf("expected %q disabled while inspecting; ok=%v info=%+v", label, ok, info)
		}
	}

	// Second clicks while inspecting must be ignored.
	_ = tt.Click("Khôi phục từ file…")
	_ = tt.Click("Khôi phục")
	tt.Frame()
	svc.mu.Lock()
	calls := svc.startCalls
	svc.mu.Unlock()
	if calls != 1 {
		close(svc.unblock)
		t.Fatalf("startCalls = %d, want 1 while inspecting", calls)
	}

	close(svc.unblock)
	waitToast(t, tt, "Không thể khôi phục")
	tt.Frame()

	for _, label := range []string{"Khôi phục từ file…", "Khôi phục"} {
		info, ok := tt.AccessNamed(label)
		if !ok || info.Disabled {
			t.Fatalf("expected %q re-enabled after inspect finished; ok=%v info=%+v", label, ok, info)
		}
	}
	assertCleanTester(t, tt)
}
