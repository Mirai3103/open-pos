package supervisor

import (
	"context"
	"fmt"
	"net/http"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/winservice"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

var _ ServiceManager = (*WindowsServiceManager)(nil)

type WinServiceManagerDeps struct {
	SCM            winservice.SCMClient
	ProbePG        func(ctx context.Context, cfg config.Config) (bool, int)
	ProbeServer    func(ctx context.Context, cfg config.Config) (bool, string)
	PollInterval   time.Duration
	StatePollDelay time.Duration
}

// WindowsServiceManager implements supervisor.ServiceManager against native Windows SCM
// services. Unlike ProcessSupervisor, Close() detaches without stopping services.
type WindowsServiceManager struct {
	layout workspace.Layout
	names  winservice.ServiceNames
	deps   WinServiceManagerDeps

	mu       sync.Mutex
	cfg      config.Config
	snap     SystemSnapshot
	subs     map[int]func(SystemSnapshot)
	nextSub  int
	closed   bool
	closeErr error

	pgLogs     *LogBuffer
	serverLogs *LogBuffer

	bgCtx             context.Context
	bgCancel          context.CancelFunc
	healthDone        chan struct{}
	opGate            chan struct{}
	emitWake          chan struct{}
	closeOnce         sync.Once
	scmCloseOnce      sync.Once
	scmCloseErr       error
	opActive          bool
	closeSCMOnRelease bool
	closeWaitTimeout  time.Duration
}

func NewWindowsServiceManager(layout workspace.Layout, cfg config.Config, names winservice.ServiceNames) (*WindowsServiceManager, error) {
	if err := layout.EnsureDirs(); err != nil {
		return nil, err
	}
	scm, err := winservice.OpenSCMReadControl()
	if err != nil {
		return nil, err
	}
	m := NewWindowsServiceManagerWithDeps(layout, cfg, names, WinServiceManagerDeps{SCM: scm})
	go TailFile(m.bgCtx, layout.PostgresLog, m.pgLogs)
	go TailFile(m.bgCtx, layout.ServerLog, m.serverLogs)
	return m, nil
}

func NewWindowsServiceManagerWithDeps(layout workspace.Layout, cfg config.Config, names winservice.ServiceNames, deps WinServiceManagerDeps) *WindowsServiceManager {
	if deps.PollInterval <= 0 {
		deps.PollInterval = 5 * time.Second
	}
	if deps.StatePollDelay <= 0 {
		deps.StatePollDelay = 250 * time.Millisecond
	}
	if deps.ProbePG == nil {
		deps.ProbePG = func(ctx context.Context, c config.Config) (bool, int) {
			return defaultProbePG(ctx, layout, c)
		}
	}
	if deps.ProbeServer == nil {
		deps.ProbeServer = func(ctx context.Context, c config.Config) (bool, string) {
			url := fmt.Sprintf("http://127.0.0.1:%d/health", c.Server.Port)
			return probeServerHealth(ctx, http.DefaultClient, url)
		}
	}

	bgCtx, bgCancel := context.WithCancel(context.Background())
	m := &WindowsServiceManager{
		layout: layout,
		names:  names,
		deps:   deps,
		cfg:    cfg,
		snap: SystemSnapshot{
			Postgres: ServiceStatus{ID: ServicePostgres, State: StateStopped, Port: cfg.Postgres.Port},
			Server:   ServiceStatus{ID: ServiceServer, State: StateStopped, Port: cfg.Server.Port},
		},
		subs:       make(map[int]func(SystemSnapshot)),
		pgLogs:     NewLogBuffer(1000, nil),
		serverLogs: NewLogBuffer(1000, nil),
		bgCtx:            bgCtx,
		bgCancel:         bgCancel,
		healthDone:       make(chan struct{}),
		opGate:           make(chan struct{}, 1),
		emitWake:         make(chan struct{}, 1),
		closeWaitTimeout: 5 * time.Second,
	}
	m.refreshOnce(context.Background())
	go m.healthLoop()
	go m.emitLoop()
	return m
}

func defaultProbePG(ctx context.Context, layout workspace.Layout, cfg config.Config) (bool, int) {
	pid := readPostmasterPID(layout.PGDataDir)
	cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	pgIsReady := filepath.Join(layout.PostgresBinDir, "pg_isready.exe")
	cmd := exec.CommandContext(cctx, pgIsReady,
		"-h", "127.0.0.1",
		"-p", strconv.Itoa(cfg.Postgres.Port),
		"-U", cfg.Postgres.User,
		"-d", cfg.Postgres.Database,
	)
	HideConsoleWindow(cmd)
	if err := cmd.Run(); err != nil {
		return false, pid
	}
	return true, pid
}

func (m *WindowsServiceManager) withOpContext(ctx context.Context) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	opCtx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(m.bgCtx, cancel)
	return opCtx, func() {
		stop()
		cancel()
	}
}

func (m *WindowsServiceManager) acquireOp(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if m.isClosed() {
		return ErrClosed
	}
	select {
	case m.opGate <- struct{}{}:
		m.mu.Lock()
		if m.closed {
			m.mu.Unlock()
			<-m.opGate
			return ErrClosed
		}
		m.opActive = true
		m.mu.Unlock()
		return nil
	case <-m.bgCtx.Done():
		return ErrClosed
	case <-ctx.Done():
		if m.isClosed() {
			return ErrClosed
		}
		return ctx.Err()
	}
}

func (m *WindowsServiceManager) releaseOp() {
	m.mu.Lock()
	m.opActive = false
	shouldClose := m.closeSCMOnRelease
	m.closeSCMOnRelease = false
	m.mu.Unlock()
	if shouldClose {
		_ = m.closeSCM()
	}
	<-m.opGate
}

func (m *WindowsServiceManager) closeSCM() error {
	m.scmCloseOnce.Do(func() {
		if m.deps.SCM != nil {
			m.scmCloseErr = m.deps.SCM.Close()
		}
	})
	return m.scmCloseErr
}

func (m *WindowsServiceManager) beginOp(ctx context.Context) (context.Context, func(), error) {
	if m.isClosed() {
		return nil, nil, ErrClosed
	}
	opCtx, cancel := m.withOpContext(ctx)
	if err := m.acquireOp(opCtx); err != nil {
		cancel()
		return nil, nil, err
	}
	return opCtx, func() {
		m.releaseOp()
		cancel()
	}, nil
}

func (m *WindowsServiceManager) isClosed() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.closed
}

func (m *WindowsServiceManager) getConfig() config.Config {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cfg
}

func (m *WindowsServiceManager) UpdateConfig(cfg config.Config) {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.cfg = cfg
	m.snap.Postgres.Port = cfg.Postgres.Port
	m.snap.Server.Port = cfg.Server.Port
	m.mu.Unlock()
	m.notify()
}

func (m *WindowsServiceManager) Snapshot() SystemSnapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.snap
}

func (m *WindowsServiceManager) Subscribe(fn func(SystemSnapshot)) func() {
	if fn == nil {
		return func() {}
	}
	m.mu.Lock()
	id := m.nextSub
	m.nextSub++
	m.subs[id] = fn
	m.mu.Unlock()
	return func() {
		m.mu.Lock()
		delete(m.subs, id)
		m.mu.Unlock()
	}
}

func (m *WindowsServiceManager) Logs(id ServiceID) LogReader {
	if id == ServicePostgres {
		return m.pgLogs
	}
	return m.serverLogs
}

func (m *WindowsServiceManager) notify() {
	select {
	case m.emitWake <- struct{}{}:
	default:
	}
}

func (m *WindowsServiceManager) emitLoop() {
	for {
		if m.bgCtx.Err() != nil {
			return
		}
		select {
		case <-m.bgCtx.Done():
			return
		case <-m.emitWake:
			if m.bgCtx.Err() != nil {
				return
			}
			m.dispatchSnapshot()
		}
	}
}

func (m *WindowsServiceManager) dispatchSnapshot() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	snap := m.snap
	subs := make([]func(SystemSnapshot), 0, len(m.subs))
	for _, fn := range m.subs {
		subs = append(subs, fn)
	}
	m.mu.Unlock()
	for _, fn := range subs {
		if m.bgCtx.Err() != nil {
			return
		}
		fn(snap)
	}
}

func (m *WindowsServiceManager) healthLoop() {
	defer close(m.healthDone)
	t := time.NewTicker(m.deps.PollInterval)
	defer t.Stop()
	for {
		if m.bgCtx.Err() != nil {
			return
		}
		select {
		case <-m.bgCtx.Done():
			return
		case <-t.C:
			m.refreshOnce(m.bgCtx)
		}
	}
}

func (m *WindowsServiceManager) refreshOnce(ctx context.Context) {
	if m.isClosed() || m.deps.SCM == nil {
		return
	}
	cfg := m.getConfig()
	now := time.Now()

	pgInfo, pgErr := m.deps.SCM.Query(ctx, m.names.PostgresName)
	srvInfo, srvErr := m.deps.SCM.Query(ctx, m.names.ServerName)

	pgState := mapSCMToSupervisorState(pgInfo.State)
	pgHealthy, pgPID := false, int(pgInfo.ProcessID)
	pgLastErr := ""
	if pgErr != nil {
		pgState = StateError
		pgLastErr = pgErr.Error()
	} else if !pgInfo.Exists {
		pgState = StateStopped
	} else if pgState == StateRunning {
		ok, pid := m.deps.ProbePG(ctx, cfg)
		pgHealthy = ok
		if pid > 0 {
			pgPID = pid
		}
	}

	srvState := mapSCMToSupervisorState(srvInfo.State)
	srvHealthy, srvVersion := false, ""
	srvLastErr := ""
	if srvErr != nil {
		srvState = StateError
		srvLastErr = srvErr.Error()
	} else if !srvInfo.Exists {
		srvState = StateStopped
	} else if srvState == StateRunning {
		ok, ver := m.deps.ProbeServer(ctx, cfg)
		srvHealthy = ok
		srvVersion = ver
	}

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	applyRefreshedStatus(&m.snap.Postgres, pgState, cfg.Postgres.Port, pgHealthy, pgPID, "", pgLastErr, now)
	applyRefreshedStatus(&m.snap.Server, srvState, cfg.Server.Port, srvHealthy, int(srvInfo.ProcessID), srvVersion, srvLastErr, now)
	m.mu.Unlock()
	m.notify()
}

func applyRefreshedStatus(st *ServiceStatus, state ServiceState, port int, healthy bool, pid int, version, lastErr string, now time.Time) {
	st.State = state
	st.Port = port
	st.Healthy = healthy
	st.PID = pid
	st.Version = version
	st.LastCheckedAt = now
	st.LastError = lastErr
	if state == StateRunning && st.StartedAt.IsZero() {
		st.StartedAt = now
	} else if state != StateRunning {
		st.StartedAt = time.Time{}
	}
}

func (m *WindowsServiceManager) StartAll(ctx context.Context) error {
	opCtx, done, err := m.beginOp(ctx)
	if err != nil {
		return err
	}
	defer done()
	if err := m.startLocked(opCtx, ServicePostgres); err != nil {
		return err
	}
	return m.startLocked(opCtx, ServiceServer)
}

func (m *WindowsServiceManager) StopAll(ctx context.Context) error {
	opCtx, done, err := m.beginOp(ctx)
	if err != nil {
		return err
	}
	defer done()
	if err := m.stopLocked(opCtx, ServiceServer); err != nil {
		return err
	}
	return m.stopLocked(opCtx, ServicePostgres)
}

func (m *WindowsServiceManager) Start(ctx context.Context, id ServiceID) error {
	opCtx, done, err := m.beginOp(ctx)
	if err != nil {
		return err
	}
	defer done()
	return m.startLocked(opCtx, id)
}

func (m *WindowsServiceManager) Stop(ctx context.Context, id ServiceID) error {
	opCtx, done, err := m.beginOp(ctx)
	if err != nil {
		return err
	}
	defer done()
	return m.stopLocked(opCtx, id)
}

func (m *WindowsServiceManager) Restart(ctx context.Context, id ServiceID) error {
	opCtx, done, err := m.beginOp(ctx)
	if err != nil {
		return err
	}
	defer done()
	if err := m.stopLocked(opCtx, id); err != nil {
		return err
	}
	return m.startLocked(opCtx, id)
}

func (m *WindowsServiceManager) startLocked(ctx context.Context, id ServiceID) error {
	if m.isClosed() {
		return ErrClosed
	}
	if id != ServicePostgres && id != ServiceServer {
		return fmt.Errorf("unknown service %q", id)
	}
	if m.deps.SCM == nil {
		return fmt.Errorf("Windows SCM client is nil")
	}
	if id == ServiceServer {
		if err := m.startLocked(ctx, ServicePostgres); err != nil {
			return err
		}
	}
	name := m.serviceName(id)

	info, err := m.deps.SCM.Query(ctx, name)
	if err != nil {
		if m.isClosed() {
			return ErrClosed
		}
		m.setState(id, StateError, err.Error())
		return err
	}
	if !info.Exists {
		if m.isClosed() {
			return ErrClosed
		}
		m.setState(id, StateError, winservice.ErrServiceNotInstalled.Error())
		return winservice.ErrServiceNotInstalled
	}
	if info.State == winservice.StateRunning && m.isServiceHealthy(ctx, id) {
		m.refreshOnce(ctx)
		if m.isClosed() {
			return ErrClosed
		}
		return nil
	}
	if m.isClosed() {
		return ErrClosed
	}

	m.setState(id, StateStarting, "")
	if info.State != winservice.StateRunning && info.State != winservice.StateStartPending {
		if m.isClosed() {
			return ErrClosed
		}
		if err := m.deps.SCM.Start(ctx, name); err != nil {
			if m.isClosed() {
				return ErrClosed
			}
			m.setState(id, StateError, err.Error())
			return err
		}
	}

	deadline := time.Now().Add(30 * time.Second)
	for {
		if m.isClosed() {
			return ErrClosed
		}
		cur, qerr := m.deps.SCM.Query(ctx, name)
		if qerr != nil {
			if m.isClosed() {
				return ErrClosed
			}
			m.setState(id, StateError, qerr.Error())
			return qerr
		}
		if cur.State == winservice.StateRunning && m.isServiceHealthy(ctx, id) {
			m.refreshOnce(ctx)
			if m.isClosed() {
				return ErrClosed
			}
			return nil
		}
		if time.Now().After(deadline) {
			if m.isClosed() {
				return ErrClosed
			}
			err := fmt.Errorf("quá thời gian chờ dịch vụ %s sẵn sàng", name)
			m.setState(id, StateError, err.Error())
			return err
		}
		if err := m.waitPollDelay(ctx); err != nil {
			return err
		}
	}
}

func (m *WindowsServiceManager) isServiceHealthy(ctx context.Context, id ServiceID) bool {
	cfg := m.getConfig()
	if id == ServicePostgres {
		ok, _ := m.deps.ProbePG(ctx, cfg)
		return ok
	}
	ok, _ := m.deps.ProbeServer(ctx, cfg)
	return ok
}

func (m *WindowsServiceManager) waitPollDelay(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	timer := time.NewTimer(m.deps.StatePollDelay)
	defer timer.Stop()
	select {
	case <-m.bgCtx.Done():
		return ErrClosed
	case <-ctx.Done():
		if m.isClosed() {
			return ErrClosed
		}
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (m *WindowsServiceManager) stopLocked(ctx context.Context, id ServiceID) error {
	if m.isClosed() {
		return ErrClosed
	}
	if id != ServicePostgres && id != ServiceServer {
		return fmt.Errorf("unknown service %q", id)
	}
	if m.deps.SCM == nil {
		return fmt.Errorf("Windows SCM client is nil")
	}
	if id == ServicePostgres {
		// Server depends on PostgreSQL in SCM: stop Server first if active.
		srvInfo, err := m.deps.SCM.Query(ctx, m.names.ServerName)
		if err == nil && srvInfo.Exists && srvInfo.State != winservice.StateStopped {
			if err := m.stopLocked(ctx, ServiceServer); err != nil {
				return err
			}
		} else if err != nil && m.isClosed() {
			return ErrClosed
		}
	}
	name := m.serviceName(id)

	info, err := m.deps.SCM.Query(ctx, name)
	if err != nil {
		if m.isClosed() {
			return ErrClosed
		}
		m.setState(id, StateError, err.Error())
		return err
	}
	if !info.Exists || info.State == winservice.StateStopped {
		m.refreshOnce(ctx)
		if m.isClosed() {
			return ErrClosed
		}
		return nil
	}
	if m.isClosed() {
		return ErrClosed
	}
	m.setState(id, StateStopping, "")
	if m.isClosed() {
		return ErrClosed
	}
	if err := m.deps.SCM.Stop(ctx, name); err != nil {
		if m.isClosed() {
			return ErrClosed
		}
		m.setState(id, StateError, err.Error())
		return err
	}

	timeout := 20 * time.Second
	if id == ServicePostgres {
		timeout = 35 * time.Second
	}
	deadline := time.Now().Add(timeout)
	for {
		if m.isClosed() {
			return ErrClosed
		}
		cur, qerr := m.deps.SCM.Query(ctx, name)
		if qerr != nil {
			if m.isClosed() {
				return ErrClosed
			}
			m.setState(id, StateError, qerr.Error())
			return qerr
		}
		if !cur.Exists || cur.State == winservice.StateStopped {
			m.refreshOnce(ctx)
			if m.isClosed() {
				return ErrClosed
			}
			return nil
		}
		if time.Now().After(deadline) {
			if m.isClosed() {
				return ErrClosed
			}
			err := fmt.Errorf("quá thời gian chờ dừng dịch vụ %s", name)
			m.setState(id, StateError, err.Error())
			return err
		}
		if err := m.waitPollDelay(ctx); err != nil {
			return err
		}
	}
}

// Close detaches from Windows SCM without stopping any running services.
// It is idempotent and returns the first close error.
func (m *WindowsServiceManager) Close() error {
	m.closeOnce.Do(func() {
		m.mu.Lock()
		m.closed = true
		waitTimeout := m.closeWaitTimeout
		m.mu.Unlock()
		if waitTimeout <= 0 {
			waitTimeout = 5 * time.Second
		}
		m.bgCancel()
		<-m.healthDone

		acquireCtx, cancel := context.WithTimeout(context.Background(), waitTimeout)
		defer cancel()
		select {
		case m.opGate <- struct{}{}:
			m.closeErr = m.closeSCM()
			<-m.opGate
		case <-acquireCtx.Done():
			m.mu.Lock()
			if m.opActive {
				m.closeSCMOnRelease = true
				m.mu.Unlock()
				m.closeErr = fmt.Errorf("close windows service manager: %w", acquireCtx.Err())
			} else {
				m.mu.Unlock()
				m.closeErr = m.closeSCM()
			}
		}
	})
	return m.closeErr
}

func (m *WindowsServiceManager) serviceName(id ServiceID) string {
	if id == ServicePostgres {
		return m.names.PostgresName
	}
	return m.names.ServerName
}

func (m *WindowsServiceManager) setState(id ServiceID, st ServiceState, lastErr string) {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	target := &m.snap.Server
	if id == ServicePostgres {
		target = &m.snap.Postgres
	}
	target.State = st
	target.LastError = lastErr
	if st != StateRunning {
		target.Healthy = false
	}
	m.mu.Unlock()
	m.notify()
}

func mapSCMToSupervisorState(st winservice.ServiceState) ServiceState {
	switch st {
	case winservice.StateRunning:
		return StateRunning
	case winservice.StateStartPending:
		return StateStarting
	case winservice.StateStopPending:
		return StateStopping
	case winservice.StateStopped:
		return StateStopped
	default:
		return StateStopped
	}
}
