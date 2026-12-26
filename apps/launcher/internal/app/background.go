package app

// Background work is the backup scheduler, the update loop and the tunnel.
// Exactly one process does it for a data directory (ADR-084): the agent when a
// Service mode installation has one, this process otherwise. This file holds the
// only calls that start and stop that work.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/agentstatus"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/backup"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/filelock"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/tunnel"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/updater"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/winservice"
)

type BackgroundMode string

const (
	BackgroundLocal        BackgroundMode = "local"
	BackgroundAgent        BackgroundMode = "agent"
	BackgroundAgentStopped BackgroundMode = "agent_stopped"
)

// BackgroundStatus says who does the background work. Message is empty while
// all is well.
type BackgroundStatus struct {
	Mode    BackgroundMode
	Stale   bool
	Message string
}

const (
	agentStaleAfter     = 20 * time.Second
	defaultOwnerRetry   = 2 * time.Second
	defaultWatchEvery   = time.Second
	defaultConfirmLimit = 10 * time.Second
	confirmPoll         = 50 * time.Millisecond

	prefSeenNotices = "agent_notices_seen"

	msgOwnedElsewhere  = "Một tiến trình khác đang chạy tác vụ nền trên thư mục dữ liệu này."
	msgAgentStopped    = "Dịch vụ nền đang dừng"
	msgAgentUnanswered = "Dịch vụ nền không phản hồi"
)

// ErrAgentUnconfirmed means access was saved as off, but the agent has not
// reported that it is closed.
var ErrAgentUnconfirmed = errors.New("Chưa xác nhận được đã tắt truy cập từ Internet")

// ErrOffNotSaved is the unconfirmed case where nothing was written at all.
var ErrOffNotSaved = fmt.Errorf("%w: Launcher đang bận nên cài đặt chưa được lưu, hãy thử lại sau", ErrAgentUnconfirmed)

type backgroundState struct {
	mu      sync.Mutex
	owner   *filelock.Lock
	blocked bool // another process holds the owner lock

	stopRetry context.CancelFunc
	retryDone chan struct{}
	stopWatch context.CancelFunc
}

// agentOwns reports whether the background agent, not this process, does the
// work. It stays true while the agent is stopped.
func (c *Coordinator) agentOwns() bool {
	mode := c.Config().ServiceMode
	return !c.isAgent && mode.Enabled && mode.AgentServiceName != "" && !c.svcMode.isAgentAbsent()
}

// startBackground starts the background work if it falls to this process.
// Callers hold ops.
func (c *Coordinator) startBackground(ctx context.Context) {
	c.endBackgroundWait()
	if c.isClosed() || c.Layout().Root == "" {
		return
	}
	if c.agentOwns() {
		c.releaseOwnership()
		c.backup.refresh() // the catalog on disk, for this process's own screens
		c.watchAgent()
		return
	}
	if !c.takeOwnership() {
		c.retryOwnership()
		c.notifyChange()
		return
	}
	c.runBackground(ctx)
}

func (c *Coordinator) runBackground(ctx context.Context) {
	c.updater.recoverInterrupted(ctx)
	c.backup.startAfterRecovery()
	c.updater.start()
	c.tunnel.start()
}

// stopBackground stops the work and gives up ownership. Callers hold ops.
func (c *Coordinator) stopBackground(ctx context.Context) error {
	c.endBackgroundWait()
	c.tunnel.stop()
	if err := c.stopJobs(ctx); err != nil {
		return err
	}
	c.releaseOwnership()
	return nil
}

// stopForSwitch stops the background work before the service mode changes. When
// stopping fails it restores what ran, without waiting for the job in the way.
func (c *Coordinator) stopForSwitch(ctx context.Context) error {
	updaterActive := c.updater.hasLoop()
	updaterHadStatus := c.updater.hasLocalStatus()
	backupActive := c.backup.hasScheduler()
	err := c.stopBackground(ctx)
	if err == nil || c.isClosed() {
		return err
	}
	if c.agentOwns() {
		c.startBackground(context.Background())
		return err
	}
	c.updater.resumeAfterFailedStop(updaterActive, updaterHadStatus)
	if backupActive {
		c.backup.resumeAfterFailedStop()
	}
	c.restartTunnel()
	return err
}

// stopJobs stops the backup scheduler and the update loop. The tunnel keeps
// running: it only needs the server port.
func (c *Coordinator) stopJobs(ctx context.Context) error {
	// Both are stopped even when one runs out of time.
	return errors.Join(c.updater.stop(ctx), c.backup.stopContext(ctx))
}

// restartTunnel matches the tunnel to the saved settings, unless another process
// runs it.
func (c *Coordinator) restartTunnel() {
	c.bg.mu.Lock()
	blocked := c.bg.blocked
	c.bg.mu.Unlock()
	if !blocked && !c.agentOwns() {
		c.tunnel.start()
	}
}

func (c *Coordinator) takeOwnership() bool {
	path := c.Layout().OwnerLock
	c.bg.mu.Lock()
	defer c.bg.mu.Unlock()
	if c.bg.owner != nil {
		return true
	}
	lock, err := filelock.TryLock(path)
	if err != nil {
		if !errors.Is(err, filelock.ErrHeld) {
			slog.Warn("không lấy được quyền chạy tác vụ nền", "error", err)
		}
		c.bg.blocked = true
		return false
	}
	c.bg.owner, c.bg.blocked = lock, false
	return true
}

func (c *Coordinator) releaseOwnership() {
	c.bg.mu.Lock()
	defer c.bg.mu.Unlock()
	if err := c.bg.owner.Unlock(); err != nil {
		slog.Warn("không mở được khóa tác vụ nền", "error", err)
	}
	c.bg.owner, c.bg.blocked = nil, false
}

func (c *Coordinator) ownsOrAwaitsBackground() bool {
	c.bg.mu.Lock()
	defer c.bg.mu.Unlock()
	return c.bg.owner != nil || c.bg.blocked
}

func (c *Coordinator) ownsBackground() bool {
	c.bg.mu.Lock()
	defer c.bg.mu.Unlock()
	return c.bg.owner != nil
}

// retryOwnership starts the work as soon as the other process lets go.
func (c *Coordinator) retryOwnership() {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	c.bg.mu.Lock()
	c.bg.stopRetry, c.bg.retryDone = cancel, done
	c.bg.mu.Unlock()
	every := c.ownerRetry
	go func() {
		defer close(done)
		ticker := time.NewTicker(every)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
			if !c.takeOwnership() {
				continue
			}
			if err := c.acquireOps(ctx); err != nil {
				c.releaseOwnership()
				return
			}
			defer c.releaseOps()
			if ctx.Err() != nil || c.isClosed() {
				c.releaseOwnership()
				return
			}
			c.runBackground(context.Background())
			c.notifyChange()
			return
		}
	}()
}

// endBackgroundWait ends the retry and the watch on the agent. The watch is not
// waited for: it calls subscribers, which may need the caller's thread.
func (c *Coordinator) endBackgroundWait() {
	c.bg.mu.Lock()
	stopRetry, retryDone, stopWatch := c.bg.stopRetry, c.bg.retryDone, c.bg.stopWatch
	c.bg.stopRetry, c.bg.retryDone, c.bg.stopWatch = nil, nil, nil
	c.bg.mu.Unlock()
	if stopWatch != nil {
		stopWatch()
	}
	if stopRetry != nil {
		stopRetry()
		<-retryDone
	}
}

// watchAgent refreshes subscribers when the agent reports and shows its notices.
func (c *Coordinator) watchAgent() {
	ctx, cancel := context.WithCancel(context.Background())
	c.bg.mu.Lock()
	c.bg.stopWatch = cancel
	c.bg.mu.Unlock()
	every, path := c.watchEvery, c.Layout().AgentStatusFile
	go func() {
		ticker := time.NewTicker(every)
		defer ticker.Stop()
		var seenAt time.Time
		var seenStale, seenStopped bool
		for {
			f, err := agentstatus.Read(path)
			if ctx.Err() != nil {
				return
			}
			if err == nil {
				c.showNotices(f.Notices)
			}
			stale := err != nil || c.now().Sub(f.WrittenAt) > agentStaleAfter
			// A hung agent that is then stopped changes neither of the others.
			stopped := stale && c.agentStopped()
			if !f.WrittenAt.Equal(seenAt) || stale != seenStale || stopped != seenStopped {
				seenAt, seenStale, seenStopped = f.WrittenAt, stale, stopped
				c.notifyChange()
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}

// showNotices passes each agent notice to the desktop once, across restarts.
func (c *Coordinator) showNotices(notices []agentstatus.Notice) {
	if c.hooks.Notify == nil || c.hooks.GetPref == nil || c.hooks.SetPref == nil || len(notices) == 0 {
		return
	}
	c.noticeMu.Lock()
	defer c.noticeMu.Unlock()
	raw, _ := c.hooks.GetPref(prefSeenNotices)
	seen := strings.Split(raw, ",")
	var ids []string
	var fresh []agentstatus.Notice
	for _, n := range notices {
		ids = append(ids, n.ID)
		if !slices.Contains(seen, n.ID) {
			fresh = append(fresh, n)
		}
	}
	if len(fresh) == 0 {
		return
	}
	// Record first: a notice shown twice is worse than one lost to a crash.
	if err := c.hooks.SetPref(prefSeenNotices, strings.Join(ids, ",")); err != nil {
		slog.Warn("không lưu được thông báo đã xem", "error", err)
		return
	}
	for _, n := range fresh {
		c.hooks.Notify(n.Title, n.Body)
	}
}

// agentFile reads the agent's report. fresh is false when it is missing or old.
func (c *Coordinator) agentFile() (f agentstatus.File, fresh, ok bool) {
	f, err := agentstatus.Read(c.Layout().AgentStatusFile)
	if err != nil {
		return agentstatus.File{}, false, false
	}
	return f, c.now().Sub(f.WrittenAt) <= agentStaleAfter, true
}

// agentStopped reports whether Windows says the agent service is not running.
func (c *Coordinator) agentStopped() bool {
	scm, err := c.svcMode.openSCM()
	if err != nil {
		return false
	}
	defer scm.Close()
	info, err := scm.Query(context.Background(), c.Config().ServiceMode.AgentServiceName)
	return err == nil && (!info.Exists || info.State == winservice.StateStopped)
}

// BackgroundStatus reports who does the background work.
func (c *Coordinator) BackgroundStatus() BackgroundStatus {
	if !c.agentOwns() {
		st := BackgroundStatus{Mode: BackgroundLocal}
		c.bg.mu.Lock()
		if c.bg.blocked {
			st.Message = msgOwnedElsewhere
		}
		c.bg.mu.Unlock()
		return st
	}
	if _, fresh, _ := c.agentFile(); fresh {
		return BackgroundStatus{Mode: BackgroundAgent}
	}
	if c.agentStopped() {
		return BackgroundStatus{Mode: BackgroundAgentStopped, Stale: true, Message: msgAgentStopped}
	}
	return BackgroundStatus{Mode: BackgroundAgent, Stale: true, Message: msgAgentUnanswered}
}

// confirmAccessClosed waits for the agent to report the settings now on disk. A
// stopped agent runs no tunnel, so it needs no report.
func (c *Coordinator) confirmAccessClosed(ctx context.Context) error {
	if !c.agentOwns() {
		return nil
	}
	layout := c.Layout()
	// The same bytes may have been reported before, so the report must also be
	// from after this save.
	saved := c.now()
	deadline := time.Now().Add(c.confirmTimeout)
	for {
		want, err := agentstatus.Fingerprint(layout.ConfigFile, layout.TunnelTokenFile)
		if f, fresh, _ := c.agentFile(); err == nil && fresh && f.Fingerprint == want && !f.WrittenAt.Before(saved) {
			return nil
		}
		if c.agentStopped() {
			return nil
		}
		if time.Now().After(deadline) {
			return ErrAgentUnconfirmed
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(confirmPoll):
		}
	}
}

// TunnelStatus reports Internet access, from the agent when it runs the tunnel.
func (c *Coordinator) TunnelStatus() TunnelStatus {
	if !c.agentOwns() {
		return c.tunnel.snapshot()
	}
	f, fresh, _ := c.agentFile()
	if !fresh {
		st := TunnelStatus{RunStatus: tunnel.RunStatus{State: tunnel.StateOff}, HasToken: c.hasTunnelToken()}
		if c.Config().Tunnel.Enabled {
			st.State, st.Message = tunnel.StateError, c.BackgroundStatus().Message
		}
		return st
	}
	t := f.Tunnel
	return TunnelStatus{
		RunStatus: tunnel.RunStatus{
			State: tunnel.State(t.State), PublicURL: t.PublicURL, Temporary: t.Temporary,
			Message: t.Message, Downloaded: t.Downloaded, Total: t.Total,
		},
		HasToken: t.HasToken,
	}
}

// BackupStatus reports backups. A job running in this process comes first.
func (c *Coordinator) BackupStatus() BackupStatus {
	local := c.backup.snapshot()
	if !c.agentOwns() || local.Job != "" || local.Restoring {
		return local
	}
	f, fresh, ok := c.agentFile()
	if !ok {
		return local
	}
	st := BackupStatus(f.Backup)
	st.AutoEnabled, st.SecondaryDir = local.AutoEnabled, local.SecondaryDir
	if !fresh {
		st.Job, st.Restoring, st.Progress = "", false, backup.Progress{}
	}
	if local.HasLastSuccess && (!st.HasLastSuccess || local.LastSuccess.CreatedAt.After(st.LastSuccess.CreatedAt)) {
		st.LastSuccess, st.HasLastSuccess, st.NextDue = local.LastSuccess, true, local.NextDue
	}
	if local.LastError != "" && local.LastErrorAt.After(st.LastErrorAt) {
		st.LastError, st.LastErrorAt, st.ConsecutiveFailures = local.LastError, local.LastErrorAt, local.ConsecutiveFailures
	}
	return st
}

// UpdateStatus reports updates. A job running in this process, or its own newer
// check, comes first.
func (c *Coordinator) UpdateStatus() UpdateStatus {
	local := c.updater.snapshot()
	if !c.agentOwns() || local.Checking || local.Staging || local.Applying {
		return local
	}
	f, fresh, ok := c.agentFile()
	if !ok {
		return local
	}
	st := UpdateStatus(f.Update)
	if !fresh {
		st.Checking, st.Staging, st.Applying, st.Progress = false, false, false, updater.Progress{}
	}
	// A newer check here knows more about releases, and nothing about what the
	// agent is doing.
	if local.LastCheckedAt.After(st.LastCheckedAt) {
		st.LastCheckedAt, st.LastCheckError = local.LastCheckedAt, local.LastCheckError
		st.LatestServerVersion, st.LatestLauncherVersion = local.LatestServerVersion, local.LatestLauncherVersion
		st.ReleaseNotes, st.ReleaseURL = local.ReleaseNotes, local.ReleaseURL
		st.ServerUpdateAvailable, st.LauncherUpdateAvailable = local.ServerUpdateAvailable, local.LauncherUpdateAvailable
	}
	if local.LastApplyError != "" {
		st.LastApplyError = local.LastApplyError
	}
	if local.StagedReady && !st.StagedReady {
		st.StagedReady, st.StagedVersion = true, local.StagedVersion
	}
	return st
}

// Restoring reports a restore running in this process.
func (c *Coordinator) Restoring() bool { return c.backup.isRestoring() }

// Applying reports an update being installed by this process.
func (c *Coordinator) Applying() bool { return c.updater.isApplying() }
