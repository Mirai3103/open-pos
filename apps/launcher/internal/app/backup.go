package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/agentstatus"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/backup"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/brand"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/updater"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/winservice"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

// SecondaryState is shared with the status the background agent writes.
type SecondaryState = agentstatus.SecondaryState

const (
	SecondaryUnset   SecondaryState = "unset"
	SecondaryOK      SecondaryState = "ok"
	SecondaryMissing SecondaryState = "missing"
)

type BackupStatus struct {
	Job                 backup.Kind // "" when idle
	Restoring           bool
	Progress            backup.Progress
	LastSuccess         backup.Entry
	HasLastSuccess      bool
	LastError           string
	LastErrorAt         time.Time
	ConsecutiveFailures int
	AutoEnabled         bool
	NextDue             time.Time
	SecondaryDir        string
	SecondaryState      SecondaryState
	SecondaryDetail     string
	ToolsError          string
}

type backupController struct {
	c        *Coordinator
	clock    backup.Clock
	runner   backup.CmdRunner
	tick     time.Duration
	newTools func(l workspace.Layout, cfg config.Config, password string) backup.PGTools

	runMu sync.Mutex // one backup/restore job at a time (spec "backupMu")

	mu           sync.Mutex
	status       BackupStatus
	cancel       context.CancelFunc
	healthySince time.Time
	lastFailure  time.Time
	sched        *backup.Scheduler
	schedPaused  int
	probe        backup.SchemaProbe
	probeExe     string
}

func newBackupController(c *Coordinator) *backupController {
	b := &backupController{c: c, clock: backup.SystemClock{}, runner: hiddenCmdRunner, tick: backup.SchedulerTick}
	b.newTools = func(l workspace.Layout, cfg config.Config, pw string) backup.PGTools {
		return &backup.ExecPGTools{BinDir: l.PostgresBinDir, User: cfg.Postgres.User, Password: pw, Port: cfg.Postgres.Port, Run: b.runner}
	}
	b.status.SecondaryState = SecondaryUnset
	return b
}

// ---- engine wiring ----

func (b *backupController) engine() (*backup.Engine, workspace.Layout, config.Config, error) {
	layout, cfg := b.c.Layout(), b.c.Config()
	if layout.Root == "" {
		return nil, layout, cfg, errors.New("chưa có thư mục dữ liệu")
	}
	pw, err := config.ReadDBPassword(layout.ServerEnvFile)
	if err != nil {
		return nil, layout, cfg, fmt.Errorf("không đọc được mật khẩu cơ sở dữ liệu: %s", config.RedactSecrets(err.Error()))
	}
	e := backup.NewEngine(backup.Deps{
		Layout: layout, Database: cfg.Postgres.Database, DBUser: cfg.Postgres.User,
		Tools: b.newTools(layout, cfg, pw), Now: b.clock.Now, Loc: time.Local, AppVersion: b.appVersion,
	})
	return e, layout, cfg, nil
}

func (b *backupController) appVersion(ctx context.Context) string {
	if v := strings.TrimSpace(b.c.Snapshot().Server.Version); v != "" {
		return v
	}
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := b.runner(cctx, b.c.Layout().ServerExe, []string{"--version"}, nil)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func (b *backupController) schemaProbe(l workspace.Layout) backup.SchemaProbe {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.probe == nil || b.probeExe != l.ServerExe {
		b.probe, b.probeExe = backup.BinarySchemaProbe(b.runner, l.ServerExe), l.ServerExe
	}
	return b.probe
}

type supervisorControl struct{ c *Coordinator }

func (s supervisorControl) svc() (supervisor.ServiceManager, error) {
	if svc := s.c.Services(); svc != nil {
		return svc, nil
	}
	return nil, errors.New("dịch vụ chưa sẵn sàng")
}

func (s supervisorControl) EnsurePostgres(ctx context.Context) error {
	svc, err := s.svc()
	if err != nil {
		return err
	}
	if snap := svc.Snapshot(); snap.Postgres.State == supervisor.StateRunning && snap.Postgres.Healthy {
		return nil
	}
	return svc.Start(ctx, supervisor.ServicePostgres)
}

func (s supervisorControl) StopServer(ctx context.Context) error {
	svc, err := s.svc()
	if err != nil {
		return err
	}
	return svc.Stop(ctx, supervisor.ServiceServer)
}

func (s supervisorControl) StartServer(ctx context.Context) error {
	svc, err := s.svc()
	if err != nil {
		return err
	}
	return svc.Start(ctx, supervisor.ServiceServer)
}

// ---- status ----

func (b *backupController) snapshot() BackupStatus {
	cfg := b.c.Config()
	b.mu.Lock()
	st := b.status
	b.mu.Unlock()
	st.AutoEnabled = cfg.Backup.AutoEnabled
	st.SecondaryDir = strings.TrimSpace(cfg.Backup.SecondaryDir)
	if st.SecondaryDir == "" {
		st.SecondaryState, st.SecondaryDetail = SecondaryUnset, ""
	}
	if st.HasLastSuccess {
		st.NextDue = backup.NextDue(st.LastSuccess.CreatedAt, time.Duration(cfg.Backup.IntervalHours)*time.Hour)
	}
	return st
}

func (b *backupController) update(fn func(st *BackupStatus)) {
	b.mu.Lock()
	fn(&b.status)
	b.mu.Unlock()
	b.c.notifyChange()
}

func (b *backupController) setProgress(p backup.Progress) {
	b.update(func(st *BackupStatus) { st.Progress = p })
}

// refresh rescans the local catalog and tool availability.
func (b *backupController) refresh() {
	layout := b.c.Layout()
	if layout.Root == "" {
		return
	}
	entries, err := backup.Scan(layout.BackupsDir, backup.LocationLocal, time.Local)
	if err != nil {
		slog.Warn("không quét được thư mục sao lưu", "error", err)
	}
	last, ok := backup.NewestSuccess(entries)
	toolsErr := ""
	if err := (&backup.ExecPGTools{BinDir: layout.PostgresBinDir}).Available(); err != nil {
		toolsErr = err.Error()
	}
	secState, secDetail := SecondaryUnset, ""
	if d := strings.TrimSpace(b.c.Config().Backup.SecondaryDir); d != "" {
		if _, err := os.Stat(d); err != nil {
			secState, secDetail = SecondaryMissing, "Không truy cập được "+d
		} else if ok {
			if p := filepath.Join(d, last.Name); fileExists(p) {
				secState, secDetail = SecondaryOK, p
			}
		}
	}
	b.update(func(st *BackupStatus) {
		st.LastSuccess, st.HasLastSuccess, st.ToolsError = last, ok, toolsErr
		st.SecondaryState, st.SecondaryDetail = secState, secDetail
	})
}

func (b *backupController) recordSuccess(res backup.CreateResult, secondaryDir string) {
	b.update(func(st *BackupStatus) {
		st.LastSuccess, st.HasLastSuccess = res.Entry, true
		st.LastError, st.ConsecutiveFailures = "", 0
		switch {
		case secondaryDir == "":
			st.SecondaryState, st.SecondaryDetail = SecondaryUnset, ""
		case res.SecondaryErr != nil:
			st.SecondaryState, st.SecondaryDetail = SecondaryMissing, res.SecondaryErr.Error()
		default:
			st.SecondaryState, st.SecondaryDetail = SecondaryOK, res.SecondaryPath
		}
	})
	b.mu.Lock()
	b.lastFailure = time.Time{}
	b.mu.Unlock()
	slog.Info("backup created", "kind", string(res.Entry.Kind), "file", res.Entry.Name, "bytes", res.Entry.SizeBytes, "pruned", len(res.Pruned))
	if res.SecondaryErr != nil {
		slog.Warn("secondary backup copy failed", "error", res.SecondaryErr)
	}
}

func (b *backupController) recordFailure(kind backup.Kind, err error) {
	now := b.clock.Now()
	msg := config.RedactSecrets(err.Error())
	var n int
	b.mu.Lock()
	b.lastFailure = now
	b.status.ConsecutiveFailures++
	n = b.status.ConsecutiveFailures
	b.status.LastError, b.status.LastErrorAt = msg, now
	b.mu.Unlock()
	b.c.notifyChange()
	slog.Warn("backup failed", "kind", string(kind), "consecutive", n, "error", msg)
	if n == backup.FailureNotifyThreshold && b.c.hooks.Notify != nil {
		b.c.hooks.Notify("Sao lưu thất bại", fmt.Sprintf("Sao lưu đã lỗi %d lần liên tiếp: %s", n, msg))
	}
}

// ---- jobs ----

// lockJobs keeps the other process out. It is taken once, by the outermost
// caller: the safety backup inside a restore or an update does not lock again.
func (b *backupController) lockJobs() (release func(), err error) {
	return lockShared(b.c.Layout().JobsLock, backup.ErrBusy)
}

func (b *backupController) isRestoring() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.status.Restoring
}

func (b *backupController) pauseScheduler() {
	b.mu.Lock()
	b.schedPaused++
	b.mu.Unlock()
}

func (b *backupController) resumeScheduler() {
	b.mu.Lock()
	if b.schedPaused > 0 {
		b.schedPaused--
	}
	b.mu.Unlock()
}

func (b *backupController) isPaused() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.schedPaused > 0
}

func (b *backupController) lockRun() {
	b.runMu.Lock()
}

func (b *backupController) unlockRun() {
	b.runMu.Unlock()
}

func (b *backupController) run(ctx context.Context, kind backup.Kind) (backup.CreateResult, error) {
	if b.c.Uninstalling() {
		return backup.CreateResult{}, errUninstalling
	}
	if b.isRestoring() || b.isPaused() || !b.runMu.TryLock() {
		return backup.CreateResult{}, backup.ErrBusy
	}
	defer b.runMu.Unlock()
	if b.c.Uninstalling() {
		return backup.CreateResult{}, errUninstalling
	}
	if b.isRestoring() || b.isPaused() {
		return backup.CreateResult{}, backup.ErrBusy
	}
	release, err := b.lockJobs()
	if err != nil {
		return backup.CreateResult{}, err
	}
	defer release()
	return b.runLocked(ctx, kind)
}

func (b *backupController) runLocked(ctx context.Context, kind backup.Kind) (backup.CreateResult, error) {
	var res backup.CreateResult
	if b.c.Uninstalling() {
		return res, errUninstalling
	}
	if b.isRestoring() {
		return res, backup.ErrBusy
	}
	if snap := b.c.Snapshot(); snap.Postgres.State != supervisor.StateRunning || !snap.Postgres.Healthy {
		b.recordFailure(kind, backup.ErrPostgresNotRunning)
		return res, backup.ErrPostgresNotRunning
	}
	e, _, cfg, err := b.engine()
	if err != nil {
		b.recordFailure(kind, err)
		return res, err
	}
	jobCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	b.update(func(st *BackupStatus) { st.Job, st.Progress = kind, backup.Progress{} })
	b.mu.Lock()
	b.cancel = cancel
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		b.cancel = nil
		b.mu.Unlock()
		b.update(func(st *BackupStatus) { st.Job, st.Progress = "", backup.Progress{} })
	}()

	secondary := strings.TrimSpace(cfg.Backup.SecondaryDir)
	res, err = e.Create(jobCtx, backup.CreateOptions{
		Kind: kind, SecondaryDir: secondary, Policy: backup.PolicyFromConfig(cfg.Backup),
		Prune: kind != backup.KindSafety, Progress: b.setProgress,
	})
	if err != nil {
		if jobCtx.Err() != nil {
			slog.Info("backup cancelled", "kind", string(kind))
			return res, context.Canceled
		}
		b.recordFailure(kind, err)
		return res, err
	}
	b.recordSuccess(res, secondary)
	return res, nil
}

func (b *backupController) cancelJob() {
	b.mu.Lock()
	cancel := b.cancel
	b.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (b *backupController) freshSuccess() bool {
	st := b.snapshot()
	return st.HasLastSuccess && b.clock.Now().Sub(st.LastSuccess.CreatedAt) < backup.PreStopFreshness
}

func (b *backupController) preStop(ctx context.Context) error {
	if !b.c.Config().Backup.BackupBeforeStop {
		return nil
	}
	if snap := b.c.Snapshot(); snap.Postgres.State != supervisor.StateRunning || !snap.Postgres.Healthy {
		return nil
	}
	if b.freshSuccess() {
		return nil
	}
	b.runMu.Lock() // waits for an in-flight backup, which then satisfies freshness
	defer b.runMu.Unlock()
	if b.freshSuccess() {
		return nil
	}
	release, err := b.lockJobs()
	if err != nil {
		return err
	}
	defer release()
	_, err = b.runLocked(ctx, backup.KindPreStop)
	if errors.Is(err, context.Canceled) {
		return nil // "Bỏ qua & Dừng ngay"
	}
	return err
}

func (b *backupController) restore(ctx context.Context, path string, allow bool) (backup.RestoreResult, error) {
	b.runMu.Lock()
	defer b.runMu.Unlock()
	e, layout, _, err := b.engine()
	if err != nil {
		return backup.RestoreResult{}, err
	}
	release, err := b.lockJobs()
	if err != nil {
		return backup.RestoreResult{}, err
	}
	defer release()
	b.update(func(st *BackupStatus) { st.Restoring, st.Progress = true, backup.Progress{} })
	defer b.update(func(st *BackupStatus) { st.Restoring, st.Progress = false, backup.Progress{} })

	res, err := e.Restore(ctx, path, backup.RestoreOptions{
		AllowWithoutSafety: allow, Probe: b.schemaProbe(layout), Services: supervisorControl{b.c}, Progress: b.setProgress,
	})
	b.refresh()
	notify := b.c.hooks.Notify
	switch {
	case err == nil:
		slog.Info("restore completed", "source", path)
		if notify != nil {
			notify("Khôi phục thành công", "Dữ liệu đã được khôi phục. Các máy trạm có thể cần đăng nhập lại.")
		}
	case errors.Is(err, backup.ErrSafetyBackupFailed):
		slog.Warn("restore aborted: safety backup failed", "error", config.RedactSecrets(err.Error()))
	default:
		slog.Error("restore failed", "rolled_back", res.RolledBack, "error", config.RedactSecrets(err.Error()))
		if notify != nil {
			notify("Khôi phục thất bại", config.RedactSecrets(err.Error()))
		}
	}
	return res, err
}

func (b *backupController) createSafety(ctx context.Context, onProgress func(backup.Progress)) (backup.Entry, error) {
	e, _, _, err := b.engine()
	if err != nil {
		return backup.Entry{}, err
	}
	res, err := e.Create(ctx, backup.CreateOptions{
		Kind:         backup.KindSafety,
		SecondaryDir: "",
		Prune:        false,
		Progress:     onProgress,
	})
	if err != nil {
		return backup.Entry{}, err
	}
	b.refresh()
	return res.Entry, nil
}

func (b *backupController) restoreSafety(ctx context.Context, safetyPath string, onProgress func(backup.Progress)) error {
	e, layout, _, err := b.engine()
	if err != nil {
		return err
	}
	b.mu.Lock()
	b.probe = nil
	b.mu.Unlock()
	_, err = e.Restore(ctx, safetyPath, backup.RestoreOptions{
		SkipSafetyBackup: true,
		Probe:            b.schemaProbe(layout),
		Services:         supervisorControl{b.c},
		Progress:         onProgress,
	})
	b.refresh()
	return err
}

func (b *backupController) queryLiveSchema(ctx context.Context) (string, int, error) {
	layout, cfg := b.c.Layout(), b.c.Config()
	if layout.Root == "" {
		return "", 0, errors.New("chưa có thư mục dữ liệu")
	}
	pw, err := config.ReadDBPassword(layout.ServerEnvFile)
	if err != nil {
		return "", 0, fmt.Errorf("không đọc được mật khẩu cơ sở dữ liệu: %s", config.RedactSecrets(err.Error()))
	}
	tools := b.newTools(layout, cfg, pw)
	if err := tools.Available(); err != nil {
		return "", 0, err
	}
	raw, err := tools.QueryScalar(ctx, cfg.Postgres.Database, "SELECT COALESCE(max(version), '') || '|' || count(*) FROM schema_migrations")
	if err != nil {
		return "", 0, err
	}
	ver, countStr, ok := strings.Cut(strings.TrimSpace(raw), "|")
	if !ok {
		return "", 0, fmt.Errorf("kết quả truy vấn lược đồ không hợp lệ: %q", config.RedactSecrets(raw))
	}
	count, err := strconv.Atoi(strings.TrimSpace(countStr))
	if err != nil {
		return "", 0, fmt.Errorf("không đọc được số lượng migration: %w", err)
	}
	return strings.TrimSpace(ver), count, nil
}

// ---- scheduler & lifecycle ----

func (b *backupController) scheduleInput() backup.ScheduleInput {
	now := b.clock.Now()
	snap := b.c.Snapshot()
	cfg := b.c.Config()
	healthy := snap.Postgres.State == supervisor.StateRunning && snap.Postgres.Healthy &&
		snap.Server.State == supervisor.StateRunning && snap.Server.Healthy
	b.mu.Lock()
	defer b.mu.Unlock()
	if healthy {
		if b.healthySince.IsZero() {
			b.healthySince = now
		}
	} else {
		b.healthySince = time.Time{}
	}
	in := backup.ScheduleInput{
		Now: now, Enabled: cfg.Backup.AutoEnabled && b.schedPaused == 0, HealthySince: b.healthySince,
		Busy:        b.status.Job != "" || b.status.Restoring || b.schedPaused > 0,
		LastFailure: b.lastFailure, ConsecutiveFailures: b.status.ConsecutiveFailures,
		Interval: time.Duration(cfg.Backup.IntervalHours) * time.Hour,
	}
	if b.status.HasLastSuccess {
		in.LastSuccess = b.status.LastSuccess.CreatedAt
	}
	return in
}

func (b *backupController) recoverInterrupted(ctx context.Context) (backup.RecoveryOutcome, error) {
	e, layout, _, err := b.engine()
	if err != nil {
		if layout.Root != "" {
			if _, ok, jerr := backup.ReadJournal(backup.JournalPath(layout)); ok || jerr != nil {
				return backup.RecoveryNone, err
			}
		}
		slog.Warn("sao lưu chưa sẵn sàng", "error", err)
		return backup.RecoveryNone, nil
	}
	out, rerr := e.RecoverInterrupted(ctx, supervisorControl{b.c})
	if rerr != nil {
		slog.Error("không xử lý được lần khôi phục dở dang", "error", config.RedactSecrets(rerr.Error()))
		return out, rerr
	}
	if out == backup.RecoveryRolledBack && b.c.hooks.Notify != nil {
		if _, hasUpdate, _ := updater.ReadJournal(layout.UpdateJournalFile); !hasUpdate {
			b.c.hooks.Notify(brand.Current().LauncherName, "Khôi phục bị gián đoạn, đã quay về dữ liệu trước đó.")
		}
	}
	return out, nil
}

func (b *backupController) startSchedulerLocked() {
	sched := backup.NewScheduler(b.tick, b.scheduleInput, func(ctx context.Context) {
		_, _ = b.run(ctx, backup.KindAuto)
	})
	b.sched = sched
	sched.Start()
}

func (b *backupController) startAfterRecovery() {
	b.stop()
	layout, cfg := b.c.Layout(), b.c.Config()
	if layout.Root != "" {
		dirs := []string{backup.PartialDir(layout)}
		if d := strings.TrimSpace(cfg.Backup.SecondaryDir); d != "" {
			dirs = append(dirs, d)
		}
		backup.CleanupPartials(b.clock.Now(), time.Hour, dirs...)
	}
	b.refresh()
	b.mu.Lock()
	b.healthySince = time.Time{}
	b.startSchedulerLocked()
	b.mu.Unlock()
}

func (b *backupController) resumeAfterFailedStop() {
	if b.c.isClosed() {
		return
	}
	b.mu.Lock()
	started := false
	if b.sched == nil {
		b.startSchedulerLocked()
		started = true
	}
	needRefresh := started && !b.status.HasLastSuccess
	b.mu.Unlock()
	if needRefresh {
		b.refresh()
	}
}

func (b *backupController) stop() {
	_ = b.stopContext(context.Background())
}

func (b *backupController) stopContext(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	b.mu.Lock()
	sched := b.sched
	b.sched = nil
	b.mu.Unlock()
	b.cancelJob()
	if sched != nil {
		sched.Stop()
	}
	runDone := make(chan struct{})
	go func() {
		b.runMu.Lock()
		b.runMu.Unlock()
		close(runDone)
	}()
	select {
	case <-runDone:
	case <-ctx.Done():
		return ctx.Err()
	}
	b.mu.Lock()
	b.lastFailure = time.Time{}
	b.healthySince = time.Time{}
	b.status = BackupStatus{SecondaryState: SecondaryUnset}
	b.mu.Unlock()
	return nil
}

func (b *backupController) hasScheduler() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.sched != nil
}

// ---- Coordinator API ----

func (c *Coordinator) BackupNow(ctx context.Context) (backup.CreateResult, error) {
	if c.Uninstalling() {
		return backup.CreateResult{}, errUninstalling
	}
	return c.backup.run(ctx, backup.KindManual)
}

func (c *Coordinator) CancelBackup() { c.backup.cancelJob() }

func (c *Coordinator) PreStopBackup(ctx context.Context) error {
	if c.Uninstalling() {
		return errUninstalling
	}
	return c.backup.preStop(ctx)
}

// StopAllServices runs the pre-stop backup (spec §5.3) and then StopAll. A backup
// failure never blocks stopping; it is returned as preStopWarning.
func (c *Coordinator) StopAllServices(ctx context.Context) (preStopWarning error, err error) {
	if c.Uninstalling() {
		return nil, errUninstalling
	}
	preStopWarning = c.backup.preStop(ctx)
	if svc := c.Services(); svc != nil {
		err = svc.StopAll(ctx)
	}
	return preStopWarning, err
}

func (c *Coordinator) ListBackups() ([]backup.Listed, error) {
	layout, cfg := c.Layout(), c.Config()
	local, err := backup.Scan(layout.BackupsDir, backup.LocationLocal, time.Local)
	if err != nil {
		return nil, err
	}
	var secondary []backup.Entry
	if d := strings.TrimSpace(cfg.Backup.SecondaryDir); d != "" {
		secondary, _ = backup.Scan(d, backup.LocationSecondary, time.Local)
	}
	return backup.Merge(local, secondary), nil
}

func (c *Coordinator) DeleteBackup(item backup.Listed) error {
	if c.Uninstalling() {
		return errUninstalling
	}
	local, err := backup.Scan(c.Layout().BackupsDir, backup.LocationLocal, time.Local)
	if err != nil {
		return err
	}
	if newest, ok := backup.NewestSuccess(local); ok && newest.Name == item.Name {
		return backup.ErrProtectedBackup
	}
	release, err := c.backup.lockJobs()
	if err != nil {
		return err
	}
	defer release()
	var errs []error
	if item.OnLocal {
		if err := os.Remove(item.Path); err != nil && !os.IsNotExist(err) {
			errs = append(errs, err)
		}
	}
	if item.OnSecondary && item.SecondaryPath != "" {
		if err := os.Remove(item.SecondaryPath); err != nil && !os.IsNotExist(err) {
			errs = append(errs, err)
		}
	}
	c.backup.refresh()
	return errors.Join(errs...)
}

func (c *Coordinator) InspectBackup(ctx context.Context, path string) (backup.Inspection, error) {
	if c.Uninstalling() {
		return backup.Inspection{}, errUninstalling
	}
	e, layout, _, err := c.backup.engine()
	if err != nil {
		return backup.Inspection{}, err
	}
	if err := (supervisorControl{c: c}).EnsurePostgres(ctx); err != nil {
		return backup.Inspection{}, fmt.Errorf("không bật được PostgreSQL: %w", err)
	}
	return e.Inspect(ctx, path, c.backup.schemaProbe(layout))
}

func (c *Coordinator) RestoreBackup(ctx context.Context, path string, allowWithoutSafety bool) (backup.RestoreResult, error) {
	if c.Uninstalling() {
		return backup.RestoreResult{}, errUninstalling
	}
	if err := c.acquireOps(ctx); err != nil {
		return backup.RestoreResult{}, err
	}
	defer c.releaseOps()
	if c.isClosed() {
		return backup.RestoreResult{}, errCoordinatorClosed
	}
	if c.Uninstalling() {
		return backup.RestoreResult{}, errUninstalling
	}
	return c.backup.restore(ctx, path, allowWithoutSafety)
}

// SaveBackupSettings saves them. warning is set when they are saved but the
// agent may not be able to write the second folder.
func (c *Coordinator) SaveBackupSettings(ctx context.Context, nb config.BackupConfig) (warning string, err error) {
	if c.Uninstalling() {
		return "", errUninstalling
	}
	nb.SecondaryDir = strings.TrimSpace(nb.SecondaryDir)
	if err := nb.Validate(); err != nil {
		return "", err
	}
	if err := nb.ValidateLocation(c.Layout().Root); err != nil {
		return "", err
	}
	next := c.Config()
	changed := nb.SecondaryDir != "" && nb.SecondaryDir != next.Backup.SecondaryDir
	next.Backup = nb
	if err := c.ApplySettings(ctx, next, false); err != nil {
		return "", err
	}
	if changed && c.agentOwns() {
		account := winservice.AgentAccount(c.Config().ServiceMode.AgentServiceName)
		if err := c.grantFolder(nb.SecondaryDir, account); err != nil {
			slog.Warn("không cấp được quyền cho thư mục sao lưu thứ hai", "error", err)
			warning = "Đã lưu, nhưng chưa cấp được quyền ghi thư mục thứ hai cho dịch vụ nền. Bản sao vào thư mục này có thể thất bại."
		}
	}
	c.backup.refresh()
	return warning, nil
}
