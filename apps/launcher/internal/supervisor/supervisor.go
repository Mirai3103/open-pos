package supervisor

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/brand"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

// ErrClosed is returned when an operation targets a supervisor that has
// already been closed. No process may be started after Close returns.
var ErrClosed = errors.New("dịch vụ đã bị đóng")

type crashTracker struct {
	mu      sync.Mutex
	max     int
	window  time.Duration
	stamps  []time.Time
	backoff []time.Duration
}

func newCrashTracker(max int, window time.Duration) *crashTracker {
	return &crashTracker{
		max:     max,
		window:  window,
		backoff: []time.Duration{2 * time.Second, 5 * time.Second, 15 * time.Second},
	}
}

func (c *crashTracker) NextDelay(now time.Time) (time.Duration, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	cutoff := now.Add(-c.window)
	kept := c.stamps[:0]
	for _, ts := range c.stamps {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	c.stamps = kept
	if len(c.stamps) >= c.max {
		return 0, false
	}
	idx := len(c.stamps)
	if idx >= len(c.backoff) {
		idx = len(c.backoff) - 1
	}
	c.stamps = append(c.stamps, now)
	return c.backoff[idx], true
}

type ProcessSupervisor struct {
	layout       workspace.Layout
	backend      runtimeBackend
	onCrashAlert func(msg string)

	mu            sync.Mutex
	cfg           config.Config
	snap          SystemSnapshot
	closed        bool
	serverDesired bool
	pgLogs        *LogBuffer
	serverLogs    *LogBuffer
	serverSink    *RotatingFileWriter
	subs          map[int]func(SystemSnapshot)
	nextSub       int
	crashes       *crashTracker
	bgCtx         context.Context
	bgCancel      context.CancelFunc

	// opGate is a size-1 semaphore serializing lifecycle operations while
	// allowing waiting callers to respect ctx cancellation.
	opGate chan struct{}

	// emitWake coalesces snapshot notifications onto a single goroutine so
	// subscriber callbacks never run under supervisor locks.
	emitWake chan struct{}

	closeOnce sync.Once
	closeErr  error
}

func NewProcessSupervisor(layout workspace.Layout, cfg config.Config, onCrashAlert func(string)) (*ProcessSupervisor, error) {
	if err := layout.EnsureDirs(); err != nil {
		return nil, err
	}
	sink, err := NewRotatingFileWriter(layout.ServerLog, 10*1024*1024, 5)
	if err != nil {
		return nil, err
	}
	serverBuf := NewLogBuffer(1000, sink)
	be, err := newLocalBackend(layout, cfg, serverBuf)
	if err != nil {
		_ = sink.Close()
		return nil, err
	}
	sup := newProcessSupervisorWithBackend(layout, cfg, be, onCrashAlert)
	sup.serverLogs = serverBuf
	sup.serverSink = sink
	go TailFile(sup.bgCtx, layout.PostgresLog, sup.pgLogs)
	return sup, nil
}

func newProcessSupervisorWithBackend(layout workspace.Layout, cfg config.Config, be runtimeBackend, onCrashAlert func(string)) *ProcessSupervisor {
	bgCtx, bgCancel := context.WithCancel(context.Background())
	s := &ProcessSupervisor{
		layout:       layout,
		backend:      be,
		onCrashAlert: onCrashAlert,
		cfg:          cfg,
		snap: SystemSnapshot{
			Postgres: ServiceStatus{ID: ServicePostgres, State: StateStopped, Port: cfg.Postgres.Port},
			Server:   ServiceStatus{ID: ServiceServer, State: StateStopped, Port: cfg.Server.Port},
		},
		pgLogs:     NewLogBuffer(1000, nil),
		serverLogs: NewLogBuffer(1000, nil),
		subs:       make(map[int]func(SystemSnapshot)),
		crashes:    newCrashTracker(3, 2*time.Minute),
		bgCtx:      bgCtx,
		bgCancel:   bgCancel,
		opGate:     make(chan struct{}, 1),
		emitWake:   make(chan struct{}, 1),
	}
	go s.healthLoop()
	go s.emitLoop()
	return s
}

func (s *ProcessSupervisor) acquireOp(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	select {
	case s.opGate <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *ProcessSupervisor) releaseOp() {
	<-s.opGate
}

func (s *ProcessSupervisor) isClosed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}

func (s *ProcessSupervisor) UpdateConfig(cfg config.Config) {
	if s.isClosed() {
		return
	}
	s.mu.Lock()
	s.cfg = cfg
	s.snap.Postgres.Port = cfg.Postgres.Port
	s.snap.Server.Port = cfg.Server.Port
	s.mu.Unlock()
	if lb, ok := s.backend.(*localBackend); ok {
		lb.updateConfig(cfg)
	}
	s.emit()
}

func (s *ProcessSupervisor) StartAll(ctx context.Context) error {
	if s.isClosed() {
		return ErrClosed
	}
	if err := s.acquireOp(ctx); err != nil {
		return err
	}
	defer s.releaseOp()
	if s.isClosed() {
		return ErrClosed
	}
	if err := s.startLocked(ctx, ServicePostgres); err != nil {
		return err
	}
	return s.startLocked(ctx, ServiceServer)
}

func (s *ProcessSupervisor) StopAll(ctx context.Context) error {
	if err := s.acquireOp(ctx); err != nil {
		return err
	}
	defer s.releaseOp()
	srvErr := s.stopLocked(ctx, ServiceServer)
	pgErr := s.stopLocked(ctx, ServicePostgres)
	if srvErr != nil {
		return srvErr
	}
	return pgErr
}

func (s *ProcessSupervisor) Start(ctx context.Context, id ServiceID) error {
	if s.isClosed() {
		return ErrClosed
	}
	if err := s.acquireOp(ctx); err != nil {
		return err
	}
	defer s.releaseOp()
	if s.isClosed() {
		return ErrClosed
	}
	return s.startLocked(ctx, id)
}

func (s *ProcessSupervisor) startLocked(ctx context.Context, id ServiceID) error {
	if s.isClosed() {
		return ErrClosed
	}
	switch id {
	case ServicePostgres:
		s.setPG(func(st *ServiceStatus) { st.State = StateStarting; st.LastError = "" })
		if s.isClosed() {
			return ErrClosed
		}
		pid, err := s.backend.startPG(ctx)
		if err != nil {
			if s.isClosed() {
				return ErrClosed
			}
			s.setPG(func(st *ServiceStatus) { st.State = StateError; st.Healthy = false; st.LastError = err.Error() })
			return err
		}
		if s.isClosed() {
			stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			_ = s.backend.stopPG(stopCtx)
			cancel()
			return ErrClosed
		}
		if err := s.waitReady(ctx, 15*time.Second, func() bool {
			ok, _ := s.backend.checkPG(ctx)
			return ok
		}); err != nil {
			stopCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			_ = s.backend.stopPG(stopCtx)
			cancel()
			if errors.Is(err, ErrClosed) || s.isClosed() {
				return ErrClosed
			}
			s.setPG(func(st *ServiceStatus) {
				st.State = StateError
				st.Healthy = false
				st.LastError = "PostgreSQL không phản hồi pg_isready"
			})
			return err
		}
		if s.isClosed() {
			stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			_ = s.backend.stopPG(stopCtx)
			cancel()
			return ErrClosed
		}
		s.setPG(func(st *ServiceStatus) {
			st.State = StateRunning
			st.PID = pid
			st.Healthy = true
			st.StartedAt = time.Now()
			st.LastCheckedAt = time.Now()
			st.LastError = ""
		})
		return nil

	case ServiceServer:
		if ok, _ := s.backend.checkPG(ctx); !ok {
			return fmt.Errorf("PostgreSQL chưa chạy; hãy khởi động PostgreSQL trước")
		}
		s.mu.Lock()
		if s.closed {
			s.mu.Unlock()
			return ErrClosed
		}
		s.serverDesired = true
		s.mu.Unlock()
		s.setServer(func(st *ServiceStatus) { st.State = StateStarting; st.LastError = "" })
		if s.isClosed() {
			s.mu.Lock()
			s.serverDesired = false
			s.mu.Unlock()
			return ErrClosed
		}

		pid, err := s.backend.startServer(ctx, s.handleServerExit)
		if err != nil {
			s.mu.Lock()
			s.serverDesired = false
			closed := s.closed
			s.mu.Unlock()
			if closed {
				return ErrClosed
			}
			s.setServer(func(st *ServiceStatus) {
				st.State = StateError
				st.PID = 0
				st.Healthy = false
				st.LastError = err.Error()
			})
			return err
		}
		if s.isClosed() {
			s.mu.Lock()
			s.serverDesired = false
			s.mu.Unlock()
			stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			_ = s.backend.stopServer(stopCtx)
			cancel()
			return ErrClosed
		}
		var ver string
		if err := s.waitReady(ctx, 30*time.Second, func() bool {
			ok, v := s.backend.checkServer(ctx)
			if v != "" {
				ver = v
			}
			return ok
		}); err != nil {
			s.mu.Lock()
			s.serverDesired = false
			s.mu.Unlock()
			stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			_ = s.backend.stopServer(stopCtx)
			cancel()
			if errors.Is(err, ErrClosed) || s.isClosed() {
				return ErrClosed
			}
			s.setServer(func(st *ServiceStatus) {
				st.State = StateError
				st.PID = 0
				st.Healthy = false
				st.LastError = brand.Current().AppName + " Server không vượt qua kiểm tra /health"
			})
			return err
		}
		if s.isClosed() {
			s.mu.Lock()
			s.serverDesired = false
			s.mu.Unlock()
			stopCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			_ = s.backend.stopServer(stopCtx)
			cancel()
			return ErrClosed
		}
		s.setServer(func(st *ServiceStatus) {
			st.State = StateRunning
			st.PID = pid
			st.Version = ver
			st.Healthy = true
			st.StartedAt = time.Now()
			st.LastCheckedAt = time.Now()
			st.LastError = ""
		})
		return nil
	default:
		return fmt.Errorf("unknown service %q", id)
	}
}

func (s *ProcessSupervisor) Stop(ctx context.Context, id ServiceID) error {
	if err := s.acquireOp(ctx); err != nil {
		return err
	}
	defer s.releaseOp()
	return s.stopLocked(ctx, id)
}

func (s *ProcessSupervisor) stopLocked(ctx context.Context, id ServiceID) error {
	switch id {
	case ServiceServer:
		s.mu.Lock()
		s.serverDesired = false
		s.mu.Unlock()
		s.setServer(func(st *ServiceStatus) { st.State = StateStopping })
		err := s.backend.stopServer(ctx)
		if err != nil {
			s.setServer(func(st *ServiceStatus) {
				st.State = StateError
				st.Healthy = false
				st.LastError = err.Error()
			})
			return err
		}
		s.setServer(func(st *ServiceStatus) {
			st.State = StateStopped
			st.PID = 0
			st.Healthy = false
			st.StartedAt = time.Time{}
		})
		return nil

	case ServicePostgres:
		s.setPG(func(st *ServiceStatus) { st.State = StateStopping })
		err := s.backend.stopPG(ctx)
		if err != nil {
			s.setPG(func(st *ServiceStatus) {
				st.State = StateError
				st.Healthy = false
				st.LastError = err.Error()
			})
			return err
		}
		s.setPG(func(st *ServiceStatus) {
			st.State = StateStopped
			st.PID = 0
			st.Healthy = false
			st.StartedAt = time.Time{}
		})
		return nil
	default:
		return fmt.Errorf("unknown service %q", id)
	}
}

func (s *ProcessSupervisor) Restart(ctx context.Context, id ServiceID) error {
	if s.isClosed() {
		return ErrClosed
	}
	if err := s.acquireOp(ctx); err != nil {
		return err
	}
	defer s.releaseOp()
	if s.isClosed() {
		return ErrClosed
	}
	if err := s.stopLocked(ctx, id); err != nil {
		return err
	}
	return s.startLocked(ctx, id)
}

func (s *ProcessSupervisor) handleServerExit(exitErr error) {
	s.mu.Lock()
	desired := s.serverDesired && !s.closed
	autoRestart := s.cfg.Behavior.AutoRestartOnCrash
	s.mu.Unlock()

	if !desired {
		return
	}
	appName := brand.Current().AppName
	msg := appName + " Server dừng bất ngờ"
	if exitErr != nil {
		msg = fmt.Sprintf("%s Server thoát bất thường: %v", appName, exitErr)
	}
	if !autoRestart {
		if !s.mutateServerIfDesired(func(st *ServiceStatus) bool {
			st.State = StateError
			st.PID = 0
			st.Healthy = false
			st.LastError = msg
			return true
		}) {
			return
		}
		if s.onCrashAlert != nil {
			s.onCrashAlert(msg)
		}
		return
	}

	delay, ok := s.crashes.NextDelay(time.Now())
	if !ok {
		if !s.mutateServerIfDesired(func(st *ServiceStatus) bool {
			st.State = StateError
			st.PID = 0
			st.Healthy = false
			st.LastError = "Server gặp sự cố liên tục (quá 3 lần trong 2 phút). Vui lòng xem Nhật ký."
			return true
		}) {
			return
		}
		if s.onCrashAlert != nil {
			s.onCrashAlert(appName + " Server gặp sự cố liên tục — cần kiểm tra Nhật ký.")
		}
		return
	}

	if !s.mutateServerIfDesired(func(st *ServiceStatus) bool {
		st.State = StateStarting
		st.PID = 0
		st.Healthy = false
		st.LastError = fmt.Sprintf("%s — tự khởi động lại sau %s...", msg, delay)
		return true
	}) {
		return
	}

	go func() {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-s.bgCtx.Done():
			return
		case <-timer.C:
		}
		// Serialize the restart with Stop/Restart so a stop during backoff
		// cannot be overwritten by a late auto-restart.
		if err := s.acquireOp(s.bgCtx); err != nil {
			return
		}
		defer s.releaseOp()
		s.mu.Lock()
		desired := s.serverDesired && !s.closed
		s.mu.Unlock()
		if !desired {
			return
		}
		err := s.startLocked(s.bgCtx, ServiceServer)
		if err != nil {
			if errors.Is(err, ErrClosed) || s.isClosed() {
				return
			}
			s.setServer(func(st *ServiceStatus) {
				st.State = StateError
				st.PID = 0
				st.Healthy = false
				st.LastError = err.Error()
			})
			if s.onCrashAlert != nil {
				s.onCrashAlert(fmt.Sprintf("%s Server không tự khởi động lại được: %v", appName, err))
			}
		}
	}()
}

func (s *ProcessSupervisor) healthLoop() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.bgCtx.Done():
			return
		case <-ticker.C:
			s.pollOnce()
		}
	}
}

func (s *ProcessSupervisor) pollOnce() {
	if s.isClosed() {
		return
	}
	snap := s.Snapshot()
	if snap.Postgres.State == StateRunning {
		ok, pid := s.backend.checkPG(s.bgCtx)
		s.mutatePG(func(st *ServiceStatus) bool {
			if st.State != StateRunning {
				return false
			}
			st.Healthy = ok
			st.LastCheckedAt = time.Now()
			if pid > 0 {
				st.PID = pid
			}
			if !ok {
				st.LastError = "PostgreSQL không phản hồi"
			} else {
				st.LastError = ""
			}
			return true
		})
	}
	if snap.Server.State == StateRunning {
		ok, ver := s.backend.checkServer(s.bgCtx)
		s.mutateServer(func(st *ServiceStatus) bool {
			if st.State != StateRunning {
				return false
			}
			st.Healthy = ok
			st.LastCheckedAt = time.Now()
			if ver != "" {
				st.Version = ver
			}
			if !ok {
				st.LastError = "Kiểm tra /health thất bại"
			} else {
				st.LastError = ""
			}
			return true
		})
	}
}

func (s *ProcessSupervisor) Snapshot() SystemSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snap
}

func (s *ProcessSupervisor) Subscribe(fn func(SystemSnapshot)) func() {
	s.mu.Lock()
	id := s.nextSub
	s.nextSub++
	s.subs[id] = fn
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		delete(s.subs, id)
		s.mu.Unlock()
	}
}

func (s *ProcessSupervisor) Logs(id ServiceID) LogReader {
	if id == ServicePostgres {
		return s.pgLogs
	}
	return s.serverLogs
}

func (s *ProcessSupervisor) Close() error {
	return s.CloseContext(context.Background())
}

// CloseContext closes the supervisor, waiting for in-flight operations using
// ctx. It is idempotent: repeated calls return the first close result.
func (s *ProcessSupervisor) CloseContext(ctx context.Context) error {
	s.closeOnce.Do(func() {
		s.mu.Lock()
		s.closed = true
		s.serverDesired = false
		s.mu.Unlock()
		s.bgCancel()

		acquireCtx := ctx
		if acquireCtx == nil {
			acquireCtx = context.Background()
		}
		if _, hasDeadline := acquireCtx.Deadline(); !hasDeadline {
			var cancel context.CancelFunc
			acquireCtx, cancel = context.WithTimeout(acquireCtx, 10*time.Second)
			defer cancel()
		}
		acquired := false
		if err := s.acquireOp(acquireCtx); err == nil {
			acquired = true
		} else {
			s.closeErr = fmt.Errorf("close supervisor: %w", err)
		}

		if lb, ok := s.backend.(*localBackend); ok {
			if err := lb.close(); err != nil && s.closeErr == nil {
				s.closeErr = err
			}
		}
		if s.serverSink != nil {
			if err := s.serverSink.Close(); err != nil && s.closeErr == nil {
				s.closeErr = err
			}
		}
		if acquired {
			s.releaseOp()
		}
	})
	return s.closeErr
}

func (s *ProcessSupervisor) setPG(fn func(*ServiceStatus)) {
	s.mutatePG(func(st *ServiceStatus) bool {
		fn(st)
		return true
	})
}

func (s *ProcessSupervisor) mutatePG(fn func(*ServiceStatus) bool) bool {
	s.mu.Lock()
	applied := fn(&s.snap.Postgres)
	s.mu.Unlock()
	if applied {
		s.emit()
	}
	return applied
}

func (s *ProcessSupervisor) setServer(fn func(*ServiceStatus)) {
	s.mutateServer(func(st *ServiceStatus) bool {
		fn(st)
		return true
	})
}

func (s *ProcessSupervisor) mutateServer(fn func(*ServiceStatus) bool) bool {
	s.mu.Lock()
	applied := fn(&s.snap.Server)
	s.mu.Unlock()
	if applied {
		s.emit()
	}
	return applied
}

func (s *ProcessSupervisor) mutateServerIfDesired(fn func(*ServiceStatus) bool) bool {
	s.mu.Lock()
	if !s.serverDesired {
		s.mu.Unlock()
		return false
	}
	applied := fn(&s.snap.Server)
	s.mu.Unlock()
	if applied {
		s.emit()
	}
	return applied
}

func (s *ProcessSupervisor) emit() {
	select {
	case s.emitWake <- struct{}{}:
	default:
	}
}

func (s *ProcessSupervisor) emitLoop() {
	for {
		if s.bgCtx.Err() != nil {
			return
		}
		select {
		case <-s.bgCtx.Done():
			return
		case <-s.emitWake:
			if s.bgCtx.Err() != nil {
				return
			}
			s.dispatchSnapshot()
		}
	}
}

func (s *ProcessSupervisor) dispatchSnapshot() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	snap := s.snap
	subs := make([]func(SystemSnapshot), 0, len(s.subs))
	for _, fn := range s.subs {
		subs = append(subs, fn)
	}
	s.mu.Unlock()
	for _, fn := range subs {
		if s.bgCtx.Err() != nil {
			return
		}
		fn(snap)
	}
}

// waitReady waits until check passes, the caller context is done, the
// supervisor closes, or timeout elapses. It never holds supervisor locks.
func (s *ProcessSupervisor) waitReady(ctx context.Context, timeout time.Duration, check func() bool) error {
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	if check() {
		return nil
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-s.bgCtx.Done():
			if s.isClosed() {
				return ErrClosed
			}
			return context.Canceled
		case <-deadline.C:
			return fmt.Errorf("timeout after %s", timeout)
		case <-tick.C:
			if s.isClosed() {
				return ErrClosed
			}
			if check() {
				return nil
			}
		}
	}
}
