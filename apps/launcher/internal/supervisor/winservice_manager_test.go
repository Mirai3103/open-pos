package supervisor

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/Mirai3103/open-pos/apps/launcher/internal/config"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/winservice"
	"github.com/Mirai3103/open-pos/apps/launcher/internal/workspace"
)

type fakeManagerSCM struct {
	mu         sync.Mutex
	states     map[string]winservice.ServiceState
	pids       map[string]uint32
	starts     []string
	stops      []string
	closeCount int
	closed     bool
}

func newFakeManagerSCM(pgState, srvState winservice.ServiceState) *fakeManagerSCM {
	return &fakeManagerSCM{
		states: map[string]winservice.ServiceState{
			"OpenPOS-PostgreSQL": pgState,
			"OpenPOS-Server":     srvState,
		},
		pids: map[string]uint32{
			"OpenPOS-PostgreSQL": 4242,
			"OpenPOS-Server":     5353,
		},
	}
}

func (f *fakeManagerSCM) Query(_ context.Context, name string) (winservice.ServiceInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	st, ok := f.states[name]
	var pid uint32
	if st == winservice.StateRunning {
		pid = f.pids[name]
	}
	return winservice.ServiceInfo{
		Name:      name,
		Exists:    ok,
		State:     st,
		ProcessID: pid,
	}, nil
}

func (f *fakeManagerSCM) Start(_ context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.states[name]; !ok {
		return winservice.ErrServiceNotInstalled
	}
	f.starts = append(f.starts, name)
	f.states[name] = winservice.StateRunning
	return nil
}

func (f *fakeManagerSCM) Stop(_ context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.states[name]; !ok {
		return winservice.ErrServiceNotInstalled
	}
	f.stops = append(f.stops, name)
	f.states[name] = winservice.StateStopped
	return nil
}

func (f *fakeManagerSCM) CreateOrUpdate(context.Context, winservice.ServiceConfigSpec) error {
	return nil
}
func (f *fakeManagerSCM) Delete(context.Context, string) error { return nil }
func (f *fakeManagerSCM) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = true
	f.closeCount++
	return nil
}

func newTestWinServiceManager(t *testing.T, scm *fakeManagerSCM) (*WindowsServiceManager, winservice.ServiceNames) {
	t.Helper()
	layout := workspace.NewLayout(t.TempDir())
	if err := layout.EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs: %v", err)
	}
	cfg := config.Default()
	names := winservice.DefaultNames("Open POS")
	mgr := NewWindowsServiceManagerWithDeps(layout, cfg, names, WinServiceManagerDeps{
		SCM: scm,
		ProbePG: func(_ context.Context, _ config.Config) (bool, int) {
			scm.mu.Lock()
			defer scm.mu.Unlock()
			return scm.states[names.PostgresName] == winservice.StateRunning, 4242
		},
		ProbeServer: func(_ context.Context, _ config.Config) (bool, string) {
			scm.mu.Lock()
			defer scm.mu.Unlock()
			return scm.states[names.ServerName] == winservice.StateRunning, "v1.2.3"
		},
		PollInterval:   20 * time.Millisecond,
		StatePollDelay: 5 * time.Millisecond,
	})
	return mgr, names
}

func TestWindowsServiceManager_StartStopRestartAndCloseNeverStopsServices(t *testing.T) {
	scm := newFakeManagerSCM(winservice.StateStopped, winservice.StateStopped)
	mgr, _ := newTestWinServiceManager(t, scm)

	if err := mgr.StartAll(context.Background()); err != nil {
		t.Fatalf("StartAll: %v", err)
	}
	snap := mgr.Snapshot()
	if snap.Postgres.State != StateRunning || !snap.Postgres.Healthy || snap.Postgres.PID != 4242 {
		t.Fatalf("unexpected PG snapshot: %+v", snap.Postgres)
	}
	if snap.Server.State != StateRunning || !snap.Server.Healthy || snap.Server.Version != "v1.2.3" {
		t.Fatalf("unexpected Server snapshot: %+v", snap.Server)
	}

	if err := mgr.Stop(context.Background(), ServiceServer); err != nil {
		t.Fatalf("Stop(server): %v", err)
	}
	if mgr.Snapshot().Server.State != StateStopped {
		t.Fatalf("expected Server stopped, got %+v", mgr.Snapshot().Server)
	}
	if mgr.Snapshot().Postgres.State != StateRunning {
		t.Fatalf("expected PG still running when stopping only server")
	}

	if err := mgr.Restart(context.Background(), ServiceServer); err != nil {
		t.Fatalf("Restart(server): %v", err)
	}
	if mgr.Snapshot().Server.State != StateRunning {
		t.Fatalf("expected Server running after restart")
	}

	// Critical anti-goal: Close() must NEVER call Stop on SCM services.
	scm.mu.Lock()
	stopsBeforeClose := len(scm.stops)
	scm.mu.Unlock()
	if err := mgr.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	scm.mu.Lock()
	defer scm.mu.Unlock()
	if len(scm.stops) != stopsBeforeClose {
		t.Fatalf("Close() called SCM Stop unexpectedly: stops=%v", scm.stops)
	}
	if !scm.closed {
		t.Fatal("expected SCM handle closed")
	}
}

func TestWindowsServiceManager_StartPostgresVsStartServerOrdering(t *testing.T) {
	t.Run("Start(Postgres) starts only Postgres", func(t *testing.T) {
		scm := newFakeManagerSCM(winservice.StateStopped, winservice.StateStopped)
		mgr, names := newTestWinServiceManager(t, scm)
		defer mgr.Close()

		if err := mgr.Start(context.Background(), ServicePostgres); err != nil {
			t.Fatalf("Start(Postgres): %v", err)
		}
		scm.mu.Lock()
		starts := append([]string(nil), scm.starts...)
		scm.mu.Unlock()
		if len(starts) != 1 || starts[0] != names.PostgresName {
			t.Fatalf("starts = %v, want [%s]", starts, names.PostgresName)
		}
		if mgr.Snapshot().Server.State != StateStopped {
			t.Fatalf("Server should remain stopped, got %s", mgr.Snapshot().Server.State)
		}
	})

	t.Run("Start(Server) starts Postgres first when stopped", func(t *testing.T) {
		scm := newFakeManagerSCM(winservice.StateStopped, winservice.StateStopped)
		mgr, names := newTestWinServiceManager(t, scm)
		defer mgr.Close()

		if err := mgr.Start(context.Background(), ServiceServer); err != nil {
			t.Fatalf("Start(Server): %v", err)
		}
		scm.mu.Lock()
		starts := append([]string(nil), scm.starts...)
		scm.mu.Unlock()
		if len(starts) != 2 || starts[0] != names.PostgresName || starts[1] != names.ServerName {
			t.Fatalf("starts = %v, want [%s %s]", starts, names.PostgresName, names.ServerName)
		}
	})

	t.Run("Start(Server) skips SCM.Start on Postgres when already running", func(t *testing.T) {
		scm := newFakeManagerSCM(winservice.StateRunning, winservice.StateStopped)
		mgr, names := newTestWinServiceManager(t, scm)
		defer mgr.Close()

		if err := mgr.Start(context.Background(), ServiceServer); err != nil {
			t.Fatalf("Start(Server): %v", err)
		}
		scm.mu.Lock()
		starts := append([]string(nil), scm.starts...)
		scm.mu.Unlock()
		if len(starts) != 1 || starts[0] != names.ServerName {
			t.Fatalf("starts = %v, want [%s]", starts, names.ServerName)
		}
	})
}

func TestWindowsServiceManager_CloseDoesNotDeadlockWithBlockingSubscriber(t *testing.T) {
	scm := newFakeManagerSCM(winservice.StateStopped, winservice.StateStopped)
	mgr, _ := newTestWinServiceManager(t, scm)

	entered := make(chan struct{})
	release := make(chan struct{})
	var closeRelease sync.Once
	defer closeRelease.Do(func() { close(release) })

	mgr.Subscribe(func(SystemSnapshot) {
		select {
		case <-entered:
		default:
			close(entered)
		}
		<-release
	})

	if err := mgr.Start(context.Background(), ServicePostgres); err != nil {
		t.Fatalf("Start(Postgres): %v", err)
	}
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("subscriber was never invoked")
	}

	closeErr := make(chan error, 1)
	go func() { closeErr <- mgr.Close() }()
	select {
	case err := <-closeErr:
		if err != nil {
			t.Fatalf("Close: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Close deadlocked while subscriber blocked")
	}
	closeRelease.Do(func() { close(release) })
}

func TestWindowsServiceManager_StopPostgresStopsServerFirst(t *testing.T) {
	scm := newFakeManagerSCM(winservice.StateRunning, winservice.StateRunning)
	mgr, names := newTestWinServiceManager(t, scm)
	defer mgr.Close()

	if err := mgr.Stop(context.Background(), ServicePostgres); err != nil {
		t.Fatalf("Stop(Postgres): %v", err)
	}

	scm.mu.Lock()
	stops := append([]string(nil), scm.stops...)
	scm.mu.Unlock()
	if len(stops) != 2 || stops[0] != names.ServerName || stops[1] != names.PostgresName {
		t.Fatalf("stops = %v, want [%s %s]", stops, names.ServerName, names.PostgresName)
	}
	snap := mgr.Snapshot()
	if snap.Server.State != StateStopped || snap.Postgres.State != StateStopped {
		t.Fatalf("expected both services stopped, got %+v", snap)
	}
}

func TestWindowsServiceManager_SubscribeNotificationsAndUnsubscribe(t *testing.T) {
	scm := newFakeManagerSCM(winservice.StateStopped, winservice.StateStopped)
	mgr, _ := newTestWinServiceManager(t, scm)
	defer mgr.Close()

	ch := make(chan SystemSnapshot, 16)
	unsub := mgr.Subscribe(func(snap SystemSnapshot) {
		select {
		case ch <- snap:
		default:
		}
	})

	if err := mgr.Start(context.Background(), ServicePostgres); err != nil {
		t.Fatalf("Start(Postgres): %v", err)
	}

	deadline := time.After(2 * time.Second)
	gotRunning := false
	for !gotRunning {
		select {
		case snap := <-ch:
			if snap.Postgres.State == StateRunning && snap.Postgres.Healthy {
				gotRunning = true
			}
		case <-deadline:
			t.Fatal("timed out waiting for Subscribe notification of running Postgres")
		}
	}

	unsub()
	// Drain any pending snapshots after unsubscribe.
	time.Sleep(30 * time.Millisecond)
	for len(ch) > 0 {
		<-ch
	}

	if err := mgr.Stop(context.Background(), ServicePostgres); err != nil {
		t.Fatalf("Stop(Postgres): %v", err)
	}
	time.Sleep(40 * time.Millisecond)
	if len(ch) != 0 {
		t.Fatalf("received %d notifications after unsubscribe", len(ch))
	}
}

func TestWindowsServiceManager_UpdateConfig(t *testing.T) {
	scm := newFakeManagerSCM(winservice.StateStopped, winservice.StateStopped)
	mgr, _ := newTestWinServiceManager(t, scm)

	updatedCh := make(chan SystemSnapshot, 8)
	mgr.Subscribe(func(snap SystemSnapshot) {
		if snap.Postgres.Port == 5544 && snap.Server.Port == 9090 {
			select {
			case updatedCh <- snap:
			default:
			}
		}
	})

	cfg := config.Default()
	cfg.Postgres.Port = 5544
	cfg.Server.Port = 9090
	mgr.UpdateConfig(cfg)

	snap := mgr.Snapshot()
	if snap.Postgres.Port != 5544 || snap.Server.Port != 9090 {
		t.Fatalf("expected updated ports (5544, 9090), got (%d, %d)", snap.Postgres.Port, snap.Server.Port)
	}

	select {
	case <-updatedCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for UpdateConfig subscriber notification")
	}

	if err := mgr.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	// UpdateConfig after Close must be a no-op.
	cfg.Postgres.Port = 6000
	cfg.Server.Port = 6001
	mgr.UpdateConfig(cfg)
	snap = mgr.Snapshot()
	if snap.Postgres.Port != 5544 || snap.Server.Port != 9090 {
		t.Fatalf("UpdateConfig mutated snapshot after Close: (%d, %d)", snap.Postgres.Port, snap.Server.Port)
	}
}

func TestWindowsServiceManager_CloseIdempotentAndPostCloseReturnsErrClosed(t *testing.T) {
	scm := newFakeManagerSCM(winservice.StateRunning, winservice.StateRunning)
	mgr, _ := newTestWinServiceManager(t, scm)

	if err := mgr.Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if err := mgr.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}

	scm.mu.Lock()
	closeCount := scm.closeCount
	stopsLen := len(scm.stops)
	scm.mu.Unlock()
	if closeCount != 1 {
		t.Fatalf("SCM.Close called %d times, want 1", closeCount)
	}
	if stopsLen != 0 {
		t.Fatalf("Close() called SCM.Stop unexpectedly: %v", scm.stops)
	}

	if err := mgr.StartAll(context.Background()); !errors.Is(err, ErrClosed) {
		t.Fatalf("StartAll after Close = %v, want ErrClosed", err)
	}
	if err := mgr.StopAll(context.Background()); !errors.Is(err, ErrClosed) {
		t.Fatalf("StopAll after Close = %v, want ErrClosed", err)
	}
	if err := mgr.Start(context.Background(), ServicePostgres); !errors.Is(err, ErrClosed) {
		t.Fatalf("Start after Close = %v, want ErrClosed", err)
	}
	if err := mgr.Stop(context.Background(), ServiceServer); !errors.Is(err, ErrClosed) {
		t.Fatalf("Stop after Close = %v, want ErrClosed", err)
	}
	if err := mgr.Restart(context.Background(), ServiceServer); !errors.Is(err, ErrClosed) {
		t.Fatalf("Restart after Close = %v, want ErrClosed", err)
	}
}

func TestWindowsServiceManager_NotInstalledServiceAndLogs(t *testing.T) {
	scm := newFakeManagerSCM(winservice.StateStopped, winservice.StateStopped)
	delete(scm.states, "OpenPOS-Server")
	mgr, _ := newTestWinServiceManager(t, scm)
	defer mgr.Close()

	if mgr.Logs(ServicePostgres) == nil || mgr.Logs(ServiceServer) == nil {
		t.Fatal("expected non-nil LogReaders")
	}
	if mgr.Logs(ServicePostgres) == mgr.Logs(ServiceServer) {
		t.Fatal("expected distinct LogReaders for Postgres and Server")
	}

	err := mgr.Start(context.Background(), ServiceServer)
	if !errors.Is(err, winservice.ErrServiceNotInstalled) {
		t.Fatalf("Start missing server error = %v, want ErrServiceNotInstalled", err)
	}
	if mgr.Snapshot().Server.State != StateError {
		t.Fatalf("expected Server state StateError, got %s", mgr.Snapshot().Server.State)
	}
}
