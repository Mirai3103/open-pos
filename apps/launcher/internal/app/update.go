package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/backup"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/brand"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/provision"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/supervisor"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/updater"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

const (
	defaultUpdateInitialDelay  = 5 * time.Second
	defaultUpdateCheckInterval = 6 * time.Hour
)

// UpdateStatus exposes a thread-safe snapshot of updater discovery, staging, and apply state.
type UpdateStatus struct {
	InstalledServerVersion   string
	InstalledServerSchema    string
	InstalledLauncherVersion string
	LatestServerVersion      string
	LatestLauncherVersion    string
	ReleaseNotes             string
	ReleaseURL               string
	ServerUpdateAvailable    bool
	LauncherUpdateAvailable  bool
	StagedReady              bool
	StagedVersion            string
	Checking                 bool
	Staging                  bool
	Applying                 bool
	Progress                 updater.Progress
	LastCheckedAt            time.Time
	LastCheckError           string
	LastApplyError           string
	// WaitingForShift means a staged update is held back by an open Shift.
	WaitingForShift bool
}

type updaterBackupControl struct{ b *backupController }

func (u updaterBackupControl) CreateSafety(ctx context.Context, onProgress func(backup.Progress)) (backup.Entry, error) {
	return u.b.createSafety(ctx, onProgress)
}

func (u updaterBackupControl) RestoreSafety(ctx context.Context, safetyPath string, onProgress func(backup.Progress)) error {
	return u.b.restoreSafety(ctx, safetyPath, onProgress)
}

func (u updaterBackupControl) RecoverInterrupted(ctx context.Context) (backup.RecoveryOutcome, error) {
	return u.b.recoverInterrupted(ctx)
}

type updaterServiceControl struct{ c *Coordinator }

func (s updaterServiceControl) EnsurePostgres(ctx context.Context) error {
	return supervisorControl{c: s.c}.EnsurePostgres(ctx)
}

func (s updaterServiceControl) StopServer(ctx context.Context) error {
	return supervisorControl{c: s.c}.StopServer(ctx)
}

func (s updaterServiceControl) StartServer(ctx context.Context) (string, error) {
	svc := s.c.manager()
	if svc == nil {
		return "", errors.New("dịch vụ chưa sẵn sàng")
	}
	if err := svc.Start(ctx, supervisor.ServiceServer); err != nil {
		return "", err
	}
	return strings.TrimSpace(svc.Snapshot().Server.Version), nil
}

type updaterSchemaQuerier struct{ b *backupController }

func (u updaterSchemaQuerier) QueryLiveSchema(ctx context.Context) (string, int, error) {
	return u.b.queryLiveSchema(ctx)
}

type updateController struct {
	c             *Coordinator
	httpClient    *http.Client
	clock         backup.Clock
	runner        backup.CmdRunner
	manifest      provision.Manifest
	freeBytes     func(string) (uint64, error)
	initialDelay  time.Duration
	checkInterval time.Duration
	newEngine     func(updater.Deps) *updater.Engine

	stageLock chan struct{}  // serializes CheckForUpdates, background StageRelease, and StageLocalUpdate
	bgWg      sync.WaitGroup // tracks spawned settings-triggered staging and loop-recovery goroutines

	mu              sync.Mutex
	epoch           uint64
	applySeq        uint64
	stopping        bool
	onlinePreparing int
	autoStaging     bool
	status          UpdateStatus
	lastETag        string
	hasRelease      bool
	cachedRel       updater.ReleaseInfo
	nightAttempt    string // touched only by the agent's installation run
	recoveryFailure string // last failure notified
	stageCancel     context.CancelFunc
	stageDone       chan struct{}
	loopCtx         context.Context
	loopCancel      context.CancelFunc
	loopDone        chan struct{}
	applyDone       chan struct{}
}

func newUpdateController(c *Coordinator) *updateController {
	u := &updateController{
		c:             c,
		epoch:         1,
		httpClient:    &http.Client{Timeout: 10 * time.Minute},
		clock:         backup.SystemClock{},
		runner:        hiddenCmdRunner,
		manifest:      provision.DefaultManifest(),
		freeBytes:     workspace.FreeDiskSpace,
		initialDelay:  defaultUpdateInitialDelay,
		checkInterval: defaultUpdateCheckInterval,
		newEngine:     updater.NewEngine,
		stageLock:     make(chan struct{}, 1),
	}
	u.status.InstalledLauncherVersion = normalizedLauncherVersion(c.hooks.LauncherVersion)
	return u
}

func (u *updateController) engine() (*updater.Engine, workspace.Layout, config.Config, error) {
	return u.engineWith(nil)
}

func (u *updateController) engineWith(beforeStop func(context.Context) error) (*updater.Engine, workspace.Layout, config.Config, error) {
	layout, cfg := u.c.Layout(), u.c.Config()
	if layout.Root == "" {
		return nil, layout, cfg, errors.New("chưa có thư mục dữ liệu")
	}
	deps := updater.Deps{
		Layout:          layout,
		HTTP:            u.httpClient,
		Manifest:        u.manifest,
		Runner:          u.runner,
		Backup:          updaterBackupControl{b: u.c.backup},
		Services:        updaterServiceControl{c: u.c},
		Schema:          updaterSchemaQuerier{b: u.c.backup},
		BeforeStop:      beforeStop,
		Now:             u.clock.Now,
		FreeBytes:       u.freeBytes,
		LauncherVersion: u.c.hooks.LauncherVersion,
	}
	mk := u.newEngine
	if mk == nil {
		mk = updater.NewEngine
	}
	return mk(deps), layout, cfg, nil
}

func (u *updateController) snapshot() UpdateStatus {
	u.mu.Lock()
	st := u.status
	u.mu.Unlock()
	if st.InstalledLauncherVersion == "" {
		st.InstalledLauncherVersion = normalizedLauncherVersion(u.c.hooks.LauncherVersion)
	}
	return st
}

func (u *updateController) update(fn func(st *UpdateStatus)) {
	u.mu.Lock()
	fn(&u.status)
	u.mu.Unlock()
	u.c.notifyChange()
}

func (u *updateController) setProgress(p updater.Progress) {
	u.update(func(st *UpdateStatus) { st.Progress = p })
}

func (u *updateController) isBusy() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.status.Staging || u.status.Applying || u.onlinePreparing > 0
}

func (u *updateController) isApplying() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.status.Applying
}

func (u *updateController) isApplyBusy() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.status.Applying || u.onlinePreparing > 0
}

func (u *updateController) isNonAutoStaging() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.status.Staging && !u.autoStaging
}

func (u *updateController) applyRanSince(seq uint64) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.status.Applying || u.applySeq != seq
}

func (u *updateController) currentEpoch() uint64 {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.epoch
}

func (u *updateController) hasLoop() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.loopDone != nil
}

func (u *updateController) hasLocalStatus() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.status.InstalledServerVersion != "" || u.status.StagedReady
}

type stageKind uint8

const (
	stageKindCheck stageKind = iota
	stageKindLocal
	stageKindOnline
)

func (u *updateController) stageEntryErrLocked(kind stageKind) error {
	if u.c.isClosed() {
		return errCoordinatorClosed
	}
	if u.c.Uninstalling() {
		return errUninstalling
	}
	if u.stopping {
		return context.Canceled
	}
	if u.status.Applying {
		return updater.ErrUpdateBusy
	}
	if kind == stageKindLocal && u.onlinePreparing > 0 {
		return updater.ErrUpdateBusy
	}
	return nil
}

func (u *updateController) applyBusyErrLocked(expectedEpoch uint64) error {
	if u.status.Applying {
		return updater.ErrUpdateBusy
	}
	if expectedEpoch == 0 && (u.onlinePreparing > 0 || (u.status.Staging && !u.autoStaging)) {
		return updater.ErrUpdateBusy
	}
	return nil
}

func (u *updateController) checkApplyBusy(expectedEpoch uint64) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.applyBusyErrLocked(expectedEpoch)
}

func (u *updateController) acquireStage(ctx context.Context, kind stageKind) (context.Context, func(), error) {
	if ctx == nil {
		ctx = context.Background()
	}
	u.mu.Lock()
	if err := u.stageEntryErrLocked(kind); err != nil {
		u.mu.Unlock()
		return nil, nil, err
	}
	startEpoch := u.epoch
	u.mu.Unlock()

	select {
	case u.stageLock <- struct{}{}:
	case <-ctx.Done():
		return nil, nil, ctx.Err()
	}

	sCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})

	u.mu.Lock()
	err := u.stageEntryErrLocked(kind)
	if err == nil && u.epoch != startEpoch {
		err = context.Canceled
	}
	if err != nil {
		u.mu.Unlock()
		cancel()
		close(done)
		<-u.stageLock
		return nil, nil, err
	}
	u.stageCancel = cancel
	u.stageDone = done
	if kind == stageKindLocal {
		u.autoStaging = false
		u.status.Staging = true
		u.status.Progress = updater.Progress{Stage: updater.StageVerify, Message: "Đang kiểm tra gói cập nhật..."}
	}
	u.mu.Unlock()
	if kind == stageKindLocal {
		u.c.notifyChange()
	}

	release := func() {
		cancel()
		u.mu.Lock()
		if u.stageDone == done {
			u.stageCancel = nil
			u.stageDone = nil
		}
		u.mu.Unlock()
		close(done)
		<-u.stageLock
	}
	return sCtx, release, nil
}

func (u *updateController) cancelStage() {
	u.mu.Lock()
	cancel := u.stageCancel
	u.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (u *updateController) beginApply(ctx context.Context, expectedEpoch uint64) error {
	if ctx == nil {
		ctx = context.Background()
	}
	done := make(chan struct{})
	u.mu.Lock()
	if u.c.isClosed() {
		u.mu.Unlock()
		return errCoordinatorClosed
	}
	if u.c.Uninstalling() {
		u.mu.Unlock()
		return errUninstalling
	}
	if u.stopping {
		u.mu.Unlock()
		return context.Canceled
	}
	if err := u.applyBusyErrLocked(expectedEpoch); err != nil {
		u.mu.Unlock()
		return err
	}
	u.applyDone = done
	u.applySeq++
	u.status.Applying = true
	u.status.LastApplyError = ""
	cancelStage := u.stageCancel
	stageDone := u.stageDone
	if !u.status.Staging {
		u.status.Progress = updater.Progress{Stage: updater.StageVerify, Message: "Đang chuẩn bị cập nhật..."}
	}
	u.mu.Unlock()
	u.c.notifyChange()

	if cancelStage != nil {
		cancelStage()
	}
	if stageDone != nil {
		select {
		case <-stageDone:
		case <-ctx.Done():
			u.endApply()
			return ctx.Err()
		}
	}
	u.update(func(st *UpdateStatus) {
		st.Progress = updater.Progress{Stage: updater.StageVerify, Message: "Đang chuẩn bị cập nhật..."}
	})
	return nil
}

func (u *updateController) endApply() {
	u.mu.Lock()
	done := u.applyDone
	u.applyDone = nil
	u.status.Applying = false
	u.status.Progress = updater.Progress{}
	u.mu.Unlock()
	if done != nil {
		close(done)
	}
	u.c.notifyChange()
}

func (u *updateController) beginOnlinePrepare() (uint64, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.c.isClosed() {
		return 0, errCoordinatorClosed
	}
	if u.c.Uninstalling() {
		return 0, errUninstalling
	}
	if u.stopping {
		return 0, context.Canceled
	}
	if u.status.Applying || u.onlinePreparing > 0 {
		return 0, updater.ErrUpdateBusy
	}
	u.onlinePreparing++
	return u.epoch, nil
}

func (u *updateController) endOnlinePrepare() {
	u.mu.Lock()
	if u.onlinePreparing > 0 {
		u.onlinePreparing--
	}
	u.mu.Unlock()
}

// ---- crash recovery & lifecycle ----

func (u *updateController) recoverInterrupted(ctx context.Context) {
	e, layout, _, err := u.engine()
	if err != nil {
		slog.Warn("bộ cập nhật chưa sẵn sàng khi phục hồi", "error", config.RedactSecrets(err.Error()))
		return
	}
	// A held lock means the journal belongs to a job that is still running.
	release, err := lockShared(layout.JobsLock, updater.ErrUpdateBusy)
	if err != nil {
		slog.Info("chưa phục hồi tác vụ dở dang", "error", err)
		return
	}
	defer release()
	out, rerr := e.RecoverInterrupted(ctx)
	if rerr != nil {
		msg := config.RedactSecrets(rerr.Error())
		slog.Error("không xử lý được bản cập nhật dở dang", "error", msg)
		u.update(func(st *UpdateStatus) { st.LastApplyError = msg })
		// The agent retries every minute: say it again only when it changes.
		u.mu.Lock()
		repeat := msg == u.recoveryFailure
		u.recoveryFailure = msg
		u.mu.Unlock()
		if !repeat && u.c.hooks.Notify != nil {
			u.c.hooks.Notify("Khôi phục cập nhật thất bại", msg)
		}
		return
	}
	u.mu.Lock()
	u.recoveryFailure = ""
	u.mu.Unlock()
	switch out {
	case updater.RecoveryRestoredBinary:
		slog.Info("recovered interrupted server binary swap")
	case updater.RecoveryRolledBack:
		slog.Warn("interrupted update rolled back to previous version")
		if u.c.hooks.Notify != nil {
			u.c.hooks.Notify(brand.Current().LauncherName, fmt.Sprintf("Cập nhật %s bị gián đoạn — đã hoàn tác về phiên bản trước.", brand.Current().AppName))
		}
	case updater.RecoveryCompleted:
		slog.Info("cleaned up completed update journal")
	case updater.RecoveryCleaned:
		slog.Info("cleaned up interrupted update journal")
	}
}

func (u *updateController) start() {
	u.mu.Lock()
	lastApplyErr := u.status.LastApplyError
	hadLoop := u.loopDone != nil
	u.mu.Unlock()

	_ = u.stop(context.Background())
	if u.c.isClosed() {
		return
	}
	if !hadLoop && lastApplyErr != "" {
		u.update(func(st *UpdateStatus) {
			st.LastApplyError = lastApplyErr
		})
	}
	u.refreshLocalStatus(context.Background())

	u.mu.Lock()
	if u.c.isClosed() {
		u.mu.Unlock()
		return
	}
	u.stopping = false
	u.epoch++
	u.startLoopLocked(false)
	u.mu.Unlock()
}

func (u *updateController) startLoopLocked(refreshOnStart bool) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	u.loopCtx = ctx
	u.loopCancel = cancel
	u.loopDone = done
	go u.loop(ctx, done, refreshOnStart)
}

func (u *updateController) resumeAfterFailedStop(restartLoop, refreshIfEmpty bool) {
	u.mu.Lock()
	if u.c.isClosed() {
		u.mu.Unlock()
		return
	}
	u.stopping = false
	if !restartLoop {
		needRefresh := refreshIfEmpty && u.status.InstalledServerVersion == "" && u.c.Layout().Root != ""
		if needRefresh {
			u.bgWg.Add(1)
		}
		u.mu.Unlock()
		if needRefresh {
			go func() {
				defer u.bgWg.Done()
				u.refreshLocalStatus(context.Background())
			}()
		}
		return
	}
	oldDone := u.loopDone
	if oldDone == nil {
		u.startLoopLocked(u.status.InstalledServerVersion == "")
		u.mu.Unlock()
		return
	}
	select {
	case <-oldDone:
		u.loopCtx = nil
		u.loopCancel = nil
		u.loopDone = nil
		u.startLoopLocked(u.status.InstalledServerVersion == "")
		u.mu.Unlock()
		return
	default:
	}
	u.bgWg.Add(1)
	u.mu.Unlock()
	go func() {
		defer u.bgWg.Done()
		<-oldDone
		u.mu.Lock()
		defer u.mu.Unlock()
		if u.c.isClosed() || u.stopping {
			return
		}
		if u.loopDone == oldDone {
			u.loopCtx = nil
			u.loopCancel = nil
			u.loopDone = nil
		}
		if u.loopDone == nil {
			u.startLoopLocked(u.status.InstalledServerVersion == "")
		}
	}()
}

func (u *updateController) stop(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	u.mu.Lock()
	u.stopping = true
	u.epoch++
	loopCancel := u.loopCancel
	loopDone := u.loopDone
	stageCancel := u.stageCancel
	stageDone := u.stageDone
	applyDone := u.applyDone
	u.mu.Unlock()

	abortEarly := func() error {
		u.mu.Lock()
		if !u.c.isClosed() {
			u.stopping = false
		}
		u.mu.Unlock()
		return ctx.Err()
	}

	if loopCancel != nil {
		loopCancel()
	}
	if stageCancel != nil {
		stageCancel()
	}
	if loopDone != nil {
		select {
		case <-loopDone:
			u.mu.Lock()
			if u.loopDone == loopDone {
				u.loopCtx = nil
				u.loopCancel = nil
				u.loopDone = nil
			}
			u.mu.Unlock()
		case <-ctx.Done():
			return abortEarly()
		}
	}
	bgDone := make(chan struct{})
	go func() {
		u.bgWg.Wait()
		close(bgDone)
	}()
	select {
	case <-bgDone:
	case <-ctx.Done():
		return abortEarly()
	}
	if stageDone != nil {
		select {
		case <-stageDone:
		case <-ctx.Done():
			return abortEarly()
		}
	}
	select {
	case u.stageLock <- struct{}{}:
		<-u.stageLock
	case <-ctx.Done():
		return abortEarly()
	}
	if applyDone != nil {
		select {
		case <-applyDone:
		case <-ctx.Done():
			return abortEarly()
		}
	}

	u.mu.Lock()
	u.stopping = false
	u.status = UpdateStatus{
		InstalledLauncherVersion: normalizedLauncherVersion(u.c.hooks.LauncherVersion),
	}
	u.lastETag = ""
	u.hasRelease = false
	u.cachedRel = updater.ReleaseInfo{}
	u.mu.Unlock()
	return nil
}

func (u *updateController) loop(ctx context.Context, done chan struct{}, refreshOnStart bool) {
	defer close(done)

	if refreshOnStart && ctx.Err() == nil && !u.c.isClosed() {
		u.refreshLocalStatus(ctx)
	}

	delay := u.initialDelay
	if delay <= 0 {
		delay = defaultUpdateInitialDelay
	}
	interval := u.checkInterval
	if interval <= 0 {
		interval = defaultUpdateCheckInterval
	}

	timer := time.NewTimer(delay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return
	case <-timer.C:
	}

	u.runBackgroundCycle(ctx)

	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			u.runBackgroundCycle(ctx)
		}
	}
}

func (u *updateController) runBackgroundCycle(ctx context.Context) {
	if ctx.Err() != nil || u.c.isClosed() || u.c.Uninstalling() {
		return
	}
	if !u.c.Config().Update.AutoCheck {
		return
	}
	_, _ = u.check(ctx, true, true)
}

func (u *updateController) onSettingsApplied(oldCfg, newCfg config.Config) {
	if !newCfg.Update.AutoApply || oldCfg.Update.AutoApply || u.c.isClosed() || u.c.Uninstalling() {
		return
	}
	u.mu.Lock()
	ready := u.hasRelease && u.status.ServerUpdateAvailable &&
		updater.IsReleaseVersion(u.status.InstalledServerVersion) &&
		!u.status.Applying && u.onlinePreparing == 0 && !u.stopping
	loopCtx := u.loopCtx
	if !ready || loopCtx == nil {
		u.mu.Unlock()
		return
	}
	u.bgWg.Add(1)
	u.mu.Unlock()
	go func() {
		defer u.bgWg.Done()
		if loopCtx.Err() != nil || u.c.isClosed() {
			return
		}
		sCtx, releaseStage, err := u.acquireStage(loopCtx, stageKindCheck)
		if err != nil {
			return
		}
		defer releaseStage()
		if u.isApplyBusy() {
			return
		}
		e, layout, cfg, err := u.engine()
		if err != nil || !cfg.Update.AutoApply {
			return
		}
		u.maybeAutoStageLocked(sCtx, e, layout)
	}()
}

// ---- status refresh, check & staging ----

func (u *updateController) refreshLocalStatus(ctx context.Context) {
	u.mu.Lock()
	startApplySeq := u.applySeq
	if u.status.Applying {
		u.mu.Unlock()
		return
	}
	u.mu.Unlock()

	e, layout, _, err := u.engine()
	if err != nil {
		return
	}
	installedVer, installedSchema := e.ProbeInstalled(ctx, u.c.Snapshot().Server.Version)
	if ctx != nil && ctx.Err() != nil {
		return
	}
	if u.applyRanSince(startApplySeq) {
		return
	}
	stagedReady, stagedVer := detectStagedStatus(layout.UpdatesDir, installedVer)
	u.update(func(st *UpdateStatus) {
		if st.Applying || u.applySeq != startApplySeq {
			return
		}
		st.InstalledServerVersion = installedVer
		st.InstalledServerSchema = installedSchema
		st.InstalledLauncherVersion = normalizedLauncherVersion(u.c.hooks.LauncherVersion)
		st.StagedReady = stagedReady
		st.StagedVersion = stagedVer
		if u.hasRelease {
			u.applyReleaseFlagsLocked(st, u.cachedRel, installedVer)
		}
	})
}

func (u *updateController) check(ctx context.Context, background, allowAutoStage bool) (UpdateStatus, error) {
	sCtx, releaseStage, err := u.acquireStage(ctx, stageKindCheck)
	if err != nil {
		return u.snapshot(), err
	}
	defer releaseStage()

	e, layout, cfg, err := u.engine()
	if err != nil {
		msg := config.RedactSecrets(err.Error())
		u.update(func(st *UpdateStatus) {
			if st.Applying {
				return
			}
			st.LastCheckError = msg
			st.LastCheckedAt = u.clock.Now()
		})
		return u.snapshot(), err
	}

	u.mu.Lock()
	startApplySeq := u.applySeq
	u.mu.Unlock()

	if err := u.checkLocked(sCtx, e, layout, background); err != nil {
		return u.snapshot(), err
	}
	if allowAutoStage && cfg.Update.AutoApply && !u.applyRanSince(startApplySeq) && !u.isApplyBusy() && sCtx.Err() == nil && !u.c.isClosed() {
		u.maybeAutoStageLocked(sCtx, e, layout)
	}
	return u.snapshot(), nil
}

func (u *updateController) checkLocked(ctx context.Context, e *updater.Engine, layout workspace.Layout, background bool) error {
	u.mu.Lock()
	if u.status.Applying {
		u.mu.Unlock()
		return updater.ErrUpdateBusy
	}
	etag := u.lastETag
	startApplySeq := u.applySeq
	u.mu.Unlock()

	u.update(func(st *UpdateStatus) {
		st.Checking = true
		st.LastCheckError = ""
		if !st.Applying && !st.Staging {
			st.Progress = updater.Progress{Stage: updater.StageCheck, Message: "Đang kiểm tra bản cập nhật..."}
		}
	})
	defer u.update(func(st *UpdateStatus) {
		st.Checking = false
		if !st.Applying && !st.Staging {
			st.Progress = updater.Progress{}
		}
	})

	res, err := e.Check(ctx, u.c.Snapshot().Server.Version, etag)
	now := u.clock.Now()
	if u.applyRanSince(startApplySeq) {
		return updater.ErrUpdateBusy
	}
	stagedReady, stagedVer := detectStagedStatus(layout.UpdatesDir, res.InstalledServerVersion)

	if err != nil {
		msg := config.RedactSecrets(err.Error())
		abortedForApply := errors.Is(err, context.Canceled) && u.applyRanSince(startApplySeq)
		if background && !abortedForApply {
			slog.Warn("kiểm tra cập nhật thất bại", "error", msg)
		}
		u.update(func(st *UpdateStatus) {
			if st.Applying || u.applySeq != startApplySeq {
				return
			}
			st.InstalledServerVersion = res.InstalledServerVersion
			st.InstalledServerSchema = res.InstalledServerSchema
			if res.InstalledLauncherVersion != "" {
				st.InstalledLauncherVersion = res.InstalledLauncherVersion
			}
			st.StagedReady = stagedReady
			st.StagedVersion = stagedVer
			st.LastCheckedAt = now
			st.LastCheckError = msg
		})
		return err
	}

	var staleApply bool
	u.update(func(st *UpdateStatus) {
		if st.Applying || u.applySeq != startApplySeq {
			staleApply = true
			return
		}
		st.InstalledServerVersion = res.InstalledServerVersion
		st.InstalledServerSchema = res.InstalledServerSchema
		if res.InstalledLauncherVersion != "" {
			st.InstalledLauncherVersion = res.InstalledLauncherVersion
		}
		st.StagedReady = stagedReady
		st.StagedVersion = stagedVer
		st.LastCheckedAt = now
		st.LastCheckError = ""

		if res.NotModified {
			if u.hasRelease {
				u.applyReleaseFlagsLocked(st, u.cachedRel, res.InstalledServerVersion)
			}
			return
		}
		if res.HasRelease {
			u.hasRelease = true
			u.cachedRel = res.Release
			u.lastETag = res.Release.ETag
			u.applyReleaseFlagsLocked(st, res.Release, res.InstalledServerVersion)
		}
	})
	if staleApply {
		return updater.ErrUpdateBusy
	}
	return nil
}

func (u *updateController) applyReleaseFlagsLocked(st *UpdateStatus, rel updater.ReleaseInfo, installedServerVer string) {
	st.LatestServerVersion = updater.NormalizeVersion(rel.ServerVersion)
	st.LatestLauncherVersion = updater.NormalizeVersion(rel.LauncherVersion)
	st.ReleaseNotes = rel.ReleaseNotes
	st.ReleaseURL = rel.ReleaseURL

	st.ServerUpdateAvailable = false
	if updater.IsReleaseVersion(installedServerVer) && updater.IsValidSemver(rel.ServerVersion) {
		if cmp, err := updater.CompareSemver(rel.ServerVersion, installedServerVer); err == nil && cmp > 0 {
			st.ServerUpdateAvailable = true
		}
	}

	st.LauncherUpdateAvailable = false
	launcherRaw := strings.TrimSpace(u.c.hooks.LauncherVersion)
	if updater.IsReleaseVersion(launcherRaw) && updater.IsValidSemver(rel.LauncherVersion) {
		if cmp, err := updater.CompareSemver(rel.LauncherVersion, launcherRaw); err == nil && cmp > 0 {
			st.LauncherUpdateAvailable = true
		}
	}
}

func (u *updateController) maybeAutoStageLocked(ctx context.Context, e *updater.Engine, layout workspace.Layout) {
	u.mu.Lock()
	hasRel := u.hasRelease
	rel := u.cachedRel
	srvAvail := u.status.ServerUpdateAvailable
	installedVer := u.status.InstalledServerVersion
	applyBusy := u.status.Applying || u.onlinePreparing > 0
	u.mu.Unlock()

	if applyBusy || !hasRel || !srvAvail || !updater.IsReleaseVersion(installedVer) {
		return
	}
	if isFailedVersion(layout.UpdatesDir, rel.ServerVersion) {
		return
	}
	if best, ok, _ := updater.LoadBestStaged(layout.UpdatesDir); ok &&
		versionsEqualNormalized(best.Version, rel.ServerVersion) &&
		updater.VerifyStagedBinary(best) == nil {
		u.update(func(st *UpdateStatus) {
			st.StagedReady = true
			st.StagedVersion = best.Version
		})
		return
	}

	u.mu.Lock()
	if u.status.Applying || u.onlinePreparing > 0 {
		u.mu.Unlock()
		return
	}
	u.autoStaging = true
	u.status.Staging = true
	u.status.Progress = updater.Progress{Stage: updater.StageDownload, Message: "Đang tải sẵn bản cập nhật..."}
	u.mu.Unlock()
	u.c.notifyChange()

	staged, err := u.stageRelease(ctx, e, layout, rel, func(p updater.Progress) {
		u.mu.Lock()
		if !u.status.Applying {
			u.status.Progress = p
		}
		u.mu.Unlock()
		u.c.notifyChange()
	})
	if err != nil {
		msg := config.RedactSecrets(err.Error())
		abortedForApply := errors.Is(err, context.Canceled) && u.isApplyBusy()
		if !abortedForApply {
			slog.Warn("tải sẵn bản cập nhật thất bại", "version", rel.ServerVersion, "error", msg)
		}
		u.mu.Lock()
		u.autoStaging = false
		u.status.Staging = false
		if !u.status.Applying {
			u.status.Progress = updater.Progress{}
			if !abortedForApply {
				u.status.LastCheckError = msg
			}
		}
		u.mu.Unlock()
		u.c.notifyChange()
		return
	}

	u.mu.Lock()
	u.autoStaging = false
	u.status.Staging = false
	if !u.status.Applying {
		u.status.Progress = updater.Progress{}
	}
	u.status.StagedReady = true
	u.status.StagedVersion = staged.Version
	u.mu.Unlock()
	u.c.notifyChange()
}

func (u *updateController) stageLocal(ctx context.Context, filePath string) (updater.StagedUpdate, error) {
	sCtx, releaseStage, err := u.acquireStage(ctx, stageKindLocal)
	if err != nil {
		return updater.StagedUpdate{}, err
	}
	defer releaseStage()

	e, layout, _, err := u.engine()
	if err != nil {
		u.update(func(st *UpdateStatus) {
			st.Staging = false
			if !st.Applying {
				st.Progress = updater.Progress{}
			}
		})
		return updater.StagedUpdate{}, err
	}

	var staged updater.StagedUpdate
	release, err := lockShared(layout.StageLock, updater.ErrUpdateBusy)
	if err == nil {
		staged, err = e.StageLocalFile(sCtx, filePath)
		release()
	}
	if err != nil {
		u.update(func(st *UpdateStatus) {
			st.Staging = false
			if !st.Applying {
				st.Progress = updater.Progress{}
			}
		})
		return updater.StagedUpdate{}, err
	}
	installedVer, installedSchema := e.ProbeInstalled(sCtx, u.c.Snapshot().Server.Version)
	u.update(func(st *UpdateStatus) {
		st.Staging = false
		if !st.Applying {
			st.Progress = updater.Progress{}
		}
		st.InstalledServerVersion = installedVer
		st.InstalledServerSchema = installedSchema
		st.StagedReady = true
		st.StagedVersion = staged.Version
	})
	return staged, nil
}

func (u *updateController) prepareOnlineStage(ctx context.Context, expectedEpoch uint64) (updater.StagedUpdate, error) {
	sCtx, releaseStage, err := u.acquireStage(ctx, stageKindOnline)
	if err != nil {
		return updater.StagedUpdate{}, err
	}
	defer releaseStage()

	if u.isApplying() {
		return updater.StagedUpdate{}, updater.ErrUpdateBusy
	}
	if u.currentEpoch() != expectedEpoch {
		return updater.StagedUpdate{}, context.Canceled
	}

	e, layout, _, err := u.engine()
	if err != nil {
		return updater.StagedUpdate{}, err
	}

	u.mu.Lock()
	hasRel := u.hasRelease && strings.TrimSpace(u.cachedRel.ServerVersion) != ""
	u.mu.Unlock()
	if !hasRel {
		if err := u.checkLocked(sCtx, e, layout, false); err != nil {
			return updater.StagedUpdate{}, err
		}
	}

	u.mu.Lock()
	hasRel = u.hasRelease
	rel := u.cachedRel
	u.mu.Unlock()
	if !hasRel || strings.TrimSpace(rel.ServerVersion) == "" {
		return updater.StagedUpdate{}, updater.ErrNoUpdateAvailable
	}

	installedVer, _ := e.ProbeInstalled(sCtx, u.c.Snapshot().Server.Version)
	if updater.IsReleaseVersion(installedVer) && updater.IsValidSemver(rel.ServerVersion) {
		if cmp, cerr := updater.CompareSemver(rel.ServerVersion, installedVer); cerr == nil && cmp <= 0 {
			return updater.StagedUpdate{}, updater.ErrNoUpdateAvailable
		}
	}

	if best, ok, _ := updater.LoadBestStaged(layout.UpdatesDir); ok &&
		versionsEqualNormalized(best.Version, rel.ServerVersion) &&
		updater.VerifyStagedBinary(best) == nil {
		u.update(func(st *UpdateStatus) {
			st.StagedReady = true
			st.StagedVersion = best.Version
		})
		return best, nil
	}

	u.update(func(st *UpdateStatus) {
		st.Staging = true
		st.LastApplyError = ""
		if !st.Applying {
			st.Progress = updater.Progress{Stage: updater.StageDownload, Message: "Đang tải gói cập nhật..."}
		}
	})
	staged, err := u.stageRelease(sCtx, e, layout, rel, func(p updater.Progress) {
		u.update(func(st *UpdateStatus) {
			if !st.Applying {
				st.Progress = p
			}
		})
	})
	if err != nil {
		msg := config.RedactSecrets(err.Error())
		u.update(func(st *UpdateStatus) {
			st.Staging = false
			if !st.Applying {
				st.Progress = updater.Progress{}
			}
			st.LastApplyError = msg
		})
		return updater.StagedUpdate{}, err
	}
	u.update(func(st *UpdateStatus) {
		st.Staging = false
		if !st.Applying {
			st.Progress = updater.Progress{}
		}
		st.StagedReady = true
		st.StagedVersion = staged.Version
	})
	return staged, nil
}

// stageRelease downloads and unpacks rel unless the other process is staging.
func (u *updateController) stageRelease(ctx context.Context, e *updater.Engine, layout workspace.Layout,
	rel updater.ReleaseInfo, onProgress func(updater.Progress),
) (updater.StagedUpdate, error) {
	release, err := lockShared(layout.StageLock, updater.ErrUpdateBusy)
	if err != nil {
		return updater.StagedUpdate{}, err
	}
	defer release()
	return e.StageRelease(ctx, rel, onProgress)
}

// ---- apply & boot auto-apply ----

func (u *updateController) applyOnline(ctx context.Context) (updater.ApplyResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	epoch, err := u.beginOnlinePrepare()
	if err != nil {
		return updater.ApplyResult{}, err
	}
	defer u.endOnlinePrepare()

	st, err := u.prepareOnlineStage(ctx, epoch)
	if err != nil {
		return updater.ApplyResult{}, err
	}
	return u.applyStagedWithEpoch(ctx, st, epoch, nil)
}

func (u *updateController) applyStaged(ctx context.Context, st updater.StagedUpdate) (updater.ApplyResult, error) {
	return u.applyStagedWithEpoch(ctx, st, 0, nil)
}

// applyStagedGuarded installs st unless beforeStop refuses just before the
// server would be stopped.
func (u *updateController) applyStagedGuarded(ctx context.Context, st updater.StagedUpdate, beforeStop func(context.Context) error) (updater.ApplyResult, error) {
	return u.applyStagedWithEpoch(ctx, st, 0, beforeStop)
}

func (u *updateController) applyStagedWithEpoch(ctx context.Context, st updater.StagedUpdate, expectedEpoch uint64,
	beforeStop func(context.Context) error,
) (updater.ApplyResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if u.c.Uninstalling() {
		return updater.ApplyResult{}, errUninstalling
	}
	if err := u.checkApplyBusy(expectedEpoch); err != nil {
		return updater.ApplyResult{}, err
	}
	if err := u.c.acquireOps(ctx); err != nil {
		return updater.ApplyResult{}, err
	}
	defer u.c.releaseOps()
	if u.c.isClosed() {
		return updater.ApplyResult{}, errCoordinatorClosed
	}
	if u.c.Uninstalling() {
		return updater.ApplyResult{}, errUninstalling
	}
	if expectedEpoch != 0 && expectedEpoch != u.currentEpoch() {
		return updater.ApplyResult{}, context.Canceled
	}
	if err := u.checkApplyBusy(expectedEpoch); err != nil {
		return updater.ApplyResult{}, err
	}

	e, layout, _, err := u.engineWith(beforeStop)
	if err != nil {
		msg := config.RedactSecrets(err.Error())
		u.update(func(status *UpdateStatus) { status.LastApplyError = msg })
		return updater.ApplyResult{}, err
	}
	if !isWithinDir(layout.UpdatesDir, st.ExePath) || (strings.TrimSpace(st.Dir) != "" && !isWithinDir(layout.UpdatesDir, st.Dir)) {
		err := fmt.Errorf("%w: gói cập nhật không thuộc thư mục dữ liệu hiện tại", updater.ErrInvalidPackage)
		msg := config.RedactSecrets(err.Error())
		u.update(func(status *UpdateStatus) { status.LastApplyError = msg })
		return updater.ApplyResult{}, err
	}

	if err := u.beginApply(ctx, expectedEpoch); err != nil {
		return updater.ApplyResult{}, err
	}
	defer u.endApply()

	u.c.backup.pauseScheduler()
	defer u.c.backup.resumeScheduler()
	u.c.backup.lockRun()
	defer u.c.backup.unlockRun()
	release, err := lockShared(layout.JobsLock, updater.ErrUpdateBusy)
	if err != nil {
		return updater.ApplyResult{}, err
	}
	defer release()

	if u.c.isClosed() {
		return updater.ApplyResult{}, errCoordinatorClosed
	}
	if err := ctx.Err(); err != nil {
		return updater.ApplyResult{}, err
	}

	res, applyErr := e.ApplyStaged(ctx, st, u.setProgress)

	probeCtx := context.Background()
	runningVer := u.c.Snapshot().Server.Version
	if applyErr != nil && !res.RolledBack {
		runningVer = ""
	}
	installedVer, installedSchema := e.ProbeInstalled(probeCtx, runningVer)
	stagedReady, stagedVer := detectStagedStatus(layout.UpdatesDir, installedVer)

	u.update(func(status *UpdateStatus) {
		status.InstalledServerVersion = installedVer
		status.InstalledServerSchema = installedSchema
		status.StagedReady = stagedReady
		status.StagedVersion = stagedVer
		if u.hasRelease {
			u.applyReleaseFlagsLocked(status, u.cachedRel, installedVer)
		}
		if applyErr != nil && !errors.Is(applyErr, updater.ErrDeferred) {
			status.LastApplyError = config.RedactSecrets(applyErr.Error())
		} else {
			status.LastApplyError = ""
		}
	})

	notify := u.c.hooks.Notify
	appName := brand.Current().AppName
	switch {
	case errors.Is(applyErr, updater.ErrDeferred):
		slog.Info("server update deferred", "version", st.Version, "reason", applyErr)
	case applyErr == nil:
		toVer := updater.NormalizeVersion(firstNonEmptyString(res.ToVersion, st.Version))
		slog.Info("server update applied", "from", res.FromVersion, "to", toVer, "safety_backup", res.SafetyBackupPath)
		if notify != nil {
			notify("Cập nhật thành công", fmt.Sprintf("Đã cập nhật %s lên phiên bản %s", appName, toVer))
		}
	case res.RolledBack:
		fromVer := fallbackVersionLabel(res.FromVersion)
		slog.Warn("server update failed and rolled back", "from", fromVer, "to", res.ToVersion, "db_restored", res.DBRestored, "error", config.RedactSecrets(applyErr.Error()))
		if notify != nil {
			notify("Cập nhật thất bại", fmt.Sprintf("Cập nhật %s thất bại — đã hoàn tác về %s", appName, fromVer))
		}
	case !errors.Is(applyErr, context.Canceled):
		msg := config.RedactSecrets(applyErr.Error())
		slog.Error("server update failed", "error", msg)
		if notify != nil {
			notify("Cập nhật thất bại", msg)
		}
	}

	return res, applyErr
}

func (u *updateController) applyStagedAtBoot(ctx context.Context, autoStart bool) {
	if ctx.Err() != nil || u.c.isClosed() || u.c.Uninstalling() {
		return
	}
	e, layout, cfg, err := u.engine()
	if err != nil || !cfg.Update.AutoApply {
		return
	}
	if err := updater.CheckUnresolvedJournals(layout); err != nil {
		slog.Warn("bỏ qua tự động cập nhật khi khởi động", "error", config.RedactSecrets(err.Error()))
		return
	}
	st, ok, err := updater.LoadBestStaged(layout.UpdatesDir)
	if err != nil || !ok {
		return
	}

	installedVer, _ := e.ProbeInstalled(ctx, "")
	if !updater.IsReleaseVersion(installedVer) {
		return
	}
	cmp, cerr := updater.CompareSemver(st.Version, installedVer)
	if cerr != nil || cmp <= 0 {
		return
	}
	if isFailedVersion(layout.UpdatesDir, st.Version) {
		return
	}
	if ctx.Err() != nil || u.c.isClosed() {
		return
	}

	res, applyErr := u.applyStaged(context.WithoutCancel(ctx), st)
	if applyErr != nil {
		slog.Warn("boot auto-apply failed", "version", st.Version, "rolled_back", res.RolledBack, "error", config.RedactSecrets(applyErr.Error()))
	}

	if !autoStart && !u.c.isClosed() {
		if svc := u.c.Services(); svc != nil {
			if applyErr == nil || res.RolledBack || anyServiceActive(svc.Snapshot()) {
				stopCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
				defer cancel()
				if serr := svc.StopAll(stopCtx); serr != nil {
					slog.Warn("không dừng được dịch vụ sau khi tự động cập nhật", "error", config.RedactSecrets(serr.Error()))
				}
			}
		}
	}
}

// ---- helpers ----

func normalizedLauncherVersion(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if updater.IsReleaseVersion(trimmed) {
		return updater.NormalizeVersion(trimmed)
	}
	return trimmed
}

func versionsEqualNormalized(a, b string) bool {
	na := updater.NormalizeVersion(a)
	nb := updater.NormalizeVersion(b)
	if na == "" || nb == "" {
		return false
	}
	if updater.IsValidSemver(na) && updater.IsValidSemver(nb) {
		cmp, err := updater.CompareSemver(na, nb)
		return err == nil && cmp == 0
	}
	return strings.EqualFold(na, nb)
}

func isFailedVersion(updatesDir, version string) bool {
	m, ok := updater.ReadFailedMarker(updatesDir)
	if !ok {
		return false
	}
	return versionsEqualNormalized(m.Version, version)
}

func detectStagedStatus(updatesDir, installedVer string) (bool, string) {
	st, ok, err := updater.LoadBestStaged(updatesDir)
	if err != nil || !ok {
		return false, ""
	}
	if st.Source == updater.SourceLocal {
		return true, st.Version
	}
	if isFailedVersion(updatesDir, st.Version) {
		return false, ""
	}
	if !updater.IsReleaseVersion(installedVer) {
		return false, ""
	}
	cmp, cerr := updater.CompareSemver(st.Version, installedVer)
	if cerr != nil || cmp <= 0 {
		return false, ""
	}
	return true, st.Version
}

func isWithinDir(baseDir, target string) bool {
	if strings.TrimSpace(baseDir) == "" || strings.TrimSpace(target) == "" {
		return false
	}
	absBase, err := filepath.Abs(filepath.Clean(baseDir))
	if err != nil {
		return false
	}
	absTarget, err := filepath.Abs(filepath.Clean(target))
	if err != nil {
		return false
	}
	if runtime.GOOS == "windows" {
		absBase = strings.ToLower(absBase)
		absTarget = strings.ToLower(absTarget)
	}
	rel, err := filepath.Rel(absBase, absTarget)
	if err != nil {
		return false
	}
	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func anyServiceActive(snap supervisor.SystemSnapshot) bool {
	active := func(st supervisor.ServiceState) bool {
		return st == supervisor.StateRunning || st == supervisor.StateStarting
	}
	return active(snap.Postgres.State) || active(snap.Server.State)
}

func firstNonEmptyString(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func fallbackVersionLabel(v string) string {
	trimmed := strings.TrimSpace(v)
	if trimmed == "" {
		return "phiên bản trước"
	}
	return updater.NormalizeVersion(trimmed)
}

// ---- Coordinator API ----

func (c *Coordinator) LauncherVersion() string {
	return strings.TrimSpace(c.hooks.LauncherVersion)
}

func (c *Coordinator) CheckForUpdates(ctx context.Context) (UpdateStatus, error) {
	return c.updater.check(ctx, false, false)
}

func (c *Coordinator) StageLocalUpdate(ctx context.Context, filePath string) (updater.StagedUpdate, error) {
	return c.updater.stageLocal(ctx, filePath)
}

func (c *Coordinator) ApplyOnlineUpdate(ctx context.Context) (updater.ApplyResult, error) {
	return c.updater.applyOnline(ctx)
}

func (c *Coordinator) ApplyStagedUpdate(ctx context.Context, st updater.StagedUpdate) (updater.ApplyResult, error) {
	return c.updater.applyStaged(ctx, st)
}

func (c *Coordinator) CancelUpdate() {
	c.updater.cancelStage()
}
